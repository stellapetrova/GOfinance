package repository

import (
	"context"

	"github.com/gofinance/ledger/internal/domain"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// Tx — абстракция транзакции БД. Реализуется pgxpool.Tx.
type Tx interface {
	Exec(ctx context.Context, sql string, arguments ...interface{}) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...interface{}) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...interface{}) pgx.Row
}

type BudgetRepository interface {
	Upsert(ctx context.Context, b *domain.Budget) error
	UpsertInTx(ctx context.Context, tx Tx, b *domain.Budget) error
	ListByUser(ctx context.Context, userID int64) ([]domain.Budget, error)
	GetForUpdate(ctx context.Context, tx Tx, userID int64, category string) (*domain.Budget, error)
}

type TransactionRepository interface {
	Insert(ctx context.Context, tx Tx, t *domain.Transaction) error
	ListByUser(ctx context.Context, userID int64) ([]domain.Transaction, error)
	SumByCategory(ctx context.Context, userID int64, category string, from, to string) (float64, error)
}

type ReportRepository interface {
	SummaryByCategory(ctx context.Context, userID int64, from, to string, categories []string) (map[string]float64, error)
	Categories(ctx context.Context, userID int64) ([]string, error)
}

type UserRepository interface {
	GetVersion(ctx context.Context, userID int64) (int64, error)
	IncrementVersion(ctx context.Context, tx Tx, userID int64) error
}