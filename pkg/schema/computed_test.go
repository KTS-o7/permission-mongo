// Package schema provides computed field evaluation tests.
package schema

import (
	"testing"

	"github.com/permission-mongo/permission-mongo/pkg/config"
)

// Helper to create a test schema config for computed field tests
func createComputedTestSchemaConfig() *config.SchemaConfig {
	return &config.SchemaConfig{
		Version: "1.0",
		Collections: map[string]config.CollectionConfig{
			"orders": {
				Fields: map[string]config.FieldConfig{
					"items": {
						Type: config.FieldTypeArray,
						Items: &config.FieldConfig{
							Type: config.FieldTypeObject,
							Properties: map[string]config.FieldConfig{
								"price":    {Type: config.FieldTypeNumber},
								"quantity": {Type: config.FieldTypeInteger},
							},
						},
					},
					"total": {
						Type: config.FieldTypeNumber,
						Computed: &config.ComputedFieldConfig{
							Expr: map[string]interface{}{
								"$sum": map[string]interface{}{
									"$map": map[string]interface{}{
										"input": "$items",
										"as":    "item",
										"in": map[string]interface{}{
											"$multiply": []interface{}{"$$item.price", "$$item.quantity"},
										},
									},
								},
							},
							Store:       true,
							RecomputeOn: []string{"items"},
						},
					},
					"item_count": {
						Type: config.FieldTypeInteger,
						Computed: &config.ComputedFieldConfig{
							Expr: map[string]interface{}{
								"$size": "$items",
							},
							Store: false, // Virtual
						},
					},
				},
			},
			"users": {
				Fields: map[string]config.FieldConfig{
					"first_name": {Type: config.FieldTypeString},
					"last_name":  {Type: config.FieldTypeString},
					"email":      {Type: config.FieldTypeString},
					"full_name": {
						Type: config.FieldTypeString,
						Computed: &config.ComputedFieldConfig{
							Expr: map[string]interface{}{
								"$concat": []interface{}{"$first_name", " ", "$last_name"},
							},
							Store:       true,
							RecomputeOn: []string{"first_name", "last_name"},
						},
					},
					"display_name": {
						Type: config.FieldTypeString,
						Computed: &config.ComputedFieldConfig{
							Expr: map[string]interface{}{
								"$ifNull": []interface{}{"$nickname", "$full_name"},
							},
							Store: false, // Virtual
						},
					},
				},
			},
			"products": {
				Fields: map[string]config.FieldConfig{
					"price":    {Type: config.FieldTypeNumber},
					"discount": {Type: config.FieldTypeNumber},
					"final_price": {
						Type: config.FieldTypeNumber,
						Computed: &config.ComputedFieldConfig{
							Expr: map[string]interface{}{
								"$subtract": []interface{}{"$price", "$discount"},
							},
							Store:       true,
							RecomputeOn: []string{"price", "discount"},
						},
					},
					"is_expensive": {
						Type: config.FieldTypeBoolean,
						Computed: &config.ComputedFieldConfig{
							Expr: map[string]interface{}{
								"$gt": []interface{}{"$price", 100},
							},
							Store: false,
						},
					},
				},
			},
		},
	}
}

func TestNewComputedEvaluator(t *testing.T) {
	schema := createComputedTestSchemaConfig()
	evaluator := NewComputedEvaluator(schema)

	if evaluator == nil {
		t.Fatal("NewComputedEvaluator returned nil")
	}

	if evaluator.schema != schema {
		t.Error("Evaluator schema not set correctly")
	}
}

func TestGetStoredFields(t *testing.T) {
	schema := createComputedTestSchemaConfig()
	evaluator := NewComputedEvaluator(schema)

	tests := []struct {
		name       string
		collection string
		expected   []string
	}{
		{
			name:       "orders collection",
			collection: "orders",
			expected:   []string{"total"},
		},
		{
			name:       "users collection",
			collection: "users",
			expected:   []string{"full_name"},
		},
		{
			name:       "products collection",
			collection: "products",
			expected:   []string{"final_price"},
		},
		{
			name:       "unknown collection",
			collection: "unknown",
			expected:   nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := evaluator.GetStoredFields(tt.collection)
			if len(result) != len(tt.expected) {
				t.Errorf("GetStoredFields() = %v, want %v", result, tt.expected)
				return
			}
			for i, field := range result {
				if field != tt.expected[i] {
					t.Errorf("GetStoredFields()[%d] = %s, want %s", i, field, tt.expected[i])
				}
			}
		})
	}
}

func TestGetVirtualFields(t *testing.T) {
	schema := createComputedTestSchemaConfig()
	evaluator := NewComputedEvaluator(schema)

	tests := []struct {
		name       string
		collection string
		expected   []string
	}{
		{
			name:       "orders collection",
			collection: "orders",
			expected:   []string{"item_count"},
		},
		{
			name:       "users collection",
			collection: "users",
			expected:   []string{"display_name"},
		},
		{
			name:       "products collection",
			collection: "products",
			expected:   []string{"is_expensive"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := evaluator.GetVirtualFields(tt.collection)
			if len(result) != len(tt.expected) {
				t.Errorf("GetVirtualFields() = %v, want %v", result, tt.expected)
				return
			}
			for i, field := range result {
				if field != tt.expected[i] {
					t.Errorf("GetVirtualFields()[%d] = %s, want %s", i, field, tt.expected[i])
				}
			}
		})
	}
}

func TestShouldRecompute(t *testing.T) {
	schema := createComputedTestSchemaConfig()
	evaluator := NewComputedEvaluator(schema)

	tests := []struct {
		name          string
		collection    string
		field         string
		changedFields []string
		expected      bool
	}{
		{
			name:          "total should recompute on items change",
			collection:    "orders",
			field:         "total",
			changedFields: []string{"items"},
			expected:      true,
		},
		{
			name:          "total should recompute on nested items change",
			collection:    "orders",
			field:         "total",
			changedFields: []string{"items.0.price"},
			expected:      true,
		},
		{
			name:          "total should not recompute on status change",
			collection:    "orders",
			field:         "total",
			changedFields: []string{"status"},
			expected:      false,
		},
		{
			name:          "full_name should recompute on first_name change",
			collection:    "users",
			field:         "full_name",
			changedFields: []string{"first_name"},
			expected:      true,
		},
		{
			name:          "full_name should recompute on last_name change",
			collection:    "users",
			field:         "full_name",
			changedFields: []string{"last_name"},
			expected:      true,
		},
		{
			name:          "full_name should not recompute on email change",
			collection:    "users",
			field:         "full_name",
			changedFields: []string{"email"},
			expected:      false,
		},
		{
			name:          "unknown collection returns false",
			collection:    "unknown",
			field:         "field",
			changedFields: []string{"anything"},
			expected:      false,
		},
		{
			name:          "unknown field returns false",
			collection:    "users",
			field:         "unknown_field",
			changedFields: []string{"first_name"},
			expected:      false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := evaluator.ShouldRecompute(tt.collection, tt.field, tt.changedFields)
			if result != tt.expected {
				t.Errorf("ShouldRecompute() = %v, want %v", result, tt.expected)
			}
		})
	}
}

func TestIsComputedField(t *testing.T) {
	schema := createComputedTestSchemaConfig()
	evaluator := NewComputedEvaluator(schema)

	tests := []struct {
		name       string
		collection string
		field      string
		expected   bool
	}{
		{"computed field", "orders", "total", true},
		{"computed field", "orders", "item_count", true},
		{"non-computed field", "orders", "items", false},
		{"unknown field", "orders", "unknown", false},
		{"unknown collection", "unknown", "field", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := evaluator.IsComputedField(tt.collection, tt.field)
			if result != tt.expected {
				t.Errorf("IsComputedField() = %v, want %v", result, tt.expected)
			}
		})
	}
}

func TestIsStoredComputedField(t *testing.T) {
	schema := createComputedTestSchemaConfig()
	evaluator := NewComputedEvaluator(schema)

	tests := []struct {
		name       string
		collection string
		field      string
		expected   bool
	}{
		{"stored computed field", "orders", "total", true},
		{"virtual computed field", "orders", "item_count", false},
		{"non-computed field", "orders", "items", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := evaluator.IsStoredComputedField(tt.collection, tt.field)
			if result != tt.expected {
				t.Errorf("IsStoredComputedField() = %v, want %v", result, tt.expected)
			}
		})
	}
}

func TestIsVirtualComputedField(t *testing.T) {
	schema := createComputedTestSchemaConfig()
	evaluator := NewComputedEvaluator(schema)

	tests := []struct {
		name       string
		collection string
		field      string
		expected   bool
	}{
		{"stored computed field", "orders", "total", false},
		{"virtual computed field", "orders", "item_count", true},
		{"non-computed field", "orders", "items", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := evaluator.IsVirtualComputedField(tt.collection, tt.field)
			if result != tt.expected {
				t.Errorf("IsVirtualComputedField() = %v, want %v", result, tt.expected)
			}
		})
	}
}

func TestEvaluateStored(t *testing.T) {
	schema := createComputedTestSchemaConfig()
	evaluator := NewComputedEvaluator(schema)

	t.Run("order total calculation", func(t *testing.T) {
		doc := map[string]interface{}{
			"items": []interface{}{
				map[string]interface{}{"price": 10.0, "quantity": 2},
				map[string]interface{}{"price": 5.0, "quantity": 3},
			},
		}

		result, err := evaluator.EvaluateStored("orders", doc, nil)
		if err != nil {
			t.Fatalf("EvaluateStored failed: %v", err)
		}

		total, ok := result["total"].(float64)
		if !ok {
			t.Fatalf("total is not float64: %T", result["total"])
		}

		expected := 10.0*2 + 5.0*3 // 35
		if total != expected {
			t.Errorf("total = %v, want %v", total, expected)
		}
	})

	t.Run("user full_name calculation", func(t *testing.T) {
		doc := map[string]interface{}{
			"first_name": "John",
			"last_name":  "Doe",
		}

		result, err := evaluator.EvaluateStored("users", doc, nil)
		if err != nil {
			t.Fatalf("EvaluateStored failed: %v", err)
		}

		fullName, ok := result["full_name"].(string)
		if !ok {
			t.Fatalf("full_name is not string: %T", result["full_name"])
		}

		if fullName != "John Doe" {
			t.Errorf("full_name = %q, want %q", fullName, "John Doe")
		}
	})

	t.Run("product final_price calculation", func(t *testing.T) {
		doc := map[string]interface{}{
			"price":    100.0,
			"discount": 15.0,
		}

		result, err := evaluator.EvaluateStored("products", doc, nil)
		if err != nil {
			t.Fatalf("EvaluateStored failed: %v", err)
		}

		finalPrice, ok := result["final_price"].(float64)
		if !ok {
			t.Fatalf("final_price is not float64: %T", result["final_price"])
		}

		if finalPrice != 85.0 {
			t.Errorf("final_price = %v, want %v", finalPrice, 85.0)
		}
	})

	t.Run("skip computation when changed fields don't match", func(t *testing.T) {
		doc := map[string]interface{}{
			"first_name": "John",
			"last_name":  "Doe",
			"email":      "john@example.com",
		}

		// Only email changed, full_name should not be recomputed
		result, err := evaluator.EvaluateStored("users", doc, []string{"email"})
		if err != nil {
			t.Fatalf("EvaluateStored failed: %v", err)
		}

		// full_name should not be set because it wasn't recomputed
		if _, ok := result["full_name"]; ok {
			t.Error("full_name should not be present when email is the only changed field")
		}
	})

	t.Run("unknown collection returns error", func(t *testing.T) {
		_, err := evaluator.EvaluateStored("unknown", map[string]interface{}{}, nil)
		if err == nil {
			t.Error("Expected error for unknown collection")
		}
	})
}

func TestEvaluateVirtual(t *testing.T) {
	schema := createComputedTestSchemaConfig()
	evaluator := NewComputedEvaluator(schema)

	t.Run("order item_count calculation", func(t *testing.T) {
		doc := map[string]interface{}{
			"items": []interface{}{
				map[string]interface{}{"price": 10.0, "quantity": 2},
				map[string]interface{}{"price": 5.0, "quantity": 3},
			},
		}

		result, err := evaluator.EvaluateVirtual("orders", doc)
		if err != nil {
			t.Fatalf("EvaluateVirtual failed: %v", err)
		}

		itemCount, ok := result["item_count"].(int)
		if !ok {
			t.Fatalf("item_count is not int: %T", result["item_count"])
		}

		if itemCount != 2 {
			t.Errorf("item_count = %v, want %v", itemCount, 2)
		}
	})

	t.Run("product is_expensive calculation", func(t *testing.T) {
		// Expensive product
		doc1 := map[string]interface{}{
			"price": 150.0,
		}

		result1, err := evaluator.EvaluateVirtual("products", doc1)
		if err != nil {
			t.Fatalf("EvaluateVirtual failed: %v", err)
		}

		isExpensive1, ok := result1["is_expensive"].(bool)
		if !ok {
			t.Fatalf("is_expensive is not bool: %T", result1["is_expensive"])
		}

		if !isExpensive1 {
			t.Error("is_expensive should be true for price > 100")
		}

		// Cheap product
		doc2 := map[string]interface{}{
			"price": 50.0,
		}

		result2, err := evaluator.EvaluateVirtual("products", doc2)
		if err != nil {
			t.Fatalf("EvaluateVirtual failed: %v", err)
		}

		isExpensive2, ok := result2["is_expensive"].(bool)
		if !ok {
			t.Fatalf("is_expensive is not bool: %T", result2["is_expensive"])
		}

		if isExpensive2 {
			t.Error("is_expensive should be false for price <= 100")
		}
	})
}

// ============================================================================
// Expression Evaluation Tests
// ============================================================================

func TestEvaluateExpression(t *testing.T) {
	doc := map[string]interface{}{
		"a":     10,
		"b":     5,
		"name":  "John",
		"items": []interface{}{1, 2, 3, 4, 5},
		"nested": map[string]interface{}{
			"value": 42,
		},
	}

	tests := []struct {
		name     string
		expr     interface{}
		expected interface{}
		hasError bool
	}{
		// Literals
		{
			name:     "string literal",
			expr:     "hello",
			expected: "hello",
		},
		{
			name:     "number literal",
			expr:     42,
			expected: 42,
		},
		{
			name:     "boolean literal",
			expr:     true,
			expected: true,
		},

		// Field references
		{
			name:     "simple field reference",
			expr:     "$a",
			expected: 10,
		},
		{
			name:     "nested field reference",
			expr:     "$nested.value",
			expected: 42,
		},
		{
			name:     "missing field reference",
			expr:     "$missing",
			expected: nil,
		},

		// Arithmetic operators
		{
			name:     "$add",
			expr:     map[string]interface{}{"$add": []interface{}{"$a", "$b"}},
			expected: float64(15),
		},
		{
			name:     "$subtract",
			expr:     map[string]interface{}{"$subtract": []interface{}{"$a", "$b"}},
			expected: float64(5),
		},
		{
			name:     "$multiply",
			expr:     map[string]interface{}{"$multiply": []interface{}{"$a", "$b"}},
			expected: float64(50),
		},
		{
			name:     "$divide",
			expr:     map[string]interface{}{"$divide": []interface{}{"$a", "$b"}},
			expected: float64(2),
		},
		{
			name:     "$sum with array",
			expr:     map[string]interface{}{"$sum": "$items"},
			expected: float64(15),
		},
		{
			name:     "$abs positive",
			expr:     map[string]interface{}{"$abs": 5},
			expected: float64(5),
		},
		{
			name:     "$abs negative",
			expr:     map[string]interface{}{"$abs": -5},
			expected: float64(5),
		},
		{
			name:     "$ceil",
			expr:     map[string]interface{}{"$ceil": 4.3},
			expected: float64(5),
		},
		{
			name:     "$floor",
			expr:     map[string]interface{}{"$floor": 4.7},
			expected: float64(4),
		},
		{
			name:     "$mod",
			expr:     map[string]interface{}{"$mod": []interface{}{10, 3}},
			expected: float64(1),
		},
		{
			name:     "$round integer",
			expr:     map[string]interface{}{"$round": 4.5},
			expected: float64(5),
		},
		{
			name:     "$round with places",
			expr:     map[string]interface{}{"$round": []interface{}{4.567, 2}},
			expected: float64(4.57),
		},

		// String operators
		{
			name:     "$concat",
			expr:     map[string]interface{}{"$concat": []interface{}{"Hello", " ", "World"}},
			expected: "Hello World",
		},
		{
			name:     "$toLower",
			expr:     map[string]interface{}{"$toLower": "HELLO"},
			expected: "hello",
		},
		{
			name:     "$toUpper",
			expr:     map[string]interface{}{"$toUpper": "hello"},
			expected: "HELLO",
		},
		{
			name:     "$trim",
			expr:     map[string]interface{}{"$trim": "  hello  "},
			expected: "hello",
		},
		{
			name:     "$substr",
			expr:     map[string]interface{}{"$substr": []interface{}{"hello", 0, 3}},
			expected: "hel",
		},
		{
			name:     "$strLenCP",
			expr:     map[string]interface{}{"$strLenCP": "hello"},
			expected: 5,
		},

		// Array operators
		{
			name:     "$size",
			expr:     map[string]interface{}{"$size": "$items"},
			expected: 5,
		},
		{
			name:     "$first",
			expr:     map[string]interface{}{"$first": "$items"},
			expected: 1,
		},
		{
			name:     "$last",
			expr:     map[string]interface{}{"$last": "$items"},
			expected: 5,
		},
		{
			name:     "$arrayElemAt positive",
			expr:     map[string]interface{}{"$arrayElemAt": []interface{}{"$items", 2}},
			expected: 3,
		},
		{
			name:     "$arrayElemAt negative",
			expr:     map[string]interface{}{"$arrayElemAt": []interface{}{"$items", -1}},
			expected: 5,
		},
		{
			name:     "$reverseArray",
			expr:     map[string]interface{}{"$reverseArray": []interface{}{1, 2, 3}},
			expected: []interface{}{3, 2, 1},
		},
		{
			name:     "$slice from start",
			expr:     map[string]interface{}{"$slice": []interface{}{"$items", 3}},
			expected: []interface{}{1, 2, 3},
		},
		{
			name:     "$slice from end",
			expr:     map[string]interface{}{"$slice": []interface{}{"$items", -2}},
			expected: []interface{}{4, 5},
		},
		{
			name:     "$in true",
			expr:     map[string]interface{}{"$in": []interface{}{3, "$items"}},
			expected: true,
		},
		{
			name:     "$in false",
			expr:     map[string]interface{}{"$in": []interface{}{10, "$items"}},
			expected: false,
		},

		// Comparison operators
		{
			name:     "$eq true",
			expr:     map[string]interface{}{"$eq": []interface{}{"$a", 10}},
			expected: true,
		},
		{
			name:     "$eq false",
			expr:     map[string]interface{}{"$eq": []interface{}{"$a", 5}},
			expected: false,
		},
		{
			name:     "$ne",
			expr:     map[string]interface{}{"$ne": []interface{}{"$a", 5}},
			expected: true,
		},
		{
			name:     "$gt",
			expr:     map[string]interface{}{"$gt": []interface{}{"$a", "$b"}},
			expected: true,
		},
		{
			name:     "$gte",
			expr:     map[string]interface{}{"$gte": []interface{}{"$a", 10}},
			expected: true,
		},
		{
			name:     "$lt",
			expr:     map[string]interface{}{"$lt": []interface{}{"$b", "$a"}},
			expected: true,
		},
		{
			name:     "$lte",
			expr:     map[string]interface{}{"$lte": []interface{}{"$a", 10}},
			expected: true,
		},
		{
			name:     "$cmp equal",
			expr:     map[string]interface{}{"$cmp": []interface{}{5, 5}},
			expected: 0,
		},
		{
			name:     "$cmp greater",
			expr:     map[string]interface{}{"$cmp": []interface{}{10, 5}},
			expected: 1,
		},
		{
			name:     "$cmp less",
			expr:     map[string]interface{}{"$cmp": []interface{}{5, 10}},
			expected: -1,
		},

		// Logical operators
		{
			name:     "$and true",
			expr:     map[string]interface{}{"$and": []interface{}{true, true}},
			expected: true,
		},
		{
			name:     "$and false",
			expr:     map[string]interface{}{"$and": []interface{}{true, false}},
			expected: false,
		},
		{
			name:     "$or true",
			expr:     map[string]interface{}{"$or": []interface{}{false, true}},
			expected: true,
		},
		{
			name:     "$or false",
			expr:     map[string]interface{}{"$or": []interface{}{false, false}},
			expected: false,
		},
		{
			name:     "$not true",
			expr:     map[string]interface{}{"$not": []interface{}{false}},
			expected: true,
		},
		{
			name:     "$not false",
			expr:     map[string]interface{}{"$not": []interface{}{true}},
			expected: false,
		},

		// Conditional operators
		{
			name: "$cond object form true",
			expr: map[string]interface{}{
				"$cond": map[string]interface{}{
					"if":   true,
					"then": "yes",
					"else": "no",
				},
			},
			expected: "yes",
		},
		{
			name: "$cond object form false",
			expr: map[string]interface{}{
				"$cond": map[string]interface{}{
					"if":   false,
					"then": "yes",
					"else": "no",
				},
			},
			expected: "no",
		},
		{
			name:     "$cond array form",
			expr:     map[string]interface{}{"$cond": []interface{}{true, "yes", "no"}},
			expected: "yes",
		},
		{
			name:     "$ifNull with value",
			expr:     map[string]interface{}{"$ifNull": []interface{}{"$name", "default"}},
			expected: "John",
		},
		{
			name:     "$ifNull with null",
			expr:     map[string]interface{}{"$ifNull": []interface{}{"$missing", "default"}},
			expected: "default",
		},

		// Type conversion operators
		{
			name:     "$toString",
			expr:     map[string]interface{}{"$toString": 42},
			expected: "42",
		},
		{
			name:     "$toInt",
			expr:     map[string]interface{}{"$toInt": 3.7},
			expected: int64(3),
		},
		{
			name:     "$toDouble",
			expr:     map[string]interface{}{"$toDouble": 42},
			expected: float64(42),
		},
		{
			name:     "$toBool true",
			expr:     map[string]interface{}{"$toBool": 1},
			expected: true,
		},
		{
			name:     "$toBool false",
			expr:     map[string]interface{}{"$toBool": 0},
			expected: false,
		},

		// Literal operator
		{
			name:     "$literal",
			expr:     map[string]interface{}{"$literal": "$notAField"},
			expected: "$notAField",
		},

		// Error cases
		{
			name:     "$divide by zero",
			expr:     map[string]interface{}{"$divide": []interface{}{10, 0}},
			hasError: true,
		},
		{
			name:     "unsupported operator",
			expr:     map[string]interface{}{"$unsupported": nil},
			hasError: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := EvaluateExpression(tt.expr, doc)

			if tt.hasError {
				if err == nil {
					t.Error("Expected error, got nil")
				}
				return
			}

			if err != nil {
				t.Fatalf("EvaluateExpression failed: %v", err)
			}

			// Handle special comparison for arrays
			if expectedArr, ok := tt.expected.([]interface{}); ok {
				resultArr, ok := result.([]interface{})
				if !ok {
					t.Fatalf("Expected array, got %T", result)
				}
				if len(resultArr) != len(expectedArr) {
					t.Errorf("Array length mismatch: got %d, want %d", len(resultArr), len(expectedArr))
					return
				}
				for i, v := range expectedArr {
					if resultArr[i] != v {
						t.Errorf("Array[%d] = %v, want %v", i, resultArr[i], v)
					}
				}
				return
			}

			if result != tt.expected {
				t.Errorf("EvaluateExpression() = %v (%T), want %v (%T)", result, result, tt.expected, tt.expected)
			}
		})
	}
}

func TestEvaluateMap(t *testing.T) {
	doc := map[string]interface{}{
		"items": []interface{}{
			map[string]interface{}{"price": 10.0, "quantity": 2},
			map[string]interface{}{"price": 5.0, "quantity": 3},
		},
	}

	expr := map[string]interface{}{
		"$map": map[string]interface{}{
			"input": "$items",
			"as":    "item",
			"in": map[string]interface{}{
				"$multiply": []interface{}{"$$item.price", "$$item.quantity"},
			},
		},
	}

	result, err := EvaluateExpression(expr, doc)
	if err != nil {
		t.Fatalf("EvaluateExpression failed: %v", err)
	}

	arr, ok := result.([]interface{})
	if !ok {
		t.Fatalf("Expected array, got %T", result)
	}

	expected := []float64{20.0, 15.0}
	if len(arr) != len(expected) {
		t.Fatalf("Array length mismatch: got %d, want %d", len(arr), len(expected))
	}

	for i, v := range expected {
		if arr[i].(float64) != v {
			t.Errorf("Array[%d] = %v, want %v", i, arr[i], v)
		}
	}
}

func TestEvaluateFilter(t *testing.T) {
	doc := map[string]interface{}{
		"items": []interface{}{1, 2, 3, 4, 5},
	}

	expr := map[string]interface{}{
		"$filter": map[string]interface{}{
			"input": "$items",
			"as":    "num",
			"cond": map[string]interface{}{
				"$gt": []interface{}{"$$num", 2},
			},
		},
	}

	result, err := EvaluateExpression(expr, doc)
	if err != nil {
		t.Fatalf("EvaluateExpression failed: %v", err)
	}

	arr, ok := result.([]interface{})
	if !ok {
		t.Fatalf("Expected array, got %T", result)
	}

	expected := []int{3, 4, 5}
	if len(arr) != len(expected) {
		t.Fatalf("Array length mismatch: got %d, want %d", len(arr), len(expected))
	}

	for i, v := range expected {
		if arr[i].(int) != v {
			t.Errorf("Array[%d] = %v, want %v", i, arr[i], v)
		}
	}
}

func TestEvaluateReduce(t *testing.T) {
	doc := map[string]interface{}{
		"items": []interface{}{1, 2, 3, 4, 5},
	}

	expr := map[string]interface{}{
		"$reduce": map[string]interface{}{
			"input":        "$items",
			"initialValue": 0,
			"in": map[string]interface{}{
				"$add": []interface{}{"$$value", "$$this"},
			},
		},
	}

	result, err := EvaluateExpression(expr, doc)
	if err != nil {
		t.Fatalf("EvaluateExpression failed: %v", err)
	}

	if result.(float64) != 15.0 {
		t.Errorf("EvaluateExpression() = %v, want %v", result, 15.0)
	}
}

func TestEvaluateSwitch(t *testing.T) {
	doc := map[string]interface{}{
		"grade": 85,
	}

	expr := map[string]interface{}{
		"$switch": map[string]interface{}{
			"branches": []interface{}{
				map[string]interface{}{
					"case": map[string]interface{}{"$gte": []interface{}{"$grade", 90}},
					"then": "A",
				},
				map[string]interface{}{
					"case": map[string]interface{}{"$gte": []interface{}{"$grade", 80}},
					"then": "B",
				},
				map[string]interface{}{
					"case": map[string]interface{}{"$gte": []interface{}{"$grade", 70}},
					"then": "C",
				},
			},
			"default": "F",
		},
	}

	result, err := EvaluateExpression(expr, doc)
	if err != nil {
		t.Fatalf("EvaluateExpression failed: %v", err)
	}

	if result != "B" {
		t.Errorf("EvaluateExpression() = %v, want %v", result, "B")
	}
}

func TestEvaluateConcatArrays(t *testing.T) {
	doc := map[string]interface{}{
		"arr1": []interface{}{1, 2},
		"arr2": []interface{}{3, 4},
	}

	expr := map[string]interface{}{
		"$concatArrays": []interface{}{"$arr1", "$arr2"},
	}

	result, err := EvaluateExpression(expr, doc)
	if err != nil {
		t.Fatalf("EvaluateExpression failed: %v", err)
	}

	arr, ok := result.([]interface{})
	if !ok {
		t.Fatalf("Expected array, got %T", result)
	}

	expected := []int{1, 2, 3, 4}
	if len(arr) != len(expected) {
		t.Fatalf("Array length mismatch: got %d, want %d", len(arr), len(expected))
	}

	for i, v := range expected {
		if arr[i].(int) != v {
			t.Errorf("Array[%d] = %v, want %v", i, arr[i], v)
		}
	}
}

func TestEvaluateObjectToArray(t *testing.T) {
	doc := map[string]interface{}{
		"obj": map[string]interface{}{
			"a": 1,
			"b": 2,
		},
	}

	expr := map[string]interface{}{
		"$objectToArray": "$obj",
	}

	result, err := EvaluateExpression(expr, doc)
	if err != nil {
		t.Fatalf("EvaluateExpression failed: %v", err)
	}

	arr, ok := result.([]interface{})
	if !ok {
		t.Fatalf("Expected array, got %T", result)
	}

	if len(arr) != 2 {
		t.Fatalf("Array length = %d, want 2", len(arr))
	}

	// Check first element (a)
	elem0 := arr[0].(map[string]interface{})
	if elem0["k"] != "a" || elem0["v"] != 1 {
		t.Errorf("First element = %v, want {k: a, v: 1}", elem0)
	}

	// Check second element (b)
	elem1 := arr[1].(map[string]interface{})
	if elem1["k"] != "b" || elem1["v"] != 2 {
		t.Errorf("Second element = %v, want {k: b, v: 2}", elem1)
	}
}

func TestEvaluateArrayToObject(t *testing.T) {
	doc := map[string]interface{}{
		"arr": []interface{}{
			map[string]interface{}{"k": "a", "v": 1},
			map[string]interface{}{"k": "b", "v": 2},
		},
	}

	expr := map[string]interface{}{
		"$arrayToObject": "$arr",
	}

	result, err := EvaluateExpression(expr, doc)
	if err != nil {
		t.Fatalf("EvaluateExpression failed: %v", err)
	}

	obj, ok := result.(map[string]interface{})
	if !ok {
		t.Fatalf("Expected object, got %T", result)
	}

	if obj["a"] != 1 || obj["b"] != 2 {
		t.Errorf("Object = %v, want {a: 1, b: 2}", obj)
	}
}

func TestEvaluateMergeObjects(t *testing.T) {
	doc := map[string]interface{}{
		"obj1": map[string]interface{}{"a": 1, "b": 2},
		"obj2": map[string]interface{}{"b": 3, "c": 4},
	}

	expr := map[string]interface{}{
		"$mergeObjects": []interface{}{"$obj1", "$obj2"},
	}

	result, err := EvaluateExpression(expr, doc)
	if err != nil {
		t.Fatalf("EvaluateExpression failed: %v", err)
	}

	obj, ok := result.(map[string]interface{})
	if !ok {
		t.Fatalf("Expected object, got %T", result)
	}

	// obj2's "b" should override obj1's "b"
	if obj["a"] != 1 || obj["b"] != 3 || obj["c"] != 4 {
		t.Errorf("Object = %v, want {a: 1, b: 3, c: 4}", obj)
	}
}

func TestResolveFieldRef(t *testing.T) {
	doc := map[string]interface{}{
		"name": "John",
		"address": map[string]interface{}{
			"city": "NYC",
			"country": map[string]interface{}{
				"code": "US",
			},
		},
	}

	tests := []struct {
		name     string
		ref      string
		expected interface{}
		hasError bool
	}{
		{
			name:     "simple field",
			ref:      "$name",
			expected: "John",
		},
		{
			name:     "nested field",
			ref:      "$address.city",
			expected: "NYC",
		},
		{
			name:     "deeply nested field",
			ref:      "$address.country.code",
			expected: "US",
		},
		{
			name:     "missing field",
			ref:      "$missing",
			expected: nil,
		},
		{
			name:     "missing nested field",
			ref:      "$address.missing",
			expected: nil,
		},
		{
			name:     "invalid reference format",
			ref:      "name",
			hasError: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := ResolveFieldRef(tt.ref, doc)

			if tt.hasError {
				if err == nil {
					t.Error("Expected error, got nil")
				}
				return
			}

			if err != nil {
				t.Fatalf("ResolveFieldRef failed: %v", err)
			}

			if result != tt.expected {
				t.Errorf("ResolveFieldRef() = %v, want %v", result, tt.expected)
			}
		})
	}
}

func TestComplexOrderCalculation(t *testing.T) {
	// This test simulates a realistic e-commerce order calculation
	doc := map[string]interface{}{
		"items": []interface{}{
			map[string]interface{}{
				"product":  "Widget A",
				"price":    19.99,
				"quantity": 3,
			},
			map[string]interface{}{
				"product":  "Widget B",
				"price":    29.99,
				"quantity": 2,
			},
			map[string]interface{}{
				"product":  "Widget C",
				"price":    9.99,
				"quantity": 5,
			},
		},
		"discount_percent": 10,
	}

	// Calculate subtotal: sum of (price * quantity) for each item
	subtotalExpr := map[string]interface{}{
		"$sum": map[string]interface{}{
			"$map": map[string]interface{}{
				"input": "$items",
				"as":    "item",
				"in": map[string]interface{}{
					"$multiply": []interface{}{"$$item.price", "$$item.quantity"},
				},
			},
		},
	}

	subtotal, err := EvaluateExpression(subtotalExpr, doc)
	if err != nil {
		t.Fatalf("Failed to calculate subtotal: %v", err)
	}

	expectedSubtotal := 19.99*3 + 29.99*2 + 9.99*5 // ~169.9
	// Use approximate comparison due to floating point precision
	if !floatEquals(subtotal.(float64), expectedSubtotal) {
		t.Errorf("Subtotal = %v, want approximately %v", subtotal, expectedSubtotal)
	}

	// Add subtotal to doc for total calculation
	doc["subtotal"] = subtotal

	// Calculate total with discount
	totalExpr := map[string]interface{}{
		"$subtract": []interface{}{
			"$subtotal",
			map[string]interface{}{
				"$multiply": []interface{}{
					"$subtotal",
					map[string]interface{}{
						"$divide": []interface{}{"$discount_percent", 100},
					},
				},
			},
		},
	}

	total, err := EvaluateExpression(totalExpr, doc)
	if err != nil {
		t.Fatalf("Failed to calculate total: %v", err)
	}

	expectedTotal := expectedSubtotal - (expectedSubtotal * 0.10)
	// Use approximate comparison due to floating point precision
	if !floatEquals(total.(float64), expectedTotal) {
		t.Errorf("Total = %v, want approximately %v", total, expectedTotal)
	}
}

// floatEquals compares two float64 values with a small epsilon for floating point precision
func floatEquals(a, b float64) bool {
	const epsilon = 1e-9
	diff := a - b
	if diff < 0 {
		diff = -diff
	}
	return diff < epsilon
}

func TestNullHandling(t *testing.T) {
	doc := map[string]interface{}{
		"name": "John",
	}

	tests := []struct {
		name     string
		expr     interface{}
		expected interface{}
		hasError bool
	}{
		{
			name:     "$concat with null returns null",
			expr:     map[string]interface{}{"$concat": []interface{}{"$name", "$missing"}},
			expected: nil,
		},
		{
			name:     "$size with null returns error",
			expr:     map[string]interface{}{"$size": "$missing"},
			hasError: true,
		},
		{
			name:     "$first with null returns null",
			expr:     map[string]interface{}{"$first": "$missing"},
			expected: nil,
		},
		{
			name:     "$ifNull provides fallback",
			expr:     map[string]interface{}{"$ifNull": []interface{}{"$missing", "default"}},
			expected: "default",
		},
		{
			name:     "$toLower with null returns null",
			expr:     map[string]interface{}{"$toLower": "$missing"},
			expected: nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := EvaluateExpression(tt.expr, doc)

			if tt.hasError {
				if err == nil {
					t.Error("Expected error, got nil")
				}
				return
			}

			if err != nil {
				t.Fatalf("EvaluateExpression failed: %v", err)
			}

			if result != tt.expected {
				t.Errorf("EvaluateExpression() = %v, want %v", result, tt.expected)
			}
		})
	}
}

func TestEdgeCases(t *testing.T) {
	t.Run("empty array sum", func(t *testing.T) {
		doc := map[string]interface{}{
			"items": []interface{}{},
		}

		expr := map[string]interface{}{"$sum": "$items"}
		result, err := EvaluateExpression(expr, doc)
		if err != nil {
			t.Fatalf("Failed: %v", err)
		}

		if result.(float64) != 0 {
			t.Errorf("Sum of empty array = %v, want 0", result)
		}
	})

	t.Run("empty array filter", func(t *testing.T) {
		doc := map[string]interface{}{
			"items": []interface{}{1, 2, 3},
		}

		expr := map[string]interface{}{
			"$filter": map[string]interface{}{
				"input": "$items",
				"as":    "num",
				"cond":  map[string]interface{}{"$gt": []interface{}{"$$num", 100}},
			},
		}

		result, err := EvaluateExpression(expr, doc)
		if err != nil {
			t.Fatalf("Failed: %v", err)
		}

		arr := result.([]interface{})
		if len(arr) != 0 {
			t.Errorf("Filter result = %v, want empty array", arr)
		}
	})

	t.Run("deeply nested expression", func(t *testing.T) {
		doc := map[string]interface{}{
			"value": 10,
		}

		// ((10 + 5) * 2) - 3 = 27
		expr := map[string]interface{}{
			"$subtract": []interface{}{
				map[string]interface{}{
					"$multiply": []interface{}{
						map[string]interface{}{
							"$add": []interface{}{"$value", 5},
						},
						2,
					},
				},
				3,
			},
		}

		result, err := EvaluateExpression(expr, doc)
		if err != nil {
			t.Fatalf("Failed: %v", err)
		}

		if result.(float64) != 27.0 {
			t.Errorf("Result = %v, want 27", result)
		}
	})
}

func TestVariableScoping(t *testing.T) {
	doc := map[string]interface{}{
		"items": []interface{}{
			map[string]interface{}{
				"name":     "A",
				"subitems": []interface{}{1, 2, 3},
			},
			map[string]interface{}{
				"name":     "B",
				"subitems": []interface{}{4, 5},
			},
		},
	}

	// Nested $map operations with different variable names
	expr := map[string]interface{}{
		"$map": map[string]interface{}{
			"input": "$items",
			"as":    "item",
			"in": map[string]interface{}{
				"name": "$$item.name",
				"sum": map[string]interface{}{
					"$sum": "$$item.subitems",
				},
			},
		},
	}

	result, err := EvaluateExpression(expr, doc)
	if err != nil {
		t.Fatalf("Failed: %v", err)
	}

	arr := result.([]interface{})
	if len(arr) != 2 {
		t.Fatalf("Result array length = %d, want 2", len(arr))
	}

	// Check first item
	item0 := arr[0].(map[string]interface{})
	if item0["name"] != "A" || item0["sum"].(float64) != 6.0 {
		t.Errorf("First item = %v, want {name: A, sum: 6}", item0)
	}

	// Check second item
	item1 := arr[1].(map[string]interface{})
	if item1["name"] != "B" || item1["sum"].(float64) != 9.0 {
		t.Errorf("Second item = %v, want {name: B, sum: 9}", item1)
	}
}
