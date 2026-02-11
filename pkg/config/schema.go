// Package config provides configuration parsing and management.
package config

import (
	"fmt"
	"os"
	"regexp"
	"strings"

	"gopkg.in/yaml.v3"
)

// SchemaConfig represents the complete schema configuration file.
type SchemaConfig struct {
	Version     string                      `yaml:"version"`
	Settings    SchemaSettings              `yaml:"settings"`
	Collections map[string]CollectionConfig `yaml:"collections"`
}

// SchemaSettings holds global schema settings.
type SchemaSettings struct {
	DefaultTenantField string `yaml:"default_tenant_field"`
	DefaultOwnerField  string `yaml:"default_owner_field"`
	AutoTimestamps     bool   `yaml:"auto_timestamps"`
	IDType             IDType `yaml:"id_type"`
}

// IDType represents the type of ID field to use.
type IDType string

const (
	IDTypeObjectID IDType = "objectId"
	IDTypeUUID     IDType = "uuid"
	IDTypeString   IDType = "string"
)

// CollectionConfig represents configuration for a single collection.
type CollectionConfig struct {
	Fields     map[string]FieldConfig     `yaml:"fields"`
	Indexes    []IndexConfig              `yaml:"indexes"`
	Access     AccessConfig               `yaml:"access"`
	Versioning CollectionVersioningConfig `yaml:"versioning"`
	Hierarchy  HierarchyConfig            `yaml:"hierarchy"`
}

// FieldConfig represents a field definition with all constraints.
type FieldConfig struct {
	// Basic type information
	Type     FieldType `yaml:"type"`
	Required bool      `yaml:"required"`

	// Reference to another collection
	Ref string `yaml:"ref"`

	// String constraints
	MinLength *int   `yaml:"min_length"`
	MaxLength *int   `yaml:"max_length"`
	Pattern   string `yaml:"pattern"`
	Format    string `yaml:"format"` // email, url, etc.

	// Numeric constraints
	Min *float64 `yaml:"min"`
	Max *float64 `yaml:"max"`

	// Enum values
	Enum []interface{} `yaml:"enum"`

	// Default value
	Default interface{} `yaml:"default"`

	// Auto-generation flags
	Auto       bool `yaml:"auto"`        // Auto-generate on creation
	AutoUpdate bool `yaml:"auto_update"` // Auto-update on modification
	Immutable  bool `yaml:"immutable"`   // Cannot be modified after creation

	// Array type configuration
	Items *FieldConfig `yaml:"items"`

	// Object type configuration
	Properties map[string]FieldConfig `yaml:"properties"`

	// Computed field configuration
	Computed *ComputedFieldConfig `yaml:"computed"`
}

// FieldType represents the type of a field.
type FieldType string

const (
	FieldTypeString   FieldType = "string"
	FieldTypeNumber   FieldType = "number"
	FieldTypeInteger  FieldType = "integer"
	FieldTypeBoolean  FieldType = "boolean"
	FieldTypeDate     FieldType = "date"
	FieldTypeObjectID FieldType = "objectId"
	FieldTypeUUID     FieldType = "uuid"
	FieldTypeArray    FieldType = "array"
	FieldTypeObject   FieldType = "object"
	FieldTypeAny      FieldType = "any"
)

// ValidFieldTypes contains all valid field types for validation.
var ValidFieldTypes = map[FieldType]bool{
	FieldTypeString:   true,
	FieldTypeNumber:   true,
	FieldTypeInteger:  true,
	FieldTypeBoolean:  true,
	FieldTypeDate:     true,
	FieldTypeObjectID: true,
	FieldTypeUUID:     true,
	FieldTypeArray:    true,
	FieldTypeObject:   true,
	FieldTypeAny:      true,
}

// ComputedFieldConfig represents configuration for a computed field.
type ComputedFieldConfig struct {
	Expr        interface{} `yaml:"expr"`         // MongoDB aggregation expression
	Store       bool        `yaml:"store"`        // Whether to store the computed value
	RecomputeOn []string    `yaml:"recompute_on"` // Fields that trigger recomputation
}

// IndexConfig represents an index definition.
type IndexConfig struct {
	Fields []string `yaml:"fields"`
	Order  []int    `yaml:"order"` // 1 for ascending, -1 for descending
	Unique bool     `yaml:"unique"`
	Sparse bool     `yaml:"sparse"`
	Name   string   `yaml:"name"`
}

// AccessConfig defines tenant and owner field mappings.
type AccessConfig struct {
	TenantField string `yaml:"tenant_field"`
	OwnerField  string `yaml:"owner_field"`
}

// CollectionVersioningConfig defines document versioning settings for a collection.
// This is distinct from the server-level VersioningConfig.
type CollectionVersioningConfig struct {
	Enabled       bool   `yaml:"enabled"`
	Mode          string `yaml:"mode"` // full | diff
	MaxVersions   int    `yaml:"max_versions"`
	RetentionDays int    `yaml:"retention_days"`
}

// HierarchyConfig defines user hierarchy settings.
type HierarchyConfig struct {
	UserIDField  string `yaml:"user_id_field"`
	ManagerField string `yaml:"manager_field"`
}

// schemaEnvVarRegex matches ${ENV.VAR_NAME} patterns for schema config.
var schemaEnvVarRegex = regexp.MustCompile(`\$\{ENV\.([^}]+)\}`)

// substituteSchemaEnvVars replaces ${ENV.VAR_NAME} patterns with environment variable values.
func substituteSchemaEnvVars(data []byte) []byte {
	return schemaEnvVarRegex.ReplaceAllFunc(data, func(match []byte) []byte {
		varName := schemaEnvVarRegex.FindSubmatch(match)[1]
		if value := os.Getenv(string(varName)); value != "" {
			return []byte(value)
		}
		// Return empty string if env var not set
		return []byte("")
	})
}

// substituteSchemaEnvVarsWithFunc replaces ${ENV.VAR_NAME} patterns using a custom resolver.
// This is useful for testing.
func substituteSchemaEnvVarsWithFunc(data []byte, getEnv func(string) string) []byte {
	return schemaEnvVarRegex.ReplaceAllFunc(data, func(match []byte) []byte {
		varName := schemaEnvVarRegex.FindSubmatch(match)[1]
		if value := getEnv(string(varName)); value != "" {
			return []byte(value)
		}
		return []byte("")
	})
}

// LoadSchemaConfig loads a schema configuration from a YAML file.
func LoadSchemaConfig(path string) (*SchemaConfig, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("failed to read schema file: %w", err)
	}

	return ParseSchemaConfig(data)
}

// ParseSchemaConfig parses schema configuration from YAML bytes.
func ParseSchemaConfig(data []byte) (*SchemaConfig, error) {
	// Substitute environment variables
	data = substituteSchemaEnvVars(data)

	var cfg SchemaConfig
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("failed to parse schema YAML: %w", err)
	}

	// Apply defaults
	applySchemaDefaults(&cfg)

	// Validate the configuration
	if err := validateSchemaConfig(&cfg); err != nil {
		return nil, fmt.Errorf("schema validation failed: %w", err)
	}

	return &cfg, nil
}

// ParseSchemaConfigWithEnvFunc parses schema configuration with a custom environment variable resolver.
// This is useful for testing.
func ParseSchemaConfigWithEnvFunc(data []byte, getEnv func(string) string) (*SchemaConfig, error) {
	// Substitute environment variables with custom resolver
	data = substituteSchemaEnvVarsWithFunc(data, getEnv)

	var cfg SchemaConfig
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("failed to parse schema YAML: %w", err)
	}

	// Apply defaults
	applySchemaDefaults(&cfg)

	// Validate the configuration
	if err := validateSchemaConfig(&cfg); err != nil {
		return nil, fmt.Errorf("schema validation failed: %w", err)
	}

	return &cfg, nil
}

// applySchemaDefaults sets default values for missing configuration.
func applySchemaDefaults(cfg *SchemaConfig) {
	// Default version
	if cfg.Version == "" {
		cfg.Version = "1.0"
	}

	// Default ID type
	if cfg.Settings.IDType == "" {
		cfg.Settings.IDType = IDTypeObjectID
	}

	// Apply defaults to each collection
	for name, coll := range cfg.Collections {
		// Apply default tenant/owner fields from settings
		if coll.Access.TenantField == "" && cfg.Settings.DefaultTenantField != "" {
			coll.Access.TenantField = cfg.Settings.DefaultTenantField
		}
		if coll.Access.OwnerField == "" && cfg.Settings.DefaultOwnerField != "" {
			coll.Access.OwnerField = cfg.Settings.DefaultOwnerField
		}

		// Default versioning mode
		if coll.Versioning.Enabled && coll.Versioning.Mode == "" {
			coll.Versioning.Mode = "full"
		}

		// Set default index order (ascending) if not specified
		for i := range coll.Indexes {
			if len(coll.Indexes[i].Order) == 0 && len(coll.Indexes[i].Fields) > 0 {
				coll.Indexes[i].Order = make([]int, len(coll.Indexes[i].Fields))
				for j := range coll.Indexes[i].Order {
					coll.Indexes[i].Order[j] = 1 // Default ascending
				}
			}
		}

		cfg.Collections[name] = coll
	}
}

// validateSchemaConfig validates the schema configuration.
func validateSchemaConfig(cfg *SchemaConfig) error {
	// Validate ID type
	switch cfg.Settings.IDType {
	case IDTypeObjectID, IDTypeUUID, IDTypeString, "":
		// Valid
	default:
		return fmt.Errorf("invalid id_type: %s (must be objectId, uuid, or string)", cfg.Settings.IDType)
	}

	// Validate each collection
	for collName, coll := range cfg.Collections {
		if err := validateCollectionConfig(collName, &coll); err != nil {
			return err
		}
	}

	return nil
}

// validateCollectionConfig validates a single collection configuration.
func validateCollectionConfig(collName string, coll *CollectionConfig) error {
	// Validate fields
	for fieldName, field := range coll.Fields {
		if err := validateFieldConfig(collName, fieldName, &field); err != nil {
			return err
		}
	}

	// Validate indexes
	for i, idx := range coll.Indexes {
		if len(idx.Fields) == 0 {
			return fmt.Errorf("collection %s: index %d has no fields", collName, i)
		}
		if len(idx.Order) > 0 && len(idx.Order) != len(idx.Fields) {
			return fmt.Errorf("collection %s: index %d order count doesn't match field count", collName, i)
		}
		// Validate index fields exist
		for _, fieldName := range idx.Fields {
			if _, ok := coll.Fields[fieldName]; !ok {
				// Field might be a nested path or a built-in field like _id
				if !strings.Contains(fieldName, ".") && fieldName != "_id" {
					return fmt.Errorf("collection %s: index references unknown field: %s", collName, fieldName)
				}
			}
		}
	}

	// Validate versioning mode
	if coll.Versioning.Enabled {
		switch coll.Versioning.Mode {
		case "full", "diff", "":
			// Valid
		default:
			return fmt.Errorf("collection %s: invalid versioning mode: %s (must be full or diff)", collName, coll.Versioning.Mode)
		}
	}

	return nil
}

// validateFieldConfig validates a single field configuration.
func validateFieldConfig(collName, fieldName string, field *FieldConfig) error {
	// Validate field type
	if field.Type != "" && !ValidFieldTypes[field.Type] {
		return fmt.Errorf("collection %s, field %s: invalid type: %s", collName, fieldName, field.Type)
	}

	// Validate array items
	if field.Type == FieldTypeArray && field.Items != nil {
		if err := validateFieldConfig(collName, fieldName+".items", field.Items); err != nil {
			return err
		}
	}

	// Validate object properties
	if field.Type == FieldTypeObject && field.Properties != nil {
		for propName, prop := range field.Properties {
			if err := validateFieldConfig(collName, fieldName+"."+propName, &prop); err != nil {
				return err
			}
		}
	}

	// Validate pattern is valid regex
	if field.Pattern != "" {
		if _, err := regexp.Compile(field.Pattern); err != nil {
			return fmt.Errorf("collection %s, field %s: invalid pattern regex: %w", collName, fieldName, err)
		}
	}

	// Validate min/max for numeric types
	if field.Min != nil && field.Max != nil && *field.Min > *field.Max {
		return fmt.Errorf("collection %s, field %s: min (%v) cannot be greater than max (%v)", collName, fieldName, *field.Min, *field.Max)
	}

	// Validate min_length/max_length for string types
	if field.MinLength != nil && field.MaxLength != nil && *field.MinLength > *field.MaxLength {
		return fmt.Errorf("collection %s, field %s: min_length (%d) cannot be greater than max_length (%d)", collName, fieldName, *field.MinLength, *field.MaxLength)
	}

	// Validate computed field
	if field.Computed != nil {
		if field.Computed.Expr == nil {
			return fmt.Errorf("collection %s, field %s: computed field must have an expr", collName, fieldName)
		}
	}

	return nil
}

// GetCollection returns the configuration for a specific collection.
func (cfg *SchemaConfig) GetCollection(name string) (*CollectionConfig, bool) {
	coll, ok := cfg.Collections[name]
	return &coll, ok
}

// GetCollectionNames returns a list of all collection names.
func (cfg *SchemaConfig) GetCollectionNames() []string {
	names := make([]string, 0, len(cfg.Collections))
	for name := range cfg.Collections {
		names = append(names, name)
	}
	return names
}

// GetField returns a field configuration by path (supports nested paths like "address.city").
func (coll *CollectionConfig) GetField(path string) (*FieldConfig, bool) {
	parts := strings.Split(path, ".")

	field, ok := coll.Fields[parts[0]]
	if !ok {
		return nil, false
	}

	// Navigate nested path
	for _, part := range parts[1:] {
		if field.Type == FieldTypeObject && field.Properties != nil {
			nested, ok := field.Properties[part]
			if !ok {
				return nil, false
			}
			field = nested
		} else if field.Type == FieldTypeArray && field.Items != nil {
			if field.Items.Type == FieldTypeObject && field.Items.Properties != nil {
				nested, ok := field.Items.Properties[part]
				if !ok {
					return nil, false
				}
				field = nested
			} else {
				return nil, false
			}
		} else {
			return nil, false
		}
	}

	return &field, true
}

// HasField checks if a field exists in the collection (supports nested paths).
func (coll *CollectionConfig) HasField(path string) bool {
	_, ok := coll.GetField(path)
	return ok
}

// GetRequiredFields returns all required field names in the collection.
func (coll *CollectionConfig) GetRequiredFields() []string {
	var required []string
	for name, field := range coll.Fields {
		if field.Required {
			required = append(required, name)
		}
	}
	return required
}

// GetComputedFields returns all computed field names in the collection.
func (coll *CollectionConfig) GetComputedFields() []string {
	var computed []string
	for name, field := range coll.Fields {
		if field.Computed != nil {
			computed = append(computed, name)
		}
	}
	return computed
}

// GetAutoFields returns all auto-generated field names in the collection.
func (coll *CollectionConfig) GetAutoFields() []string {
	var auto []string
	for name, field := range coll.Fields {
		if field.Auto {
			auto = append(auto, name)
		}
	}
	return auto
}

// GetAutoUpdateFields returns all auto-update field names in the collection.
func (coll *CollectionConfig) GetAutoUpdateFields() []string {
	var autoUpdate []string
	for name, field := range coll.Fields {
		if field.AutoUpdate {
			autoUpdate = append(autoUpdate, name)
		}
	}
	return autoUpdate
}

// GetImmutableFields returns all immutable field names in the collection.
func (coll *CollectionConfig) GetImmutableFields() []string {
	var immutable []string
	for name, field := range coll.Fields {
		if field.Immutable {
			immutable = append(immutable, name)
		}
	}
	return immutable
}

// IsValidFieldType checks if a given string is a valid field type.
func IsValidFieldType(t string) bool {
	return ValidFieldTypes[FieldType(t)]
}
