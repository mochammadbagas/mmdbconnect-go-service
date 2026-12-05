package handlers_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/mochammadbagas/mmdbconnect-go-service/internal/config"
	"github.com/mochammadbagas/mmdbconnect-go-service/internal/handlers"
	"github.com/mochammadbagas/mmdbconnect-go-service/internal/middleware"
	"github.com/mochammadbagas/mmdbconnect-go-service/internal/models"
	"github.com/mochammadbagas/mmdbconnect-go-service/internal/repository"
	"github.com/mochammadbagas/mmdbconnect-go-service/internal/routes"
	"github.com/mochammadbagas/mmdbconnect-go-service/internal/service"
	"github.com/mochammadbagas/mmdbconnect-go-service/internal/utils"
)

type stubSettingRepo struct {
	items map[string]models.SettingRecord
}

func (s *stubSettingRepo) GetByKey(ctx context.Context, key string) (*models.SettingRecord, error) {
	rec, ok := s.items[key]
	if !ok {
		return nil, repository.ErrSettingNotFound
	}
	cp := rec
	return &cp, nil
}

func (s *stubSettingRepo) List(ctx context.Context) ([]models.SettingRecord, error) {
	out := make([]models.SettingRecord, 0, len(s.items))
	for _, rec := range s.items {
		out = append(out, rec)
	}
	return out, nil
}

func (s *stubSettingRepo) Upsert(ctx context.Context, record *models.SettingRecord) error {
	s.items[record.SettingKey] = *record
	return nil
}

func TestSettingEndpoints_PublicAdminAndMaintenanceToggle(t *testing.T) {
	settingRepo := &stubSettingRepo{items: make(map[string]models.SettingRecord)}
	mediaRepo := newTestMediaRepo()
	settingSvc := service.NewSettingService(settingRepo, mediaRepo)
	settingHandler := handlers.NewSettingHandler(settingSvc)

	userRepo := newTestUserRepo()
	adminID := utils.NewULID()
	_ = userRepo.Create(context.Background(), &models.User{
		ID:       adminID,
		Username: "admin",
		Email:    "admin@test.com",
		Role:     models.RoleSuperAdmin,
		Status:   models.StatusActive,
	})
	_ = userRepo.AssignRole(context.Background(), adminID, models.RoleSuperAdmin)

	regularID := utils.NewULID()
	_ = userRepo.Create(context.Background(), &models.User{
		ID:       regularID,
		Username: "reader",
		Email:    "reader@test.com",
		Role:     models.RoleAdmin,
		Status:   models.StatusActive,
	})
	_ = userRepo.AssignRole(context.Background(), regularID, models.RoleAdmin)

	cfg := &config.Config{
		JWTSecret:      "test-secret-key-at-least-32-characters-long",
		JWTAccessTTL:   15 * time.Minute,
		UploadDir:      t.TempDir(),
		AllowedOrigins: []string{"http://localhost:3000"},
	}

	articleRepo := newTestArticleRepo()
	catRepo := newTestArticleCategoryRepo()
	tagRepo := newTestArticleTagRepo()
	articleSvc := service.NewArticleService(articleRepo, catRepo, tagRepo)
	publicArticleHandler := handlers.NewPublicArticleHandler(articleSvc)

	router := routes.Setup(
		cfg,
		nil, nil, nil, publicArticleHandler, nil, nil, nil, nil, nil, nil, nil,
		settingHandler,
		settingSvc,
		userRepo,
	)

	adminToken, err := utils.GenerateAccessToken(cfg.JWTSecret, cfg.JWTAccessTTL, adminID, "admin", "admin@test.com", models.RoleSuperAdmin, models.RoleSuperAdmin)
	if err != nil {
		t.Fatalf("failed to generate admin token: %v", err)
	}
	noPermToken, err := utils.GenerateAccessToken(cfg.JWTSecret, cfg.JWTAccessTTL, regularID, "reader", "reader@test.com", models.RoleAdmin, models.RoleAdmin)
	if err != nil {
		t.Fatalf("failed to generate regular token: %v", err)
	}

	// 1. Public settings readable without auth
	req := httptest.NewRequest(http.MethodGet, "/api/v1/settings/public", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for public settings, got %d: %s", rec.Code, rec.Body.String())
	}

	// 2. Non-privileged admin without settings.manage gets 403
	req = httptest.NewRequest(http.MethodGet, "/api/v1/admin/settings", nil)
	req.Header.Set("Authorization", "Bearer "+noPermToken)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 without settings.manage, got %d", rec.Code)
	}

	// 3. Unknown setting key returns 404 SETTING_KEY_NOT_FOUND
	req = httptest.NewRequest(http.MethodGet, "/api/v1/admin/settings/non_existent", nil)
	req.Header.Set("Authorization", "Bearer "+adminToken)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for unknown key, got %d", rec.Code)
	}

	// 4. Enable maintenance mode via PUT /api/v1/admin/settings/maintenance_mode
	payload := []byte(`{"value":{"enabled":true,"message":"Deploying v2","retry_after_seconds":600}}`)
	req = httptest.NewRequest(http.MethodPut, "/api/v1/admin/settings/maintenance_mode", bytes.NewReader(payload))
	req.Header.Set("Authorization", "Bearer "+adminToken)
	req.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on maintenance toggle, got %d: %s", rec.Code, rec.Body.String())
	}

	// 5. Public route now returns 503 MAINTENANCE_MODE with Retry-After for anonymous & non-admin users,
	//    while active admin / super_admin can preview public routes.
	req = httptest.NewRequest(http.MethodGet, "/api/v1/articles", nil)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 during maintenance mode, got %d", rec.Code)
	}
	if rec.Header().Get("Retry-After") != "600" {
		t.Fatalf("expected Retry-After=600, got %q", rec.Header().Get("Retry-After"))
	}

	// Regular user token still gets 503
	userID := utils.NewULID()
	_ = userRepo.Create(context.Background(), &models.User{
		ID:       userID,
		Username: "member",
		Email:    "member@test.com",
		Role:     models.RoleUser,
		Status:   models.StatusActive,
	})
	_ = userRepo.AssignRole(context.Background(), userID, models.RoleUser)
	userToken, _ := utils.GenerateAccessToken(cfg.JWTSecret, cfg.JWTAccessTTL, userID, "member", "member@test.com", models.RoleUser, models.RoleUser)

	req = httptest.NewRequest(http.MethodGet, "/api/v1/articles", nil)
	req.Header.Set("Authorization", "Bearer "+userToken)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 for regular user during maintenance, got %d", rec.Code)
	}

	// Active admin token bypasses maintenance mode on public route (200 OK)
	req = httptest.NewRequest(http.MethodGet, "/api/v1/articles", nil)
	req.Header.Set("Authorization", "Bearer "+noPermToken)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 OK for active admin bypassing maintenance mode, got %d: %s", rec.Code, rec.Body.String())
	}
	if rec.Header().Get("Cache-Control") != "private, no-store" {
		t.Fatalf("expected Cache-Control 'private, no-store' on admin bypass, got %q", rec.Header().Get("Cache-Control"))
	}

	// 6. /api/v1/settings/public still returns 200 with Cache-Control: no-store
	req = httptest.NewRequest(http.MethodGet, "/api/v1/settings/public", nil)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("expected 200 & no-store on /settings/public during maintenance, got %d / %q", rec.Code, rec.Header().Get("Cache-Control"))
	}

	// 7. Invalid media_id in site_profile returns 400 MEDIA_NOT_FOUND
	badMediaPayload := []byte(`{"value":{"site_name":"MySite","logo_media_id":"` + utils.NewULID() + `"}}`)
	req = httptest.NewRequest(http.MethodPut, "/api/v1/admin/settings/site_profile", bytes.NewReader(badMediaPayload))
	req.Header.Set("Authorization", "Bearer "+adminToken)
	req.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 MEDIA_NOT_FOUND, got %d: %s", rec.Code, rec.Body.String())
	}
	var errResp map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &errResp)
	if errResp["code"] != "MEDIA_NOT_FOUND" {
		t.Fatalf("expected MEDIA_NOT_FOUND code, got %v", errResp["code"])
	}
}

type mockSettingStorage struct {
	uploaded []string
	deleted  []string
}

func (m *mockSettingStorage) Upload(ctx context.Context, file io.Reader, filename string, contentType string) (string, error) {
	m.uploaded = append(m.uploaded, filename)
	return "https://media.example.com/" + filename, nil
}

func (m *mockSettingStorage) Delete(ctx context.Context, fileURLOrKey string) error {
	m.deleted = append(m.deleted, fileURLOrKey)
	return nil
}

func TestSettingHandler_UploadAndDeleteAsset(t *testing.T) {
	store := &mockSettingStorage{}
	settingRepo := &stubSettingRepo{items: make(map[string]models.SettingRecord)}
	settingSvc := service.NewSettingService(settingRepo, nil)
	h := handlers.NewSettingHandler(settingSvc, store)

	// 1. Upload valid PNG for logo
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	fw, _ := mw.CreateFormFile("file", "brand.png")
	// Valid 8-byte PNG header
	_, _ = fw.Write([]byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A})
	mw.Close()

	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/settings/assets/logo", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	ctx := context.WithValue(req.Context(), middleware.UserIDContextKey, "admin-1")
	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("slot", "logo")
	req = req.WithContext(context.WithValue(ctx, chi.RouteCtxKey, rctx))

	rec := httptest.NewRecorder()
	h.UploadAsset(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for valid logo upload, got %d: %s", rec.Code, rec.Body.String())
	}
	if len(store.uploaded) != 1 || !strings.HasPrefix(store.uploaded[0], "logo_") {
		t.Fatalf("expected lowercase logo_ prefix, got %v", store.uploaded)
	}

	// 2. Spoofed MIME for resume (.pdf extension with plain text) -> 400 INVALID_MIME
	var badBody bytes.Buffer
	bmw := multipart.NewWriter(&badBody)
	bfw, _ := bmw.CreateFormFile("file", "cv.pdf")
	_, _ = bfw.Write([]byte("not a pdf"))
	bmw.Close()

	reqBad := httptest.NewRequest(http.MethodPost, "/api/v1/admin/settings/assets/resume", &badBody)
	reqBad.Header.Set("Content-Type", bmw.FormDataContentType())
	ctxBad := context.WithValue(reqBad.Context(), middleware.UserIDContextKey, "admin-1")
	rctxBad := chi.NewRouteContext()
	rctxBad.URLParams.Add("slot", "resume")
	reqBad = reqBad.WithContext(context.WithValue(ctxBad, chi.RouteCtxKey, rctxBad))

	recBad := httptest.NewRecorder()
	h.UploadAsset(recBad, reqBad)
	if recBad.Code != http.StatusBadRequest || !strings.Contains(recBad.Body.String(), "INVALID_MIME") {
		t.Fatalf("expected 400 INVALID_MIME for spoofed PDF, got %d: %s", recBad.Code, recBad.Body.String())
	}

	// 3. Delete logo asset -> deletes from storage and clears URL
	reqDel := httptest.NewRequest(http.MethodDelete, "/api/v1/admin/settings/assets/logo", nil)
	ctxDel := context.WithValue(reqDel.Context(), middleware.UserIDContextKey, "admin-1")
	rctxDel := chi.NewRouteContext()
	rctxDel.URLParams.Add("slot", "logo")
	reqDel = reqDel.WithContext(context.WithValue(ctxDel, chi.RouteCtxKey, rctxDel))

	recDel := httptest.NewRecorder()
	h.DeleteAsset(recDel, reqDel)
	if recDel.Code != http.StatusOK {
		t.Fatalf("expected 200 on DeleteAsset, got %d: %s", recDel.Code, recDel.Body.String())
	}
	if len(store.deleted) != 1 {
		t.Fatalf("expected old logo to be deleted from storage, got %v", store.deleted)
	}
}
