// Package logging provides structured logging using slog.
// It outputs JSON logs suitable for log aggregation systems like Loki, ELK, or Datadog.
package logging

import (
	"context"
	"io"
	"log/slog"
	"os"
	"runtime"
	"sync"
	"time"
)

var (
	// Default logger instance
	defaultLogger *slog.Logger
	once          sync.Once
)

// Config holds logging configuration
type Config struct {
	// Level is the minimum log level (debug, info, warn, error)
	Level string
	// Format is the output format (json, text)
	Format string
	// Output is where logs are written (defaults to os.Stdout)
	Output io.Writer
	// AddSource adds source file:line to logs
	AddSource bool
	// ServiceName is included in all log entries
	ServiceName string
	// Version is the service version
	Version string
}

// DefaultConfig returns the default logging configuration
func DefaultConfig() Config {
	return Config{
		Level:       "info",
		Format:      "json",
		Output:      os.Stdout,
		AddSource:   false,
		ServiceName: "permission-mongo",
		Version:     "1.0.0",
	}
}

// Init initializes the default logger with the given configuration.
// Should be called once at application startup.
func Init(cfg Config) {
	once.Do(func() {
		defaultLogger = New(cfg)
		slog.SetDefault(defaultLogger)
	})
}

// New creates a new slog.Logger with the given configuration
func New(cfg Config) *slog.Logger {
	if cfg.Output == nil {
		cfg.Output = os.Stdout
	}

	level := parseLevel(cfg.Level)

	opts := &slog.HandlerOptions{
		Level:     level,
		AddSource: cfg.AddSource,
		ReplaceAttr: func(groups []string, a slog.Attr) slog.Attr {
			// Customize time format
			if a.Key == slog.TimeKey {
				if t, ok := a.Value.Any().(time.Time); ok {
					a.Value = slog.StringValue(t.UTC().Format(time.RFC3339Nano))
				}
			}
			// Rename level to match common log aggregator expectations
			if a.Key == slog.LevelKey {
				a.Key = "level"
			}
			return a
		},
	}

	var handler slog.Handler
	if cfg.Format == "text" {
		handler = slog.NewTextHandler(cfg.Output, opts)
	} else {
		handler = slog.NewJSONHandler(cfg.Output, opts)
	}

	// Create logger with default attributes
	logger := slog.New(handler)
	if cfg.ServiceName != "" {
		logger = logger.With(slog.String("service", cfg.ServiceName))
	}
	if cfg.Version != "" {
		logger = logger.With(slog.String("version", cfg.Version))
	}

	return logger
}

func parseLevel(level string) slog.Level {
	switch level {
	case "debug":
		return slog.LevelDebug
	case "info":
		return slog.LevelInfo
	case "warn", "warning":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}

// Logger returns the default logger
func Logger() *slog.Logger {
	if defaultLogger == nil {
		Init(DefaultConfig())
	}
	return defaultLogger
}

// With returns a logger with additional attributes
func With(args ...any) *slog.Logger {
	return Logger().With(args...)
}

// WithContext returns a logger with request-scoped attributes from context
func WithContext(ctx context.Context) *slog.Logger {
	logger := Logger()

	// Extract common context values
	if requestID := ctx.Value(ctxKeyRequestID); requestID != nil {
		logger = logger.With(slog.String("request_id", requestID.(string)))
	}
	if userID := ctx.Value(ctxKeyUserID); userID != nil {
		logger = logger.With(slog.String("user_id", userID.(string)))
	}
	if tenantID := ctx.Value(ctxKeyTenantID); tenantID != nil {
		logger = logger.With(slog.String("tenant_id", tenantID.(string)))
	}

	return logger
}

// Context keys for request-scoped logging
type ctxKey string

const (
	ctxKeyRequestID ctxKey = "request_id"
	ctxKeyUserID    ctxKey = "user_id"
	ctxKeyTenantID  ctxKey = "tenant_id"
)

// ContextWithRequestID adds a request ID to the context
func ContextWithRequestID(ctx context.Context, requestID string) context.Context {
	return context.WithValue(ctx, ctxKeyRequestID, requestID)
}

// ContextWithUserID adds a user ID to the context
func ContextWithUserID(ctx context.Context, userID string) context.Context {
	return context.WithValue(ctx, ctxKeyUserID, userID)
}

// ContextWithTenantID adds a tenant ID to the context
func ContextWithTenantID(ctx context.Context, tenantID string) context.Context {
	return context.WithValue(ctx, ctxKeyTenantID, tenantID)
}

// Convenience methods that delegate to the default logger

// Debug logs at debug level
func Debug(msg string, args ...any) {
	Logger().Debug(msg, args...)
}

// Info logs at info level
func Info(msg string, args ...any) {
	Logger().Info(msg, args...)
}

// Warn logs at warn level
func Warn(msg string, args ...any) {
	Logger().Warn(msg, args...)
}

// Error logs at error level
func Error(msg string, args ...any) {
	Logger().Error(msg, args...)
}

// HTTPRequest creates structured attributes for HTTP request logging
func HTTPRequest(method, path string, status int, duration time.Duration, size int64) []any {
	return []any{
		slog.Group("http",
			slog.String("method", method),
			slog.String("path", path),
			slog.Int("status", status),
			slog.Duration("duration", duration),
			slog.Int64("response_size", size),
		),
	}
}

// MongoOp creates structured attributes for MongoDB operation logging
func MongoOp(op, collection string, duration time.Duration, err error) []any {
	attrs := []any{
		slog.Group("mongo",
			slog.String("operation", op),
			slog.String("collection", collection),
			slog.Duration("duration", duration),
		),
	}
	if err != nil {
		attrs = append(attrs, slog.String("error", err.Error()))
	}
	return attrs
}

// CacheOp creates structured attributes for cache operation logging
func CacheOp(op string, hit bool, duration time.Duration) []any {
	return []any{
		slog.Group("cache",
			slog.String("operation", op),
			slog.Bool("hit", hit),
			slog.Duration("duration", duration),
		),
	}
}

// Panic creates structured attributes for panic recovery logging
func Panic(recovered any, requestID string) []any {
	// Get stack trace
	buf := make([]byte, 4096)
	n := runtime.Stack(buf, false)
	stack := string(buf[:n])

	return []any{
		slog.String("request_id", requestID),
		slog.Any("panic", recovered),
		slog.String("stack", stack),
	}
}

// ServerStart creates structured attributes for server startup logging
func ServerStart(addr string, devMode bool) []any {
	return []any{
		slog.String("addr", addr),
		slog.Bool("dev_mode", devMode),
	}
}

// ServerShutdown creates structured attributes for server shutdown logging
func ServerShutdown(reason string) []any {
	return []any{
		slog.String("reason", reason),
	}
}
