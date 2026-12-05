package models

import (
	"encoding/json"
	"net/mail"
	"net/url"
	"strings"
	"time"

	"github.com/mochammadbagas/mmdbconnect-go-service/internal/utils"
)

const (
	SettingKeySiteProfile     = "site_profile"
	SettingKeySEODefaults     = "seo_defaults"
	SettingKeySocialLinks     = "social_links"
	SettingKeyMaintenanceMode = "maintenance_mode"
	SettingKeyFeatureFlags    = "feature_flags"
	SettingKeyContentConfig   = "content_config"
)

// OrderedSettingKeys defines the deterministic order and strict allowlist of supported settings.
var OrderedSettingKeys = []string{
	SettingKeySiteProfile,
	SettingKeySEODefaults,
	SettingKeySocialLinks,
	SettingKeyMaintenanceMode,
	SettingKeyFeatureFlags,
	SettingKeyContentConfig,
}

// IsValidSettingKey reports whether key is in the supported setting allowlist.
func IsValidSettingKey(key string) bool {
	for _, k := range OrderedSettingKeys {
		if k == key {
			return true
		}
	}
	return false
}

// SettingRecord represents a persisted row in the settings table.
type SettingRecord struct {
	ID           string          `json:"id"`
	SettingKey   string          `json:"setting_key"`
	SettingValue json.RawMessage `json:"setting_value"`
	UpdatedAt    time.Time       `json:"updated_at"`
}

// SettingItem represents a normalized setting returned by the admin API.
type SettingItem struct {
	Key       string          `json:"key"`
	Value     json.RawMessage `json:"value"`
	IsPublic  bool            `json:"is_public"`
	UpdatedAt *time.Time      `json:"updated_at,omitempty"`
}

// UpdateSettingInput is the request payload for PUT /api/v1/admin/settings/{key}.
type UpdateSettingInput struct {
	Value json.RawMessage `json:"value"`
}

// SettingAssetResponse is the response payload for POST /api/v1/admin/settings/assets/{slot}.
type SettingAssetResponse struct {
	Slot string `json:"slot"`
	URL  string `json:"url"`
}

// IsValidSettingAssetSlot reports whether slot is an allowlisted settings asset slot.
func IsValidSettingAssetSlot(slot string) bool {
	switch slot {
	case "logo", "favicon", "og_image", "resume":
		return true
	default:
		return false
	}
}

// SiteProfileSetting stores public site branding and identity fields.
type SiteProfileSetting struct {
	SiteName       string  `json:"site_name"`
	Tagline        string  `json:"tagline"`
	Description    string  `json:"description"`
	LogoMediaID    *string `json:"logo_media_id"`
	LogoURL        *string `json:"logo_url"`
	FaviconMediaID *string `json:"favicon_media_id"`
	FaviconURL     *string `json:"favicon_url"`
	FooterText     string  `json:"footer_text"`
}

func (s *SiteProfileSetting) Validate() error {
	errs := make(utils.ValidationErrors)
	s.SiteName = strings.TrimSpace(s.SiteName)
	s.Tagline = strings.TrimSpace(s.Tagline)
	s.Description = strings.TrimSpace(s.Description)
	s.FooterText = strings.TrimSpace(s.FooterText)

	if s.SiteName == "" {
		errs["site_name"] = utils.FieldError{Code: "REQUIRED", Message: "site_name is required"}
	} else if len([]rune(s.SiteName)) > 100 {
		errs["site_name"] = utils.FieldError{Code: "TOO_LONG", Message: "site_name must be at most 100 characters"}
	}
	if len([]rune(s.Tagline)) > 200 {
		errs["tagline"] = utils.FieldError{Code: "TOO_LONG", Message: "tagline must be at most 200 characters"}
	}
	if len([]rune(s.Description)) > 500 {
		errs["description"] = utils.FieldError{Code: "TOO_LONG", Message: "description must be at most 500 characters"}
	}
	if len([]rune(s.FooterText)) > 255 {
		errs["footer_text"] = utils.FieldError{Code: "TOO_LONG", Message: "footer_text must be at most 255 characters"}
	}

	validateOptionalULID(&errs, "logo_media_id", &s.LogoMediaID)
	validateOptionalULID(&errs, "favicon_media_id", &s.FaviconMediaID)

	if len(errs) > 0 {
		return errs
	}
	return nil
}

// SEODefaultsSetting stores global fallback SEO metadata.
type SEODefaultsSetting struct {
	TitleTemplate          string  `json:"title_template"`
	DefaultMetaDescription string  `json:"default_meta_description"`
	DefaultOGImageID       *string `json:"default_og_image_id"`
	DefaultOGImageURL      *string `json:"default_og_image_url"`
	AllowIndexing          bool    `json:"allow_indexing"`
}

func (s *SEODefaultsSetting) Validate() error {
	errs := make(utils.ValidationErrors)
	s.TitleTemplate = strings.TrimSpace(s.TitleTemplate)
	s.DefaultMetaDescription = strings.TrimSpace(s.DefaultMetaDescription)

	if s.TitleTemplate == "" {
		errs["title_template"] = utils.FieldError{Code: "REQUIRED", Message: "title_template is required"}
	} else if len([]rune(s.TitleTemplate)) > 120 {
		errs["title_template"] = utils.FieldError{Code: "TOO_LONG", Message: "title_template must be at most 120 characters"}
	}
	if len([]rune(s.DefaultMetaDescription)) > 320 {
		errs["default_meta_description"] = utils.FieldError{Code: "TOO_LONG", Message: "default_meta_description must be at most 320 characters"}
	}

	validateOptionalULID(&errs, "default_og_image_id", &s.DefaultOGImageID)

	if len(errs) > 0 {
		return errs
	}
	return nil
}

// SocialLinksSetting stores public social and contact URLs.
type SocialLinksSetting struct {
	GitHub    string `json:"github"`
	LinkedIn  string `json:"linkedin"`
	Twitter   string `json:"twitter"`
	Instagram string `json:"instagram"`
	Website   string `json:"website"`
	ResumeURL string `json:"resume_url"`
	Email     string `json:"email"`
}

func (s *SocialLinksSetting) Validate() error {
	errs := make(utils.ValidationErrors)
	s.GitHub = validateOptionalHTTPURL(s.GitHub, "github", errs)
	s.LinkedIn = validateOptionalHTTPURL(s.LinkedIn, "linkedin", errs)
	s.Twitter = validateOptionalHTTPURL(s.Twitter, "twitter", errs)
	s.Instagram = validateOptionalHTTPURL(s.Instagram, "instagram", errs)
	s.Website = validateOptionalHTTPURL(s.Website, "website", errs)
	s.ResumeURL = validateOptionalHTTPURL(s.ResumeURL, "resume_url", errs)

	s.Email = strings.TrimSpace(s.Email)
	if s.Email != "" {
		if len(s.Email) > 255 {
			errs["email"] = utils.FieldError{Code: "TOO_LONG", Message: "email must be at most 255 characters"}
		} else if _, err := mail.ParseAddress(s.Email); err != nil {
			errs["email"] = utils.FieldError{Code: "INVALID_EMAIL", Message: "invalid email format"}
		}
	}

	if len(errs) > 0 {
		return errs
	}
	return nil
}

// MaintenanceModeSetting controls site-wide soft maintenance mode and 503 Retry-After behavior.
type MaintenanceModeSetting struct {
	Enabled           bool       `json:"enabled"`
	Message           string     `json:"message"`
	EstimatedEndAt    *time.Time `json:"estimated_end_at"`
	RetryAfterSeconds int        `json:"retry_after_seconds"`
}

func (s *MaintenanceModeSetting) Validate() error {
	errs := make(utils.ValidationErrors)
	s.Message = strings.TrimSpace(s.Message)

	if len([]rune(s.Message)) > 500 {
		errs["message"] = utils.FieldError{Code: "TOO_LONG", Message: "message must be at most 500 characters"}
	}
	if s.Enabled && s.Message == "" {
		s.Message = "The site is currently undergoing scheduled maintenance. Please check back soon."
	}
	if s.RetryAfterSeconds < 0 || s.RetryAfterSeconds > 86400 {
		errs["retry_after_seconds"] = utils.FieldError{Code: "OUT_OF_RANGE", Message: "retry_after_seconds must be between 0 and 86400"}
	}
	if s.Enabled && s.RetryAfterSeconds == 0 {
		s.RetryAfterSeconds = 3600
	}

	if len(errs) > 0 {
		return errs
	}
	return nil
}

// FeatureFlagsSetting toggles non-secret public capabilities at runtime.
type FeatureFlagsSetting struct {
	RegistrationEnabled    bool `json:"registration_enabled"`
	AnalyticsEnabled       bool `json:"analytics_enabled"`
	ProjectsSectionEnabled bool `json:"projects_section_enabled"`
}

func (s *FeatureFlagsSetting) Validate() error {
	return nil
}

// ContentConfigSetting stores public content presentation defaults.
type ContentConfigSetting struct {
	ArticlesPerPage int  `json:"articles_per_page"`
	FeaturedLimit   int  `json:"featured_limit"`
	EnableRSS       bool `json:"enable_rss"`
}

func (s *ContentConfigSetting) Validate() error {
	errs := make(utils.ValidationErrors)
	if s.ArticlesPerPage < 1 || s.ArticlesPerPage > 100 {
		errs["articles_per_page"] = utils.FieldError{Code: "OUT_OF_RANGE", Message: "articles_per_page must be between 1 and 100"}
	}
	if s.FeaturedLimit < 1 || s.FeaturedLimit > 20 {
		errs["featured_limit"] = utils.FieldError{Code: "OUT_OF_RANGE", Message: "featured_limit must be between 1 and 20"}
	}
	if len(errs) > 0 {
		return errs
	}
	return nil
}

// PublicSettingsResponse aggregates all public-safe settings for frontend consumers.
type PublicSettingsResponse struct {
	SiteProfile     SiteProfileSetting     `json:"site_profile"`
	SEODefaults     SEODefaultsSetting     `json:"seo_defaults"`
	SocialLinks     SocialLinksSetting     `json:"social_links"`
	MaintenanceMode MaintenanceModeSetting `json:"maintenance_mode"`
	FeatureFlags    FeatureFlagsSetting    `json:"feature_flags"`
	ContentConfig   ContentConfigSetting   `json:"content_config"`
}

// DefaultPublicSettings returns safe, production-ready fallback settings when DB rows are not yet seeded.
func DefaultPublicSettings() PublicSettingsResponse {
	return PublicSettingsResponse{
		SiteProfile: SiteProfileSetting{
			SiteName:    "mmdbconnect",
			Tagline:     "Engineering, Architecture & Personal Notes",
			Description: "Personal website and technical journal.",
			FooterText:  "All rights reserved.",
		},
		SEODefaults: SEODefaultsSetting{
			TitleTemplate:          "%s | mmdbconnect",
			DefaultMetaDescription: "Technical articles, tutorials, and engineering notes.",
			AllowIndexing:          true,
		},
		SocialLinks: SocialLinksSetting{},
		MaintenanceMode: MaintenanceModeSetting{
			Enabled:           false,
			Message:           "The site is currently undergoing scheduled maintenance. Please check back soon.",
			RetryAfterSeconds: 3600,
		},
		FeatureFlags: FeatureFlagsSetting{
			RegistrationEnabled:    true,
			AnalyticsEnabled:       true,
			ProjectsSectionEnabled: true,
		},
		ContentConfig: ContentConfigSetting{
			ArticlesPerPage: 20,
			FeaturedLimit:   5,
			EnableRSS:       true,
		},
	}
}

func validateOptionalHTTPURL(raw, field string, errs utils.ValidationErrors) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	if len(trimmed) > 500 {
		errs[field] = utils.FieldError{Code: "TOO_LONG", Message: field + " must be at most 500 characters"}
		return trimmed
	}
	parsed, err := url.ParseRequestURI(trimmed)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		errs[field] = utils.FieldError{Code: "INVALID_URL", Message: field + " must be a valid http or https URL"}
	}
	return trimmed
}
