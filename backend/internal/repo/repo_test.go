package repo_test

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"btw-memo/backend/internal/db"
	"btw-memo/backend/internal/repo"
)

func TestNewUserRepo_Validation(t *testing.T) {
	validUserID := uuid.MustParse("01900000-0000-7000-8000-000000000001")

	if _, err := repo.NewUserRepo(nil, validUserID); err == nil {
		t.Fatal("NewUserRepo(nil, validUserID) expected error, got nil")
	}
	if _, err := repo.NewUserRepo(&pgxpool.Pool{}, uuid.Nil); err == nil {
		t.Fatal("NewUserRepo(pool, uuid.Nil) expected error, got nil")
	}
}

func openTestPool(t *testing.T) *pgxpool.Pool {
	t.Helper()

	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set; skipping PostgreSQL repo integration test")
	}

	pool, err := db.Open(t.Context(), dsn)
	if err != nil {
		t.Fatalf("db.Open failed: %v", err)
	}
	t.Cleanup(pool.Close)

	if _, err := db.MigrateUp(t.Context(), pool); err != nil {
		t.Fatalf("db.MigrateUp failed: %v", err)
	}

	return pool
}

func newTestUserRepo(t *testing.T, pool *pgxpool.Pool) *repo.UserRepo {
	t.Helper()

	userID, err := uuid.NewV7()
	if err != nil {
		t.Fatalf("uuid.NewV7 failed: %v", err)
	}

	r, err := repo.NewUserRepo(pool, userID)
	if err != nil {
		t.Fatalf("NewUserRepo failed: %v", err)
	}

	t.Cleanup(func() {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_, _ = pool.Exec(cleanupCtx, "DELETE FROM users WHERE id = $1", userID)
	})

	if err := r.EnsureUser(t.Context()); err != nil {
		t.Fatalf("EnsureUser failed: %v", err)
	}
	// Verify idempotency.
	if err := r.EnsureUser(t.Context()); err != nil {
		t.Fatalf("second EnsureUser failed: %v", err)
	}

	return r
}

func TestUserRepo_CreateGetListPages(t *testing.T) {
	pool := openTestPool(t)
	userRepo := newTestUserRepo(t, pool)
	ctx := t.Context()

	// Empty list returns non-nil slice.
	initial, err := userRepo.ListPages(ctx)
	if err != nil {
		t.Fatalf("ListPages (empty) failed: %v", err)
	}
	if initial == nil || len(initial) != 0 {
		t.Fatalf("expected empty non-nil slice, got %#v", initial)
	}

	p1, err := userRepo.CreatePage(ctx)
	if err != nil {
		t.Fatalf("CreatePage p1 failed: %v", err)
	}
	if p1.ID.Version() != 7 {
		t.Fatalf("p1.ID version = %d, want 7", p1.ID.Version())
	}
	if len(p1.Blocks) != 1 {
		t.Fatalf("p1 initial blocks len = %d, want 1", len(p1.Blocks))
	}
	if p1.Blocks[0].ID.Version() != 7 || p1.Blocks[0].Position != 0 || p1.Blocks[0].Text != "" {
		t.Fatalf("unexpected initial block: %+v", p1.Blocks[0])
	}

	// Update p1 first block with multiline long text (>200 chars) to verify title_line extraction.
	longFirstLine := strings.Repeat("あ", 220)
	b0ID := p1.Blocks[0].ID
	if _, err := userRepo.SyncPageBlocks(ctx, p1.ID, []repo.BlockSyncInput{
		{ID: &b0ID, Position: 0, Text: longFirstLine + "\nsecond line"},
	}); err != nil {
		t.Fatalf("SyncPageBlocks p1 failed: %v", err)
	}

	time.Sleep(15 * time.Millisecond)

	p2, err := userRepo.CreatePage(ctx)
	if err != nil {
		t.Fatalf("CreatePage p2 failed: %v", err)
	}
	p2b0 := p2.Blocks[0].ID
	if _, err := userRepo.SyncPageBlocks(ctx, p2.ID, []repo.BlockSyncInput{
		{ID: &p2b0, Position: 0, Text: "Second Page Title\nbody"},
	}); err != nil {
		t.Fatalf("SyncPageBlocks p2 failed: %v", err)
	}

	// Pin p1 directly in DB to verify pinned DESC ordering takes precedence over updated_at DESC.
	if _, err := pool.Exec(ctx, "UPDATE pages SET pinned = TRUE WHERE user_id = $1 AND id = $2", userRepo.UserID(), p1.ID); err != nil {
		t.Fatalf("pin p1 failed: %v", err)
	}

	pages, err := userRepo.ListPages(ctx)
	if err != nil {
		t.Fatalf("ListPages failed: %v", err)
	}
	if len(pages) != 2 {
		t.Fatalf("ListPages len = %d, want 2", len(pages))
	}
	if pages[0].ID != p1.ID || !pages[0].Pinned {
		t.Fatalf("expected pinned p1 first, got %+v", pages[0])
	}
	if gotRunes := len([]rune(pages[0].TitleLine)); gotRunes != 200 {
		t.Fatalf("p1 TitleLine rune len = %d, want 200", gotRunes)
	}
	if pages[1].ID != p2.ID || pages[1].TitleLine != "Second Page Title" {
		t.Fatalf("expected p2 second with first line title, got %+v", pages[1])
	}

	gotP2, err := userRepo.GetPage(ctx, p2.ID)
	if err != nil {
		t.Fatalf("GetPage p2 failed: %v", err)
	}
	if gotP2.ID != p2.ID || len(gotP2.Blocks) != 1 || gotP2.Blocks[0].Text != "Second Page Title\nbody" {
		t.Fatalf("unexpected GetPage result: %+v", gotP2)
	}
}

func TestUserRepo_TenantIsolation(t *testing.T) {
	pool := openTestPool(t)
	userA := newTestUserRepo(t, pool)
	userB := newTestUserRepo(t, pool)
	ctx := t.Context()

	pageA, err := userA.CreatePage(ctx)
	if err != nil {
		t.Fatalf("userA.CreatePage failed: %v", err)
	}

	// User B cannot list, get, or update User A's page.
	listB, err := userB.ListPages(ctx)
	if err != nil {
		t.Fatalf("userB.ListPages failed: %v", err)
	}
	if len(listB) != 0 {
		t.Fatalf("userB saw %d pages, want 0", len(listB))
	}

	if _, err := userB.GetPage(ctx, pageA.ID); !errors.Is(err, repo.ErrNotFound) {
		t.Fatalf("userB.GetPage(pageA) err = %v, want ErrNotFound", err)
	}

	if _, err := userB.SyncPageBlocks(ctx, pageA.ID, []repo.BlockSyncInput{
		{ID: nil, Position: 0, Text: "tampered"},
	}); !errors.Is(err, repo.ErrNotFound) {
		t.Fatalf("userB.SyncPageBlocks(pageA) err = %v, want ErrNotFound", err)
	}

	// Nonexistent page ID also returns ErrNotFound.
	missingID, _ := uuid.NewV7()
	if _, err := userA.GetPage(ctx, missingID); !errors.Is(err, repo.ErrNotFound) {
		t.Fatalf("GetPage(missing) err = %v, want ErrNotFound", err)
	}
}

func TestUserRepo_SyncPageBlocks_DiffPreservesIDsAndOrder(t *testing.T) {
	pool := openTestPool(t)
	userRepo := newTestUserRepo(t, pool)
	ctx := t.Context()

	page, err := userRepo.CreatePage(ctx)
	if err != nil {
		t.Fatalf("CreatePage failed: %v", err)
	}
	b0ID := page.Blocks[0].ID

	// Step 1: Update b0 and insert two new blocks (b1, b2) with server-side UUIDv7.
	synced1, err := userRepo.SyncPageBlocks(ctx, page.ID, []repo.BlockSyncInput{
		{ID: &b0ID, Position: 0, Text: "block-0"},
		{ID: nil, Position: 1, Text: "block-1"},
		{ID: nil, Position: 2, Text: "block-2"},
	})
	if err != nil {
		t.Fatalf("SyncPageBlocks step 1 failed: %v", err)
	}
	if len(synced1.Blocks) != 3 {
		t.Fatalf("step 1 blocks len = %d, want 3", len(synced1.Blocks))
	}
	if synced1.Blocks[0].ID != b0ID {
		t.Fatalf("b0 ID changed: got %s, want %s", synced1.Blocks[0].ID, b0ID)
	}
	b1ID := synced1.Blocks[1].ID
	b2ID := synced1.Blocks[2].ID
	if b1ID.Version() != 7 || b2ID.Version() != 7 {
		t.Fatalf("new block IDs should be UUIDv7: b1=%d b2=%d", b1ID.Version(), b2ID.Version())
	}
	b2UpdatedBefore := synced1.Blocks[2].UpdatedAt
	pageUpdatedBefore := synced1.UpdatedAt

	time.Sleep(15 * time.Millisecond)

	// Step 2: Swap b0 <-> b1 (exercises DEFERRED position constraint), keep b2 unchanged.
	synced2, err := userRepo.SyncPageBlocks(ctx, page.ID, []repo.BlockSyncInput{
		{ID: &b1ID, Position: 0, Text: "block-1"},
		{ID: &b0ID, Position: 1, Text: "block-0 edited"},
		{ID: &b2ID, Position: 2, Text: "block-2"},
	})
	if err != nil {
		t.Fatalf("SyncPageBlocks step 2 (swap) failed: %v", err)
	}
	if len(synced2.Blocks) != 3 {
		t.Fatalf("step 2 blocks len = %d, want 3", len(synced2.Blocks))
	}
	if synced2.Blocks[0].ID != b1ID || synced2.Blocks[1].ID != b0ID || synced2.Blocks[2].ID != b2ID {
		t.Fatalf("unexpected block ID order after swap: %+v", synced2.Blocks)
	}
	if !synced2.Blocks[2].UpdatedAt.Equal(b2UpdatedBefore) {
		t.Fatalf("unchanged block b2 updated_at changed: before=%v after=%v", b2UpdatedBefore, synced2.Blocks[2].UpdatedAt)
	}
	if !synced2.UpdatedAt.After(pageUpdatedBefore) {
		t.Fatalf("page updated_at did not advance: before=%v after=%v", pageUpdatedBefore, synced2.UpdatedAt)
	}

	// Step 3: Delete b0 and b2 (exercises []uuid.UUID ANY($3::uuid[])), keep b1 and append b3.
	synced3, err := userRepo.SyncPageBlocks(ctx, page.ID, []repo.BlockSyncInput{
		{ID: &b1ID, Position: 0, Text: "block-1"},
		{ID: nil, Position: 1, Text: "block-3"},
	})
	if err != nil {
		t.Fatalf("SyncPageBlocks step 3 (delete+insert) failed: %v", err)
	}
	if len(synced3.Blocks) != 2 {
		t.Fatalf("step 3 blocks len = %d, want 2", len(synced3.Blocks))
	}
	if synced3.Blocks[0].ID != b1ID || synced3.Blocks[0].Position != 0 {
		t.Fatalf("expected b1 preserved at position 0, got %+v", synced3.Blocks[0])
	}
	if synced3.Blocks[1].ID == b0ID || synced3.Blocks[1].ID == b2ID || synced3.Blocks[1].ID.Version() != 7 {
		t.Fatalf("expected new UUIDv7 for b3, got %+v", synced3.Blocks[1])
	}
}

func TestUserRepo_SyncPageBlocks_RejectsUnknownAndCrossScopeIDs(t *testing.T) {
	pool := openTestPool(t)
	userA := newTestUserRepo(t, pool)
	userB := newTestUserRepo(t, pool)
	ctx := t.Context()

	pageA1, err := userA.CreatePage(ctx)
	if err != nil {
		t.Fatalf("CreatePage A1 failed: %v", err)
	}
	pageA2, err := userA.CreatePage(ctx)
	if err != nil {
		t.Fatalf("CreatePage A2 failed: %v", err)
	}
	pageB1, err := userB.CreatePage(ctx)
	if err != nil {
		t.Fatalf("CreatePage B1 failed: %v", err)
	}

	unknownID, _ := uuid.NewV7()
	otherPageBlockID := pageA2.Blocks[0].ID
	otherUserBlockID := pageB1.Blocks[0].ID

	cases := []struct {
		name   string
		inputs []repo.BlockSyncInput
	}{
		{
			name:   "empty slice",
			inputs: []repo.BlockSyncInput{},
		},
		{
			name: "nonexistent block ID",
			inputs: []repo.BlockSyncInput{
				{ID: &unknownID, Position: 0, Text: "x"},
			},
		},
		{
			name: "block ID belonging to another page of same user",
			inputs: []repo.BlockSyncInput{
				{ID: &otherPageBlockID, Position: 0, Text: "x"},
			},
		},
		{
			name: "block ID belonging to another user (no existence oracle)",
			inputs: []repo.BlockSyncInput{
				{ID: &otherUserBlockID, Position: 0, Text: "x"},
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := userA.SyncPageBlocks(ctx, pageA1.ID, tc.inputs); !errors.Is(err, repo.ErrInvalidInput) {
				t.Fatalf("SyncPageBlocks(%s) err = %v, want ErrInvalidInput", tc.name, err)
			}
		})
	}

	// Verify pageA1 remained completely untouched.
	after, err := userA.GetPage(ctx, pageA1.ID)
	if err != nil {
		t.Fatalf("GetPage A1 failed: %v", err)
	}
	if len(after.Blocks) != 1 || after.Blocks[0].ID != pageA1.Blocks[0].ID || after.Blocks[0].Text != "" {
		t.Fatalf("pageA1 was unexpectedly modified: %+v", after.Blocks)
	}
}
