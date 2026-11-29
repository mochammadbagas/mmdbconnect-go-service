package models

import (
	"encoding/json"
	"strings"
	"time"

	"github.com/mochammadbagas/mmdbconnect-go-service/internal/utils"
)

// Allowed article publication statuses
const (
	StatusDraft     = "draft"
	StatusScheduled = "scheduled"
	StatusPublished = "published"
	StatusArchived  = "archived"
)

// ArticleSummary represents lightweight article data for relations and lists.
type ArticleSummary struct {
	ID               string     `json:"id"`
	Title            string     `json:"title"`
	Slug             string     `json:"slug"`
	Excerpt          *string    `json:"excerpt,omitempty"`
	FeaturedImageURL *string    `json:"featured_image_url,omitempty"`
	Status           string     `json:"status,omitempty"`
	PublishedAt      *time.Time `json:"published_at,omitempty"`
	CreatedAt        time.Time  `json:"created_at"`
}

// ArticleRevision represents an audit trail snapshot of an article.
type ArticleRevision struct {
	ID        string          `json:"id"`
	ArticleID string          `json:"article_id"`
	UserID    string          `json:"user_id"`
	Username  string          `json:"username"`
	Email     string          `json:"email"`
	Snapshot  json.RawMessage `json:"snapshot"`
	CreatedAt time.Time       `json:"created_at"`
}

// Article represents an editorial publication entry.
type Article struct {
	ID               string           `json:"id"`
	AuthorID         string           `json:"author_id"`
	AuthorUsername   string           `json:"author_username,omitempty"`
	CategoryID       *string          `json:"category_id"`
	CategoryName     *string          `json:"category_name,omitempty"`
	CategorySlug     *string          `json:"category_slug,omitempty"`
	FeaturedImageID  *string          `json:"featured_image_id,omitempty"`
	FeaturedImageURL *string          `json:"featured_image_url,omitempty"`
	OgImageID        *string          `json:"og_image_id,omitempty"`
	OgImageURL       *string          `json:"og_image_url,omitempty"`
	Title            string           `json:"title"`
	Slug             string           `json:"slug"`
	Excerpt          *string          `json:"excerpt,omitempty"`
	Content          string           `json:"content"`
	Status           string           `json:"status"`
	IsFeatured       bool             `json:"is_featured"`
	ScheduledAt      *time.Time       `json:"scheduled_at,omitempty"`
	PublishedAt      *time.Time       `json:"published_at,omitempty"`
	MetaTitle        *string          `json:"meta_title,omitempty"`
	MetaDescription  *string          `json:"meta_description,omitempty"`
	SEOTitle         string           `json:"seo_title"`
	SEODescription   string           `json:"seo_description"`
	CanonicalURL     *string          `json:"canonical_url,omitempty"`
	RobotsIndex      bool             `json:"robots_index"`
	RobotsFollow     bool             `json:"robots_follow"`
	Meta             json.RawMessage  `json:"meta,omitempty"`
	Tags             []ArticleTag     `json:"tags,omitempty"`
	Media            []Media          `json:"media,omitempty"`
	RelatedArticles  []ArticleSummary `json:"related_articles,omitempty"`
	Views            uint64           `json:"views"`
	CreatedAt        time.Time        `json:"created_at"`
	UpdatedAt        time.Time        `json:"updated_at"`
	DeletedAt        *time.Time       `json:"deleted_at,omitempty"`
}

// ComputeSEOMetadata applies SEO fallback rules.
func (a *Article) ComputeSEOMetadata() {
	if a.MetaTitle != nil && strings.TrimSpace(*a.MetaTitle) != "" {
		a.SEOTitle = *a.MetaTitle
	} else {
		a.SEOTitle = a.Title
	}

	if a.MetaDescription != nil && strings.TrimSpace(*a.MetaDescription) != "" {
		a.SEODescription = *a.MetaDescription
	} else if a.Excerpt != nil && strings.TrimSpace(*a.Excerpt) != "" {
		a.SEODescription = *a.Excerpt
	} else {
		clean := strings.TrimSpace(utils.StripHTMLTags(a.Content))
		runes := []rune(clean)
		if len(runes) > 160 {
			a.SEODescription = string(runes[:157]) + "..."
		} else {
			a.SEODescription = clean
		}
	}
}

// CreateArticleInput represents payload for creating an article.
type CreateArticleInput struct {
	Title             string          `json:"title"`
	Slug              string          `json:"slug,omitempty"`
	Excerpt           *string         `json:"excerpt,omitempty"`
	Content           string          `json:"content"`
	CategoryID        *string         `json:"category_id,omitempty"`
	FeaturedImageID   *string         `json:"featured_image_id,omitempty"`
	OgImageID         *string         `json:"og_image_id,omitempty"`
	Tags              []string        `json:"tags,omitempty"`
	RelatedArticleIDs []string        `json:"related_article_ids,omitempty"`
	Status            string          `json:"status"`
	IsFeatured        bool            `json:"is_featured"`
	ScheduledAt       *time.Time      `json:"scheduled_at,omitempty"`
	PublishedAt       *time.Time      `json:"published_at,omitempty"`
	MetaTitle         *string         `json:"meta_title,omitempty"`
	MetaDescription   *string         `json:"meta_description,omitempty"`
	CanonicalURL      *string         `json:"canonical_url,omitempty"`
	RobotsIndex       *bool           `json:"robots_index,omitempty"`
	RobotsFollow      *bool           `json:"robots_follow,omitempty"`
	Meta              json.RawMessage `json:"meta,omitempty"`
}

// Validate validates CreateArticleInput.
func (i *CreateArticleInput) Validate() error {
	v := utils.ValidationErrors{}

	status := strings.TrimSpace(i.Status)
	if status == "" {
		i.Status = StatusDraft
	} else if status != StatusDraft && status != StatusScheduled && status != StatusPublished && status != StatusArchived {
		v.Add("status", utils.ErrCodeInvalidFormat, "status must be one of: draft, scheduled, published, archived")
	}

	if status == StatusScheduled {
		if i.ScheduledAt == nil {
			v.Add("scheduled_at", utils.ErrCodeRequired, "scheduled_at date is required when status is scheduled")
		} else if i.ScheduledAt.Before(time.Now().UTC()) {
			v.Add("scheduled_at", utils.ErrCodeInvalidFormat, "scheduled_at must be in the future")
		}
	}

	validateArticleFields(&v, i.Title, i.Content, i.Slug, &i.CategoryID, &i.FeaturedImageID, &i.OgImageID, i.Tags, i.RelatedArticleIDs)

	if v.HasErrors() {
		return v
	}
	return nil
}

// UpdateArticleInput represents payload for updating an article.
type UpdateArticleInput struct {
	Title             string          `json:"title"`
	Slug              string          `json:"slug,omitempty"`
	Excerpt           *string         `json:"excerpt,omitempty"`
	Content           string          `json:"content"`
	CategoryID        *string         `json:"category_id,omitempty"`
	FeaturedImageID   *string         `json:"featured_image_id,omitempty"`
	OgImageID         *string         `json:"og_image_id,omitempty"`
	Tags              []string        `json:"tags,omitempty"`
	RelatedArticleIDs []string        `json:"related_article_ids,omitempty"`
	Status            string          `json:"status"`
	IsFeatured        bool            `json:"is_featured"`
	ScheduledAt       *time.Time      `json:"scheduled_at,omitempty"`
	PublishedAt       *time.Time      `json:"published_at,omitempty"`
	MetaTitle         *string         `json:"meta_title,omitempty"`
	MetaDescription   *string         `json:"meta_description,omitempty"`
	CanonicalURL      *string         `json:"canonical_url,omitempty"`
	RobotsIndex       *bool           `json:"robots_index,omitempty"`
	RobotsFollow      *bool           `json:"robots_follow,omitempty"`
	Meta              json.RawMessage `json:"meta,omitempty"`
}

// Validate validates UpdateArticleInput.
func (i *UpdateArticleInput) Validate() error {
	v := utils.ValidationErrors{}

	status := strings.TrimSpace(i.Status)
	if status != "" && status != StatusDraft && status != StatusScheduled && status != StatusPublished && status != StatusArchived {
		v.Add("status", utils.ErrCodeInvalidFormat, "status must be one of: draft, scheduled, published, archived")
	}

	if status == StatusScheduled && i.ScheduledAt == nil {
		v.Add("scheduled_at", utils.ErrCodeRequired, "scheduled_at date is required when status is scheduled")
	}

	validateArticleFields(&v, i.Title, i.Content, i.Slug, &i.CategoryID, &i.FeaturedImageID, &i.OgImageID, i.Tags, i.RelatedArticleIDs)

	if v.HasErrors() {
		return v
	}
	return nil
}

func validateArticleFields(
	v *utils.ValidationErrors,
	titleRaw, contentRaw, slugRaw string,
	categoryID, featuredImageID, ogImageID **string,
	tags, relatedArticleIDs []string,
) {
	title := strings.TrimSpace(titleRaw)
	if title == "" {
		v.Add("title", utils.ErrCodeRequired, "title is required")
	} else if len(title) > 255 {
		v.Add("title", utils.ErrCodeTooLong, "title must not exceed 255 characters")
	}

	if strings.TrimSpace(contentRaw) == "" {
		v.Add("content", utils.ErrCodeRequired, "content is required")
	}

	slug := strings.TrimSpace(slugRaw)
	if slug != "" {
		if len(slug) > 255 {
			v.Add("slug", utils.ErrCodeTooLong, "slug must not exceed 255 characters")
		} else if !utils.IsValidSlug(slug) {
			v.Add("slug", utils.ErrCodeInvalidFormat, "slug must contain only lowercase alphanumeric characters and hyphens")
		}
	}

	validateOptionalULID(v, "category_id", categoryID)
	validateOptionalULID(v, "featured_image_id", featuredImageID)
	validateOptionalULID(v, "og_image_id", ogImageID)

	for _, rawRel := range relatedArticleIDs {
		rel := strings.TrimSpace(rawRel)
		if rel == "" || !utils.IsValidULID(rel) {
			v.Add("related_article_ids", utils.ErrCodeInvalidID, "related_article_ids must contain valid 26-character ULIDs")
			break
		}
	}

	if len(tags) > 50 {
		v.Add("tags", utils.ErrCodeTooLong, "article cannot have more than 50 tags")
	}
	for _, tag := range tags {
		trimmedTag := strings.TrimSpace(tag)
		if trimmedTag == "" || len([]rune(trimmedTag)) < 2 {
			v.Add("tags", utils.ErrCodeTooShort, "tag name must be at least 2 characters long")
			break
		}
		if len(trimmedTag) > 100 {
			v.Add("tags", utils.ErrCodeTooLong, "tag name must not exceed 100 characters")
			break
		}
	}
}

func validateOptionalULID(v *utils.ValidationErrors, field string, ptr **string) {
	if ptr == nil || *ptr == nil {
		return
	}
	trimmed := strings.TrimSpace(**ptr)
	if trimmed == "" {
		*ptr = nil
		return
	}
	if !utils.IsValidULID(trimmed) {
		v.Add(field, utils.ErrCodeInvalidID, field+" must be a valid 26-character ULID")
		return
	}
	**ptr = trimmed
}

// ArticleFilter represents query filtering options for article listing.
type ArticleFilter struct {
	Page         int
	PerPage      int
	Search       string
	CategoryID   string
	CategorySlug string
	TagSlug      string
	Status       string
	IsFeatured   *bool
	AuthorID     string
	SortBy       string
	SortOrder    string
}
