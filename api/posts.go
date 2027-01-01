// /api/posts — GET is public, POST/PUT/DELETE require the admin token
// (PRD §3.2, §6 decisions log).
package handler

import (
	"bytes"
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"golangforall.in/pkg/db"
)

func isAuthorizedAdmin(r *http.Request) bool {
	expected := os.Getenv("ADMIN_AUTH_TOKEN")
	if expected == "" {
		return false
	}
	provided := r.Header.Get("X-Admin-Auth")
	return subtle.ConstantTimeCompare([]byte(provided), []byte(expected)) == 1
}

var allowedPostSections = map[string]struct{}{
	// Sections presented by the admin UI.
	"fundamentals":  {},
	"backend":       {},
	"systems":       {},
	"projects":      {},
	"now":           {},
	"meetups":       {},
	"announcements": {},
	// Legacy section keys kept valid by migrations/002 for existing rows.
	"tutorials":  {},
	"india-tech": {},
	"jobs":       {},
	"news":       {},
}

func isAllowedPostSection(section string) bool {
	_, ok := allowedPostSections[section]
	return ok
}

type BlogPost struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	Slug      string    `json:"slug"`
	Content   string    `json:"content"`
	Section   string    `json:"section"`
	ImageURL  string    `json:"imageUrl"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

func Handler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	var options publicPostsOptions
	if r.Method == http.MethodGet {
		var err error
		options, err = parsePublicPostsOptions(r.URL.RawQuery)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
	}

	if err := db.Init(r.Context()); err != nil {
		log.Printf("api/posts: db init failed: %v", err)
		writeErr(w, http.StatusInternalServerError, "db init failed")
		return
	}

	if r.Method != http.MethodGet && !isAuthorizedAdmin(r) {
		writeErr(w, http.StatusUnauthorized, "Unauthorized access")
		return
	}

	switch r.Method {
	case http.MethodGet:
		if options.paginated || options.search != "" {
			handleFilteredPosts(w, r, options, db.Pool.Query)
		} else {
			handleGetPosts(w, r, db.Pool.Query)
		}
	case http.MethodPost:
		handleCreatePost(w, r)
	case http.MethodPut:
		handleUpdatePost(w, r, db.Pool.QueryRow)
	case http.MethodDelete:
		handleDeletePost(w, r)
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func handleGetPosts(w http.ResponseWriter, r *http.Request, query func(context.Context, string, ...any) (pgx.Rows, error)) {
	rows, err := query(r.Context(),
		`SELECT id, title, slug, content, section, image_url, created_at, updated_at
		 FROM posts WHERE published = true ORDER BY created_at DESC`)
	if err != nil {
		log.Printf("api/posts: query failed: %v", err)
		writeErr(w, http.StatusInternalServerError, "query failed")
		return
	}
	defer rows.Close()

	var posts []BlogPost
	for rows.Next() {
		var p BlogPost
		if err := rows.Scan(&p.ID, &p.Title, &p.Slug, &p.Content, &p.Section, &p.ImageURL, &p.CreatedAt, &p.UpdatedAt); err != nil {
			log.Printf("api/posts: row scan failed: %v", err)
			writeErr(w, http.StatusInternalServerError, "row scan failed")
			return
		}
		posts = append(posts, p)
	}
	if err := rows.Err(); err != nil {
		writeErr(w, http.StatusInternalServerError, "row iteration failed")
		return
	}

	w.Header().Set("Cache-Control", publicPostsCacheControl)
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(posts)
}

// maxPostBodyBytes limits the complete JSON request (Markdown and metadata) to 1 MiB.
const maxPostBodyBytes = 1 << 20

func decodePost(w http.ResponseWriter, r *http.Request, post *BlogPost) bool {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxPostBodyBytes))
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			writeErr(w, http.StatusRequestEntityTooLarge, "request body exceeds 1 MB limit")
		} else {
			writeErr(w, http.StatusBadRequest, "invalid body")
		}
		return false
	}
	if err := json.NewDecoder(bytes.NewReader(body)).Decode(post); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid body")
		return false
	}
	return true
}

func handleCreatePost(w http.ResponseWriter, r *http.Request) {
	handleCreatePostWithQueryRow(w, r, db.Pool.QueryRow)
}

func handleCreatePostWithQueryRow(
	w http.ResponseWriter,
	r *http.Request,
	queryRow func(context.Context, string, ...any) pgx.Row,
) {
	var post BlogPost
	if !decodePost(w, r, &post) {
		return
	}

	if post.Title == "" || post.Slug == "" || post.Content == "" || post.Section == "" {
		writeErr(w, http.StatusBadRequest, "title, slug, content, section are required")
		return
	}
	if !isAllowedPostSection(post.Section) {
		writeErr(w, http.StatusBadRequest, "section is not supported")
		return
	}

	post.CreatedAt = time.Now()
	post.UpdatedAt = post.CreatedAt

	err := queryRow(r.Context(),
		`INSERT INTO posts (title, slug, content, section, image_url, created_at, updated_at)
		 VALUES ($1, $2, $3, $4, $5, $6, $7) RETURNING id`,
		post.Title, post.Slug, post.Content, post.Section, post.ImageURL, post.CreatedAt, post.UpdatedAt,
	).Scan(&post.ID)

	if err != nil {
		log.Printf("api/posts: insert failed: %v", err)
		writeErr(w, http.StatusInternalServerError, "insert failed (slug may already exist)")
		return
	}

	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(post)
}

func handleUpdatePost(w http.ResponseWriter, r *http.Request, queryRow func(context.Context, string, ...any) pgx.Row) {
	var post BlogPost
	if !decodePost(w, r, &post) {
		return
	}
	if post.ID == "" {
		writeErr(w, http.StatusBadRequest, "id is required")
		return
	}
	if post.Section != "" && !isAllowedPostSection(post.Section) {
		writeErr(w, http.StatusBadRequest, "section is not supported")
		return
	}
	post.UpdatedAt = time.Now()

	// Preserve the stored slug for clients that omit it, and return the value that was saved.
	err := queryRow(r.Context(),
		`UPDATE posts SET title=$1, content=$2, section=$3, image_url=$4, updated_at=$5,
		 slug=COALESCE(NULLIF($6, ''), slug) WHERE id=$7 RETURNING slug`,
		post.Title, post.Content, post.Section, post.ImageURL, post.UpdatedAt, post.Slug, post.ID,
	).Scan(&post.Slug)
	if err != nil {
		var pgErr *pgconn.PgError
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			writeErr(w, http.StatusNotFound, "post not found")
		case errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "posts_slug_key":
			writeErr(w, http.StatusConflict, "slug is already in use")
		default:
			log.Printf("api/posts: update failed: %v", err)
			writeErr(w, http.StatusInternalServerError, "update failed")
		}
		return
	}

	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(post)
}

func handleDeletePost(w http.ResponseWriter, r *http.Request) {
	handleDeletePostWithExec(w, r, db.Pool.Exec)
}

func handleDeletePostWithExec(
	w http.ResponseWriter,
	r *http.Request,
	exec func(context.Context, string, ...any) (pgconn.CommandTag, error),
) {
	id := r.URL.Query().Get("id")
	if id == "" {
		writeErr(w, http.StatusBadRequest, "id query param is required")
		return
	}

	tag, err := exec(r.Context(), `DELETE FROM posts WHERE id=$1`, id)
	if err != nil {
		log.Printf("api/posts: delete failed: %v", err)
		writeErr(w, http.StatusInternalServerError, "delete failed")
		return
	}
	if tag.RowsAffected() == 0 {
		writeErr(w, http.StatusNotFound, "post not found")
		return
	}

	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]string{"status": "deleted", "id": id})
}

func writeErr(w http.ResponseWriter, code int, msg string) {
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(map[string]string{"error": msg})
}

const (
	publicPostsCacheControl = "public, max-age=0, s-maxage=30, stale-while-revalidate=60"
	defaultPostsLimit       = 20
	maxPostsLimit           = 100
	maxPostsOffset          = 1000000
	maxPostsSearchBytes     = 200
)

type publicPostsOptions struct {
	paginated bool
	limit     int
	offset    int
	search    string
}

func parsePublicPostsOptions(rawQuery string) (publicPostsOptions, error) {
	options := publicPostsOptions{limit: defaultPostsLimit}
	values, err := url.ParseQuery(rawQuery)
	if err != nil {
		return options, errors.New("invalid query parameters")
	}
	if limit, present := values["limit"]; present {
		options.paginated = true
		if len(limit) != 1 {
			return options, errors.New("limit must be an integer from 1 to 100")
		}
		options.limit, err = strconv.Atoi(limit[0])
		if err != nil || options.limit < 1 || options.limit > maxPostsLimit {
			return options, errors.New("limit must be an integer from 1 to 100")
		}
	}
	if offset, present := values["offset"]; present {
		options.paginated = true
		if len(offset) != 1 {
			return options, errors.New("offset must be an integer from 0 to 1000000")
		}
		options.offset, err = strconv.Atoi(offset[0])
		if err != nil || options.offset < 0 || options.offset > maxPostsOffset {
			return options, errors.New("offset must be an integer from 0 to 1000000")
		}
	}
	if search, present := values["q"]; present {
		if len(search) != 1 || !utf8.ValidString(search[0]) || strings.ContainsRune(search[0], '\x00') {
			return options, errors.New("q must be a single UTF-8 string without NUL bytes")
		}
		options.search = strings.TrimSpace(search[0])
		if len(options.search) > maxPostsSearchBytes {
			return options, errors.New("q must be at most 200 bytes")
		}
	}
	return options, nil
}

type publicPostsPage struct {
	Posts      []BlogPost `json:"posts"`
	Limit      int        `json:"limit"`
	Offset     int        `json:"offset"`
	HasMore    bool       `json:"hasMore"`
	NextOffset *int       `json:"nextOffset"`
}

func handleFilteredPosts(w http.ResponseWriter, r *http.Request, options publicPostsOptions, query func(context.Context, string, ...any) (pgx.Rows, error)) {
	// Match the search literally (including SQL wildcard characters) across all three fields.
	// The ID tie-breaker keeps pagination deterministic when creation times are identical.
	sql := `SELECT id, title, slug, content, section, COALESCE(image_url, ''), created_at, updated_at
	 FROM posts WHERE published = true AND ($1::text = '' OR
	 strpos(lower(title), lower($1::text)) > 0 OR
	 strpos(lower(content), lower($1::text)) > 0 OR
	 strpos(lower(section), lower($1::text)) > 0)
	 ORDER BY created_at DESC, id DESC`
	args := []any{options.search}
	if options.paginated {
		// Request one extra row to determine whether a next page exists without a COUNT query.
		sql += " LIMIT $2 OFFSET $3"
		args = append(args, options.limit+1, options.offset)
	}
	rows, err := query(r.Context(), sql, args...)
	if err != nil {
		log.Printf("api/posts: filtered query failed: %v", err)
		writeErr(w, http.StatusInternalServerError, "query failed")
		return
	}
	defer rows.Close()

	var posts []BlogPost
	for rows.Next() {
		var p BlogPost
		if err := rows.Scan(&p.ID, &p.Title, &p.Slug, &p.Content, &p.Section, &p.ImageURL, &p.CreatedAt, &p.UpdatedAt); err != nil {
			log.Printf("api/posts: filtered row scan failed: %v", err)
			writeErr(w, http.StatusInternalServerError, "row scan failed")
			return
		}
		posts = append(posts, p)
	}
	if err := rows.Err(); err != nil {
		log.Printf("api/posts: filtered row iteration failed: %v", err)
		writeErr(w, http.StatusInternalServerError, "row iteration failed")
		return
	}

	w.Header().Set("Cache-Control", publicPostsCacheControl)
	w.WriteHeader(http.StatusOK)
	if !options.paginated {
		// Search alone retains the legacy unpaged response shape.
		json.NewEncoder(w).Encode(posts)
		return
	}
	page := publicPostsPage{Posts: posts, Limit: options.limit, Offset: options.offset}
	if page.Posts == nil {
		page.Posts = []BlogPost{}
	}
	if len(posts) > options.limit {
		page.Posts = posts[:options.limit]
		page.HasMore = true
		if next := options.offset + options.limit; next <= maxPostsOffset {
			page.NextOffset = &next
		}
	}
	json.NewEncoder(w).Encode(page)
}
