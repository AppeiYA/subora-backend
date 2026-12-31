package db

import (
	"context"
	"time"

	"github.com/jmoiron/sqlx"
	_ "github.com/lib/pq"

	"github.com/AppeiYA/subora-backend/internal/shared/infrastructure/config"
)

func Connect(cfg config.DBConfig) (*DB, error) {
	ctx, cancel := context.WithTimeout(
		context.Background(),
		10*time.Second,
	)
	defer cancel()

	connx, err := sqlx.Open("postgres", cfg.ConnectionDSN())
	if err != nil {
		return nil, err
	}

	connx.SetMaxOpenConns(cfg.MaxOpenConnections)
	connx.SetMaxIdleConns(cfg.MaxIdleConnections)
	connx.SetConnMaxLifetime(
		time.Duration(cfg.MaxLifetimeMinutes) * time.Minute,
	)

	database := New(connx)
	if err := database.Ping(ctx); err != nil {
		_ = connx.Close()
		return nil, err
	}

	return database, nil
}
