package metrics

import (
	"strings"
	"testing"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/testutil"
)

func TestHTTPMetricsExist(t *testing.T) {
	// Verify HTTP metrics are registered and can be collected
	tests := []struct {
		name   string
		metric prometheus.Collector
	}{
		{"HTTPRequestsTotal", HTTPRequestsTotal},
		{"HTTPRequestDuration", HTTPRequestDuration},
		{"HTTPRequestSize", HTTPRequestSize},
		{"HTTPResponseSize", HTTPResponseSize},
		{"HTTPActiveRequests", HTTPActiveRequests},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Just verify the metric can be described without panic
			ch := make(chan *prometheus.Desc, 10)
			tt.metric.Describe(ch)
			close(ch)

			// Should have at least one description
			count := 0
			for range ch {
				count++
			}
			if count == 0 {
				t.Errorf("%s has no descriptions", tt.name)
			}
		})
	}
}

func TestMongoMetricsExist(t *testing.T) {
	tests := []struct {
		name   string
		metric prometheus.Collector
	}{
		{"MongoOperationsTotal", MongoOperationsTotal},
		{"MongoOperationDuration", MongoOperationDuration},
		{"MongoErrors", MongoErrors},
		{"MongoPoolSize", MongoPoolSize},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ch := make(chan *prometheus.Desc, 10)
			tt.metric.Describe(ch)
			close(ch)

			count := 0
			for range ch {
				count++
			}
			if count == 0 {
				t.Errorf("%s has no descriptions", tt.name)
			}
		})
	}
}

func TestCacheMetricsExist(t *testing.T) {
	tests := []struct {
		name   string
		metric prometheus.Collector
	}{
		{"CacheHits", CacheHits},
		{"CacheMisses", CacheMisses},
		{"CacheOperationDuration", CacheOperationDuration},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ch := make(chan *prometheus.Desc, 10)
			tt.metric.Describe(ch)
			close(ch)

			count := 0
			for range ch {
				count++
			}
			if count == 0 {
				t.Errorf("%s has no descriptions", tt.name)
			}
		})
	}
}

func TestRBACMetricsExist(t *testing.T) {
	tests := []struct {
		name   string
		metric prometheus.Collector
	}{
		{"RBACEvaluationsTotal", RBACEvaluationsTotal},
		{"RBACEvaluationDuration", RBACEvaluationDuration},
		{"RBACCacheSize", RBACCacheSize},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ch := make(chan *prometheus.Desc, 10)
			tt.metric.Describe(ch)
			close(ch)

			count := 0
			for range ch {
				count++
			}
			if count == 0 {
				t.Errorf("%s has no descriptions", tt.name)
			}
		})
	}
}

func TestAuditMetricsExist(t *testing.T) {
	tests := []struct {
		name   string
		metric prometheus.Collector
	}{
		{"AuditLogsTotal", AuditLogsTotal},
		{"AuditLogsDropped", AuditLogsDropped},
		{"AuditQueueSize", AuditQueueSize},
		{"AuditBatchSize", AuditBatchSize},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ch := make(chan *prometheus.Desc, 10)
			tt.metric.Describe(ch)
			close(ch)

			count := 0
			for range ch {
				count++
			}
			if count == 0 {
				t.Errorf("%s has no descriptions", tt.name)
			}
		})
	}
}

func TestServerMetricsExist(t *testing.T) {
	tests := []struct {
		name   string
		metric prometheus.Collector
	}{
		{"ServerInfo", ServerInfo},
		{"ServerUptime", ServerUptime},
		{"GoroutinesCount", GoroutinesCount},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ch := make(chan *prometheus.Desc, 10)
			tt.metric.Describe(ch)
			close(ch)

			count := 0
			for range ch {
				count++
			}
			if count == 0 {
				t.Errorf("%s has no descriptions", tt.name)
			}
		})
	}
}

func TestHTTPRequestsTotalIncrement(t *testing.T) {
	// Get initial value
	initial := testutil.ToFloat64(HTTPRequestsTotal.WithLabelValues("GET", "/test", "200"))

	// Increment
	HTTPRequestsTotal.WithLabelValues("GET", "/test", "200").Inc()

	// Verify increment
	after := testutil.ToFloat64(HTTPRequestsTotal.WithLabelValues("GET", "/test", "200"))
	if after != initial+1 {
		t.Errorf("expected counter to be %f, got %f", initial+1, after)
	}
}

func TestHTTPRequestDurationObserve(t *testing.T) {
	// Observe a duration - just verify it doesn't panic
	HTTPRequestDuration.WithLabelValues("GET", "/duration-test").Observe(0.1)
	HTTPRequestDuration.WithLabelValues("GET", "/duration-test").Observe(0.2)

	// Can't easily test histogram values with WithLabelValues, just verify no panic
}

func TestCacheHitMissTracking(t *testing.T) {
	initialHits := testutil.ToFloat64(CacheHits.WithLabelValues("test"))
	initialMisses := testutil.ToFloat64(CacheMisses.WithLabelValues("test"))

	// Simulate cache operations
	CacheHits.WithLabelValues("test").Inc()
	CacheHits.WithLabelValues("test").Inc()
	CacheMisses.WithLabelValues("test").Inc()

	afterHits := testutil.ToFloat64(CacheHits.WithLabelValues("test"))
	afterMisses := testutil.ToFloat64(CacheMisses.WithLabelValues("test"))

	if afterHits != initialHits+2 {
		t.Errorf("expected hits to be %f, got %f", initialHits+2, afterHits)
	}
	if afterMisses != initialMisses+1 {
		t.Errorf("expected misses to be %f, got %f", initialMisses+1, afterMisses)
	}
}

func TestRBACEvaluationsTracking(t *testing.T) {
	initialAllowed := testutil.ToFloat64(RBACEvaluationsTotal.WithLabelValues("read", "allowed"))
	initialDenied := testutil.ToFloat64(RBACEvaluationsTotal.WithLabelValues("read", "denied"))

	// Simulate RBAC evaluations
	RBACEvaluationsTotal.WithLabelValues("read", "allowed").Inc()
	RBACEvaluationsTotal.WithLabelValues("read", "denied").Inc()
	RBACEvaluationsTotal.WithLabelValues("read", "allowed").Inc()

	afterAllowed := testutil.ToFloat64(RBACEvaluationsTotal.WithLabelValues("read", "allowed"))
	afterDenied := testutil.ToFloat64(RBACEvaluationsTotal.WithLabelValues("read", "denied"))

	if afterAllowed != initialAllowed+2 {
		t.Errorf("expected allowed to be %f, got %f", initialAllowed+2, afterAllowed)
	}
	if afterDenied != initialDenied+1 {
		t.Errorf("expected denied to be %f, got %f", initialDenied+1, afterDenied)
	}
}

func TestGaugeSetAndGet(t *testing.T) {
	// Test gauge operations
	HTTPActiveRequests.Set(10)
	val := testutil.ToFloat64(HTTPActiveRequests)
	if val != 10 {
		t.Errorf("expected gauge to be 10, got %f", val)
	}

	HTTPActiveRequests.Inc()
	val = testutil.ToFloat64(HTTPActiveRequests)
	if val != 11 {
		t.Errorf("expected gauge to be 11, got %f", val)
	}

	HTTPActiveRequests.Dec()
	val = testutil.ToFloat64(HTTPActiveRequests)
	if val != 10 {
		t.Errorf("expected gauge to be 10, got %f", val)
	}
}

func TestMongoOperationsTracking(t *testing.T) {
	initial := testutil.ToFloat64(MongoOperationsTotal.WithLabelValues("users", "find"))

	MongoOperationsTotal.WithLabelValues("users", "find").Inc()

	after := testutil.ToFloat64(MongoOperationsTotal.WithLabelValues("users", "find"))
	if after != initial+1 {
		t.Errorf("expected operations to be %f, got %f", initial+1, after)
	}
}

func TestMongoErrorsTracking(t *testing.T) {
	initial := testutil.ToFloat64(MongoErrors.WithLabelValues("users", "find"))

	MongoErrors.WithLabelValues("users", "find").Inc()

	after := testutil.ToFloat64(MongoErrors.WithLabelValues("users", "find"))
	if after != initial+1 {
		t.Errorf("expected errors to be %f, got %f", initial+1, after)
	}
}

func TestAuditMetricsTracking(t *testing.T) {
	initialLogs := testutil.ToFloat64(AuditLogsTotal.WithLabelValues("create", "true"))
	initialDropped := testutil.ToFloat64(AuditLogsDropped)

	AuditLogsTotal.WithLabelValues("create", "true").Inc()
	AuditLogsDropped.Inc()

	afterLogs := testutil.ToFloat64(AuditLogsTotal.WithLabelValues("create", "true"))
	afterDropped := testutil.ToFloat64(AuditLogsDropped)

	if afterLogs != initialLogs+1 {
		t.Errorf("expected logs to be %f, got %f", initialLogs+1, afterLogs)
	}
	if afterDropped != initialDropped+1 {
		t.Errorf("expected dropped to be %f, got %f", initialDropped+1, afterDropped)
	}
}

func TestNormalizePath(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{"", ""},
		{"/", "/"},
		{"/health", "/health"},
		{"/users", "/users"},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			result := NormalizePath(tt.input)
			if result != tt.expected {
				t.Errorf("NormalizePath(%q) = %q, want %q", tt.input, result, tt.expected)
			}
		})
	}
}

func TestMetricsNamespace(t *testing.T) {
	// Verify all metrics use the correct namespace
	expectedNamespace := "permission_mongo"

	// Get a metric's description and check namespace
	ch := make(chan *prometheus.Desc, 1)
	HTTPRequestsTotal.Describe(ch)
	desc := <-ch
	close(ch)

	// The description string should contain the namespace
	descStr := desc.String()
	if !strings.Contains(descStr, expectedNamespace) {
		t.Errorf("expected metric description to contain namespace %q, got %s", expectedNamespace, descStr)
	}
}
