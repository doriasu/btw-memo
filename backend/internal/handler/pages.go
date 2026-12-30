package handler

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"btw-memo/backend/internal/auth"
	"btw-memo/backend/internal/repo"
)

const maxRequestBodyBytes = 2 << 20 // 2 MiB

// PageStore defines user-scoped page operations used by HTTP handlers.
type PageStore interface {
	ListPages(ctx context.Context) ([]repo.PageSummary, error)
	CreatePage(ctx context.Context) (repo.PageDetail, error)
	GetPage(ctx context.Context, pageID uuid.UUID) (repo.PageDetail, error)
	SyncPageBlocks(ctx context.Context, pageID uuid.UUID, inputs []repo.BlockSyncInput) (repo.PageDetail, error)
}

// PageStoreFactory binds a PageStore to a verified user ID.
type PageStoreFactory func(userID uuid.UUID) (PageStore, error)

// NewPoolPageStoreFactory returns a PageStoreFactory backed by repo.NewUserRepo.
func NewPoolPageStoreFactory(pool *pgxpool.Pool) PageStoreFactory {
	return func(userID uuid.UUID) (PageStore, error) {
		return repo.NewUserRepo(pool, userID)
	}
}

type errorResponse struct {
	Error string `json:"error"`
}

type pageSummaryResponse struct {
	ID        uuid.UUID `json:"id"`
	Pinned    bool      `json:"pinned"`
	TitleLine string    `json:"title_line"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type listPagesResponse struct {
	Pages []pageSummaryResponse `json:"pages"`
}

type blockResponse struct {
	ID        uuid.UUID `json:"id"`
	Position  int32     `json:"position"`
	Text      string    `json:"text"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type pageDetailResponse struct {
	ID        uuid.UUID       `json:"id"`
	Pinned    bool            `json:"pinned"`
	CreatedAt time.Time       `json:"created_at"`
	UpdatedAt time.Time       `json:"updated_at"`
	Blocks    []blockResponse `json:"blocks"`
}

type syncBlockRequestItem struct {
	ID       *string `json:"id"`
	Position *int32  `json:"position"`
	Text     string  `json:"text"`
}

type syncBlocksRequest struct {
	Blocks []syncBlockRequestItem `json:"blocks"`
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
	mux.Handle("PUT /api/pages/{pageId}/blocks", wrap(h.syncPageBlocks))
}

func (h *pageHandler) storeForRequest(w http.ResponseWriter, r *http.Request) (PageStore, bool) {
	userID, ok := auth.UserIDFromContext(r.Context())
	if !ok {
		writeJSON(w, http.StatusUnauthorized, errorResponse{Error: "unauthorized"})
		return nil, false
	}

	store, err := h.newStore(userID)
	if err != nil {
		slog.ErrorContext(r.Context(), "failed to initialize user repository", "err", err)
		writeJSON(w, http.StatusInternalServerError, errorResponse{Error: "internal server error"})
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
		writeJSON(w, http.StatusInternalServerError, errorResponse{Error: "internal server error"})
		return
	}

	resp := listPagesResponse{
		Pages: make([]pageSummaryResponse, 0, len(summaries)),
	}
	for _, s := range summaries {
		resp.Pages = append(resp.Pages, pageSummaryResponse{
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
		writeJSON(w, http.StatusInternalServerError, errorResponse{Error: "internal server error"})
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
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: "invalid pageId"})
		return
	}

	detail, err := store.GetPage(r.Context(), pageID)
	if err != nil {
		if errors.Is(err, repo.ErrNotFound) {
			writeJSON(w, http.StatusNotFound, errorResponse{Error: "page not found"})
			return
		}
		slog.ErrorContext(r.Context(), "get page failed", "page_id", pageID, "err", err)
		writeJSON(w, http.StatusInternalServerError, errorResponse{Error: "internal server error"})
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
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: "invalid pageId"})
		return
	}

	var req syncBlocksRequest
	if err := decodeStrictJSON(w, r, &req); err != nil {
		var maxBytesErr *http.MaxBytesError
		if errors.As(err, &maxBytesErr) {
			writeJSON(w, http.StatusRequestEntityTooLarge, errorResponse{Error: "request body too large"})
			return
		}
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: err.Error()})
		return
	}

	inputs, err := toBlockSyncInputs(req.Blocks)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: err.Error()})
		return
	}

	detail, err := store.SyncPageBlocks(r.Context(), pageID, inputs)
	if err != nil {
		if errors.Is(err, repo.ErrNotFound) {
			writeJSON(w, http.StatusNotFound, errorResponse{Error: "page not found"})
			return
		}
		if errors.Is(err, repo.ErrInvalidInput) {
			writeJSON(w, http.StatusBadRequest, errorResponse{Error: "invalid blocks payload"})
			return
		}
		slog.ErrorContext(r.Context(), "sync page blocks failed", "page_id", pageID, "err", err)
		writeJSON(w, http.StatusInternalServerError, errorResponse{Error: "internal server error"})
		return
	}

	writeJSON(w, http.StatusOK, mapPageDetailResponse(detail))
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

func toBlockSyncInputs(items []syncBlockRequestItem) ([]repo.BlockSyncInput, error) {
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

func mapPageDetailResponse(detail repo.PageDetail) pageDetailResponse {
	blocks := make([]blockResponse, 0, len(detail.Blocks))
	for _, b := range detail.Blocks {
		blocks = append(blocks, blockResponse{
			ID:        b.ID,
			Position:  b.Position,
			Text:      b.Text,
			CreatedAt: b.CreatedAt.UTC(),
			UpdatedAt: b.UpdatedAt.UTC(),
		})
	}

	return pageDetailResponse{
		ID:        detail.ID,
		Pinned:    detail.Pinned,
		CreatedAt: detail.CreatedAt.UTC(),
		UpdatedAt: detail.UpdatedAt.UTC(),
		Blocks:    blocks,
	}
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}
