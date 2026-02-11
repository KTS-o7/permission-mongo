// Package hooks provides pre and post operation hook execution.
package hooks

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/permission-mongo/permission-mongo/pkg/auth"
	"github.com/permission-mongo/permission-mongo/pkg/config"
	"github.com/permission-mongo/permission-mongo/pkg/logging"
	"github.com/permission-mongo/permission-mongo/pkg/store"
	"github.com/permission-mongo/permission-mongo/pkg/version"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

// Common errors returned by the executor.
var (
	ErrValidationFailed = errors.New("validation failed")
	ErrRefNotFound      = errors.New("reference not found")
	ErrHookAborted      = errors.New("hook aborted execution")
	ErrConditionFailed  = errors.New("condition evaluation failed")
	ErrHTTPFailed       = errors.New("HTTP hook failed")
)

// Executor handles hook execution for CRUD operations.
type Executor struct {
	hooks      *config.HooksConfig
	store      store.DataStore
	httpClient *http.Client
}

// NewExecutor creates a new hook executor.
func NewExecutor(hooks *config.HooksConfig, st store.DataStore) *Executor {
	return &Executor{
		hooks: hooks,
		store: st,
		httpClient: &http.Client{
			Timeout: 30 * time.Second,
		},
	}
}

// NewExecutorWithClient creates a new hook executor with a custom HTTP client.
func NewExecutorWithClient(hooks *config.HooksConfig, st store.DataStore, client *http.Client) *Executor {
	return &Executor{
		hooks:      hooks,
		store:      st,
		httpClient: client,
	}
}

// ExecuteOpts contains options for hook execution.
type ExecuteOpts struct {
	Collection string                 // Target collection name
	Event      config.HookType        // Hook event type (pre_create, post_create, etc.)
	Document   map[string]interface{} // Current document ($doc)
	OldDoc     map[string]interface{} // Previous document ($old) - for update/delete
	NewDoc     map[string]interface{} // New document ($new) - for update
	User       *auth.AuthContext      // User context ($user)
	Changes    []version.FieldChange  // Changes ($changes) - for post_update
}

// HookResult contains the result of hook execution.
type HookResult struct {
	Document map[string]interface{} // Modified document (after set_field, transform)
	Errors   []HookError            // Validation errors
	Aborted  bool                   // True if a sync hook failed
}

// HookError represents an error from a hook action.
type HookError struct {
	Action  string `json:"action"`
	Field   string `json:"field,omitempty"`
	Message string `json:"message"`
}

// Error implements the error interface for HookError.
func (e HookError) Error() string {
	if e.Field != "" {
		return fmt.Sprintf("%s: %s - %s", e.Action, e.Field, e.Message)
	}
	return fmt.Sprintf("%s: %s", e.Action, e.Message)
}

// HookContext provides context variables for hook execution.
type HookContext struct {
	Doc     map[string]interface{}
	Old     map[string]interface{}
	New     map[string]interface{}
	User    *auth.AuthContext
	Now     time.Time
	Changes []version.FieldChange
}

// ExecuteHooks runs all hooks for an event.
func (e *Executor) ExecuteHooks(ctx context.Context, opts *ExecuteOpts) (*HookResult, error) {
	if e.hooks == nil || opts == nil {
		return &HookResult{Document: opts.Document}, nil
	}

	collHooks := e.hooks.GetCollectionHooks(opts.Collection)
	if collHooks == nil {
		return &HookResult{Document: opts.Document}, nil
	}

	actions := collHooks.GetHooks(opts.Event)
	if len(actions) == 0 {
		return &HookResult{Document: opts.Document}, nil
	}

	// Create hook context
	hookCtx := &HookContext{
		Doc:     copyMap(opts.Document),
		Old:     opts.OldDoc,
		New:     opts.NewDoc,
		User:    opts.User,
		Now:     time.Now().UTC(),
		Changes: opts.Changes,
	}

	result := &HookResult{
		Document: hookCtx.Doc,
		Errors:   []HookError{},
	}

	// Execute each action in order
	for _, action := range actions {
		// For validate action, the condition IS the validation (not a guard condition)
		// For other actions, check condition/when clause as a guard
		if config.ActionType(action.Action) != config.ActionValidate {
			if action.GetCondition() != "" {
				conditionMet, err := e.evaluateCondition(action.GetCondition(), hookCtx)
				if err != nil {
					// Log condition evaluation error but continue
					logging.Warn("Condition evaluation failed for hook",
						slog.String("condition", action.GetCondition()),
						slog.String("error", err.Error()),
					)
					continue
				}
				if !conditionMet {
					continue
				}
			}
		}

		// Execute the action
		var actionErr error
		switch config.ActionType(action.Action) {
		case config.ActionSetField:
			actionErr = e.executeSetField(hookCtx.Doc, action, hookCtx)

		case config.ActionValidate:
			actionErr = e.executeValidate(hookCtx.Doc, action, hookCtx)

		case config.ActionValidateRef:
			actionErr = e.executeValidateRef(ctx, hookCtx.Doc, action)

		case config.ActionValidateUnique:
			actionErr = e.executeValidateUnique(ctx, hookCtx.Doc, action, opts.Collection)

		case config.ActionTransform:
			actionErr = e.executeTransform(hookCtx.Doc, action)

		case config.ActionHTTP:
			actionErr = e.executeHTTP(ctx, action, hookCtx)
		}

		if actionErr != nil {
			hookError := HookError{
				Action:  action.Action,
				Field:   action.Field,
				Message: actionErr.Error(),
			}

			// For validation errors, use the configured error message
			if errors.Is(actionErr, ErrValidationFailed) || errors.Is(actionErr, ErrRefNotFound) {
				if action.Error != "" {
					hookError.Message = action.Error
				}
			}

			result.Errors = append(result.Errors, hookError)

			// For sync actions that fail, abort execution
			if !action.IsAsync() && (config.ActionType(action.Action) == config.ActionValidate ||
				config.ActionType(action.Action) == config.ActionValidateRef ||
				config.ActionType(action.Action) == config.ActionValidateUnique) {
				result.Aborted = true
				break
			}

			// For HTTP actions, check on_error behavior
			if config.ActionType(action.Action) == config.ActionHTTP && !action.IsAsync() {
				if action.GetOnError() == config.OnErrorFail {
					result.Aborted = true
					break
				}
			}
		}
	}

	result.Document = hookCtx.Doc
	return result, nil
}

// executeSetField sets a field value on the document.
func (e *Executor) executeSetField(doc map[string]interface{}, action *config.HookAction, hookCtx *HookContext) error {
	if action.Field == "" || action.Value == "" {
		return fmt.Errorf("set_field requires field and value")
	}

	// Substitute variables in the value
	value := SubstituteVariables(action.Value, hookCtx)

	// Set the field (supports nested fields with dot notation)
	setNestedField(doc, action.Field, value)

	return nil
}

// executeValidate checks a validation condition.
// The validate action has two modes:
// 1. If only 'when' is specified (no 'condition'), it acts as a guard: if when is true, fail with error
// 2. If 'condition' is specified, it acts as a positive assertion: if condition is false, fail with error
func (e *Executor) executeValidate(doc map[string]interface{}, action *config.HookAction, hookCtx *HookContext) error {
	// Determine which mode we're in
	// If 'condition' field is set, use it as a positive assertion
	// If only 'when' field is set, use it as a guard that fails when true
	condition := action.Condition
	isGuardMode := condition == "" && action.When != ""

	if isGuardMode {
		// Guard mode: if 'when' evaluates to true, fail validation
		guardCondition := action.When
		guardMet, err := e.evaluateCondition(guardCondition, hookCtx)
		if err != nil {
			return fmt.Errorf("guard condition evaluation error: %w", err)
		}
		if guardMet {
			// Guard triggered - fail validation
			return fmt.Errorf("%w: %s", ErrValidationFailed, action.Error)
		}
		// Guard not met - validation passes (skip this check)
		return nil
	}

	// Positive assertion mode: condition must be true for validation to pass
	if condition == "" {
		return fmt.Errorf("validate requires condition")
	}

	valid, err := e.evaluateCondition(condition, hookCtx)
	if err != nil {
		return fmt.Errorf("condition evaluation error: %w", err)
	}

	if !valid {
		return fmt.Errorf("%w: %s", ErrValidationFailed, action.Error)
	}

	return nil
}

// executeValidateRef validates that a referenced document exists.
func (e *Executor) executeValidateRef(ctx context.Context, doc map[string]interface{}, action *config.HookAction) error {
	if action.Field == "" || action.Collection == "" {
		return fmt.Errorf("validate_ref requires field and collection")
	}

	// Get the reference value from the document
	refValue := getNestedField(doc, action.Field)
	if refValue == nil {
		if action.Optional {
			return nil
		}
		return fmt.Errorf("%w: field %s is empty", ErrRefNotFound, action.Field)
	}

	// Convert reference to string
	refID, ok := refValue.(string)
	if !ok {
		return fmt.Errorf("reference field %s is not a string", action.Field)
	}

	// Empty string is treated as null
	if refID == "" {
		if action.Optional {
			return nil
		}
		return fmt.Errorf("%w: field %s is empty", ErrRefNotFound, action.Field)
	}

	// Check if the referenced document exists
	if e.store == nil {
		return fmt.Errorf("store not available for validate_ref")
	}

	// Try to parse as ObjectID first
	var filter bson.M
	if oid, err := primitive.ObjectIDFromHex(refID); err == nil {
		filter = bson.M{"_id": oid}
	} else {
		filter = bson.M{"_id": refID}
	}

	exists, err := e.store.Exists(ctx, action.Collection, filter)
	if err != nil {
		return fmt.Errorf("failed to check reference: %w", err)
	}

	if !exists {
		return fmt.Errorf("%w: %s", ErrRefNotFound, action.Error)
	}

	return nil
}

// executeValidateUnique validates that field values are unique within scope.
func (e *Executor) executeValidateUnique(ctx context.Context, doc map[string]interface{}, action *config.HookAction, collection string) error {
	if len(action.Fields) == 0 {
		return fmt.Errorf("validate_unique requires fields")
	}

	if e.store == nil {
		return fmt.Errorf("store not available for validate_unique")
	}

	// Build filter for uniqueness check
	filter := bson.M{}

	// Add scope fields to filter
	for _, scopeField := range action.Scope {
		val := getNestedField(doc, scopeField)
		if val != nil {
			filter[scopeField] = val
		}
	}

	// Add fields to check for uniqueness
	for _, field := range action.Fields {
		val := getNestedField(doc, field)
		if val != nil {
			filter[field] = val
		}
	}

	// Exclude current document if it has an _id
	if docID := getNestedField(doc, "_id"); docID != nil {
		if idStr, ok := docID.(string); ok {
			if oid, err := primitive.ObjectIDFromHex(idStr); err == nil {
				filter["_id"] = bson.M{"$ne": oid}
			} else {
				filter["_id"] = bson.M{"$ne": docID}
			}
		} else if oid, ok := docID.(primitive.ObjectID); ok {
			filter["_id"] = bson.M{"$ne": oid}
		}
	}

	exists, err := e.store.Exists(ctx, collection, filter)
	if err != nil {
		return fmt.Errorf("failed to check uniqueness: %w", err)
	}

	if exists {
		return fmt.Errorf("%w: %s", ErrValidationFailed, action.Error)
	}

	return nil
}

// executeTransform applies a transformation to a field.
func (e *Executor) executeTransform(doc map[string]interface{}, action *config.HookAction) error {
	if action.Field == "" || action.Transform == "" {
		return fmt.Errorf("transform requires field and transform type")
	}

	// Get the field value
	value := getNestedField(doc, action.Field)
	if value == nil {
		return nil // Nothing to transform
	}

	// Only transform string values
	strValue, ok := value.(string)
	if !ok {
		return nil // Non-string values are not transformed
	}

	// Apply transformation
	var transformed string
	switch config.TransformType(action.Transform) {
	case config.TransformLowercase:
		transformed = strings.ToLower(strValue)
	case config.TransformUppercase:
		transformed = strings.ToUpper(strValue)
	case config.TransformTrim:
		transformed = strings.TrimSpace(strValue)
	case config.TransformTrimLeft:
		transformed = strings.TrimLeft(strValue, " \t\n\r")
	case config.TransformTrimRight:
		transformed = strings.TrimRight(strValue, " \t\n\r")
	default:
		return fmt.Errorf("unknown transform type: %s", action.Transform)
	}

	// Set the transformed value
	setNestedField(doc, action.Field, transformed)

	return nil
}

// executeHTTP makes an HTTP webhook call.
func (e *Executor) executeHTTP(ctx context.Context, action *config.HookAction, hookCtx *HookContext) error {
	if action.IsAsync() {
		// Execute asynchronously
		go func() {
			if err := e.doHTTPRequest(context.Background(), action, hookCtx); err != nil {
				switch action.GetOnError() {
				case config.OnErrorLog:
					logging.Error("Async HTTP hook failed",
						slog.String("url", action.URL),
						slog.String("error", err.Error()),
					)
				case config.OnErrorIgnore:
					// Do nothing
				}
			}
		}()
		return nil
	}

	// Execute synchronously
	return e.doHTTPRequest(ctx, action, hookCtx)
}

// doHTTPRequest performs the actual HTTP request with retries.
func (e *Executor) doHTTPRequest(ctx context.Context, action *config.HookAction, hookCtx *HookContext) error {
	url := action.GetResolvedURL()
	method := strings.ToUpper(action.Method)
	headers := action.GetResolvedHeaders()
	body := action.GetResolvedBody()

	// Substitute variables in URL
	if substituted := SubstituteVariablesInString(url, hookCtx); substituted != nil {
		url = fmt.Sprintf("%v", substituted)
	}

	// Substitute variables in body
	if body != nil {
		body = substituteVariablesInMap(body, hookCtx)
	}

	// Substitute variables in headers
	if headers != nil {
		for k, v := range headers {
			if substituted := SubstituteVariablesInString(v, hookCtx); substituted != nil {
				headers[k] = fmt.Sprintf("%v", substituted)
			}
		}
	}

	timeout := time.Duration(action.GetTimeout()) * time.Millisecond
	retryCount := action.GetRetryCount()

	var lastErr error
	for attempt := 0; attempt <= retryCount; attempt++ {
		if attempt > 0 {
			// Exponential backoff: 100ms, 200ms, 400ms, ...
			backoff := time.Duration(math.Pow(2, float64(attempt-1))*100) * time.Millisecond
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(backoff):
			}
		}

		err := e.doSingleHTTPRequest(ctx, method, url, headers, body, timeout)
		if err == nil {
			return nil
		}
		lastErr = err
	}

	return fmt.Errorf("%w: %v", ErrHTTPFailed, lastErr)
}

// doSingleHTTPRequest performs a single HTTP request.
func (e *Executor) doSingleHTTPRequest(ctx context.Context, method, url string, headers map[string]string, body map[string]interface{}, timeout time.Duration) error {
	// Create request context with timeout
	reqCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	// Prepare request body
	var bodyReader *bytes.Reader
	if body != nil {
		bodyBytes, err := json.Marshal(body)
		if err != nil {
			return fmt.Errorf("failed to marshal request body: %w", err)
		}
		bodyReader = bytes.NewReader(bodyBytes)
	} else {
		bodyReader = bytes.NewReader(nil)
	}

	// Create request
	req, err := http.NewRequestWithContext(reqCtx, method, url, bodyReader)
	if err != nil {
		return fmt.Errorf("failed to create request: %w", err)
	}

	// Set default content type for POST/PUT/PATCH
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	// Set custom headers
	for key, value := range headers {
		req.Header.Set(key, value)
	}

	// Execute request
	resp, err := e.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("request failed: %w", err)
	}
	defer resp.Body.Close()

	// Check response status
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("HTTP %d: %s", resp.StatusCode, resp.Status)
	}

	return nil
}

// evaluateCondition evaluates a condition expression.
func (e *Executor) evaluateCondition(condition string, hookCtx *HookContext) (bool, error) {
	// Simple expression evaluator for common patterns
	// Supports: ==, !=, >, <, >=, <=, &&, ||
	// Also supports: != null, == null, len() > 0

	// First, substitute variables in the condition
	condition = strings.TrimSpace(condition)

	// Handle compound expressions with && and ||
	if strings.Contains(condition, "&&") {
		parts := splitOnOperator(condition, "&&")
		for _, part := range parts {
			result, err := e.evaluateCondition(part, hookCtx)
			if err != nil {
				return false, err
			}
			if !result {
				return false, nil
			}
		}
		return true, nil
	}

	if strings.Contains(condition, "||") {
		parts := splitOnOperator(condition, "||")
		for _, part := range parts {
			result, err := e.evaluateCondition(part, hookCtx)
			if err != nil {
				return false, err
			}
			if result {
				return true, nil
			}
		}
		return false, nil
	}

	// Handle simple comparisons
	return e.evaluateSimpleCondition(condition, hookCtx)
}

// evaluateSimpleCondition evaluates a simple comparison expression.
func (e *Executor) evaluateSimpleCondition(condition string, hookCtx *HookContext) (bool, error) {
	condition = strings.TrimSpace(condition)

	// Pattern: len($var) > 0 or len($var) == 0
	lenPattern := regexp.MustCompile(`len\(([^)]+)\)\s*(==|!=|>|<|>=|<=)\s*(\d+)`)
	if matches := lenPattern.FindStringSubmatch(condition); matches != nil {
		varExpr := matches[1]
		op := matches[2]
		expectedLen, _ := strconv.Atoi(matches[3])

		value := resolveVariable(varExpr, hookCtx)
		actualLen := 0
		if value != nil {
			switch v := value.(type) {
			case string:
				actualLen = len(v)
			case []interface{}:
				actualLen = len(v)
			case map[string]interface{}:
				actualLen = len(v)
			}
		}
		return compareInts(actualLen, op, expectedLen), nil
	}

	// Pattern: $var != null or $var == null
	nullPattern := regexp.MustCompile(`(\$[^\s]+)\s*(==|!=)\s*null`)
	if matches := nullPattern.FindStringSubmatch(condition); matches != nil {
		varExpr := matches[1]
		op := matches[2]
		value := resolveVariable(varExpr, hookCtx)

		isNull := value == nil
		if op == "==" {
			return isNull, nil
		}
		return !isNull, nil
	}

	// Pattern: $var == "value" or $var != "value"
	stringPattern := regexp.MustCompile(`(\$[^\s]+)\s*(==|!=)\s*["']([^"']*)["']`)
	if matches := stringPattern.FindStringSubmatch(condition); matches != nil {
		varExpr := matches[1]
		op := matches[2]
		expected := matches[3]

		value := resolveVariable(varExpr, hookCtx)
		actual := ""
		if value != nil {
			actual = fmt.Sprintf("%v", value)
		}

		if op == "==" {
			return actual == expected, nil
		}
		return actual != expected, nil
	}

	// Pattern: $var > num, $var < num, etc.
	numPattern := regexp.MustCompile(`(\$[^\s]+)\s*(==|!=|>|<|>=|<=)\s*(-?\d+(?:\.\d+)?)`)
	if matches := numPattern.FindStringSubmatch(condition); matches != nil {
		varExpr := matches[1]
		op := matches[2]
		expectedStr := matches[3]

		value := resolveVariable(varExpr, hookCtx)
		actual := toFloat64(value)
		expected, _ := strconv.ParseFloat(expectedStr, 64)

		return compareFloats(actual, op, expected), nil
	}

	// Pattern: $var1 == $var2, $var1 != $var2
	varComparePattern := regexp.MustCompile(`(\$[^\s]+)\s*(==|!=)\s*(\$[^\s]+)`)
	if matches := varComparePattern.FindStringSubmatch(condition); matches != nil {
		varExpr1 := matches[1]
		op := matches[2]
		varExpr2 := matches[3]

		value1 := resolveVariable(varExpr1, hookCtx)
		value2 := resolveVariable(varExpr2, hookCtx)

		equal := fmt.Sprintf("%v", value1) == fmt.Sprintf("%v", value2)
		if op == "==" {
			return equal, nil
		}
		return !equal, nil
	}

	// Pattern: just a variable (truthy check)
	if strings.HasPrefix(condition, "$") {
		value := resolveVariable(condition, hookCtx)
		return isTruthy(value), nil
	}

	// Pattern: boolean literals
	if condition == "true" {
		return true, nil
	}
	if condition == "false" {
		return false, nil
	}

	return false, fmt.Errorf("unable to evaluate condition: %s", condition)
}

// SubstituteVariables substitutes context variables in a value.
func SubstituteVariables(value interface{}, hookCtx *HookContext) interface{} {
	switch v := value.(type) {
	case string:
		return SubstituteVariablesInString(v, hookCtx)
	case map[string]interface{}:
		return substituteVariablesInMap(v, hookCtx)
	case []interface{}:
		return substituteVariablesInSlice(v, hookCtx)
	default:
		return value
	}
}

// SubstituteVariablesInString substitutes context variables in a string value.
func SubstituteVariablesInString(value string, hookCtx *HookContext) interface{} {
	// If the entire value is a single variable reference, return the resolved value directly
	if strings.HasPrefix(value, "$") && !strings.Contains(value, " ") && !strings.Contains(value, "+") {
		// Check for simple variable patterns without operators
		resolved := resolveVariable(value, hookCtx)
		if resolved != nil {
			return resolved
		}
		return value
	}

	// Otherwise, do string interpolation for embedded variables
	result := value
	varPattern := regexp.MustCompile(`\$[a-zA-Z_][a-zA-Z0-9_]*(?:\.[a-zA-Z_][a-zA-Z0-9_]*)*`)
	matches := varPattern.FindAllString(value, -1)

	for _, match := range matches {
		resolved := resolveVariable(match, hookCtx)
		if resolved != nil {
			result = strings.Replace(result, match, fmt.Sprintf("%v", resolved), 1)
		}
	}

	return result
}

// substituteVariablesInMap substitutes variables in all values of a map.
func substituteVariablesInMap(m map[string]interface{}, hookCtx *HookContext) map[string]interface{} {
	result := make(map[string]interface{}, len(m))
	for k, v := range m {
		result[k] = SubstituteVariables(v, hookCtx)
	}
	return result
}

// substituteVariablesInSlice substitutes variables in all elements of a slice.
func substituteVariablesInSlice(s []interface{}, hookCtx *HookContext) []interface{} {
	result := make([]interface{}, len(s))
	for i, v := range s {
		result[i] = SubstituteVariables(v, hookCtx)
	}
	return result
}

// resolveVariable resolves a variable expression like $doc.field, $user.id, $now.
func resolveVariable(expr string, hookCtx *HookContext) interface{} {
	expr = strings.TrimSpace(expr)
	if !strings.HasPrefix(expr, "$") {
		return nil
	}

	// Remove the leading $
	expr = expr[1:]
	parts := strings.Split(expr, ".")

	if len(parts) == 0 {
		return nil
	}

	var root interface{}
	rootName := parts[0]

	switch rootName {
	case "doc":
		root = hookCtx.Doc
	case "old":
		root = hookCtx.Old
	case "new":
		root = hookCtx.New
	case "user":
		root = userToMap(hookCtx.User)
	case "now":
		return hookCtx.Now
	case "changes":
		return changesToSlice(hookCtx.Changes)
	default:
		// Check if it's a direct doc field reference without "doc." prefix
		// e.g., $customer_id instead of $doc.customer_id
		if hookCtx.Doc != nil {
			if val := getNestedField(hookCtx.Doc, expr); val != nil {
				return val
			}
		}
		return nil
	}

	// Navigate nested fields
	if len(parts) == 1 {
		return root
	}

	// Get nested field from root
	if rootMap, ok := root.(map[string]interface{}); ok {
		return getNestedField(rootMap, strings.Join(parts[1:], "."))
	}

	return nil
}

// userToMap converts AuthContext to a map for variable substitution.
func userToMap(user *auth.AuthContext) map[string]interface{} {
	if user == nil {
		return nil
	}
	return map[string]interface{}{
		"id":             user.UserID,
		"user_id":        user.UserID,
		"tenant_id":      user.TenantID,
		"roles":          user.Roles,
		"claims":         user.Claims,
		"subordinates":   user.Subordinates,
		"direct_reports": user.DirectReports,
		"ancestors":      user.Ancestors,
	}
}

// changesToSlice converts FieldChange slice to interface slice.
func changesToSlice(changes []version.FieldChange) []interface{} {
	if changes == nil {
		return nil
	}
	result := make([]interface{}, len(changes))
	for i, c := range changes {
		result[i] = map[string]interface{}{
			"field": c.Field,
			"op":    c.Op,
			"from":  c.From,
			"to":    c.To,
		}
	}
	return result
}

// getNestedField retrieves a nested field value using dot notation.
func getNestedField(doc map[string]interface{}, path string) interface{} {
	if doc == nil || path == "" {
		return nil
	}

	parts := strings.Split(path, ".")
	current := interface{}(doc)

	for _, part := range parts {
		switch v := current.(type) {
		case map[string]interface{}:
			current = v[part]
		case primitive.M:
			current = v[part]
		default:
			return nil
		}
		if current == nil {
			return nil
		}
	}

	return current
}

// setNestedField sets a nested field value using dot notation.
func setNestedField(doc map[string]interface{}, path string, value interface{}) {
	if doc == nil || path == "" {
		return
	}

	parts := strings.Split(path, ".")
	current := doc

	for i := 0; i < len(parts)-1; i++ {
		part := parts[i]
		next, ok := current[part].(map[string]interface{})
		if !ok {
			// Create intermediate map
			next = make(map[string]interface{})
			current[part] = next
		}
		current = next
	}

	current[parts[len(parts)-1]] = value
}

// copyMap creates a shallow copy of a map.
func copyMap(m map[string]interface{}) map[string]interface{} {
	if m == nil {
		return nil
	}
	result := make(map[string]interface{}, len(m))
	for k, v := range m {
		result[k] = v
	}
	return result
}

// splitOnOperator splits a condition string on an operator, handling parentheses.
func splitOnOperator(condition, op string) []string {
	var parts []string
	depth := 0
	start := 0

	for i := 0; i < len(condition); i++ {
		switch condition[i] {
		case '(':
			depth++
		case ')':
			depth--
		default:
			if depth == 0 && strings.HasPrefix(condition[i:], op) {
				part := strings.TrimSpace(condition[start:i])
				if part != "" {
					parts = append(parts, part)
				}
				start = i + len(op)
				i += len(op) - 1
			}
		}
	}

	// Add the last part
	if start < len(condition) {
		part := strings.TrimSpace(condition[start:])
		if part != "" {
			parts = append(parts, part)
		}
	}

	return parts
}

// compareInts compares two integers with the given operator.
func compareInts(a int, op string, b int) bool {
	switch op {
	case "==":
		return a == b
	case "!=":
		return a != b
	case ">":
		return a > b
	case "<":
		return a < b
	case ">=":
		return a >= b
	case "<=":
		return a <= b
	default:
		return false
	}
}

// compareFloats compares two floats with the given operator.
func compareFloats(a float64, op string, b float64) bool {
	switch op {
	case "==":
		return a == b
	case "!=":
		return a != b
	case ">":
		return a > b
	case "<":
		return a < b
	case ">=":
		return a >= b
	case "<=":
		return a <= b
	default:
		return false
	}
}

// toFloat64 converts a value to float64.
func toFloat64(v interface{}) float64 {
	switch val := v.(type) {
	case float64:
		return val
	case float32:
		return float64(val)
	case int:
		return float64(val)
	case int32:
		return float64(val)
	case int64:
		return float64(val)
	case string:
		f, _ := strconv.ParseFloat(val, 64)
		return f
	default:
		return 0
	}
}

// isTruthy checks if a value is truthy (non-nil, non-empty, non-zero).
func isTruthy(v interface{}) bool {
	if v == nil {
		return false
	}
	switch val := v.(type) {
	case bool:
		return val
	case string:
		return val != ""
	case int:
		return val != 0
	case int32:
		return val != 0
	case int64:
		return val != 0
	case float32:
		return val != 0
	case float64:
		return val != 0
	case []interface{}:
		return len(val) > 0
	case map[string]interface{}:
		return len(val) > 0
	default:
		return true
	}
}
