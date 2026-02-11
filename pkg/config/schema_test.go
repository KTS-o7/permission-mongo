package config

import (
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"
)

func TestParseSchemaConfig_Basic(t *testing.T) {
	yamlData := []byte(`
version: "1.0"

settings:
  default_tenant_field: company_id
  default_owner_field: created_by
  auto_timestamps: true
  id_type: objectId

collections:
  users:
    fields:
      name:
        type: string
        required: true
      email:
        type: string
        required: true
        format: email
`)

	cfg, err := ParseSchemaConfig(yamlData)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Check version
	if cfg.Version != "1.0" {
		t.Errorf("expected version 1.0, got %s", cfg.Version)
	}

	// Check settings
	if cfg.Settings.DefaultTenantField != "company_id" {
		t.Errorf("expected default_tenant_field company_id, got %s", cfg.Settings.DefaultTenantField)
	}
	if cfg.Settings.DefaultOwnerField != "created_by" {
		t.Errorf("expected default_owner_field created_by, got %s", cfg.Settings.DefaultOwnerField)
	}
	if !cfg.Settings.AutoTimestamps {
		t.Error("expected auto_timestamps to be true")
	}
	if cfg.Settings.IDType != IDTypeObjectID {
		t.Errorf("expected id_type objectId, got %s", cfg.Settings.IDType)
	}

	// Check collection
	users, ok := cfg.GetCollection("users")
	if !ok {
		t.Fatal("expected users collection to exist")
	}

	// Check fields
	nameField, ok := users.GetField("name")
	if !ok {
		t.Fatal("expected name field to exist")
	}
	if nameField.Type != FieldTypeString {
		t.Errorf("expected name type string, got %s", nameField.Type)
	}
	if !nameField.Required {
		t.Error("expected name to be required")
	}

	emailField, ok := users.GetField("email")
	if !ok {
		t.Fatal("expected email field to exist")
	}
	if emailField.Format != "email" {
		t.Errorf("expected email format 'email', got %s", emailField.Format)
	}
}

func TestParseSchemaConfig_ComplexFields(t *testing.T) {
	yamlData := []byte(`
version: "1.0"

collections:
  orders:
    fields:
      customer_id:
        type: string
        required: true
        ref: customers
      
      status:
        type: string
        enum: [draft, pending, shipped, delivered]
        default: draft
      
      items:
        type: array
        items:
          type: object
          properties:
            product_id:
              type: string
              ref: products
            quantity:
              type: integer
              min: 1
            price:
              type: number
              min: 0
      
      total:
        type: number
        computed:
          expr:
            $sum: "$items.price"
          store: true
          recompute_on: [items]
      
      address:
        type: object
        properties:
          street:
            type: string
            required: true
          city:
            type: string
          zip:
            type: string
            pattern: "^[0-9]{5}$"
      
      created_at:
        type: date
        auto: true
        immutable: true
      
      updated_at:
        type: date
        auto_update: true
`)

	cfg, err := ParseSchemaConfig(yamlData)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	orders, ok := cfg.GetCollection("orders")
	if !ok {
		t.Fatal("expected orders collection to exist")
	}

	// Test reference field
	customerField, ok := orders.GetField("customer_id")
	if !ok {
		t.Fatal("expected customer_id field to exist")
	}
	if customerField.Ref != "customers" {
		t.Errorf("expected ref 'customers', got %s", customerField.Ref)
	}

	// Test enum field
	statusField, ok := orders.GetField("status")
	if !ok {
		t.Fatal("expected status field to exist")
	}
	if len(statusField.Enum) != 4 {
		t.Errorf("expected 4 enum values, got %d", len(statusField.Enum))
	}
	if statusField.Default != "draft" {
		t.Errorf("expected default 'draft', got %v", statusField.Default)
	}

	// Test array field with nested object
	itemsField, ok := orders.GetField("items")
	if !ok {
		t.Fatal("expected items field to exist")
	}
	if itemsField.Type != FieldTypeArray {
		t.Errorf("expected type array, got %s", itemsField.Type)
	}
	if itemsField.Items == nil {
		t.Fatal("expected items.items to be defined")
	}
	if itemsField.Items.Type != FieldTypeObject {
		t.Errorf("expected items.items type object, got %s", itemsField.Items.Type)
	}

	// Test nested path access through array
	quantityField, ok := orders.GetField("items.quantity")
	if !ok {
		t.Fatal("expected items.quantity field to exist")
	}
	if quantityField.Type != FieldTypeInteger {
		t.Errorf("expected type integer, got %s", quantityField.Type)
	}
	if quantityField.Min == nil || *quantityField.Min != 1 {
		t.Error("expected min 1 for quantity")
	}

	// Test computed field
	totalField, ok := orders.GetField("total")
	if !ok {
		t.Fatal("expected total field to exist")
	}
	if totalField.Computed == nil {
		t.Fatal("expected total to be a computed field")
	}
	if !totalField.Computed.Store {
		t.Error("expected computed field store to be true")
	}
	if len(totalField.Computed.RecomputeOn) != 1 || totalField.Computed.RecomputeOn[0] != "items" {
		t.Errorf("expected recompute_on [items], got %v", totalField.Computed.RecomputeOn)
	}

	// Test nested object path
	streetField, ok := orders.GetField("address.street")
	if !ok {
		t.Fatal("expected address.street field to exist")
	}
	if !streetField.Required {
		t.Error("expected address.street to be required")
	}

	zipField, ok := orders.GetField("address.zip")
	if !ok {
		t.Fatal("expected address.zip field to exist")
	}
	if zipField.Pattern != "^[0-9]{5}$" {
		t.Errorf("expected pattern '^[0-9]{5}$', got %s", zipField.Pattern)
	}

	// Test auto fields
	createdAtField, ok := orders.GetField("created_at")
	if !ok {
		t.Fatal("expected created_at field to exist")
	}
	if !createdAtField.Auto {
		t.Error("expected created_at to have auto: true")
	}
	if !createdAtField.Immutable {
		t.Error("expected created_at to be immutable")
	}

	updatedAtField, ok := orders.GetField("updated_at")
	if !ok {
		t.Fatal("expected updated_at field to exist")
	}
	if !updatedAtField.AutoUpdate {
		t.Error("expected updated_at to have auto_update: true")
	}
}

func TestParseSchemaConfig_Indexes(t *testing.T) {
	yamlData := []byte(`
version: "1.0"

collections:
  orders:
    fields:
      customer_id:
        type: string
      status:
        type: string
      created_at:
        type: date
      company_id:
        type: string
    
    indexes:
      - fields: [customer_id]
      - fields: [status, created_at]
        order: [1, -1]
      - fields: [company_id]
        unique: true
        name: company_unique_idx
`)

	cfg, err := ParseSchemaConfig(yamlData)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	orders, _ := cfg.GetCollection("orders")

	if len(orders.Indexes) != 3 {
		t.Fatalf("expected 3 indexes, got %d", len(orders.Indexes))
	}

	// First index - default order
	if len(orders.Indexes[0].Fields) != 1 || orders.Indexes[0].Fields[0] != "customer_id" {
		t.Errorf("unexpected first index fields: %v", orders.Indexes[0].Fields)
	}
	// Default order should be applied
	if len(orders.Indexes[0].Order) != 1 || orders.Indexes[0].Order[0] != 1 {
		t.Errorf("expected default order [1], got %v", orders.Indexes[0].Order)
	}

	// Second index - explicit order
	if len(orders.Indexes[1].Order) != 2 {
		t.Fatalf("expected 2 order values, got %d", len(orders.Indexes[1].Order))
	}
	if orders.Indexes[1].Order[0] != 1 || orders.Indexes[1].Order[1] != -1 {
		t.Errorf("expected order [1, -1], got %v", orders.Indexes[1].Order)
	}

	// Third index - unique with name
	if !orders.Indexes[2].Unique {
		t.Error("expected third index to be unique")
	}
	if orders.Indexes[2].Name != "company_unique_idx" {
		t.Errorf("expected name 'company_unique_idx', got %s", orders.Indexes[2].Name)
	}
}

func TestParseSchemaConfig_Access(t *testing.T) {
	yamlData := []byte(`
version: "1.0"

settings:
  default_tenant_field: company_id
  default_owner_field: created_by

collections:
  orders:
    fields:
      company_id:
        type: string
    access:
      tenant_field: org_id
      owner_field: owner
  
  products:
    fields:
      company_id:
        type: string
`)

	cfg, err := ParseSchemaConfig(yamlData)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Orders has explicit access config
	orders, _ := cfg.GetCollection("orders")
	if orders.Access.TenantField != "org_id" {
		t.Errorf("expected tenant_field 'org_id', got %s", orders.Access.TenantField)
	}
	if orders.Access.OwnerField != "owner" {
		t.Errorf("expected owner_field 'owner', got %s", orders.Access.OwnerField)
	}

	// Products should inherit defaults
	products, _ := cfg.GetCollection("products")
	if products.Access.TenantField != "company_id" {
		t.Errorf("expected tenant_field 'company_id' (default), got %s", products.Access.TenantField)
	}
	if products.Access.OwnerField != "created_by" {
		t.Errorf("expected owner_field 'created_by' (default), got %s", products.Access.OwnerField)
	}
}

func TestParseSchemaConfig_Versioning(t *testing.T) {
	yamlData := []byte(`
version: "1.0"

collections:
  orders:
    fields:
      name:
        type: string
    versioning:
      enabled: true
      mode: full
      max_versions: 100
      retention_days: 365
  
  products:
    fields:
      name:
        type: string
    versioning:
      enabled: true
`)

	cfg, err := ParseSchemaConfig(yamlData)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	orders, _ := cfg.GetCollection("orders")
	if !orders.Versioning.Enabled {
		t.Error("expected versioning enabled")
	}
	if orders.Versioning.Mode != "full" {
		t.Errorf("expected mode 'full', got %s", orders.Versioning.Mode)
	}
	if orders.Versioning.MaxVersions != 100 {
		t.Errorf("expected max_versions 100, got %d", orders.Versioning.MaxVersions)
	}
	if orders.Versioning.RetentionDays != 365 {
		t.Errorf("expected retention_days 365, got %d", orders.Versioning.RetentionDays)
	}

	// Products should get default mode
	products, _ := cfg.GetCollection("products")
	if products.Versioning.Mode != "full" {
		t.Errorf("expected default mode 'full', got %s", products.Versioning.Mode)
	}
}

func TestParseSchemaConfig_Hierarchy(t *testing.T) {
	yamlData := []byte(`
version: "1.0"

collections:
  users:
    fields:
      manager_id:
        type: objectId
    hierarchy:
      user_id_field: _id
      manager_field: manager_id
`)

	cfg, err := ParseSchemaConfig(yamlData)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	users, _ := cfg.GetCollection("users")
	if users.Hierarchy.UserIDField != "_id" {
		t.Errorf("expected user_id_field '_id', got %s", users.Hierarchy.UserIDField)
	}
	if users.Hierarchy.ManagerField != "manager_id" {
		t.Errorf("expected manager_field 'manager_id', got %s", users.Hierarchy.ManagerField)
	}
}

func TestParseSchemaConfig_EnvSubstitution(t *testing.T) {
	yamlData := []byte(`
version: "1.0"

settings:
  default_tenant_field: ${ENV.TENANT_FIELD}

collections:
  users:
    fields:
      name:
        type: string
`)

	// Test with custom env resolver
	envVars := map[string]string{
		"TENANT_FIELD": "org_id",
	}
	getEnv := func(key string) string {
		return envVars[key]
	}

	cfg, err := ParseSchemaConfigWithEnvFunc(yamlData, getEnv)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if cfg.Settings.DefaultTenantField != "org_id" {
		t.Errorf("expected default_tenant_field 'org_id', got %s", cfg.Settings.DefaultTenantField)
	}
}

func TestParseSchemaConfig_EnvSubstitutionMissing(t *testing.T) {
	yamlData := []byte(`
version: "1.0"

settings:
  default_tenant_field: ${ENV.MISSING_VAR}

collections:
  users:
    fields:
      name:
        type: string
`)

	// Test with no env vars
	getEnv := func(key string) string {
		return ""
	}

	cfg, err := ParseSchemaConfigWithEnvFunc(yamlData, getEnv)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Should be empty string when env var is missing
	if cfg.Settings.DefaultTenantField != "" {
		t.Errorf("expected empty default_tenant_field, got %s", cfg.Settings.DefaultTenantField)
	}
}

func TestParseSchemaConfig_ValidationErrors(t *testing.T) {
	tests := []struct {
		name    string
		yaml    string
		errText string
	}{
		{
			name: "invalid_id_type",
			yaml: `
version: "1.0"
settings:
  id_type: invalid
collections: {}
`,
			errText: "invalid id_type",
		},
		{
			name: "invalid_field_type",
			yaml: `
version: "1.0"
collections:
  users:
    fields:
      name:
        type: invalid_type
`,
			errText: "invalid type",
		},
		{
			name: "invalid_pattern_regex",
			yaml: `
version: "1.0"
collections:
  users:
    fields:
      code:
        type: string
        pattern: "[invalid"
`,
			errText: "invalid pattern regex",
		},
		{
			name: "min_greater_than_max",
			yaml: `
version: "1.0"
collections:
  products:
    fields:
      price:
        type: number
        min: 100
        max: 10
`,
			errText: "min",
		},
		{
			name: "min_length_greater_than_max_length",
			yaml: `
version: "1.0"
collections:
  users:
    fields:
      name:
        type: string
        min_length: 100
        max_length: 10
`,
			errText: "min_length",
		},
		{
			name: "computed_without_expr",
			yaml: `
version: "1.0"
collections:
  orders:
    fields:
      total:
        type: number
        computed:
          store: true
`,
			errText: "computed field must have an expr",
		},
		{
			name: "index_no_fields",
			yaml: `
version: "1.0"
collections:
  users:
    fields:
      name:
        type: string
    indexes:
      - fields: []
`,
			errText: "index 0 has no fields",
		},
		{
			name: "index_order_mismatch",
			yaml: `
version: "1.0"
collections:
  users:
    fields:
      name:
        type: string
      email:
        type: string
    indexes:
      - fields: [name, email]
        order: [1]
`,
			errText: "order count doesn't match field count",
		},
		{
			name: "index_unknown_field",
			yaml: `
version: "1.0"
collections:
  users:
    fields:
      name:
        type: string
    indexes:
      - fields: [unknown_field]
`,
			errText: "unknown field",
		},
		{
			name: "invalid_versioning_mode",
			yaml: `
version: "1.0"
collections:
  users:
    fields:
      name:
        type: string
    versioning:
      enabled: true
      mode: invalid
`,
			errText: "invalid versioning mode",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := ParseSchemaConfig([]byte(tt.yaml))
			if err == nil {
				t.Fatalf("expected error containing %q, got nil", tt.errText)
			}
			if !strContains(err.Error(), tt.errText) {
				t.Errorf("expected error containing %q, got %q", tt.errText, err.Error())
			}
		})
	}
}

func TestParseSchemaConfig_InvalidYAML(t *testing.T) {
	yamlData := []byte(`
this is not valid yaml: [
`)
	_, err := ParseSchemaConfig(yamlData)
	if err == nil {
		t.Fatal("expected error for invalid YAML")
	}
	if !strContains(err.Error(), "failed to parse schema YAML") {
		t.Errorf("expected parse error, got: %v", err)
	}
}

func TestLoadSchemaConfig_FileNotFound(t *testing.T) {
	_, err := LoadSchemaConfig("/nonexistent/path/schema.yml")
	if err == nil {
		t.Fatal("expected error for nonexistent file")
	}
	if !strContains(err.Error(), "failed to read schema file") {
		t.Errorf("expected read error, got: %v", err)
	}
}

func TestLoadSchemaConfig_FromFile(t *testing.T) {
	// Create a temp file
	tmpDir := t.TempDir()
	tmpFile := filepath.Join(tmpDir, "schema.yml")

	yamlContent := `
version: "1.0"
collections:
  users:
    fields:
      name:
        type: string
`
	if err := os.WriteFile(tmpFile, []byte(yamlContent), 0644); err != nil {
		t.Fatalf("failed to write temp file: %v", err)
	}

	cfg, err := LoadSchemaConfig(tmpFile)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if cfg.Version != "1.0" {
		t.Errorf("expected version 1.0, got %s", cfg.Version)
	}
}

func TestCollectionConfig_GetRequiredFields(t *testing.T) {
	yamlData := []byte(`
version: "1.0"
collections:
  users:
    fields:
      name:
        type: string
        required: true
      email:
        type: string
        required: true
      bio:
        type: string
`)

	cfg, _ := ParseSchemaConfig(yamlData)
	users, _ := cfg.GetCollection("users")

	required := users.GetRequiredFields()
	sort.Strings(required)

	expected := []string{"email", "name"}
	if !reflect.DeepEqual(required, expected) {
		t.Errorf("expected required fields %v, got %v", expected, required)
	}
}

func TestCollectionConfig_GetComputedFields(t *testing.T) {
	yamlData := []byte(`
version: "1.0"
collections:
  orders:
    fields:
      items:
        type: array
      total:
        type: number
        computed:
          expr: { $sum: "$items.price" }
      average:
        type: number
        computed:
          expr: { $avg: "$items.price" }
`)

	cfg, _ := ParseSchemaConfig(yamlData)
	orders, _ := cfg.GetCollection("orders")

	computed := orders.GetComputedFields()
	sort.Strings(computed)

	expected := []string{"average", "total"}
	if !reflect.DeepEqual(computed, expected) {
		t.Errorf("expected computed fields %v, got %v", expected, computed)
	}
}

func TestCollectionConfig_GetAutoFields(t *testing.T) {
	yamlData := []byte(`
version: "1.0"
collections:
  users:
    fields:
      created_at:
        type: date
        auto: true
      id:
        type: objectId
        auto: true
      name:
        type: string
`)

	cfg, _ := ParseSchemaConfig(yamlData)
	users, _ := cfg.GetCollection("users")

	auto := users.GetAutoFields()
	sort.Strings(auto)

	expected := []string{"created_at", "id"}
	if !reflect.DeepEqual(auto, expected) {
		t.Errorf("expected auto fields %v, got %v", expected, auto)
	}
}

func TestCollectionConfig_GetAutoUpdateFields(t *testing.T) {
	yamlData := []byte(`
version: "1.0"
collections:
  users:
    fields:
      created_at:
        type: date
        auto: true
      updated_at:
        type: date
        auto_update: true
      modified_at:
        type: date
        auto_update: true
`)

	cfg, _ := ParseSchemaConfig(yamlData)
	users, _ := cfg.GetCollection("users")

	autoUpdate := users.GetAutoUpdateFields()
	sort.Strings(autoUpdate)

	expected := []string{"modified_at", "updated_at"}
	if !reflect.DeepEqual(autoUpdate, expected) {
		t.Errorf("expected auto_update fields %v, got %v", expected, autoUpdate)
	}
}

func TestCollectionConfig_GetImmutableFields(t *testing.T) {
	yamlData := []byte(`
version: "1.0"
collections:
  users:
    fields:
      created_at:
        type: date
        immutable: true
      id:
        type: objectId
        immutable: true
      name:
        type: string
`)

	cfg, _ := ParseSchemaConfig(yamlData)
	users, _ := cfg.GetCollection("users")

	immutable := users.GetImmutableFields()
	sort.Strings(immutable)

	expected := []string{"created_at", "id"}
	if !reflect.DeepEqual(immutable, expected) {
		t.Errorf("expected immutable fields %v, got %v", expected, immutable)
	}
}

func TestCollectionConfig_HasField(t *testing.T) {
	yamlData := []byte(`
version: "1.0"
collections:
  users:
    fields:
      name:
        type: string
      address:
        type: object
        properties:
          street:
            type: string
          city:
            type: string
`)

	cfg, _ := ParseSchemaConfig(yamlData)
	users, _ := cfg.GetCollection("users")

	tests := []struct {
		path     string
		expected bool
	}{
		{"name", true},
		{"address", true},
		{"address.street", true},
		{"address.city", true},
		{"address.zip", false},
		{"unknown", false},
		{"name.foo", false},
	}

	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			if users.HasField(tt.path) != tt.expected {
				t.Errorf("HasField(%q) = %v, expected %v", tt.path, !tt.expected, tt.expected)
			}
		})
	}
}

func TestSchemaConfig_GetCollectionNames(t *testing.T) {
	yamlData := []byte(`
version: "1.0"
collections:
  users:
    fields:
      name:
        type: string
  orders:
    fields:
      total:
        type: number
  products:
    fields:
      name:
        type: string
`)

	cfg, _ := ParseSchemaConfig(yamlData)
	names := cfg.GetCollectionNames()
	sort.Strings(names)

	expected := []string{"orders", "products", "users"}
	if !reflect.DeepEqual(names, expected) {
		t.Errorf("expected collection names %v, got %v", expected, names)
	}
}

func TestIsValidFieldType(t *testing.T) {
	validTypes := []string{"string", "number", "integer", "boolean", "date", "objectId", "uuid", "array", "object", "any"}
	for _, ft := range validTypes {
		if !IsValidFieldType(ft) {
			t.Errorf("expected %q to be a valid field type", ft)
		}
	}

	invalidTypes := []string{"invalid", "Int", "STRING", ""}
	for _, ft := range invalidTypes {
		if IsValidFieldType(ft) {
			t.Errorf("expected %q to NOT be a valid field type", ft)
		}
	}
}

func TestParseSchemaConfig_AllFieldTypes(t *testing.T) {
	yamlData := []byte(`
version: "1.0"
collections:
  test:
    fields:
      str:
        type: string
      num:
        type: number
      int:
        type: integer
      bool:
        type: boolean
      dt:
        type: date
      oid:
        type: objectId
      uid:
        type: uuid
      arr:
        type: array
        items:
          type: string
      obj:
        type: object
        properties:
          foo:
            type: string
      anything:
        type: any
`)

	cfg, err := ParseSchemaConfig(yamlData)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	test, _ := cfg.GetCollection("test")
	expectedTypes := map[string]FieldType{
		"str":      FieldTypeString,
		"num":      FieldTypeNumber,
		"int":      FieldTypeInteger,
		"bool":     FieldTypeBoolean,
		"dt":       FieldTypeDate,
		"oid":      FieldTypeObjectID,
		"uid":      FieldTypeUUID,
		"arr":      FieldTypeArray,
		"obj":      FieldTypeObject,
		"anything": FieldTypeAny,
	}

	for fieldName, expectedType := range expectedTypes {
		field, ok := test.GetField(fieldName)
		if !ok {
			t.Errorf("expected field %q to exist", fieldName)
			continue
		}
		if field.Type != expectedType {
			t.Errorf("field %q: expected type %q, got %q", fieldName, expectedType, field.Type)
		}
	}
}

func TestParseSchemaConfig_NumericConstraints(t *testing.T) {
	yamlData := []byte(`
version: "1.0"
collections:
  products:
    fields:
      price:
        type: number
        min: 0.01
        max: 9999.99
      quantity:
        type: integer
        min: 0
        max: 1000
`)

	cfg, err := ParseSchemaConfig(yamlData)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	products, _ := cfg.GetCollection("products")

	priceField, _ := products.GetField("price")
	if priceField.Min == nil || *priceField.Min != 0.01 {
		t.Errorf("expected price min 0.01, got %v", priceField.Min)
	}
	if priceField.Max == nil || *priceField.Max != 9999.99 {
		t.Errorf("expected price max 9999.99, got %v", priceField.Max)
	}

	qtyField, _ := products.GetField("quantity")
	if qtyField.Min == nil || *qtyField.Min != 0 {
		t.Errorf("expected quantity min 0, got %v", qtyField.Min)
	}
	if qtyField.Max == nil || *qtyField.Max != 1000 {
		t.Errorf("expected quantity max 1000, got %v", qtyField.Max)
	}
}

func TestParseSchemaConfig_StringConstraints(t *testing.T) {
	yamlData := []byte(`
version: "1.0"
collections:
  users:
    fields:
      username:
        type: string
        min_length: 3
        max_length: 50
        pattern: "^[a-z0-9_]+$"
      email:
        type: string
        format: email
`)

	cfg, err := ParseSchemaConfig(yamlData)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	users, _ := cfg.GetCollection("users")

	usernameField, _ := users.GetField("username")
	if usernameField.MinLength == nil || *usernameField.MinLength != 3 {
		t.Errorf("expected min_length 3, got %v", usernameField.MinLength)
	}
	if usernameField.MaxLength == nil || *usernameField.MaxLength != 50 {
		t.Errorf("expected max_length 50, got %v", usernameField.MaxLength)
	}
	if usernameField.Pattern != "^[a-z0-9_]+$" {
		t.Errorf("expected pattern '^[a-z0-9_]+$', got %s", usernameField.Pattern)
	}

	emailField, _ := users.GetField("email")
	if emailField.Format != "email" {
		t.Errorf("expected format 'email', got %s", emailField.Format)
	}
}

func TestParseSchemaConfig_DefaultVersion(t *testing.T) {
	yamlData := []byte(`
collections:
  users:
    fields:
      name:
        type: string
`)

	cfg, err := ParseSchemaConfig(yamlData)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Should default to "1.0"
	if cfg.Version != "1.0" {
		t.Errorf("expected default version '1.0', got %s", cfg.Version)
	}
}

func TestParseSchemaConfig_DefaultIDType(t *testing.T) {
	yamlData := []byte(`
version: "1.0"
collections:
  users:
    fields:
      name:
        type: string
`)

	cfg, err := ParseSchemaConfig(yamlData)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Should default to objectId
	if cfg.Settings.IDType != IDTypeObjectID {
		t.Errorf("expected default id_type 'objectId', got %s", cfg.Settings.IDType)
	}
}

func TestParseSchemaConfig_DeeplyNestedObjects(t *testing.T) {
	yamlData := []byte(`
version: "1.0"
collections:
  documents:
    fields:
      metadata:
        type: object
        properties:
          author:
            type: object
            properties:
              name:
                type: string
                required: true
              contact:
                type: object
                properties:
                  email:
                    type: string
                    format: email
`)

	cfg, err := ParseSchemaConfig(yamlData)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	docs, _ := cfg.GetCollection("documents")

	// Test deep nested path
	nameField, ok := docs.GetField("metadata.author.name")
	if !ok {
		t.Fatal("expected metadata.author.name to exist")
	}
	if !nameField.Required {
		t.Error("expected name to be required")
	}

	// Test another deep path
	emailField, ok := docs.GetField("metadata.author.contact.email")
	if !ok {
		t.Fatal("expected metadata.author.contact.email to exist")
	}
	if emailField.Format != "email" {
		t.Errorf("expected format 'email', got %s", emailField.Format)
	}
}

func TestParseSchemaConfig_IndexWithNestedPath(t *testing.T) {
	// Nested paths in indexes should be allowed
	yamlData := []byte(`
version: "1.0"
collections:
  users:
    fields:
      address:
        type: object
        properties:
          city:
            type: string
    indexes:
      - fields: [address.city]
`)

	cfg, err := ParseSchemaConfig(yamlData)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	users, _ := cfg.GetCollection("users")
	if len(users.Indexes) != 1 {
		t.Fatalf("expected 1 index, got %d", len(users.Indexes))
	}
}

func TestParseSchemaConfig_IndexWith_id(t *testing.T) {
	// _id should be allowed in indexes without being defined in fields
	yamlData := []byte(`
version: "1.0"
collections:
  users:
    fields:
      name:
        type: string
    indexes:
      - fields: [_id, name]
`)

	cfg, err := ParseSchemaConfig(yamlData)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	users, _ := cfg.GetCollection("users")
	if len(users.Indexes) != 1 {
		t.Fatalf("expected 1 index, got %d", len(users.Indexes))
	}
}

// strContains is a local helper to avoid naming conflicts with other test files
func strContains(s, substr string) bool {
	return strings.Contains(s, substr)
}
