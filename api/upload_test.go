package handler

import (
	"bytes"
	"encoding/json"
	"errors"
	"image"
	"image/gif"
	"image/jpeg"
	"image/png"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type roundTripperFunc func(*http.Request) (*http.Response, error)

func (f roundTripperFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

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

func TestUploadRejectsDisguisedImages(t *testing.T) {
	t.Setenv("ADMIN_AUTH_TOKEN", "test-token")
	for _, name := range []string{"test.png", "test.exe", "test.svg"} {
		t.Run(name, func(t *testing.T) {
			req := buildMultipartRequest(t, "image", name, []byte("not an image"))
			rec := httptest.NewRecorder()
			UploadHandler(rec, req)
			if rec.Code != http.StatusUnsupportedMediaType {
				t.Fatalf("expected 415, got %d: %s", rec.Code, rec.Body.String())
			}
		})
	}
}

func TestUploadHandlerUploadsValidImage(t *testing.T) {
	t.Setenv("ADMIN_AUTH_TOKEN", "test-token")
	t.Setenv("CLOUDINARY_CLOUD_NAME", "synthetic")
	t.Setenv("CLOUDINARY_API_KEY", "synthetic-key")
	t.Setenv("CLOUDINARY_API_SECRET", "synthetic-secret")

	var data bytes.Buffer
	if err := png.Encode(&data, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}

	defaultTransport := http.DefaultTransport
	http.DefaultTransport = roundTripperFunc(func(req *http.Request) (*http.Response, error) {
		if req.URL.Host != "api.cloudinary.com" || req.URL.Path != "/v1_1/synthetic/auto/upload" {
			t.Errorf("unexpected storage request URL: %s", req.URL)
		}
		body, err := io.ReadAll(req.Body)
		if err != nil {
			t.Errorf("read storage request body: %v", err)
		}
		if !bytes.Contains(body, []byte("golangforall-posts")) || !bytes.Contains(body, data.Bytes()) {
			t.Error("storage request did not contain the upload folder and valid image")
		}
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     make(http.Header),
			Body:       io.NopCloser(strings.NewReader(`{"secure_url":"https://images.example.test/post.png"}`)),
			Request:    req,
		}, nil
	})
	t.Cleanup(func() { http.DefaultTransport = defaultTransport })

	req := buildMultipartRequest(t, "image", "example.png", data.Bytes())
	rec := httptest.NewRecorder()
	UploadHandler(rec, req)

	var response UploadResponse
	if err := json.NewDecoder(rec.Body).Decode(&response); err != nil {
		t.Fatalf("decode upload response: %v", err)
	}
	if rec.Code != http.StatusOK || response.URL != "https://images.example.test/post.png" {
		t.Fatalf("expected successful upload response, got status %d and URL %q: %s", rec.Code, response.URL, rec.Body.String())
	}
}

func TestValidateUploadImageSignatures(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	var pngData, jpegData, gifData bytes.Buffer
	if err := png.Encode(&pngData, img); err != nil {
		t.Fatal(err)
	}
	if err := jpeg.Encode(&jpegData, img, nil); err != nil {
		t.Fatal(err)
	}
	if err := gif.Encode(&gifData, img, nil); err != nil {
		t.Fatal(err)
	}
	// Minimal RIFF/WebP signature; the validator checks signatures, not image decoding.
	webpHeader := []byte("RIFF\x12\x00\x00\x00WEBPVP8 ")

	for _, tc := range []struct {
		name, mime string
		data       []byte
		valid      bool
	}{
		{"photo.PNG", "image/png", pngData.Bytes(), true},
		{"photo.jpg", "image/jpeg", jpegData.Bytes(), true},
		{"photo.gif", "application/octet-stream", gifData.Bytes(), true},
		{"photo.webp", "image/webp", webpHeader, true},
		{"photo.png", "image/png", jpegData.Bytes(), false},
		{"photo.jpg", "image/png", jpegData.Bytes(), false},
		{"photo.jpeg", "", []byte(""), false},
		{"photo.svg", "image/svg+xml", []byte("<svg/>"), false},
	} {
		t.Run(tc.name+"/"+tc.mime, func(t *testing.T) {
			reader := bytes.NewReader(tc.data)
			err := validateUploadImage(reader, tc.name, tc.mime)
			if tc.valid {
				if err != nil {
					t.Fatalf("valid signature rejected: %v", err)
				}
				remaining, err := io.ReadAll(reader)
				if err != nil || !bytes.Equal(remaining, tc.data) {
					t.Fatalf("image stream was not rewound: %v", err)
				}
			} else if !errors.Is(err, errUnsupportedImage) {
				t.Fatalf("expected unsupported image, got %v", err)
			}
		})
	}
}

func TestUploadHandlerRejectsMissingStorageConfiguration(t *testing.T) {
	var data bytes.Buffer
	if err := png.Encode(&data, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	for _, missing := range []string{"CLOUDINARY_CLOUD_NAME", "CLOUDINARY_API_KEY", "CLOUDINARY_API_SECRET"} {
		t.Run(missing, func(t *testing.T) {
			t.Setenv("ADMIN_AUTH_TOKEN", "test-token")
			t.Setenv("CLOUDINARY_CLOUD_NAME", "synthetic")
			t.Setenv("CLOUDINARY_API_KEY", "synthetic-key")
			t.Setenv("CLOUDINARY_API_SECRET", "synthetic-secret")
			t.Setenv(missing, "  ")

			req := buildMultipartRequest(t, "image", "example.png", data.Bytes())
			rec := httptest.NewRecorder()
			UploadHandler(rec, req)
			if rec.Code != http.StatusServiceUnavailable {
				t.Fatalf("expected status 503, got %d: %s", rec.Code, rec.Body.String())
			}
			if rec.Body.String() != "{\"error\":\"image storage is not configured\"}\n" {
				t.Fatalf("unexpected response: %s", rec.Body.String())
			}
		})
	}
}

func TestUploadHandlerRejectsInvalidMultipartForm(t *testing.T) {
	t.Setenv("ADMIN_AUTH_TOKEN", "test-token")

	req := httptest.NewRequest(
		http.MethodPost,
		"/api/upload",
		strings.NewReader("this is not a valid multipart form"),
	)
	req.Header.Set("Content-Type", "multipart/form-data; boundary=invalid")
	req.Header.Set("X-Admin-Auth", "test-token")

	rec := httptest.NewRecorder()
	UploadHandler(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected status 400, got %d: %s", rec.Code, rec.Body.String())
	}

	var response struct {
		Error string `json:"error"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&response); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if response.Error != "invalid multipart form" {
		t.Fatalf("expected invalid multipart form error, got %q", response.Error)
	}
}
