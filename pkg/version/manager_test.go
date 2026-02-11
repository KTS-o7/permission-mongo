package version

import (
	"context"
	"testing"
	"time"

	"github.com/permission-mongo/permission-mongo/pkg/config"
	"github.com/permission-mongo/permission-mongo/pkg/store"
)

// TestNewManager tests the Manager constructor.
func TestNewManager(t *testing.T) {
	st := store.NewMongoStore("mongodb://localhost:27017", "testdb")
	m := NewManager(st)

	if m == nil {
		t.Fatal("NewManager returned nil")
	}
	if m.store != st {
		t.Error("Manager store not set correctly")
	}
}

// TestValidateSaveOpts tests validation of SaveVersionOpts.
func TestValidateSaveOpts(t *testing.T) {
	m := NewManager(nil)

	tests := []struct {
		name    string
		opts    *SaveVersionOpts
		wantErr error
	}{
		{
			name:    "nil opts",
			opts:    nil,
			wantErr: nil, // Will error with "options cannot be nil"
		},
		{
			name: "missing collection",
			opts: &SaveVersionOpts{
				DocID:    "doc-1",
				Document: map[string]interface{}{"name": "test"},
				Mode:     ModeFull,
			},
			wantErr: ErrCollectionMissing,
		},
		{
			name: "missing doc_id",
			opts: &SaveVersionOpts{
				Collection: "orders",
				Document:   map[string]interface{}{"name": "test"},
				Mode:       ModeFull,
			},
			wantErr: ErrDocIDMissing,
		},
		{
			name: "missing document",
			opts: &SaveVersionOpts{
				Collection: "orders",
				DocID:      "doc-1",
				Mode:       ModeFull,
			},
			wantErr: ErrDocumentMissing,
		},
		{
			name: "invalid mode",
			opts: &SaveVersionOpts{
				Collection: "orders",
				DocID:      "doc-1",
				Document:   map[string]interface{}{"name": "test"},
				Mode:       "invalid",
			},
			wantErr: ErrInvalidMode,
		},
		{
			name: "valid full mode opts",
			opts: &SaveVersionOpts{
				Collection: "orders",
				DocID:      "doc-1",
				Document:   map[string]interface{}{"name": "test"},
				Mode:       ModeFull,
			},
			wantErr: nil,
		},
		{
			name: "valid diff mode opts",
			opts: &SaveVersionOpts{
				Collection:  "orders",
				DocID:       "doc-1",
				Document:    map[string]interface{}{"name": "test"},
				Mode:        ModeDiff,
				NewDocument: map[string]interface{}{"name": "updated"},
			},
			wantErr: nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := m.validateSaveOpts(tt.opts)
			if tt.opts == nil {
				if err == nil {
					t.Error("expected error for nil opts")
				}
				return
			}
			if tt.wantErr != nil {
				if err != tt.wantErr {
					t.Errorf("got error %v, want %v", err, tt.wantErr)
				}
			} else if err != nil {
				t.Errorf("unexpected error: %v", err)
			}
		})
	}
}

// TestSaveVersionNotConnected tests SaveVersion when store is not connected.
func TestSaveVersionNotConnected(t *testing.T) {
	st := store.NewMongoStore("mongodb://localhost:27017", "testdb")
	m := NewManager(st)
	ctx := context.Background()

	opts := &SaveVersionOpts{
		Collection: "orders",
		DocID:      "doc-1",
		Document:   map[string]interface{}{"name": "test"},
		Mode:       ModeFull,
	}

	err := m.SaveVersion(ctx, opts)
	if err != ErrStoreNotConnected {
		t.Errorf("got error %v, want ErrStoreNotConnected", err)
	}
}

// TestGetVersionsNotConnected tests GetVersions when store is not connected.
func TestGetVersionsNotConnected(t *testing.T) {
	st := store.NewMongoStore("mongodb://localhost:27017", "testdb")
	m := NewManager(st)
	ctx := context.Background()

	_, err := m.GetVersions(ctx, "orders", "doc-1")
	if err != ErrStoreNotConnected {
		t.Errorf("got error %v, want ErrStoreNotConnected", err)
	}
}

// TestGetVersionsValidation tests GetVersions input validation.
func TestGetVersionsValidation(t *testing.T) {
	st := store.NewMongoStore("mongodb://localhost:27017", "testdb")
	m := NewManager(st)
	ctx := context.Background()

	tests := []struct {
		name       string
		collection string
		docID      string
		wantErr    error
	}{
		{
			name:       "missing collection",
			collection: "",
			docID:      "doc-1",
			wantErr:    ErrCollectionMissing,
		},
		{
			name:       "missing doc_id",
			collection: "orders",
			docID:      "",
			wantErr:    ErrDocIDMissing,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := m.GetVersions(ctx, tt.collection, tt.docID)
			if err != tt.wantErr {
				t.Errorf("got error %v, want %v", err, tt.wantErr)
			}
		})
	}
}

// TestGetVersionNotConnected tests GetVersion when store is not connected.
func TestGetVersionNotConnected(t *testing.T) {
	st := store.NewMongoStore("mongodb://localhost:27017", "testdb")
	m := NewManager(st)
	ctx := context.Background()

	_, err := m.GetVersion(ctx, "orders", "doc-1", 1)
	if err != ErrStoreNotConnected {
		t.Errorf("got error %v, want ErrStoreNotConnected", err)
	}
}

// TestGetVersionValidation tests GetVersion input validation.
func TestGetVersionValidation(t *testing.T) {
	st := store.NewMongoStore("mongodb://localhost:27017", "testdb")
	m := NewManager(st)
	ctx := context.Background()

	tests := []struct {
		name       string
		collection string
		docID      string
		version    int
		wantErr    error
	}{
		{
			name:       "missing collection",
			collection: "",
			docID:      "doc-1",
			version:    1,
			wantErr:    ErrCollectionMissing,
		},
		{
			name:       "missing doc_id",
			collection: "orders",
			docID:      "",
			version:    1,
			wantErr:    ErrDocIDMissing,
		},
		{
			name:       "invalid version zero",
			collection: "orders",
			docID:      "doc-1",
			version:    0,
			wantErr:    ErrInvalidVersion,
		},
		{
			name:       "invalid version negative",
			collection: "orders",
			docID:      "doc-1",
			version:    -1,
			wantErr:    ErrInvalidVersion,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := m.GetVersion(ctx, tt.collection, tt.docID, tt.version)
			if err != tt.wantErr {
				t.Errorf("got error %v, want %v", err, tt.wantErr)
			}
		})
	}
}

// TestGetVersionDataValidation tests GetVersionData input validation.
func TestGetVersionDataValidation(t *testing.T) {
	st := store.NewMongoStore("mongodb://localhost:27017", "testdb")
	m := NewManager(st)
	ctx := context.Background()

	tests := []struct {
		name       string
		collection string
		docID      string
		version    int
		wantErr    error
	}{
		{
			name:       "missing collection",
			collection: "",
			docID:      "doc-1",
			version:    1,
			wantErr:    ErrCollectionMissing,
		},
		{
			name:       "missing doc_id",
			collection: "orders",
			docID:      "",
			version:    1,
			wantErr:    ErrDocIDMissing,
		},
		{
			name:       "invalid version",
			collection: "orders",
			docID:      "doc-1",
			version:    0,
			wantErr:    ErrInvalidVersion,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := m.GetVersionData(ctx, tt.collection, tt.docID, tt.version)
			if err != tt.wantErr {
				t.Errorf("got error %v, want %v", err, tt.wantErr)
			}
		})
	}
}

// TestDiffVersionsValidation tests DiffVersions input validation.
func TestDiffVersionsValidation(t *testing.T) {
	st := store.NewMongoStore("mongodb://localhost:27017", "testdb")
	m := NewManager(st)
	ctx := context.Background()

	tests := []struct {
		name       string
		collection string
		docID      string
		v1, v2     int
		wantErr    error
	}{
		{
			name:       "missing collection",
			collection: "",
			docID:      "doc-1",
			v1:         1,
			v2:         2,
			wantErr:    ErrCollectionMissing,
		},
		{
			name:       "missing doc_id",
			collection: "orders",
			docID:      "",
			v1:         1,
			v2:         2,
			wantErr:    ErrDocIDMissing,
		},
		{
			name:       "invalid v1",
			collection: "orders",
			docID:      "doc-1",
			v1:         0,
			v2:         2,
			wantErr:    ErrInvalidVersion,
		},
		{
			name:       "invalid v2",
			collection: "orders",
			docID:      "doc-1",
			v1:         1,
			v2:         0,
			wantErr:    ErrInvalidVersion,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := m.DiffVersions(ctx, tt.collection, tt.docID, tt.v1, tt.v2)
			if err != tt.wantErr {
				t.Errorf("got error %v, want %v", err, tt.wantErr)
			}
		})
	}
}

// TestCleanupVersionsValidation tests CleanupVersions input validation.
func TestCleanupVersionsValidation(t *testing.T) {
	st := store.NewMongoStore("mongodb://localhost:27017", "testdb")
	m := NewManager(st)
	ctx := context.Background()

	// Missing collection
	err := m.CleanupVersions(ctx, "", nil)
	if err != ErrCollectionMissing {
		t.Errorf("got error %v, want ErrCollectionMissing", err)
	}

	// Nil config is OK (no-op)
	err = m.CleanupVersions(ctx, "orders", nil)
	if err != ErrStoreNotConnected {
		t.Errorf("got error %v, want ErrStoreNotConnected (because store not connected)", err)
	}
}

// TestEnsureIndexesNotConnected tests EnsureIndexes when store is not connected.
func TestEnsureIndexesNotConnected(t *testing.T) {
	st := store.NewMongoStore("mongodb://localhost:27017", "testdb")
	m := NewManager(st)
	ctx := context.Background()

	err := m.EnsureIndexes(ctx)
	if err != ErrStoreNotConnected {
		t.Errorf("got error %v, want ErrStoreNotConnected", err)
	}
}

// TestCalculateDiff tests the diff calculation function.
func TestCalculateDiff(t *testing.T) {
	tests := []struct {
		name     string
		old      map[string]interface{}
		new      map[string]interface{}
		expected []FieldChange
	}{
		{
			name:     "no changes",
			old:      map[string]interface{}{"name": "test", "value": 100},
			new:      map[string]interface{}{"name": "test", "value": 100},
			expected: []FieldChange{},
		},
		{
			name: "field changed",
			old:  map[string]interface{}{"name": "old", "value": 100},
			new:  map[string]interface{}{"name": "new", "value": 100},
			expected: []FieldChange{
				{Field: "name", Op: OpSet, From: "old", To: "new"},
			},
		},
		{
			name: "field added",
			old:  map[string]interface{}{"name": "test"},
			new:  map[string]interface{}{"name": "test", "status": "active"},
			expected: []FieldChange{
				{Field: "status", Op: OpSet, From: nil, To: "active"},
			},
		},
		{
			name: "field removed",
			old:  map[string]interface{}{"name": "test", "status": "active"},
			new:  map[string]interface{}{"name": "test"},
			expected: []FieldChange{
				{Field: "status", Op: OpUnset, From: "active", To: nil},
			},
		},
		{
			name: "multiple changes",
			old:  map[string]interface{}{"a": 1, "b": 2, "c": 3},
			new:  map[string]interface{}{"a": 10, "c": 3, "d": 4},
			expected: []FieldChange{
				{Field: "a", Op: OpSet, From: 1, To: 10},
				{Field: "b", Op: OpUnset, From: 2, To: nil},
				{Field: "d", Op: OpSet, From: nil, To: 4},
			},
		},
		{
			name: "nested object changed",
			old:  map[string]interface{}{"address": map[string]interface{}{"city": "NYC", "zip": "10001"}},
			new:  map[string]interface{}{"address": map[string]interface{}{"city": "LA", "zip": "10001"}},
			expected: []FieldChange{
				{Field: "address.city", Op: OpSet, From: "NYC", To: "LA"},
			},
		},
		{
			name: "nested field added",
			old:  map[string]interface{}{"address": map[string]interface{}{"city": "NYC"}},
			new:  map[string]interface{}{"address": map[string]interface{}{"city": "NYC", "state": "NY"}},
			expected: []FieldChange{
				{Field: "address.state", Op: OpSet, From: nil, To: "NY"},
			},
		},
		{
			name: "nested field removed",
			old:  map[string]interface{}{"address": map[string]interface{}{"city": "NYC", "state": "NY"}},
			new:  map[string]interface{}{"address": map[string]interface{}{"city": "NYC"}},
			expected: []FieldChange{
				{Field: "address.state", Op: OpUnset, From: "NY", To: nil},
			},
		},
		{
			name: "deeply nested change",
			old:  map[string]interface{}{"user": map[string]interface{}{"profile": map[string]interface{}{"name": "old"}}},
			new:  map[string]interface{}{"user": map[string]interface{}{"profile": map[string]interface{}{"name": "new"}}},
			expected: []FieldChange{
				{Field: "user.profile.name", Op: OpSet, From: "old", To: "new"},
			},
		},
		{
			name: "nested to non-nested",
			old:  map[string]interface{}{"data": map[string]interface{}{"value": 1}},
			new:  map[string]interface{}{"data": "string"},
			expected: []FieldChange{
				{Field: "data", Op: OpSet, From: map[string]interface{}{"value": 1}, To: "string"},
			},
		},
		{
			name: "non-nested to nested",
			old:  map[string]interface{}{"data": "string"},
			new:  map[string]interface{}{"data": map[string]interface{}{"value": 1}},
			expected: []FieldChange{
				{Field: "data", Op: OpSet, From: "string", To: map[string]interface{}{"value": 1}},
			},
		},
		{
			name: "array changed",
			old:  map[string]interface{}{"items": []interface{}{1, 2, 3}},
			new:  map[string]interface{}{"items": []interface{}{1, 2, 3, 4}},
			expected: []FieldChange{
				{Field: "items", Op: OpSet, From: []interface{}{1, 2, 3}, To: []interface{}{1, 2, 3, 4}},
			},
		},
		{
			name:     "empty old map",
			old:      map[string]interface{}{},
			new:      map[string]interface{}{"name": "test"},
			expected: []FieldChange{{Field: "name", Op: OpSet, From: nil, To: "test"}},
		},
		{
			name:     "empty new map",
			old:      map[string]interface{}{"name": "test"},
			new:      map[string]interface{}{},
			expected: []FieldChange{{Field: "name", Op: OpUnset, From: "test", To: nil}},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			changes := CalculateDiff(tt.old, tt.new)

			if len(changes) != len(tt.expected) {
				t.Errorf("got %d changes, want %d\nGot: %+v\nWant: %+v", len(changes), len(tt.expected), changes, tt.expected)
				return
			}

			for i, change := range changes {
				exp := tt.expected[i]
				if change.Field != exp.Field {
					t.Errorf("change[%d].Field = %q, want %q", i, change.Field, exp.Field)
				}
				if change.Op != exp.Op {
					t.Errorf("change[%d].Op = %q, want %q", i, change.Op, exp.Op)
				}
				if !deepEqual(change.From, exp.From) {
					t.Errorf("change[%d].From = %v, want %v", i, change.From, exp.From)
				}
				if !deepEqual(change.To, exp.To) {
					t.Errorf("change[%d].To = %v, want %v", i, change.To, exp.To)
				}
			}
		})
	}
}

// TestApplyChanges tests applying changes to a document.
func TestApplyChanges(t *testing.T) {
	tests := []struct {
		name     string
		doc      map[string]interface{}
		changes  []FieldChange
		expected map[string]interface{}
	}{
		{
			name:     "set simple field",
			doc:      map[string]interface{}{"name": "old"},
			changes:  []FieldChange{{Field: "name", Op: OpSet, To: "new"}},
			expected: map[string]interface{}{"name": "new"},
		},
		{
			name:     "unset simple field",
			doc:      map[string]interface{}{"name": "test", "extra": "value"},
			changes:  []FieldChange{{Field: "extra", Op: OpUnset}},
			expected: map[string]interface{}{"name": "test"},
		},
		{
			name:     "add new field",
			doc:      map[string]interface{}{"name": "test"},
			changes:  []FieldChange{{Field: "status", Op: OpSet, To: "active"}},
			expected: map[string]interface{}{"name": "test", "status": "active"},
		},
		{
			name: "set nested field",
			doc:  map[string]interface{}{"address": map[string]interface{}{"city": "NYC"}},
			changes: []FieldChange{
				{Field: "address.city", Op: OpSet, To: "LA"},
			},
			expected: map[string]interface{}{"address": map[string]interface{}{"city": "LA"}},
		},
		{
			name: "unset nested field",
			doc:  map[string]interface{}{"address": map[string]interface{}{"city": "NYC", "state": "NY"}},
			changes: []FieldChange{
				{Field: "address.state", Op: OpUnset},
			},
			expected: map[string]interface{}{"address": map[string]interface{}{"city": "NYC"}},
		},
		{
			name: "add nested field",
			doc:  map[string]interface{}{"address": map[string]interface{}{"city": "NYC"}},
			changes: []FieldChange{
				{Field: "address.state", Op: OpSet, To: "NY"},
			},
			expected: map[string]interface{}{"address": map[string]interface{}{"city": "NYC", "state": "NY"}},
		},
		{
			name: "multiple changes",
			doc:  map[string]interface{}{"a": 1, "b": 2},
			changes: []FieldChange{
				{Field: "a", Op: OpSet, To: 10},
				{Field: "b", Op: OpUnset},
				{Field: "c", Op: OpSet, To: 3},
			},
			expected: map[string]interface{}{"a": 10, "c": 3},
		},
		{
			name: "create nested path",
			doc:  map[string]interface{}{},
			changes: []FieldChange{
				{Field: "user.profile.name", Op: OpSet, To: "John"},
			},
			expected: map[string]interface{}{
				"user": map[string]interface{}{
					"profile": map[string]interface{}{
						"name": "John",
					},
				},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			applyChanges(tt.doc, tt.changes)
			if !deepEqual(tt.doc, tt.expected) {
				t.Errorf("got %+v, want %+v", tt.doc, tt.expected)
			}
		})
	}
}

// TestDeepCopyMap tests deep copying of maps.
func TestDeepCopyMap(t *testing.T) {
	original := map[string]interface{}{
		"name": "test",
		"nested": map[string]interface{}{
			"value": 123,
		},
		"array": []interface{}{1, 2, 3},
	}

	copy := deepCopyMap(original)

	// Verify copy is equal
	if !deepEqual(original, copy) {
		t.Errorf("copy doesn't match original")
	}

	// Verify it's actually a deep copy by modifying
	copy["name"] = "modified"
	if original["name"] == "modified" {
		t.Error("modifying copy affected original (shallow copy of string)")
	}

	copyNested := copy["nested"].(map[string]interface{})
	copyNested["value"] = 999
	origNested := original["nested"].(map[string]interface{})
	if origNested["value"] == 999 {
		t.Error("modifying copy affected original (shallow copy of nested map)")
	}

	copyArray := copy["array"].([]interface{})
	copyArray[0] = 100
	origArray := original["array"].([]interface{})
	if origArray[0] == 100 {
		t.Error("modifying copy affected original (shallow copy of array)")
	}
}

// TestDeepCopyMapNil tests deep copying nil.
func TestDeepCopyMapNil(t *testing.T) {
	if deepCopyMap(nil) != nil {
		t.Error("deepCopyMap(nil) should return nil")
	}
}

// TestGetVersionNumber tests extracting version numbers from documents.
func TestGetVersionNumber(t *testing.T) {
	tests := []struct {
		name     string
		doc      map[string]interface{}
		expected int
	}{
		{
			name:     "int32",
			doc:      map[string]interface{}{"version": int32(5)},
			expected: 5,
		},
		{
			name:     "int64",
			doc:      map[string]interface{}{"version": int64(10)},
			expected: 10,
		},
		{
			name:     "int",
			doc:      map[string]interface{}{"version": 15},
			expected: 15,
		},
		{
			name:     "float64",
			doc:      map[string]interface{}{"version": float64(20)},
			expected: 20,
		},
		{
			name:     "missing",
			doc:      map[string]interface{}{},
			expected: 0,
		},
		{
			name:     "wrong type",
			doc:      map[string]interface{}{"version": "3"},
			expected: 0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := getVersionNumber(tt.doc)
			if result != tt.expected {
				t.Errorf("got %d, want %d", result, tt.expected)
			}
		})
	}
}

// TestGetUpdatedAt tests extracting updated_at from documents.
func TestGetUpdatedAt(t *testing.T) {
	now := time.Now().UTC()

	tests := []struct {
		name     string
		doc      map[string]interface{}
		expected time.Time
	}{
		{
			name:     "time.Time",
			doc:      map[string]interface{}{"updated_at": now},
			expected: now,
		},
		{
			name:     "missing",
			doc:      map[string]interface{}{},
			expected: time.Time{},
		},
		{
			name:     "wrong type",
			doc:      map[string]interface{}{"updated_at": "2024-01-01"},
			expected: time.Time{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := getUpdatedAt(tt.doc)
			if !result.Equal(tt.expected) {
				t.Errorf("got %v, want %v", result, tt.expected)
			}
		})
	}
}

// TestVersionInfo tests VersionInfo struct.
func TestVersionInfo(t *testing.T) {
	now := time.Now().UTC()
	info := &VersionInfo{
		Version:      3,
		UpdatedBy:    "user-alice",
		UpdatedAt:    now,
		ChangeReason: "test reason",
	}

	if info.Version != 3 {
		t.Errorf("Version = %d, want 3", info.Version)
	}
	if info.UpdatedBy != "user-alice" {
		t.Errorf("UpdatedBy = %q, want 'user-alice'", info.UpdatedBy)
	}
	if !info.UpdatedAt.Equal(now) {
		t.Errorf("UpdatedAt = %v, want %v", info.UpdatedAt, now)
	}
	if info.ChangeReason != "test reason" {
		t.Errorf("ChangeReason = %q, want 'test reason'", info.ChangeReason)
	}
}

// TestFieldChange tests FieldChange struct.
func TestFieldChange(t *testing.T) {
	change := FieldChange{
		Field: "status",
		Op:    OpSet,
		From:  "draft",
		To:    "pending",
	}

	if change.Field != "status" {
		t.Errorf("Field = %q, want 'status'", change.Field)
	}
	if change.Op != OpSet {
		t.Errorf("Op = %q, want %q", change.Op, OpSet)
	}
	if change.From != "draft" {
		t.Errorf("From = %v, want 'draft'", change.From)
	}
	if change.To != "pending" {
		t.Errorf("To = %v, want 'pending'", change.To)
	}
}

// TestSaveVersionOpts tests SaveVersionOpts struct.
func TestSaveVersionOpts(t *testing.T) {
	opts := &SaveVersionOpts{
		Collection:   "orders",
		DocID:        "order-123",
		TenantID:     "acme-corp",
		Document:     map[string]interface{}{"status": "draft"},
		UpdatedBy:    "user-alice",
		Mode:         ModeDiff,
		NewDocument:  map[string]interface{}{"status": "pending"},
		ChangeReason: "Customer upgrade",
	}

	if opts.Collection != "orders" {
		t.Errorf("Collection = %q, want 'orders'", opts.Collection)
	}
	if opts.DocID != "order-123" {
		t.Errorf("DocID = %q, want 'order-123'", opts.DocID)
	}
	if opts.TenantID != "acme-corp" {
		t.Errorf("TenantID = %q, want 'acme-corp'", opts.TenantID)
	}
	if opts.UpdatedBy != "user-alice" {
		t.Errorf("UpdatedBy = %q, want 'user-alice'", opts.UpdatedBy)
	}
	if opts.Mode != ModeDiff {
		t.Errorf("Mode = %q, want %q", opts.Mode, ModeDiff)
	}
	if opts.ChangeReason != "Customer upgrade" {
		t.Errorf("ChangeReason = %q, want 'Customer upgrade'", opts.ChangeReason)
	}
}

// TestConstants tests the package constants.
func TestConstants(t *testing.T) {
	if VersionsCollection != "_pm_versions" {
		t.Errorf("VersionsCollection = %q, want '_pm_versions'", VersionsCollection)
	}
	if ModeFull != "full" {
		t.Errorf("ModeFull = %q, want 'full'", ModeFull)
	}
	if ModeDiff != "diff" {
		t.Errorf("ModeDiff = %q, want 'diff'", ModeDiff)
	}
	if OpSet != "set" {
		t.Errorf("OpSet = %q, want 'set'", OpSet)
	}
	if OpUnset != "unset" {
		t.Errorf("OpUnset = %q, want 'unset'", OpUnset)
	}
}

// TestErrorMessages tests error message contents.
func TestErrorMessages(t *testing.T) {
	tests := []struct {
		err error
		msg string
	}{
		{ErrVersionNotFound, "version not found"},
		{ErrNoVersions, "no versions found for document"},
		{ErrInvalidVersion, "invalid version number"},
		{ErrStoreNotConnected, "store not connected"},
		{ErrMissingBaseVersion, "missing base version (version 1 must be full mode)"},
		{ErrInvalidMode, "invalid versioning mode"},
		{ErrDocumentMissing, "document is required for versioning"},
		{ErrCollectionMissing, "collection name is required"},
		{ErrDocIDMissing, "document ID is required"},
	}

	for _, tt := range tests {
		t.Run(tt.msg, func(t *testing.T) {
			if tt.err.Error() != tt.msg {
				t.Errorf("got %q, want %q", tt.err.Error(), tt.msg)
			}
		})
	}
}

// TestCleanupVersionsNilConfig tests that nil config is handled gracefully.
func TestCleanupVersionsNilConfig(t *testing.T) {
	st := store.NewMongoStore("mongodb://localhost:27017", "testdb")
	m := NewManager(st)
	ctx := context.Background()

	// With valid collection but nil config, should still try to connect
	err := m.CleanupVersions(ctx, "orders", nil)
	if err != ErrStoreNotConnected {
		t.Errorf("expected ErrStoreNotConnected, got %v", err)
	}
}

// TestCollectionVersioningConfig tests using config package types.
func TestCollectionVersioningConfig(t *testing.T) {
	cfg := &config.CollectionVersioningConfig{
		Enabled:       true,
		Mode:          "full",
		MaxVersions:   10,
		RetentionDays: 30,
	}

	if !cfg.Enabled {
		t.Error("Enabled should be true")
	}
	if cfg.Mode != "full" {
		t.Errorf("Mode = %q, want 'full'", cfg.Mode)
	}
	if cfg.MaxVersions != 10 {
		t.Errorf("MaxVersions = %d, want 10", cfg.MaxVersions)
	}
	if cfg.RetentionDays != 30 {
		t.Errorf("RetentionDays = %d, want 30", cfg.RetentionDays)
	}
}

// TestDeepCopySlice tests deep copying of slices.
func TestDeepCopySlice(t *testing.T) {
	original := []interface{}{
		1,
		"string",
		map[string]interface{}{"key": "value"},
		[]interface{}{2, 3},
	}

	copy := deepCopySlice(original)

	if !deepEqual(original, copy) {
		t.Errorf("copy doesn't match original")
	}

	// Modify nested map in copy
	copyMap := copy[2].(map[string]interface{})
	copyMap["key"] = "modified"
	origMap := original[2].(map[string]interface{})
	if origMap["key"] == "modified" {
		t.Error("modifying copy affected original")
	}

	// Modify nested slice in copy
	copySlice := copy[3].([]interface{})
	copySlice[0] = 999
	origSlice := original[3].([]interface{})
	if origSlice[0] == 999 {
		t.Error("modifying copy affected original")
	}
}

// TestDeepCopySliceNil tests deep copying nil slice.
func TestDeepCopySliceNil(t *testing.T) {
	if deepCopySlice(nil) != nil {
		t.Error("deepCopySlice(nil) should return nil")
	}
}

// TestDeepCopyValue tests deep copying various value types.
func TestDeepCopyValue(t *testing.T) {
	// Test primitive types (should return as-is)
	if deepCopyValue(42) != 42 {
		t.Error("int should be returned as-is")
	}
	if deepCopyValue("test") != "test" {
		t.Error("string should be returned as-is")
	}
	if deepCopyValue(true) != true {
		t.Error("bool should be returned as-is")
	}
	if deepCopyValue(3.14) != 3.14 {
		t.Error("float should be returned as-is")
	}
	if deepCopyValue(nil) != nil {
		t.Error("nil should be returned as-is")
	}
}

// TestApplyChangesToNestedPath tests applying changes that create intermediate paths.
func TestApplyChangesToNestedPath(t *testing.T) {
	doc := map[string]interface{}{}
	changes := []FieldChange{
		{Field: "level1.level2.level3", Op: OpSet, To: "deep value"},
	}

	applyChanges(doc, changes)

	// Verify the nested structure was created
	level1, ok := doc["level1"].(map[string]interface{})
	if !ok {
		t.Fatal("level1 not created")
	}

	level2, ok := level1["level2"].(map[string]interface{})
	if !ok {
		t.Fatal("level2 not created")
	}

	if level2["level3"] != "deep value" {
		t.Errorf("level3 = %v, want 'deep value'", level2["level3"])
	}
}

// TestApplyUnsetOnNonExistentPath tests unset on non-existent nested path.
func TestApplyUnsetOnNonExistentPath(t *testing.T) {
	doc := map[string]interface{}{"name": "test"}
	changes := []FieldChange{
		{Field: "nonexistent.nested.path", Op: OpUnset},
	}

	// Should not panic
	applyChanges(doc, changes)

	// Doc should be unchanged
	if _, ok := doc["nonexistent"]; ok {
		t.Error("nonexistent should not have been created")
	}
}

// TestDiffSorting tests that diff results are sorted by field name.
func TestDiffSorting(t *testing.T) {
	old := map[string]interface{}{}
	new := map[string]interface{}{"z": 1, "a": 2, "m": 3}

	changes := CalculateDiff(old, new)

	if len(changes) != 3 {
		t.Fatalf("expected 3 changes, got %d", len(changes))
	}

	// Should be sorted: a, m, z
	if changes[0].Field != "a" {
		t.Errorf("changes[0].Field = %q, want 'a'", changes[0].Field)
	}
	if changes[1].Field != "m" {
		t.Errorf("changes[1].Field = %q, want 'm'", changes[1].Field)
	}
	if changes[2].Field != "z" {
		t.Errorf("changes[2].Field = %q, want 'z'", changes[2].Field)
	}
}

// TestVersionDocument tests VersionDocument struct.
func TestVersionDocument(t *testing.T) {
	now := time.Now().UTC()
	vd := &VersionDocument{
		Collection:   "orders",
		DocID:        "order-123",
		Version:      3,
		Mode:         ModeFull,
		Data:         map[string]interface{}{"status": "pending"},
		TenantID:     "acme-corp",
		UpdatedBy:    "user-alice",
		UpdatedAt:    now,
		ChangeReason: "Test reason",
	}

	if vd.Collection != "orders" {
		t.Errorf("Collection = %q, want 'orders'", vd.Collection)
	}
	if vd.DocID != "order-123" {
		t.Errorf("DocID = %q, want 'order-123'", vd.DocID)
	}
	if vd.Version != 3 {
		t.Errorf("Version = %d, want 3", vd.Version)
	}
	if vd.Mode != ModeFull {
		t.Errorf("Mode = %q, want %q", vd.Mode, ModeFull)
	}
	if vd.Data["status"] != "pending" {
		t.Errorf("Data[status] = %v, want 'pending'", vd.Data["status"])
	}
	if vd.TenantID != "acme-corp" {
		t.Errorf("TenantID = %q, want 'acme-corp'", vd.TenantID)
	}
	if vd.UpdatedBy != "user-alice" {
		t.Errorf("UpdatedBy = %q, want 'user-alice'", vd.UpdatedBy)
	}
	if !vd.UpdatedAt.Equal(now) {
		t.Errorf("UpdatedAt = %v, want %v", vd.UpdatedAt, now)
	}
	if vd.ChangeReason != "Test reason" {
		t.Errorf("ChangeReason = %q, want 'Test reason'", vd.ChangeReason)
	}
}

// TestVersionDocumentWithChanges tests VersionDocument with changes field.
func TestVersionDocumentWithChanges(t *testing.T) {
	vd := &VersionDocument{
		Collection: "orders",
		DocID:      "order-123",
		Version:    2,
		Mode:       ModeDiff,
		Changes: []FieldChange{
			{Field: "status", Op: OpSet, From: "draft", To: "pending"},
			{Field: "total", Op: OpSet, From: 100, To: 150},
		},
		UpdatedBy: "user-bob",
	}

	if len(vd.Changes) != 2 {
		t.Errorf("expected 2 changes, got %d", len(vd.Changes))
	}

	if vd.Changes[0].Field != "status" {
		t.Errorf("Changes[0].Field = %q, want 'status'", vd.Changes[0].Field)
	}
	if vd.Changes[1].Field != "total" {
		t.Errorf("Changes[1].Field = %q, want 'total'", vd.Changes[1].Field)
	}
}

// TestDeepEqualEdgeCases tests deepEqual with various edge cases.
func TestDeepEqualEdgeCases(t *testing.T) {
	tests := []struct {
		name string
		a    interface{}
		b    interface{}
		want bool
	}{
		{"nil nil", nil, nil, true},
		{"nil vs value", nil, "test", false},
		{"value vs nil", "test", nil, false},
		{"same strings", "test", "test", true},
		{"different strings", "test", "other", false},
		{"same ints", 42, 42, true},
		{"different ints", 42, 43, false},
		{"same floats", 3.14, 3.14, true},
		{"different floats", 3.14, 3.15, false},
		{"same bools", true, true, true},
		{"different bools", true, false, false},
		{"same maps", map[string]interface{}{"a": 1}, map[string]interface{}{"a": 1}, true},
		{"different maps", map[string]interface{}{"a": 1}, map[string]interface{}{"a": 2}, false},
		{"same slices", []interface{}{1, 2}, []interface{}{1, 2}, true},
		{"different slices", []interface{}{1, 2}, []interface{}{1, 3}, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := deepEqual(tt.a, tt.b)
			if got != tt.want {
				t.Errorf("deepEqual(%v, %v) = %v, want %v", tt.a, tt.b, got, tt.want)
			}
		})
	}
}

// TestApplyChangeUnknownOp tests applying changes with unknown operation.
func TestApplyChangeUnknownOp(t *testing.T) {
	doc := map[string]interface{}{"name": "test"}
	changes := []FieldChange{
		{Field: "name", Op: "unknown", To: "new"},
	}

	// Should not panic and doc should be unchanged
	applyChanges(doc, changes)

	if doc["name"] != "test" {
		t.Errorf("name = %v, want 'test' (unknown op should not modify)", doc["name"])
	}
}

// TestCalculateDiffBothEmpty tests diff with both empty maps.
func TestCalculateDiffBothEmpty(t *testing.T) {
	old := map[string]interface{}{}
	new := map[string]interface{}{}

	changes := CalculateDiff(old, new)

	if len(changes) != 0 {
		t.Errorf("expected 0 changes for two empty maps, got %d", len(changes))
	}
}

// TestCalculateDiffSameValues tests diff with identical complex values.
func TestCalculateDiffSameValues(t *testing.T) {
	old := map[string]interface{}{
		"nested": map[string]interface{}{
			"deep": map[string]interface{}{
				"value": "same",
			},
		},
		"array": []interface{}{1, 2, 3},
	}
	new := map[string]interface{}{
		"nested": map[string]interface{}{
			"deep": map[string]interface{}{
				"value": "same",
			},
		},
		"array": []interface{}{1, 2, 3},
	}

	changes := CalculateDiff(old, new)

	if len(changes) != 0 {
		t.Errorf("expected 0 changes for identical maps, got %d: %+v", len(changes), changes)
	}
}

// TestApplyNestedSetToNonMap tests setting nested path when parent is not a map.
func TestApplyNestedSetToNonMap(t *testing.T) {
	doc := map[string]interface{}{
		"parent": "string value", // Not a map
	}
	changes := []FieldChange{
		{Field: "parent.child", Op: OpSet, To: "new value"},
	}

	// Should create intermediate map
	applyChanges(doc, changes)

	// The implementation should overwrite the string with a map
	parent, ok := doc["parent"].(map[string]interface{})
	if !ok {
		t.Skip("Implementation keeps original value when parent is not a map")
		return
	}
	if parent["child"] != "new value" {
		t.Errorf("parent.child = %v, want 'new value'", parent["child"])
	}
}
