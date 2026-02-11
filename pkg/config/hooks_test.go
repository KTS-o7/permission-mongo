// Package config provides configuration parsing and management.
package config

import (
	"os"
	"testing"
)

func TestLoadHooksConfig(t *testing.T) {
	// Create a temporary test file
	content := `
version: "1.0"

hooks:
  orders:
    pre_create:
      - action: set_field
        field: created_by
        value: $user.id
      
      - action: validate
        condition: $doc.items != null && len($doc.items) > 0
        error: "Order must have at least one item"
    
    post_create:
      - action: http
        method: POST
        url: "https://example.com/webhook"
        headers:
          Content-Type: "application/json"
        body:
          event: "order.created"
          order_id: $doc._id
        async: true
        timeout: 5000
        retry: 3
`
	tmpFile, err := os.CreateTemp("", "hooks-*.yml")
	if err != nil {
		t.Fatalf("Failed to create temp file: %v", err)
	}
	defer os.Remove(tmpFile.Name())

	if _, err := tmpFile.WriteString(content); err != nil {
		t.Fatalf("Failed to write to temp file: %v", err)
	}
	tmpFile.Close()

	cfg, err := LoadHooksConfig(tmpFile.Name())
	if err != nil {
		t.Fatalf("LoadHooksConfig failed: %v", err)
	}

	if cfg.Version != "1.0" {
		t.Errorf("Expected version 1.0, got %s", cfg.Version)
	}

	orderHooks := cfg.GetCollectionHooks("orders")
	if orderHooks == nil {
		t.Fatal("Expected orders hooks to exist")
	}

	if len(orderHooks.PreCreate) != 2 {
		t.Errorf("Expected 2 pre_create hooks, got %d", len(orderHooks.PreCreate))
	}

	if len(orderHooks.PostCreate) != 1 {
		t.Errorf("Expected 1 post_create hook, got %d", len(orderHooks.PostCreate))
	}
}

func TestLoadHooksConfigFileNotFound(t *testing.T) {
	_, err := LoadHooksConfig("/nonexistent/path/hooks.yml")
	if err == nil {
		t.Error("Expected error for non-existent file")
	}
}

func TestParseHooksConfig(t *testing.T) {
	yamlData := []byte(`
version: "1.0"

hooks:
  users:
    pre_create:
      - action: set_field
        field: company_id
        value: $user.tenant_id
      
      - action: transform
        field: email
        transform: lowercase
      
      - action: validate_ref
        field: manager_id
        collection: users
        optional: true
        error: "Manager not found"
    
    pre_update:
      - action: validate
        condition: $new.manager_id != $doc._id
        error: "User cannot be their own manager"
`)

	cfg, err := ParseHooksConfig(yamlData)
	if err != nil {
		t.Fatalf("ParseHooksConfig failed: %v", err)
	}

	userHooks := cfg.Hooks["users"]
	if userHooks == nil {
		t.Fatal("Expected users hooks")
	}

	if len(userHooks.PreCreate) != 3 {
		t.Errorf("Expected 3 pre_create hooks, got %d", len(userHooks.PreCreate))
	}

	// Test set_field action
	setFieldAction := userHooks.PreCreate[0]
	if setFieldAction.Action != "set_field" {
		t.Errorf("Expected action 'set_field', got '%s'", setFieldAction.Action)
	}
	if setFieldAction.Field != "company_id" {
		t.Errorf("Expected field 'company_id', got '%s'", setFieldAction.Field)
	}
	if setFieldAction.Value != "$user.tenant_id" {
		t.Errorf("Expected value '$user.tenant_id', got '%s'", setFieldAction.Value)
	}

	// Test transform action
	transformAction := userHooks.PreCreate[1]
	if transformAction.Action != "transform" {
		t.Errorf("Expected action 'transform', got '%s'", transformAction.Action)
	}
	if transformAction.Transform != "lowercase" {
		t.Errorf("Expected transform 'lowercase', got '%s'", transformAction.Transform)
	}

	// Test validate_ref action
	validateRefAction := userHooks.PreCreate[2]
	if validateRefAction.Action != "validate_ref" {
		t.Errorf("Expected action 'validate_ref', got '%s'", validateRefAction.Action)
	}
	if validateRefAction.Collection != "users" {
		t.Errorf("Expected collection 'users', got '%s'", validateRefAction.Collection)
	}
	if !validateRefAction.Optional {
		t.Error("Expected optional to be true")
	}
}

func TestParseHooksConfigInvalidYAML(t *testing.T) {
	invalidYAML := []byte(`
version: "1.0"
hooks:
  orders:
    pre_create:
      - this is not valid yaml indentation
  invalid
`)
	_, err := ParseHooksConfig(invalidYAML)
	if err == nil {
		t.Error("Expected error for invalid YAML")
	}
}

func TestHooksConfigValidationMissingVersion(t *testing.T) {
	yamlData := []byte(`
hooks:
  orders:
    pre_create:
      - action: set_field
        field: test
        value: test
`)
	_, err := ParseHooksConfig(yamlData)
	if err == nil {
		t.Error("Expected error for missing version")
	}
}

func TestHookActionValidation(t *testing.T) {
	tests := []struct {
		name      string
		yaml      string
		expectErr bool
		errMsg    string
	}{
		{
			name: "valid set_field",
			yaml: `
version: "1.0"
hooks:
  orders:
    pre_create:
      - action: set_field
        field: company_id
        value: $user.tenant_id
`,
			expectErr: false,
		},
		{
			name: "set_field missing field",
			yaml: `
version: "1.0"
hooks:
  orders:
    pre_create:
      - action: set_field
        value: $user.tenant_id
`,
			expectErr: true,
			errMsg:    "set_field action requires 'field'",
		},
		{
			name: "set_field missing value",
			yaml: `
version: "1.0"
hooks:
  orders:
    pre_create:
      - action: set_field
        field: company_id
`,
			expectErr: true,
			errMsg:    "set_field action requires 'value'",
		},
		{
			name: "valid validate",
			yaml: `
version: "1.0"
hooks:
  orders:
    pre_create:
      - action: validate
        condition: $doc.items != null
        error: "Items required"
`,
			expectErr: false,
		},
		{
			name: "validate missing condition",
			yaml: `
version: "1.0"
hooks:
  orders:
    pre_create:
      - action: validate
        error: "Items required"
`,
			expectErr: true,
			errMsg:    "validate action requires 'condition'",
		},
		{
			name: "validate missing error",
			yaml: `
version: "1.0"
hooks:
  orders:
    pre_create:
      - action: validate
        condition: $doc.items != null
`,
			expectErr: true,
			errMsg:    "validate action requires 'error'",
		},
		{
			name: "valid validate with when field",
			yaml: `
version: "1.0"
hooks:
  orders:
    pre_update:
      - action: validate
        when: $old.status == "delivered"
        error: "Cannot modify delivered orders"
`,
			expectErr: false,
		},
		{
			name: "valid validate_ref",
			yaml: `
version: "1.0"
hooks:
  orders:
    pre_create:
      - action: validate_ref
        field: customer_id
        collection: customers
        error: "Customer not found"
`,
			expectErr: false,
		},
		{
			name: "validate_ref missing field",
			yaml: `
version: "1.0"
hooks:
  orders:
    pre_create:
      - action: validate_ref
        collection: customers
`,
			expectErr: true,
			errMsg:    "validate_ref action requires 'field'",
		},
		{
			name: "validate_ref missing collection",
			yaml: `
version: "1.0"
hooks:
  orders:
    pre_create:
      - action: validate_ref
        field: customer_id
`,
			expectErr: true,
			errMsg:    "validate_ref action requires 'collection'",
		},
		{
			name: "valid validate_unique",
			yaml: `
version: "1.0"
hooks:
  users:
    pre_create:
      - action: validate_unique
        fields: [email]
        scope: [company_id]
        error: "Email already exists"
`,
			expectErr: false,
		},
		{
			name: "validate_unique missing fields",
			yaml: `
version: "1.0"
hooks:
  users:
    pre_create:
      - action: validate_unique
        scope: [company_id]
        error: "Email already exists"
`,
			expectErr: true,
			errMsg:    "validate_unique action requires 'fields'",
		},
		{
			name: "valid transform lowercase",
			yaml: `
version: "1.0"
hooks:
  users:
    pre_create:
      - action: transform
        field: email
        transform: lowercase
`,
			expectErr: false,
		},
		{
			name: "valid transform uppercase",
			yaml: `
version: "1.0"
hooks:
  products:
    pre_create:
      - action: transform
        field: sku
        transform: uppercase
`,
			expectErr: false,
		},
		{
			name: "valid transform trim",
			yaml: `
version: "1.0"
hooks:
  users:
    pre_create:
      - action: transform
        field: name
        transform: trim
`,
			expectErr: false,
		},
		{
			name: "transform missing field",
			yaml: `
version: "1.0"
hooks:
  users:
    pre_create:
      - action: transform
        transform: lowercase
`,
			expectErr: true,
			errMsg:    "transform action requires 'field'",
		},
		{
			name: "transform missing transform type",
			yaml: `
version: "1.0"
hooks:
  users:
    pre_create:
      - action: transform
        field: email
`,
			expectErr: true,
			errMsg:    "transform action requires 'transform'",
		},
		{
			name: "transform invalid type",
			yaml: `
version: "1.0"
hooks:
  users:
    pre_create:
      - action: transform
        field: email
        transform: invalid_transform
`,
			expectErr: true,
			errMsg:    "unknown transform type",
		},
		{
			name: "valid http action",
			yaml: `
version: "1.0"
hooks:
  orders:
    post_create:
      - action: http
        method: POST
        url: "https://example.com/webhook"
        headers:
          Content-Type: "application/json"
        body:
          event: "order.created"
        async: true
        timeout: 5000
        retry: 3
        on_error: log
`,
			expectErr: false,
		},
		{
			name: "http missing method",
			yaml: `
version: "1.0"
hooks:
  orders:
    post_create:
      - action: http
        url: "https://example.com/webhook"
`,
			expectErr: true,
			errMsg:    "http action requires 'method'",
		},
		{
			name: "http missing url",
			yaml: `
version: "1.0"
hooks:
  orders:
    post_create:
      - action: http
        method: POST
`,
			expectErr: true,
			errMsg:    "http action requires 'url'",
		},
		{
			name: "http invalid method",
			yaml: `
version: "1.0"
hooks:
  orders:
    post_create:
      - action: http
        method: INVALID
        url: "https://example.com/webhook"
`,
			expectErr: true,
			errMsg:    "invalid HTTP method",
		},
		{
			name: "http invalid on_error",
			yaml: `
version: "1.0"
hooks:
  orders:
    post_create:
      - action: http
        method: POST
        url: "https://example.com/webhook"
        on_error: invalid
`,
			expectErr: true,
			errMsg:    "invalid on_error value",
		},
		{
			name: "unknown action type",
			yaml: `
version: "1.0"
hooks:
  orders:
    pre_create:
      - action: unknown_action
`,
			expectErr: true,
			errMsg:    "unknown action type",
		},
		{
			name: "missing action",
			yaml: `
version: "1.0"
hooks:
  orders:
    pre_create:
      - field: test
        value: test
`,
			expectErr: true,
			errMsg:    "action is required",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := ParseHooksConfig([]byte(tt.yaml))
			if tt.expectErr {
				if err == nil {
					t.Errorf("Expected error containing '%s', got nil", tt.errMsg)
				} else if tt.errMsg != "" && !hooksContainsString(err.Error(), tt.errMsg) {
					t.Errorf("Expected error containing '%s', got '%s'", tt.errMsg, err.Error())
				}
			} else {
				if err != nil {
					t.Errorf("Expected no error, got: %v", err)
				}
			}
		})
	}
}

func hooksContainsString(s, substr string) bool {
	return len(s) >= len(substr) && (s == substr || len(s) > 0 && hooksContainsSubstring(s, substr))
}

func hooksContainsSubstring(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}

func TestGetHooks(t *testing.T) {
	yamlData := []byte(`
version: "1.0"

hooks:
  orders:
    pre_create:
      - action: set_field
        field: company_id
        value: $user.tenant_id
    post_create:
      - action: http
        method: POST
        url: "https://example.com"
    pre_update:
      - action: validate
        condition: $doc.status != "delivered"
        error: "Cannot modify"
    post_update:
      - action: http
        method: POST
        url: "https://example.com/updated"
    pre_delete:
      - action: validate
        condition: $doc.status == "draft"
        error: "Can only delete drafts"
    post_delete:
      - action: http
        method: DELETE
        url: "https://example.com/deleted"
`)

	cfg, err := ParseHooksConfig(yamlData)
	if err != nil {
		t.Fatalf("ParseHooksConfig failed: %v", err)
	}

	orderHooks := cfg.Hooks["orders"]

	tests := []struct {
		hookType HookType
		expected int
	}{
		{HookPreCreate, 1},
		{HookPostCreate, 1},
		{HookPreUpdate, 1},
		{HookPostUpdate, 1},
		{HookPreDelete, 1},
		{HookPostDelete, 1},
	}

	for _, tt := range tests {
		t.Run(string(tt.hookType), func(t *testing.T) {
			hooks := orderHooks.GetHooks(tt.hookType)
			if len(hooks) != tt.expected {
				t.Errorf("Expected %d hooks for %s, got %d", tt.expected, tt.hookType, len(hooks))
			}
		})
	}

	// Test invalid hook type
	hooks := orderHooks.GetHooks("invalid")
	if hooks != nil {
		t.Error("Expected nil for invalid hook type")
	}
}

func TestSubstituteHooksEnvVars(t *testing.T) {
	// Set test environment variables
	os.Setenv("TEST_WEBHOOK_URL", "https://test.example.com")
	os.Setenv("TEST_SECRET", "supersecret")
	defer func() {
		os.Unsetenv("TEST_WEBHOOK_URL")
		os.Unsetenv("TEST_SECRET")
	}()

	tests := []struct {
		name     string
		input    string
		expected string
	}{
		{
			name:     "single env var",
			input:    "${ENV.TEST_WEBHOOK_URL}/webhook",
			expected: "https://test.example.com/webhook",
		},
		{
			name:     "multiple env vars",
			input:    "${ENV.TEST_WEBHOOK_URL}/auth?token=${ENV.TEST_SECRET}",
			expected: "https://test.example.com/auth?token=supersecret",
		},
		{
			name:     "no env vars",
			input:    "https://static.example.com/webhook",
			expected: "https://static.example.com/webhook",
		},
		{
			name:     "undefined env var keeps original",
			input:    "${ENV.UNDEFINED_VAR}/webhook",
			expected: "${ENV.UNDEFINED_VAR}/webhook",
		},
		{
			name:     "mixed defined and undefined",
			input:    "${ENV.TEST_WEBHOOK_URL}/${ENV.UNDEFINED_VAR}",
			expected: "https://test.example.com/${ENV.UNDEFINED_VAR}",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := SubstituteHooksEnvVars(tt.input)
			if result != tt.expected {
				t.Errorf("Expected '%s', got '%s'", tt.expected, result)
			}
		})
	}
}

func TestHookActionResolvedMethods(t *testing.T) {
	// Set test environment variables
	os.Setenv("WEBHOOK_URL", "https://hooks.example.com")
	os.Setenv("AUTH_TOKEN", "bearer-token-123")
	defer func() {
		os.Unsetenv("WEBHOOK_URL")
		os.Unsetenv("AUTH_TOKEN")
	}()

	action := &HookAction{
		Action: "http",
		Method: "POST",
		URL:    "${ENV.WEBHOOK_URL}/orders/created",
		Headers: map[string]string{
			"Authorization": "Bearer ${ENV.AUTH_TOKEN}",
			"Content-Type":  "application/json",
		},
		Body: map[string]any{
			"event":      "order.created",
			"order_id":   "$doc._id",
			"nested_url": "${ENV.WEBHOOK_URL}/nested",
		},
		Async:   true,
		Timeout: 10000,
		Retry:   5,
		OnError: "ignore",
	}

	// Test GetResolvedURL
	resolvedURL := action.GetResolvedURL()
	expectedURL := "https://hooks.example.com/orders/created"
	if resolvedURL != expectedURL {
		t.Errorf("GetResolvedURL: expected '%s', got '%s'", expectedURL, resolvedURL)
	}

	// Test GetResolvedHeaders
	resolvedHeaders := action.GetResolvedHeaders()
	if resolvedHeaders["Authorization"] != "Bearer bearer-token-123" {
		t.Errorf("GetResolvedHeaders: expected 'Bearer bearer-token-123', got '%s'", resolvedHeaders["Authorization"])
	}
	if resolvedHeaders["Content-Type"] != "application/json" {
		t.Errorf("GetResolvedHeaders: expected 'application/json', got '%s'", resolvedHeaders["Content-Type"])
	}

	// Test GetResolvedBody
	resolvedBody := action.GetResolvedBody()
	if resolvedBody["nested_url"] != "https://hooks.example.com/nested" {
		t.Errorf("GetResolvedBody: expected 'https://hooks.example.com/nested', got '%v'", resolvedBody["nested_url"])
	}
	// Non-env var values should remain unchanged
	if resolvedBody["event"] != "order.created" {
		t.Errorf("GetResolvedBody: expected 'order.created', got '%v'", resolvedBody["event"])
	}

	// Test GetTimeout
	if action.GetTimeout() != 10000 {
		t.Errorf("GetTimeout: expected 10000, got %d", action.GetTimeout())
	}

	// Test GetRetryCount
	if action.GetRetryCount() != 5 {
		t.Errorf("GetRetryCount: expected 5, got %d", action.GetRetryCount())
	}

	// Test GetOnError
	if action.GetOnError() != OnErrorIgnore {
		t.Errorf("GetOnError: expected 'ignore', got '%s'", action.GetOnError())
	}

	// Test IsAsync
	if !action.IsAsync() {
		t.Error("IsAsync: expected true")
	}
}

func TestHookActionDefaults(t *testing.T) {
	action := &HookAction{
		Action: "http",
		Method: "POST",
		URL:    "https://example.com",
	}

	// Test default timeout
	if action.GetTimeout() != 5000 {
		t.Errorf("Default timeout: expected 5000, got %d", action.GetTimeout())
	}

	// Test default retry count
	if action.GetRetryCount() != 0 {
		t.Errorf("Default retry count: expected 0, got %d", action.GetRetryCount())
	}

	// Test default on_error for sync
	action.Async = false
	if action.GetOnError() != OnErrorFail {
		t.Errorf("Default on_error for sync: expected 'fail', got '%s'", action.GetOnError())
	}

	// Test default on_error for async
	action.Async = true
	if action.GetOnError() != OnErrorLog {
		t.Errorf("Default on_error for async: expected 'log', got '%s'", action.GetOnError())
	}
}

func TestHookActionGetCondition(t *testing.T) {
	// Test with condition field
	action1 := &HookAction{
		Condition: "$doc.status == 'active'",
	}
	if action1.GetCondition() != "$doc.status == 'active'" {
		t.Errorf("Expected condition from 'condition' field")
	}

	// Test with when field (backward compatibility)
	action2 := &HookAction{
		When: "$old.status == 'pending'",
	}
	if action2.GetCondition() != "$old.status == 'pending'" {
		t.Errorf("Expected condition from 'when' field")
	}

	// Test with both (condition takes precedence)
	action3 := &HookAction{
		Condition: "$doc.status == 'active'",
		When:      "$old.status == 'pending'",
	}
	if action3.GetCondition() != "$doc.status == 'active'" {
		t.Errorf("Expected condition field to take precedence")
	}
}

func TestGetCollectionHooks(t *testing.T) {
	yamlData := []byte(`
version: "1.0"
hooks:
  orders:
    pre_create:
      - action: set_field
        field: company_id
        value: $user.tenant_id
  users:
    pre_create:
      - action: transform
        field: email
        transform: lowercase
`)

	cfg, err := ParseHooksConfig(yamlData)
	if err != nil {
		t.Fatalf("ParseHooksConfig failed: %v", err)
	}

	// Test existing collection
	ordersHooks := cfg.GetCollectionHooks("orders")
	if ordersHooks == nil {
		t.Error("Expected orders hooks to exist")
	}

	usersHooks := cfg.GetCollectionHooks("users")
	if usersHooks == nil {
		t.Error("Expected users hooks to exist")
	}

	// Test non-existing collection
	productsHooks := cfg.GetCollectionHooks("products")
	if productsHooks != nil {
		t.Error("Expected products hooks to be nil")
	}
}

func TestNilHeadersAndBody(t *testing.T) {
	action := &HookAction{
		Action: "http",
		Method: "GET",
		URL:    "https://example.com",
	}

	// Test nil headers
	headers := action.GetResolvedHeaders()
	if headers != nil {
		t.Error("Expected nil headers")
	}

	// Test nil body
	body := action.GetResolvedBody()
	if body != nil {
		t.Error("Expected nil body")
	}
}

func TestSubstituteEnvVarsInMapNested(t *testing.T) {
	os.Setenv("TEST_VALUE", "resolved_value")
	defer os.Unsetenv("TEST_VALUE")

	input := map[string]any{
		"string_field": "${ENV.TEST_VALUE}",
		"nested": map[string]any{
			"inner": "${ENV.TEST_VALUE}",
		},
		"array": []any{
			"${ENV.TEST_VALUE}",
			map[string]any{
				"deep": "${ENV.TEST_VALUE}",
			},
		},
		"number": 42,
		"bool":   true,
	}

	result := SubstituteEnvVarsInMap(input)

	// Check top-level string
	if result["string_field"] != "resolved_value" {
		t.Errorf("Top-level string: expected 'resolved_value', got '%v'", result["string_field"])
	}

	// Check nested map
	nested, ok := result["nested"].(map[string]any)
	if !ok {
		t.Fatal("Expected nested to be a map")
	}
	if nested["inner"] != "resolved_value" {
		t.Errorf("Nested string: expected 'resolved_value', got '%v'", nested["inner"])
	}

	// Check array
	arr, ok := result["array"].([]any)
	if !ok {
		t.Fatal("Expected array to be a slice")
	}
	if arr[0] != "resolved_value" {
		t.Errorf("Array element: expected 'resolved_value', got '%v'", arr[0])
	}

	// Check deep nested in array
	deepMap, ok := arr[1].(map[string]any)
	if !ok {
		t.Fatal("Expected array element to be a map")
	}
	if deepMap["deep"] != "resolved_value" {
		t.Errorf("Deep nested: expected 'resolved_value', got '%v'", deepMap["deep"])
	}

	// Non-string values should remain unchanged
	if result["number"] != 42 {
		t.Errorf("Number field: expected 42, got '%v'", result["number"])
	}
	if result["bool"] != true {
		t.Errorf("Bool field: expected true, got '%v'", result["bool"])
	}
}

func TestAllHookTypes(t *testing.T) {
	yamlData := []byte(`
version: "1.0"
hooks:
  orders:
    pre_create:
      - action: set_field
        field: created_at
        value: $now
    post_create:
      - action: http
        method: POST
        url: "https://example.com/created"
    pre_update:
      - action: validate
        condition: $doc.status != "completed"
        error: "Cannot update completed orders"
    post_update:
      - action: http
        method: POST
        url: "https://example.com/updated"
    pre_delete:
      - action: validate
        condition: $doc.status == "draft"
        error: "Only draft orders can be deleted"
    post_delete:
      - action: http
        method: POST
        url: "https://example.com/deleted"
`)

	cfg, err := ParseHooksConfig(yamlData)
	if err != nil {
		t.Fatalf("ParseHooksConfig failed: %v", err)
	}

	ordersHooks := cfg.Hooks["orders"]

	// Verify all hook types are present
	if len(ordersHooks.PreCreate) == 0 {
		t.Error("Expected pre_create hooks")
	}
	if len(ordersHooks.PostCreate) == 0 {
		t.Error("Expected post_create hooks")
	}
	if len(ordersHooks.PreUpdate) == 0 {
		t.Error("Expected pre_update hooks")
	}
	if len(ordersHooks.PostUpdate) == 0 {
		t.Error("Expected post_update hooks")
	}
	if len(ordersHooks.PreDelete) == 0 {
		t.Error("Expected pre_delete hooks")
	}
	if len(ordersHooks.PostDelete) == 0 {
		t.Error("Expected post_delete hooks")
	}
}

func TestHTTPMethodVariations(t *testing.T) {
	methods := []string{"GET", "POST", "PUT", "PATCH", "DELETE"}

	for _, method := range methods {
		t.Run(method, func(t *testing.T) {
			yamlData := []byte(`
version: "1.0"
hooks:
  test:
    post_create:
      - action: http
        method: ` + method + `
        url: "https://example.com"
`)
			_, err := ParseHooksConfig(yamlData)
			if err != nil {
				t.Errorf("Expected valid HTTP method %s to be accepted: %v", method, err)
			}
		})
	}
}

func TestTransformTypes(t *testing.T) {
	transforms := []string{"lowercase", "uppercase", "trim", "trim_left", "trim_right"}

	for _, transform := range transforms {
		t.Run(transform, func(t *testing.T) {
			yamlData := []byte(`
version: "1.0"
hooks:
  test:
    pre_create:
      - action: transform
        field: test_field
        transform: ` + transform + `
`)
			_, err := ParseHooksConfig(yamlData)
			if err != nil {
				t.Errorf("Expected valid transform type %s to be accepted: %v", transform, err)
			}
		})
	}
}

func TestOnErrorTypes(t *testing.T) {
	errorTypes := []string{"log", "fail", "ignore"}

	for _, errType := range errorTypes {
		t.Run(errType, func(t *testing.T) {
			yamlData := []byte(`
version: "1.0"
hooks:
  test:
    post_create:
      - action: http
        method: POST
        url: "https://example.com"
        on_error: ` + errType + `
`)
			_, err := ParseHooksConfig(yamlData)
			if err != nil {
				t.Errorf("Expected valid on_error type %s to be accepted: %v", errType, err)
			}
		})
	}
}

func TestComplexHooksYAML(t *testing.T) {
	// Test parsing the full example from the spec
	yamlData := []byte(`
version: "1.0"

hooks:
  orders:
    pre_create:
      - action: set_field
        field: created_by
        value: $user.id
      
      - action: set_field
        field: company_id
        value: $user.tenant_id
      
      - action: validate
        condition: $doc.items != null && len($doc.items) > 0
        error: "Order must have at least one item"
      
      - action: validate_ref
        field: customer_id
        collection: customers
        error: "Customer not found"
      
      - action: transform
        field: email
        transform: lowercase
    
    post_create:
      - action: http
        method: POST
        url: "https://hooks.example.com/order-created"
        headers:
          Authorization: "Bearer ${ENV.WEBHOOK_SECRET}"
          Content-Type: "application/json"
        body:
          event: "order.created"
          order_id: $doc._id
          customer_id: $doc.customer_id
        async: true
        timeout: 5000
        retry: 3
        on_error: log
    
    pre_update:
      - action: validate
        condition: $doc.status != "delivered"
        error: "Cannot modify delivered orders"
        when: $old.status == "delivered"
    
    post_update:
      - action: http
        method: POST
        url: "https://hooks.example.com/order-updated"
        body:
          event: "order.updated"
          order_id: $doc._id
          changes: $changes
        async: true
    
    pre_delete:
      - action: validate
        condition: $doc.status == "draft"
        error: "Can only delete draft orders"
    
    post_delete:
      - action: http
        method: POST
        url: "https://hooks.example.com/order-deleted"
        body:
          event: "order.deleted"
          order_id: $doc._id
        async: true
`)

	cfg, err := ParseHooksConfig(yamlData)
	if err != nil {
		t.Fatalf("ParseHooksConfig failed: %v", err)
	}

	ordersHooks := cfg.Hooks["orders"]
	if ordersHooks == nil {
		t.Fatal("Expected orders hooks")
	}

	// Verify pre_create hooks
	if len(ordersHooks.PreCreate) != 5 {
		t.Errorf("Expected 5 pre_create hooks, got %d", len(ordersHooks.PreCreate))
	}

	// Verify post_create hooks
	if len(ordersHooks.PostCreate) != 1 {
		t.Errorf("Expected 1 post_create hook, got %d", len(ordersHooks.PostCreate))
	}

	// Check HTTP hook details
	httpHook := ordersHooks.PostCreate[0]
	if httpHook.Method != "POST" {
		t.Errorf("Expected POST method, got %s", httpHook.Method)
	}
	if httpHook.Timeout != 5000 {
		t.Errorf("Expected timeout 5000, got %d", httpHook.Timeout)
	}
	if httpHook.Retry != 3 {
		t.Errorf("Expected retry 3, got %d", httpHook.Retry)
	}
	if httpHook.OnError != "log" {
		t.Errorf("Expected on_error 'log', got %s", httpHook.OnError)
	}
	if !httpHook.Async {
		t.Error("Expected async to be true")
	}

	// Verify headers contain env var placeholder
	if httpHook.Headers["Authorization"] != "Bearer ${ENV.WEBHOOK_SECRET}" {
		t.Errorf("Expected Authorization header with env var placeholder")
	}
}
