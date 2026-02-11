package rbac

import (
	"testing"

	"go.mongodb.org/mongo-driver/bson"

	"github.com/permission-mongo/permission-mongo/pkg/auth"
	"github.com/permission-mongo/permission-mongo/pkg/config"
	"github.com/permission-mongo/permission-mongo/pkg/schema"
)

// Helper function to create a minimal policy config for testing
func createTestPolicyConfig() *config.PolicyConfig {
	return &config.PolicyConfig{
		Version: "1.0",
		Roles: map[string]*config.RoleDefinition{
			"admin": {
				Description:      "Administrator with full access",
				Inherits:         []string{},
				ResolvedInherits: []string{},
			},
			"manager": {
				Description:      "Manager with limited admin rights",
				Inherits:         []string{"user"},
				ResolvedInherits: []string{"user"},
			},
			"user": {
				Description:      "Regular user",
				Inherits:         []string{},
				ResolvedInherits: []string{},
			},
		},
		Policies: map[string]config.CollectionPolicy{
			"documents": {
				"admin": &config.RolePolicy{
					Actions: []config.Action{config.ActionCreate, config.ActionRead, config.ActionUpdate, config.ActionDelete},
				},
				"manager": &config.RolePolicy{
					Actions: []config.Action{config.ActionRead, config.ActionUpdate},
					When:    `doc.department == user.claims.department`,
				},
				"user": &config.RolePolicy{
					Actions: []config.Action{config.ActionRead},
					When:    `doc.created_by == user.id`,
				},
			},
			"profiles": {
				"admin": &config.RolePolicy{
					Actions: []config.Action{config.ActionCreate, config.ActionRead, config.ActionUpdate, config.ActionDelete},
				},
				"user": &config.RolePolicy{
					Actions: []config.Action{config.ActionRead, config.ActionUpdate},
					When:    `doc.user_id == user.id`,
					Fields: &config.FieldPolicy{
						Deny: []string{"internal_notes"},
						Mask: map[string]config.MaskType{
							"email": config.MaskEmail,
							"phone": config.MaskPhone,
						},
					},
				},
			},
		},
		Defaults: config.DefaultsConfig{
			DenyAll:  true,
			AuditLog: true,
		},
	}
}

func TestNewEngine(t *testing.T) {
	policy := createTestPolicyConfig()
	engine := NewEngine(policy)

	if engine == nil {
		t.Fatal("NewEngine returned nil")
	}
	if engine.policy != policy {
		t.Error("Engine policy not set correctly")
	}
	if engine.compiler == nil {
		t.Error("Engine compiler not initialized")
	}
}

func TestCheckAccess_AdminHasFullAccess(t *testing.T) {
	policy := createTestPolicyConfig()
	engine := NewEngine(policy)

	authCtx := &auth.AuthContext{
		UserID:   "admin-user-1",
		TenantID: "tenant-1",
		Roles:    []string{"admin"},
	}

	// Admin should have access to all actions on documents
	actions := []schema.Action{
		schema.ActionCreate,
		schema.ActionRead,
		schema.ActionUpdate,
		schema.ActionDelete,
	}

	for _, action := range actions {
		result, err := engine.CheckAccess(authCtx, "documents", action)
		if err != nil {
			t.Errorf("CheckAccess error for action %s: %v", action, err)
			continue
		}
		if !result.Allowed {
			t.Errorf("Admin should have %s access on documents, got denied: %s", action, result.Reason)
		}
	}
}

func TestCheckAccess_UserHasLimitedAccess(t *testing.T) {
	policy := createTestPolicyConfig()
	engine := NewEngine(policy)

	authCtx := &auth.AuthContext{
		UserID:   "user-123",
		TenantID: "tenant-1",
		Roles:    []string{"user"},
	}

	// User should have read access
	result, err := engine.CheckAccess(authCtx, "documents", schema.ActionRead)
	if err != nil {
		t.Fatalf("CheckAccess error: %v", err)
	}
	if !result.Allowed {
		t.Errorf("User should have read access on documents: %s", result.Reason)
	}

	// User should not have create access
	result, err = engine.CheckAccess(authCtx, "documents", schema.ActionCreate)
	if err != nil {
		t.Fatalf("CheckAccess error: %v", err)
	}
	if result.Allowed {
		t.Error("User should not have create access on documents")
	}
}

func TestCheckAccess_NoAuthContext(t *testing.T) {
	policy := createTestPolicyConfig()
	engine := NewEngine(policy)

	result, err := engine.CheckAccess(nil, "documents", schema.ActionRead)
	if err != nil {
		t.Fatalf("CheckAccess error: %v", err)
	}
	if result.Allowed {
		t.Error("Access should be denied when no auth context is provided")
	}
	if result.Reason != "no authentication context provided" {
		t.Errorf("Unexpected reason: %s", result.Reason)
	}
}

func TestCheckAccess_NoPolicy(t *testing.T) {
	engine := NewEngine(nil)

	authCtx := &auth.AuthContext{
		UserID:   "user-123",
		TenantID: "tenant-1",
		Roles:    []string{"user"},
	}

	result, err := engine.CheckAccess(authCtx, "documents", schema.ActionRead)
	if err != nil {
		t.Fatalf("CheckAccess error: %v", err)
	}
	if result.Allowed {
		t.Error("Access should be denied when no policy is configured")
	}
}

func TestCheckAccess_InheritedRoles(t *testing.T) {
	policy := createTestPolicyConfig()
	engine := NewEngine(policy)

	// Manager inherits from user, so should have user's read access
	authCtx := &auth.AuthContext{
		UserID:   "manager-123",
		TenantID: "tenant-1",
		Roles:    []string{"manager"},
		Claims: map[string]interface{}{
			"department": "engineering",
		},
	}

	// Manager should have read access (inherited from user role via user policy or own policy)
	result, err := engine.CheckAccess(authCtx, "documents", schema.ActionRead)
	if err != nil {
		t.Fatalf("CheckAccess error: %v", err)
	}
	if !result.Allowed {
		t.Errorf("Manager should have read access: %s", result.Reason)
	}
}

func TestCheckAccess_QueryFilter(t *testing.T) {
	policy := createTestPolicyConfig()
	engine := NewEngine(policy)

	authCtx := &auth.AuthContext{
		UserID:   "user-123",
		TenantID: "tenant-1",
		Roles:    []string{"user"},
	}

	result, err := engine.CheckAccess(authCtx, "documents", schema.ActionRead)
	if err != nil {
		t.Fatalf("CheckAccess error: %v", err)
	}
	if !result.Allowed {
		t.Fatal("Access should be allowed")
	}

	// The policy has a when clause, so there should be a query filter
	if result.QueryFilter == nil {
		t.Error("Expected query filter to be set for policy with 'when' clause")
	}

	// Check that the filter contains the expected condition
	expected := bson.M{"created_by": "user-123"}
	if result.QueryFilter["created_by"] != expected["created_by"] {
		t.Errorf("Unexpected query filter: %v", result.QueryFilter)
	}
}

func TestCheckDocumentAccess_Allowed(t *testing.T) {
	policy := createTestPolicyConfig()
	engine := NewEngine(policy)

	authCtx := &auth.AuthContext{
		UserID:   "user-123",
		TenantID: "tenant-1",
		Roles:    []string{"user"},
	}

	// Document created by the user
	doc := map[string]interface{}{
		"_id":        "doc-1",
		"title":      "Test Document",
		"created_by": "user-123",
	}

	result, err := engine.CheckDocumentAccess(authCtx, "documents", schema.ActionRead, doc)
	if err != nil {
		t.Fatalf("CheckDocumentAccess error: %v", err)
	}
	if !result.Allowed {
		t.Errorf("User should have access to their own document: %s", result.Reason)
	}
}

func TestCheckDocumentAccess_Denied(t *testing.T) {
	policy := createTestPolicyConfig()
	engine := NewEngine(policy)

	authCtx := &auth.AuthContext{
		UserID:   "user-123",
		TenantID: "tenant-1",
		Roles:    []string{"user"},
	}

	// Document created by someone else
	doc := map[string]interface{}{
		"_id":        "doc-2",
		"title":      "Other Document",
		"created_by": "user-456",
	}

	result, err := engine.CheckDocumentAccess(authCtx, "documents", schema.ActionRead, doc)
	if err != nil {
		t.Fatalf("CheckDocumentAccess error: %v", err)
	}
	if result.Allowed {
		t.Error("User should not have access to another user's document")
	}
}

func TestCheckDocumentAccess_AdminNoConditions(t *testing.T) {
	policy := createTestPolicyConfig()
	engine := NewEngine(policy)

	authCtx := &auth.AuthContext{
		UserID:   "admin-1",
		TenantID: "tenant-1",
		Roles:    []string{"admin"},
	}

	// Admin should have access regardless of document ownership
	doc := map[string]interface{}{
		"_id":        "doc-1",
		"title":      "Test Document",
		"created_by": "user-456",
	}

	result, err := engine.CheckDocumentAccess(authCtx, "documents", schema.ActionRead, doc)
	if err != nil {
		t.Fatalf("CheckDocumentAccess error: %v", err)
	}
	if !result.Allowed {
		t.Errorf("Admin should have unconditional access: %s", result.Reason)
	}
}

func TestGetQueryFilter_NoRestrictions(t *testing.T) {
	policy := createTestPolicyConfig()
	engine := NewEngine(policy)

	authCtx := &auth.AuthContext{
		UserID:   "admin-1",
		TenantID: "tenant-1",
		Roles:    []string{"admin"},
	}

	filter, err := engine.GetQueryFilter(authCtx, "documents", schema.ActionRead)
	if err != nil {
		t.Fatalf("GetQueryFilter error: %v", err)
	}

	// Admin has no when clause, so filter should be empty (no restrictions)
	if len(filter) != 0 {
		t.Errorf("Expected empty filter for admin, got: %v", filter)
	}
}

func TestGetQueryFilter_WithRestrictions(t *testing.T) {
	policy := createTestPolicyConfig()
	engine := NewEngine(policy)

	authCtx := &auth.AuthContext{
		UserID:   "user-123",
		TenantID: "tenant-1",
		Roles:    []string{"user"},
	}

	filter, err := engine.GetQueryFilter(authCtx, "documents", schema.ActionRead)
	if err != nil {
		t.Fatalf("GetQueryFilter error: %v", err)
	}

	// User has a when clause, so filter should be set
	if len(filter) == 0 {
		t.Error("Expected filter for user with when clause")
	}

	// Filter should restrict to documents created by the user
	if filter["created_by"] != "user-123" {
		t.Errorf("Unexpected filter: %v", filter)
	}
}

func TestGetQueryFilter_NoAccess(t *testing.T) {
	policy := createTestPolicyConfig()
	engine := NewEngine(policy)

	authCtx := &auth.AuthContext{
		UserID:   "user-123",
		TenantID: "tenant-1",
		Roles:    []string{"guest"}, // Role not in policy
	}

	filter, err := engine.GetQueryFilter(authCtx, "documents", schema.ActionRead)
	if err != nil {
		t.Fatalf("GetQueryFilter error: %v", err)
	}

	// No access should return a filter that matches nothing
	if filter["_id"] == nil {
		t.Error("Expected impossible filter for no access")
	}
}

func TestGetFieldPolicy(t *testing.T) {
	policy := createTestPolicyConfig()
	engine := NewEngine(policy)

	authCtx := &auth.AuthContext{
		UserID:   "user-123",
		TenantID: "tenant-1",
		Roles:    []string{"user"},
	}

	fieldPolicy, err := engine.GetFieldPolicy(authCtx, "profiles", schema.ActionRead)
	if err != nil {
		t.Fatalf("GetFieldPolicy error: %v", err)
	}

	// Check denied fields
	if len(fieldPolicy.Deny) == 0 {
		t.Error("Expected denied fields to be set")
	}

	// Check masks
	if len(fieldPolicy.Masks) == 0 {
		t.Error("Expected masks to be set")
	}

	if fieldPolicy.Masks["email"] != "email" {
		t.Errorf("Expected email mask, got: %s", fieldPolicy.Masks["email"])
	}
	if fieldPolicy.Masks["phone"] != "phone" {
		t.Errorf("Expected phone mask, got: %s", fieldPolicy.Masks["phone"])
	}
}

func TestApplyFieldPolicy(t *testing.T) {
	engine := NewEngine(nil)

	doc := map[string]interface{}{
		"_id":            "doc-1",
		"name":           "John Doe",
		"email":          "john@example.com",
		"internal_notes": "Secret stuff",
		"status":         "active",
	}

	policy := &FieldPolicy{
		Deny: []string{"internal_notes"},
	}

	result := engine.ApplyFieldPolicy(doc, policy)

	// internal_notes should be removed
	if _, exists := result["internal_notes"]; exists {
		t.Error("internal_notes should be removed")
	}

	// Other fields should be preserved
	if result["name"] != "John Doe" {
		t.Error("name should be preserved")
	}
	if result["email"] != "john@example.com" {
		t.Error("email should be preserved")
	}
}

func TestApplyFieldPolicy_Whitelist(t *testing.T) {
	engine := NewEngine(nil)

	doc := map[string]interface{}{
		"_id":            "doc-1",
		"name":           "John Doe",
		"email":          "john@example.com",
		"internal_notes": "Secret stuff",
		"status":         "active",
	}

	policy := &FieldPolicy{
		Allow: []string{"name", "status"},
	}

	result := engine.ApplyFieldPolicy(doc, policy)

	// Only allowed fields should be present (plus _id)
	if _, exists := result["name"]; !exists {
		t.Error("name should be present")
	}
	if _, exists := result["status"]; !exists {
		t.Error("status should be present")
	}
	if _, exists := result["_id"]; !exists {
		t.Error("_id should always be present")
	}
	if _, exists := result["email"]; exists {
		t.Error("email should be removed (not in whitelist)")
	}
	if _, exists := result["internal_notes"]; exists {
		t.Error("internal_notes should be removed (not in whitelist)")
	}
}

func TestApplyFieldMasking(t *testing.T) {
	engine := NewEngine(nil)

	doc := map[string]interface{}{
		"_id":    "doc-1",
		"name":   "John Doe",
		"email":  "john@example.com",
		"phone":  "+1-555-123-4567",
		"ssn":    "123456789",
		"status": "active",
	}

	policy := &FieldPolicy{
		Masks: map[string]string{
			"email": "email",
			"phone": "phone",
			"ssn":   "partial",
		},
	}

	result := engine.ApplyFieldMasking(doc, policy)

	// Email should be masked
	if result["email"] != "j***@example.com" {
		t.Errorf("Email not masked correctly: %s", result["email"])
	}

	// Phone should be masked (middle digits hidden)
	maskedPhone, _ := result["phone"].(string)
	if maskedPhone == "+1-555-123-4567" {
		t.Error("Phone should be masked")
	}

	// SSN should be partially masked
	maskedSSN, _ := result["ssn"].(string)
	if maskedSSN == "123456789" {
		t.Error("SSN should be masked")
	}

	// Unmasked fields should remain unchanged
	if result["name"] != "John Doe" {
		t.Error("name should not be changed")
	}
}

func TestMaskEmail(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{"john@example.com", "j***@example.com"},
		{"jane.doe@company.org", "j***@company.org"},
		{"a@b.com", "a***@b.com"},
		{"test", "test"}, // No @ sign
	}

	for _, tt := range tests {
		result := maskEmail(tt.input)
		if result != tt.expected {
			t.Errorf("maskEmail(%q) = %q, want %q", tt.input, result, tt.expected)
		}
	}
}

func TestMaskPhone(t *testing.T) {
	tests := []struct {
		input string
	}{
		{"+1-555-123-4567"},
		{"555-123-4567"},
		{"5551234567"},
	}

	for _, tt := range tests {
		result := maskPhone(tt.input)
		// Last 4 digits should be visible
		if result == tt.input {
			// Only fail if the number is long enough to mask
			if len(tt.input) > 4 {
				t.Errorf("maskPhone(%q) should mask some digits, got %q", tt.input, result)
			}
		}
		// Check that it ends with visible digits
		if len(result) >= 4 && result != tt.input {
			t.Logf("maskPhone(%q) = %q", tt.input, result)
		}
	}
}

func TestMaskPartial(t *testing.T) {
	tests := []struct {
		input    string
		contains string
	}{
		{"1234567890", "1234"}, // Should start with first 4
		{"abcdefghij", "abcd"}, // Should start with first 4
	}

	for _, tt := range tests {
		result := maskPartial(tt.input)
		if len(tt.input) > 8 {
			// For long strings, first 4 should be preserved
			if result[:4] != tt.input[:4] {
				t.Errorf("maskPartial(%q) should preserve first 4 chars, got %q", tt.input, result)
			}
			// Last 4 should be preserved
			if result[len(result)-4:] != tt.input[len(tt.input)-4:] {
				t.Errorf("maskPartial(%q) should preserve last 4 chars, got %q", tt.input, result)
			}
			// Middle should have asterisks
			if result[4:len(result)-4] != "****"[:(len(tt.input)-8)] {
				t.Logf("maskPartial(%q) = %q (middle masked)", tt.input, result)
			}
		}
	}
}

func TestEvaluateWhenClause_Equality(t *testing.T) {
	policy := createTestPolicyConfig()
	engine := NewEngine(policy)

	authCtx := &auth.AuthContext{
		UserID:   "user-123",
		TenantID: "tenant-1",
		Roles:    []string{"user"},
	}

	// Test equality match
	doc := map[string]interface{}{
		"created_by": "user-123",
	}
	result, err := engine.evaluateWhenClause(authCtx, `doc.created_by == user.id`, doc)
	if err != nil {
		t.Fatalf("evaluateWhenClause error: %v", err)
	}
	if !result {
		t.Error("Expected equality to match")
	}

	// Test equality mismatch
	doc2 := map[string]interface{}{
		"created_by": "user-456",
	}
	result, err = engine.evaluateWhenClause(authCtx, `doc.created_by == user.id`, doc2)
	if err != nil {
		t.Fatalf("evaluateWhenClause error: %v", err)
	}
	if result {
		t.Error("Expected equality to not match")
	}
}

func TestEvaluateWhenClause_AndOr(t *testing.T) {
	policy := createTestPolicyConfig()
	engine := NewEngine(policy)

	authCtx := &auth.AuthContext{
		UserID:   "user-123",
		TenantID: "tenant-1",
		Roles:    []string{"user"},
		Claims: map[string]interface{}{
			"department": "engineering",
		},
	}

	// Test AND - both conditions true
	doc := map[string]interface{}{
		"created_by": "user-123",
		"department": "engineering",
	}
	result, err := engine.evaluateWhenClause(authCtx, `doc.created_by == user.id && doc.department == user.claims.department`, doc)
	if err != nil {
		t.Fatalf("evaluateWhenClause error: %v", err)
	}
	if !result {
		t.Error("Expected AND with both true to be true")
	}

	// Test AND - one condition false
	doc2 := map[string]interface{}{
		"created_by": "user-456",
		"department": "engineering",
	}
	result, err = engine.evaluateWhenClause(authCtx, `doc.created_by == user.id && doc.department == user.claims.department`, doc2)
	if err != nil {
		t.Fatalf("evaluateWhenClause error: %v", err)
	}
	if result {
		t.Error("Expected AND with one false to be false")
	}

	// Test OR - one condition true
	result, err = engine.evaluateWhenClause(authCtx, `doc.created_by == user.id || doc.department == user.claims.department`, doc2)
	if err != nil {
		t.Fatalf("evaluateWhenClause error: %v", err)
	}
	if !result {
		t.Error("Expected OR with one true to be true")
	}
}

func TestEvaluateWhenClause_In(t *testing.T) {
	policy := createTestPolicyConfig()
	engine := NewEngine(policy)

	authCtx := &auth.AuthContext{
		UserID:       "user-123",
		TenantID:     "tenant-1",
		Roles:        []string{"user"},
		Subordinates: []string{"user-456", "user-789"},
	}

	// Test user.id in doc.team_members
	doc := map[string]interface{}{
		"team_members": []interface{}{"user-123", "user-456"},
	}
	result, err := engine.evaluateWhenClause(authCtx, `user.id in doc.team_members`, doc)
	if err != nil {
		t.Fatalf("evaluateWhenClause error: %v", err)
	}
	if !result {
		t.Error("Expected user.id to be in team_members")
	}

	// Test doc.owner_id in user.$subordinates
	doc2 := map[string]interface{}{
		"owner_id": "user-456",
	}
	result, err = engine.evaluateWhenClause(authCtx, `doc.owner_id in user.$subordinates`, doc2)
	if err != nil {
		t.Fatalf("evaluateWhenClause error: %v", err)
	}
	if !result {
		t.Error("Expected owner_id to be in subordinates")
	}

	// Test not in
	doc3 := map[string]interface{}{
		"owner_id": "user-999",
	}
	result, err = engine.evaluateWhenClause(authCtx, `doc.owner_id not in user.$subordinates`, doc3)
	if err != nil {
		t.Fatalf("evaluateWhenClause error: %v", err)
	}
	if !result {
		t.Error("Expected owner_id to not be in subordinates")
	}
}

func TestEvaluateWhenClause_Negation(t *testing.T) {
	policy := createTestPolicyConfig()
	engine := NewEngine(policy)

	authCtx := &auth.AuthContext{
		UserID:   "user-123",
		TenantID: "tenant-1",
		Roles:    []string{"user"},
	}

	doc := map[string]interface{}{
		"is_public": false,
	}

	// Test negation of comparison
	result, err := engine.evaluateWhenClause(authCtx, `!(doc.is_public == true)`, doc)
	if err != nil {
		t.Fatalf("evaluateWhenClause error: %v", err)
	}
	if !result {
		t.Error("Expected negation to be true when is_public is false")
	}
}

func TestGetAllRolesToCheck(t *testing.T) {
	policy := createTestPolicyConfig()
	engine := NewEngine(policy)

	// Manager inherits from user
	roles := engine.getAllRolesToCheck([]string{"manager"})

	if len(roles) != 2 {
		t.Errorf("Expected 2 roles (manager + user), got %d: %v", len(roles), roles)
	}

	hasManager := false
	hasUser := false
	for _, r := range roles {
		if r == "manager" {
			hasManager = true
		}
		if r == "user" {
			hasUser = true
		}
	}

	if !hasManager {
		t.Error("Expected manager role in list")
	}
	if !hasUser {
		t.Error("Expected inherited user role in list")
	}
}

func TestCompareValues(t *testing.T) {
	tests := []struct {
		left     interface{}
		right    interface{}
		op       TokenType
		expected bool
	}{
		{"hello", "hello", EQ, true},
		{"hello", "world", EQ, false},
		{"hello", "world", NEQ, true},
		{10.0, 10.0, EQ, true},
		{10.0, 5.0, GT, true},
		{10.0, 15.0, LT, true},
		{10.0, 10.0, GTE, true},
		{10.0, 10.0, LTE, true},
		{nil, nil, EQ, true},
		{nil, "hello", EQ, false},
		{true, true, EQ, true},
		{true, false, NEQ, true},
	}

	for _, tt := range tests {
		result, err := compareValues(tt.left, tt.right, tt.op)
		if err != nil {
			t.Errorf("compareValues(%v, %v, %v) error: %v", tt.left, tt.right, tt.op, err)
			continue
		}
		if result != tt.expected {
			t.Errorf("compareValues(%v, %v, %v) = %v, want %v", tt.left, tt.right, tt.op, result, tt.expected)
		}
	}
}

func TestIsValueInArray(t *testing.T) {
	tests := []struct {
		val      interface{}
		arr      interface{}
		expected bool
	}{
		{"a", []interface{}{"a", "b", "c"}, true},
		{"d", []interface{}{"a", "b", "c"}, false},
		{"a", []string{"a", "b", "c"}, true},
		{"d", []string{"a", "b", "c"}, false},
		{1.0, []interface{}{1.0, 2.0, 3.0}, true},
		{"a", nil, false},
	}

	for _, tt := range tests {
		result := isValueInArray(tt.val, tt.arr)
		if result != tt.expected {
			t.Errorf("isValueInArray(%v, %v) = %v, want %v", tt.val, tt.arr, result, tt.expected)
		}
	}
}

func TestGetNestedValue(t *testing.T) {
	doc := map[string]interface{}{
		"level1": map[string]interface{}{
			"level2": map[string]interface{}{
				"value": "deep",
			},
		},
		"simple": "top",
	}

	tests := []struct {
		path     []string
		expected interface{}
	}{
		{[]string{"simple"}, "top"},
		{[]string{"level1", "level2", "value"}, "deep"},
		{[]string{"nonexistent"}, nil},
		{[]string{"level1", "nonexistent"}, nil},
	}

	for _, tt := range tests {
		result := getNestedValue(doc, tt.path)
		if result != tt.expected {
			t.Errorf("getNestedValue(doc, %v) = %v, want %v", tt.path, result, tt.expected)
		}
	}
}

func TestMergeStringSlices(t *testing.T) {
	a := []string{"a", "b", "c"}
	b := []string{"b", "c", "d"}

	result := mergeStringSlices(a, b)

	if len(result) != 4 {
		t.Errorf("Expected 4 unique elements, got %d: %v", len(result), result)
	}

	expected := map[string]bool{"a": true, "b": true, "c": true, "d": true}
	for _, s := range result {
		if !expected[s] {
			t.Errorf("Unexpected element: %s", s)
		}
	}
}

func TestIntersectStringSlices(t *testing.T) {
	a := []string{"a", "b", "c"}
	b := []string{"b", "c", "d"}

	result := intersectStringSlices(a, b)

	if len(result) != 2 {
		t.Errorf("Expected 2 common elements, got %d: %v", len(result), result)
	}

	expected := map[string]bool{"b": true, "c": true}
	for _, s := range result {
		if !expected[s] {
			t.Errorf("Unexpected element: %s", s)
		}
	}
}

func TestCheckAccess_UnknownCollection(t *testing.T) {
	policy := createTestPolicyConfig()
	engine := NewEngine(policy)

	authCtx := &auth.AuthContext{
		UserID:   "user-123",
		TenantID: "tenant-1",
		Roles:    []string{"user"},
	}

	result, err := engine.CheckAccess(authCtx, "unknown_collection", schema.ActionRead)
	if err != nil {
		t.Fatalf("CheckAccess error: %v", err)
	}
	if result.Allowed {
		t.Error("Access should be denied for unknown collection")
	}
}

func TestApplyFieldPolicy_NilInputs(t *testing.T) {
	engine := NewEngine(nil)

	// Test nil doc
	result := engine.ApplyFieldPolicy(nil, &FieldPolicy{Deny: []string{"field"}})
	if result != nil {
		t.Error("Expected nil for nil doc input")
	}

	// Test nil policy
	doc := map[string]interface{}{"field": "value"}
	result = engine.ApplyFieldPolicy(doc, nil)
	if result["field"] != "value" {
		t.Error("Expected unchanged doc for nil policy")
	}
}

func TestApplyFieldMasking_NilInputs(t *testing.T) {
	engine := NewEngine(nil)

	// Test nil doc
	result := engine.ApplyFieldMasking(nil, &FieldPolicy{Masks: map[string]string{"field": "email"}})
	if result != nil {
		t.Error("Expected nil for nil doc input")
	}

	// Test nil policy
	doc := map[string]interface{}{"email": "test@example.com"}
	result = engine.ApplyFieldMasking(doc, nil)
	if result["email"] != "test@example.com" {
		t.Error("Expected unchanged doc for nil policy")
	}

	// Test empty masks
	result = engine.ApplyFieldMasking(doc, &FieldPolicy{Masks: map[string]string{}})
	if result["email"] != "test@example.com" {
		t.Error("Expected unchanged doc for empty masks")
	}
}

func TestToBool(t *testing.T) {
	tests := []struct {
		input    interface{}
		expected bool
	}{
		{nil, false},
		{true, true},
		{false, false},
		{"hello", true},
		{"", false},
		{0, false},
		{1, true},
		{0.0, false},
		{1.5, true},
	}

	for _, tt := range tests {
		result := toBool(tt.input)
		if result != tt.expected {
			t.Errorf("toBool(%v) = %v, want %v", tt.input, result, tt.expected)
		}
	}
}

func TestCheckDocumentAccess_ManagerDepartmentMatch(t *testing.T) {
	policy := createTestPolicyConfig()
	engine := NewEngine(policy)

	authCtx := &auth.AuthContext{
		UserID:   "manager-123",
		TenantID: "tenant-1",
		Roles:    []string{"manager"},
		Claims: map[string]interface{}{
			"department": "engineering",
		},
	}

	// Document in same department
	doc := map[string]interface{}{
		"_id":        "doc-1",
		"title":      "Engineering Doc",
		"department": "engineering",
	}

	result, err := engine.CheckDocumentAccess(authCtx, "documents", schema.ActionUpdate, doc)
	if err != nil {
		t.Fatalf("CheckDocumentAccess error: %v", err)
	}
	if !result.Allowed {
		t.Errorf("Manager should have access to documents in their department: %s", result.Reason)
	}

	// Document in different department
	doc2 := map[string]interface{}{
		"_id":        "doc-2",
		"title":      "Sales Doc",
		"department": "sales",
	}

	result, err = engine.CheckDocumentAccess(authCtx, "documents", schema.ActionUpdate, doc2)
	if err != nil {
		t.Fatalf("CheckDocumentAccess error: %v", err)
	}
	if result.Allowed {
		t.Error("Manager should not have access to documents in other departments")
	}
}
