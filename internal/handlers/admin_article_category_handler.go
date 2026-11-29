package handlers

import (
	"errors"
	"log/slog"
	"net/http"
	"strings"

	"github.com/mochammadbagas/mmdbconnect-go-service/internal/models"
	"github.com/mochammadbagas/mmdbconnect-go-service/internal/service"
	"github.com/mochammadbagas/mmdbconnect-go-service/internal/utils"

	"github.com/go-chi/chi/v5"
)

type AdminArticleCategoryHandler struct {
	categorySvc service.ArticleCategoryServiceInterface
}

func NewAdminArticleCategoryHandler(categorySvc service.ArticleCategoryServiceInterface) *AdminArticleCategoryHandler {
	return &AdminArticleCategoryHandler{categorySvc: categorySvc}
}

// List handles GET /api/v1/admin/article-categories
func (h *AdminArticleCategoryHandler) List(w http.ResponseWriter, r *http.Request) {
	categories, err := h.categorySvc.List(r.Context())
	if err != nil {
		slog.ErrorContext(r.Context(), "failed to fetch article categories", slog.Any("error", err))
		utils.Error(w, http.StatusInternalServerError, "failed to fetch article categories")
		return
	}
	utils.JSON(w, http.StatusOK, categories)
}

// Get handles GET /api/v1/admin/article-categories/{id}
func (h *AdminArticleCategoryHandler) Get(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(chi.URLParam(r, "id"))
	if !utils.IsValidULID(id) {
		utils.ErrorCode(w, http.StatusBadRequest, "INVALID_ID", "invalid article category ID, must be a 26-character ULID")
		return
	}

	category, err := h.categorySvc.GetByID(r.Context(), id)
	if err != nil {
		if errors.Is(err, service.ErrArticleCategoryNotFound) {
			utils.ErrorCode(w, http.StatusNotFound, "ARTICLE_CATEGORY_NOT_FOUND", err.Error())
			return
		}
		slog.ErrorContext(r.Context(), "failed to fetch article category", slog.String("id", id), slog.Any("error", err))
		utils.ErrorCode(w, http.StatusInternalServerError, "FETCH_ERROR", "failed to fetch article category")
		return
	}

	utils.JSON(w, http.StatusOK, category)
}

// Create handles POST /api/v1/admin/article-categories
func (h *AdminArticleCategoryHandler) Create(w http.ResponseWriter, r *http.Request) {
	var input models.ArticleCategoryInput
	if err := utils.DecodeJSON(w, r, &input); err != nil {
		utils.HandleDecodeError(w, err)
		return
	}

	cat, err := h.categorySvc.Create(r.Context(), input)
	if err != nil {
		if errors.Is(err, service.ErrArticleCategorySlugExists) {
			utils.ErrorCode(w, http.StatusConflict, "ARTICLE_CATEGORY_SLUG_EXISTS", err.Error())
			return
		}
		utils.ValidationError(w, err)
		return
	}

	utils.JSON(w, http.StatusCreated, cat)
}

// Update handles PUT /api/v1/admin/article-categories/{id}
func (h *AdminArticleCategoryHandler) Update(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(chi.URLParam(r, "id"))
	if !utils.IsValidULID(id) {
		utils.ErrorCode(w, http.StatusBadRequest, "INVALID_ID", "invalid article category ID, must be a 26-character ULID")
		return
	}

	var input models.ArticleCategoryInput
	if err := utils.DecodeJSON(w, r, &input); err != nil {
		utils.HandleDecodeError(w, err)
		return
	}

	cat, err := h.categorySvc.Update(r.Context(), id, input)
	if err != nil {
		if errors.Is(err, service.ErrArticleCategoryNotFound) {
			utils.ErrorCode(w, http.StatusNotFound, "ARTICLE_CATEGORY_NOT_FOUND", err.Error())
			return
		}
		if errors.Is(err, service.ErrArticleCategorySlugExists) {
			utils.ErrorCode(w, http.StatusConflict, "ARTICLE_CATEGORY_SLUG_EXISTS", err.Error())
			return
		}
		utils.ValidationError(w, err)
		return
	}

	utils.JSON(w, http.StatusOK, cat)
}

// Delete handles DELETE /api/v1/admin/article-categories/{id}
func (h *AdminArticleCategoryHandler) Delete(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(chi.URLParam(r, "id"))
	if !utils.IsValidULID(id) {
		utils.ErrorCode(w, http.StatusBadRequest, "INVALID_ID", "invalid article category ID, must be a 26-character ULID")
		return
	}

	if err := h.categorySvc.Delete(r.Context(), id); err != nil {
		if errors.Is(err, service.ErrArticleCategoryNotFound) {
			utils.ErrorCode(w, http.StatusNotFound, "ARTICLE_CATEGORY_NOT_FOUND", err.Error())
			return
		}
		if errors.Is(err, service.ErrArticleCategoryHasArticles) {
			utils.ErrorCode(w, http.StatusConflict, "ARTICLE_CATEGORY_IN_USE", err.Error())
			return
		}
		slog.ErrorContext(r.Context(), "failed to delete article category", slog.String("id", id), slog.Any("error", err))
		utils.Error(w, http.StatusInternalServerError, "failed to delete article category")
		return
	}

	utils.JSON(w, http.StatusOK, map[string]string{
		"message": "article category deleted successfully",
	})
}
