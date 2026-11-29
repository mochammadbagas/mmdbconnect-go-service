package repository

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/mochammadbagas/mmdbconnect-go-service/internal/models"
	"github.com/mochammadbagas/mmdbconnect-go-service/internal/repository/sqlc"
	"github.com/mochammadbagas/mmdbconnect-go-service/internal/utils"
)

var (
	ErrArticleTagNotFound   = errors.New("article tag not found")
	ErrArticleTagSlugExists = errors.New("article tag slug is already in use")
)

type ArticleTagRepository interface {
	List(ctx context.Context) ([]models.ArticleTag, error)
	ListPublic(ctx context.Context) ([]models.ArticleTag, error)
	GetByID(ctx context.Context, id string) (*models.ArticleTag, error)
	GetBySlug(ctx context.Context, slug string) (*models.ArticleTag, error)
	GetByName(ctx context.Context, name string) (*models.ArticleTag, error)
	Create(ctx context.Context, tag *models.ArticleTag) error
	Update(ctx context.Context, tag *models.ArticleTag) error
	Delete(ctx context.Context, id string) error
	Count(ctx context.Context) (int64, error)
	GetOrCreateTags(ctx context.Context, tagNames []string) ([]models.ArticleTag, error)
}

type sqlArticleTagRepository struct {
	q *sqlc.Queries
}

func NewArticleTagRepository(sqlDB *sql.DB) ArticleTagRepository {
	return &sqlArticleTagRepository{
		q: sqlc.New(sqlDB),
	}
}

func mapArticleTag(row sqlc.ArticleTags) *models.ArticleTag {
	return &models.ArticleTag{
		ID:        row.ID,
		Name:      row.Name,
		Slug:      row.Slug,
		CreatedAt: row.CreatedAt,
		UpdatedAt: row.UpdatedAt,
	}
}

func (r *sqlArticleTagRepository) List(ctx context.Context) ([]models.ArticleTag, error) {
	rows, err := r.q.ListArticleTags(ctx)
	if err != nil {
		return nil, err
	}

	result := make([]models.ArticleTag, len(rows))
	for i, row := range rows {
		result[i] = models.ArticleTag{
			ID:         row.ID,
			Name:       row.Name,
			Slug:       row.Slug,
			UsageCount: row.UsageCount,
			CreatedAt:  row.CreatedAt,
			UpdatedAt:  row.UpdatedAt,
		}
	}
	return result, nil
}

func (r *sqlArticleTagRepository) ListPublic(ctx context.Context) ([]models.ArticleTag, error) {
	rows, err := r.q.ListPublicArticleTags(ctx)
	if err != nil {
		return nil, err
	}

	result := make([]models.ArticleTag, len(rows))
	for i, row := range rows {
		result[i] = models.ArticleTag{
			ID:         row.ID,
			Name:       row.Name,
			Slug:       row.Slug,
			UsageCount: row.UsageCount,
			CreatedAt:  row.CreatedAt,
			UpdatedAt:  row.UpdatedAt,
		}
	}
	return result, nil
}

func (r *sqlArticleTagRepository) GetByID(ctx context.Context, id string) (*models.ArticleTag, error) {
	row, err := r.q.GetArticleTagByID(ctx, id)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrArticleTagNotFound
		}
		return nil, err
	}
	return mapArticleTag(row), nil
}

func (r *sqlArticleTagRepository) GetBySlug(ctx context.Context, slug string) (*models.ArticleTag, error) {
	row, err := r.q.GetArticleTagBySlug(ctx, slug)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrArticleTagNotFound
		}
		return nil, err
	}
	return mapArticleTag(row), nil
}

func (r *sqlArticleTagRepository) GetByName(ctx context.Context, name string) (*models.ArticleTag, error) {
	row, err := r.q.GetArticleTagByName(ctx, name)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrArticleTagNotFound
		}
		return nil, err
	}
	return mapArticleTag(row), nil
}

func (r *sqlArticleTagRepository) Create(ctx context.Context, tag *models.ArticleTag) error {
	if tag.ID == "" {
		tag.ID = utils.NewULID()
	}
	now := time.Now().UTC()
	tag.CreatedAt = now
	tag.UpdatedAt = now

	if err := r.q.CreateArticleTag(ctx, sqlc.CreateArticleTagParams{
		ID:        tag.ID,
		Name:      tag.Name,
		Slug:      tag.Slug,
		CreatedAt: tag.CreatedAt,
		UpdatedAt: tag.UpdatedAt,
	}); err != nil {
		if IsDuplicateKeyError(err) {
			return ErrArticleTagSlugExists
		}
		return err
	}
	return nil
}

func (r *sqlArticleTagRepository) Update(ctx context.Context, tag *models.ArticleTag) error {
	tag.UpdatedAt = time.Now().UTC()

	if err := r.q.UpdateArticleTag(ctx, sqlc.UpdateArticleTagParams{
		ID:        tag.ID,
		Name:      tag.Name,
		Slug:      tag.Slug,
		UpdatedAt: tag.UpdatedAt,
	}); err != nil {
		if IsDuplicateKeyError(err) {
			return ErrArticleTagSlugExists
		}
		return err
	}
	return nil
}

func (r *sqlArticleTagRepository) Delete(ctx context.Context, id string) error {
	return r.q.DeleteArticleTag(ctx, id)
}

func (r *sqlArticleTagRepository) Count(ctx context.Context) (int64, error) {
	return r.q.CountArticleTags(ctx)
}

func (r *sqlArticleTagRepository) GetOrCreateTags(ctx context.Context, tagNames []string) ([]models.ArticleTag, error) {
	return getOrCreateArticleTagsQTX(ctx, r.q, tagNames)
}

func getOrCreateArticleTagsQTX(ctx context.Context, qtx *sqlc.Queries, tagNames []string) ([]models.ArticleTag, error) {
	if len(tagNames) == 0 {
		return []models.ArticleTag{}, nil
	}

	v := utils.ValidationErrors{}
	for _, rawName := range tagNames {
		trimmed := strings.TrimSpace(rawName)
		if trimmed == "" || len([]rune(trimmed)) < 2 {
			v.Add("tags", utils.ErrCodeTooShort, "tag name must be at least 2 characters long")
			return nil, v
		}
		if len(trimmed) > 100 {
			v.Add("tags", utils.ErrCodeTooLong, "tag name must not exceed 100 characters")
			return nil, v
		}
	}

	seen := make(map[string]bool)
	var result []models.ArticleTag
	now := time.Now().UTC()

	for _, rawName := range tagNames {
		name := strings.TrimSpace(rawName)
		if name == "" {
			continue
		}
		slug := utils.GenerateSlugWithPrefix(name, "article-tag", 100)
		if seen[slug] {
			continue
		}
		seen[slug] = true

		row, err := qtx.GetArticleTagBySlug(ctx, slug)
		if err == nil {
			result = append(result, models.ArticleTag{
				ID:        row.ID,
				Name:      row.Name,
				Slug:      row.Slug,
				CreatedAt: row.CreatedAt,
				UpdatedAt: row.UpdatedAt,
			})
			continue
		}

		// Create tag on the fly
		newID := utils.NewULID()
		if err := qtx.CreateArticleTag(ctx, sqlc.CreateArticleTagParams{
			ID:        newID,
			Name:      name,
			Slug:      slug,
			CreatedAt: now,
			UpdatedAt: now,
		}); err != nil {
			if IsDuplicateKeyError(err) {
				existing, getErr := qtx.GetArticleTagBySlug(ctx, slug)
				if getErr == nil {
					result = append(result, models.ArticleTag{
						ID:        existing.ID,
						Name:      existing.Name,
						Slug:      existing.Slug,
						CreatedAt: existing.CreatedAt,
						UpdatedAt: existing.UpdatedAt,
					})
					continue
				}
			}
			return nil, err
		}
		result = append(result, models.ArticleTag{
			ID:        newID,
			Name:      name,
			Slug:      slug,
			CreatedAt: now,
			UpdatedAt: now,
		})
	}

	return result, nil
}
