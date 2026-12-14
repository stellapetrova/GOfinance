package service

import (
	"context"
	"log"
	"sync"
	"sync/atomic"

	"github.com/gofinance/ledger/internal/cache"
	"github.com/gofinance/ledger/internal/domain"
	"github.com/gofinance/ledger/internal/repository"
)

type Ledger struct {
	budgets repository.BudgetRepository
	txs     repository.TransactionRepository
	reports repository.ReportRepository
	users   repository.UserRepository
	cache   *cache.RedisCache
}

func New(
	b repository.BudgetRepository,
	t repository.TransactionRepository,
	r repository.ReportRepository,
	u repository.UserRepository,
	c *cache.RedisCache,
) *Ledger {
	return &Ledger{budgets: b, txs: t, reports: r, users: u, cache: c}
}

func (s *Ledger) AddTransaction(ctx context.Context, t *domain.Transaction) (*domain.Transaction, error) {
	if err := t.Validate(); err != nil {
		return nil, err
	}
	budget, err := s.budgets.GetByCategory(ctx, t.UserID, t.Category)
	if err == nil {
		spent, _ := s.txs.SumByCategory(ctx, t.UserID, t.Category,
			t.Date.Format("2006-01-02"), t.Date.Format("2006-01-02"))
		if spent+t.Amount > budget.Limit {
			return nil, domain.ErrBudgetExceeded
		}
	}
	if err := s.txs.Insert(ctx, t); err != nil {
		return nil, err
	}
	return t, nil
}

func (s *Ledger) ListTransactions(ctx context.Context, userID int64) ([]domain.Transaction, error) {
	return s.txs.ListByUser(ctx, userID)
}

func (s *Ledger) SetBudget(ctx context.Context, b *domain.Budget) (*domain.Budget, error) {
	if err := b.Validate(); err != nil {
		return nil, err
	}
	if err := s.budgets.Upsert(ctx, b); err != nil {
		return nil, err
	}
	// инвалидация кеша списка бюджетов (DEL budgets:all:<userID>)
	s.cache.InvalidateBudgets(ctx, cache.BudgetsKey(b.UserID))
	return b, nil
}

func (s *Ledger) ListBudgets(ctx context.Context, userID int64) ([]domain.Budget, error) {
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

func (s *Ledger) GetReportSummary(ctx context.Context, userID int64, from, to string) (*domain.ReportSummary, error) {
	ver, _ := s.users.GetVersion(ctx, userID)
	key := cache.ReportKey(userID, ver, from, to)

	if hit, err := s.cache.GetReport(ctx, key); err == nil && hit != nil {
		log.Printf("[cache] HIT key=%s", key)
		return hit, nil
	}
	log.Printf("[cache] MISS key=%s", key)

	cats, err := s.reports.Categories(ctx, userID)
	if err != nil {
		return nil, err
	}

	var wg sync.WaitGroup
	results := make([]map[string]float64, len(cats))
	sem := make(chan struct{}, 8)
	for i, cat := range cats {
		wg.Add(1)
		go func(idx int, c string) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			select {
			case <-ctx.Done():
				return
			default:
			}
			sum, err := s.txs.SumByCategory(ctx, userID, c, from, to)
			if err != nil {
				return
			}
			results[idx] = map[string]float64{c: sum}
		}(i, cat)
	}
	wg.Wait()

	totals := make(map[string]float64)
	for _, m := range results {
		for k, v := range m {
			totals[k] += v
		}
	}
	_ = s.cache.SetReport(ctx, key, &domain.ReportSummary{Totals: totals})
	return &domain.ReportSummary{Totals: totals}, nil
}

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
	// инвалидация кеша бюджетов один раз в конце bulk
	s.cache.InvalidateBudgets(ctx, cache.BudgetsKey(userID))
	log.Printf("bulk import: accepted=%d rejected=%d", accepted, rejected)
	return int(accepted), int(rejected), errs
}