package app

import (
	"context"
	"log"
	"os"

	"github.com/gofinance/ledger/internal/cache"
	"github.com/gofinance/ledger/internal/repository/pg"
	"github.com/gofinance/ledger/internal/service"
	"github.com/jackc/pgx/v5/pgxpool"
)

type App struct {
	Service service.LedgerService
	Cache   *cache.RedisCache
	Pool    *pgxpool.Pool
}

func New(ctx context.Context) (*App, func(), error) {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		dsn = "postgres://postgres:postgres@127.0.0.1:5432/gofinance?sslmode=disable"
	}

	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, nil, err
	}
	// пул соединений задаётся через Config (в pgxpool v5 нет SetMaxOpenConns)
	cfg.MaxConns = 10
	cfg.MinConns = 5

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, nil, err
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, nil, err
	}
	log.Println("PostgreSQL connected")

	c := cache.NewRedisCache(ctx)

	svc := service.New(
		pg.NewBudgetRepo(pool),
		pg.NewTransactionRepo(pool),
		pg.NewReportRepo(pool),
		&userRepo{pool: pool},
		c,
	)

	cleanup := func() { pool.Close() }
	return &App{Service: svc, Cache: c, Pool: pool}, cleanup, nil
}

type userRepo struct{ pool *pgxpool.Pool }

func (u *userRepo) GetVersion(ctx context.Context, userID int64) (int64, error) {
	var v int64
	err := u.pool.QueryRow(ctx, `SELECT version FROM users WHERE id=$1`, userID).Scan(&v)
	return v, err
}