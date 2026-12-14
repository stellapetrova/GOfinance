package cache

import (
	"context"
	"testing"

	"github.com/gofinance/ledger/internal/domain"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRedisCacheHitMiss(t *testing.T) {
	t.Setenv("REDIS_ADDR", "127.0.0.1:6379")
	t.Setenv("REDIS_DB", "0")
	t.Setenv("REDIS_PASSWORD", "")
	t.Setenv("REDIS_TIMEOUT_MS", "500")

	ctx := context.Background()
	c := NewRedisCache(ctx)
	key := "test:1:report:2026-01-01:2026-12-31"

	hit, _ := c.GetReport(ctx, key)
	assert.Nil(t, hit, "ожидали miss")

	r := &domain.ReportSummary{Totals: map[string]float64{"food": 100}}
	err := c.SetReport(ctx, key, r)
	assert.NoError(t, err)

	hit, err = c.GetReport(ctx, key)
	assert.NoError(t, err)
	require.NotNil(t, hit, "ожидали hit")
	assert.Equal(t, 100.0, hit.Totals["food"])
}