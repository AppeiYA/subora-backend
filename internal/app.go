package app

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"

	jwtadapter "github.com/AppeiYA/subora-backend/internal/identity/adapters/out/jwt"
	"github.com/AppeiYA/subora-backend/internal/shared/infrastructure/config"
	"github.com/AppeiYA/subora-backend/internal/shared/infrastructure/db"
	"github.com/AppeiYA/subora-backend/internal/shared/infrastructure/generator"
	"github.com/AppeiYA/subora-backend/internal/shared/infrastructure/logger"
	"github.com/AppeiYA/subora-backend/internal/shared/infrastructure/redis"
	"github.com/AppeiYA/subora-backend/internal/shared/infrastructure/response"
	"github.com/AppeiYA/subora-backend/internal/shared/infrastructure/server"
)

type App struct {
	config *config.Config
	server *server.Server
}

func NewApp() *App {
	return &App{}
}

func (a *App) Config() (*config.Config, error) {
	if a.config == nil {
		cfg, err := config.Load()
		if err != nil {
			return nil, err
		}
		a.config = cfg
	}
	return a.config, nil
}

func (a *App) Run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	cfg, err := config.Load()
	if err != nil {
		return err
	}
	a.config = cfg

	appLogger := logger.New(logger.Options{
		Level:       cfg.Log.Level,
		Format:      cfg.Log.Format,
		AddSource:   cfg.Log.AddSource,
		ServiceName: "subora-backend",
		Environment: string(cfg.App.Env),
	})
	logger.SetDefault(appLogger)
	appLogger.Info("app creds", slog.String("env", string(cfg.App.Env)), slog.String("frontend_url", cfg.Frontend.BaseURL))

	database, err := db.Connect(cfg.DB)
	if err != nil {
		return err
	}
	defer func() {
		if err := database.Close(); err != nil {
			appLogger.Error("failed to close database", slog.String("error.message", err.Error()))
		}
	}()

	redisClient, err := redis.Connect(cfg.Redis)
	if err != nil {
		return err
	}
	defer func() {
		if err := redisClient.Close(); err != nil {
			appLogger.Error("failed to close redis client", slog.String("error.message", err.Error()))
		}
	}()

	router, err := BuildRouter(cfg, database, redisClient)
	if err != nil {
		return err
	}

	a.server = server.New(router, &cfg.Server)

	errCH := make(chan error, 1)
	go func() {
		appLogger.Info("server is running", slog.String("server.address", cfg.Server.Address))
		if err := a.server.Start(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCH <- err
		}
	}()

	var runErr error

	select {
	case err := <-errCH:
		runErr = err
	case <-ctx.Done():
		appLogger.Info("shutting down server")
	}

	shutDownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := a.server.Shutdown(shutDownCtx); err != nil {
		runErr = errors.Join(runErr, err)
	}

	return runErr
}

// BuildRouter builds the HTTP router from config and the open connections.
// App.Run uses it to serve traffic, and integration tests use it to drive the
// real routes and middleware through httptest.
func BuildRouter(cfg *config.Config, database *db.DB, redisClient *redis.Redis) (*gin.Engine, error) {
	appLogger := slog.Default()

	router := gin.New()
	if err := router.SetTrustedProxies(cfg.RateLimit.TrustedProxies); err != nil {
		return nil, err
	}
	router.Use(logger.GinLogger(appLogger), logger.GinRecovery(appLogger))
	router.Use(corsMiddleware(cfg.Frontend.BaseURL))
	router.Use(requestBodyLimit())
	api := router.Group("/api")

	api.GET("/healthz", func(c *gin.Context) {
		response.Success(c, "OK", http.StatusOK, nil)
	})

	txManager := db.NewTransactionManager(database)
	baseRepo := db.NewRepository(database)
	accessTokenService := jwtadapter.NewJWTService(cfg.JWT)
	idGen := &generator.IDGenerator{}

	app := &App{}
	identityModule := app.buildIdentity(cfg, baseRepo, redisClient, accessTokenService, idGen)
	subscriptionModule := app.buildSubscription(baseRepo, idGen, txManager)
	cardModule, err := app.buildCard(cfg, baseRepo, txManager, idGen, redisClient)
	if err != nil {
		return nil, err
	}

	if err := NewRouter(
		api,
		identityModule.Handler(),
		subscriptionModule.Handler(),
		cardModule.Handler(),
		identityModule.AuthMiddleware(),
	); err != nil {
		return nil, err
	}
	cardModule.WebhookHandler().Register(router)

	return router, nil
}
