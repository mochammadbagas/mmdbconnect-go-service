package middleware

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/mochammadbagas/mmdbconnect-go-service/internal/models"
	"github.com/mochammadbagas/mmdbconnect-go-service/internal/repository"
)

// MaintenanceProvider provides the current maintenance mode state.
type MaintenanceProvider interface {
	GetMaintenanceMode(ctx context.Context) (models.MaintenanceModeSetting, error)
}

type maintenanceErrorResponse struct {
	Code    string                  `json:"code"`
	Error   string                  `json:"error"`
	Message string                  `json:"message"`
	Data    maintenanceResponseData `json:"data"`
}

type maintenanceResponseData struct {
	Message        string     `json:"message"`
	EstimatedEndAt *time.Time `json:"estimated_end_at,omitempty"`
}

// MaintenanceMode returns HTTP 503 Service Unavailable with Retry-After for public endpoints
// while keeping health probes, auth endpoints, admin routes, static uploads, public settings,
// and active admin/super_admin preview requests accessible.
func MaintenanceMode(provider MaintenanceProvider, jwtSecret string, userRepo repository.UserRepository) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if provider == nil || isMaintenanceBypassPath(r.URL.Path) {
				next.ServeHTTP(w, r)
				return
			}

			state, err := provider.GetMaintenanceMode(r.Context())
			if err != nil {
				// Fail-open on transient store errors so health/DB hiccups do not lock out traffic unexpectedly.
				slog.WarnContext(r.Context(), "failed to read maintenance mode state", slog.Any("error", err))
				next.ServeHTTP(w, r)
				return
			}

			if !state.Enabled {
				next.ServeHTTP(w, r)
				return
			}

			if isActiveAdminOrSuperAdmin(r.Context(), jwtSecret, r.Header.Get("Authorization"), userRepo) {
				w.Header().Set("Cache-Control", "private, no-store")
				w.Header().Add("Vary", "Authorization")
				next.ServeHTTP(w, r)
				return
			}

			retryAfter := state.RetryAfterSeconds
			if retryAfter <= 0 {
				retryAfter = 3600
			}
			msg := strings.TrimSpace(state.Message)
			if msg == "" {
				msg = "The site is currently undergoing scheduled maintenance. Please check back soon."
			}

			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("Retry-After", strconv.Itoa(retryAfter))
			w.Header().Set("Cache-Control", "no-store")
			w.WriteHeader(http.StatusServiceUnavailable)
			_ = json.NewEncoder(w).Encode(maintenanceErrorResponse{
				Code:    "MAINTENANCE_MODE",
				Error:   msg,
				Message: msg,
				Data: maintenanceResponseData{
					Message:        msg,
					EstimatedEndAt: state.EstimatedEndAt,
				},
			})
		})
	}
}

func isMaintenanceBypassPath(path string) bool {
	if path == "/health" || path == "/health/live" || path == "/health/ready" {
		return true
	}
	if path == "/api/v1/settings/public" {
		return true
	}
	if strings.HasPrefix(path, "/api/v1/auth/") || path == "/api/v1/auth" {
		return true
	}
	if strings.HasPrefix(path, "/api/v1/admin/") || path == "/api/v1/admin" {
		return true
	}
	if strings.HasPrefix(path, "/uploads/") || path == "/uploads" {
		return true
	}
	return false
}
