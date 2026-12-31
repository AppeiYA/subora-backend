package testutil

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"

	"github.com/golang-migrate/migrate/v4"
	_ "github.com/golang-migrate/migrate/v4/database/postgres"
	_ "github.com/golang-migrate/migrate/v4/source/file"
)

// ResolveMigrationsPath finds the migrations directory relative to the
// current working directory or one of its parents.
func ResolveMigrationsPath(migrationsPath string) (string, error) {
	if migrationsPath == "" {
		return "", fmt.Errorf("migrations path is empty")
	}

	candidates := []string{migrationsPath}
	if !filepath.IsAbs(migrationsPath) {
		workingDirectory, err := os.Getwd()
		if err != nil {
			return "", fmt.Errorf("get working directory: %w", err)
		}

		for directory := workingDirectory; ; directory = filepath.Dir(directory) {
			candidates = append(candidates, filepath.Join(directory, migrationsPath))

			parent := filepath.Dir(directory)
			if parent == directory {
				break
			}
		}
	}

	for _, candidate := range candidates {
		absolutePath, err := filepath.Abs(candidate)
		if err != nil {
			continue
		}
		if info, err := os.Stat(absolutePath); err == nil && info.IsDir() {
			return absolutePath, nil
		}
	}

	return "", fmt.Errorf("migrations directory not found: %s", migrationsPath)
}

func newMigrator(dsn, migrationsPath string) (*migrate.Migrate, error) {
	absPath, err := filepath.Abs(migrationsPath)
	if err != nil {
		return nil, fmt.Errorf("resolve migrations path: %w", err)
	}

	sourceURL := (&url.URL{
		Scheme: "file",
		Path:   absPath,
	}).String()

	m, err := migrate.New(sourceURL, dsn)
	if err != nil {
		return nil, fmt.Errorf("initialize migrations: %w", err)
	}
	return m, nil
}

func closeMigrator(m *migrate.Migrate, err error) error {
	sourceErr, databaseErr := m.Close()
	if sourceErr != nil {
		sourceErr = fmt.Errorf("close migration source: %w", sourceErr)
	}
	if databaseErr != nil {
		databaseErr = fmt.Errorf("close migration database: %w", databaseErr)
	}
	return errors.Join(err, sourceErr, databaseErr)
}

// RunMigrations applies every pending migration from migrationsPath.
func RunMigrations(dsn, migrationsPath string) (err error) {
	m, err := newMigrator(dsn, migrationsPath)
	if err != nil {
		return err
	}
	defer func() {
		err = closeMigrator(m, err)
	}()

	if err := m.Up(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		return fmt.Errorf("apply migrations: %w", err)
	}
	return nil
}

// RollbackAllMigrations rolls every applied migration back down.
func RollbackAllMigrations(dsn, migrationsPath string) (err error) {
	m, err := newMigrator(dsn, migrationsPath)
	if err != nil {
		return err
	}
	defer func() {
		err = closeMigrator(m, err)
	}()

	if err := m.Down(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		return fmt.Errorf("roll back migrations: %w", err)
	}
	return nil
}

// MigrationVersion returns the current migration version and dirty flag.
// A fresh database with no applied migrations returns version 0.
func MigrationVersion(dsn, migrationsPath string) (version uint, dirty bool, err error) {
	m, err := newMigrator(dsn, migrationsPath)
	if err != nil {
		return 0, false, err
	}
	defer func() {
		err = closeMigrator(m, err)
	}()

	version, dirty, versionErr := m.Version()
	if errors.Is(versionErr, migrate.ErrNilVersion) {
		return 0, false, nil
	}
	if versionErr != nil {
		return 0, false, fmt.Errorf("read migration version: %w", versionErr)
	}
	return version, dirty, nil
}
