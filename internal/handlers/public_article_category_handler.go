package handlers

import (
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/mochammadbagas/mmdbconnect-go-service/internal/models"
	"github.com/mochammadbagas/mmdbconnect-go-service/internal/service"
	"github.com/mochammadbagas/mmdbconnect-go-service/internal/utils"

	"github.com/go-chi/chi/v5"
)

type PublicArticleCategoryHandler struct {
	categorySvc service.ArticleCategoryServiceInterface
	articleSvc  service.ArticleServiceInterface
}

func NewPublicArticleCategoryHandler(
	categorySvc service.ArticleCategoryServiceInterface,
	articleSvc service.ArticleServiceInterface,
) *PublicArticleCategoryHandler {
	return &PublicArticleCategoryHandler{
		categorySvc: categorySvc,
		articleSvc:  articleSvc,
	}
}

// List handles GET /api/v1/article-categories
func (h *PublicArticleCategoryHandler) List(w http.ResponseWriter, r *http.Request) {
	categories, err := h.categorySvc.ListPublic(r.Context())
	if err != nil {
		slog.ErrorContext(r.Context(), "failed to fetch public article categories", slog.Any("error", err))
		utils.ErrorCode(w, http.StatusInternalServerError, "FETCH_ERROR", "failed to fetch article categories")
		return
	}
	utils.JSON(w, http.StatusOK, categories)
}

// ListArticlesByCategory handles GET /api/v1/article-categories/{slug}/articles and GET /article-categories/{slug}
func (h *PublicArticleCategoryHandler) ListArticlesByCategory(w http.ResponseWriter, r *http.Request) {
	slug := strings.TrimSpace(chi.URLParam(r, "slug"))
	if slug == "" {
		utils.ErrorCode(w, http.StatusBadRequest, "INVALID_SLUG", "article category slug is required")
		return
	}

	if _, err := h.categorySvc.GetBySlug(r.Context(), slug); err != nil {
		if errors.Is(err, service.ErrArticleCategoryNotFound) {
			utils.ErrorCode(w, http.StatusNotFound, "ARTICLE_CATEGORY_NOT_FOUND", err.Error())
			return
		}
		slog.ErrorContext(r.Context(), "failed to verify article category slug", slog.String("slug", slug), slog.Any("error", err))
		utils.ErrorCode(w, http.StatusInternalServerError, "FETCH_ERROR", "failed to fetch article category")
		return
	}

	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	if page < 1 {
		page = 1
	}
	perPage, _ := strconv.Atoi(r.URL.Query().Get("per_page"))
	if perPage < 1 || perPage > 100 {
		perPage = 10
	}

	filter := models.ArticleFilter{
		CategorySlug: slug,
		TagSlug:      r.URL.Query().Get("tag"),
		Search:       r.URL.Query().Get("search"),
		Page:         page,
		PerPage:      perPage,
	}

	if featuredStr := r.URL.Query().Get("is_featured"); featuredStr != "" {
		isFeatured := featuredStr == "true" || featuredStr == "1"
		filter.IsFeatured = &isFeatured
	}

	articles, total, err := h.articleSvc.ListPublic(r.Context(), filter)
	if err != nil {
		slog.ErrorContext(r.Context(), "failed to fetch articles by category", slog.String("slug", slug), slog.Any("error", err))
		utils.ErrorCode(w, http.StatusInternalServerError, "FETCH_ERROR", "failed to fetch article category articles")
		return
	}

	pagination := utils.BuildPagination(page, perPage, total)
	utils.JSON(w, http.StatusOK, utils.PaginatedResponse{
		Data:       articles,
		Pagination: pagination,
	})
}
