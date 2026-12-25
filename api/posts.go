package handler

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"time"

	"golangforall.in/pkg/db"
)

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

// Interfaces allow API behavior to be tested without a real database.
type postRows interface {
	Next() bool
	Scan(dest ...any) error
	Err() error
	Close()
}

type postRow interface {
	Scan(dest ...any) error
}

type commandTag interface {
	RowsAffected() int64
}

type postStore interface {
	Query(ctx context.Context, sql string, args ...any) (postRows, error)
	QueryRow(ctx context.Context, sql string, args ...any) postRow
	Exec(ctx context.Context, sql string, args ...any) (commandTag, error)
}

// pgxStore adapts the Neon connection pool to postStore.
type pgxStore struct{}

func (pgxStore) Query(ctx context.Context, sql string, args ...any) (postRows, error) {
	return db.Pool.Query(ctx, sql, args...)
}

func (pgxStore) QueryRow(ctx context.Context, sql string, args ...any) postRow {
	return db.Pool.QueryRow(ctx, sql, args...)
}

func (pgxStore) Exec(ctx context.Context, sql string, args ...any) (commandTag, error) {
	return db.Pool.Exec(ctx, sql, args...)
}

// Handler is the production entry point used by the API.
func Handler(w http.ResponseWriter, r *http.Request) {
	postsHandler(pgxStore{}, db.Init)(w, r)
}

// postsHandler creates an HTTP handler with injectable database dependencies.
// Production uses pgxStore and db.Init; tests use a fake store and a no-op initializer.
func postsHandler(store postStore, initDB func(context.Context) error) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")

		switch r.Method {
		case http.MethodGet, http.MethodPost, http.MethodPut, http.MethodDelete:
		default:
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}

		if r.Method != http.MethodGet {
			token := os.Getenv("ADMIN_AUTH_TOKEN")
			if token == "" || r.Header.Get("X-Admin-Auth") != token {
				writeErr(w, http.StatusUnauthorized, "Unauthorized access")
				return
			}
		}

		var post BlogPost

		switch r.Method {
		case http.MethodPost:
			if err := json.NewDecoder(r.Body).Decode(&post); err != nil {
				writeErr(w, http.StatusBadRequest, "invalid body")
				return
			}

			if post.Title == "" || post.Slug == "" ||
				post.Content == "" || post.Section == "" {
				writeErr(w, http.StatusBadRequest,
					"title, slug, content, section are required")
				return
			}

		case http.MethodPut:
			if err := json.NewDecoder(r.Body).Decode(&post); err != nil {
				writeErr(w, http.StatusBadRequest, "invalid body")
				return
			}

			if post.ID == "" {
				writeErr(w, http.StatusBadRequest, "id is required")
				return
			}

		case http.MethodDelete:
			if r.URL.Query().Get("id") == "" {
				writeErr(w, http.StatusBadRequest, "id query param is required")
				return
			}
		}

		if initDB != nil {
			if err := initDB(r.Context()); err != nil {
				writeErr(w, http.StatusInternalServerError, "db init failed")
				return
			}
		}

		dispatchPosts(w, r, store, post)
	}
}

// dispatchPosts contains the database-dependent API behavior.
func dispatchPosts(w http.ResponseWriter, r *http.Request, store postStore, post BlogPost) {
	switch r.Method {
	case http.MethodGet:
		handleGetPosts(w, r, store)
	case http.MethodPost:
		handleCreatePost(w, r, store, post)
	case http.MethodPut:
		handleUpdatePost(w, r, store, post)
	case http.MethodDelete:
		handleDeletePost(w, r, store)
	}
}

func handleGetPosts(w http.ResponseWriter, r *http.Request, store postStore) {
	rows, err := store.Query(
		r.Context(),
		`SELECT id, title, slug, content, section, image_url, created_at, updated_at
		 FROM posts WHERE published = true ORDER BY created_at DESC`,
	)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "query failed")
		return
	}
	defer rows.Close()

	posts := make([]BlogPost, 0)

	for rows.Next() {
		var p BlogPost

		if err := rows.Scan(
			&p.ID, &p.Title, &p.Slug, &p.Content,
			&p.Section, &p.ImageURL, &p.CreatedAt, &p.UpdatedAt,
		); err != nil {
			writeErr(w, http.StatusInternalServerError, "row scan failed")
			return
		}

		posts = append(posts, p)
	}

	if err := rows.Err(); err != nil {
		writeErr(w, http.StatusInternalServerError, "row iteration failed")
		return
	}

	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(posts)
}

func handleCreatePost(w http.ResponseWriter, r *http.Request, store postStore, post BlogPost) {
	post.CreatedAt = time.Now()
	post.UpdatedAt = post.CreatedAt

	err := store.QueryRow(
		r.Context(),
		`INSERT INTO posts (title, slug, content, section, image_url, created_at, updated_at)
		 VALUES ($1, $2, $3, $4, $5, $6, $7) RETURNING id`,
		post.Title, post.Slug, post.Content, post.Section,
		post.ImageURL, post.CreatedAt, post.UpdatedAt,
	).Scan(&post.ID)

	if err != nil {
		writeErr(w, http.StatusInternalServerError, "insert failed (slug may already exist)")
		return
	}

	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(post)
}

func handleUpdatePost(w http.ResponseWriter, r *http.Request, store postStore, post BlogPost) {
	post.UpdatedAt = time.Now()

	tag, err := store.Exec(
		r.Context(),
		`UPDATE posts SET title=$1, content=$2, section=$3, image_url=$4, updated_at=$5
		 WHERE id=$6`,
		post.Title, post.Content, post.Section,
		post.ImageURL, post.UpdatedAt, post.ID,
	)

	if err != nil {
		writeErr(w, http.StatusInternalServerError, "update failed")
		return
	}

	if tag.RowsAffected() == 0 {
		writeErr(w, http.StatusNotFound, "post not found")
		return
	}

	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(post)
}

func handleDeletePost(w http.ResponseWriter, r *http.Request, store postStore) {
	id := r.URL.Query().Get("id")

	tag, err := store.Exec(
		r.Context(),
		`DELETE FROM posts WHERE id=$1`,
		id,
	)

	if err != nil {
		writeErr(w, http.StatusInternalServerError, "delete failed")
		return
	}

	if tag.RowsAffected() == 0 {
		writeErr(w, http.StatusNotFound, "post not found")
		return
	}

	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]string{
		"status": "deleted",
		"id":     id,
	})
}

func writeErr(w http.ResponseWriter, code int, msg string) {
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(map[string]string{
		"error": msg,
	})
}
