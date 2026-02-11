package hooks

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/permission-mongo/permission-mongo/pkg/auth"
	"github.com/permission-mongo/permission-mongo/pkg/config"
	"github.com/permission-mongo/permission-mongo/pkg/store"
	"github.com/permission-mongo/permission-mongo/pkg/version"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
)

func TestNewExecutor(t *testing.T) {
	cfg := &config.HooksConfig{
		Version: "1.0",
		Hooks:   map[string]*config.CollectionHooks{},
	}

	exec := NewExecutor(cfg, nil)
	if exec == nil {
		t.Fatal("Expected non-nil executor")
	}
	if exec.hooks != cfg {
		t.Error("Expected hooks config to be set")
	}
	if exec.httpClient == nil {
		t.Error("Expected HTTP client to be initialized")
	}
}

func TestExecuteSetField(t *testing.T) {
	cfg := &config.HooksConfig{
		Version: "1.0",
		Hooks: map[string]*config.CollectionHooks{
			"orders": {
				PreCreate: []*config.HookAction{
					{
						Action: "set_field",
						Field:  "created_by",
						Value:  "$user.id",
					},
					{
						Action: "set_field",
						Field:  "company_id",
						Value:  "$user.tenant_id",
					},
					{
						Action: "set_field",
						Field:  "created_at",
						Value:  "$now",
					},
				},
			},
		},
	}

	exec := NewExecutor(cfg, nil)

	opts := &ExecuteOpts{
		Collection: "orders",
		Event:      config.HookPreCreate,
		Document: map[string]interface{}{
			"name":  "Test Order",
			"items": []interface{}{"item1", "item2"},
		},
		User: &auth.AuthContext{
			UserID:   "user123",
			TenantID: "tenant456",
		},
	}

	result, err := exec.ExecuteHooks(context.Background(), opts)
	if err != nil {
		t.Fatalf("ExecuteHooks failed: %v", err)
	}

	if result.Aborted {
		t.Error("Expected execution to not be aborted")
	}

	if result.Document["created_by"] != "user123" {
		t.Errorf("Expected created_by to be 'user123', got '%v'", result.Document["created_by"])
	}

	if result.Document["company_id"] != "tenant456" {
		t.Errorf("Expected company_id to be 'tenant456', got '%v'", result.Document["company_id"])
	}

	// Check that created_at was set to a time value
	if _, ok := result.Document["created_at"].(time.Time); !ok {
		t.Errorf("Expected created_at to be a time.Time, got %T", result.Document["created_at"])
	}
}

func TestExecuteSetFieldNested(t *testing.T) {
	cfg := &config.HooksConfig{
		Version: "1.0",
		Hooks: map[string]*config.CollectionHooks{
			"orders": {
				PreCreate: []*config.HookAction{
					{
						Action: "set_field",
						Field:  "metadata.created_by",
						Value:  "$user.id",
					},
				},
			},
		},
	}

	exec := NewExecutor(cfg, nil)

	opts := &ExecuteOpts{
		Collection: "orders",
		Event:      config.HookPreCreate,
		Document: map[string]interface{}{
			"name": "Test Order",
		},
		User: &auth.AuthContext{
			UserID: "user123",
		},
	}

	result, err := exec.ExecuteHooks(context.Background(), opts)
	if err != nil {
		t.Fatalf("ExecuteHooks failed: %v", err)
	}

	metadata, ok := result.Document["metadata"].(map[string]interface{})
	if !ok {
		t.Fatal("Expected metadata to be created as a map")
	}

	if metadata["created_by"] != "user123" {
		t.Errorf("Expected metadata.created_by to be 'user123', got '%v'", metadata["created_by"])
	}
}

func TestExecuteTransform(t *testing.T) {
	tests := []struct {
		name      string
		transform string
		input     string
		expected  string
	}{
		{"lowercase", "lowercase", "HELLO WORLD", "hello world"},
		{"uppercase", "uppercase", "hello world", "HELLO WORLD"},
		{"trim", "trim", "  hello  ", "hello"},
		{"trim_left", "trim_left", "  hello  ", "hello  "},
		{"trim_right", "trim_right", "  hello  ", "  hello"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := &config.HooksConfig{
				Version: "1.0",
				Hooks: map[string]*config.CollectionHooks{
					"users": {
						PreCreate: []*config.HookAction{
							{
								Action:    "transform",
								Field:     "email",
								Transform: tt.transform,
							},
						},
					},
				},
			}

			exec := NewExecutor(cfg, nil)

			opts := &ExecuteOpts{
				Collection: "users",
				Event:      config.HookPreCreate,
				Document: map[string]interface{}{
					"email": tt.input,
				},
			}

			result, err := exec.ExecuteHooks(context.Background(), opts)
			if err != nil {
				t.Fatalf("ExecuteHooks failed: %v", err)
			}

			if result.Document["email"] != tt.expected {
				t.Errorf("Expected email to be '%s', got '%v'", tt.expected, result.Document["email"])
			}
		})
	}
}

func TestExecuteValidate(t *testing.T) {
	tests := []struct {
		name       string
		condition  string
		doc        map[string]interface{}
		shouldFail bool
	}{
		{
			name:       "valid - field not null",
			condition:  "$doc.name != null",
			doc:        map[string]interface{}{"name": "Test"},
			shouldFail: false,
		},
		{
			name:       "invalid - field is null",
			condition:  "$doc.name != null",
			doc:        map[string]interface{}{},
			shouldFail: true,
		},
		{
			name:       "valid - string equals",
			condition:  `$doc.status == "active"`,
			doc:        map[string]interface{}{"status": "active"},
			shouldFail: false,
		},
		{
			name:       "invalid - string not equals",
			condition:  `$doc.status == "active"`,
			doc:        map[string]interface{}{"status": "inactive"},
			shouldFail: true,
		},
		{
			name:       "valid - number greater than",
			condition:  "$doc.quantity > 0",
			doc:        map[string]interface{}{"quantity": 5},
			shouldFail: false,
		},
		{
			name:       "invalid - number not greater than",
			condition:  "$doc.quantity > 0",
			doc:        map[string]interface{}{"quantity": 0},
			shouldFail: true,
		},
		{
			name:       "valid - len greater than zero",
			condition:  "len($doc.items) > 0",
			doc:        map[string]interface{}{"items": []interface{}{"item1"}},
			shouldFail: false,
		},
		{
			name:       "invalid - len equals zero",
			condition:  "len($doc.items) > 0",
			doc:        map[string]interface{}{"items": []interface{}{}},
			shouldFail: true,
		},
		{
			name:       "valid - compound AND",
			condition:  `$doc.status == "active" && $doc.quantity > 0`,
			doc:        map[string]interface{}{"status": "active", "quantity": 5},
			shouldFail: false,
		},
		{
			name:       "invalid - compound AND (first fails)",
			condition:  `$doc.status == "active" && $doc.quantity > 0`,
			doc:        map[string]interface{}{"status": "inactive", "quantity": 5},
			shouldFail: true,
		},
		{
			name:       "valid - compound OR",
			condition:  `$doc.status == "active" || $doc.status == "pending"`,
			doc:        map[string]interface{}{"status": "pending"},
			shouldFail: false,
		},
		{
			name:       "invalid - compound OR (both fail)",
			condition:  `$doc.status == "active" || $doc.status == "pending"`,
			doc:        map[string]interface{}{"status": "closed"},
			shouldFail: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := &config.HooksConfig{
				Version: "1.0",
				Hooks: map[string]*config.CollectionHooks{
					"orders": {
						PreCreate: []*config.HookAction{
							{
								Action:    "validate",
								Condition: tt.condition,
								Error:     "Validation failed",
							},
						},
					},
				},
			}

			exec := NewExecutor(cfg, nil)

			opts := &ExecuteOpts{
				Collection: "orders",
				Event:      config.HookPreCreate,
				Document:   tt.doc,
			}

			result, err := exec.ExecuteHooks(context.Background(), opts)
			if err != nil {
				t.Fatalf("ExecuteHooks failed: %v", err)
			}

			if tt.shouldFail {
				if !result.Aborted {
					t.Error("Expected execution to be aborted")
				}
				if len(result.Errors) == 0 {
					t.Error("Expected validation errors")
				}
			} else {
				if result.Aborted {
					t.Error("Expected execution to not be aborted")
				}
				if len(result.Errors) > 0 {
					t.Errorf("Expected no errors, got: %v", result.Errors)
				}
			}
		})
	}
}

func TestExecuteValidateWithWhenCondition(t *testing.T) {
	// Test that validate action with 'when' field works for backward compatibility
	cfg := &config.HooksConfig{
		Version: "1.0",
		Hooks: map[string]*config.CollectionHooks{
			"orders": {
				PreUpdate: []*config.HookAction{
					{
						Action: "validate",
						When:   `$old.status == "delivered"`,
						Error:  "Cannot modify delivered orders",
					},
				},
			},
		},
	}

	exec := NewExecutor(cfg, nil)

	// Test when condition is met (should fail validation)
	opts := &ExecuteOpts{
		Collection: "orders",
		Event:      config.HookPreUpdate,
		Document:   map[string]interface{}{"name": "Updated Order"},
		OldDoc:     map[string]interface{}{"status": "delivered"},
	}

	result, err := exec.ExecuteHooks(context.Background(), opts)
	if err != nil {
		t.Fatalf("ExecuteHooks failed: %v", err)
	}

	if !result.Aborted {
		t.Error("Expected execution to be aborted when old.status is 'delivered'")
	}

	// Test when condition is not met (should pass)
	opts.OldDoc = map[string]interface{}{"status": "pending"}
	result, err = exec.ExecuteHooks(context.Background(), opts)
	if err != nil {
		t.Fatalf("ExecuteHooks failed: %v", err)
	}

	if result.Aborted {
		t.Error("Expected execution to not be aborted when old.status is 'pending'")
	}
}

func TestExecuteWithWhenCondition(t *testing.T) {
	// Test that actions with 'when' condition are only executed when condition is true
	cfg := &config.HooksConfig{
		Version: "1.0",
		Hooks: map[string]*config.CollectionHooks{
			"orders": {
				PreCreate: []*config.HookAction{
					{
						Action:    "set_field",
						Field:     "priority",
						Value:     "high",
						Condition: `$doc.total > 1000`,
					},
				},
			},
		},
	}

	exec := NewExecutor(cfg, nil)

	// Test when condition is met
	opts := &ExecuteOpts{
		Collection: "orders",
		Event:      config.HookPreCreate,
		Document:   map[string]interface{}{"total": 1500},
	}

	result, err := exec.ExecuteHooks(context.Background(), opts)
	if err != nil {
		t.Fatalf("ExecuteHooks failed: %v", err)
	}

	if result.Document["priority"] != "high" {
		t.Errorf("Expected priority to be 'high' when total > 1000, got '%v'", result.Document["priority"])
	}

	// Test when condition is not met
	opts.Document = map[string]interface{}{"total": 500}
	result, err = exec.ExecuteHooks(context.Background(), opts)
	if err != nil {
		t.Fatalf("ExecuteHooks failed: %v", err)
	}

	if result.Document["priority"] != nil {
		t.Errorf("Expected priority to not be set when total <= 1000, got '%v'", result.Document["priority"])
	}
}

func TestExecuteHTTPSync(t *testing.T) {
	// Create a test server
	var receivedBody map[string]interface{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" {
			t.Errorf("Expected POST method, got %s", r.Method)
		}
		if r.Header.Get("Content-Type") != "application/json" {
			t.Errorf("Expected Content-Type application/json, got %s", r.Header.Get("Content-Type"))
		}
		if r.Header.Get("X-Custom-Header") != "custom-value" {
			t.Errorf("Expected X-Custom-Header 'custom-value', got %s", r.Header.Get("X-Custom-Header"))
		}

		json.NewDecoder(r.Body).Decode(&receivedBody)
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	cfg := &config.HooksConfig{
		Version: "1.0",
		Hooks: map[string]*config.CollectionHooks{
			"orders": {
				PostCreate: []*config.HookAction{
					{
						Action: "http",
						Method: "POST",
						URL:    server.URL,
						Headers: map[string]string{
							"X-Custom-Header": "custom-value",
						},
						Body: map[string]interface{}{
							"event":    "order.created",
							"order_id": "$doc._id",
						},
						Timeout: 5000,
					},
				},
			},
		},
	}

	exec := NewExecutor(cfg, nil)

	opts := &ExecuteOpts{
		Collection: "orders",
		Event:      config.HookPostCreate,
		Document: map[string]interface{}{
			"_id":  "order123",
			"name": "Test Order",
		},
	}

	result, err := exec.ExecuteHooks(context.Background(), opts)
	if err != nil {
		t.Fatalf("ExecuteHooks failed: %v", err)
	}

	if result.Aborted {
		t.Error("Expected execution to not be aborted")
	}

	// Check that the webhook received the correct data
	if receivedBody["event"] != "order.created" {
		t.Errorf("Expected event 'order.created', got '%v'", receivedBody["event"])
	}
	if receivedBody["order_id"] != "order123" {
		t.Errorf("Expected order_id 'order123', got '%v'", receivedBody["order_id"])
	}
}

func TestExecuteHTTPAsync(t *testing.T) {
	called := make(chan bool, 1)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called <- true
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	cfg := &config.HooksConfig{
		Version: "1.0",
		Hooks: map[string]*config.CollectionHooks{
			"orders": {
				PostCreate: []*config.HookAction{
					{
						Action:  "http",
						Method:  "POST",
						URL:     server.URL,
						Async:   true,
						Timeout: 5000,
					},
				},
			},
		},
	}

	exec := NewExecutor(cfg, nil)

	opts := &ExecuteOpts{
		Collection: "orders",
		Event:      config.HookPostCreate,
		Document:   map[string]interface{}{"_id": "order123"},
	}

	result, err := exec.ExecuteHooks(context.Background(), opts)
	if err != nil {
		t.Fatalf("ExecuteHooks failed: %v", err)
	}

	if result.Aborted {
		t.Error("Expected execution to not be aborted")
	}

	// Wait for async call
	select {
	case <-called:
		// Success
	case <-time.After(2 * time.Second):
		t.Error("Async HTTP hook was not called within timeout")
	}
}

func TestExecuteHTTPWithRetry(t *testing.T) {
	attempts := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts++
		if attempts < 3 {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	cfg := &config.HooksConfig{
		Version: "1.0",
		Hooks: map[string]*config.CollectionHooks{
			"orders": {
				PostCreate: []*config.HookAction{
					{
						Action:  "http",
						Method:  "POST",
						URL:     server.URL,
						Timeout: 5000,
						Retry:   3,
					},
				},
			},
		},
	}

	exec := NewExecutor(cfg, nil)

	opts := &ExecuteOpts{
		Collection: "orders",
		Event:      config.HookPostCreate,
		Document:   map[string]interface{}{"_id": "order123"},
	}

	result, err := exec.ExecuteHooks(context.Background(), opts)
	if err != nil {
		t.Fatalf("ExecuteHooks failed: %v", err)
	}

	if result.Aborted {
		t.Error("Expected execution to not be aborted after retries")
	}

	if attempts != 3 {
		t.Errorf("Expected 3 attempts, got %d", attempts)
	}
}

func TestExecuteHTTPSyncFail(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer server.Close()

	cfg := &config.HooksConfig{
		Version: "1.0",
		Hooks: map[string]*config.CollectionHooks{
			"orders": {
				PostCreate: []*config.HookAction{
					{
						Action:  "http",
						Method:  "POST",
						URL:     server.URL,
						Timeout: 1000,
						OnError: "fail",
					},
				},
			},
		},
	}

	exec := NewExecutor(cfg, nil)

	opts := &ExecuteOpts{
		Collection: "orders",
		Event:      config.HookPostCreate,
		Document:   map[string]interface{}{"_id": "order123"},
	}

	result, err := exec.ExecuteHooks(context.Background(), opts)
	if err != nil {
		t.Fatalf("ExecuteHooks failed: %v", err)
	}

	if !result.Aborted {
		t.Error("Expected execution to be aborted on HTTP failure with on_error: fail")
	}

	if len(result.Errors) == 0 {
		t.Error("Expected HTTP errors to be recorded")
	}
}

func TestSubstituteVariables(t *testing.T) {
	hookCtx := &HookContext{
		Doc: map[string]interface{}{
			"_id":    "doc123",
			"name":   "Test Doc",
			"nested": map[string]interface{}{"field": "nested_value"},
		},
		Old: map[string]interface{}{
			"status": "pending",
		},
		New: map[string]interface{}{
			"status": "active",
		},
		User: &auth.AuthContext{
			UserID:   "user456",
			TenantID: "tenant789",
			Roles:    []string{"admin", "user"},
		},
		Now: time.Date(2024, 1, 15, 10, 30, 0, 0, time.UTC),
	}

	tests := []struct {
		name     string
		input    string
		expected interface{}
	}{
		{"doc field", "$doc._id", "doc123"},
		{"doc nested field", "$doc.nested.field", "nested_value"},
		{"old field", "$old.status", "pending"},
		{"new field", "$new.status", "active"},
		{"user id", "$user.id", "user456"},
		{"user tenant_id", "$user.tenant_id", "tenant789"},
		{"now", "$now", hookCtx.Now},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := SubstituteVariablesInString(tt.input, hookCtx)
			if result != tt.expected {
				t.Errorf("Expected '%v', got '%v'", tt.expected, result)
			}
		})
	}
}

func TestSubstituteVariablesInMap(t *testing.T) {
	hookCtx := &HookContext{
		Doc: map[string]interface{}{
			"_id":  "doc123",
			"name": "Test Doc",
		},
		User: &auth.AuthContext{
			UserID: "user456",
		},
	}

	input := map[string]interface{}{
		"event":   "test.event",
		"doc_id":  "$doc._id",
		"user_id": "$user.id",
		"static":  "static_value",
		"number":  42,
		"nested": map[string]interface{}{
			"inner_doc_id": "$doc._id",
		},
	}

	result := substituteVariablesInMap(input, hookCtx)

	if result["event"] != "test.event" {
		t.Errorf("Expected event 'test.event', got '%v'", result["event"])
	}
	if result["doc_id"] != "doc123" {
		t.Errorf("Expected doc_id 'doc123', got '%v'", result["doc_id"])
	}
	if result["user_id"] != "user456" {
		t.Errorf("Expected user_id 'user456', got '%v'", result["user_id"])
	}
	if result["static"] != "static_value" {
		t.Errorf("Expected static 'static_value', got '%v'", result["static"])
	}
	if result["number"] != 42 {
		t.Errorf("Expected number 42, got '%v'", result["number"])
	}

	nested, ok := result["nested"].(map[string]interface{})
	if !ok {
		t.Fatal("Expected nested to be a map")
	}
	if nested["inner_doc_id"] != "doc123" {
		t.Errorf("Expected inner_doc_id 'doc123', got '%v'", nested["inner_doc_id"])
	}
}

func TestEvaluateCondition(t *testing.T) {
	exec := NewExecutor(nil, nil)

	hookCtx := &HookContext{
		Doc: map[string]interface{}{
			"status":   "active",
			"quantity": 10,
			"items":    []interface{}{"a", "b", "c"},
			"name":     "Test",
		},
		Old: map[string]interface{}{
			"status": "pending",
		},
	}

	tests := []struct {
		name      string
		condition string
		expected  bool
		shouldErr bool
	}{
		{"equals string", `$doc.status == "active"`, true, false},
		{"not equals string", `$doc.status != "pending"`, true, false},
		{"equals null (false)", `$doc.name == null`, false, false},
		{"not equals null", `$doc.name != null`, true, false},
		{"greater than", `$doc.quantity > 5`, true, false},
		{"less than", `$doc.quantity < 5`, false, false},
		{"greater equal", `$doc.quantity >= 10`, true, false},
		{"less equal", `$doc.quantity <= 10`, true, false},
		{"len greater than zero", `len($doc.items) > 0`, true, false},
		{"len equals", `len($doc.items) == 3`, true, false},
		{"compound AND true", `$doc.status == "active" && $doc.quantity > 5`, true, false},
		{"compound AND false", `$doc.status == "active" && $doc.quantity < 5`, false, false},
		{"compound OR true", `$doc.status == "pending" || $doc.quantity > 5`, true, false},
		{"compound OR false", `$doc.status == "pending" || $doc.quantity < 5`, false, false},
		{"variable comparison", `$doc.status != $old.status`, true, false},
		{"boolean true", "true", true, false},
		{"boolean false", "false", false, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := exec.evaluateCondition(tt.condition, hookCtx)
			if tt.shouldErr {
				if err == nil {
					t.Error("Expected error")
				}
			} else {
				if err != nil {
					t.Errorf("Unexpected error: %v", err)
				}
				if result != tt.expected {
					t.Errorf("Expected %v, got %v", tt.expected, result)
				}
			}
		})
	}
}

func TestGetNestedField(t *testing.T) {
	doc := map[string]interface{}{
		"simple": "value",
		"nested": map[string]interface{}{
			"level1": map[string]interface{}{
				"level2": "deep_value",
			},
		},
		"array": []interface{}{"a", "b"},
	}

	t.Run("simple field", func(t *testing.T) {
		result := getNestedField(doc, "simple")
		if result != "value" {
			t.Errorf("Expected 'value', got '%v'", result)
		}
	})

	t.Run("nested one level", func(t *testing.T) {
		result := getNestedField(doc, "nested.level1")
		resultMap, ok := result.(map[string]interface{})
		if !ok {
			t.Fatal("Expected result to be a map")
		}
		if resultMap["level2"] != "deep_value" {
			t.Errorf("Expected level2 to be 'deep_value', got '%v'", resultMap["level2"])
		}
	})

	t.Run("nested two levels", func(t *testing.T) {
		result := getNestedField(doc, "nested.level1.level2")
		if result != "deep_value" {
			t.Errorf("Expected 'deep_value', got '%v'", result)
		}
	})

	t.Run("non-existent", func(t *testing.T) {
		result := getNestedField(doc, "nonexistent")
		if result != nil {
			t.Errorf("Expected nil, got '%v'", result)
		}
	})

	t.Run("non-existent nested", func(t *testing.T) {
		result := getNestedField(doc, "nested.nonexistent")
		if result != nil {
			t.Errorf("Expected nil, got '%v'", result)
		}
	})

	t.Run("array field", func(t *testing.T) {
		result := getNestedField(doc, "array")
		resultArr, ok := result.([]interface{})
		if !ok {
			t.Fatal("Expected result to be an array")
		}
		if len(resultArr) != 2 {
			t.Errorf("Expected 2 elements, got %d", len(resultArr))
		}
	})
}

func TestSetNestedField(t *testing.T) {
	t.Run("simple field", func(t *testing.T) {
		doc := map[string]interface{}{}
		setNestedField(doc, "name", "value")
		if doc["name"] != "value" {
			t.Errorf("Expected 'value', got '%v'", doc["name"])
		}
	})

	t.Run("nested field creates intermediate maps", func(t *testing.T) {
		doc := map[string]interface{}{}
		setNestedField(doc, "a.b.c", "deep")

		a, ok := doc["a"].(map[string]interface{})
		if !ok {
			t.Fatal("Expected 'a' to be a map")
		}
		b, ok := a["b"].(map[string]interface{})
		if !ok {
			t.Fatal("Expected 'b' to be a map")
		}
		if b["c"] != "deep" {
			t.Errorf("Expected 'deep', got '%v'", b["c"])
		}
	})

	t.Run("overwrite existing nested", func(t *testing.T) {
		doc := map[string]interface{}{
			"a": map[string]interface{}{
				"b": "old_value",
			},
		}
		setNestedField(doc, "a.b", "new_value")

		a := doc["a"].(map[string]interface{})
		if a["b"] != "new_value" {
			t.Errorf("Expected 'new_value', got '%v'", a["b"])
		}
	})
}

func TestNoHooksConfig(t *testing.T) {
	exec := NewExecutor(nil, nil)

	opts := &ExecuteOpts{
		Collection: "orders",
		Event:      config.HookPreCreate,
		Document:   map[string]interface{}{"name": "Test"},
	}

	result, err := exec.ExecuteHooks(context.Background(), opts)
	if err != nil {
		t.Fatalf("ExecuteHooks failed: %v", err)
	}

	if result.Document["name"] != "Test" {
		t.Error("Expected document to be unchanged")
	}
}

func TestNoHooksForCollection(t *testing.T) {
	cfg := &config.HooksConfig{
		Version: "1.0",
		Hooks: map[string]*config.CollectionHooks{
			"other_collection": {
				PreCreate: []*config.HookAction{
					{Action: "set_field", Field: "test", Value: "value"},
				},
			},
		},
	}

	exec := NewExecutor(cfg, nil)

	opts := &ExecuteOpts{
		Collection: "orders",
		Event:      config.HookPreCreate,
		Document:   map[string]interface{}{"name": "Test"},
	}

	result, err := exec.ExecuteHooks(context.Background(), opts)
	if err != nil {
		t.Fatalf("ExecuteHooks failed: %v", err)
	}

	if result.Document["name"] != "Test" {
		t.Error("Expected document to be unchanged")
	}
	if result.Document["test"] != nil {
		t.Error("Expected 'test' field to not be set")
	}
}

func TestHookError(t *testing.T) {
	err := HookError{
		Action:  "validate",
		Field:   "email",
		Message: "Email is required",
	}

	expected := "validate: email - Email is required"
	if err.Error() != expected {
		t.Errorf("Expected '%s', got '%s'", expected, err.Error())
	}

	errNoField := HookError{
		Action:  "validate",
		Message: "Validation failed",
	}

	expectedNoField := "validate: Validation failed"
	if errNoField.Error() != expectedNoField {
		t.Errorf("Expected '%s', got '%s'", expectedNoField, errNoField.Error())
	}
}

func TestChangesContext(t *testing.T) {
	hookCtx := &HookContext{
		Doc: map[string]interface{}{"_id": "doc123"},
		Changes: []version.FieldChange{
			{Field: "status", Op: "set", From: "pending", To: "active"},
			{Field: "updated_at", Op: "set", From: nil, To: "2024-01-15"},
		},
	}

	result := SubstituteVariablesInString("$changes", hookCtx)

	changes, ok := result.([]interface{})
	if !ok {
		t.Fatalf("Expected $changes to be []interface{}, got %T", result)
	}

	if len(changes) != 2 {
		t.Errorf("Expected 2 changes, got %d", len(changes))
	}

	change1, ok := changes[0].(map[string]interface{})
	if !ok {
		t.Fatal("Expected first change to be a map")
	}

	if change1["field"] != "status" {
		t.Errorf("Expected field 'status', got '%v'", change1["field"])
	}
	if change1["from"] != "pending" {
		t.Errorf("Expected from 'pending', got '%v'", change1["from"])
	}
	if change1["to"] != "active" {
		t.Errorf("Expected to 'active', got '%v'", change1["to"])
	}
}

func TestMultipleHooksExecuteInOrder(t *testing.T) {
	cfg := &config.HooksConfig{
		Version: "1.0",
		Hooks: map[string]*config.CollectionHooks{
			"orders": {
				PreCreate: []*config.HookAction{
					{Action: "set_field", Field: "step1", Value: "done"},
					{Action: "set_field", Field: "step2", Value: "done"},
					{Action: "set_field", Field: "step3", Value: "done"},
				},
			},
		},
	}

	exec := NewExecutor(cfg, nil)

	opts := &ExecuteOpts{
		Collection: "orders",
		Event:      config.HookPreCreate,
		Document:   map[string]interface{}{},
	}

	result, err := exec.ExecuteHooks(context.Background(), opts)
	if err != nil {
		t.Fatalf("ExecuteHooks failed: %v", err)
	}

	if result.Document["step1"] != "done" {
		t.Error("Expected step1 to be done")
	}
	if result.Document["step2"] != "done" {
		t.Error("Expected step2 to be done")
	}
	if result.Document["step3"] != "done" {
		t.Error("Expected step3 to be done")
	}
}

func TestValidationAbortsExecution(t *testing.T) {
	cfg := &config.HooksConfig{
		Version: "1.0",
		Hooks: map[string]*config.CollectionHooks{
			"orders": {
				PreCreate: []*config.HookAction{
					{Action: "set_field", Field: "before", Value: "done"},
					{Action: "validate", Condition: "$doc.valid != null", Error: "Not valid"},
					{Action: "set_field", Field: "after", Value: "done"},
				},
			},
		},
	}

	exec := NewExecutor(cfg, nil)

	opts := &ExecuteOpts{
		Collection: "orders",
		Event:      config.HookPreCreate,
		Document:   map[string]interface{}{},
	}

	result, err := exec.ExecuteHooks(context.Background(), opts)
	if err != nil {
		t.Fatalf("ExecuteHooks failed: %v", err)
	}

	if !result.Aborted {
		t.Error("Expected execution to be aborted")
	}

	if result.Document["before"] != "done" {
		t.Error("Expected 'before' to be set before validation")
	}

	if result.Document["after"] != nil {
		t.Error("Expected 'after' to not be set after failed validation")
	}
}

func TestIsTruthy(t *testing.T) {
	tests := []struct {
		name     string
		value    interface{}
		expected bool
	}{
		{"nil", nil, false},
		{"empty string", "", false},
		{"non-empty string", "hello", true},
		{"zero int", 0, false},
		{"non-zero int", 42, true},
		{"false bool", false, false},
		{"true bool", true, true},
		{"empty slice", []interface{}{}, false},
		{"non-empty slice", []interface{}{1}, true},
		{"empty map", map[string]interface{}{}, false},
		{"non-empty map", map[string]interface{}{"a": 1}, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := isTruthy(tt.value)
			if result != tt.expected {
				t.Errorf("Expected %v, got %v", tt.expected, result)
			}
		})
	}
}

func TestCompareInts(t *testing.T) {
	tests := []struct {
		a, b     int
		op       string
		expected bool
	}{
		{5, 5, "==", true},
		{5, 3, "==", false},
		{5, 3, "!=", true},
		{5, 5, "!=", false},
		{5, 3, ">", true},
		{3, 5, ">", false},
		{3, 5, "<", true},
		{5, 3, "<", false},
		{5, 5, ">=", true},
		{5, 3, ">=", true},
		{3, 5, ">=", false},
		{5, 5, "<=", true},
		{3, 5, "<=", true},
		{5, 3, "<=", false},
	}

	for _, tt := range tests {
		t.Run(tt.op, func(t *testing.T) {
			result := compareInts(tt.a, tt.op, tt.b)
			if result != tt.expected {
				t.Errorf("compareInts(%d, %s, %d) = %v, expected %v", tt.a, tt.op, tt.b, result, tt.expected)
			}
		})
	}
}

func TestToFloat64(t *testing.T) {
	tests := []struct {
		name     string
		value    interface{}
		expected float64
	}{
		{"float64", float64(3.14), 3.14},
		{"float32", float32(2.5), 2.5},
		{"int", int(42), 42},
		{"int32", int32(100), 100},
		{"int64", int64(1000), 1000},
		{"string number", "123.45", 123.45},
		{"string invalid", "not a number", 0},
		{"nil", nil, 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := toFloat64(tt.value)
			if result != tt.expected {
				t.Errorf("Expected %v, got %v", tt.expected, result)
			}
		})
	}
}

// MockStore is a mock implementation of store.DataStore for testing
type MockStore struct {
	existsFunc func(ctx context.Context, collection string, filter bson.M) (bool, error)
}

func (m *MockStore) Connect(ctx context.Context) error    { return nil }
func (m *MockStore) Disconnect(ctx context.Context) error { return nil }
func (m *MockStore) Ping(ctx context.Context) error       { return nil }
func (m *MockStore) IsConnected() bool                    { return true }
func (m *MockStore) Create(ctx context.Context, collection string, doc map[string]interface{}) (string, error) {
	return "", nil
}
func (m *MockStore) Get(ctx context.Context, collection string, id string) (map[string]interface{}, error) {
	return nil, nil
}
func (m *MockStore) Update(ctx context.Context, collection string, id string, doc map[string]interface{}) error {
	return nil
}
func (m *MockStore) Delete(ctx context.Context, collection string, id string) error { return nil }
func (m *MockStore) CreateMany(ctx context.Context, collection string, docs []map[string]interface{}) ([]string, error) {
	return nil, nil
}
func (m *MockStore) InsertMany(ctx context.Context, collection string, docs []interface{}) error {
	return nil
}
func (m *MockStore) UpdateMany(ctx context.Context, collection string, filter bson.M, update bson.M) (int64, error) {
	return 0, nil
}
func (m *MockStore) DeleteMany(ctx context.Context, collection string, filter bson.M) (int64, error) {
	return 0, nil
}
func (m *MockStore) Find(ctx context.Context, collection string, filter bson.M, opts *store.FindOptions) ([]map[string]interface{}, error) {
	return nil, nil
}
func (m *MockStore) FindOne(ctx context.Context, collection string, filter bson.M) (map[string]interface{}, error) {
	return nil, nil
}
func (m *MockStore) Count(ctx context.Context, collection string, filter bson.M) (int64, error) {
	return 0, nil
}
func (m *MockStore) Aggregate(ctx context.Context, collection string, pipeline []bson.M) ([]map[string]interface{}, error) {
	return nil, nil
}
func (m *MockStore) Exists(ctx context.Context, collection string, filter bson.M) (bool, error) {
	if m.existsFunc != nil {
		return m.existsFunc(ctx, collection, filter)
	}
	return false, nil
}
func (m *MockStore) EnsureIndexes(ctx context.Context, collection string, indexes []store.IndexConfig) error {
	return nil
}
func (m *MockStore) Collection(name string) *mongo.Collection { return nil }
func (m *MockStore) Database() *mongo.Database                { return nil }

func TestExecuteValidateRef(t *testing.T) {
	mockStore := &MockStore{
		existsFunc: func(ctx context.Context, collection string, filter bson.M) (bool, error) {
			// Return true for customer123, false for everything else
			if collection == "customers" {
				if id, ok := filter["_id"].(string); ok && id == "customer123" {
					return true, nil
				}
			}
			return false, nil
		},
	}

	cfg := &config.HooksConfig{
		Version: "1.0",
		Hooks: map[string]*config.CollectionHooks{
			"orders": {
				PreCreate: []*config.HookAction{
					{
						Action:     "validate_ref",
						Field:      "customer_id",
						Collection: "customers",
						Error:      "Customer not found",
					},
				},
			},
		},
	}

	exec := NewExecutor(cfg, mockStore)

	// Test with valid reference
	t.Run("valid reference", func(t *testing.T) {
		opts := &ExecuteOpts{
			Collection: "orders",
			Event:      config.HookPreCreate,
			Document: map[string]interface{}{
				"customer_id": "customer123",
			},
		}

		result, err := exec.ExecuteHooks(context.Background(), opts)
		if err != nil {
			t.Fatalf("ExecuteHooks failed: %v", err)
		}

		if result.Aborted {
			t.Error("Expected execution to not be aborted for valid reference")
		}
	})

	// Test with invalid reference
	t.Run("invalid reference", func(t *testing.T) {
		opts := &ExecuteOpts{
			Collection: "orders",
			Event:      config.HookPreCreate,
			Document: map[string]interface{}{
				"customer_id": "nonexistent",
			},
		}

		result, err := exec.ExecuteHooks(context.Background(), opts)
		if err != nil {
			t.Fatalf("ExecuteHooks failed: %v", err)
		}

		if !result.Aborted {
			t.Error("Expected execution to be aborted for invalid reference")
		}

		if len(result.Errors) == 0 {
			t.Error("Expected validation error")
		} else if result.Errors[0].Message != "Customer not found" {
			t.Errorf("Expected error message 'Customer not found', got '%s'", result.Errors[0].Message)
		}
	})

	// Test with optional reference (nil value)
	t.Run("optional reference nil", func(t *testing.T) {
		cfg := &config.HooksConfig{
			Version: "1.0",
			Hooks: map[string]*config.CollectionHooks{
				"orders": {
					PreCreate: []*config.HookAction{
						{
							Action:     "validate_ref",
							Field:      "manager_id",
							Collection: "users",
							Optional:   true,
							Error:      "Manager not found",
						},
					},
				},
			},
		}

		exec := NewExecutor(cfg, mockStore)
		opts := &ExecuteOpts{
			Collection: "orders",
			Event:      config.HookPreCreate,
			Document:   map[string]interface{}{},
		}

		result, err := exec.ExecuteHooks(context.Background(), opts)
		if err != nil {
			t.Fatalf("ExecuteHooks failed: %v", err)
		}

		if result.Aborted {
			t.Error("Expected optional reference with nil value to not abort")
		}
	})
}

func TestExecuteValidateUnique(t *testing.T) {
	existingEmails := map[string]bool{
		"existing@example.com": true,
	}

	mockStore := &MockStore{
		existsFunc: func(ctx context.Context, collection string, filter bson.M) (bool, error) {
			if collection == "users" {
				if email, ok := filter["email"].(string); ok {
					return existingEmails[email], nil
				}
			}
			return false, nil
		},
	}

	cfg := &config.HooksConfig{
		Version: "1.0",
		Hooks: map[string]*config.CollectionHooks{
			"users": {
				PreCreate: []*config.HookAction{
					{
						Action: "validate_unique",
						Fields: []string{"email"},
						Error:  "Email already exists",
					},
				},
			},
		},
	}

	exec := NewExecutor(cfg, mockStore)

	// Test with unique email
	t.Run("unique email", func(t *testing.T) {
		opts := &ExecuteOpts{
			Collection: "users",
			Event:      config.HookPreCreate,
			Document: map[string]interface{}{
				"email": "new@example.com",
			},
		}

		result, err := exec.ExecuteHooks(context.Background(), opts)
		if err != nil {
			t.Fatalf("ExecuteHooks failed: %v", err)
		}

		if result.Aborted {
			t.Error("Expected execution to not be aborted for unique email")
		}
	})

	// Test with duplicate email
	t.Run("duplicate email", func(t *testing.T) {
		opts := &ExecuteOpts{
			Collection: "users",
			Event:      config.HookPreCreate,
			Document: map[string]interface{}{
				"email": "existing@example.com",
			},
		}

		result, err := exec.ExecuteHooks(context.Background(), opts)
		if err != nil {
			t.Fatalf("ExecuteHooks failed: %v", err)
		}

		if !result.Aborted {
			t.Error("Expected execution to be aborted for duplicate email")
		}

		if len(result.Errors) == 0 {
			t.Error("Expected validation error")
		} else if result.Errors[0].Message != "Email already exists" {
			t.Errorf("Expected error message 'Email already exists', got '%s'", result.Errors[0].Message)
		}
	})
}
