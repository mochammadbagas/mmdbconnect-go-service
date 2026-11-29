package handlers

import (
	"errors"
	"log/slog"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/mochammadbagas/mmdbconnect-go-service/internal/middleware"
	"github.com/mochammadbagas/mmdbconnect-go-service/internal/models"
	"github.com/mochammadbagas/mmdbconnect-go-service/internal/service"
	"github.com/mochammadbagas/mmdbconnect-go-service/internal/utils"
)

type SettingHandler struct {
	settingSvc service.SettingServiceInterface
}

func NewSettingHandler(settingSvc service.SettingServiceInterface) *SettingHandler {
	return &SettingHandler{settingSvc: settingSvc}
}

// GetPublic handles GET /api/v1/settings/public
func (h *SettingHandler) GetPublic(w http.ResponseWriter, r *http.Request) {
	pub, err := h.settingSvc.GetPublicSettings(r.Context())
	if err != nil {
		slog.ErrorContext(r.Context(), "failed to fetch public settings", slog.Any("error", err))
		utils.ErrorCode(w, http.StatusInternalServerError, "FETCH_ERROR", "failed to fetch public settings")
		return
	}

	if pub.MaintenanceMode.Enabled {
		w.Header().Set("Cache-Control", "no-store")
	} else {
		w.Header().Set("Cache-Control", "public, max-age=30")
	}
	utils.JSON(w, http.StatusOK, pub)
}

// ListAdmin handles GET /api/v1/admin/settings
func (h *SettingHandler) ListAdmin(w http.ResponseWriter, r *http.Request) {
	items, err := h.settingSvc.ListAdmin(r.Context())
	if err != nil {
		slog.ErrorContext(r.Context(), "failed to list admin settings", slog.Any("error", err))
		utils.ErrorCode(w, http.StatusInternalServerError, "LIST_ERROR", "failed to retrieve settings")
		return
	}

	utils.JSON(w, http.StatusOK, items)
}

// GetAdmin handles GET /api/v1/admin/settings/{key}
func (h *SettingHandler) GetAdmin(w http.ResponseWriter, r *http.Request) {
	key := strings.TrimSpace(chi.URLParam(r, "key"))
	item, err := h.settingSvc.GetByKeyAdmin(r.Context(), key)
	if err != nil {
		if errors.Is(err, service.ErrInvalidSettingKey) {
			utils.ErrorCode(w, http.StatusNotFound, "SETTING_KEY_NOT_FOUND", err.Error())
			return
		}
		slog.ErrorContext(r.Context(), "failed to fetch setting", slog.String("key", key), slog.Any("error", err))
		utils.ErrorCode(w, http.StatusInternalServerError, "FETCH_ERROR", "failed to fetch setting")
		return
	}

	utils.JSON(w, http.StatusOK, item)
}

// UpdateAdmin handles PUT /api/v1/admin/settings/{key}
func (h *SettingHandler) UpdateAdmin(w http.ResponseWriter, r *http.Request) {
	key := strings.TrimSpace(chi.URLParam(r, "key"))

	var input models.UpdateSettingInput
	if err := utils.DecodeJSON(w, r, &input); err != nil {
		utils.HandleDecodeError(w, err)
		return
	}

	adminUserID := middleware.GetUserIDFromContext(r.Context())
	if adminUserID == "" {
		utils.ErrorCode(w, http.StatusUnauthorized, "UNAUTHORIZED", "authentication required")
		return
	}

	item, err := h.settingSvc.UpdateByKey(r.Context(), key, input.Value, adminUserID)
	if err != nil {
		if errors.Is(err, service.ErrInvalidSettingKey) {
			utils.ErrorCode(w, http.StatusNotFound, "SETTING_KEY_NOT_FOUND", err.Error())
			return
		}
		if errors.Is(err, service.ErrMediaNotFound) {
			utils.ErrorCode(w, http.StatusBadRequest, "MEDIA_NOT_FOUND", "referenced media asset does not exist")
			return
		}
		var valErrs utils.ValidationErrors
		if errors.As(err, &valErrs) {
			utils.ValidationError(w, err)
			return
		}
		slog.ErrorContext(r.Context(), "failed to update setting", slog.String("key", key), slog.Any("error", err))
		utils.ErrorCode(w, http.StatusInternalServerError, "UPDATE_ERROR", "failed to update setting")
		return
	}

	utils.JSON(w, http.StatusOK, item)
}
