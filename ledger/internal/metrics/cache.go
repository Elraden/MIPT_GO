package metrics

import (
	"time"

	"github.com/prometheus/client_golang/prometheus"
)

var cacheReqs = prometheus.NewCounterVec(
	prometheus.CounterOpts{
		Namespace: "cashcraft",
		Subsystem: "cache",
		Name:      "requests_total",
		Help:      "total number of cache read requests by cache and result",
	},
	[]string{"cache", "result"},
)

var cacheDuration = prometheus.NewHistogramVec(
	prometheus.HistogramOpts{
		Namespace: "cashcraft",
		Subsystem: "cache",
		Name:      "operation_duration_seconds",
		Help:      "duration of cache operations in seconds",
		Buckets: []float64{
			0.001,
			0.005,
			0.01,
			0.025,
			0.05,
			0.1,
			0.25,
		},
	},
	[]string{"cache", "operation"},
)

func Register(reg prometheus.Registerer) {
	reg.MustRegister(cacheReqs, cacheDuration)
}

func RecordCacheRead(cache string, found bool, err error) {
	result := "miss"

	if err != nil {
		result = "error"
	} else if found {
		result = "hit"
	}

	cacheReqs.WithLabelValues(cache, result).Inc()
}

func ObserveCacheDuration(cache, operation string, duration time.Duration) {
	cacheDuration.WithLabelValues(cache, operation).Observe(duration.Seconds())
}
