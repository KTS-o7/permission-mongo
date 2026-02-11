// Package schema provides schema validation for Permission Mongo collections.
package schema

// Schema represents a collection schema definition.
// Note: This is a legacy type - prefer using config.CollectionConfig for new code.
type Schema struct {
	Collection  string           `yaml:"collection" json:"collection"`
	Fields      map[string]Field `yaml:"fields" json:"fields"`
	Permissions PermissionConfig `yaml:"permissions" json:"permissions"`
}

// Field represents a field definition in a schema.
// Note: This is a legacy type - prefer using config.FieldConfig for new code.
type Field struct {
	Type      string `yaml:"type" json:"type"`
	Required  bool   `yaml:"required" json:"required"`
	Immutable bool   `yaml:"immutable" json:"immutable"`
	Sensitive bool   `yaml:"sensitive" json:"sensitive"`
}

// PermissionConfig defines permission rules for a collection.
type PermissionConfig struct {
	Create string `yaml:"create" json:"create"`
	Read   string `yaml:"read" json:"read"`
	Update string `yaml:"update" json:"update"`
	Delete string `yaml:"delete" json:"delete"`
}
