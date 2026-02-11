package schema

import (
	"testing"
	"time"

	"github.com/permission-mongo/permission-mongo/pkg/config"
)

// Helper function to create a pointer to an int
func intPtr(i int) *int {
	return &i
}

// Helper function to create a pointer to a float64
func floatPtr(f float64) *float64 {
	return &f
}

// Helper to create a test schema configuration
func createTestSchemaConfig() *config.SchemaConfig {
	return &config.SchemaConfig{
		Version: "1.0",
		Collections: map[string]config.CollectionConfig{
			"users": {
				Fields: map[string]config.FieldConfig{
					"name": {
						Type:      config.FieldTypeString,
						Required:  true,
						MinLength: intPtr(2),
						MaxLength: intPtr(100),
					},
					"email": {
						Type:     config.FieldTypeString,
						Required: true,
						Format:   "email",
					},
					"age": {
						Type: config.FieldTypeInteger,
						Min:  floatPtr(0),
						Max:  floatPtr(150),
					},
					"score": {
						Type: config.FieldTypeNumber,
						Min:  floatPtr(0),
						Max:  floatPtr(100),
					},
					"active": {
						Type: config.FieldTypeBoolean,
					},
					"created_at": {
						Type:      config.FieldTypeDate,
						Immutable: true,
					},
					"tenant_id": {
						Type:      config.FieldTypeObjectID,
						Required:  true,
						Immutable: true,
					},
					"external_id": {
						Type: config.FieldTypeUUID,
					},
					"tags": {
						Type: config.FieldTypeArray,
						Items: &config.FieldConfig{
							Type:      config.FieldTypeString,
							MinLength: intPtr(1),
						},
					},
					"address": {
						Type: config.FieldTypeObject,
						Properties: map[string]config.FieldConfig{
							"street": {
								Type:     config.FieldTypeString,
								Required: true,
							},
							"city": {
								Type:     config.FieldTypeString,
								Required: true,
							},
							"zip": {
								Type:    config.FieldTypeString,
								Pattern: `^\d{5}(-\d{4})?$`,
							},
						},
					},
					"status": {
						Type: config.FieldTypeString,
						Enum: []interface{}{"active", "inactive", "pending"},
					},
					"role": {
						Type:     config.FieldTypeString,
						Required: true,
						Pattern:  `^[a-z_]+$`,
					},
					"website": {
						Type:   config.FieldTypeString,
						Format: "url",
					},
					"metadata": {
						Type: config.FieldTypeAny,
					},
					"manager_id": {
						Type: config.FieldTypeObjectID,
						Ref:  "users",
					},
					"computed_field": {
						Type: config.FieldTypeString,
						Computed: &config.ComputedFieldConfig{
							Expr: "$name",
						},
					},
				},
			},
		},
	}
}

func TestNewValidator(t *testing.T) {
	schema := createTestSchemaConfig()
	v := NewValidator(schema)

	if v == nil {
		t.Fatal("NewValidator returned nil")
	}
	if v.schema != schema {
		t.Error("NewValidator did not set schema correctly")
	}
}

func TestValidateDocument_UnknownCollection(t *testing.T) {
	schema := createTestSchemaConfig()
	v := NewValidator(schema)

	doc := map[string]interface{}{"name": "test"}
	errors := v.ValidateDocument("unknown_collection", doc)

	if len(errors) != 1 {
		t.Fatalf("Expected 1 error, got %d", len(errors))
	}
	if errors[0].Code != ErrUnknownCollection {
		t.Errorf("Expected code %s, got %s", ErrUnknownCollection, errors[0].Code)
	}
}

func TestValidateDocument_RequiredFields(t *testing.T) {
	schema := createTestSchemaConfig()
	v := NewValidator(schema)

	// Missing required fields
	doc := map[string]interface{}{}
	errors := v.ValidateDocument("users", doc)

	// Should have errors for name, email, tenant_id, and role
	if len(errors) < 4 {
		t.Errorf("Expected at least 4 required field errors, got %d", len(errors))
	}

	requiredErrors := FilterByCode(errors, ErrRequired)
	if len(requiredErrors) < 4 {
		t.Errorf("Expected at least 4 REQUIRED errors, got %d", len(requiredErrors))
	}
}

func TestValidateDocument_ValidDocument(t *testing.T) {
	schema := createTestSchemaConfig()
	v := NewValidator(schema)

	doc := map[string]interface{}{
		"name":      "John Doe",
		"email":     "john@example.com",
		"tenant_id": "507f1f77bcf86cd799439011",
		"role":      "admin",
	}
	errors := v.ValidateDocument("users", doc)

	if len(errors) != 0 {
		t.Errorf("Expected no errors, got %d: %v", len(errors), ErrorsToStrings(errors))
	}
}

func TestValidateField_TypeString(t *testing.T) {
	schema := createTestSchemaConfig()
	v := NewValidator(schema)

	field := &config.FieldConfig{Type: config.FieldTypeString}

	tests := []struct {
		name    string
		value   interface{}
		wantErr bool
	}{
		{"valid string", "hello", false},
		{"empty string", "", false},
		{"integer", 123, true},
		{"boolean", true, true},
		{"nil", nil, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			errors := v.ValidateField(field, "test", tt.value)
			hasErr := len(errors) > 0
			if hasErr != tt.wantErr {
				t.Errorf("ValidateField() hasErr = %v, wantErr %v, errors: %v", hasErr, tt.wantErr, errors)
			}
		})
	}
}

func TestValidateField_TypeNumber(t *testing.T) {
	schema := createTestSchemaConfig()
	v := NewValidator(schema)

	field := &config.FieldConfig{Type: config.FieldTypeNumber}

	tests := []struct {
		name    string
		value   interface{}
		wantErr bool
	}{
		{"valid int", 42, false},
		{"valid float64", 3.14, false},
		{"valid float32", float32(2.5), false},
		{"valid int64", int64(100), false},
		{"string", "123", true},
		{"boolean", true, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			errors := v.ValidateField(field, "test", tt.value)
			hasErr := len(errors) > 0
			if hasErr != tt.wantErr {
				t.Errorf("ValidateField() hasErr = %v, wantErr %v, errors: %v", hasErr, tt.wantErr, errors)
			}
		})
	}
}

func TestValidateField_TypeInteger(t *testing.T) {
	schema := createTestSchemaConfig()
	v := NewValidator(schema)

	field := &config.FieldConfig{Type: config.FieldTypeInteger}

	tests := []struct {
		name    string
		value   interface{}
		wantErr bool
	}{
		{"valid int", 42, false},
		{"valid int64", int64(100), false},
		{"float with no fractional part", 42.0, false},
		{"float with fractional part", 3.14, true},
		{"string", "123", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			errors := v.ValidateField(field, "test", tt.value)
			hasErr := len(errors) > 0
			if hasErr != tt.wantErr {
				t.Errorf("ValidateField() hasErr = %v, wantErr %v, errors: %v", hasErr, tt.wantErr, errors)
			}
		})
	}
}

func TestValidateField_TypeBoolean(t *testing.T) {
	schema := createTestSchemaConfig()
	v := NewValidator(schema)

	field := &config.FieldConfig{Type: config.FieldTypeBoolean}

	tests := []struct {
		name    string
		value   interface{}
		wantErr bool
	}{
		{"valid true", true, false},
		{"valid false", false, false},
		{"string", "true", true},
		{"integer", 1, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			errors := v.ValidateField(field, "test", tt.value)
			hasErr := len(errors) > 0
			if hasErr != tt.wantErr {
				t.Errorf("ValidateField() hasErr = %v, wantErr %v", hasErr, tt.wantErr)
			}
		})
	}
}

func TestValidateField_TypeDate(t *testing.T) {
	schema := createTestSchemaConfig()
	v := NewValidator(schema)

	field := &config.FieldConfig{Type: config.FieldTypeDate}

	tests := []struct {
		name    string
		value   interface{}
		wantErr bool
	}{
		{"valid time.Time", time.Now(), false},
		{"valid ISO8601 RFC3339", "2024-01-15T10:30:00Z", false},
		{"valid ISO8601 with timezone", "2024-01-15T10:30:00-05:00", false},
		{"valid date only", "2024-01-15", false},
		{"invalid date string", "not-a-date", true},
		{"integer", 1234567890, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			errors := v.ValidateField(field, "test", tt.value)
			hasErr := len(errors) > 0
			if hasErr != tt.wantErr {
				t.Errorf("ValidateField() hasErr = %v, wantErr %v, errors: %v", hasErr, tt.wantErr, errors)
			}
		})
	}
}

func TestValidateField_TypeObjectID(t *testing.T) {
	schema := createTestSchemaConfig()
	v := NewValidator(schema)

	field := &config.FieldConfig{Type: config.FieldTypeObjectID}

	tests := []struct {
		name    string
		value   interface{}
		wantErr bool
	}{
		{"valid objectId lowercase", "507f1f77bcf86cd799439011", false},
		{"valid objectId uppercase", "507F1F77BCF86CD799439011", false},
		{"valid objectId mixed", "507f1F77bcf86CD799439011", false},
		{"too short", "507f1f77bcf86cd7994390", true},
		{"too long", "507f1f77bcf86cd7994390111", true},
		{"invalid chars", "507f1f77bcf86cd79943901g", true},
		{"not a string", 123, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			errors := v.ValidateField(field, "test", tt.value)
			hasErr := len(errors) > 0
			if hasErr != tt.wantErr {
				t.Errorf("ValidateField() hasErr = %v, wantErr %v, errors: %v", hasErr, tt.wantErr, errors)
			}
		})
	}
}

func TestValidateField_TypeUUID(t *testing.T) {
	schema := createTestSchemaConfig()
	v := NewValidator(schema)

	field := &config.FieldConfig{Type: config.FieldTypeUUID}

	tests := []struct {
		name    string
		value   interface{}
		wantErr bool
	}{
		{"valid uuid lowercase", "550e8400-e29b-41d4-a716-446655440000", false},
		{"valid uuid uppercase", "550E8400-E29B-41D4-A716-446655440000", false},
		{"valid uuid mixed", "550e8400-E29B-41d4-A716-446655440000", false},
		{"no dashes", "550e8400e29b41d4a716446655440000", true},
		{"too short", "550e8400-e29b-41d4-a716-44665544000", true},
		{"invalid chars", "550e8400-e29b-41d4-a716-44665544000g", true},
		{"not a string", 123, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			errors := v.ValidateField(field, "test", tt.value)
			hasErr := len(errors) > 0
			if hasErr != tt.wantErr {
				t.Errorf("ValidateField() hasErr = %v, wantErr %v, errors: %v", hasErr, tt.wantErr, errors)
			}
		})
	}
}

func TestValidateField_TypeArray(t *testing.T) {
	schema := createTestSchemaConfig()
	v := NewValidator(schema)

	field := &config.FieldConfig{Type: config.FieldTypeArray}

	tests := []struct {
		name    string
		value   interface{}
		wantErr bool
	}{
		{"valid empty array", []interface{}{}, false},
		{"valid array with items", []interface{}{"a", "b", "c"}, false},
		{"string", "not an array", true},
		{"map", map[string]interface{}{}, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			errors := v.ValidateField(field, "test", tt.value)
			hasErr := len(errors) > 0
			if hasErr != tt.wantErr {
				t.Errorf("ValidateField() hasErr = %v, wantErr %v, errors: %v", hasErr, tt.wantErr, errors)
			}
		})
	}
}

func TestValidateField_TypeObject(t *testing.T) {
	schema := createTestSchemaConfig()
	v := NewValidator(schema)

	field := &config.FieldConfig{Type: config.FieldTypeObject}

	tests := []struct {
		name    string
		value   interface{}
		wantErr bool
	}{
		{"valid empty object", map[string]interface{}{}, false},
		{"valid object with keys", map[string]interface{}{"key": "value"}, false},
		{"string", "not an object", true},
		{"array", []interface{}{}, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			errors := v.ValidateField(field, "test", tt.value)
			hasErr := len(errors) > 0
			if hasErr != tt.wantErr {
				t.Errorf("ValidateField() hasErr = %v, wantErr %v, errors: %v", hasErr, tt.wantErr, errors)
			}
		})
	}
}

func TestValidateField_TypeAny(t *testing.T) {
	schema := createTestSchemaConfig()
	v := NewValidator(schema)

	field := &config.FieldConfig{Type: config.FieldTypeAny}

	tests := []struct {
		name    string
		value   interface{}
		wantErr bool
	}{
		{"string", "hello", false},
		{"number", 123, false},
		{"boolean", true, false},
		{"array", []interface{}{1, 2, 3}, false},
		{"object", map[string]interface{}{"key": "value"}, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			errors := v.ValidateField(field, "test", tt.value)
			hasErr := len(errors) > 0
			if hasErr != tt.wantErr {
				t.Errorf("ValidateField() hasErr = %v, wantErr %v", hasErr, tt.wantErr)
			}
		})
	}
}

func TestValidateField_StringConstraints(t *testing.T) {
	schema := createTestSchemaConfig()
	v := NewValidator(schema)

	tests := []struct {
		name     string
		field    *config.FieldConfig
		value    interface{}
		wantErr  bool
		wantCode ValidationErrorCode
	}{
		{
			name:    "min_length pass",
			field:   &config.FieldConfig{Type: config.FieldTypeString, MinLength: intPtr(3)},
			value:   "hello",
			wantErr: false,
		},
		{
			name:     "min_length fail",
			field:    &config.FieldConfig{Type: config.FieldTypeString, MinLength: intPtr(10)},
			value:    "hello",
			wantErr:  true,
			wantCode: ErrMinLength,
		},
		{
			name:    "max_length pass",
			field:   &config.FieldConfig{Type: config.FieldTypeString, MaxLength: intPtr(10)},
			value:   "hello",
			wantErr: false,
		},
		{
			name:     "max_length fail",
			field:    &config.FieldConfig{Type: config.FieldTypeString, MaxLength: intPtr(3)},
			value:    "hello",
			wantErr:  true,
			wantCode: ErrMaxLength,
		},
		{
			name:    "pattern pass",
			field:   &config.FieldConfig{Type: config.FieldTypeString, Pattern: `^[A-Z]+$`},
			value:   "HELLO",
			wantErr: false,
		},
		{
			name:     "pattern fail",
			field:    &config.FieldConfig{Type: config.FieldTypeString, Pattern: `^[A-Z]+$`},
			value:    "hello",
			wantErr:  true,
			wantCode: ErrPattern,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			errors := v.ValidateField(tt.field, "test", tt.value)
			hasErr := len(errors) > 0
			if hasErr != tt.wantErr {
				t.Errorf("ValidateField() hasErr = %v, wantErr %v, errors: %v", hasErr, tt.wantErr, errors)
			}
			if tt.wantErr && tt.wantCode != "" && len(errors) > 0 {
				if errors[0].Code != tt.wantCode {
					t.Errorf("Expected code %s, got %s", tt.wantCode, errors[0].Code)
				}
			}
		})
	}
}

func TestValidateField_FormatEmail(t *testing.T) {
	schema := createTestSchemaConfig()
	v := NewValidator(schema)

	field := &config.FieldConfig{Type: config.FieldTypeString, Format: "email"}

	tests := []struct {
		name    string
		value   string
		wantErr bool
	}{
		{"valid simple email", "user@example.com", false},
		{"valid email with plus", "user+tag@example.com", false},
		{"valid email with subdomain", "user@sub.example.com", false},
		{"invalid no @", "userexample.com", true},
		{"invalid no domain", "user@", true},
		{"invalid no user", "@example.com", true},
		{"empty string", "", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			errors := v.ValidateField(field, "email", tt.value)
			hasErr := len(errors) > 0
			if hasErr != tt.wantErr {
				t.Errorf("ValidateField() hasErr = %v, wantErr %v, errors: %v", hasErr, tt.wantErr, errors)
			}
		})
	}
}

func TestValidateField_FormatURL(t *testing.T) {
	schema := createTestSchemaConfig()
	v := NewValidator(schema)

	field := &config.FieldConfig{Type: config.FieldTypeString, Format: "url"}

	tests := []struct {
		name    string
		value   string
		wantErr bool
	}{
		{"valid http", "http://example.com", false},
		{"valid https", "https://example.com", false},
		{"valid with path", "https://example.com/path", false},
		{"valid with query", "https://example.com?query=value", false},
		{"no scheme", "example.com", true},
		{"empty string", "", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			errors := v.ValidateField(field, "url", tt.value)
			hasErr := len(errors) > 0
			if hasErr != tt.wantErr {
				t.Errorf("ValidateField() hasErr = %v, wantErr %v, errors: %v", hasErr, tt.wantErr, errors)
			}
		})
	}
}

func TestValidateField_NumberConstraints(t *testing.T) {
	schema := createTestSchemaConfig()
	v := NewValidator(schema)

	tests := []struct {
		name     string
		field    *config.FieldConfig
		value    interface{}
		wantErr  bool
		wantCode ValidationErrorCode
	}{
		{
			name:    "min pass",
			field:   &config.FieldConfig{Type: config.FieldTypeNumber, Min: floatPtr(0)},
			value:   10.0,
			wantErr: false,
		},
		{
			name:     "min fail",
			field:    &config.FieldConfig{Type: config.FieldTypeNumber, Min: floatPtr(10)},
			value:    5.0,
			wantErr:  true,
			wantCode: ErrMin,
		},
		{
			name:    "max pass",
			field:   &config.FieldConfig{Type: config.FieldTypeNumber, Max: floatPtr(100)},
			value:   50.0,
			wantErr: false,
		},
		{
			name:     "max fail",
			field:    &config.FieldConfig{Type: config.FieldTypeNumber, Max: floatPtr(100)},
			value:    150.0,
			wantErr:  true,
			wantCode: ErrMax,
		},
		{
			name:    "min and max pass",
			field:   &config.FieldConfig{Type: config.FieldTypeNumber, Min: floatPtr(0), Max: floatPtr(100)},
			value:   50.0,
			wantErr: false,
		},
		{
			name:    "exact min boundary",
			field:   &config.FieldConfig{Type: config.FieldTypeNumber, Min: floatPtr(10)},
			value:   10.0,
			wantErr: false,
		},
		{
			name:    "exact max boundary",
			field:   &config.FieldConfig{Type: config.FieldTypeNumber, Max: floatPtr(100)},
			value:   100.0,
			wantErr: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			errors := v.ValidateField(tt.field, "test", tt.value)
			hasErr := len(errors) > 0
			if hasErr != tt.wantErr {
				t.Errorf("ValidateField() hasErr = %v, wantErr %v, errors: %v", hasErr, tt.wantErr, errors)
			}
			if tt.wantErr && tt.wantCode != "" && len(errors) > 0 {
				if errors[0].Code != tt.wantCode {
					t.Errorf("Expected code %s, got %s", tt.wantCode, errors[0].Code)
				}
			}
		})
	}
}

func TestValidateField_Enum(t *testing.T) {
	schema := createTestSchemaConfig()
	v := NewValidator(schema)

	field := &config.FieldConfig{
		Type: config.FieldTypeString,
		Enum: []interface{}{"active", "inactive", "pending"},
	}

	tests := []struct {
		name    string
		value   interface{}
		wantErr bool
	}{
		{"valid enum value 1", "active", false},
		{"valid enum value 2", "inactive", false},
		{"valid enum value 3", "pending", false},
		{"invalid enum value", "unknown", true},
		{"case sensitive", "Active", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			errors := v.ValidateField(field, "status", tt.value)
			hasErr := len(errors) > 0
			if hasErr != tt.wantErr {
				t.Errorf("ValidateField() hasErr = %v, wantErr %v, errors: %v", hasErr, tt.wantErr, errors)
			}
		})
	}
}

func TestValidateField_NestedObject(t *testing.T) {
	schema := createTestSchemaConfig()
	v := NewValidator(schema)

	field := &config.FieldConfig{
		Type: config.FieldTypeObject,
		Properties: map[string]config.FieldConfig{
			"street": {Type: config.FieldTypeString, Required: true},
			"city":   {Type: config.FieldTypeString, Required: true},
			"zip":    {Type: config.FieldTypeString, Pattern: `^\d{5}(-\d{4})?$`},
		},
	}

	tests := []struct {
		name    string
		value   interface{}
		wantErr bool
		errCnt  int
	}{
		{
			name: "valid full address",
			value: map[string]interface{}{
				"street": "123 Main St",
				"city":   "New York",
				"zip":    "10001",
			},
			wantErr: false,
		},
		{
			name: "missing required field",
			value: map[string]interface{}{
				"street": "123 Main St",
			},
			wantErr: true,
			errCnt:  1, // missing city
		},
		{
			name: "invalid zip pattern",
			value: map[string]interface{}{
				"street": "123 Main St",
				"city":   "New York",
				"zip":    "invalid",
			},
			wantErr: true,
			errCnt:  1,
		},
		{
			name: "valid zip with extension",
			value: map[string]interface{}{
				"street": "123 Main St",
				"city":   "New York",
				"zip":    "10001-1234",
			},
			wantErr: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			errors := v.ValidateField(field, "address", tt.value)
			hasErr := len(errors) > 0
			if hasErr != tt.wantErr {
				t.Errorf("ValidateField() hasErr = %v, wantErr %v, errors: %v", hasErr, tt.wantErr, errors)
			}
			if tt.errCnt > 0 && len(errors) != tt.errCnt {
				t.Errorf("Expected %d errors, got %d: %v", tt.errCnt, len(errors), errors)
			}
		})
	}
}

func TestValidateField_NestedArray(t *testing.T) {
	schema := createTestSchemaConfig()
	v := NewValidator(schema)

	field := &config.FieldConfig{
		Type: config.FieldTypeArray,
		Items: &config.FieldConfig{
			Type:      config.FieldTypeString,
			MinLength: intPtr(1),
		},
	}

	tests := []struct {
		name    string
		value   interface{}
		wantErr bool
		errCnt  int
	}{
		{
			name:    "valid array",
			value:   []interface{}{"tag1", "tag2", "tag3"},
			wantErr: false,
		},
		{
			name:    "empty array",
			value:   []interface{}{},
			wantErr: false,
		},
		{
			name:    "invalid item type",
			value:   []interface{}{"valid", 123, "valid"},
			wantErr: true,
			errCnt:  1,
		},
		{
			name:    "invalid item min length",
			value:   []interface{}{"valid", "", "valid"},
			wantErr: true,
			errCnt:  1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			errors := v.ValidateField(field, "tags", tt.value)
			hasErr := len(errors) > 0
			if hasErr != tt.wantErr {
				t.Errorf("ValidateField() hasErr = %v, wantErr %v, errors: %v", hasErr, tt.wantErr, errors)
			}
			if tt.errCnt > 0 && len(errors) != tt.errCnt {
				t.Errorf("Expected %d errors, got %d: %v", tt.errCnt, len(errors), errors)
			}
		})
	}
}

func TestValidateField_Reference(t *testing.T) {
	schema := createTestSchemaConfig()
	v := NewValidator(schema)

	t.Run("objectId type with ref", func(t *testing.T) {
		field := &config.FieldConfig{
			Type: config.FieldTypeObjectID,
			Ref:  "users",
		}

		tests := []struct {
			name    string
			value   interface{}
			wantErr bool
		}{
			{"valid objectId reference", "507f1f77bcf86cd799439011", false},
			{"uuid not valid for objectId type", "550e8400-e29b-41d4-a716-446655440000", true},
			{"invalid reference format", "invalid-id", true},
			{"not a string", 12345, true},
		}

		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				errors := v.ValidateField(field, "manager_id", tt.value)
				hasErr := len(errors) > 0
				if hasErr != tt.wantErr {
					t.Errorf("ValidateField() hasErr = %v, wantErr %v, errors: %v", hasErr, tt.wantErr, errors)
				}
			})
		}
	})

	t.Run("uuid type with ref", func(t *testing.T) {
		field := &config.FieldConfig{
			Type: config.FieldTypeUUID,
			Ref:  "users",
		}

		tests := []struct {
			name    string
			value   interface{}
			wantErr bool
		}{
			{"valid uuid reference", "550e8400-e29b-41d4-a716-446655440000", false},
			{"objectId not valid for uuid type", "507f1f77bcf86cd799439011", true},
			{"invalid reference format", "invalid-id", true},
		}

		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				errors := v.ValidateField(field, "external_ref", tt.value)
				hasErr := len(errors) > 0
				if hasErr != tt.wantErr {
					t.Errorf("ValidateField() hasErr = %v, wantErr %v, errors: %v", hasErr, tt.wantErr, errors)
				}
			})
		}
	})

	t.Run("string type with ref accepts both formats", func(t *testing.T) {
		field := &config.FieldConfig{
			Type: config.FieldTypeString,
			Ref:  "users",
		}

		tests := []struct {
			name    string
			value   interface{}
			wantErr bool
		}{
			{"valid objectId string ref", "507f1f77bcf86cd799439011", false},
			{"valid uuid string ref", "550e8400-e29b-41d4-a716-446655440000", false},
			{"invalid ref format", "invalid-id", true},
		}

		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				errors := v.ValidateField(field, "generic_ref", tt.value)
				hasErr := len(errors) > 0
				if hasErr != tt.wantErr {
					t.Errorf("ValidateField() hasErr = %v, wantErr %v, errors: %v", hasErr, tt.wantErr, errors)
				}
			})
		}
	})
}

func TestValidateUpdate_ImmutableFields(t *testing.T) {
	schema := createTestSchemaConfig()
	v := NewValidator(schema)

	oldDoc := map[string]interface{}{
		"name":       "John",
		"email":      "john@example.com",
		"tenant_id":  "507f1f77bcf86cd799439011",
		"role":       "admin",
		"created_at": time.Now(),
	}

	tests := []struct {
		name    string
		newDoc  map[string]interface{}
		wantErr bool
		errCode ValidationErrorCode
	}{
		{
			name: "no immutable field change",
			newDoc: map[string]interface{}{
				"name":       "John Updated",
				"email":      "john.updated@example.com",
				"tenant_id":  "507f1f77bcf86cd799439011",
				"role":       "admin",
				"created_at": oldDoc["created_at"],
			},
			wantErr: false,
		},
		{
			name: "immutable tenant_id changed",
			newDoc: map[string]interface{}{
				"name":       "John",
				"email":      "john@example.com",
				"tenant_id":  "507f1f77bcf86cd799439012", // Different!
				"role":       "admin",
				"created_at": oldDoc["created_at"],
			},
			wantErr: true,
			errCode: ErrImmutable,
		},
		{
			name: "immutable created_at changed",
			newDoc: map[string]interface{}{
				"name":       "John",
				"email":      "john@example.com",
				"tenant_id":  "507f1f77bcf86cd799439011",
				"role":       "admin",
				"created_at": time.Now().Add(time.Hour), // Different!
			},
			wantErr: true,
			errCode: ErrImmutable,
		},
		{
			name: "immutable field removed",
			newDoc: map[string]interface{}{
				"name":  "John",
				"email": "john@example.com",
				"role":  "admin",
				// tenant_id removed!
			},
			wantErr: true,
			errCode: ErrImmutable,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			errors := v.ValidateUpdate("users", oldDoc, tt.newDoc)
			hasErr := HasErrors(errors)
			if hasErr != tt.wantErr {
				t.Errorf("ValidateUpdate() hasErr = %v, wantErr %v, errors: %v", hasErr, tt.wantErr, ErrorsToStrings(errors))
			}
			if tt.wantErr && tt.errCode != "" {
				immutableErrors := FilterByCode(errors, tt.errCode)
				if len(immutableErrors) == 0 {
					t.Errorf("Expected error code %s, got: %v", tt.errCode, errors)
				}
			}
		})
	}
}

func TestValidateUpdate_UnknownCollection(t *testing.T) {
	schema := createTestSchemaConfig()
	v := NewValidator(schema)

	errors := v.ValidateUpdate("unknown", map[string]interface{}{}, map[string]interface{}{})

	if len(errors) != 1 {
		t.Fatalf("Expected 1 error, got %d", len(errors))
	}
	if errors[0].Code != ErrUnknownCollection {
		t.Errorf("Expected code %s, got %s", ErrUnknownCollection, errors[0].Code)
	}
}

func TestValidatePartialDocument(t *testing.T) {
	schema := createTestSchemaConfig()
	v := NewValidator(schema)

	tests := []struct {
		name    string
		doc     map[string]interface{}
		wantErr bool
	}{
		{
			name:    "valid partial update",
			doc:     map[string]interface{}{"name": "Updated Name"},
			wantErr: false,
		},
		{
			name:    "invalid field type in partial",
			doc:     map[string]interface{}{"age": "not a number"},
			wantErr: true,
		},
		{
			name:    "partial with computed field (should skip)",
			doc:     map[string]interface{}{"computed_field": "anything"},
			wantErr: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			errors := v.ValidatePartialDocument("users", tt.doc)
			hasErr := len(errors) > 0
			if hasErr != tt.wantErr {
				t.Errorf("ValidatePartialDocument() hasErr = %v, wantErr %v, errors: %v", hasErr, tt.wantErr, errors)
			}
		})
	}
}

func TestValidateDocument_SkipsComputedFields(t *testing.T) {
	schema := createTestSchemaConfig()
	v := NewValidator(schema)

	doc := map[string]interface{}{
		"name":           "John",
		"email":          "john@example.com",
		"tenant_id":      "507f1f77bcf86cd799439011",
		"role":           "admin",
		"computed_field": "should be ignored",
	}

	errors := v.ValidateDocument("users", doc)
	if len(errors) != 0 {
		t.Errorf("Expected no errors (computed field should be skipped), got: %v", errors)
	}
}

func TestValidateDocument_SkipsIDField(t *testing.T) {
	schema := createTestSchemaConfig()
	v := NewValidator(schema)

	doc := map[string]interface{}{
		"_id":       "any-value-should-work",
		"name":      "John",
		"email":     "john@example.com",
		"tenant_id": "507f1f77bcf86cd799439011",
		"role":      "admin",
	}

	errors := v.ValidateDocument("users", doc)
	if len(errors) != 0 {
		t.Errorf("Expected no errors (_id should be skipped), got: %v", errors)
	}
}

func TestHelperFunctions(t *testing.T) {
	t.Run("HasErrors", func(t *testing.T) {
		if HasErrors(nil) {
			t.Error("HasErrors(nil) should return false")
		}
		if HasErrors([]ValidationError{}) {
			t.Error("HasErrors([]) should return false")
		}
		if !HasErrors([]ValidationError{{Field: "test", Code: ErrRequired, Message: "error"}}) {
			t.Error("HasErrors with errors should return true")
		}
	})

	t.Run("ErrorsToStrings", func(t *testing.T) {
		errors := []ValidationError{
			{Field: "name", Code: ErrRequired, Message: "name is required"},
			{Field: "email", Code: ErrFormat, Message: "invalid email"},
		}
		strs := ErrorsToStrings(errors)
		if len(strs) != 2 {
			t.Errorf("Expected 2 strings, got %d", len(strs))
		}
	})

	t.Run("FirstError", func(t *testing.T) {
		if FirstError(nil) != nil {
			t.Error("FirstError(nil) should return nil")
		}
		if FirstError([]ValidationError{}) != nil {
			t.Error("FirstError([]) should return nil")
		}
		errors := []ValidationError{
			{Field: "first", Code: ErrRequired, Message: "first"},
			{Field: "second", Code: ErrRequired, Message: "second"},
		}
		first := FirstError(errors)
		if first == nil || first.Field != "first" {
			t.Error("FirstError should return first error")
		}
	})

	t.Run("FilterByField", func(t *testing.T) {
		errors := []ValidationError{
			{Field: "name", Code: ErrRequired, Message: "error"},
			{Field: "address.city", Code: ErrRequired, Message: "error"},
			{Field: "address.zip", Code: ErrPattern, Message: "error"},
			{Field: "tags[0]", Code: ErrMinLength, Message: "error"},
			{Field: "email", Code: ErrFormat, Message: "error"},
		}

		nameErrors := FilterByField(errors, "name")
		if len(nameErrors) != 1 {
			t.Errorf("Expected 1 name error, got %d", len(nameErrors))
		}

		addressErrors := FilterByField(errors, "address")
		if len(addressErrors) != 2 {
			t.Errorf("Expected 2 address errors, got %d", len(addressErrors))
		}

		tagsErrors := FilterByField(errors, "tags")
		if len(tagsErrors) != 1 {
			t.Errorf("Expected 1 tags error, got %d", len(tagsErrors))
		}
	})

	t.Run("FilterByCode", func(t *testing.T) {
		errors := []ValidationError{
			{Field: "name", Code: ErrRequired, Message: "error"},
			{Field: "email", Code: ErrRequired, Message: "error"},
			{Field: "zip", Code: ErrPattern, Message: "error"},
		}

		requiredErrors := FilterByCode(errors, ErrRequired)
		if len(requiredErrors) != 2 {
			t.Errorf("Expected 2 REQUIRED errors, got %d", len(requiredErrors))
		}

		patternErrors := FilterByCode(errors, ErrPattern)
		if len(patternErrors) != 1 {
			t.Errorf("Expected 1 PATTERN error, got %d", len(patternErrors))
		}
	})
}

func TestValidationError_Error(t *testing.T) {
	err := ValidationError{
		Field:   "name",
		Code:    ErrRequired,
		Message: "name is required",
	}

	errStr := err.Error()
	if errStr != "name: name is required" {
		t.Errorf("ValidationError.Error() = %s, want 'name: name is required'", errStr)
	}
}

func TestIsNumber(t *testing.T) {
	tests := []struct {
		name     string
		value    interface{}
		expected bool
	}{
		{"int", 42, true},
		{"int8", int8(42), true},
		{"int16", int16(42), true},
		{"int32", int32(42), true},
		{"int64", int64(42), true},
		{"uint", uint(42), true},
		{"uint8", uint8(42), true},
		{"uint16", uint16(42), true},
		{"uint32", uint32(42), true},
		{"uint64", uint64(42), true},
		{"float32", float32(3.14), true},
		{"float64", 3.14, true},
		{"string", "42", false},
		{"bool", true, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := isNumber(tt.value); got != tt.expected {
				t.Errorf("isNumber() = %v, want %v", got, tt.expected)
			}
		})
	}
}

func TestIsInteger(t *testing.T) {
	tests := []struct {
		name     string
		value    interface{}
		expected bool
	}{
		{"int", 42, true},
		{"int64", int64(42), true},
		{"float64 whole", 42.0, true},
		{"float64 fractional", 42.5, false},
		{"float32 whole", float32(42.0), true},
		{"float32 fractional", float32(42.5), false},
		{"string", "42", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := isInteger(tt.value); got != tt.expected {
				t.Errorf("isInteger() = %v, want %v", got, tt.expected)
			}
		})
	}
}

func TestIsISO8601(t *testing.T) {
	tests := []struct {
		name     string
		value    string
		expected bool
	}{
		{"RFC3339", "2024-01-15T10:30:00Z", true},
		{"RFC3339 with offset", "2024-01-15T10:30:00-05:00", true},
		{"RFC3339Nano", "2024-01-15T10:30:00.123456789Z", true},
		{"date only", "2024-01-15", true},
		{"datetime no tz", "2024-01-15T10:30:00", true},
		{"invalid", "not-a-date", false},
		{"empty", "", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := isISO8601(tt.value); got != tt.expected {
				t.Errorf("isISO8601() = %v, want %v", got, tt.expected)
			}
		})
	}
}

func TestIsValidObjectIDFormat(t *testing.T) {
	tests := []struct {
		name     string
		value    interface{}
		expected bool
	}{
		{"valid 24 hex", "507f1f77bcf86cd799439011", true},
		{"valid uppercase", "507F1F77BCF86CD799439011", true},
		{"too short", "507f1f77bcf86cd79943901", false},
		{"too long", "507f1f77bcf86cd7994390111", false},
		{"invalid char", "507f1f77bcf86cd79943901g", false},
		{"not string", 123, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := isValidObjectIDFormat(tt.value); got != tt.expected {
				t.Errorf("isValidObjectIDFormat() = %v, want %v", got, tt.expected)
			}
		})
	}
}

func TestIsValidUUIDFormat(t *testing.T) {
	tests := []struct {
		name     string
		value    interface{}
		expected bool
	}{
		{"valid lowercase", "550e8400-e29b-41d4-a716-446655440000", true},
		{"valid uppercase", "550E8400-E29B-41D4-A716-446655440000", true},
		{"no dashes", "550e8400e29b41d4a716446655440000", false},
		{"wrong format", "550e8400-e29b-41d4-a716-44665544", false},
		{"not string", 123, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := isValidUUIDFormat(tt.value); got != tt.expected {
				t.Errorf("isValidUUIDFormat() = %v, want %v", got, tt.expected)
			}
		})
	}
}

func TestIsValidEmail(t *testing.T) {
	tests := []struct {
		name     string
		value    string
		expected bool
	}{
		{"simple", "user@example.com", true},
		{"with plus", "user+tag@example.com", true},
		{"with dot", "user.name@example.com", true},
		{"subdomain", "user@sub.example.com", true},
		{"no @", "userexample.com", false},
		{"no domain", "user@", false},
		{"no user", "@example.com", false},
		{"empty", "", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := isValidEmail(tt.value); got != tt.expected {
				t.Errorf("isValidEmail() = %v, want %v", got, tt.expected)
			}
		})
	}
}

func TestIsValidURL(t *testing.T) {
	tests := []struct {
		name     string
		value    string
		expected bool
	}{
		{"http", "http://example.com", true},
		{"https", "https://example.com", true},
		{"with path", "https://example.com/path", true},
		{"with query", "https://example.com?q=1", true},
		{"no scheme", "example.com", false},
		{"empty", "", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := isValidURL(tt.value); got != tt.expected {
				t.Errorf("isValidURL() = %v, want %v", got, tt.expected)
			}
		})
	}
}

func TestToFloat64(t *testing.T) {
	tests := []struct {
		name     string
		value    interface{}
		expected float64
	}{
		{"int", 42, 42.0},
		{"int8", int8(42), 42.0},
		{"int16", int16(42), 42.0},
		{"int32", int32(42), 42.0},
		{"int64", int64(42), 42.0},
		{"uint", uint(42), 42.0},
		{"uint8", uint8(42), 42.0},
		{"uint16", uint16(42), 42.0},
		{"uint32", uint32(42), 42.0},
		{"uint64", uint64(42), 42.0},
		{"float32", float32(3.14), 3.14},
		{"float64", 3.14, 3.14},
		{"string", "42", 0.0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := toFloat64(tt.value)
			// For float32, we need approximate comparison
			if tt.name == "float32" {
				if got < 3.13 || got > 3.15 {
					t.Errorf("toFloat64() = %v, want approximately %v", got, tt.expected)
				}
			} else if got != tt.expected {
				t.Errorf("toFloat64() = %v, want %v", got, tt.expected)
			}
		})
	}
}

// Benchmark tests
func BenchmarkValidateDocument(b *testing.B) {
	schema := createTestSchemaConfig()
	v := NewValidator(schema)

	doc := map[string]interface{}{
		"name":      "John Doe",
		"email":     "john@example.com",
		"age":       30,
		"score":     85.5,
		"active":    true,
		"tenant_id": "507f1f77bcf86cd799439011",
		"role":      "admin",
		"tags":      []interface{}{"tag1", "tag2"},
		"address": map[string]interface{}{
			"street": "123 Main St",
			"city":   "New York",
			"zip":    "10001",
		},
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		v.ValidateDocument("users", doc)
	}
}

func BenchmarkValidateField_String(b *testing.B) {
	schema := createTestSchemaConfig()
	v := NewValidator(schema)

	field := &config.FieldConfig{
		Type:      config.FieldTypeString,
		MinLength: intPtr(5),
		MaxLength: intPtr(100),
		Pattern:   `^[a-zA-Z\s]+$`,
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		v.ValidateField(field, "name", "John Doe")
	}
}

func BenchmarkValidateField_Number(b *testing.B) {
	schema := createTestSchemaConfig()
	v := NewValidator(schema)

	field := &config.FieldConfig{
		Type: config.FieldTypeNumber,
		Min:  floatPtr(0),
		Max:  floatPtr(100),
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		v.ValidateField(field, "score", 85.5)
	}
}
