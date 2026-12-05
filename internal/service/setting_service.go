package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"sync"
	"time"

	"github.com/mochammadbagas/mmdbconnect-go-service/internal/models"
	"github.com/mochammadbagas/mmdbconnect-go-service/internal/repository"
	"github.com/mochammadbagas/mmdbconnect-go-service/internal/utils"
)

var (
	ErrInvalidSettingKey = errors.New("unknown or unsupported setting key")
)

const defaultSettingsCacheTTL = 30 * time.Second

type SettingServiceInterface interface {
	ListAdmin(ctx context.Context) ([]models.SettingItem, error)
	GetByKeyAdmin(ctx context.Context, key string) (*models.SettingItem, error)
	UpdateByKey(ctx context.Context, key string, rawValue json.RawMessage, adminUserID string) (*models.SettingItem, error)
	GetPublicSettings(ctx context.Context) (*models.PublicSettingsResponse, error)
	GetMaintenanceMode(ctx context.Context) (models.MaintenanceModeSetting, error)
}

type SettingService struct {
	settingRepo repository.SettingRepository
	mediaRepo   repository.MediaRepository

	mu          sync.RWMutex
	cachedPub   *models.PublicSettingsResponse
	cacheExpiry time.Time
	cacheTTL    time.Duration
}

func NewSettingService(settingRepo repository.SettingRepository, mediaRepo repository.MediaRepository) *SettingService {
	return &SettingService{
		settingRepo: settingRepo,
		mediaRepo:   mediaRepo,
		cacheTTL:    defaultSettingsCacheTTL,
	}
}

func (s *SettingService) ListAdmin(ctx context.Context) ([]models.SettingItem, error) {
	records, err := s.settingRepo.List(ctx)
	if err != nil {
		return nil, err
	}

	byKey := make(map[string]models.SettingRecord, len(records))
	for _, rec := range records {
		byKey[rec.SettingKey] = rec
	}

	defaults := models.DefaultPublicSettings()
	items := make([]models.SettingItem, 0, len(models.OrderedSettingKeys))
	for _, key := range models.OrderedSettingKeys {
		if rec, ok := byKey[key]; ok {
			updatedAt := rec.UpdatedAt
			items = append(items, models.SettingItem{
				Key:       key,
				Value:     rec.SettingValue,
				IsPublic:  true,
				UpdatedAt: &updatedAt,
			})
			continue
		}
		items = append(items, models.SettingItem{
			Key:      key,
			Value:    mustMarshalDefaultSetting(key, defaults),
			IsPublic: true,
		})
	}

	return items, nil
}

func (s *SettingService) GetByKeyAdmin(ctx context.Context, key string) (*models.SettingItem, error) {
	if !models.IsValidSettingKey(key) {
		return nil, ErrInvalidSettingKey
	}

	rec, err := s.settingRepo.GetByKey(ctx, key)
	if err != nil {
		if errors.Is(err, repository.ErrSettingNotFound) {
			return &models.SettingItem{
				Key:      key,
				Value:    mustMarshalDefaultSetting(key, models.DefaultPublicSettings()),
				IsPublic: true,
			}, nil
		}
		return nil, err
	}

	updatedAt := rec.UpdatedAt
	return &models.SettingItem{
		Key:       key,
		Value:     rec.SettingValue,
		IsPublic:  true,
		UpdatedAt: &updatedAt,
	}, nil
}

func (s *SettingService) UpdateByKey(ctx context.Context, key string, rawValue json.RawMessage, adminUserID string) (*models.SettingItem, error) {
	if !models.IsValidSettingKey(key) {
		return nil, ErrInvalidSettingKey
	}

	normalized, err := s.validateAndNormalize(ctx, key, rawValue)
	if err != nil {
		return nil, err
	}

	now := time.Now().UTC()
	record := &models.SettingRecord{
		ID:           utils.NewULID(),
		SettingKey:   key,
		SettingValue: normalized,
		UpdatedAt:    now,
	}

	if err := s.settingRepo.Upsert(ctx, record); err != nil {
		return nil, err
	}

	s.invalidateCache()

	slog.InfoContext(ctx, "system setting updated",
		slog.String("setting_key", key),
		slog.String("admin_user_id", adminUserID),
	)

	return &models.SettingItem{
		Key:       key,
		Value:     normalized,
		IsPublic:  true,
		UpdatedAt: &now,
	}, nil
}

func (s *SettingService) GetPublicSettings(ctx context.Context) (*models.PublicSettingsResponse, error) {
	now := time.Now().UTC()

	s.mu.RLock()
	if s.cachedPub != nil && now.Before(s.cacheExpiry) {
		cp := *s.cachedPub
		s.mu.RUnlock()
		return &cp, nil
	}
	s.mu.RUnlock()

	records, err := s.settingRepo.List(ctx)
	if err != nil {
		return nil, err
	}

	pub := models.DefaultPublicSettings()
	for _, rec := range records {
		applySettingRecord(&pub, rec.SettingKey, rec.SettingValue)
	}
	s.resolvePublicMediaURLs(ctx, &pub)

	s.mu.Lock()
	cp := pub
	s.cachedPub = &cp
	s.cacheExpiry = now.Add(s.cacheTTL)
	s.mu.Unlock()

	return &pub, nil
}

func (s *SettingService) GetMaintenanceMode(ctx context.Context) (models.MaintenanceModeSetting, error) {
	pub, err := s.GetPublicSettings(ctx)
	if err != nil {
		return models.MaintenanceModeSetting{}, err
	}
	return pub.MaintenanceMode, nil
}

func (s *SettingService) invalidateCache() {
	s.mu.Lock()
	s.cachedPub = nil
	s.cacheExpiry = time.Time{}
	s.mu.Unlock()
}

func (s *SettingService) resolvePublicMediaURLs(ctx context.Context, pub *models.PublicSettingsResponse) {
	if s.mediaRepo == nil || pub == nil {
		return
	}
	pub.SiteProfile.LogoURL = s.resolveMediaURL(ctx, pub.SiteProfile.LogoMediaID)
	pub.SiteProfile.FaviconURL = s.resolveMediaURL(ctx, pub.SiteProfile.FaviconMediaID)
	pub.SEODefaults.DefaultOGImageURL = s.resolveMediaURL(ctx, pub.SEODefaults.DefaultOGImageID)
}

func (s *SettingService) resolveMediaURL(ctx context.Context, mediaID *string) *string {
	if mediaID == nil || *mediaID == "" {
		return nil
	}
	m, err := s.mediaRepo.GetByID(ctx, *mediaID)
	if err != nil || m == nil || m.URL == "" {
		return nil
	}
	u := m.URL
	return &u
}

func (s *SettingService) validateAndNormalize(ctx context.Context, key string, raw json.RawMessage) (json.RawMessage, error) {
	if len(bytes.TrimSpace(raw)) == 0 || string(bytes.TrimSpace(raw)) == "null" {
		return nil, utils.ValidationErrors{
			"value": {Code: "REQUIRED", Message: "value object is required"},
		}
	}

	switch key {
	case models.SettingKeySiteProfile:
		var cfg models.SiteProfileSetting
		if err := decodeStrictJSON(raw, &cfg); err != nil {
			return nil, err
		}
		if err := cfg.Validate(); err != nil {
			return nil, err
		}
		if err := s.ensureMediaExists(ctx, cfg.LogoMediaID, cfg.FaviconMediaID); err != nil {
			return nil, err
		}
		return json.Marshal(cfg)

	case models.SettingKeySEODefaults:
		var cfg models.SEODefaultsSetting
		if err := decodeStrictJSON(raw, &cfg); err != nil {
			return nil, err
		}
		if err := cfg.Validate(); err != nil {
			return nil, err
		}
		if err := s.ensureMediaExists(ctx, cfg.DefaultOGImageID); err != nil {
			return nil, err
		}
		return json.Marshal(cfg)

	case models.SettingKeySocialLinks:
		var cfg models.SocialLinksSetting
		if err := decodeStrictJSON(raw, &cfg); err != nil {
			return nil, err
		}
		if err := cfg.Validate(); err != nil {
			return nil, err
		}
		return json.Marshal(cfg)

	case models.SettingKeyMaintenanceMode:
		var cfg models.MaintenanceModeSetting
		if err := decodeStrictJSON(raw, &cfg); err != nil {
			return nil, err
		}
		if err := cfg.Validate(); err != nil {
			return nil, err
		}
		return json.Marshal(cfg)

	case models.SettingKeyFeatureFlags:
		var cfg models.FeatureFlagsSetting
		if err := decodeStrictJSON(raw, &cfg); err != nil {
			return nil, err
		}
		if err := cfg.Validate(); err != nil {
			return nil, err
		}
		return json.Marshal(cfg)

	case models.SettingKeyContentConfig:
		var cfg models.ContentConfigSetting
		if err := decodeStrictJSON(raw, &cfg); err != nil {
			return nil, err
		}
		if err := cfg.Validate(); err != nil {
			return nil, err
		}
		return json.Marshal(cfg)

	default:
		return nil, ErrInvalidSettingKey
	}
}

func (s *SettingService) ensureMediaExists(ctx context.Context, ids ...*string) error {
	if s.mediaRepo == nil {
		return nil
	}
	for _, id := range ids {
		if id == nil || *id == "" {
			continue
		}
		if _, err := s.mediaRepo.GetByID(ctx, *id); err != nil {
			if errors.Is(err, repository.ErrMediaNotFound) {
				return ErrMediaNotFound
			}
			return err
		}
	}
	return nil
}

func decodeStrictJSON(raw json.RawMessage, dst any) error {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return utils.ValidationErrors{
			"value": {Code: "INVALID_JSON", Message: "value payload contains invalid or unknown fields"},
		}
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		return utils.ValidationErrors{
			"value": {Code: "INVALID_JSON", Message: "value must be a single JSON object"},
		}
	}
	return nil
}

func applySettingRecord(pub *models.PublicSettingsResponse, key string, raw json.RawMessage) {
	switch key {
	case models.SettingKeySiteProfile:
		var v models.SiteProfileSetting
		if json.Unmarshal(raw, &v) == nil {
			pub.SiteProfile = v
		}
	case models.SettingKeySEODefaults:
		var v models.SEODefaultsSetting
		if json.Unmarshal(raw, &v) == nil {
			pub.SEODefaults = v
		}
	case models.SettingKeySocialLinks:
		var v models.SocialLinksSetting
		if json.Unmarshal(raw, &v) == nil {
			pub.SocialLinks = v
		}
	case models.SettingKeyMaintenanceMode:
		var v models.MaintenanceModeSetting
		if json.Unmarshal(raw, &v) == nil {
			pub.MaintenanceMode = v
		}
	case models.SettingKeyFeatureFlags:
		var v models.FeatureFlagsSetting
		if json.Unmarshal(raw, &v) == nil {
			pub.FeatureFlags = v
		}
	case models.SettingKeyContentConfig:
		var v models.ContentConfigSetting
		if json.Unmarshal(raw, &v) == nil {
			pub.ContentConfig = v
		}
	}
}

func mustMarshalDefaultSetting(key string, defaults models.PublicSettingsResponse) json.RawMessage {
	var v any
	switch key {
	case models.SettingKeySiteProfile:
		v = defaults.SiteProfile
	case models.SettingKeySEODefaults:
		v = defaults.SEODefaults
	case models.SettingKeySocialLinks:
		v = defaults.SocialLinks
	case models.SettingKeyMaintenanceMode:
		v = defaults.MaintenanceMode
	case models.SettingKeyFeatureFlags:
		v = defaults.FeatureFlags
	case models.SettingKeyContentConfig:
		v = defaults.ContentConfig
	default:
		return json.RawMessage(`{}`)
	}
	b, _ := json.Marshal(v)
	return b
}
