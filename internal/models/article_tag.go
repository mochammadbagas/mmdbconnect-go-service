package models

import (
	"strings"
	"time"

	"github.com/mochammadbagas/mmdbconnect-go-service/internal/utils"
)

// ArticleTag represents an article taxonomy label/tag.
type ArticleTag struct {
	ID         string    `json:"id"`
	Name       string    `json:"name"`
	Slug       string    `json:"slug"`
	UsageCount int64     `json:"usage_count,omitempty"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}

// ArticleTagInput is the payload for creating or updating an article tag.
type ArticleTagInput struct {
	Name string `json:"name"`
	Slug string `json:"slug,omitempty"`
}

// Validate validates ArticleTagInput.
func (i ArticleTagInput) Validate() error {
	v := utils.ValidationErrors{}

	name := strings.TrimSpace(i.Name)
	if name == "" {
		v.Add("name", utils.ErrCodeRequired, "article tag name is required")
	} else if len(name) < 2 {
		v.Add("name", utils.ErrCodeTooShort, "article tag name must be at least 2 characters long")
	} else if len(name) > 100 {
		v.Add("name", utils.ErrCodeTooLong, "article tag name must not exceed 100 characters")
	}

	slug := strings.TrimSpace(i.Slug)
	if slug != "" {
		if len(slug) > 100 {
			v.Add("slug", utils.ErrCodeTooLong, "slug must not exceed 100 characters")
		} else if !utils.IsValidSlug(slug) {
			v.Add("slug", utils.ErrCodeInvalidFormat, "slug must contain only lowercase alphanumeric characters and hyphens")
		}
	}

	if v.HasErrors() {
		return v
	}
	return nil
}
