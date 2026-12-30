package db_test

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"

	"btw-memo/backend/internal/db"
	"btw-memo/backend/internal/db/sqlcgen"
)

func TestBtwLinksConstraintsAndQueries_Integration(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set; skipping PostgreSQL btw_links test")
	}

	ctx := t.Context()
	pool, err := db.Open(ctx, dsn)
	if err != nil {
		t.Fatalf("db.Open failed: %v", err)
	}
	defer pool.Close()

	if _, err := db.MigrateUp(ctx, pool); err != nil {
		t.Fatalf("MigrateUp failed: %v", err)
	}

	userA := mustUUIDv7(t)
	userB := mustUUIDv7(t)
	rootPage := mustUUIDv7(t)
	midPage := mustUUIDv7(t)
	leafPage := mustUUIDv7(t)
	otherTopPage := mustUUIDv7(t)
	userBPage := mustUUIDv7(t)

	rootBlock0 := mustUUIDv7(t)
	rootBlock1 := mustUUIDv7(t)
	midBlock0 := mustUUIDv7(t)
	leafBlock0 := mustUUIDv7(t)
	otherBlock0 := mustUUIDv7(t)

	t.Cleanup(func() {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_, _ = pool.Exec(cleanupCtx, "DELETE FROM users WHERE id IN ($1, $2)", userA, userB)
	})

	q := sqlcgen.New(pool)
	for _, uid := range []uuid.UUID{userA, userB} {
		if err := q.EnsureUser(ctx, uid); err != nil {
			t.Fatalf("EnsureUser(%s) failed: %v", uid, err)
		}
	}

	seedPage := func(uid, pid, bid uuid.UUID, text string) {
		t.Helper()
		if _, err := q.CreatePage(ctx, sqlcgen.CreatePageParams{UserID: uid, ID: pid}); err != nil {
			t.Fatalf("CreatePage(%s) failed: %v", pid, err)
		}
		if _, err := q.InsertBlock(ctx, sqlcgen.InsertBlockParams{
			UserID:   uid,
			PageID:   pid,
			ID:       bid,
			Position: 0,
			Text:     text,
		}); err != nil {
			t.Fatalf("InsertBlock(%s) failed: %v", bid, err)
		}
	}

	seedPage(userA, rootPage, rootBlock0, "Root Title\nsecond line")
	if _, err := q.InsertBlock(ctx, sqlcgen.InsertBlockParams{
		UserID:   userA,
		PageID:   rootPage,
		ID:       rootBlock1,
		Position: 1,
		Text:     "Anchor line to delete later",
	}); err != nil {
		t.Fatalf("InsertBlock(rootBlock1) failed: %v", err)
	}
	seedPage(userA, midPage, midBlock0, "Mid Btw Title")
	seedPage(userA, leafPage, leafBlock0, "Leaf Btw Title")
	seedPage(userA, otherTopPage, otherBlock0, "Other Top Page")
	seedPage(userB, userBPage, mustUUIDv7(t), "User B Page")

	// BlockExistsInPage: true for own block on page, false for other page / other user.
	exists, err := q.BlockExistsInPage(ctx, sqlcgen.BlockExistsInPageParams{
		UserID: userA,
		PageID: rootPage,
		ID:     rootBlock1,
	})
	if err != nil || !exists {
		t.Fatalf("BlockExistsInPage(own) = (%v, %v), want (true, nil)", exists, err)
	}
	exists, err = q.BlockExistsInPage(ctx, sqlcgen.BlockExistsInPageParams{
		UserID: userA,
		PageID: otherTopPage,
		ID:     rootBlock1,
	})
	if err != nil || exists {
		t.Fatalf("BlockExistsInPage(wrong page) = (%v, %v), want (false, nil)", exists, err)
	}
	exists, err = q.BlockExistsInPage(ctx, sqlcgen.BlockExistsInPageParams{
		UserID: userB,
		PageID: rootPage,
		ID:     rootBlock1,
	})
	if err != nil || exists {
		t.Fatalf("BlockExistsInPage(wrong user) = (%v, %v), want (false, nil)", exists, err)
	}

	// Constraint 1: self-loop must fail check constraint (23514).
	_, err = q.CreateBtwLink(ctx, sqlcgen.CreateBtwLinkParams{
		UserID:        userA,
		ID:            mustUUIDv7(t),
		ParentPageID:  rootPage,
		ParentBlockID: &rootBlock0,
		ChildPageID:   rootPage,
		AnchorQuote:   "self",
	})
	assertPGCode(t, err, "23514", "btw_links self-loop")

	// Constraint 2: parent_block_id from another page of the same user must fail composite FK (23503).
	_, err = q.CreateBtwLink(ctx, sqlcgen.CreateBtwLinkParams{
		UserID:        userA,
		ID:            mustUUIDv7(t),
		ParentPageID:  rootPage,
		ParentBlockID: &otherBlock0,
		ChildPageID:   midPage,
		AnchorQuote:   "wrong parent block page",
	})
	assertPGCode(t, err, "23503", "btw_links wrong parent block page")

	// Constraint 3: cross-user child_page_id must fail composite FK (23503).
	_, err = q.CreateBtwLink(ctx, sqlcgen.CreateBtwLinkParams{
		UserID:        userA,
		ID:            mustUUIDv7(t),
		ParentPageID:  rootPage,
		ParentBlockID: &rootBlock0,
		ChildPageID:   userBPage,
		AnchorQuote:   "cross-user child",
	})
	assertPGCode(t, err, "23503", "btw_links cross-user child page")

	// Valid links: rootPage -> midPage -> leafPage.
	linkRootToMid, err := q.CreateBtwLink(ctx, sqlcgen.CreateBtwLinkParams{
		UserID:        userA,
		ID:            mustUUIDv7(t),
		ParentPageID:  rootPage,
		ParentBlockID: &rootBlock1,
		ChildPageID:   midPage,
		AnchorQuote:   "Anchor line to delete later",
	})
	if err != nil {
		t.Fatalf("CreateBtwLink(root->mid) failed: %v", err)
	}
	if _, err := q.CreateBtwLink(ctx, sqlcgen.CreateBtwLinkParams{
		UserID:        userA,
		ID:            mustUUIDv7(t),
		ParentPageID:  midPage,
		ParentBlockID: &midBlock0,
		ChildPageID:   leafPage,
		AnchorQuote:   "Mid quote",
	}); err != nil {
		t.Fatalf("CreateBtwLink(mid->leaf) failed: %v", err)
	}

	// Constraint 4: duplicate child_page_id must fail unique constraint (23505).
	_, err = q.CreateBtwLink(ctx, sqlcgen.CreateBtwLinkParams{
		UserID:        userA,
		ID:            mustUUIDv7(t),
		ParentPageID:  otherTopPage,
		ParentBlockID: &otherBlock0,
		ChildPageID:   midPage,
		AnchorQuote:   "second parent",
	})
	assertPGCode(t, err, "23505", "btw_links duplicate child_page_id")

	// ListPages returns only top-level pages (rootPage and otherTopPage), excluding midPage and leafPage.
	topPages, err := q.ListPages(ctx, userA)
	if err != nil {
		t.Fatalf("ListPages failed: %v", err)
	}
	if len(topPages) != 2 {
		t.Fatalf("ListPages len = %d, want 2 (%+v)", len(topPages), topPages)
	}
	topIDs := map[uuid.UUID]bool{}
	for _, p := range topPages {
		topIDs[p.ID] = true
	}
	if !topIDs[rootPage] || !topIDs[otherTopPage] {
		t.Fatalf("ListPages returned unexpected IDs: %+v", topIDs)
	}

	// ListBtwLinksByParentPage includes child_title_line and child_btw_count.
	links, err := q.ListBtwLinksByParentPage(ctx, sqlcgen.ListBtwLinksByParentPageParams{
		UserID:       userA,
		ParentPageID: rootPage,
	})
	if err != nil {
		t.Fatalf("ListBtwLinksByParentPage failed: %v", err)
	}
	if len(links) != 1 {
		t.Fatalf("ListBtwLinksByParentPage len = %d, want 1", len(links))
	}
	if links[0].ID != linkRootToMid.ID ||
		links[0].ChildTitleLine != "Mid Btw Title" ||
		links[0].ChildBtwCount != 1 ||
		links[0].ParentBlockID == nil || *links[0].ParentBlockID != rootBlock1 {
		t.Fatalf("unexpected ListBtwLinksByParentPage row: %+v", links[0])
	}

	// ListPageAncestors returns [] for root, [root] for mid, [root, mid] for leaf.
	rootAncestors, err := q.ListPageAncestors(ctx, sqlcgen.ListPageAncestorsParams{
		UserID: userA,
		PageID: rootPage,
	})
	if err != nil || len(rootAncestors) != 0 {
		t.Fatalf("ListPageAncestors(root) = (%+v, %v), want empty", rootAncestors, err)
	}

	leafAncestors, err := q.ListPageAncestors(ctx, sqlcgen.ListPageAncestorsParams{
		UserID: userA,
		PageID: leafPage,
	})
	if err != nil {
		t.Fatalf("ListPageAncestors(leaf) failed: %v", err)
	}
	if len(leafAncestors) != 2 ||
		leafAncestors[0].ID != rootPage || leafAncestors[0].TitleLine != "Root Title" ||
		leafAncestors[1].ID != midPage || leafAncestors[1].TitleLine != "Mid Btw Title" {
		t.Fatalf("ListPageAncestors(leaf) = %+v, want [rootPage, midPage]", leafAncestors)
	}

	// Deleting parent block sets btw_links.parent_block_id = NULL while keeping link & anchor_quote.
	if err := q.DeleteBlocksByIDs(ctx, sqlcgen.DeleteBlocksByIDsParams{
		UserID: userA,
		PageID: rootPage,
		Ids:    []uuid.UUID{rootBlock1},
	}); err != nil {
		t.Fatalf("DeleteBlocksByIDs failed: %v", err)
	}
	linksAfterBlockDel, err := q.ListBtwLinksByParentPage(ctx, sqlcgen.ListBtwLinksByParentPageParams{
		UserID:       userA,
		ParentPageID: rootPage,
	})
	if err != nil || len(linksAfterBlockDel) != 1 {
		t.Fatalf("ListBtwLinksByParentPage after block delete = (%+v, %v), want 1 link", linksAfterBlockDel, err)
	}
	if linksAfterBlockDel[0].ParentBlockID != nil {
		t.Fatalf("ParentBlockID = %v, want nil after parent block delete", linksAfterBlockDel[0].ParentBlockID)
	}
	if linksAfterBlockDel[0].AnchorQuote != "Anchor line to delete later" {
		t.Fatalf("AnchorQuote = %q, want preserved quote", linksAfterBlockDel[0].AnchorQuote)
	}

	// Deleting parent page (lock -> delete btw_links -> delete page) leaves child btw page intact as top-level.
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("Begin tx failed: %v", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	tq := q.WithTx(tx)
	if _, err := tq.LockPageForDelete(ctx, sqlcgen.LockPageForDeleteParams{
		UserID: userA,
		ID:     rootPage,
	}); err != nil {
		t.Fatalf("LockPageForDelete failed: %v", err)
	}
	if err := tq.DeleteBtwLinksByPage(ctx, sqlcgen.DeleteBtwLinksByPageParams{
		UserID: userA,
		PageID: rootPage,
	}); err != nil {
		t.Fatalf("DeleteBtwLinksByPage failed: %v", err)
	}
	deletedRows, err := tq.DeletePage(ctx, sqlcgen.DeletePageParams{
		UserID: userA,
		ID:     rootPage,
	})
	if err != nil || deletedRows != 1 {
		t.Fatalf("DeletePage = (%d, %v), want (1, nil)", deletedRows, err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatalf("Commit delete tx failed: %v", err)
	}

	// midPage must still exist and now appear in ListPages as a top-level page; leafPage stays a child of midPage.
	if _, err := q.GetPage(ctx, sqlcgen.GetPageParams{UserID: userA, ID: midPage}); err != nil {
		t.Fatalf("midPage should survive parent deletion, got err: %v", err)
	}
	topPagesAfterDel, err := q.ListPages(ctx, userA)
	if err != nil {
		t.Fatalf("ListPages after delete failed: %v", err)
	}
	topAfterIDs := map[uuid.UUID]bool{}
	for _, p := range topPagesAfterDel {
		topAfterIDs[p.ID] = true
	}
	if len(topPagesAfterDel) != 2 || !topAfterIDs[midPage] || !topAfterIDs[otherTopPage] {
		t.Fatalf("expected [midPage, otherTopPage] as top-level after rootPage delete, got %+v", topPagesAfterDel)
	}
	leafAncestorsAfterDel, err := q.ListPageAncestors(ctx, sqlcgen.ListPageAncestorsParams{
		UserID: userA,
		PageID: leafPage,
	})
	if err != nil || len(leafAncestorsAfterDel) != 1 || leafAncestorsAfterDel[0].ID != midPage {
		t.Fatalf("leaf ancestors after rootPage delete = (%+v, %v), want [midPage]", leafAncestorsAfterDel, err)
	}
}

func mustUUIDv7(t *testing.T) uuid.UUID {
	t.Helper()
	id, err := uuid.NewV7()
	if err != nil {
		t.Fatalf("uuid.NewV7 failed: %v", err)
	}
	return id
}
