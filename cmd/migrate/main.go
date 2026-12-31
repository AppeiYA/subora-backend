// Command migrate applies the plain SQL migrations in migrations/ with
// golang-migrate.
//
//	go run ./cmd/migrate -path migrations -database "$MIGRATE_DATABASE_URL" up
//	go run ./cmd/migrate -path migrations -database "$MIGRATE_DATABASE_URL" down
package main

import (
	"errors"
	"flag"
	"fmt"
	"os"

	"github.com/golang-migrate/migrate/v4"
	_ "github.com/golang-migrate/migrate/v4/database/postgres"
	_ "github.com/golang-migrate/migrate/v4/source/file"
)

func main() {
	path := flag.String("path", "migrations", "directory that holds the migration files")
	databaseURL := flag.String("database", os.Getenv("MIGRATE_DATABASE_URL"), "PostgreSQL connection URL")
	flag.Parse()

	command := flag.Arg(0)
	if command == "" {
		command = "up"
	}
	if *databaseURL == "" {
		fmt.Fprintln(os.Stderr, "database URL is required: pass -database or set MIGRATE_DATABASE_URL")
		os.Exit(1)
	}

	m, err := migrate.New("file://"+*path, *databaseURL)
	if err != nil {
		fmt.Fprintf(os.Stderr, "create migrate instance: %v\n", err)
		os.Exit(1)
	}
	defer func() {
		_, _ = m.Close()
	}()

	switch command {
	case "up":
		err = m.Up()
	case "down":
		err = m.Steps(-1)
	case "version":
		version, dirty, versionErr := m.Version()
		if versionErr != nil && !errors.Is(versionErr, migrate.ErrNilVersion) {
			fmt.Fprintf(os.Stderr, "read version: %v\n", versionErr)
			os.Exit(1)
		}
		fmt.Printf("version=%d dirty=%t\n", version, dirty)
		return
	default:
		fmt.Fprintf(os.Stderr, "unknown command %q (use up, down or version)\n", command)
		os.Exit(1)
	}

	if err != nil && !errors.Is(err, migrate.ErrNoChange) {
		fmt.Fprintf(os.Stderr, "migrate %s: %v\n", command, err)
		os.Exit(1)
	}
	fmt.Printf("migrate %s: ok\n", command)
}
