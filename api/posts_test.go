package handler

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type fakeRows struct {
	posts   []BlogPost
	index   int
	err     error
	scanErr error
	closed  bool
}

func (f *fakeRows) Next() bool {
	return f.index < len(f.posts)
}

func (f *fakeRows) Scan(dest ...any) error {
	if f.scanErr != nil {
		return f.scanErr
	}
	if f.index >= len(f.posts) {
		return errors.New("no more rows")
	}

	p := f.posts[f.index]
	f.index++

	*dest[0].(*string) = p.ID
	*dest[1].(*string) = p.Title
	*dest[2].(*string) = p.Slug
	*dest[3].(*string) = p.Content
	*dest[4].(*string) = p.Section
	*dest[5].(*string) = p.ImageURL
	*dest[6].(*time.Time) = p.CreatedAt
	*dest[7].(*time.Time) = p.UpdatedAt

	return nil
}

func (f *fakeRows) Err() error {
	return f.err
}

func (f *fakeRows) Close() {
	f.closed = true
}

type fakeCommandTag struct {
	affected int64
}

func (f fakeCommandTag) RowsAffected() int64 {
	return f.affected
}

type fakeRow struct {
	id  string
	err error
}

func (f fakeRow) Scan(dest ...any) error {
	if f.err != nil {
		return f.err
	}
	*dest[0].(*string) = f.id
	return nil
}

type fakePostStore struct {
	rows      *fakeRows
	queryErr  error
	insertID  string
	insertErr error
	execTag   fakeCommandTag
	execErr   error
	querySQL  string
}

func (f *fakePostStore) Query(ctx context.Context, sql string, args ...any) (postRows, error) {
	f.querySQL = sql
	if f.queryErr != nil {
		return nil, f.queryErr
	}
	return f.rows, nil
}

func (f *fakePostStore) QueryRow(ctx context.Context, sql string, args ...any) postRow {
	return fakeRow{id: f.insertID, err: f.insertErr}
}

func (f *fakePostStore) Exec(ctx context.Context, sql string, args ...any) (commandTag, error) {
	return f.execTag, f.execErr
}

func testHandler(store postStore) http.HandlerFunc {
	return postsHandler(store, func(context.Context) error {
		return nil
	})
}

func TestPublicGetReturnsPublishedPostsOnly(t *testing.T) {
	now := time.Now()

	store := &fakePostStore{
		rows: &fakeRows{
			posts: []BlogPost{
				{
					ID:        "1",
					Title:     "Published post",
					Slug:      "published-post",
					Content:   "Visible content",
					Section:   "Technology",
					CreatedAt: now,
					UpdatedAt: now,
				},
			},
		},
	}

	req := httptest.NewRequest(http.MethodGet, "/api/posts", nil)
	rec := httptest.NewRecorder()

	testHandler(store).ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", rec.Code)
	}

	if !strings.Contains(store.querySQL, "WHERE published = true") {
		t.Error("public posts query must filter published posts")
	}

	var posts []BlogPost
	if err := json.Unmarshal(rec.Body.Bytes(), &posts); err != nil {
		t.Fatalf("invalid JSON response: %v", err)
	}

	if len(posts) != 1 || posts[0].Title != "Published post" {
		t.Errorf("unexpected posts response: %+v", posts)
	}

	if !store.rows.closed {
		t.Error("expected database rows to be closed")
	}
}

func TestPublicGetHandlesDatabaseError(t *testing.T) {
	store := &fakePostStore{
		queryErr: errors.New("database unavailable"),
	}

	req := httptest.NewRequest(http.MethodGet, "/api/posts", nil)
	rec := httptest.NewRecorder()

	testHandler(store).ServeHTTP(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Errorf("expected status 500, got %d", rec.Code)
	}
}

func TestPublicGetHandlesScanError(t *testing.T) {
	store := &fakePostStore{
		rows: &fakeRows{
			posts:   []BlogPost{{ID: "1"}},
			scanErr: errors.New("scan failed"),
		},
	}

	req := httptest.NewRequest(http.MethodGet, "/api/posts", nil)
	rec := httptest.NewRecorder()

	testHandler(store).ServeHTTP(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Errorf("expected status 500, got %d", rec.Code)
	}
}

func TestPublicGetHandlesRowsError(t *testing.T) {
	store := &fakePostStore{
		rows: &fakeRows{
			err: errors.New("iteration failed"),
		},
	}

	req := httptest.NewRequest(http.MethodGet, "/api/posts", nil)
	rec := httptest.NewRecorder()

	testHandler(store).ServeHTTP(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Errorf("expected status 500, got %d", rec.Code)
	}
}

func TestHandlerRejectsUnsupportedMethod(t *testing.T) {
	req := httptest.NewRequest(http.MethodPatch, "/api/posts", nil)
	rec := httptest.NewRecorder()

	testHandler(&fakePostStore{}).ServeHTTP(rec, req)

	if rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("expected status 405, got %d", rec.Code)
	}
}

func TestHandlerRejectsUnauthorizedAdminRequest(t *testing.T) {
	t.Setenv("ADMIN_AUTH_TOKEN", "test-secret")

	req := httptest.NewRequest(http.MethodPost, "/api/posts", strings.NewReader("{}"))
	rec := httptest.NewRecorder()

	testHandler(&fakePostStore{}).ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected status 401, got %d", rec.Code)
	}
}

func TestHandlerRejectsEmptyAdminToken(t *testing.T) {
	t.Setenv("ADMIN_AUTH_TOKEN", "")

	req := httptest.NewRequest(http.MethodPost, "/api/posts", strings.NewReader("{}"))
	req.Header.Set("X-Admin-Auth", "")
	rec := httptest.NewRecorder()

	testHandler(&fakePostStore{}).ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected status 401, got %d", rec.Code)
	}
}

func TestHandlerRejectsInvalidPostJSON(t *testing.T) {
	t.Setenv("ADMIN_AUTH_TOKEN", "test-secret")

	req := httptest.NewRequest(http.MethodPost, "/api/posts", strings.NewReader("{invalid"))
	req.Header.Set("X-Admin-Auth", "test-secret")
	rec := httptest.NewRecorder()

	testHandler(&fakePostStore{}).ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected status 400, got %d", rec.Code)
	}
}

func TestHandlerRejectsMissingPostFields(t *testing.T) {
	t.Setenv("ADMIN_AUTH_TOKEN", "test-secret")

	req := httptest.NewRequest(http.MethodPost, "/api/posts", strings.NewReader(`{"title":"Test"}`))
	req.Header.Set("X-Admin-Auth", "test-secret")
	rec := httptest.NewRecorder()

	testHandler(&fakePostStore{}).ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected status 400, got %d", rec.Code)
	}
}

func TestHandlerCreatesPost(t *testing.T) {
	t.Setenv("ADMIN_AUTH_TOKEN", "test-secret")

	store := &fakePostStore{insertID: "new-post-id"}

	body := `{"title":"Test post","slug":"test-post","content":"Test content","section":"Technology"}`
	req := httptest.NewRequest(http.MethodPost, "/api/posts", strings.NewReader(body))
	req.Header.Set("X-Admin-Auth", "test-secret")
	rec := httptest.NewRecorder()

	testHandler(store).ServeHTTP(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("expected status 201, got %d: %s", rec.Code, rec.Body.String())
	}

	var response BlogPost
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatalf("invalid JSON response: %v", err)
	}

	if response.ID != "new-post-id" {
		t.Errorf("expected generated ID, got %s", response.ID)
	}
}

func TestHandlerRejectsInvalidPutJSON(t *testing.T) {
	t.Setenv("ADMIN_AUTH_TOKEN", "test-secret")

	req := httptest.NewRequest(http.MethodPut, "/api/posts", strings.NewReader("{invalid"))
	req.Header.Set("X-Admin-Auth", "test-secret")
	rec := httptest.NewRecorder()

	testHandler(&fakePostStore{}).ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected status 400, got %d", rec.Code)
	}
}

func TestHandlerRejectsPutWithoutID(t *testing.T) {
	t.Setenv("ADMIN_AUTH_TOKEN", "test-secret")

	req := httptest.NewRequest(http.MethodPut, "/api/posts", strings.NewReader(`{"title":"Updated"}`))
	req.Header.Set("X-Admin-Auth", "test-secret")
	rec := httptest.NewRecorder()

	testHandler(&fakePostStore{}).ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected status 400, got %d", rec.Code)
	}
}

func TestHandlerUpdatesPost(t *testing.T) {
	t.Setenv("ADMIN_AUTH_TOKEN", "test-secret")

	store := &fakePostStore{
		execTag: fakeCommandTag{affected: 1},
	}

	body := `{"id":"1","title":"Updated post","content":"Updated content","section":"Technology"}`
	req := httptest.NewRequest(http.MethodPut, "/api/posts", strings.NewReader(body))
	req.Header.Set("X-Admin-Auth", "test-secret")
	rec := httptest.NewRecorder()

	testHandler(store).ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rec.Code)
	}
}

func TestUpdatePostNotFound(t *testing.T) {
	t.Setenv("ADMIN_AUTH_TOKEN", "test-secret")

	store := &fakePostStore{
		execTag: fakeCommandTag{affected: 0},
	}

	body := `{"id":"missing"}`
	req := httptest.NewRequest(http.MethodPut, "/api/posts", strings.NewReader(body))
	req.Header.Set("X-Admin-Auth", "test-secret")
	rec := httptest.NewRecorder()

	testHandler(store).ServeHTTP(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Errorf("expected status 404, got %d", rec.Code)
	}
}

func TestUpdatePostHandlesDatabaseError(t *testing.T) {
	t.Setenv("ADMIN_AUTH_TOKEN", "test-secret")

	store := &fakePostStore{
		execErr: errors.New("update failed"),
	}

	body := `{"id":"1"}`
	req := httptest.NewRequest(http.MethodPut, "/api/posts", strings.NewReader(body))
	req.Header.Set("X-Admin-Auth", "test-secret")
	rec := httptest.NewRecorder()

	testHandler(store).ServeHTTP(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Errorf("expected status 500, got %d", rec.Code)
	}
}

func TestHandlerRejectsDeleteWithoutID(t *testing.T) {
	t.Setenv("ADMIN_AUTH_TOKEN", "test-secret")

	req := httptest.NewRequest(http.MethodDelete, "/api/posts", nil)
	req.Header.Set("X-Admin-Auth", "test-secret")
	rec := httptest.NewRecorder()

	testHandler(&fakePostStore{}).ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected status 400, got %d", rec.Code)
	}
}

func TestHandlerDeletesPost(t *testing.T) {
	t.Setenv("ADMIN_AUTH_TOKEN", "test-secret")

	store := &fakePostStore{
		execTag: fakeCommandTag{affected: 1},
	}

	req := httptest.NewRequest(http.MethodDelete, "/api/posts?id=1", nil)
	req.Header.Set("X-Admin-Auth", "test-secret")
	rec := httptest.NewRecorder()

	testHandler(store).ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rec.Code)
	}
}

func TestDeletePostNotFound(t *testing.T) {
	t.Setenv("ADMIN_AUTH_TOKEN", "test-secret")

	store := &fakePostStore{
		execTag: fakeCommandTag{affected: 0},
	}

	req := httptest.NewRequest(http.MethodDelete, "/api/posts?id=missing", nil)
	req.Header.Set("X-Admin-Auth", "test-secret")
	rec := httptest.NewRecorder()

	testHandler(store).ServeHTTP(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Errorf("expected status 404, got %d", rec.Code)
	}
}

func TestDeletePostHandlesDatabaseError(t *testing.T) {
	t.Setenv("ADMIN_AUTH_TOKEN", "test-secret")

	store := &fakePostStore{
		execErr: errors.New("delete failed"),
	}

	req := httptest.NewRequest(http.MethodDelete, "/api/posts?id=1", nil)
	req.Header.Set("X-Admin-Auth", "test-secret")
	rec := httptest.NewRecorder()

	testHandler(store).ServeHTTP(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Errorf("expected status 500, got %d", rec.Code)
	}
}

func TestHandlerReturnsDatabaseInitializationError(t *testing.T) {
	initErr := errors.New("database initialization failed")

	handler := postsHandler(&fakePostStore{}, func(context.Context) error {
		return initErr
	})

	req := httptest.NewRequest(http.MethodGet, "/api/posts", nil)
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Errorf("expected status 500, got %d", rec.Code)
	}
}
