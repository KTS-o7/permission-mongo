//go:build integration

package store

import (
	"context"
	"os"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/bson"
)

// getTestMongoURI returns the MongoDB URI for testing.
// Defaults to localhost if MONGO_URI env var is not set.
func getTestMongoURI() string {
	if uri := os.Getenv("MONGO_URI"); uri != "" {
		return uri
	}
	return "mongodb://localhost:27017"
}

func getTestMongoStore(t *testing.T) *MongoStore {
	t.Helper()

	store := NewMongoStore(getTestMongoURI(), "permission_mongo_test")
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := store.Connect(ctx); err != nil {
		t.Skipf("MongoDB not available: %v", err)
	}

	return store
}

func cleanupCollection(t *testing.T, store *MongoStore, collection string) {
	t.Helper()
	ctx := context.Background()
	_, _ = store.DeleteMany(ctx, collection, bson.M{})
}

func TestIntegration_Connect(t *testing.T) {
	store := NewMongoStore(getTestMongoURI(), "permission_mongo_test")
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := store.Connect(ctx); err != nil {
		t.Skipf("MongoDB not available: %v", err)
	}
	defer store.Disconnect(ctx)

	if !store.IsConnected() {
		t.Error("store should be connected after Connect")
	}

	if err := store.Ping(ctx); err != nil {
		t.Errorf("Ping failed: %v", err)
	}
}

func TestIntegration_CRUD(t *testing.T) {
	store := getTestMongoStore(t)
	ctx := context.Background()
	defer store.Disconnect(ctx)

	collection := "test_crud"
	cleanupCollection(t, store, collection)
	defer cleanupCollection(t, store, collection)

	// Test Create
	doc := map[string]interface{}{
		"name":  "Test User",
		"email": "test@example.com",
		"age":   30,
	}

	id, err := store.Create(ctx, collection, doc)
	if err != nil {
		t.Fatalf("Create failed: %v", err)
	}
	if id == "" {
		t.Fatal("Create should return non-empty ID")
	}

	// Test Get
	result, err := store.Get(ctx, collection, id)
	if err != nil {
		t.Fatalf("Get failed: %v", err)
	}
	if result["name"] != "Test User" {
		t.Errorf("name = %v, want 'Test User'", result["name"])
	}
	if result["email"] != "test@example.com" {
		t.Errorf("email = %v, want 'test@example.com'", result["email"])
	}
	// Check timestamps were added
	if result["created_at"] == nil {
		t.Error("created_at should be set")
	}
	if result["updated_at"] == nil {
		t.Error("updated_at should be set")
	}

	// Test Update
	updateDoc := map[string]interface{}{
		"name": "Updated User",
		"age":  31,
	}
	if err := store.Update(ctx, collection, id, updateDoc); err != nil {
		t.Fatalf("Update failed: %v", err)
	}

	// Verify update
	result, err = store.Get(ctx, collection, id)
	if err != nil {
		t.Fatalf("Get after update failed: %v", err)
	}
	if result["name"] != "Updated User" {
		t.Errorf("name = %v, want 'Updated User'", result["name"])
	}
	if result["age"].(int32) != 31 {
		t.Errorf("age = %v, want 31", result["age"])
	}
	// Email should still be there
	if result["email"] != "test@example.com" {
		t.Errorf("email = %v, want 'test@example.com'", result["email"])
	}

	// Test Delete
	if err := store.Delete(ctx, collection, id); err != nil {
		t.Fatalf("Delete failed: %v", err)
	}

	// Verify delete
	_, err = store.Get(ctx, collection, id)
	if err != ErrNotFound {
		t.Errorf("Get after delete: got %v, want ErrNotFound", err)
	}
}

func TestIntegration_BatchOperations(t *testing.T) {
	store := getTestMongoStore(t)
	ctx := context.Background()
	defer store.Disconnect(ctx)

	collection := "test_batch"
	cleanupCollection(t, store, collection)
	defer cleanupCollection(t, store, collection)

	// Test CreateMany
	docs := []map[string]interface{}{
		{"name": "User 1", "status": "active"},
		{"name": "User 2", "status": "active"},
		{"name": "User 3", "status": "inactive"},
	}

	ids, err := store.CreateMany(ctx, collection, docs)
	if err != nil {
		t.Fatalf("CreateMany failed: %v", err)
	}
	if len(ids) != 3 {
		t.Fatalf("CreateMany returned %d IDs, want 3", len(ids))
	}

	// Test UpdateMany
	count, err := store.UpdateMany(ctx, collection, bson.M{"status": "active"}, bson.M{"$set": bson.M{"status": "updated"}})
	if err != nil {
		t.Fatalf("UpdateMany failed: %v", err)
	}
	if count != 2 {
		t.Errorf("UpdateMany modified %d docs, want 2", count)
	}

	// Test DeleteMany
	count, err = store.DeleteMany(ctx, collection, bson.M{"status": "inactive"})
	if err != nil {
		t.Fatalf("DeleteMany failed: %v", err)
	}
	if count != 1 {
		t.Errorf("DeleteMany deleted %d docs, want 1", count)
	}

	// Verify remaining docs
	remaining, err := store.Count(ctx, collection, bson.M{})
	if err != nil {
		t.Fatalf("Count failed: %v", err)
	}
	if remaining != 2 {
		t.Errorf("remaining docs = %d, want 2", remaining)
	}
}

func TestIntegration_QueryOperations(t *testing.T) {
	store := getTestMongoStore(t)
	ctx := context.Background()
	defer store.Disconnect(ctx)

	collection := "test_query"
	cleanupCollection(t, store, collection)
	defer cleanupCollection(t, store, collection)

	// Create test data
	docs := []map[string]interface{}{
		{"name": "Alice", "age": 25, "dept": "Engineering"},
		{"name": "Bob", "age": 30, "dept": "Engineering"},
		{"name": "Charlie", "age": 35, "dept": "Sales"},
		{"name": "Diana", "age": 28, "dept": "Engineering"},
		{"name": "Eve", "age": 32, "dept": "Sales"},
	}

	_, err := store.CreateMany(ctx, collection, docs)
	if err != nil {
		t.Fatalf("CreateMany failed: %v", err)
	}

	// Test Find with filter
	results, err := store.Find(ctx, collection, bson.M{"dept": "Engineering"}, nil)
	if err != nil {
		t.Fatalf("Find failed: %v", err)
	}
	if len(results) != 3 {
		t.Errorf("Find returned %d docs, want 3", len(results))
	}

	// Test Find with options
	results, err = store.Find(ctx, collection, bson.M{}, &FindOptions{
		Limit: 2,
		Skip:  1,
		Sort:  bson.D{{Key: "age", Value: 1}},
	})
	if err != nil {
		t.Fatalf("Find with options failed: %v", err)
	}
	if len(results) != 2 {
		t.Errorf("Find with limit returned %d docs, want 2", len(results))
	}
	// Should skip Alice (25) and return Diana (28) and Bob (30)
	if results[0]["name"] != "Diana" {
		t.Errorf("first result name = %v, want 'Diana'", results[0]["name"])
	}

	// Test Find with projection
	results, err = store.Find(ctx, collection, bson.M{"name": "Alice"}, &FindOptions{
		Projection: bson.M{"name": 1, "age": 1},
	})
	if err != nil {
		t.Fatalf("Find with projection failed: %v", err)
	}
	if len(results) != 1 {
		t.Fatalf("Find returned %d docs, want 1", len(results))
	}
	if results[0]["dept"] != nil {
		t.Errorf("dept should be excluded by projection, got %v", results[0]["dept"])
	}

	// Test FindOne
	result, err := store.FindOne(ctx, collection, bson.M{"name": "Bob"})
	if err != nil {
		t.Fatalf("FindOne failed: %v", err)
	}
	if result["name"] != "Bob" {
		t.Errorf("name = %v, want 'Bob'", result["name"])
	}

	// Test FindOne not found
	_, err = store.FindOne(ctx, collection, bson.M{"name": "NonExistent"})
	if err != ErrNotFound {
		t.Errorf("FindOne not found: got %v, want ErrNotFound", err)
	}

	// Test Count
	count, err := store.Count(ctx, collection, bson.M{"dept": "Sales"})
	if err != nil {
		t.Fatalf("Count failed: %v", err)
	}
	if count != 2 {
		t.Errorf("Count = %d, want 2", count)
	}

	// Test Exists
	exists, err := store.Exists(ctx, collection, bson.M{"name": "Alice"})
	if err != nil {
		t.Fatalf("Exists failed: %v", err)
	}
	if !exists {
		t.Error("Exists should return true for Alice")
	}

	exists, err = store.Exists(ctx, collection, bson.M{"name": "NonExistent"})
	if err != nil {
		t.Fatalf("Exists failed: %v", err)
	}
	if exists {
		t.Error("Exists should return false for NonExistent")
	}
}

func TestIntegration_Aggregate(t *testing.T) {
	store := getTestMongoStore(t)
	ctx := context.Background()
	defer store.Disconnect(ctx)

	collection := "test_aggregate"
	cleanupCollection(t, store, collection)
	defer cleanupCollection(t, store, collection)

	// Create test data
	docs := []map[string]interface{}{
		{"dept": "Engineering", "salary": 100000},
		{"dept": "Engineering", "salary": 120000},
		{"dept": "Engineering", "salary": 110000},
		{"dept": "Sales", "salary": 80000},
		{"dept": "Sales", "salary": 90000},
	}

	_, err := store.CreateMany(ctx, collection, docs)
	if err != nil {
		t.Fatalf("CreateMany failed: %v", err)
	}

	// Test aggregation pipeline
	pipeline := []bson.M{
		{"$group": bson.M{
			"_id":        "$dept",
			"avgSalary":  bson.M{"$avg": "$salary"},
			"totalCount": bson.M{"$sum": 1},
		}},
		{"$sort": bson.M{"_id": 1}},
	}

	results, err := store.Aggregate(ctx, collection, pipeline)
	if err != nil {
		t.Fatalf("Aggregate failed: %v", err)
	}
	if len(results) != 2 {
		t.Fatalf("Aggregate returned %d results, want 2", len(results))
	}

	// Check Engineering stats
	eng := results[0]
	if eng["_id"] != "Engineering" {
		t.Errorf("first group _id = %v, want 'Engineering'", eng["_id"])
	}
	if eng["totalCount"].(int32) != 3 {
		t.Errorf("Engineering totalCount = %v, want 3", eng["totalCount"])
	}

	// Check Sales stats
	sales := results[1]
	if sales["_id"] != "Sales" {
		t.Errorf("second group _id = %v, want 'Sales'", sales["_id"])
	}
	if sales["totalCount"].(int32) != 2 {
		t.Errorf("Sales totalCount = %v, want 2", sales["totalCount"])
	}
}

func TestIntegration_EnsureIndexes(t *testing.T) {
	store := getTestMongoStore(t)
	ctx := context.Background()
	defer store.Disconnect(ctx)

	collection := "test_indexes"
	cleanupCollection(t, store, collection)

	// Drop existing indexes first
	coll := store.Collection(collection)
	if coll != nil {
		_, _ = coll.Indexes().DropAll(ctx)
	}

	// Test creating indexes
	indexes := []IndexConfig{
		{
			Fields: []string{"email"},
			Order:  []int{1},
			Unique: true,
			Name:   "email_unique_idx",
		},
		{
			Fields: []string{"dept", "name"},
			Order:  []int{1, 1},
			Name:   "dept_name_idx",
		},
		{
			Fields: []string{"status"},
			Order:  []int{1},
			Sparse: true,
			Name:   "status_sparse_idx",
		},
	}

	if err := store.EnsureIndexes(ctx, collection, indexes); err != nil {
		t.Fatalf("EnsureIndexes failed: %v", err)
	}

	// Verify indexes were created by listing them
	cursor, err := coll.Indexes().List(ctx)
	if err != nil {
		t.Fatalf("Indexes().List failed: %v", err)
	}
	defer cursor.Close(ctx)

	var indexList []bson.M
	if err := cursor.All(ctx, &indexList); err != nil {
		t.Fatalf("cursor.All failed: %v", err)
	}

	// Should have 4 indexes: _id + 3 we created
	if len(indexList) != 4 {
		t.Errorf("expected 4 indexes, got %d", len(indexList))
	}

	// Find our unique index
	foundUnique := false
	for _, idx := range indexList {
		if idx["name"] == "email_unique_idx" {
			foundUnique = true
			if idx["unique"] != true {
				t.Error("email_unique_idx should have unique=true")
			}
		}
	}
	if !foundUnique {
		t.Error("email_unique_idx not found")
	}

	// Clean up
	cleanupCollection(t, store, collection)
}

func TestIntegration_UpdateNotFound(t *testing.T) {
	store := getTestMongoStore(t)
	ctx := context.Background()
	defer store.Disconnect(ctx)

	collection := "test_update_notfound"
	cleanupCollection(t, store, collection)
	defer cleanupCollection(t, store, collection)

	// Try to update non-existent document
	err := store.Update(ctx, collection, "000000000000000000000000", map[string]interface{}{"name": "test"})
	if err != ErrNotFound {
		t.Errorf("Update non-existent: got %v, want ErrNotFound", err)
	}
}

func TestIntegration_DeleteNotFound(t *testing.T) {
	store := getTestMongoStore(t)
	ctx := context.Background()
	defer store.Disconnect(ctx)

	collection := "test_delete_notfound"
	cleanupCollection(t, store, collection)
	defer cleanupCollection(t, store, collection)

	// Try to delete non-existent document
	err := store.Delete(ctx, collection, "000000000000000000000000")
	if err != ErrNotFound {
		t.Errorf("Delete non-existent: got %v, want ErrNotFound", err)
	}
}

func TestIntegration_RawAccess(t *testing.T) {
	store := getTestMongoStore(t)
	ctx := context.Background()
	defer store.Disconnect(ctx)

	// Test Collection() returns valid collection
	coll := store.Collection("test")
	if coll == nil {
		t.Fatal("Collection should not be nil when connected")
	}

	// Test Database() returns valid database
	db := store.Database()
	if db == nil {
		t.Fatal("Database should not be nil when connected")
	}
	if db.Name() != "permission_mongo_test" {
		t.Errorf("Database name = %v, want 'permission_mongo_test'", db.Name())
	}
}

func TestIntegration_FindEmptyResult(t *testing.T) {
	store := getTestMongoStore(t)
	ctx := context.Background()
	defer store.Disconnect(ctx)

	collection := "test_empty"
	cleanupCollection(t, store, collection)
	defer cleanupCollection(t, store, collection)

	// Find on empty collection should return empty slice, not nil
	results, err := store.Find(ctx, collection, bson.M{}, nil)
	if err != nil {
		t.Fatalf("Find failed: %v", err)
	}
	if results == nil {
		t.Error("Find should return empty slice, not nil")
	}
	if len(results) != 0 {
		t.Errorf("Find returned %d results, want 0", len(results))
	}
}

func TestIntegration_AggregateEmptyResult(t *testing.T) {
	store := getTestMongoStore(t)
	ctx := context.Background()
	defer store.Disconnect(ctx)

	collection := "test_aggregate_empty"
	cleanupCollection(t, store, collection)
	defer cleanupCollection(t, store, collection)

	// Aggregate on empty collection should return empty slice, not nil
	pipeline := []bson.M{
		{"$match": bson.M{"nonexistent": "value"}},
	}

	results, err := store.Aggregate(ctx, collection, pipeline)
	if err != nil {
		t.Fatalf("Aggregate failed: %v", err)
	}
	if results == nil {
		t.Error("Aggregate should return empty slice, not nil")
	}
	if len(results) != 0 {
		t.Errorf("Aggregate returned %d results, want 0", len(results))
	}
}
