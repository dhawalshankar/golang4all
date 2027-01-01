package handler

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type testPostUpdateRow func(...any) error

func (scan testPostUpdateRow) Scan(dest ...any) error { return scan(dest...) }

func TestHandleUpdatePostSlug(t *testing.T) {
	const id = "00000000-0000-4000-8000-000000000001"
	for _, tc := range []struct {
		name, slugField, sentSlug, storedSlug string
	}{
		{"rename", `,"slug":"edited-draft"`, "edited-draft", "edited-draft"},
		{"preserve omitted slug", "", "", "first-draft"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPut, "/api/posts", strings.NewReader(`{"id":"`+id+`","title":"New title"`+tc.slugField+`}`))
			rec := httptest.NewRecorder()

			handleUpdatePost(rec, req, func(_ context.Context, query string, args ...any) pgx.Row {
				if len(args) != 7 || args[5] != tc.sentSlug || args[6] != id {
					t.Fatalf("expected bound slug %q and post ID %q, got %v", tc.sentSlug, id, args)
				}
				if !strings.Contains(query, "slug=COALESCE(NULLIF($6, ''), slug)") || !strings.Contains(query, "WHERE id=$7 RETURNING slug") {
					t.Fatalf("update does not preserve or return the persisted slug: %s", query)
				}
				return testPostUpdateRow(func(dest ...any) error {
					*dest[0].(*string) = tc.storedSlug
					return nil
				})
			})

			if rec.Code != http.StatusOK {
				t.Fatalf("expected HTTP 200, got %d: %s", rec.Code, rec.Body.String())
			}
			var post BlogPost
			if err := json.NewDecoder(rec.Body).Decode(&post); err != nil || post.Slug != tc.storedSlug {
				t.Fatalf("expected returned slug %q, got %q (decode error: %v)", tc.storedSlug, post.Slug, err)
			}
		})
	}
}

func TestHandleUpdatePostSlugErrors(t *testing.T) {
	for _, tc := range []struct {
		name   string
		err    error
		status int
		msg    string
	}{
		{"slug already used", &pgconn.PgError{Code: "23505", ConstraintName: "posts_slug_key"}, http.StatusConflict, "slug is already in use"},
		{"post not found", pgx.ErrNoRows, http.StatusNotFound, "post not found"},
		{"other database error", errors.New("query unavailable"), http.StatusInternalServerError, "update failed"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPut, "/api/posts", strings.NewReader(`{"id":"00000000-0000-4000-8000-000000000001","slug":"edited-draft"}`))
			rec := httptest.NewRecorder()

			handleUpdatePost(rec, req, func(_ context.Context, _ string, _ ...any) pgx.Row {
				return testPostUpdateRow(func(...any) error { return tc.err })
			})

			var response struct{ Error string }
			err := json.NewDecoder(rec.Body).Decode(&response)
			if rec.Code != tc.status || err != nil || response.Error != tc.msg {
				t.Fatalf("expected HTTP %d with error %q, got %d with error %q (decode error: %v)", tc.status, tc.msg, rec.Code, response.Error, err)
			}
		})
	}
}

func TestHandleGetPostsPublishedFilterAndErrors(t *testing.T) {
	t.Run("filters published posts and returns JSON array", func(t *testing.T) {
		rows := &paginationTestRows{
			posts: []BlogPost{{ID: "1", Title: "Go Generics", Slug: "go-generics", Section: "Go"}},
		}
		req := httptest.NewRequest(http.MethodGet, "/api/posts", nil)
		rec := httptest.NewRecorder()

		handleGetPosts(rec, req, func(_ context.Context, sql string, _ ...any) (pgx.Rows, error) {
			if !strings.Contains(sql, "WHERE published = true") {
				t.Fatalf("expected SQL to filter published = true, got: %s", sql)
			}
			return rows, nil
		})

		if rec.Code != http.StatusOK || !rows.closed {
			t.Fatalf("expected 200 and closed rows, got status=%d closed=%v", rec.Code, rows.closed)
		}
		var posts []BlogPost
		if err := json.NewDecoder(rec.Body).Decode(&posts); err != nil || len(posts) != 1 || posts[0].ID != "1" {
			t.Fatalf("unexpected decoded posts %+v (err=%v)", posts, err)
		}
	})

	for _, tc := range []struct {
		name     string
		queryErr error
		rows     *paginationTestRows
		wantMsg  string
	}{
		{"query error", errors.New("db offline"), nil, "query failed"},
		{"row scan error", nil, &paginationTestRows{posts: []BlogPost{{ID: "1"}}, scanErr: errors.New("bad col")}, "row scan failed"},
		{"row iteration error", nil, &paginationTestRows{posts: []BlogPost{{ID: "1"}}, iterErr: errors.New("stream cut")}, "row iteration failed"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/api/posts", nil)
			rec := httptest.NewRecorder()

			handleGetPosts(rec, req, func(context.Context, string, ...any) (pgx.Rows, error) {
				return tc.rows, tc.queryErr
			})

			if rec.Code != http.StatusInternalServerError {
				t.Fatalf("expected HTTP 500, got %d", rec.Code)
			}
			body := strings.TrimSpace(rec.Body.String())
			if strings.HasPrefix(body, "[") {
				t.Fatalf("expected error object without partial JSON array, got: %s", body)
			}
			var response struct{ Error string }
			if err := json.NewDecoder(strings.NewReader(body)).Decode(&response); err != nil || response.Error != tc.wantMsg {
				t.Fatalf("expected error %q, got %q (err=%v)", tc.wantMsg, response.Error, err)
			}
		})
	}
}

func TestHandlerDoesNotExposeDBInitErrors(t *testing.T) {
	t.Setenv("NEON_DATABASE_URL", "postgres://admin:supersecret@db.internal:badport/app")

	req := httptest.NewRequest(http.MethodGet, "/api/posts", nil)
	rec := httptest.NewRecorder()
	Handler(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("expected HTTP 500, got %d", rec.Code)
	}
	body := rec.Body.String()
	for _, forbidden := range []string{"supersecret", "postgres://", "db.internal", "NEON_DATABASE_URL"} {
		if strings.Contains(body, forbidden) {
			t.Fatalf("response body leaked internal detail %q: %s", forbidden, body)
		}
	}
	var response struct{ Error string }
	if err := json.NewDecoder(strings.NewReader(body)).Decode(&response); err != nil || response.Error != "db init failed" {
		t.Fatalf("expected safe error %q, got %q (decode error: %v)", "db init failed", response.Error, err)
	}
}
