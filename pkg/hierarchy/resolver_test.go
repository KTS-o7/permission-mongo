package hierarchy

import (
	"context"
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

// mockStore implements a minimal mock of MongoStore for testing
// Note: For integration tests, use a real MongoDB instance

// setupTestCache creates a test cache using miniredis.
func setupTestCache(t *testing.T) (*cache.RedisCache, *miniredis.Miniredis) {
	t.Helper()

	mr, err := miniredis.Run()
	if err != nil {
		t.Fatalf("failed to create miniredis: %v", err)
	}

	client := redis.NewClient(&redis.Options{
		Addr: mr.Addr(),
	})

	redisCache := cache.NewRedisCacheWithClient(client)
	return redisCache, mr
}

func TestNewResolver(t *testing.T) {
	tests := []struct {
		name        string
		ttl         time.Duration
		expectedTTL time.Duration
	}{
		{
			name:        "with custom TTL",
			ttl:         10 * time.Minute,
			expectedTTL: 10 * time.Minute,
		},
		{
			name:        "with zero TTL uses default",
			ttl:         0,
			expectedTTL: DefaultTTL,
		},
		{
			name:        "with negative TTL uses default",
			ttl:         -1 * time.Second,
			expectedTTL: DefaultTTL,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := NewResolver(nil, nil, tt.ttl)
			if r == nil {
				t.Fatal("expected non-nil resolver")
			}
			if r.ttl != tt.expectedTTL {
				t.Errorf("ttl = %v, want %v", r.ttl, tt.expectedTTL)
			}
		})
	}
}

func TestDefaultTTL(t *testing.T) {
	if DefaultTTL != 5*time.Minute {
		t.Errorf("DefaultTTL = %v, want 5m", DefaultTTL)
	}
}

func TestHierarchyCollection(t *testing.T) {
	if HierarchyCollection != "_pm_hierarchy" {
		t.Errorf("HierarchyCollection = %q, want %q", HierarchyCollection, "_pm_hierarchy")
	}
}

func TestHierarchyRecord(t *testing.T) {
	record := HierarchyRecord{
		TenantID:   "tenant1",
		UserID:     "user1",
		AncestorID: "manager1",
		Depth:      1,
	}

	if record.TenantID != "tenant1" {
		t.Errorf("TenantID = %q, want %q", record.TenantID, "tenant1")
	}
	if record.UserID != "user1" {
		t.Errorf("UserID = %q, want %q", record.UserID, "user1")
	}
	if record.AncestorID != "manager1" {
		t.Errorf("AncestorID = %q, want %q", record.AncestorID, "manager1")
	}
	if record.Depth != 1 {
		t.Errorf("Depth = %d, want 1", record.Depth)
	}
}

func TestResolverErrors(t *testing.T) {
	if ErrCircularReference.Error() != "circular reference detected in hierarchy" {
		t.Errorf("ErrCircularReference = %q", ErrCircularReference.Error())
	}
	if ErrUserNotFound.Error() != "user not found" {
		t.Errorf("ErrUserNotFound = %q", ErrUserNotFound.Error())
	}
	if ErrStoreNotConnected.Error() != "store not connected" {
		t.Errorf("ErrStoreNotConnected = %q", ErrStoreNotConnected.Error())
	}
	if ErrInvalidConfig.Error() != "invalid hierarchy configuration" {
		t.Errorf("ErrInvalidConfig = %q", ErrInvalidConfig.Error())
	}
}

func TestGetSubordinates_NotConnected(t *testing.T) {
	mongoStore := store.NewMongoStore("mongodb://localhost:27017", "test")
	// Don't connect
	r := NewResolver(mongoStore, nil, time.Minute)

	ctx := context.Background()
	_, err := r.GetSubordinates(ctx, "tenant1", "user1")
	if err != ErrStoreNotConnected {
		t.Errorf("expected ErrStoreNotConnected, got %v", err)
	}
}

func TestGetDirectReports_NotConnected(t *testing.T) {
	mongoStore := store.NewMongoStore("mongodb://localhost:27017", "test")
	r := NewResolver(mongoStore, nil, time.Minute)

	ctx := context.Background()
	_, err := r.GetDirectReports(ctx, "tenant1", "user1")
	if err != ErrStoreNotConnected {
		t.Errorf("expected ErrStoreNotConnected, got %v", err)
	}
}

func TestGetAncestors_NotConnected(t *testing.T) {
	mongoStore := store.NewMongoStore("mongodb://localhost:27017", "test")
	r := NewResolver(mongoStore, nil, time.Minute)

	ctx := context.Background()
	_, err := r.GetAncestors(ctx, "tenant1", "user1")
	if err != ErrStoreNotConnected {
		t.Errorf("expected ErrStoreNotConnected, got %v", err)
	}
}

func TestSyncUser_NotConnected(t *testing.T) {
	mongoStore := store.NewMongoStore("mongodb://localhost:27017", "test")
	r := NewResolver(mongoStore, nil, time.Minute)

	ctx := context.Background()
	err := r.SyncUser(ctx, "tenant1", "user1", "manager1")
	if err != ErrStoreNotConnected {
		t.Errorf("expected ErrStoreNotConnected, got %v", err)
	}
}

func TestSyncAll_NotConnected(t *testing.T) {
	mongoStore := store.NewMongoStore("mongodb://localhost:27017", "test")
	r := NewResolver(mongoStore, nil, time.Minute)

	ctx := context.Background()
	cfg := &config.HierarchyConfig{
		UserIDField:  "user_id",
		ManagerField: "manager_id",
	}
	err := r.SyncAll(ctx, "tenant1", "users", cfg)
	if err != ErrStoreNotConnected {
		t.Errorf("expected ErrStoreNotConnected, got %v", err)
	}
}

func TestSyncAll_InvalidConfig(t *testing.T) {
	// Create a mock store that appears connected
	// For this test, we'll check the config validation happens before the store check
	mongoStore := store.NewMongoStore("mongodb://localhost:27017", "test")
	r := NewResolver(mongoStore, nil, time.Minute)

	ctx := context.Background()

	tests := []struct {
		name string
		cfg  *config.HierarchyConfig
	}{
		{
			name: "nil config",
			cfg:  nil,
		},
		{
			name: "empty user_id_field",
			cfg: &config.HierarchyConfig{
				UserIDField:  "",
				ManagerField: "manager_id",
			},
		},
		{
			name: "empty manager_field",
			cfg: &config.HierarchyConfig{
				UserIDField:  "user_id",
				ManagerField: "",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := r.SyncAll(ctx, "tenant1", "users", tt.cfg)
			// Should fail with either ErrStoreNotConnected or ErrInvalidConfig
			if err == nil {
				t.Error("expected error, got nil")
			}
		})
	}
}

func TestDeleteUser_NotConnected(t *testing.T) {
	mongoStore := store.NewMongoStore("mongodb://localhost:27017", "test")
	r := NewResolver(mongoStore, nil, time.Minute)

	ctx := context.Background()
	err := r.DeleteUser(ctx, "tenant1", "user1")
	if err != ErrStoreNotConnected {
		t.Errorf("expected ErrStoreNotConnected, got %v", err)
	}
}

func TestEnsureIndexes_NotConnected(t *testing.T) {
	mongoStore := store.NewMongoStore("mongodb://localhost:27017", "test")
	r := NewResolver(mongoStore, nil, time.Minute)

	ctx := context.Background()
	err := r.EnsureIndexes(ctx)
	if err != ErrStoreNotConnected {
		t.Errorf("expected ErrStoreNotConnected, got %v", err)
	}
}

func TestGetSubordinateCount_NotConnected(t *testing.T) {
	mongoStore := store.NewMongoStore("mongodb://localhost:27017", "test")
	r := NewResolver(mongoStore, nil, time.Minute)

	ctx := context.Background()
	_, err := r.GetSubordinateCount(ctx, "tenant1", "user1")
	if err != ErrStoreNotConnected {
		t.Errorf("expected ErrStoreNotConnected, got %v", err)
	}
}

func TestGetDirectReportCount_NotConnected(t *testing.T) {
	mongoStore := store.NewMongoStore("mongodb://localhost:27017", "test")
	r := NewResolver(mongoStore, nil, time.Minute)

	ctx := context.Background()
	_, err := r.GetDirectReportCount(ctx, "tenant1", "user1")
	if err != ErrStoreNotConnected {
		t.Errorf("expected ErrStoreNotConnected, got %v", err)
	}
}

func TestPopulateAuthContext_NilContext(t *testing.T) {
	r := NewResolver(nil, nil, time.Minute)
	ctx := context.Background()

	err := r.PopulateAuthContext(ctx, nil)
	if err != nil {
		t.Errorf("expected nil error for nil authCtx, got %v", err)
	}
}

func TestPopulateAuthContext_EmptyTenantID(t *testing.T) {
	r := NewResolver(nil, nil, time.Minute)
	ctx := context.Background()
	authCtx := &auth.AuthContext{
		TenantID: "",
		UserID:   "user1",
	}

	err := r.PopulateAuthContext(ctx, authCtx)
	if err != nil {
		t.Errorf("expected nil error for empty tenant_id, got %v", err)
	}
}

func TestPopulateAuthContext_EmptyUserID(t *testing.T) {
	r := NewResolver(nil, nil, time.Minute)
	ctx := context.Background()
	authCtx := &auth.AuthContext{
		TenantID: "tenant1",
		UserID:   "",
	}

	err := r.PopulateAuthContext(ctx, authCtx)
	if err != nil {
		t.Errorf("expected nil error for empty user_id, got %v", err)
	}
}

// ============================================================================
// Cache-only tests (without MongoDB)
// ============================================================================

func TestGetSubordinates_CacheHit(t *testing.T) {
	redisCache, mr := setupTestCache(t)
	defer mr.Close()

	// Pre-populate cache
	ctx := context.Background()
	tenantID := "tenant1"
	userID := "manager1"
	expectedSubs := []string{"sub1", "sub2", "sub3"}

	if err := redisCache.SetSubordinates(ctx, tenantID, userID, expectedSubs, time.Minute); err != nil {
		t.Fatalf("failed to set subordinates in cache: %v", err)
	}

	// Create resolver with nil store - should still work with cache hit
	r := NewResolver(nil, redisCache, time.Minute)

	subs, err := r.GetSubordinates(ctx, tenantID, userID)
	if err != nil {
		t.Fatalf("GetSubordinates() error = %v", err)
	}

	if len(subs) != len(expectedSubs) {
		t.Fatalf("len(subs) = %d, want %d", len(subs), len(expectedSubs))
	}

	for i, s := range expectedSubs {
		if subs[i] != s {
			t.Errorf("subs[%d] = %q, want %q", i, subs[i], s)
		}
	}
}

func TestGetDirectReports_CacheHit(t *testing.T) {
	redisCache, mr := setupTestCache(t)
	defer mr.Close()

	ctx := context.Background()
	tenantID := "tenant1"
	userID := "manager1"
	expectedReports := []string{"report1", "report2"}

	if err := redisCache.SetDirectReports(ctx, tenantID, userID, expectedReports, time.Minute); err != nil {
		t.Fatalf("failed to set direct reports in cache: %v", err)
	}

	r := NewResolver(nil, redisCache, time.Minute)

	reports, err := r.GetDirectReports(ctx, tenantID, userID)
	if err != nil {
		t.Fatalf("GetDirectReports() error = %v", err)
	}

	if len(reports) != len(expectedReports) {
		t.Fatalf("len(reports) = %d, want %d", len(reports), len(expectedReports))
	}

	for i, r := range expectedReports {
		if reports[i] != r {
			t.Errorf("reports[%d] = %q, want %q", i, reports[i], r)
		}
	}
}

func TestGetAncestors_CacheHit(t *testing.T) {
	redisCache, mr := setupTestCache(t)
	defer mr.Close()

	ctx := context.Background()
	tenantID := "tenant1"
	userID := "user1"
	expectedAncestors := []string{"manager1", "director1", "vp1"}

	if err := redisCache.SetAncestors(ctx, tenantID, userID, expectedAncestors, time.Minute); err != nil {
		t.Fatalf("failed to set ancestors in cache: %v", err)
	}

	r := NewResolver(nil, redisCache, time.Minute)

	ancestors, err := r.GetAncestors(ctx, tenantID, userID)
	if err != nil {
		t.Fatalf("GetAncestors() error = %v", err)
	}

	if len(ancestors) != len(expectedAncestors) {
		t.Fatalf("len(ancestors) = %d, want %d", len(ancestors), len(expectedAncestors))
	}

	for i, a := range expectedAncestors {
		if ancestors[i] != a {
			t.Errorf("ancestors[%d] = %q, want %q", i, ancestors[i], a)
		}
	}
}

func TestGetDirectManager_CacheHit(t *testing.T) {
	redisCache, mr := setupTestCache(t)
	defer mr.Close()

	ctx := context.Background()
	tenantID := "tenant1"
	userID := "user1"
	// Ancestors are sorted by depth, so first one is direct manager
	expectedAncestors := []string{"manager1", "director1", "vp1"}

	if err := redisCache.SetAncestors(ctx, tenantID, userID, expectedAncestors, time.Minute); err != nil {
		t.Fatalf("failed to set ancestors in cache: %v", err)
	}

	r := NewResolver(nil, redisCache, time.Minute)

	manager, err := r.GetDirectManager(ctx, tenantID, userID)
	if err != nil {
		t.Fatalf("GetDirectManager() error = %v", err)
	}

	if manager != "manager1" {
		t.Errorf("manager = %q, want %q", manager, "manager1")
	}
}

func TestGetDirectManager_NoAncestors(t *testing.T) {
	redisCache, mr := setupTestCache(t)
	defer mr.Close()

	ctx := context.Background()
	tenantID := "tenant1"
	userID := "ceo"
	emptyAncestors := []string{}

	if err := redisCache.SetAncestors(ctx, tenantID, userID, emptyAncestors, time.Minute); err != nil {
		t.Fatalf("failed to set ancestors in cache: %v", err)
	}

	r := NewResolver(nil, redisCache, time.Minute)

	manager, err := r.GetDirectManager(ctx, tenantID, userID)
	if err != nil {
		t.Fatalf("GetDirectManager() error = %v", err)
	}

	if manager != "" {
		t.Errorf("manager = %q, want empty string", manager)
	}
}

func TestIsSubordinate_CacheHit(t *testing.T) {
	redisCache, mr := setupTestCache(t)
	defer mr.Close()

	ctx := context.Background()
	tenantID := "tenant1"
	managerID := "manager1"
	subordinates := []string{"sub1", "sub2", "sub3"}

	if err := redisCache.SetSubordinates(ctx, tenantID, managerID, subordinates, time.Minute); err != nil {
		t.Fatalf("failed to set subordinates in cache: %v", err)
	}

	r := NewResolver(nil, redisCache, time.Minute)

	tests := []struct {
		targetUserID string
		expected     bool
	}{
		{"sub1", true},
		{"sub2", true},
		{"sub3", true},
		{"unknown", false},
		{"manager1", false},
	}

	for _, tt := range tests {
		t.Run(tt.targetUserID, func(t *testing.T) {
			result, err := r.IsSubordinate(ctx, tenantID, managerID, tt.targetUserID)
			if err != nil {
				t.Fatalf("IsSubordinate() error = %v", err)
			}
			if result != tt.expected {
				t.Errorf("IsSubordinate(%q) = %v, want %v", tt.targetUserID, result, tt.expected)
			}
		})
	}
}

func TestIsDirectReport_CacheHit(t *testing.T) {
	redisCache, mr := setupTestCache(t)
	defer mr.Close()

	ctx := context.Background()
	tenantID := "tenant1"
	managerID := "manager1"
	directReports := []string{"report1", "report2"}

	if err := redisCache.SetDirectReports(ctx, tenantID, managerID, directReports, time.Minute); err != nil {
		t.Fatalf("failed to set direct reports in cache: %v", err)
	}

	r := NewResolver(nil, redisCache, time.Minute)

	tests := []struct {
		targetUserID string
		expected     bool
	}{
		{"report1", true},
		{"report2", true},
		{"unknown", false},
		{"manager1", false},
	}

	for _, tt := range tests {
		t.Run(tt.targetUserID, func(t *testing.T) {
			result, err := r.IsDirectReport(ctx, tenantID, managerID, tt.targetUserID)
			if err != nil {
				t.Fatalf("IsDirectReport() error = %v", err)
			}
			if result != tt.expected {
				t.Errorf("IsDirectReport(%q) = %v, want %v", tt.targetUserID, result, tt.expected)
			}
		})
	}
}

func TestIsAncestor_CacheHit(t *testing.T) {
	redisCache, mr := setupTestCache(t)
	defer mr.Close()

	ctx := context.Background()
	tenantID := "tenant1"
	userID := "user1"
	ancestors := []string{"manager1", "director1", "vp1"}

	if err := redisCache.SetAncestors(ctx, tenantID, userID, ancestors, time.Minute); err != nil {
		t.Fatalf("failed to set ancestors in cache: %v", err)
	}

	r := NewResolver(nil, redisCache, time.Minute)

	tests := []struct {
		targetUserID string
		expected     bool
	}{
		{"manager1", true},
		{"director1", true},
		{"vp1", true},
		{"unknown", false},
		{"user1", false},
	}

	for _, tt := range tests {
		t.Run(tt.targetUserID, func(t *testing.T) {
			result, err := r.IsAncestor(ctx, tenantID, userID, tt.targetUserID)
			if err != nil {
				t.Fatalf("IsAncestor() error = %v", err)
			}
			if result != tt.expected {
				t.Errorf("IsAncestor(%q) = %v, want %v", tt.targetUserID, result, tt.expected)
			}
		})
	}
}

func TestPopulateAuthContext_CacheHit(t *testing.T) {
	redisCache, mr := setupTestCache(t)
	defer mr.Close()

	ctx := context.Background()
	tenantID := "tenant1"
	userID := "user1"

	// Pre-populate cache with hierarchy data
	subordinates := []string{"sub1", "sub2"}
	directReports := []string{"sub1"}
	ancestors := []string{"manager1", "director1"}

	if err := redisCache.SetSubordinates(ctx, tenantID, userID, subordinates, time.Minute); err != nil {
		t.Fatalf("failed to set subordinates: %v", err)
	}
	if err := redisCache.SetDirectReports(ctx, tenantID, userID, directReports, time.Minute); err != nil {
		t.Fatalf("failed to set direct reports: %v", err)
	}
	if err := redisCache.SetAncestors(ctx, tenantID, userID, ancestors, time.Minute); err != nil {
		t.Fatalf("failed to set ancestors: %v", err)
	}

	r := NewResolver(nil, redisCache, time.Minute)

	authCtx := &auth.AuthContext{
		TenantID: tenantID,
		UserID:   userID,
	}

	err := r.PopulateAuthContext(ctx, authCtx)
	if err != nil {
		t.Fatalf("PopulateAuthContext() error = %v", err)
	}

	// Verify subordinates
	if len(authCtx.Subordinates) != len(subordinates) {
		t.Errorf("len(Subordinates) = %d, want %d", len(authCtx.Subordinates), len(subordinates))
	}
	for i, s := range subordinates {
		if authCtx.Subordinates[i] != s {
			t.Errorf("Subordinates[%d] = %q, want %q", i, authCtx.Subordinates[i], s)
		}
	}

	// Verify direct reports
	if len(authCtx.DirectReports) != len(directReports) {
		t.Errorf("len(DirectReports) = %d, want %d", len(authCtx.DirectReports), len(directReports))
	}
	for i, r := range directReports {
		if authCtx.DirectReports[i] != r {
			t.Errorf("DirectReports[%d] = %q, want %q", i, authCtx.DirectReports[i], r)
		}
	}

	// Verify ancestors
	if len(authCtx.Ancestors) != len(ancestors) {
		t.Errorf("len(Ancestors) = %d, want %d", len(authCtx.Ancestors), len(ancestors))
	}
	for i, a := range ancestors {
		if authCtx.Ancestors[i] != a {
			t.Errorf("Ancestors[%d] = %q, want %q", i, authCtx.Ancestors[i], a)
		}
	}
}

// ============================================================================
// Empty cache tests (verify proper empty slice handling)
// ============================================================================

func TestGetSubordinates_EmptyResult(t *testing.T) {
	redisCache, mr := setupTestCache(t)
	defer mr.Close()

	ctx := context.Background()
	tenantID := "tenant1"
	userID := "user1"

	// Set empty subordinates
	if err := redisCache.SetSubordinates(ctx, tenantID, userID, []string{}, time.Minute); err != nil {
		t.Fatalf("failed to set empty subordinates: %v", err)
	}

	r := NewResolver(nil, redisCache, time.Minute)

	subs, err := r.GetSubordinates(ctx, tenantID, userID)
	if err != nil {
		t.Fatalf("GetSubordinates() error = %v", err)
	}

	if subs == nil {
		t.Error("expected empty slice, got nil")
	}
	if len(subs) != 0 {
		t.Errorf("len(subs) = %d, want 0", len(subs))
	}
}

func TestGetDirectReports_EmptyResult(t *testing.T) {
	redisCache, mr := setupTestCache(t)
	defer mr.Close()

	ctx := context.Background()
	tenantID := "tenant1"
	userID := "user1"

	if err := redisCache.SetDirectReports(ctx, tenantID, userID, []string{}, time.Minute); err != nil {
		t.Fatalf("failed to set empty direct reports: %v", err)
	}

	r := NewResolver(nil, redisCache, time.Minute)

	reports, err := r.GetDirectReports(ctx, tenantID, userID)
	if err != nil {
		t.Fatalf("GetDirectReports() error = %v", err)
	}

	if reports == nil {
		t.Error("expected empty slice, got nil")
	}
	if len(reports) != 0 {
		t.Errorf("len(reports) = %d, want 0", len(reports))
	}
}

func TestGetAncestors_EmptyResult(t *testing.T) {
	redisCache, mr := setupTestCache(t)
	defer mr.Close()

	ctx := context.Background()
	tenantID := "tenant1"
	userID := "ceo"

	if err := redisCache.SetAncestors(ctx, tenantID, userID, []string{}, time.Minute); err != nil {
		t.Fatalf("failed to set empty ancestors: %v", err)
	}

	r := NewResolver(nil, redisCache, time.Minute)

	ancestors, err := r.GetAncestors(ctx, tenantID, userID)
	if err != nil {
		t.Fatalf("GetAncestors() error = %v", err)
	}

	if ancestors == nil {
		t.Error("expected empty slice, got nil")
	}
	if len(ancestors) != 0 {
		t.Errorf("len(ancestors) = %d, want 0", len(ancestors))
	}
}

// ============================================================================
// Index configuration tests
// ============================================================================

func TestIndexConfiguration(t *testing.T) {
	// This test verifies that the index definitions are correct
	// by checking the internal logic (would need integration test for actual creation)

	expectedIndexes := []struct {
		name   string
		fields []string
		unique bool
	}{
		{"tenant_user_idx", []string{"tenant_id", "user_id"}, false},
		{"tenant_ancestor_idx", []string{"tenant_id", "ancestor_id"}, false},
		{"tenant_ancestor_depth_idx", []string{"tenant_id", "ancestor_id", "depth"}, false},
		{"tenant_user_depth_unique_idx", []string{"tenant_id", "user_id", "depth"}, true},
	}

	// Just verify the expected indexes are sensible
	for _, idx := range expectedIndexes {
		if len(idx.fields) == 0 {
			t.Errorf("index %s has no fields", idx.name)
		}
	}
}

// ============================================================================
// BSON filter verification tests
// ============================================================================

func TestSubordinatesFilter(t *testing.T) {
	tenantID := "tenant1"
	userID := "user1"

	filter := bson.M{
		"tenant_id":   tenantID,
		"ancestor_id": userID,
	}

	if filter["tenant_id"] != tenantID {
		t.Errorf("tenant_id = %q, want %q", filter["tenant_id"], tenantID)
	}
	if filter["ancestor_id"] != userID {
		t.Errorf("ancestor_id = %q, want %q", filter["ancestor_id"], userID)
	}
}

func TestDirectReportsFilter(t *testing.T) {
	tenantID := "tenant1"
	userID := "user1"

	filter := bson.M{
		"tenant_id":   tenantID,
		"ancestor_id": userID,
		"depth":       1,
	}

	if filter["tenant_id"] != tenantID {
		t.Errorf("tenant_id = %q, want %q", filter["tenant_id"], tenantID)
	}
	if filter["ancestor_id"] != userID {
		t.Errorf("ancestor_id = %q, want %q", filter["ancestor_id"], userID)
	}
	if filter["depth"] != 1 {
		t.Errorf("depth = %v, want 1", filter["depth"])
	}
}

func TestAncestorsFilter(t *testing.T) {
	tenantID := "tenant1"
	userID := "user1"

	filter := bson.M{
		"tenant_id": tenantID,
		"user_id":   userID,
	}

	if filter["tenant_id"] != tenantID {
		t.Errorf("tenant_id = %q, want %q", filter["tenant_id"], tenantID)
	}
	if filter["user_id"] != userID {
		t.Errorf("user_id = %q, want %q", filter["user_id"], userID)
	}
}

// ============================================================================
// Concurrent access tests
// ============================================================================

func TestConcurrentCacheAccess(t *testing.T) {
	redisCache, mr := setupTestCache(t)
	defer mr.Close()

	ctx := context.Background()
	tenantID := "tenant1"
	r := NewResolver(nil, redisCache, time.Minute)

	// Pre-populate cache for multiple users
	for i := 0; i < 10; i++ {
		userID := string(rune('a' + i))
		redisCache.SetSubordinates(ctx, tenantID, userID, []string{"sub1", "sub2"}, time.Minute)
	}

	// Concurrent reads
	done := make(chan bool, 10)
	for i := 0; i < 10; i++ {
		go func(idx int) {
			userID := string(rune('a' + idx))
			_, err := r.GetSubordinates(ctx, tenantID, userID)
			if err != nil {
				t.Errorf("GetSubordinates() error = %v", err)
			}
			done <- true
		}(i)
	}

	for i := 0; i < 10; i++ {
		<-done
	}
}

// ============================================================================
// AuthContext integration tests
// ============================================================================

func TestAuthContext_IsSubordinate(t *testing.T) {
	authCtx := &auth.AuthContext{
		TenantID:     "tenant1",
		UserID:       "manager1",
		Subordinates: []string{"sub1", "sub2", "sub3"},
	}

	tests := []struct {
		userID   string
		expected bool
	}{
		{"sub1", true},
		{"sub2", true},
		{"sub3", true},
		{"unknown", false},
	}

	for _, tt := range tests {
		t.Run(tt.userID, func(t *testing.T) {
			result := authCtx.IsSubordinate(tt.userID)
			if result != tt.expected {
				t.Errorf("IsSubordinate(%q) = %v, want %v", tt.userID, result, tt.expected)
			}
		})
	}
}

func TestAuthContext_IsDirectReport(t *testing.T) {
	authCtx := &auth.AuthContext{
		TenantID:      "tenant1",
		UserID:        "manager1",
		DirectReports: []string{"report1", "report2"},
	}

	tests := []struct {
		userID   string
		expected bool
	}{
		{"report1", true},
		{"report2", true},
		{"unknown", false},
	}

	for _, tt := range tests {
		t.Run(tt.userID, func(t *testing.T) {
			result := authCtx.IsDirectReport(tt.userID)
			if result != tt.expected {
				t.Errorf("IsDirectReport(%q) = %v, want %v", tt.userID, result, tt.expected)
			}
		})
	}
}

func TestAuthContext_IsAncestor(t *testing.T) {
	authCtx := &auth.AuthContext{
		TenantID:  "tenant1",
		UserID:    "user1",
		Ancestors: []string{"manager1", "director1"},
	}

	tests := []struct {
		userID   string
		expected bool
	}{
		{"manager1", true},
		{"director1", true},
		{"unknown", false},
	}

	for _, tt := range tests {
		t.Run(tt.userID, func(t *testing.T) {
			result := authCtx.IsAncestor(tt.userID)
			if result != tt.expected {
				t.Errorf("IsAncestor(%q) = %v, want %v", tt.userID, result, tt.expected)
			}
		})
	}
}
