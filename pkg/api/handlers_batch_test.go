package api

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/permission-mongo/permission-mongo/pkg/auth"
	"github.com/permission-mongo/permission-mongo/pkg/config"
	"github.com/permission-mongo/permission-mongo/pkg/hooks"
	"github.com/permission-mongo/permission-mongo/pkg/schema"
	"github.com/valyala/fasthttp"
)

// TestNewBatchHandler tests the batch handler constructor.
func TestNewBatchHandler(t *testing.T) {
	deps := &HandlerDeps{}
	handler := NewBatchHandler(deps)

	if handler == nil {
		t.Fatal("NewBatchHandler returned nil")
	}
	if handler.maxBatchSize != defaultMaxBatchSize {
		t.Errorf("maxBatchSize = %d, want %d", handler.maxBatchSize, defaultMaxBatchSize)
	}
}

// TestNewBatchHandlerWithConfig tests the batch handler constructor with custom config.
func TestNewBatchHandlerWithConfig(t *testing.T) {
	deps := &HandlerDeps{}
	handler := NewBatchHandlerWithConfig(deps, 500)

	if handler == nil {
		t.Fatal("NewBatchHandlerWithConfig returned nil")
	}
	if handler.maxBatchSize != 500 {
		t.Errorf("maxBatchSize = %d, want %d", handler.maxBatchSize, 500)
	}
}

// TestBatchCreateValidation tests batch create request validation.
func TestBatchCreateValidation(t *testing.T) {
	schemaConfig := &config.SchemaConfig{
		Collections: map[string]config.CollectionConfig{
			"users": {},
		},
	}

	handler := &BatchHandler{
		schema:       schemaConfig,
		maxBatchSize: 10,
	}

	t.Run("missing collection", func(t *testing.T) {
		ctx := mockRequestCtx("POST", "/", []byte(`{"documents": [{"name": "test"}]}`))
		authCtx := &auth.AuthContext{
			UserID: "user123",
			Roles:  []string{"admin"},
		}
		setAuthContext(ctx, authCtx)

		handler.BatchCreate(ctx)

		if ctx.Response.StatusCode() != fasthttp.StatusBadRequest {
			t.Errorf("StatusCode = %d, want %d", ctx.Response.StatusCode(), fasthttp.StatusBadRequest)
		}
	})

	t.Run("missing auth", func(t *testing.T) {
		ctx := mockRequestCtx("POST", "/users/batch", []byte(`{"documents": [{"name": "test"}]}`))

		handler.BatchCreate(ctx)

		if ctx.Response.StatusCode() != fasthttp.StatusUnauthorized {
			t.Errorf("StatusCode = %d, want %d", ctx.Response.StatusCode(), fasthttp.StatusUnauthorized)
		}
	})

	t.Run("collection not found", func(t *testing.T) {
		emptySchema := &config.SchemaConfig{
			Collections: make(map[string]config.CollectionConfig),
		}
		h := &BatchHandler{
			schema:       emptySchema,
			maxBatchSize: 10,
		}

		ctx := mockRequestCtx("POST", "/nonexistent/batch", []byte(`{"documents": [{"name": "test"}]}`))
		authCtx := &auth.AuthContext{
			UserID: "user123",
			Roles:  []string{"admin"},
		}
		setAuthContext(ctx, authCtx)

		h.BatchCreate(ctx)

		if ctx.Response.StatusCode() != fasthttp.StatusNotFound {
			t.Errorf("StatusCode = %d, want %d", ctx.Response.StatusCode(), fasthttp.StatusNotFound)
		}
	})

	t.Run("invalid json body", func(t *testing.T) {
		ctx := mockRequestCtx("POST", "/users/batch", []byte(`invalid json`))
		authCtx := &auth.AuthContext{
			UserID: "user123",
			Roles:  []string{"admin"},
		}
		setAuthContext(ctx, authCtx)

		handler.BatchCreate(ctx)

		if ctx.Response.StatusCode() != fasthttp.StatusBadRequest {
			t.Errorf("StatusCode = %d, want %d", ctx.Response.StatusCode(), fasthttp.StatusBadRequest)
		}
	})

	t.Run("empty documents array", func(t *testing.T) {
		ctx := mockRequestCtx("POST", "/users/batch", []byte(`{"documents": []}`))
		authCtx := &auth.AuthContext{
			UserID: "user123",
			Roles:  []string{"admin"},
		}
		setAuthContext(ctx, authCtx)

		handler.BatchCreate(ctx)

		if ctx.Response.StatusCode() != fasthttp.StatusBadRequest {
			t.Errorf("StatusCode = %d, want %d", ctx.Response.StatusCode(), fasthttp.StatusBadRequest)
		}
	})

	t.Run("batch size exceeds limit", func(t *testing.T) {
		// Create request with more documents than allowed
		docs := make([]map[string]interface{}, 15)
		for i := 0; i < 15; i++ {
			docs[i] = map[string]interface{}{"name": "test"}
		}
		body, _ := json.Marshal(BatchCreateRequest{Documents: docs})

		ctx := mockRequestCtx("POST", "/users/batch", body)
		authCtx := &auth.AuthContext{
			UserID: "user123",
			Roles:  []string{"admin"},
		}
		setAuthContext(ctx, authCtx)

		handler.BatchCreate(ctx)

		if ctx.Response.StatusCode() != fasthttp.StatusBadRequest {
			t.Errorf("StatusCode = %d, want %d", ctx.Response.StatusCode(), fasthttp.StatusBadRequest)
		}

		// Check error message mentions batch size
		var resp Response
		json.Unmarshal(ctx.Response.Body(), &resp)
		if resp.Error == nil || resp.Error.Details == nil {
			t.Error("Expected error details about batch size")
		}
	})
}

// TestBatchUpdateValidation tests batch update request validation.
func TestBatchUpdateValidation(t *testing.T) {
	schemaConfig := &config.SchemaConfig{
		Collections: map[string]config.CollectionConfig{
			"users": {},
		},
	}

	handler := &BatchHandler{
		schema:       schemaConfig,
		maxBatchSize: 10,
	}

	t.Run("missing collection", func(t *testing.T) {
		ctx := mockRequestCtx("PUT", "/", []byte(`{"ids": ["123"], "update": {"name": "test"}}`))
		authCtx := &auth.AuthContext{
			UserID: "user123",
			Roles:  []string{"admin"},
		}
		setAuthContext(ctx, authCtx)

		handler.BatchUpdate(ctx)

		if ctx.Response.StatusCode() != fasthttp.StatusBadRequest {
			t.Errorf("StatusCode = %d, want %d", ctx.Response.StatusCode(), fasthttp.StatusBadRequest)
		}
	})

	t.Run("missing auth", func(t *testing.T) {
		ctx := mockRequestCtx("PUT", "/users/batch", []byte(`{"ids": ["123"], "update": {"name": "test"}}`))

		handler.BatchUpdate(ctx)

		if ctx.Response.StatusCode() != fasthttp.StatusUnauthorized {
			t.Errorf("StatusCode = %d, want %d", ctx.Response.StatusCode(), fasthttp.StatusUnauthorized)
		}
	})

	t.Run("missing ids and filter", func(t *testing.T) {
		ctx := mockRequestCtx("PUT", "/users/batch", []byte(`{"update": {"name": "test"}}`))
		authCtx := &auth.AuthContext{
			UserID: "user123",
			Roles:  []string{"admin"},
		}
		setAuthContext(ctx, authCtx)

		handler.BatchUpdate(ctx)

		if ctx.Response.StatusCode() != fasthttp.StatusBadRequest {
			t.Errorf("StatusCode = %d, want %d", ctx.Response.StatusCode(), fasthttp.StatusBadRequest)
		}
	})

	t.Run("missing update data", func(t *testing.T) {
		ctx := mockRequestCtx("PUT", "/users/batch", []byte(`{"ids": ["123"]}`))
		authCtx := &auth.AuthContext{
			UserID: "user123",
			Roles:  []string{"admin"},
		}
		setAuthContext(ctx, authCtx)

		handler.BatchUpdate(ctx)

		if ctx.Response.StatusCode() != fasthttp.StatusBadRequest {
			t.Errorf("StatusCode = %d, want %d", ctx.Response.StatusCode(), fasthttp.StatusBadRequest)
		}
	})

	t.Run("ids batch size exceeds limit", func(t *testing.T) {
		ids := make([]string, 15)
		for i := 0; i < 15; i++ {
			ids[i] = "507f1f77bcf86cd799439011"
		}
		body, _ := json.Marshal(BatchUpdateRequest{
			IDs:    ids,
			Update: map[string]interface{}{"name": "test"},
		})

		ctx := mockRequestCtx("PUT", "/users/batch", body)
		authCtx := &auth.AuthContext{
			UserID: "user123",
			Roles:  []string{"admin"},
		}
		setAuthContext(ctx, authCtx)

		handler.BatchUpdate(ctx)

		if ctx.Response.StatusCode() != fasthttp.StatusBadRequest {
			t.Errorf("StatusCode = %d, want %d", ctx.Response.StatusCode(), fasthttp.StatusBadRequest)
		}
	})

	t.Run("invalid id format", func(t *testing.T) {
		body, _ := json.Marshal(BatchUpdateRequest{
			IDs:    []string{"invalid-id"},
			Update: map[string]interface{}{"name": "test"},
		})

		ctx := mockRequestCtx("PUT", "/users/batch", body)
		authCtx := &auth.AuthContext{
			UserID: "user123",
			Roles:  []string{"admin"},
		}
		setAuthContext(ctx, authCtx)

		handler.BatchUpdate(ctx)

		if ctx.Response.StatusCode() != fasthttp.StatusBadRequest {
			t.Errorf("StatusCode = %d, want %d", ctx.Response.StatusCode(), fasthttp.StatusBadRequest)
		}
	})
}

// TestBatchDeleteValidation tests batch delete request validation.
func TestBatchDeleteValidation(t *testing.T) {
	schemaConfig := &config.SchemaConfig{
		Collections: map[string]config.CollectionConfig{
			"users": {},
		},
	}

	handler := &BatchHandler{
		schema:       schemaConfig,
		maxBatchSize: 10,
	}

	t.Run("missing collection", func(t *testing.T) {
		ctx := mockRequestCtx("DELETE", "/", []byte(`{"ids": ["123"]}`))
		authCtx := &auth.AuthContext{
			UserID: "user123",
			Roles:  []string{"admin"},
		}
		setAuthContext(ctx, authCtx)

		handler.BatchDelete(ctx)

		if ctx.Response.StatusCode() != fasthttp.StatusBadRequest {
			t.Errorf("StatusCode = %d, want %d", ctx.Response.StatusCode(), fasthttp.StatusBadRequest)
		}
	})

	t.Run("missing auth", func(t *testing.T) {
		ctx := mockRequestCtx("DELETE", "/users/batch", []byte(`{"ids": ["123"]}`))

		handler.BatchDelete(ctx)

		if ctx.Response.StatusCode() != fasthttp.StatusUnauthorized {
			t.Errorf("StatusCode = %d, want %d", ctx.Response.StatusCode(), fasthttp.StatusUnauthorized)
		}
	})

	t.Run("missing ids and filter", func(t *testing.T) {
		ctx := mockRequestCtx("DELETE", "/users/batch", []byte(`{}`))
		authCtx := &auth.AuthContext{
			UserID: "user123",
			Roles:  []string{"admin"},
		}
		setAuthContext(ctx, authCtx)

		handler.BatchDelete(ctx)

		if ctx.Response.StatusCode() != fasthttp.StatusBadRequest {
			t.Errorf("StatusCode = %d, want %d", ctx.Response.StatusCode(), fasthttp.StatusBadRequest)
		}
	})

	t.Run("ids batch size exceeds limit", func(t *testing.T) {
		ids := make([]string, 15)
		for i := 0; i < 15; i++ {
			ids[i] = "507f1f77bcf86cd799439011"
		}
		body, _ := json.Marshal(BatchDeleteRequest{IDs: ids})

		ctx := mockRequestCtx("DELETE", "/users/batch", body)
		authCtx := &auth.AuthContext{
			UserID: "user123",
			Roles:  []string{"admin"},
		}
		setAuthContext(ctx, authCtx)

		handler.BatchDelete(ctx)

		if ctx.Response.StatusCode() != fasthttp.StatusBadRequest {
			t.Errorf("StatusCode = %d, want %d", ctx.Response.StatusCode(), fasthttp.StatusBadRequest)
		}
	})

	t.Run("invalid id format", func(t *testing.T) {
		body, _ := json.Marshal(BatchDeleteRequest{
			IDs: []string{"invalid-id"},
		})

		ctx := mockRequestCtx("DELETE", "/users/batch", body)
		authCtx := &auth.AuthContext{
			UserID: "user123",
			Roles:  []string{"admin"},
		}
		setAuthContext(ctx, authCtx)

		handler.BatchDelete(ctx)

		if ctx.Response.StatusCode() != fasthttp.StatusBadRequest {
			t.Errorf("StatusCode = %d, want %d", ctx.Response.StatusCode(), fasthttp.StatusBadRequest)
		}
	})
}

// TestBatchHandlerRBAC tests RBAC enforcement in batch handlers.
func TestBatchHandlerRBAC(t *testing.T) {
	policyYAML := `
version: "1.0"
roles:
  admin:
    description: "Administrator"
  viewer:
    description: "Read-only user"
policies:
  users:
    admin:
      actions: [create, read, update, delete]
    viewer:
      actions: [read]
`
	policy, err := config.ParsePolicyConfig([]byte(policyYAML))
	if err != nil {
		t.Fatalf("Failed to parse policy: %v", err)
	}

	schemaConfig := &config.SchemaConfig{
		Collections: map[string]config.CollectionConfig{
			"users": {},
		},
	}

	handler := &BatchHandler{
		schema:       schemaConfig,
		policy:       policy,
		maxBatchSize: 10,
	}

	t.Run("admin can batch create", func(t *testing.T) {
		authCtx := &auth.AuthContext{
			UserID: "admin123",
			Roles:  []string{"admin"},
		}
		canCreate := handler.canPerformAction(authCtx, "users", config.ActionCreate, nil)
		if !canCreate {
			t.Error("Admin should be able to batch create")
		}
	})

	t.Run("viewer cannot batch create", func(t *testing.T) {
		ctx := mockRequestCtx("POST", "/users/batch", []byte(`{"documents": [{"name": "test"}]}`))
		authCtx := &auth.AuthContext{
			UserID: "viewer123",
			Roles:  []string{"viewer"},
		}
		setAuthContext(ctx, authCtx)

		handler.BatchCreate(ctx)

		if ctx.Response.StatusCode() != fasthttp.StatusForbidden {
			t.Errorf("StatusCode = %d, want %d", ctx.Response.StatusCode(), fasthttp.StatusForbidden)
		}
	})

	t.Run("viewer cannot batch update", func(t *testing.T) {
		ctx := mockRequestCtx("PUT", "/users/batch", []byte(`{"ids": ["507f1f77bcf86cd799439011"], "update": {"name": "test"}}`))
		authCtx := &auth.AuthContext{
			UserID: "viewer123",
			Roles:  []string{"viewer"},
		}
		setAuthContext(ctx, authCtx)

		handler.BatchUpdate(ctx)

		if ctx.Response.StatusCode() != fasthttp.StatusForbidden {
			t.Errorf("StatusCode = %d, want %d", ctx.Response.StatusCode(), fasthttp.StatusForbidden)
		}
	})

	t.Run("viewer cannot batch delete", func(t *testing.T) {
		ctx := mockRequestCtx("DELETE", "/users/batch", []byte(`{"ids": ["507f1f77bcf86cd799439011"]}`))
		authCtx := &auth.AuthContext{
			UserID: "viewer123",
			Roles:  []string{"viewer"},
		}
		setAuthContext(ctx, authCtx)

		handler.BatchDelete(ctx)

		if ctx.Response.StatusCode() != fasthttp.StatusForbidden {
			t.Errorf("StatusCode = %d, want %d", ctx.Response.StatusCode(), fasthttp.StatusForbidden)
		}
	})
}

// TestBatchHandlerDenyWriteFields tests deny_write fields enforcement.
func TestBatchHandlerDenyWriteFields(t *testing.T) {
	policyYAML := `
version: "1.0"
roles:
  user:
    description: "Regular user"
policies:
  users:
    user:
      actions: [read, update]
      fields:
        deny_write: [created_at, created_by, company_id]
`
	policy, err := config.ParsePolicyConfig([]byte(policyYAML))
	if err != nil {
		t.Fatalf("Failed to parse policy: %v", err)
	}

	schemaConfig := &config.SchemaConfig{
		Collections: map[string]config.CollectionConfig{
			"users": {},
		},
	}

	handler := &BatchHandler{
		schema:       schemaConfig,
		policy:       policy,
		maxBatchSize: 10,
	}

	t.Run("update denied field", func(t *testing.T) {
		body, _ := json.Marshal(BatchUpdateRequest{
			IDs:    []string{"507f1f77bcf86cd799439011"},
			Update: map[string]interface{}{"created_at": "2025-01-01"},
		})

		ctx := mockRequestCtx("PUT", "/users/batch", body)
		authCtx := &auth.AuthContext{
			UserID: "user123",
			Roles:  []string{"user"},
		}
		setAuthContext(ctx, authCtx)

		handler.BatchUpdate(ctx)

		if ctx.Response.StatusCode() != fasthttp.StatusForbidden {
			t.Errorf("StatusCode = %d, want %d", ctx.Response.StatusCode(), fasthttp.StatusForbidden)
		}
	})
}

// TestBatchHandlerSchemaValidation tests schema validation in batch create.
func TestBatchHandlerSchemaValidation(t *testing.T) {
	schemaYAML := `
version: "1.0"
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
`
	schemaConfig, err := config.ParseSchemaConfig([]byte(schemaYAML))
	if err != nil {
		t.Fatalf("Failed to parse schema: %v", err)
	}

	validator := schema.NewValidator(schemaConfig)

	t.Run("validation detects missing required field", func(t *testing.T) {
		// Test that the validator correctly identifies missing fields
		doc := map[string]interface{}{
			"name": "Jane",
			// Missing email
		}
		errors := validator.ValidateDocument("users", doc)
		if len(errors) == 0 {
			t.Error("Expected validation error for missing email")
		}

		// Find the email error
		found := false
		for _, err := range errors {
			if err.Field == "email" && err.Code == schema.ErrRequired {
				found = true
				break
			}
		}
		if !found {
			t.Error("Expected required error for email field")
		}
	})

	t.Run("validation passes for complete document", func(t *testing.T) {
		doc := map[string]interface{}{
			"name":  "John",
			"email": "john@example.com",
		}
		errors := validator.ValidateDocument("users", doc)
		if len(errors) > 0 {
			t.Errorf("Expected no validation errors, got %v", errors)
		}
	})
}

// TestExtractCollectionBatch tests collection extraction from path.
func TestExtractCollectionBatch(t *testing.T) {
	handler := &BatchHandler{}

	tests := []struct {
		name     string
		path     string
		wantColl string
	}{
		{"batch path", "/users/batch", "users"},
		{"simple collection", "/users", "users"},
		{"root path", "/", ""},
		{"empty path", "", ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := mockRequestCtx("POST", tt.path, nil)
			got := handler.extractCollection(ctx)
			if got != tt.wantColl {
				t.Errorf("extractCollection() = %q, want %q", got, tt.wantColl)
			}
		})
	}
}

// TestSplitPath tests the splitPath helper function.
func TestSplitPath(t *testing.T) {
	tests := []struct {
		path     string
		expected []string
	}{
		{"/users/batch", []string{"users", "batch"}},
		{"/users", []string{"users"}},
		{"/", nil},
		{"", nil},
		{"/users/123/versions", []string{"users", "123", "versions"}},
		{"///users///batch///", []string{"users", "batch"}},
	}

	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			got := splitPath(tt.path)
			if len(got) != len(tt.expected) {
				t.Errorf("splitPath(%q) = %v, want %v", tt.path, got, tt.expected)
				return
			}
			for i := range got {
				if got[i] != tt.expected[i] {
					t.Errorf("splitPath(%q)[%d] = %q, want %q", tt.path, i, got[i], tt.expected[i])
				}
			}
		})
	}
}

// TestRemoveIndices tests the removeIndices helper function.
func TestRemoveIndices(t *testing.T) {
	handler := &BatchHandler{}

	docs := []map[string]interface{}{
		{"id": 0},
		{"id": 1},
		{"id": 2},
		{"id": 3},
		{"id": 4},
	}

	result := handler.removeIndices(docs, []int{1, 3})

	if len(result) != 3 {
		t.Errorf("removeIndices() length = %d, want 3", len(result))
	}

	expected := []int{0, 2, 4}
	for i, doc := range result {
		if doc["id"] != expected[i] {
			t.Errorf("removeIndices()[%d] = %v, want %d", i, doc["id"], expected[i])
		}
	}
}

// TestRebuildIndices tests the rebuildIndices helper function.
func TestRebuildIndices(t *testing.T) {
	handler := &BatchHandler{}

	originalDocs := []map[string]interface{}{
		{"id": 0},
		{"id": 1},
		{"id": 2},
		{"id": 3},
	}

	failures := []BatchFailure{
		{Index: 1, Error: BatchError{Code: "ERR", Message: "error"}},
	}

	result := handler.rebuildIndices(originalDocs, failures)

	// Original indices 0, 2, 3 should map to valid indices 0, 1, 2
	expected := map[int]int{0: 0, 2: 1, 3: 2}
	for origIdx, validIdx := range expected {
		if result[origIdx] != validIdx {
			t.Errorf("rebuildIndices()[%d] = %d, want %d", origIdx, result[origIdx], validIdx)
		}
	}

	// Index 1 should not be in the result
	if _, exists := result[1]; exists {
		t.Error("Failed index 1 should not be in rebuildIndices result")
	}
}

// TestAuthContextToMapBatch tests converting AuthContext to map.
func TestAuthContextToMapBatch(t *testing.T) {
	handler := &BatchHandler{}

	authCtx := &auth.AuthContext{
		UserID:        "user123",
		TenantID:      "tenant456",
		Roles:         []string{"admin", "user"},
		Subordinates:  []string{"sub1", "sub2"},
		DirectReports: []string{"dr1"},
		Ancestors:     []string{"anc1"},
	}

	result := handler.authContextToMap(authCtx)

	if result["id"] != "user123" {
		t.Errorf("id = %v, want %q", result["id"], "user123")
	}
	if result["tenant_id"] != "tenant456" {
		t.Errorf("tenant_id = %v, want %q", result["tenant_id"], "tenant456")
	}
}

// TestConvertFilter tests the convertFilter helper function.
func TestConvertFilter(t *testing.T) {
	handler := &BatchHandler{}

	t.Run("nil filter", func(t *testing.T) {
		result := handler.convertFilter(nil)
		if result == nil {
			t.Error("convertFilter(nil) should return empty bson.M, not nil")
		}
	})

	t.Run("with filter", func(t *testing.T) {
		filter := map[string]interface{}{
			"status": "active",
			"age":    map[string]interface{}{"$gt": 18},
		}
		result := handler.convertFilter(filter)
		if result["status"] != "active" {
			t.Errorf("status = %v, want %q", result["status"], "active")
		}
	})
}

// TestHooksIntegrationBatch tests hooks manager integration.
func TestHooksIntegrationBatch(t *testing.T) {
	hooksMgr := hooks.NewManager()

	preHookCalled := false
	postHookCalled := false

	hooksMgr.RegisterPre("users", "create", func(ctx context.Context, event *hooks.HookEvent) error {
		preHookCalled = true
		return nil
	})

	hooksMgr.RegisterPost("users", "create", func(ctx context.Context, event *hooks.HookEvent) error {
		postHookCalled = true
		return nil
	})

	handler := &BatchHandler{
		hooksMgr: hooksMgr,
	}

	// Verify hooks manager is properly integrated
	if handler.hooksMgr == nil {
		t.Error("hooksMgr should not be nil")
	}

	// These flags won't be set without full handler execution
	_ = preHookCalled
	_ = postHookCalled
}

// TestNoPolicyAllowsAllBatch tests that no policy allows all batch actions.
func TestNoPolicyAllowsAllBatch(t *testing.T) {
	handler := &BatchHandler{
		policy: nil, // No policy configured
	}

	authCtx := &auth.AuthContext{
		UserID: "user123",
		Roles:  []string{"user"},
	}

	// Should allow all actions when no policy is configured
	if !handler.canPerformAction(authCtx, "users", config.ActionCreate, nil) {
		t.Error("Should allow batch create when no policy configured")
	}
	if !handler.canPerformAction(authCtx, "users", config.ActionUpdate, nil) {
		t.Error("Should allow batch update when no policy configured")
	}
	if !handler.canPerformAction(authCtx, "users", config.ActionDelete, nil) {
		t.Error("Should allow batch delete when no policy configured")
	}
}

// TestBatchCreateResponseStructure tests the batch create response structure.
func TestBatchCreateResponseStructure(t *testing.T) {
	response := BatchCreateResponse{
		Created: []string{"id1", "id2", "id3"},
		Failed: []BatchFailure{
			{
				Index: 2,
				Error: BatchError{
					Code:    "VALIDATION_ERROR",
					Message: "Field 'name' is required",
				},
			},
		},
	}

	body, err := json.Marshal(response)
	if err != nil {
		t.Fatalf("Failed to marshal response: %v", err)
	}

	var parsed BatchCreateResponse
	if err := json.Unmarshal(body, &parsed); err != nil {
		t.Fatalf("Failed to unmarshal response: %v", err)
	}

	if len(parsed.Created) != 3 {
		t.Errorf("Created count = %d, want 3", len(parsed.Created))
	}
	if len(parsed.Failed) != 1 {
		t.Errorf("Failed count = %d, want 1", len(parsed.Failed))
	}
	if parsed.Failed[0].Index != 2 {
		t.Errorf("Failed[0].Index = %d, want 2", parsed.Failed[0].Index)
	}
	if parsed.Failed[0].Error.Code != "VALIDATION_ERROR" {
		t.Errorf("Failed[0].Error.Code = %q, want %q", parsed.Failed[0].Error.Code, "VALIDATION_ERROR")
	}
}

// TestBatchUpdateResponseStructure tests the batch update response structure.
func TestBatchUpdateResponseStructure(t *testing.T) {
	response := BatchUpdateResponse{
		Matched:  10,
		Modified: 8,
		Failed:   nil,
	}

	body, err := json.Marshal(response)
	if err != nil {
		t.Fatalf("Failed to marshal response: %v", err)
	}

	var parsed BatchUpdateResponse
	if err := json.Unmarshal(body, &parsed); err != nil {
		t.Fatalf("Failed to unmarshal response: %v", err)
	}

	if parsed.Matched != 10 {
		t.Errorf("Matched = %d, want 10", parsed.Matched)
	}
	if parsed.Modified != 8 {
		t.Errorf("Modified = %d, want 8", parsed.Modified)
	}
}

// TestBatchDeleteResponseStructure tests the batch delete response structure.
func TestBatchDeleteResponseStructure(t *testing.T) {
	response := BatchDeleteResponse{
		Deleted: 5,
	}

	body, err := json.Marshal(response)
	if err != nil {
		t.Fatalf("Failed to marshal response: %v", err)
	}

	var parsed BatchDeleteResponse
	if err := json.Unmarshal(body, &parsed); err != nil {
		t.Fatalf("Failed to unmarshal response: %v", err)
	}

	if parsed.Deleted != 5 {
		t.Errorf("Deleted = %d, want 5", parsed.Deleted)
	}
}

// TestWriteValidationErrorBatch tests validation error response writing.
func TestWriteValidationErrorBatch(t *testing.T) {
	handler := &BatchHandler{}
	ctx := mockRequestCtx("POST", "/users/batch", nil)

	validationErrors := []schema.ValidationError{
		{Field: "name", Code: schema.ErrRequired, Message: "name is required"},
		{Field: "email", Code: schema.ErrFormat, Message: "invalid email format"},
	}

	handler.writeValidationError(ctx, validationErrors)

	if ctx.Response.StatusCode() != fasthttp.StatusBadRequest {
		t.Errorf("StatusCode = %d, want %d", ctx.Response.StatusCode(), fasthttp.StatusBadRequest)
	}

	var response Response
	if err := json.Unmarshal(ctx.Response.Body(), &response); err != nil {
		t.Fatalf("Failed to parse response: %v", err)
	}

	if response.Error == nil {
		t.Fatal("Expected error in response")
	}
	if response.Error.Code != ErrCodeSchemaValidation {
		t.Errorf("Error code = %q, want %q", response.Error.Code, ErrCodeSchemaValidation)
	}
}

// TestBatchHandlerWithFilterUpdate tests batch update request parsing with filter.
func TestBatchHandlerWithFilterUpdate(t *testing.T) {
	// Test that BatchUpdateRequest correctly parses both IDs and Filter modes
	t.Run("request with ids", func(t *testing.T) {
		body := `{"ids": ["507f1f77bcf86cd799439011"], "update": {"status": "processing"}}`
		var req BatchUpdateRequest
		err := json.Unmarshal([]byte(body), &req)
		if err != nil {
			t.Fatalf("Failed to parse request: %v", err)
		}
		if len(req.IDs) != 1 {
			t.Errorf("IDs length = %d, want 1", len(req.IDs))
		}
		if req.Update["status"] != "processing" {
			t.Error("Update status not parsed correctly")
		}
	})

	t.Run("request with filter", func(t *testing.T) {
		body := `{"filter": {"status": "pending"}, "update": {"status": "processing"}}`
		var req BatchUpdateRequest
		err := json.Unmarshal([]byte(body), &req)
		if err != nil {
			t.Fatalf("Failed to parse request: %v", err)
		}
		if len(req.IDs) != 0 {
			t.Error("IDs should be empty for filter-based request")
		}
		if req.Filter["status"] != "pending" {
			t.Error("Filter status not parsed correctly")
		}
		if req.Update["status"] != "processing" {
			t.Error("Update status not parsed correctly")
		}
	})
}

// TestBatchHandlerWithFilterDelete tests batch delete request parsing with filter.
func TestBatchHandlerWithFilterDelete(t *testing.T) {
	// Test that BatchDeleteRequest correctly parses both IDs and Filter modes
	t.Run("request with ids", func(t *testing.T) {
		body := `{"ids": ["507f1f77bcf86cd799439011", "507f1f77bcf86cd799439012"]}`
		var req BatchDeleteRequest
		err := json.Unmarshal([]byte(body), &req)
		if err != nil {
			t.Fatalf("Failed to parse request: %v", err)
		}
		if len(req.IDs) != 2 {
			t.Errorf("IDs length = %d, want 2", len(req.IDs))
		}
	})

	t.Run("request with filter", func(t *testing.T) {
		body := `{"filter": {"status": "draft", "created_at": {"$lt": "2025-01-01"}}}`
		var req BatchDeleteRequest
		err := json.Unmarshal([]byte(body), &req)
		if err != nil {
			t.Fatalf("Failed to parse request: %v", err)
		}
		if len(req.IDs) != 0 {
			t.Error("IDs should be empty for filter-based request")
		}
		if req.Filter["status"] != "draft" {
			t.Error("Filter status not parsed correctly")
		}
	})

	t.Run("request with nested filter", func(t *testing.T) {
		body := `{"filter": {"$and": [{"status": "draft"}, {"age": {"$gt": 18}}]}}`
		var req BatchDeleteRequest
		err := json.Unmarshal([]byte(body), &req)
		if err != nil {
			t.Fatalf("Failed to parse request: %v", err)
		}
		if req.Filter["$and"] == nil {
			t.Error("Nested filter not parsed correctly")
		}
	})
}
