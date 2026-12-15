// Package testdb gives tests a freshly migrated PostgreSQL database.
//
// Set KAKEIBO_TEST_DATABASE_URL to a server the tests may create and drop
// databases on, for example
//
//	postgres://kakeibo:kakeibo@localhost:5432/kakeibo?sslmode=disable
//
// Without it, tests that need a database are skipped.
package testdb

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	_ "github.com/jackc/pgx/v5/stdlib" // database/sql driver for the goose migrations

	"kakeibo/internal/db"
)

const envVar = "KAKEIBO_TEST_DATABASE_URL"

var unsafeChars = regexp.MustCompile(`[^a-z0-9_]`)

// Open creates an empty database named after the test, runs every migration on
// it, and drops it again when the test ends. Each test gets its own database,
// so tests in different packages can run at the same time.
func Open(t *testing.T) *pgxpool.Pool {
	t.Helper()
	base := os.Getenv(envVar)
	if base == "" {
		t.Skipf("%s not set; skipping a test that needs PostgreSQL", envVar)
	}
	ctx := context.Background()

	name := "kakeibo_test_" + unsafeChars.ReplaceAllString(strings.ToLower(t.Name()), "_")
	if len(name) > 63 {
		name = name[:63]
	}

	admin, err := pgx.Connect(ctx, base)
	if err != nil {
		t.Fatalf("connect to %s: %v", envVar, err)
	}
	ident := pgx.Identifier{name}.Sanitize()
	// nosemgrep: go.lang.security.audit.sqli.pgx-sqli.pgx-sqli -- DDL takes no parameters; ident is [a-z0-9_] from the test name, quoted by pgx.Identifier
	if _, err := admin.Exec(ctx, "DROP DATABASE IF EXISTS "+ident+" WITH (FORCE)"); err != nil {
		t.Fatalf("drop test database: %v", err)
	}
	// nosemgrep: go.lang.security.audit.sqli.pgx-sqli.pgx-sqli -- DDL takes no parameters; ident is [a-z0-9_] from the test name, quoted by pgx.Identifier
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+ident); err != nil {
		t.Fatalf("create test database: %v", err)
	}

	u, err := url.Parse(base)
	if err != nil {
		t.Fatalf("parse %s: %v", envVar, err)
	}
	u.Path = "/" + name
	dsn := u.String()

	if err := db.RunMigrations(dsn); err != nil {
		t.Fatalf("migrations: %v", err)
	}
	pool, err := db.NewPool(ctx, dsn)
	if err != nil {
		t.Fatalf("pool: %v", err)
	}
	t.Cleanup(func() {
		pool.Close()
		// nosemgrep: go.lang.security.audit.sqli.pgx-sqli.pgx-sqli -- DDL takes no parameters; ident is [a-z0-9_] from the test name, quoted by pgx.Identifier
		_, _ = admin.Exec(ctx, "DROP DATABASE IF EXISTS "+ident+" WITH (FORCE)")
		_ = admin.Close(ctx)
	})
	return pool
}

// MustExec runs a statement and fails the test on error.
func MustExec(t *testing.T, pool *pgxpool.Pool, sql string, args ...any) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), sql, args...); err != nil {
		t.Fatal(fmt.Errorf("%s: %w", sql, err))
	}
}
