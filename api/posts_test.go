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
