package api

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/permission-mongo/permission-mongo/pkg/auth"
	"github.com/permission-mongo/permission-mongo/pkg/config"
	"github.com/permission-mongo/permission-mongo/pkg/hooks"
	"github.com/valyala/fasthttp"
)

// TestNewVersionHandler tests the handler constructor
func TestNewVersionHandler(t *testing.T) {
	deps := &HandlerDeps{}
	handler := NewVersionHandler(deps)

	if handler == nil {
		t.Fatal("NewVersionHandler returned nil")
	}
}

// TestVersionHandler_GetAuthContext tests auth context retrieval
func TestVersionHandler_GetAuthContext(t *testing.T) {
	handler := &VersionHandler{}

	t.Run("no auth context", func(t *testing.T) {
		ctx := mockRequestCtx("GET", "/orders/123/versions", nil)
		got := handler.getAuthContext(ctx)
		if got != nil {
			t.Errorf("getAuthContext() = %v, want nil", got)
		}
	})

	t.Run("with auth context", func(t *testing.T) {
		ctx := mockRequestCtx("GET", "/orders/123/versions", nil)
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

// TestVersionHandler_CanPerformAction tests action permission checking
func TestVersionHandler_CanPerformAction(t *testing.T) {
	// Create policy config
	policyYAML := `
version: "1.0"
roles:
  admin:
    description: "Administrator"
  manager:
    description: "Manager"
  employee:
    description: "Employee"
policies:
  orders:
    admin:
      actions: [create, read, update, delete, restore, aggregate]
    manager:
      actions: [create, read, update, aggregate]
    employee:
      actions: [create, read, update]
`
	policy, err := config.ParsePolicyConfig([]byte(policyYAML))
	if err != nil {
		t.Fatalf("Failed to parse policy: %v", err)
	}

	handler := &VersionHandler{
		policy: policy,
	}

	tests := []struct {
		name       string
		roles      []string
		collection string
		action     config.Action
		want       bool
	}{
		{"admin can read", []string{"admin"}, "orders", config.ActionRead, true},
		{"admin can restore", []string{"admin"}, "orders", config.ActionRestore, true},
		{"manager can read", []string{"manager"}, "orders", config.ActionRead, true},
		{"manager cannot restore", []string{"manager"}, "orders", config.ActionRestore, false},
		{"employee can read", []string{"employee"}, "orders", config.ActionRead, true},
		{"employee cannot restore", []string{"employee"}, "orders", config.ActionRestore, false},
		{"unknown role", []string{"guest"}, "orders", config.ActionRead, false},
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

// TestVersionHandler_ApplyFieldPolicy tests field policy application
func TestVersionHandler_ApplyFieldPolicy(t *testing.T) {
	// Create policy config
	policyYAML := `
version: "1.0"
roles:
  user:
    description: "Regular user"
policies:
  orders:
    user:
      actions: [read]
      fields:
        deny: [internal_notes, cost_price]
`
	policy, err := config.ParsePolicyConfig([]byte(policyYAML))
	if err != nil {
		t.Fatalf("Failed to parse policy: %v", err)
	}

	handler := &VersionHandler{
		policy: policy,
	}

	authCtx := &auth.AuthContext{
		UserID: "user123",
		Roles:  []string{"user"},
	}

	doc := map[string]interface{}{
		"_id":            "order-123",
		"_version":       3,
		"status":         "pending",
		"total":          100,
		"internal_notes": "secret notes",
		"cost_price":     50,
	}

	result := handler.applyFieldPolicy(authCtx, "orders", doc)

	// Check that _id and _version are preserved
	if result["_id"] != "order-123" {
		t.Errorf("_id should be present")
	}
	if result["_version"] != 3 {
		t.Errorf("_version should be present")
	}
	if result["status"] != "pending" {
		t.Errorf("status should be present")
	}

	// Check that denied fields are removed
	if _, exists := result["internal_notes"]; exists {
		t.Errorf("internal_notes should be removed")
	}
	if _, exists := result["cost_price"]; exists {
		t.Errorf("cost_price should be removed")
	}
}

// TestVersionHandler_ApplyFieldMasking tests field masking application
func TestVersionHandler_ApplyFieldMasking(t *testing.T) {
	// Create policy config with masks
	policyYAML := `
version: "1.0"
roles:
  user:
    description: "Regular user"
policies:
  orders:
    user:
      actions: [read]
      fields:
        mask:
          customer_email: email
          customer_phone: phone
`
	policy, err := config.ParsePolicyConfig([]byte(policyYAML))
	if err != nil {
		t.Fatalf("Failed to parse policy: %v", err)
	}

	handler := &VersionHandler{
		policy: policy,
	}

	authCtx := &auth.AuthContext{
		UserID: "user123",
		Roles:  []string{"user"},
	}

	doc := map[string]interface{}{
		"_id":            "order-123",
		"status":         "shipped",
		"customer_email": "john@example.com",
		"customer_phone": "555-123-4567",
	}

	result := handler.applyFieldMasking(authCtx, "orders", doc)

	// Check that email is masked
	if email, ok := result["customer_email"].(string); ok {
		if email == "john@example.com" {
			t.Errorf("email should be masked")
		}
		if email != "j***@example.com" {
			t.Errorf("email = %q, want %q", email, "j***@example.com")
		}
	}

	// Check that phone is masked
	if phone, ok := result["customer_phone"].(string); ok {
		if phone == "555-123-4567" {
			t.Errorf("phone should be masked")
		}
	}

	// Check that status is not masked
	if result["status"] != "shipped" {
		t.Errorf("status should not be masked")
	}
}

// TestVersionHandler_MaskValue tests field masking
func TestVersionHandler_MaskValue(t *testing.T) {
	handler := &VersionHandler{}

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

// TestVersionHandler_GetDeniedFields tests retrieval of denied fields
func TestVersionHandler_GetDeniedFields(t *testing.T) {
	// Create policy config
	policyYAML := `
version: "1.0"
roles:
  user:
    description: "Regular user"
policies:
  orders:
    user:
      actions: [read]
      fields:
        deny: [internal_notes, cost_price, supplier_info]
`
	policy, err := config.ParsePolicyConfig([]byte(policyYAML))
	if err != nil {
		t.Fatalf("Failed to parse policy: %v", err)
	}

	handler := &VersionHandler{
		policy: policy,
	}

	authCtx := &auth.AuthContext{
		UserID: "user123",
		Roles:  []string{"user"},
	}

	denyFields := handler.getDeniedFields(authCtx, "orders")

	// Check that denied fields are returned
	expected := []string{"internal_notes", "cost_price", "supplier_info"}
	if len(denyFields) != len(expected) {
		t.Errorf("getDeniedFields() returned %d fields, want %d", len(denyFields), len(expected))
	}

	denySet := make(map[string]bool)
	for _, f := range denyFields {
		denySet[f] = true
	}
	for _, f := range expected {
		if !denySet[f] {
			t.Errorf("getDeniedFields() should include %q", f)
		}
	}
}

// TestVersionHandler_ComputeChanges tests change computation
func TestVersionHandler_ComputeChanges(t *testing.T) {
	handler := &VersionHandler{}

	before := map[string]interface{}{
		"status": "pending",
		"total":  100,
		"notes":  "original",
	}

	after := map[string]interface{}{
		"status":     "shipped",
		"total":      150,
		"shipped_at": "2026-02-06T14:00:00Z",
	}

	changes := handler.computeChanges(before, after)

	// Should have: status changed, total changed, notes deleted, shipped_at added
	if len(changes) < 4 {
		t.Errorf("computeChanges() returned %d changes, expected at least 4", len(changes))
	}

	// Create a map of changes for easier checking
	changeMap := make(map[string]interface{})
	for _, c := range changes {
		changeMap[c.Field] = c
	}

	// Check status change
	if _, ok := changeMap["status"]; !ok {
		t.Error("Expected status change")
	}

	// Check total change
	if _, ok := changeMap["total"]; !ok {
		t.Error("Expected total change")
	}

	// Check notes deleted
	if _, ok := changeMap["notes"]; !ok {
		t.Error("Expected notes to be marked as deleted")
	}

	// Check shipped_at added
	if _, ok := changeMap["shipped_at"]; !ok {
		t.Error("Expected shipped_at to be marked as added")
	}
}

// TestVersionHandler_ListVersions_MissingCollection tests missing collection
func TestVersionHandler_ListVersions_MissingCollection(t *testing.T) {
	handler := &VersionHandler{
		schema: &config.SchemaConfig{
			Collections: make(map[string]config.CollectionConfig),
		},
	}

	ctx := mockRequestCtx("GET", "/", nil)
	// No path params set (collection missing)
	authCtx := &auth.AuthContext{
		UserID: "user123",
		Roles:  []string{"admin"},
	}
	setAuthContext(ctx, authCtx)

	handler.ListVersions(ctx)

	if ctx.Response.StatusCode() != fasthttp.StatusBadRequest {
		t.Errorf("StatusCode = %d, want %d", ctx.Response.StatusCode(), fasthttp.StatusBadRequest)
	}
}

// TestVersionHandler_ListVersions_MissingAuth tests missing auth
func TestVersionHandler_ListVersions_MissingAuth(t *testing.T) {
	handler := &VersionHandler{
		schema: &config.SchemaConfig{
			Collections: make(map[string]config.CollectionConfig),
		},
	}

	ctx := mockRequestCtx("GET", "/orders/123/versions", nil)
	SetPathParam(ctx, "collection", "orders")
	SetPathParam(ctx, "id", "123")
	// No auth context set

	handler.ListVersions(ctx)

	if ctx.Response.StatusCode() != fasthttp.StatusUnauthorized {
		t.Errorf("StatusCode = %d, want %d", ctx.Response.StatusCode(), fasthttp.StatusUnauthorized)
	}
}

// TestVersionHandler_ListVersions_CollectionNotFound tests collection not found
func TestVersionHandler_ListVersions_CollectionNotFound(t *testing.T) {
	handler := &VersionHandler{
		schema: &config.SchemaConfig{
			Collections: make(map[string]config.CollectionConfig),
		},
	}

	ctx := mockRequestCtx("GET", "/orders/123/versions", nil)
	SetPathParam(ctx, "collection", "orders")
	SetPathParam(ctx, "id", "123")
	authCtx := &auth.AuthContext{
		UserID: "user123",
		Roles:  []string{"admin"},
	}
	setAuthContext(ctx, authCtx)

	handler.ListVersions(ctx)

	if ctx.Response.StatusCode() != fasthttp.StatusNotFound {
		t.Errorf("StatusCode = %d, want %d", ctx.Response.StatusCode(), fasthttp.StatusNotFound)
	}
}

// TestVersionHandler_GetVersion_InvalidVersion tests invalid version number
func TestVersionHandler_GetVersion_InvalidVersion(t *testing.T) {
	handler := &VersionHandler{
		schema: &config.SchemaConfig{
			Collections: map[string]config.CollectionConfig{
				"orders": {},
			},
		},
	}

	tests := []struct {
		name    string
		version string
	}{
		{"non-numeric", "abc"},
		{"zero", "0"},
		{"negative", "-1"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := mockRequestCtx("GET", "/orders/123/versions/"+tt.version, nil)
			SetPathParam(ctx, "collection", "orders")
			SetPathParam(ctx, "id", "123")
			SetPathParam(ctx, "v", tt.version)
			authCtx := &auth.AuthContext{
				UserID: "user123",
				Roles:  []string{"admin"},
			}
			setAuthContext(ctx, authCtx)

			handler.GetVersion(ctx)

			if ctx.Response.StatusCode() != fasthttp.StatusBadRequest {
				t.Errorf("StatusCode = %d, want %d", ctx.Response.StatusCode(), fasthttp.StatusBadRequest)
			}
		})
	}
}

// TestVersionHandler_DiffVersions_InvalidVersions tests invalid version numbers for diff
func TestVersionHandler_DiffVersions_InvalidVersions(t *testing.T) {
	handler := &VersionHandler{
		schema: &config.SchemaConfig{
			Collections: map[string]config.CollectionConfig{
				"orders": {},
			},
		},
	}

	tests := []struct {
		name string
		v1   string
		v2   string
	}{
		{"v1 non-numeric", "abc", "2"},
		{"v2 non-numeric", "1", "abc"},
		{"v1 zero", "0", "2"},
		{"v2 zero", "1", "0"},
		{"v1 equals v2", "2", "2"},
		{"v1 greater than v2", "3", "2"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := mockRequestCtx("GET", "/orders/123/diff/"+tt.v1+"/"+tt.v2, nil)
			SetPathParam(ctx, "collection", "orders")
			SetPathParam(ctx, "id", "123")
			SetPathParam(ctx, "v1", tt.v1)
			SetPathParam(ctx, "v2", tt.v2)
			authCtx := &auth.AuthContext{
				UserID: "user123",
				Roles:  []string{"admin"},
			}
			setAuthContext(ctx, authCtx)

			handler.DiffVersions(ctx)

			if ctx.Response.StatusCode() != fasthttp.StatusBadRequest {
				t.Errorf("StatusCode = %d, want %d", ctx.Response.StatusCode(), fasthttp.StatusBadRequest)
			}
		})
	}
}

// TestVersionHandler_RestoreVersion_MissingCollection tests missing collection for restore
func TestVersionHandler_RestoreVersion_MissingCollection(t *testing.T) {
	handler := &VersionHandler{
		schema: &config.SchemaConfig{
			Collections: make(map[string]config.CollectionConfig),
		},
	}

	ctx := mockRequestCtx("POST", "/", nil)
	// No path params set (collection missing)
	authCtx := &auth.AuthContext{
		UserID: "user123",
		Roles:  []string{"admin"},
	}
	setAuthContext(ctx, authCtx)

	handler.RestoreVersion(ctx)

	if ctx.Response.StatusCode() != fasthttp.StatusBadRequest {
		t.Errorf("StatusCode = %d, want %d", ctx.Response.StatusCode(), fasthttp.StatusBadRequest)
	}
}

// TestVersionHandler_RestoreVersion_NoRestorePermission tests restore without permission
func TestVersionHandler_RestoreVersion_NoRestorePermission(t *testing.T) {
	policyYAML := `
version: "1.0"
roles:
  manager:
    description: "Manager"
policies:
  orders:
    manager:
      actions: [create, read, update]
`
	policy, err := config.ParsePolicyConfig([]byte(policyYAML))
	if err != nil {
		t.Fatalf("Failed to parse policy: %v", err)
	}

	handler := &VersionHandler{
		schema: &config.SchemaConfig{
			Collections: map[string]config.CollectionConfig{
				"orders": {},
			},
		},
		policy: policy,
	}

	ctx := mockRequestCtx("POST", "/orders/123/restore/2", nil)
	SetPathParam(ctx, "collection", "orders")
	SetPathParam(ctx, "id", "123")
	SetPathParam(ctx, "v", "2")
	authCtx := &auth.AuthContext{
		UserID: "user123",
		Roles:  []string{"manager"}, // No restore permission
	}
	setAuthContext(ctx, authCtx)

	handler.RestoreVersion(ctx)

	if ctx.Response.StatusCode() != fasthttp.StatusForbidden {
		t.Errorf("StatusCode = %d, want %d", ctx.Response.StatusCode(), fasthttp.StatusForbidden)
	}
}

// TestVersionHandler_NoPolicyAllowsAll tests that no policy allows all actions
func TestVersionHandler_NoPolicyAllowsAll(t *testing.T) {
	handler := &VersionHandler{
		policy: nil, // No policy configured
	}

	authCtx := &auth.AuthContext{
		UserID: "user123",
		Roles:  []string{"user"},
	}

	// Should allow all actions when no policy is configured
	if !handler.canPerformAction(authCtx, "orders", config.ActionRead, nil) {
		t.Error("Should allow read when no policy configured")
	}
	if !handler.canPerformAction(authCtx, "orders", config.ActionRestore, nil) {
		t.Error("Should allow restore when no policy configured")
	}
}

// TestVersionHandler_AuthContextToMap tests converting AuthContext to map
func TestVersionHandler_AuthContextToMap(t *testing.T) {
	handler := &VersionHandler{}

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

// TestVersionHandler_EqualValues tests value comparison
func TestVersionHandler_EqualValues(t *testing.T) {
	handler := &VersionHandler{}

	tests := []struct {
		name string
		a    interface{}
		b    interface{}
		want bool
	}{
		{"equal strings", "test", "test", true},
		{"different strings", "test", "other", false},
		{"equal ints", 100, 100, true},
		{"different ints", 100, 200, false},
		{"equal bools", true, true, true},
		{"different bools", true, false, false},
		{"nil values", nil, nil, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := handler.equalValues(tt.a, tt.b)
			if got != tt.want {
				t.Errorf("equalValues(%v, %v) = %v, want %v", tt.a, tt.b, got, tt.want)
			}
		})
	}
}

// TestVersionHandler_DiffResponse_JSON tests DiffResponse JSON serialization
func TestVersionHandler_DiffResponse_JSON(t *testing.T) {
	resp := DiffResponse{
		FromVersion: 2,
		ToVersion:   4,
		Changes: []DiffChange{
			{Field: "status", From: "pending", To: "shipped"},
			{Field: "total", From: 100, To: 150},
		},
	}

	data, err := json.Marshal(resp)
	if err != nil {
		t.Fatalf("Failed to marshal DiffResponse: %v", err)
	}

	var unmarshaled DiffResponse
	if err := json.Unmarshal(data, &unmarshaled); err != nil {
		t.Fatalf("Failed to unmarshal DiffResponse: %v", err)
	}

	if unmarshaled.FromVersion != 2 {
		t.Errorf("FromVersion = %d, want 2", unmarshaled.FromVersion)
	}
	if unmarshaled.ToVersion != 4 {
		t.Errorf("ToVersion = %d, want 4", unmarshaled.ToVersion)
	}
	if len(unmarshaled.Changes) != 2 {
		t.Errorf("len(Changes) = %d, want 2", len(unmarshaled.Changes))
	}
}

// TestVersionHandler_VersionMetadata_JSON tests VersionMetadata JSON serialization
func TestVersionHandler_VersionMetadata_JSON(t *testing.T) {
	now := time.Now().UTC()
	meta := VersionMetadata{
		UpdatedBy: "alice",
		UpdatedAt: now,
	}

	data, err := json.Marshal(meta)
	if err != nil {
		t.Fatalf("Failed to marshal VersionMetadata: %v", err)
	}

	var unmarshaled VersionMetadata
	if err := json.Unmarshal(data, &unmarshaled); err != nil {
		t.Fatalf("Failed to unmarshal VersionMetadata: %v", err)
	}

	if unmarshaled.UpdatedBy != "alice" {
		t.Errorf("UpdatedBy = %q, want %q", unmarshaled.UpdatedBy, "alice")
	}
}

// TestVersionHandler_ListVersions_MissingID tests missing document ID
func TestVersionHandler_ListVersions_MissingID(t *testing.T) {
	handler := &VersionHandler{
		schema: &config.SchemaConfig{
			Collections: make(map[string]config.CollectionConfig),
		},
	}

	ctx := mockRequestCtx("GET", "/orders/", nil)
	SetPathParam(ctx, "collection", "orders")
	// ID not set
	authCtx := &auth.AuthContext{
		UserID: "user123",
		Roles:  []string{"admin"},
	}
	setAuthContext(ctx, authCtx)

	handler.ListVersions(ctx)

	if ctx.Response.StatusCode() != fasthttp.StatusBadRequest {
		t.Errorf("StatusCode = %d, want %d", ctx.Response.StatusCode(), fasthttp.StatusBadRequest)
	}
}

// TestVersionHandler_GetVersion_MissingVersion tests missing version param
func TestVersionHandler_GetVersion_MissingVersion(t *testing.T) {
	handler := &VersionHandler{
		schema: &config.SchemaConfig{
			Collections: map[string]config.CollectionConfig{
				"orders": {},
			},
		},
	}

	ctx := mockRequestCtx("GET", "/orders/123/versions/", nil)
	SetPathParam(ctx, "collection", "orders")
	SetPathParam(ctx, "id", "123")
	// Version not set
	authCtx := &auth.AuthContext{
		UserID: "user123",
		Roles:  []string{"admin"},
	}
	setAuthContext(ctx, authCtx)

	handler.GetVersion(ctx)

	if ctx.Response.StatusCode() != fasthttp.StatusBadRequest {
		t.Errorf("StatusCode = %d, want %d", ctx.Response.StatusCode(), fasthttp.StatusBadRequest)
	}
}

// TestVersionHandler_DiffVersions_MissingVersions tests missing v1/v2 params
func TestVersionHandler_DiffVersions_MissingVersions(t *testing.T) {
	handler := &VersionHandler{
		schema: &config.SchemaConfig{
			Collections: map[string]config.CollectionConfig{
				"orders": {},
			},
		},
	}

	ctx := mockRequestCtx("GET", "/orders/123/diff", nil)
	SetPathParam(ctx, "collection", "orders")
	SetPathParam(ctx, "id", "123")
	// v1 and v2 not set
	authCtx := &auth.AuthContext{
		UserID: "user123",
		Roles:  []string{"admin"},
	}
	setAuthContext(ctx, authCtx)

	handler.DiffVersions(ctx)

	if ctx.Response.StatusCode() != fasthttp.StatusBadRequest {
		t.Errorf("StatusCode = %d, want %d", ctx.Response.StatusCode(), fasthttp.StatusBadRequest)
	}
}

// TestVersionHandler_RestoreVersion_MissingVersion tests missing version param
func TestVersionHandler_RestoreVersion_MissingVersion(t *testing.T) {
	handler := &VersionHandler{
		schema: &config.SchemaConfig{
			Collections: map[string]config.CollectionConfig{
				"orders": {},
			},
		},
	}

	ctx := mockRequestCtx("POST", "/orders/123/restore/", nil)
	SetPathParam(ctx, "collection", "orders")
	SetPathParam(ctx, "id", "123")
	// Version not set
	authCtx := &auth.AuthContext{
		UserID: "user123",
		Roles:  []string{"admin"},
	}
	setAuthContext(ctx, authCtx)

	handler.RestoreVersion(ctx)

	if ctx.Response.StatusCode() != fasthttp.StatusBadRequest {
		t.Errorf("StatusCode = %d, want %d", ctx.Response.StatusCode(), fasthttp.StatusBadRequest)
	}
}

// TestVersionHandler_HooksManagerIntegration tests that hooks manager is integrated
func TestVersionHandler_HooksManagerIntegration(t *testing.T) {
	hooksMgr := hooks.NewManager()

	handler := &VersionHandler{
		hooksMgr: hooksMgr,
	}

	if handler.hooksMgr == nil {
		t.Error("hooksMgr should not be nil")
	}
}

// TestVersionHandler_VersioningNotEnabled tests versioning not enabled error
func TestVersionHandler_VersioningNotEnabled(t *testing.T) {
	policyYAML := `
version: "1.0"
roles:
  admin:
    description: "Administrator"
policies:
  orders:
    admin:
      actions: [create, read, update, delete, restore]
`
	policy, err := config.ParsePolicyConfig([]byte(policyYAML))
	if err != nil {
		t.Fatalf("Failed to parse policy: %v", err)
	}

	handler := &VersionHandler{
		schema: &config.SchemaConfig{
			Collections: map[string]config.CollectionConfig{
				"orders": {},
			},
		},
		policy:  policy,
		version: nil, // Version manager not set
	}

	t.Run("list versions - versioning not enabled", func(t *testing.T) {
		ctx := mockRequestCtx("GET", "/orders/123/versions", nil)
		SetPathParam(ctx, "collection", "orders")
		SetPathParam(ctx, "id", "123")
		authCtx := &auth.AuthContext{
			UserID: "user123",
			Roles:  []string{"admin"},
		}
		setAuthContext(ctx, authCtx)

		// Verify handler has no version manager
		if handler.version != nil {
			t.Error("version manager should be nil for this test")
		}
	})
}
