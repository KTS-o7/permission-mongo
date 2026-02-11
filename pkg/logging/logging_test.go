package logging

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestDefaultConfig(t *testing.T) {
	cfg := DefaultConfig()

	if cfg.Level != "info" {
		t.Errorf("expected level 'info', got %q", cfg.Level)
	}
	if cfg.Format != "json" {
		t.Errorf("expected format 'json', got %q", cfg.Format)
	}
	if cfg.ServiceName != "permission-mongo" {
		t.Errorf("expected service name 'permission-mongo', got %q", cfg.ServiceName)
	}
}

func TestNewLogger(t *testing.T) {
	var buf bytes.Buffer

	cfg := Config{
		Level:       "debug",
		Format:      "json",
		Output:      &buf,
		ServiceName: "test-service",
		Version:     "1.0.0",
	}

	logger := New(cfg)
	if logger == nil {
		t.Fatal("expected non-nil logger")
	}

	// Log a message
	logger.Info("test message", "key", "value")

	// Parse the JSON output
	var logEntry map[string]interface{}
	if err := json.Unmarshal(buf.Bytes(), &logEntry); err != nil {
		t.Fatalf("failed to parse log output: %v, output: %s", err, buf.String())
	}

	// Verify fields
	if logEntry["msg"] != "test message" {
		t.Errorf("expected msg 'test message', got %v", logEntry["msg"])
	}
	if logEntry["key"] != "value" {
		t.Errorf("expected key 'value', got %v", logEntry["key"])
	}
	if logEntry["service"] != "test-service" {
		t.Errorf("expected service 'test-service', got %v", logEntry["service"])
	}
	if logEntry["version"] != "1.0.0" {
		t.Errorf("expected version '1.0.0', got %v", logEntry["version"])
	}
}

func TestNewLoggerTextFormat(t *testing.T) {
	var buf bytes.Buffer

	cfg := Config{
		Level:  "info",
		Format: "text",
		Output: &buf,
	}

	logger := New(cfg)
	logger.Info("test message")

	output := buf.String()
	if !strings.Contains(output, "test message") {
		t.Errorf("expected output to contain 'test message', got %s", output)
	}
}

func TestLogLevels(t *testing.T) {
	tests := []struct {
		level   string
		message string
	}{
		{"debug", "debug message"},
		{"info", "info message"},
		{"warn", "warn message"},
		{"error", "error message"},
	}

	for _, tt := range tests {
		t.Run(tt.level, func(t *testing.T) {
			var buf bytes.Buffer

			cfg := Config{
				Level:  "debug", // Allow all levels
				Format: "json",
				Output: &buf,
			}
			logger := New(cfg)

			// Call the appropriate log method
			switch tt.level {
			case "debug":
				logger.Debug(tt.message)
			case "info":
				logger.Info(tt.message)
			case "warn":
				logger.Warn(tt.message)
			case "error":
				logger.Error(tt.message)
			}

			if buf.Len() == 0 {
				t.Errorf("expected log output for level %s", tt.level)
			}

			if !strings.Contains(buf.String(), tt.message) {
				t.Errorf("expected output to contain %q, got %s", tt.message, buf.String())
			}
		})
	}
}

func TestContextWithRequestID(t *testing.T) {
	ctx := context.Background()
	ctx = ContextWithRequestID(ctx, "req-123")

	val := ctx.Value(ctxKeyRequestID)
	if val != "req-123" {
		t.Errorf("expected request_id 'req-123', got %v", val)
	}
}

func TestContextWithUserID(t *testing.T) {
	ctx := context.Background()
	ctx = ContextWithUserID(ctx, "user-456")

	val := ctx.Value(ctxKeyUserID)
	if val != "user-456" {
		t.Errorf("expected user_id 'user-456', got %v", val)
	}
}

func TestContextWithTenantID(t *testing.T) {
	ctx := context.Background()
	ctx = ContextWithTenantID(ctx, "tenant-789")

	val := ctx.Value(ctxKeyTenantID)
	if val != "tenant-789" {
		t.Errorf("expected tenant_id 'tenant-789', got %v", val)
	}
}

func TestWithContext(t *testing.T) {
	// This test needs the default logger, so we test the context key extraction only
	ctx := context.Background()
	ctx = ContextWithRequestID(ctx, "req-123")
	ctx = ContextWithUserID(ctx, "user-456")
	ctx = ContextWithTenantID(ctx, "tenant-789")

	// Verify context values are set correctly
	if ctx.Value(ctxKeyRequestID) != "req-123" {
		t.Errorf("expected request_id 'req-123', got %v", ctx.Value(ctxKeyRequestID))
	}
	if ctx.Value(ctxKeyUserID) != "user-456" {
		t.Errorf("expected user_id 'user-456', got %v", ctx.Value(ctxKeyUserID))
	}
	if ctx.Value(ctxKeyTenantID) != "tenant-789" {
		t.Errorf("expected tenant_id 'tenant-789', got %v", ctx.Value(ctxKeyTenantID))
	}
}

func TestHTTPRequestHelper(t *testing.T) {
	attrs := HTTPRequest("GET", "/api/users", 200, 50*time.Millisecond, 1024)

	if len(attrs) != 1 {
		t.Fatalf("expected 1 attribute group, got %d", len(attrs))
	}
}

func TestMongoOpHelper(t *testing.T) {
	attrs := MongoOp("find", "users", 10*time.Millisecond, nil)
	if len(attrs) != 1 {
		t.Fatalf("expected 1 attribute group, got %d", len(attrs))
	}

	// With error
	attrs = MongoOp("find", "users", 10*time.Millisecond, context.DeadlineExceeded)
	if len(attrs) != 2 {
		t.Fatalf("expected 2 attributes, got %d", len(attrs))
	}
}

func TestCacheOpHelper(t *testing.T) {
	attrs := CacheOp("get", true, 1*time.Millisecond)
	if len(attrs) != 1 {
		t.Fatalf("expected 1 attribute group, got %d", len(attrs))
	}
}

func TestPanicHelper(t *testing.T) {
	attrs := Panic("something went wrong", "req-123")
	if len(attrs) != 3 {
		t.Fatalf("expected 3 attributes, got %d", len(attrs))
	}
}

func TestServerStartHelper(t *testing.T) {
	attrs := ServerStart(":8080", false)
	if len(attrs) != 2 {
		t.Fatalf("expected 2 attributes, got %d", len(attrs))
	}
}

func TestServerShutdownHelper(t *testing.T) {
	attrs := ServerShutdown("graceful")
	if len(attrs) != 1 {
		t.Fatalf("expected 1 attribute, got %d", len(attrs))
	}
}

func TestParseLevel(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{"debug", "DEBUG"},
		{"info", "INFO"},
		{"warn", "WARN"},
		{"warning", "WARN"},
		{"error", "ERROR"},
		{"unknown", "INFO"}, // default
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			level := parseLevel(tt.input)
			if level.String() != tt.expected {
				t.Errorf("parseLevel(%q) = %v, want %v", tt.input, level, tt.expected)
			}
		})
	}
}

func TestWith(t *testing.T) {
	var buf bytes.Buffer

	cfg := Config{
		Level:  "info",
		Format: "json",
		Output: &buf,
	}
	logger := New(cfg)

	childLogger := logger.With("component", "test")
	childLogger.Info("with test")

	var logEntry map[string]interface{}
	if err := json.Unmarshal(buf.Bytes(), &logEntry); err != nil {
		t.Fatalf("failed to parse log output: %v", err)
	}

	if logEntry["component"] != "test" {
		t.Errorf("expected component 'test', got %v", logEntry["component"])
	}
}
