package bootstrap

import (
	"context"

	"github.com/Dmitrygosu/wallet-core/internal/config"
	"github.com/jackc/pgx/v5/pgxpool"
)

func InitDB(ctx context.Context, cfg *config.Config) (*pgxpool.Pool, error) {
	dbPool, err := pgxpool.New(ctx, cfg.Postgres.URL)
	if err != nil {
		return nil, err
	}

	if err := dbPool.Ping(ctx); err != nil {
		return nil, err
	}

	return dbPool, nil
}
