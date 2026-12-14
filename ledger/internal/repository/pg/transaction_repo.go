package pg

import (
	"context"
	"time"

	"github.com/gofinance/ledger/internal/domain"
	"github.com/gofinance/ledger/internal/repository"
	"github.com/jackc/pgx/v5/pgxpool"
)

type TransactionRepo struct {
	pool *pgxpool.Pool
}

func NewTransactionRepo(pool *pgxpool.Pool) *TransactionRepo {
	return &TransactionRepo{pool: pool}
}

// Insert вставляет транзакцию в рамках переданной транзакции БД.
func (r *TransactionRepo) Insert(ctx context.Context, tx repository.Tx, t *domain.Transaction) error {
	return tx.QueryRow(ctx,
		`INSERT INTO expenses(user_id, amount, category, description, date)
		 VALUES($1,$2,$3,$4,$5) RETURNING id`,
		t.UserID, t.Amount, t.Category, t.Description, t.Date).Scan(&t.ID)
}

func (r *TransactionRepo) ListByUser(ctx context.Context, userID int64) ([]domain.Transaction, error) {
	rows, err := r.pool.Query(ctx,
		`SELECT id, amount, category, description, date FROM expenses WHERE user_id=$1 ORDER BY date DESC, id DESC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.Transaction
	for rows.Next() {
		var t domain.Transaction
		var d time.Time
		if err := rows.Scan(&t.ID, &t.Amount, &t.Category, &t.Description, &d); err != nil {
			return nil, err
		}
		t.Date = d
		t.UserID = userID
		out = append(out, t)
	}
	return out, rows.Err()
}

func (r *TransactionRepo) SumByCategory(ctx context.Context, userID int64, category string, from, to string) (float64, error) {
	var sum float64
	err := r.pool.QueryRow(ctx,
		`SELECT COALESCE(SUM(amount),0) FROM expenses WHERE user_id=$1 AND category=$2 AND date BETWEEN $3::date AND $4::date`,
		userID, category, from, to).Scan(&sum)
	return sum, err
}