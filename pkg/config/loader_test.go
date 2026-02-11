package config

import (
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// Test helper to create a temporary config directory with all required files.
func createTestConfigDir(t *testing.T) string {
	t.Helper()

	dir := t.TempDir()

	// Create server.yml
	serverContent := `
version: "1.0"
server:
  host: "0.0.0.0"
  port: 8080
  read_timeout: "30s"
  write_timeout: "30s"
mongodb:
  uri: "mongodb://localhost:27017"
  database: "test_db"
  max_pool_size: 100
  min_pool_size: 10
redis:
  url: "redis://localhost:6379"
  password: ""
  db: 0
  pool_size: 10
auth:
  jwt:
    algorithm: "RS256"
    public_key_file: "/path/to/key"
    issuer: "test"
audit:
  log_reads: false
  log_writes: true
  log_failed: true
  include_changes: true
  storage:
    mongodb:
      enabled: true
      collection: "_pm_audit"
      ttl_days: 90
    webhook:
      enabled: false
cache:
  policy_ttl_seconds: 60
  hierarchy_ttl_seconds: 300
  schema_ttl_seconds: 60
versioning:
  cleanup_interval_hours: 24
  archive:
    enabled: false
scalability:
  max_concurrent_requests: 10000
  max_batch_size: 1000
`
	if err := os.WriteFile(filepath.Join(dir, "server.yml"), []byte(serverContent), 0644); err != nil {
		t.Fatalf("failed to write server.yml: %v", err)
	}

	// Create schema.yml
	schemaContent := `
version: "1.0"
settings:
  default_tenant_field: "tenant_id"
  default_owner_field: "owner_id"
  auto_timestamps: true
  id_type: "objectId"
collections:
  users:
    fields:
      name:
        type: string
        required: true
      email:
        type: string
        required: true
        format: email
    access:
      tenant_field: "tenant_id"
      owner_field: "user_id"
`
	if err := os.WriteFile(filepath.Join(dir, "schema.yml"), []byte(schemaContent), 0644); err != nil {
		t.Fatalf("failed to write schema.yml: %v", err)
	}

	// Create policy.yml
	policyContent := `
version: "1.0"
roles:
  admin:
    description: "Administrator with full access"
  user:
    description: "Regular user"
policies:
  users:
    admin:
      actions:
        - create
        - read
        - update
        - delete
    user:
      actions:
        - read
        - update
      when: "user.id == doc.owner_id"
defaults:
  deny_all: true
  audit_log: true
`
	if err := os.WriteFile(filepath.Join(dir, "policy.yml"), []byte(policyContent), 0644); err != nil {
		t.Fatalf("failed to write policy.yml: %v", err)
	}

	return dir
}

// createTestConfigDirWithHooks creates a test directory with hooks config included.
func createTestConfigDirWithHooks(t *testing.T) string {
	t.Helper()

	dir := createTestConfigDir(t)

	// Create hooks.yml
	hooksContent := `
version: "1.0"
hooks:
  users:
    pre_create:
      - action: set_field
        field: created_at
        value: "$now"
      - action: transform
        field: email
        transform: lowercase
    post_create:
      - action: http
        method: POST
        url: "http://example.com/webhook"
        async: true
        on_error: log
`
	if err := os.WriteFile(filepath.Join(dir, "hooks.yml"), []byte(hooksContent), 0644); err != nil {
		t.Fatalf("failed to write hooks.yml: %v", err)
	}

	return dir
}

func TestLoadConfigDir(t *testing.T) {
	dir := createTestConfigDir(t)

	cfg, err := LoadConfigDir(dir)
	if err != nil {
		t.Fatalf("LoadConfigDir failed: %v", err)
	}

	// Verify server config
	if cfg.Server == nil {
		t.Fatal("expected Server config to be loaded")
	}
	if cfg.Server.Server.Port != 8080 {
		t.Errorf("expected port 8080, got %d", cfg.Server.Server.Port)
	}

	// Verify schema config
	if cfg.Schema == nil {
		t.Fatal("expected Schema config to be loaded")
	}
	if _, ok := cfg.Schema.Collections["users"]; !ok {
		t.Error("expected 'users' collection in schema")
	}

	// Verify policy config
	if cfg.Policy == nil {
		t.Fatal("expected Policy config to be loaded")
	}
	if _, ok := cfg.Policy.Roles["admin"]; !ok {
		t.Error("expected 'admin' role in policy")
	}

	// Hooks should be nil since we didn't create hooks.yml
	if cfg.Hooks != nil {
		t.Error("expected Hooks config to be nil when hooks.yml doesn't exist")
	}
}

func TestLoadConfigDirWithHooks(t *testing.T) {
	dir := createTestConfigDirWithHooks(t)

	cfg, err := LoadConfigDir(dir)
	if err != nil {
		t.Fatalf("LoadConfigDir failed: %v", err)
	}

	// Verify hooks config
	if cfg.Hooks == nil {
		t.Fatal("expected Hooks config to be loaded")
	}
	if hooks := cfg.Hooks.GetCollectionHooks("users"); hooks == nil {
		t.Error("expected hooks for 'users' collection")
	}
}

func TestLoadConfigs(t *testing.T) {
	dir := createTestConfigDirWithHooks(t)

	serverPath := filepath.Join(dir, "server.yml")
	schemaPath := filepath.Join(dir, "schema.yml")
	policyPath := filepath.Join(dir, "policy.yml")
	hooksPath := filepath.Join(dir, "hooks.yml")

	cfg, err := LoadConfigs(serverPath, schemaPath, policyPath, hooksPath)
	if err != nil {
		t.Fatalf("LoadConfigs failed: %v", err)
	}

	if cfg.Server == nil || cfg.Schema == nil || cfg.Policy == nil || cfg.Hooks == nil {
		t.Error("expected all configs to be loaded")
	}
}

func TestLoadConfigsWithEmptyHooksPath(t *testing.T) {
	dir := createTestConfigDir(t)

	serverPath := filepath.Join(dir, "server.yml")
	schemaPath := filepath.Join(dir, "schema.yml")
	policyPath := filepath.Join(dir, "policy.yml")

	cfg, err := LoadConfigs(serverPath, schemaPath, policyPath, "")
	if err != nil {
		t.Fatalf("LoadConfigs failed: %v", err)
	}

	if cfg.Hooks != nil {
		t.Error("expected Hooks to be nil when path is empty")
	}
}

func TestLoadConfigsMissingRequiredFile(t *testing.T) {
	dir := t.TempDir()

	// Only create server.yml, skip others
	serverContent := `
version: "1.0"
server:
  host: "0.0.0.0"
  port: 8080
mongodb:
  uri: "mongodb://localhost:27017"
  database: "test"
redis:
  url: "redis://localhost:6379"
`
	if err := os.WriteFile(filepath.Join(dir, "server.yml"), []byte(serverContent), 0644); err != nil {
		t.Fatalf("failed to write server.yml: %v", err)
	}

	_, err := LoadConfigDir(dir)
	if err == nil {
		t.Fatal("expected error when required config files are missing")
	}
}

func TestLoadConfigsInvalidYAML(t *testing.T) {
	dir := createTestConfigDir(t)

	// Overwrite server.yml with invalid YAML
	invalidYAML := `
version: "1.0"
server:
  port: invalid: yaml
`
	if err := os.WriteFile(filepath.Join(dir, "server.yml"), []byte(invalidYAML), 0644); err != nil {
		t.Fatalf("failed to write invalid server.yml: %v", err)
	}

	_, err := LoadConfigDir(dir)
	if err == nil {
		t.Fatal("expected error for invalid YAML")
	}
}

func TestNewConfigWatcher(t *testing.T) {
	dir := createTestConfigDir(t)

	watcher, err := NewConfigWatcher(dir)
	if err != nil {
		t.Fatalf("NewConfigWatcher failed: %v", err)
	}
	defer watcher.Stop()

	cfg := watcher.GetConfig()
	if cfg == nil {
		t.Fatal("expected GetConfig to return non-nil config")
	}

	if cfg.Server.Server.Port != 8080 {
		t.Errorf("expected port 8080, got %d", cfg.Server.Server.Port)
	}
}

func TestConfigWatcherWithOptions(t *testing.T) {
	dir := createTestConfigDir(t)

	var changeCalled atomic.Bool
	var errorCalled atomic.Bool

	watcher, err := NewConfigWatcher(dir,
		WithOnChange(func(cfg *UnifiedConfig) {
			changeCalled.Store(true)
		}),
		WithOnError(func(err error) {
			errorCalled.Store(true)
		}),
		WithDebounceDuration(50*time.Millisecond),
	)
	if err != nil {
		t.Fatalf("NewConfigWatcher failed: %v", err)
	}
	defer watcher.Stop()

	// Verify options were applied
	if watcher.debounceDuration != 50*time.Millisecond {
		t.Errorf("expected debounce duration 50ms, got %v", watcher.debounceDuration)
	}
}

func TestConfigWatcherGetConfigThreadSafe(t *testing.T) {
	dir := createTestConfigDir(t)

	watcher, err := NewConfigWatcher(dir)
	if err != nil {
		t.Fatalf("NewConfigWatcher failed: %v", err)
	}
	defer watcher.Stop()

	// Start watcher
	if err := watcher.Start(); err != nil {
		t.Fatalf("Start failed: %v", err)
	}

	// Concurrent reads should be safe
	var wg sync.WaitGroup
	for i := 0; i < 100; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			cfg := watcher.GetConfig()
			if cfg == nil {
				t.Error("GetConfig returned nil")
			}
		}()
	}
	wg.Wait()
}

func TestConfigWatcherReload(t *testing.T) {
	dir := createTestConfigDir(t)

	watcher, err := NewConfigWatcher(dir)
	if err != nil {
		t.Fatalf("NewConfigWatcher failed: %v", err)
	}
	defer watcher.Stop()

	// Get initial config
	cfg1 := watcher.GetConfig()
	initialPort := cfg1.Server.Server.Port

	// Modify server.yml
	newServerContent := `
version: "1.0"
server:
  host: "0.0.0.0"
  port: 9090
  read_timeout: "30s"
  write_timeout: "30s"
mongodb:
  uri: "mongodb://localhost:27017"
  database: "test_db"
redis:
  url: "redis://localhost:6379"
`
	if err := os.WriteFile(filepath.Join(dir, "server.yml"), []byte(newServerContent), 0644); err != nil {
		t.Fatalf("failed to update server.yml: %v", err)
	}

	// Force reload
	if err := watcher.Reload(); err != nil {
		t.Fatalf("Reload failed: %v", err)
	}

	// Verify config was reloaded
	cfg2 := watcher.GetConfig()
	if cfg2.Server.Server.Port == initialPort {
		t.Error("expected port to change after reload")
	}
	if cfg2.Server.Server.Port != 9090 {
		t.Errorf("expected port 9090, got %d", cfg2.Server.Server.Port)
	}
}

func TestConfigWatcherHotReload(t *testing.T) {
	dir := createTestConfigDir(t)

	var reloadCount atomic.Int32
	var lastConfig atomic.Value

	watcher, err := NewConfigWatcher(dir,
		WithOnChange(func(cfg *UnifiedConfig) {
			reloadCount.Add(1)
			lastConfig.Store(cfg)
		}),
		WithDebounceDuration(50*time.Millisecond),
	)
	if err != nil {
		t.Fatalf("NewConfigWatcher failed: %v", err)
	}
	defer watcher.Stop()

	// Start watcher
	if err := watcher.Start(); err != nil {
		t.Fatalf("Start failed: %v", err)
	}

	// Modify server.yml
	newServerContent := `
version: "1.0"
server:
  host: "0.0.0.0"
  port: 9999
  read_timeout: "30s"
  write_timeout: "30s"
mongodb:
  uri: "mongodb://localhost:27017"
  database: "test_db"
redis:
  url: "redis://localhost:6379"
`
	if err := os.WriteFile(filepath.Join(dir, "server.yml"), []byte(newServerContent), 0644); err != nil {
		t.Fatalf("failed to update server.yml: %v", err)
	}

	// Wait for debounce + reload
	time.Sleep(200 * time.Millisecond)

	// Check if reload happened
	if reloadCount.Load() == 0 {
		t.Error("expected at least one reload after file change")
	}

	// Verify the new config
	cfg := watcher.GetConfig()
	if cfg.Server.Server.Port != 9999 {
		t.Errorf("expected port 9999, got %d", cfg.Server.Server.Port)
	}
}

func TestConfigWatcherDebounce(t *testing.T) {
	dir := createTestConfigDir(t)

	var reloadCount atomic.Int32

	watcher, err := NewConfigWatcher(dir,
		WithOnChange(func(cfg *UnifiedConfig) {
			reloadCount.Add(1)
		}),
		WithDebounceDuration(100*time.Millisecond),
	)
	if err != nil {
		t.Fatalf("NewConfigWatcher failed: %v", err)
	}
	defer watcher.Stop()

	// Start watcher
	if err := watcher.Start(); err != nil {
		t.Fatalf("Start failed: %v", err)
	}

	// Rapidly modify files multiple times
	for i := 0; i < 5; i++ {
		content := []byte(`
version: "1.0"
server:
  host: "0.0.0.0"
  port: ` + string(rune('0'+i)) + `080
  read_timeout: "30s"
  write_timeout: "30s"
mongodb:
  uri: "mongodb://localhost:27017"
  database: "test_db"
redis:
  url: "redis://localhost:6379"
`)
		if err := os.WriteFile(filepath.Join(dir, "server.yml"), content, 0644); err != nil {
			t.Fatalf("failed to update server.yml: %v", err)
		}
		time.Sleep(20 * time.Millisecond) // Less than debounce duration
	}

	// Wait for debounce + reload
	time.Sleep(200 * time.Millisecond)

	// Should have only reloaded once due to debouncing
	count := reloadCount.Load()
	if count > 2 { // Allow for some variance
		t.Errorf("expected debouncing to reduce reload count, got %d reloads", count)
	}
}

func TestConfigWatcherReloadError(t *testing.T) {
	dir := createTestConfigDir(t)

	var errorReceived atomic.Bool
	var lastError atomic.Value

	watcher, err := NewConfigWatcher(dir,
		WithOnError(func(err error) {
			errorReceived.Store(true)
			lastError.Store(err)
		}),
		WithDebounceDuration(50*time.Millisecond),
	)
	if err != nil {
		t.Fatalf("NewConfigWatcher failed: %v", err)
	}
	defer watcher.Stop()

	// Start watcher
	if err := watcher.Start(); err != nil {
		t.Fatalf("Start failed: %v", err)
	}

	// Get initial port
	initialPort := watcher.GetConfig().Server.Server.Port

	// Write invalid YAML
	if err := os.WriteFile(filepath.Join(dir, "server.yml"), []byte("invalid: yaml: content:"), 0644); err != nil {
		t.Fatalf("failed to write invalid server.yml: %v", err)
	}

	// Wait for debounce + reload attempt
	time.Sleep(200 * time.Millisecond)

	// Verify error callback was called
	if !errorReceived.Load() {
		t.Error("expected error callback to be called")
	}

	// Verify old config is preserved
	cfg := watcher.GetConfig()
	if cfg.Server.Server.Port != initialPort {
		t.Error("expected old config to be preserved after reload error")
	}
}

func TestConfigWatcherStop(t *testing.T) {
	dir := createTestConfigDir(t)

	watcher, err := NewConfigWatcher(dir)
	if err != nil {
		t.Fatalf("NewConfigWatcher failed: %v", err)
	}

	if err := watcher.Start(); err != nil {
		t.Fatalf("Start failed: %v", err)
	}

	// Stop should not hang
	done := make(chan struct{})
	go func() {
		watcher.Stop()
		close(done)
	}()

	select {
	case <-done:
		// Success
	case <-time.After(2 * time.Second):
		t.Fatal("Stop() timed out")
	}
}

func TestValidateConfigs(t *testing.T) {
	dir := createTestConfigDir(t)

	serverPath := filepath.Join(dir, "server.yml")
	schemaPath := filepath.Join(dir, "schema.yml")
	policyPath := filepath.Join(dir, "policy.yml")
	hooksPath := filepath.Join(dir, "hooks.yml") // Doesn't exist, which is OK

	err := ValidateConfigs(serverPath, schemaPath, policyPath, hooksPath)
	if err != nil {
		t.Fatalf("ValidateConfigs failed: %v", err)
	}
}

func TestValidateConfigDir(t *testing.T) {
	dir := createTestConfigDir(t)

	err := ValidateConfigDir(dir)
	if err != nil {
		t.Fatalf("ValidateConfigDir failed: %v", err)
	}
}

func TestValidateConfigDirInvalid(t *testing.T) {
	dir := t.TempDir()

	// Create invalid server.yml
	if err := os.WriteFile(filepath.Join(dir, "server.yml"), []byte("invalid: yaml:"), 0644); err != nil {
		t.Fatalf("failed to write server.yml: %v", err)
	}

	err := ValidateConfigDir(dir)
	if err == nil {
		t.Fatal("expected error for invalid config")
	}
}

func TestNewConfigWatcherWithPaths(t *testing.T) {
	dir := createTestConfigDirWithHooks(t)

	serverPath := filepath.Join(dir, "server.yml")
	schemaPath := filepath.Join(dir, "schema.yml")
	policyPath := filepath.Join(dir, "policy.yml")
	hooksPath := filepath.Join(dir, "hooks.yml")

	watcher, err := NewConfigWatcherWithPaths(serverPath, schemaPath, policyPath, hooksPath)
	if err != nil {
		t.Fatalf("NewConfigWatcherWithPaths failed: %v", err)
	}
	defer watcher.Stop()

	cfg := watcher.GetConfig()
	if cfg.Hooks == nil {
		t.Error("expected hooks config to be loaded")
	}
}

func TestIsConfigFile(t *testing.T) {
	dir := createTestConfigDir(t)

	watcher, err := NewConfigWatcher(dir)
	if err != nil {
		t.Fatalf("NewConfigWatcher failed: %v", err)
	}
	defer watcher.Stop()

	tests := []struct {
		path     string
		expected bool
	}{
		{filepath.Join(dir, "server.yml"), true},
		{filepath.Join(dir, "schema.yml"), true},
		{filepath.Join(dir, "policy.yml"), true},
		{filepath.Join(dir, "hooks.yml"), true},
		{filepath.Join(dir, "other.yml"), false},
		{filepath.Join(dir, "server.yaml"), false},
	}

	for _, tt := range tests {
		result := watcher.isConfigFile(tt.path)
		if result != tt.expected {
			t.Errorf("isConfigFile(%q) = %v, expected %v", tt.path, result, tt.expected)
		}
	}
}
