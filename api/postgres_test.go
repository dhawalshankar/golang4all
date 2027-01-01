package handler

import (
	"context"
	"crypto/rand"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

// postgresFixture gives each test a migrated schema and a transaction for its
// own data. Set GOLANG4ALL_TEST_DATABASE_URL to a disposable PostgreSQL database
// with CREATE SCHEMA permission. Never fall back to the application's database.
// Pass tx.Query to a handler and leave transaction cleanup to the fixture.
func postgresFixture(t *testing.T) pgx.Tx {
	t.Helper()
	url := os.Getenv("GOLANG4ALL_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("set GOLANG4ALL_TEST_DATABASE_URL to run PostgreSQL integration tests")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	conn, err := pgx.Connect(ctx, url)
	if err != nil {
		t.Fatalf("connect to test PostgreSQL: %v", err)
	}
	schema := pgx.Identifier{"fixture_" + rand.Text()}.Sanitize()
	created := false
	t.Cleanup(func() {
		// t.Context is canceled before cleanup. A failed migration may also
		// have left the session in an aborted transaction.
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if conn.PgConn().TxStatus() != 'I' {
			if _, err := conn.Exec(ctx, "ROLLBACK"); err != nil {
				t.Errorf("rollback test transaction: %v", err)
			}
		}
		if created {
			if _, err := conn.Exec(ctx, "DROP SCHEMA "+schema+" CASCADE"); err != nil {
				t.Errorf("drop test schema %s: %v", schema, err)
			}
		}
		if err := conn.Close(ctx); err != nil {
			t.Errorf("close test connection: %v", err)
		}
	})
	if _, err = conn.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatalf("create test schema: %v", err)
	}
	created = true
	if _, err = conn.Exec(ctx, "SET search_path TO "+schema); err != nil {
		t.Fatalf("set test search path: %v", err)
	}
	// Migration 002 manages its own transaction. Apply migrations in filename
	// order before beginning the transaction returned to the test.
	files, err := filepath.Glob("../migrations/*.sql")
	if err != nil || len(files) == 0 {
		t.Fatalf("expected SQL migrations in ../migrations, got %v (error: %v)", files, err)
	}
	for _, file := range files {
		sql, err := os.ReadFile(file)
		if err != nil {
			t.Fatalf("read migration %s: %v", file, err)
		}
		if _, err = conn.Exec(ctx, string(sql)); err != nil {
			t.Fatalf("apply migration %s: %v", file, err)
		}
	}
	tx, err := conn.Begin(ctx)
	if err != nil {
		t.Fatalf("begin test transaction: %v", err)
	}
	return tx
}
