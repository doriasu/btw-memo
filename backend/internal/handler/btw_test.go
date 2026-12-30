package handler_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"btw-memo/backend/internal/auth"
	"btw-memo/backend/internal/db"
	"btw-memo/backend/internal/handler"
	"btw-memo/backend/internal/handler/apigen"
	"btw-memo/backend/internal/repo"
)

func TestBtwAndDeleteAPI_ValidationAndErrors(t *testing.T) {
	mux := handler.NewMux(handler.MuxConfig{
		Pinger:         stubPinger{},
		PageStore:      stubFactory(&stubPageStore{}),
		AuthMiddleware: auth.NewDummyMiddleware(),
	})

	validID := uuid.MustParse("01900000-0000-7000-8000-000000000201").String()
	validBlockID := uuid.MustParse("01900000-0000-7000-8000-000000000202").String()
	nilID := uuid.Nil.String()

	cases := []struct {
		name       string
		method     string
		path       string
		body       string
		wantStatus int
	}{
		{
			name:       "POST btw invalid pageId",
			method:     http.MethodPost,
			path:       "/api/pages/not-a-uuid/btw",
			body:       `{"parent_block_id":"` + validBlockID + `","anchor_quote":"hi"}`,
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "POST btw nil pageId",
			method:     http.MethodPost,
			path:       "/api/pages/" + nilID + "/btw",
			body:       `{"parent_block_id":"` + validBlockID + `","anchor_quote":"hi"}`,
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "POST btw invalid JSON",
			method:     http.MethodPost,
			path:       "/api/pages/" + validID + "/btw",
			body:       `{"parent_block_id":`,
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "POST btw unknown field rejected",
			method:     http.MethodPost,
			path:       "/api/pages/" + validID + "/btw",
			body:       `{"user_id":"` + validID + `","parent_block_id":"` + validBlockID + `","anchor_quote":"hi"}`,
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "POST btw trailing tokens rejected",
			method:     http.MethodPost,
			path:       "/api/pages/" + validID + "/btw",
			body:       `{"parent_block_id":"` + validBlockID + `","anchor_quote":"hi"}{"extra":1}`,
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "POST btw missing parent_block_id rejected",
			method:     http.MethodPost,
			path:       "/api/pages/" + validID + "/btw",
			body:       `{"anchor_quote":"hi"}`,
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "POST btw malformed parent_block_id rejected",
			method:     http.MethodPost,
			path:       "/api/pages/" + validID + "/btw",
			body:       `{"parent_block_id":"bad-id","anchor_quote":"hi"}`,
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "POST btw nil parent_block_id rejected",
			method:     http.MethodPost,
			path:       "/api/pages/" + validID + "/btw",
			body:       `{"parent_block_id":"` + nilID + `","anchor_quote":"hi"}`,
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "POST btw payload too large returns 413",
			method:     http.MethodPost,
			path:       "/api/pages/" + validID + "/btw",
			body:       `{"parent_block_id":"` + validBlockID + `","anchor_quote":"` + strings.Repeat("a", 2<<20) + `"}`,
			wantStatus: http.StatusRequestEntityTooLarge,
		},
		{
			name:       "DELETE invalid pageId",
			method:     http.MethodDelete,
			path:       "/api/pages/not-a-uuid",
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "DELETE nil pageId",
			method:     http.MethodDelete,
			path:       "/api/pages/" + nilID,
			wantStatus: http.StatusBadRequest,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequestWithContext(t.Context(), tc.method, tc.path, strings.NewReader(tc.body))
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, req)

			if rec.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d (body=%s)", rec.Code, tc.wantStatus, rec.Body.String())
			}
		})
	}

	t.Run("store errors map to expected status without leaking internals", func(t *testing.T) {
		errCases := []struct {
			name       string
			store      *stubPageStore
			method     string
			path       string
			body       string
			wantStatus int
		}{
			{
				name:       "createBtw ErrNotFound -> 404",
				store:      &stubPageStore{createBtwErr: repo.ErrNotFound},
				method:     http.MethodPost,
				path:       "/api/pages/" + validID + "/btw",
				body:       `{"parent_block_id":"` + validBlockID + `","anchor_quote":"q"}`,
				wantStatus: http.StatusNotFound,
			},
			{
				name:       "createBtw ErrInvalidInput -> 400",
				store:      &stubPageStore{createBtwErr: repo.ErrInvalidInput},
				method:     http.MethodPost,
				path:       "/api/pages/" + validID + "/btw",
				body:       `{"parent_block_id":"` + validBlockID + `","anchor_quote":"q"}`,
				wantStatus: http.StatusBadRequest,
			},
			{
				name:       "createBtw internal error -> 500 without leak",
				store:      &stubPageStore{createBtwErr: errors.New("secret btw db detail")},
				method:     http.MethodPost,
				path:       "/api/pages/" + validID + "/btw",
				body:       `{"parent_block_id":"` + validBlockID + `","anchor_quote":"q"}`,
				wantStatus: http.StatusInternalServerError,
			},
			{
				name:       "deletePage ErrNotFound -> 404",
				store:      &stubPageStore{deleteErr: repo.ErrNotFound},
				method:     http.MethodDelete,
				path:       "/api/pages/" + validID,
				wantStatus: http.StatusNotFound,
			},
			{
				name:       "deletePage internal error -> 500 without leak",
				store:      &stubPageStore{deleteErr: errors.New("secret delete db detail")},
				method:     http.MethodDelete,
				path:       "/api/pages/" + validID,
				wantStatus: http.StatusInternalServerError,
			},
		}

		for _, tc := range errCases {
			t.Run(tc.name, func(t *testing.T) {
				errMux := handler.NewMux(handler.MuxConfig{
					Pinger:         stubPinger{},
					PageStore:      stubFactory(tc.store),
					AuthMiddleware: auth.NewDummyMiddleware(),
				})
				req := httptest.NewRequestWithContext(t.Context(), tc.method, tc.path, strings.NewReader(tc.body))
				rec := httptest.NewRecorder()
				errMux.ServeHTTP(rec, req)

				if rec.Code != tc.wantStatus {
					t.Fatalf("status = %d, want %d (body=%s)", rec.Code, tc.wantStatus, rec.Body.String())
				}
				if strings.Contains(rec.Body.String(), "secret") {
					t.Fatalf("response leaked internal error: %s", rec.Body.String())
				}
			})
		}
	})
}

func TestBtwAndDeleteAPI_Integration(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set; skipping HTTP + PostgreSQL btw integration test")
	}

	ctx := t.Context()
	pool, err := db.Open(ctx, dsn)
	if err != nil {
		t.Fatalf("db.Open failed: %v", err)
	}
	t.Cleanup(pool.Close)

	if _, err := db.MigrateUp(ctx, pool); err != nil {
		t.Fatalf("db.MigrateUp failed: %v", err)
	}

	userA, _ := uuid.NewV7()
	userB, _ := uuid.NewV7()
	t.Cleanup(func() {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_, _ = pool.Exec(cleanupCtx, "DELETE FROM users WHERE id IN ($1, $2)", userA, userB)
	})

	for _, uid := range []uuid.UUID{userA, userB} {
		r, err := repo.NewUserRepo(pool, uid)
		if err != nil {
			t.Fatalf("NewUserRepo failed: %v", err)
		}
		if err := r.EnsureUser(ctx); err != nil {
			t.Fatalf("EnsureUser failed: %v", err)
		}
	}

	factory := handler.NewPoolPageStoreFactory(pool)
	muxA := handler.NewMux(handler.MuxConfig{
		Pinger:         pool,
		PageStore:      factory,
		AuthMiddleware: auth.NewFixedUserMiddleware(userA),
	})
	muxB := handler.NewMux(handler.MuxConfig{
		Pinger:         pool,
		PageStore:      factory,
		AuthMiddleware: auth.NewFixedUserMiddleware(userB),
	})

	// 1. Create root page and add an anchor block.
	rec := doJSONRequest(t, muxA, http.MethodPost, "/api/pages", nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST /api/pages status = %d, want 201", rec.Code)
	}
	var root apigen.PageDetail
	decodeBody(t, rec, &root)
	rootB0 := root.Blocks[0].ID

	rec = doJSONRequest(t, muxA, http.MethodPut, "/api/pages/"+root.ID.String()+"/blocks", map[string]any{
		"blocks": []map[string]any{
			{"id": rootB0.String(), "position": 0, "text": "Root Title"},
			{"id": nil, "position": 1, "text": "Anchor target"},
		},
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("PUT root blocks status = %d, want 200 (body=%s)", rec.Code, rec.Body.String())
	}
	decodeBody(t, rec, &root)
	rootB1 := root.Blocks[1].ID

	// 2. POST /api/pages/{root}/btw creates mid child page and btw_link.
	rec = doJSONRequest(t, muxA, http.MethodPost, "/api/pages/"+root.ID.String()+"/btw", map[string]any{
		"parent_block_id": rootB1.String(),
		"anchor_quote":    "Anchor target",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST root btw status = %d, want 201 (body=%s)", rec.Code, rec.Body.String())
	}
	var midResp apigen.CreateBtwResponse
	decodeBody(t, rec, &midResp)
	if midResp.BtwLink.ParentPageID != root.ID ||
		midResp.BtwLink.ParentBlockID == nil || *midResp.BtwLink.ParentBlockID != rootB1 ||
		midResp.BtwLink.ChildPageID != midResp.ChildPage.ID ||
		midResp.BtwLink.AnchorQuote != "Anchor target" {
		t.Fatalf("unexpected CreateBtwResponse link: %+v", midResp.BtwLink)
	}
	if len(midResp.ChildPage.Ancestors) != 1 ||
		midResp.ChildPage.Ancestors[0].ID != root.ID ||
		midResp.ChildPage.Ancestors[0].TitleLine != "Root Title" {
		t.Fatalf("unexpected mid ancestors: %+v", midResp.ChildPage.Ancestors)
	}

	// 3. Title mid and create depth-2 leaf btw (with empty anchor_quote).
	midID := midResp.ChildPage.ID
	midB0 := midResp.ChildPage.Blocks[0].ID
	rec = doJSONRequest(t, muxA, http.MethodPut, "/api/pages/"+midID.String()+"/blocks", map[string]any{
		"blocks": []map[string]any{
			{"id": midB0.String(), "position": 0, "text": "Mid Title"},
		},
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("PUT mid blocks status = %d, want 200", rec.Code)
	}

	rec = doJSONRequest(t, muxA, http.MethodPost, "/api/pages/"+midID.String()+"/btw", map[string]any{
		"parent_block_id": midB0.String(),
		"anchor_quote":    "",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST mid btw status = %d, want 201 (body=%s)", rec.Code, rec.Body.String())
	}
	var leafResp apigen.CreateBtwResponse
	decodeBody(t, rec, &leafResp)
	if len(leafResp.ChildPage.Ancestors) != 2 ||
		leafResp.ChildPage.Ancestors[0].ID != root.ID ||
		leafResp.ChildPage.Ancestors[1].ID != midID {
		t.Fatalf("unexpected leaf ancestors: %+v", leafResp.ChildPage.Ancestors)
	}

	// 4. GET /api/pages lists only top-level pages (root).
	rec = doJSONRequest(t, muxA, http.MethodGet, "/api/pages", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/pages status = %d, want 200", rec.Code)
	}
	var listResp apigen.ListPagesResponse
	decodeBody(t, rec, &listResp)
	if len(listResp.Pages) != 1 || listResp.Pages[0].ID != root.ID {
		t.Fatalf("GET /api/pages = %+v, want only root", listResp.Pages)
	}

	// 5. GET /api/pages/{root} includes mid in btw_links with child_title_line and child_btw_count = 1.
	rec = doJSONRequest(t, muxA, http.MethodGet, "/api/pages/"+root.ID.String(), nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET root status = %d, want 200", rec.Code)
	}
	var rootDetail apigen.PageDetail
	decodeBody(t, rec, &rootDetail)
	if len(rootDetail.BtwLinks) != 1 ||
		rootDetail.BtwLinks[0].ChildTitleLine != "Mid Title" ||
		rootDetail.BtwLinks[0].ChildBtwCount != 1 {
		t.Fatalf("unexpected root btw_links: %+v", rootDetail.BtwLinks)
	}

	// 6. Deleting rootB1 via PUT blocks serializes parent_block_id as JSON null immediately.
	rec = doJSONRequest(t, muxA, http.MethodPut, "/api/pages/"+root.ID.String()+"/blocks", map[string]any{
		"blocks": []map[string]any{
			{"id": rootB0.String(), "position": 0, "text": "Root Title"},
		},
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("PUT delete rootB1 status = %d, want 200", rec.Code)
	}
	var rawAfterBlockDel struct {
		BtwLinks []map[string]json.RawMessage `json:"btw_links"`
	}
	decodeBody(t, rec, &rawAfterBlockDel)
	if len(rawAfterBlockDel.BtwLinks) != 1 || string(rawAfterBlockDel.BtwLinks[0]["parent_block_id"]) != "null" {
		t.Fatalf("expected parent_block_id to serialize as JSON null, got %+v", rawAfterBlockDel.BtwLinks)
	}

	// 7. Tenant isolation: userB gets 404 on userA's btw creation and delete.
	rec = doJSONRequest(t, muxB, http.MethodPost, "/api/pages/"+root.ID.String()+"/btw", map[string]any{
		"parent_block_id": rootB0.String(),
		"anchor_quote":    "hijack",
	})
	if rec.Code != http.StatusNotFound {
		t.Fatalf("userB POST btw status = %d, want 404", rec.Code)
	}
	rec = doJSONRequest(t, muxB, http.MethodDelete, "/api/pages/"+root.ID.String(), nil)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("userB DELETE page status = %d, want 404", rec.Code)
	}

	// 8. DELETE /api/pages/{root} returns 204 and promotes mid to top-level page.
	rec = doJSONRequest(t, muxA, http.MethodDelete, "/api/pages/"+root.ID.String(), nil)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("DELETE root status = %d, want 204 (body=%s)", rec.Code, rec.Body.String())
	}
	if rec.Body.Len() != 0 {
		t.Fatalf("DELETE 204 body should be empty, got %q", rec.Body.String())
	}

	rec = doJSONRequest(t, muxA, http.MethodGet, "/api/pages/"+root.ID.String(), nil)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("GET deleted root status = %d, want 404", rec.Code)
	}

	rec = doJSONRequest(t, muxA, http.MethodGet, "/api/pages", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/pages after delete status = %d, want 200", rec.Code)
	}
	decodeBody(t, rec, &listResp)
	if len(listResp.Pages) != 1 || listResp.Pages[0].ID != midID {
		t.Fatalf("GET /api/pages after root delete = %+v, want [mid]", listResp.Pages)
	}

	rec = doJSONRequest(t, muxA, http.MethodGet, "/api/pages/"+midID.String(), nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET mid after root delete status = %d, want 200", rec.Code)
	}
	var midDetail apigen.PageDetail
	decodeBody(t, rec, &midDetail)
	if len(midDetail.Ancestors) != 0 || len(midDetail.BtwLinks) != 1 || midDetail.BtwLinks[0].ChildPageID != leafResp.ChildPage.ID {
		t.Fatalf("unexpected mid detail after root delete: %+v", midDetail)
	}
}
