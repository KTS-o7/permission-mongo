// Package config provides configuration parsing and management.
package config

import (
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"github.com/fsnotify/fsnotify"
)

// UnifiedConfig holds all configuration types loaded together.
type UnifiedConfig struct {
	Server *ServerConfigFile
	Schema *SchemaConfig
	Policy *PolicyConfig
	Hooks  *HooksConfig // Optional - may be nil if no hooks.yml exists
}

// Default config file names.
const (
	DefaultServerFile = "server.yml"
	DefaultSchemaFile = "schema.yml"
	DefaultPolicyFile = "policy.yml"
	DefaultHooksFile  = "hooks.yml"
)

// LoadConfigDir loads all configuration files from a directory using default file names.
// Server, Schema, and Policy configs are required. Hooks config is optional.
func LoadConfigDir(dir string) (*UnifiedConfig, error) {
	serverPath := filepath.Join(dir, DefaultServerFile)
	schemaPath := filepath.Join(dir, DefaultSchemaFile)
	policyPath := filepath.Join(dir, DefaultPolicyFile)
	hooksPath := filepath.Join(dir, DefaultHooksFile)

	return LoadConfigs(serverPath, schemaPath, policyPath, hooksPath)
}

// LoadConfigs loads configurations from specific file paths.
// Server, Schema, and Policy configs are required. Hooks config is optional (pass empty string to skip).
func LoadConfigs(serverPath, schemaPath, policyPath, hooksPath string) (*UnifiedConfig, error) {
	cfg := &UnifiedConfig{}
	var errs []error

	// Load required configs
	server, err := LoadServerConfig(serverPath)
	if err != nil {
		errs = append(errs, fmt.Errorf("server config: %w", err))
	} else {
		cfg.Server = server
	}

	schema, err := LoadSchemaConfig(schemaPath)
	if err != nil {
		errs = append(errs, fmt.Errorf("schema config: %w", err))
	} else {
		cfg.Schema = schema
	}

	policy, err := LoadPolicyConfig(policyPath)
	if err != nil {
		errs = append(errs, fmt.Errorf("policy config: %w", err))
	} else {
		cfg.Policy = policy
	}

	// Load optional hooks config
	if hooksPath != "" {
		hooks, err := LoadHooksConfig(hooksPath)
		if err != nil {
			// Only treat as error if file exists but is invalid
			// Use errors.Is since LoadHooksConfig wraps the error
			if !errors.Is(err, os.ErrNotExist) && !os.IsNotExist(err) {
				// Check if the underlying error is "file not found" by looking at the path
				if _, statErr := os.Stat(hooksPath); !os.IsNotExist(statErr) {
					errs = append(errs, fmt.Errorf("hooks config: %w", err))
				}
			}
			// If file doesn't exist, hooks remains nil (which is OK)
		} else {
			cfg.Hooks = hooks
		}
	}

	if len(errs) > 0 {
		return nil, fmt.Errorf("failed to load configs: %v", errs)
	}

	return cfg, nil
}

// ConfigWatcher watches configuration files for changes and provides thread-safe access
// to the current configuration. It debounces rapid file changes to avoid excessive reloads.
type ConfigWatcher struct {
	configValue atomic.Value // Holds *UnifiedConfig
	onChange    func(*UnifiedConfig)
	onError     func(error)

	watcher   *fsnotify.Watcher
	stopCh    chan struct{}
	stoppedCh chan struct{}
	started   atomic.Bool // Track if Start() was called
	stopped   atomic.Bool // Track if Stop() was called

	// Config paths
	dir        string
	serverPath string
	schemaPath string
	policyPath string
	hooksPath  string

	// Debounce settings
	debounceDuration time.Duration
	debounceTimer    *time.Timer
	debounceMu       sync.Mutex

	// Logger for errors during reload
	logger *log.Logger
}

// ConfigWatcherOption is a functional option for ConfigWatcher.
type ConfigWatcherOption func(*ConfigWatcher)

// WithOnChange sets the callback function called when configuration changes.
func WithOnChange(fn func(*UnifiedConfig)) ConfigWatcherOption {
	return func(w *ConfigWatcher) {
		w.onChange = fn
	}
}

// WithOnError sets the callback function called when a reload error occurs.
func WithOnError(fn func(error)) ConfigWatcherOption {
	return func(w *ConfigWatcher) {
		w.onError = fn
	}
}

// WithDebounceDuration sets the debounce duration for file change events.
func WithDebounceDuration(d time.Duration) ConfigWatcherOption {
	return func(w *ConfigWatcher) {
		w.debounceDuration = d
	}
}

// WithLogger sets the logger for the watcher.
func WithLogger(l *log.Logger) ConfigWatcherOption {
	return func(w *ConfigWatcher) {
		w.logger = l
	}
}

// NewConfigWatcher creates a new ConfigWatcher that watches the specified directory.
// It loads the initial configuration and sets up file watching.
func NewConfigWatcher(dir string, opts ...ConfigWatcherOption) (*ConfigWatcher, error) {
	return NewConfigWatcherWithPaths(
		filepath.Join(dir, DefaultServerFile),
		filepath.Join(dir, DefaultSchemaFile),
		filepath.Join(dir, DefaultPolicyFile),
		filepath.Join(dir, DefaultHooksFile),
		opts...,
	)
}

// NewConfigWatcherWithPaths creates a ConfigWatcher with specific file paths.
func NewConfigWatcherWithPaths(serverPath, schemaPath, policyPath, hooksPath string, opts ...ConfigWatcherOption) (*ConfigWatcher, error) {
	w := &ConfigWatcher{
		serverPath:       serverPath,
		schemaPath:       schemaPath,
		policyPath:       policyPath,
		hooksPath:        hooksPath,
		stopCh:           make(chan struct{}),
		stoppedCh:        make(chan struct{}),
		debounceDuration: 300 * time.Millisecond, // Default debounce
		logger:           log.New(os.Stderr, "[config-watcher] ", log.LstdFlags),
	}

	// Apply options
	for _, opt := range opts {
		opt(w)
	}

	// Determine directory to watch (use directory of server config)
	w.dir = filepath.Dir(serverPath)

	// Load initial configuration
	cfg, err := LoadConfigs(serverPath, schemaPath, policyPath, hooksPath)
	if err != nil {
		return nil, fmt.Errorf("failed to load initial configuration: %w", err)
	}
	w.configValue.Store(cfg)

	// Create fsnotify watcher
	watcher, err := fsnotify.NewWatcher()
	if err != nil {
		return nil, fmt.Errorf("failed to create file watcher: %w", err)
	}
	w.watcher = watcher

	return w, nil
}

// Start begins watching for configuration file changes.
// This method is non-blocking and runs the watch loop in a goroutine.
func (w *ConfigWatcher) Start() error {
	// Add files to watch
	filesToWatch := []string{w.serverPath, w.schemaPath, w.policyPath}

	// Only watch hooks file if it exists
	if w.hooksPath != "" {
		if _, err := os.Stat(w.hooksPath); err == nil {
			filesToWatch = append(filesToWatch, w.hooksPath)
		}
	}

	// Watch the directory for new files and the individual files
	if err := w.watcher.Add(w.dir); err != nil {
		return fmt.Errorf("failed to watch directory %s: %w", w.dir, err)
	}

	for _, path := range filesToWatch {
		if err := w.watcher.Add(path); err != nil {
			w.logger.Printf("warning: failed to watch file %s: %v", path, err)
		}
	}

	// Mark as started and start the watch loop
	w.started.Store(true)
	go w.watchLoop()

	return nil
}

// Stop stops watching for configuration changes and cleans up resources.
// It is safe to call Stop multiple times or without calling Start.
func (w *ConfigWatcher) Stop() {
	// Prevent multiple stops
	if w.stopped.Swap(true) {
		return
	}

	// Signal stop
	close(w.stopCh)

	// Only wait for watchLoop if it was started
	if w.started.Load() {
		<-w.stoppedCh // Wait for watchLoop to finish
	}

	w.watcher.Close()

	w.debounceMu.Lock()
	if w.debounceTimer != nil {
		w.debounceTimer.Stop()
	}
	w.debounceMu.Unlock()
}

// GetConfig returns the current configuration in a thread-safe manner.
func (w *ConfigWatcher) GetConfig() *UnifiedConfig {
	return w.configValue.Load().(*UnifiedConfig)
}

// watchLoop runs the main event loop for watching file changes.
func (w *ConfigWatcher) watchLoop() {
	defer close(w.stoppedCh)

	for {
		select {
		case <-w.stopCh:
			return

		case event, ok := <-w.watcher.Events:
			if !ok {
				return
			}

			// Check if this is a relevant config file
			if w.isConfigFile(event.Name) && w.isRelevantEvent(event) {
				w.scheduleReload()
			}

		case err, ok := <-w.watcher.Errors:
			if !ok {
				return
			}
			w.logger.Printf("watcher error: %v", err)
		}
	}
}

// isConfigFile checks if the given path is one of the config files we're watching.
func (w *ConfigWatcher) isConfigFile(path string) bool {
	absPath, err := filepath.Abs(path)
	if err != nil {
		return false
	}

	for _, configPath := range []string{w.serverPath, w.schemaPath, w.policyPath, w.hooksPath} {
		absConfigPath, err := filepath.Abs(configPath)
		if err != nil {
			continue
		}
		if absPath == absConfigPath {
			return true
		}
	}

	// Also check by filename for directory-level events
	filename := filepath.Base(path)
	return filename == DefaultServerFile ||
		filename == DefaultSchemaFile ||
		filename == DefaultPolicyFile ||
		filename == DefaultHooksFile
}

// isRelevantEvent checks if the event is one that should trigger a reload.
func (w *ConfigWatcher) isRelevantEvent(event fsnotify.Event) bool {
	return event.Op&(fsnotify.Write|fsnotify.Create|fsnotify.Rename) != 0
}

// scheduleReload schedules a configuration reload with debouncing.
func (w *ConfigWatcher) scheduleReload() {
	w.debounceMu.Lock()
	defer w.debounceMu.Unlock()

	// Cancel existing timer if any
	if w.debounceTimer != nil {
		w.debounceTimer.Stop()
	}

	// Schedule new reload
	w.debounceTimer = time.AfterFunc(w.debounceDuration, w.doReload)
}

// doReload performs the actual configuration reload.
func (w *ConfigWatcher) doReload() {
	w.logger.Printf("reloading configuration...")

	cfg, err := LoadConfigs(w.serverPath, w.schemaPath, w.policyPath, w.hooksPath)
	if err != nil {
		w.logger.Printf("failed to reload configuration: %v (keeping previous config)", err)
		if w.onError != nil {
			w.onError(err)
		}
		return
	}

	// Store new configuration
	w.configValue.Store(cfg)
	w.logger.Printf("configuration reloaded successfully")

	// Call onChange callback if set
	if w.onChange != nil {
		w.onChange(cfg)
	}
}

// Reload forces an immediate configuration reload, bypassing debouncing.
func (w *ConfigWatcher) Reload() error {
	cfg, err := LoadConfigs(w.serverPath, w.schemaPath, w.policyPath, w.hooksPath)
	if err != nil {
		return fmt.Errorf("failed to reload configuration: %w", err)
	}

	w.configValue.Store(cfg)

	if w.onChange != nil {
		w.onChange(cfg)
	}

	return nil
}

// ValidateConfigs validates that all config files are valid without loading them into the watcher.
// This is useful for pre-flight checks before starting the application.
func ValidateConfigs(serverPath, schemaPath, policyPath, hooksPath string) error {
	_, err := LoadConfigs(serverPath, schemaPath, policyPath, hooksPath)
	return err
}

// ValidateConfigDir validates all config files in a directory using default file names.
func ValidateConfigDir(dir string) error {
	_, err := LoadConfigDir(dir)
	return err
}
