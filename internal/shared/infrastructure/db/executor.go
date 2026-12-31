package db

import (
	"context"
	"database/sql"

	"github.com/jmoiron/sqlx"
)

// Executor is the query surface shared by *sqlx.DB and *sqlx.Tx. Adapters
// receive it through db.Repository so the same code runs inside and outside a
// transaction. Adapters must not import database/sql or sqlx themselves.
type Executor interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)

	GetContext(ctx context.Context, dest any, query string, args ...any) error

	SelectContext(ctx context.Context, dest any, query string, args ...any) error

	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)

	QueryxContext(ctx context.Context, query string, args ...any) (*sqlx.Rows, error)

	QueryRowxContext(ctx context.Context, query string, args ...any) *sqlx.Row

	NamedExecContext(ctx context.Context, query string, arg any) (sql.Result, error)

	PrepareNamedContext(ctx context.Context, query string) (*sqlx.NamedStmt, error)
}

var (
	_ Executor = (*sqlx.DB)(nil)
	_ Executor = (*sqlx.Tx)(nil)
)
