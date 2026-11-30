package service_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/mochammadbagas/mmdbconnect-go-service/internal/models"
	"github.com/mochammadbagas/mmdbconnect-go-service/internal/repository"
	"github.com/mochammadbagas/mmdbconnect-go-service/internal/service"
	"github.com/mochammadbagas/mmdbconnect-go-service/internal/utils"
)

type mockArticleRepo struct {
	articlesByID map[string]*models.Article
	slugMap      map[string]*models.Article
}

func newMockArticleRepo() *mockArticleRepo {
	return &mockArticleRepo{
		articlesByID: make(map[string]*models.Article),
		slugMap:      make(map[string]*models.Article),
	}
}

func (m *mockArticleRepo) Create(ctx context.Context, article *models.Article, tagIDs, mediaIDs, relatedIDs []string) error {
	if _, ok := m.slugMap[article.Slug]; ok {
		return repository.ErrArticleSlugExists
	}
	if article.ID == "" {
		article.ID = utils.NewULID()
	}
	m.articlesByID[article.ID] = article
	m.slugMap[article.Slug] = article
	return nil
}

func (m *mockArticleRepo) Update(ctx context.Context, article *models.Article, tagIDs, mediaIDs, relatedIDs []string, userID string) error {
	existing, ok := m.articlesByID[article.ID]
	if !ok {
		return repository.ErrArticleNotFound
	}
	if existing.Slug != article.Slug {
		if _, collision := m.slugMap[article.Slug]; collision {
			return repository.ErrArticleSlugExists
		}
		delete(m.slugMap, existing.Slug)
		m.slugMap[article.Slug] = article
	}
	m.articlesByID[article.ID] = article
	return nil
}

func (m *mockArticleRepo) Delete(ctx context.Context, id string) error {
	existing, ok := m.articlesByID[id]
	if !ok {
		return repository.ErrArticleNotFound
	}
	// Option A: rename slug on soft-delete
	now := time.Now().UTC()
	existing.DeletedAt = &now
	delete(m.slugMap, existing.Slug)

	baseSlug := existing.Slug
	if len(baseSlug) > 220 {
		baseSlug = baseSlug[:220]
	}
	existing.Slug = baseSlug + "-deleted-" + strings.ToLower(utils.NewULID())
	m.slugMap[existing.Slug] = existing
	return nil
}

func (m *mockArticleRepo) GetByID(ctx context.Context, id string) (*models.Article, error) {
	if a, ok := m.articlesByID[id]; ok && a.DeletedAt == nil {
		return a, nil
	}
	return nil, repository.ErrArticleNotFound
}

func (m *mockArticleRepo) GetBySlug(ctx context.Context, slug string) (*models.Article, error) {
	if a, ok := m.slugMap[slug]; ok && a.DeletedAt == nil {
		return a, nil
	}
	return nil, repository.ErrArticleNotFound
}

func (m *mockArticleRepo) GetPublishedBySlug(ctx context.Context, slug string) (*models.Article, error) {
	if a, ok := m.slugMap[slug]; ok && a.DeletedAt == nil && a.Status == models.StatusPublished {
		return a, nil
	}
	return nil, repository.ErrArticleNotFound
}

func (m *mockArticleRepo) ListPublic(ctx context.Context, filter models.ArticleFilter) ([]models.Article, int64, error) {
	var list []models.Article
	for _, a := range m.articlesByID {
		if a.DeletedAt == nil && a.Status == models.StatusPublished {
			list = append(list, *a)
		}
	}
	return list, int64(len(list)), nil
}

func (m *mockArticleRepo) ListAdmin(ctx context.Context, filter models.ArticleFilter) ([]models.Article, int64, error) {
	var list []models.Article
	for _, a := range m.articlesByID {
		if a.DeletedAt == nil {
			list = append(list, *a)
		}
	}
	return list, int64(len(list)), nil
}

func (m *mockArticleRepo) PublishScheduled(ctx context.Context) error { return nil }
func (m *mockArticleRepo) Count(ctx context.Context) (int64, error) {
	return int64(len(m.articlesByID)), nil
}
func (m *mockArticleRepo) ListRevisions(ctx context.Context, articleID string) ([]models.ArticleRevision, error) {
	return nil, nil
}
func (m *mockArticleRepo) CheckArticlePublishedExists(ctx context.Context, id string) (bool, error) {
	if a, ok := m.articlesByID[id]; ok && a.DeletedAt == nil && a.Status == models.StatusPublished {
		return true, nil
	}
	return false, nil
}

type mockArticleCategoryRepo struct {
	catsByID map[string]*models.ArticleCategory
}

func newMockArticleCategoryRepo() *mockArticleCategoryRepo {
	return &mockArticleCategoryRepo{catsByID: make(map[string]*models.ArticleCategory)}
}

func (m *mockArticleCategoryRepo) List(ctx context.Context) ([]models.ArticleCategory, error) {
	return nil, nil
}
func (m *mockArticleCategoryRepo) ListPublic(ctx context.Context) ([]models.ArticleCategory, error) {
	return nil, nil
}
func (m *mockArticleCategoryRepo) GetByID(ctx context.Context, id string) (*models.ArticleCategory, error) {
	if c, ok := m.catsByID[id]; ok {
		return c, nil
	}
	return nil, repository.ErrNotFound
}
func (m *mockArticleCategoryRepo) GetBySlug(ctx context.Context, slug string) (*models.ArticleCategory, error) {
	return nil, nil
}
func (m *mockArticleCategoryRepo) Create(ctx context.Context, cat *models.ArticleCategory) error {
	m.catsByID[cat.ID] = cat
	return nil
}
func (m *mockArticleCategoryRepo) Update(ctx context.Context, cat *models.ArticleCategory) error {
	return nil
}
func (m *mockArticleCategoryRepo) Delete(ctx context.Context, id string) error { return nil }
func (m *mockArticleCategoryRepo) Count(ctx context.Context) (int64, error)    { return 0, nil }
func (m *mockArticleCategoryRepo) CountArticlesByCategoryID(ctx context.Context, categoryID string) (int64, error) {
	return 0, nil
}

type mockArticleTagRepo struct{}

func (m *mockArticleTagRepo) List(ctx context.Context) ([]models.ArticleTag, error) { return nil, nil }
func (m *mockArticleTagRepo) ListPublic(ctx context.Context) ([]models.ArticleTag, error) {
	return nil, nil
}
func (m *mockArticleTagRepo) GetByID(ctx context.Context, id string) (*models.ArticleTag, error) {
	return nil, nil
}
func (m *mockArticleTagRepo) GetBySlug(ctx context.Context, slug string) (*models.ArticleTag, error) {
	return nil, nil
}
func (m *mockArticleTagRepo) GetByName(ctx context.Context, name string) (*models.ArticleTag, error) {
	return nil, nil
}
func (m *mockArticleTagRepo) Create(ctx context.Context, tag *models.ArticleTag) error { return nil }
func (m *mockArticleTagRepo) Update(ctx context.Context, tag *models.ArticleTag) error { return nil }
func (m *mockArticleTagRepo) Delete(ctx context.Context, id string) error              { return nil }
func (m *mockArticleTagRepo) Count(ctx context.Context) (int64, error)                 { return 0, nil }
func (m *mockArticleTagRepo) GetOrCreateTags(ctx context.Context, names []string) ([]models.ArticleTag, error) {
	var tags []models.ArticleTag
	for _, n := range names {
		tags = append(tags, models.ArticleTag{ID: utils.NewULID(), Name: n, Slug: utils.GenerateSlugWithPrefix(n, "article-tag", 100)})
	}
	return tags, nil
}

func TestArticleService_CRUDAndSoftDeleteSlugReuse(t *testing.T) {
	articleRepo := newMockArticleRepo()
	categoryRepo := newMockArticleCategoryRepo()
	tagRepo := &mockArticleTagRepo{}

	svc := service.NewArticleService(articleRepo, categoryRepo, tagRepo)
	ctx := context.Background()

	// Invalid category ID should return ErrArticleCategoryNotFound
	missingCatID := utils.NewULID()
	_, err := svc.Create(ctx, "author-123", models.CreateArticleInput{
		Title:      "Article With Missing Category",
		Content:    "<p>Content</p>",
		CategoryID: &missingCatID,
		Status:     models.StatusPublished,
	})
	if !errors.Is(err, service.ErrArticleCategoryNotFound) {
		t.Fatalf("expected ErrArticleCategoryNotFound, got %v", err)
	}

	// Valid category ID should pass
	validCatID := utils.NewULID()
	_ = categoryRepo.Create(ctx, &models.ArticleCategory{ID: validCatID, Name: "Go", Slug: "go"})

	// 1. Create Article A with title "Belajar Golang"
	input1 := models.CreateArticleInput{
		Title:      "Belajar Golang",
		Content:    "<p>Halo Dunia</p>",
		CategoryID: &validCatID,
		Tags:       []string{"Go", "Backend"},
		Status:     models.StatusPublished,
	}
	artA, err := svc.Create(ctx, "author-123", input1)
	if err != nil {
		t.Fatalf("failed to create article: %v", err)
	}
	if artA.Slug != "belajar-golang" {
		t.Errorf("expected slug 'belajar-golang', got %q", artA.Slug)
	}

	// 2. Duplicate slug should be rejected
	_, err = svc.Create(ctx, "author-123", input1)
	if !errors.Is(err, service.ErrArticleSlugExists) {
		t.Errorf("expected ErrArticleSlugExists, got %v", err)
	}

	// 3. Delete Article A (soft-delete with slug renaming Option A)
	if err := svc.Delete(ctx, artA.ID); err != nil {
		t.Fatalf("failed to delete article: %v", err)
	}

	// 4. Create Article B with the SAME slug "belajar-golang" -> MUST SUCCEED (BUG-01 Fix)
	artB, err := svc.Create(ctx, "author-456", input1)
	if err != nil {
		t.Fatalf("BUG-01 REGRESSION: creating article with previously deleted slug failed: %v", err)
	}
	if artB.Slug != "belajar-golang" {
		t.Errorf("expected new article B to take 'belajar-golang', got %q", artB.Slug)
	}

	// 5. Non-Latin title slug fallback (BUG-03 Fix)
	inputNonLatin := models.CreateArticleInput{
		Title:   "こんにちは 世界",
		Content: "<p>Japanese Title</p>",
		Status:  models.StatusPublished,
	}
	artC, err := svc.Create(ctx, "author-123", inputNonLatin)
	if err != nil {
		t.Fatalf("failed to create non-Latin article: %v", err)
	}
	if !strings.HasPrefix(artC.Slug, "article-") {
		t.Errorf("BUG-03 REGRESSION: expected fallback slug starting with 'article-', got %q", artC.Slug)
	}
}

type mockMediaRepoForArticleTest struct {
	medias map[string]*models.Media
}

func (m *mockMediaRepoForArticleTest) Create(ctx context.Context, media *models.Media) error {
	m.medias[media.ID] = media
	return nil
}
func (m *mockMediaRepoForArticleTest) GetByID(ctx context.Context, id string) (*models.Media, error) {
	if item, ok := m.medias[id]; ok {
		return item, nil
	}
	return nil, repository.ErrMediaNotFound
}
func (m *mockMediaRepoForArticleTest) List(ctx context.Context, limit, offset int32) ([]models.Media, int64, error) {
	return nil, 0, nil
}
func (m *mockMediaRepoForArticleTest) Delete(ctx context.Context, id string) error { return nil }
func (m *mockMediaRepoForArticleTest) IsInUse(ctx context.Context, id string) (bool, error) {
	return false, nil
}

func TestArticleService_MediaCheckAndStatusTransitions(t *testing.T) {
	articleRepo := newMockArticleRepo()
	categoryRepo := newMockArticleCategoryRepo()
	tagRepo := &mockArticleTagRepo{}
	mediaRepo := &mockMediaRepoForArticleTest{medias: make(map[string]*models.Media)}

	svc := service.NewArticleService(articleRepo, categoryRepo, tagRepo)
	svc.SetMediaRepository(mediaRepo)
	ctx := context.Background()

	// 1. Missing featured_image_id -> ErrMediaNotFound (AUD-05)
	missingMediaID := utils.NewULID()
	_, err := svc.Create(ctx, "author-1", models.CreateArticleInput{
		Title:           "With Missing Media",
		Content:         "<p>Body</p>",
		FeaturedImageID: &missingMediaID,
		Status:          models.StatusDraft,
	})
	if !errors.Is(err, service.ErrMediaNotFound) {
		t.Fatalf("expected ErrMediaNotFound for missing featured_image_id, got %v", err)
	}

	// 2. Status transition: published -> scheduled -> draft -> published (AUD-09b)
	pastPublished := time.Now().UTC().Add(-48 * time.Hour)
	created, err := svc.Create(ctx, "author-1", models.CreateArticleInput{
		Title:       "Lifecycle Article",
		Content:     "<p>Lifecycle body</p>",
		Status:      models.StatusPublished,
		PublishedAt: &pastPublished,
	})
	if err != nil {
		t.Fatalf("failed to create article: %v", err)
	}

	nextWeek := time.Now().UTC().Add(7 * 24 * time.Hour)
	scheduled, err := svc.Update(ctx, created.ID, "author-1", models.UpdateArticleInput{
		Title:       created.Title,
		Content:     created.Content,
		Status:      models.StatusScheduled,
		ScheduledAt: &nextWeek,
	})
	if err != nil {
		t.Fatalf("failed to transition published -> scheduled: %v", err)
	}
	if scheduled.PublishedAt == nil || !scheduled.PublishedAt.Equal(nextWeek) {
		t.Fatalf("expected PublishedAt to update to ScheduledAt (%v), got %v", nextWeek, scheduled.PublishedAt)
	}

	drafted, err := svc.Update(ctx, created.ID, "author-1", models.UpdateArticleInput{
		Title:   created.Title,
		Content: created.Content,
		Status:  models.StatusDraft,
	})
	if err != nil {
		t.Fatalf("failed to transition scheduled -> draft: %v", err)
	}
	if drafted.ScheduledAt != nil || drafted.PublishedAt != nil {
		t.Fatalf("expected ScheduledAt & PublishedAt cleared on draft, got scheduled=%v published=%v", drafted.ScheduledAt, drafted.PublishedAt)
	}
}
