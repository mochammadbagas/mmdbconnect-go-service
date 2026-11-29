package service

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/png"
	"io"
	"math"
	"testing"

	"github.com/mochammadbagas/mmdbconnect-go-service/internal/config"
	"github.com/mochammadbagas/mmdbconnect-go-service/internal/models"
	"github.com/mochammadbagas/mmdbconnect-go-service/internal/repository"
	"github.com/mochammadbagas/mmdbconnect-go-service/internal/storage"
	"github.com/mochammadbagas/mmdbconnect-go-service/internal/utils"
)

type mockMediaRepoForMediaTest struct {
	medias         map[string]*models.Media
	lastListOffset int32
	inUse          bool
}

func newMockMediaRepoForMediaTest() *mockMediaRepoForMediaTest {
	return &mockMediaRepoForMediaTest{medias: make(map[string]*models.Media)}
}

func (r *mockMediaRepoForMediaTest) Create(ctx context.Context, media *models.Media) error {
	if media.ID == "" {
		media.ID = utils.NewULID()
	}
	r.medias[media.ID] = media
	return nil
}

func (r *mockMediaRepoForMediaTest) GetByID(ctx context.Context, id string) (*models.Media, error) {
	if m, ok := r.medias[id]; ok {
		copy := *m
		return &copy, nil
	}
	return nil, repository.ErrMediaNotFound
}

func (r *mockMediaRepoForMediaTest) List(ctx context.Context, limit, offset int32) ([]models.Media, int64, error) {
	r.lastListOffset = offset
	var out []models.Media
	for _, m := range r.medias {
		out = append(out, *m)
	}
	return out, int64(len(out)), nil
}

func (r *mockMediaRepoForMediaTest) Delete(ctx context.Context, id string) error {
	if _, ok := r.medias[id]; !ok {
		return repository.ErrMediaNotFound
	}
	delete(r.medias, id)
	return nil
}

func (r *mockMediaRepoForMediaTest) IsInUse(ctx context.Context, id string) (bool, error) {
	return r.inUse, nil
}

type failingDeleteStorage struct {
	storage.Storage
	deleteErr error
}

func (f failingDeleteStorage) Upload(ctx context.Context, file io.Reader, filename string, contentType string) (string, error) {
	return "/uploads/" + filename, nil
}

func (f failingDeleteStorage) Delete(ctx context.Context, fileURLOrKey string) error {
	return f.deleteErr
}

func (f failingDeleteStorage) Driver() string {
	return "local"
}

func TestMediaService_StorageDiskFallbackAndDeleteErrorAndOffsetClamp(t *testing.T) {
	// 1. S3/R2 fallback to local must persist StorageDisk == "local"
	cfg := &config.Config{
		StorageDriver: "r2", // incomplete S3 creds triggers LocalStorage fallback
		UploadDir:     t.TempDir(),
	}
	store := storage.New(cfg)
	repo := newMockMediaRepoForMediaTest()
	svc := NewMediaService(repo, store, cfg)

	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	img.Set(0, 0, color.RGBA{255, 0, 0, 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("failed to encode png: %v", err)
	}

	uploaded, err := svc.Upload(context.Background(), bytes.NewReader(buf.Bytes()), "pixel.png", "image/png", int64(buf.Len()), "user-1")
	if err != nil {
		t.Fatalf("unexpected upload error: %v", err)
	}
	if uploaded.StorageDisk != "local" {
		t.Fatalf("expected StorageDisk 'local' after fallback, got %q", uploaded.StorageDisk)
	}

	// 2. Huge page number clamps offset safely instead of int32 overflow (AUD-10a)
	if _, _, err := svc.List(context.Background(), 999999999, 20); err != nil {
		t.Fatalf("unexpected List error: %v", err)
	}
	if repo.lastListOffset != math.MaxInt32 {
		t.Fatalf("expected offset clamped to %d, got %d", math.MaxInt32, repo.lastListOffset)
	}

	// 3. store.Delete failure must not be silently swallowed (AUD-06)
	expectedErr := errors.New("permission denied removing object")
	failSvc := NewMediaService(repo, failingDeleteStorage{deleteErr: expectedErr}, cfg)
	err = failSvc.Delete(context.Background(), uploaded.ID)
	if !errors.Is(err, expectedErr) {
		t.Fatalf("expected storage delete error to propagate, got %v", err)
	}
}
