package testutil

import (
	"context"
	"fmt"
	"strings"

	appdb "github.com/AppeiYA/subora-backend/internal/shared/infrastructure/db"
	redisinfra "github.com/AppeiYA/subora-backend/internal/shared/infrastructure/redis"
)

// ResetDatabase truncates every application table while keeping the migrated
// schema and the schema_migrations bookkeeping table.
func ResetDatabase(ctx context.Context, database *appdb.DB) error {
	if database == nil {
		return fmt.Errorf("test database is not initialized")
	}

	var tables []string
	err := database.Conn().SelectContext(ctx, &tables, `
		SELECT tablename
		FROM pg_tables
		WHERE schemaname = 'public'
		  AND tablename NOT LIKE 'pg_%'
		  AND tablename <> 'schema_migrations'
		ORDER BY tablename
	`)
	if err != nil {
		return fmt.Errorf("list test database tables: %w", err)
	}
	if len(tables) == 0 {
		return nil
	}

	quoted := make([]string, 0, len(tables))
	for _, table := range tables {
		quoted = append(quoted, `"`+strings.ReplaceAll(table, `"`, `""`)+`"`)
	}

	if _, err := database.Conn().ExecContext(
		ctx,
		"TRUNCATE TABLE "+strings.Join(quoted, ", ")+" RESTART IDENTITY CASCADE",
	); err != nil {
		return fmt.Errorf("reset test database: %w", err)
	}
	return nil
}

// ResetRedis removes all keys from the test Redis database.
func ResetRedis(ctx context.Context, redisClient *redisinfra.Redis) error {
	if redisClient == nil {
		return fmt.Errorf("test redis is not initialized")
	}
	if err := redisClient.Client().FlushDB(ctx).Err(); err != nil {
		return fmt.Errorf("reset test redis: %w", err)
	}
	return nil
}
