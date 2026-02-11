package rbac

import (
	"fmt"
	"strings"
	"sync"

	"go.mongodb.org/mongo-driver/bson"
)

// CompileError represents a compilation error with context information.
type CompileError struct {
	Message string
	Node    Expression
}

func (e *CompileError) Error() string {
	if e.Node != nil {
		return fmt.Sprintf("compile error: %s (at: %s)", e.Message, e.Node.String())
	}
	return fmt.Sprintf("compile error: %s", e.Message)
}

// CompileContext provides values for user.* references during compilation.
type CompileContext struct {
	UserID        string
	TenantID      string
	Roles         []string
	Subordinates  []string
	DirectReports []string
	Ancestors     []string
	Claims        map[string]interface{}
}

// Compiler compiles RBAC expressions into MongoDB query filters.
type Compiler struct {
	astCache sync.Map // map[string]Expression - thread-safe AST cache
}

// NewCompiler creates a new Compiler instance.
func NewCompiler() *Compiler {
	return &Compiler{}
}

// ClearCache clears the AST cache. Useful for policy reload scenarios.
func (c *Compiler) ClearCache() {
	c.astCache.Range(func(key, value interface{}) bool {
		c.astCache.Delete(key)
		return true
	})
}

// CacheSize returns the number of cached AST entries. Useful for monitoring.
func (c *Compiler) CacheSize() int {
	count := 0
	c.astCache.Range(func(key, value interface{}) bool {
		count++
		return true
	})
	return count
}

// Compile compiles an expression string to MongoDB filter.
// It uses a cache to avoid re-parsing the same expression multiple times.
func (c *Compiler) Compile(expr string, ctx *CompileContext) (bson.M, error) {
	// Check cache for existing AST
	if cached, ok := c.astCache.Load(expr); ok {
		return c.CompileAST(cached.(Expression), ctx)
	}

	// Parse the expression
	ast, err := ParseExpression(expr)
	if err != nil {
		return nil, err
	}

	// Cache the AST for future use
	c.astCache.Store(expr, ast)

	return c.CompileAST(ast, ctx)
}

// CompileAST compiles a parsed AST to MongoDB filter.
func (c *Compiler) CompileAST(node Expression, ctx *CompileContext) (bson.M, error) {
	if node == nil {
		return nil, &CompileError{Message: "nil expression"}
	}

	switch n := node.(type) {
	case *BinaryExpr:
		return c.compileBinaryExpr(n, ctx)
	case *UnaryExpr:
		return c.compileUnaryExpr(n, ctx)
	case *ComparisonExpr:
		return c.compileComparisonExpr(n, ctx)
	case *InExpr:
		return c.compileInExpr(n, ctx)
	case *Reference:
		// A standalone reference (e.g., doc.is_active as a boolean check)
		return c.compileStandaloneReference(n, ctx)
	case *Literal:
		// A standalone literal doesn't make sense as a filter
		return nil, &CompileError{Message: "standalone literal cannot be compiled to filter", Node: n}
	case *ArrayExpr:
		return nil, &CompileError{Message: "standalone array cannot be compiled to filter", Node: n}
	default:
		return nil, &CompileError{Message: fmt.Sprintf("unknown expression type: %T", node)}
	}
}

// compileBinaryExpr compiles && and || expressions.
func (c *Compiler) compileBinaryExpr(expr *BinaryExpr, ctx *CompileContext) (bson.M, error) {
	left, err := c.CompileAST(expr.Left, ctx)
	if err != nil {
		return nil, err
	}

	right, err := c.CompileAST(expr.Right, ctx)
	if err != nil {
		return nil, err
	}

	var op string
	switch expr.Operator {
	case AND:
		op = "$and"
	case OR:
		op = "$or"
	default:
		return nil, &CompileError{Message: fmt.Sprintf("unknown binary operator: %v", expr.Operator), Node: expr}
	}

	return bson.M{op: []bson.M{left, right}}, nil
}

// compileUnaryExpr compiles ! (NOT) expressions.
func (c *Compiler) compileUnaryExpr(expr *UnaryExpr, ctx *CompileContext) (bson.M, error) {
	if expr.Operator != NOT {
		return nil, &CompileError{Message: fmt.Sprintf("unknown unary operator: %v", expr.Operator), Node: expr}
	}

	// Handle special case: !(doc.field == value) -> {field: {$ne: value}}
	if comp, ok := expr.Operand.(*ComparisonExpr); ok && comp.Operator == EQ {
		return c.compileNegatedEquality(comp, ctx)
	}

	// Handle special case: !(doc.field != value) -> {field: value}
	if comp, ok := expr.Operand.(*ComparisonExpr); ok && comp.Operator == NEQ {
		return c.compileNegatedInequality(comp, ctx)
	}

	// Handle negation of "in" expression: !(x in y) -> x not in y
	if inExpr, ok := expr.Operand.(*InExpr); ok {
		negatedIn := &InExpr{
			Left:    inExpr.Left,
			Right:   inExpr.Right,
			Negated: !inExpr.Negated,
		}
		return c.compileInExpr(negatedIn, ctx)
	}

	// General case: use $nor for negation
	inner, err := c.CompileAST(expr.Operand, ctx)
	if err != nil {
		return nil, err
	}

	return bson.M{"$nor": []bson.M{inner}}, nil
}

// compileNegatedEquality compiles !(field == value) as {field: {$ne: value}}.
func (c *Compiler) compileNegatedEquality(expr *ComparisonExpr, ctx *CompileContext) (bson.M, error) {
	field, value, err := c.extractFieldAndValue(expr.Left, expr.Right, ctx)
	if err != nil {
		return nil, err
	}

	return bson.M{field: bson.M{"$ne": value}}, nil
}

// compileNegatedInequality compiles !(field != value) as {field: value}.
func (c *Compiler) compileNegatedInequality(expr *ComparisonExpr, ctx *CompileContext) (bson.M, error) {
	field, value, err := c.extractFieldAndValue(expr.Left, expr.Right, ctx)
	if err != nil {
		return nil, err
	}

	return bson.M{field: value}, nil
}

// compileComparisonExpr compiles comparison expressions (==, !=, >, >=, <, <=).
func (c *Compiler) compileComparisonExpr(expr *ComparisonExpr, ctx *CompileContext) (bson.M, error) {
	field, value, err := c.extractFieldAndValue(expr.Left, expr.Right, ctx)
	if err != nil {
		return nil, err
	}

	switch expr.Operator {
	case EQ:
		return bson.M{field: value}, nil
	case NEQ:
		return bson.M{field: bson.M{"$ne": value}}, nil
	case GT:
		return bson.M{field: bson.M{"$gt": value}}, nil
	case GTE:
		return bson.M{field: bson.M{"$gte": value}}, nil
	case LT:
		return bson.M{field: bson.M{"$lt": value}}, nil
	case LTE:
		return bson.M{field: bson.M{"$lte": value}}, nil
	default:
		return nil, &CompileError{Message: fmt.Sprintf("unknown comparison operator: %v", expr.Operator), Node: expr}
	}
}

// compileInExpr compiles "in" and "not in" expressions.
func (c *Compiler) compileInExpr(expr *InExpr, ctx *CompileContext) (bson.M, error) {
	// There are two cases:
	// 1. doc.field in [array] or doc.field in user.$subordinates -> {field: {$in: array}}
	// 2. user.id in doc.team_members -> {team_members: user_id}

	leftRef, leftIsDocRef := c.isDocReference(expr.Left)
	rightRef, rightIsDocRef := c.isDocReference(expr.Right)

	// Case 1: doc.field in array/user.list
	if leftIsDocRef && !rightIsDocRef {
		field := c.refToField(leftRef)
		values, err := c.resolveToArray(expr.Right, ctx)
		if err != nil {
			return nil, err
		}

		if expr.Negated {
			return bson.M{field: bson.M{"$nin": values}}, nil
		}
		return bson.M{field: bson.M{"$in": values}}, nil
	}

	// Case 2: user.value in doc.array_field -> {array_field: value}
	// MongoDB automatically checks if the value is in the array field
	if rightIsDocRef {
		field := c.refToField(rightRef)
		value, err := c.resolveValue(expr.Left, ctx)
		if err != nil {
			return nil, err
		}

		if expr.Negated {
			return bson.M{field: bson.M{"$ne": value}}, nil
		}
		return bson.M{field: value}, nil
	}

	return nil, &CompileError{Message: "invalid 'in' expression: requires at least one doc.* reference", Node: expr}
}

// compileStandaloneReference compiles a standalone doc reference as a boolean field check.
func (c *Compiler) compileStandaloneReference(ref *Reference, ctx *CompileContext) (bson.M, error) {
	if ref.Root == "doc" {
		field := c.refToField(ref)
		// Treat as boolean true check
		return bson.M{field: true}, nil
	}

	return nil, &CompileError{Message: "standalone user reference cannot be compiled to filter", Node: ref}
}

// extractFieldAndValue extracts the document field name and comparison value from two expressions.
// One side must be a doc.* reference, the other is resolved to a value.
func (c *Compiler) extractFieldAndValue(left, right Expression, ctx *CompileContext) (string, interface{}, error) {
	leftRef, leftIsDocRef := c.isDocReference(left)
	rightRef, rightIsDocRef := c.isDocReference(right)

	// doc.field == value
	if leftIsDocRef && !rightIsDocRef {
		field := c.refToField(leftRef)
		value, err := c.resolveValue(right, ctx)
		if err != nil {
			return "", nil, err
		}
		return field, value, nil
	}

	// value == doc.field
	if rightIsDocRef && !leftIsDocRef {
		field := c.refToField(rightRef)
		value, err := c.resolveValue(left, ctx)
		if err != nil {
			return "", nil, err
		}
		return field, value, nil
	}

	// doc.field1 == doc.field2 -> use $expr for field-to-field comparison
	if leftIsDocRef && rightIsDocRef {
		return "", nil, &CompileError{Message: "document-to-document field comparison not yet supported"}
	}

	return "", nil, &CompileError{Message: "comparison must have at least one doc.* reference"}
}

// isDocReference checks if an expression is a doc.* reference and returns it.
func (c *Compiler) isDocReference(expr Expression) (*Reference, bool) {
	ref, ok := expr.(*Reference)
	if !ok {
		return nil, false
	}
	return ref, ref.Root == "doc"
}

// refToField converts a doc.* reference to a MongoDB field name.
func (c *Compiler) refToField(ref *Reference) string {
	return strings.Join(ref.Path, ".")
}

// resolveValue resolves an expression to a concrete value using the compile context.
func (c *Compiler) resolveValue(expr Expression, ctx *CompileContext) (interface{}, error) {
	switch e := expr.(type) {
	case *Literal:
		return e.Value, nil

	case *Reference:
		return c.resolveReference(e, ctx)

	case *ArrayExpr:
		return c.resolveArrayExpr(e, ctx)

	default:
		return nil, &CompileError{Message: fmt.Sprintf("cannot resolve value from %T", expr), Node: expr}
	}
}

// resolveReference resolves a user.* reference to its value from the context.
func (c *Compiler) resolveReference(ref *Reference, ctx *CompileContext) (interface{}, error) {
	if ref.Root != "user" {
		return nil, &CompileError{Message: "only user.* references can be resolved to values", Node: ref}
	}

	if len(ref.Path) == 0 {
		return nil, &CompileError{Message: "empty reference path", Node: ref}
	}

	// Handle special $ variables
	if strings.HasPrefix(ref.Path[0], "$") {
		return c.resolveSpecialVariable(ref, ctx)
	}

	// Handle standard user fields
	return c.resolveUserField(ref.Path, ctx)
}

// resolveSpecialVariable resolves user.$ special variables.
func (c *Compiler) resolveSpecialVariable(ref *Reference, ctx *CompileContext) (interface{}, error) {
	varName := ref.Path[0]

	switch varName {
	case "$subordinates":
		if ctx.Subordinates == nil {
			return []string{}, nil
		}
		return ctx.Subordinates, nil

	case "$directReports":
		if ctx.DirectReports == nil {
			return []string{}, nil
		}
		return ctx.DirectReports, nil

	case "$ancestors":
		if ctx.Ancestors == nil {
			return []string{}, nil
		}
		return ctx.Ancestors, nil

	default:
		return nil, &CompileError{Message: fmt.Sprintf("unknown special variable: %s", varName), Node: ref}
	}
}

// resolveUserField resolves a user.field path to its value.
func (c *Compiler) resolveUserField(path []string, ctx *CompileContext) (interface{}, error) {
	if len(path) == 0 {
		return nil, &CompileError{Message: "empty user field path"}
	}

	switch path[0] {
	case "id":
		return ctx.UserID, nil

	case "tenant_id":
		return ctx.TenantID, nil

	case "roles":
		if ctx.Roles == nil {
			return []string{}, nil
		}
		return ctx.Roles, nil

	case "claims":
		return c.resolveClaimsPath(path[1:], ctx)

	default:
		// Try to resolve from claims as fallback
		if ctx.Claims != nil {
			return c.resolveFromMap(path, ctx.Claims)
		}
		return nil, &CompileError{Message: fmt.Sprintf("unknown user field: %s", path[0])}
	}
}

// resolveClaimsPath resolves a path within user.claims.
func (c *Compiler) resolveClaimsPath(path []string, ctx *CompileContext) (interface{}, error) {
	if ctx.Claims == nil {
		return nil, &CompileError{Message: "no claims in context"}
	}
	if len(path) == 0 {
		return ctx.Claims, nil
	}
	return c.resolveFromMap(path, ctx.Claims)
}

// resolveFromMap resolves a dot-separated path from a map.
func (c *Compiler) resolveFromMap(path []string, m map[string]interface{}) (interface{}, error) {
	if len(path) == 0 {
		return m, nil
	}

	key := path[0]
	value, ok := m[key]
	if !ok {
		return nil, &CompileError{Message: fmt.Sprintf("key not found in claims: %s", key)}
	}

	if len(path) == 1 {
		return value, nil
	}

	// Continue resolving nested path
	nestedMap, ok := value.(map[string]interface{})
	if !ok {
		return nil, &CompileError{Message: fmt.Sprintf("cannot navigate into non-map value at: %s", key)}
	}

	return c.resolveFromMap(path[1:], nestedMap)
}

// resolveArrayExpr resolves an array expression to a slice of values.
func (c *Compiler) resolveArrayExpr(arr *ArrayExpr, ctx *CompileContext) ([]interface{}, error) {
	result := make([]interface{}, len(arr.Elements))
	for i, elem := range arr.Elements {
		val, err := c.resolveValue(elem, ctx)
		if err != nil {
			return nil, err
		}
		result[i] = val
	}
	return result, nil
}

// resolveToArray resolves an expression to an array (for use with $in).
func (c *Compiler) resolveToArray(expr Expression, ctx *CompileContext) (interface{}, error) {
	value, err := c.resolveValue(expr, ctx)
	if err != nil {
		return nil, err
	}

	// Already an array type
	switch v := value.(type) {
	case []interface{}:
		return v, nil
	case []string:
		return v, nil
	case *ArrayExpr:
		return c.resolveArrayExpr(v, ctx)
	default:
		// Wrap single values in an array
		return []interface{}{value}, nil
	}
}
