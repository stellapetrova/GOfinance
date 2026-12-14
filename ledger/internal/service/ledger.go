package service

import (
	"context"
	"errors"
	"log"
	"sync"
	"sync/atomic"

	"github.com/gofinance/ledger/internal/cache"
	"github.com/gofinance/ledger/internal/domain"
	"github.com/gofinance/ledger/internal/repository"
	"github.com/jackc/pgx/v5"
)

// pgxConn — интерфейс для начала транзакции. Реализуется *pgxpool.Pool.
type pgxConn interface {
	Begin(ctx context.Context) (pgx.Tx, error)
}

type Ledger struct {
	budgets repository.BudgetRepository
	txs     repository.TransactionRepository
	reports repository.ReportRepository
	users   repository.UserRepository
	cache   *cache.RedisCache
	pool    pgxConn
}

func New(
	b repository.BudgetRepository,
	t repository.TransactionRepository,
	r repository.ReportRepository,
	u repository.UserRepository,
	c *cache.RedisCache,
	pool pgxConn,
) *Ledger {
	return &Ledger{budgets: b, txs: t, reports: r, users: u, cache: c, pool: pool}
}

// AddTransaction атомарно: блокирует бюджет → проверяет лимит → вставляет → инкрементит версию.
// В кластере SELECT FOR UPDATE гарантирует сериализацию параллельных воркеров одной категории.
func (s *Ledger) AddTransaction(ctx context.Context, t *domain.Transaction) (*domain.Transaction, error) {
	if err := t.Validate(); err != nil {
		return nil, err
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	budget, err := s.budgets.GetForUpdate(ctx, tx, t.UserID, t.Category)
	if err != nil && !errors.Is(err, domain.ErrNotFound) {
		return nil, err
	}

	if budget != nil {
		spent, err := s.txs.SumByCategory(ctx, t.UserID, t.Category,
			t.Date.Format("2006-01-02"), t.Date.Format("2006-01-02"))
		if err != nil {
			return nil, err
		}
		if spent+t.Amount > budget.Limit {
			return nil, domain.ErrBudgetExceeded
		}
	}

	if err := s.txs.Insert(ctx, tx, t); err != nil {
		return nil, err
	}
	if err := s.users.IncrementVersion(ctx, tx, t.UserID); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return t, nil
}

func (s *Ledger) ListTransactions(ctx context.Context, userID int64) ([]domain.Transaction, error) {
	return s.txs.ListByUser(ctx, userID)
}

// SetBudget в транзакции с инкрементом версии + инвалидация кеша бюджетов.
func (s *Ledger) SetBudget(ctx context.Context, b *domain.Budget) (*domain.Budget, error) {
	if err := b.Validate(); err != nil {
		return nil, err
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	if err := s.budgets.UpsertInTx(ctx, tx, b); err != nil {
		return nil, err
	}
	if err := s.users.IncrementVersion(ctx, tx, b.UserID); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}

	if s.cache != nil {
		s.cache.InvalidateBudgets(ctx, cache.BudgetsKey(b.UserID))
	}
	return b, nil
}

func (s *Ledger) ListBudgets(ctx context.Context, userID int64) ([]domain.Budget, error) {
	if s.cache == nil {
		return s.budgets.ListByUser(ctx, userID)
	}
	key := cache.BudgetsKey(userID)
	if bs, hit, err := s.cache.GetBudgets(ctx, key); err == nil && hit {
		log.Printf("[cache] HIT budgets key=%s", key)
		return bs, nil
	}
	log.Printf("[cache] MISS budgets key=%s", key)
	bs, err := s.budgets.ListByUser(ctx, userID)
	if err != nil {
		return nil, err
	}
	_ = s.cache.SetBudgets(ctx, key, bs)
	return bs, nil
}

// GetReportSummary: при ошибке любой категории не кэшируем и возвращаем ошибку.
// При отмене контекста возвращаем ctx.Err().
func (s *Ledger) GetReportSummary(ctx context.Context, userID int64, from, to string) (*domain.ReportSummary, error) {
	ver, err := s.users.GetVersion(ctx, userID)
	if err != nil {
		log.Printf("[report] GetVersion error: %v, using 0", err)
		ver = 0
	}
	key := cache.ReportKey(userID, ver, from, to)

	if s.cache != nil {
		if hit, err := s.cache.GetReport(ctx, key); err == nil && hit != nil {
			log.Printf("[cache] HIT key=%s", key)
			return hit, nil
		}
	}
	log.Printf("[cache] MISS key=%s", key)

	cats, err := s.reports.Categories(ctx, userID)
	if err != nil {
		return nil, err
	}

	type result struct {
		cat string
		sum float64
		err error
	}
	results := make([]result, len(cats))

	var wg sync.WaitGroup
	sem := make(chan struct{}, 8)
	for i, cat := range cats {
		wg.Add(1)
		go func(idx int, c string) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()

			select {
			case <-ctx.Done():
				results[idx] = result{cat: c, err: ctx.Err()}
				return
			default:
			}

			sum, err := s.txs.SumByCategory(ctx, userID, c, from, to)
			results[idx] = result{cat: c, sum: sum, err: err}
		}(i, cat)
	}
	wg.Wait()

	totals := make(map[string]float64, len(cats))
	for _, r := range results {
		if r.err != nil {
			log.Printf("[report] category %q failed: %v, skipping cache", r.cat, r.err)
			return nil, r.err
		}
		totals[r.cat] = r.sum
	}

	summary := &domain.ReportSummary{Totals: totals}
	if s.cache != nil {
		if err := s.cache.SetReport(ctx, key, summary); err != nil {
			log.Printf("[cache] set error (non-fatal): %v", err)
		}
	}
	return summary, nil
}

// BulkImport: воркеры вызывают AddTransaction, который сам берёт FOR UPDATE —
// параллельные траты одной категории сериализуются на уровне БД.
func (s *Ledger) BulkImport(ctx context.Context, userID int64, txs []*domain.Transaction, workers int32) (int, int, []BulkError) {
	jobs := make(chan struct {
		idx int
		tx  *domain.Transaction
	}, len(txs))
	results := make(chan BulkError, len(txs))
	var accepted, rejected int64

	var wg sync.WaitGroup
	for i := 0; i < int(workers); i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for job := range jobs {
				select {
				case <-ctx.Done():
					results <- BulkError{Index: job.idx, Err: ctx.Err()}
					continue
				default:
				}
				if _, err := s.AddTransaction(ctx, job.tx); err != nil {
					atomic.AddInt64(&rejected, 1)
					results <- BulkError{Index: job.idx, Err: err}
				} else {
					atomic.AddInt64(&accepted, 1)
				}
			}
		}()
	}
	for i, tx := range txs {
		jobs <- struct {
			idx int
			tx  *domain.Transaction
		}{i, tx}
	}
	close(jobs)
	wg.Wait()
	close(results)

	var errs []BulkError
	for e := range results {
		errs = append(errs, e)
	}
	if s.cache != nil {
		s.cache.InvalidateBudgets(ctx, cache.BudgetsKey(userID))
	}
	log.Printf("bulk import: accepted=%d rejected=%d", accepted, rejected)
	return int(accepted), int(rejected), errs
}