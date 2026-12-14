package pg

import (
	"context"

	"github.com/gofinance/ledger/internal/repository"
	"github.com/jackc/pgx/v5/pgxpool"
)

type UserRepo struct {
	pool *pgxpool.Pool
}

func NewUserRepo(pool *pgxpool.Pool) *UserRepo {
	return &UserRepo{pool: pool}
}

func (u *UserRepo) GetVersion(ctx context.Context, userID int64) (int64, error) {
	var v int64
	err := u.pool.QueryRow(ctx, `SELECT version FROM users WHERE id=$1`, userID).Scan(&v)
	return v, err
}

// IncrementVersion атомарно увеличивает версию пользователя в транзакции.
func (u *UserRepo) IncrementVersion(ctx context.Context, tx repository.Tx, userID int64) error {
	_, err := tx.Exec(ctx, `UPDATE users SET version = version + 1 WHERE id = $1`, userID)
	return err
}