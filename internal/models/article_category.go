package models

import (
	"strings"
	"time"

	"github.com/mochammadbagas/mmdbconnect-go-service/internal/utils"
)

// ArticleCategory represents an article taxonomy category.
type ArticleCategory struct {
	ID           string    `json:"id"`
	Name         string    `json:"name"`
	Slug         string    `json:"slug"`
	Description  *string   `json:"description,omitempty"`
	ArticleCount int64     `json:"article_count,omitempty"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

// ArticleCategoryInput is the payload for creating or updating an article category.
type ArticleCategoryInput struct {
	Name        string  `json:"name"`
	Slug        string  `json:"slug"`
	Description *string `json:"description,omitempty"`
}

// Validate validates ArticleCategoryInput.
func (i ArticleCategoryInput) Validate() error {
	v := utils.ValidationErrors{}

	name := strings.TrimSpace(i.Name)
	if name == "" {
		v.Add("name", utils.ErrCodeRequired, "article category name is required")
	} else if len(name) < 2 {
		v.Add("name", utils.ErrCodeTooShort, "article category name must be at least 2 characters long")
	} else if len(name) > 100 {
		v.Add("name", utils.ErrCodeTooLong, "article category name must not exceed 100 characters")
	}

	slug := strings.TrimSpace(i.Slug)
	if slug != "" {
		if len(slug) > 120 {
			v.Add("slug", utils.ErrCodeTooLong, "slug must not exceed 120 characters")
		} else if !utils.IsValidSlug(slug) {
			v.Add("slug", utils.ErrCodeInvalidFormat, "slug must contain only lowercase alphanumeric characters and hyphens")
		}
	}

	if i.Description != nil && len(*i.Description) > 1000 {
		v.Add("description", utils.ErrCodeTooLong, "description must not exceed 1000 characters")
	}

	if v.HasErrors() {
		return v
	}
	return nil
}
