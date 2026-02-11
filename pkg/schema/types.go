// Package schema provides type definitions for Permission Mongo.
package schema

import (
	"encoding/json"
	"fmt"
)

// ============================================================================
// Field Types (from spec section 4.2)
// ============================================================================

// FieldType represents the data type of a schema field.
type FieldType string

const (
	TypeString   FieldType = "string"
	TypeNumber   FieldType = "number"
	TypeInteger  FieldType = "integer"
	TypeBoolean  FieldType = "boolean"
	TypeDate     FieldType = "date"
	TypeObjectId FieldType = "objectId"
	TypeUUID     FieldType = "uuid"
	TypeArray    FieldType = "array"
	TypeObject   FieldType = "object"
	TypeAny      FieldType = "any"
)

// validFieldTypes contains all valid field type values for validation.
var validFieldTypes = map[FieldType]struct{}{
	TypeString:   {},
	TypeNumber:   {},
	TypeInteger:  {},
	TypeBoolean:  {},
	TypeDate:     {},
	TypeObjectId: {},
	TypeUUID:     {},
	TypeArray:    {},
	TypeObject:   {},
	TypeAny:      {},
}

// String returns the string representation of the FieldType.
func (f FieldType) String() string {
	return string(f)
}

// IsValid checks if the FieldType is a valid type.
func (f FieldType) IsValid() bool {
	_, ok := validFieldTypes[f]
	return ok
}

// AllFieldTypes returns all valid field types.
func AllFieldTypes() []FieldType {
	return []FieldType{
		TypeString, TypeNumber, TypeInteger, TypeBoolean,
		TypeDate, TypeObjectId, TypeUUID, TypeArray, TypeObject, TypeAny,
	}
}

// ============================================================================
// Action Types (from spec section 5.2)
// ============================================================================

// Action represents a CRUD operation type.
type Action string

const (
	ActionCreate    Action = "create"
	ActionRead      Action = "read"
	ActionUpdate    Action = "update"
	ActionDelete    Action = "delete"
	ActionRestore   Action = "restore"
	ActionAggregate Action = "aggregate"
)

// validActions contains all valid action values for validation.
var validActions = map[Action]struct{}{
	ActionCreate:    {},
	ActionRead:      {},
	ActionUpdate:    {},
	ActionDelete:    {},
	ActionRestore:   {},
	ActionAggregate: {},
}

// String returns the string representation of the Action.
func (a Action) String() string {
	return string(a)
}

// IsValid checks if the Action is a valid action type.
func (a Action) IsValid() bool {
	_, ok := validActions[a]
	return ok
}

// AllActions returns all valid actions.
func AllActions() []Action {
	return []Action{
		ActionCreate, ActionRead, ActionUpdate, ActionDelete,
		ActionRestore, ActionAggregate,
	}
}

// IsMutating returns true if the action modifies data.
func (a Action) IsMutating() bool {
	switch a {
	case ActionCreate, ActionUpdate, ActionDelete, ActionRestore:
		return true
	default:
		return false
	}
}

// ============================================================================
// Mask Types (for field masking)
// ============================================================================

// MaskType represents the type of masking to apply to sensitive fields.
type MaskType string

const (
	MaskEmail   MaskType = "email"   // j***@example.com
	MaskPhone   MaskType = "phone"   // +1-***-***-1234
	MaskPartial MaskType = "partial" // First 4, last 4
)

// validMaskTypes contains all valid mask type values for validation.
var validMaskTypes = map[MaskType]struct{}{
	MaskEmail:   {},
	MaskPhone:   {},
	MaskPartial: {},
}

// String returns the string representation of the MaskType.
func (m MaskType) String() string {
	return string(m)
}

// IsValid checks if the MaskType is a valid mask type.
func (m MaskType) IsValid() bool {
	_, ok := validMaskTypes[m]
	return ok
}

// AllMaskTypes returns all valid mask types.
func AllMaskTypes() []MaskType {
	return []MaskType{MaskEmail, MaskPhone, MaskPartial}
}

// ============================================================================
// Versioning Mode
// ============================================================================

// VersioningMode represents the mode of document versioning.
type VersioningMode string

const (
	VersioningModeFull VersioningMode = "full" // Store full document snapshots
	VersioningModeDiff VersioningMode = "diff" // Store only diffs between versions
)

// validVersioningModes contains all valid versioning mode values for validation.
var validVersioningModes = map[VersioningMode]struct{}{
	VersioningModeFull: {},
	VersioningModeDiff: {},
}

// String returns the string representation of the VersioningMode.
func (v VersioningMode) String() string {
	return string(v)
}

// IsValid checks if the VersioningMode is a valid mode.
func (v VersioningMode) IsValid() bool {
	_, ok := validVersioningModes[v]
	return ok
}

// AllVersioningModes returns all valid versioning modes.
func AllVersioningModes() []VersioningMode {
	return []VersioningMode{VersioningModeFull, VersioningModeDiff}
}

// ============================================================================
// Hook Event Types
// ============================================================================

// HookEventType represents the type of hook event trigger.
type HookEventType string

const (
	HookPreCreate  HookEventType = "pre_create"
	HookPostCreate HookEventType = "post_create"
	HookPreUpdate  HookEventType = "pre_update"
	HookPostUpdate HookEventType = "post_update"
	HookPreDelete  HookEventType = "pre_delete"
	HookPostDelete HookEventType = "post_delete"
)

// validHookEventTypes contains all valid hook event type values for validation.
var validHookEventTypes = map[HookEventType]struct{}{
	HookPreCreate:  {},
	HookPostCreate: {},
	HookPreUpdate:  {},
	HookPostUpdate: {},
	HookPreDelete:  {},
	HookPostDelete: {},
}

// String returns the string representation of the HookEventType.
func (h HookEventType) String() string {
	return string(h)
}

// IsValid checks if the HookEventType is a valid event type.
func (h HookEventType) IsValid() bool {
	_, ok := validHookEventTypes[h]
	return ok
}

// AllHookEventTypes returns all valid hook event types.
func AllHookEventTypes() []HookEventType {
	return []HookEventType{
		HookPreCreate, HookPostCreate,
		HookPreUpdate, HookPostUpdate,
		HookPreDelete, HookPostDelete,
	}
}

// IsPre returns true if this is a pre-operation hook.
func (h HookEventType) IsPre() bool {
	switch h {
	case HookPreCreate, HookPreUpdate, HookPreDelete:
		return true
	default:
		return false
	}
}

// IsPost returns true if this is a post-operation hook.
func (h HookEventType) IsPost() bool {
	return !h.IsPre()
}

// ============================================================================
// Hook Action Types
// ============================================================================

// HookActionType represents the type of action a hook can perform.
type HookActionType string

const (
	HookActionSetField    HookActionType = "set_field"
	HookActionValidate    HookActionType = "validate"
	HookActionValidateRef HookActionType = "validate_ref"
	HookActionTransform   HookActionType = "transform"
	HookActionHTTP        HookActionType = "http"
)

// validHookActionTypes contains all valid hook action type values for validation.
var validHookActionTypes = map[HookActionType]struct{}{
	HookActionSetField:    {},
	HookActionValidate:    {},
	HookActionValidateRef: {},
	HookActionTransform:   {},
	HookActionHTTP:        {},
}

// String returns the string representation of the HookActionType.
func (h HookActionType) String() string {
	return string(h)
}

// IsValid checks if the HookActionType is a valid action type.
func (h HookActionType) IsValid() bool {
	_, ok := validHookActionTypes[h]
	return ok
}

// AllHookActionTypes returns all valid hook action types.
func AllHookActionTypes() []HookActionType {
	return []HookActionType{
		HookActionSetField, HookActionValidate,
		HookActionValidateRef, HookActionTransform, HookActionHTTP,
	}
}

// ============================================================================
// Transform Types
// ============================================================================

// TransformType represents the type of data transformation.
type TransformType string

const (
	TransformLowercase TransformType = "lowercase"
	TransformUppercase TransformType = "uppercase"
	TransformTrim      TransformType = "trim"
)

// validTransformTypes contains all valid transform type values for validation.
var validTransformTypes = map[TransformType]struct{}{
	TransformLowercase: {},
	TransformUppercase: {},
	TransformTrim:      {},
}

// String returns the string representation of the TransformType.
func (t TransformType) String() string {
	return string(t)
}

// IsValid checks if the TransformType is a valid transform type.
func (t TransformType) IsValid() bool {
	_, ok := validTransformTypes[t]
	return ok
}

// AllTransformTypes returns all valid transform types.
func AllTransformTypes() []TransformType {
	return []TransformType{TransformLowercase, TransformUppercase, TransformTrim}
}

// ============================================================================
// Error Types
// ============================================================================

// ErrorCode represents a standardized API error code.
type ErrorCode string

const (
	ErrUnauthorized    ErrorCode = "UNAUTHORIZED"
	ErrForbidden       ErrorCode = "FORBIDDEN"
	ErrNotFound        ErrorCode = "NOT_FOUND"
	ErrValidation      ErrorCode = "VALIDATION_ERROR"
	ErrVersionNotFound ErrorCode = "VERSION_NOT_FOUND"
	ErrInternalError   ErrorCode = "INTERNAL_ERROR"
	ErrConflict        ErrorCode = "CONFLICT"
	ErrRateLimited     ErrorCode = "RATE_LIMITED"
	ErrBadRequest      ErrorCode = "BAD_REQUEST"
)

// validErrorCodes contains all valid error code values for validation.
var validErrorCodes = map[ErrorCode]struct{}{
	ErrUnauthorized:    {},
	ErrForbidden:       {},
	ErrNotFound:        {},
	ErrValidation:      {},
	ErrVersionNotFound: {},
	ErrInternalError:   {},
	ErrConflict:        {},
	ErrRateLimited:     {},
	ErrBadRequest:      {},
}

// String returns the string representation of the ErrorCode.
func (e ErrorCode) String() string {
	return string(e)
}

// IsValid checks if the ErrorCode is a valid error code.
func (e ErrorCode) IsValid() bool {
	_, ok := validErrorCodes[e]
	return ok
}

// AllErrorCodes returns all valid error codes.
func AllErrorCodes() []ErrorCode {
	return []ErrorCode{
		ErrUnauthorized, ErrForbidden, ErrNotFound, ErrValidation,
		ErrVersionNotFound, ErrInternalError, ErrConflict,
		ErrRateLimited, ErrBadRequest,
	}
}

// HTTPStatus returns the corresponding HTTP status code.
func (e ErrorCode) HTTPStatus() int {
	switch e {
	case ErrUnauthorized:
		return 401
	case ErrForbidden:
		return 403
	case ErrNotFound, ErrVersionNotFound:
		return 404
	case ErrValidation, ErrBadRequest:
		return 400
	case ErrConflict:
		return 409
	case ErrRateLimited:
		return 429
	default:
		return 500
	}
}

// APIError represents a standardized API error response.
type APIError struct {
	Code    ErrorCode              `json:"code"`
	Message string                 `json:"message"`
	Details map[string]interface{} `json:"details,omitempty"`
}

// Error implements the error interface for APIError.
func (e *APIError) Error() string {
	if e.Details != nil && len(e.Details) > 0 {
		return fmt.Sprintf("%s: %s (details: %v)", e.Code, e.Message, e.Details)
	}
	return fmt.Sprintf("%s: %s", e.Code, e.Message)
}

// NewAPIError creates a new APIError with the given code and message.
func NewAPIError(code ErrorCode, message string) *APIError {
	return &APIError{
		Code:    code,
		Message: message,
	}
}

// NewAPIErrorWithDetails creates a new APIError with details.
func NewAPIErrorWithDetails(code ErrorCode, message string, details map[string]interface{}) *APIError {
	return &APIError{
		Code:    code,
		Message: message,
		Details: details,
	}
}

// WithDetails adds details to an existing APIError and returns it.
func (e *APIError) WithDetails(details map[string]interface{}) *APIError {
	e.Details = details
	return e
}

// WithDetail adds a single detail key-value pair to the error.
func (e *APIError) WithDetail(key string, value interface{}) *APIError {
	if e.Details == nil {
		e.Details = make(map[string]interface{})
	}
	e.Details[key] = value
	return e
}

// HTTPStatus returns the HTTP status code for this error.
func (e *APIError) HTTPStatus() int {
	return e.Code.HTTPStatus()
}

// MarshalJSON implements json.Marshaler for APIError.
func (e *APIError) MarshalJSON() ([]byte, error) {
	type Alias APIError
	return json.Marshal((*Alias)(e))
}

// ============================================================================
// Auth Context
// ============================================================================

// AuthContext holds authentication and authorization context for a request.
type AuthContext struct {
	UserID        string                 `json:"user_id"`
	TenantID      string                 `json:"tenant_id,omitempty"`
	Roles         []string               `json:"roles"`
	Subordinates  []string               `json:"subordinates,omitempty"` // Loaded from hierarchy
	DirectReports []string               `json:"direct_reports,omitempty"`
	Ancestors     []string               `json:"ancestors,omitempty"`
	Claims        map[string]interface{} `json:"claims,omitempty"` // Additional JWT claims
}

// HasRole checks if the auth context has a specific role.
func (a *AuthContext) HasRole(role string) bool {
	for _, r := range a.Roles {
		if r == role {
			return true
		}
	}
	return false
}

// HasAnyRole checks if the auth context has any of the specified roles.
func (a *AuthContext) HasAnyRole(roles ...string) bool {
	for _, role := range roles {
		if a.HasRole(role) {
			return true
		}
	}
	return false
}

// HasAllRoles checks if the auth context has all of the specified roles.
func (a *AuthContext) HasAllRoles(roles ...string) bool {
	for _, role := range roles {
		if !a.HasRole(role) {
			return false
		}
	}
	return true
}

// IsSubordinate checks if the given user ID is a subordinate.
func (a *AuthContext) IsSubordinate(userID string) bool {
	for _, sub := range a.Subordinates {
		if sub == userID {
			return true
		}
	}
	return false
}

// IsDirectReport checks if the given user ID is a direct report.
func (a *AuthContext) IsDirectReport(userID string) bool {
	for _, dr := range a.DirectReports {
		if dr == userID {
			return true
		}
	}
	return false
}

// IsAncestor checks if the given user ID is an ancestor.
func (a *AuthContext) IsAncestor(userID string) bool {
	for _, anc := range a.Ancestors {
		if anc == userID {
			return true
		}
	}
	return false
}

// GetClaim retrieves a claim value by key.
func (a *AuthContext) GetClaim(key string) (interface{}, bool) {
	if a.Claims == nil {
		return nil, false
	}
	val, ok := a.Claims[key]
	return val, ok
}

// GetClaimString retrieves a claim as a string.
func (a *AuthContext) GetClaimString(key string) (string, bool) {
	val, ok := a.GetClaim(key)
	if !ok {
		return "", false
	}
	str, ok := val.(string)
	return str, ok
}

// IsAuthenticated checks if the context represents an authenticated user.
func (a *AuthContext) IsAuthenticated() bool {
	return a != nil && a.UserID != ""
}

// ============================================================================
// Pagination
// ============================================================================

// PaginationRequest represents pagination parameters for list requests.
type PaginationRequest struct {
	Cursor string      `json:"cursor,omitempty"`
	Limit  int         `json:"limit,omitempty"`
	Sort   []SortField `json:"sort,omitempty"`
}

// SortField represents a field to sort by.
type SortField struct {
	Field string `json:"field"`
	Order int    `json:"order"` // 1 = asc, -1 = desc
}

// PaginationResponse represents pagination metadata in responses.
type PaginationResponse struct {
	Cursor  string `json:"cursor,omitempty"`
	HasMore bool   `json:"has_more"`
	Total   int64  `json:"total,omitempty"`
}

// DefaultLimit is the default number of items per page.
const DefaultLimit = 20

// MaxLimit is the maximum allowed items per page.
const MaxLimit = 100

// Validate validates the pagination request and applies defaults.
func (p *PaginationRequest) Validate() error {
	if p.Limit <= 0 {
		p.Limit = DefaultLimit
	}
	if p.Limit > MaxLimit {
		return NewAPIError(ErrValidation, fmt.Sprintf("limit exceeds maximum of %d", MaxLimit))
	}
	for _, sort := range p.Sort {
		if sort.Field == "" {
			return NewAPIError(ErrValidation, "sort field cannot be empty")
		}
		if sort.Order != 1 && sort.Order != -1 {
			return NewAPIError(ErrValidation, "sort order must be 1 (asc) or -1 (desc)")
		}
	}
	return nil
}

// NewPaginationRequest creates a new pagination request with defaults.
func NewPaginationRequest() *PaginationRequest {
	return &PaginationRequest{
		Limit: DefaultLimit,
	}
}

// WithLimit sets the limit and returns the request for chaining.
func (p *PaginationRequest) WithLimit(limit int) *PaginationRequest {
	p.Limit = limit
	return p
}

// WithCursor sets the cursor and returns the request for chaining.
func (p *PaginationRequest) WithCursor(cursor string) *PaginationRequest {
	p.Cursor = cursor
	return p
}

// WithSort adds a sort field and returns the request for chaining.
func (p *PaginationRequest) WithSort(field string, order int) *PaginationRequest {
	p.Sort = append(p.Sort, SortField{Field: field, Order: order})
	return p
}

// SortAsc is a constant for ascending sort order.
const SortAsc = 1

// SortDesc is a constant for descending sort order.
const SortDesc = -1

// IsAscending returns true if the sort order is ascending.
func (s *SortField) IsAscending() bool {
	return s.Order == SortAsc
}

// IsDescending returns true if the sort order is descending.
func (s *SortField) IsDescending() bool {
	return s.Order == SortDesc
}
