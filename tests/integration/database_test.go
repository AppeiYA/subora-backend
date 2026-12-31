package integration_test

import (
	"context"
	"errors"
	"testing"
	"time"

	identitypostgres "github.com/AppeiYA/subora-backend/internal/identity/adapters/out/postgres"
	identitydomain "github.com/AppeiYA/subora-backend/internal/identity/domain"
	shareddomain "github.com/AppeiYA/subora-backend/internal/shared/domain"
	"github.com/AppeiYA/subora-backend/internal/shared/infrastructure/db"
)

func TestWithinTransactionRollsBackOnError(t *testing.T) {
	resetState(t)

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	database := env.suite.Database.DB
	repo := db.NewRepository(database)
	userRepo := identitypostgres.NewUserRepository(repo)
	txManager := db.NewTransactionManager(database)

	email, err := shareddomain.NewEmail("rollback@example.com")
	if err != nil {
		t.Fatalf("NewEmail: %v", err)
	}
	hash, err := identitydomain.NewPasswordHash("$2a$10$hash")
	if err != nil {
		t.Fatalf("NewPasswordHash: %v", err)
	}
	user, err := identitydomain.NewUser("usr-rollback", "Rollback User", email, hash)
	if err != nil {
		t.Fatalf("NewUser: %v", err)
	}

	rollbackErr := errors.New("force rollback")
	err = txManager.WithinTransaction(ctx, func(txCtx context.Context) error {
		if err := userRepo.SaveUser(txCtx, user); err != nil {
			return err
		}
		return rollbackErr
	})
	if !errors.Is(err, rollbackErr) {
		t.Fatalf("WithinTransaction error = %v, want %v", err, rollbackErr)
	}

	// The insert inside the transaction must not be visible after rollback.
	if _, err := userRepo.GetUserByEmail(ctx, email); !errors.Is(err, identitypostgres.ErrUserNotFound) {
		t.Fatalf("GetUserByEmail after rollback error = %v, want ErrUserNotFound", err)
	}
	if got := countRows(t, `SELECT COUNT(*) FROM users WHERE id = $1`, "usr-rollback"); got != 0 {
		t.Fatalf("rolled back user rows = %d, want 0", got)
	}

	// A successful transaction commits.
	err = txManager.WithinTransaction(ctx, func(txCtx context.Context) error {
		return userRepo.SaveUser(txCtx, user)
	})
	if err != nil {
		t.Fatalf("committing WithinTransaction: %v", err)
	}
	if _, err := userRepo.GetUserByEmail(ctx, email); err != nil {
		t.Fatalf("GetUserByEmail after commit: %v", err)
	}
}

func TestDatabaseErrorRules(t *testing.T) {
	resetState(t)

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	exec := env.suite.Database.DB.Executor(ctx)

	if _, err := exec.ExecContext(
		ctx,
		`INSERT INTO users (id, name, email, password_hash, status) VALUES ($1, $2, $3, $4, 'active')`,
		"usr-db-1", "User One", "db-rules@example.com", "$2a$10$hash",
	); err != nil {
		t.Fatalf("insert first user: %v", err)
	}

	// A duplicate unique key must be detected by db.IsUniqueViolation.
	_, err := exec.ExecContext(
		ctx,
		`INSERT INTO users (id, name, email, password_hash, status) VALUES ($1, $2, $3, $4, 'active')`,
		"usr-db-2", "User Two", "db-rules@example.com", "$2a$10$hash",
	)
	if err == nil {
		t.Fatal("expected unique violation for duplicate email, got nil")
	}
	if !db.IsUniqueViolation(err) {
		t.Fatalf("db.IsUniqueViolation(%v) = false, want true", err)
	}

	// A query that matches no row must be detected by db.IsNotFound.
	var id string
	err = exec.GetContext(ctx, &id, `SELECT id FROM users WHERE id = $1`, "usr-does-not-exist")
	if err == nil {
		t.Fatal("expected not found error for missing user, got nil")
	}
	if !db.IsNotFound(err) {
		t.Fatalf("db.IsNotFound(%v) = false, want true", err)
	}
	if db.IsUniqueViolation(err) {
		t.Fatal("db.IsUniqueViolation(missing row error) = true, want false")
	}
}
