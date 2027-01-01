// /api/upload — admin-token gated, streams images to Cloudinary
// (PRD §2.2, §6 decisions log).
package handler

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/cloudinary/cloudinary-go/v2"
	"github.com/cloudinary/cloudinary-go/v2/api/uploader"
)

// maxUploadBytes caps the total multipart request body size at 5 MiB.
const maxUploadBytes = 5 << 20

type UploadResponse struct {
	URL string `json:"url"`
}

func UploadHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}

	if !isAuthorizedAdmin(r) {
		writeErr(w, http.StatusUnauthorized, "Unauthorized access")
		return
	}

	// Enforce a hard 5 MiB request body limit before parsing multipart data.
	r.Body = http.MaxBytesReader(w, r.Body, maxUploadBytes)
	if err := r.ParseMultipartForm(maxUploadBytes); err != nil {
		var maxBytesErr *http.MaxBytesError
		if errors.As(err, &maxBytesErr) {
			writeErr(w, http.StatusRequestEntityTooLarge, "request body exceeds 5 MB limit")
			return
		}
		writeErr(w, http.StatusBadRequest, "invalid multipart form")
		return
	}
	file, header, err := r.FormFile("image")
	if err != nil {
		writeErr(w, http.StatusBadRequest, "missing 'image' field")
		return
	}
	defer file.Close()

	if err := validateUploadImage(file, header.Filename, header.Header.Get("Content-Type")); err != nil {
		if errors.Is(err, errUnsupportedImage) {
			writeErr(w, http.StatusUnsupportedMediaType, "unsupported or mismatched image type")
		} else {
			writeErr(w, http.StatusBadRequest, "could not read image")
		}
		return
	}

	cloudName := strings.TrimSpace(os.Getenv("CLOUDINARY_CLOUD_NAME"))
	apiKey := strings.TrimSpace(os.Getenv("CLOUDINARY_API_KEY"))
	apiSecret := strings.TrimSpace(os.Getenv("CLOUDINARY_API_SECRET"))
	if cloudName == "" || apiKey == "" || apiSecret == "" {
		writeErr(w, http.StatusServiceUnavailable, "image storage is not configured")
		return
	}
	cld, err := cloudinary.NewFromParams(cloudName, apiKey, apiSecret)
	if err != nil {
		log.Printf("api/upload: storage client init failed: %v", err)
		writeErr(w, http.StatusInternalServerError, "storage client init failed")
		return
	}

	result, err := cld.Upload.Upload(context.Background(), file, uploader.UploadParams{
		Folder: "golangforall-posts",
	})
	if err != nil {
		log.Printf("api/upload: upload to storage failed: %v", err)
		writeErr(w, http.StatusInternalServerError, "upload to storage failed")
		return
	}

	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(UploadResponse{URL: result.SecureURL})
}

var errUnsupportedImage = errors.New("unsupported image type")

// validateUploadImage sniffs bytes independently of the supplied name and MIME
// type. A generic multipart Content-Type is allowed, but explicit types must
// match the detected JPEG, PNG, GIF, or WebP signature.
func validateUploadImage(file io.ReadSeeker, filename, declaredType string) error {
	var prefix [512]byte
	n, err := io.ReadFull(file, prefix[:])
	if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
		return err
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return err
	}

	detected := http.DetectContentType(prefix[:n])
	extensions := map[string]string{
		".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".png": "image/png",
		".gif": "image/gif", ".webp": "image/webp",
	}
	expected, ok := extensions[strings.ToLower(filepath.Ext(filename))]
	if !ok || detected != expected {
		return errUnsupportedImage
	}
	if declaredType != "" {
		mediaType, _, err := mime.ParseMediaType(declaredType)
		if err != nil || (mediaType != "application/octet-stream" && mediaType != detected) {
			return errUnsupportedImage
		}
	}
	return nil
}
