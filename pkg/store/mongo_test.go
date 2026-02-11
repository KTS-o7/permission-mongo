package store

import (
	"context"
	"errors"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

// TestNewMongoStore tests the MongoStore constructor.
func TestNewMongoStore(t *testing.T) {
	uri := "mongodb://localhost:27017"
	database := "testdb"

	store := NewMongoStore(uri, database)

	if store == nil {
		t.Fatal("NewMongoStore returned nil")
	}
	if store.uri != uri {
		t.Errorf("uri = %q, want %q", store.uri, uri)
	}
	if store.dbName != database {
		t.Errorf("dbName = %q, want %q", store.dbName, database)
	}
	if store.connected {
		t.Error("store should not be connected initially")
	}
	if store.opts == nil {
		t.Error("opts should not be nil")
	}
}

// TestNewMongoStoreWithOptions tests the MongoStore constructor with custom options.
func TestNewMongoStoreWithOptions(t *testing.T) {
	uri := "mongodb://localhost:27017"
	database := "testdb"

	store := NewMongoStoreWithOptions(uri, database, nil)

	if store == nil {
		t.Fatal("NewMongoStoreWithOptions returned nil")
	}
	if store.uri != uri {
		t.Errorf("uri = %q, want %q", store.uri, uri)
	}
	if store.dbName != database {
		t.Errorf("dbName = %q, want %q", store.dbName, database)
	}
}

// TestNotConnectedErrors tests that operations fail when not connected.
func TestNotConnectedErrors(t *testing.T) {
	store := NewMongoStore("mongodb://localhost:27017", "testdb")
	ctx := context.Background()

	// Test all operations return ErrNotConnected
	tests := []struct {
		name string
		fn   func() error
	}{
		{"Ping", func() error { return store.Ping(ctx) }},
		{"Create", func() error {
			_, err := store.Create(ctx, "test", map[string]interface{}{"name": "test"})
			return err
		}},
		{"Get", func() error {
			_, err := store.Get(ctx, "test", "000000000000000000000000")
			return err
		}},
		{"Update", func() error {
			return store.Update(ctx, "test", "000000000000000000000000", map[string]interface{}{"name": "updated"})
		}},
		{"Delete", func() error {
			return store.Delete(ctx, "test", "000000000000000000000000")
		}},
		{"CreateMany", func() error {
			_, err := store.CreateMany(ctx, "test", []map[string]interface{}{{"name": "test"}})
			return err
		}},
		{"UpdateMany", func() error {
			_, err := store.UpdateMany(ctx, "test", bson.M{}, bson.M{"$set": bson.M{"name": "updated"}})
			return err
		}},
		{"DeleteMany", func() error {
			_, err := store.DeleteMany(ctx, "test", bson.M{})
			return err
		}},
		{"Find", func() error {
			_, err := store.Find(ctx, "test", bson.M{}, nil)
			return err
		}},
		{"FindOne", func() error {
			_, err := store.FindOne(ctx, "test", bson.M{})
			return err
		}},
		{"Count", func() error {
			_, err := store.Count(ctx, "test", bson.M{})
			return err
		}},
		{"Aggregate", func() error {
			_, err := store.Aggregate(ctx, "test", []bson.M{})
			return err
		}},
		{"Exists", func() error {
			_, err := store.Exists(ctx, "test", bson.M{})
			return err
		}},
		{"EnsureIndexes", func() error {
			return store.EnsureIndexes(ctx, "test", []IndexConfig{})
		}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.fn()
			if !errors.Is(err, ErrNotConnected) {
				t.Errorf("%s: got error %v, want ErrNotConnected", tt.name, err)
			}
		})
	}
}

// TestInvalidIDErrors tests that operations fail with invalid ObjectIds.
func TestInvalidIDErrors(t *testing.T) {
	// Create a mock store that appears connected
	store := &MongoStore{
		connected: true,
		// Note: database is nil, but we test ID validation which happens first
	}
	ctx := context.Background()

	tests := []struct {
		name string
		fn   func() error
	}{
		{"Get", func() error {
			_, err := store.Get(ctx, "test", "invalid-id")
			return err
		}},
		{"Update", func() error {
			return store.Update(ctx, "test", "invalid-id", map[string]interface{}{"name": "updated"})
		}},
		{"Delete", func() error {
			return store.Delete(ctx, "test", "invalid-id")
		}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.fn()
			if !errors.Is(err, ErrInvalidID) {
				t.Errorf("%s: got error %v, want ErrInvalidID", tt.name, err)
			}
		})
	}
}

// TestObjectIDToString tests ObjectId to string conversion.
func TestObjectIDToString(t *testing.T) {
	tests := []struct {
		name    string
		input   interface{}
		want    string
		wantErr bool
	}{
		{
			name:    "ObjectID",
			input:   primitive.NewObjectID(),
			wantErr: false,
		},
		{
			name:    "string",
			input:   "507f1f77bcf86cd799439011",
			want:    "507f1f77bcf86cd799439011",
			wantErr: false,
		},
		{
			name:    "invalid type",
			input:   123,
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := objectIDToString(tt.input)
			if tt.wantErr {
				if err == nil {
					t.Error("expected error, got nil")
				}
				return
			}
			if err != nil {
				t.Errorf("unexpected error: %v", err)
				return
			}
			if tt.want != "" && got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
			// For ObjectID, just verify it's a valid hex string
			if _, ok := tt.input.(primitive.ObjectID); ok {
				if len(got) != 24 {
					t.Errorf("ObjectID hex should be 24 chars, got %d", len(got))
				}
			}
		})
	}
}

// TestNormalizeDocument tests document normalization.
func TestNormalizeDocument(t *testing.T) {
	oid := primitive.NewObjectID()

	tests := []struct {
		name  string
		input map[string]interface{}
		check func(t *testing.T, doc map[string]interface{})
	}{
		{
			name: "simple ObjectID",
			input: map[string]interface{}{
				"_id":  oid,
				"name": "test",
			},
			check: func(t *testing.T, doc map[string]interface{}) {
				if _, ok := doc["_id"].(string); !ok {
					t.Errorf("_id should be string, got %T", doc["_id"])
				}
				if doc["_id"] != oid.Hex() {
					t.Errorf("_id = %v, want %v", doc["_id"], oid.Hex())
				}
			},
		},
		{
			name: "nested document",
			input: map[string]interface{}{
				"_id": oid,
				"nested": map[string]interface{}{
					"ref_id": oid,
				},
			},
			check: func(t *testing.T, doc map[string]interface{}) {
				nested := doc["nested"].(map[string]interface{})
				if _, ok := nested["ref_id"].(string); !ok {
					t.Errorf("nested.ref_id should be string, got %T", nested["ref_id"])
				}
			},
		},
		{
			name: "array of ObjectIDs",
			input: map[string]interface{}{
				"_id":  oid,
				"refs": []interface{}{oid, oid},
			},
			check: func(t *testing.T, doc map[string]interface{}) {
				refs := doc["refs"].([]interface{})
				for i, ref := range refs {
					if _, ok := ref.(string); !ok {
						t.Errorf("refs[%d] should be string, got %T", i, ref)
					}
				}
			},
		},
		{
			name: "primitive.A array",
			input: map[string]interface{}{
				"_id":  oid,
				"tags": primitive.A{"tag1", "tag2"},
			},
			check: func(t *testing.T, doc map[string]interface{}) {
				tags := doc["tags"].([]interface{})
				if len(tags) != 2 {
					t.Errorf("tags should have 2 elements, got %d", len(tags))
				}
			},
		},
		{
			name: "preserves non-ObjectID values",
			input: map[string]interface{}{
				"string":  "hello",
				"number":  42,
				"float":   3.14,
				"boolean": true,
				"null":    nil,
			},
			check: func(t *testing.T, doc map[string]interface{}) {
				if doc["string"] != "hello" {
					t.Errorf("string = %v, want hello", doc["string"])
				}
				if doc["number"] != 42 {
					t.Errorf("number = %v, want 42", doc["number"])
				}
				if doc["float"] != 3.14 {
					t.Errorf("float = %v, want 3.14", doc["float"])
				}
				if doc["boolean"] != true {
					t.Errorf("boolean = %v, want true", doc["boolean"])
				}
				if doc["null"] != nil {
					t.Errorf("null = %v, want nil", doc["null"])
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			normalizeDocument(tt.input)
			tt.check(t, tt.input)
		})
	}
}

// TestFindOptions tests FindOptions structure.
func TestFindOptions(t *testing.T) {
	opts := &FindOptions{
		Limit:      10,
		Skip:       5,
		Sort:       bson.D{{Key: "name", Value: 1}},
		Projection: bson.M{"name": 1, "email": 1},
	}

	if opts.Limit != 10 {
		t.Errorf("Limit = %d, want 10", opts.Limit)
	}
	if opts.Skip != 5 {
		t.Errorf("Skip = %d, want 5", opts.Skip)
	}
	if len(opts.Sort) != 1 {
		t.Errorf("Sort should have 1 element, got %d", len(opts.Sort))
	}
	if opts.Sort[0].Key != "name" {
		t.Errorf("Sort[0].Key = %v, want 'name'", opts.Sort[0].Key)
	}
	if len(opts.Projection) != 2 {
		t.Errorf("Projection should have 2 elements, got %d", len(opts.Projection))
	}
}

// TestIndexConfig tests IndexConfig structure.
func TestIndexConfig(t *testing.T) {
	ttl := 24 * time.Hour
	cfg := IndexConfig{
		Fields: []string{"email", "created_at"},
		Order:  []int{1, -1},
		Unique: true,
		Sparse: true,
		TTL:    &ttl,
		Name:   "email_created_at_idx",
	}

	if len(cfg.Fields) != 2 {
		t.Errorf("Fields should have 2 elements, got %d", len(cfg.Fields))
	}
	if cfg.Fields[0] != "email" {
		t.Errorf("Fields[0] = %v, want 'email'", cfg.Fields[0])
	}
	if len(cfg.Order) != 2 {
		t.Errorf("Order should have 2 elements, got %d", len(cfg.Order))
	}
	if cfg.Order[0] != 1 {
		t.Errorf("Order[0] = %v, want 1", cfg.Order[0])
	}
	if cfg.Order[1] != -1 {
		t.Errorf("Order[1] = %v, want -1", cfg.Order[1])
	}
	if !cfg.Unique {
		t.Error("Unique should be true")
	}
	if !cfg.Sparse {
		t.Error("Sparse should be true")
	}
	if cfg.TTL == nil || *cfg.TTL != ttl {
		t.Errorf("TTL = %v, want %v", cfg.TTL, ttl)
	}
	if cfg.Name != "email_created_at_idx" {
		t.Errorf("Name = %v, want 'email_created_at_idx'", cfg.Name)
	}
}

// TestCreateManyEmpty tests CreateMany with empty slice.
func TestCreateManyEmpty(t *testing.T) {
	// Create a mock store that appears connected
	store := &MongoStore{
		connected: true,
	}
	ctx := context.Background()

	// CreateMany with empty slice should return empty slice without error
	ids, err := store.CreateMany(ctx, "test", []map[string]interface{}{})
	if err != nil {
		t.Errorf("CreateMany with empty slice should not error: %v", err)
	}
	if len(ids) != 0 {
		t.Errorf("expected empty slice, got %v", ids)
	}
}

// TestIsConnected tests the IsConnected method.
func TestIsConnected(t *testing.T) {
	store := NewMongoStore("mongodb://localhost:27017", "testdb")

	if store.IsConnected() {
		t.Error("new store should not be connected")
	}

	// Manually set connected for testing
	store.connected = true
	if !store.IsConnected() {
		t.Error("store should report connected after setting flag")
	}
}

// TestCollectionAndDatabase tests the raw access methods.
func TestCollectionAndDatabase(t *testing.T) {
	store := NewMongoStore("mongodb://localhost:27017", "testdb")

	// When not connected, Collection should return nil
	if store.Collection("test") != nil {
		t.Error("Collection should return nil when database is nil")
	}

	// Database should also be nil when not connected
	if store.Database() != nil {
		t.Error("Database should return nil when not connected")
	}
}

// TestDisconnectNotConnected tests Disconnect when not connected.
func TestDisconnectNotConnected(t *testing.T) {
	store := NewMongoStore("mongodb://localhost:27017", "testdb")
	ctx := context.Background()

	// Disconnect should not error when not connected
	if err := store.Disconnect(ctx); err != nil {
		t.Errorf("Disconnect should not error when not connected: %v", err)
	}
}

// TestAlreadyConnectedError tests Connect when already connected.
func TestAlreadyConnectedError(t *testing.T) {
	store := &MongoStore{
		connected: true,
	}
	ctx := context.Background()

	err := store.Connect(ctx)
	if !errors.Is(err, ErrAlreadyConnected) {
		t.Errorf("Connect when already connected: got %v, want ErrAlreadyConnected", err)
	}
}

// TestErrorVariables tests that error variables are properly defined.
func TestErrorVariables(t *testing.T) {
	tests := []struct {
		name string
		err  error
		msg  string
	}{
		{"ErrNotFound", ErrNotFound, "document not found"},
		{"ErrInvalidID", ErrInvalidID, "invalid document ID"},
		{"ErrNotConnected", ErrNotConnected, "store not connected"},
		{"ErrAlreadyConnected", ErrAlreadyConnected, "store already connected"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.err == nil {
				t.Errorf("%s should not be nil", tt.name)
			}
			if tt.err.Error() != tt.msg {
				t.Errorf("%s.Error() = %q, want %q", tt.name, tt.err.Error(), tt.msg)
			}
		})
	}
}

// TestNormalizeArray tests array normalization.
func TestNormalizeArray(t *testing.T) {
	oid := primitive.NewObjectID()

	arr := []interface{}{
		oid,
		"string",
		42,
		map[string]interface{}{
			"nested_id": oid,
		},
		[]interface{}{oid},
	}

	normalizeArray(arr)

	// Check ObjectID was converted
	if _, ok := arr[0].(string); !ok {
		t.Errorf("arr[0] should be string, got %T", arr[0])
	}

	// Check string preserved
	if arr[1] != "string" {
		t.Errorf("arr[1] = %v, want 'string'", arr[1])
	}

	// Check number preserved
	if arr[2] != 42 {
		t.Errorf("arr[2] = %v, want 42", arr[2])
	}

	// Check nested map's ObjectID was converted
	nested := arr[3].(map[string]interface{})
	if _, ok := nested["nested_id"].(string); !ok {
		t.Errorf("nested.nested_id should be string, got %T", nested["nested_id"])
	}

	// Check nested array's ObjectID was converted
	nestedArr := arr[4].([]interface{})
	if _, ok := nestedArr[0].(string); !ok {
		t.Errorf("nestedArr[0] should be string, got %T", nestedArr[0])
	}
}

// TestQueryOptions tests the QueryOptions structure for the Store wrapper.
func TestQueryOptions(t *testing.T) {
	opts := QueryOptions{
		Filter:     map[string]interface{}{"status": "active"},
		Sort:       map[string]int{"name": 1, "created_at": -1},
		Skip:       10,
		Limit:      25,
		Projection: map[string]interface{}{"name": 1, "email": 1},
	}

	if opts.Filter["status"] != "active" {
		t.Errorf("Filter[status] = %v, want 'active'", opts.Filter["status"])
	}
	if opts.Sort["name"] != 1 {
		t.Errorf("Sort[name] = %v, want 1", opts.Sort["name"])
	}
	if opts.Sort["created_at"] != -1 {
		t.Errorf("Sort[created_at] = %v, want -1", opts.Sort["created_at"])
	}
	if opts.Skip != 10 {
		t.Errorf("Skip = %d, want 10", opts.Skip)
	}
	if opts.Limit != 25 {
		t.Errorf("Limit = %d, want 25", opts.Limit)
	}
	if len(opts.Projection) != 2 {
		t.Errorf("Projection should have 2 elements, got %d", len(opts.Projection))
	}
}

// TestInsertManyEmpty tests InsertMany with empty slice.
func TestInsertManyEmpty(t *testing.T) {
	// Create a mock store that appears connected
	store := &MongoStore{
		connected: true,
	}
	ctx := context.Background()

	// InsertMany with empty slice should return without error
	err := store.InsertMany(ctx, "test", []interface{}{})
	if err != nil {
		t.Errorf("InsertMany with empty slice should not error: %v", err)
	}
}

// TestInsertManyNotConnected tests InsertMany when not connected.
func TestInsertManyNotConnected(t *testing.T) {
	store := NewMongoStore("mongodb://localhost:27017", "testdb")
	ctx := context.Background()

	err := store.InsertMany(ctx, "test", []interface{}{map[string]interface{}{"name": "test"}})
	if !errors.Is(err, ErrNotConnected) {
		t.Errorf("InsertMany: got error %v, want ErrNotConnected", err)
	}
}
