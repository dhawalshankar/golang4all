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

func TestSlugValidationRejectsInvalidInputBeforeQuery(t *testing.T) {
	for _, slug := range []string{"Go", "go--lang", "go-", "-go", "a/b", "a b", "go\n", "é"} {
		for _, method := range []string{http.MethodPost, http.MethodPut} {
			t.Run(method+"/"+slug, func(t *testing.T) {
				payload, _ := json.Marshal(BlogPost{ID: "fixture", Title: "Demo", Slug: slug, Content: "Demo", Section: "fundamentals"})
				req := httptest.NewRequest(method, "/api/posts", strings.NewReader(string(payload)))
				rec := httptest.NewRecorder()
				noQuery := func(context.Context, string, ...any) pgx.Row { t.Fatal("invalid slug reached database"); return nil }
				if method == http.MethodPost {
					handleCreatePost(rec, req, noQuery)
				} else {
					handleUpdatePost(rec, req, noQuery)
				}
				if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), invalidSlugMessage) {
					t.Fatalf("got %d: %s", rec.Code, rec.Body.String())
				}
			})
		}
	}
}

func TestCreatePostSlugResult(t *testing.T) {
	for _, tc := range []struct {
		name    string
		err     error
		status  int
		message string
	}{
		{"created", nil, http.StatusCreated, "fixture-id"},
		{"duplicate", &pgconn.PgError{Code: "23505", ConstraintName: "posts_slug_key"}, http.StatusConflict, "slug is already in use"},
		{"other constraint", &pgconn.PgError{Code: "23505", ConstraintName: "other_key"}, http.StatusInternalServerError, "insert failed"},
		{"other error", errors.New("private failure"), http.StatusInternalServerError, "insert failed"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/api/posts", strings.NewReader(`{"title":"Demo","slug":"demo-42","content":"Demo","section":"fundamentals"}`))
			rec := httptest.NewRecorder()
			handleCreatePost(rec, req, func(_ context.Context, _ string, args ...any) pgx.Row {
				if args[1] != "demo-42" {
					t.Fatalf("unexpected slug %v", args[1])
				}
				return testPostUpdateRow(func(dest ...any) error {
					if tc.err == nil {
						*dest[0].(*string) = "fixture-id"
					}
					return tc.err
				})
			})
			if rec.Code != tc.status || !strings.Contains(rec.Body.String(), tc.message) {
				t.Fatalf("got %d: %s", rec.Code, rec.Body.String())
			}
		})
	}
}
