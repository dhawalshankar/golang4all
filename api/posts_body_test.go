package handler

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
)

func TestPostHandlersLimitRequestBodies(t *testing.T) {
	handlers := map[string]func(http.ResponseWriter, *http.Request){
		http.MethodPost: func(w http.ResponseWriter, r *http.Request) {
			handleCreatePost(w, r, func(context.Context, string, ...any) pgx.Row {
				t.Fatal("oversized or invalid body reached database")
				return nil
			})
		},
		http.MethodPut: func(w http.ResponseWriter, r *http.Request) {
			handleUpdatePost(w, r, func(context.Context, string, ...any) pgx.Row {
				t.Fatal("oversized or invalid body reached database")
				return nil
			})
		},
	}
	for method, handler := range handlers {
		for _, tc := range []struct {
			name, body string
			status     int
		}{
			{"oversized JSON", `{"content":"` + strings.Repeat("x", maxPostBodyBytes) + `"}`, http.StatusRequestEntityTooLarge},
			{"oversized trailing whitespace", "{}" + strings.Repeat(" ", maxPostBodyBytes), http.StatusRequestEntityTooLarge},
			{"malformed small JSON", "{", http.StatusBadRequest},
			{"missing required fields", "{}", http.StatusBadRequest},
		} {
			t.Run(method+"/"+tc.name, func(t *testing.T) {
				req := httptest.NewRequest(method, "/api/posts", strings.NewReader(tc.body))
				req.ContentLength = -1 // enforce the limit even without Content-Length
				rec := httptest.NewRecorder()
				handler(rec, req)
				if rec.Code != tc.status {
					t.Fatalf("want status %d, got %d: %s", tc.status, rec.Code, rec.Body.String())
				}
			})
		}
	}
}

func TestDecodePostAcceptsExactBodyLimit(t *testing.T) {
	body := `{"title":"test"}`
	req := httptest.NewRequest(http.MethodPost, "/api/posts", strings.NewReader(body+strings.Repeat(" ", maxPostBodyBytes-len(body))))
	rec := httptest.NewRecorder()
	var post BlogPost
	if !decodePost(rec, req, &post) || post.Title != "test" {
		t.Fatalf("exact-limit request should decode, got %v: %s", post, rec.Body.String())
	}
}
