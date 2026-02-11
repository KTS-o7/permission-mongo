// Package config provides configuration parsing and management.
package config

import (
	"fmt"
	"os"
	"regexp"
	"strings"

	"gopkg.in/yaml.v3"
)

// HooksConfig represents the complete hooks configuration.
type HooksConfig struct {
	Version string                      `yaml:"version"`
	Hooks   map[string]*CollectionHooks `yaml:"hooks"`
}

// CollectionHooks defines all hooks for a collection.
type CollectionHooks struct {
	PreCreate  []*HookAction `yaml:"pre_create"`
	PostCreate []*HookAction `yaml:"post_create"`
	PreUpdate  []*HookAction `yaml:"pre_update"`
	PostUpdate []*HookAction `yaml:"post_update"`
	PreDelete  []*HookAction `yaml:"pre_delete"`
	PostDelete []*HookAction `yaml:"post_delete"`
}

// HookAction represents a single hook action configuration.
type HookAction struct {
	// Common fields
	Action    string `yaml:"action"`              // set_field, validate, validate_ref, validate_unique, transform, http
	Condition string `yaml:"condition,omitempty"` // Expression to evaluate if action should run
	When      string `yaml:"when,omitempty"`      // Alias for condition (backward compatibility)

	// set_field action
	Field string `yaml:"field,omitempty"` // Field to set/transform/validate
	Value string `yaml:"value,omitempty"` // Value expression for set_field

	// validate action
	Error string `yaml:"error,omitempty"` // Error message if validation fails

	// validate_ref action
	Collection string `yaml:"collection,omitempty"` // Referenced collection name
	Optional   bool   `yaml:"optional,omitempty"`   // Whether the reference is optional

	// validate_unique action
	Fields []string `yaml:"fields,omitempty"` // Fields to check for uniqueness
	Scope  []string `yaml:"scope,omitempty"`  // Scope fields for uniqueness check

	// transform action
	Transform string `yaml:"transform,omitempty"` // Transform type: lowercase, uppercase, trim, etc.

	// http action
	Method  string            `yaml:"method,omitempty"`   // HTTP method
	URL     string            `yaml:"url,omitempty"`      // HTTP URL
	Headers map[string]string `yaml:"headers,omitempty"`  // HTTP headers
	Body    map[string]any    `yaml:"body,omitempty"`     // HTTP body
	Async   bool              `yaml:"async,omitempty"`    // Execute asynchronously
	Timeout int               `yaml:"timeout,omitempty"`  // Timeout in milliseconds
	Retry   int               `yaml:"retry,omitempty"`    // Number of retries
	OnError string            `yaml:"on_error,omitempty"` // Error handling: log, fail, ignore
}

// ActionType represents the type of hook action.
type ActionType string

const (
	ActionSetField       ActionType = "set_field"
	ActionValidate       ActionType = "validate"
	ActionValidateRef    ActionType = "validate_ref"
	ActionValidateUnique ActionType = "validate_unique"
	ActionTransform      ActionType = "transform"
	ActionHTTP           ActionType = "http"
)

// TransformType represents the type of field transformation.
type TransformType string

const (
	TransformLowercase TransformType = "lowercase"
	TransformUppercase TransformType = "uppercase"
	TransformTrim      TransformType = "trim"
	TransformTrimLeft  TransformType = "trim_left"
	TransformTrimRight TransformType = "trim_right"
)

// OnErrorType represents how to handle errors in async HTTP hooks.
type OnErrorType string

const (
	OnErrorLog    OnErrorType = "log"
	OnErrorFail   OnErrorType = "fail"
	OnErrorIgnore OnErrorType = "ignore"
)

// HookType represents the type of hook (pre/post operation).
type HookType string

const (
	HookPreCreate  HookType = "pre_create"
	HookPostCreate HookType = "post_create"
	HookPreUpdate  HookType = "pre_update"
	HookPostUpdate HookType = "post_update"
	HookPreDelete  HookType = "pre_delete"
	HookPostDelete HookType = "post_delete"
)

// hooksEnvVarRegex matches ${ENV.VAR_NAME} patterns for hooks config.
var hooksEnvVarRegex = regexp.MustCompile(`\$\{ENV\.([A-Za-z_][A-Za-z0-9_]*)\}`)

// LoadHooksConfig loads hooks configuration from a YAML file.
func LoadHooksConfig(path string) (*HooksConfig, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("failed to read hooks config file: %w", err)
	}

	return ParseHooksConfig(data)
}

// ParseHooksConfig parses hooks configuration from YAML data.
func ParseHooksConfig(data []byte) (*HooksConfig, error) {
	var cfg HooksConfig
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("failed to parse hooks config: %w", err)
	}

	// Validate the configuration
	if err := cfg.Validate(); err != nil {
		return nil, fmt.Errorf("invalid hooks config: %w", err)
	}

	return &cfg, nil
}

// Validate validates the hooks configuration.
func (c *HooksConfig) Validate() error {
	if c.Version == "" {
		return fmt.Errorf("version is required")
	}

	for collection, hooks := range c.Hooks {
		if err := hooks.Validate(collection); err != nil {
			return err
		}
	}

	return nil
}

// Validate validates collection hooks.
func (ch *CollectionHooks) Validate(collection string) error {
	allHooks := [][]*HookAction{
		ch.PreCreate,
		ch.PostCreate,
		ch.PreUpdate,
		ch.PostUpdate,
		ch.PreDelete,
		ch.PostDelete,
	}

	hookTypes := []string{
		"pre_create",
		"post_create",
		"pre_update",
		"post_update",
		"pre_delete",
		"post_delete",
	}

	for i, hooks := range allHooks {
		for j, hook := range hooks {
			if err := hook.Validate(); err != nil {
				return fmt.Errorf("%s.%s[%d]: %w", collection, hookTypes[i], j, err)
			}
		}
	}

	return nil
}

// Validate validates a single hook action.
func (ha *HookAction) Validate() error {
	if ha.Action == "" {
		return fmt.Errorf("action is required")
	}

	switch ActionType(ha.Action) {
	case ActionSetField:
		if ha.Field == "" {
			return fmt.Errorf("set_field action requires 'field'")
		}
		if ha.Value == "" {
			return fmt.Errorf("set_field action requires 'value'")
		}

	case ActionValidate:
		if ha.Condition == "" && ha.When == "" {
			return fmt.Errorf("validate action requires 'condition'")
		}
		if ha.Error == "" {
			return fmt.Errorf("validate action requires 'error'")
		}

	case ActionValidateRef:
		if ha.Field == "" {
			return fmt.Errorf("validate_ref action requires 'field'")
		}
		if ha.Collection == "" {
			return fmt.Errorf("validate_ref action requires 'collection'")
		}

	case ActionValidateUnique:
		if len(ha.Fields) == 0 {
			return fmt.Errorf("validate_unique action requires 'fields'")
		}

	case ActionTransform:
		if ha.Field == "" {
			return fmt.Errorf("transform action requires 'field'")
		}
		if ha.Transform == "" {
			return fmt.Errorf("transform action requires 'transform'")
		}
		// Validate transform type
		switch TransformType(ha.Transform) {
		case TransformLowercase, TransformUppercase, TransformTrim, TransformTrimLeft, TransformTrimRight:
			// Valid transform types
		default:
			return fmt.Errorf("unknown transform type: %s", ha.Transform)
		}

	case ActionHTTP:
		if ha.Method == "" {
			return fmt.Errorf("http action requires 'method'")
		}
		if ha.URL == "" {
			return fmt.Errorf("http action requires 'url'")
		}
		// Validate HTTP method
		method := strings.ToUpper(ha.Method)
		validMethods := map[string]bool{
			"GET": true, "POST": true, "PUT": true, "PATCH": true, "DELETE": true,
		}
		if !validMethods[method] {
			return fmt.Errorf("invalid HTTP method: %s", ha.Method)
		}
		// Validate on_error if specified
		if ha.OnError != "" {
			switch OnErrorType(ha.OnError) {
			case OnErrorLog, OnErrorFail, OnErrorIgnore:
				// Valid
			default:
				return fmt.Errorf("invalid on_error value: %s (must be log, fail, or ignore)", ha.OnError)
			}
		}

	default:
		return fmt.Errorf("unknown action type: %s", ha.Action)
	}

	return nil
}

// GetHooks returns hooks for a specific hook type.
func (ch *CollectionHooks) GetHooks(hookType HookType) []*HookAction {
	switch hookType {
	case HookPreCreate:
		return ch.PreCreate
	case HookPostCreate:
		return ch.PostCreate
	case HookPreUpdate:
		return ch.PreUpdate
	case HookPostUpdate:
		return ch.PostUpdate
	case HookPreDelete:
		return ch.PreDelete
	case HookPostDelete:
		return ch.PostDelete
	default:
		return nil
	}
}

// GetCollectionHooks returns hooks for a specific collection.
func (c *HooksConfig) GetCollectionHooks(collection string) *CollectionHooks {
	return c.Hooks[collection]
}

// SubstituteHooksEnvVars replaces ${ENV.VAR_NAME} patterns with environment variable values.
func SubstituteHooksEnvVars(s string) string {
	return hooksEnvVarRegex.ReplaceAllStringFunc(s, func(match string) string {
		// Extract variable name from ${ENV.VAR_NAME}
		varName := hooksEnvVarRegex.FindStringSubmatch(match)[1]
		if value := os.Getenv(varName); value != "" {
			return value
		}
		// Return original if env var not set
		return match
	})
}

// SubstituteEnvVarsInMap recursively replaces env vars in a map.
func SubstituteEnvVarsInMap(m map[string]any) map[string]any {
	result := make(map[string]any, len(m))
	for k, v := range m {
		result[k] = substituteEnvVarsInValue(v)
	}
	return result
}

// substituteEnvVarsInValue recursively substitutes env vars in any value.
func substituteEnvVarsInValue(v any) any {
	switch val := v.(type) {
	case string:
		return SubstituteHooksEnvVars(val)
	case map[string]any:
		return SubstituteEnvVarsInMap(val)
	case []any:
		result := make([]any, len(val))
		for i, item := range val {
			result[i] = substituteEnvVarsInValue(item)
		}
		return result
	default:
		return v
	}
}

// GetResolvedURL returns the URL with environment variables substituted.
func (ha *HookAction) GetResolvedURL() string {
	return SubstituteHooksEnvVars(ha.URL)
}

// GetResolvedHeaders returns headers with environment variables substituted.
func (ha *HookAction) GetResolvedHeaders() map[string]string {
	if ha.Headers == nil {
		return nil
	}
	result := make(map[string]string, len(ha.Headers))
	for k, v := range ha.Headers {
		result[k] = SubstituteHooksEnvVars(v)
	}
	return result
}

// GetResolvedBody returns the body with environment variables substituted.
func (ha *HookAction) GetResolvedBody() map[string]any {
	if ha.Body == nil {
		return nil
	}
	return SubstituteEnvVarsInMap(ha.Body)
}

// GetCondition returns the condition expression (handles both 'condition' and 'when' fields).
func (ha *HookAction) GetCondition() string {
	if ha.Condition != "" {
		return ha.Condition
	}
	return ha.When
}

// IsAsync returns whether the HTTP action should be executed asynchronously.
func (ha *HookAction) IsAsync() bool {
	return ha.Async
}

// GetTimeout returns the timeout in milliseconds, defaulting to 5000 if not set.
func (ha *HookAction) GetTimeout() int {
	if ha.Timeout <= 0 {
		return 5000 // Default 5 seconds
	}
	return ha.Timeout
}

// GetRetryCount returns the retry count, defaulting to 0 if not set.
func (ha *HookAction) GetRetryCount() int {
	if ha.Retry < 0 {
		return 0
	}
	return ha.Retry
}

// GetOnError returns the error handling strategy, defaulting to "log" for async and "fail" for sync.
func (ha *HookAction) GetOnError() OnErrorType {
	if ha.OnError != "" {
		return OnErrorType(ha.OnError)
	}
	if ha.Async {
		return OnErrorLog
	}
	return OnErrorFail
}

// ContextVariable represents a variable available in hook expressions.
type ContextVariable string

const (
	// VarDoc is the current document.
	VarDoc ContextVariable = "$doc"
	// VarOld is the previous document state (for updates/deletes).
	VarOld ContextVariable = "$old"
	// VarNew is the new document state (for updates).
	VarNew ContextVariable = "$new"
	// VarUser is the user context from JWT.
	VarUser ContextVariable = "$user"
	// VarNow is the current timestamp.
	VarNow ContextVariable = "$now"
	// VarChanges is the list of changed fields (for post_update).
	VarChanges ContextVariable = "$changes"
	// VarAuto provides auto-generated values like sequences.
	VarAuto ContextVariable = "$auto"
)
