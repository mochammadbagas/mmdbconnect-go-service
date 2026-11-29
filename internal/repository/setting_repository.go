package repository

import (
	"context"
	"database/sql"
	"errors"

	"github.com/mochammadbagas/mmdbconnect-go-service/internal/models"
	"github.com/mochammadbagas/mmdbconnect-go-service/internal/repository/sqlc"
)

var (
	ErrSettingNotFound = errors.New("setting not found")
)

type SettingRepository interface {
	GetByKey(ctx context.Context, key string) (*models.SettingRecord, error)
	List(ctx context.Context) ([]models.SettingRecord, error)
	Upsert(ctx context.Context, record *models.SettingRecord) error
}

type sqlSettingRepository struct {
	queries *sqlc.Queries
}

func NewSettingRepository(db *sql.DB) SettingRepository {
	return &sqlSettingRepository{
		queries: sqlc.New(db),
	}
}

func (r *sqlSettingRepository) GetByKey(ctx context.Context, key string) (*models.SettingRecord, error) {
	row, err := r.queries.GetSettingByKey(ctx, key)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrSettingNotFound
		}
		return nil, err
	}

	return &models.SettingRecord{
		ID:           row.ID,
		SettingKey:   row.SettingKey,
		SettingValue: row.SettingValue,
		UpdatedAt:    row.UpdatedAt,
	}, nil
}

func (r *sqlSettingRepository) List(ctx context.Context) ([]models.SettingRecord, error) {
	rows, err := r.queries.ListSettings(ctx)
	if err != nil {
		return nil, err
	}

	items := make([]models.SettingRecord, len(rows))
	for i, row := range rows {
		items[i] = models.SettingRecord{
			ID:           row.ID,
			SettingKey:   row.SettingKey,
			SettingValue: row.SettingValue,
			UpdatedAt:    row.UpdatedAt,
		}
	}
	return items, nil
}

func (r *sqlSettingRepository) Upsert(ctx context.Context, record *models.SettingRecord) error {
	return r.queries.UpsertSetting(ctx, sqlc.UpsertSettingParams{
		ID:           record.ID,
		SettingKey:   record.SettingKey,
		SettingValue: record.SettingValue,
		UpdatedAt:    record.UpdatedAt,
	})
}
