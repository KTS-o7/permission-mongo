// Package schema provides computed field evaluation for Permission Mongo collections.
package schema

import (
	"fmt"
	"math"
	"reflect"
	"sort"
	"strings"

	"github.com/permission-mongo/permission-mongo/pkg/config"
)

// ComputedEvaluator evaluates computed fields for documents.
type ComputedEvaluator struct {
	schema *config.SchemaConfig
}

// NewComputedEvaluator creates a new ComputedEvaluator with the given schema configuration.
func NewComputedEvaluator(schema *config.SchemaConfig) *ComputedEvaluator {
	return &ComputedEvaluator{
		schema: schema,
	}
}

// EvaluateStored evaluates stored computed fields for a document.
// Called before saving to DB. Only evaluates fields that need recomputation
// based on changedFields. If changedFields is nil, all stored computed fields
// are evaluated (useful for initial creation).
func (e *ComputedEvaluator) EvaluateStored(collection string, doc map[string]interface{}, changedFields []string) (map[string]interface{}, error) {
	collConfig, ok := e.schema.GetCollection(collection)
	if !ok {
		return nil, fmt.Errorf("unknown collection: %s", collection)
	}

	// Make a copy of the document to avoid modifying the original
	result := copyDoc(doc)

	// Get stored computed fields
	storedFields := e.GetStoredFields(collection)

	for _, fieldName := range storedFields {
		field, _ := collConfig.Fields[fieldName]
		if field.Computed == nil {
			continue
		}

		// Check if we need to recompute
		if changedFields != nil && !e.ShouldRecompute(collection, fieldName, changedFields) {
			continue
		}

		// Evaluate the expression
		value, err := EvaluateExpression(field.Computed.Expr, result)
		if err != nil {
			return nil, fmt.Errorf("failed to evaluate computed field '%s': %w", fieldName, err)
		}

		result[fieldName] = value
	}

	return result, nil
}

// EvaluateVirtual evaluates virtual computed fields for a document.
// Called after reading from DB, before returning to client.
func (e *ComputedEvaluator) EvaluateVirtual(collection string, doc map[string]interface{}) (map[string]interface{}, error) {
	collConfig, ok := e.schema.GetCollection(collection)
	if !ok {
		return nil, fmt.Errorf("unknown collection: %s", collection)
	}

	// Make a copy of the document to avoid modifying the original
	result := copyDoc(doc)

	// Get virtual computed fields
	virtualFields := e.GetVirtualFields(collection)

	for _, fieldName := range virtualFields {
		field, _ := collConfig.Fields[fieldName]
		if field.Computed == nil {
			continue
		}

		// Evaluate the expression
		value, err := EvaluateExpression(field.Computed.Expr, result)
		if err != nil {
			return nil, fmt.Errorf("failed to evaluate computed field '%s': %w", fieldName, err)
		}

		result[fieldName] = value
	}

	return result, nil
}

// ShouldRecompute checks if a stored field needs recomputation based on changed fields.
func (e *ComputedEvaluator) ShouldRecompute(collection, field string, changedFields []string) bool {
	collConfig, ok := e.schema.GetCollection(collection)
	if !ok {
		return false
	}

	fieldConfig, ok := collConfig.Fields[field]
	if !ok || fieldConfig.Computed == nil {
		return false
	}

	// If no recompute_on specified, always recompute
	if len(fieldConfig.Computed.RecomputeOn) == 0 {
		return true
	}

	// Check if any of the changed fields is in the recompute_on list
	for _, changedField := range changedFields {
		for _, triggerField := range fieldConfig.Computed.RecomputeOn {
			// Exact match
			if changedField == triggerField {
				return true
			}
			// Check if changed field is a nested path of the trigger field
			if strings.HasPrefix(changedField, triggerField+".") {
				return true
			}
			// Check if trigger field is a nested path of the changed field
			if strings.HasPrefix(triggerField, changedField+".") {
				return true
			}
		}
	}

	return false
}

// GetStoredFields returns all stored computed fields for a collection.
func (e *ComputedEvaluator) GetStoredFields(collection string) []string {
	collConfig, ok := e.schema.GetCollection(collection)
	if !ok {
		return nil
	}

	var stored []string
	for name, field := range collConfig.Fields {
		if field.Computed != nil && field.Computed.Store {
			stored = append(stored, name)
		}
	}

	// Sort for deterministic ordering
	sort.Strings(stored)
	return stored
}

// GetVirtualFields returns all virtual computed fields for a collection.
func (e *ComputedEvaluator) GetVirtualFields(collection string) []string {
	collConfig, ok := e.schema.GetCollection(collection)
	if !ok {
		return nil
	}

	var virtual []string
	for name, field := range collConfig.Fields {
		if field.Computed != nil && !field.Computed.Store {
			virtual = append(virtual, name)
		}
	}

	// Sort for deterministic ordering
	sort.Strings(virtual)
	return virtual
}

// GetAllComputedFields returns all computed fields for a collection.
func (e *ComputedEvaluator) GetAllComputedFields(collection string) []string {
	collConfig, ok := e.schema.GetCollection(collection)
	if !ok {
		return nil
	}

	var computed []string
	for name, field := range collConfig.Fields {
		if field.Computed != nil {
			computed = append(computed, name)
		}
	}

	// Sort for deterministic ordering
	sort.Strings(computed)
	return computed
}

// IsComputedField checks if a field is a computed field.
func (e *ComputedEvaluator) IsComputedField(collection, field string) bool {
	collConfig, ok := e.schema.GetCollection(collection)
	if !ok {
		return false
	}

	fieldConfig, ok := collConfig.Fields[field]
	return ok && fieldConfig.Computed != nil
}

// IsStoredComputedField checks if a field is a stored computed field.
func (e *ComputedEvaluator) IsStoredComputedField(collection, field string) bool {
	collConfig, ok := e.schema.GetCollection(collection)
	if !ok {
		return false
	}

	fieldConfig, ok := collConfig.Fields[field]
	return ok && fieldConfig.Computed != nil && fieldConfig.Computed.Store
}

// IsVirtualComputedField checks if a field is a virtual computed field.
func (e *ComputedEvaluator) IsVirtualComputedField(collection, field string) bool {
	collConfig, ok := e.schema.GetCollection(collection)
	if !ok {
		return false
	}

	fieldConfig, ok := collConfig.Fields[field]
	return ok && fieldConfig.Computed != nil && !fieldConfig.Computed.Store
}

// ============================================================================
// Expression Evaluation
// ============================================================================

// EvaluateExpression evaluates a MongoDB-style aggregation expression against a document.
func EvaluateExpression(expr interface{}, doc map[string]interface{}) (interface{}, error) {
	return evaluateExpr(expr, doc, nil)
}

// evaluateExpr is the internal recursive expression evaluator.
// variables holds variable bindings (e.g., from $map operations).
func evaluateExpr(expr interface{}, doc map[string]interface{}, variables map[string]interface{}) (interface{}, error) {
	switch e := expr.(type) {
	case nil:
		return nil, nil

	case string:
		// Check for field reference ($field) or variable reference ($$var)
		if strings.HasPrefix(e, "$$") {
			// Variable reference (may include nested path like $$item.price)
			varPath := e[2:]
			return resolveVariableRef(varPath, variables)
		} else if strings.HasPrefix(e, "$") {
			// Field reference
			return ResolveFieldRef(e, doc)
		}
		// Literal string
		return e, nil

	case bool, int, int8, int16, int32, int64, uint, uint8, uint16, uint32, uint64, float32, float64:
		// Literal value
		return e, nil

	case []interface{}:
		// Array literal - evaluate each element
		result := make([]interface{}, len(e))
		for i, item := range e {
			val, err := evaluateExpr(item, doc, variables)
			if err != nil {
				return nil, err
			}
			result[i] = val
		}
		return result, nil

	case map[string]interface{}:
		// Check if this is an operator expression
		if len(e) == 1 {
			for op, args := range e {
				if strings.HasPrefix(op, "$") {
					return evaluateOperator(op, args, doc, variables)
				}
			}
		}
		// Object literal - evaluate each value
		result := make(map[string]interface{})
		for key, val := range e {
			evaluated, err := evaluateExpr(val, doc, variables)
			if err != nil {
				return nil, err
			}
			result[key] = evaluated
		}
		return result, nil

	default:
		return nil, fmt.Errorf("unsupported expression type: %T", expr)
	}
}

// evaluateOperator evaluates a MongoDB aggregation operator.
func evaluateOperator(op string, args interface{}, doc map[string]interface{}, variables map[string]interface{}) (interface{}, error) {
	switch op {
	// Arithmetic operators
	case "$sum":
		return evaluateSum(args, doc, variables)
	case "$multiply":
		return evaluateMultiply(args, doc, variables)
	case "$divide":
		return evaluateDivide(args, doc, variables)
	case "$add":
		return evaluateAdd(args, doc, variables)
	case "$subtract":
		return evaluateSubtract(args, doc, variables)
	case "$abs":
		return evaluateAbs(args, doc, variables)
	case "$ceil":
		return evaluateCeil(args, doc, variables)
	case "$floor":
		return evaluateFloor(args, doc, variables)
	case "$mod":
		return evaluateMod(args, doc, variables)
	case "$round":
		return evaluateRound(args, doc, variables)

	// String operators
	case "$concat":
		return evaluateConcat(args, doc, variables)
	case "$toLower":
		return evaluateToLower(args, doc, variables)
	case "$toUpper":
		return evaluateToUpper(args, doc, variables)
	case "$trim":
		return evaluateTrim(args, doc, variables)
	case "$substr":
		return evaluateSubstr(args, doc, variables)
	case "$strLenCP":
		return evaluateStrLen(args, doc, variables)

	// Array operators
	case "$size":
		return evaluateSize(args, doc, variables)
	case "$first":
		return evaluateFirst(args, doc, variables)
	case "$last":
		return evaluateLast(args, doc, variables)
	case "$arrayElemAt":
		return evaluateArrayElemAt(args, doc, variables)
	case "$map":
		return evaluateMap(args, doc, variables)
	case "$filter":
		return evaluateFilter(args, doc, variables)
	case "$reduce":
		return evaluateReduce(args, doc, variables)
	case "$concatArrays":
		return evaluateConcatArrays(args, doc, variables)
	case "$reverseArray":
		return evaluateReverseArray(args, doc, variables)
	case "$slice":
		return evaluateSlice(args, doc, variables)
	case "$in":
		return evaluateIn(args, doc, variables)

	// Comparison operators
	case "$eq":
		return evaluateEq(args, doc, variables)
	case "$ne":
		return evaluateNe(args, doc, variables)
	case "$gt":
		return evaluateGt(args, doc, variables)
	case "$gte":
		return evaluateGte(args, doc, variables)
	case "$lt":
		return evaluateLt(args, doc, variables)
	case "$lte":
		return evaluateLte(args, doc, variables)
	case "$cmp":
		return evaluateCmp(args, doc, variables)

	// Logical operators
	case "$and":
		return evaluateAnd(args, doc, variables)
	case "$or":
		return evaluateOr(args, doc, variables)
	case "$not":
		return evaluateNot(args, doc, variables)

	// Conditional operators
	case "$cond":
		return evaluateCond(args, doc, variables)
	case "$ifNull":
		return evaluateIfNull(args, doc, variables)
	case "$switch":
		return evaluateSwitch(args, doc, variables)

	// Type conversion operators
	case "$toString":
		return evaluateToString(args, doc, variables)
	case "$toInt":
		return evaluateToInt(args, doc, variables)
	case "$toDouble":
		return evaluateToDouble(args, doc, variables)
	case "$toBool":
		return evaluateToBool(args, doc, variables)

	// Object operators
	case "$objectToArray":
		return evaluateObjectToArray(args, doc, variables)
	case "$arrayToObject":
		return evaluateArrayToObject(args, doc, variables)
	case "$mergeObjects":
		return evaluateMergeObjects(args, doc, variables)

	// Literal operator
	case "$literal":
		return args, nil

	default:
		return nil, fmt.Errorf("unsupported operator: %s", op)
	}
}

// ============================================================================
// Field Reference Resolution
// ============================================================================

// ResolveFieldRef resolves a field reference like "$field.nested.path" to its value.
func ResolveFieldRef(ref string, doc map[string]interface{}) (interface{}, error) {
	if !strings.HasPrefix(ref, "$") {
		return nil, fmt.Errorf("invalid field reference: %s (must start with $)", ref)
	}

	path := ref[1:] // Remove the leading $
	return resolveNestedPath(path, doc)
}

// resolveVariableRef resolves a variable reference like "item.price" to its value.
// The path can be just a variable name or a variable with nested access (e.g., "item.price").
func resolveVariableRef(path string, variables map[string]interface{}) (interface{}, error) {
	if variables == nil {
		return nil, fmt.Errorf("undefined variable: %s", path)
	}

	// Split by '.' to handle nested access
	parts := strings.Split(path, ".")
	varName := parts[0]

	val, ok := variables[varName]
	if !ok {
		return nil, fmt.Errorf("undefined variable: %s", varName)
	}

	// If no nested path, return the variable directly
	if len(parts) == 1 {
		return val, nil
	}

	// Navigate nested path
	current := val
	for _, part := range parts[1:] {
		switch c := current.(type) {
		case map[string]interface{}:
			v, ok := c[part]
			if !ok {
				return nil, nil // Field not found, return nil
			}
			current = v
		case nil:
			return nil, nil
		default:
			return nil, fmt.Errorf("cannot access field '%s' on non-object value of type %T", part, current)
		}
	}

	return current, nil
}

// resolveNestedPath resolves a dot-separated path to a value in a document.
func resolveNestedPath(path string, doc map[string]interface{}) (interface{}, error) {
	parts := strings.Split(path, ".")
	var current interface{} = doc

	for _, part := range parts {
		switch c := current.(type) {
		case map[string]interface{}:
			val, ok := c[part]
			if !ok {
				return nil, nil // Field not found, return nil
			}
			current = val
		case nil:
			return nil, nil
		default:
			return nil, fmt.Errorf("cannot access field '%s' on non-object value", part)
		}
	}

	return current, nil
}

// ============================================================================
// Arithmetic Operator Implementations
// ============================================================================

func evaluateSum(args interface{}, doc map[string]interface{}, variables map[string]interface{}) (interface{}, error) {
	evaluated, err := evaluateExpr(args, doc, variables)
	if err != nil {
		return nil, err
	}

	switch v := evaluated.(type) {
	case []interface{}:
		var sum float64
		for _, item := range v {
			num, err := toNumber(item)
			if err != nil {
				return nil, fmt.Errorf("$sum: %w", err)
			}
			sum += num
		}
		return sum, nil
	case float64:
		return v, nil
	case int:
		return float64(v), nil
	case int64:
		return float64(v), nil
	default:
		return nil, fmt.Errorf("$sum: expected array or number, got %T", evaluated)
	}
}

func evaluateMultiply(args interface{}, doc map[string]interface{}, variables map[string]interface{}) (interface{}, error) {
	arr, err := evaluateExprToArray(args, doc, variables)
	if err != nil {
		return nil, fmt.Errorf("$multiply: %w", err)
	}

	if len(arr) == 0 {
		return float64(1), nil
	}

	product := float64(1)
	for _, item := range arr {
		num, err := toNumber(item)
		if err != nil {
			return nil, fmt.Errorf("$multiply: %w", err)
		}
		product *= num
	}

	return product, nil
}

func evaluateDivide(args interface{}, doc map[string]interface{}, variables map[string]interface{}) (interface{}, error) {
	arr, err := evaluateExprToArray(args, doc, variables)
	if err != nil {
		return nil, fmt.Errorf("$divide: %w", err)
	}

	if len(arr) != 2 {
		return nil, fmt.Errorf("$divide: expected 2 arguments, got %d", len(arr))
	}

	dividend, err := toNumber(arr[0])
	if err != nil {
		return nil, fmt.Errorf("$divide dividend: %w", err)
	}

	divisor, err := toNumber(arr[1])
	if err != nil {
		return nil, fmt.Errorf("$divide divisor: %w", err)
	}

	if divisor == 0 {
		return nil, fmt.Errorf("$divide: division by zero")
	}

	return dividend / divisor, nil
}

func evaluateAdd(args interface{}, doc map[string]interface{}, variables map[string]interface{}) (interface{}, error) {
	arr, err := evaluateExprToArray(args, doc, variables)
	if err != nil {
		return nil, fmt.Errorf("$add: %w", err)
	}

	var sum float64
	for _, item := range arr {
		num, err := toNumber(item)
		if err != nil {
			return nil, fmt.Errorf("$add: %w", err)
		}
		sum += num
	}

	return sum, nil
}

func evaluateSubtract(args interface{}, doc map[string]interface{}, variables map[string]interface{}) (interface{}, error) {
	arr, err := evaluateExprToArray(args, doc, variables)
	if err != nil {
		return nil, fmt.Errorf("$subtract: %w", err)
	}

	if len(arr) != 2 {
		return nil, fmt.Errorf("$subtract: expected 2 arguments, got %d", len(arr))
	}

	minuend, err := toNumber(arr[0])
	if err != nil {
		return nil, fmt.Errorf("$subtract minuend: %w", err)
	}

	subtrahend, err := toNumber(arr[1])
	if err != nil {
		return nil, fmt.Errorf("$subtract subtrahend: %w", err)
	}

	return minuend - subtrahend, nil
}

func evaluateAbs(args interface{}, doc map[string]interface{}, variables map[string]interface{}) (interface{}, error) {
	evaluated, err := evaluateExpr(args, doc, variables)
	if err != nil {
		return nil, err
	}

	num, err := toNumber(evaluated)
	if err != nil {
		return nil, fmt.Errorf("$abs: %w", err)
	}

	return math.Abs(num), nil
}

func evaluateCeil(args interface{}, doc map[string]interface{}, variables map[string]interface{}) (interface{}, error) {
	evaluated, err := evaluateExpr(args, doc, variables)
	if err != nil {
		return nil, err
	}

	num, err := toNumber(evaluated)
	if err != nil {
		return nil, fmt.Errorf("$ceil: %w", err)
	}

	return math.Ceil(num), nil
}

func evaluateFloor(args interface{}, doc map[string]interface{}, variables map[string]interface{}) (interface{}, error) {
	evaluated, err := evaluateExpr(args, doc, variables)
	if err != nil {
		return nil, err
	}

	num, err := toNumber(evaluated)
	if err != nil {
		return nil, fmt.Errorf("$floor: %w", err)
	}

	return math.Floor(num), nil
}

func evaluateMod(args interface{}, doc map[string]interface{}, variables map[string]interface{}) (interface{}, error) {
	arr, err := evaluateExprToArray(args, doc, variables)
	if err != nil {
		return nil, fmt.Errorf("$mod: %w", err)
	}

	if len(arr) != 2 {
		return nil, fmt.Errorf("$mod: expected 2 arguments, got %d", len(arr))
	}

	dividend, err := toNumber(arr[0])
	if err != nil {
		return nil, fmt.Errorf("$mod dividend: %w", err)
	}

	divisor, err := toNumber(arr[1])
	if err != nil {
		return nil, fmt.Errorf("$mod divisor: %w", err)
	}

	if divisor == 0 {
		return nil, fmt.Errorf("$mod: division by zero")
	}

	return math.Mod(dividend, divisor), nil
}

func evaluateRound(args interface{}, doc map[string]interface{}, variables map[string]interface{}) (interface{}, error) {
	evaluated, err := evaluateExpr(args, doc, variables)
	if err != nil {
		return nil, err
	}

	// Handle array with number and decimal places
	if arr, ok := evaluated.([]interface{}); ok {
		if len(arr) < 1 || len(arr) > 2 {
			return nil, fmt.Errorf("$round: expected 1 or 2 arguments, got %d", len(arr))
		}

		num, err := toNumber(arr[0])
		if err != nil {
			return nil, fmt.Errorf("$round: %w", err)
		}

		places := 0
		if len(arr) == 2 {
			p, err := toNumber(arr[1])
			if err != nil {
				return nil, fmt.Errorf("$round places: %w", err)
			}
			places = int(p)
		}

		multiplier := math.Pow(10, float64(places))
		return math.Round(num*multiplier) / multiplier, nil
	}

	// Single number - round to integer
	num, err := toNumber(evaluated)
	if err != nil {
		return nil, fmt.Errorf("$round: %w", err)
	}

	return math.Round(num), nil
}

// ============================================================================
// String Operator Implementations
// ============================================================================

func evaluateConcat(args interface{}, doc map[string]interface{}, variables map[string]interface{}) (interface{}, error) {
	arr, err := evaluateExprToArray(args, doc, variables)
	if err != nil {
		return nil, fmt.Errorf("$concat: %w", err)
	}

	var builder strings.Builder
	for _, item := range arr {
		if item == nil {
			return nil, nil // MongoDB returns null if any element is null
		}
		str, ok := item.(string)
		if !ok {
			return nil, fmt.Errorf("$concat: expected string, got %T", item)
		}
		builder.WriteString(str)
	}

	return builder.String(), nil
}

func evaluateToLower(args interface{}, doc map[string]interface{}, variables map[string]interface{}) (interface{}, error) {
	evaluated, err := evaluateExpr(args, doc, variables)
	if err != nil {
		return nil, err
	}

	if evaluated == nil {
		return nil, nil
	}

	str, ok := evaluated.(string)
	if !ok {
		return nil, fmt.Errorf("$toLower: expected string, got %T", evaluated)
	}

	return strings.ToLower(str), nil
}

func evaluateToUpper(args interface{}, doc map[string]interface{}, variables map[string]interface{}) (interface{}, error) {
	evaluated, err := evaluateExpr(args, doc, variables)
	if err != nil {
		return nil, err
	}

	if evaluated == nil {
		return nil, nil
	}

	str, ok := evaluated.(string)
	if !ok {
		return nil, fmt.Errorf("$toUpper: expected string, got %T", evaluated)
	}

	return strings.ToUpper(str), nil
}

func evaluateTrim(args interface{}, doc map[string]interface{}, variables map[string]interface{}) (interface{}, error) {
	evaluated, err := evaluateExpr(args, doc, variables)
	if err != nil {
		return nil, err
	}

	// Handle object form: { input: ..., chars: ... }
	if obj, ok := evaluated.(map[string]interface{}); ok {
		input, err := evaluateExpr(obj["input"], doc, variables)
		if err != nil {
			return nil, err
		}
		if input == nil {
			return nil, nil
		}
		inputStr, ok := input.(string)
		if !ok {
			return nil, fmt.Errorf("$trim: expected string input, got %T", input)
		}
		if chars, ok := obj["chars"]; ok {
			charsStr, ok := chars.(string)
			if !ok {
				return nil, fmt.Errorf("$trim: expected string chars, got %T", chars)
			}
			return strings.Trim(inputStr, charsStr), nil
		}
		return strings.TrimSpace(inputStr), nil
	}

	if evaluated == nil {
		return nil, nil
	}

	str, ok := evaluated.(string)
	if !ok {
		return nil, fmt.Errorf("$trim: expected string, got %T", evaluated)
	}

	return strings.TrimSpace(str), nil
}

func evaluateSubstr(args interface{}, doc map[string]interface{}, variables map[string]interface{}) (interface{}, error) {
	arr, err := evaluateExprToArray(args, doc, variables)
	if err != nil {
		return nil, fmt.Errorf("$substr: %w", err)
	}

	if len(arr) != 3 {
		return nil, fmt.Errorf("$substr: expected 3 arguments, got %d", len(arr))
	}

	if arr[0] == nil {
		return nil, nil
	}

	str, ok := arr[0].(string)
	if !ok {
		return nil, fmt.Errorf("$substr: expected string, got %T", arr[0])
	}

	start, err := toNumber(arr[1])
	if err != nil {
		return nil, fmt.Errorf("$substr start: %w", err)
	}

	length, err := toNumber(arr[2])
	if err != nil {
		return nil, fmt.Errorf("$substr length: %w", err)
	}

	startIdx := int(start)
	lengthVal := int(length)

	if startIdx < 0 {
		startIdx = 0
	}
	if startIdx >= len(str) {
		return "", nil
	}

	end := startIdx + lengthVal
	if end > len(str) || lengthVal < 0 {
		end = len(str)
	}

	return str[startIdx:end], nil
}

func evaluateStrLen(args interface{}, doc map[string]interface{}, variables map[string]interface{}) (interface{}, error) {
	evaluated, err := evaluateExpr(args, doc, variables)
	if err != nil {
		return nil, err
	}

	if evaluated == nil {
		return nil, nil
	}

	str, ok := evaluated.(string)
	if !ok {
		return nil, fmt.Errorf("$strLenCP: expected string, got %T", evaluated)
	}

	return len([]rune(str)), nil
}

// ============================================================================
// Array Operator Implementations
// ============================================================================

func evaluateSize(args interface{}, doc map[string]interface{}, variables map[string]interface{}) (interface{}, error) {
	evaluated, err := evaluateExpr(args, doc, variables)
	if err != nil {
		return nil, err
	}

	if evaluated == nil {
		return nil, fmt.Errorf("$size: argument is null")
	}

	arr, ok := evaluated.([]interface{})
	if !ok {
		return nil, fmt.Errorf("$size: expected array, got %T", evaluated)
	}

	return len(arr), nil
}

func evaluateFirst(args interface{}, doc map[string]interface{}, variables map[string]interface{}) (interface{}, error) {
	evaluated, err := evaluateExpr(args, doc, variables)
	if err != nil {
		return nil, err
	}

	if evaluated == nil {
		return nil, nil
	}

	arr, ok := evaluated.([]interface{})
	if !ok {
		return nil, fmt.Errorf("$first: expected array, got %T", evaluated)
	}

	if len(arr) == 0 {
		return nil, nil
	}

	return arr[0], nil
}

func evaluateLast(args interface{}, doc map[string]interface{}, variables map[string]interface{}) (interface{}, error) {
	evaluated, err := evaluateExpr(args, doc, variables)
	if err != nil {
		return nil, err
	}

	if evaluated == nil {
		return nil, nil
	}

	arr, ok := evaluated.([]interface{})
	if !ok {
		return nil, fmt.Errorf("$last: expected array, got %T", evaluated)
	}

	if len(arr) == 0 {
		return nil, nil
	}

	return arr[len(arr)-1], nil
}

func evaluateArrayElemAt(args interface{}, doc map[string]interface{}, variables map[string]interface{}) (interface{}, error) {
	arr, err := evaluateExprToArray(args, doc, variables)
	if err != nil {
		return nil, fmt.Errorf("$arrayElemAt: %w", err)
	}

	if len(arr) != 2 {
		return nil, fmt.Errorf("$arrayElemAt: expected 2 arguments, got %d", len(arr))
	}

	if arr[0] == nil {
		return nil, nil
	}

	array, ok := arr[0].([]interface{})
	if !ok {
		return nil, fmt.Errorf("$arrayElemAt: expected array, got %T", arr[0])
	}

	idx, err := toNumber(arr[1])
	if err != nil {
		return nil, fmt.Errorf("$arrayElemAt index: %w", err)
	}

	index := int(idx)
	if index < 0 {
		// Negative indices count from end
		index = len(array) + index
	}

	if index < 0 || index >= len(array) {
		return nil, nil
	}

	return array[index], nil
}

func evaluateMap(args interface{}, doc map[string]interface{}, variables map[string]interface{}) (interface{}, error) {
	argsMap, ok := args.(map[string]interface{})
	if !ok {
		return nil, fmt.Errorf("$map: expected object with input, as, and in fields")
	}

	// Get input array
	input, err := evaluateExpr(argsMap["input"], doc, variables)
	if err != nil {
		return nil, fmt.Errorf("$map input: %w", err)
	}

	if input == nil {
		return nil, nil
	}

	inputArr, ok := input.([]interface{})
	if !ok {
		return nil, fmt.Errorf("$map: input must be an array, got %T", input)
	}

	// Get variable name
	varName, ok := argsMap["as"].(string)
	if !ok {
		varName = "this" // Default variable name
	}

	// Get the expression to evaluate for each element
	inExpr := argsMap["in"]

	// Create result array
	result := make([]interface{}, len(inputArr))

	// Create new variables map for scope
	newVars := make(map[string]interface{})
	if variables != nil {
		for k, v := range variables {
			newVars[k] = v
		}
	}

	// Evaluate for each element
	for i, item := range inputArr {
		newVars[varName] = item
		val, err := evaluateExpr(inExpr, doc, newVars)
		if err != nil {
			return nil, fmt.Errorf("$map: error evaluating element %d: %w", i, err)
		}
		result[i] = val
	}

	return result, nil
}

func evaluateFilter(args interface{}, doc map[string]interface{}, variables map[string]interface{}) (interface{}, error) {
	argsMap, ok := args.(map[string]interface{})
	if !ok {
		return nil, fmt.Errorf("$filter: expected object with input, as, and cond fields")
	}

	// Get input array
	input, err := evaluateExpr(argsMap["input"], doc, variables)
	if err != nil {
		return nil, fmt.Errorf("$filter input: %w", err)
	}

	if input == nil {
		return nil, nil
	}

	inputArr, ok := input.([]interface{})
	if !ok {
		return nil, fmt.Errorf("$filter: input must be an array, got %T", input)
	}

	// Get variable name
	varName, ok := argsMap["as"].(string)
	if !ok {
		varName = "this" // Default variable name
	}

	// Get the condition expression
	condExpr := argsMap["cond"]

	// Create result array
	var result []interface{}

	// Create new variables map for scope
	newVars := make(map[string]interface{})
	if variables != nil {
		for k, v := range variables {
			newVars[k] = v
		}
	}

	// Evaluate condition for each element
	for _, item := range inputArr {
		newVars[varName] = item
		cond, err := evaluateExpr(condExpr, doc, newVars)
		if err != nil {
			return nil, fmt.Errorf("$filter: error evaluating condition: %w", err)
		}
		if toBool(cond) {
			result = append(result, item)
		}
	}

	if result == nil {
		return []interface{}{}, nil
	}
	return result, nil
}

func evaluateReduce(args interface{}, doc map[string]interface{}, variables map[string]interface{}) (interface{}, error) {
	argsMap, ok := args.(map[string]interface{})
	if !ok {
		return nil, fmt.Errorf("$reduce: expected object with input, initialValue, and in fields")
	}

	// Get input array
	input, err := evaluateExpr(argsMap["input"], doc, variables)
	if err != nil {
		return nil, fmt.Errorf("$reduce input: %w", err)
	}

	if input == nil {
		return nil, nil
	}

	inputArr, ok := input.([]interface{})
	if !ok {
		return nil, fmt.Errorf("$reduce: input must be an array, got %T", input)
	}

	// Get initial value
	initialValue, err := evaluateExpr(argsMap["initialValue"], doc, variables)
	if err != nil {
		return nil, fmt.Errorf("$reduce initialValue: %w", err)
	}

	// Get the expression
	inExpr := argsMap["in"]

	// Create new variables map for scope
	newVars := make(map[string]interface{})
	if variables != nil {
		for k, v := range variables {
			newVars[k] = v
		}
	}

	// Reduce
	value := initialValue
	for _, item := range inputArr {
		newVars["value"] = value
		newVars["this"] = item
		result, err := evaluateExpr(inExpr, doc, newVars)
		if err != nil {
			return nil, fmt.Errorf("$reduce: error in reduction: %w", err)
		}
		value = result
	}

	return value, nil
}

func evaluateConcatArrays(args interface{}, doc map[string]interface{}, variables map[string]interface{}) (interface{}, error) {
	arr, err := evaluateExprToArray(args, doc, variables)
	if err != nil {
		return nil, fmt.Errorf("$concatArrays: %w", err)
	}

	var result []interface{}
	for _, item := range arr {
		if item == nil {
			return nil, nil // MongoDB returns null if any element is null
		}
		subArr, ok := item.([]interface{})
		if !ok {
			return nil, fmt.Errorf("$concatArrays: expected array, got %T", item)
		}
		result = append(result, subArr...)
	}

	if result == nil {
		return []interface{}{}, nil
	}
	return result, nil
}

func evaluateReverseArray(args interface{}, doc map[string]interface{}, variables map[string]interface{}) (interface{}, error) {
	evaluated, err := evaluateExpr(args, doc, variables)
	if err != nil {
		return nil, err
	}

	if evaluated == nil {
		return nil, nil
	}

	arr, ok := evaluated.([]interface{})
	if !ok {
		return nil, fmt.Errorf("$reverseArray: expected array, got %T", evaluated)
	}

	result := make([]interface{}, len(arr))
	for i := 0; i < len(arr); i++ {
		result[i] = arr[len(arr)-1-i]
	}

	return result, nil
}

func evaluateSlice(args interface{}, doc map[string]interface{}, variables map[string]interface{}) (interface{}, error) {
	arr, err := evaluateExprToArray(args, doc, variables)
	if err != nil {
		return nil, fmt.Errorf("$slice: %w", err)
	}

	if len(arr) < 2 || len(arr) > 3 {
		return nil, fmt.Errorf("$slice: expected 2 or 3 arguments, got %d", len(arr))
	}

	if arr[0] == nil {
		return nil, nil
	}

	array, ok := arr[0].([]interface{})
	if !ok {
		return nil, fmt.Errorf("$slice: expected array, got %T", arr[0])
	}

	n, err := toNumber(arr[1])
	if err != nil {
		return nil, fmt.Errorf("$slice position/count: %w", err)
	}

	if len(arr) == 2 {
		// $slice: [array, n] - return n elements from start (if n > 0) or end (if n < 0)
		count := int(n)
		if count >= 0 {
			if count > len(array) {
				count = len(array)
			}
			return array[:count], nil
		} else {
			start := len(array) + count
			if start < 0 {
				start = 0
			}
			return array[start:], nil
		}
	}

	// $slice: [array, position, n]
	position := int(n)
	count, err := toNumber(arr[2])
	if err != nil {
		return nil, fmt.Errorf("$slice count: %w", err)
	}

	if position < 0 {
		position = len(array) + position
		if position < 0 {
			position = 0
		}
	}

	end := position + int(count)
	if end > len(array) {
		end = len(array)
	}
	if position >= len(array) {
		return []interface{}{}, nil
	}

	return array[position:end], nil
}

func evaluateIn(args interface{}, doc map[string]interface{}, variables map[string]interface{}) (interface{}, error) {
	arr, err := evaluateExprToArray(args, doc, variables)
	if err != nil {
		return nil, fmt.Errorf("$in: %w", err)
	}

	if len(arr) != 2 {
		return nil, fmt.Errorf("$in: expected 2 arguments, got %d", len(arr))
	}

	element := arr[0]
	if arr[1] == nil {
		return nil, fmt.Errorf("$in: second argument is null")
	}

	array, ok := arr[1].([]interface{})
	if !ok {
		return nil, fmt.Errorf("$in: expected array as second argument, got %T", arr[1])
	}

	for _, item := range array {
		if reflect.DeepEqual(element, item) {
			return true, nil
		}
	}

	return false, nil
}

// ============================================================================
// Comparison Operator Implementations
// ============================================================================

func evaluateEq(args interface{}, doc map[string]interface{}, variables map[string]interface{}) (interface{}, error) {
	arr, err := evaluateExprToArray(args, doc, variables)
	if err != nil {
		return nil, fmt.Errorf("$eq: %w", err)
	}

	if len(arr) != 2 {
		return nil, fmt.Errorf("$eq: expected 2 arguments, got %d", len(arr))
	}

	return reflect.DeepEqual(arr[0], arr[1]), nil
}

func evaluateNe(args interface{}, doc map[string]interface{}, variables map[string]interface{}) (interface{}, error) {
	arr, err := evaluateExprToArray(args, doc, variables)
	if err != nil {
		return nil, fmt.Errorf("$ne: %w", err)
	}

	if len(arr) != 2 {
		return nil, fmt.Errorf("$ne: expected 2 arguments, got %d", len(arr))
	}

	return !reflect.DeepEqual(arr[0], arr[1]), nil
}

func evaluateGt(args interface{}, doc map[string]interface{}, variables map[string]interface{}) (interface{}, error) {
	arr, err := evaluateExprToArray(args, doc, variables)
	if err != nil {
		return nil, fmt.Errorf("$gt: %w", err)
	}

	if len(arr) != 2 {
		return nil, fmt.Errorf("$gt: expected 2 arguments, got %d", len(arr))
	}

	cmp, err := compareValues(arr[0], arr[1])
	if err != nil {
		return nil, fmt.Errorf("$gt: %w", err)
	}

	return cmp > 0, nil
}

func evaluateGte(args interface{}, doc map[string]interface{}, variables map[string]interface{}) (interface{}, error) {
	arr, err := evaluateExprToArray(args, doc, variables)
	if err != nil {
		return nil, fmt.Errorf("$gte: %w", err)
	}

	if len(arr) != 2 {
		return nil, fmt.Errorf("$gte: expected 2 arguments, got %d", len(arr))
	}

	cmp, err := compareValues(arr[0], arr[1])
	if err != nil {
		return nil, fmt.Errorf("$gte: %w", err)
	}

	return cmp >= 0, nil
}

func evaluateLt(args interface{}, doc map[string]interface{}, variables map[string]interface{}) (interface{}, error) {
	arr, err := evaluateExprToArray(args, doc, variables)
	if err != nil {
		return nil, fmt.Errorf("$lt: %w", err)
	}

	if len(arr) != 2 {
		return nil, fmt.Errorf("$lt: expected 2 arguments, got %d", len(arr))
	}

	cmp, err := compareValues(arr[0], arr[1])
	if err != nil {
		return nil, fmt.Errorf("$lt: %w", err)
	}

	return cmp < 0, nil
}

func evaluateLte(args interface{}, doc map[string]interface{}, variables map[string]interface{}) (interface{}, error) {
	arr, err := evaluateExprToArray(args, doc, variables)
	if err != nil {
		return nil, fmt.Errorf("$lte: %w", err)
	}

	if len(arr) != 2 {
		return nil, fmt.Errorf("$lte: expected 2 arguments, got %d", len(arr))
	}

	cmp, err := compareValues(arr[0], arr[1])
	if err != nil {
		return nil, fmt.Errorf("$lte: %w", err)
	}

	return cmp <= 0, nil
}

func evaluateCmp(args interface{}, doc map[string]interface{}, variables map[string]interface{}) (interface{}, error) {
	arr, err := evaluateExprToArray(args, doc, variables)
	if err != nil {
		return nil, fmt.Errorf("$cmp: %w", err)
	}

	if len(arr) != 2 {
		return nil, fmt.Errorf("$cmp: expected 2 arguments, got %d", len(arr))
	}

	cmp, err := compareValues(arr[0], arr[1])
	if err != nil {
		return nil, fmt.Errorf("$cmp: %w", err)
	}

	return cmp, nil
}

// ============================================================================
// Logical Operator Implementations
// ============================================================================

func evaluateAnd(args interface{}, doc map[string]interface{}, variables map[string]interface{}) (interface{}, error) {
	arr, err := evaluateExprToArray(args, doc, variables)
	if err != nil {
		return nil, fmt.Errorf("$and: %w", err)
	}

	for _, item := range arr {
		if !toBool(item) {
			return false, nil
		}
	}

	return true, nil
}

func evaluateOr(args interface{}, doc map[string]interface{}, variables map[string]interface{}) (interface{}, error) {
	arr, err := evaluateExprToArray(args, doc, variables)
	if err != nil {
		return nil, fmt.Errorf("$or: %w", err)
	}

	for _, item := range arr {
		if toBool(item) {
			return true, nil
		}
	}

	return false, nil
}

func evaluateNot(args interface{}, doc map[string]interface{}, variables map[string]interface{}) (interface{}, error) {
	// $not takes a single argument (not an array)
	arr, err := evaluateExprToArray(args, doc, variables)
	if err != nil {
		return nil, fmt.Errorf("$not: %w", err)
	}

	if len(arr) != 1 {
		return nil, fmt.Errorf("$not: expected 1 argument, got %d", len(arr))
	}

	return !toBool(arr[0]), nil
}

// ============================================================================
// Conditional Operator Implementations
// ============================================================================

func evaluateCond(args interface{}, doc map[string]interface{}, variables map[string]interface{}) (interface{}, error) {
	// $cond can be { if: ..., then: ..., else: ... } or [condition, then, else]
	switch a := args.(type) {
	case map[string]interface{}:
		cond, err := evaluateExpr(a["if"], doc, variables)
		if err != nil {
			return nil, fmt.Errorf("$cond if: %w", err)
		}

		if toBool(cond) {
			return evaluateExpr(a["then"], doc, variables)
		}
		return evaluateExpr(a["else"], doc, variables)

	case []interface{}:
		if len(a) != 3 {
			return nil, fmt.Errorf("$cond: expected 3 arguments, got %d", len(a))
		}

		cond, err := evaluateExpr(a[0], doc, variables)
		if err != nil {
			return nil, fmt.Errorf("$cond condition: %w", err)
		}

		if toBool(cond) {
			return evaluateExpr(a[1], doc, variables)
		}
		return evaluateExpr(a[2], doc, variables)

	default:
		return nil, fmt.Errorf("$cond: expected object or array, got %T", args)
	}
}

func evaluateIfNull(args interface{}, doc map[string]interface{}, variables map[string]interface{}) (interface{}, error) {
	arr, err := evaluateExprToArray(args, doc, variables)
	if err != nil {
		return nil, fmt.Errorf("$ifNull: %w", err)
	}

	if len(arr) != 2 {
		return nil, fmt.Errorf("$ifNull: expected 2 arguments, got %d", len(arr))
	}

	if arr[0] != nil {
		return arr[0], nil
	}
	return arr[1], nil
}

func evaluateSwitch(args interface{}, doc map[string]interface{}, variables map[string]interface{}) (interface{}, error) {
	argsMap, ok := args.(map[string]interface{})
	if !ok {
		return nil, fmt.Errorf("$switch: expected object with branches field")
	}

	branches, ok := argsMap["branches"].([]interface{})
	if !ok {
		return nil, fmt.Errorf("$switch: branches must be an array")
	}

	for _, branch := range branches {
		branchMap, ok := branch.(map[string]interface{})
		if !ok {
			return nil, fmt.Errorf("$switch: each branch must be an object with case and then fields")
		}

		cond, err := evaluateExpr(branchMap["case"], doc, variables)
		if err != nil {
			return nil, fmt.Errorf("$switch case: %w", err)
		}

		if toBool(cond) {
			return evaluateExpr(branchMap["then"], doc, variables)
		}
	}

	// No branch matched, return default
	if defaultVal, ok := argsMap["default"]; ok {
		return evaluateExpr(defaultVal, doc, variables)
	}

	return nil, fmt.Errorf("$switch: no matching case and no default specified")
}

// ============================================================================
// Type Conversion Operator Implementations
// ============================================================================

func evaluateToString(args interface{}, doc map[string]interface{}, variables map[string]interface{}) (interface{}, error) {
	evaluated, err := evaluateExpr(args, doc, variables)
	if err != nil {
		return nil, err
	}

	if evaluated == nil {
		return nil, nil
	}

	return fmt.Sprintf("%v", evaluated), nil
}

func evaluateToInt(args interface{}, doc map[string]interface{}, variables map[string]interface{}) (interface{}, error) {
	evaluated, err := evaluateExpr(args, doc, variables)
	if err != nil {
		return nil, err
	}

	if evaluated == nil {
		return nil, nil
	}

	num, err := toNumber(evaluated)
	if err != nil {
		return nil, fmt.Errorf("$toInt: %w", err)
	}

	return int64(num), nil
}

func evaluateToDouble(args interface{}, doc map[string]interface{}, variables map[string]interface{}) (interface{}, error) {
	evaluated, err := evaluateExpr(args, doc, variables)
	if err != nil {
		return nil, err
	}

	if evaluated == nil {
		return nil, nil
	}

	num, err := toNumber(evaluated)
	if err != nil {
		return nil, fmt.Errorf("$toDouble: %w", err)
	}

	return num, nil
}

func evaluateToBool(args interface{}, doc map[string]interface{}, variables map[string]interface{}) (interface{}, error) {
	evaluated, err := evaluateExpr(args, doc, variables)
	if err != nil {
		return nil, err
	}

	return toBool(evaluated), nil
}

// ============================================================================
// Object Operator Implementations
// ============================================================================

func evaluateObjectToArray(args interface{}, doc map[string]interface{}, variables map[string]interface{}) (interface{}, error) {
	evaluated, err := evaluateExpr(args, doc, variables)
	if err != nil {
		return nil, err
	}

	if evaluated == nil {
		return nil, nil
	}

	obj, ok := evaluated.(map[string]interface{})
	if !ok {
		return nil, fmt.Errorf("$objectToArray: expected object, got %T", evaluated)
	}

	// Get keys and sort for deterministic output
	keys := make([]string, 0, len(obj))
	for k := range obj {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	result := make([]interface{}, len(keys))
	for i, k := range keys {
		result[i] = map[string]interface{}{
			"k": k,
			"v": obj[k],
		}
	}

	return result, nil
}

func evaluateArrayToObject(args interface{}, doc map[string]interface{}, variables map[string]interface{}) (interface{}, error) {
	evaluated, err := evaluateExpr(args, doc, variables)
	if err != nil {
		return nil, err
	}

	if evaluated == nil {
		return nil, nil
	}

	arr, ok := evaluated.([]interface{})
	if !ok {
		return nil, fmt.Errorf("$arrayToObject: expected array, got %T", evaluated)
	}

	result := make(map[string]interface{})
	for _, item := range arr {
		// Handle { k: ..., v: ... } format
		if itemMap, ok := item.(map[string]interface{}); ok {
			k, okK := itemMap["k"]
			v := itemMap["v"]
			if okK {
				keyStr, ok := k.(string)
				if !ok {
					return nil, fmt.Errorf("$arrayToObject: key must be string, got %T", k)
				}
				result[keyStr] = v
				continue
			}
		}

		// Handle [key, value] format
		if itemArr, ok := item.([]interface{}); ok {
			if len(itemArr) != 2 {
				return nil, fmt.Errorf("$arrayToObject: expected 2-element arrays, got %d elements", len(itemArr))
			}
			keyStr, ok := itemArr[0].(string)
			if !ok {
				return nil, fmt.Errorf("$arrayToObject: key must be string, got %T", itemArr[0])
			}
			result[keyStr] = itemArr[1]
			continue
		}

		return nil, fmt.Errorf("$arrayToObject: expected {k: ..., v: ...} or [key, value] format")
	}

	return result, nil
}

func evaluateMergeObjects(args interface{}, doc map[string]interface{}, variables map[string]interface{}) (interface{}, error) {
	arr, err := evaluateExprToArray(args, doc, variables)
	if err != nil {
		return nil, fmt.Errorf("$mergeObjects: %w", err)
	}

	result := make(map[string]interface{})
	for _, item := range arr {
		if item == nil {
			continue
		}
		obj, ok := item.(map[string]interface{})
		if !ok {
			return nil, fmt.Errorf("$mergeObjects: expected object, got %T", item)
		}
		for k, v := range obj {
			result[k] = v
		}
	}

	return result, nil
}

// ============================================================================
// Helper Functions
// ============================================================================

// evaluateExprToArray evaluates an expression and ensures it returns an array.
func evaluateExprToArray(args interface{}, doc map[string]interface{}, variables map[string]interface{}) ([]interface{}, error) {
	// If args is already an array, evaluate each element
	if arr, ok := args.([]interface{}); ok {
		result := make([]interface{}, len(arr))
		for i, item := range arr {
			val, err := evaluateExpr(item, doc, variables)
			if err != nil {
				return nil, err
			}
			result[i] = val
		}
		return result, nil
	}

	// Otherwise evaluate as a single expression that should return an array
	evaluated, err := evaluateExpr(args, doc, variables)
	if err != nil {
		return nil, err
	}

	if arr, ok := evaluated.([]interface{}); ok {
		return arr, nil
	}

	return nil, fmt.Errorf("expected array, got %T", evaluated)
}

// toNumber converts a value to float64.
func toNumber(value interface{}) (float64, error) {
	switch v := value.(type) {
	case float64:
		return v, nil
	case float32:
		return float64(v), nil
	case int:
		return float64(v), nil
	case int8:
		return float64(v), nil
	case int16:
		return float64(v), nil
	case int32:
		return float64(v), nil
	case int64:
		return float64(v), nil
	case uint:
		return float64(v), nil
	case uint8:
		return float64(v), nil
	case uint16:
		return float64(v), nil
	case uint32:
		return float64(v), nil
	case uint64:
		return float64(v), nil
	case string:
		// Try to parse string as number
		var num float64
		_, err := fmt.Sscanf(v, "%f", &num)
		if err != nil {
			return 0, fmt.Errorf("cannot convert string %q to number", v)
		}
		return num, nil
	case nil:
		return 0, fmt.Errorf("cannot convert nil to number")
	default:
		return 0, fmt.Errorf("cannot convert %T to number", value)
	}
}

// toBool converts a value to boolean.
func toBool(value interface{}) bool {
	if value == nil {
		return false
	}

	switch v := value.(type) {
	case bool:
		return v
	case int, int8, int16, int32, int64:
		return reflect.ValueOf(v).Int() != 0
	case uint, uint8, uint16, uint32, uint64:
		return reflect.ValueOf(v).Uint() != 0
	case float32:
		return v != 0
	case float64:
		return v != 0
	case string:
		return v != ""
	case []interface{}:
		return len(v) > 0
	case map[string]interface{}:
		return len(v) > 0
	default:
		return true
	}
}

// compareValues compares two values and returns -1, 0, or 1.
func compareValues(a, b interface{}) (int, error) {
	// Handle nil values
	if a == nil && b == nil {
		return 0, nil
	}
	if a == nil {
		return -1, nil
	}
	if b == nil {
		return 1, nil
	}

	// Try numeric comparison
	aNum, aErr := toNumber(a)
	bNum, bErr := toNumber(b)
	if aErr == nil && bErr == nil {
		if aNum < bNum {
			return -1, nil
		}
		if aNum > bNum {
			return 1, nil
		}
		return 0, nil
	}

	// Try string comparison
	aStr, aOk := a.(string)
	bStr, bOk := b.(string)
	if aOk && bOk {
		return strings.Compare(aStr, bStr), nil
	}

	// Try bool comparison
	aBool, aOk := a.(bool)
	bBool, bOk := b.(bool)
	if aOk && bOk {
		if aBool == bBool {
			return 0, nil
		}
		if !aBool && bBool {
			return -1, nil
		}
		return 1, nil
	}

	return 0, fmt.Errorf("cannot compare values of types %T and %T", a, b)
}

// copyDoc creates a shallow copy of a document.
func copyDoc(doc map[string]interface{}) map[string]interface{} {
	result := make(map[string]interface{}, len(doc))
	for k, v := range doc {
		result[k] = v
	}
	return result
}
