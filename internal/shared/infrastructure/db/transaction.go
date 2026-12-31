package db

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
)

type TransactionManager struct {
	db *DB
}

func NewTransactionManager(database *DB) *TransactionManager {
	return &TransactionManager{
		db: database,
	}
}

// WithinTransaction runs fn with a transaction stored in ctx. The transaction
// is committed when fn returns nil and rolled back otherwise. Never keep a
// transaction open during an external API call.
func (m *TransactionManager) WithinTransaction(
	ctx context.Context,
	fn func(context.Context) error,
) error {
	tx, err := m.db.conn.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}

	defer func() {
		if err := tx.Rollback(); err != nil && !errors.Is(err, sql.ErrTxDone) {
			slog.ErrorContext(ctx, "failed to roll back transaction", slog.String("error.message", err.Error()))
		}
	}()

	ctx = WithExecutor(ctx, tx)

	if err := fn(ctx); err != nil {
		return err
	}

	return tx.Commit()
}
