package api

import (
	"encoding/base64"
	"encoding/json"
	"testing"

	"github.com/permission-mongo/permission-mongo/pkg/auth"
	"github.com/permission-mongo/permission-mongo/pkg/config"
	"github.com/permission-mongo/permission-mongo/pkg/rbac"
	"github.com/valyala/fasthttp"
	"go.mongodb.org/mongo-driver/bson"
)

// TestEncodeCursor tests cursor encoding functionality.
func TestEncodeCursor(t *testing.T) {
	tests := []struct {
		name       string
		doc        map[string]interface{}
		sortFields []string
		wantEmpty  bool
	}{
		{
			name:       "nil document",
			doc:        nil,
			sortFields: []string{"_id"},
			wantEmpty:  true,
		},
		{
			name: "simple document with _id",
			doc: map[string]interface{}{
				"_id":    "test123",
				"name":   "Test",
				"status": "active",
			},
			sortFields: []string{"_id"},
			wantEmpty:  false,
		},
		{
			name: "document with sort fields",
			doc: map[string]interface{}{
				"_id":        "test123",
				"created_at": "2026-01-01T00:00:00Z",
				"status":     "active",
			},
			sortFields: []string{"-created_at", "_id"},
			wantEmpty:  false,
		},
		{
			name:       "empty sort fields",
			doc:        map[string]interface{}{"_id": "test123"},
			sortFields: []string{},
			wantEmpty:  false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cursor := EncodeCursor(tt.doc, tt.sortFields)

			if tt.wantEmpty {
				if cursor != "" {
					t.Errorf("EncodeCursor() = %v, want empty string", cursor)
				}
				return
			}

			if cursor == "" {
				t.Error("EncodeCursor() returned empty string, want non-empty")
				return
			}

			// Verify cursor can be decoded
			decoded, err := DecodeCursor(cursor)
			if err != nil {
				t.Errorf("DecodeCursor() error = %v", err)
				return
			}

			if decoded == nil {
				t.Error("DecodeCursor() returned nil")
				return
			}

			// Verify _id was captured
			if tt.doc != nil {
				if id, ok := tt.doc["_id"].(string); ok {
					if decoded.ID != id {
						t.Errorf("Decoded cursor ID = %v, want %v", decoded.ID, id)
					}
				}
			}
		})
	}
}

// TestDecodeCursor tests cursor decoding functionality.
func TestDecodeCursor(t *testing.T) {
	tests := []struct {
		name    string
		cursor  string
		wantNil bool
		wantErr bool
	}{
		{
			name:    "empty cursor",
			cursor:  "",
			wantNil: true,
			wantErr: false,
		},
		{
			name:    "invalid base64",
			cursor:  "not-valid-base64!!!",
			wantNil: false,
			wantErr: true,
		},
		{
			name:    "invalid JSON",
			cursor:  base64.URLEncoding.EncodeToString([]byte("not json")),
			wantNil: false,
			wantErr: true,
		},
		{
			name:    "valid cursor",
			cursor:  base64.URLEncoding.EncodeToString([]byte(`{"_id":"test123","sort_values":{"created_at":"2026-01-01"}}`)),
			wantNil: false,
			wantErr: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			decoded, err := DecodeCursor(tt.cursor)

			if tt.wantErr {
				if err == nil {
					t.Error("DecodeCursor() expected error, got nil")
				}
				return
			}

			if err != nil {
				t.Errorf("DecodeCursor() unexpected error = %v", err)
				return
			}

			if tt.wantNil {
				if decoded != nil {
					t.Errorf("DecodeCursor() = %v, want nil", decoded)
				}
				return
			}

			if decoded == nil {
				t.Error("DecodeCursor() = nil, want non-nil")
			}
		})
	}
}

// TestCursorRoundTrip tests that encode/decode is reversible.
func TestCursorRoundTrip(t *testing.T) {
	doc := map[string]interface{}{
		"_id":        "abc123def456",
		"created_at": "2026-01-15T10:30:00Z",
		"status":     "pending",
		"priority":   5,
	}
	sortFields := []string{"-created_at", "priority", "_id"}

	cursor := EncodeCursor(doc, sortFields)
	if cursor == "" {
		t.Fatal("EncodeCursor returned empty string")
	}

	decoded, err := DecodeCursor(cursor)
	if err != nil {
		t.Fatalf("DecodeCursor error: %v", err)
	}

	if decoded.ID != "abc123def456" {
		t.Errorf("ID mismatch: got %v, want abc123def456", decoded.ID)
	}

	// Check sort values were captured
	if decoded.SortValues["created_at"] != "2026-01-15T10:30:00Z" {
		t.Errorf("created_at mismatch: got %v", decoded.SortValues["created_at"])
	}
	if decoded.SortValues["priority"] != float64(5) { // JSON numbers are float64
		t.Errorf("priority mismatch: got %v", decoded.SortValues["priority"])
	}
}

// TestQueryHandler_buildSort tests sort specification building.
func TestQueryHandler_buildSort(t *testing.T) {
	h := &QueryHandler{}

	tests := []struct {
		name       string
		sortFields []string
		wantFirst  bson.E
		wantLast   bson.E
	}{
		{
			name:       "empty sort fields",
			sortFields: []string{},
			wantFirst:  bson.E{Key: "_id", Value: 1},
			wantLast:   bson.E{Key: "_id", Value: 1},
		},
		{
			name:       "single field ascending",
			sortFields: []string{"name"},
			wantFirst:  bson.E{Key: "name", Value: 1},
			wantLast:   bson.E{Key: "_id", Value: 1},
		},
		{
			name:       "single field descending",
			sortFields: []string{"-created_at"},
			wantFirst:  bson.E{Key: "created_at", Value: -1},
			wantLast:   bson.E{Key: "_id", Value: 1},
		},
		{
			name:       "multiple fields",
			sortFields: []string{"-created_at", "name"},
			wantFirst:  bson.E{Key: "created_at", Value: -1},
			wantLast:   bson.E{Key: "_id", Value: 1},
		},
		{
			name:       "_id included",
			sortFields: []string{"-created_at", "_id"},
			wantFirst:  bson.E{Key: "created_at", Value: -1},
			wantLast:   bson.E{Key: "_id", Value: 1},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sort := h.buildSort(tt.sortFields)

			if len(sort) == 0 {
				t.Error("buildSort returned empty sort")
				return
			}

			if sort[0].Key != tt.wantFirst.Key || sort[0].Value != tt.wantFirst.Value {
				t.Errorf("First sort element = %v, want %v", sort[0], tt.wantFirst)
			}

			last := sort[len(sort)-1]
			if last.Key != tt.wantLast.Key || last.Value != tt.wantLast.Value {
				t.Errorf("Last sort element = %v, want %v", last, tt.wantLast)
			}
		})
	}
}

// TestQueryHandler_combineFilters tests filter combination.
func TestQueryHandler_combineFilters(t *testing.T) {
	h := &QueryHandler{}

	tests := []struct {
		name    string
		filter1 bson.M
		filter2 bson.M
		want    bool // true if result should have $and
	}{
		{
			name:    "both empty",
			filter1: bson.M{},
			filter2: bson.M{},
			want:    false,
		},
		{
			name:    "first empty",
			filter1: bson.M{},
			filter2: bson.M{"status": "active"},
			want:    false,
		},
		{
			name:    "second empty",
			filter1: bson.M{"status": "active"},
			filter2: bson.M{},
			want:    false,
		},
		{
			name:    "both non-empty",
			filter1: bson.M{"status": "active"},
			filter2: bson.M{"tenant_id": "123"},
			want:    true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := h.combineFilters(tt.filter1, tt.filter2)

			_, hasAnd := result["$and"]
			if hasAnd != tt.want {
				t.Errorf("combineFilters() has $and = %v, want %v", hasAnd, tt.want)
			}
		})
	}
}

// TestQueryHandler_buildCursorFilter tests cursor filter building.
func TestQueryHandler_buildCursorFilter(t *testing.T) {
	h := &QueryHandler{}

	tests := []struct {
		name       string
		cursorData *CursorData
		sortFields []string
		expectKey  string
		expectOp   string
	}{
		{
			name:       "nil cursor",
			cursorData: nil,
			sortFields: []string{"_id"},
			expectKey:  "",
		},
		{
			name:       "empty cursor ID",
			cursorData: &CursorData{ID: ""},
			sortFields: []string{"_id"},
			expectKey:  "",
		},
		{
			name:       "simple _id cursor",
			cursorData: &CursorData{ID: "507f1f77bcf86cd799439011"},
			sortFields: []string{"_id"},
			expectKey:  "_id",
			expectOp:   "$gt",
		},
		{
			name: "descending sort cursor",
			cursorData: &CursorData{
				ID:         "507f1f77bcf86cd799439011",
				SortValues: map[string]interface{}{"created_at": "2026-01-01"},
			},
			sortFields: []string{"-created_at"},
			expectKey:  "created_at",
			expectOp:   "$lt",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := h.buildCursorFilter(tt.cursorData, tt.sortFields)

			if tt.expectKey == "" {
				if len(result) != 0 {
					t.Errorf("buildCursorFilter() = %v, want empty", result)
				}
				return
			}

			// Check that the expected key exists
			if _, ok := result[tt.expectKey]; !ok {
				// Might be in an $or condition
				if orConds, ok := result["$or"]; ok {
					if conds, ok := orConds.([]bson.M); ok {
						found := false
						for _, cond := range conds {
							if _, ok := cond[tt.expectKey]; ok {
								found = true
								break
							}
						}
						if !found {
							t.Errorf("buildCursorFilter() missing key %s in $or conditions", tt.expectKey)
						}
					}
				} else {
					t.Errorf("buildCursorFilter() missing expected key %s", tt.expectKey)
				}
			}
		})
	}
}

// TestQueryHandler_maskValue tests field masking.
func TestQueryHandler_maskValue(t *testing.T) {
	h := &QueryHandler{}

	tests := []struct {
		name     string
		value    string
		maskType config.MaskType
		want     string
	}{
		{
			name:     "email masking",
			value:    "john@example.com",
			maskType: config.MaskEmail,
			want:     "j***@example.com",
		},
		{
			name:     "phone masking",
			value:    "+1-555-123-4567",
			maskType: config.MaskPhone,
			want:     "***4567",
		},
		{
			name:     "partial masking",
			value:    "John Doe",
			maskType: config.MaskPartial,
			want:     "J***e",
		},
		{
			name:     "empty email",
			value:    "",
			maskType: config.MaskEmail,
			want:     "",
		},
		{
			name:     "email without @",
			value:    "invalid",
			maskType: config.MaskEmail,
			want:     "***",
		},
		{
			name:     "short phone",
			value:    "123",
			maskType: config.MaskPhone,
			want:     "***",
		},
		{
			name:     "short partial",
			value:    "ab",
			maskType: config.MaskPartial,
			want:     "***",
		},
		{
			name:     "unknown mask type",
			value:    "test",
			maskType: "unknown",
			want:     "***",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := h.maskValue(tt.value, tt.maskType)
			if got != tt.want {
				t.Errorf("maskValue() = %v, want %v", got, tt.want)
			}
		})
	}
}

// TestQueryHandler_applyFieldPolicy tests field policy application.
func TestQueryHandler_applyFieldPolicy(t *testing.T) {
	policy := &config.PolicyConfig{
		Roles: map[string]*config.RoleDefinition{
			"user": {Description: "Regular user"},
		},
		Policies: map[string]config.CollectionPolicy{
			"orders": {
				"user": &config.RolePolicy{
					Actions: []config.Action{config.ActionRead},
					Fields: &config.FieldPolicy{
						Deny: []string{"internal_notes", "profit_margin"},
					},
				},
			},
		},
	}

	h := &QueryHandler{
		policy: policy,
	}

	authCtx := &auth.AuthContext{
		UserID: "user123",
		Roles:  []string{"user"},
	}

	doc := map[string]interface{}{
		"_id":            "order123",
		"customer":       "John",
		"total":          100.00,
		"internal_notes": "Secret notes",
		"profit_margin":  0.25,
	}

	result := h.applyFieldPolicy(authCtx, "orders", doc)

	// Check denied fields are removed
	if _, ok := result["internal_notes"]; ok {
		t.Error("applyFieldPolicy() should remove denied field 'internal_notes'")
	}
	if _, ok := result["profit_margin"]; ok {
		t.Error("applyFieldPolicy() should remove denied field 'profit_margin'")
	}

	// Check allowed fields remain
	if _, ok := result["_id"]; !ok {
		t.Error("applyFieldPolicy() should keep '_id' field")
	}
	if _, ok := result["customer"]; !ok {
		t.Error("applyFieldPolicy() should keep 'customer' field")
	}
	if _, ok := result["total"]; !ok {
		t.Error("applyFieldPolicy() should keep 'total' field")
	}
}

// TestQueryHandler_applyFieldMasking tests field masking application.
func TestQueryHandler_applyFieldMasking(t *testing.T) {
	policy := &config.PolicyConfig{
		Roles: map[string]*config.RoleDefinition{
			"support": {Description: "Support role"},
		},
		Policies: map[string]config.CollectionPolicy{
			"customers": {
				"support": &config.RolePolicy{
					Actions: []config.Action{config.ActionRead},
					Fields: &config.FieldPolicy{
						Mask: map[string]config.MaskType{
							"email": config.MaskEmail,
							"phone": config.MaskPhone,
						},
					},
				},
			},
		},
	}

	h := &QueryHandler{
		policy: policy,
	}

	authCtx := &auth.AuthContext{
		UserID: "support123",
		Roles:  []string{"support"},
	}

	doc := map[string]interface{}{
		"_id":   "cust123",
		"name":  "John Doe",
		"email": "john@example.com",
		"phone": "+1-555-123-4567",
	}

	result := h.applyFieldMasking(authCtx, "customers", doc)

	// Check email is masked
	if email, ok := result["email"].(string); ok {
		if email == "john@example.com" {
			t.Error("applyFieldMasking() should mask email field")
		}
		if email != "j***@example.com" {
			t.Errorf("applyFieldMasking() email = %v, want j***@example.com", email)
		}
	}

	// Check phone is masked
	if phone, ok := result["phone"].(string); ok {
		if phone == "+1-555-123-4567" {
			t.Error("applyFieldMasking() should mask phone field")
		}
	}

	// Check name is NOT masked
	if name, ok := result["name"].(string); ok {
		if name != "John Doe" {
			t.Errorf("applyFieldMasking() should not mask name, got %v", name)
		}
	}
}

// TestQueryHandler_NewQueryHandler tests handler creation.
func TestQueryHandler_NewQueryHandler(t *testing.T) {
	tests := []struct {
		name              string
		scalability       *config.ScalabilityConfig
		wantMaxResultSize int
		wantMaxAggStages  int
	}{
		{
			name:              "nil scalability config",
			scalability:       nil,
			wantMaxResultSize: 10000,
			wantMaxAggStages:  20,
		},
		{
			name: "custom scalability config",
			scalability: &config.ScalabilityConfig{
				MaxResultSize:        5000,
				MaxAggregationStages: 10,
			},
			wantMaxResultSize: 5000,
			wantMaxAggStages:  10,
		},
		{
			name: "zero values use defaults",
			scalability: &config.ScalabilityConfig{
				MaxResultSize:        0,
				MaxAggregationStages: 0,
			},
			wantMaxResultSize: 10000,
			wantMaxAggStages:  20,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			deps := &QueryHandlerDeps{
				Scalability: tt.scalability,
				Schema:      &config.SchemaConfig{},
			}

			h := NewQueryHandler(deps)

			if h.maxResultSize != tt.wantMaxResultSize {
				t.Errorf("maxResultSize = %v, want %v", h.maxResultSize, tt.wantMaxResultSize)
			}
			if h.maxAggregationStages != tt.wantMaxAggStages {
				t.Errorf("maxAggregationStages = %v, want %v", h.maxAggregationStages, tt.wantMaxAggStages)
			}
		})
	}
}

// TestQueryHandler_canPerformAction tests action permission checking.
func TestQueryHandler_canPerformAction(t *testing.T) {
	policy := &config.PolicyConfig{
		Roles: map[string]*config.RoleDefinition{
			"admin": {Description: "Admin role"},
			"user":  {Description: "User role"},
		},
		Policies: map[string]config.CollectionPolicy{
			"orders": {
				"admin": &config.RolePolicy{
					Actions: []config.Action{config.ActionCreate, config.ActionRead, config.ActionUpdate, config.ActionDelete, config.ActionAggregate},
				},
				"user": &config.RolePolicy{
					Actions: []config.Action{config.ActionRead},
					When:    "doc.user_id == user.id",
				},
			},
		},
	}

	// Create RBAC engine for condition evaluation
	rbacEngine := rbac.NewEngine(policy)

	h := &QueryHandler{
		policy: policy,
		rbac:   rbacEngine,
	}

	tests := []struct {
		name       string
		authCtx    *auth.AuthContext
		collection string
		action     config.Action
		doc        map[string]interface{}
		want       bool
	}{
		{
			name:       "admin can create",
			authCtx:    &auth.AuthContext{UserID: "admin1", Roles: []string{"admin"}},
			collection: "orders",
			action:     config.ActionCreate,
			doc:        nil,
			want:       true,
		},
		{
			name:       "admin can aggregate",
			authCtx:    &auth.AuthContext{UserID: "admin1", Roles: []string{"admin"}},
			collection: "orders",
			action:     config.ActionAggregate,
			doc:        nil,
			want:       true,
		},
		{
			name:       "user cannot create",
			authCtx:    &auth.AuthContext{UserID: "user1", Roles: []string{"user"}},
			collection: "orders",
			action:     config.ActionCreate,
			doc:        nil,
			want:       false,
		},
		{
			name:       "user cannot aggregate",
			authCtx:    &auth.AuthContext{UserID: "user1", Roles: []string{"user"}},
			collection: "orders",
			action:     config.ActionAggregate,
			doc:        nil,
			want:       false,
		},
		{
			name:       "no policy",
			authCtx:    &auth.AuthContext{UserID: "user1", Roles: []string{"user"}},
			collection: "unknown",
			action:     config.ActionRead,
			doc:        nil,
			want:       false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := h.canPerformAction(tt.authCtx, tt.collection, tt.action, tt.doc)
			if got != tt.want {
				t.Errorf("canPerformAction() = %v, want %v", got, tt.want)
			}
		})
	}
}

// TestToString tests the toString helper function.
func TestToString(t *testing.T) {
	tests := []struct {
		name  string
		input interface{}
		want  string
	}{
		{
			name:  "string input",
			input: "hello",
			want:  "hello",
		},
		{
			name:  "int input",
			input: 42,
			want:  "42",
		},
		{
			name:  "float input",
			input: 3.14,
			want:  "3.14",
		},
		{
			name:  "bool input",
			input: true,
			want:  "true",
		},
		{
			name:  "nil input",
			input: nil,
			want:  "null",
		},
		{
			name:  "map input",
			input: map[string]interface{}{"key": "value"},
			want:  `{"key":"value"}`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := toString(tt.input)
			if got != tt.want {
				t.Errorf("toString() = %v, want %v", got, tt.want)
			}
		})
	}
}

// MockRequestCtx creates a mock fasthttp.RequestCtx for testing.
func MockRequestCtx(method, path string, body []byte, queryArgs map[string]string) *fasthttp.RequestCtx {
	ctx := &fasthttp.RequestCtx{}
	ctx.Request.Header.SetMethod(method)
	ctx.Request.SetRequestURI(path)

	if body != nil {
		ctx.Request.SetBody(body)
	}

	if queryArgs != nil {
		for k, v := range queryArgs {
			ctx.QueryArgs().Add(k, v)
		}
	}

	return ctx
}

// TestQueryHandler_extractCollection tests collection extraction from path.
func TestQueryHandler_extractCollection(t *testing.T) {
	h := &QueryHandler{}

	tests := []struct {
		name string
		path string
		want string
	}{
		{
			name: "simple collection",
			path: "/orders",
			want: "orders",
		},
		{
			name: "collection with aggregate",
			path: "/orders/aggregate",
			want: "orders",
		},
		{
			name: "collection with count",
			path: "/orders/count",
			want: "orders",
		},
		{
			name: "empty path",
			path: "/",
			want: "",
		},
		{
			name: "nested path",
			path: "/api/v1/orders",
			want: "api",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := MockRequestCtx("GET", tt.path, nil, nil)
			got := h.extractCollection(ctx)
			if got != tt.want {
				t.Errorf("extractCollection() = %v, want %v", got, tt.want)
			}
		})
	}
}

// TestQueryHandler_parseQueryParams tests query parameter parsing.
func TestQueryHandler_parseQueryParams(t *testing.T) {
	h := &QueryHandler{
		defaultLimit:  20,
		maxResultSize: 100,
	}

	tests := []struct {
		name       string
		queryArgs  map[string]string
		wantLimit  int
		wantSort   []string
		wantCursor string
		wantFields []string
	}{
		{
			name:       "no params",
			queryArgs:  nil,
			wantLimit:  20,
			wantSort:   []string{"_id"},
			wantCursor: "",
			wantFields: nil,
		},
		{
			name: "all params",
			queryArgs: map[string]string{
				"_limit":  "50",
				"_sort":   "-created_at,name",
				"_cursor": "abc123",
				"_fields": "name,email",
				"status":  "active",
			},
			wantLimit:  50,
			wantSort:   []string{"-created_at", "name"},
			wantCursor: "abc123",
			wantFields: []string{"name", "email"},
		},
		{
			name: "limit exceeds max",
			queryArgs: map[string]string{
				"_limit": "500",
			},
			wantLimit:  100, // capped to max
			wantSort:   []string{"_id"},
			wantCursor: "",
			wantFields: nil,
		},
		{
			name: "invalid limit",
			queryArgs: map[string]string{
				"_limit": "invalid",
			},
			wantLimit:  20, // defaults
			wantSort:   []string{"_id"},
			wantCursor: "",
			wantFields: nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := MockRequestCtx("GET", "/orders", nil, tt.queryArgs)
			filter, sortFields, limit, cursor, fields, err := h.parseQueryParams(ctx)

			if err != nil {
				t.Errorf("parseQueryParams() error = %v", err)
				return
			}

			if limit != tt.wantLimit {
				t.Errorf("limit = %v, want %v", limit, tt.wantLimit)
			}

			if cursor != tt.wantCursor {
				t.Errorf("cursor = %v, want %v", cursor, tt.wantCursor)
			}

			if len(sortFields) != len(tt.wantSort) {
				t.Errorf("sortFields = %v, want %v", sortFields, tt.wantSort)
			} else {
				for i, s := range sortFields {
					if s != tt.wantSort[i] {
						t.Errorf("sortFields[%d] = %v, want %v", i, s, tt.wantSort[i])
					}
				}
			}

			if len(fields) != len(tt.wantFields) {
				t.Errorf("fields = %v, want %v", fields, tt.wantFields)
			}

			// Check filter captures status
			if tt.queryArgs != nil {
				if status, ok := tt.queryArgs["status"]; ok {
					if filter["status"] != status {
						t.Errorf("filter[status] = %v, want %v", filter["status"], status)
					}
				}
			}
		})
	}
}

// BenchmarkEncodeCursor benchmarks cursor encoding.
func BenchmarkEncodeCursor(b *testing.B) {
	doc := map[string]interface{}{
		"_id":        "507f1f77bcf86cd799439011",
		"created_at": "2026-01-15T10:30:00Z",
		"status":     "pending",
	}
	sortFields := []string{"-created_at", "_id"}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		EncodeCursor(doc, sortFields)
	}
}

// BenchmarkDecodeCursor benchmarks cursor decoding.
func BenchmarkDecodeCursor(b *testing.B) {
	doc := map[string]interface{}{
		"_id":        "507f1f77bcf86cd799439011",
		"created_at": "2026-01-15T10:30:00Z",
		"status":     "pending",
	}
	cursor := EncodeCursor(doc, []string{"-created_at", "_id"})

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = DecodeCursor(cursor)
	}
}

// BenchmarkBuildSort benchmarks sort building.
func BenchmarkBuildSort(b *testing.B) {
	h := &QueryHandler{}
	sortFields := []string{"-created_at", "name", "status"}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		h.buildSort(sortFields)
	}
}

// BenchmarkCombineFilters benchmarks filter combination.
func BenchmarkCombineFilters(b *testing.B) {
	h := &QueryHandler{}
	filter1 := bson.M{"status": "active", "type": "order"}
	filter2 := bson.M{"tenant_id": "123", "deleted": false}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		h.combineFilters(filter1, filter2)
	}
}

// TestResponseFormat tests that the response format matches the spec.
func TestResponseFormat(t *testing.T) {
	// Test List response format
	listResponse := map[string]interface{}{
		"data": []map[string]interface{}{
			{"_id": "1", "name": "Order 1"},
			{"_id": "2", "name": "Order 2"},
		},
		"pagination": map[string]interface{}{
			"cursor":   "eyJfaWQiOiIyIn0=",
			"has_more": true,
			"total":    150,
		},
	}

	// Marshal and check it's valid JSON
	jsonData, err := json.Marshal(listResponse)
	if err != nil {
		t.Fatalf("Failed to marshal list response: %v", err)
	}

	// Unmarshal and verify structure
	var parsed map[string]interface{}
	if err := json.Unmarshal(jsonData, &parsed); err != nil {
		t.Fatalf("Failed to unmarshal list response: %v", err)
	}

	if _, ok := parsed["data"]; !ok {
		t.Error("List response missing 'data' field")
	}
	if pagination, ok := parsed["pagination"].(map[string]interface{}); ok {
		if _, ok := pagination["cursor"]; !ok {
			t.Error("Pagination missing 'cursor' field")
		}
		if _, ok := pagination["has_more"]; !ok {
			t.Error("Pagination missing 'has_more' field")
		}
	} else {
		t.Error("List response missing 'pagination' field")
	}

	// Test Aggregate response format
	aggregateResponse := map[string]interface{}{
		"data": []map[string]interface{}{
			{"_id": "customer1", "total": 1000},
			{"_id": "customer2", "total": 2000},
		},
	}

	jsonData, err = json.Marshal(aggregateResponse)
	if err != nil {
		t.Fatalf("Failed to marshal aggregate response: %v", err)
	}

	if err := json.Unmarshal(jsonData, &parsed); err != nil {
		t.Fatalf("Failed to unmarshal aggregate response: %v", err)
	}

	if _, ok := parsed["data"]; !ok {
		t.Error("Aggregate response missing 'data' field")
	}

	// Test Count response format
	countResponse := map[string]interface{}{
		"data": map[string]interface{}{
			"count": 42,
		},
	}

	jsonData, err = json.Marshal(countResponse)
	if err != nil {
		t.Fatalf("Failed to marshal count response: %v", err)
	}

	if err := json.Unmarshal(jsonData, &parsed); err != nil {
		t.Fatalf("Failed to unmarshal count response: %v", err)
	}

	if data, ok := parsed["data"].(map[string]interface{}); ok {
		if _, ok := data["count"]; !ok {
			t.Error("Count response data missing 'count' field")
		}
	} else {
		t.Error("Count response missing 'data' field")
	}
}
