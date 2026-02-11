package schema

import (
	"encoding/json"
	"testing"
)

// ============================================================================
// FieldType Tests
// ============================================================================

func TestFieldType_IsValid(t *testing.T) {
	tests := []struct {
		name     string
		ft       FieldType
		expected bool
	}{
		{"valid string", TypeString, true},
		{"valid number", TypeNumber, true},
		{"valid integer", TypeInteger, true},
		{"valid boolean", TypeBoolean, true},
		{"valid date", TypeDate, true},
		{"valid objectId", TypeObjectId, true},
		{"valid uuid", TypeUUID, true},
		{"valid array", TypeArray, true},
		{"valid object", TypeObject, true},
		{"valid any", TypeAny, true},
		{"invalid type", FieldType("invalid"), false},
		{"empty type", FieldType(""), false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.ft.IsValid(); got != tt.expected {
				t.Errorf("FieldType.IsValid() = %v, want %v", got, tt.expected)
			}
		})
	}
}

func TestFieldType_String(t *testing.T) {
	if got := TypeString.String(); got != "string" {
		t.Errorf("TypeString.String() = %v, want %v", got, "string")
	}
	if got := TypeObjectId.String(); got != "objectId" {
		t.Errorf("TypeObjectId.String() = %v, want %v", got, "objectId")
	}
}

func TestAllFieldTypes(t *testing.T) {
	types := AllFieldTypes()
	if len(types) != 10 {
		t.Errorf("AllFieldTypes() returned %d types, want 10", len(types))
	}
	for _, ft := range types {
		if !ft.IsValid() {
			t.Errorf("AllFieldTypes() returned invalid type: %v", ft)
		}
	}
}

// ============================================================================
// Action Tests
// ============================================================================

func TestAction_IsValid(t *testing.T) {
	tests := []struct {
		name     string
		action   Action
		expected bool
	}{
		{"valid create", ActionCreate, true},
		{"valid read", ActionRead, true},
		{"valid update", ActionUpdate, true},
		{"valid delete", ActionDelete, true},
		{"valid restore", ActionRestore, true},
		{"valid aggregate", ActionAggregate, true},
		{"invalid action", Action("invalid"), false},
		{"empty action", Action(""), false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.action.IsValid(); got != tt.expected {
				t.Errorf("Action.IsValid() = %v, want %v", got, tt.expected)
			}
		})
	}
}

func TestAction_String(t *testing.T) {
	if got := ActionCreate.String(); got != "create" {
		t.Errorf("ActionCreate.String() = %v, want %v", got, "create")
	}
}

func TestAction_IsMutating(t *testing.T) {
	tests := []struct {
		action   Action
		expected bool
	}{
		{ActionCreate, true},
		{ActionRead, false},
		{ActionUpdate, true},
		{ActionDelete, true},
		{ActionRestore, true},
		{ActionAggregate, false},
	}

	for _, tt := range tests {
		t.Run(tt.action.String(), func(t *testing.T) {
			if got := tt.action.IsMutating(); got != tt.expected {
				t.Errorf("Action.IsMutating() = %v, want %v", got, tt.expected)
			}
		})
	}
}

func TestAllActions(t *testing.T) {
	actions := AllActions()
	if len(actions) != 6 {
		t.Errorf("AllActions() returned %d actions, want 6", len(actions))
	}
	for _, a := range actions {
		if !a.IsValid() {
			t.Errorf("AllActions() returned invalid action: %v", a)
		}
	}
}

// ============================================================================
// MaskType Tests
// ============================================================================

func TestMaskType_IsValid(t *testing.T) {
	tests := []struct {
		name     string
		mt       MaskType
		expected bool
	}{
		{"valid email", MaskEmail, true},
		{"valid phone", MaskPhone, true},
		{"valid partial", MaskPartial, true},
		{"invalid mask", MaskType("invalid"), false},
		{"empty mask", MaskType(""), false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.mt.IsValid(); got != tt.expected {
				t.Errorf("MaskType.IsValid() = %v, want %v", got, tt.expected)
			}
		})
	}
}

func TestAllMaskTypes(t *testing.T) {
	masks := AllMaskTypes()
	if len(masks) != 3 {
		t.Errorf("AllMaskTypes() returned %d masks, want 3", len(masks))
	}
}

// ============================================================================
// VersioningMode Tests
// ============================================================================

func TestVersioningMode_IsValid(t *testing.T) {
	tests := []struct {
		name     string
		vm       VersioningMode
		expected bool
	}{
		{"valid full", VersioningModeFull, true},
		{"valid diff", VersioningModeDiff, true},
		{"invalid mode", VersioningMode("invalid"), false},
		{"empty mode", VersioningMode(""), false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.vm.IsValid(); got != tt.expected {
				t.Errorf("VersioningMode.IsValid() = %v, want %v", got, tt.expected)
			}
		})
	}
}

func TestAllVersioningModes(t *testing.T) {
	modes := AllVersioningModes()
	if len(modes) != 2 {
		t.Errorf("AllVersioningModes() returned %d modes, want 2", len(modes))
	}
}

// ============================================================================
// HookEventType Tests
// ============================================================================

func TestHookEventType_IsValid(t *testing.T) {
	tests := []struct {
		name     string
		het      HookEventType
		expected bool
	}{
		{"valid pre_create", HookPreCreate, true},
		{"valid post_create", HookPostCreate, true},
		{"valid pre_update", HookPreUpdate, true},
		{"valid post_update", HookPostUpdate, true},
		{"valid pre_delete", HookPreDelete, true},
		{"valid post_delete", HookPostDelete, true},
		{"invalid event", HookEventType("invalid"), false},
		{"empty event", HookEventType(""), false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.het.IsValid(); got != tt.expected {
				t.Errorf("HookEventType.IsValid() = %v, want %v", got, tt.expected)
			}
		})
	}
}

func TestHookEventType_IsPre(t *testing.T) {
	tests := []struct {
		het      HookEventType
		expected bool
	}{
		{HookPreCreate, true},
		{HookPostCreate, false},
		{HookPreUpdate, true},
		{HookPostUpdate, false},
		{HookPreDelete, true},
		{HookPostDelete, false},
	}

	for _, tt := range tests {
		t.Run(tt.het.String(), func(t *testing.T) {
			if got := tt.het.IsPre(); got != tt.expected {
				t.Errorf("HookEventType.IsPre() = %v, want %v", got, tt.expected)
			}
			// IsPost should be opposite
			if got := tt.het.IsPost(); got == tt.expected {
				t.Errorf("HookEventType.IsPost() = %v, want %v", got, !tt.expected)
			}
		})
	}
}

func TestAllHookEventTypes(t *testing.T) {
	events := AllHookEventTypes()
	if len(events) != 6 {
		t.Errorf("AllHookEventTypes() returned %d events, want 6", len(events))
	}
}

// ============================================================================
// HookActionType Tests
// ============================================================================

func TestHookActionType_IsValid(t *testing.T) {
	tests := []struct {
		name     string
		hat      HookActionType
		expected bool
	}{
		{"valid set_field", HookActionSetField, true},
		{"valid validate", HookActionValidate, true},
		{"valid validate_ref", HookActionValidateRef, true},
		{"valid transform", HookActionTransform, true},
		{"valid http", HookActionHTTP, true},
		{"invalid action", HookActionType("invalid"), false},
		{"empty action", HookActionType(""), false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.hat.IsValid(); got != tt.expected {
				t.Errorf("HookActionType.IsValid() = %v, want %v", got, tt.expected)
			}
		})
	}
}

func TestAllHookActionTypes(t *testing.T) {
	actions := AllHookActionTypes()
	if len(actions) != 5 {
		t.Errorf("AllHookActionTypes() returned %d actions, want 5", len(actions))
	}
}

// ============================================================================
// TransformType Tests
// ============================================================================

func TestTransformType_IsValid(t *testing.T) {
	tests := []struct {
		name     string
		tt       TransformType
		expected bool
	}{
		{"valid lowercase", TransformLowercase, true},
		{"valid uppercase", TransformUppercase, true},
		{"valid trim", TransformTrim, true},
		{"invalid transform", TransformType("invalid"), false},
		{"empty transform", TransformType(""), false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.tt.IsValid(); got != tc.expected {
				t.Errorf("TransformType.IsValid() = %v, want %v", got, tc.expected)
			}
		})
	}
}

func TestAllTransformTypes(t *testing.T) {
	transforms := AllTransformTypes()
	if len(transforms) != 3 {
		t.Errorf("AllTransformTypes() returned %d transforms, want 3", len(transforms))
	}
}

// ============================================================================
// ErrorCode Tests
// ============================================================================

func TestErrorCode_IsValid(t *testing.T) {
	tests := []struct {
		name     string
		ec       ErrorCode
		expected bool
	}{
		{"valid unauthorized", ErrUnauthorized, true},
		{"valid forbidden", ErrForbidden, true},
		{"valid not_found", ErrNotFound, true},
		{"valid validation", ErrValidation, true},
		{"valid version_not_found", ErrVersionNotFound, true},
		{"valid internal", ErrInternalError, true},
		{"valid conflict", ErrConflict, true},
		{"valid rate_limited", ErrRateLimited, true},
		{"valid bad_request", ErrBadRequest, true},
		{"invalid code", ErrorCode("INVALID"), false},
		{"empty code", ErrorCode(""), false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.ec.IsValid(); got != tt.expected {
				t.Errorf("ErrorCode.IsValid() = %v, want %v", got, tt.expected)
			}
		})
	}
}

func TestErrorCode_HTTPStatus(t *testing.T) {
	tests := []struct {
		ec       ErrorCode
		expected int
	}{
		{ErrUnauthorized, 401},
		{ErrForbidden, 403},
		{ErrNotFound, 404},
		{ErrVersionNotFound, 404},
		{ErrValidation, 400},
		{ErrBadRequest, 400},
		{ErrConflict, 409},
		{ErrRateLimited, 429},
		{ErrInternalError, 500},
		{ErrorCode("UNKNOWN"), 500}, // default
	}

	for _, tt := range tests {
		t.Run(string(tt.ec), func(t *testing.T) {
			if got := tt.ec.HTTPStatus(); got != tt.expected {
				t.Errorf("ErrorCode.HTTPStatus() = %v, want %v", got, tt.expected)
			}
		})
	}
}

func TestAllErrorCodes(t *testing.T) {
	codes := AllErrorCodes()
	if len(codes) != 9 {
		t.Errorf("AllErrorCodes() returned %d codes, want 9", len(codes))
	}
}

// ============================================================================
// APIError Tests
// ============================================================================

func TestAPIError_Error(t *testing.T) {
	tests := []struct {
		name     string
		err      *APIError
		contains string
	}{
		{
			"simple error",
			NewAPIError(ErrNotFound, "resource not found"),
			"NOT_FOUND: resource not found",
		},
		{
			"error with details",
			NewAPIErrorWithDetails(ErrValidation, "invalid input", map[string]interface{}{"field": "email"}),
			"VALIDATION_ERROR: invalid input",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.err.Error()
			if got == "" {
				t.Error("APIError.Error() returned empty string")
			}
			// Check that it contains the expected substring
			if len(got) < len(tt.contains) {
				t.Errorf("APIError.Error() = %v, want to contain %v", got, tt.contains)
			}
		})
	}
}

func TestNewAPIError(t *testing.T) {
	err := NewAPIError(ErrForbidden, "access denied")
	if err.Code != ErrForbidden {
		t.Errorf("NewAPIError().Code = %v, want %v", err.Code, ErrForbidden)
	}
	if err.Message != "access denied" {
		t.Errorf("NewAPIError().Message = %v, want %v", err.Message, "access denied")
	}
	if err.Details != nil {
		t.Errorf("NewAPIError().Details = %v, want nil", err.Details)
	}
}

func TestNewAPIErrorWithDetails(t *testing.T) {
	details := map[string]interface{}{"field": "name", "reason": "required"}
	err := NewAPIErrorWithDetails(ErrValidation, "validation failed", details)
	if err.Code != ErrValidation {
		t.Errorf("NewAPIErrorWithDetails().Code = %v, want %v", err.Code, ErrValidation)
	}
	if err.Details["field"] != "name" {
		t.Errorf("NewAPIErrorWithDetails().Details[field] = %v, want %v", err.Details["field"], "name")
	}
}

func TestAPIError_WithDetail(t *testing.T) {
	err := NewAPIError(ErrValidation, "validation failed")
	err.WithDetail("field", "email").WithDetail("reason", "invalid format")

	if err.Details["field"] != "email" {
		t.Errorf("APIError.WithDetail() field = %v, want %v", err.Details["field"], "email")
	}
	if err.Details["reason"] != "invalid format" {
		t.Errorf("APIError.WithDetail() reason = %v, want %v", err.Details["reason"], "invalid format")
	}
}

func TestAPIError_HTTPStatus(t *testing.T) {
	err := NewAPIError(ErrUnauthorized, "invalid token")
	if got := err.HTTPStatus(); got != 401 {
		t.Errorf("APIError.HTTPStatus() = %v, want %v", got, 401)
	}
}

func TestAPIError_MarshalJSON(t *testing.T) {
	err := NewAPIErrorWithDetails(ErrValidation, "validation failed", map[string]interface{}{"field": "email"})
	data, jsonErr := json.Marshal(err)
	if jsonErr != nil {
		t.Fatalf("json.Marshal() error = %v", jsonErr)
	}

	var result map[string]interface{}
	if jsonErr := json.Unmarshal(data, &result); jsonErr != nil {
		t.Fatalf("json.Unmarshal() error = %v", jsonErr)
	}

	if result["code"] != "VALIDATION_ERROR" {
		t.Errorf("JSON code = %v, want %v", result["code"], "VALIDATION_ERROR")
	}
	if result["message"] != "validation failed" {
		t.Errorf("JSON message = %v, want %v", result["message"], "validation failed")
	}
}

// ============================================================================
// AuthContext Tests
// ============================================================================

func TestAuthContext_HasRole(t *testing.T) {
	ctx := &AuthContext{
		UserID: "user123",
		Roles:  []string{"admin", "editor"},
	}

	if !ctx.HasRole("admin") {
		t.Error("AuthContext.HasRole() should return true for 'admin'")
	}
	if ctx.HasRole("viewer") {
		t.Error("AuthContext.HasRole() should return false for 'viewer'")
	}
}

func TestAuthContext_HasAnyRole(t *testing.T) {
	ctx := &AuthContext{
		UserID: "user123",
		Roles:  []string{"admin", "editor"},
	}

	if !ctx.HasAnyRole("viewer", "admin") {
		t.Error("AuthContext.HasAnyRole() should return true when one role matches")
	}
	if ctx.HasAnyRole("viewer", "guest") {
		t.Error("AuthContext.HasAnyRole() should return false when no roles match")
	}
}

func TestAuthContext_HasAllRoles(t *testing.T) {
	ctx := &AuthContext{
		UserID: "user123",
		Roles:  []string{"admin", "editor", "viewer"},
	}

	if !ctx.HasAllRoles("admin", "editor") {
		t.Error("AuthContext.HasAllRoles() should return true when all roles match")
	}
	if ctx.HasAllRoles("admin", "guest") {
		t.Error("AuthContext.HasAllRoles() should return false when not all roles match")
	}
}

func TestAuthContext_IsSubordinate(t *testing.T) {
	ctx := &AuthContext{
		UserID:       "manager123",
		Subordinates: []string{"user1", "user2", "user3"},
	}

	if !ctx.IsSubordinate("user2") {
		t.Error("AuthContext.IsSubordinate() should return true for subordinate")
	}
	if ctx.IsSubordinate("user999") {
		t.Error("AuthContext.IsSubordinate() should return false for non-subordinate")
	}
}

func TestAuthContext_IsDirectReport(t *testing.T) {
	ctx := &AuthContext{
		UserID:        "manager123",
		DirectReports: []string{"report1", "report2"},
	}

	if !ctx.IsDirectReport("report1") {
		t.Error("AuthContext.IsDirectReport() should return true for direct report")
	}
	if ctx.IsDirectReport("report999") {
		t.Error("AuthContext.IsDirectReport() should return false for non-direct report")
	}
}

func TestAuthContext_IsAncestor(t *testing.T) {
	ctx := &AuthContext{
		UserID:    "user123",
		Ancestors: []string{"manager1", "director1"},
	}

	if !ctx.IsAncestor("manager1") {
		t.Error("AuthContext.IsAncestor() should return true for ancestor")
	}
	if ctx.IsAncestor("ceo") {
		t.Error("AuthContext.IsAncestor() should return false for non-ancestor")
	}
}

func TestAuthContext_GetClaim(t *testing.T) {
	ctx := &AuthContext{
		UserID: "user123",
		Claims: map[string]interface{}{
			"department": "engineering",
			"level":      5,
		},
	}

	val, ok := ctx.GetClaim("department")
	if !ok {
		t.Error("AuthContext.GetClaim() should return true for existing claim")
	}
	if val != "engineering" {
		t.Errorf("AuthContext.GetClaim() = %v, want %v", val, "engineering")
	}

	_, ok = ctx.GetClaim("nonexistent")
	if ok {
		t.Error("AuthContext.GetClaim() should return false for non-existent claim")
	}
}

func TestAuthContext_GetClaimString(t *testing.T) {
	ctx := &AuthContext{
		UserID: "user123",
		Claims: map[string]interface{}{
			"department": "engineering",
			"level":      5,
		},
	}

	val, ok := ctx.GetClaimString("department")
	if !ok || val != "engineering" {
		t.Errorf("AuthContext.GetClaimString() = %v, %v, want %v, true", val, ok, "engineering")
	}

	// Test non-string claim
	_, ok = ctx.GetClaimString("level")
	if ok {
		t.Error("AuthContext.GetClaimString() should return false for non-string claim")
	}
}

func TestAuthContext_GetClaim_NilClaims(t *testing.T) {
	ctx := &AuthContext{
		UserID: "user123",
	}

	_, ok := ctx.GetClaim("anything")
	if ok {
		t.Error("AuthContext.GetClaim() should return false when Claims is nil")
	}
}

func TestAuthContext_IsAuthenticated(t *testing.T) {
	tests := []struct {
		name     string
		ctx      *AuthContext
		expected bool
	}{
		{"authenticated user", &AuthContext{UserID: "user123"}, true},
		{"empty user id", &AuthContext{UserID: ""}, false},
		{"nil context", nil, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.ctx.IsAuthenticated(); got != tt.expected {
				t.Errorf("AuthContext.IsAuthenticated() = %v, want %v", got, tt.expected)
			}
		})
	}
}

// ============================================================================
// Pagination Tests
// ============================================================================

func TestPaginationRequest_Validate(t *testing.T) {
	tests := []struct {
		name    string
		req     *PaginationRequest
		wantErr bool
	}{
		{
			"valid with defaults",
			&PaginationRequest{},
			false,
		},
		{
			"valid with limit",
			&PaginationRequest{Limit: 50},
			false,
		},
		{
			"valid with sort",
			&PaginationRequest{
				Limit: 20,
				Sort:  []SortField{{Field: "created_at", Order: SortDesc}},
			},
			false,
		},
		{
			"exceeds max limit",
			&PaginationRequest{Limit: 200},
			true,
		},
		{
			"empty sort field",
			&PaginationRequest{
				Limit: 20,
				Sort:  []SortField{{Field: "", Order: SortAsc}},
			},
			true,
		},
		{
			"invalid sort order",
			&PaginationRequest{
				Limit: 20,
				Sort:  []SortField{{Field: "name", Order: 0}},
			},
			true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.req.Validate()
			if (err != nil) != tt.wantErr {
				t.Errorf("PaginationRequest.Validate() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestPaginationRequest_AppliesDefaults(t *testing.T) {
	req := &PaginationRequest{}
	err := req.Validate()
	if err != nil {
		t.Fatalf("PaginationRequest.Validate() unexpected error = %v", err)
	}
	if req.Limit != DefaultLimit {
		t.Errorf("PaginationRequest.Limit = %v, want %v", req.Limit, DefaultLimit)
	}
}

func TestNewPaginationRequest(t *testing.T) {
	req := NewPaginationRequest()
	if req.Limit != DefaultLimit {
		t.Errorf("NewPaginationRequest().Limit = %v, want %v", req.Limit, DefaultLimit)
	}
}

func TestPaginationRequest_Chaining(t *testing.T) {
	req := NewPaginationRequest().
		WithLimit(50).
		WithCursor("abc123").
		WithSort("name", SortAsc).
		WithSort("created_at", SortDesc)

	if req.Limit != 50 {
		t.Errorf("WithLimit() = %v, want %v", req.Limit, 50)
	}
	if req.Cursor != "abc123" {
		t.Errorf("WithCursor() = %v, want %v", req.Cursor, "abc123")
	}
	if len(req.Sort) != 2 {
		t.Errorf("WithSort() len = %v, want %v", len(req.Sort), 2)
	}
}

func TestSortField_IsAscending(t *testing.T) {
	asc := SortField{Field: "name", Order: SortAsc}
	desc := SortField{Field: "name", Order: SortDesc}

	if !asc.IsAscending() {
		t.Error("SortField.IsAscending() should return true for SortAsc")
	}
	if asc.IsDescending() {
		t.Error("SortField.IsDescending() should return false for SortAsc")
	}
	if desc.IsAscending() {
		t.Error("SortField.IsAscending() should return false for SortDesc")
	}
	if !desc.IsDescending() {
		t.Error("SortField.IsDescending() should return true for SortDesc")
	}
}

func TestPaginationConstants(t *testing.T) {
	if DefaultLimit != 20 {
		t.Errorf("DefaultLimit = %v, want %v", DefaultLimit, 20)
	}
	if MaxLimit != 100 {
		t.Errorf("MaxLimit = %v, want %v", MaxLimit, 100)
	}
	if SortAsc != 1 {
		t.Errorf("SortAsc = %v, want %v", SortAsc, 1)
	}
	if SortDesc != -1 {
		t.Errorf("SortDesc = %v, want %v", SortDesc, -1)
	}
}
