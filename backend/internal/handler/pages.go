package handler

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"btw-memo/backend/internal/auth"
	"btw-memo/backend/internal/handler/apigen"
	"btw-memo/backend/internal/repo"
)

const maxRequestBodyBytes = 2 << 20 // 2 MiB

// PageStore defines user-scoped page operations used by HTTP handlers.
type PageStore interface {
	ListPages(ctx context.Context) ([]repo.PageSummary, error)
	CreatePage(ctx context.Context) (repo.PageDetail, error)
	GetPage(ctx context.Context, pageID uuid.UUID) (repo.PageDetail, error)
	SyncPageBlocks(ctx context.Context, pageID uuid.UUID, inputs []repo.BlockSyncInput) (repo.PageDetail, error)
	CreateBtw(ctx context.Context, parentPageID, parentBlockID uuid.UUID, anchorQuote string) (repo.CreateBtwResult, error)
	DeletePage(ctx context.Context, pageID uuid.UUID) error
}

// PageStoreFactory binds a PageStore to a verified user ID.
type PageStoreFactory func(userID uuid.UUID) (PageStore, error)

// NewPoolPageStoreFactory returns a PageStoreFactory backed by repo.NewUserRepo.
func NewPoolPageStoreFactory(pool *pgxpool.Pool) PageStoreFactory {
	return func(userID uuid.UUID) (PageStore, error) {
		return repo.NewUserRepo(pool, userID)
	}
}

type pageHandler struct {
	newStore PageStoreFactory
}

func registerPageRoutes(mux *http.ServeMux, factory PageStoreFactory, authMiddleware auth.Middleware) {
	h := &pageHandler{newStore: factory}
	wrap := func(next http.HandlerFunc) http.Handler {
		if authMiddleware == nil {
			return next
		}
		return authMiddleware(next)
	}

	mux.Handle("GET /api/pages", wrap(h.listPages))
	mux.Handle("POST /api/pages", wrap(h.createPage))
	mux.Handle("GET /api/pages/{pageId}", wrap(h.getPage))
	mux.Handle("DELETE /api/pages/{pageId}", wrap(h.deletePage))
	mux.Handle("POST /api/pages/{pageId}/btw", wrap(h.createBtw))
	mux.Handle("PUT /api/pages/{pageId}/blocks", wrap(h.syncPageBlocks))
}

func (h *pageHandler) storeForRequest(w http.ResponseWriter, r *http.Request) (PageStore, bool) {
	userID, ok := auth.UserIDFromContext(r.Context())
	if !ok {
		writeJSON(w, http.StatusUnauthorized, apigen.ErrorResponse{Error: "unauthorized"})
		return nil, false
	}

	store, err := h.newStore(userID)
	if err != nil {
		slog.ErrorContext(r.Context(), "failed to initialize user repository", "err", err)
		writeJSON(w, http.StatusInternalServerError, apigen.ErrorResponse{Error: "internal server error"})
		return nil, false
	}

	return store, true
}

func (h *pageHandler) listPages(w http.ResponseWriter, r *http.Request) {
	store, ok := h.storeForRequest(w, r)
	if !ok {
		return
	}

	summaries, err := store.ListPages(r.Context())
	if err != nil {
		slog.ErrorContext(r.Context(), "list pages failed", "err", err)
		writeJSON(w, http.StatusInternalServerError, apigen.ErrorResponse{Error: "internal server error"})
		return
	}

	resp := apigen.ListPagesResponse{
		Pages: make([]apigen.PageSummary, 0, len(summaries)),
	}
	for _, s := range summaries {
		resp.Pages = append(resp.Pages, apigen.PageSummary{
			ID:        s.ID,
			Pinned:    s.Pinned,
			TitleLine: s.TitleLine,
			CreatedAt: s.CreatedAt.UTC(),
			UpdatedAt: s.UpdatedAt.UTC(),
		})
	}

	writeJSON(w, http.StatusOK, resp)
}

func (h *pageHandler) createPage(w http.ResponseWriter, r *http.Request) {
	store, ok := h.storeForRequest(w, r)
	if !ok {
		return
	}

	detail, err := store.CreatePage(r.Context())
	if err != nil {
		slog.ErrorContext(r.Context(), "create page failed", "err", err)
		writeJSON(w, http.StatusInternalServerError, apigen.ErrorResponse{Error: "internal server error"})
		return
	}

	writeJSON(w, http.StatusCreated, mapPageDetailResponse(detail))
}

func (h *pageHandler) getPage(w http.ResponseWriter, r *http.Request) {
	store, ok := h.storeForRequest(w, r)
	if !ok {
		return
	}

	pageID, err := parseUUIDParam(r.PathValue("pageId"))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, apigen.ErrorResponse{Error: "invalid pageId"})
		return
	}

	detail, err := store.GetPage(r.Context(), pageID)
	if err != nil {
		if errors.Is(err, repo.ErrNotFound) {
			writeJSON(w, http.StatusNotFound, apigen.ErrorResponse{Error: "page not found"})
			return
		}
		slog.ErrorContext(r.Context(), "get page failed", "page_id", pageID, "err", err)
		writeJSON(w, http.StatusInternalServerError, apigen.ErrorResponse{Error: "internal server error"})
		return
	}

	writeJSON(w, http.StatusOK, mapPageDetailResponse(detail))
}

func (h *pageHandler) syncPageBlocks(w http.ResponseWriter, r *http.Request) {
	store, ok := h.storeForRequest(w, r)
	if !ok {
		return
	}

	pageID, err := parseUUIDParam(r.PathValue("pageId"))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, apigen.ErrorResponse{Error: "invalid pageId"})
		return
	}

	var req apigen.SyncBlocksRequest
	if err := decodeStrictJSON(w, r, &req); err != nil {
		var maxBytesErr *http.MaxBytesError
		if errors.As(err, &maxBytesErr) {
			writeJSON(w, http.StatusRequestEntityTooLarge, apigen.ErrorResponse{Error: "request body too large"})
			return
		}
		writeJSON(w, http.StatusBadRequest, apigen.ErrorResponse{Error: err.Error()})
		return
	}

	inputs, err := toBlockSyncInputs(req.Blocks)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, apigen.ErrorResponse{Error: err.Error()})
		return
	}

	detail, err := store.SyncPageBlocks(r.Context(), pageID, inputs)
	if err != nil {
		if errors.Is(err, repo.ErrNotFound) {
			writeJSON(w, http.StatusNotFound, apigen.ErrorResponse{Error: "page not found"})
			return
		}
		if errors.Is(err, repo.ErrInvalidInput) {
			writeJSON(w, http.StatusBadRequest, apigen.ErrorResponse{Error: "invalid blocks payload"})
			return
		}
		slog.ErrorContext(r.Context(), "sync page blocks failed", "page_id", pageID, "err", err)
		writeJSON(w, http.StatusInternalServerError, apigen.ErrorResponse{Error: "internal server error"})
		return
	}

	writeJSON(w, http.StatusOK, mapPageDetailResponse(detail))
}

func (h *pageHandler) deletePage(w http.ResponseWriter, r *http.Request) {
	store, ok := h.storeForRequest(w, r)
	if !ok {
		return
	}

	pageID, err := parseUUIDParam(r.PathValue("pageId"))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, apigen.ErrorResponse{Error: "invalid pageId"})
		return
	}

	if err := store.DeletePage(r.Context(), pageID); err != nil {
		if errors.Is(err, repo.ErrNotFound) {
			writeJSON(w, http.StatusNotFound, apigen.ErrorResponse{Error: "page not found"})
			return
		}
		if errors.Is(err, repo.ErrInvalidInput) {
			writeJSON(w, http.StatusBadRequest, apigen.ErrorResponse{Error: "invalid pageId"})
			return
		}
		slog.ErrorContext(r.Context(), "delete page failed", "page_id", pageID, "err", err)
		writeJSON(w, http.StatusInternalServerError, apigen.ErrorResponse{Error: "internal server error"})
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (h *pageHandler) createBtw(w http.ResponseWriter, r *http.Request) {
	store, ok := h.storeForRequest(w, r)
	if !ok {
		return
	}

	parentPageID, err := parseUUIDParam(r.PathValue("pageId"))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, apigen.ErrorResponse{Error: "invalid pageId"})
		return
	}

	var req apigen.CreateBtwRequest
	if err := decodeStrictJSON(w, r, &req); err != nil {
		var maxBytesErr *http.MaxBytesError
		if errors.As(err, &maxBytesErr) {
			writeJSON(w, http.StatusRequestEntityTooLarge, apigen.ErrorResponse{Error: "request body too large"})
			return
		}
		writeJSON(w, http.StatusBadRequest, apigen.ErrorResponse{Error: err.Error()})
		return
	}

	parentBlockID, err := parseUUIDParam(req.ParentBlockID)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, apigen.ErrorResponse{Error: "invalid parent_block_id"})
		return
	}

	res, err := store.CreateBtw(r.Context(), parentPageID, parentBlockID, req.AnchorQuote)
	if err != nil {
		if errors.Is(err, repo.ErrNotFound) {
			writeJSON(w, http.StatusNotFound, apigen.ErrorResponse{Error: "parent page or block not found"})
			return
		}
		if errors.Is(err, repo.ErrInvalidInput) {
			writeJSON(w, http.StatusBadRequest, apigen.ErrorResponse{Error: "invalid btw payload"})
			return
		}
		slog.ErrorContext(r.Context(), "create btw failed", "parent_page_id", parentPageID, "err", err)
		writeJSON(w, http.StatusInternalServerError, apigen.ErrorResponse{Error: "internal server error"})
		return
	}

	writeJSON(w, http.StatusCreated, apigen.CreateBtwResponse{
		BtwLink:   mapBtwLinkResponse(res.BtwLink),
		ChildPage: mapPageDetailResponse(res.ChildPage),
	})
}

func parseUUIDParam(raw string) (uuid.UUID, error) {
	id, err := uuid.Parse(raw)
	if err != nil || id == uuid.Nil {
		return uuid.Nil, errors.New("invalid uuid")
	}
	return id, nil
}

func decodeStrictJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	limited := http.MaxBytesReader(w, r.Body, maxRequestBodyBytes)
	dec := json.NewDecoder(limited)
	dec.DisallowUnknownFields()

	if err := dec.Decode(dst); err != nil {
		var maxBytesErr *http.MaxBytesError
		if errors.As(err, &maxBytesErr) {
			return err
		}
		return errors.New("invalid JSON body")
	}

	var trailing any
	if err := dec.Decode(&trailing); !errors.Is(err, io.EOF) {
		return errors.New("invalid JSON body")
	}

	return nil
}

func toBlockSyncInputs(items []apigen.SyncBlockRequestItem) ([]repo.BlockSyncInput, error) {
	if len(items) == 0 {
		return nil, errors.New("blocks must contain at least one item")
	}

	inputs := make([]repo.BlockSyncInput, 0, len(items))
	for i, item := range items {
		var blockID *uuid.UUID
		if item.ID != nil {
			parsed, err := parseUUIDParam(*item.ID)
			if err != nil {
				return nil, fmt.Errorf("blocks[%d].id is invalid", i)
			}
			blockID = &parsed
		}

		pos := int32(i)
		if item.Position != nil {
			pos = *item.Position
		}

		inputs = append(inputs, repo.BlockSyncInput{
			ID:       blockID,
			Position: pos,
			Text:     item.Text,
		})
	}

	return inputs, nil
}

func mapBtwLinkResponse(link repo.BtwLink) apigen.BtwLink {
	return apigen.BtwLink{
		ID:             link.ID,
		ParentPageID:   link.ParentPageID,
		ParentBlockID:  link.ParentBlockID,
		ChildPageID:    link.ChildPageID,
		ChildTitleLine: link.ChildTitleLine,
		ChildBtwCount:  link.ChildBtwCount,
		AnchorQuote:    link.AnchorQuote,
		CreatedAt:      link.CreatedAt.UTC(),
	}
}

func mapPageDetailResponse(detail repo.PageDetail) apigen.PageDetail {
	blocks := make([]apigen.Block, 0, len(detail.Blocks))
	for _, b := range detail.Blocks {
		blocks = append(blocks, apigen.Block{
			ID:        b.ID,
			Position:  b.Position,
			Text:      b.Text,
			CreatedAt: b.CreatedAt.UTC(),
			UpdatedAt: b.UpdatedAt.UTC(),
		})
	}

	btwLinks := make([]apigen.BtwLink, 0, len(detail.BtwLinks))
	for _, l := range detail.BtwLinks {
		btwLinks = append(btwLinks, mapBtwLinkResponse(l))
	}

	ancestors := make([]apigen.PageAncestor, 0, len(detail.Ancestors))
	for _, a := range detail.Ancestors {
		ancestors = append(ancestors, apigen.PageAncestor{
			ID:        a.ID,
			TitleLine: a.TitleLine,
		})
	}

	return apigen.PageDetail{
		ID:        detail.ID,
		Pinned:    detail.Pinned,
		CreatedAt: detail.CreatedAt.UTC(),
		UpdatedAt: detail.UpdatedAt.UTC(),
		Blocks:    blocks,
		BtwLinks:  btwLinks,
		Ancestors: ancestors,
	}
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}
