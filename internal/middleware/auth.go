package middleware

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/mochammadbagas/mmdbconnect-go-service/internal/models"
	"github.com/mochammadbagas/mmdbconnect-go-service/internal/repository"
	"github.com/mochammadbagas/mmdbconnect-go-service/internal/utils"
)

type contextKey string

const (
	ClaimsContextKey contextKey = "auth_claims"
	UserIDContextKey contextKey = "auth_user_id"
	RoleContextKey   contextKey = "auth_role"
)

type permCacheEntry struct {
	active       bool
	isSuperAdmin bool
	isAdmin      bool
	perms        []string
	expiresAt    time.Time
}

var (
	errPermAccountInactive = errors.New("user account is inactive or unavailable")
	errPermVerifyFailed    = errors.New("failed to verify permissions")
)

var (
	userPermCache    sync.Map
	userPermCacheTTL = 1 * time.Minute
)

// ClearUserPermissionCache clears cached permissions for a specific user (or all users if userID is empty).
func ClearUserPermissionCache(userID string) {
	if userID == "" {
		userPermCache.Range(func(key, _ interface{}) bool {
			userPermCache.Delete(key)
			return true
		})
		return
	}
	userPermCache.Delete(userID)
}

// StartPermissionCacheSweeper runs a periodic background sweeper that purges expired permission cache entries from memory (PERF-05).
func StartPermissionCacheSweeper(ctx context.Context, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			now := time.Now()
			userPermCache.Range(func(key, val interface{}) bool {
				if entry, ok := val.(permCacheEntry); ok && now.After(entry.expiresAt) {
					userPermCache.Delete(key)
				}
				return true
			})
		}
	}
}

// JWTAuthMiddleware verifies the JWT Bearer access token.
func JWTAuthMiddleware(jwtSecret string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			authHeader := r.Header.Get("Authorization")
			if authHeader == "" || !strings.HasPrefix(authHeader, "Bearer ") {
				utils.ErrorCode(w, http.StatusUnauthorized, "TOKEN_REQUIRED", "unauthorized: Authorization header 'Bearer <token>' is required")
				return
			}

			tokenStr := strings.TrimPrefix(authHeader, "Bearer ")
			claims, err := utils.ValidateAccessToken(jwtSecret, tokenStr)
			if err != nil {
				utils.ErrorCode(w, http.StatusUnauthorized, "INVALID_OR_EXPIRED_TOKEN", "unauthorized: invalid or expired token")
				return
			}

			if utils.IsUserTokenRevoked(claims.UserID, claims.IssuedAt) {
				utils.ErrorCode(w, http.StatusUnauthorized, "TOKEN_REVOKED", "unauthorized: token has been revoked")
				return
			}

			// Inject claims into request context
			ctx := context.WithValue(r.Context(), ClaimsContextKey, claims)
			ctx = context.WithValue(ctx, UserIDContextKey, claims.UserID)
			ctx = context.WithValue(ctx, RoleContextKey, claims.Role)

			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// RequirePermission ensures that the authenticated user is active and possesses the specific permission (or active DB-backed Super Admin role).
func RequirePermission(permission string, userRepo repository.UserRepository) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			claims := GetClaimsFromContext(r.Context())
			if claims == nil {
				utils.ErrorCode(w, http.StatusForbidden, "INSUFFICIENT_PERMISSIONS", "forbidden: insufficient permissions to access this resource")
				return
			}
			if userRepo == nil {
				utils.ErrorCode(w, http.StatusForbidden, "PERMISSION_VERIFICATION_FAILED", "forbidden: failed to verify permissions")
				return
			}

			entry, err := loadUserPermEntry(r.Context(), claims.UserID, userRepo)
			if err != nil {
				if errors.Is(err, errPermAccountInactive) {
					utils.ErrorCode(w, http.StatusForbidden, "ACCOUNT_INACTIVE", "forbidden: user account is inactive or unavailable")
					return
				}
				utils.ErrorCode(w, http.StatusForbidden, "PERMISSION_VERIFICATION_FAILED", "forbidden: failed to verify permissions")
				return
			}

			if !entry.active {
				utils.ErrorCode(w, http.StatusForbidden, "ACCOUNT_INACTIVE", "forbidden: user account is not active")
				return
			}

			// Super Admin wildcard bypass only when confirmed active and still holding super_admin in DB
			if claims.IsSuperAdmin() && entry.isSuperAdmin {
				next.ServeHTTP(w, r)
				return
			}

			hasPerm := false
			for _, p := range entry.perms {
				if p == permission || p == "*" {
					hasPerm = true
					break
				}
			}

			if !hasPerm {
				utils.ErrorCode(w, http.StatusForbidden, "INSUFFICIENT_PERMISSIONS", "forbidden: insufficient permissions to access this resource")
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}

func loadUserPermEntry(ctx context.Context, userID string, userRepo repository.UserRepository) (permCacheEntry, error) {
	if cached, ok := userPermCache.Load(userID); ok {
		if cachedEntry, ok := cached.(permCacheEntry); ok && time.Now().Before(cachedEntry.expiresAt) {
			return cachedEntry, nil
		}
		userPermCache.Delete(userID)
	}

	user, err := userRepo.GetByID(ctx, userID)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return permCacheEntry{}, errPermAccountInactive
		}
		return permCacheEntry{}, errPermVerifyFailed
	}

	if user == nil || user.Status != models.StatusActive {
		entry := permCacheEntry{
			active:    false,
			expiresAt: time.Now().Add(userPermCacheTTL),
		}
		userPermCache.Store(userID, entry)
		return entry, nil
	}

	isSuperAdmin, err := userRepo.CheckUserHasRole(ctx, userID, models.RoleSuperAdmin)
	if err != nil {
		return permCacheEntry{}, errPermVerifyFailed
	}

	isAdmin, err := userRepo.CheckUserHasRole(ctx, userID, models.RoleAdmin)
	if err != nil {
		return permCacheEntry{}, errPermVerifyFailed
	}

	perms, err := userRepo.GetUserPermissions(ctx, userID)
	if err != nil {
		return permCacheEntry{}, errPermVerifyFailed
	}

	entry := permCacheEntry{
		active:       true,
		isSuperAdmin: isSuperAdmin,
		isAdmin:      isAdmin,
		perms:        perms,
		expiresAt:    time.Now().Add(userPermCacheTTL),
	}
	userPermCache.Store(userID, entry)
	return entry, nil
}

func isActiveAdminOrSuperAdmin(ctx context.Context, jwtSecret, authHeader string, userRepo repository.UserRepository) bool {
	if jwtSecret == "" || userRepo == nil || !strings.HasPrefix(authHeader, "Bearer ") {
		return false
	}
	tokenStr := strings.TrimPrefix(authHeader, "Bearer ")
	claims, err := utils.ValidateAccessToken(jwtSecret, tokenStr)
	if err != nil || claims == nil || claims.UserID == "" {
		return false
	}
	entry, err := loadUserPermEntry(ctx, claims.UserID, userRepo)
	if err != nil || !entry.active {
		return false
	}
	return entry.isSuperAdmin || entry.isAdmin
}

// GetClaimsFromContext retrieves JWT claims from request context.
func GetClaimsFromContext(ctx context.Context) *utils.JWTClaims {
	if val := ctx.Value(ClaimsContextKey); val != nil {
		if claims, ok := val.(*utils.JWTClaims); ok {
			return claims
		}
	}
	return nil
}

// GetUserIDFromContext retrieves the authenticated user's ID from context.
func GetUserIDFromContext(ctx context.Context) string {
	if val := ctx.Value(UserIDContextKey); val != nil {
		if id, ok := val.(string); ok {
			return id
		}
	}
	return ""
}
