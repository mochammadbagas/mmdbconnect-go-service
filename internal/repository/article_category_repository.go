package repository

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/mochammadbagas/mmdbconnect-go-service/internal/models"
	"github.com/mochammadbagas/mmdbconnect-go-service/internal/repository/sqlc"
	"github.com/mochammadbagas/mmdbconnect-go-service/internal/utils"
)

var (
	ErrArticleCategoryHasArticles = errors.New("article category cannot be deleted because it is still used by one or more articles")
)

type ArticleCategoryRepository interface {
	List(ctx context.Context) ([]models.ArticleCategory, error)
	ListPublic(ctx context.Context) ([]models.ArticleCategory, error)
	GetByID(ctx context.Context, id string) (*models.ArticleCategory, error)
	GetBySlug(ctx context.Context, slug string) (*models.ArticleCategory, error)
	Create(ctx context.Context, cat *models.ArticleCategory) error
	Update(ctx context.Context, cat *models.ArticleCategory) error
	Delete(ctx context.Context, id string) error
	Count(ctx context.Context) (int64, error)
	CountArticlesByCategoryID(ctx context.Context, categoryID string) (int64, error)
}

type sqlArticleCategoryRepository struct {
	db *sql.DB
	q  *sqlc.Queries
}

func NewArticleCategoryRepository(sqlDB *sql.DB) ArticleCategoryRepository {
	return &sqlArticleCategoryRepository{
		db: sqlDB,
		q:  sqlc.New(sqlDB),
	}
}

func mapArticleCategory(row sqlc.ArticleCategories) *models.ArticleCategory {
	c := &models.ArticleCategory{
		ID:        row.ID,
		Name:      row.Name,
		Slug:      row.Slug,
		CreatedAt: row.CreatedAt,
		UpdatedAt: row.UpdatedAt,
	}
	if row.Description.Valid {
		desc := row.Description.String
		c.Description = &desc
	}
	return c
}

func (r *sqlArticleCategoryRepository) List(ctx context.Context) ([]models.ArticleCategory, error) {
	rows, err := r.q.ListArticleCategories(ctx)
	if err != nil {
		return nil, err
	}

	result := make([]models.ArticleCategory, 0, len(rows))
	for _, row := range rows {
		c := models.ArticleCategory{
			ID:           row.ID,
			Name:         row.Name,
			Slug:         row.Slug,
			ArticleCount: row.ArticleCount,
			CreatedAt:    row.CreatedAt,
			UpdatedAt:    row.UpdatedAt,
		}
		if row.Description.Valid {
			desc := row.Description.String
			c.Description = &desc
		}
		result = append(result, c)
	}
	return result, nil
}

func (r *sqlArticleCategoryRepository) ListPublic(ctx context.Context) ([]models.ArticleCategory, error) {
	rows, err := r.q.ListPublicArticleCategories(ctx)
	if err != nil {
		return nil, err
	}

	result := make([]models.ArticleCategory, 0, len(rows))
	for _, row := range rows {
		c := models.ArticleCategory{
			ID:           row.ID,
			Name:         row.Name,
			Slug:         row.Slug,
			ArticleCount: row.ArticleCount,
			CreatedAt:    row.CreatedAt,
			UpdatedAt:    row.UpdatedAt,
		}
		if row.Description.Valid {
			desc := row.Description.String
			c.Description = &desc
		}
		result = append(result, c)
	}
	return result, nil
}

func (r *sqlArticleCategoryRepository) GetByID(ctx context.Context, id string) (*models.ArticleCategory, error) {
	row, err := r.q.GetArticleCategoryByID(ctx, id)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return mapArticleCategory(row), nil
}

func (r *sqlArticleCategoryRepository) GetBySlug(ctx context.Context, slug string) (*models.ArticleCategory, error) {
	row, err := r.q.GetArticleCategoryBySlug(ctx, slug)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return mapArticleCategory(row), nil
}

func (r *sqlArticleCategoryRepository) Create(ctx context.Context, cat *models.ArticleCategory) error {
	if cat.ID == "" {
		cat.ID = utils.NewULID()
	}
	now := time.Now().UTC()
	cat.CreatedAt = now
	cat.UpdatedAt = now

	params := sqlc.CreateArticleCategoryParams{
		ID:        cat.ID,
		Name:      cat.Name,
		Slug:      cat.Slug,
		CreatedAt: cat.CreatedAt,
		UpdatedAt: cat.UpdatedAt,
	}
	if cat.Description != nil {
		params.Description = sql.NullString{String: *cat.Description, Valid: true}
	}

	if err := r.q.CreateArticleCategory(ctx, params); err != nil {
		if IsDuplicateKeyError(err) {
			return ErrDuplicate
		}
		return err
	}
	return nil
}

func (r *sqlArticleCategoryRepository) Update(ctx context.Context, cat *models.ArticleCategory) error {
	cat.UpdatedAt = time.Now().UTC()

	params := sqlc.UpdateArticleCategoryParams{
		ID:        cat.ID,
		Name:      cat.Name,
		Slug:      cat.Slug,
		UpdatedAt: cat.UpdatedAt,
	}
	if cat.Description != nil {
		params.Description = sql.NullString{String: *cat.Description, Valid: true}
	}

	if err := r.q.UpdateArticleCategory(ctx, params); err != nil {
		if IsDuplicateKeyError(err) {
			return ErrDuplicate
		}
		return err
	}
	return nil
}

func (r *sqlArticleCategoryRepository) Delete(ctx context.Context, id string) error {
	if r.db != nil {
		tx, err := r.db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		defer tx.Rollback()

		qtx := r.q.WithTx(tx)
		// Detach category from any soft-deleted articles so foreign key constraints are not violated
		if err := qtx.DetachArticleCategoryFromSoftDeletedArticles(ctx, sql.NullString{String: id, Valid: true}); err != nil {
			return err
		}
		if err := qtx.DeleteArticleCategory(ctx, id); err != nil {
			return err
		}
		return tx.Commit()
	}

	_ = r.q.DetachArticleCategoryFromSoftDeletedArticles(ctx, sql.NullString{String: id, Valid: true})
	return r.q.DeleteArticleCategory(ctx, id)
}

func (r *sqlArticleCategoryRepository) Count(ctx context.Context) (int64, error) {
	return r.q.CountArticleCategories(ctx)
}

func (r *sqlArticleCategoryRepository) CountArticlesByCategoryID(ctx context.Context, categoryID string) (int64, error) {
	return r.q.CountArticlesByArticleCategoryID(ctx, sql.NullString{String: categoryID, Valid: true})
}
