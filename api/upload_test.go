package handler

import (
	"bytes"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"
)

func buildMultipartRequest(t *testing.T, fieldName, filename string, payload []byte) *http.Request {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile(fieldName, filename)
	if err != nil {
		t.Fatalf("create form file: %v", err)
	}
	if _, err := part.Write(payload); err != nil {
		t.Fatalf("write payload: %v", err)
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("close writer: %v", err)
	}

	req := httptest.NewRequest(http.MethodPost, "/api/upload", &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	req.Header.Set("X-Admin-Auth", "test-token")
	return req
}

func TestUploadHandlerRejectsOversizedRequest(t *testing.T) {
	t.Setenv("ADMIN_AUTH_TOKEN", "test-token")

	oversized := bytes.Repeat([]byte("a"), maxUploadBytes+1024)
	req := buildMultipartRequest(t, "image", "big.png", oversized)
	rec := httptest.NewRecorder()

	UploadHandler(rec, req)

	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("expected status %d for oversized upload, got %d (body: %s)", http.StatusRequestEntityTooLarge, rec.Code, rec.Body.String())
	}
}

func TestUploadHandlerAllowsRequestUnderLimit(t *testing.T) {
	t.Setenv("ADMIN_AUTH_TOKEN", "test-token")

	// Small valid multipart form without the "image" field should pass the
	// body-size check and fail on the missing field (400), not 413.
	small := []byte("small-payload")
	req := buildMultipartRequest(t, "other", "note.txt", small)
	rec := httptest.NewRecorder()

	UploadHandler(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected status %d for under-limit request missing image, got %d (body: %s)", http.StatusBadRequest, rec.Code, rec.Body.String())
	}
}
