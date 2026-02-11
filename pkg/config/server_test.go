package config

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// Sample configuration YAML for testing
const testConfigYAML = `
version: "1.0"

server:
  host: 0.0.0.0
  port: 8080
  read_timeout: 30s
  write_timeout: 45s

mongodb:
  uri: "mongodb://localhost:27017"
  database: "testdb"
  max_pool_size: 100
  min_pool_size: 10

redis:
  url: "redis://localhost:6379"
  password: "secret"
  db: 0
  pool_size: 10

auth:
  jwt:
    algorithm: RS256
    public_key_file: "/etc/keys/public.pem"
    issuer: "test-issuer"

audit:
  log_reads: false
  log_writes: true
  log_failed: true
  include_changes: true
  
  storage:
    mongodb:
      enabled: true
      collection: _pm_audit
      ttl_days: 90
    
    webhook:
      enabled: false
      url: "https://example.com/webhook"
      headers:
        Authorization: "Bearer token123"
      batch_size: 100
      flush_interval_seconds: 5

cache:
  policy_ttl_seconds: 60
  hierarchy_ttl_seconds: 300
  schema_ttl_seconds: 60

versioning:
  cleanup_interval_hours: 24
  archive:
    enabled: false
    webhook: "https://archive.example.com"
    batch_size: 1000
    before_delete: true
    retry: 3
    timeout_seconds: 30

scalability:
  max_concurrent_requests: 10000
  max_batch_size: 1000
  max_aggregation_stages: 20
  max_result_size: 10000
  query_memory_limit_mb: 100
`

// Sample configuration with environment variables
const testConfigWithEnvVars = `
version: "1.0"

server:
  host: 0.0.0.0
  port: 8080
  read_timeout: 30s
  write_timeout: 30s

mongodb:
  uri: "${ENV.MONGO_URI}"
  database: "${ENV.MONGO_DATABASE}"
  max_pool_size: 100
  min_pool_size: 10

redis:
  url: "${ENV.REDIS_URL}"
  password: "${ENV.REDIS_PASSWORD}"
  db: 0
  pool_size: 10

auth:
  jwt:
    algorithm: RS256
    public_key_file: "${ENV.JWT_PUBLIC_KEY_FILE}"
    issuer: "${ENV.JWT_ISSUER}"

audit:
  log_reads: false
  log_writes: true
  log_failed: true
  include_changes: true
  
  storage:
    mongodb:
      enabled: true
      collection: _pm_audit
      ttl_days: 90
    
    webhook:
      enabled: false
      url: "${ENV.AUDIT_WEBHOOK_URL}"
      headers:
        Authorization: "Bearer ${ENV.AUDIT_WEBHOOK_TOKEN}"
      batch_size: 100
      flush_interval_seconds: 5

cache:
  policy_ttl_seconds: 60
  hierarchy_ttl_seconds: 300
  schema_ttl_seconds: 60

versioning:
  cleanup_interval_hours: 24
  archive:
    enabled: false
    webhook: "${ENV.VERSION_ARCHIVE_WEBHOOK}"
    batch_size: 1000
    before_delete: true
    retry: 3
    timeout_seconds: 30

scalability:
  max_concurrent_requests: 10000
  max_batch_size: 1000
  max_aggregation_stages: 20
  max_result_size: 10000
  query_memory_limit_mb: 100
`

// Minimal configuration to test defaults
const minimalConfigYAML = `
version: "1.0"

mongodb:
  uri: "mongodb://localhost:27017"
  database: "testdb"

redis:
  url: "redis://localhost:6379"
`

func TestLoadServerConfigFromBytes(t *testing.T) {
	cfg, err := LoadServerConfigFromBytes([]byte(testConfigYAML))
	if err != nil {
		t.Fatalf("LoadServerConfigFromBytes failed: %v", err)
	}

	// Test version
	if cfg.Version != "1.0" {
		t.Errorf("Version = %q, want %q", cfg.Version, "1.0")
	}

	// Test server config
	if cfg.Server.Host != "0.0.0.0" {
		t.Errorf("Server.Host = %q, want %q", cfg.Server.Host, "0.0.0.0")
	}
	if cfg.Server.Port != 8080 {
		t.Errorf("Server.Port = %d, want %d", cfg.Server.Port, 8080)
	}
	if cfg.Server.ReadTimeout != 30*time.Second {
		t.Errorf("Server.ReadTimeout = %v, want %v", cfg.Server.ReadTimeout, 30*time.Second)
	}
	if cfg.Server.WriteTimeout != 45*time.Second {
		t.Errorf("Server.WriteTimeout = %v, want %v", cfg.Server.WriteTimeout, 45*time.Second)
	}

	// Test MongoDB config
	if cfg.MongoDB.URI != "mongodb://localhost:27017" {
		t.Errorf("MongoDB.URI = %q, want %q", cfg.MongoDB.URI, "mongodb://localhost:27017")
	}
	if cfg.MongoDB.Database != "testdb" {
		t.Errorf("MongoDB.Database = %q, want %q", cfg.MongoDB.Database, "testdb")
	}
	if cfg.MongoDB.MaxPoolSize != 100 {
		t.Errorf("MongoDB.MaxPoolSize = %d, want %d", cfg.MongoDB.MaxPoolSize, 100)
	}
	if cfg.MongoDB.MinPoolSize != 10 {
		t.Errorf("MongoDB.MinPoolSize = %d, want %d", cfg.MongoDB.MinPoolSize, 10)
	}

	// Test Redis config
	if cfg.Redis.URL != "redis://localhost:6379" {
		t.Errorf("Redis.URL = %q, want %q", cfg.Redis.URL, "redis://localhost:6379")
	}
	if cfg.Redis.Password != "secret" {
		t.Errorf("Redis.Password = %q, want %q", cfg.Redis.Password, "secret")
	}
	if cfg.Redis.DB != 0 {
		t.Errorf("Redis.DB = %d, want %d", cfg.Redis.DB, 0)
	}
	if cfg.Redis.PoolSize != 10 {
		t.Errorf("Redis.PoolSize = %d, want %d", cfg.Redis.PoolSize, 10)
	}

	// Test Auth config
	if cfg.Auth.JWT.Algorithm != "RS256" {
		t.Errorf("Auth.JWT.Algorithm = %q, want %q", cfg.Auth.JWT.Algorithm, "RS256")
	}
	if cfg.Auth.JWT.PublicKeyFile != "/etc/keys/public.pem" {
		t.Errorf("Auth.JWT.PublicKeyFile = %q, want %q", cfg.Auth.JWT.PublicKeyFile, "/etc/keys/public.pem")
	}
	if cfg.Auth.JWT.Issuer != "test-issuer" {
		t.Errorf("Auth.JWT.Issuer = %q, want %q", cfg.Auth.JWT.Issuer, "test-issuer")
	}

	// Test Audit config
	if cfg.Audit.LogReads != false {
		t.Errorf("Audit.LogReads = %v, want %v", cfg.Audit.LogReads, false)
	}
	if cfg.Audit.LogWrites != true {
		t.Errorf("Audit.LogWrites = %v, want %v", cfg.Audit.LogWrites, true)
	}
	if cfg.Audit.LogFailed != true {
		t.Errorf("Audit.LogFailed = %v, want %v", cfg.Audit.LogFailed, true)
	}
	if cfg.Audit.IncludeChanges != true {
		t.Errorf("Audit.IncludeChanges = %v, want %v", cfg.Audit.IncludeChanges, true)
	}
	if cfg.Audit.Storage.MongoDB.Enabled != true {
		t.Errorf("Audit.Storage.MongoDB.Enabled = %v, want %v", cfg.Audit.Storage.MongoDB.Enabled, true)
	}
	if cfg.Audit.Storage.MongoDB.Collection != "_pm_audit" {
		t.Errorf("Audit.Storage.MongoDB.Collection = %q, want %q", cfg.Audit.Storage.MongoDB.Collection, "_pm_audit")
	}
	if cfg.Audit.Storage.MongoDB.TTLDays != 90 {
		t.Errorf("Audit.Storage.MongoDB.TTLDays = %d, want %d", cfg.Audit.Storage.MongoDB.TTLDays, 90)
	}
	if cfg.Audit.Storage.Webhook.Enabled != false {
		t.Errorf("Audit.Storage.Webhook.Enabled = %v, want %v", cfg.Audit.Storage.Webhook.Enabled, false)
	}
	if cfg.Audit.Storage.Webhook.BatchSize != 100 {
		t.Errorf("Audit.Storage.Webhook.BatchSize = %d, want %d", cfg.Audit.Storage.Webhook.BatchSize, 100)
	}

	// Test Cache config
	if cfg.Cache.PolicyTTLSeconds != 60 {
		t.Errorf("Cache.PolicyTTLSeconds = %d, want %d", cfg.Cache.PolicyTTLSeconds, 60)
	}
	if cfg.Cache.HierarchyTTLSeconds != 300 {
		t.Errorf("Cache.HierarchyTTLSeconds = %d, want %d", cfg.Cache.HierarchyTTLSeconds, 300)
	}

	// Test Versioning config
	if cfg.Versioning.CleanupIntervalHours != 24 {
		t.Errorf("Versioning.CleanupIntervalHours = %d, want %d", cfg.Versioning.CleanupIntervalHours, 24)
	}
	if cfg.Versioning.Archive.BatchSize != 1000 {
		t.Errorf("Versioning.Archive.BatchSize = %d, want %d", cfg.Versioning.Archive.BatchSize, 1000)
	}

	// Test Scalability config
	if cfg.Scalability.MaxConcurrentRequests != 10000 {
		t.Errorf("Scalability.MaxConcurrentRequests = %d, want %d", cfg.Scalability.MaxConcurrentRequests, 10000)
	}
	if cfg.Scalability.MaxBatchSize != 1000 {
		t.Errorf("Scalability.MaxBatchSize = %d, want %d", cfg.Scalability.MaxBatchSize, 1000)
	}
}

func TestEnvironmentVariableSubstitution(t *testing.T) {
	// Create a mock environment resolver
	mockEnv := map[string]string{
		"MONGO_URI":               "mongodb://prod:27017",
		"MONGO_DATABASE":          "production",
		"REDIS_URL":               "redis://prod-redis:6379",
		"REDIS_PASSWORD":          "supersecret",
		"JWT_PUBLIC_KEY_FILE":     "/prod/keys/public.pem",
		"JWT_ISSUER":              "prod-issuer",
		"AUDIT_WEBHOOK_URL":       "https://audit.prod.com/webhook",
		"AUDIT_WEBHOOK_TOKEN":     "prod-token-123",
		"VERSION_ARCHIVE_WEBHOOK": "https://archive.prod.com",
	}

	getEnv := func(key string) string {
		return mockEnv[key]
	}

	cfg, err := LoadServerConfigFromBytesWithEnvFunc([]byte(testConfigWithEnvVars), getEnv)
	if err != nil {
		t.Fatalf("LoadServerConfigFromBytesWithEnvFunc failed: %v", err)
	}

	// Verify environment variable substitution
	if cfg.MongoDB.URI != "mongodb://prod:27017" {
		t.Errorf("MongoDB.URI = %q, want %q", cfg.MongoDB.URI, "mongodb://prod:27017")
	}
	if cfg.MongoDB.Database != "production" {
		t.Errorf("MongoDB.Database = %q, want %q", cfg.MongoDB.Database, "production")
	}
	if cfg.Redis.URL != "redis://prod-redis:6379" {
		t.Errorf("Redis.URL = %q, want %q", cfg.Redis.URL, "redis://prod-redis:6379")
	}
	if cfg.Redis.Password != "supersecret" {
		t.Errorf("Redis.Password = %q, want %q", cfg.Redis.Password, "supersecret")
	}
	if cfg.Auth.JWT.PublicKeyFile != "/prod/keys/public.pem" {
		t.Errorf("Auth.JWT.PublicKeyFile = %q, want %q", cfg.Auth.JWT.PublicKeyFile, "/prod/keys/public.pem")
	}
	if cfg.Auth.JWT.Issuer != "prod-issuer" {
		t.Errorf("Auth.JWT.Issuer = %q, want %q", cfg.Auth.JWT.Issuer, "prod-issuer")
	}
	if cfg.Audit.Storage.Webhook.URL != "https://audit.prod.com/webhook" {
		t.Errorf("Audit.Storage.Webhook.URL = %q, want %q", cfg.Audit.Storage.Webhook.URL, "https://audit.prod.com/webhook")
	}
	if cfg.Versioning.Archive.Webhook != "https://archive.prod.com" {
		t.Errorf("Versioning.Archive.Webhook = %q, want %q", cfg.Versioning.Archive.Webhook, "https://archive.prod.com")
	}

	// Verify header substitution (nested in map)
	expectedAuthHeader := "Bearer prod-token-123"
	if cfg.Audit.Storage.Webhook.Headers["Authorization"] != expectedAuthHeader {
		t.Errorf("Audit.Storage.Webhook.Headers[Authorization] = %q, want %q",
			cfg.Audit.Storage.Webhook.Headers["Authorization"], expectedAuthHeader)
	}
}

func TestEnvironmentVariableSubstitutionWithMissingVars(t *testing.T) {
	// Create a mock environment resolver that returns empty for missing vars
	getEnv := func(key string) string {
		return "" // All variables missing
	}

	cfg, err := LoadServerConfigFromBytesWithEnvFunc([]byte(testConfigWithEnvVars), getEnv)
	if err != nil {
		t.Fatalf("LoadServerConfigFromBytesWithEnvFunc failed: %v", err)
	}

	// Missing env vars should result in empty strings
	if cfg.MongoDB.URI != "" {
		t.Errorf("MongoDB.URI = %q, want empty string", cfg.MongoDB.URI)
	}
	if cfg.Redis.Password != "" {
		t.Errorf("Redis.Password = %q, want empty string", cfg.Redis.Password)
	}
}

func TestDefaults(t *testing.T) {
	cfg, err := LoadServerConfigFromBytes([]byte(minimalConfigYAML))
	if err != nil {
		t.Fatalf("LoadServerConfigFromBytes failed: %v", err)
	}

	// Server defaults
	if cfg.Server.Host != "0.0.0.0" {
		t.Errorf("Default Server.Host = %q, want %q", cfg.Server.Host, "0.0.0.0")
	}
	if cfg.Server.Port != 8080 {
		t.Errorf("Default Server.Port = %d, want %d", cfg.Server.Port, 8080)
	}
	if cfg.Server.ReadTimeout != 30*time.Second {
		t.Errorf("Default Server.ReadTimeout = %v, want %v", cfg.Server.ReadTimeout, 30*time.Second)
	}
	if cfg.Server.WriteTimeout != 30*time.Second {
		t.Errorf("Default Server.WriteTimeout = %v, want %v", cfg.Server.WriteTimeout, 30*time.Second)
	}

	// MongoDB defaults
	if cfg.MongoDB.MaxPoolSize != 100 {
		t.Errorf("Default MongoDB.MaxPoolSize = %d, want %d", cfg.MongoDB.MaxPoolSize, 100)
	}
	if cfg.MongoDB.MinPoolSize != 10 {
		t.Errorf("Default MongoDB.MinPoolSize = %d, want %d", cfg.MongoDB.MinPoolSize, 10)
	}

	// Redis defaults
	if cfg.Redis.PoolSize != 10 {
		t.Errorf("Default Redis.PoolSize = %d, want %d", cfg.Redis.PoolSize, 10)
	}

	// Auth defaults
	if cfg.Auth.JWT.Algorithm != "RS256" {
		t.Errorf("Default Auth.JWT.Algorithm = %q, want %q", cfg.Auth.JWT.Algorithm, "RS256")
	}

	// Audit defaults
	if cfg.Audit.Storage.MongoDB.Collection != "_pm_audit" {
		t.Errorf("Default Audit.Storage.MongoDB.Collection = %q, want %q", cfg.Audit.Storage.MongoDB.Collection, "_pm_audit")
	}
	if cfg.Audit.Storage.MongoDB.TTLDays != 90 {
		t.Errorf("Default Audit.Storage.MongoDB.TTLDays = %d, want %d", cfg.Audit.Storage.MongoDB.TTLDays, 90)
	}

	// Cache defaults
	if cfg.Cache.PolicyTTLSeconds != 60 {
		t.Errorf("Default Cache.PolicyTTLSeconds = %d, want %d", cfg.Cache.PolicyTTLSeconds, 60)
	}
	if cfg.Cache.HierarchyTTLSeconds != 300 {
		t.Errorf("Default Cache.HierarchyTTLSeconds = %d, want %d", cfg.Cache.HierarchyTTLSeconds, 300)
	}

	// Scalability defaults
	if cfg.Scalability.MaxConcurrentRequests != 10000 {
		t.Errorf("Default Scalability.MaxConcurrentRequests = %d, want %d", cfg.Scalability.MaxConcurrentRequests, 10000)
	}
	if cfg.Scalability.MaxBatchSize != 1000 {
		t.Errorf("Default Scalability.MaxBatchSize = %d, want %d", cfg.Scalability.MaxBatchSize, 1000)
	}
}

func TestDurationParsing(t *testing.T) {
	tests := []struct {
		name      string
		yaml      string
		wantRead  time.Duration
		wantWrite time.Duration
		wantErr   bool
	}{
		{
			name: "seconds",
			yaml: `
mongodb:
  uri: "mongodb://localhost:27017"
  database: "test"
redis:
  url: "redis://localhost:6379"
server:
  read_timeout: 30s
  write_timeout: 60s
`,
			wantRead:  30 * time.Second,
			wantWrite: 60 * time.Second,
			wantErr:   false,
		},
		{
			name: "minutes",
			yaml: `
mongodb:
  uri: "mongodb://localhost:27017"
  database: "test"
redis:
  url: "redis://localhost:6379"
server:
  read_timeout: 1m
  write_timeout: 2m
`,
			wantRead:  1 * time.Minute,
			wantWrite: 2 * time.Minute,
			wantErr:   false,
		},
		{
			name: "mixed",
			yaml: `
mongodb:
  uri: "mongodb://localhost:27017"
  database: "test"
redis:
  url: "redis://localhost:6379"
server:
  read_timeout: 1m30s
  write_timeout: 2h
`,
			wantRead:  90 * time.Second,
			wantWrite: 2 * time.Hour,
			wantErr:   false,
		},
		{
			name: "milliseconds",
			yaml: `
mongodb:
  uri: "mongodb://localhost:27017"
  database: "test"
redis:
  url: "redis://localhost:6379"
server:
  read_timeout: 500ms
  write_timeout: 1500ms
`,
			wantRead:  500 * time.Millisecond,
			wantWrite: 1500 * time.Millisecond,
			wantErr:   false,
		},
		{
			name: "invalid duration",
			yaml: `
mongodb:
  uri: "mongodb://localhost:27017"
  database: "test"
redis:
  url: "redis://localhost:6379"
server:
  read_timeout: invalid
  write_timeout: 30s
`,
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg, err := LoadServerConfigFromBytes([]byte(tt.yaml))
			if tt.wantErr {
				if err == nil {
					t.Errorf("expected error but got none")
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if cfg.Server.ReadTimeout != tt.wantRead {
				t.Errorf("ReadTimeout = %v, want %v", cfg.Server.ReadTimeout, tt.wantRead)
			}
			if cfg.Server.WriteTimeout != tt.wantWrite {
				t.Errorf("WriteTimeout = %v, want %v", cfg.Server.WriteTimeout, tt.wantWrite)
			}
		})
	}
}

func TestLoadServerConfigFromFile(t *testing.T) {
	// Create a temporary config file
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "server.yml")

	if err := os.WriteFile(configPath, []byte(testConfigYAML), 0644); err != nil {
		t.Fatalf("failed to write temp config: %v", err)
	}

	cfg, err := LoadServerConfig(configPath)
	if err != nil {
		t.Fatalf("LoadServerConfig failed: %v", err)
	}

	if cfg.Server.Port != 8080 {
		t.Errorf("Server.Port = %d, want %d", cfg.Server.Port, 8080)
	}
	if cfg.MongoDB.Database != "testdb" {
		t.Errorf("MongoDB.Database = %q, want %q", cfg.MongoDB.Database, "testdb")
	}
}

func TestLoadServerConfigFileNotFound(t *testing.T) {
	_, err := LoadServerConfig("/nonexistent/path/config.yml")
	if err == nil {
		t.Error("expected error for nonexistent file")
	}
}

func TestLoadServerConfigInvalidYAML(t *testing.T) {
	invalidYAML := `
version: "1.0"
server:
  port: not_a_number
  host: [invalid, yaml, structure
`
	_, err := LoadServerConfigFromBytes([]byte(invalidYAML))
	if err == nil {
		t.Error("expected error for invalid YAML")
	}
}

func TestValidate(t *testing.T) {
	tests := []struct {
		name    string
		yaml    string
		wantErr bool
		errMsg  string
	}{
		{
			name:    "valid config",
			yaml:    testConfigYAML,
			wantErr: false,
		},
		{
			name: "missing mongodb uri",
			yaml: `
version: "1.0"
mongodb:
  database: "test"
redis:
  url: "redis://localhost:6379"
`,
			wantErr: true,
			errMsg:  "mongodb.uri is required",
		},
		{
			name: "missing mongodb database",
			yaml: `
version: "1.0"
mongodb:
  uri: "mongodb://localhost:27017"
redis:
  url: "redis://localhost:6379"
`,
			wantErr: true,
			errMsg:  "mongodb.database is required",
		},
		{
			name: "missing redis url",
			yaml: `
version: "1.0"
mongodb:
  uri: "mongodb://localhost:27017"
  database: "test"
`,
			wantErr: true,
			errMsg:  "redis.url is required",
		},
		{
			name: "invalid port",
			yaml: `
version: "1.0"
server:
  port: 70000
mongodb:
  uri: "mongodb://localhost:27017"
  database: "test"
redis:
  url: "redis://localhost:6379"
`,
			wantErr: true,
			errMsg:  "invalid server port",
		},
		{
			name: "invalid jwt algorithm",
			yaml: `
version: "1.0"
mongodb:
  uri: "mongodb://localhost:27017"
  database: "test"
redis:
  url: "redis://localhost:6379"
auth:
  jwt:
    algorithm: INVALID
`,
			wantErr: true,
			errMsg:  "invalid jwt algorithm",
		},
		{
			name: "webhook enabled but no url",
			yaml: `
version: "1.0"
mongodb:
  uri: "mongodb://localhost:27017"
  database: "test"
redis:
  url: "redis://localhost:6379"
audit:
  storage:
    webhook:
      enabled: true
`,
			wantErr: true,
			errMsg:  "audit.storage.webhook.url is required when webhook is enabled",
		},
		{
			name: "max_pool_size less than min_pool_size",
			yaml: `
version: "1.0"
mongodb:
  uri: "mongodb://localhost:27017"
  database: "test"
  max_pool_size: 5
  min_pool_size: 10
redis:
  url: "redis://localhost:6379"
`,
			wantErr: true,
			errMsg:  "mongodb.max_pool_size must be >= min_pool_size",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg, err := LoadServerConfigFromBytes([]byte(tt.yaml))
			if err != nil {
				t.Fatalf("failed to load config: %v", err)
			}

			err = cfg.Validate()
			if tt.wantErr {
				if err == nil {
					t.Errorf("expected validation error containing %q", tt.errMsg)
					return
				}
				if tt.errMsg != "" && !containsString(err.Error(), tt.errMsg) {
					t.Errorf("error %q does not contain %q", err.Error(), tt.errMsg)
				}
			} else {
				if err != nil {
					t.Errorf("unexpected validation error: %v", err)
				}
			}
		})
	}
}

func TestHelperMethods(t *testing.T) {
	cfg, err := LoadServerConfigFromBytes([]byte(testConfigYAML))
	if err != nil {
		t.Fatalf("LoadServerConfigFromBytes failed: %v", err)
	}

	// Test GetCacheTTL
	if ttl := cfg.GetCacheTTL("policy"); ttl != 60*time.Second {
		t.Errorf("GetCacheTTL(policy) = %v, want %v", ttl, 60*time.Second)
	}
	if ttl := cfg.GetCacheTTL("hierarchy"); ttl != 300*time.Second {
		t.Errorf("GetCacheTTL(hierarchy) = %v, want %v", ttl, 300*time.Second)
	}
	if ttl := cfg.GetCacheTTL("schema"); ttl != 60*time.Second {
		t.Errorf("GetCacheTTL(schema) = %v, want %v", ttl, 60*time.Second)
	}
	if ttl := cfg.GetCacheTTL("unknown"); ttl != 60*time.Second {
		t.Errorf("GetCacheTTL(unknown) = %v, want %v (default)", ttl, 60*time.Second)
	}

	// Test GetCleanupInterval
	if interval := cfg.GetCleanupInterval(); interval != 24*time.Hour {
		t.Errorf("GetCleanupInterval() = %v, want %v", interval, 24*time.Hour)
	}

	// Test GetWebhookFlushInterval
	if interval := cfg.GetWebhookFlushInterval(); interval != 5*time.Second {
		t.Errorf("GetWebhookFlushInterval() = %v, want %v", interval, 5*time.Second)
	}

	// Test GetArchiveTimeout
	if timeout := cfg.GetArchiveTimeout(); timeout != 30*time.Second {
		t.Errorf("GetArchiveTimeout() = %v, want %v", timeout, 30*time.Second)
	}
}

func TestString(t *testing.T) {
	cfg, err := LoadServerConfigFromBytes([]byte(testConfigYAML))
	if err != nil {
		t.Fatalf("LoadServerConfigFromBytes failed: %v", err)
	}

	str := cfg.String()
	if str == "" {
		t.Error("String() returned empty string")
	}
	if !containsString(str, "version=1.0") {
		t.Errorf("String() = %q, should contain version", str)
	}
	if !containsString(str, "8080") {
		t.Errorf("String() = %q, should contain port", str)
	}
}

func TestMaskConnectionString(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{
			input:    "",
			expected: "<empty>",
		},
		{
			input:    "mongodb://user:password@localhost:27017",
			expected: "mongodb://user:****@localhost:27017",
		},
		{
			input:    "redis://:mypassword@localhost:6379",
			expected: "redis://:****@localhost:6379",
		},
		{
			input:    "simple-string",
			expected: "simple-string",
		},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			result := maskConnectionString(tt.input)
			if result != tt.expected {
				t.Errorf("maskConnectionString(%q) = %q, want %q", tt.input, result, tt.expected)
			}
		})
	}
}

func TestSubstituteEnvVarsWithFunc(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		env      map[string]string
		expected string
	}{
		{
			name:  "single variable",
			input: "uri: ${ENV.DB_URI}",
			env: map[string]string{
				"DB_URI": "mongodb://localhost",
			},
			expected: "uri: mongodb://localhost",
		},
		{
			name:  "multiple variables",
			input: "uri: ${ENV.HOST}:${ENV.PORT}",
			env: map[string]string{
				"HOST": "localhost",
				"PORT": "27017",
			},
			expected: "uri: localhost:27017",
		},
		{
			name:     "missing variable",
			input:    "uri: ${ENV.MISSING}",
			env:      map[string]string{},
			expected: "uri: ",
		},
		{
			name:     "no variables",
			input:    "uri: mongodb://localhost:27017",
			env:      map[string]string{},
			expected: "uri: mongodb://localhost:27017",
		},
		{
			name:  "variable with underscores",
			input: "key: ${ENV.MY_LONG_VAR_NAME}",
			env: map[string]string{
				"MY_LONG_VAR_NAME": "value123",
			},
			expected: "key: value123",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			getEnv := func(key string) string {
				return tt.env[key]
			}
			result := substituteEnvVarsWithFunc(tt.input, getEnv)
			if result != tt.expected {
				t.Errorf("substituteEnvVarsWithFunc(%q) = %q, want %q", tt.input, result, tt.expected)
			}
		})
	}
}

func TestParseDurationString(t *testing.T) {
	tests := []struct {
		input    string
		expected time.Duration
		wantErr  bool
	}{
		{"", 0, false},
		{"30s", 30 * time.Second, false},
		{"1m", time.Minute, false},
		{"1h", time.Hour, false},
		{"500ms", 500 * time.Millisecond, false},
		{"invalid", 0, true},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			result, err := ParseDurationString(tt.input)
			if tt.wantErr {
				if err == nil {
					t.Errorf("expected error for input %q", tt.input)
				}
				return
			}
			if err != nil {
				t.Errorf("unexpected error for input %q: %v", tt.input, err)
				return
			}
			if result != tt.expected {
				t.Errorf("ParseDurationString(%q) = %v, want %v", tt.input, result, tt.expected)
			}
		})
	}
}

func TestParseIntWithDefault(t *testing.T) {
	tests := []struct {
		input      string
		defaultVal int
		expected   int
	}{
		{"", 42, 42},
		{"100", 42, 100},
		{"invalid", 42, 42},
		{"0", 42, 0},
		{"-5", 42, -5},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			result := ParseIntWithDefault(tt.input, tt.defaultVal)
			if result != tt.expected {
				t.Errorf("ParseIntWithDefault(%q, %d) = %d, want %d", tt.input, tt.defaultVal, result, tt.expected)
			}
		})
	}
}

func TestLoadServerConfigWithEnvFunc(t *testing.T) {
	// Create a temporary config file with env vars
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "server.yml")

	if err := os.WriteFile(configPath, []byte(testConfigWithEnvVars), 0644); err != nil {
		t.Fatalf("failed to write temp config: %v", err)
	}

	mockEnv := map[string]string{
		"MONGO_URI":               "mongodb://test:27017",
		"MONGO_DATABASE":          "testdb",
		"REDIS_URL":               "redis://test:6379",
		"REDIS_PASSWORD":          "testpwd",
		"JWT_PUBLIC_KEY_FILE":     "/test/key.pem",
		"JWT_ISSUER":              "test-issuer",
		"AUDIT_WEBHOOK_URL":       "https://test.com",
		"AUDIT_WEBHOOK_TOKEN":     "test-token",
		"VERSION_ARCHIVE_WEBHOOK": "https://archive.test.com",
	}

	getEnv := func(key string) string {
		return mockEnv[key]
	}

	cfg, err := LoadServerConfigWithEnvFunc(configPath, getEnv)
	if err != nil {
		t.Fatalf("LoadServerConfigWithEnvFunc failed: %v", err)
	}

	if cfg.MongoDB.URI != "mongodb://test:27017" {
		t.Errorf("MongoDB.URI = %q, want %q", cfg.MongoDB.URI, "mongodb://test:27017")
	}
}

// Helper function to check if a string contains a substring
func containsString(s, substr string) bool {
	return len(s) >= len(substr) && (s == substr || len(substr) == 0 ||
		(len(s) > 0 && len(substr) > 0 && findSubstring(s, substr)))
}

func findSubstring(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}
