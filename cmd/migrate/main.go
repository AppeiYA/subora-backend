// Command migrate applies the plain SQL migrations in migrations/ with
// golang-migrate. It uses MIGRATE_DATABASE_URL when set, otherwise it builds
// a connection URL from the DB_* environment variables.
//
//	go run ./cmd/migrate -path migrations -database "$MIGRATE_DATABASE_URL" up
//	go run ./cmd/migrate -path migrations -database "$MIGRATE_DATABASE_URL" down
package main

import (
	"errors"
	"flag"
	"fmt"
	"net"
	"net/url"
	"os"

	"github.com/golang-migrate/migrate/v4"
	_ "github.com/golang-migrate/migrate/v4/database/postgres"
	_ "github.com/golang-migrate/migrate/v4/source/file"

	"github.com/AppeiYA/subora-backend/internal/shared/infrastructure/config"
)

func main() {
	path := flag.String("path", "migrations", "directory that holds the migration files")
	databaseURL := flag.String(
		"database",
		os.Getenv("MIGRATE_DATABASE_URL"),
		"PostgreSQL connection URL (defaults to MIGRATE_DATABASE_URL, then DB_* environment variables)",
	)
	flag.Parse()

	command := flag.Arg(0)
	if command == "" {
		command = "up"
	}
	if *databaseURL == "" {
		dbConfig, err := config.LoadDBConfig()
		if err != nil {
			fmt.Fprintf(os.Stderr, "load database config: %v\n", err)
			os.Exit(1)
		}
		*databaseURL = databaseURLFromConfig(*dbConfig)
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

func databaseURLFromConfig(cfg config.DBConfig) string {
	dbName := "/" + cfg.Name
	connectionURL := url.URL{
		Scheme:  "postgres",
		User:    url.UserPassword(cfg.User, cfg.Password),
		Host:    net.JoinHostPort(cfg.Host, cfg.Port),
		Path:    dbName,
		RawPath: "/" + url.PathEscape(cfg.Name),
	}

	query := url.Values{}
	query.Set("sslmode", cfg.SSLMode)
	if cfg.SSLRootCert != "" {
		query.Set("sslrootcert", cfg.SSLRootCert)
	}
	connectionURL.RawQuery = query.Encode()

	return connectionURL.String()
}
