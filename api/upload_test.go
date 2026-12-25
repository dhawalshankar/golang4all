package handler

import (
	"bytes"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestUploadHandlerRejectsUnsupportedMethod(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/api/upload", nil)
	rec := httptest.NewRecorder()

	UploadHandler(rec, req)

	if rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("expected status %d, got %d", http.StatusMethodNotAllowed, rec.Code)
	}
}

func TestUploadHandlerRejectsUnauthorizedRequest(t *testing.T) {
	t.Setenv("ADMIN_AUTH_TOKEN", "test-secret")

	req := httptest.NewRequest(http.MethodPost, "/api/upload", nil)
	rec := httptest.NewRecorder()

	UploadHandler(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected status %d, got %d", http.StatusUnauthorized, rec.Code)
	}
}

func TestUploadHandlerRejectsEmptyAdminToken(t *testing.T) {
	t.Setenv("ADMIN_AUTH_TOKEN", "")

	req := httptest.NewRequest(http.MethodPost, "/api/upload", nil)
	rec := httptest.NewRecorder()

	UploadHandler(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected status %d, got %d", http.StatusUnauthorized, rec.Code)
	}
}

func TestUploadHandlerRejectsMissingImage(t *testing.T) {
	t.Setenv("ADMIN_AUTH_TOKEN", "test-secret")

	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)
	writer.Close()

	req := httptest.NewRequest(http.MethodPost, "/api/upload", body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	req.Header.Set("X-Admin-Auth", "test-secret")

	rec := httptest.NewRecorder()
	UploadHandler(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected status %d, got %d", http.StatusBadRequest, rec.Code)
	}
}

func TestUploadHandlerRejectsOversizedRequest(t *testing.T) {
	t.Setenv("ADMIN_AUTH_TOKEN", "test-secret")

	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)

	file, err := writer.CreateFormFile("image", "large-image.jpg")
	if err != nil {
		t.Fatal(err)
	}

	_, err = file.Write(bytes.Repeat([]byte("a"), maxUploadSize+1))
	if err != nil {
		t.Fatal(err)
	}

	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest(http.MethodPost, "/api/upload", body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	req.Header.Set("X-Admin-Auth", "test-secret")

	rec := httptest.NewRecorder()
	UploadHandler(rec, req)

	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Errorf("expected status %d, got %d", http.StatusRequestEntityTooLarge, rec.Code)
	}
}
func TestUploadHandlerRejectsInvalidMultipartForm(t *testing.T) {
	t.Setenv("ADMIN_AUTH_TOKEN", "test-secret")

	req := httptest.NewRequest(
		http.MethodPost,
		"/api/upload",
		bytes.NewBufferString("this is not a multipart form"),
	)
	req.Header.Set("Content-Type", "multipart/form-data")
	req.Header.Set("X-Admin-Auth", "test-secret")

	rec := httptest.NewRecorder()
	UploadHandler(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected status %d, got %d", http.StatusBadRequest, rec.Code)
	}
}
