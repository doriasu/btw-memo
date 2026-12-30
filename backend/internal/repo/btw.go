package repo

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"btw-memo/backend/internal/db/sqlcgen"
)

// CreateBtwResult represents the newly created btw link together with its child page.
type CreateBtwResult struct {
	BtwLink   BtwLink
	ChildPage PageDetail
}

// CreateBtw creates a child btw page (with an initial empty block at position 0)
// and links it from (parentPageID, parentBlockID) atomically in one transaction.
// Returns ErrNotFound when parentPageID or parentBlockID does not belong to the bound user/page.
func (r *UserRepo) CreateBtw(
	ctx context.Context,
	parentPageID uuid.UUID,
	parentBlockID uuid.UUID,
	anchorQuote string,
) (CreateBtwResult, error) {
	if parentPageID == uuid.Nil {
		return CreateBtwResult{}, fmt.Errorf("%w: parent page id must not be nil UUID", ErrInvalidInput)
	}
	if parentBlockID == uuid.Nil {
		return CreateBtwResult{}, fmt.Errorf("%w: parent block id must not be nil UUID", ErrInvalidInput)
	}

	childPageID, err := uuid.NewV7()
	if err != nil {
		return CreateBtwResult{}, fmt.Errorf("generate child page ID: %w", err)
	}
	initialBlockID, err := uuid.NewV7()
	if err != nil {
		return CreateBtwResult{}, fmt.Errorf("generate child initial block ID: %w", err)
	}
	linkID, err := uuid.NewV7()
	if err != nil {
		return CreateBtwResult{}, fmt.Errorf("generate btw link ID: %w", err)
	}

	var result CreateBtwResult
	err = r.withPageWriteTx(ctx, parentPageID, func(_ pgx.Tx, q *sqlcgen.Queries, _ sqlcgen.Page) error {
		exists, err := q.BlockExistsInPage(ctx, sqlcgen.BlockExistsInPageParams{
			UserID: r.userID,
			PageID: parentPageID,
			ID:     parentBlockID,
		})
		if err != nil {
			return fmt.Errorf("check parent block existence: %w", err)
		}
		if !exists {
			return ErrNotFound
		}

		childPage, err := q.CreatePage(ctx, sqlcgen.CreatePageParams{
			UserID: r.userID,
			ID:     childPageID,
		})
		if err != nil {
			return fmt.Errorf("create child btw page: %w", err)
		}

		initialBlock, err := q.InsertBlock(ctx, sqlcgen.InsertBlockParams{
			UserID:   r.userID,
			PageID:   childPage.ID,
			ID:       initialBlockID,
			Position: 0,
			Text:     "",
		})
		if err != nil {
			return fmt.Errorf("create child initial block: %w", err)
		}

		createdLink, err := q.CreateBtwLink(ctx, sqlcgen.CreateBtwLinkParams{
			UserID:        r.userID,
			ID:            linkID,
			ParentPageID:  parentPageID,
			ParentBlockID: &parentBlockID,
			ChildPageID:   childPage.ID,
			AnchorQuote:   anchorQuote,
		})
		if err != nil {
			return fmt.Errorf("create btw link: %w", err)
		}

		ancestorRows, err := q.ListPageAncestors(ctx, sqlcgen.ListPageAncestorsParams{
			UserID: r.userID,
			PageID: childPage.ID,
		})
		if err != nil {
			return fmt.Errorf("list child page ancestors: %w", err)
		}

		result = CreateBtwResult{
			BtwLink: BtwLink{
				ID:             createdLink.ID,
				ParentPageID:   createdLink.ParentPageID,
				ParentBlockID:  createdLink.ParentBlockID,
				ChildPageID:    createdLink.ChildPageID,
				ChildTitleLine: "",
				ChildBtwCount:  0,
				AnchorQuote:    createdLink.AnchorQuote,
				CreatedAt:      createdLink.CreatedAt,
			},
			ChildPage: PageDetail{
				Page:      mapPage(childPage),
				Blocks:    []Block{mapBlock(initialBlock)},
				BtwLinks:  []BtwLink{},
				Ancestors: mapPageAncestors(ancestorRows),
			},
		}
		return nil
	})
	if err != nil {
		return CreateBtwResult{}, err
	}

	return result, nil
}
