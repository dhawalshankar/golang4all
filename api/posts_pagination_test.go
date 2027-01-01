package handler

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

func TestPublicPostsRejectInvalidPaginationBeforeDB(t *testing.T) {
	t.Setenv("NEON_DATABASE_URL", "")
	for _, raw := range []string{
		"limit=0", "limit=-2", "limit=101", "limit=abc", "limit=", "offset=-1",
		"offset=abc", "offset=", "offset=1000001", "limit=2&limit=3", "offset=1&offset=2",
		"limit=999999999999999999999999999", "limit=%ZZ", "q=a&q=b", "q=%FF", "q=%00",
		"q=" + strings.Repeat("a", 201),
	} {
		t.Run(raw, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/api/posts?"+raw, nil)
			rec := httptest.NewRecorder()
			Handler(rec, req)
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("expected 400 before database init, got %d: %s", rec.Code, rec.Body.String())
			}
		})
	}
}

func TestParsePublicPostsOptions(t *testing.T) {
	for _, tc := range []struct {
		raw      string
		expected publicPostsOptions
	}{
		{"", publicPostsOptions{limit: defaultPostsLimit}},
		{"ignored=1&q=++", publicPostsOptions{limit: defaultPostsLimit}},
		{"q=Go+Tips", publicPostsOptions{limit: defaultPostsLimit, search: "Go Tips"}},
		{"limit=100", publicPostsOptions{paginated: true, limit: 100}},
		{"offset=0", publicPostsOptions{paginated: true, limit: defaultPostsLimit}},
		{"limit=1&offset=1000000&q=jobs", publicPostsOptions{paginated: true, limit: 1, offset: maxPostsOffset, search: "jobs"}},
	} {
		actual, err := parsePublicPostsOptions(tc.raw)
		if err != nil || actual != tc.expected {
			t.Errorf("parse %q: got %+v, %v; want %+v", tc.raw, actual, err, tc.expected)
		}
	}
}

// Only the pgx.Rows methods used by the public handler are implemented. No DB is contacted.
type paginationTestRows struct {
	pgx.Rows
	posts   []BlogPost
	index   int
	scanErr error
	iterErr error
	closed  bool
}

func (r *paginationTestRows) Next() bool {
	if r.index >= len(r.posts) {
		return false
	}
	r.index++
	return true
}

func (r *paginationTestRows) Scan(dest ...any) error {
	if r.scanErr != nil {
		return r.scanErr
	}
	p := r.posts[r.index-1]
	*dest[0].(*string), *dest[1].(*string), *dest[2].(*string) = p.ID, p.Title, p.Slug
	*dest[3].(*string), *dest[4].(*string), *dest[5].(*string) = p.Content, p.Section, p.ImageURL
	*dest[6].(*time.Time), *dest[7].(*time.Time) = p.CreatedAt, p.UpdatedAt
	return nil
}
func (r *paginationTestRows) Err() error { return r.iterErr }
func (r *paginationTestRows) Close()     { r.closed = true }

func TestPublicPostsPaginatedResponseAndSQL(t *testing.T) {
	const search = "%' OR 1=1 --_"
	data := []BlogPost{{ID: "a", Title: "First"}, {ID: "b", Title: "Second"}, {ID: "c", Title: "Extra"}}
	for _, tc := range []struct {
		name    string
		options publicPostsOptions
		data    []BlogPost
		wantIds []string
		hasMore bool
		next    int
	}{
		{"next page", publicPostsOptions{paginated: true, limit: 2, offset: 5, search: search}, data, []string{"a", "b"}, true, 7},
		{"last page", publicPostsOptions{paginated: true, limit: 2, offset: 7, search: search}, data[:1], []string{"a"}, false, -1},
		{"empty page", publicPostsOptions{paginated: true, limit: 2, offset: 99}, nil, []string{}, false, -1},
		{"offset ceiling", publicPostsOptions{paginated: true, limit: 1, offset: maxPostsOffset}, data[:2], []string{"a"}, true, -1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rows := &paginationTestRows{posts: tc.data}
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodGet, "/api/posts", nil)
			handleFilteredPosts(rec, req, tc.options, func(_ context.Context, sql string, args ...any) (pgx.Rows, error) {
				for _, fragment := range []string{"WHERE published = true AND (", "strpos(lower(title), lower($1::text))", "strpos(lower(content), lower($1::text))", "strpos(lower(section), lower($1::text))", "ORDER BY created_at DESC, id DESC", "LIMIT $2 OFFSET $3"} {
					if !strings.Contains(sql, fragment) {
						t.Fatalf("missing SQL fragment %q: %s", fragment, sql)
					}
				}
				if strings.Contains(sql, search) {
					t.Fatalf("search string interpolated into SQL: %s", sql)
				}
				if expected := []any{tc.options.search, tc.options.limit + 1, tc.options.offset}; !reflect.DeepEqual(args, expected) {
					t.Fatalf("query args = %#v, want %#v", args, expected)
				}
				return rows, nil
			})
			assertPostsPage(t, rec, tc.options, tc.wantIds, tc.hasMore, tc.next)
			if !rows.closed {
				t.Fatal("rows not closed")
			}
		})
	}
}

func TestPublicPostsSearchWithoutPaginationKeepsArray(t *testing.T) {
	rows := &paginationTestRows{posts: []BlogPost{{ID: "a", Title: "Go"}}}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/posts?q=Go", nil)
	options, err := parsePublicPostsOptions(req.URL.RawQuery)
	if err != nil {
		t.Fatal(err)
	}
	handleFilteredPosts(rec, req, options, func(_ context.Context, sql string, args ...any) (pgx.Rows, error) {
		if strings.Contains(sql, " LIMIT ") || !reflect.DeepEqual(args, []any{"Go"}) {
			t.Fatalf("unexpected search-only query: %s %#v", sql, args)
		}
		return rows, nil
	})
	var posts []BlogPost
	if err := json.Unmarshal(rec.Body.Bytes(), &posts); err != nil || rec.Code != http.StatusOK || len(posts) != 1 || posts[0].ID != "a" {
		t.Fatalf("expected legacy array, got %d %s (%v)", rec.Code, rec.Body.String(), err)
	}
}

func TestFilteredPostsDatabaseErrors(t *testing.T) {
	failure := errors.New("database detail")
	for _, tc := range []struct {
		name                       string
		queryErr, scanErr, iterErr error
		expected                   string
	}{
		{"query", failure, nil, nil, "query failed"},
		{"scan", nil, failure, nil, "row scan failed"},
		{"iteration", nil, nil, failure, "row iteration failed"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rows := &paginationTestRows{posts: []BlogPost{{ID: "a"}}, scanErr: tc.scanErr, iterErr: tc.iterErr}
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodGet, "/api/posts?limit=1", nil)
			handleFilteredPosts(rec, req, publicPostsOptions{paginated: true, limit: 1}, func(context.Context, string, ...any) (pgx.Rows, error) { return rows, tc.queryErr })
			var response map[string]string
			if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil || rec.Code != http.StatusInternalServerError || response["error"] != tc.expected {
				t.Fatalf("expected sanitized HTTP 500, got %d %s", rec.Code, rec.Body.String())
			}
			if tc.queryErr == nil && !rows.closed {
				t.Fatal("rows not closed after database error")
			}
		})
	}
}

func assertPostsPage(t *testing.T, rec *httptest.ResponseRecorder, options publicPostsOptions, wantIDs []string, hasMore bool, next int) {
	t.Helper()
	var page publicPostsPage
	if err := json.Unmarshal(rec.Body.Bytes(), &page); err != nil || rec.Code != http.StatusOK {
		t.Fatalf("expected page and 200, got %d %s (%v)", rec.Code, rec.Body.String(), err)
	}
	if page.Posts == nil {
		t.Fatal("paginated empty response must be an array, not null")
	}
	ids := make([]string, 0, len(page.Posts))
	for _, post := range page.Posts {
		ids = append(ids, post.ID)
	}
	if !reflect.DeepEqual(ids, wantIDs) || page.HasMore != hasMore || page.Limit != options.limit || page.Offset != options.offset {
		t.Fatalf("unexpected page: %+v", page)
	}
	if next < 0 && page.NextOffset != nil || next >= 0 && (page.NextOffset == nil || *page.NextOffset != next) {
		t.Fatalf("incorrect nextOffset: %+v", page.NextOffset)
	}
}

func TestPublicPostsPaginationPostgres(t *testing.T) {
	const first = "00000000-0000-0000-0000-000000000002"
	const second = "00000000-0000-0000-0000-000000000001"
	for _, tc := range []struct {
		name   string
		offset int
		ids    []string
		next   int
	}{
		{"next page", 0, []string{first}, 1},
		{"last page", 1, []string{second}, -1},
		{"empty page", 2, []string{}, -1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			tx := postgresFixture(t)
			// Reuse the same keys in every subtest. Equal timestamps exercise
			// the ID tie breaker, and the newer draft must never be returned.
			_, err := tx.Exec(t.Context(), `INSERT INTO posts
 (id,title,slug,content,section,published,created_at) VALUES
 ($1,'Go 100%','first','','backend',true,'2026-01-01'),
 ($2,'Second','second','go 100%','backend',true,'2026-01-01'),
 (gen_random_uuid(),'Go 100%','draft','','backend',false,'2026-01-02'),
 (gen_random_uuid(),'Go 1000','other','','backend',true,'2026-01-03')`, first, second)
			if err != nil {
				t.Fatalf("seed posts: %v", err)
			}
			opts := publicPostsOptions{paginated: true, limit: 1, offset: tc.offset, search: "go 100%"}
			rec := httptest.NewRecorder()
			req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/posts", nil)
			handleFilteredPosts(rec, req, opts, tx.Query)
			assertPostsPage(t, rec, opts, tc.ids, tc.next >= 0, tc.next)
		})
	}
}
