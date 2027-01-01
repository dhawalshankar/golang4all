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

func TestCreatePostRejectsInvalidJSON(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/api/posts", strings.NewReader("{invalid"))
	rec := httptest.NewRecorder()

	handleCreatePost(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestCreatePostRejectsMissingRequiredFields(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/api/posts", strings.NewReader(
		`{"title":"Test title","slug":"test-title"}`,
	))
	rec := httptest.NewRecorder()

	handleCreatePost(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestUpdatePostRejectsMissingID(t *testing.T) {
	req := httptest.NewRequest(http.MethodPut, "/api/posts", strings.NewReader(
		`{"title":"Updated title"}`,
	))
	rec := httptest.NewRecorder()

	handleUpdatePost(rec, req, func(context.Context, string, ...any) pgx.Row {
		t.Fatal("database should not be queried when ID is missing")
		return nil
	})

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestDeletePostRejectsMissingID(t *testing.T) {
	req := httptest.NewRequest(http.MethodDelete, "/api/posts", nil)
	rec := httptest.NewRecorder()

	handleDeletePost(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestCreatePostSuccess(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/api/posts", strings.NewReader(
		`{"title":"Test title","slug":"test-title","content":"Test content","section":"fundamentals"}`,
	))
	rec := httptest.NewRecorder()

	handleCreatePostWithQueryRow(rec, req, func(_ context.Context, query string, args ...any) pgx.Row {
		if !strings.Contains(query, "INSERT INTO posts") {
			t.Fatalf("expected INSERT query, got %s", query)
		}
		if len(args) != 7 {
			t.Fatalf("expected 7 query arguments, got %d", len(args))
		}
		return testPostUpdateRow(func(dest ...any) error {
			*dest[0].(*string) = "post-123"
			return nil
		})
	})

	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", rec.Code, rec.Body.String())
	}

	var post BlogPost
	if err := json.NewDecoder(rec.Body).Decode(&post); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if post.ID != "post-123" {
		t.Fatalf("expected ID post-123, got %q", post.ID)
	}
}

func TestCreatePostDatabaseError(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/api/posts", strings.NewReader(
		`{"title":"Test title","slug":"test-title","content":"Test content","section":"fundamentals"}`,
	))
	rec := httptest.NewRecorder()

	handleCreatePostWithQueryRow(rec, req, func(context.Context, string, ...any) pgx.Row {
		return testPostUpdateRow(func(...any) error {
			return errors.New("database unavailable")
		})
	})

	var response struct {
		Error string `json:"error"`
	}
	err := json.NewDecoder(rec.Body).Decode(&response)

	if rec.Code != http.StatusInternalServerError || err != nil {
		t.Fatalf("expected 500, got %d (decode error: %v)", rec.Code, err)
	}
	if response.Error != "insert failed (slug may already exist)" {
		t.Fatalf("unexpected error response: %q", response.Error)
	}
}

func TestDeletePostSuccess(t *testing.T) {
	req := httptest.NewRequest(http.MethodDelete, "/api/posts?id=post-123", nil)
	rec := httptest.NewRecorder()

	handleDeletePostWithExec(rec, req, func(_ context.Context, query string, args ...any) (pgconn.CommandTag, error) {
		if !strings.Contains(query, "DELETE FROM posts") {
			t.Fatalf("expected DELETE query, got %s", query)
		}
		if len(args) != 1 || args[0] != "post-123" {
			t.Fatalf("expected post ID post-123, got %v", args)
		}
		return pgconn.NewCommandTag("DELETE 1"), nil
	})

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	var response struct {
		Status string `json:"status"`
		ID     string `json:"id"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&response); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if response.Status != "deleted" || response.ID != "post-123" {
		t.Fatalf("unexpected response: %+v", response)
	}
}

func TestDeletePostNotFound(t *testing.T) {
	req := httptest.NewRequest(http.MethodDelete, "/api/posts?id=missing", nil)
	rec := httptest.NewRecorder()

	handleDeletePostWithExec(rec, req, func(context.Context, string, ...any) (pgconn.CommandTag, error) {
		return pgconn.NewCommandTag("DELETE 0"), nil
	})

	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestDeletePostDatabaseError(t *testing.T) {
	req := httptest.NewRequest(http.MethodDelete, "/api/posts?id=post-123", nil)
	rec := httptest.NewRecorder()

	handleDeletePostWithExec(rec, req, func(context.Context, string, ...any) (pgconn.CommandTag, error) {
		return pgconn.CommandTag{}, errors.New("database unavailable")
	})

	var response struct {
		Error string `json:"error"`
	}
	err := json.NewDecoder(rec.Body).Decode(&response)

	if rec.Code != http.StatusInternalServerError || err != nil {
		t.Fatalf("expected 500, got %d (decode error: %v)", rec.Code, err)
	}
	if response.Error != "delete failed" {
		t.Fatalf("unexpected error response: %q", response.Error)
	}
}

func TestHandleCreatePostSectionValidation(t *testing.T) {
	adminSections := []string{"fundamentals", "backend", "systems", "projects", "now", "meetups", "announcements"}
	for _, section := range adminSections {
		t.Run("accepts "+section, func(t *testing.T) {
			body := `{"title":"T","slug":"s-` + section + `","content":"c","section":"` + section + `"}`
			req := httptest.NewRequest(http.MethodPost, "/api/posts", strings.NewReader(body))
			rec := httptest.NewRecorder()

			called := false
			handleCreatePostWithQueryRow(rec, req, func(_ context.Context, query string, args ...any) pgx.Row {
				called = true
				if !strings.Contains(query, "INSERT INTO posts") {
					t.Fatalf("unexpected query: %s", query)
				}
				if got := args[3]; got != section {
					t.Fatalf("expected section %q, got %v", section, got)
				}
				return testPostUpdateRow(func(dest ...any) error {
					*dest[0].(*string) = "post-id"
					return nil
				})
			})

			if !called {
				t.Fatalf("expected query to run for supported section %q", section)
			}
			if rec.Code != http.StatusCreated {
				t.Fatalf("expected HTTP 201, got %d: %s", rec.Code, rec.Body.String())
			}
		})
	}

	t.Run("rejects unsupported section", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/api/posts", strings.NewReader(`{"title":"T","slug":"s","content":"c","section":"unknown-section"}`))
		rec := httptest.NewRecorder()

		called := false
		handleCreatePostWithQueryRow(rec, req, func(_ context.Context, _ string, _ ...any) pgx.Row {
			called = true
			return testPostUpdateRow(func(...any) error { return nil })
		})

		if called {
			t.Fatal("expected query not to run for unsupported section")
		}
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("expected HTTP 400, got %d: %s", rec.Code, rec.Body.String())
		}
		var response struct {
			Error string `json:"error"`
		}
		if err := json.NewDecoder(rec.Body).Decode(&response); err != nil || response.Error != "section is not supported" {
			t.Fatalf("expected unsupported section error, got %q (err=%v)", response.Error, err)
		}
	})
}

func TestHandleUpdatePostRejectsUnsupportedSection(t *testing.T) {
	req := httptest.NewRequest(http.MethodPut, "/api/posts", strings.NewReader(`{"id":"00000000-0000-4000-8000-000000000001","section":"unknown-section"}`))
	rec := httptest.NewRecorder()

	called := false
	handleUpdatePost(rec, req, func(_ context.Context, _ string, _ ...any) pgx.Row {
		called = true
		return testPostUpdateRow(func(...any) error { return nil })
	})

	if called {
		t.Fatal("expected query not to run for unsupported section")
	}
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected HTTP 400, got %d: %s", rec.Code, rec.Body.String())
	}
	var response struct {
		Error string `json:"error"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&response); err != nil || response.Error != "section is not supported" {
		t.Fatalf("expected unsupported section error, got %q (err=%v)", response.Error, err)
	}
}
