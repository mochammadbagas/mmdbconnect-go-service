package handlers

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"path/filepath"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/mochammadbagas/mmdbconnect-go-service/internal/middleware"
	"github.com/mochammadbagas/mmdbconnect-go-service/internal/models"
	"github.com/mochammadbagas/mmdbconnect-go-service/internal/service"
	"github.com/mochammadbagas/mmdbconnect-go-service/internal/storage"
	"github.com/mochammadbagas/mmdbconnect-go-service/internal/utils"
)

type SettingHandler struct {
	settingSvc service.SettingServiceInterface
	storage    storage.Storage
}

func NewSettingHandler(settingSvc service.SettingServiceInterface, store ...storage.Storage) *SettingHandler {
	var s storage.Storage
	if len(store) > 0 {
		s = store[0]
	}
	return &SettingHandler{settingSvc: settingSvc, storage: s}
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

// UploadAsset handles POST /api/v1/admin/settings/assets/{slot}
func (h *SettingHandler) UploadAsset(w http.ResponseWriter, r *http.Request) {
	slot := strings.TrimSpace(chi.URLParam(r, "slot"))
	if !models.IsValidSettingAssetSlot(slot) {
		utils.ErrorCode(w, http.StatusBadRequest, "INVALID_ASSET_SLOT", "invalid asset slot; allowed: logo, favicon, og_image, resume")
		return
	}

	adminUserID := middleware.GetUserIDFromContext(r.Context())
	if adminUserID == "" {
		utils.ErrorCode(w, http.StatusUnauthorized, "UNAUTHORIZED", "authentication required")
		return
	}

	if h.storage == nil {
		utils.ErrorCode(w, http.StatusInternalServerError, "STORAGE_UNAVAILABLE", "file storage is not configured")
		return
	}

	var maxSize int64 = 10 << 20 // 10MB for logo, og_image, resume
	if slot == "favicon" {
		maxSize = 2 << 20 // 2MB for favicon
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxSize)
	if err := r.ParseMultipartForm(maxSize); err != nil {
		utils.ErrorCode(w, http.StatusBadRequest, "FILE_TOO_LARGE", "file is too large or invalid multipart format")
		return
	}

	file, header, err := r.FormFile("file")
	if err != nil {
		utils.ErrorCode(w, http.StatusBadRequest, "FILE_REQUIRED", "file field is required")
		return
	}
	defer file.Close()

	ext := strings.ToLower(filepath.Ext(header.Filename))
	buf := make([]byte, 512)
	n, err := file.Read(buf)
	if err != nil && err != io.EOF {
		utils.ErrorCode(w, http.StatusBadRequest, "INVALID_FILE", "failed to read file header")
		return
	}

	mimeType, ok := validateSettingAssetFile(slot, ext, buf[:n])
	if !ok {
		utils.ErrorCode(w, http.StatusBadRequest, "INVALID_MIME", "invalid file type or spoofed content for slot "+slot)
		return
	}

	if seeker, ok := file.(io.Seeker); ok {
		if _, err := seeker.Seek(0, io.SeekStart); err != nil {
			utils.ErrorCode(w, http.StatusInternalServerError, "STREAM_ERROR", "failed to process file stream")
			return
		}
	} else {
		utils.ErrorCode(w, http.StatusInternalServerError, "STREAM_ERROR", "file stream does not support seek")
		return
	}

	uniqueName := fmt.Sprintf("%s_%s%s", slot, utils.NewULID(), ext)
	fileURL, err := h.storage.Upload(r.Context(), file, uniqueName, mimeType)
	if err != nil {
		slog.ErrorContext(r.Context(), "failed to upload setting asset", slog.String("slot", slot), slog.Any("error", err))
		utils.ErrorCode(w, http.StatusInternalServerError, "UPLOAD_ERROR", "failed to upload asset")
		return
	}

	oldURL, err := h.settingSvc.UploadAsset(r.Context(), slot, fileURL, adminUserID)
	if err != nil {
		_ = h.storage.Delete(r.Context(), fileURL)
		slog.ErrorContext(r.Context(), "failed to persist setting asset", slog.String("slot", slot), slog.Any("error", err))
		utils.ErrorCode(w, http.StatusInternalServerError, "UPDATE_ERROR", "failed to save asset setting")
		return
	}

	if oldURL != "" && oldURL != fileURL {
		if delErr := h.storage.Delete(r.Context(), oldURL); delErr != nil {
			slog.WarnContext(r.Context(), "failed to delete old setting asset", slog.String("slot", slot), slog.String("old_url", oldURL), slog.Any("error", delErr))
		}
	}

	utils.JSON(w, http.StatusOK, models.SettingAssetResponse{
		Slot: slot,
		URL:  fileURL,
	})
}

// DeleteAsset handles DELETE /api/v1/admin/settings/assets/{slot}
func (h *SettingHandler) DeleteAsset(w http.ResponseWriter, r *http.Request) {
	slot := strings.TrimSpace(chi.URLParam(r, "slot"))
	if !models.IsValidSettingAssetSlot(slot) {
		utils.ErrorCode(w, http.StatusBadRequest, "INVALID_ASSET_SLOT", "invalid asset slot; allowed: logo, favicon, og_image, resume")
		return
	}

	adminUserID := middleware.GetUserIDFromContext(r.Context())
	if adminUserID == "" {
		utils.ErrorCode(w, http.StatusUnauthorized, "UNAUTHORIZED", "authentication required")
		return
	}

	oldURL, err := h.settingSvc.DeleteAsset(r.Context(), slot, adminUserID)
	if err != nil {
		slog.ErrorContext(r.Context(), "failed to delete setting asset", slog.String("slot", slot), slog.Any("error", err))
		utils.ErrorCode(w, http.StatusInternalServerError, "DELETE_ERROR", "failed to delete asset")
		return
	}

	if oldURL != "" && h.storage != nil {
		if delErr := h.storage.Delete(r.Context(), oldURL); delErr != nil {
			slog.WarnContext(r.Context(), "failed to delete old setting asset from storage", slog.String("slot", slot), slog.String("old_url", oldURL), slog.Any("error", delErr))
		}
	}

	utils.JSON(w, http.StatusOK, map[string]string{
		"message": "Asset deleted successfully",
	})
}

func validateSettingAssetFile(slot, ext string, header []byte) (string, bool) {
	detected := http.DetectContentType(header)
	switch slot {
	case "logo", "og_image":
		if ext != ".jpg" && ext != ".jpeg" && ext != ".png" && ext != ".webp" && ext != ".gif" {
			return "", false
		}
		if detected == "image/jpeg" || detected == "image/png" || detected == "image/webp" || detected == "image/gif" {
			return detected, true
		}
		return "", false
	case "favicon":
		if ext == ".ico" {
			if len(header) >= 4 && header[0] == 0x00 && header[1] == 0x00 && header[2] == 0x01 && header[3] == 0x00 {
				return "image/x-icon", true
			}
			return "", false
		}
		if ext != ".jpg" && ext != ".jpeg" && ext != ".png" && ext != ".webp" && ext != ".gif" {
			return "", false
		}
		if detected == "image/jpeg" || detected == "image/png" || detected == "image/webp" || detected == "image/gif" {
			return detected, true
		}
		return "", false
	case "resume":
		if ext != ".pdf" {
			return "", false
		}
		if bytes.HasPrefix(header, []byte("%PDF-")) {
			return "application/pdf", true
		}
		return "", false
	default:
		return "", false
	}
}
