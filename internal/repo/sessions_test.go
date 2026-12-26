package repo_test

import (
	"context"
	"testing"
	"time"

	"kakeibo/internal/repo"
	"kakeibo/internal/testdb"
)

// Expired sessions are deleted; live ones stay usable.
func TestDeleteExpiredSessions(t *testing.T) {
	pool := testdb.Open(t)
	store := repo.New(pool)
	ctx := context.Background()

	var userID int64
	if err := pool.QueryRow(ctx,
		`INSERT INTO users (username, password_hash) VALUES ('u', 'x') RETURNING id`).Scan(&userID); err != nil {
		t.Fatal(err)
	}
	live, err := store.CreateSession(ctx, userID, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.CreateSession(ctx, userID, -time.Hour); err != nil {
		t.Fatal(err)
	}

	n, err := store.DeleteExpiredSessions(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Errorf("deleted %d, want 1", n)
	}
	var left int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM sessions`).Scan(&left); err != nil {
		t.Fatal(err)
	}
	if left != 1 {
		t.Errorf("%d sessions left, want 1", left)
	}
	if _, err := store.GetSession(ctx, live.ID); err != nil {
		t.Errorf("live session gone: %v", err)
	}
}
