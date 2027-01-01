package integration_test

import (
	"context"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	app "github.com/AppeiYA/subora-backend/internal"
	"github.com/AppeiYA/subora-backend/internal/shared/infrastructure/config"
	"github.com/AppeiYA/subora-backend/tests/testutil"
)

const migrationsPath = "../../migrations"

type testEnv struct {
	suite  *testutil.Suite
	cfg    *config.Config
	router *gin.Engine
	vibed  *fakeVibed
}

var env *testEnv

func TestMain(m *testing.M) {
	flag.Parse()

	if testing.Short() {
		// Integration tests need Docker. Short mode skips them.
		os.Exit(0)
	}

	gin.SetMode(gin.TestMode)
	slog.SetDefault(slog.New(slog.NewTextHandler(io.Discard, nil)))
	_ = io.Discard

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	suite, err := testutil.StartSuite(ctx, migrationsPath)
	cancel()
	if err != nil {
		fmt.Fprintf(os.Stderr, "start integration test suite: %v\n", err)
		os.Exit(1)
	}

	vibedFake := newFakeVibed()
	cfg := testConfig(suite, vibedFake.BaseURL())
	router, err := app.BuildRouter(cfg, suite.Database.DB, suite.Redis.Redis)
	if err != nil {
		vibedFake.Close()
		_ = suite.Close()
		fmt.Fprintf(os.Stderr, "build router: %v\n", err)
		os.Exit(1)
	}

	env = &testEnv{
		suite:  suite,
		cfg:    cfg,
		router: router,
		vibed:  vibedFake,
	}

	code := m.Run()

	vibedFake.Close()
	if err := suite.Close(); err != nil && code == 0 {
		fmt.Fprintf(os.Stderr, "close integration test suite: %v\n", err)
		code = 1
	}
	os.Exit(code)
}

func testConfig(suite *testutil.Suite, vibedBaseURL string) *config.Config {
	return &config.Config{
		App:    config.AppConfig{Env: config.TestEnv},
		API:    config.APIConfig{BaseURL: "/api/v1"},
		DB:     suite.Database.Config,
		Redis:  suite.Redis.Config,
		Server: config.ServerConfig{Address: ":8000"},
		JWT: config.JWTConfig{
			Secret:          "subora-integration-test-secret-that-is-long-enough",
			Issuer:          "subora",
			Audience:        "subora",
			AccessTokenTTL:  15 * time.Minute,
			RefreshTokenTTL: time.Hour,
			Leeway:          30 * time.Second,
		},
		Frontend: config.FrontendConfig{BaseURL: "http://localhost:5173"},
		RateLimit: config.RateLimitConfig{
			RegisterLimit:     5,
			RegisterWindow:    15 * time.Minute,
			LoginLimit:        5,
			LoginWindow:       15 * time.Minute,
			RefreshLimit:      10,
			RefreshWindow:     time.Minute,
			LogoutLimit:       20,
			LogoutWindow:      time.Minute,
			CardDetailsLimit:  10,
			CardDetailsWindow: time.Minute,
		},
		Log: config.LogConfig{Level: "error", Format: "text"},
		Vibed: config.VibedConfig{
			BaseURL:        vibedBaseURL,
			APIKey:         "vbd_test_integration_key",
			WebhookSecret:  testWebhookSecret,
			RequestTimeout: 2 * time.Second,
		},
	}
}

// resetState clears Postgres tables, flushes Redis and resets the fake Vibed
// server before each test. Tests in this package share one database and must
// not run in parallel.
func resetState(t *testing.T) {
	t.Helper()

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	if err := env.suite.Reset(ctx); err != nil {
		t.Fatalf("reset test state: %v", err)
	}
	env.vibed.Reset()
}
