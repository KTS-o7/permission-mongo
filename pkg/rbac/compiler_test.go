package rbac

import (
	"encoding/json"
	"reflect"
	"testing"

	"go.mongodb.org/mongo-driver/bson"
)

// Helper to compare bson.M by converting to JSON for easier debugging.
func bsonEqual(t *testing.T, expected, actual bson.M) bool {
	t.Helper()

	expectedJSON, _ := json.Marshal(expected)
	actualJSON, _ := json.Marshal(actual)

	if !reflect.DeepEqual(expected, actual) {
		t.Errorf("bson mismatch:\nexpected: %s\nactual:   %s", expectedJSON, actualJSON)
		return false
	}
	return true
}

func TestCompiler_SimpleEquality(t *testing.T) {
	tests := []struct {
		name     string
		expr     string
		ctx      *CompileContext
		expected bson.M
	}{
		{
			name: "doc field equals user id",
			expr: "doc.created_by == user.id",
			ctx: &CompileContext{
				UserID: "user-123",
			},
			expected: bson.M{"created_by": "user-123"},
		},
		{
			name:     "doc field equals string literal",
			expr:     `doc.status == "active"`,
			ctx:      &CompileContext{},
			expected: bson.M{"status": "active"},
		},
		{
			name:     "doc field equals number",
			expr:     "doc.priority == 5",
			ctx:      &CompileContext{},
			expected: bson.M{"priority": 5.0},
		},
		{
			name:     "doc field equals boolean true",
			expr:     "doc.is_public == true",
			ctx:      &CompileContext{},
			expected: bson.M{"is_public": true},
		},
		{
			name:     "doc field equals boolean false",
			expr:     "doc.is_deleted == false",
			ctx:      &CompileContext{},
			expected: bson.M{"is_deleted": false},
		},
		{
			name:     "doc field equals null",
			expr:     "doc.deleted_at == null",
			ctx:      &CompileContext{},
			expected: bson.M{"deleted_at": nil},
		},
		{
			name: "doc field equals user tenant_id",
			expr: "doc.company_id == user.tenant_id",
			ctx: &CompileContext{
				TenantID: "acme-corp",
			},
			expected: bson.M{"company_id": "acme-corp"},
		},
		{
			name:     "reversed order - literal equals doc field",
			expr:     `"active" == doc.status`,
			ctx:      &CompileContext{},
			expected: bson.M{"status": "active"},
		},
	}

	compiler := NewCompiler()

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := compiler.Compile(tt.expr, tt.ctx)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			bsonEqual(t, tt.expected, result)
		})
	}
}

func TestCompiler_Inequality(t *testing.T) {
	tests := []struct {
		name     string
		expr     string
		ctx      *CompileContext
		expected bson.M
	}{
		{
			name:     "doc field not equals string",
			expr:     `doc.status != "deleted"`,
			ctx:      &CompileContext{},
			expected: bson.M{"status": bson.M{"$ne": "deleted"}},
		},
		{
			name:     "doc field not equals number",
			expr:     "doc.version != 0",
			ctx:      &CompileContext{},
			expected: bson.M{"version": bson.M{"$ne": 0.0}},
		},
		{
			name: "doc field not equals user id",
			expr: "doc.blocked_by != user.id",
			ctx: &CompileContext{
				UserID: "user-123",
			},
			expected: bson.M{"blocked_by": bson.M{"$ne": "user-123"}},
		},
	}

	compiler := NewCompiler()

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := compiler.Compile(tt.expr, tt.ctx)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			bsonEqual(t, tt.expected, result)
		})
	}
}

func TestCompiler_ComparisonOperators(t *testing.T) {
	tests := []struct {
		name     string
		expr     string
		ctx      *CompileContext
		expected bson.M
	}{
		{
			name:     "greater than",
			expr:     "doc.amount > 100",
			ctx:      &CompileContext{},
			expected: bson.M{"amount": bson.M{"$gt": 100.0}},
		},
		{
			name:     "greater than or equal",
			expr:     "doc.amount >= 100",
			ctx:      &CompileContext{},
			expected: bson.M{"amount": bson.M{"$gte": 100.0}},
		},
		{
			name:     "less than",
			expr:     "doc.quantity < 50",
			ctx:      &CompileContext{},
			expected: bson.M{"quantity": bson.M{"$lt": 50.0}},
		},
		{
			name:     "less than or equal",
			expr:     "doc.quantity <= 50",
			ctx:      &CompileContext{},
			expected: bson.M{"quantity": bson.M{"$lte": 50.0}},
		},
		{
			name:     "negative number comparison",
			expr:     "doc.balance > -100",
			ctx:      &CompileContext{},
			expected: bson.M{"balance": bson.M{"$gt": -100.0}},
		},
		{
			name:     "decimal number comparison",
			expr:     "doc.rate >= 0.5",
			ctx:      &CompileContext{},
			expected: bson.M{"rate": bson.M{"$gte": 0.5}},
		},
	}

	compiler := NewCompiler()

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := compiler.Compile(tt.expr, tt.ctx)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			bsonEqual(t, tt.expected, result)
		})
	}
}

func TestCompiler_BinaryExpressions(t *testing.T) {
	tests := []struct {
		name     string
		expr     string
		ctx      *CompileContext
		expected bson.M
	}{
		{
			name: "AND expression",
			expr: `doc.company_id == user.tenant_id && doc.created_by == user.id`,
			ctx: &CompileContext{
				UserID:   "user-123",
				TenantID: "acme",
			},
			expected: bson.M{
				"$and": []bson.M{
					{"company_id": "acme"},
					{"created_by": "user-123"},
				},
			},
		},
		{
			name: "OR expression",
			expr: `doc.created_by == user.id || doc.is_public == true`,
			ctx: &CompileContext{
				UserID: "user-123",
			},
			expected: bson.M{
				"$or": []bson.M{
					{"created_by": "user-123"},
					{"is_public": true},
				},
			},
		},
		{
			name: "complex AND/OR",
			expr: `(doc.status == "active" && doc.company_id == user.tenant_id) || doc.is_public == true`,
			ctx: &CompileContext{
				TenantID: "acme",
			},
			expected: bson.M{
				"$or": []bson.M{
					{
						"$and": []bson.M{
							{"status": "active"},
							{"company_id": "acme"},
						},
					},
					{"is_public": true},
				},
			},
		},
	}

	compiler := NewCompiler()

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := compiler.Compile(tt.expr, tt.ctx)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			bsonEqual(t, tt.expected, result)
		})
	}
}

func TestCompiler_Negation(t *testing.T) {
	tests := []struct {
		name     string
		expr     string
		ctx      *CompileContext
		expected bson.M
	}{
		{
			name:     "negated equality becomes $ne",
			expr:     `!(doc.status == "deleted")`,
			ctx:      &CompileContext{},
			expected: bson.M{"status": bson.M{"$ne": "deleted"}},
		},
		{
			name:     "negated inequality becomes equality",
			expr:     `!(doc.status != "active")`,
			ctx:      &CompileContext{},
			expected: bson.M{"status": "active"},
		},
		{
			name:     "negated AND uses $nor",
			expr:     `!(doc.status == "active" && doc.priority > 5)`,
			ctx:      &CompileContext{},
			expected: bson.M{"$nor": []bson.M{{"$and": []bson.M{{"status": "active"}, {"priority": bson.M{"$gt": 5.0}}}}}},
		},
	}

	compiler := NewCompiler()

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := compiler.Compile(tt.expr, tt.ctx)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			bsonEqual(t, tt.expected, result)
		})
	}
}

func TestCompiler_InExpression(t *testing.T) {
	tests := []struct {
		name     string
		expr     string
		ctx      *CompileContext
		expected bson.M
	}{
		{
			name: "doc field in user subordinates",
			expr: "doc.created_by in user.$subordinates",
			ctx: &CompileContext{
				Subordinates: []string{"sub-1", "sub-2", "sub-3"},
			},
			expected: bson.M{"created_by": bson.M{"$in": []string{"sub-1", "sub-2", "sub-3"}}},
		},
		{
			name:     "doc field in literal array",
			expr:     `doc.status in ["active", "pending", "review"]`,
			ctx:      &CompileContext{},
			expected: bson.M{"status": bson.M{"$in": []interface{}{"active", "pending", "review"}}},
		},
		{
			name: "doc field not in user subordinates",
			expr: "doc.created_by not in user.$subordinates",
			ctx: &CompileContext{
				Subordinates: []string{"sub-1", "sub-2"},
			},
			expected: bson.M{"created_by": bson.M{"$nin": []string{"sub-1", "sub-2"}}},
		},
		{
			name:     "doc field not in literal array",
			expr:     `doc.status not in ["deleted", "archived"]`,
			ctx:      &CompileContext{},
			expected: bson.M{"status": bson.M{"$nin": []interface{}{"deleted", "archived"}}},
		},
		{
			name: "user id in doc team_members array",
			expr: "user.id in doc.team_members",
			ctx: &CompileContext{
				UserID: "user-123",
			},
			expected: bson.M{"team_members": "user-123"},
		},
		{
			name: "user id not in doc blocked_users array",
			expr: "user.id not in doc.blocked_users",
			ctx: &CompileContext{
				UserID: "user-123",
			},
			expected: bson.M{"blocked_users": bson.M{"$ne": "user-123"}},
		},
		{
			name: "negated in expression",
			expr: "!(doc.status in user.roles)",
			ctx: &CompileContext{
				Roles: []string{"admin", "editor"},
			},
			expected: bson.M{"status": bson.M{"$nin": []string{"admin", "editor"}}},
		},
	}

	compiler := NewCompiler()

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := compiler.Compile(tt.expr, tt.ctx)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			bsonEqual(t, tt.expected, result)
		})
	}
}

func TestCompiler_SpecialVariables(t *testing.T) {
	tests := []struct {
		name     string
		expr     string
		ctx      *CompileContext
		expected bson.M
	}{
		{
			name: "subordinates",
			expr: "doc.manager_id in user.$subordinates",
			ctx: &CompileContext{
				Subordinates: []string{"sub-1", "sub-2"},
			},
			expected: bson.M{"manager_id": bson.M{"$in": []string{"sub-1", "sub-2"}}},
		},
		{
			name: "direct reports",
			expr: "doc.owner_id in user.$directReports",
			ctx: &CompileContext{
				DirectReports: []string{"report-1", "report-2"},
			},
			expected: bson.M{"owner_id": bson.M{"$in": []string{"report-1", "report-2"}}},
		},
		{
			name: "ancestors",
			expr: "doc.department_id in user.$ancestors",
			ctx: &CompileContext{
				Ancestors: []string{"dept-1", "dept-2"},
			},
			expected: bson.M{"department_id": bson.M{"$in": []string{"dept-1", "dept-2"}}},
		},
		{
			name: "empty subordinates returns empty array",
			expr: "doc.manager_id in user.$subordinates",
			ctx: &CompileContext{
				Subordinates: nil,
			},
			expected: bson.M{"manager_id": bson.M{"$in": []string{}}},
		},
	}

	compiler := NewCompiler()

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := compiler.Compile(tt.expr, tt.ctx)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			bsonEqual(t, tt.expected, result)
		})
	}
}

func TestCompiler_NestedFields(t *testing.T) {
	tests := []struct {
		name     string
		expr     string
		ctx      *CompileContext
		expected bson.M
	}{
		{
			name:     "nested doc field",
			expr:     `doc.address.city == "New York"`,
			ctx:      &CompileContext{},
			expected: bson.M{"address.city": "New York"},
		},
		{
			name:     "deeply nested doc field",
			expr:     `doc.metadata.author.name == "John"`,
			ctx:      &CompileContext{},
			expected: bson.M{"metadata.author.name": "John"},
		},
		{
			name: "nested user claims field",
			expr: "doc.department == user.claims.department",
			ctx: &CompileContext{
				Claims: map[string]interface{}{
					"department": "engineering",
				},
			},
			expected: bson.M{"department": "engineering"},
		},
	}

	compiler := NewCompiler()

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := compiler.Compile(tt.expr, tt.ctx)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			bsonEqual(t, tt.expected, result)
		})
	}
}

func TestCompiler_UserRoles(t *testing.T) {
	tests := []struct {
		name     string
		expr     string
		ctx      *CompileContext
		expected bson.M
	}{
		{
			name: "doc role in user roles",
			expr: "doc.required_role in user.roles",
			ctx: &CompileContext{
				Roles: []string{"admin", "editor", "viewer"},
			},
			expected: bson.M{"required_role": bson.M{"$in": []string{"admin", "editor", "viewer"}}},
		},
	}

	compiler := NewCompiler()

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := compiler.Compile(tt.expr, tt.ctx)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			bsonEqual(t, tt.expected, result)
		})
	}
}

func TestCompiler_ComplexExpressions(t *testing.T) {
	tests := []struct {
		name     string
		expr     string
		ctx      *CompileContext
		expected bson.M
	}{
		{
			name: "owner or subordinate with active status",
			expr: `(doc.created_by == user.id || doc.created_by in user.$subordinates) && doc.status == "active"`,
			ctx: &CompileContext{
				UserID:       "user-123",
				Subordinates: []string{"sub-1", "sub-2"},
			},
			expected: bson.M{
				"$and": []bson.M{
					{
						"$or": []bson.M{
							{"created_by": "user-123"},
							{"created_by": bson.M{"$in": []string{"sub-1", "sub-2"}}},
						},
					},
					{"status": "active"},
				},
			},
		},
		{
			name: "multi-tenant with ownership or team membership",
			expr: `doc.tenant_id == user.tenant_id && (doc.owner_id == user.id || user.id in doc.team_members)`,
			ctx: &CompileContext{
				UserID:   "user-123",
				TenantID: "acme",
			},
			expected: bson.M{
				"$and": []bson.M{
					{"tenant_id": "acme"},
					{
						"$or": []bson.M{
							{"owner_id": "user-123"},
							{"team_members": "user-123"},
						},
					},
				},
			},
		},
	}

	compiler := NewCompiler()

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := compiler.Compile(tt.expr, tt.ctx)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			bsonEqual(t, tt.expected, result)
		})
	}
}

func TestCompiler_Errors(t *testing.T) {
	tests := []struct {
		name        string
		expr        string
		ctx         *CompileContext
		expectedErr string
	}{
		{
			name:        "invalid expression syntax",
			expr:        "doc.field ==",
			ctx:         &CompileContext{},
			expectedErr: "parse error",
		},
		{
			name:        "unknown special variable",
			expr:        "doc.field in user.$unknown",
			ctx:         &CompileContext{},
			expectedErr: "unknown special variable",
		},
		{
			name:        "standalone literal",
			expr:        `"just a string"`,
			ctx:         &CompileContext{},
			expectedErr: "standalone literal",
		},
	}

	compiler := NewCompiler()

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := compiler.Compile(tt.expr, tt.ctx)
			if err == nil {
				t.Fatalf("expected error containing %q, got nil", tt.expectedErr)
			}
			if !contains(err.Error(), tt.expectedErr) {
				t.Errorf("expected error containing %q, got %q", tt.expectedErr, err.Error())
			}
		})
	}
}

func TestCompiler_CompileAST(t *testing.T) {
	compiler := NewCompiler()
	ctx := &CompileContext{
		UserID:   "user-123",
		TenantID: "acme",
	}

	// Test with nil node
	_, err := compiler.CompileAST(nil, ctx)
	if err == nil {
		t.Error("expected error for nil node")
	}

	// Test with manually constructed AST
	ast := &ComparisonExpr{
		Left: &Reference{
			Root: "doc",
			Path: []string{"status"},
		},
		Operator: EQ,
		Right: &Literal{
			Value: "active",
		},
	}

	result, err := compiler.CompileAST(ast, ctx)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	expected := bson.M{"status": "active"}
	bsonEqual(t, expected, result)
}

func TestCompiler_StandaloneDocReference(t *testing.T) {
	compiler := NewCompiler()
	ctx := &CompileContext{}

	// A standalone doc reference should be treated as a boolean true check
	ast := &Reference{
		Root: "doc",
		Path: []string{"is_active"},
	}

	result, err := compiler.CompileAST(ast, ctx)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	expected := bson.M{"is_active": true}
	bsonEqual(t, expected, result)
}

func TestCompiler_UserClaims(t *testing.T) {
	tests := []struct {
		name     string
		expr     string
		ctx      *CompileContext
		expected bson.M
	}{
		{
			name: "simple claims field",
			expr: "doc.region == user.claims.region",
			ctx: &CompileContext{
				Claims: map[string]interface{}{
					"region": "us-west",
				},
			},
			expected: bson.M{"region": "us-west"},
		},
		{
			name: "nested claims field",
			expr: "doc.org_id == user.claims.organization.id",
			ctx: &CompileContext{
				Claims: map[string]interface{}{
					"organization": map[string]interface{}{
						"id": "org-123",
					},
				},
			},
			expected: bson.M{"org_id": "org-123"},
		},
	}

	compiler := NewCompiler()

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := compiler.Compile(tt.expr, tt.ctx)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			bsonEqual(t, tt.expected, result)
		})
	}
}

func TestCompiler_ArrayLiterals(t *testing.T) {
	tests := []struct {
		name     string
		expr     string
		ctx      *CompileContext
		expected bson.M
	}{
		{
			name:     "string array",
			expr:     `doc.status in ["active", "pending"]`,
			ctx:      &CompileContext{},
			expected: bson.M{"status": bson.M{"$in": []interface{}{"active", "pending"}}},
		},
		{
			name:     "number array",
			expr:     "doc.priority in [1, 2, 3]",
			ctx:      &CompileContext{},
			expected: bson.M{"priority": bson.M{"$in": []interface{}{1.0, 2.0, 3.0}}},
		},
		{
			name:     "mixed array",
			expr:     `doc.value in [1, "two", true]`,
			ctx:      &CompileContext{},
			expected: bson.M{"value": bson.M{"$in": []interface{}{1.0, "two", true}}},
		},
		{
			name:     "empty array",
			expr:     "doc.status in []",
			ctx:      &CompileContext{},
			expected: bson.M{"status": bson.M{"$in": []interface{}{}}},
		},
	}

	compiler := NewCompiler()

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := compiler.Compile(tt.expr, tt.ctx)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			bsonEqual(t, tt.expected, result)
		})
	}
}

func TestCompiler_ASTCaching(t *testing.T) {
	compiler := NewCompiler()
	ctx := &CompileContext{
		UserID:   "user-123",
		TenantID: "acme",
	}

	expr := "doc.created_by == user.id"

	// Cache should be empty initially
	if size := compiler.CacheSize(); size != 0 {
		t.Errorf("expected cache size 0, got %d", size)
	}

	// First call should parse and cache
	result1, err := compiler.Compile(expr, ctx)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Cache should now have 1 entry
	if size := compiler.CacheSize(); size != 1 {
		t.Errorf("expected cache size 1, got %d", size)
	}

	// Second call should use cached AST
	result2, err := compiler.Compile(expr, ctx)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Cache size should still be 1 (no new entry)
	if size := compiler.CacheSize(); size != 1 {
		t.Errorf("expected cache size 1, got %d", size)
	}

	// Results should be equal
	bsonEqual(t, result1, result2)

	// Compile a different expression
	expr2 := `doc.status == "active"`
	_, err = compiler.Compile(expr2, ctx)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Cache should now have 2 entries
	if size := compiler.CacheSize(); size != 2 {
		t.Errorf("expected cache size 2, got %d", size)
	}
}

func TestCompiler_ClearCache(t *testing.T) {
	compiler := NewCompiler()
	ctx := &CompileContext{
		UserID: "user-123",
	}

	// Populate cache with some expressions
	expressions := []string{
		"doc.created_by == user.id",
		`doc.status == "active"`,
		"doc.priority > 5",
	}

	for _, expr := range expressions {
		_, err := compiler.Compile(expr, ctx)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	}

	// Cache should have 3 entries
	if size := compiler.CacheSize(); size != 3 {
		t.Errorf("expected cache size 3, got %d", size)
	}

	// Clear the cache
	compiler.ClearCache()

	// Cache should be empty
	if size := compiler.CacheSize(); size != 0 {
		t.Errorf("expected cache size 0 after clear, got %d", size)
	}

	// Compile should still work after clearing cache
	result, err := compiler.Compile(expressions[0], ctx)
	if err != nil {
		t.Fatalf("unexpected error after cache clear: %v", err)
	}

	expected := bson.M{"created_by": "user-123"}
	bsonEqual(t, expected, result)

	// Cache should have 1 entry again
	if size := compiler.CacheSize(); size != 1 {
		t.Errorf("expected cache size 1 after re-compile, got %d", size)
	}
}

func TestCompiler_CacheWithDifferentContexts(t *testing.T) {
	compiler := NewCompiler()
	expr := "doc.created_by == user.id"

	// Compile with different contexts - same expression should be cached
	ctx1 := &CompileContext{UserID: "user-1"}
	ctx2 := &CompileContext{UserID: "user-2"}

	result1, err := compiler.Compile(expr, ctx1)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	result2, err := compiler.Compile(expr, ctx2)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Cache should only have 1 entry (same expression)
	if size := compiler.CacheSize(); size != 1 {
		t.Errorf("expected cache size 1, got %d", size)
	}

	// But results should be different based on context
	expected1 := bson.M{"created_by": "user-1"}
	expected2 := bson.M{"created_by": "user-2"}

	bsonEqual(t, expected1, result1)
	bsonEqual(t, expected2, result2)
}

func TestCompiler_CacheParseErrors(t *testing.T) {
	compiler := NewCompiler()
	ctx := &CompileContext{}

	// Invalid expression should not be cached
	invalidExpr := "doc.field =="
	_, err := compiler.Compile(invalidExpr, ctx)
	if err == nil {
		t.Fatal("expected parse error")
	}

	// Cache should be empty (parse errors are not cached)
	if size := compiler.CacheSize(); size != 0 {
		t.Errorf("expected cache size 0 for invalid expression, got %d", size)
	}
}

func TestCompiler_CacheConcurrentAccess(t *testing.T) {
	compiler := NewCompiler()
	expr := "doc.created_by == user.id"

	// Run concurrent compilations
	done := make(chan bool)
	for i := 0; i < 100; i++ {
		go func(userID string) {
			ctx := &CompileContext{UserID: userID}
			_, err := compiler.Compile(expr, ctx)
			if err != nil {
				t.Errorf("unexpected error: %v", err)
			}
			done <- true
		}(string(rune('A' + i%26)))
	}

	// Wait for all goroutines
	for i := 0; i < 100; i++ {
		<-done
	}

	// Cache should have exactly 1 entry (same expression)
	if size := compiler.CacheSize(); size != 1 {
		t.Errorf("expected cache size 1 after concurrent access, got %d", size)
	}
}

// BenchmarkCompile_Uncached benchmarks compilation without cache benefit (new compiler each time).
func BenchmarkCompile_Uncached(b *testing.B) {
	ctx := &CompileContext{
		UserID:   "user-123",
		TenantID: "acme",
	}
	expr := `(doc.created_by == user.id || doc.created_by in user.$subordinates) && doc.status == "active"`

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		compiler := NewCompiler() // New compiler each time (no cache benefit)
		_, err := compiler.Compile(expr, ctx)
		if err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkCompile_Cached benchmarks compilation with cache benefit (same compiler).
func BenchmarkCompile_Cached(b *testing.B) {
	compiler := NewCompiler()
	ctx := &CompileContext{
		UserID:   "user-123",
		TenantID: "acme",
	}
	expr := `(doc.created_by == user.id || doc.created_by in user.$subordinates) && doc.status == "active"`

	// Warm up the cache
	_, err := compiler.Compile(expr, ctx)
	if err != nil {
		b.Fatal(err)
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, err := compiler.Compile(expr, ctx)
		if err != nil {
			b.Fatal(err)
		}
	}
}

// Helper function
func contains(s, substr string) bool {
	return len(s) >= len(substr) && (s == substr || len(s) > 0 && containsAt(s, substr))
}

func containsAt(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}
