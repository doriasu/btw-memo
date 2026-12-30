package repo

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"btw-memo/backend/internal/db/sqlcgen"
)

// Page represents a note page owned by the bound user.
type Page struct {
	ID        uuid.UUID
	Pinned    bool
	CreatedAt time.Time
	UpdatedAt time.Time
}

// PageSummary represents a page item in the flat page list.
type PageSummary struct {
	Page
	TitleLine string
}

// Block represents an ordered Markdown paragraph block belonging to a page.
type Block struct {
	ID        uuid.UUID
	PageID    uuid.UUID
	Position  int32
	Text      string
	CreatedAt time.Time
	UpdatedAt time.Time
}

// BtwLink represents a direct btw branch edge from a parent page to a child btw page.
type BtwLink struct {
	ID             uuid.UUID
	ParentPageID   uuid.UUID
	ParentBlockID  *uuid.UUID
	ChildPageID    uuid.UUID
	ChildTitleLine string
	ChildBtwCount  int32
	AnchorQuote    string
	CreatedAt      time.Time
}

// PageAncestor represents an ancestor page on the path from root to immediate parent.
type PageAncestor struct {
	ID        uuid.UUID
	TitleLine string
}

// PageDetail represents a page together with its ordered blocks, child btw links, and ancestors.
type PageDetail struct {
	Page
	Blocks    []Block
	BtwLinks  []BtwLink
	Ancestors []PageAncestor
}

// BlockSyncInput represents a desired block state in SyncPageBlocks.
// Existing blocks must pass their server-issued ID; new blocks must omit ID (nil).
type BlockSyncInput struct {
	ID       *uuid.UUID
	Position int32
	Text     string
}

// ListPages returns the bound user's pages ordered by pinned DESC, updated_at DESC, id DESC.
func (r *UserRepo) ListPages(ctx context.Context) ([]PageSummary, error) {
	var summaries []PageSummary

	err := r.withTx(ctx, true, func(_ pgx.Tx, q *sqlcgen.Queries) error {
		rows, err := q.ListPages(ctx, r.userID)
		if err != nil {
			return fmt.Errorf("list pages: %w", err)
		}

		summaries = make([]PageSummary, 0, len(rows))
		for _, row := range rows {
			summaries = append(summaries, PageSummary{
				Page: Page{
					ID:        row.ID,
					Pinned:    row.Pinned,
					CreatedAt: row.CreatedAt,
					UpdatedAt: row.UpdatedAt,
				},
				TitleLine: row.TitleLine,
			})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	return summaries, nil
}

// CreatePage creates a new page and its initial empty block (position = 0) atomically.
func (r *UserRepo) CreatePage(ctx context.Context) (PageDetail, error) {
	pageID, err := uuid.NewV7()
	if err != nil {
		return PageDetail{}, fmt.Errorf("generate page ID: %w", err)
	}
	blockID, err := uuid.NewV7()
	if err != nil {
		return PageDetail{}, fmt.Errorf("generate initial block ID: %w", err)
	}

	var detail PageDetail
	err = r.withTx(ctx, false, func(_ pgx.Tx, q *sqlcgen.Queries) error {
		page, err := q.CreatePage(ctx, sqlcgen.CreatePageParams{
			UserID: r.userID,
			ID:     pageID,
		})
		if err != nil {
			return fmt.Errorf("create page: %w", err)
		}

		block, err := q.InsertBlock(ctx, sqlcgen.InsertBlockParams{
			UserID:   r.userID,
			PageID:   page.ID,
			ID:       blockID,
			Position: 0,
			Text:     "",
		})
		if err != nil {
			return fmt.Errorf("create initial block: %w", err)
		}

		detail = PageDetail{
			Page:      mapPage(page),
			Blocks:    []Block{mapBlock(block)},
			BtwLinks:  []BtwLink{},
			Ancestors: []PageAncestor{},
		}
		return nil
	})
	if err != nil {
		return PageDetail{}, err
	}

	return detail, nil
}

// GetPage returns a page and its blocks ordered by position ASC.
// Returns ErrNotFound when the page does not exist or belongs to another user.
func (r *UserRepo) GetPage(ctx context.Context, pageID uuid.UUID) (PageDetail, error) {
	var detail PageDetail

	err := r.withTx(ctx, true, func(_ pgx.Tx, q *sqlcgen.Queries) error {
		page, err := q.GetPage(ctx, sqlcgen.GetPageParams{
			UserID: r.userID,
			ID:     pageID,
		})
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			return fmt.Errorf("get page: %w", err)
		}

		loaded, err := r.loadPageDetail(ctx, q, page)
		if err != nil {
			return err
		}
		detail = loaded
		return nil
	})
	if err != nil {
		return PageDetail{}, err
	}

	return detail, nil
}

// SyncPageBlocks synchronizes a page's blocks while preserving existing block IDs.
// It enforces N >= 1, contiguous positions 0..N-1, server-side UUIDv7 generation for new blocks,
// and rejects unknown non-nil block IDs.
func (r *UserRepo) SyncPageBlocks(
	ctx context.Context,
	pageID uuid.UUID,
	inputs []BlockSyncInput,
) (PageDetail, error) {
	seenIDs, err := validateBlockSyncInputs(inputs)
	if err != nil {
		return PageDetail{}, err
	}

	var detail PageDetail
	err = r.withPageWriteTx(ctx, pageID, func(tx pgx.Tx, q *sqlcgen.Queries, page sqlcgen.Page) error {
		if _, err := tx.Exec(ctx, "SET CONSTRAINTS uq_blocks_user_page_position DEFERRED"); err != nil {
			return fmt.Errorf("defer block position constraint: %w", err)
		}

		existingIDs, err := q.ListBlockIDsByPage(ctx, sqlcgen.ListBlockIDsByPageParams{
			UserID: r.userID,
			PageID: pageID,
		})
		if err != nil {
			return fmt.Errorf("list existing block IDs: %w", err)
		}

		existingSet := make(map[uuid.UUID]struct{}, len(existingIDs))
		for _, id := range existingIDs {
			existingSet[id] = struct{}{}
		}

		// Reject any non-nil ID that does not belong to this (user_id, page_id).
		// Never INSERT caller-supplied UUIDs to avoid cross-page/cross-user ID injection and PK collision oracles.
		for id := range seenIDs {
			if _, ok := existingSet[id]; !ok {
				return fmt.Errorf("%w: block id does not exist in page", ErrInvalidInput)
			}
		}

		// 1. Delete only blocks that were removed from the page.
		toDelete := make([]uuid.UUID, 0)
		for _, id := range existingIDs {
			if _, keep := seenIDs[id]; !keep {
				toDelete = append(toDelete, id)
			}
		}
		if len(toDelete) > 0 {
			if err := q.DeleteBlocksByIDs(ctx, sqlcgen.DeleteBlocksByIDsParams{
				UserID: r.userID,
				PageID: pageID,
				Ids:    toDelete,
			}); err != nil {
				return fmt.Errorf("delete removed blocks: %w", err)
			}
		}

		// 2. Update surviving blocks in place (preserving block IDs and unchanged updated_at).
		for _, in := range inputs {
			if in.ID == nil {
				continue
			}
			if err := q.UpdateBlockIfChanged(ctx, sqlcgen.UpdateBlockIfChangedParams{
				UserID:   r.userID,
				PageID:   pageID,
				ID:       *in.ID,
				Position: in.Position,
				Text:     in.Text,
			}); err != nil {
				return fmt.Errorf("update block: %w", err)
			}
		}

		// 3. Insert new blocks with server-generated UUIDv7 IDs.
		for _, in := range inputs {
			if in.ID != nil {
				continue
			}
			newID, err := uuid.NewV7()
			if err != nil {
				return fmt.Errorf("generate block ID: %w", err)
			}
			if _, err := q.InsertBlock(ctx, sqlcgen.InsertBlockParams{
				UserID:   r.userID,
				PageID:   pageID,
				ID:       newID,
				Position: in.Position,
				Text:     in.Text,
			}); err != nil {
				return fmt.Errorf("insert block: %w", err)
			}
		}

		loaded, err := r.loadPageDetail(ctx, q, page)
		if err != nil {
			return err
		}
		detail = loaded
		return nil
	})
	if err != nil {
		return PageDetail{}, err
	}

	return detail, nil
}

// DeletePage locks the target page FOR UPDATE, detaches incoming/outgoing btw_links,
// and deletes the page in one transaction. Any child btw pages remain intact as top-level pages.
// Returns ErrNotFound when the page does not exist or belongs to another user.
func (r *UserRepo) DeletePage(ctx context.Context, pageID uuid.UUID) error {
	if pageID == uuid.Nil {
		return fmt.Errorf("%w: page id must not be nil UUID", ErrInvalidInput)
	}

	return r.withTx(ctx, false, func(_ pgx.Tx, q *sqlcgen.Queries) error {
		if _, err := q.LockPageForDelete(ctx, sqlcgen.LockPageForDeleteParams{
			UserID: r.userID,
			ID:     pageID,
		}); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			return fmt.Errorf("lock page for delete: %w", err)
		}

		if err := q.DeleteBtwLinksByPage(ctx, sqlcgen.DeleteBtwLinksByPageParams{
			UserID: r.userID,
			PageID: pageID,
		}); err != nil {
			return fmt.Errorf("delete btw links for page: %w", err)
		}

		deleted, err := q.DeletePage(ctx, sqlcgen.DeletePageParams{
			UserID: r.userID,
			ID:     pageID,
		})
		if err != nil {
			return fmt.Errorf("delete page: %w", err)
		}
		if deleted == 0 {
			return ErrNotFound
		}
		return nil
	})
}

func validateBlockSyncInputs(inputs []BlockSyncInput) (map[uuid.UUID]struct{}, error) {
	n := len(inputs)
	if n == 0 {
		return nil, fmt.Errorf("%w: at least one block is required", ErrInvalidInput)
	}

	seenPositions := make([]bool, n)
	seenIDs := make(map[uuid.UUID]struct{}, n)

	for _, in := range inputs {
		if in.Position < 0 || int(in.Position) >= n {
			return nil, fmt.Errorf("%w: positions must be contiguous 0..%d", ErrInvalidInput, n-1)
		}
		if seenPositions[in.Position] {
			return nil, fmt.Errorf("%w: duplicate block position %d", ErrInvalidInput, in.Position)
		}
		seenPositions[in.Position] = true

		if in.ID != nil {
			if *in.ID == uuid.Nil {
				return nil, fmt.Errorf("%w: block id must not be nil UUID", ErrInvalidInput)
			}
			if _, dup := seenIDs[*in.ID]; dup {
				return nil, fmt.Errorf("%w: duplicate block id", ErrInvalidInput)
			}
			seenIDs[*in.ID] = struct{}{}
		}
	}

	return seenIDs, nil
}

func mapPage(p sqlcgen.Page) Page {
	return Page{
		ID:        p.ID,
		Pinned:    p.Pinned,
		CreatedAt: p.CreatedAt,
		UpdatedAt: p.UpdatedAt,
	}
}

func mapBlock(b sqlcgen.Block) Block {
	return Block{
		ID:        b.ID,
		PageID:    b.PageID,
		Position:  b.Position,
		Text:      b.Text,
		CreatedAt: b.CreatedAt,
		UpdatedAt: b.UpdatedAt,
	}
}

func mapBlocks(rows []sqlcgen.Block) []Block {
	blocks := make([]Block, 0, len(rows))
	for _, b := range rows {
		blocks = append(blocks, mapBlock(b))
	}
	return blocks
}

func mapBtwLinks(rows []sqlcgen.ListBtwLinksByParentPageRow) []BtwLink {
	links := make([]BtwLink, 0, len(rows))
	for _, row := range rows {
		links = append(links, BtwLink{
			ID:             row.ID,
			ParentPageID:   row.ParentPageID,
			ParentBlockID:  row.ParentBlockID,
			ChildPageID:    row.ChildPageID,
			ChildTitleLine: row.ChildTitleLine,
			ChildBtwCount:  row.ChildBtwCount,
			AnchorQuote:    row.AnchorQuote,
			CreatedAt:      row.CreatedAt,
		})
	}
	return links
}

func mapPageAncestors(rows []sqlcgen.ListPageAncestorsRow) []PageAncestor {
	ancestors := make([]PageAncestor, 0, len(rows))
	for _, row := range rows {
		ancestors = append(ancestors, PageAncestor{
			ID:        row.ID,
			TitleLine: row.TitleLine,
		})
	}
	return ancestors
}

func (r *UserRepo) loadPageDetail(
	ctx context.Context,
	q *sqlcgen.Queries,
	page sqlcgen.Page,
) (PageDetail, error) {
	blocks, err := q.ListBlocksByPage(ctx, sqlcgen.ListBlocksByPageParams{
		UserID: r.userID,
		PageID: page.ID,
	})
	if err != nil {
		return PageDetail{}, fmt.Errorf("list blocks for page: %w", err)
	}

	linkRows, err := q.ListBtwLinksByParentPage(ctx, sqlcgen.ListBtwLinksByParentPageParams{
		UserID:       r.userID,
		ParentPageID: page.ID,
	})
	if err != nil {
		return PageDetail{}, fmt.Errorf("list btw links for page: %w", err)
	}

	ancestorRows, err := q.ListPageAncestors(ctx, sqlcgen.ListPageAncestorsParams{
		UserID: r.userID,
		PageID: page.ID,
	})
	if err != nil {
		return PageDetail{}, fmt.Errorf("list ancestors for page: %w", err)
	}

	return PageDetail{
		Page:      mapPage(page),
		Blocks:    mapBlocks(blocks),
		BtwLinks:  mapBtwLinks(linkRows),
		Ancestors: mapPageAncestors(ancestorRows),
	}, nil
}
