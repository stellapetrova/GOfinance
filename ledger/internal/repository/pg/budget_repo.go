package pg

import (
	"context"
	"errors"

	"github.com/gofinance/ledger/internal/domain"
	"github.com/gofinance/ledger/internal/repository"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type BudgetRepo struct {
	pool *pgxpool.Pool
}

func NewBudgetRepo(pool *pgxpool.Pool) *BudgetRepo {
	return &BudgetRepo{pool: pool}
}

func (r *BudgetRepo) Upsert(ctx context.Context, b *domain.Budget) error {
	_, err := r.pool.Exec(ctx,
		`INSERT INTO budgets(user_id, category, limit_amount) VALUES($1,$2,$3)
		 ON CONFLICT(user_id, category) DO UPDATE SET limit_amount = EXCLUDED.limit_amount`,
		b.UserID, b.Category, b.Limit)
	return err
}

func (r *BudgetRepo) UpsertInTx(ctx context.Context, tx repository.Tx, b *domain.Budget) error {
	_, err := tx.Exec(ctx,
		`INSERT INTO budgets(user_id, category, limit_amount) VALUES($1,$2,$3)
		 ON CONFLICT(user_id, category) DO UPDATE SET limit_amount = EXCLUDED.limit_amount`,
		b.UserID, b.Category, b.Limit)
	return err
}

func (r *BudgetRepo) ListByUser(ctx context.Context, userID int64) ([]domain.Budget, error) {
	rows, err := r.pool.Query(ctx, `SELECT category, limit_amount FROM budgets WHERE user_id=$1 ORDER BY category`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.Budget
	for rows.Next() {
		var b domain.Budget
		if err := rows.Scan(&b.Category, &b.Limit); err != nil {
			return nil, err
		}
		b.UserID = userID
		out = append(out, b)
	}
	return out, rows.Err()
}

// GetForUpdate блокирует строку бюджета в транзакции (SELECT ... FOR UPDATE).
// Если бюджета нет — возвращает domain.ErrNotFound.
func (r *BudgetRepo) GetForUpdate(ctx context.Context, tx repository.Tx, userID int64, category string) (*domain.Budget, error) {
	var b domain.Budget
	err := tx.QueryRow(ctx,
		`SELECT category, limit_amount FROM budgets WHERE user_id=$1 AND category=$2 FOR UPDATE`,
		userID, category).Scan(&b.Category, &b.Limit)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	b.UserID = userID
	return &b, nil
}