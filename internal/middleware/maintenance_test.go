package middleware_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/mochammadbagas/mmdbconnect-go-service/internal/middleware"
	"github.com/mochammadbagas/mmdbconnect-go-service/internal/models"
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
		})(okHandler)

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

	t.Run("allows health, auth, admin, and public settings when enabled", func(t *testing.T) {
		mw := middleware.MaintenanceMode(mockMaintenanceProvider{
			state: models.MaintenanceModeSetting{Enabled: true},
		})(okHandler)

		allowedPaths := []string{
			"/health",
			"/health/live",
			"/health/ready",
			"/api/v1/settings/public",
			"/api/v1/auth/login",
			"/api/v1/admin/settings/maintenance_mode",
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

	t.Run("fails open on transient provider error", func(t *testing.T) {
		mw := middleware.MaintenanceMode(mockMaintenanceProvider{
			err: errors.New("db hiccup"),
		})(okHandler)

		req := httptest.NewRequest(http.MethodGet, "/api/v1/articles", nil)
		rec := httptest.NewRecorder()
		mw.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected fail-open 200, got %d", rec.Code)
		}
	})
}
