package rbac

import (
	"testing"
)

func TestParseSimpleEquality(t *testing.T) {
	input := "doc.created_by == user.id"
	expr, err := ParseExpression(input)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	comp, ok := expr.(*ComparisonExpr)
	if !ok {
		t.Fatalf("expected ComparisonExpr, got %T", expr)
	}

	if comp.Operator != EQ {
		t.Errorf("expected EQ operator, got %s", comp.Operator)
	}

	left, ok := comp.Left.(*Reference)
	if !ok {
		t.Fatalf("expected Reference for left, got %T", comp.Left)
	}
	if left.Root != "doc" {
		t.Errorf("expected root 'doc', got %q", left.Root)
	}
	if len(left.Path) != 1 || left.Path[0] != "created_by" {
		t.Errorf("expected path [created_by], got %v", left.Path)
	}

	right, ok := comp.Right.(*Reference)
	if !ok {
		t.Fatalf("expected Reference for right, got %T", comp.Right)
	}
	if right.Root != "user" {
		t.Errorf("expected root 'user', got %q", right.Root)
	}
	if len(right.Path) != 1 || right.Path[0] != "id" {
		t.Errorf("expected path [id], got %v", right.Path)
	}
}

func TestParseStringLiteral(t *testing.T) {
	input := `doc.status != "deleted"`
	expr, err := ParseExpression(input)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	comp, ok := expr.(*ComparisonExpr)
	if !ok {
		t.Fatalf("expected ComparisonExpr, got %T", expr)
	}

	if comp.Operator != NEQ {
		t.Errorf("expected NEQ operator, got %s", comp.Operator)
	}

	right, ok := comp.Right.(*Literal)
	if !ok {
		t.Fatalf("expected Literal for right, got %T", comp.Right)
	}
	if right.Value != "deleted" {
		t.Errorf("expected 'deleted', got %v", right.Value)
	}
}

func TestParseNumericLiteral(t *testing.T) {
	input := "doc.amount >= 100"
	expr, err := ParseExpression(input)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	comp, ok := expr.(*ComparisonExpr)
	if !ok {
		t.Fatalf("expected ComparisonExpr, got %T", expr)
	}

	if comp.Operator != GTE {
		t.Errorf("expected GTE operator, got %s", comp.Operator)
	}

	right, ok := comp.Right.(*Literal)
	if !ok {
		t.Fatalf("expected Literal for right, got %T", comp.Right)
	}
	if right.Value != float64(100) {
		t.Errorf("expected 100, got %v", right.Value)
	}
}

func TestParseBoolLiteral(t *testing.T) {
	input := "doc.archived == true"
	expr, err := ParseExpression(input)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	comp, ok := expr.(*ComparisonExpr)
	if !ok {
		t.Fatalf("expected ComparisonExpr, got %T", expr)
	}

	right, ok := comp.Right.(*Literal)
	if !ok {
		t.Fatalf("expected Literal for right, got %T", comp.Right)
	}
	if right.Value != true {
		t.Errorf("expected true, got %v", right.Value)
	}
}

func TestParseNullLiteral(t *testing.T) {
	input := "doc.deleted_at == null"
	expr, err := ParseExpression(input)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	comp, ok := expr.(*ComparisonExpr)
	if !ok {
		t.Fatalf("expected ComparisonExpr, got %T", expr)
	}

	right, ok := comp.Right.(*Literal)
	if !ok {
		t.Fatalf("expected Literal for right, got %T", comp.Right)
	}
	if right.Value != nil {
		t.Errorf("expected nil, got %v", right.Value)
	}
}

func TestParseAndExpression(t *testing.T) {
	input := "doc.company_id == user.tenant_id && doc.created_by == user.id"
	expr, err := ParseExpression(input)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	bin, ok := expr.(*BinaryExpr)
	if !ok {
		t.Fatalf("expected BinaryExpr, got %T", expr)
	}

	if bin.Operator != AND {
		t.Errorf("expected AND operator, got %s", bin.Operator)
	}

	// Left should be a comparison
	_, ok = bin.Left.(*ComparisonExpr)
	if !ok {
		t.Fatalf("expected ComparisonExpr for left, got %T", bin.Left)
	}

	// Right should be a comparison
	_, ok = bin.Right.(*ComparisonExpr)
	if !ok {
		t.Fatalf("expected ComparisonExpr for right, got %T", bin.Right)
	}
}

func TestParseOrExpression(t *testing.T) {
	input := "doc.created_by == user.id || doc.created_by in user.$subordinates"
	expr, err := ParseExpression(input)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	bin, ok := expr.(*BinaryExpr)
	if !ok {
		t.Fatalf("expected BinaryExpr, got %T", expr)
	}

	if bin.Operator != OR {
		t.Errorf("expected OR operator, got %s", bin.Operator)
	}
}

func TestParseInExpression(t *testing.T) {
	input := "user.id in doc.team_members"
	expr, err := ParseExpression(input)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	inExpr, ok := expr.(*InExpr)
	if !ok {
		t.Fatalf("expected InExpr, got %T", expr)
	}

	if inExpr.Negated {
		t.Error("expected Negated to be false")
	}

	left, ok := inExpr.Left.(*Reference)
	if !ok {
		t.Fatalf("expected Reference for left, got %T", inExpr.Left)
	}
	if left.Root != "user" || left.Path[0] != "id" {
		t.Errorf("expected user.id, got %s.%v", left.Root, left.Path)
	}
}

func TestParseNotInExpression(t *testing.T) {
	input := "user.id not in doc.blacklist"
	expr, err := ParseExpression(input)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	inExpr, ok := expr.(*InExpr)
	if !ok {
		t.Fatalf("expected InExpr, got %T", expr)
	}

	if !inExpr.Negated {
		t.Error("expected Negated to be true")
	}
}

func TestParseUnaryNot(t *testing.T) {
	input := "!(doc.archived == true)"
	expr, err := ParseExpression(input)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	unary, ok := expr.(*UnaryExpr)
	if !ok {
		t.Fatalf("expected UnaryExpr, got %T", expr)
	}

	if unary.Operator != NOT {
		t.Errorf("expected NOT operator, got %s", unary.Operator)
	}

	// Operand should be a comparison
	_, ok = unary.Operand.(*ComparisonExpr)
	if !ok {
		t.Fatalf("expected ComparisonExpr for operand, got %T", unary.Operand)
	}
}

func TestParseParenthesizedExpression(t *testing.T) {
	input := "(doc.a == 1 || doc.b == 2) && doc.c == 3"
	expr, err := ParseExpression(input)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	bin, ok := expr.(*BinaryExpr)
	if !ok {
		t.Fatalf("expected BinaryExpr, got %T", expr)
	}

	if bin.Operator != AND {
		t.Errorf("expected AND at top level, got %s", bin.Operator)
	}

	// Left should be an OR expression (from parentheses)
	leftBin, ok := bin.Left.(*BinaryExpr)
	if !ok {
		t.Fatalf("expected BinaryExpr for left, got %T", bin.Left)
	}
	if leftBin.Operator != OR {
		t.Errorf("expected OR inside parentheses, got %s", leftBin.Operator)
	}
}

func TestParseSpecialVariables(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected string // expected special variable
	}{
		{
			name:     "subordinates",
			input:    "doc.created_by in user.$subordinates",
			expected: "$subordinates",
		},
		{
			name:     "direct_reports",
			input:    "doc.owner in user.$direct_reports",
			expected: "$direct_reports",
		},
		{
			name:     "ancestors",
			input:    "doc.manager_id in user.$ancestors",
			expected: "$ancestors",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			expr, err := ParseExpression(tt.input)
			if err != nil {
				t.Fatalf("Parse failed: %v", err)
			}

			inExpr, ok := expr.(*InExpr)
			if !ok {
				t.Fatalf("expected InExpr, got %T", expr)
			}

			right, ok := inExpr.Right.(*Reference)
			if !ok {
				t.Fatalf("expected Reference for right, got %T", inExpr.Right)
			}

			if len(right.Path) != 1 || right.Path[0] != tt.expected {
				t.Errorf("expected path [%s], got %v", tt.expected, right.Path)
			}
		})
	}
}

func TestParseNestedPath(t *testing.T) {
	input := "doc.metadata.owner.id == user.id"
	expr, err := ParseExpression(input)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	comp, ok := expr.(*ComparisonExpr)
	if !ok {
		t.Fatalf("expected ComparisonExpr, got %T", expr)
	}

	left, ok := comp.Left.(*Reference)
	if !ok {
		t.Fatalf("expected Reference for left, got %T", comp.Left)
	}

	expectedPath := []string{"metadata", "owner", "id"}
	if len(left.Path) != len(expectedPath) {
		t.Fatalf("expected path length %d, got %d", len(expectedPath), len(left.Path))
	}
	for i, p := range expectedPath {
		if left.Path[i] != p {
			t.Errorf("path[%d]: expected %q, got %q", i, p, left.Path[i])
		}
	}
}

func TestParseArrayLiteral(t *testing.T) {
	input := `user.role in ["admin", "editor"]`
	expr, err := ParseExpression(input)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	inExpr, ok := expr.(*InExpr)
	if !ok {
		t.Fatalf("expected InExpr, got %T", expr)
	}

	arr, ok := inExpr.Right.(*ArrayExpr)
	if !ok {
		t.Fatalf("expected ArrayExpr for right, got %T", inExpr.Right)
	}

	if len(arr.Elements) != 2 {
		t.Fatalf("expected 2 elements, got %d", len(arr.Elements))
	}

	// Check first element
	lit1, ok := arr.Elements[0].(*Literal)
	if !ok {
		t.Fatalf("expected Literal for first element, got %T", arr.Elements[0])
	}
	if lit1.Value != "admin" {
		t.Errorf("expected 'admin', got %v", lit1.Value)
	}

	// Check second element
	lit2, ok := arr.Elements[1].(*Literal)
	if !ok {
		t.Fatalf("expected Literal for second element, got %T", arr.Elements[1])
	}
	if lit2.Value != "editor" {
		t.Errorf("expected 'editor', got %v", lit2.Value)
	}
}

func TestParseEmptyArray(t *testing.T) {
	input := "doc.tags in []"
	expr, err := ParseExpression(input)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	inExpr, ok := expr.(*InExpr)
	if !ok {
		t.Fatalf("expected InExpr, got %T", expr)
	}

	arr, ok := inExpr.Right.(*ArrayExpr)
	if !ok {
		t.Fatalf("expected ArrayExpr for right, got %T", inExpr.Right)
	}

	if len(arr.Elements) != 0 {
		t.Errorf("expected 0 elements, got %d", len(arr.Elements))
	}
}

func TestParseAllComparisonOperators(t *testing.T) {
	tests := []struct {
		input    string
		operator TokenType
	}{
		{"doc.a == 1", EQ},
		{"doc.a != 1", NEQ},
		{"doc.a > 1", GT},
		{"doc.a >= 1", GTE},
		{"doc.a < 1", LT},
		{"doc.a <= 1", LTE},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			expr, err := ParseExpression(tt.input)
			if err != nil {
				t.Fatalf("Parse failed: %v", err)
			}

			comp, ok := expr.(*ComparisonExpr)
			if !ok {
				t.Fatalf("expected ComparisonExpr, got %T", expr)
			}

			if comp.Operator != tt.operator {
				t.Errorf("expected %s, got %s", tt.operator, comp.Operator)
			}
		})
	}
}

func TestOperatorPrecedence(t *testing.T) {
	// AND has higher precedence than OR
	// a || b && c should parse as a || (b && c)
	input := "doc.a == 1 || doc.b == 2 && doc.c == 3"
	expr, err := ParseExpression(input)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	bin, ok := expr.(*BinaryExpr)
	if !ok {
		t.Fatalf("expected BinaryExpr, got %T", expr)
	}

	// Top level should be OR
	if bin.Operator != OR {
		t.Errorf("expected OR at top level, got %s", bin.Operator)
	}

	// Right should be AND
	rightBin, ok := bin.Right.(*BinaryExpr)
	if !ok {
		t.Fatalf("expected BinaryExpr for right, got %T", bin.Right)
	}
	if rightBin.Operator != AND {
		t.Errorf("expected AND on right side, got %s", rightBin.Operator)
	}
}

func TestParseNegativeNumber(t *testing.T) {
	input := "doc.balance > -100"
	expr, err := ParseExpression(input)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	comp, ok := expr.(*ComparisonExpr)
	if !ok {
		t.Fatalf("expected ComparisonExpr, got %T", expr)
	}

	right, ok := comp.Right.(*Literal)
	if !ok {
		t.Fatalf("expected Literal for right, got %T", comp.Right)
	}
	if right.Value != float64(-100) {
		t.Errorf("expected -100, got %v", right.Value)
	}
}

func TestParseFloatNumber(t *testing.T) {
	input := "doc.rate < 3.14"
	expr, err := ParseExpression(input)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	comp, ok := expr.(*ComparisonExpr)
	if !ok {
		t.Fatalf("expected ComparisonExpr, got %T", expr)
	}

	right, ok := comp.Right.(*Literal)
	if !ok {
		t.Fatalf("expected Literal for right, got %T", comp.Right)
	}
	if right.Value != 3.14 {
		t.Errorf("expected 3.14, got %v", right.Value)
	}
}

func TestParseComplexExpression(t *testing.T) {
	input := `doc.status != "deleted" && doc.amount >= 100 && (doc.created_by == user.id || doc.created_by in user.$subordinates)`
	expr, err := ParseExpression(input)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	// Should be: (status != deleted) && (amount >= 100) && (created_by == id || created_by in subordinates)
	bin, ok := expr.(*BinaryExpr)
	if !ok {
		t.Fatalf("expected BinaryExpr, got %T", expr)
	}

	if bin.Operator != AND {
		t.Errorf("expected AND at top level, got %s", bin.Operator)
	}
}

func TestParseDoubleNegation(t *testing.T) {
	input := "!!(doc.active == true)"
	expr, err := ParseExpression(input)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	unary1, ok := expr.(*UnaryExpr)
	if !ok {
		t.Fatalf("expected UnaryExpr, got %T", expr)
	}

	unary2, ok := unary1.Operand.(*UnaryExpr)
	if !ok {
		t.Fatalf("expected nested UnaryExpr, got %T", unary1.Operand)
	}

	_, ok = unary2.Operand.(*ComparisonExpr)
	if !ok {
		t.Fatalf("expected ComparisonExpr at inner level, got %T", unary2.Operand)
	}
}

func TestParseErrorMissingClosingParen(t *testing.T) {
	input := "(doc.a == 1"
	_, err := ParseExpression(input)
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

func TestParseErrorInvalidToken(t *testing.T) {
	input := "doc.a == @invalid"
	_, err := ParseExpression(input)
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

func TestParseErrorMissingOperand(t *testing.T) {
	input := "doc.a =="
	_, err := ParseExpression(input)
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

func TestParseErrorInvalidReference(t *testing.T) {
	input := "invalid.field == 1"
	_, err := ParseExpression(input)
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

func TestParseErrorUnexpectedToken(t *testing.T) {
	input := "doc.a == 1 doc.b == 2"
	_, err := ParseExpression(input)
	if err == nil {
		t.Fatal("expected error for unexpected token, got nil")
	}
}

func TestExpressionString(t *testing.T) {
	tests := []struct {
		name  string
		input string
	}{
		{"simple equality", "doc.created_by == user.id"},
		{"string literal", `doc.status != "deleted"`},
		{"numeric comparison", "doc.amount >= 100"},
		{"and expression", "doc.a == 1 && doc.b == 2"},
		{"or expression", "doc.a == 1 || doc.b == 2"},
		{"in expression", "user.id in doc.team"},
		{"not in expression", "user.id not in doc.blacklist"},
		{"negation", "!(doc.archived == true)"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			expr, err := ParseExpression(tt.input)
			if err != nil {
				t.Fatalf("Parse failed: %v", err)
			}

			// Just verify String() doesn't panic
			s := expr.String()
			if s == "" {
				t.Error("String() returned empty string")
			}
		})
	}
}

func TestReferenceFullPath(t *testing.T) {
	input := "doc.metadata.owner == user.id"
	expr, err := ParseExpression(input)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	comp := expr.(*ComparisonExpr)
	left := comp.Left.(*Reference)

	fullPath := left.FullPath()
	if fullPath != "doc.metadata.owner" {
		t.Errorf("expected 'doc.metadata.owner', got %q", fullPath)
	}
}

func TestArrayWithMixedTypes(t *testing.T) {
	input := `doc.value in [1, "two", true, null]`
	expr, err := ParseExpression(input)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	inExpr := expr.(*InExpr)
	arr := inExpr.Right.(*ArrayExpr)

	if len(arr.Elements) != 4 {
		t.Fatalf("expected 4 elements, got %d", len(arr.Elements))
	}

	// Check types
	lit0 := arr.Elements[0].(*Literal)
	if lit0.Value != float64(1) {
		t.Errorf("element 0: expected 1, got %v", lit0.Value)
	}

	lit1 := arr.Elements[1].(*Literal)
	if lit1.Value != "two" {
		t.Errorf("element 1: expected 'two', got %v", lit1.Value)
	}

	lit2 := arr.Elements[2].(*Literal)
	if lit2.Value != true {
		t.Errorf("element 2: expected true, got %v", lit2.Value)
	}

	lit3 := arr.Elements[3].(*Literal)
	if lit3.Value != nil {
		t.Errorf("element 3: expected nil, got %v", lit3.Value)
	}
}

func TestParseChainedAndExpressions(t *testing.T) {
	input := "doc.a == 1 && doc.b == 2 && doc.c == 3"
	expr, err := ParseExpression(input)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	// Should be left-associative: ((a && b) && c)
	bin, ok := expr.(*BinaryExpr)
	if !ok {
		t.Fatalf("expected BinaryExpr, got %T", expr)
	}
	if bin.Operator != AND {
		t.Errorf("expected AND, got %s", bin.Operator)
	}

	leftBin, ok := bin.Left.(*BinaryExpr)
	if !ok {
		t.Fatalf("expected BinaryExpr for left, got %T", bin.Left)
	}
	if leftBin.Operator != AND {
		t.Errorf("expected AND for left, got %s", leftBin.Operator)
	}
}

func TestParseChainedOrExpressions(t *testing.T) {
	input := "doc.a == 1 || doc.b == 2 || doc.c == 3"
	expr, err := ParseExpression(input)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	// Should be left-associative: ((a || b) || c)
	bin, ok := expr.(*BinaryExpr)
	if !ok {
		t.Fatalf("expected BinaryExpr, got %T", expr)
	}
	if bin.Operator != OR {
		t.Errorf("expected OR, got %s", bin.Operator)
	}

	leftBin, ok := bin.Left.(*BinaryExpr)
	if !ok {
		t.Fatalf("expected BinaryExpr for left, got %T", bin.Left)
	}
	if leftBin.Operator != OR {
		t.Errorf("expected OR for left, got %s", leftBin.Operator)
	}
}
