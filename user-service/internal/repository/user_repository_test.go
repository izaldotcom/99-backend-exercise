package repository

import (
	"context"
	"errors"
	"testing"
)

func setupTestRepo(t *testing.T) *SQLiteUserRepository {
	t.Helper()
	db, err := NewSQLiteDB(":memory:")
	if err != nil {
		t.Fatalf("failed to init in-memory sqlite db: %v", err)
	}
	t.Cleanup(func() {
		_ = db.Close()
	})
	return NewSQLiteUserRepository(db)
}

func TestSQLiteUserRepository_CreateAndFindByID(t *testing.T) {
	repo := setupTestRepo(t)
	ctx := context.Background()

	created, err := repo.Create(ctx, "Suresh Subramaniam", 1475820997000000)
	if err != nil {
		t.Fatalf("Create failed: %v", err)
	}
	if created.ID != 1 {
		t.Fatalf("expected ID=1, got %d", created.ID)
	}
	if created.Name != "Suresh Subramaniam" {
		t.Fatalf("unexpected name: %q", created.Name)
	}
	if created.CreatedAt != 1475820997000000 || created.UpdatedAt != 1475820997000000 {
		t.Fatalf("unexpected timestamps: created=%d updated=%d", created.CreatedAt, created.UpdatedAt)
	}

	fetched, err := repo.FindByID(ctx, created.ID)
	if err != nil {
		t.Fatalf("FindByID failed: %v", err)
	}
	if *fetched != *created {
		t.Fatalf("fetched user mismatch: got %+v, want %+v", *fetched, *created)
	}
}

func TestSQLiteUserRepository_FindByID_NotFound(t *testing.T) {
	repo := setupTestRepo(t)
	_, err := repo.FindByID(context.Background(), 999)
	if !errors.Is(err, ErrUserNotFound) {
		t.Fatalf("expected ErrUserNotFound, got %v", err)
	}
}

func TestSQLiteUserRepository_FindAll_OrderingAndPagination(t *testing.T) {
	repo := setupTestRepo(t)
	ctx := context.Background()

	empty, err := repo.FindAll(ctx, 10, 0)
	if err != nil {
		t.Fatalf("FindAll empty failed: %v", err)
	}
	if empty == nil || len(empty) != 0 {
		t.Fatalf("expected non-nil empty slice, got %#v", empty)
	}

	_, _ = repo.Create(ctx, "Alice", 1000)
	_, _ = repo.Create(ctx, "Bob", 2000)
	_, _ = repo.Create(ctx, "Charlie", 3000)

	page1, err := repo.FindAll(ctx, 2, 0)
	if err != nil {
		t.Fatalf("FindAll page 1 failed: %v", err)
	}
	if len(page1) != 2 {
		t.Fatalf("expected 2 users, got %d", len(page1))
	}
	if page1[0].Name != "Charlie" || page1[1].Name != "Bob" {
		t.Fatalf("expected DESC order [Charlie, Bob], got [%s, %s]", page1[0].Name, page1[1].Name)
	}

	page2, err := repo.FindAll(ctx, 2, 2)
	if err != nil {
		t.Fatalf("FindAll page 2 failed: %v", err)
	}
	if len(page2) != 1 || page2[0].Name != "Alice" {
		t.Fatalf("expected [Alice], got %+v", page2)
	}
}
