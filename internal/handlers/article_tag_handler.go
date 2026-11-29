package handlers

import (
	"errors"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/mochammadbagas/mmdbconnect-go-service/internal/models"
	"github.com/mochammadbagas/mmdbconnect-go-service/internal/service"
	"github.com/mochammadbagas/mmdbconnect-go-service/internal/utils"
)

type ArticleTagHandler struct {
	tagSvc service.ArticleTagServiceInterface
}

func NewArticleTagHandler(tagSvc service.ArticleTagServiceInterface) *ArticleTagHandler {
	return &ArticleTagHandler{tagSvc: tagSvc}
}

// ListPublic handles GET /api/v1/article-tags (counting published articles only)
func (h *ArticleTagHandler) ListPublic(w http.ResponseWriter, r *http.Request) {
	tags, err := h.tagSvc.ListPublic(r.Context())
	if err != nil {
		utils.ErrorCode(w, http.StatusInternalServerError, "LIST_ERROR", "failed to fetch article tags")
		return
	}
	utils.JSON(w, http.StatusOK, tags)
}

// List handles GET /api/v1/admin/article-tags
func (h *ArticleTagHandler) List(w http.ResponseWriter, r *http.Request) {
	tags, err := h.tagSvc.List(r.Context())
	if err != nil {
		utils.ErrorCode(w, http.StatusInternalServerError, "LIST_ERROR", "failed to fetch article tags")
		return
	}
	utils.JSON(w, http.StatusOK, tags)
}

// Get handles GET /api/v1/admin/article-tags/{id}
func (h *ArticleTagHandler) Get(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(chi.URLParam(r, "id"))
	if !utils.IsValidULID(id) {
		utils.ErrorCode(w, http.StatusBadRequest, "INVALID_ID", "invalid article tag ID, must be a 26-character ULID")
		return
	}

	tag, err := h.tagSvc.GetByID(r.Context(), id)
	if err != nil {
		if errors.Is(err, service.ErrArticleTagNotFound) {
			utils.ErrorCode(w, http.StatusNotFound, "ARTICLE_TAG_NOT_FOUND", err.Error())
			return
		}
		utils.ErrorCode(w, http.StatusInternalServerError, "FETCH_ERROR", "failed to fetch article tag")
		return
	}

	utils.JSON(w, http.StatusOK, tag)
}

// Create handles POST /api/v1/admin/article-tags
func (h *ArticleTagHandler) Create(w http.ResponseWriter, r *http.Request) {
	var input models.ArticleTagInput
	if err := utils.DecodeJSON(w, r, &input); err != nil {
		utils.HandleDecodeError(w, err)
		return
	}

	tag, err := h.tagSvc.Create(r.Context(), input)
	if err != nil {
		if errors.Is(err, service.ErrArticleTagSlugExists) {
			utils.ErrorCode(w, http.StatusConflict, "ARTICLE_TAG_SLUG_EXISTS", err.Error())
			return
		}
		utils.ValidationError(w, err)
		return
	}

	utils.JSON(w, http.StatusCreated, tag)
}

// Update handles PUT /api/v1/admin/article-tags/{id}
func (h *ArticleTagHandler) Update(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(chi.URLParam(r, "id"))
	if !utils.IsValidULID(id) {
		utils.ErrorCode(w, http.StatusBadRequest, "INVALID_ID", "invalid article tag ID, must be a 26-character ULID")
		return
	}

	var input models.ArticleTagInput
	if err := utils.DecodeJSON(w, r, &input); err != nil {
		utils.HandleDecodeError(w, err)
		return
	}

	tag, err := h.tagSvc.Update(r.Context(), id, input)
	if err != nil {
		if errors.Is(err, service.ErrArticleTagNotFound) {
			utils.ErrorCode(w, http.StatusNotFound, "ARTICLE_TAG_NOT_FOUND", err.Error())
			return
		}
		if errors.Is(err, service.ErrArticleTagSlugExists) {
			utils.ErrorCode(w, http.StatusConflict, "ARTICLE_TAG_SLUG_EXISTS", err.Error())
			return
		}
		utils.ValidationError(w, err)
		return
	}

	utils.JSON(w, http.StatusOK, tag)
}

// Delete handles DELETE /api/v1/admin/article-tags/{id}
func (h *ArticleTagHandler) Delete(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(chi.URLParam(r, "id"))
	if !utils.IsValidULID(id) {
		utils.ErrorCode(w, http.StatusBadRequest, "INVALID_ID", "invalid article tag ID, must be a 26-character ULID")
		return
	}

	if err := h.tagSvc.Delete(r.Context(), id); err != nil {
		if errors.Is(err, service.ErrArticleTagNotFound) {
			utils.ErrorCode(w, http.StatusNotFound, "ARTICLE_TAG_NOT_FOUND", err.Error())
			return
		}
		utils.ErrorCode(w, http.StatusInternalServerError, "DELETE_ERROR", "failed to delete article tag")
		return
	}

	utils.JSON(w, http.StatusOK, map[string]string{
		"message": "article tag deleted successfully",
	})
}
