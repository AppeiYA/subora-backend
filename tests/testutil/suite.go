package testutil

import (
	"context"
	"errors"
	"fmt"
)

// Suite groups the containers and connections used by an integration test
// package. Start it once in TestMain and close it there.
type Suite struct {
	Database *TestDatabase
	Redis    *TestRedis
}

// StartSuite starts the Postgres and Redis containers, opens connections
// through the shared infrastructure, and applies the real migrations.
func StartSuite(ctx context.Context, migrationsPath string) (*Suite, error) {
	resolvedPath, err := ResolveMigrationsPath(migrationsPath)
	if err != nil {
		return nil, err
	}

	database, err := SetupTestDatabase(ctx)
	if err != nil {
		return nil, err
	}

	redisClient, err := SetupTestRedis(ctx)
	if err != nil {
		_ = database.Close()
		return nil, err
	}

	if err := RunMigrations(database.DSN, resolvedPath); err != nil {
		_ = errors.Join(redisClient.Close(), database.Close())
		return nil, fmt.Errorf("run database migrations: %w", err)
	}

	return &Suite{
		Database: database,
		Redis:    redisClient,
	}, nil
}

// Reset clears all rows from the application tables and flushes Redis.
func (s *Suite) Reset(ctx context.Context) error {
	if s == nil || s.Database == nil || s.Redis == nil {
		return fmt.Errorf("test suite is not initialized")
	}
	if err := ResetDatabase(ctx, s.Database.DB); err != nil {
		return err
	}
	return ResetRedis(ctx, s.Redis.Redis)
}

func (s *Suite) Close() error {
	if s == nil {
		return nil
	}

	var dbErr, redisErr error
	if s.Database != nil {
		dbErr = s.Database.Close()
	}
	if s.Redis != nil {
		redisErr = s.Redis.Close()
	}
	return errors.Join(dbErr, redisErr)
}
