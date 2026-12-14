package cache

import (
	"context"
	"encoding/json"
	"log"
	"os"
	"strconv"
	"time"

	"github.com/gofinance/ledger/internal/domain"
	"github.com/redis/go-redis/v9"
)

type RedisCache struct {
	client  *redis.Client
	breaker *Breaker
	timeout time.Duration
}

func NewRedisCache(ctx context.Context) *RedisCache {
	addr := env("REDIS_ADDR", "redis:6379")
	db, _ := strconv.Atoi(env("REDIS_DB", "0"))
	pass := os.Getenv("REDIS_PASSWORD")
	timeoutMs, _ := strconv.Atoi(env("REDIS_TIMEOUT_MS", "250"))
	if timeoutMs <= 0 {
		timeoutMs = 250
	}

	client := redis.NewClient(&redis.Options{
		Addr:         addr,
		DB:           db,
		Password:     pass,
		DialTimeout:  time.Duration(timeoutMs) * time.Millisecond,
		ReadTimeout:  time.Duration(timeoutMs) * time.Millisecond,
		WriteTimeout: time.Duration(timeoutMs) * time.Millisecond,
		MaxRetries:   -1,
	})

	pingCtx, cancel := context.WithTimeout(ctx, time.Duration(timeoutMs)*time.Millisecond)
	defer cancel()
	if err := client.Ping(pingCtx).Err(); err != nil {
		log.Printf("WARN: Redis unavailable (%v), working without cache", err)
		_ = client.Close()
		return &RedisCache{client: nil, breaker: NewBreaker(3, 5*time.Second), timeout: time.Duration(timeoutMs) * time.Millisecond}
	}
	log.Printf("Redis connected at %s", addr)
	return &RedisCache{client: client, breaker: NewBreaker(3, 5*time.Second), timeout: time.Duration(timeoutMs) * time.Millisecond}
}

func ReportKey(userID, version int64, from, to string) string {
	return "report:" + strconv.FormatInt(userID, 10) + ":" + strconv.FormatInt(version, 10) + ":" + from + ":" + to
}

// BudgetsKey — ключ кеша списка бюджетов пользователя.
func BudgetsKey(userID int64) string {
	return "budgets:all:" + strconv.FormatInt(userID, 10)
}

func (c *RedisCache) GetReport(ctx context.Context, key string) (*domain.ReportSummary, error) {
	if c.client == nil || !c.breaker.Allow() {
		return nil, nil
	}
	start := time.Now()
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	data, err := c.client.Get(ctx, key).Bytes()
	OpDuration.Observe(time.Since(start).Seconds())
	if err == redis.Nil {
		MissTotal.Inc()
		return nil, nil
	}
	if err != nil {
		ErrorTotal.Inc()
		c.breaker.RecordFailure()
		log.Printf("[cache] get error: %v", err)
		return nil, err
	}
	HitTotal.Inc()
	c.breaker.RecordSuccess()

	var r domain.ReportSummary
	if err := json.Unmarshal(data, &r); err != nil {
		return nil, err
	}
	return &r, nil
}

func (c *RedisCache) SetReport(ctx context.Context, key string, r *domain.ReportSummary) error {
	if c.client == nil || !c.breaker.Allow() {
		return nil
	}
	data, err := json.Marshal(r)
	if err != nil {
		return err
	}
	start := time.Now()
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	err = c.client.Set(ctx, key, data, 30*time.Second).Err()
	OpDuration.Observe(time.Since(start).Seconds())
	if err != nil {
		ErrorTotal.Inc()
		c.breaker.RecordFailure()
		log.Printf("[cache] set error: %v", err)
		return err
	}
	c.breaker.RecordSuccess()
	return nil
}

// GetBudgets читает кеш списка бюджетов. Возвращает (данные, hit, err).
func (c *RedisCache) GetBudgets(ctx context.Context, key string) ([]domain.Budget, bool, error) {
	if c.client == nil || !c.breaker.Allow() {
		return nil, false, nil
	}
	start := time.Now()
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	data, err := c.client.Get(ctx, key).Bytes()
	OpDuration.Observe(time.Since(start).Seconds())
	if err == redis.Nil {
		MissTotal.Inc()
		return nil, false, nil
	}
	if err != nil {
		ErrorTotal.Inc()
		c.breaker.RecordFailure()
		return nil, false, err
	}
	HitTotal.Inc()
	c.breaker.RecordSuccess()
	var bs []domain.Budget
	if err := json.Unmarshal(data, &bs); err != nil {
		return nil, false, err
	}
	return bs, true, nil
}

// SetBudgets пишет список бюджетов в кеш с коротким TTL.
func (c *RedisCache) SetBudgets(ctx context.Context, key string, bs []domain.Budget) error {
	if c.client == nil || !c.breaker.Allow() {
		return nil
	}
	data, err := json.Marshal(bs)
	if err != nil {
		return err
	}
	start := time.Now()
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	err = c.client.Set(ctx, key, data, 15*time.Second).Err()
	OpDuration.Observe(time.Since(start).Seconds())
	if err != nil {
		ErrorTotal.Inc()
		c.breaker.RecordFailure()
		return err
	}
	c.breaker.RecordSuccess()
	return nil
}

// InvalidateBudgets удаляет кеш списка бюджетов (DEL по ключу) после SetBudget.
func (c *RedisCache) InvalidateBudgets(ctx context.Context, key string) {
	if c.client == nil {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	_ = c.client.Del(ctx, key).Err()
}

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}