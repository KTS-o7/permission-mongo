package auth

import (
	"context"
	"testing"
	"time"
)

func TestFromClaims(t *testing.T) {
	now := time.Now()
	claims := &JWTClaims{
		Subject:   "user-123",
		TenantID:  "tenant-abc",
		Roles:     []string{"admin", "editor"},
		IssuedAt:  now,
		ExpiresAt: now.Add(time.Hour),
		Issuer:    "test-issuer",
		Audience:  []string{"test-audience"},
		Extra: map[string]interface{}{
			"department": "engineering",
			"level":      3,
		},
	}

	ctx := FromClaims(claims)
	if ctx == nil {
		t.Fatal("Expected non-nil AuthContext")
	}

	if ctx.UserID != "user-123" {
		t.Errorf("Expected UserID user-123, got %s", ctx.UserID)
	}
	if ctx.TenantID != "tenant-abc" {
		t.Errorf("Expected TenantID tenant-abc, got %s", ctx.TenantID)
	}
	if len(ctx.Roles) != 2 {
		t.Errorf("Expected 2 roles, got %d", len(ctx.Roles))
	}

	// Check claims map
	sub, ok := ctx.Claims["sub"]
	if !ok || sub != "user-123" {
		t.Errorf("Expected sub claim to be user-123")
	}

	// Check extra claims were copied
	dept, ok := ctx.Claims["department"]
	if !ok || dept != "engineering" {
		t.Errorf("Expected department claim to be engineering")
	}
}

func TestFromClaims_NilClaims(t *testing.T) {
	ctx := FromClaims(nil)
	if ctx != nil {
		t.Error("Expected nil AuthContext for nil claims")
	}
}

func TestFromClaims_ZeroTimes(t *testing.T) {
	claims := &JWTClaims{
		Subject: "user-123",
		// IssuedAt and ExpiresAt are zero values
	}

	ctx := FromClaims(claims)
	if ctx == nil {
		t.Fatal("Expected non-nil AuthContext")
	}

	// iat and exp should not be in claims map since they're zero
	if _, ok := ctx.Claims["iat"]; ok {
		t.Error("iat should not be set for zero time")
	}
	if _, ok := ctx.Claims["exp"]; ok {
		t.Error("exp should not be set for zero time")
	}
}

func TestAuthContext_HasRole(t *testing.T) {
	ctx := &AuthContext{
		Roles: []string{"admin", "editor", "viewer"},
	}

	tests := []struct {
		role     string
		expected bool
	}{
		{"admin", true},
		{"editor", true},
		{"viewer", true},
		{"manager", false},
		{"", false},
	}

	for _, tt := range tests {
		t.Run(tt.role, func(t *testing.T) {
			result := ctx.HasRole(tt.role)
			if result != tt.expected {
				t.Errorf("HasRole(%q) = %v, expected %v", tt.role, result, tt.expected)
			}
		})
	}
}

func TestAuthContext_HasRole_NilContext(t *testing.T) {
	var ctx *AuthContext
	if ctx.HasRole("admin") {
		t.Error("HasRole should return false for nil context")
	}
}

func TestAuthContext_HasRole_NilRoles(t *testing.T) {
	ctx := &AuthContext{}
	if ctx.HasRole("admin") {
		t.Error("HasRole should return false for nil roles")
	}
}

func TestAuthContext_HasAnyRole(t *testing.T) {
	ctx := &AuthContext{
		Roles: []string{"editor", "viewer"},
	}

	tests := []struct {
		name     string
		roles    []string
		expected bool
	}{
		{"has one match", []string{"admin", "editor"}, true},
		{"has multiple matches", []string{"editor", "viewer"}, true},
		{"no match", []string{"admin", "manager"}, false},
		{"empty roles", []string{}, false},
		{"single match", []string{"viewer"}, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := ctx.HasAnyRole(tt.roles...)
			if result != tt.expected {
				t.Errorf("HasAnyRole(%v) = %v, expected %v", tt.roles, result, tt.expected)
			}
		})
	}
}

func TestAuthContext_HasAnyRole_NilContext(t *testing.T) {
	var ctx *AuthContext
	if ctx.HasAnyRole("admin", "editor") {
		t.Error("HasAnyRole should return false for nil context")
	}
}

func TestAuthContext_HasAllRoles(t *testing.T) {
	ctx := &AuthContext{
		Roles: []string{"admin", "editor", "viewer"},
	}

	tests := []struct {
		name     string
		roles    []string
		expected bool
	}{
		{"has all", []string{"admin", "editor"}, true},
		{"has all three", []string{"admin", "editor", "viewer"}, true},
		{"missing one", []string{"admin", "manager"}, false},
		{"empty roles", []string{}, true}, // vacuously true
		{"single match", []string{"viewer"}, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := ctx.HasAllRoles(tt.roles...)
			if result != tt.expected {
				t.Errorf("HasAllRoles(%v) = %v, expected %v", tt.roles, result, tt.expected)
			}
		})
	}
}

func TestAuthContext_HasAllRoles_NilContext(t *testing.T) {
	var ctx *AuthContext
	if ctx.HasAllRoles("admin") {
		t.Error("HasAllRoles should return false for nil context")
	}
}

func TestAuthContext_GetClaim(t *testing.T) {
	ctx := &AuthContext{
		Claims: map[string]interface{}{
			"department": "engineering",
			"level":      3,
			"active":     true,
		},
	}

	tests := []struct {
		key      string
		expected interface{}
		found    bool
	}{
		{"department", "engineering", true},
		{"level", 3, true},
		{"active", true, true},
		{"nonexistent", nil, false},
	}

	for _, tt := range tests {
		t.Run(tt.key, func(t *testing.T) {
			value, found := ctx.GetClaim(tt.key)
			if found != tt.found {
				t.Errorf("GetClaim(%q) found = %v, expected %v", tt.key, found, tt.found)
			}
			if found && value != tt.expected {
				t.Errorf("GetClaim(%q) = %v, expected %v", tt.key, value, tt.expected)
			}
		})
	}
}

func TestAuthContext_GetClaim_NilContext(t *testing.T) {
	var ctx *AuthContext
	_, found := ctx.GetClaim("key")
	if found {
		t.Error("GetClaim should return false for nil context")
	}
}

func TestAuthContext_GetClaim_NilClaims(t *testing.T) {
	ctx := &AuthContext{}
	_, found := ctx.GetClaim("key")
	if found {
		t.Error("GetClaim should return false for nil claims")
	}
}

func TestAuthContext_GetClaimString(t *testing.T) {
	ctx := &AuthContext{
		Claims: map[string]interface{}{
			"department": "engineering",
			"level":      3,
		},
	}

	// Test string claim
	dept, ok := ctx.GetClaimString("department")
	if !ok || dept != "engineering" {
		t.Errorf("GetClaimString(department) = %q, %v; expected 'engineering', true", dept, ok)
	}

	// Test non-string claim
	_, ok = ctx.GetClaimString("level")
	if ok {
		t.Error("GetClaimString should return false for non-string claim")
	}

	// Test nonexistent claim
	_, ok = ctx.GetClaimString("nonexistent")
	if ok {
		t.Error("GetClaimString should return false for nonexistent claim")
	}
}

func TestAuthContext_GetClaimStringSlice(t *testing.T) {
	ctx := &AuthContext{
		Claims: map[string]interface{}{
			"tags":       []string{"a", "b", "c"},
			"interfaces": []interface{}{"x", "y"},
			"number":     123,
		},
	}

	// Test []string claim
	tags, ok := ctx.GetClaimStringSlice("tags")
	if !ok || len(tags) != 3 {
		t.Errorf("GetClaimStringSlice(tags) failed, got %v, %v", tags, ok)
	}

	// Test []interface{} claim
	interfaces, ok := ctx.GetClaimStringSlice("interfaces")
	if !ok || len(interfaces) != 2 {
		t.Errorf("GetClaimStringSlice(interfaces) failed, got %v, %v", interfaces, ok)
	}

	// Test non-slice claim
	_, ok = ctx.GetClaimStringSlice("number")
	if ok {
		t.Error("GetClaimStringSlice should return false for non-slice claim")
	}
}

func TestAuthContext_IsSubordinate(t *testing.T) {
	ctx := &AuthContext{
		Subordinates: []string{"user-1", "user-2", "user-3"},
	}

	tests := []struct {
		userID   string
		expected bool
	}{
		{"user-1", true},
		{"user-2", true},
		{"user-4", false},
		{"", false},
	}

	for _, tt := range tests {
		t.Run(tt.userID, func(t *testing.T) {
			result := ctx.IsSubordinate(tt.userID)
			if result != tt.expected {
				t.Errorf("IsSubordinate(%q) = %v, expected %v", tt.userID, result, tt.expected)
			}
		})
	}
}

func TestAuthContext_IsSubordinate_NilContext(t *testing.T) {
	var ctx *AuthContext
	if ctx.IsSubordinate("user-1") {
		t.Error("IsSubordinate should return false for nil context")
	}
}

func TestAuthContext_IsDirectReport(t *testing.T) {
	ctx := &AuthContext{
		DirectReports: []string{"report-1", "report-2"},
	}

	if !ctx.IsDirectReport("report-1") {
		t.Error("Expected report-1 to be a direct report")
	}
	if ctx.IsDirectReport("report-3") {
		t.Error("Expected report-3 to not be a direct report")
	}
}

func TestAuthContext_IsDirectReport_NilContext(t *testing.T) {
	var ctx *AuthContext
	if ctx.IsDirectReport("user-1") {
		t.Error("IsDirectReport should return false for nil context")
	}
}

func TestAuthContext_IsAncestor(t *testing.T) {
	ctx := &AuthContext{
		Ancestors: []string{"ancestor-1", "ancestor-2"},
	}

	if !ctx.IsAncestor("ancestor-1") {
		t.Error("Expected ancestor-1 to be an ancestor")
	}
	if ctx.IsAncestor("ancestor-3") {
		t.Error("Expected ancestor-3 to not be an ancestor")
	}
}

func TestAuthContext_IsAncestor_NilContext(t *testing.T) {
	var ctx *AuthContext
	if ctx.IsAncestor("user-1") {
		t.Error("IsAncestor should return false for nil context")
	}
}

func TestAuthContext_SetHierarchy(t *testing.T) {
	ctx := &AuthContext{}

	subordinates := []string{"sub-1", "sub-2"}
	directReports := []string{"dr-1"}
	ancestors := []string{"anc-1", "anc-2", "anc-3"}

	ctx.SetHierarchy(subordinates, directReports, ancestors)

	if len(ctx.Subordinates) != 2 {
		t.Errorf("Expected 2 subordinates, got %d", len(ctx.Subordinates))
	}
	if len(ctx.DirectReports) != 1 {
		t.Errorf("Expected 1 direct report, got %d", len(ctx.DirectReports))
	}
	if len(ctx.Ancestors) != 3 {
		t.Errorf("Expected 3 ancestors, got %d", len(ctx.Ancestors))
	}
}

func TestAuthContext_SetHierarchy_NilContext(t *testing.T) {
	var ctx *AuthContext
	// Should not panic
	ctx.SetHierarchy([]string{"a"}, []string{"b"}, []string{"c"})
}

func TestNewContext(t *testing.T) {
	authCtx := &AuthContext{
		UserID:   "user-123",
		TenantID: "tenant-abc",
	}

	ctx := NewContext(context.Background(), authCtx)

	extracted, ok := FromContext(ctx)
	if !ok {
		t.Fatal("Expected to find AuthContext in context")
	}
	if extracted.UserID != "user-123" {
		t.Errorf("Expected UserID user-123, got %s", extracted.UserID)
	}
	if extracted.TenantID != "tenant-abc" {
		t.Errorf("Expected TenantID tenant-abc, got %s", extracted.TenantID)
	}
}

func TestFromContext_NotFound(t *testing.T) {
	ctx := context.Background()
	_, ok := FromContext(ctx)
	if ok {
		t.Error("Expected to not find AuthContext in empty context")
	}
}

func TestFromContext_WrongType(t *testing.T) {
	// Store something else with the same key
	ctx := context.WithValue(context.Background(), contextKey("auth_context"), "not an AuthContext")
	_, ok := FromContext(ctx)
	if ok {
		t.Error("Expected to not find AuthContext when wrong type stored")
	}
}

func TestMustFromContext_Success(t *testing.T) {
	authCtx := &AuthContext{
		UserID: "user-123",
	}
	ctx := NewContext(context.Background(), authCtx)

	// Should not panic
	result := MustFromContext(ctx)
	if result.UserID != "user-123" {
		t.Errorf("Expected UserID user-123, got %s", result.UserID)
	}
}

func TestMustFromContext_Panic(t *testing.T) {
	defer func() {
		if r := recover(); r == nil {
			t.Error("Expected MustFromContext to panic")
		}
	}()

	ctx := context.Background()
	MustFromContext(ctx) // Should panic
}

func TestAuthContext_FullFlow(t *testing.T) {
	// Simulate a full flow: JWT claims -> AuthContext -> context.Context

	claims := &JWTClaims{
		Subject:   "user-456",
		TenantID:  "acme-corp",
		Roles:     []string{"manager"},
		IssuedAt:  time.Now(),
		ExpiresAt: time.Now().Add(time.Hour),
		Issuer:    "https://auth.example.com",
		Audience:  []string{"permission-mongo"},
		Extra: map[string]interface{}{
			"department": "engineering",
		},
	}

	// Create AuthContext from claims
	authCtx := FromClaims(claims)
	if authCtx == nil {
		t.Fatal("Expected non-nil AuthContext")
	}

	// Populate hierarchy
	authCtx.SetHierarchy(
		[]string{"emp-001", "emp-002"}, // subordinates
		[]string{"emp-001"},            // direct reports
		[]string{"ceo-001", "vp-001"},  // ancestors
	)

	// Store in context
	ctx := NewContext(context.Background(), authCtx)

	// Extract and verify
	extracted, ok := FromContext(ctx)
	if !ok {
		t.Fatal("Expected to find AuthContext")
	}

	// Verify all fields
	if extracted.UserID != "user-456" {
		t.Errorf("UserID mismatch")
	}
	if extracted.TenantID != "acme-corp" {
		t.Errorf("TenantID mismatch")
	}
	if !extracted.HasRole("manager") {
		t.Errorf("Expected to have manager role")
	}
	if extracted.HasRole("admin") {
		t.Errorf("Should not have admin role")
	}
	if !extracted.IsSubordinate("emp-001") {
		t.Errorf("Expected emp-001 to be subordinate")
	}
	if !extracted.IsDirectReport("emp-001") {
		t.Errorf("Expected emp-001 to be direct report")
	}
	if !extracted.IsAncestor("ceo-001") {
		t.Errorf("Expected ceo-001 to be ancestor")
	}

	// Check extra claim
	dept, ok := extracted.GetClaimString("department")
	if !ok || dept != "engineering" {
		t.Errorf("Expected department engineering, got %s", dept)
	}
}
