package handler_test

import (
	"bytes"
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
	"btw-memo/backend/internal/repo"
)

type stubPageStore struct {
	listErr      error
	createErr    error
	getErr       error
	syncErr      error
	createBtwErr error
	deleteErr    error
}

func (s *stubPageStore) ListPages(context.Context) ([]repo.PageSummary, error) {
	if s.listErr != nil {
		return nil, s.listErr
	}
	return []repo.PageSummary{}, nil
}

func (s *stubPageStore) CreatePage(context.Context) (repo.PageDetail, error) {
	if s.createErr != nil {
		return repo.PageDetail{}, s.createErr
	}
	return repo.PageDetail{}, nil
}

func (s *stubPageStore) GetPage(context.Context, uuid.UUID) (repo.PageDetail, error) {
	if s.getErr != nil {
		return repo.PageDetail{}, s.getErr
	}
	return repo.PageDetail{}, nil
}

func (s *stubPageStore) SyncPageBlocks(context.Context, uuid.UUID, []repo.BlockSyncInput) (repo.PageDetail, error) {
	if s.syncErr != nil {
		return repo.PageDetail{}, s.syncErr
	}
	return repo.PageDetail{}, nil
}

func (s *stubPageStore) CreateBtw(context.Context, uuid.UUID, uuid.UUID, string) (repo.CreateBtwResult, error) {
	if s.createBtwErr != nil {
		return repo.CreateBtwResult{}, s.createBtwErr
	}
	return repo.CreateBtwResult{}, nil
}

func (s *stubPageStore) DeletePage(context.Context, uuid.UUID) error {
	return s.deleteErr
}

func stubFactory(store handler.PageStore) handler.PageStoreFactory {
	return func(uuid.UUID) (handler.PageStore, error) {
		return store, nil
	}
}

func TestPagesAPI_FailClosedWithoutAuth(t *testing.T) {
	mux := handler.NewMux(handler.MuxConfig{
		Pinger:    stubPinger{},
		PageStore: stubFactory(&stubPageStore{}),
	})

	validID := uuid.MustParse("01900000-0000-7000-8000-000000000201").String()
	cases := []struct {
		method string
		path   string
		body   string
	}{
		{http.MethodGet, "/api/pages", ""},
		{http.MethodPost, "/api/pages", ""},
		{http.MethodGet, "/api/pages/" + validID, ""},
		{http.MethodDelete, "/api/pages/" + validID, ""},
		{http.MethodPost, "/api/pages/" + validID + "/btw", `{"parent_block_id":"` + validID + `","anchor_quote":"q"}`},
		{http.MethodPut, "/api/pages/" + validID + "/blocks", `{"blocks":[{"text":"x"}]}`},
	}

	for _, tc := range cases {
		t.Run(tc.method+" "+tc.path, func(t *testing.T) {
			req := httptest.NewRequestWithContext(t.Context(), tc.method, tc.path, strings.NewReader(tc.body))
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, req)

			if rec.Code != http.StatusUnauthorized {
				t.Fatalf("status = %d, want %d", rec.Code, http.StatusUnauthorized)
			}
		})
	}
}

func TestPagesAPI_ValidationAndErrorHandling(t *testing.T) {
	mux := handler.NewMux(handler.MuxConfig{
		Pinger:         stubPinger{},
		PageStore:      stubFactory(&stubPageStore{}),
		AuthMiddleware: auth.NewDummyMiddleware(),
	})

	validID := uuid.MustParse("01900000-0000-7000-8000-000000000201").String()
	nilID := uuid.Nil.String()

	cases := []struct {
		name       string
		method     string
		path       string
		body       string
		wantStatus int
	}{
		{
			name:       "GET invalid pageId UUID",
			method:     http.MethodGet,
			path:       "/api/pages/not-a-uuid",
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "GET nil UUID",
			method:     http.MethodGet,
			path:       "/api/pages/" + nilID,
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "PUT invalid JSON",
			method:     http.MethodPut,
			path:       "/api/pages/" + validID + "/blocks",
			body:       `{"blocks": [`,
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "PUT unknown JSON field (user_id rejected)",
			method:     http.MethodPut,
			path:       "/api/pages/" + validID + "/blocks",
			body:       `{"user_id":"01900000-0000-7000-8000-000000000002","blocks":[{"text":"hi"}]}`,
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "PUT trailing JSON tokens rejected",
			method:     http.MethodPut,
			path:       "/api/pages/" + validID + "/blocks",
			body:       `{"blocks":[{"text":"hi"}]}{"extra":true}`,
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "PUT empty blocks array rejected",
			method:     http.MethodPut,
			path:       "/api/pages/" + validID + "/blocks",
			body:       `{"blocks":[]}`,
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "PUT malformed block id rejected",
			method:     http.MethodPut,
			path:       "/api/pages/" + validID + "/blocks",
			body:       `{"blocks":[{"id":"bad-id","text":"hi"}]}`,
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "PUT nil UUID block id rejected",
			method:     http.MethodPut,
			path:       "/api/pages/" + validID + "/blocks",
			body:       `{"blocks":[{"id":"` + nilID + `","text":"hi"}]}`,
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "DELETE /api/pages returns 405",
			method:     http.MethodDelete,
			path:       "/api/pages",
			wantStatus: http.StatusMethodNotAllowed,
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

	t.Run("page detail serializes btw_links and ancestors as non-null JSON arrays", func(t *testing.T) {
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/pages/"+validID, nil)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want %d (body=%s)", rec.Code, http.StatusOK, rec.Body.String())
		}

		var raw map[string]json.RawMessage
		decodeBody(t, rec, &raw)
		for _, field := range []string{"blocks", "btw_links", "ancestors"} {
			if got := string(raw[field]); got != "[]" {
				t.Fatalf("%s = %q, want \"[]\"", field, got)
			}
		}
	})

	t.Run("internal errors do not leak DB error details", func(t *testing.T) {
		errMux := handler.NewMux(handler.MuxConfig{
			Pinger:         stubPinger{},
			PageStore:      stubFactory(&stubPageStore{listErr: errors.New("secret connection detail")}),
			AuthMiddleware: auth.NewDummyMiddleware(),
		})
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/pages", nil)
		rec := httptest.NewRecorder()
		errMux.ServeHTTP(rec, req)

		if rec.Code != http.StatusInternalServerError {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusInternalServerError)
		}
		if strings.Contains(rec.Body.String(), "secret") {
			t.Fatalf("response leaked internal error: %s", rec.Body.String())
		}
	})
}

func TestPagesAPI_Integration_CRUDAndIsolation(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set; skipping HTTP + PostgreSQL integration test")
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

	// 1. GET /api/pages starts empty.
	rec := doJSONRequest(t, muxA, http.MethodGet, "/api/pages", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/pages status = %d, want 200", rec.Code)
	}
	var listResp struct {
		Pages []struct {
			ID        uuid.UUID `json:"id"`
			Pinned    bool      `json:"pinned"`
			TitleLine string    `json:"title_line"`
		} `json:"pages"`
	}
	decodeBody(t, rec, &listResp)
	if listResp.Pages == nil || len(listResp.Pages) != 0 {
		t.Fatalf("expected empty non-nil pages list, got %+v", listResp.Pages)
	}

	// 2. POST /api/pages creates a page with 1 empty initial block.
	rec = doJSONRequest(t, muxA, http.MethodPost, "/api/pages", nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST /api/pages status = %d, want 201 (body=%s)", rec.Code, rec.Body.String())
	}
	type blockJSON struct {
		ID       uuid.UUID `json:"id"`
		Position int32     `json:"position"`
		Text     string    `json:"text"`
	}
	type pageDetailJSON struct {
		ID     uuid.UUID   `json:"id"`
		Pinned bool        `json:"pinned"`
		Blocks []blockJSON `json:"blocks"`
	}
	var created pageDetailJSON
	decodeBody(t, rec, &created)
	if created.ID.Version() != 7 || len(created.Blocks) != 1 || created.Blocks[0].Position != 0 {
		t.Fatalf("unexpected POST /api/pages response: %+v", created)
	}
	b0ID := created.Blocks[0].ID

	// 3. PUT /api/pages/{id}/blocks updates b0 and appends a new server-assigned UUIDv7 block.
	rec = doJSONRequest(t, muxA, http.MethodPut, "/api/pages/"+created.ID.String()+"/blocks", map[string]any{
		"blocks": []map[string]any{
			{"id": b0ID.String(), "position": 0, "text": "First Title\nline 2"},
			{"id": nil, "position": 1, "text": "Second Block"},
		},
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("PUT /api/pages/{id}/blocks status = %d, want 200 (body=%s)", rec.Code, rec.Body.String())
	}
	var synced1 pageDetailJSON
	decodeBody(t, rec, &synced1)
	if len(synced1.Blocks) != 2 || synced1.Blocks[0].ID != b0ID || synced1.Blocks[1].ID.Version() != 7 {
		t.Fatalf("unexpected PUT response: %+v", synced1)
	}
	b1ID := synced1.Blocks[1].ID

	// 4. PUT /api/pages/{id}/blocks swaps b0 and b1 (positions omitted -> defaults to array index).
	rec = doJSONRequest(t, muxA, http.MethodPut, "/api/pages/"+created.ID.String()+"/blocks", map[string]any{
		"blocks": []map[string]any{
			{"id": b1ID.String(), "text": "Promoted First Line"},
			{"id": b0ID.String(), "text": "First Title\nline 2"},
		},
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("PUT swap status = %d, want 200 (body=%s)", rec.Code, rec.Body.String())
	}

	// 5. GET /api/pages/{id} returns swapped blocks in position ASC order.
	rec = doJSONRequest(t, muxA, http.MethodGet, "/api/pages/"+created.ID.String(), nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/pages/{id} status = %d, want 200", rec.Code)
	}
	var fetched pageDetailJSON
	decodeBody(t, rec, &fetched)
	if len(fetched.Blocks) != 2 || fetched.Blocks[0].ID != b1ID || fetched.Blocks[1].ID != b0ID {
		t.Fatalf("unexpected GET detail after swap: %+v", fetched)
	}

	// 6. GET /api/pages derives title_line from block 0 first line.
	rec = doJSONRequest(t, muxA, http.MethodGet, "/api/pages", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/pages status = %d, want 200", rec.Code)
	}
	decodeBody(t, rec, &listResp)
	if len(listResp.Pages) != 1 || listResp.Pages[0].TitleLine != "Promoted First Line" {
		t.Fatalf("unexpected GET /api/pages list: %+v", listResp.Pages)
	}

	// 7. Tenant isolation: userB gets 404 on userA's page and cannot reuse userA's block ID.
	rec = doJSONRequest(t, muxB, http.MethodGet, "/api/pages/"+created.ID.String(), nil)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("userB GET userA page status = %d, want 404", rec.Code)
	}
	rec = doJSONRequest(t, muxB, http.MethodPut, "/api/pages/"+created.ID.String()+"/blocks", map[string]any{
		"blocks": []map[string]any{{"text": "hijack"}},
	})
	if rec.Code != http.StatusNotFound {
		t.Fatalf("userB PUT userA page status = %d, want 404", rec.Code)
	}

	rec = doJSONRequest(t, muxB, http.MethodPost, "/api/pages", nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("userB POST /api/pages status = %d, want 201", rec.Code)
	}
	var pageB pageDetailJSON
	decodeBody(t, rec, &pageB)

	rec = doJSONRequest(t, muxB, http.MethodPut, "/api/pages/"+pageB.ID.String()+"/blocks", map[string]any{
		"blocks": []map[string]any{{"id": b0ID.String(), "text": "cross-user block id"}},
	})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("userB PUT with userA block ID status = %d, want 400", rec.Code)
	}
}

func doJSONRequest(t *testing.T, h http.Handler, method, path string, payload any) *httptest.ResponseRecorder {
	t.Helper()
	var body bytes.Buffer
	if payload != nil {
		if err := json.NewEncoder(&body).Encode(payload); err != nil {
			t.Fatalf("encode request payload: %v", err)
		}
	}
	req := httptest.NewRequestWithContext(t.Context(), method, path, &body)
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func decodeBody(t *testing.T, rec *httptest.ResponseRecorder, dst any) {
	t.Helper()
	if err := json.NewDecoder(rec.Body).Decode(dst); err != nil {
		t.Fatalf("decode response body (%s): %v", rec.Body.String(), err)
	}
}
