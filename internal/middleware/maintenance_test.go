package middleware_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/mochammadbagas/mmdbconnect-go-service/internal/middleware"
	"github.com/mochammadbagas/mmdbconnect-go-service/internal/models"
	"github.com/mochammadbagas/mmdbconnect-go-service/internal/utils"
)

type mockMaintenanceProvider struct {
	state models.MaintenanceModeSetting
	err   error
}

func (m mockMaintenanceProvider) GetMaintenanceMode(ctx context.Context) (models.MaintenanceModeSetting, error) {
	return m.state, m.err
}

func TestMaintenanceModeMiddleware(t *testing.T) {
	okHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	t.Run("blocks public routes with 503 and Retry-After when enabled", func(t *testing.T) {
		mw := middleware.MaintenanceMode(mockMaintenanceProvider{
			state: models.MaintenanceModeSetting{
				Enabled:           true,
				Message:           "Scheduled maintenance",
				RetryAfterSeconds: 1800,
			},
		}, "", nil)(okHandler)

		req := httptest.NewRequest(http.MethodGet, "/api/v1/articles", nil)
		rec := httptest.NewRecorder()
		mw.ServeHTTP(rec, req)

		if rec.Code != http.StatusServiceUnavailable {
			t.Fatalf("expected 503, got %d", rec.Code)
		}
		if got := rec.Header().Get("Retry-After"); got != "1800" {
			t.Fatalf("expected Retry-After=1800, got %q", got)
		}
		if got := rec.Header().Get("Cache-Control"); got != "no-store" {
			t.Fatalf("expected Cache-Control=no-store, got %q", got)
		}

		var body map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("invalid JSON body: %v", err)
		}
		if body["code"] != "MAINTENANCE_MODE" {
			t.Fatalf("expected code MAINTENANCE_MODE, got %v", body["code"])
		}
	})

	t.Run("allows health, auth, admin, uploads, and public settings when enabled", func(t *testing.T) {
		mw := middleware.MaintenanceMode(mockMaintenanceProvider{
			state: models.MaintenanceModeSetting{Enabled: true},
		}, "", nil)(okHandler)

		allowedPaths := []string{
			"/health",
			"/health/live",
			"/health/ready",
			"/api/v1/settings/public",
			"/api/v1/auth/login",
			"/api/v1/admin/settings/maintenance_mode",
			"/uploads/logo.png",
		}
		for _, p := range allowedPaths {
			req := httptest.NewRequest(http.MethodGet, p, nil)
			rec := httptest.NewRecorder()
			mw.ServeHTTP(rec, req)
			if rec.Code != http.StatusOK {
				t.Errorf("expected path %s to bypass maintenance mode with 200, got %d", p, rec.Code)
			}
		}
	})

	t.Run("allows active admin and super_admin to preview public routes while blocking regular and suspended users", func(t *testing.T) {
		middleware.ClearUserPermissionCache("")
		defer middleware.ClearUserPermissionCache("")

		jwtSecret := "test-maintenance-secret-32-chars-minimum"
		repo := &mockUserRepoForAuth{
			users: map[string]*models.User{
				"01ARZ3NDEKTSV4RRFFQ69G5FA1": {ID: "01ARZ3NDEKTSV4RRFFQ69G5FA1", Status: models.StatusActive},
				"01ARZ3NDEKTSV4RRFFQ69G5FA2": {ID: "01ARZ3NDEKTSV4RRFFQ69G5FA2", Status: models.StatusActive},
				"01ARZ3NDEKTSV4RRFFQ69G5FA3": {ID: "01ARZ3NDEKTSV4RRFFQ69G5FA3", Status: models.StatusActive},
				"01ARZ3NDEKTSV4RRFFQ69G5FA4": {ID: "01ARZ3NDEKTSV4RRFFQ69G5FA4", Status: models.StatusSuspended},
			},
			roles: map[string][]string{
				"01ARZ3NDEKTSV4RRFFQ69G5FA1": {models.RoleSuperAdmin},
				"01ARZ3NDEKTSV4RRFFQ69G5FA2": {models.RoleAdmin},
				"01ARZ3NDEKTSV4RRFFQ69G5FA3": {models.RoleUser},
				"01ARZ3NDEKTSV4RRFFQ69G5FA4": {models.RoleAdmin},
			},
			perms: map[string][]string{},
		}

		superAdminToken, _ := utils.GenerateAccessToken(jwtSecret, time.Minute*15, "01ARZ3NDEKTSV4RRFFQ69G5FA1", "sa", "sa@test.com", models.RoleSuperAdmin, models.RoleSuperAdmin)
		adminToken, _ := utils.GenerateAccessToken(jwtSecret, time.Minute*15, "01ARZ3NDEKTSV4RRFFQ69G5FA2", "adm", "adm@test.com", models.RoleAdmin, models.RoleAdmin)
		userToken, _ := utils.GenerateAccessToken(jwtSecret, time.Minute*15, "01ARZ3NDEKTSV4RRFFQ69G5FA3", "usr", "usr@test.com", models.RoleUser, models.RoleUser)
		suspendedAdminToken, _ := utils.GenerateAccessToken(jwtSecret, time.Minute*15, "01ARZ3NDEKTSV4RRFFQ69G5FA4", "susp", "susp@test.com", models.RoleAdmin, models.RoleAdmin)

		mw := middleware.MaintenanceMode(mockMaintenanceProvider{
			state: models.MaintenanceModeSetting{Enabled: true, RetryAfterSeconds: 600},
		}, jwtSecret, repo)(okHandler)

		cases := []struct {
			name       string
			authHeader string
			wantCode   int
			wantCC     string
		}{
			{"no token", "", http.StatusServiceUnavailable, "no-store"},
			{"invalid token", "Bearer invalid.jwt.token", http.StatusServiceUnavailable, "no-store"},
			{"regular user token", "Bearer " + userToken, http.StatusServiceUnavailable, "no-store"},
			{"suspended admin token", "Bearer " + suspendedAdminToken, http.StatusServiceUnavailable, "no-store"},
			{"active admin token", "Bearer " + adminToken, http.StatusOK, "private, no-store"},
			{"active super_admin token", "Bearer " + superAdminToken, http.StatusOK, "private, no-store"},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				req := httptest.NewRequest(http.MethodGet, "/api/v1/articles", nil)
				if tc.authHeader != "" {
					req.Header.Set("Authorization", tc.authHeader)
				}
				rec := httptest.NewRecorder()
				mw.ServeHTTP(rec, req)

				if rec.Code != tc.wantCode {
					t.Fatalf("expected %d, got %d", tc.wantCode, rec.Code)
				}
				if gotCC := rec.Header().Get("Cache-Control"); gotCC != tc.wantCC {
					t.Fatalf("expected Cache-Control=%q, got %q", tc.wantCC, gotCC)
				}
				if tc.wantCode == http.StatusOK {
					if gotVary := rec.Header().Get("Vary"); gotVary != "Authorization" {
						t.Fatalf("expected Vary=Authorization, got %q", gotVary)
					}
				}
			})
		}
	})

	t.Run("fails open on transient provider error", func(t *testing.T) {
		mw := middleware.MaintenanceMode(mockMaintenanceProvider{
			err: errors.New("db hiccup"),
		}, "", nil)(okHandler)

		req := httptest.NewRequest(http.MethodGet, "/api/v1/articles", nil)
		rec := httptest.NewRecorder()
		mw.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected fail-open 200, got %d", rec.Code)
		}
	})
}
