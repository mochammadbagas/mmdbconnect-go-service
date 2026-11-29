package service

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/mochammadbagas/mmdbconnect-go-service/internal/models"
	"github.com/mochammadbagas/mmdbconnect-go-service/internal/repository"
	"github.com/mochammadbagas/mmdbconnect-go-service/internal/utils"
)

var (
	ErrArticleNotFound   = repository.ErrArticleNotFound
	ErrArticleSlugExists = repository.ErrArticleSlugExists
	ErrMediaNotFound     = repository.ErrMediaNotFound
)

// ArticleServiceInterface defines business actions for article management and retrieval.
type ArticleServiceInterface interface {
	Create(ctx context.Context, authorID string, input models.CreateArticleInput) (*models.Article, error)
	Update(ctx context.Context, id string, userID string, input models.UpdateArticleInput) (*models.Article, error)
	Delete(ctx context.Context, id string) error
	GetByID(ctx context.Context, id string) (*models.Article, error)
	GetPublishedBySlug(ctx context.Context, slug string) (*models.Article, error)
	ListPublic(ctx context.Context, filter models.ArticleFilter) ([]models.Article, int64, error)
	ListAdmin(ctx context.Context, filter models.ArticleFilter) ([]models.Article, int64, error)
	ListRevisions(ctx context.Context, articleID string) ([]models.ArticleRevision, error)
}

type ArticleService struct {
	articleRepo  repository.ArticleRepository
	categoryRepo repository.ArticleCategoryRepository
	tagRepo      repository.ArticleTagRepository
	mediaRepo    repository.MediaRepository
}

func NewArticleService(
	articleRepo repository.ArticleRepository,
	categoryRepo repository.ArticleCategoryRepository,
	tagRepo repository.ArticleTagRepository,
) *ArticleService {
	return &ArticleService{
		articleRepo:  articleRepo,
		categoryRepo: categoryRepo,
		tagRepo:      tagRepo,
	}
}

// SetMediaRepository injects optional media repository validation for featured and OG images.
func (s *ArticleService) SetMediaRepository(mediaRepo repository.MediaRepository) {
	s.mediaRepo = mediaRepo
}

func (s *ArticleService) Create(ctx context.Context, authorID string, input models.CreateArticleInput) (*models.Article, error) {
	if err := input.Validate(); err != nil {
		return nil, err
	}

	slug := strings.TrimSpace(input.Slug)
	if slug == "" {
		slug = utils.GenerateSlug(input.Title)
	} else {
		slug = utils.GenerateSlug(slug)
	}

	existing, err := s.articleRepo.GetBySlug(ctx, slug)
	if err == nil && existing != nil {
		return nil, ErrArticleSlugExists
	}

	if input.CategoryID != nil && *input.CategoryID != "" {
		if _, err := s.categoryRepo.GetByID(ctx, *input.CategoryID); err != nil {
			if errors.Is(err, repository.ErrNotFound) || errors.Is(err, repository.ErrArticleCategoryNotFound) {
				return nil, ErrArticleCategoryNotFound
			}
			return nil, err
		}
	}

	if err := s.validateArticleMedia(ctx, input.FeaturedImageID, input.OgImageID); err != nil {
		return nil, err
	}

	// 1. Sanitize HTML content to prevent XSS
	cleanHTML := utils.SanitizeHTML(input.Content)

	// 2. Extract media IDs embedded inside HTML content
	mediaIDs := utils.ExtractMediaIDsFromHTML(cleanHTML)

	// 3. Determine publication status and timestamp rules
	now := time.Now().UTC()
	var publishedAt *time.Time
	var scheduledAt *time.Time
	switch input.Status {
	case models.StatusPublished:
		if input.PublishedAt != nil {
			publishedAt = input.PublishedAt
		} else {
			publishedAt = &now
		}
	case models.StatusScheduled:
		scheduledAt = input.ScheduledAt
		publishedAt = input.ScheduledAt
	}

	robotsIndex := true
	if input.RobotsIndex != nil {
		robotsIndex = *input.RobotsIndex
	}
	robotsFollow := true
	if input.RobotsFollow != nil {
		robotsFollow = *input.RobotsFollow
	}

	article := &models.Article{
		AuthorID:        authorID,
		CategoryID:      input.CategoryID,
		FeaturedImageID: input.FeaturedImageID,
		OgImageID:       input.OgImageID,
		Title:           strings.TrimSpace(input.Title),
		Slug:            slug,
		Excerpt:         input.Excerpt,
		Content:         cleanHTML,
		Status:          input.Status,
		IsFeatured:      input.IsFeatured,
		ScheduledAt:     scheduledAt,
		PublishedAt:     publishedAt,
		MetaTitle:       input.MetaTitle,
		MetaDescription: input.MetaDescription,
		CanonicalURL:    input.CanonicalURL,
		RobotsIndex:     robotsIndex,
		RobotsFollow:    robotsFollow,
		Meta:            input.Meta,
	}

	if txSyncer, ok := s.articleRepo.(repository.ArticleTxSyncer); ok {
		err = txSyncer.CreateWithTags(ctx, article, input.Tags, mediaIDs, input.RelatedArticleIDs)
	} else {
		tags, tagErr := s.tagRepo.GetOrCreateTags(ctx, input.Tags)
		if tagErr != nil {
			return nil, tagErr
		}
		tagIDs := make([]string, len(tags))
		for i, t := range tags {
			tagIDs[i] = t.ID
		}
		err = s.articleRepo.Create(ctx, article, tagIDs, mediaIDs, input.RelatedArticleIDs)
	}
	if err != nil {
		if errors.Is(err, repository.ErrArticleSlugExists) || errors.Is(err, repository.ErrDuplicate) {
			return nil, ErrArticleSlugExists
		}
		if errors.Is(err, repository.ErrArticleCategoryNotFound) {
			return nil, ErrArticleCategoryNotFound
		}
		return nil, err
	}

	return s.articleRepo.GetByID(ctx, article.ID)
}

func (s *ArticleService) Update(ctx context.Context, id string, userID string, input models.UpdateArticleInput) (*models.Article, error) {
	if err := input.Validate(); err != nil {
		return nil, err
	}

	existing, err := s.articleRepo.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}

	slug := strings.TrimSpace(input.Slug)
	if slug == "" {
		slug = utils.GenerateSlug(input.Title)
	} else {
		slug = utils.GenerateSlug(slug)
	}

	if slug != existing.Slug {
		collision, err := s.articleRepo.GetBySlug(ctx, slug)
		if err == nil && collision != nil && collision.ID != id {
			return nil, ErrArticleSlugExists
		}
	}

	if input.CategoryID != nil && *input.CategoryID != "" {
		if _, err := s.categoryRepo.GetByID(ctx, *input.CategoryID); err != nil {
			if errors.Is(err, repository.ErrNotFound) || errors.Is(err, repository.ErrArticleCategoryNotFound) {
				return nil, ErrArticleCategoryNotFound
			}
			return nil, err
		}
	}

	if err := s.validateArticleMedia(ctx, input.FeaturedImageID, input.OgImageID); err != nil {
		return nil, err
	}

	// 1. Sanitize HTML content
	cleanHTML := utils.SanitizeHTML(input.Content)

	// 2. Extract media IDs
	mediaIDs := utils.ExtractMediaIDsFromHTML(cleanHTML)

	// 3. Update fields
	existing.Title = strings.TrimSpace(input.Title)
	existing.Slug = slug
	existing.Excerpt = input.Excerpt
	existing.Content = cleanHTML
	existing.CategoryID = input.CategoryID
	existing.FeaturedImageID = input.FeaturedImageID
	existing.OgImageID = input.OgImageID
	existing.IsFeatured = input.IsFeatured
	existing.MetaTitle = input.MetaTitle
	existing.MetaDescription = input.MetaDescription
	existing.CanonicalURL = input.CanonicalURL
	if input.Meta != nil {
		existing.Meta = input.Meta
	}
	if input.RobotsIndex != nil {
		existing.RobotsIndex = *input.RobotsIndex
	}
	if input.RobotsFollow != nil {
		existing.RobotsFollow = *input.RobotsFollow
	}

	// Status transition rules (clear stale timestamps when moving across lifecycle states)
	prevStatus := existing.Status
	if input.Status != "" {
		existing.Status = input.Status
	}
	switch existing.Status {
	case models.StatusPublished:
		existing.ScheduledAt = nil
		if input.PublishedAt != nil {
			existing.PublishedAt = input.PublishedAt
		} else if existing.PublishedAt == nil || prevStatus == models.StatusScheduled {
			now := time.Now().UTC()
			existing.PublishedAt = &now
		}
	case models.StatusScheduled:
		if input.ScheduledAt != nil {
			existing.ScheduledAt = input.ScheduledAt
		}
		if input.PublishedAt != nil {
			existing.PublishedAt = input.PublishedAt
		} else if prevStatus != models.StatusScheduled || input.ScheduledAt != nil {
			existing.PublishedAt = existing.ScheduledAt
		}
	case models.StatusDraft:
		existing.ScheduledAt = nil
		if input.PublishedAt != nil {
			existing.PublishedAt = input.PublishedAt
		} else if prevStatus != models.StatusDraft {
			existing.PublishedAt = nil
		}
	case models.StatusArchived:
		existing.ScheduledAt = nil
		if input.PublishedAt != nil {
			existing.PublishedAt = input.PublishedAt
		}
	}

	if txSyncer, ok := s.articleRepo.(repository.ArticleTxSyncer); ok {
		err = txSyncer.UpdateWithTags(ctx, existing, input.Tags, mediaIDs, input.RelatedArticleIDs, userID)
	} else {
		tags, tagErr := s.tagRepo.GetOrCreateTags(ctx, input.Tags)
		if tagErr != nil {
			return nil, tagErr
		}
		tagIDs := make([]string, len(tags))
		for i, t := range tags {
			tagIDs[i] = t.ID
		}
		err = s.articleRepo.Update(ctx, existing, tagIDs, mediaIDs, input.RelatedArticleIDs, userID)
	}
	if err != nil {
		if errors.Is(err, repository.ErrArticleSlugExists) || errors.Is(err, repository.ErrDuplicate) {
			return nil, ErrArticleSlugExists
		}
		if errors.Is(err, repository.ErrArticleCategoryNotFound) {
			return nil, ErrArticleCategoryNotFound
		}
		return nil, err
	}

	return s.articleRepo.GetByID(ctx, id)
}

func (s *ArticleService) validateArticleMedia(ctx context.Context, featuredImageID, ogImageID *string) error {
	if s.mediaRepo == nil {
		return nil
	}
	for _, idPtr := range []*string{featuredImageID, ogImageID} {
		if idPtr == nil || *idPtr == "" {
			continue
		}
		if _, err := s.mediaRepo.GetByID(ctx, *idPtr); err != nil {
			if errors.Is(err, repository.ErrMediaNotFound) || errors.Is(err, repository.ErrNotFound) {
				return ErrMediaNotFound
			}
			return err
		}
	}
	return nil
}

func (s *ArticleService) Delete(ctx context.Context, id string) error {
	_, err := s.articleRepo.GetByID(ctx, id)
	if err != nil {
		return err
	}
	return s.articleRepo.Delete(ctx, id)
}

func (s *ArticleService) GetByID(ctx context.Context, id string) (*models.Article, error) {
	return s.articleRepo.GetByID(ctx, id)
}

func (s *ArticleService) GetPublishedBySlug(ctx context.Context, slug string) (*models.Article, error) {
	return s.articleRepo.GetPublishedBySlug(ctx, slug)
}

func (s *ArticleService) ListPublic(ctx context.Context, filter models.ArticleFilter) ([]models.Article, int64, error) {
	return s.articleRepo.ListPublic(ctx, filter)
}

func (s *ArticleService) ListAdmin(ctx context.Context, filter models.ArticleFilter) ([]models.Article, int64, error) {
	return s.articleRepo.ListAdmin(ctx, filter)
}

func (s *ArticleService) ListRevisions(ctx context.Context, articleID string) ([]models.ArticleRevision, error) {
	return s.articleRepo.ListRevisions(ctx, articleID)
}
