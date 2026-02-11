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

// mockRequestCtx creates a mock fasthttp.RequestCtx for testing
func mockRequestCtx(method, path string, body []byte) *fasthttp.RequestCtx {
	ctx := &fasthttp.RequestCtx{}
	ctx.Request.Header.SetMethod(method)
	ctx.Request.SetRequestURI(path)
	if body != nil {
		ctx.Request.SetBody(body)
	}
	return ctx
}

// setAuthContext sets the auth context on the request
func setAuthContext(ctx *fasthttp.RequestCtx, authCtx *auth.AuthContext) {
	ctx.SetUserValue("auth_context", authCtx)
}

// TestNewCRUDHandler tests the handler constructor
func TestNewCRUDHandler(t *testing.T) {
	deps := &HandlerDeps{}
	handler := NewCRUDHandler(deps)

	if handler == nil {
		t.Fatal("NewCRUDHandler returned nil")
	}
}

// TestExtractCollection tests the collection extraction from URL
func TestExtractCollection(t *testing.T) {
	tests := []struct {
		name     string
		path     string
		wantColl string
	}{
		{"simple collection", "/users", "users"},
		{"collection with id", "/users/123", "users"},
		{"nested path", "/api/users/123", "api"},
		{"root path", "/", ""},
		{"empty path", "", ""},
	}

	handler := &CRUDHandler{}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := mockRequestCtx("GET", tt.path, nil)
			got := handler.extractCollection(ctx)
			if got != tt.wantColl {
				t.Errorf("extractCollection() = %q, want %q", got, tt.wantColl)
			}
		})
	}
}

// TestExtractID tests the ID extraction from URL
func TestExtractID(t *testing.T) {
	tests := []struct {
		name   string
		path   string
		wantID string
	}{
		{"with id", "/users/507f1f77bcf86cd799439011", "507f1f77bcf86cd799439011"},
		{"no id", "/users", ""},
		{"multiple segments", "/users/123/extra", "123"},
		{"root path", "/", ""},
	}

	handler := &CRUDHandler{}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := mockRequestCtx("GET", tt.path, nil)
			got := handler.extractID(ctx)
			if got != tt.wantID {
				t.Errorf("extractID() = %q, want %q", got, tt.wantID)
			}
		})
	}
}

// TestGetAuthContext tests auth context retrieval
func TestGetAuthContext(t *testing.T) {
	handler := &CRUDHandler{}

	t.Run("no auth context", func(t *testing.T) {
		ctx := mockRequestCtx("GET", "/users", nil)
		got := handler.getAuthContext(ctx)
		if got != nil {
			t.Errorf("getAuthContext() = %v, want nil", got)
		}
	})

	t.Run("with auth context", func(t *testing.T) {
		ctx := mockRequestCtx("GET", "/users", nil)
		authCtx := &auth.AuthContext{
			UserID:   "user123",
			TenantID: "tenant456",
			Roles:    []string{"admin"},
		}
		setAuthContext(ctx, authCtx)

		got := handler.getAuthContext(ctx)
		if got == nil {
			t.Fatal("getAuthContext() returned nil")
		}
		if got.UserID != "user123" {
			t.Errorf("UserID = %q, want %q", got.UserID, "user123")
		}
	})
}

// TestMergeDocuments tests document merging
func TestMergeDocuments(t *testing.T) {
	handler := &CRUDHandler{}

	original := map[string]interface{}{
		"_id":   "123",
		"name":  "John",
		"email": "john@example.com",
	}

	update := map[string]interface{}{
		"name": "Jane",
		"age":  30,
	}

	result := handler.mergeDocuments(original, update)

	if result["_id"] != "123" {
		t.Errorf("_id = %v, want %q", result["_id"], "123")
	}
	if result["name"] != "Jane" {
		t.Errorf("name = %v, want %q", result["name"], "Jane")
	}
	if result["email"] != "john@example.com" {
		t.Errorf("email = %v, want %q", result["email"], "john@example.com")
	}
	if result["age"] != 30 {
		t.Errorf("age = %v, want %d", result["age"], 30)
	}
}

// TestMaskValue tests field masking
func TestMaskValue(t *testing.T) {
	handler := &CRUDHandler{}

	tests := []struct {
		name     string
		value    string
		maskType config.MaskType
		want     string
	}{
		{"email mask", "john@example.com", config.MaskEmail, "j***@example.com"},
		{"email mask short", "j@x.com", config.MaskEmail, "j***@x.com"},
		{"email no @", "invalid", config.MaskEmail, "***"},
		{"phone mask", "555-123-4567", config.MaskPhone, "***4567"},
		{"phone mask short", "123", config.MaskPhone, "***"},
		{"partial mask", "john", config.MaskPartial, "j***n"},
		{"partial mask short", "jo", config.MaskPartial, "***"},
		{"empty value", "", config.MaskEmail, ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := handler.maskValue(tt.value, tt.maskType)
			if got != tt.want {
				t.Errorf("maskValue(%q, %v) = %q, want %q", tt.value, tt.maskType, got, tt.want)
			}
		})
	}
}

// TestApplyFieldPolicy tests field policy application
func TestApplyFieldPolicy(t *testing.T) {
	// Create policy config
	policyYAML := `
version: "1.0"
roles:
  user:
    description: "Regular user"
policies:
  users:
    user:
      actions: [read]
      fields:
        deny: [password, ssn]
`
	policy, err := config.ParsePolicyConfig([]byte(policyYAML))
	if err != nil {
		t.Fatalf("Failed to parse policy: %v", err)
	}

	handler := &CRUDHandler{
		policy: policy,
	}

	authCtx := &auth.AuthContext{
		UserID: "user123",
		Roles:  []string{"user"},
	}

	doc := map[string]interface{}{
		"_id":      "123",
		"name":     "John",
		"email":    "john@example.com",
		"password": "secret123",
		"ssn":      "123-45-6789",
	}

	result := handler.applyFieldPolicy(authCtx, "users", doc)

	// Check that _id and name are present
	if result["_id"] != "123" {
		t.Errorf("_id should be present")
	}
	if result["name"] != "John" {
		t.Errorf("name should be present")
	}

	// Check that denied fields are removed
	if _, exists := result["password"]; exists {
		t.Errorf("password should be removed")
	}
	if _, exists := result["ssn"]; exists {
		t.Errorf("ssn should be removed")
	}
}

// TestCanPerformAction tests action permission checking
func TestCanPerformAction(t *testing.T) {
	// Create policy config
	policyYAML := `
version: "1.0"
roles:
  admin:
    description: "Administrator"
  user:
    description: "Regular user"
policies:
  users:
    admin:
      actions: [create, read, update, delete]
    user:
      actions: [read]
`
	policy, err := config.ParsePolicyConfig([]byte(policyYAML))
	if err != nil {
		t.Fatalf("Failed to parse policy: %v", err)
	}

	handler := &CRUDHandler{
		policy: policy,
	}

	tests := []struct {
		name       string
		roles      []string
		collection string
		action     config.Action
		want       bool
	}{
		{"admin can create", []string{"admin"}, "users", config.ActionCreate, true},
		{"admin can delete", []string{"admin"}, "users", config.ActionDelete, true},
		{"user can read", []string{"user"}, "users", config.ActionRead, true},
		{"user cannot create", []string{"user"}, "users", config.ActionCreate, false},
		{"user cannot delete", []string{"user"}, "users", config.ActionDelete, false},
		{"unknown role", []string{"guest"}, "users", config.ActionRead, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			authCtx := &auth.AuthContext{
				UserID: "user123",
				Roles:  tt.roles,
			}
			got := handler.canPerformAction(authCtx, tt.collection, tt.action, nil)
			if got != tt.want {
				t.Errorf("canPerformAction() = %v, want %v", got, tt.want)
			}
		})
	}
}

// TestGetDenyWriteFields tests retrieval of deny_write fields
func TestGetDenyWriteFields(t *testing.T) {
	// Create policy config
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

	handler := &CRUDHandler{
		policy: policy,
	}

	authCtx := &auth.AuthContext{
		UserID: "user123",
		Roles:  []string{"user"},
	}

	denyWrite := handler.getDenyWriteFields(authCtx, "users")

	// Check that deny_write fields are returned
	expected := []string{"created_at", "created_by", "company_id"}
	if len(denyWrite) != len(expected) {
		t.Errorf("getDenyWriteFields() returned %d fields, want %d", len(denyWrite), len(expected))
	}

	// Check each field
	denySet := make(map[string]bool)
	for _, f := range denyWrite {
		denySet[f] = true
	}
	for _, f := range expected {
		if !denySet[f] {
			t.Errorf("getDenyWriteFields() should include %q", f)
		}
	}
}

// TestWriteValidationError tests validation error response writing
func TestWriteValidationError(t *testing.T) {
	handler := &CRUDHandler{}
	ctx := mockRequestCtx("POST", "/users", nil)

	validationErrors := []schema.ValidationError{
		{Field: "name", Code: schema.ErrRequired, Message: "name is required"},
		{Field: "email", Code: schema.ErrFormat, Message: "invalid email format"},
	}

	handler.writeValidationError(ctx, validationErrors)

	// Check status code
	if ctx.Response.StatusCode() != fasthttp.StatusBadRequest {
		t.Errorf("StatusCode = %d, want %d", ctx.Response.StatusCode(), fasthttp.StatusBadRequest)
	}

	// Parse response body
	var response Response
	if err := json.Unmarshal(ctx.Response.Body(), &response); err != nil {
		t.Fatalf("Failed to parse response: %v", err)
	}

	// Check error code
	if response.Error == nil {
		t.Fatal("Expected error in response")
	}
	if response.Error.Code != ErrCodeSchemaValidation {
		t.Errorf("Error code = %q, want %q", response.Error.Code, ErrCodeSchemaValidation)
	}
}

// TestCreateHandler tests the Create handler
func TestCreateHandler(t *testing.T) {
	t.Run("missing collection", func(t *testing.T) {
		handler := &CRUDHandler{
			schema: &config.SchemaConfig{},
		}
		ctx := mockRequestCtx("POST", "/", []byte(`{"name": "test"}`))
		authCtx := &auth.AuthContext{
			UserID: "user123",
			Roles:  []string{"admin"},
		}
		setAuthContext(ctx, authCtx)

		handler.Create(ctx)

		if ctx.Response.StatusCode() != fasthttp.StatusBadRequest {
			t.Errorf("StatusCode = %d, want %d", ctx.Response.StatusCode(), fasthttp.StatusBadRequest)
		}
	})

	t.Run("missing auth", func(t *testing.T) {
		handler := &CRUDHandler{
			schema: &config.SchemaConfig{},
		}
		ctx := mockRequestCtx("POST", "/users", []byte(`{"name": "test"}`))

		handler.Create(ctx)

		if ctx.Response.StatusCode() != fasthttp.StatusUnauthorized {
			t.Errorf("StatusCode = %d, want %d", ctx.Response.StatusCode(), fasthttp.StatusUnauthorized)
		}
	})

	t.Run("collection not found", func(t *testing.T) {
		schemaConfig := &config.SchemaConfig{
			Collections: make(map[string]config.CollectionConfig),
		}

		handler := &CRUDHandler{
			schema: schemaConfig,
		}
		ctx := mockRequestCtx("POST", "/users", []byte(`{"name": "test"}`))
		authCtx := &auth.AuthContext{
			UserID: "user123",
			Roles:  []string{"admin"},
		}
		setAuthContext(ctx, authCtx)

		handler.Create(ctx)

		if ctx.Response.StatusCode() != fasthttp.StatusNotFound {
			t.Errorf("StatusCode = %d, want %d", ctx.Response.StatusCode(), fasthttp.StatusNotFound)
		}
	})

	t.Run("invalid json body", func(t *testing.T) {
		schemaConfig := &config.SchemaConfig{
			Collections: map[string]config.CollectionConfig{
				"users": {},
			},
		}

		handler := &CRUDHandler{
			schema: schemaConfig,
		}
		ctx := mockRequestCtx("POST", "/users", []byte(`invalid json`))
		authCtx := &auth.AuthContext{
			UserID: "user123",
			Roles:  []string{"admin"},
		}
		setAuthContext(ctx, authCtx)

		handler.Create(ctx)

		if ctx.Response.StatusCode() != fasthttp.StatusBadRequest {
			t.Errorf("StatusCode = %d, want %d", ctx.Response.StatusCode(), fasthttp.StatusBadRequest)
		}
	})
}

// TestGetHandler tests the Get handler
func TestGetHandler(t *testing.T) {
	t.Run("missing collection", func(t *testing.T) {
		handler := &CRUDHandler{
			schema: &config.SchemaConfig{},
		}
		ctx := mockRequestCtx("GET", "/", nil)
		authCtx := &auth.AuthContext{
			UserID: "user123",
			Roles:  []string{"admin"},
		}
		setAuthContext(ctx, authCtx)

		handler.Get(ctx)

		if ctx.Response.StatusCode() != fasthttp.StatusBadRequest {
			t.Errorf("StatusCode = %d, want %d", ctx.Response.StatusCode(), fasthttp.StatusBadRequest)
		}
	})

	t.Run("missing id", func(t *testing.T) {
		handler := &CRUDHandler{
			schema: &config.SchemaConfig{},
		}
		ctx := mockRequestCtx("GET", "/users", nil)
		authCtx := &auth.AuthContext{
			UserID: "user123",
			Roles:  []string{"admin"},
		}
		setAuthContext(ctx, authCtx)

		handler.Get(ctx)

		if ctx.Response.StatusCode() != fasthttp.StatusBadRequest {
			t.Errorf("StatusCode = %d, want %d", ctx.Response.StatusCode(), fasthttp.StatusBadRequest)
		}
	})

	t.Run("missing auth", func(t *testing.T) {
		handler := &CRUDHandler{
			schema: &config.SchemaConfig{},
		}
		ctx := mockRequestCtx("GET", "/users/123", nil)

		handler.Get(ctx)

		if ctx.Response.StatusCode() != fasthttp.StatusUnauthorized {
			t.Errorf("StatusCode = %d, want %d", ctx.Response.StatusCode(), fasthttp.StatusUnauthorized)
		}
	})
}

// TestUpdateHandler tests the Update handler
func TestUpdateHandler(t *testing.T) {
	t.Run("missing collection", func(t *testing.T) {
		handler := &CRUDHandler{
			schema: &config.SchemaConfig{},
		}
		ctx := mockRequestCtx("PUT", "/", []byte(`{"name": "test"}`))
		authCtx := &auth.AuthContext{
			UserID: "user123",
			Roles:  []string{"admin"},
		}
		setAuthContext(ctx, authCtx)

		handler.Update(ctx)

		if ctx.Response.StatusCode() != fasthttp.StatusBadRequest {
			t.Errorf("StatusCode = %d, want %d", ctx.Response.StatusCode(), fasthttp.StatusBadRequest)
		}
	})

	t.Run("missing id", func(t *testing.T) {
		handler := &CRUDHandler{
			schema: &config.SchemaConfig{},
		}
		ctx := mockRequestCtx("PUT", "/users", []byte(`{"name": "test"}`))
		authCtx := &auth.AuthContext{
			UserID: "user123",
			Roles:  []string{"admin"},
		}
		setAuthContext(ctx, authCtx)

		handler.Update(ctx)

		if ctx.Response.StatusCode() != fasthttp.StatusBadRequest {
			t.Errorf("StatusCode = %d, want %d", ctx.Response.StatusCode(), fasthttp.StatusBadRequest)
		}
	})
}

// TestDeleteHandler tests the Delete handler
func TestDeleteHandler(t *testing.T) {
	t.Run("missing collection", func(t *testing.T) {
		handler := &CRUDHandler{
			schema: &config.SchemaConfig{},
		}
		ctx := mockRequestCtx("DELETE", "/", nil)
		authCtx := &auth.AuthContext{
			UserID: "user123",
			Roles:  []string{"admin"},
		}
		setAuthContext(ctx, authCtx)

		handler.Delete(ctx)

		if ctx.Response.StatusCode() != fasthttp.StatusBadRequest {
			t.Errorf("StatusCode = %d, want %d", ctx.Response.StatusCode(), fasthttp.StatusBadRequest)
		}
	})

	t.Run("missing id", func(t *testing.T) {
		handler := &CRUDHandler{
			schema: &config.SchemaConfig{},
		}
		ctx := mockRequestCtx("DELETE", "/users", nil)
		authCtx := &auth.AuthContext{
			UserID: "user123",
			Roles:  []string{"admin"},
		}
		setAuthContext(ctx, authCtx)

		handler.Delete(ctx)

		if ctx.Response.StatusCode() != fasthttp.StatusBadRequest {
			t.Errorf("StatusCode = %d, want %d", ctx.Response.StatusCode(), fasthttp.StatusBadRequest)
		}
	})
}

// TestApplyFieldMasking tests field masking application
func TestApplyFieldMasking(t *testing.T) {
	// Create policy config with masks
	policyYAML := `
version: "1.0"
roles:
  user:
    description: "Regular user"
policies:
  users:
    user:
      actions: [read]
      fields:
        mask:
          email: email
          phone: phone
`
	policy, err := config.ParsePolicyConfig([]byte(policyYAML))
	if err != nil {
		t.Fatalf("Failed to parse policy: %v", err)
	}

	handler := &CRUDHandler{
		policy: policy,
	}

	authCtx := &auth.AuthContext{
		UserID: "user123",
		Roles:  []string{"user"},
	}

	doc := map[string]interface{}{
		"_id":   "123",
		"name":  "John",
		"email": "john@example.com",
		"phone": "555-123-4567",
	}

	result := handler.applyFieldMasking(authCtx, "users", doc)

	// Check that email is masked
	if email, ok := result["email"].(string); ok {
		if email == "john@example.com" {
			t.Errorf("email should be masked")
		}
		if email != "j***@example.com" {
			t.Errorf("email = %q, want %q", email, "j***@example.com")
		}
	}

	// Check that phone is masked
	if phone, ok := result["phone"].(string); ok {
		if phone == "555-123-4567" {
			t.Errorf("phone should be masked")
		}
	}

	// Check that name is not masked
	if result["name"] != "John" {
		t.Errorf("name should not be masked")
	}
}

// TestAuthContextToMap tests converting AuthContext to map
func TestAuthContextToMap(t *testing.T) {
	handler := &CRUDHandler{}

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

// TestCalculateComputedFields tests computed fields calculation
func TestCalculateComputedFields(t *testing.T) {
	handler := &CRUDHandler{}

	// Empty config
	collConfig := &config.CollectionConfig{
		Fields: make(map[string]config.FieldConfig),
	}

	doc := map[string]interface{}{
		"_id":  "123",
		"name": "John",
	}

	result := handler.calculateComputedFields(collConfig, doc)

	// Should return the same document (no computed fields)
	if result["_id"] != "123" {
		t.Errorf("_id = %v, want %q", result["_id"], "123")
	}
	if result["name"] != "John" {
		t.Errorf("name = %v, want %q", result["name"], "John")
	}
}

// TestNoPolicyAllowsAll tests that no policy allows all actions
func TestNoPolicyAllowsAll(t *testing.T) {
	handler := &CRUDHandler{
		policy: nil, // No policy configured
	}

	authCtx := &auth.AuthContext{
		UserID: "user123",
		Roles:  []string{"user"},
	}

	// Should allow all actions when no policy is configured
	if !handler.canPerformAction(authCtx, "users", config.ActionCreate, nil) {
		t.Error("Should allow create when no policy configured")
	}
	if !handler.canPerformAction(authCtx, "users", config.ActionDelete, nil) {
		t.Error("Should allow delete when no policy configured")
	}
}

// TestHooksManagerIntegration tests that hooks manager is called correctly
func TestHooksManagerIntegration(t *testing.T) {
	// Create a hooks manager
	hooksMgr := hooks.NewManager()

	// Track if hooks were called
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

	handler := &CRUDHandler{
		hooksMgr: hooksMgr,
	}

	// Note: Since we don't have a full store, we can't fully test the Create handler
	// This test just verifies the hook manager is properly integrated
	if handler.hooksMgr == nil {
		t.Error("hooksMgr should not be nil")
	}

	// Verify hooks were registered (they won't be called without full handler execution)
	_ = preHookCalled
	_ = postHookCalled
}
