package cache

import "github.com/prometheus/client_golang/prometheus"

var (
	HitTotal = prometheus.NewCounter(prometheus.CounterOpts{
		Name: "cache_hit_total", Help: "cache hits",
	})
	MissTotal = prometheus.NewCounter(prometheus.CounterOpts{
		Name: "cache_miss_total", Help: "cache misses",
	})
	ErrorTotal = prometheus.NewCounter(prometheus.CounterOpts{
		Name: "cache_error_total", Help: "cache errors",
	})
	OpDuration = prometheus.NewHistogram(prometheus.HistogramOpts{
		Name:    "cache_operation_duration_seconds",
		Help:    "redis op duration",
		Buckets: prometheus.DefBuckets,
	})
)

func init() {
	prometheus.MustRegister(HitTotal, MissTotal, ErrorTotal, OpDuration)
}