package main

import (
	"context"
	"errors"
	"flag"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/mochammadbagas/mmdbconnect-go-service/internal/config"
	"github.com/mochammadbagas/mmdbconnect-go-service/internal/database"
	"github.com/mochammadbagas/mmdbconnect-go-service/internal/handlers"
	"github.com/mochammadbagas/mmdbconnect-go-service/internal/logger"
	"github.com/mochammadbagas/mmdbconnect-go-service/internal/mailer"
	"github.com/mochammadbagas/mmdbconnect-go-service/internal/middleware"
	"github.com/mochammadbagas/mmdbconnect-go-service/internal/repository"
	"github.com/mochammadbagas/mmdbconnect-go-service/internal/routes"
	"github.com/mochammadbagas/mmdbconnect-go-service/internal/service"
	"github.com/mochammadbagas/mmdbconnect-go-service/internal/storage"
	"github.com/mochammadbagas/mmdbconnect-go-service/internal/worker"
)

func main() {
	// 1. Command Line Flags
	fresh := flag.Bool("fresh", false, "Drop and recreate all database tables before running migrations")
	flag.Parse()

	// 2. Load Configurations
	cfg := config.Load()

	// 2.1 Enforce strict safeguard against database reset in production
	if *fresh && cfg.AppEnv == "production" {
		slog.Error("FATAL: Flag -fresh is strictly prohibited in production environment to prevent irreversible data loss!")
		os.Exit(1)
	}

	// 3. Structured Logging Setup (Environment-Aware & Context-Aware via log/slog)
	logger.Init(cfg)
	slog.Info("Starting mmdbconnect go service REST API bootstrap...",
		slog.String("app_env", cfg.AppEnv),
		slog.String("log_level", cfg.LogLevel),
		slog.String("log_format", cfg.LogFormat),
	)

	// 4. Initialize Database (Connection Pool, Migrations, & Seeder)
	db, err := database.Init(cfg, *fresh)
	if err != nil {
		slog.Error("Failed to initialize MySQL database", slog.Any("error", err))
		os.Exit(1)
	}
	defer db.Close()

	// 5. Initialize Repositories (ULID & database/sql via sqlc)
	userRepo := repository.NewUserRepository(db)
	profileRepo := repository.NewUserProfileRepository(db)
	refreshTokenRepo := repository.NewRefreshTokenRepository(db)
	authTokenRepo := repository.NewAuthTokenRepository(db)
	articleCategoryRepo := repository.NewArticleCategoryRepository(db)
	articleTagRepo := repository.NewArticleTagRepository(db)
	mediaRepo := repository.NewMediaRepository(db)
	articleRepo := repository.NewArticleRepository(db)
	analyticsRepo := repository.NewAnalyticsRepository(db)
	roleRepo := repository.NewRoleRepository(db)
	permRepo := repository.NewPermissionRepository(db)
	settingRepo := repository.NewSettingRepository(db)

	// 6. Initialize Mailer (Pluggable: LogMailer for Dev / ResendMailer for Prod)
	mailSvc := mailer.New(cfg)

	// 7. Initialize Storage (Pluggable: LocalStorage for Dev / S3 or Cloudflare R2 for Prod)
	storageSvc := storage.New(cfg)

	// 8. Initialize Services (Business Logic Layer)
	authSvc := service.NewAuthService(userRepo, profileRepo, refreshTokenRepo, authTokenRepo, mailSvc, cfg, roleRepo)
	userSvc := service.NewUserService(userRepo, profileRepo, authTokenRepo, refreshTokenRepo, mailSvc, cfg)
	articleCategorySvc := service.NewArticleCategoryService(articleCategoryRepo)
	articleTagSvc := service.NewArticleTagService(articleTagRepo)
	mediaSvc := service.NewMediaService(mediaRepo, storageSvc, cfg)
	articleSvc := service.NewArticleService(articleRepo, articleCategoryRepo, articleTagRepo)
	articleSvc.SetMediaRepository(mediaRepo)
	analyticsSvc := service.NewAnalyticsService(analyticsRepo, articleRepo, cfg.JWTSecret)
	rbacSvc := service.NewRBACService(roleRepo, permRepo)
	adminUserSvc := service.NewAdminUserService(userRepo, profileRepo, roleRepo, refreshTokenRepo)
	settingSvc := service.NewSettingService(settingRepo, mediaRepo)

	// 9. Initialize HTTP Handlers
	authHandler := handlers.NewAuthHandler(authSvc, cfg)
	userHandler := handlers.NewUserHandler(userSvc, cfg, storageSvc)
	adminArticleHandler := handlers.NewAdminArticleHandler(articleSvc)
	publicArticleHandler := handlers.NewPublicArticleHandler(articleSvc)
	adminArticleCategoryHandler := handlers.NewAdminArticleCategoryHandler(articleCategorySvc)
	publicArticleCategoryHandler := handlers.NewPublicArticleCategoryHandler(articleCategorySvc, articleSvc)
	articleTagHandler := handlers.NewArticleTagHandler(articleTagSvc)
	mediaHandler := handlers.NewMediaHandler(mediaSvc)
	analyticsHandler := handlers.NewAnalyticsHandler(analyticsSvc)
	roleHandler := handlers.NewRoleHandler(rbacSvc)
	adminUserHandler := handlers.NewAdminUserHandler(adminUserSvc, storageSvc)
	settingHandler := handlers.NewSettingHandler(settingSvc, storageSvc)

	// 10. Setup Chi HTTP Router
	router := routes.Setup(
		cfg,
		authHandler,
		userHandler,
		adminArticleHandler,
		publicArticleHandler,
		adminArticleCategoryHandler,
		publicArticleCategoryHandler,
		articleTagHandler,
		mediaHandler,
		analyticsHandler,
		roleHandler,
		adminUserHandler,
		settingHandler,
		settingSvc,
		userRepo,
		db,
	)

	// 11. Start Background Concurrency Workers with Graceful Shutdown
	cleanupCtx, stopCleanup := context.WithCancel(context.Background())
	defer stopCleanup()
	var workerWg sync.WaitGroup

	// Token cleanup (every 24 hours)
	workerWg.Add(1)
	go func() {
		defer workerWg.Done()
		startTokenCleanup(cleanupCtx, refreshTokenRepo, authTokenRepo, 24*time.Hour)
	}()

	// Scheduled article publisher (every 1 minute)
	workerWg.Add(1)
	go func() {
		defer workerWg.Done()
		worker.StartScheduledPublisher(cleanupCtx, articleRepo, 1*time.Minute)
	}()

	// Daily analytics aggregator (every 1 hour)
	workerWg.Add(1)
	go func() {
		defer workerWg.Done()
		worker.StartAnalyticsAggregator(cleanupCtx, analyticsSvc, 1*time.Hour)
	}()

	// Permission cache sweeper (every 5 minutes) (PERF-05)
	workerWg.Add(1)
	go func() {
		defer workerWg.Done()
		middleware.StartPermissionCacheSweeper(cleanupCtx, 5*time.Minute)
	}()

	// 12. Run HTTP Server with Graceful Shutdown
	runServer(router, cfg.Port, stopCleanup, &workerWg)
}

func startTokenCleanup(ctx context.Context, tokenRepo repository.RefreshTokenRepository, authTokenRepo repository.AuthTokenRepository, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	// Run initial cleanup on startup
	if err := tokenRepo.DeleteExpired(ctx); err != nil {
		slog.Error("Failed to clean up expired refresh tokens on startup", slog.Any("error", err))
	}
	if err := authTokenRepo.DeleteExpiredOrUsed(ctx); err != nil {
		slog.Error("Failed to clean up expired auth tokens on startup", slog.Any("error", err))
	}

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := tokenRepo.DeleteExpired(ctx); err != nil {
				slog.Error("Failed to clean up expired refresh tokens periodically", slog.Any("error", err))
			}
			if err := authTokenRepo.DeleteExpiredOrUsed(ctx); err != nil {
				slog.Error("Failed to clean up expired auth tokens periodically", slog.Any("error", err))
			}
		}
	}
}

func runServer(handler http.Handler, port string, stopWorkers context.CancelFunc, workerWg *sync.WaitGroup) {
	serverAddr := ":" + port
	srv := &http.Server{
		Addr:         serverAddr,
		Handler:      handler,
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 15 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)

	go func() {
		slog.Info("HTTP server is running and listening for requests", slog.String("port", port), slog.String("addr", serverAddr))
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			slog.Error("HTTP server encountered a fatal error", slog.Any("error", err))
			os.Exit(1)
		}
	}()

	<-quit
	slog.Info("Shutdown signal received. Shutting down server gracefully...")

	// 1. Shut down HTTP server gracefully first to stop accepting new traffic (ARCH-01)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := srv.Shutdown(ctx); err != nil {
		slog.Error("Graceful HTTP server shutdown failed, forcing exit", slog.Any("error", err))
		os.Exit(1)
	}
	slog.Info("HTTP server stopped accepting new requests.")

	// 2. Cancel context for background workers and wait with bounded timeout
	if stopWorkers != nil {
		stopWorkers()
	}
	if workerWg != nil {
		workerDone := make(chan struct{})
		go func() {
			workerWg.Wait()
			close(workerDone)
		}()

		select {
		case <-workerDone:
			slog.Info("All background concurrency workers stopped safely.")
		case <-time.After(5 * time.Second):
			slog.Warn("Background workers timed out (5s), forcing exit.")
		}
	}

	slog.Info("Server stopped safely.")
}
