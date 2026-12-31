package testutil

import (
	"context"
	"fmt"
	"time"

	"github.com/testcontainers/testcontainers-go/modules/postgres"

	"github.com/AppeiYA/subora-backend/internal/shared/infrastructure/config"
	appdb "github.com/AppeiYA/subora-backend/internal/shared/infrastructure/db"
)

const (
	PostgresImage = "postgres:16-alpine"

	testDBName     = "integration_test"
	testDBUser     = "test_user"
	testDBPassword = "test_password"
	postgresPort   = "5432/tcp"
)

// TestDatabase holds a Postgres container and the application database handle
// opened through shared/infrastructure/db (sqlx and lib/pq).
type TestDatabase struct {
	Container *postgres.PostgresContainer
	DB        *appdb.DB
	Config    config.DBConfig
	DSN       string
}

func SetupTestDatabase(ctx context.Context) (*TestDatabase, error) {
	container, err := postgres.Run(
		ctx,
		PostgresImage,
		postgres.WithDatabase(testDBName),
		postgres.WithUsername(testDBUser),
		postgres.WithPassword(testDBPassword),
		postgres.BasicWaitStrategies(),
	)
	if err != nil {
		return nil, fmt.Errorf("start postgres container: %w", err)
	}

	dsn, err := container.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		_ = terminatePostgresContainer(container)
		return nil, fmt.Errorf("get postgres connection string: %w", err)
	}

	host, err := container.Host(ctx)
	if err != nil {
		_ = terminatePostgresContainer(container)
		return nil, fmt.Errorf("get postgres host: %w", err)
	}

	port, err := container.MappedPort(ctx, postgresPort)
	if err != nil {
		_ = terminatePostgresContainer(container)
		return nil, fmt.Errorf("get postgres port: %w", err)
	}

	dbConfig := config.DBConfig{
		Host:               host,
		Port:               port.Port(),
		User:               testDBUser,
		Password:           testDBPassword,
		Name:               testDBName,
		SSLMode:            "disable",
		MaxOpenConnections: 10,
		MaxIdleConnections: 5,
		MaxLifetimeMinutes: 30,
	}

	database, err := appdb.Connect(dbConfig)
	if err != nil {
		_ = terminatePostgresContainer(container)
		return nil, fmt.Errorf("connect postgres through shared db: %w", err)
	}

	return &TestDatabase{
		Container: container,
		DB:        database,
		Config:    dbConfig,
		DSN:       dsn,
	}, nil
}

func (db *TestDatabase) Close() error {
	if db == nil {
		return nil
	}

	var dbErr error
	if db.DB != nil {
		dbErr = db.DB.Close()
	}

	var containerErr error
	if db.Container != nil {
		containerErr = terminatePostgresContainer(db.Container)
	}

	if dbErr != nil {
		return fmt.Errorf("close test database: %w", dbErr)
	}
	return containerErr
}

func terminatePostgresContainer(container *postgres.PostgresContainer) error {
	if container == nil {
		return nil
	}

	cleanupCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	if err := container.Terminate(cleanupCtx); err != nil {
		return fmt.Errorf("terminate postgres container: %w", err)
	}
	return nil
}
