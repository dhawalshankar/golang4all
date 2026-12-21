package handler

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestIsAuthorizedAdminFailsClosedWhenUnset(t *testing.T) {
	t.Setenv("ADMIN_AUTH_TOKEN", "")

	req := httptest.NewRequest(http.MethodPost, "/api/upload", nil)
	if isAuthorizedAdmin(req) {
		t.Fatal("expected authorization to fail closed when ADMIN_AUTH_TOKEN is empty")
	}

	req.Header.Set("X-Admin-Auth", "anything")
	if isAuthorizedAdmin(req) {
		t.Fatal("expected authorization to fail closed even when header is present if ADMIN_AUTH_TOKEN is empty")
	}
}

func TestIsAuthorizedAdminValidatesToken(t *testing.T) {
	t.Setenv("ADMIN_AUTH_TOKEN", "s3cr3t-token")

	missing := httptest.NewRequest(http.MethodPost, "/api/upload", nil)
	if isAuthorizedAdmin(missing) {
		t.Fatal("expected missing header to be rejected")
	}

	wrong := httptest.NewRequest(http.MethodPost, "/api/upload", nil)
	wrong.Header.Set("X-Admin-Auth", "wrong")
	if isAuthorizedAdmin(wrong) {
		t.Fatal("expected wrong token to be rejected")
	}

	valid := httptest.NewRequest(http.MethodPost, "/api/upload", nil)
	valid.Header.Set("X-Admin-Auth", "s3cr3t-token")
	if !isAuthorizedAdmin(valid) {
		t.Fatal("expected matching token to be accepted")
	}
}
