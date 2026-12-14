package service

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gofinance/ledger/internal/domain"
	"github.com/gofinance/ledger/internal/repository/pg"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"
)

func startPostgresForTest(t *testing.T) *pgxpool.Pool {
	t.Helper()
	ctx := context.Background()
	ctr, err := postgres.RunContainer(ctx,
		testcontainers.WithImage("postgres:16-alpine"),
		postgres.WithDatabase("gofinance"),
		postgres.WithUsername("postgres"),
		postgres.WithPassword("postgres"),
		testcontainers.WithWaitStrategy(
			wait.ForLog("database system is ready to accept connections").WithOccurrence(2),
		),
	)
	require.NoError(t, err)
	t.Cleanup(func() { ctr.Terminate(ctx) })

	dsn, err := ctr.ConnectionString(ctx, "sslmode=disable")
	require.NoError(t, err)

	pool, err := pgxpool.New(ctx, dsn)
	require.NoError(t, err)
	t.Cleanup(func() { pool.Close() })

	_, err = pool.Exec(ctx, `
		CREATE TABLE users (id BIGSERIAL PRIMARY KEY, login TEXT UNIQUE NOT NULL, password_hash TEXT NOT NULL, version BIGINT NOT NULL DEFAULT 1);
		CREATE TABLE budgets (id BIGSERIAL PRIMARY KEY, user_id BIGINT NOT NULL REFERENCES users(id), category TEXT NOT NULL, limit_amount NUMERIC(14,2) NOT NULL CHECK (limit_amount > 0), UNIQUE(user_id, category));
		CREATE TABLE expenses (id BIGSERIAL PRIMARY KEY, user_id BIGINT NOT NULL REFERENCES users(id), amount NUMERIC(14,2) NOT NULL CHECK (amount <> 0), category TEXT NOT NULL, description TEXT, date DATE NOT NULL, created_at TIMESTAMPTZ DEFAULT now());
		INSERT INTO users(login, password_hash, version) VALUES('test','x',1);
	`)
	require.NoError(t, err)
	return pool
}

// TestParallelTransactions: лимит 1000, 10 воркеров по 200 = 2000.
// Должно пройти ровно 5 (1000/200), остальные 5 — отклонены.
func TestParallelTransactions(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	pool := startPostgresForTest(t)

	svc := New(
		pg.NewBudgetRepo(pool),
		pg.NewTransactionRepo(pool),
		pg.NewReportRepo(pool),
		pg.NewUserRepo(pool),
		nil, // без кеша
		pool,
	)
	ctx := context.Background()

	_, err := svc.SetBudget(ctx, &domain.Budget{UserID: 1, Category: "food", Limit: 1000})
	require.NoError(t, err)

	const workers = 10
	const amount = 200.0
	var wg sync.WaitGroup
	var accepted, rejected int64

	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			tx := &domain.Transaction{
				UserID: 1, Amount: amount, Category: "food",
				Description: "t", Date: time.Now(),
			}
			_, err := svc.AddTransaction(ctx, tx)
			if err != nil {
				atomic.AddInt64(&rejected, 1)
			} else {
				atomic.AddInt64(&accepted, 1)
			}
		}()
	}
	wg.Wait()

	assert.Equal(t, int64(5), accepted, "должно пройти ровно 5 транзакций по 200")
	assert.Equal(t, int64(5), rejected, "остальные 5 должны быть отклонены")

	var total float64
	err = pool.QueryRow(ctx, `SELECT COALESCE(SUM(amount),0) FROM expenses WHERE user_id=1 AND category='food'`).Scan(&total)
	require.NoError(t, err)
	assert.Equal(t, 1000.0, total, "сумма в БД должна равняться лимиту")
}