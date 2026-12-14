package repository

import (
	"context"
	"github.com/gofinance/ledger/internal/domain"
)

type BudgetRepository interface {
	Upsert(ctx context.Context, b *domain.Budget) error
	ListByUser(ctx context.Context, userID int64) ([]domain.Budget, error)
	GetByCategory(ctx context.Context, userID int64, category string) (*domain.Budget, error)
}

type TransactionRepository interface {
	Insert(ctx context.Context, t *domain.Transaction) error
	ListByUser(ctx context.Context, userID int64) ([]domain.Transaction, error)
	SumByCategory(ctx context.Context, userID int64, category string, from, to string) (float64, error)
}

type ReportRepository interface {
	SummaryByCategory(ctx context.Context, userID int64, from, to string, categories []string) (map[string]float64, error)
	Categories(ctx context.Context, userID int64) ([]string, error)
}

type UserRepository interface {
	GetVersion(ctx context.Context, userID int64) (int64, error)
}