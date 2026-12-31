package integration_test

import (
	"context"
	"testing"
	"time"

	"github.com/AppeiYA/subora-backend/tests/testutil"
)

func TestMigrationsUpDownUp(t *testing.T) {
	resetState(t)

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	dsn := env.suite.Database.DSN
	path := migrationsPath

	expectedTables := []string{"users", "subscriptions", "virtual_cards", "webhook_events", "card_orders"}

	// Start from a fully migrated database.
	version, dirty, err := testutil.MigrationVersion(dsn, path)
	if err != nil {
		t.Fatalf("read migration version: %v", err)
	}
	if version != 4 || dirty {
		t.Fatalf("initial migration state = version %d dirty %t, want version 4 dirty false", version, dirty)
	}
	assertTablesExist(t, ctx, expectedTables, true)
	assertColumnExists(t, ctx, "virtual_cards", "subscription_id", false)
	assertColumnExists(t, ctx, "virtual_cards", "last4", true)
	assertColumnExists(t, ctx, "subscriptions", "card_id", true)

	// Roll all the way down.
	if err := testutil.RollbackAllMigrations(dsn, path); err != nil {
		t.Fatalf("rollback all migrations: %v", err)
	}
	version, dirty, err = testutil.MigrationVersion(dsn, path)
	if err != nil {
		t.Fatalf("read migration version after down: %v", err)
	}
	if version != 0 || dirty {
		t.Fatalf("migration state after down = version %d dirty %t, want version 0 dirty false", version, dirty)
	}
	assertTablesExist(t, ctx, expectedTables, false)

	// Apply them all again.
	if err := testutil.RunMigrations(dsn, path); err != nil {
		t.Fatalf("migrate up again: %v", err)
	}
	version, dirty, err = testutil.MigrationVersion(dsn, path)
	if err != nil {
		t.Fatalf("read migration version after second up: %v", err)
	}
	if version != 4 || dirty {
		t.Fatalf("migration state after second up = version %d dirty %t, want version 4 dirty false", version, dirty)
	}
	assertTablesExist(t, ctx, expectedTables, true)
	assertColumnExists(t, ctx, "virtual_cards", "subscription_id", false)
	assertColumnExists(t, ctx, "subscriptions", "card_id", true)
}

func assertTablesExist(t *testing.T, ctx context.Context, tables []string, want bool) {
	t.Helper()

	for _, table := range tables {
		var count int
		if err := env.suite.Database.DB.Conn().GetContext(
			ctx,
			&count,
			`SELECT COUNT(*) FROM information_schema.tables WHERE table_schema = 'public' AND table_name = $1`,
			table,
		); err != nil {
			t.Fatalf("check table %s: %v", table, err)
		}

		exists := count == 1
		if exists != want {
			t.Fatalf("table %s exists = %t, want %t", table, exists, want)
		}
	}
}

func assertColumnExists(t *testing.T, ctx context.Context, table, column string, want bool) {
	t.Helper()

	var count int
	if err := env.suite.Database.DB.Conn().GetContext(
		ctx,
		&count,
		`SELECT COUNT(*) FROM information_schema.columns WHERE table_schema = 'public' AND table_name = $1 AND column_name = $2`,
		table,
		column,
	); err != nil {
		t.Fatalf("check column %s.%s: %v", table, column, err)
	}
	exists := count == 1
	if exists != want {
		t.Fatalf("column %s.%s exists = %t, want %t", table, column, exists, want)
	}
}
