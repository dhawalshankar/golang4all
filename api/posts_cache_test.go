package handler

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/jackc/pgx/v5"
)

func TestPublicPostsCachePolicy(t *testing.T) {
	failure := errors.New("database failure")
	for _, tc := range []struct {
		name                       string
		filtered                   bool
		queryErr, scanErr, iterErr error
		wantStatus                 int
	}{
		{name: "legacy success", wantStatus: http.StatusOK},
		{name: "filtered success", filtered: true, wantStatus: http.StatusOK},
		{name: "legacy query error", queryErr: failure, wantStatus: http.StatusInternalServerError},
		{name: "legacy scan error", scanErr: failure, wantStatus: http.StatusInternalServerError},
		{name: "legacy iteration error", iterErr: failure, wantStatus: http.StatusInternalServerError},
		{name: "filtered query error", filtered: true, queryErr: failure, wantStatus: http.StatusInternalServerError},
		{name: "filtered scan error", filtered: true, scanErr: failure, wantStatus: http.StatusInternalServerError},
		{name: "filtered iteration error", filtered: true, iterErr: failure, wantStatus: http.StatusInternalServerError},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rows := &paginationTestRows{posts: []BlogPost{{ID: "a"}}, scanErr: tc.scanErr, iterErr: tc.iterErr}
			query := func(context.Context, string, ...any) (pgx.Rows, error) { return rows, tc.queryErr }
			req := httptest.NewRequest(http.MethodGet, "/api/posts", nil)
			rec := httptest.NewRecorder()
			if tc.filtered {
				handleFilteredPosts(rec, req, publicPostsOptions{paginated: true, limit: 1}, query)
			} else {
				handleGetPosts(rec, req, query)
			}
			if rec.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d", rec.Code, tc.wantStatus)
			}
			want := ""
			if tc.wantStatus == http.StatusOK {
				want = "public, max-age=0, s-maxage=30, stale-while-revalidate=60"
			}
			if got := rec.Result().Header.Get("Cache-Control"); got != want {
				t.Fatalf("Cache-Control = %q, want %q", got, want)
			}
		})
	}
}
