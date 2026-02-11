package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadPolicyConfig(t *testing.T) {
	// Create a temporary policy file
	tmpDir := t.TempDir()
	policyPath := filepath.Join(tmpDir, "policy.yml")

	policyContent := `
version: "1.0"

roles:
  viewer:
    description: "Read-only access"
  
  editor:
    inherits: [viewer]
    description: "Can edit"
  
  admin:
    inherits: [editor]
    description: "Full access"

templates:
  own_records:
    employee:
      actions: [create, read, update]
      when: doc.created_by == user.id
      fields:
        deny: [internal_notes]

policies:
  orders:
    admin:
      actions: [create, read, update, delete, restore, aggregate]
    
    viewer:
      actions: [read]
      when: doc.company_id == user.tenant_id

defaults:
  deny_all: true
  audit_log: true
`
	if err := os.WriteFile(policyPath, []byte(policyContent), 0644); err != nil {
		t.Fatalf("Failed to write test policy file: %v", err)
	}

	cfg, err := LoadPolicyConfig(policyPath)
	if err != nil {
		t.Fatalf("LoadPolicyConfig failed: %v", err)
	}

	// Verify version
	if cfg.Version != "1.0" {
		t.Errorf("Expected version '1.0', got '%s'", cfg.Version)
	}

	// Verify roles
	if len(cfg.Roles) != 3 {
		t.Errorf("Expected 3 roles, got %d", len(cfg.Roles))
	}

	// Verify admin role
	admin, ok := cfg.Roles["admin"]
	if !ok {
		t.Fatal("admin role not found")
	}
	if admin.Description != "Full access" {
		t.Errorf("Expected admin description 'Full access', got '%s'", admin.Description)
	}

	// Verify inheritance resolution
	if len(admin.ResolvedInherits) != 2 {
		t.Errorf("Expected admin to inherit from 2 roles, got %d: %v", len(admin.ResolvedInherits), admin.ResolvedInherits)
	}

	// Verify policies
	if len(cfg.Policies) != 1 {
		t.Errorf("Expected 1 policy, got %d", len(cfg.Policies))
	}

	// Verify orders policy
	ordersPolicy, ok := cfg.Policies["orders"]
	if !ok {
		t.Fatal("orders policy not found")
	}

	adminPolicy, ok := ordersPolicy["admin"]
	if !ok {
		t.Fatal("admin policy for orders not found")
	}
	if len(adminPolicy.Actions) != 6 {
		t.Errorf("Expected 6 actions for admin on orders, got %d", len(adminPolicy.Actions))
	}

	// Verify defaults
	if !cfg.Defaults.DenyAll {
		t.Error("Expected deny_all to be true")
	}
	if !cfg.Defaults.AuditLog {
		t.Error("Expected audit_log to be true")
	}
}

func TestParsePolicyConfig(t *testing.T) {
	tests := []struct {
		name        string
		yaml        string
		expectError bool
		errorMsg    string
	}{
		{
			name: "valid minimal config",
			yaml: `
version: "1.0"
roles:
  admin:
    description: "Admin"
policies: {}
`,
			expectError: false,
		},
		{
			name: "missing version",
			yaml: `
roles:
  admin:
    description: "Admin"
`,
			expectError: true,
			errorMsg:    "version is required",
		},
		{
			name: "no roles defined",
			yaml: `
version: "1.0"
policies: {}
`,
			expectError: true,
			errorMsg:    "at least one role must be defined",
		},
		{
			name: "invalid action",
			yaml: `
version: "1.0"
roles:
  admin:
    description: "Admin"
policies:
  orders:
    admin:
      actions: [invalid_action]
`,
			expectError: true,
			errorMsg:    "invalid action",
		},
		{
			name: "circular inheritance",
			yaml: `
version: "1.0"
roles:
  a:
    inherits: [b]
  b:
    inherits: [a]
policies: {}
`,
			expectError: true,
			errorMsg:    "circular inheritance",
		},
		{
			name: "undefined inherited role",
			yaml: `
version: "1.0"
roles:
  admin:
    inherits: [nonexistent]
policies: {}
`,
			expectError: true,
			errorMsg:    "undefined role",
		},
		{
			name: "undefined role in policy",
			yaml: `
version: "1.0"
roles:
  admin:
    description: "Admin"
policies:
  orders:
    nonexistent:
      actions: [read]
`,
			expectError: true,
			errorMsg:    "undefined role",
		},
		{
			name: "valid field policy",
			yaml: `
version: "1.0"
roles:
  admin:
    description: "Admin"
policies:
  orders:
    admin:
      actions: [read]
      fields:
        allow: [_id, name]
        deny: [secret]
        deny_write: [created_at]
        mask:
          email: email
          phone: phone
`,
			expectError: false,
		},
		{
			name: "invalid mask type",
			yaml: `
version: "1.0"
roles:
  admin:
    description: "Admin"
policies:
  orders:
    admin:
      actions: [read]
      fields:
        mask:
          email: invalid_mask
`,
			expectError: true,
			errorMsg:    "invalid mask type",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := ParsePolicyConfig([]byte(tt.yaml))
			if tt.expectError {
				if err == nil {
					t.Error("Expected error but got none")
				} else if tt.errorMsg != "" && !policyTestContainsString(err.Error(), tt.errorMsg) {
					t.Errorf("Expected error containing '%s', got '%s'", tt.errorMsg, err.Error())
				}
			} else {
				if err != nil {
					t.Errorf("Unexpected error: %v", err)
				}
			}
		})
	}
}

func TestRoleInheritance(t *testing.T) {
	yaml := `
version: "1.0"
roles:
  viewer:
    description: "Read-only"
  
  editor:
    inherits: [viewer]
    description: "Can edit"
  
  admin:
    inherits: [editor]
    description: "Full access"
  
  manager:
    inherits: [editor]
    description: "Manager"

policies: {}
`
	cfg, err := ParsePolicyConfig([]byte(yaml))
	if err != nil {
		t.Fatalf("ParsePolicyConfig failed: %v", err)
	}

	// Test viewer (no inheritance)
	viewer := cfg.Roles["viewer"]
	if len(viewer.ResolvedInherits) != 0 {
		t.Errorf("viewer should have no inheritance, got %v", viewer.ResolvedInherits)
	}

	// Test editor (inherits from viewer)
	editor := cfg.Roles["editor"]
	if len(editor.ResolvedInherits) != 1 || editor.ResolvedInherits[0] != "viewer" {
		t.Errorf("editor should inherit from [viewer], got %v", editor.ResolvedInherits)
	}

	// Test admin (inherits from editor which inherits from viewer)
	admin := cfg.Roles["admin"]
	if len(admin.ResolvedInherits) != 2 {
		t.Errorf("admin should inherit from 2 roles, got %d: %v", len(admin.ResolvedInherits), admin.ResolvedInherits)
	}
	// Should contain both editor and viewer
	hasEditor := false
	hasViewer := false
	for _, role := range admin.ResolvedInherits {
		if role == "editor" {
			hasEditor = true
		}
		if role == "viewer" {
			hasViewer = true
		}
	}
	if !hasEditor || !hasViewer {
		t.Errorf("admin should inherit from editor and viewer, got %v", admin.ResolvedInherits)
	}

	// Test InheritsFrom helper
	if !cfg.InheritsFrom("admin", "editor") {
		t.Error("admin should inherit from editor")
	}
	if !cfg.InheritsFrom("admin", "viewer") {
		t.Error("admin should inherit from viewer")
	}
	if cfg.InheritsFrom("viewer", "admin") {
		t.Error("viewer should not inherit from admin")
	}
}

func TestTemplateResolution(t *testing.T) {
	yaml := `
version: "1.0"
roles:
  employee:
    description: "Employee"

templates:
  own_records:
    employee:
      actions: [create, read, update]
      when: doc.created_by == user.id
      fields:
        deny: [internal_notes]

policies:
  orders:
    employee:
      template: own_records
      fields:
        deny: [secret]
`
	cfg, err := ParsePolicyConfig([]byte(yaml))
	if err != nil {
		t.Fatalf("ParsePolicyConfig failed: %v", err)
	}

	ordersPolicy := cfg.Policies["orders"]["employee"]

	// Template should be cleared after resolution
	if ordersPolicy.Template != "" {
		t.Error("Template reference should be cleared after resolution")
	}

	// Actions should come from template
	if len(ordersPolicy.Actions) != 3 {
		t.Errorf("Expected 3 actions from template, got %d", len(ordersPolicy.Actions))
	}

	// When should come from template
	if ordersPolicy.When != "doc.created_by == user.id" {
		t.Errorf("Expected when from template, got '%s'", ordersPolicy.When)
	}

	// Fields.Deny should be overridden by policy (not merged)
	if ordersPolicy.Fields == nil {
		t.Fatal("Fields should not be nil")
	}
	if len(ordersPolicy.Fields.Deny) != 1 || ordersPolicy.Fields.Deny[0] != "secret" {
		t.Errorf("Expected deny [secret], got %v", ordersPolicy.Fields.Deny)
	}
}

func TestTemplateResolutionWithOverride(t *testing.T) {
	yaml := `
version: "1.0"
roles:
  employee:
    description: "Employee"

templates:
  own_records:
    employee:
      actions: [create, read, update]
      when: doc.created_by == user.id

policies:
  orders:
    employee:
      template: own_records
      actions: [read]
      when: doc.company_id == user.tenant_id
`
	cfg, err := ParsePolicyConfig([]byte(yaml))
	if err != nil {
		t.Fatalf("ParsePolicyConfig failed: %v", err)
	}

	ordersPolicy := cfg.Policies["orders"]["employee"]

	// Actions should be overridden
	if len(ordersPolicy.Actions) != 1 || ordersPolicy.Actions[0] != ActionRead {
		t.Errorf("Expected actions [read], got %v", ordersPolicy.Actions)
	}

	// When should be overridden
	if ordersPolicy.When != "doc.company_id == user.tenant_id" {
		t.Errorf("Expected overridden when, got '%s'", ordersPolicy.When)
	}
}

func TestUndefinedTemplate(t *testing.T) {
	yaml := `
version: "1.0"
roles:
  employee:
    description: "Employee"

policies:
  orders:
    employee:
      template: nonexistent
`
	_, err := ParsePolicyConfig([]byte(yaml))
	if err == nil {
		t.Error("Expected error for undefined template")
	}
	if !policyTestContainsString(err.Error(), "undefined template") {
		t.Errorf("Expected error about undefined template, got: %v", err)
	}
}

func TestEnvVarSubstitution(t *testing.T) {
	// Set environment variable
	os.Setenv("TEST_POLICY_ISSUER", "test-issuer")
	defer os.Unsetenv("TEST_POLICY_ISSUER")

	yaml := `
version: "1.0"
roles:
  admin:
    description: "Admin for ${ENV.TEST_POLICY_ISSUER}"
policies: {}
`
	cfg, err := ParsePolicyConfig([]byte(yaml))
	if err != nil {
		t.Fatalf("ParsePolicyConfig failed: %v", err)
	}

	if cfg.Roles["admin"].Description != "Admin for test-issuer" {
		t.Errorf("Expected description with substituted env var, got '%s'", cfg.Roles["admin"].Description)
	}
}

func TestEnvVarSubstitutionMissing(t *testing.T) {
	// Ensure the env var doesn't exist
	os.Unsetenv("NONEXISTENT_VAR_12345")

	yaml := `
version: "1.0"
roles:
  admin:
    description: "Value: ${ENV.NONEXISTENT_VAR_12345}"
policies: {}
`
	cfg, err := ParsePolicyConfig([]byte(yaml))
	if err != nil {
		t.Fatalf("ParsePolicyConfig failed: %v", err)
	}

	// Should keep original if env var not found
	if cfg.Roles["admin"].Description != "Value: ${ENV.NONEXISTENT_VAR_12345}" {
		t.Errorf("Expected original value preserved, got '%s'", cfg.Roles["admin"].Description)
	}
}

func TestGetRolePolicy(t *testing.T) {
	yaml := `
version: "1.0"
roles:
  viewer:
    description: "Viewer"
  editor:
    inherits: [viewer]
    description: "Editor"

policies:
  orders:
    viewer:
      actions: [read]
    editor:
      actions: [read, update]
`
	cfg, err := ParsePolicyConfig([]byte(yaml))
	if err != nil {
		t.Fatalf("ParsePolicyConfig failed: %v", err)
	}

	// Direct policy lookup
	viewerPolicy := cfg.GetRolePolicy("orders", "viewer")
	if viewerPolicy == nil {
		t.Fatal("Expected to find viewer policy")
	}
	if len(viewerPolicy.Actions) != 1 || viewerPolicy.Actions[0] != ActionRead {
		t.Errorf("Expected viewer to have [read], got %v", viewerPolicy.Actions)
	}

	// Editor has its own policy
	editorPolicy := cfg.GetRolePolicy("orders", "editor")
	if editorPolicy == nil {
		t.Fatal("Expected to find editor policy")
	}
	if len(editorPolicy.Actions) != 2 {
		t.Errorf("Expected editor to have 2 actions, got %d", len(editorPolicy.Actions))
	}

	// Non-existent collection
	if cfg.GetRolePolicy("nonexistent", "viewer") != nil {
		t.Error("Expected nil for nonexistent collection")
	}

	// Non-existent role
	if cfg.GetRolePolicy("orders", "nonexistent") != nil {
		t.Error("Expected nil for nonexistent role")
	}
}

func TestGetRolePolicyWithInheritance(t *testing.T) {
	yaml := `
version: "1.0"
roles:
  viewer:
    description: "Viewer"
  editor:
    inherits: [viewer]
    description: "Editor"
  admin:
    inherits: [editor]
    description: "Admin"

policies:
  orders:
    viewer:
      actions: [read]
`
	cfg, err := ParsePolicyConfig([]byte(yaml))
	if err != nil {
		t.Fatalf("ParsePolicyConfig failed: %v", err)
	}

	// Admin should inherit viewer's policy (through editor)
	adminPolicy := cfg.GetRolePolicy("orders", "admin")
	if adminPolicy == nil {
		t.Fatal("Expected admin to inherit viewer policy")
	}
	if len(adminPolicy.Actions) != 1 || adminPolicy.Actions[0] != ActionRead {
		t.Errorf("Expected inherited [read], got %v", adminPolicy.Actions)
	}
}

func TestHasAction(t *testing.T) {
	yaml := `
version: "1.0"
roles:
  admin:
    description: "Admin"
  viewer:
    description: "Viewer"

policies:
  orders:
    admin:
      actions: [create, read, update, delete]
    viewer:
      actions: [read]
`
	cfg, err := ParsePolicyConfig([]byte(yaml))
	if err != nil {
		t.Fatalf("ParsePolicyConfig failed: %v", err)
	}

	// Admin has all actions
	if !cfg.HasAction("orders", "admin", ActionCreate) {
		t.Error("admin should have create action")
	}
	if !cfg.HasAction("orders", "admin", ActionRead) {
		t.Error("admin should have read action")
	}
	if !cfg.HasAction("orders", "admin", ActionUpdate) {
		t.Error("admin should have update action")
	}
	if !cfg.HasAction("orders", "admin", ActionDelete) {
		t.Error("admin should have delete action")
	}
	if cfg.HasAction("orders", "admin", ActionRestore) {
		t.Error("admin should not have restore action")
	}

	// Viewer only has read
	if cfg.HasAction("orders", "viewer", ActionCreate) {
		t.Error("viewer should not have create action")
	}
	if !cfg.HasAction("orders", "viewer", ActionRead) {
		t.Error("viewer should have read action")
	}

	// Non-existent collection/role
	if cfg.HasAction("nonexistent", "admin", ActionRead) {
		t.Error("should return false for nonexistent collection")
	}
	if cfg.HasAction("orders", "nonexistent", ActionRead) {
		t.Error("should return false for nonexistent role")
	}
}

func TestGetAllRoles(t *testing.T) {
	yaml := `
version: "1.0"
roles:
  admin:
    description: "Admin"
  viewer:
    description: "Viewer"
  editor:
    description: "Editor"
policies: {}
`
	cfg, err := ParsePolicyConfig([]byte(yaml))
	if err != nil {
		t.Fatalf("ParsePolicyConfig failed: %v", err)
	}

	roles := cfg.GetAllRoles()
	if len(roles) != 3 {
		t.Errorf("Expected 3 roles, got %d", len(roles))
	}

	// Check all roles are present (order may vary due to map iteration)
	roleSet := make(map[string]bool)
	for _, r := range roles {
		roleSet[r] = true
	}
	for _, expected := range []string{"admin", "viewer", "editor"} {
		if !roleSet[expected] {
			t.Errorf("Expected role %s not found", expected)
		}
	}
}

func TestGetAllCollections(t *testing.T) {
	yaml := `
version: "1.0"
roles:
  admin:
    description: "Admin"
policies:
  orders:
    admin:
      actions: [read]
  users:
    admin:
      actions: [read]
  products:
    admin:
      actions: [read]
`
	cfg, err := ParsePolicyConfig([]byte(yaml))
	if err != nil {
		t.Fatalf("ParsePolicyConfig failed: %v", err)
	}

	collections := cfg.GetAllCollections()
	if len(collections) != 3 {
		t.Errorf("Expected 3 collections, got %d", len(collections))
	}

	collSet := make(map[string]bool)
	for _, c := range collections {
		collSet[c] = true
	}
	for _, expected := range []string{"orders", "users", "products"} {
		if !collSet[expected] {
			t.Errorf("Expected collection %s not found", expected)
		}
	}
}

func TestParseAction(t *testing.T) {
	tests := []struct {
		input       string
		expected    Action
		expectError bool
	}{
		{"create", ActionCreate, false},
		{"read", ActionRead, false},
		{"update", ActionUpdate, false},
		{"delete", ActionDelete, false},
		{"restore", ActionRestore, false},
		{"aggregate", ActionAggregate, false},
		{"CREATE", ActionCreate, false}, // Case insensitive
		{"Read", ActionRead, false},     // Case insensitive
		{"invalid", "", true},
		{"", "", true},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			action, err := ParseAction(tt.input)
			if tt.expectError {
				if err == nil {
					t.Error("Expected error but got none")
				}
			} else {
				if err != nil {
					t.Errorf("Unexpected error: %v", err)
				}
				if action != tt.expected {
					t.Errorf("Expected %v, got %v", tt.expected, action)
				}
			}
		})
	}
}

func TestActionString(t *testing.T) {
	tests := []struct {
		action   Action
		expected string
	}{
		{ActionCreate, "create"},
		{ActionRead, "read"},
		{ActionUpdate, "update"},
		{ActionDelete, "delete"},
		{ActionRestore, "restore"},
		{ActionAggregate, "aggregate"},
	}

	for _, tt := range tests {
		t.Run(string(tt.action), func(t *testing.T) {
			if tt.action.String() != tt.expected {
				t.Errorf("Expected %s, got %s", tt.expected, tt.action.String())
			}
		})
	}
}

func TestMaskTypeString(t *testing.T) {
	tests := []struct {
		mask     MaskType
		expected string
	}{
		{MaskEmail, "email"},
		{MaskPhone, "phone"},
		{MaskPartial, "partial"},
	}

	for _, tt := range tests {
		t.Run(string(tt.mask), func(t *testing.T) {
			if tt.mask.String() != tt.expected {
				t.Errorf("Expected %s, got %s", tt.expected, tt.mask.String())
			}
		})
	}
}

func TestFieldPolicyCopy(t *testing.T) {
	original := &FieldPolicy{
		Allow:     []string{"field1", "field2"},
		Deny:      []string{"secret"},
		DenyWrite: []string{"created_at"},
		Mask: map[string]MaskType{
			"email": MaskEmail,
			"phone": MaskPhone,
		},
	}

	copied := copyFieldPolicy(original)

	// Verify copy is independent
	copied.Allow[0] = "modified"
	copied.Deny[0] = "modified"
	copied.DenyWrite[0] = "modified"
	copied.Mask["email"] = MaskPartial

	// Original should be unchanged
	if original.Allow[0] != "field1" {
		t.Error("Original Allow was modified")
	}
	if original.Deny[0] != "secret" {
		t.Error("Original Deny was modified")
	}
	if original.DenyWrite[0] != "created_at" {
		t.Error("Original DenyWrite was modified")
	}
	if original.Mask["email"] != MaskEmail {
		t.Error("Original Mask was modified")
	}
}

func TestMultipleInheritance(t *testing.T) {
	yaml := `
version: "1.0"
roles:
  base1:
    description: "Base 1"
  base2:
    description: "Base 2"
  combined:
    inherits: [base1, base2]
    description: "Combined"

policies: {}
`
	cfg, err := ParsePolicyConfig([]byte(yaml))
	if err != nil {
		t.Fatalf("ParsePolicyConfig failed: %v", err)
	}

	combined := cfg.Roles["combined"]
	if len(combined.ResolvedInherits) != 2 {
		t.Errorf("Expected 2 inherited roles, got %d: %v", len(combined.ResolvedInherits), combined.ResolvedInherits)
	}

	// Both base roles should be in the inheritance chain
	hasBase1 := false
	hasBase2 := false
	for _, role := range combined.ResolvedInherits {
		if role == "base1" {
			hasBase1 = true
		}
		if role == "base2" {
			hasBase2 = true
		}
	}
	if !hasBase1 || !hasBase2 {
		t.Errorf("Expected both base1 and base2 in inheritance, got %v", combined.ResolvedInherits)
	}
}

func TestDiamondInheritance(t *testing.T) {
	// Diamond pattern: D inherits from B and C, both of which inherit from A
	yaml := `
version: "1.0"
roles:
  a:
    description: "A"
  b:
    inherits: [a]
    description: "B"
  c:
    inherits: [a]
    description: "C"
  d:
    inherits: [b, c]
    description: "D"

policies: {}
`
	cfg, err := ParsePolicyConfig([]byte(yaml))
	if err != nil {
		t.Fatalf("ParsePolicyConfig failed: %v", err)
	}

	d := cfg.Roles["d"]
	// D should inherit from B, A, C (A appears in both chains but should only appear once)
	// The exact order depends on resolution, but there should be no duplicates

	seenCount := make(map[string]int)
	for _, role := range d.ResolvedInherits {
		seenCount[role]++
	}

	for role, count := range seenCount {
		if count > 1 {
			t.Errorf("Role %s appears %d times in inheritance chain (should be 1)", role, count)
		}
	}

	// Should have b, c, and a (no duplicates)
	if len(d.ResolvedInherits) != 3 {
		t.Errorf("Expected 3 roles in inheritance chain, got %d: %v", len(d.ResolvedInherits), d.ResolvedInherits)
	}
}

func TestLoadExamplePolicy(t *testing.T) {
	// Test loading the example policy file if it exists
	examplePath := "../../examples/config/policy.yml"
	if _, err := os.Stat(examplePath); os.IsNotExist(err) {
		t.Skip("Example policy file not found, skipping")
	}

	cfg, err := LoadPolicyConfig(examplePath)
	if err != nil {
		t.Fatalf("Failed to load example policy: %v", err)
	}

	// Basic validation
	if cfg.Version == "" {
		t.Error("Version should not be empty")
	}
	if len(cfg.Roles) == 0 {
		t.Error("Roles should not be empty")
	}
	if len(cfg.Policies) == 0 {
		t.Error("Policies should not be empty")
	}
}

// Helper function
func policyTestContainsString(s, substr string) bool {
	return len(s) >= len(substr) && (s == substr || len(s) > 0 && policyTestContainsSubstring(s, substr))
}

func policyTestContainsSubstring(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}
