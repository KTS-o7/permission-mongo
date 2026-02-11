// Package schema provides schema validation for Permission Mongo collections.
package schema

import (
	"fmt"
	"math"
	"net/url"
	"reflect"
	"regexp"
	"strings"
	"time"

	"go.mongodb.org/mongo-driver/bson/primitive"

	"github.com/permission-mongo/permission-mongo/pkg/config"
)

// ValidationErrorCode represents specific validation error types.
type ValidationErrorCode string

const (
	// Type errors
	ErrTypeMismatch ValidationErrorCode = "TYPE_MISMATCH"

	// Required errors
	ErrRequired ValidationErrorCode = "REQUIRED"

	// String constraint errors
	ErrMinLength ValidationErrorCode = "MIN_LENGTH"
	ErrMaxLength ValidationErrorCode = "MAX_LENGTH"
	ErrPattern   ValidationErrorCode = "PATTERN"
	ErrFormat    ValidationErrorCode = "FORMAT"

	// Number constraint errors
	ErrMin ValidationErrorCode = "MIN"
	ErrMax ValidationErrorCode = "MAX"

	// Array constraint errors
	ErrMinItems    ValidationErrorCode = "MIN_ITEMS"
	ErrMaxItems    ValidationErrorCode = "MAX_ITEMS"
	ErrUniqueItems ValidationErrorCode = "UNIQUE_ITEMS"

	// Enum errors
	ErrEnum ValidationErrorCode = "ENUM"

	// Immutable errors
	ErrImmutable ValidationErrorCode = "IMMUTABLE"

	// Reference errors
	ErrInvalidRef ValidationErrorCode = "INVALID_REF"

	// Collection errors
	ErrUnknownCollection ValidationErrorCode = "UNKNOWN_COLLECTION"
	ErrUnknownField      ValidationErrorCode = "UNKNOWN_FIELD"
)

// ValidationError represents a single validation error.
type ValidationError struct {
	Field   string              `json:"field"`
	Code    ValidationErrorCode `json:"code"`
	Message string              `json:"message"`
	Value   interface{}         `json:"value,omitempty"`
}

// Error implements the error interface.
func (e ValidationError) Error() string {
	return fmt.Sprintf("%s: %s", e.Field, e.Message)
}

// Validator validates documents against schema definitions.
type Validator struct {
	schema *config.SchemaConfig
}

// NewValidator creates a new Validator with the given schema configuration.
func NewValidator(schema *config.SchemaConfig) *Validator {
	return &Validator{
		schema: schema,
	}
}

// ValidateDocument validates a document for a collection.
// Returns a slice of ValidationErrors; empty slice means valid.
func (v *Validator) ValidateDocument(collection string, doc map[string]interface{}) []ValidationError {
	var errors []ValidationError

	collConfig, ok := v.schema.GetCollection(collection)
	if !ok {
		errors = append(errors, ValidationError{
			Field:   "",
			Code:    ErrUnknownCollection,
			Message: fmt.Sprintf("unknown collection: %s", collection),
		})
		return errors
	}

	// Validate required fields
	for name, field := range collConfig.Fields {
		if field.Required {
			val, exists := doc[name]
			if !exists || val == nil {
				errors = append(errors, ValidationError{
					Field:   name,
					Code:    ErrRequired,
					Message: fmt.Sprintf("field '%s' is required", name),
				})
			}
		}
	}

	// Validate each field in the document
	for name, value := range doc {
		// Skip _id field - it's auto-generated
		if name == "_id" {
			continue
		}

		field, exists := collConfig.Fields[name]
		if !exists {
			// Skip unknown fields (schema may allow extra fields)
			continue
		}

		// Skip computed fields - they are auto-generated
		if field.Computed != nil {
			continue
		}

		// Skip nil values for non-required fields
		if value == nil && !field.Required {
			continue
		}

		fieldErrors := v.ValidateField(&field, name, value)
		errors = append(errors, fieldErrors...)
	}

	return errors
}

// ValidateField validates a single field value against its configuration.
func (v *Validator) ValidateField(field *config.FieldConfig, name string, value interface{}) []ValidationError {
	var errors []ValidationError

	// Handle nil value
	if value == nil {
		if field.Required {
			errors = append(errors, ValidationError{
				Field:   name,
				Code:    ErrRequired,
				Message: fmt.Sprintf("field '%s' is required", name),
			})
		}
		return errors
	}

	// Type validation
	typeErrors := v.validateType(field, name, value)
	if len(typeErrors) > 0 {
		return typeErrors // Return early on type mismatch
	}

	// Constraint validation based on type
	switch field.Type {
	case config.FieldTypeString:
		errors = append(errors, v.validateStringConstraints(field, name, value.(string))...)
	case config.FieldTypeNumber, config.FieldTypeInteger:
		errors = append(errors, v.validateNumberConstraints(field, name, value)...)
	case config.FieldTypeArray:
		arr := value.([]interface{})
		errors = append(errors, v.validateArrayConstraints(field, name, arr)...)
	case config.FieldTypeObject:
		obj := value.(map[string]interface{})
		errors = append(errors, v.validateObjectConstraints(field, name, obj)...)
	case config.FieldTypeObjectID:
		errors = append(errors, v.validateObjectID(name, value)...)
	case config.FieldTypeUUID:
		errors = append(errors, v.validateUUID(name, value)...)
	}

	// Enum validation (applies to any type)
	if len(field.Enum) > 0 {
		errors = append(errors, v.validateEnum(field, name, value)...)
	}

	// Reference validation (check format only)
	if field.Ref != "" {
		errors = append(errors, v.validateRef(field, name, value)...)
	}

	return errors
}

// ValidateUpdate validates an update against the old document.
// Checks that immutable fields have not been changed.
func (v *Validator) ValidateUpdate(collection string, oldDoc, newDoc map[string]interface{}) []ValidationError {
	var errors []ValidationError

	collConfig, ok := v.schema.GetCollection(collection)
	if !ok {
		errors = append(errors, ValidationError{
			Field:   "",
			Code:    ErrUnknownCollection,
			Message: fmt.Sprintf("unknown collection: %s", collection),
		})
		return errors
	}

	// First validate the new document
	docErrors := v.ValidateDocument(collection, newDoc)
	errors = append(errors, docErrors...)

	// Check immutable fields
	for name, field := range collConfig.Fields {
		if !field.Immutable {
			continue
		}

		oldVal, oldExists := oldDoc[name]
		newVal, newExists := newDoc[name]

		// If field didn't exist before and doesn't exist now, skip
		if !oldExists && !newExists {
			continue
		}

		// If field existed before and is being removed or changed
		if oldExists {
			if !newExists {
				errors = append(errors, ValidationError{
					Field:   name,
					Code:    ErrImmutable,
					Message: fmt.Sprintf("field '%s' is immutable and cannot be removed", name),
					Value:   oldVal,
				})
				continue
			}

			if !reflect.DeepEqual(oldVal, newVal) {
				errors = append(errors, ValidationError{
					Field:   name,
					Code:    ErrImmutable,
					Message: fmt.Sprintf("field '%s' is immutable and cannot be changed", name),
					Value:   newVal,
				})
			}
		}
	}

	return errors
}

// validateType checks if the value matches the expected type.
func (v *Validator) validateType(field *config.FieldConfig, name string, value interface{}) []ValidationError {
	var errors []ValidationError

	switch field.Type {
	case config.FieldTypeString:
		if _, ok := value.(string); !ok {
			errors = append(errors, ValidationError{
				Field:   name,
				Code:    ErrTypeMismatch,
				Message: fmt.Sprintf("field '%s' must be a string, got %T", name, value),
				Value:   value,
			})
		}

	case config.FieldTypeNumber:
		if !isNumber(value) {
			errors = append(errors, ValidationError{
				Field:   name,
				Code:    ErrTypeMismatch,
				Message: fmt.Sprintf("field '%s' must be a number, got %T", name, value),
				Value:   value,
			})
		}

	case config.FieldTypeInteger:
		if !isInteger(value) {
			errors = append(errors, ValidationError{
				Field:   name,
				Code:    ErrTypeMismatch,
				Message: fmt.Sprintf("field '%s' must be an integer, got %T", name, value),
				Value:   value,
			})
		}

	case config.FieldTypeBoolean:
		if _, ok := value.(bool); !ok {
			errors = append(errors, ValidationError{
				Field:   name,
				Code:    ErrTypeMismatch,
				Message: fmt.Sprintf("field '%s' must be a boolean, got %T", name, value),
				Value:   value,
			})
		}

	case config.FieldTypeDate:
		if !isDate(value) {
			errors = append(errors, ValidationError{
				Field:   name,
				Code:    ErrTypeMismatch,
				Message: fmt.Sprintf("field '%s' must be a date (time.Time or ISO8601 string), got %T", name, value),
				Value:   value,
			})
		}

	case config.FieldTypeObjectID:
		if !isValidObjectIDFormat(value) {
			errors = append(errors, ValidationError{
				Field:   name,
				Code:    ErrTypeMismatch,
				Message: fmt.Sprintf("field '%s' must be a valid ObjectId (24 hex chars), got %v", name, value),
				Value:   value,
			})
		}

	case config.FieldTypeUUID:
		if !isValidUUIDFormat(value) {
			errors = append(errors, ValidationError{
				Field:   name,
				Code:    ErrTypeMismatch,
				Message: fmt.Sprintf("field '%s' must be a valid UUID string, got %v", name, value),
				Value:   value,
			})
		}

	case config.FieldTypeArray:
		if _, ok := value.([]interface{}); !ok {
			errors = append(errors, ValidationError{
				Field:   name,
				Code:    ErrTypeMismatch,
				Message: fmt.Sprintf("field '%s' must be an array, got %T", name, value),
				Value:   value,
			})
		}

	case config.FieldTypeObject:
		if _, ok := value.(map[string]interface{}); !ok {
			errors = append(errors, ValidationError{
				Field:   name,
				Code:    ErrTypeMismatch,
				Message: fmt.Sprintf("field '%s' must be an object, got %T", name, value),
				Value:   value,
			})
		}

	case config.FieldTypeAny:
		// Any type is always valid
	}

	return errors
}

// validateStringConstraints validates string-specific constraints.
func (v *Validator) validateStringConstraints(field *config.FieldConfig, name string, value string) []ValidationError {
	var errors []ValidationError

	// Min length
	if field.MinLength != nil && len(value) < *field.MinLength {
		errors = append(errors, ValidationError{
			Field:   name,
			Code:    ErrMinLength,
			Message: fmt.Sprintf("field '%s' must be at least %d characters long, got %d", name, *field.MinLength, len(value)),
			Value:   value,
		})
	}

	// Max length
	if field.MaxLength != nil && len(value) > *field.MaxLength {
		errors = append(errors, ValidationError{
			Field:   name,
			Code:    ErrMaxLength,
			Message: fmt.Sprintf("field '%s' must be at most %d characters long, got %d", name, *field.MaxLength, len(value)),
			Value:   value,
		})
	}

	// Pattern
	if field.Pattern != "" {
		re, err := regexp.Compile(field.Pattern)
		if err == nil && !re.MatchString(value) {
			errors = append(errors, ValidationError{
				Field:   name,
				Code:    ErrPattern,
				Message: fmt.Sprintf("field '%s' must match pattern '%s'", name, field.Pattern),
				Value:   value,
			})
		}
	}

	// Format
	if field.Format != "" {
		formatErr := v.validateFormat(field.Format, name, value)
		if formatErr != nil {
			errors = append(errors, *formatErr)
		}
	}

	return errors
}

// validateFormat validates string format constraints.
func (v *Validator) validateFormat(format, name, value string) *ValidationError {
	switch format {
	case "email":
		if !isValidEmail(value) {
			return &ValidationError{
				Field:   name,
				Code:    ErrFormat,
				Message: fmt.Sprintf("field '%s' must be a valid email address", name),
				Value:   value,
			}
		}
	case "url":
		if !isValidURL(value) {
			return &ValidationError{
				Field:   name,
				Code:    ErrFormat,
				Message: fmt.Sprintf("field '%s' must be a valid URL", name),
				Value:   value,
			}
		}
	}
	return nil
}

// validateNumberConstraints validates number-specific constraints.
func (v *Validator) validateNumberConstraints(field *config.FieldConfig, name string, value interface{}) []ValidationError {
	var errors []ValidationError

	numVal := toFloat64(value)

	// Min
	if field.Min != nil && numVal < *field.Min {
		errors = append(errors, ValidationError{
			Field:   name,
			Code:    ErrMin,
			Message: fmt.Sprintf("field '%s' must be >= %v, got %v", name, *field.Min, numVal),
			Value:   value,
		})
	}

	// Max
	if field.Max != nil && numVal > *field.Max {
		errors = append(errors, ValidationError{
			Field:   name,
			Code:    ErrMax,
			Message: fmt.Sprintf("field '%s' must be <= %v, got %v", name, *field.Max, numVal),
			Value:   value,
		})
	}

	return errors
}

// validateArrayConstraints validates array-specific constraints.
func (v *Validator) validateArrayConstraints(field *config.FieldConfig, name string, arr []interface{}) []ValidationError {
	var errors []ValidationError

	// Note: MinItems, MaxItems, UniqueItems would be added to FieldConfig if needed
	// For now, we validate array items if Items config is present

	// Validate items if item schema is defined
	if field.Items != nil {
		for i, item := range arr {
			itemName := fmt.Sprintf("%s[%d]", name, i)
			itemErrors := v.ValidateField(field.Items, itemName, item)
			errors = append(errors, itemErrors...)
		}
	}

	return errors
}

// validateObjectConstraints validates object-specific constraints.
func (v *Validator) validateObjectConstraints(field *config.FieldConfig, name string, obj map[string]interface{}) []ValidationError {
	var errors []ValidationError

	if field.Properties == nil {
		return errors
	}

	// Validate required properties
	for propName, propField := range field.Properties {
		if propField.Required {
			val, exists := obj[propName]
			if !exists || val == nil {
				errors = append(errors, ValidationError{
					Field:   fmt.Sprintf("%s.%s", name, propName),
					Code:    ErrRequired,
					Message: fmt.Sprintf("field '%s.%s' is required", name, propName),
				})
			}
		}
	}

	// Validate each property
	for propName, value := range obj {
		propField, exists := field.Properties[propName]
		if !exists {
			continue // Skip unknown properties
		}

		// Skip nil values for non-required properties
		if value == nil && !propField.Required {
			continue
		}

		fullName := fmt.Sprintf("%s.%s", name, propName)
		propErrors := v.ValidateField(&propField, fullName, value)
		errors = append(errors, propErrors...)
	}

	return errors
}

// validateObjectID validates ObjectId format.
func (v *Validator) validateObjectID(name string, value interface{}) []ValidationError {
	// Type check already done in validateType
	return nil
}

// validateUUID validates UUID format.
func (v *Validator) validateUUID(name string, value interface{}) []ValidationError {
	// Type check already done in validateType
	return nil
}

// validateEnum validates that the value is one of the allowed enum values.
func (v *Validator) validateEnum(field *config.FieldConfig, name string, value interface{}) []ValidationError {
	var errors []ValidationError

	for _, allowed := range field.Enum {
		if reflect.DeepEqual(value, allowed) {
			return errors // Value found in enum
		}
	}

	errors = append(errors, ValidationError{
		Field:   name,
		Code:    ErrEnum,
		Message: fmt.Sprintf("field '%s' must be one of %v", name, field.Enum),
		Value:   value,
	})

	return errors
}

// validateRef validates reference format (just checks ID format for now).
func (v *Validator) validateRef(field *config.FieldConfig, name string, value interface{}) []ValidationError {
	var errors []ValidationError

	// For reference validation, we just check that the value is a valid ID format
	// Actual reference existence check is deferred to database layer
	str, ok := value.(string)
	if !ok {
		errors = append(errors, ValidationError{
			Field:   name,
			Code:    ErrInvalidRef,
			Message: fmt.Sprintf("field '%s' must be a string reference to '%s'", name, field.Ref),
			Value:   value,
		})
		return errors
	}

	// Check if it's a valid ObjectId or UUID format
	if !isValidObjectIDFormat(str) && !isValidUUIDFormat(str) {
		errors = append(errors, ValidationError{
			Field:   name,
			Code:    ErrInvalidRef,
			Message: fmt.Sprintf("field '%s' must be a valid ObjectId or UUID reference to '%s'", name, field.Ref),
			Value:   value,
		})
	}

	return errors
}

// Helper functions

// isNumber checks if value is a numeric type.
func isNumber(value interface{}) bool {
	switch value.(type) {
	case int, int8, int16, int32, int64,
		uint, uint8, uint16, uint32, uint64,
		float32, float64:
		return true
	default:
		return false
	}
}

// isInteger checks if value is an integer (no fractional part).
func isInteger(value interface{}) bool {
	switch v := value.(type) {
	case int, int8, int16, int32, int64,
		uint, uint8, uint16, uint32, uint64:
		return true
	case float32:
		return float32(int64(v)) == v
	case float64:
		return math.Floor(v) == v
	default:
		return false
	}
}

// isDate checks if value is a valid date.
func isDate(value interface{}) bool {
	switch v := value.(type) {
	case time.Time:
		return true
	case primitive.DateTime:
		return true
	case string:
		return isISO8601(v)
	default:
		return false
	}
}

// isISO8601 checks if a string is a valid ISO8601 date.
func isISO8601(s string) bool {
	formats := []string{
		time.RFC3339,
		time.RFC3339Nano,
		"2006-01-02",
		"2006-01-02T15:04:05",
		"2006-01-02T15:04:05Z",
		"2006-01-02T15:04:05-07:00",
	}

	for _, format := range formats {
		if _, err := time.Parse(format, s); err == nil {
			return true
		}
	}
	return false
}

// objectIDRegex matches MongoDB ObjectId format (24 hex characters).
var objectIDRegex = regexp.MustCompile(`^[a-fA-F0-9]{24}$`)

// isValidObjectIDFormat checks if value is a valid ObjectId format.
func isValidObjectIDFormat(value interface{}) bool {
	str, ok := value.(string)
	if !ok {
		return false
	}
	return objectIDRegex.MatchString(str)
}

// uuidRegex matches standard UUID format.
var uuidRegex = regexp.MustCompile(`^[a-fA-F0-9]{8}-[a-fA-F0-9]{4}-[a-fA-F0-9]{4}-[a-fA-F0-9]{4}-[a-fA-F0-9]{12}$`)

// isValidUUIDFormat checks if value is a valid UUID format.
func isValidUUIDFormat(value interface{}) bool {
	str, ok := value.(string)
	if !ok {
		return false
	}
	return uuidRegex.MatchString(str)
}

// emailRegex is a basic email validation pattern.
var emailRegex = regexp.MustCompile(`^[a-zA-Z0-9._%+\-]+@[a-zA-Z0-9.\-]+\.[a-zA-Z]{2,}$`)

// isValidEmail checks if a string is a valid email format.
func isValidEmail(s string) bool {
	return emailRegex.MatchString(s)
}

// isValidURL checks if a string is a valid URL.
func isValidURL(s string) bool {
	if s == "" {
		return false
	}
	u, err := url.Parse(s)
	if err != nil {
		return false
	}
	// Must have scheme and host
	return u.Scheme != "" && u.Host != ""
}

// toFloat64 converts a numeric value to float64.
func toFloat64(value interface{}) float64 {
	switch v := value.(type) {
	case int:
		return float64(v)
	case int8:
		return float64(v)
	case int16:
		return float64(v)
	case int32:
		return float64(v)
	case int64:
		return float64(v)
	case uint:
		return float64(v)
	case uint8:
		return float64(v)
	case uint16:
		return float64(v)
	case uint32:
		return float64(v)
	case uint64:
		return float64(v)
	case float32:
		return float64(v)
	case float64:
		return v
	default:
		return 0
	}
}

// ValidatePartialDocument validates only the fields present in a partial update document.
// Useful for PATCH-style updates where only some fields are being modified.
func (v *Validator) ValidatePartialDocument(collection string, doc map[string]interface{}) []ValidationError {
	var errors []ValidationError

	collConfig, ok := v.schema.GetCollection(collection)
	if !ok {
		errors = append(errors, ValidationError{
			Field:   "",
			Code:    ErrUnknownCollection,
			Message: fmt.Sprintf("unknown collection: %s", collection),
		})
		return errors
	}

	// Validate each field in the document (but don't check required)
	for name, value := range doc {
		// Skip _id field
		if name == "_id" {
			continue
		}

		field, exists := collConfig.Fields[name]
		if !exists {
			continue
		}

		// Skip computed fields
		if field.Computed != nil {
			continue
		}

		// Skip nil values
		if value == nil {
			continue
		}

		fieldErrors := v.ValidateField(&field, name, value)
		errors = append(errors, fieldErrors...)
	}

	return errors
}

// HasErrors returns true if the error slice contains any errors.
func HasErrors(errors []ValidationError) bool {
	return len(errors) > 0
}

// ErrorsToStrings converts validation errors to a slice of error strings.
func ErrorsToStrings(errors []ValidationError) []string {
	result := make([]string, len(errors))
	for i, err := range errors {
		result[i] = err.Error()
	}
	return result
}

// FirstError returns the first error or nil if none.
func FirstError(errors []ValidationError) *ValidationError {
	if len(errors) == 0 {
		return nil
	}
	return &errors[0]
}

// FilterByField returns only errors for a specific field.
func FilterByField(errors []ValidationError, field string) []ValidationError {
	var result []ValidationError
	for _, err := range errors {
		if err.Field == field || strings.HasPrefix(err.Field, field+".") || strings.HasPrefix(err.Field, field+"[") {
			result = append(result, err)
		}
	}
	return result
}

// FilterByCode returns only errors with a specific code.
func FilterByCode(errors []ValidationError, code ValidationErrorCode) []ValidationError {
	var result []ValidationError
	for _, err := range errors {
		if err.Code == code {
			result = append(result, err)
		}
	}
	return result
}
