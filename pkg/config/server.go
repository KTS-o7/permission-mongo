// Package config provides configuration parsing and management.
package config

import (
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// envVarPattern matches ${ENV.VAR_NAME} syntax for environment variable substitution.
var envVarPattern = regexp.MustCompile(`\$\{ENV\.([^}]+)\}`)

// ServerConfigFile represents the complete server.yml configuration file.
type ServerConfigFile struct {
	Version     string            `yaml:"version"`
	Server      HTTPServerConfig  `yaml:"server"`
	MongoDB     MongoDBFullConfig `yaml:"mongodb"`
	Redis       RedisFullConfig   `yaml:"redis"`
	Auth        AuthFullConfig    `yaml:"auth"`
	Audit       AuditFullConfig   `yaml:"audit"`
	Cache       CacheConfig       `yaml:"cache"`
	Versioning  VersioningConfig  `yaml:"versioning"`
	Scalability ScalabilityConfig `yaml:"scalability"`
}

// HTTPServerConfig holds HTTP server settings with timeouts.
type HTTPServerConfig struct {
	Host         string        `yaml:"host"`
	Port         int           `yaml:"port"`
	ReadTimeout  time.Duration `yaml:"-"`
	WriteTimeout time.Duration `yaml:"-"`
	// Raw fields for duration parsing
	ReadTimeoutRaw  string `yaml:"read_timeout"`
	WriteTimeoutRaw string `yaml:"write_timeout"`
}

// MongoDBFullConfig holds comprehensive MongoDB connection settings.
type MongoDBFullConfig struct {
	URI         string `yaml:"uri"`
	Database    string `yaml:"database"`
	MaxPoolSize int    `yaml:"max_pool_size"`
	MinPoolSize int    `yaml:"min_pool_size"`
}

// RedisFullConfig holds comprehensive Redis connection settings.
type RedisFullConfig struct {
	URL      string `yaml:"url"`
	Password string `yaml:"password"`
	DB       int    `yaml:"db"`
	PoolSize int    `yaml:"pool_size"`
}

// AuthFullConfig holds authentication settings including JWT configuration.
type AuthFullConfig struct {
	JWT JWTConfig `yaml:"jwt"`
}

// JWTConfig holds JWT-specific authentication settings.
type JWTConfig struct {
	Algorithm     string `yaml:"algorithm"`
	PublicKeyFile string `yaml:"public_key_file"`
	Issuer        string `yaml:"issuer"`
}

// AuditFullConfig holds comprehensive audit logging settings.
type AuditFullConfig struct {
	LogReads       bool               `yaml:"log_reads"`
	LogWrites      bool               `yaml:"log_writes"`
	LogFailed      bool               `yaml:"log_failed"`
	IncludeChanges bool               `yaml:"include_changes"`
	Storage        AuditStorageConfig `yaml:"storage"`
}

// AuditStorageConfig holds audit storage backend configurations.
type AuditStorageConfig struct {
	MongoDB AuditMongoDBConfig `yaml:"mongodb"`
	Webhook AuditWebhookConfig `yaml:"webhook"`
}

// AuditMongoDBConfig holds MongoDB-specific audit storage settings.
type AuditMongoDBConfig struct {
	Enabled    bool   `yaml:"enabled"`
	Collection string `yaml:"collection"`
	TTLDays    int    `yaml:"ttl_days"`
}

// AuditWebhookConfig holds webhook-specific audit storage settings.
type AuditWebhookConfig struct {
	Enabled              bool              `yaml:"enabled"`
	URL                  string            `yaml:"url"`
	Headers              map[string]string `yaml:"headers"`
	BatchSize            int               `yaml:"batch_size"`
	FlushIntervalSeconds int               `yaml:"flush_interval_seconds"`
}

// CacheConfig holds cache TTL settings.
type CacheConfig struct {
	PolicyTTLSeconds    int `yaml:"policy_ttl_seconds"`
	HierarchyTTLSeconds int `yaml:"hierarchy_ttl_seconds"`
	SchemaTTLSeconds    int `yaml:"schema_ttl_seconds"`
}

// VersioningConfig holds version management settings.
type VersioningConfig struct {
	CleanupIntervalHours int           `yaml:"cleanup_interval_hours"`
	Archive              ArchiveConfig `yaml:"archive"`
}

// ArchiveConfig holds version archive settings.
type ArchiveConfig struct {
	Enabled        bool   `yaml:"enabled"`
	Webhook        string `yaml:"webhook"`
	BatchSize      int    `yaml:"batch_size"`
	BeforeDelete   bool   `yaml:"before_delete"`
	Retry          int    `yaml:"retry"`
	TimeoutSeconds int    `yaml:"timeout_seconds"`
}

// ScalabilityConfig holds scalability and resource limit settings.
type ScalabilityConfig struct {
	MaxConcurrentRequests int `yaml:"max_concurrent_requests"`
	MaxBatchSize          int `yaml:"max_batch_size"`
	MaxAggregationStages  int `yaml:"max_aggregation_stages"`
	MaxResultSize         int `yaml:"max_result_size"`
	QueryMemoryLimitMB    int `yaml:"query_memory_limit_mb"`
}

// LoadServerConfig loads and parses the server configuration from a YAML file.
// It performs environment variable substitution for ${ENV.VAR_NAME} patterns,
// parses duration strings, and applies sensible defaults for optional fields.
func LoadServerConfig(path string) (*ServerConfigFile, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("failed to read config file: %w", err)
	}

	// Perform environment variable substitution
	content := substituteEnvVars(string(data))

	var cfg ServerConfigFile
	if err := yaml.Unmarshal([]byte(content), &cfg); err != nil {
		return nil, fmt.Errorf("failed to parse config YAML: %w", err)
	}

	// Parse duration strings
	if err := parseDurations(&cfg); err != nil {
		return nil, fmt.Errorf("failed to parse durations: %w", err)
	}

	// Apply defaults
	applyDefaults(&cfg)

	return &cfg, nil
}

// LoadServerConfigWithEnvFunc loads configuration with a custom environment variable resolver.
// This is useful for testing.
func LoadServerConfigWithEnvFunc(path string, getEnv func(string) string) (*ServerConfigFile, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("failed to read config file: %w", err)
	}

	// Perform environment variable substitution with custom resolver
	content := substituteEnvVarsWithFunc(string(data), getEnv)

	var cfg ServerConfigFile
	if err := yaml.Unmarshal([]byte(content), &cfg); err != nil {
		return nil, fmt.Errorf("failed to parse config YAML: %w", err)
	}

	// Parse duration strings
	if err := parseDurations(&cfg); err != nil {
		return nil, fmt.Errorf("failed to parse durations: %w", err)
	}

	// Apply defaults
	applyDefaults(&cfg)

	return &cfg, nil
}

// LoadServerConfigFromBytes loads configuration from raw YAML bytes.
// This is useful for testing without file system access.
func LoadServerConfigFromBytes(data []byte) (*ServerConfigFile, error) {
	return LoadServerConfigFromBytesWithEnvFunc(data, os.Getenv)
}

// LoadServerConfigFromBytesWithEnvFunc loads configuration from raw YAML bytes
// with a custom environment variable resolver.
func LoadServerConfigFromBytesWithEnvFunc(data []byte, getEnv func(string) string) (*ServerConfigFile, error) {
	// Perform environment variable substitution
	content := substituteEnvVarsWithFunc(string(data), getEnv)

	var cfg ServerConfigFile
	if err := yaml.Unmarshal([]byte(content), &cfg); err != nil {
		return nil, fmt.Errorf("failed to parse config YAML: %w", err)
	}

	// Parse duration strings
	if err := parseDurations(&cfg); err != nil {
		return nil, fmt.Errorf("failed to parse durations: %w", err)
	}

	// Apply defaults
	applyDefaults(&cfg)

	return &cfg, nil
}

// substituteEnvVars replaces ${ENV.VAR_NAME} patterns with environment variable values.
func substituteEnvVars(content string) string {
	return substituteEnvVarsWithFunc(content, os.Getenv)
}

// substituteEnvVarsWithFunc replaces ${ENV.VAR_NAME} patterns using a custom resolver.
func substituteEnvVarsWithFunc(content string, getEnv func(string) string) string {
	return envVarPattern.ReplaceAllStringFunc(content, func(match string) string {
		// Extract variable name from ${ENV.VAR_NAME}
		varName := envVarPattern.FindStringSubmatch(match)[1]
		return getEnv(varName)
	})
}

// parseDurations parses duration strings into time.Duration values.
func parseDurations(cfg *ServerConfigFile) error {
	// Parse server timeouts
	if cfg.Server.ReadTimeoutRaw != "" {
		d, err := time.ParseDuration(cfg.Server.ReadTimeoutRaw)
		if err != nil {
			return fmt.Errorf("invalid read_timeout %q: %w", cfg.Server.ReadTimeoutRaw, err)
		}
		cfg.Server.ReadTimeout = d
	}

	if cfg.Server.WriteTimeoutRaw != "" {
		d, err := time.ParseDuration(cfg.Server.WriteTimeoutRaw)
		if err != nil {
			return fmt.Errorf("invalid write_timeout %q: %w", cfg.Server.WriteTimeoutRaw, err)
		}
		cfg.Server.WriteTimeout = d
	}

	return nil
}

// applyDefaults sets sensible default values for optional configuration fields.
func applyDefaults(cfg *ServerConfigFile) {
	// Version defaults
	if cfg.Version == "" {
		cfg.Version = "1.0"
	}

	// Server defaults
	if cfg.Server.Host == "" {
		cfg.Server.Host = "0.0.0.0"
	}
	if cfg.Server.Port == 0 {
		cfg.Server.Port = 8080
	}
	if cfg.Server.ReadTimeout == 0 {
		cfg.Server.ReadTimeout = 30 * time.Second
	}
	if cfg.Server.WriteTimeout == 0 {
		cfg.Server.WriteTimeout = 30 * time.Second
	}

	// MongoDB defaults
	if cfg.MongoDB.MaxPoolSize == 0 {
		cfg.MongoDB.MaxPoolSize = 100
	}
	if cfg.MongoDB.MinPoolSize == 0 {
		cfg.MongoDB.MinPoolSize = 10
	}

	// Redis defaults
	if cfg.Redis.PoolSize == 0 {
		cfg.Redis.PoolSize = 10
	}

	// Auth defaults
	if cfg.Auth.JWT.Algorithm == "" {
		cfg.Auth.JWT.Algorithm = "RS256"
	}

	// Audit defaults
	if cfg.Audit.Storage.MongoDB.Collection == "" {
		cfg.Audit.Storage.MongoDB.Collection = "_pm_audit"
	}
	if cfg.Audit.Storage.MongoDB.TTLDays == 0 {
		cfg.Audit.Storage.MongoDB.TTLDays = 90
	}
	if cfg.Audit.Storage.Webhook.BatchSize == 0 {
		cfg.Audit.Storage.Webhook.BatchSize = 100
	}
	if cfg.Audit.Storage.Webhook.FlushIntervalSeconds == 0 {
		cfg.Audit.Storage.Webhook.FlushIntervalSeconds = 5
	}

	// Cache defaults
	if cfg.Cache.PolicyTTLSeconds == 0 {
		cfg.Cache.PolicyTTLSeconds = 60
	}
	if cfg.Cache.HierarchyTTLSeconds == 0 {
		cfg.Cache.HierarchyTTLSeconds = 300
	}
	if cfg.Cache.SchemaTTLSeconds == 0 {
		cfg.Cache.SchemaTTLSeconds = 60
	}

	// Versioning defaults
	if cfg.Versioning.CleanupIntervalHours == 0 {
		cfg.Versioning.CleanupIntervalHours = 24
	}
	if cfg.Versioning.Archive.BatchSize == 0 {
		cfg.Versioning.Archive.BatchSize = 1000
	}
	if cfg.Versioning.Archive.Retry == 0 {
		cfg.Versioning.Archive.Retry = 3
	}
	if cfg.Versioning.Archive.TimeoutSeconds == 0 {
		cfg.Versioning.Archive.TimeoutSeconds = 30
	}

	// Scalability defaults
	if cfg.Scalability.MaxConcurrentRequests == 0 {
		cfg.Scalability.MaxConcurrentRequests = 10000
	}
	if cfg.Scalability.MaxBatchSize == 0 {
		cfg.Scalability.MaxBatchSize = 1000
	}
	if cfg.Scalability.MaxAggregationStages == 0 {
		cfg.Scalability.MaxAggregationStages = 20
	}
	if cfg.Scalability.MaxResultSize == 0 {
		cfg.Scalability.MaxResultSize = 10000
	}
	if cfg.Scalability.QueryMemoryLimitMB == 0 {
		cfg.Scalability.QueryMemoryLimitMB = 100
	}
}

// Validate performs validation on the configuration and returns any errors.
func (cfg *ServerConfigFile) Validate() error {
	var errs []string

	// Server validation
	if cfg.Server.Port < 1 || cfg.Server.Port > 65535 {
		errs = append(errs, fmt.Sprintf("invalid server port: %d (must be 1-65535)", cfg.Server.Port))
	}
	if cfg.Server.ReadTimeout < 0 {
		errs = append(errs, "read_timeout cannot be negative")
	}
	if cfg.Server.WriteTimeout < 0 {
		errs = append(errs, "write_timeout cannot be negative")
	}

	// MongoDB validation
	if cfg.MongoDB.URI == "" {
		errs = append(errs, "mongodb.uri is required")
	}
	if cfg.MongoDB.Database == "" {
		errs = append(errs, "mongodb.database is required")
	}
	if cfg.MongoDB.MaxPoolSize < cfg.MongoDB.MinPoolSize {
		errs = append(errs, "mongodb.max_pool_size must be >= min_pool_size")
	}

	// Redis validation
	if cfg.Redis.URL == "" {
		errs = append(errs, "redis.url is required")
	}

	// Auth validation
	validAlgorithms := map[string]bool{"RS256": true, "RS384": true, "RS512": true, "HS256": true, "HS384": true, "HS512": true}
	if !validAlgorithms[cfg.Auth.JWT.Algorithm] {
		errs = append(errs, fmt.Sprintf("invalid jwt algorithm: %s", cfg.Auth.JWT.Algorithm))
	}

	// Audit validation
	if cfg.Audit.Storage.MongoDB.TTLDays < 0 {
		errs = append(errs, "audit.storage.mongodb.ttl_days cannot be negative")
	}
	if cfg.Audit.Storage.Webhook.Enabled && cfg.Audit.Storage.Webhook.URL == "" {
		errs = append(errs, "audit.storage.webhook.url is required when webhook is enabled")
	}

	// Cache validation
	if cfg.Cache.PolicyTTLSeconds < 0 {
		errs = append(errs, "cache.policy_ttl_seconds cannot be negative")
	}
	if cfg.Cache.HierarchyTTLSeconds < 0 {
		errs = append(errs, "cache.hierarchy_ttl_seconds cannot be negative")
	}
	if cfg.Cache.SchemaTTLSeconds < 0 {
		errs = append(errs, "cache.schema_ttl_seconds cannot be negative")
	}

	// Scalability validation
	if cfg.Scalability.MaxConcurrentRequests < 1 {
		errs = append(errs, "scalability.max_concurrent_requests must be >= 1")
	}
	if cfg.Scalability.MaxBatchSize < 1 {
		errs = append(errs, "scalability.max_batch_size must be >= 1")
	}

	if len(errs) > 0 {
		return fmt.Errorf("configuration validation failed: %s", strings.Join(errs, "; "))
	}

	return nil
}

// GetCacheTTL returns the cache TTL as a time.Duration for the given cache type.
func (cfg *ServerConfigFile) GetCacheTTL(cacheType string) time.Duration {
	switch cacheType {
	case "policy":
		return time.Duration(cfg.Cache.PolicyTTLSeconds) * time.Second
	case "hierarchy":
		return time.Duration(cfg.Cache.HierarchyTTLSeconds) * time.Second
	case "schema":
		return time.Duration(cfg.Cache.SchemaTTLSeconds) * time.Second
	default:
		return 60 * time.Second
	}
}

// GetCleanupInterval returns the versioning cleanup interval as a time.Duration.
func (cfg *ServerConfigFile) GetCleanupInterval() time.Duration {
	return time.Duration(cfg.Versioning.CleanupIntervalHours) * time.Hour
}

// GetWebhookFlushInterval returns the audit webhook flush interval as a time.Duration.
func (cfg *ServerConfigFile) GetWebhookFlushInterval() time.Duration {
	return time.Duration(cfg.Audit.Storage.Webhook.FlushIntervalSeconds) * time.Second
}

// GetArchiveTimeout returns the version archive timeout as a time.Duration.
func (cfg *ServerConfigFile) GetArchiveTimeout() time.Duration {
	return time.Duration(cfg.Versioning.Archive.TimeoutSeconds) * time.Second
}

// String returns a string representation suitable for logging (with sensitive data masked).
func (cfg *ServerConfigFile) String() string {
	return fmt.Sprintf(
		"ServerConfig{version=%s, server=%s:%d, mongodb=%s, redis=%s}",
		cfg.Version,
		cfg.Server.Host,
		cfg.Server.Port,
		maskConnectionString(cfg.MongoDB.URI),
		maskConnectionString(cfg.Redis.URL),
	)
}

// maskConnectionString masks sensitive parts of connection strings for logging.
func maskConnectionString(s string) string {
	if s == "" {
		return "<empty>"
	}
	// Mask password in URI patterns like mongodb://user:password@host or redis://:password@host
	re := regexp.MustCompile(`(://[^:]*:)([^@]*)(@)`)
	masked := re.ReplaceAllString(s, "${1}****${3}")
	if masked == s {
		// If no match, just show truncated version
		if len(s) > 20 {
			return s[:10] + "..." + s[len(s)-5:]
		}
	}
	return masked
}

// ParseDurationString parses a duration string and returns a time.Duration.
// Exported for use by other packages.
func ParseDurationString(s string) (time.Duration, error) {
	if s == "" {
		return 0, nil
	}
	return time.ParseDuration(s)
}

// ParseIntWithDefault parses an integer string with a default fallback.
func ParseIntWithDefault(s string, defaultVal int) int {
	if s == "" {
		return defaultVal
	}
	v, err := strconv.Atoi(s)
	if err != nil {
		return defaultVal
	}
	return v
}
