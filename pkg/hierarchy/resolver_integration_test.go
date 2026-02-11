//go:build integration

package hierarchy

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/permission-mongo/permission-mongo/pkg/auth"
	"github.com/permission-mongo/permission-mongo/pkg/cache"
	"github.com/permission-mongo/permission-mongo/pkg/config"
	"github.com/permission-mongo/permission-mongo/pkg/store"
	"github.com/redis/go-redis/v9"
	"go.mongodb.org/mongo-driver/bson"
)

// getTestMongoURI returns the MongoDB URI for testing.
// Uses MONGO_URI env var or defaults to localhost.
func getTestMongoURI() string {
	uri := os.Getenv("MONGO_URI")
	if uri == "" {
		uri = "mongodb://localhost:27017"
	}
	return uri
}

// setupIntegrationTest creates a connected store and cache for testing.
func setupIntegrationTest(t *testing.T) (*store.MongoStore, *cache.RedisCache, *miniredis.Miniredis, func()) {
	t.Helper()

	ctx := context.Background()

	// Setup MongoDB
	mongoURI := getTestMongoURI()
	dbName := "test_hierarchy_" + time.Now().Format("20060102150405")
	mongoStore := store.NewMongoStore(mongoURI, dbName)

	if err := mongoStore.Connect(ctx); err != nil {
		t.Skipf("Skipping integration test: MongoDB not available: %v", err)
	}

	// Setup miniredis
	mr, err := miniredis.Run()
	if err != nil {
		mongoStore.Disconnect(ctx)
		t.Fatalf("failed to create miniredis: %v", err)
	}

	client := redis.NewClient(&redis.Options{
		Addr: mr.Addr(),
	})
	redisCache := cache.NewRedisCacheWithClient(client)

	// Cleanup function
	cleanup := func() {
		// Drop the test database
		if mongoStore.Database() != nil {
			mongoStore.Database().Drop(ctx)
		}
		mongoStore.Disconnect(ctx)
		mr.Close()
	}

	return mongoStore, redisCache, mr, cleanup
}

func TestIntegration_SyncAndQuery(t *testing.T) {
	mongoStore, redisCache, _, cleanup := setupIntegrationTest(t)
	defer cleanup()

	ctx := context.Background()
	tenantID := "acme"

	r := NewResolver(mongoStore, redisCache, time.Minute)

	// Ensure indexes
	if err := r.EnsureIndexes(ctx); err != nil {
		t.Fatalf("EnsureIndexes() error = %v", err)
	}

	// Build a simple hierarchy:
	// CEO
	// ├── VP1
	// │   ├── Manager1
	// │   │   ├── Employee1
	// │   │   └── Employee2
	// │   └── Manager2
	// │       └── Employee3
	// └── VP2
	//     └── Manager3
	//         └── Employee4

	// Sync users from bottom up (so manager chains exist)
	if err := r.SyncUser(ctx, tenantID, "ceo", ""); err != nil {
		t.Fatalf("SyncUser(ceo) error = %v", err)
	}
	if err := r.SyncUser(ctx, tenantID, "vp1", "ceo"); err != nil {
		t.Fatalf("SyncUser(vp1) error = %v", err)
	}
	if err := r.SyncUser(ctx, tenantID, "vp2", "ceo"); err != nil {
		t.Fatalf("SyncUser(vp2) error = %v", err)
	}
	if err := r.SyncUser(ctx, tenantID, "manager1", "vp1"); err != nil {
		t.Fatalf("SyncUser(manager1) error = %v", err)
	}
	if err := r.SyncUser(ctx, tenantID, "manager2", "vp1"); err != nil {
		t.Fatalf("SyncUser(manager2) error = %v", err)
	}
	if err := r.SyncUser(ctx, tenantID, "manager3", "vp2"); err != nil {
		t.Fatalf("SyncUser(manager3) error = %v", err)
	}
	if err := r.SyncUser(ctx, tenantID, "employee1", "manager1"); err != nil {
		t.Fatalf("SyncUser(employee1) error = %v", err)
	}
	if err := r.SyncUser(ctx, tenantID, "employee2", "manager1"); err != nil {
		t.Fatalf("SyncUser(employee2) error = %v", err)
	}
	if err := r.SyncUser(ctx, tenantID, "employee3", "manager2"); err != nil {
		t.Fatalf("SyncUser(employee3) error = %v", err)
	}
	if err := r.SyncUser(ctx, tenantID, "employee4", "manager3"); err != nil {
		t.Fatalf("SyncUser(employee4) error = %v", err)
	}

	// Test GetSubordinates for CEO
	subs, err := r.GetSubordinates(ctx, tenantID, "ceo")
	if err != nil {
		t.Fatalf("GetSubordinates(ceo) error = %v", err)
	}
	// CEO should have: vp1, vp2, manager1, manager2, manager3, employee1-4 = 9
	if len(subs) != 9 {
		t.Errorf("CEO subordinates count = %d, want 9; got: %v", len(subs), subs)
	}

	// Test GetDirectReports for CEO
	reports, err := r.GetDirectReports(ctx, tenantID, "ceo")
	if err != nil {
		t.Fatalf("GetDirectReports(ceo) error = %v", err)
	}
	// CEO should have 2 direct reports: vp1, vp2
	if len(reports) != 2 {
		t.Errorf("CEO direct reports count = %d, want 2; got: %v", len(reports), reports)
	}

	// Test GetAncestors for employee1
	ancestors, err := r.GetAncestors(ctx, tenantID, "employee1")
	if err != nil {
		t.Fatalf("GetAncestors(employee1) error = %v", err)
	}
	// employee1 should have 3 ancestors: manager1 (depth 1), vp1 (depth 2), ceo (depth 3)
	if len(ancestors) != 3 {
		t.Errorf("employee1 ancestors count = %d, want 3; got: %v", len(ancestors), ancestors)
	}
	// First ancestor should be direct manager
	if len(ancestors) > 0 && ancestors[0] != "manager1" {
		t.Errorf("employee1 direct manager = %q, want %q", ancestors[0], "manager1")
	}

	// Test GetDirectManager
	manager, err := r.GetDirectManager(ctx, tenantID, "employee1")
	if err != nil {
		t.Fatalf("GetDirectManager(employee1) error = %v", err)
	}
	if manager != "manager1" {
		t.Errorf("employee1 direct manager = %q, want %q", manager, "manager1")
	}

	// Test IsSubordinate
	isSubordinate, err := r.IsSubordinate(ctx, tenantID, "vp1", "employee1")
	if err != nil {
		t.Fatalf("IsSubordinate() error = %v", err)
	}
	if !isSubordinate {
		t.Error("employee1 should be subordinate of vp1")
	}

	// Test IsDirectReport
	isDirectReport, err := r.IsDirectReport(ctx, tenantID, "manager1", "employee1")
	if err != nil {
		t.Fatalf("IsDirectReport() error = %v", err)
	}
	if !isDirectReport {
		t.Error("employee1 should be direct report of manager1")
	}

	// Test IsAncestor
	isAncestor, err := r.IsAncestor(ctx, tenantID, "employee1", "ceo")
	if err != nil {
		t.Fatalf("IsAncestor() error = %v", err)
	}
	if !isAncestor {
		t.Error("ceo should be ancestor of employee1")
	}

	// Test counts
	subCount, err := r.GetSubordinateCount(ctx, tenantID, "manager1")
	if err != nil {
		t.Fatalf("GetSubordinateCount() error = %v", err)
	}
	if subCount != 2 {
		t.Errorf("manager1 subordinate count = %d, want 2", subCount)
	}

	directCount, err := r.GetDirectReportCount(ctx, tenantID, "manager1")
	if err != nil {
		t.Fatalf("GetDirectReportCount() error = %v", err)
	}
	if directCount != 2 {
		t.Errorf("manager1 direct report count = %d, want 2", directCount)
	}
}

func TestIntegration_SyncAll(t *testing.T) {
	mongoStore, redisCache, _, cleanup := setupIntegrationTest(t)
	defer cleanup()

	ctx := context.Background()
	tenantID := "acme"
	userCollection := "users"

	r := NewResolver(mongoStore, redisCache, time.Minute)

	// Ensure indexes
	if err := r.EnsureIndexes(ctx); err != nil {
		t.Fatalf("EnsureIndexes() error = %v", err)
	}

	// Create user documents in the users collection
	users := []map[string]interface{}{
		{"tenant_id": tenantID, "user_id": "ceo", "manager_id": ""},
		{"tenant_id": tenantID, "user_id": "vp1", "manager_id": "ceo"},
		{"tenant_id": tenantID, "user_id": "vp2", "manager_id": "ceo"},
		{"tenant_id": tenantID, "user_id": "manager1", "manager_id": "vp1"},
		{"tenant_id": tenantID, "user_id": "employee1", "manager_id": "manager1"},
		{"tenant_id": tenantID, "user_id": "employee2", "manager_id": "manager1"},
	}

	for _, user := range users {
		if _, err := mongoStore.Create(ctx, userCollection, user); err != nil {
			t.Fatalf("failed to create user: %v", err)
		}
	}

	// Sync all from users collection
	hierarchyConfig := &config.HierarchyConfig{
		UserIDField:  "user_id",
		ManagerField: "manager_id",
	}

	if err := r.SyncAll(ctx, tenantID, userCollection, hierarchyConfig); err != nil {
		t.Fatalf("SyncAll() error = %v", err)
	}

	// Verify hierarchy was built correctly
	// CEO should have 5 subordinates
	subs, err := r.GetSubordinates(ctx, tenantID, "ceo")
	if err != nil {
		t.Fatalf("GetSubordinates(ceo) error = %v", err)
	}
	if len(subs) != 5 {
		t.Errorf("CEO subordinates count = %d, want 5; got: %v", len(subs), subs)
	}

	// employee1 should have 3 ancestors
	ancestors, err := r.GetAncestors(ctx, tenantID, "employee1")
	if err != nil {
		t.Fatalf("GetAncestors(employee1) error = %v", err)
	}
	if len(ancestors) != 3 {
		t.Errorf("employee1 ancestors count = %d, want 3; got: %v", len(ancestors), ancestors)
	}
}

func TestIntegration_DeleteUser(t *testing.T) {
	mongoStore, redisCache, _, cleanup := setupIntegrationTest(t)
	defer cleanup()

	ctx := context.Background()
	tenantID := "acme"

	r := NewResolver(mongoStore, redisCache, time.Minute)

	// Build hierarchy: ceo -> manager -> employee
	r.SyncUser(ctx, tenantID, "ceo", "")
	r.SyncUser(ctx, tenantID, "manager", "ceo")
	r.SyncUser(ctx, tenantID, "employee", "manager")

	// Verify hierarchy exists
	ancestors, _ := r.GetAncestors(ctx, tenantID, "employee")
	if len(ancestors) != 2 {
		t.Fatalf("employee should have 2 ancestors before delete, got %d", len(ancestors))
	}

	// Delete manager
	if err := r.DeleteUser(ctx, tenantID, "manager"); err != nil {
		t.Fatalf("DeleteUser() error = %v", err)
	}

	// manager should have no ancestors (deleted)
	managerAncestors, _ := r.GetAncestors(ctx, tenantID, "manager")
	if len(managerAncestors) != 0 {
		t.Errorf("deleted manager should have no ancestors, got %d", len(managerAncestors))
	}

	// CEO should no longer have manager as subordinate
	ceoSubs, _ := r.GetSubordinates(ctx, tenantID, "ceo")
	for _, sub := range ceoSubs {
		if sub == "manager" {
			t.Error("CEO should not have deleted manager as subordinate")
		}
	}
}

func TestIntegration_CircularReference(t *testing.T) {
	mongoStore, redisCache, _, cleanup := setupIntegrationTest(t)
	defer cleanup()

	ctx := context.Background()
	tenantID := "acme"

	r := NewResolver(mongoStore, redisCache, time.Minute)

	// Build hierarchy: a -> b -> c
	r.SyncUser(ctx, tenantID, "a", "")
	r.SyncUser(ctx, tenantID, "b", "a")
	r.SyncUser(ctx, tenantID, "c", "b")

	// Now try to make a report to c (creating cycle: c -> a -> b -> c)
	// This should detect the circular reference
	// First, manually create a bad record that would cause a cycle
	record := map[string]interface{}{
		"tenant_id":   tenantID,
		"user_id":     "a",
		"ancestor_id": "c",
		"depth":       1,
	}
	mongoStore.Create(ctx, HierarchyCollection, record)

	// Now try to sync a new user that would traverse this cycle
	err := r.SyncUser(ctx, tenantID, "d", "c")
	// This should either detect the cycle or hit the depth limit
	// The sync should complete but not infinite loop
	if err == ErrCircularReference {
		// Expected for proper cycle detection
		t.Log("Correctly detected circular reference")
	} else if err != nil {
		t.Logf("Sync returned error (acceptable): %v", err)
	} else {
		// Sync completed - verify it didn't create an infinite chain
		ancestors, _ := r.GetAncestors(ctx, tenantID, "d")
		if len(ancestors) > 100 {
			t.Error("depth limit should have prevented infinite chain")
		}
	}
}

func TestIntegration_PopulateAuthContext(t *testing.T) {
	mongoStore, redisCache, _, cleanup := setupIntegrationTest(t)
	defer cleanup()

	ctx := context.Background()
	tenantID := "acme"

	r := NewResolver(mongoStore, redisCache, time.Minute)

	// Build hierarchy
	r.SyncUser(ctx, tenantID, "ceo", "")
	r.SyncUser(ctx, tenantID, "manager", "ceo")
	r.SyncUser(ctx, tenantID, "employee1", "manager")
	r.SyncUser(ctx, tenantID, "employee2", "manager")

	// Create auth context for manager
	authCtx := &auth.AuthContext{
		TenantID: tenantID,
		UserID:   "manager",
	}

	// Populate hierarchy
	if err := r.PopulateAuthContext(ctx, authCtx); err != nil {
		t.Fatalf("PopulateAuthContext() error = %v", err)
	}

	// Verify subordinates (employee1, employee2)
	if len(authCtx.Subordinates) != 2 {
		t.Errorf("Subordinates count = %d, want 2", len(authCtx.Subordinates))
	}

	// Verify direct reports (employee1, employee2)
	if len(authCtx.DirectReports) != 2 {
		t.Errorf("DirectReports count = %d, want 2", len(authCtx.DirectReports))
	}

	// Verify ancestors (ceo)
	if len(authCtx.Ancestors) != 1 {
		t.Errorf("Ancestors count = %d, want 1", len(authCtx.Ancestors))
	}
	if len(authCtx.Ancestors) > 0 && authCtx.Ancestors[0] != "ceo" {
		t.Errorf("Ancestors[0] = %q, want %q", authCtx.Ancestors[0], "ceo")
	}

	// Test the AuthContext helper methods
	if !authCtx.IsSubordinate("employee1") {
		t.Error("employee1 should be subordinate")
	}
	if !authCtx.IsDirectReport("employee2") {
		t.Error("employee2 should be direct report")
	}
	if !authCtx.IsAncestor("ceo") {
		t.Error("ceo should be ancestor")
	}
}

func TestIntegration_CacheInvalidation(t *testing.T) {
	mongoStore, redisCache, mr, cleanup := setupIntegrationTest(t)
	defer cleanup()

	ctx := context.Background()
	tenantID := "acme"

	r := NewResolver(mongoStore, redisCache, time.Minute)

	// Build initial hierarchy
	r.SyncUser(ctx, tenantID, "manager", "")
	r.SyncUser(ctx, tenantID, "employee", "manager")

	// Query to populate cache
	subs1, _ := r.GetSubordinates(ctx, tenantID, "manager")
	if len(subs1) != 1 {
		t.Fatalf("initial subordinates = %d, want 1", len(subs1))
	}

	// Add new employee
	r.SyncUser(ctx, tenantID, "employee2", "manager")

	// Query again - should get fresh data due to cache invalidation
	subs2, _ := r.GetSubordinates(ctx, tenantID, "manager")
	if len(subs2) != 2 {
		t.Errorf("subordinates after adding employee2 = %d, want 2", len(subs2))
	}

	// Verify cache was invalidated by checking miniredis
	// (indirect verification through behavior)
	mr.FastForward(2 * time.Minute) // Expire any cached data

	// Query again to verify MongoDB is being hit
	subs3, _ := r.GetSubordinates(ctx, tenantID, "manager")
	if len(subs3) != 2 {
		t.Errorf("subordinates after cache expiry = %d, want 2", len(subs3))
	}
}

func TestIntegration_MultiTenant(t *testing.T) {
	mongoStore, redisCache, _, cleanup := setupIntegrationTest(t)
	defer cleanup()

	ctx := context.Background()

	r := NewResolver(mongoStore, redisCache, time.Minute)

	// Build hierarchy for tenant1
	r.SyncUser(ctx, "tenant1", "manager", "")
	r.SyncUser(ctx, "tenant1", "employee", "manager")

	// Build different hierarchy for tenant2
	r.SyncUser(ctx, "tenant2", "director", "")
	r.SyncUser(ctx, "tenant2", "manager", "director")
	r.SyncUser(ctx, "tenant2", "employee", "manager")

	// Query tenant1
	subs1, _ := r.GetSubordinates(ctx, "tenant1", "manager")
	if len(subs1) != 1 {
		t.Errorf("tenant1 manager subordinates = %d, want 1", len(subs1))
	}

	// Query tenant2
	subs2, _ := r.GetSubordinates(ctx, "tenant2", "manager")
	if len(subs2) != 1 {
		t.Errorf("tenant2 manager subordinates = %d, want 1", len(subs2))
	}

	// Verify tenant2 director has 2 subordinates (manager + employee)
	directorSubs, _ := r.GetSubordinates(ctx, "tenant2", "director")
	if len(directorSubs) != 2 {
		t.Errorf("tenant2 director subordinates = %d, want 2", len(directorSubs))
	}

	// Verify employee in tenant2 has 2 ancestors
	t2Ancestors, _ := r.GetAncestors(ctx, "tenant2", "employee")
	if len(t2Ancestors) != 2 {
		t.Errorf("tenant2 employee ancestors = %d, want 2", len(t2Ancestors))
	}
}

func TestIntegration_EmptyHierarchy(t *testing.T) {
	mongoStore, redisCache, _, cleanup := setupIntegrationTest(t)
	defer cleanup()

	ctx := context.Background()
	tenantID := "empty"

	r := NewResolver(mongoStore, redisCache, time.Minute)

	// Query non-existent user
	subs, err := r.GetSubordinates(ctx, tenantID, "nonexistent")
	if err != nil {
		t.Fatalf("GetSubordinates() error = %v", err)
	}
	if len(subs) != 0 {
		t.Errorf("non-existent user subordinates = %d, want 0", len(subs))
	}

	reports, err := r.GetDirectReports(ctx, tenantID, "nonexistent")
	if err != nil {
		t.Fatalf("GetDirectReports() error = %v", err)
	}
	if len(reports) != 0 {
		t.Errorf("non-existent user direct reports = %d, want 0", len(reports))
	}

	ancestors, err := r.GetAncestors(ctx, tenantID, "nonexistent")
	if err != nil {
		t.Fatalf("GetAncestors() error = %v", err)
	}
	if len(ancestors) != 0 {
		t.Errorf("non-existent user ancestors = %d, want 0", len(ancestors))
	}
}

func TestIntegration_SyncUserNoManager(t *testing.T) {
	mongoStore, redisCache, _, cleanup := setupIntegrationTest(t)
	defer cleanup()

	ctx := context.Background()
	tenantID := "acme"

	r := NewResolver(mongoStore, redisCache, time.Minute)

	// Sync user with no manager (top level)
	if err := r.SyncUser(ctx, tenantID, "ceo", ""); err != nil {
		t.Fatalf("SyncUser(ceo) error = %v", err)
	}

	// CEO should have no ancestors
	ancestors, err := r.GetAncestors(ctx, tenantID, "ceo")
	if err != nil {
		t.Fatalf("GetAncestors(ceo) error = %v", err)
	}
	if len(ancestors) != 0 {
		t.Errorf("CEO ancestors = %d, want 0", len(ancestors))
	}
}

func TestIntegration_VerifyHierarchyRecords(t *testing.T) {
	mongoStore, redisCache, _, cleanup := setupIntegrationTest(t)
	defer cleanup()

	ctx := context.Background()
	tenantID := "acme"

	r := NewResolver(mongoStore, redisCache, time.Minute)

	// Build: CEO -> Manager -> Employee
	r.SyncUser(ctx, tenantID, "ceo", "")
	r.SyncUser(ctx, tenantID, "manager", "ceo")
	r.SyncUser(ctx, tenantID, "employee", "manager")

	// Directly query the hierarchy collection to verify records
	filter := bson.M{"tenant_id": tenantID, "user_id": "employee"}
	records, err := mongoStore.Find(ctx, HierarchyCollection, filter, nil)
	if err != nil {
		t.Fatalf("Find() error = %v", err)
	}

	// Employee should have 2 records: (employee, manager, 1) and (employee, ceo, 2)
	if len(records) != 2 {
		t.Fatalf("employee hierarchy records = %d, want 2", len(records))
	}

	// Verify depths
	depths := make(map[string]interface{})
	for _, rec := range records {
		ancestorID := rec["ancestor_id"].(string)
		depth := rec["depth"]
		depths[ancestorID] = depth
	}

	// Manager should be depth 1
	if d, ok := depths["manager"]; !ok {
		t.Error("missing manager ancestor record")
	} else {
		// Handle both int and int32/int64 from MongoDB
		var depthVal int
		switch v := d.(type) {
		case int:
			depthVal = v
		case int32:
			depthVal = int(v)
		case int64:
			depthVal = int(v)
		}
		if depthVal != 1 {
			t.Errorf("manager depth = %d, want 1", depthVal)
		}
	}

	// CEO should be depth 2
	if d, ok := depths["ceo"]; !ok {
		t.Error("missing ceo ancestor record")
	} else {
		var depthVal int
		switch v := d.(type) {
		case int:
			depthVal = v
		case int32:
			depthVal = int(v)
		case int64:
			depthVal = int(v)
		}
		if depthVal != 2 {
			t.Errorf("ceo depth = %d, want 2", depthVal)
		}
	}
}
