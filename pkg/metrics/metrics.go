// Package metrics provides Prometheus metrics for Permission Mongo.
package metrics

import (
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

const (
	namespace = "permission_mongo"
)

// HTTP metrics
var (
	// HTTPRequestsTotal counts total HTTP requests by method, path, and status.
	HTTPRequestsTotal = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Namespace: namespace,
			Subsystem: "http",
			Name:      "requests_total",
			Help:      "Total number of HTTP requests by method, path, and status code",
		},
		[]string{"method", "path", "status"},
	)

	// HTTPRequestDuration measures HTTP request latency.
	HTTPRequestDuration = promauto.NewHistogramVec(
		prometheus.HistogramOpts{
			Namespace: namespace,
			Subsystem: "http",
			Name:      "request_duration_seconds",
			Help:      "HTTP request latency in seconds",
			Buckets:   []float64{.001, .005, .01, .025, .05, .1, .25, .5, 1, 2.5, 5, 10},
		},
		[]string{"method", "path"},
	)

	// HTTPRequestSize measures HTTP request body size.
	HTTPRequestSize = promauto.NewHistogramVec(
		prometheus.HistogramOpts{
			Namespace: namespace,
			Subsystem: "http",
			Name:      "request_size_bytes",
			Help:      "HTTP request body size in bytes",
			Buckets:   prometheus.ExponentialBuckets(100, 10, 7), // 100B to 100MB
		},
		[]string{"method", "path"},
	)

	// HTTPResponseSize measures HTTP response body size.
	HTTPResponseSize = promauto.NewHistogramVec(
		prometheus.HistogramOpts{
			Namespace: namespace,
			Subsystem: "http",
			Name:      "response_size_bytes",
			Help:      "HTTP response body size in bytes",
			Buckets:   prometheus.ExponentialBuckets(100, 10, 7), // 100B to 100MB
		},
		[]string{"method", "path"},
	)

	// HTTPActiveRequests tracks currently active HTTP requests.
	HTTPActiveRequests = promauto.NewGauge(
		prometheus.GaugeOpts{
			Namespace: namespace,
			Subsystem: "http",
			Name:      "active_requests",
			Help:      "Number of currently active HTTP requests",
		},
	)
)

// MongoDB metrics
var (
	// MongoOperationsTotal counts MongoDB operations by collection and operation type.
	MongoOperationsTotal = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Namespace: namespace,
			Subsystem: "mongo",
			Name:      "operations_total",
			Help:      "Total number of MongoDB operations by collection and operation",
		},
		[]string{"collection", "operation"},
	)

	// MongoOperationDuration measures MongoDB operation latency.
	MongoOperationDuration = promauto.NewHistogramVec(
		prometheus.HistogramOpts{
			Namespace: namespace,
			Subsystem: "mongo",
			Name:      "operation_duration_seconds",
			Help:      "MongoDB operation latency in seconds",
			Buckets:   []float64{.001, .005, .01, .025, .05, .1, .25, .5, 1, 2.5, 5},
		},
		[]string{"collection", "operation"},
	)

	// MongoErrors counts MongoDB errors by collection and operation.
	MongoErrors = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Namespace: namespace,
			Subsystem: "mongo",
			Name:      "errors_total",
			Help:      "Total number of MongoDB errors by collection and operation",
		},
		[]string{"collection", "operation"},
	)
)

// Redis/Cache metrics
var (
	// CacheHits counts cache hits.
	CacheHits = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Namespace: namespace,
			Subsystem: "cache",
			Name:      "hits_total",
			Help:      "Total number of cache hits by cache type",
		},
		[]string{"type"},
	)

	// CacheMisses counts cache misses.
	CacheMisses = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Namespace: namespace,
			Subsystem: "cache",
			Name:      "misses_total",
			Help:      "Total number of cache misses by cache type",
		},
		[]string{"type"},
	)

	// CacheOperationDuration measures cache operation latency.
	CacheOperationDuration = promauto.NewHistogramVec(
		prometheus.HistogramOpts{
			Namespace: namespace,
			Subsystem: "cache",
			Name:      "operation_duration_seconds",
			Help:      "Cache operation latency in seconds",
			Buckets:   []float64{.0001, .0005, .001, .005, .01, .025, .05, .1},
		},
		[]string{"operation"},
	)
)

// RBAC metrics
var (
	// RBACEvaluationsTotal counts RBAC policy evaluations.
	RBACEvaluationsTotal = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Namespace: namespace,
			Subsystem: "rbac",
			Name:      "evaluations_total",
			Help:      "Total number of RBAC policy evaluations by result",
		},
		[]string{"action", "result"}, // result: allowed, denied
	)

	// RBACEvaluationDuration measures RBAC evaluation latency.
	RBACEvaluationDuration = promauto.NewHistogram(
		prometheus.HistogramOpts{
			Namespace: namespace,
			Subsystem: "rbac",
			Name:      "evaluation_duration_seconds",
			Help:      "RBAC policy evaluation latency in seconds",
			Buckets:   []float64{.0001, .0005, .001, .005, .01, .025, .05},
		},
	)

	// RBACCacheSize tracks the number of cached RBAC expressions.
	RBACCacheSize = promauto.NewGauge(
		prometheus.GaugeOpts{
			Namespace: namespace,
			Subsystem: "rbac",
			Name:      "cache_size",
			Help:      "Number of cached RBAC AST expressions",
		},
	)
)

// Audit metrics
var (
	// AuditLogsTotal counts audit log entries.
	AuditLogsTotal = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Namespace: namespace,
			Subsystem: "audit",
			Name:      "logs_total",
			Help:      "Total number of audit log entries by action and success",
		},
		[]string{"action", "success"},
	)

	// AuditLogsDropped counts dropped audit logs (when buffer is full).
	AuditLogsDropped = promauto.NewCounter(
		prometheus.CounterOpts{
			Namespace: namespace,
			Subsystem: "audit",
			Name:      "logs_dropped_total",
			Help:      "Total number of audit logs dropped due to full buffer",
		},
	)

	// AuditQueueSize tracks the current audit log queue depth.
	AuditQueueSize = promauto.NewGauge(
		prometheus.GaugeOpts{
			Namespace: namespace,
			Subsystem: "audit",
			Name:      "queue_size",
			Help:      "Current number of audit logs in the async queue",
		},
	)

	// AuditBatchSize tracks the size of audit batches written.
	AuditBatchSize = promauto.NewHistogram(
		prometheus.HistogramOpts{
			Namespace: namespace,
			Subsystem: "audit",
			Name:      "batch_size",
			Help:      "Size of audit log batches written to MongoDB",
			Buckets:   []float64{1, 5, 10, 25, 50, 100},
		},
	)
)

// Server metrics
var (
	// ServerInfo provides build and version information.
	ServerInfo = promauto.NewGaugeVec(
		prometheus.GaugeOpts{
			Namespace: namespace,
			Subsystem: "server",
			Name:      "info",
			Help:      "Server build information",
		},
		[]string{"version", "go_version"},
	)

	// ServerUptime tracks server uptime in seconds.
	ServerUptime = promauto.NewGauge(
		prometheus.GaugeOpts{
			Namespace: namespace,
			Subsystem: "server",
			Name:      "uptime_seconds",
			Help:      "Server uptime in seconds",
		},
	)

	// GoroutinesCount tracks the number of active goroutines.
	GoroutinesCount = promauto.NewGauge(
		prometheus.GaugeOpts{
			Namespace: namespace,
			Subsystem: "server",
			Name:      "goroutines",
			Help:      "Number of active goroutines",
		},
	)
)

// Connection pool metrics
var (
	// MongoPoolSize tracks MongoDB connection pool size.
	MongoPoolSize = promauto.NewGauge(
		prometheus.GaugeOpts{
			Namespace: namespace,
			Subsystem: "mongo",
			Name:      "pool_size",
			Help:      "Current MongoDB connection pool size",
		},
	)

	// RedisPoolSize tracks Redis connection pool size.
	RedisPoolSize = promauto.NewGauge(
		prometheus.GaugeOpts{
			Namespace: namespace,
			Subsystem: "redis",
			Name:      "pool_size",
			Help:      "Current Redis connection pool size",
		},
	)

	// RedisPoolIdleConns tracks Redis idle connections.
	RedisPoolIdleConns = promauto.NewGauge(
		prometheus.GaugeOpts{
			Namespace: namespace,
			Subsystem: "redis",
			Name:      "pool_idle_connections",
			Help:      "Current Redis idle connection count",
		},
	)
)

// NormalizePath normalizes a URL path for metrics labels.
// Replaces dynamic segments (IDs) with placeholders to prevent cardinality explosion.
func NormalizePath(path string) string {
	// Common patterns to normalize
	// /users/123 -> /users/:id
	// /users/123/versions/5 -> /users/:id/versions/:version

	if len(path) == 0 || path == "/" {
		return path
	}

	// Simple normalization: replace segments that look like IDs
	// A more robust solution would use the router's pattern matching
	result := path

	// For now, return the path as-is
	// TODO: Implement smarter path normalization based on registered routes
	return result
}
