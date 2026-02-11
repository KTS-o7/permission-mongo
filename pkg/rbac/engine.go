package rbac

import (
	"fmt"
	"strings"
	"time"

	"go.mongodb.org/mongo-driver/bson"

	"github.com/permission-mongo/permission-mongo/pkg/auth"
	"github.com/permission-mongo/permission-mongo/pkg/config"
	"github.com/permission-mongo/permission-mongo/pkg/metrics"
	"github.com/permission-mongo/permission-mongo/pkg/schema"
)

// Engine is the RBAC permission checking engine.
// It evaluates access control policies based on user roles and policy configuration.
type Engine struct {
	policy   *config.PolicyConfig
	compiler *Compiler
}

// NewEngine creates a new RBAC engine with the given policy configuration.
func NewEngine(policy *config.PolicyConfig) *Engine {
	return &Engine{
		policy:   policy,
		compiler: NewCompiler(),
	}
}

// AccessResult represents the result of an access check.
type AccessResult struct {
	Allowed     bool               // Whether access is allowed
	Reason      string             // Why denied (for logging)
	Policy      *config.RolePolicy // Matched policy (if any)
	QueryFilter bson.M             // For queries - filter to apply
}

// FieldPolicy represents field-level access restrictions for the RBAC engine.
type FieldPolicy struct {
	Allow     []string          // Whitelist of allowed fields (nil = all allowed)
	Deny      []string          // Blacklist of denied fields
	DenyWrite []string          // Fields that cannot be modified
	Masks     map[string]string // field -> mask type (email, phone, partial)
}

// CheckAccess checks if a user can perform an action on a collection.
// It evaluates all user roles (including inherited ones) and returns access
// if any role grants permission.
func (e *Engine) CheckAccess(ctx *auth.AuthContext, collection string, action schema.Action) (*AccessResult, error) {
	start := time.Now()

	if ctx == nil {
		result := &AccessResult{
			Allowed: false,
			Reason:  "no authentication context provided",
		}
		duration := time.Since(start).Seconds()
		metrics.RBACEvaluationDuration.Observe(duration)
		metrics.RBACEvaluationsTotal.WithLabelValues(string(action), "denied").Inc()
		return result, nil
	}

	if e.policy == nil {
		result := &AccessResult{
			Allowed: false,
			Reason:  "no policy configuration",
		}
		duration := time.Since(start).Seconds()
		metrics.RBACEvaluationDuration.Observe(duration)
		metrics.RBACEvaluationsTotal.WithLabelValues(string(action), "denied").Inc()
		return result, nil
	}

	// Convert schema.Action to config.Action
	configAction := config.Action(action.String())

	// Get all roles to check (user's roles + inherited roles)
	rolesToCheck := e.getAllRolesToCheck(ctx.Roles)

	// Check each role for access
	for _, role := range rolesToCheck {
		rolePolicy := e.policy.GetRolePolicy(collection, role)
		if rolePolicy == nil {
			continue
		}

		// Check if this role has the required action
		if !e.hasAction(rolePolicy, configAction) {
			continue
		}

		// If there's a "when" clause, compile it to a query filter
		var queryFilter bson.M
		if rolePolicy.When != "" {
			compileCtx := e.authContextToCompileContext(ctx)
			filter, err := e.compiler.Compile(rolePolicy.When, compileCtx)
			if err != nil {
				// If we can't compile the expression, skip this role
				continue
			}
			queryFilter = filter
		}

		// Access granted by this role
		result := &AccessResult{
			Allowed:     true,
			Reason:      fmt.Sprintf("access granted by role %q", role),
			Policy:      rolePolicy,
			QueryFilter: queryFilter,
		}
		duration := time.Since(start).Seconds()
		metrics.RBACEvaluationDuration.Observe(duration)
		metrics.RBACEvaluationsTotal.WithLabelValues(string(action), "allowed").Inc()
		return result, nil
	}

	// No role granted access - check default policy
	if e.policy.Defaults.DenyAll {
		result := &AccessResult{
			Allowed: false,
			Reason:  fmt.Sprintf("no policy grants %s access on collection %q for roles %v", action, collection, ctx.Roles),
		}
		duration := time.Since(start).Seconds()
		metrics.RBACEvaluationDuration.Observe(duration)
		metrics.RBACEvaluationsTotal.WithLabelValues(string(action), "denied").Inc()
		return result, nil
	}

	// Default deny if no explicit policy found
	result := &AccessResult{
		Allowed: false,
		Reason:  fmt.Sprintf("no policy found for collection %q and action %s", collection, action),
	}
	duration := time.Since(start).Seconds()
	metrics.RBACEvaluationDuration.Observe(duration)
	metrics.RBACEvaluationsTotal.WithLabelValues(string(action), "denied").Inc()
	return result, nil
}

// CheckDocumentAccess checks if a user can access a specific document.
// This evaluates "when" clauses against the actual document data.
func (e *Engine) CheckDocumentAccess(ctx *auth.AuthContext, collection string, action schema.Action, doc map[string]interface{}) (*AccessResult, error) {
	start := time.Now()

	if ctx == nil {
		result := &AccessResult{
			Allowed: false,
			Reason:  "no authentication context provided",
		}
		duration := time.Since(start).Seconds()
		metrics.RBACEvaluationDuration.Observe(duration)
		metrics.RBACEvaluationsTotal.WithLabelValues(string(action), "denied").Inc()
		return result, nil
	}

	if e.policy == nil {
		result := &AccessResult{
			Allowed: false,
			Reason:  "no policy configuration",
		}
		duration := time.Since(start).Seconds()
		metrics.RBACEvaluationDuration.Observe(duration)
		metrics.RBACEvaluationsTotal.WithLabelValues(string(action), "denied").Inc()
		return result, nil
	}

	configAction := config.Action(action.String())
	rolesToCheck := e.getAllRolesToCheck(ctx.Roles)

	for _, role := range rolesToCheck {
		rolePolicy := e.policy.GetRolePolicy(collection, role)
		if rolePolicy == nil {
			continue
		}

		if !e.hasAction(rolePolicy, configAction) {
			continue
		}

		// If there's no "when" clause, access is granted unconditionally
		if rolePolicy.When == "" {
			result := &AccessResult{
				Allowed: true,
				Reason:  fmt.Sprintf("access granted by role %q (no conditions)", role),
				Policy:  rolePolicy,
			}
			duration := time.Since(start).Seconds()
			metrics.RBACEvaluationDuration.Observe(duration)
			metrics.RBACEvaluationsTotal.WithLabelValues(string(action), "allowed").Inc()
			return result, nil
		}

		// Evaluate the "when" clause against the document
		allowed, err := e.evaluateWhenClause(ctx, rolePolicy.When, doc)
		if err != nil {
			// Skip this role if evaluation fails
			continue
		}

		if allowed {
			result := &AccessResult{
				Allowed: true,
				Reason:  fmt.Sprintf("access granted by role %q (condition satisfied)", role),
				Policy:  rolePolicy,
			}
			duration := time.Since(start).Seconds()
			metrics.RBACEvaluationDuration.Observe(duration)
			metrics.RBACEvaluationsTotal.WithLabelValues(string(action), "allowed").Inc()
			return result, nil
		}
	}

	result := &AccessResult{
		Allowed: false,
		Reason:  fmt.Sprintf("no policy grants %s access on document in collection %q for roles %v", action, collection, ctx.Roles),
	}
	duration := time.Since(start).Seconds()
	metrics.RBACEvaluationDuration.Observe(duration)
	metrics.RBACEvaluationsTotal.WithLabelValues(string(action), "denied").Inc()
	return result, nil
}

// GetQueryFilter returns the MongoDB filter to apply for queries based on user's roles.
// It combines filters from all applicable roles using $or.
func (e *Engine) GetQueryFilter(ctx *auth.AuthContext, collection string, action schema.Action) (bson.M, error) {
	if ctx == nil {
		return nil, fmt.Errorf("no authentication context provided")
	}

	if e.policy == nil {
		return nil, fmt.Errorf("no policy configuration")
	}

	configAction := config.Action(action.String())
	rolesToCheck := e.getAllRolesToCheck(ctx.Roles)
	compileCtx := e.authContextToCompileContext(ctx)

	var filters []bson.M
	hasUnconditionalAccess := false

	for _, role := range rolesToCheck {
		rolePolicy := e.policy.GetRolePolicy(collection, role)
		if rolePolicy == nil {
			continue
		}

		if !e.hasAction(rolePolicy, configAction) {
			continue
		}

		// If there's no "when" clause, this role has unconditional access
		if rolePolicy.When == "" {
			hasUnconditionalAccess = true
			break
		}

		// Compile the "when" clause to a MongoDB filter
		filter, err := e.compiler.Compile(rolePolicy.When, compileCtx)
		if err != nil {
			// Skip this role if compilation fails
			continue
		}

		filters = append(filters, filter)
	}

	// If any role has unconditional access, return empty filter (no restrictions)
	if hasUnconditionalAccess {
		return bson.M{}, nil
	}

	// No applicable roles found
	if len(filters) == 0 {
		// Return a filter that matches nothing
		return bson.M{"_id": bson.M{"$exists": false}}, nil
	}

	// Single filter
	if len(filters) == 1 {
		return filters[0], nil
	}

	// Multiple filters - combine with $or
	return bson.M{"$or": filters}, nil
}

// GetFieldPolicy returns the field policy for a user on a collection.
// It merges field policies from all applicable roles.
func (e *Engine) GetFieldPolicy(ctx *auth.AuthContext, collection string, action schema.Action) (*FieldPolicy, error) {
	if ctx == nil {
		return nil, fmt.Errorf("no authentication context provided")
	}

	if e.policy == nil {
		return nil, fmt.Errorf("no policy configuration")
	}

	configAction := config.Action(action.String())
	rolesToCheck := e.getAllRolesToCheck(ctx.Roles)

	result := &FieldPolicy{
		Masks: make(map[string]string),
	}

	// Track if we found any applicable policy
	foundPolicy := false

	// Collect field policies from all applicable roles
	for _, role := range rolesToCheck {
		rolePolicy := e.policy.GetRolePolicy(collection, role)
		if rolePolicy == nil {
			continue
		}

		if !e.hasAction(rolePolicy, configAction) {
			continue
		}

		foundPolicy = true

		if rolePolicy.Fields == nil {
			// Role has no field restrictions - grants full access
			// But we still need to merge masks from other roles
			continue
		}

		// Merge field policy
		e.mergeFieldPolicy(result, rolePolicy.Fields)
	}

	if !foundPolicy {
		return nil, fmt.Errorf("no applicable policy found for collection %q and action %s", collection, action)
	}

	return result, nil
}

// ApplyFieldPolicy filters document fields based on the field policy.
// It removes fields that are denied and only keeps allowed fields if specified.
func (e *Engine) ApplyFieldPolicy(doc map[string]interface{}, policy *FieldPolicy) map[string]interface{} {
	if doc == nil || policy == nil {
		return doc
	}

	result := make(map[string]interface{})

	// Create a set of denied fields for quick lookup
	denySet := make(map[string]bool)
	for _, field := range policy.Deny {
		denySet[field] = true
	}

	// Create a set of allowed fields if whitelist is specified
	var allowSet map[string]bool
	if len(policy.Allow) > 0 {
		allowSet = make(map[string]bool)
		for _, field := range policy.Allow {
			allowSet[field] = true
		}
	}

	// Filter fields
	for key, value := range doc {
		// Skip denied fields
		if denySet[key] {
			continue
		}

		// If whitelist exists, only include allowed fields
		if allowSet != nil && !allowSet[key] {
			// Always include _id
			if key != "_id" {
				continue
			}
		}

		result[key] = value
	}

	return result
}

// ApplyFieldMasking applies masks to sensitive fields in a document.
func (e *Engine) ApplyFieldMasking(doc map[string]interface{}, policy *FieldPolicy) map[string]interface{} {
	if doc == nil || policy == nil || len(policy.Masks) == 0 {
		return doc
	}

	result := make(map[string]interface{})
	for key, value := range doc {
		result[key] = value
	}

	// Apply masks
	for field, maskType := range policy.Masks {
		if value, exists := result[field]; exists {
			if strValue, ok := value.(string); ok {
				result[field] = ApplyMask(strValue, maskType)
			}
		}
	}

	return result
}

// getAllRolesToCheck returns all roles to check including inherited roles.
func (e *Engine) getAllRolesToCheck(userRoles []string) []string {
	if e.policy == nil || e.policy.Roles == nil {
		return userRoles
	}

	// Use a map to deduplicate roles
	roleSet := make(map[string]bool)
	var result []string

	for _, role := range userRoles {
		if roleSet[role] {
			continue
		}
		roleSet[role] = true
		result = append(result, role)

		// Add inherited roles
		if roleDef, exists := e.policy.Roles[role]; exists {
			for _, inheritedRole := range roleDef.ResolvedInherits {
				if !roleSet[inheritedRole] {
					roleSet[inheritedRole] = true
					result = append(result, inheritedRole)
				}
			}
		}
	}

	return result
}

// hasAction checks if a role policy includes a specific action.
func (e *Engine) hasAction(policy *config.RolePolicy, action config.Action) bool {
	for _, a := range policy.Actions {
		if a == action {
			return true
		}
	}
	return false
}

// authContextToCompileContext converts AuthContext to CompileContext.
func (e *Engine) authContextToCompileContext(ctx *auth.AuthContext) *CompileContext {
	return &CompileContext{
		UserID:        ctx.UserID,
		TenantID:      ctx.TenantID,
		Roles:         ctx.Roles,
		Subordinates:  ctx.Subordinates,
		DirectReports: ctx.DirectReports,
		Ancestors:     ctx.Ancestors,
		Claims:        ctx.Claims,
	}
}

// evaluateWhenClause evaluates a "when" clause expression against a document.
func (e *Engine) evaluateWhenClause(ctx *auth.AuthContext, when string, doc map[string]interface{}) (bool, error) {
	// Parse the expression
	ast, err := ParseExpression(when)
	if err != nil {
		return false, fmt.Errorf("failed to parse when clause: %w", err)
	}

	// Evaluate against the document
	compileCtx := e.authContextToCompileContext(ctx)
	return e.evaluateExpression(ast, doc, compileCtx)
}

// evaluateExpression evaluates an AST expression against a document.
func (e *Engine) evaluateExpression(expr Expression, doc map[string]interface{}, ctx *CompileContext) (bool, error) {
	switch node := expr.(type) {
	case *BinaryExpr:
		return e.evaluateBinaryExpr(node, doc, ctx)
	case *UnaryExpr:
		return e.evaluateUnaryExpr(node, doc, ctx)
	case *ComparisonExpr:
		return e.evaluateComparisonExpr(node, doc, ctx)
	case *InExpr:
		return e.evaluateInExpr(node, doc, ctx)
	case *Reference:
		// Standalone reference treated as boolean
		val, err := e.resolveExprValue(node, doc, ctx)
		if err != nil {
			return false, err
		}
		return toBool(val), nil
	default:
		return false, fmt.Errorf("unsupported expression type: %T", expr)
	}
}

// evaluateBinaryExpr evaluates && and || expressions.
func (e *Engine) evaluateBinaryExpr(expr *BinaryExpr, doc map[string]interface{}, ctx *CompileContext) (bool, error) {
	left, err := e.evaluateExpression(expr.Left, doc, ctx)
	if err != nil {
		return false, err
	}

	// Short-circuit evaluation
	if expr.Operator == AND && !left {
		return false, nil
	}
	if expr.Operator == OR && left {
		return true, nil
	}

	right, err := e.evaluateExpression(expr.Right, doc, ctx)
	if err != nil {
		return false, err
	}

	switch expr.Operator {
	case AND:
		return left && right, nil
	case OR:
		return left || right, nil
	default:
		return false, fmt.Errorf("unknown binary operator: %v", expr.Operator)
	}
}

// evaluateUnaryExpr evaluates ! expressions.
func (e *Engine) evaluateUnaryExpr(expr *UnaryExpr, doc map[string]interface{}, ctx *CompileContext) (bool, error) {
	if expr.Operator != NOT {
		return false, fmt.Errorf("unknown unary operator: %v", expr.Operator)
	}

	result, err := e.evaluateExpression(expr.Operand, doc, ctx)
	if err != nil {
		return false, err
	}

	return !result, nil
}

// evaluateComparisonExpr evaluates comparison expressions.
func (e *Engine) evaluateComparisonExpr(expr *ComparisonExpr, doc map[string]interface{}, ctx *CompileContext) (bool, error) {
	left, err := e.resolveExprValue(expr.Left, doc, ctx)
	if err != nil {
		return false, err
	}

	right, err := e.resolveExprValue(expr.Right, doc, ctx)
	if err != nil {
		return false, err
	}

	return compareValues(left, right, expr.Operator)
}

// evaluateInExpr evaluates "in" and "not in" expressions.
func (e *Engine) evaluateInExpr(expr *InExpr, doc map[string]interface{}, ctx *CompileContext) (bool, error) {
	leftVal, err := e.resolveExprValue(expr.Left, doc, ctx)
	if err != nil {
		return false, err
	}

	rightVal, err := e.resolveExprValue(expr.Right, doc, ctx)
	if err != nil {
		return false, err
	}

	// Check if left is in right (right should be an array/slice)
	found := isValueInArray(leftVal, rightVal)

	if expr.Negated {
		return !found, nil
	}
	return found, nil
}

// resolveExprValue resolves an expression to a concrete value.
func (e *Engine) resolveExprValue(expr Expression, doc map[string]interface{}, ctx *CompileContext) (interface{}, error) {
	switch node := expr.(type) {
	case *Literal:
		return node.Value, nil

	case *Reference:
		if node.Root == "doc" {
			return getNestedValue(doc, node.Path), nil
		} else if node.Root == "user" {
			return e.resolveUserReference(node.Path, ctx)
		}
		return nil, fmt.Errorf("unknown reference root: %s", node.Root)

	case *ArrayExpr:
		result := make([]interface{}, len(node.Elements))
		for i, elem := range node.Elements {
			val, err := e.resolveExprValue(elem, doc, ctx)
			if err != nil {
				return nil, err
			}
			result[i] = val
		}
		return result, nil

	default:
		return nil, fmt.Errorf("cannot resolve value from %T", expr)
	}
}

// resolveUserReference resolves a user.* reference from the context.
func (e *Engine) resolveUserReference(path []string, ctx *CompileContext) (interface{}, error) {
	if len(path) == 0 {
		return nil, fmt.Errorf("empty user reference path")
	}

	// Handle special $ variables
	if strings.HasPrefix(path[0], "$") {
		switch path[0] {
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
			return nil, fmt.Errorf("unknown special variable: %s", path[0])
		}
	}

	// Handle standard user fields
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
		if len(path) > 1 && ctx.Claims != nil {
			return getNestedValueFromMap(ctx.Claims, path[1:]), nil
		}
		return ctx.Claims, nil
	default:
		// Try to resolve from claims as fallback
		if ctx.Claims != nil {
			return getNestedValueFromMap(ctx.Claims, path), nil
		}
		return nil, fmt.Errorf("unknown user field: %s", path[0])
	}
}

// mergeFieldPolicy merges a config FieldPolicy into the result FieldPolicy.
func (e *Engine) mergeFieldPolicy(result *FieldPolicy, cfgPolicy *config.FieldPolicy) {
	if cfgPolicy == nil {
		return
	}

	// For Allow: use the most permissive (union of allowed fields, or nil if any allows all)
	if result.Allow == nil && len(cfgPolicy.Allow) > 0 {
		// If result allows all and config restricts, keep allowing all
		// (most permissive wins)
	} else if len(cfgPolicy.Allow) > 0 {
		// Merge allowed fields
		result.Allow = mergeStringSlices(result.Allow, cfgPolicy.Allow)
	}

	// For Deny: use the most permissive (intersection of denied fields)
	// Actually, for least restrictive: remove from deny list if any role doesn't deny
	if len(cfgPolicy.Deny) > 0 {
		if result.Deny == nil {
			result.Deny = cfgPolicy.Deny
		} else {
			// Keep only fields that are denied by all roles
			result.Deny = intersectStringSlices(result.Deny, cfgPolicy.Deny)
		}
	} else {
		// This role doesn't deny any fields - clear the deny list
		result.Deny = nil
	}

	// For DenyWrite: same logic as Deny
	if len(cfgPolicy.DenyWrite) > 0 {
		if result.DenyWrite == nil {
			result.DenyWrite = cfgPolicy.DenyWrite
		} else {
			result.DenyWrite = intersectStringSlices(result.DenyWrite, cfgPolicy.DenyWrite)
		}
	} else {
		result.DenyWrite = nil
	}

	// For Masks: accumulate all masks (keep strongest mask if conflict)
	for field, maskType := range cfgPolicy.Mask {
		result.Masks[field] = string(maskType)
	}
}

// ApplyMask applies a mask to a string value based on the mask type.
func ApplyMask(value string, maskType string) string {
	switch maskType {
	case "email":
		return maskEmail(value)
	case "phone":
		return maskPhone(value)
	case "partial":
		return maskPartial(value)
	default:
		return value
	}
}

// maskEmail masks an email address: "john@example.com" -> "j***@example.com"
func maskEmail(email string) string {
	atIndex := strings.Index(email, "@")
	if atIndex <= 0 {
		return email
	}

	localPart := email[:atIndex]
	domain := email[atIndex:]

	if len(localPart) <= 1 {
		return localPart + "***" + domain
	}

	return string(localPart[0]) + "***" + domain
}

// maskPhone masks a phone number: "+1-555-123-4567" -> "+1-***-***-4567"
func maskPhone(phone string) string {
	// Keep the last 4 digits visible
	// Replace middle portions with ***

	// Remove all non-digit and non-+ characters for analysis
	digitsOnly := ""
	for _, ch := range phone {
		if ch >= '0' && ch <= '9' || ch == '+' {
			digitsOnly += string(ch)
		}
	}

	if len(digitsOnly) < 4 {
		return phone
	}

	// For formatted phone numbers, mask the middle portion
	// Keep first segment and last 4 characters
	if len(phone) <= 4 {
		return phone
	}

	// Find positions of digits to determine what to mask
	result := []byte(phone)
	digitsFound := 0
	totalDigits := 0

	// Count total digits
	for _, ch := range phone {
		if ch >= '0' && ch <= '9' {
			totalDigits++
		}
	}

	if totalDigits <= 4 {
		return phone
	}

	// Mask middle digits, keep last 4
	digitsToMask := totalDigits - 4
	for i := range result {
		if result[i] >= '0' && result[i] <= '9' {
			if digitsFound < digitsToMask {
				result[i] = '*'
			}
			digitsFound++
		}
	}

	return string(result)
}

// maskPartial masks the middle portion: "1234567890" -> "1234****90"
func maskPartial(value string) string {
	if len(value) <= 8 {
		// For short strings, just mask the middle
		if len(value) <= 2 {
			return value
		}
		midStart := len(value) / 4
		midEnd := len(value) - len(value)/4
		if midEnd-midStart < 1 {
			return value
		}
		return value[:midStart] + strings.Repeat("*", midEnd-midStart) + value[midEnd:]
	}

	// Keep first 4 and last 4, mask the rest
	return value[:4] + strings.Repeat("*", len(value)-8) + value[len(value)-4:]
}

// Helper functions

// getNestedValue gets a nested value from a map using a path.
func getNestedValue(m map[string]interface{}, path []string) interface{} {
	if len(path) == 0 || m == nil {
		return nil
	}

	val, exists := m[path[0]]
	if !exists {
		return nil
	}

	if len(path) == 1 {
		return val
	}

	// Continue with nested path
	if nestedMap, ok := val.(map[string]interface{}); ok {
		return getNestedValue(nestedMap, path[1:])
	}

	return nil
}

// getNestedValueFromMap gets a nested value from any map using a path.
func getNestedValueFromMap(m map[string]interface{}, path []string) interface{} {
	return getNestedValue(m, path)
}

// toBool converts a value to boolean.
func toBool(val interface{}) bool {
	if val == nil {
		return false
	}

	switch v := val.(type) {
	case bool:
		return v
	case string:
		return v != ""
	case int, int8, int16, int32, int64:
		return v != 0
	case uint, uint8, uint16, uint32, uint64:
		return v != 0
	case float32:
		return v != 0
	case float64:
		return v != 0
	default:
		return true
	}
}

// compareValues compares two values using the given operator.
func compareValues(left, right interface{}, op TokenType) (bool, error) {
	// Handle nil comparisons
	if left == nil && right == nil {
		return op == EQ, nil
	}
	if left == nil || right == nil {
		return op == NEQ, nil
	}

	// Try string comparison
	leftStr, leftIsStr := left.(string)
	rightStr, rightIsStr := right.(string)
	if leftIsStr && rightIsStr {
		return compareStrings(leftStr, rightStr, op)
	}

	// Try numeric comparison
	leftNum, leftIsNum := toFloat64(left)
	rightNum, rightIsNum := toFloat64(right)
	if leftIsNum && rightIsNum {
		return compareNumbers(leftNum, rightNum, op)
	}

	// Try bool comparison for == and !=
	leftBool, leftIsBool := left.(bool)
	rightBool, rightIsBool := right.(bool)
	if leftIsBool && rightIsBool {
		switch op {
		case EQ:
			return leftBool == rightBool, nil
		case NEQ:
			return leftBool != rightBool, nil
		default:
			return false, fmt.Errorf("cannot compare booleans with operator %v", op)
		}
	}

	// Fallback: use string representation for equality
	switch op {
	case EQ:
		return fmt.Sprintf("%v", left) == fmt.Sprintf("%v", right), nil
	case NEQ:
		return fmt.Sprintf("%v", left) != fmt.Sprintf("%v", right), nil
	default:
		return false, fmt.Errorf("cannot compare values of types %T and %T", left, right)
	}
}

// compareStrings compares two strings using the given operator.
func compareStrings(left, right string, op TokenType) (bool, error) {
	switch op {
	case EQ:
		return left == right, nil
	case NEQ:
		return left != right, nil
	case GT:
		return left > right, nil
	case GTE:
		return left >= right, nil
	case LT:
		return left < right, nil
	case LTE:
		return left <= right, nil
	default:
		return false, fmt.Errorf("unknown comparison operator: %v", op)
	}
}

// compareNumbers compares two numbers using the given operator.
func compareNumbers(left, right float64, op TokenType) (bool, error) {
	switch op {
	case EQ:
		return left == right, nil
	case NEQ:
		return left != right, nil
	case GT:
		return left > right, nil
	case GTE:
		return left >= right, nil
	case LT:
		return left < right, nil
	case LTE:
		return left <= right, nil
	default:
		return false, fmt.Errorf("unknown comparison operator: %v", op)
	}
}

// toFloat64 attempts to convert a value to float64.
func toFloat64(val interface{}) (float64, bool) {
	switch v := val.(type) {
	case float64:
		return v, true
	case float32:
		return float64(v), true
	case int:
		return float64(v), true
	case int8:
		return float64(v), true
	case int16:
		return float64(v), true
	case int32:
		return float64(v), true
	case int64:
		return float64(v), true
	case uint:
		return float64(v), true
	case uint8:
		return float64(v), true
	case uint16:
		return float64(v), true
	case uint32:
		return float64(v), true
	case uint64:
		return float64(v), true
	default:
		return 0, false
	}
}

// isValueInArray checks if a value is contained in an array/slice.
func isValueInArray(val interface{}, arr interface{}) bool {
	if arr == nil {
		return false
	}

	switch a := arr.(type) {
	case []interface{}:
		for _, item := range a {
			if valuesEqual(val, item) {
				return true
			}
		}
	case []string:
		valStr, ok := val.(string)
		if !ok {
			return false
		}
		for _, item := range a {
			if valStr == item {
				return true
			}
		}
	}

	return false
}

// valuesEqual checks if two values are equal.
func valuesEqual(a, b interface{}) bool {
	if a == nil && b == nil {
		return true
	}
	if a == nil || b == nil {
		return false
	}

	// Try direct comparison
	if a == b {
		return true
	}

	// Try string comparison
	aStr, aOk := a.(string)
	bStr, bOk := b.(string)
	if aOk && bOk {
		return aStr == bStr
	}

	// Try numeric comparison
	aNum, aIsNum := toFloat64(a)
	bNum, bIsNum := toFloat64(b)
	if aIsNum && bIsNum {
		return aNum == bNum
	}

	// Fallback to string representation
	return fmt.Sprintf("%v", a) == fmt.Sprintf("%v", b)
}

// mergeStringSlices merges two string slices, removing duplicates.
func mergeStringSlices(a, b []string) []string {
	seen := make(map[string]bool)
	var result []string

	for _, s := range a {
		if !seen[s] {
			seen[s] = true
			result = append(result, s)
		}
	}
	for _, s := range b {
		if !seen[s] {
			seen[s] = true
			result = append(result, s)
		}
	}

	return result
}

// intersectStringSlices returns the intersection of two string slices.
func intersectStringSlices(a, b []string) []string {
	setB := make(map[string]bool)
	for _, s := range b {
		setB[s] = true
	}

	var result []string
	for _, s := range a {
		if setB[s] {
			result = append(result, s)
		}
	}

	return result
}

// Evaluate evaluates a permission expression against the given context.
// This is a simplified method that wraps the expression evaluation logic.
func (e *Engine) Evaluate(expr string, ctx Context) (bool, error) {
	if expr == "" {
		return true, nil
	}

	// Parse the expression
	ast, err := ParseExpression(expr)
	if err != nil {
		return false, fmt.Errorf("failed to parse expression: %w", err)
	}

	// Convert Context to CompileContext
	compileCtx := &CompileContext{}
	if ctx.User != nil {
		if id, ok := ctx.User["id"].(string); ok {
			compileCtx.UserID = id
		}
		if tenantID, ok := ctx.User["tenant_id"].(string); ok {
			compileCtx.TenantID = tenantID
		}
		if roles, ok := ctx.User["roles"].([]string); ok {
			compileCtx.Roles = roles
		}
		if subordinates, ok := ctx.User["subordinates"].([]string); ok {
			compileCtx.Subordinates = subordinates
		}
		if directReports, ok := ctx.User["direct_reports"].([]string); ok {
			compileCtx.DirectReports = directReports
		}
		if ancestors, ok := ctx.User["ancestors"].([]string); ok {
			compileCtx.Ancestors = ancestors
		}
	}

	// Evaluate the expression
	return e.evaluateExpression(ast, ctx.Resource, compileCtx)
}
