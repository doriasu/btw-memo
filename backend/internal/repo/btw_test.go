package repo_test

import (
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"btw-memo/backend/internal/repo"
)

func TestUserRepo_BtwAndDelete_NilUUIDValidation(t *testing.T) {
	validUserID := uuid.MustParse("01900000-0000-7000-8000-000000000001")
	validID := uuid.MustParse("01900000-0000-7000-8000-000000000002")

	r, err := repo.NewUserRepo(&pgxpool.Pool{}, validUserID)
	if err != nil {
		t.Fatalf("NewUserRepo failed: %v", err)
	}

	if _, err := r.CreateBtw(t.Context(), uuid.Nil, validID, "quote"); !errors.Is(err, repo.ErrInvalidInput) {
		t.Fatalf("CreateBtw(nil parentPage) err = %v, want ErrInvalidInput", err)
	}
	if _, err := r.CreateBtw(t.Context(), validID, uuid.Nil, "quote"); !errors.Is(err, repo.ErrInvalidInput) {
		t.Fatalf("CreateBtw(nil parentBlock) err = %v, want ErrInvalidInput", err)
	}
	if err := r.DeletePage(t.Context(), uuid.Nil); !errors.Is(err, repo.ErrInvalidInput) {
		t.Fatalf("DeletePage(nil) err = %v, want ErrInvalidInput", err)
	}
}

func TestUserRepo_CreateBtw_AncestorsAndTopLevelList(t *testing.T) {
	pool := openTestPool(t)
	userRepo := newTestUserRepo(t, pool)
	ctx := t.Context()

	root, err := userRepo.CreatePage(ctx)
	if err != nil {
		t.Fatalf("CreatePage(root) failed: %v", err)
	}
	if root.BtwLinks == nil || len(root.BtwLinks) != 0 || root.Ancestors == nil || len(root.Ancestors) != 0 {
		t.Fatalf("expected empty non-nil btw_links/ancestors on new page, got %+v", root)
	}

	rootB0 := root.Blocks[0].ID
	rootSynced, err := userRepo.SyncPageBlocks(ctx, root.ID, []repo.BlockSyncInput{
		{ID: &rootB0, Position: 0, Text: "Root Title\nline 2"},
		{ID: nil, Position: 1, Text: "Branch from here"},
	})
	if err != nil {
		t.Fatalf("SyncPageBlocks(root) failed: %v", err)
	}
	rootB1 := rootSynced.Blocks[1].ID

	// Create depth-1 btw from rootB1.
	midRes, err := userRepo.CreateBtw(ctx, root.ID, rootB1, "Branch from here")
	if err != nil {
		t.Fatalf("CreateBtw(root->mid) failed: %v", err)
	}
	if midRes.BtwLink.ID.Version() != 7 || midRes.ChildPage.ID.Version() != 7 {
		t.Fatalf("expected UUIDv7 IDs: link=%s child=%s", midRes.BtwLink.ID, midRes.ChildPage.ID)
	}
	if midRes.BtwLink.ParentPageID != root.ID ||
		midRes.BtwLink.ParentBlockID == nil || *midRes.BtwLink.ParentBlockID != rootB1 ||
		midRes.BtwLink.ChildPageID != midRes.ChildPage.ID ||
		midRes.BtwLink.AnchorQuote != "Branch from here" ||
		midRes.BtwLink.ChildTitleLine != "" ||
		midRes.BtwLink.ChildBtwCount != 0 {
		t.Fatalf("unexpected mid BtwLink: %+v", midRes.BtwLink)
	}
	if len(midRes.ChildPage.Blocks) != 1 || midRes.ChildPage.Blocks[0].Position != 0 || midRes.ChildPage.Blocks[0].Text != "" {
		t.Fatalf("unexpected child initial blocks: %+v", midRes.ChildPage.Blocks)
	}
	if len(midRes.ChildPage.Ancestors) != 1 ||
		midRes.ChildPage.Ancestors[0].ID != root.ID ||
		midRes.ChildPage.Ancestors[0].TitleLine != "Root Title" {
		t.Fatalf("unexpected mid ancestors: %+v", midRes.ChildPage.Ancestors)
	}

	// Give mid a title and create depth-2 btw (with empty anchor_quote allowed).
	midB0 := midRes.ChildPage.Blocks[0].ID
	if _, err := userRepo.SyncPageBlocks(ctx, midRes.ChildPage.ID, []repo.BlockSyncInput{
		{ID: &midB0, Position: 0, Text: "Mid Title"},
	}); err != nil {
		t.Fatalf("SyncPageBlocks(mid) failed: %v", err)
	}

	leafRes, err := userRepo.CreateBtw(ctx, midRes.ChildPage.ID, midB0, "")
	if err != nil {
		t.Fatalf("CreateBtw(mid->leaf) failed: %v", err)
	}
	if len(leafRes.ChildPage.Ancestors) != 2 ||
		leafRes.ChildPage.Ancestors[0].ID != root.ID || leafRes.ChildPage.Ancestors[0].TitleLine != "Root Title" ||
		leafRes.ChildPage.Ancestors[1].ID != midRes.ChildPage.ID || leafRes.ChildPage.Ancestors[1].TitleLine != "Mid Title" {
		t.Fatalf("unexpected leaf ancestors on create: %+v", leafRes.ChildPage.Ancestors)
	}

	// GetPage(root) shows mid in btw_links with updated child_title_line and child_btw_count = 1.
	gotRoot, err := userRepo.GetPage(ctx, root.ID)
	if err != nil {
		t.Fatalf("GetPage(root) failed: %v", err)
	}
	if len(gotRoot.Ancestors) != 0 {
		t.Fatalf("root ancestors = %+v, want empty", gotRoot.Ancestors)
	}
	if len(gotRoot.BtwLinks) != 1 ||
		gotRoot.BtwLinks[0].ID != midRes.BtwLink.ID ||
		gotRoot.BtwLinks[0].ChildTitleLine != "Mid Title" ||
		gotRoot.BtwLinks[0].ChildBtwCount != 1 {
		t.Fatalf("unexpected root btw_links: %+v", gotRoot.BtwLinks)
	}

	// GetPage(leaf) returns ancestors ordered root -> immediate parent.
	gotLeaf, err := userRepo.GetPage(ctx, leafRes.ChildPage.ID)
	if err != nil {
		t.Fatalf("GetPage(leaf) failed: %v", err)
	}
	if len(gotLeaf.Ancestors) != 2 ||
		gotLeaf.Ancestors[0].ID != root.ID ||
		gotLeaf.Ancestors[1].ID != midRes.ChildPage.ID {
		t.Fatalf("unexpected GetPage(leaf) ancestors: %+v", gotLeaf.Ancestors)
	}

	// ListPages returns only top-level pages (excludes mid and leaf).
	topPages, err := userRepo.ListPages(ctx)
	if err != nil {
		t.Fatalf("ListPages failed: %v", err)
	}
	if len(topPages) != 1 || topPages[0].ID != root.ID {
		t.Fatalf("ListPages = %+v, want only root (%s)", topPages, root.ID)
	}
}

func TestUserRepo_SyncPageBlocks_DeletingParentBlockNullifiesAnchor(t *testing.T) {
	pool := openTestPool(t)
	userRepo := newTestUserRepo(t, pool)
	ctx := t.Context()

	parent, err := userRepo.CreatePage(ctx)
	if err != nil {
		t.Fatalf("CreatePage failed: %v", err)
	}
	b0 := parent.Blocks[0].ID
	synced, err := userRepo.SyncPageBlocks(ctx, parent.ID, []repo.BlockSyncInput{
		{ID: &b0, Position: 0, Text: "Keep me"},
		{ID: nil, Position: 1, Text: "Anchored line"},
	})
	if err != nil {
		t.Fatalf("SyncPageBlocks setup failed: %v", err)
	}
	b1 := synced.Blocks[1].ID

	btwRes, err := userRepo.CreateBtw(ctx, parent.ID, b1, "Anchored line")
	if err != nil {
		t.Fatalf("CreateBtw failed: %v", err)
	}

	// Remove b1 via SyncPageBlocks -> returned PageDetail must immediately show ParentBlockID == nil.
	afterDelete, err := userRepo.SyncPageBlocks(ctx, parent.ID, []repo.BlockSyncInput{
		{ID: &b0, Position: 0, Text: "Keep me"},
	})
	if err != nil {
		t.Fatalf("SyncPageBlocks(delete b1) failed: %v", err)
	}
	if len(afterDelete.BtwLinks) != 1 {
		t.Fatalf("btw_links len = %d, want 1", len(afterDelete.BtwLinks))
	}
	if afterDelete.BtwLinks[0].ParentBlockID != nil {
		t.Fatalf("ParentBlockID = %v, want nil", afterDelete.BtwLinks[0].ParentBlockID)
	}
	if afterDelete.BtwLinks[0].ChildPageID != btwRes.ChildPage.ID || afterDelete.BtwLinks[0].AnchorQuote != "Anchored line" {
		t.Fatalf("unexpected link after parent block delete: %+v", afterDelete.BtwLinks[0])
	}

	// Child page remains intact.
	if _, err := userRepo.GetPage(ctx, btwRes.ChildPage.ID); err != nil {
		t.Fatalf("child page should remain accessible after parent block deletion: %v", err)
	}
}

func TestUserRepo_DeletePage_PreservesChildBtwAsIndependentTopLevel(t *testing.T) {
	pool := openTestPool(t)
	userRepo := newTestUserRepo(t, pool)
	ctx := t.Context()

	root, err := userRepo.CreatePage(ctx)
	if err != nil {
		t.Fatalf("CreatePage(root) failed: %v", err)
	}
	midRes, err := userRepo.CreateBtw(ctx, root.ID, root.Blocks[0].ID, "root quote")
	if err != nil {
		t.Fatalf("CreateBtw(root->mid) failed: %v", err)
	}
	leafRes, err := userRepo.CreateBtw(ctx, midRes.ChildPage.ID, midRes.ChildPage.Blocks[0].ID, "mid quote")
	if err != nil {
		t.Fatalf("CreateBtw(mid->leaf) failed: %v", err)
	}

	// Deleting root deletes only root & root->mid link; mid becomes top-level and keeps leaf.
	if err := userRepo.DeletePage(ctx, root.ID); err != nil {
		t.Fatalf("DeletePage(root) failed: %v", err)
	}
	if _, err := userRepo.GetPage(ctx, root.ID); !errors.Is(err, repo.ErrNotFound) {
		t.Fatalf("GetPage(deleted root) err = %v, want ErrNotFound", err)
	}

	gotMid, err := userRepo.GetPage(ctx, midRes.ChildPage.ID)
	if err != nil {
		t.Fatalf("GetPage(mid) after root delete failed: %v", err)
	}
	if len(gotMid.Ancestors) != 0 {
		t.Fatalf("mid ancestors after root delete = %+v, want empty", gotMid.Ancestors)
	}
	if len(gotMid.BtwLinks) != 1 || gotMid.BtwLinks[0].ChildPageID != leafRes.ChildPage.ID {
		t.Fatalf("mid btw_links after root delete = %+v, want [leaf]", gotMid.BtwLinks)
	}

	topPages, err := userRepo.ListPages(ctx)
	if err != nil {
		t.Fatalf("ListPages after root delete failed: %v", err)
	}
	if len(topPages) != 1 || topPages[0].ID != midRes.ChildPage.ID {
		t.Fatalf("ListPages after root delete = %+v, want [mid]", topPages)
	}

	gotLeaf, err := userRepo.GetPage(ctx, leafRes.ChildPage.ID)
	if err != nil {
		t.Fatalf("GetPage(leaf) failed: %v", err)
	}
	if len(gotLeaf.Ancestors) != 1 || gotLeaf.Ancestors[0].ID != midRes.ChildPage.ID {
		t.Fatalf("leaf ancestors after root delete = %+v, want [mid]", gotLeaf.Ancestors)
	}

	// Deleting leaf removes it from mid's btw_links, and deleting again returns ErrNotFound.
	if err := userRepo.DeletePage(ctx, leafRes.ChildPage.ID); err != nil {
		t.Fatalf("DeletePage(leaf) failed: %v", err)
	}
	if err := userRepo.DeletePage(ctx, leafRes.ChildPage.ID); !errors.Is(err, repo.ErrNotFound) {
		t.Fatalf("second DeletePage(leaf) err = %v, want ErrNotFound", err)
	}
	gotMidAfterLeafDel, err := userRepo.GetPage(ctx, midRes.ChildPage.ID)
	if err != nil {
		t.Fatalf("GetPage(mid) after leaf delete failed: %v", err)
	}
	if len(gotMidAfterLeafDel.BtwLinks) != 0 {
		t.Fatalf("mid btw_links after leaf delete = %+v, want empty", gotMidAfterLeafDel.BtwLinks)
	}
}

func TestUserRepo_BtwAndDelete_TenantIsolation(t *testing.T) {
	pool := openTestPool(t)
	userA := newTestUserRepo(t, pool)
	userB := newTestUserRepo(t, pool)
	ctx := t.Context()

	pageA1, err := userA.CreatePage(ctx)
	if err != nil {
		t.Fatalf("userA.CreatePage(1) failed: %v", err)
	}
	pageA2, err := userA.CreatePage(ctx)
	if err != nil {
		t.Fatalf("userA.CreatePage(2) failed: %v", err)
	}
	missingID, _ := uuid.NewV7()

	// Nonexistent parent page / block or block belonging to another page of same user -> ErrNotFound.
	if _, err := userA.CreateBtw(ctx, missingID, pageA1.Blocks[0].ID, "q"); !errors.Is(err, repo.ErrNotFound) {
		t.Fatalf("CreateBtw(missing parent page) err = %v, want ErrNotFound", err)
	}
	if _, err := userA.CreateBtw(ctx, pageA1.ID, missingID, "q"); !errors.Is(err, repo.ErrNotFound) {
		t.Fatalf("CreateBtw(missing parent block) err = %v, want ErrNotFound", err)
	}
	if _, err := userA.CreateBtw(ctx, pageA1.ID, pageA2.Blocks[0].ID, "q"); !errors.Is(err, repo.ErrNotFound) {
		t.Fatalf("CreateBtw(block from another page) err = %v, want ErrNotFound", err)
	}

	// Cross-user CreateBtw and DeletePage must return ErrNotFound and leave userA untouched.
	if _, err := userB.CreateBtw(ctx, pageA1.ID, pageA1.Blocks[0].ID, "hijack"); !errors.Is(err, repo.ErrNotFound) {
		t.Fatalf("userB.CreateBtw(userA page) err = %v, want ErrNotFound", err)
	}
	if err := userB.DeletePage(ctx, pageA1.ID); !errors.Is(err, repo.ErrNotFound) {
		t.Fatalf("userB.DeletePage(userA page) err = %v, want ErrNotFound", err)
	}

	gotA1, err := userA.GetPage(ctx, pageA1.ID)
	if err != nil {
		t.Fatalf("userA.GetPage(pageA1) failed after userB attempts: %v", err)
	}
	if len(gotA1.BtwLinks) != 0 {
		t.Fatalf("userA pageA1 unexpectedly gained btw_links: %+v", gotA1.BtwLinks)
	}
}
