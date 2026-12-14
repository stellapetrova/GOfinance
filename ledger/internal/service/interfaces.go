package service

import (
	"context"
	"github.com/gofinance/ledger/internal/domain"
)

type LedgerService interface {
	AddTransaction(ctx context.Context, t *domain.Transaction) (*domain.Transaction, error)
	ListTransactions(ctx context.Context, userID int64) ([]domain.Transaction, error)
	SetBudget(ctx context.Context, b *domain.Budget) (*domain.Budget, error)
	ListBudgets(ctx context.Context, userID int64) ([]domain.Budget, error)
	GetReportSummary(ctx context.Context, userID int64, from, to string) (*domain.ReportSummary, error)
	BulkImport(ctx context.Context, userID int64, txs []*domain.Transaction, workers int32) (int, int, []BulkError)
}

type BulkError struct {
	Index int
	Err   error
}