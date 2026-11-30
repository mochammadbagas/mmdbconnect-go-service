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
	ErrArticleTagNotFound   = repository.ErrArticleTagNotFound
	ErrArticleTagSlugExists = repository.ErrArticleTagSlugExists
)

type ArticleTagServiceInterface interface {
	List(ctx context.Context) ([]models.ArticleTag, error)
	ListPublic(ctx context.Context) ([]models.ArticleTag, error)
	GetByID(ctx context.Context, id string) (*models.ArticleTag, error)
	GetBySlug(ctx context.Context, slug string) (*models.ArticleTag, error)
	Create(ctx context.Context, input models.ArticleTagInput) (*models.ArticleTag, error)
	Update(ctx context.Context, id string, input models.ArticleTagInput) (*models.ArticleTag, error)
	Delete(ctx context.Context, id string) error
}

type ArticleTagService struct {
	tagRepo repository.ArticleTagRepository
}

func NewArticleTagService(tagRepo repository.ArticleTagRepository) *ArticleTagService {
	return &ArticleTagService{tagRepo: tagRepo}
}

func resolveArticleTagSlug(name, rawSlug string) string {
	slug := strings.TrimSpace(rawSlug)
	if slug == "" {
		return utils.GenerateSlugWithPrefix(name, "article-tag", 100)
	}
	return utils.GenerateSlugWithPrefix(slug, "article-tag", 100)
}

func (s *ArticleTagService) List(ctx context.Context) ([]models.ArticleTag, error) {
	return s.tagRepo.List(ctx)
}

func (s *ArticleTagService) ListPublic(ctx context.Context) ([]models.ArticleTag, error) {
	return s.tagRepo.ListPublic(ctx)
}

func (s *ArticleTagService) GetByID(ctx context.Context, id string) (*models.ArticleTag, error) {
	return s.tagRepo.GetByID(ctx, id)
}

func (s *ArticleTagService) GetBySlug(ctx context.Context, slug string) (*models.ArticleTag, error) {
	return s.tagRepo.GetBySlug(ctx, slug)
}

func (s *ArticleTagService) Create(ctx context.Context, input models.ArticleTagInput) (*models.ArticleTag, error) {
	if err := input.Validate(); err != nil {
		return nil, err
	}

	slug := resolveArticleTagSlug(input.Name, input.Slug)

	existing, err := s.tagRepo.GetBySlug(ctx, slug)
	if err == nil && existing != nil {
		return nil, ErrArticleTagSlugExists
	}

	tag := &models.ArticleTag{
		Name: strings.TrimSpace(input.Name),
		Slug: slug,
	}

	if err := s.tagRepo.Create(ctx, tag); err != nil {
		if errors.Is(err, repository.ErrArticleTagSlugExists) || errors.Is(err, repository.ErrDuplicate) {
			return nil, ErrArticleTagSlugExists
		}
		return nil, err
	}
	return tag, nil
}

func (s *ArticleTagService) Update(ctx context.Context, id string, input models.ArticleTagInput) (*models.ArticleTag, error) {
	if err := input.Validate(); err != nil {
		return nil, err
	}

	existing, err := s.tagRepo.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}

	slug := resolveArticleTagSlug(input.Name, input.Slug)

	if slug != existing.Slug {
		collision, err := s.tagRepo.GetBySlug(ctx, slug)
		if err == nil && collision != nil && collision.ID != id {
			return nil, ErrArticleTagSlugExists
		}
	}

	existing.Name = strings.TrimSpace(input.Name)
	existing.Slug = slug

	if err := s.tagRepo.Update(ctx, existing); err != nil {
		if errors.Is(err, repository.ErrArticleTagSlugExists) || errors.Is(err, repository.ErrDuplicate) {
			return nil, ErrArticleTagSlugExists
		}
		return nil, err
	}
	return existing, nil
}

func (s *ArticleTagService) Delete(ctx context.Context, id string) error {
	_, err := s.tagRepo.GetByID(ctx, id)
	if err != nil {
		return err
	}
	return s.tagRepo.Delete(ctx, id)
}
