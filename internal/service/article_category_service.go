package service

import (
	"context"
	"errors"
	"strings"

	"github.com/mochammadbagas/mmdbconnect-go-service/internal/models"
	"github.com/mochammadbagas/mmdbconnect-go-service/internal/repository"
	"github.com/mochammadbagas/mmdbconnect-go-service/internal/utils"
)

var (
	ErrArticleCategoryNotFound    = errors.New("article category not found")
	ErrArticleCategorySlugExists  = errors.New("article category slug is already in use")
	ErrArticleCategoryHasArticles = repository.ErrArticleCategoryHasArticles
)

// ArticleCategoryServiceInterface defines business actions for article category management and retrieval.
type ArticleCategoryServiceInterface interface {
	List(ctx context.Context) ([]models.ArticleCategory, error)
	ListPublic(ctx context.Context) ([]models.ArticleCategory, error)
	GetByID(ctx context.Context, id string) (*models.ArticleCategory, error)
	GetBySlug(ctx context.Context, slug string) (*models.ArticleCategory, error)
	Create(ctx context.Context, input models.ArticleCategoryInput) (*models.ArticleCategory, error)
	Update(ctx context.Context, id string, input models.ArticleCategoryInput) (*models.ArticleCategory, error)
	Delete(ctx context.Context, id string) error
}

type ArticleCategoryService struct {
	categoryRepo repository.ArticleCategoryRepository
}

func NewArticleCategoryService(categoryRepo repository.ArticleCategoryRepository) *ArticleCategoryService {
	return &ArticleCategoryService{categoryRepo: categoryRepo}
}

func resolveArticleCategorySlug(name, rawSlug string) string {
	slug := strings.TrimSpace(rawSlug)
	if slug == "" {
		return utils.GenerateSlugWithPrefix(name, "article-category", 120)
	}
	return utils.GenerateSlugWithPrefix(slug, "article-category", 120)
}

func (s *ArticleCategoryService) List(ctx context.Context) ([]models.ArticleCategory, error) {
	return s.categoryRepo.List(ctx)
}

func (s *ArticleCategoryService) ListPublic(ctx context.Context) ([]models.ArticleCategory, error) {
	return s.categoryRepo.ListPublic(ctx)
}

func (s *ArticleCategoryService) GetByID(ctx context.Context, id string) (*models.ArticleCategory, error) {
	cat, err := s.categoryRepo.GetByID(ctx, id)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return nil, ErrArticleCategoryNotFound
		}
		return nil, err
	}
	return cat, nil
}

func (s *ArticleCategoryService) GetBySlug(ctx context.Context, slug string) (*models.ArticleCategory, error) {
	cat, err := s.categoryRepo.GetBySlug(ctx, slug)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return nil, ErrArticleCategoryNotFound
		}
		return nil, err
	}
	return cat, nil
}

func (s *ArticleCategoryService) Create(ctx context.Context, input models.ArticleCategoryInput) (*models.ArticleCategory, error) {
	if err := input.Validate(); err != nil {
		return nil, err
	}

	slug := resolveArticleCategorySlug(input.Name, input.Slug)

	existing, err := s.categoryRepo.GetBySlug(ctx, slug)
	if err == nil && existing != nil {
		return nil, ErrArticleCategorySlugExists
	}

	cat := &models.ArticleCategory{
		Name:        strings.TrimSpace(input.Name),
		Slug:        slug,
		Description: input.Description,
	}

	if err := s.categoryRepo.Create(ctx, cat); err != nil {
		if errors.Is(err, repository.ErrDuplicate) {
			return nil, ErrArticleCategorySlugExists
		}
		return nil, err
	}

	return cat, nil
}

func (s *ArticleCategoryService) Update(ctx context.Context, id string, input models.ArticleCategoryInput) (*models.ArticleCategory, error) {
	if err := input.Validate(); err != nil {
		return nil, err
	}

	existing, err := s.categoryRepo.GetByID(ctx, id)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return nil, ErrArticleCategoryNotFound
		}
		return nil, err
	}

	slug := resolveArticleCategorySlug(input.Name, input.Slug)

	if slug != existing.Slug {
		collision, err := s.categoryRepo.GetBySlug(ctx, slug)
		if err == nil && collision != nil && collision.ID != id {
			return nil, ErrArticleCategorySlugExists
		}
	}

	existing.Name = strings.TrimSpace(input.Name)
	existing.Slug = slug
	existing.Description = input.Description

	if err := s.categoryRepo.Update(ctx, existing); err != nil {
		if errors.Is(err, repository.ErrDuplicate) {
			return nil, ErrArticleCategorySlugExists
		}
		return nil, err
	}

	return existing, nil
}

func (s *ArticleCategoryService) Delete(ctx context.Context, id string) error {
	_, err := s.categoryRepo.GetByID(ctx, id)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return ErrArticleCategoryNotFound
		}
		return err
	}

	articleCount, err := s.categoryRepo.CountArticlesByCategoryID(ctx, id)
	if err != nil {
		return err
	}
	if articleCount > 0 {
		return repository.ErrArticleCategoryHasArticles
	}

	return s.categoryRepo.Delete(ctx, id)
}
