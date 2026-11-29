package middleware_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/mochammadbagas/mmdbconnect-go-service/internal/middleware"
	"github.com/mochammadbagas/mmdbconnect-go-service/internal/models"
	"github.com/mochammadbagas/mmdbconnect-go-service/internal/repository"
	"github.com/mochammadbagas/mmdbconnect-go-service/internal/utils"
)

type mockUserRepoForAuth struct {
	users map[string]*models.User
	roles map[string][]string
	perms map[string][]string
}

func (m *mockUserRepoForAuth) GetByEmail(ctx context.Context, email string) (*models.User, error) {
	return nil, repository.ErrNotFound
}
func (m *mockUserRepoForAuth) GetByUsername(ctx context.Context, username string) (*models.User, error) {
	return nil, repository.ErrNotFound
}
func (m *mockUserRepoForAuth) GetByID(ctx context.Context, id string) (*models.User, error) {
	if u, ok := m.users[id]; ok {
		copy := *u
		return &copy, nil
	}
	return nil, repository.ErrNotFound
}
func (m *mockUserRepoForAuth) Create(ctx context.Context, user *models.User) error { return nil }
func (m *mockUserRepoForAuth) CreateWithProfileAndRole(ctx context.Context, user *models.User, profile *models.UserProfile, roleID string) error {
	return nil
}
func (m *mockUserRepoForAuth) UpdatePassword(ctx context.Context, id string, hash string) error {
	return nil
}
func (m *mockUserRepoForAuth) UpdateUsername(ctx context.Context, id string, username string) error {
	return nil
}
func (m *mockUserRepoForAuth) UpdateStatus(ctx context.Context, id string, status string) error {
	return nil
}
func (m *mockUserRepoForAuth) VerifyEmail(ctx context.Context, id string) error { return nil }
func (m *mockUserRepoForAuth) UpdateEmail(ctx context.Context, id string, email string) error {
	return nil
}
func (m *mockUserRepoForAuth) Count(ctx context.Context) (int64, error)    { return 0, nil }
func (m *mockUserRepoForAuth) Delete(ctx context.Context, id string) error { return nil }
func (m *mockUserRepoForAuth) UpdateByAdmin(ctx context.Context, id string, username, email string) error {
	return nil
}
func (m *mockUserRepoForAuth) ListAdmin(ctx context.Context, filter models.AdminUserFilter) ([]*models.UserWithProfile, int64, error) {
	return nil, 0, nil
}
func (m *mockUserRepoForAuth) GetUserRoles(ctx context.Context, userID string) ([]*models.Role, error) {
	return nil, nil
}
func (m *mockUserRepoForAuth) GetUserRoleNames(ctx context.Context, userID string) ([]string, error) {
	return nil, nil
}
func (m *mockUserRepoForAuth) AssignRole(ctx context.Context, userID, roleID string) error {
	return nil
}
func (m *mockUserRepoForAuth) SetRoles(ctx context.Context, userID string, roleIDs []string) error {
	return nil
}
func (m *mockUserRepoForAuth) CountActiveSuperAdminsExcluding(ctx context.Context, userID string) (int64, error) {
	return 1, nil
}
func (m *mockUserRepoForAuth) GetUserPermissions(ctx context.Context, userID string) ([]string, error) {
	return m.perms[userID], nil
}
func (m *mockUserRepoForAuth) CheckUserHasRole(ctx context.Context, userID, roleName string) (bool, error) {
	for _, r := range m.roles[userID] {
		if r == roleName {
			return true, nil
		}
	}
	return false, nil
}
func (m *mockUserRepoForAuth) HasAssociatedData(ctx context.Context, userID string) (bool, error) {
	return false, nil
}

func TestJWTAuthMiddleware(t *testing.T) {
	secret := "test-secret-key-32-chars-long-123456"
	mw := middleware.JWTAuthMiddleware(secret)

	handler := mw(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		userID := middleware.GetUserIDFromContext(r.Context())
		if userID != "user-123" {
			t.Errorf("unexpected context values: userID=%s", userID)
		}
		w.WriteHeader(http.StatusOK)
	}))

	// Missing header -> 401
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/test", nil)
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected 401 for missing token, got %d", rec.Code)
	}

	// Valid token -> 200
	token, err := utils.GenerateAccessToken(secret, time.Hour, "user-123", "testuser", "user@test.com", "admin")
	if err != nil {
		t.Fatalf("failed to generate token: %v", err)
	}

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/test", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Errorf("expected 200 for valid token, got %d", rec.Code)
	}
}

func TestPermissionCacheSweeperAndClear(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Sweeper runs and terminates cleanly
	done := make(chan struct{})
	go func() {
		middleware.StartPermissionCacheSweeper(ctx, 10*time.Millisecond)
		close(done)
	}()

	time.Sleep(30 * time.Millisecond)
	cancel()

	select {
	case <-done:
		// Stopped cleanly
	case <-time.After(500 * time.Millisecond):
		t.Fatal("cache sweeper did not terminate cleanly upon context cancellation")
	}

	// Verify ClearUserPermissionCache does not panic
	middleware.ClearUserPermissionCache("user-123")
	middleware.ClearUserPermissionCache("")
}

func TestRequirePermission_StatusAndSuperAdminChecks(t *testing.T) {
	secret := "test-secret-key-32-chars-long-123456"
	repo := &mockUserRepoForAuth{
		users: map[string]*models.User{
			"super-active":    {ID: "super-active", Status: models.StatusActive, Role: models.RoleSuperAdmin},
			"super-suspended": {ID: "super-suspended", Status: models.StatusSuspended, Role: models.RoleSuperAdmin},
			"super-demoted":   {ID: "super-demoted", Status: models.StatusActive, Role: models.RoleAdmin},
			"editor-inactive": {ID: "editor-inactive", Status: models.StatusInactive, Role: models.RoleAdmin},
		},
		roles: map[string][]string{
			"super-active":    {models.RoleSuperAdmin},
			"super-suspended": {models.RoleSuperAdmin},
			"super-demoted":   {models.RoleAdmin},
			"editor-inactive": {models.RoleAdmin},
		},
		perms: map[string][]string{
			"super-demoted":   {"articles.read"},
			"editor-inactive": {"articles.create"},
		},
	}

	chain := middleware.JWTAuthMiddleware(secret)(
		middleware.RequirePermission("roles.update", repo)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
		})),
	)

	makeReq := func(uid, role string) int {
		middleware.ClearUserPermissionCache(uid)
		tok, err := utils.GenerateAccessToken(secret, time.Hour, uid, uid, uid+"@test.com", role)
		if err != nil {
			t.Fatalf("failed to generate token: %v", err)
		}
		req := httptest.NewRequest(http.MethodGet, "/admin", nil)
		req.Header.Set("Authorization", "Bearer "+tok)
		rec := httptest.NewRecorder()
		chain.ServeHTTP(rec, req)
		return rec.Code
	}

	if code := makeReq("super-active", models.RoleSuperAdmin); code != http.StatusOK {
		t.Errorf("expected 200 for active DB-backed super_admin, got %d", code)
	}
	if code := makeReq("super-suspended", models.RoleSuperAdmin); code != http.StatusForbidden {
		t.Errorf("expected 403 for suspended super_admin, got %d", code)
	}
	if code := makeReq("super-deleted", models.RoleSuperAdmin); code != http.StatusForbidden {
		t.Errorf("expected 403 for deleted super_admin, got %d", code)
	}
	if code := makeReq("super-demoted", models.RoleSuperAdmin); code != http.StatusForbidden {
		t.Errorf("expected 403 for demoted super_admin without permission, got %d", code)
	}
	if code := makeReq("editor-inactive", models.RoleAdmin); code != http.StatusForbidden {
		t.Errorf("expected 403 for inactive admin even with stale role permissions, got %d", code)
	}
}
