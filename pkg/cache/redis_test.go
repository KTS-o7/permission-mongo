package cache

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
)

// setupTestCache creates a test cache using miniredis.
func setupTestCache(t *testing.T) (*RedisCache, *miniredis.Miniredis) {
	t.Helper()

	mr, err := miniredis.Run()
	if err != nil {
		t.Fatalf("failed to create miniredis: %v", err)
	}

	client := redis.NewClient(&redis.Options{
		Addr: mr.Addr(),
	})

	cache := NewRedisCacheWithClient(client)
	return cache, mr
}

func TestNewRedisCache(t *testing.T) {
	cache := NewRedisCache("localhost:6379", "", 0)
	if cache == nil {
		t.Fatal("expected non-nil cache")
	}
	if cache.prefix != "pm:" {
		t.Errorf("expected prefix 'pm:', got %q", cache.prefix)
	}
}

func TestNewRedisCacheWithConfig(t *testing.T) {
	cache := NewRedisCacheWithConfig(RedisCacheConfig{
		URL:    "localhost:6379",
		Prefix: "test:",
	})
	if cache == nil {
		t.Fatal("expected non-nil cache")
	}
	if cache.prefix != "test:" {
		t.Errorf("expected prefix 'test:', got %q", cache.prefix)
	}
}

func TestKeyBuilding(t *testing.T) {
	cache, mr := setupTestCache(t)
	defer mr.Close()

	tests := []struct {
		parts    []string
		expected string
	}{
		{[]string{"policy", "tenant1", "compiled"}, "pm:policy:tenant1:compiled"},
		{[]string{"hier", "tenant1", "user1", "subs"}, "pm:hier:tenant1:user1:subs"},
		{[]string{"schema", "compiled"}, "pm:schema:compiled"},
	}

	for _, tt := range tests {
		result := cache.key(tt.parts...)
		if result != tt.expected {
			t.Errorf("key(%v) = %q, want %q", tt.parts, result, tt.expected)
		}
	}
}

func TestConnect(t *testing.T) {
	cache, mr := setupTestCache(t)
	defer mr.Close()

	ctx := context.Background()

	// Already connected via NewRedisCacheWithClient
	if err := cache.Connect(ctx); err != nil {
		t.Errorf("Connect() error = %v", err)
	}
}

func TestPing(t *testing.T) {
	cache, mr := setupTestCache(t)
	defer mr.Close()

	ctx := context.Background()

	if err := cache.Ping(ctx); err != nil {
		t.Errorf("Ping() error = %v", err)
	}
}

func TestClose(t *testing.T) {
	cache, mr := setupTestCache(t)
	defer mr.Close()

	if err := cache.Close(); err != nil {
		t.Errorf("Close() error = %v", err)
	}
}

// ============================================================================
// Generic Operations Tests
// ============================================================================

func TestGetSet(t *testing.T) {
	cache, mr := setupTestCache(t)
	defer mr.Close()

	ctx := context.Background()
	key := "testkey"
	value := []byte("testvalue")

	// Set value
	if err := cache.Set(ctx, key, value, time.Minute); err != nil {
		t.Fatalf("Set() error = %v", err)
	}

	// Get value
	got, err := cache.Get(ctx, key)
	if err != nil {
		t.Fatalf("Get() error = %v", err)
	}

	if string(got) != string(value) {
		t.Errorf("Get() = %q, want %q", got, value)
	}
}

func TestGetCacheMiss(t *testing.T) {
	cache, mr := setupTestCache(t)
	defer mr.Close()

	ctx := context.Background()

	_, err := cache.Get(ctx, "nonexistent")
	if err != ErrCacheMiss {
		t.Errorf("Get() error = %v, want ErrCacheMiss", err)
	}
}

func TestDelete(t *testing.T) {
	cache, mr := setupTestCache(t)
	defer mr.Close()

	ctx := context.Background()
	key := "testkey"

	// Set and verify
	if err := cache.Set(ctx, key, []byte("value"), time.Minute); err != nil {
		t.Fatalf("Set() error = %v", err)
	}

	exists, _ := cache.Exists(ctx, key)
	if !exists {
		t.Fatal("key should exist before delete")
	}

	// Delete
	if err := cache.Delete(ctx, key); err != nil {
		t.Fatalf("Delete() error = %v", err)
	}

	// Verify deletion
	exists, _ = cache.Exists(ctx, key)
	if exists {
		t.Error("key should not exist after delete")
	}
}

func TestDeleteMultiple(t *testing.T) {
	cache, mr := setupTestCache(t)
	defer mr.Close()

	ctx := context.Background()
	keys := []string{"key1", "key2", "key3"}

	// Set all keys
	for _, k := range keys {
		if err := cache.Set(ctx, k, []byte("value"), time.Minute); err != nil {
			t.Fatalf("Set(%s) error = %v", k, err)
		}
	}

	// Delete all
	if err := cache.Delete(ctx, keys...); err != nil {
		t.Fatalf("Delete() error = %v", err)
	}

	// Verify all deleted
	for _, k := range keys {
		exists, _ := cache.Exists(ctx, k)
		if exists {
			t.Errorf("key %s should not exist after delete", k)
		}
	}
}

func TestDeleteEmpty(t *testing.T) {
	cache, mr := setupTestCache(t)
	defer mr.Close()

	ctx := context.Background()

	// Should not error on empty keys
	if err := cache.Delete(ctx); err != nil {
		t.Errorf("Delete() with empty keys error = %v", err)
	}
}

func TestExists(t *testing.T) {
	cache, mr := setupTestCache(t)
	defer mr.Close()

	ctx := context.Background()
	key := "testkey"

	// Should not exist initially
	exists, err := cache.Exists(ctx, key)
	if err != nil {
		t.Fatalf("Exists() error = %v", err)
	}
	if exists {
		t.Error("key should not exist initially")
	}

	// Set value
	if err := cache.Set(ctx, key, []byte("value"), time.Minute); err != nil {
		t.Fatalf("Set() error = %v", err)
	}

	// Should exist now
	exists, err = cache.Exists(ctx, key)
	if err != nil {
		t.Fatalf("Exists() error = %v", err)
	}
	if !exists {
		t.Error("key should exist after set")
	}
}

// ============================================================================
// Policy Cache Tests
// ============================================================================

func TestPolicyCache(t *testing.T) {
	cache, mr := setupTestCache(t)
	defer mr.Close()

	ctx := context.Background()
	tenantID := "tenant1"

	policy := &CompiledPolicy{
		TenantID:  tenantID,
		Version:   "v1.0.0",
		Data:      []byte(`{"roles": ["admin", "user"]}`),
		UpdatedAt: time.Now().UTC().Truncate(time.Second),
	}

	// Set policy
	if err := cache.SetPolicy(ctx, tenantID, policy, time.Minute); err != nil {
		t.Fatalf("SetPolicy() error = %v", err)
	}

	// Get policy
	got, err := cache.GetPolicy(ctx, tenantID)
	if err != nil {
		t.Fatalf("GetPolicy() error = %v", err)
	}

	if got.TenantID != policy.TenantID {
		t.Errorf("TenantID = %q, want %q", got.TenantID, policy.TenantID)
	}
	if got.Version != policy.Version {
		t.Errorf("Version = %q, want %q", got.Version, policy.Version)
	}
	if string(got.Data) != string(policy.Data) {
		t.Errorf("Data = %q, want %q", got.Data, policy.Data)
	}
}

func TestGetPolicyCacheMiss(t *testing.T) {
	cache, mr := setupTestCache(t)
	defer mr.Close()

	ctx := context.Background()

	// Should return nil, not error
	got, err := cache.GetPolicy(ctx, "nonexistent")
	if err != nil {
		t.Errorf("GetPolicy() error = %v, want nil", err)
	}
	if got != nil {
		t.Errorf("GetPolicy() = %v, want nil", got)
	}
}

func TestSetPolicyNil(t *testing.T) {
	cache, mr := setupTestCache(t)
	defer mr.Close()

	ctx := context.Background()

	err := cache.SetPolicy(ctx, "tenant1", nil, time.Minute)
	if err == nil {
		t.Error("SetPolicy(nil) should return error")
	}
}

func TestInvalidatePolicy(t *testing.T) {
	cache, mr := setupTestCache(t)
	defer mr.Close()

	ctx := context.Background()
	tenantID := "tenant1"

	policy := &CompiledPolicy{
		TenantID:  tenantID,
		Version:   "v1.0.0",
		Data:      []byte(`{}`),
		UpdatedAt: time.Now(),
	}

	// Set and verify
	if err := cache.SetPolicy(ctx, tenantID, policy, time.Minute); err != nil {
		t.Fatalf("SetPolicy() error = %v", err)
	}

	got, _ := cache.GetPolicy(ctx, tenantID)
	if got == nil {
		t.Fatal("policy should exist before invalidation")
	}

	// Invalidate
	if err := cache.InvalidatePolicy(ctx, tenantID); err != nil {
		t.Fatalf("InvalidatePolicy() error = %v", err)
	}

	// Verify invalidation
	got, _ = cache.GetPolicy(ctx, tenantID)
	if got != nil {
		t.Error("policy should be nil after invalidation")
	}
}

func TestGetPolicyVersion(t *testing.T) {
	cache, mr := setupTestCache(t)
	defer mr.Close()

	ctx := context.Background()
	tenantID := "tenant1"
	expectedVersion := "v1.2.3"

	policy := &CompiledPolicy{
		TenantID:  tenantID,
		Version:   expectedVersion,
		Data:      []byte(`{}`),
		UpdatedAt: time.Now(),
	}

	if err := cache.SetPolicy(ctx, tenantID, policy, time.Minute); err != nil {
		t.Fatalf("SetPolicy() error = %v", err)
	}

	version, err := cache.GetPolicyVersion(ctx, tenantID)
	if err != nil {
		t.Fatalf("GetPolicyVersion() error = %v", err)
	}

	if version != expectedVersion {
		t.Errorf("GetPolicyVersion() = %q, want %q", version, expectedVersion)
	}
}

// ============================================================================
// Hierarchy Cache Tests
// ============================================================================

func TestSubordinatesCache(t *testing.T) {
	cache, mr := setupTestCache(t)
	defer mr.Close()

	ctx := context.Background()
	tenantID := "tenant1"
	userID := "user1"
	subs := []string{"sub1", "sub2", "sub3"}

	// Set subordinates
	if err := cache.SetSubordinates(ctx, tenantID, userID, subs, time.Minute); err != nil {
		t.Fatalf("SetSubordinates() error = %v", err)
	}

	// Get subordinates
	got, err := cache.GetSubordinates(ctx, tenantID, userID)
	if err != nil {
		t.Fatalf("GetSubordinates() error = %v", err)
	}

	if len(got) != len(subs) {
		t.Fatalf("GetSubordinates() len = %d, want %d", len(got), len(subs))
	}

	for i, s := range subs {
		if got[i] != s {
			t.Errorf("got[%d] = %q, want %q", i, got[i], s)
		}
	}
}

func TestGetSubordinatesCacheMiss(t *testing.T) {
	cache, mr := setupTestCache(t)
	defer mr.Close()

	ctx := context.Background()

	got, err := cache.GetSubordinates(ctx, "tenant", "user")
	if err != nil {
		t.Errorf("GetSubordinates() error = %v, want nil", err)
	}
	if got != nil {
		t.Errorf("GetSubordinates() = %v, want nil", got)
	}
}

func TestDirectReportsCache(t *testing.T) {
	cache, mr := setupTestCache(t)
	defer mr.Close()

	ctx := context.Background()
	tenantID := "tenant1"
	userID := "manager1"
	reports := []string{"report1", "report2"}

	// Set direct reports
	if err := cache.SetDirectReports(ctx, tenantID, userID, reports, time.Minute); err != nil {
		t.Fatalf("SetDirectReports() error = %v", err)
	}

	// Get direct reports
	got, err := cache.GetDirectReports(ctx, tenantID, userID)
	if err != nil {
		t.Fatalf("GetDirectReports() error = %v", err)
	}

	if len(got) != len(reports) {
		t.Fatalf("GetDirectReports() len = %d, want %d", len(got), len(reports))
	}

	for i, r := range reports {
		if got[i] != r {
			t.Errorf("got[%d] = %q, want %q", i, got[i], r)
		}
	}
}

func TestGetDirectReportsCacheMiss(t *testing.T) {
	cache, mr := setupTestCache(t)
	defer mr.Close()

	ctx := context.Background()

	got, err := cache.GetDirectReports(ctx, "tenant", "user")
	if err != nil {
		t.Errorf("GetDirectReports() error = %v, want nil", err)
	}
	if got != nil {
		t.Errorf("GetDirectReports() = %v, want nil", got)
	}
}

func TestAncestorsCache(t *testing.T) {
	cache, mr := setupTestCache(t)
	defer mr.Close()

	ctx := context.Background()
	tenantID := "tenant1"
	userID := "user1"
	ancestors := []string{"parent1", "grandparent1"}

	// Set ancestors
	if err := cache.SetAncestors(ctx, tenantID, userID, ancestors, time.Minute); err != nil {
		t.Fatalf("SetAncestors() error = %v", err)
	}

	// Get ancestors
	got, err := cache.GetAncestors(ctx, tenantID, userID)
	if err != nil {
		t.Fatalf("GetAncestors() error = %v", err)
	}

	if len(got) != len(ancestors) {
		t.Fatalf("GetAncestors() len = %d, want %d", len(got), len(ancestors))
	}

	for i, a := range ancestors {
		if got[i] != a {
			t.Errorf("got[%d] = %q, want %q", i, got[i], a)
		}
	}
}

func TestGetAncestorsCacheMiss(t *testing.T) {
	cache, mr := setupTestCache(t)
	defer mr.Close()

	ctx := context.Background()

	got, err := cache.GetAncestors(ctx, "tenant", "user")
	if err != nil {
		t.Errorf("GetAncestors() error = %v, want nil", err)
	}
	if got != nil {
		t.Errorf("GetAncestors() = %v, want nil", got)
	}
}

func TestInvalidateHierarchy(t *testing.T) {
	cache, mr := setupTestCache(t)
	defer mr.Close()

	ctx := context.Background()
	tenantID := "tenant1"

	// Set hierarchy data for multiple users
	users := []string{"user1", "user2", "user3"}
	for _, userID := range users {
		cache.SetSubordinates(ctx, tenantID, userID, []string{"sub"}, time.Minute)
		cache.SetDirectReports(ctx, tenantID, userID, []string{"report"}, time.Minute)
		cache.SetAncestors(ctx, tenantID, userID, []string{"ancestor"}, time.Minute)
	}

	// Invalidate all hierarchy for tenant
	if err := cache.InvalidateHierarchy(ctx, tenantID); err != nil {
		t.Fatalf("InvalidateHierarchy() error = %v", err)
	}

	// Verify all hierarchy data is gone
	for _, userID := range users {
		subs, _ := cache.GetSubordinates(ctx, tenantID, userID)
		if subs != nil {
			t.Errorf("subordinates for %s should be nil after invalidation", userID)
		}

		reports, _ := cache.GetDirectReports(ctx, tenantID, userID)
		if reports != nil {
			t.Errorf("direct reports for %s should be nil after invalidation", userID)
		}

		ancestors, _ := cache.GetAncestors(ctx, tenantID, userID)
		if ancestors != nil {
			t.Errorf("ancestors for %s should be nil after invalidation", userID)
		}
	}
}

func TestInvalidateUserHierarchy(t *testing.T) {
	cache, mr := setupTestCache(t)
	defer mr.Close()

	ctx := context.Background()
	tenantID := "tenant1"
	userID := "user1"
	otherUserID := "user2"

	// Set hierarchy data for both users
	cache.SetSubordinates(ctx, tenantID, userID, []string{"sub1"}, time.Minute)
	cache.SetDirectReports(ctx, tenantID, userID, []string{"report1"}, time.Minute)
	cache.SetAncestors(ctx, tenantID, userID, []string{"ancestor1"}, time.Minute)

	cache.SetSubordinates(ctx, tenantID, otherUserID, []string{"sub2"}, time.Minute)
	cache.SetDirectReports(ctx, tenantID, otherUserID, []string{"report2"}, time.Minute)
	cache.SetAncestors(ctx, tenantID, otherUserID, []string{"ancestor2"}, time.Minute)

	// Invalidate only user1's hierarchy
	if err := cache.InvalidateUserHierarchy(ctx, tenantID, userID); err != nil {
		t.Fatalf("InvalidateUserHierarchy() error = %v", err)
	}

	// Verify user1's data is gone
	subs, _ := cache.GetSubordinates(ctx, tenantID, userID)
	if subs != nil {
		t.Error("user1 subordinates should be nil after invalidation")
	}

	// Verify user2's data is still there
	subs, _ = cache.GetSubordinates(ctx, tenantID, otherUserID)
	if subs == nil {
		t.Error("user2 subordinates should still exist")
	}
}

// ============================================================================
// Schema Cache Tests
// ============================================================================

func TestSchemaCache(t *testing.T) {
	cache, mr := setupTestCache(t)
	defer mr.Close()

	ctx := context.Background()

	schema := &CompiledSchema{
		Version:   "v1.0.0",
		Data:      []byte(`{"collections": ["users", "orders"]}`),
		UpdatedAt: time.Now().UTC().Truncate(time.Second),
	}

	// Set schema
	if err := cache.SetSchema(ctx, schema, time.Minute); err != nil {
		t.Fatalf("SetSchema() error = %v", err)
	}

	// Get schema
	got, err := cache.GetSchema(ctx)
	if err != nil {
		t.Fatalf("GetSchema() error = %v", err)
	}

	if got.Version != schema.Version {
		t.Errorf("Version = %q, want %q", got.Version, schema.Version)
	}
	if string(got.Data) != string(schema.Data) {
		t.Errorf("Data = %q, want %q", got.Data, schema.Data)
	}
}

func TestGetSchemaCacheMiss(t *testing.T) {
	cache, mr := setupTestCache(t)
	defer mr.Close()

	ctx := context.Background()

	got, err := cache.GetSchema(ctx)
	if err != nil {
		t.Errorf("GetSchema() error = %v, want nil", err)
	}
	if got != nil {
		t.Errorf("GetSchema() = %v, want nil", got)
	}
}

func TestSetSchemaNil(t *testing.T) {
	cache, mr := setupTestCache(t)
	defer mr.Close()

	ctx := context.Background()

	err := cache.SetSchema(ctx, nil, time.Minute)
	if err == nil {
		t.Error("SetSchema(nil) should return error")
	}
}

func TestInvalidateSchema(t *testing.T) {
	cache, mr := setupTestCache(t)
	defer mr.Close()

	ctx := context.Background()

	schema := &CompiledSchema{
		Version:   "v1.0.0",
		Data:      []byte(`{}`),
		UpdatedAt: time.Now(),
	}

	// Set and verify
	if err := cache.SetSchema(ctx, schema, time.Minute); err != nil {
		t.Fatalf("SetSchema() error = %v", err)
	}

	got, _ := cache.GetSchema(ctx)
	if got == nil {
		t.Fatal("schema should exist before invalidation")
	}

	// Invalidate
	if err := cache.InvalidateSchema(ctx); err != nil {
		t.Fatalf("InvalidateSchema() error = %v", err)
	}

	// Verify invalidation
	got, _ = cache.GetSchema(ctx)
	if got != nil {
		t.Error("schema should be nil after invalidation")
	}
}

// ============================================================================
// TTL Tests
// ============================================================================

func TestTTLExpiration(t *testing.T) {
	cache, mr := setupTestCache(t)
	defer mr.Close()

	ctx := context.Background()
	key := "ttl-test"
	value := []byte("expires")

	// Set with short TTL
	if err := cache.Set(ctx, key, value, 100*time.Millisecond); err != nil {
		t.Fatalf("Set() error = %v", err)
	}

	// Should exist immediately
	exists, _ := cache.Exists(ctx, key)
	if !exists {
		t.Error("key should exist immediately after set")
	}

	// Fast forward time in miniredis
	mr.FastForward(150 * time.Millisecond)

	// Should be expired
	exists, _ = cache.Exists(ctx, key)
	if exists {
		t.Error("key should be expired after TTL")
	}
}

// ============================================================================
// Utility Tests
// ============================================================================

func TestInvalidateAll(t *testing.T) {
	cache, mr := setupTestCache(t)
	defer mr.Close()

	ctx := context.Background()

	// Set multiple keys
	cache.Set(ctx, "key1", []byte("value1"), time.Minute)
	cache.Set(ctx, "key2", []byte("value2"), time.Minute)
	cache.SetPolicy(ctx, "tenant1", &CompiledPolicy{
		TenantID:  "tenant1",
		Version:   "v1",
		Data:      []byte("{}"),
		UpdatedAt: time.Now(),
	}, time.Minute)

	// Invalidate all
	if err := cache.InvalidateAll(ctx); err != nil {
		t.Fatalf("InvalidateAll() error = %v", err)
	}

	// Verify all keys are gone
	exists1, _ := cache.Exists(ctx, "key1")
	exists2, _ := cache.Exists(ctx, "key2")
	policy, _ := cache.GetPolicy(ctx, "tenant1")

	if exists1 || exists2 || policy != nil {
		t.Error("all keys should be invalidated")
	}
}

func TestStats(t *testing.T) {
	cache, mr := setupTestCache(t)
	defer mr.Close()

	ctx := context.Background()

	stats, err := cache.Stats(ctx)
	if err != nil {
		t.Fatalf("Stats() error = %v", err)
	}

	if !stats.Connected {
		t.Error("expected Connected = true")
	}
}

func TestGetClient(t *testing.T) {
	cache, mr := setupTestCache(t)
	defer mr.Close()

	client := cache.GetClient()
	if client == nil {
		t.Error("GetClient() should return non-nil client")
	}
}

func TestSetPrefix(t *testing.T) {
	cache, mr := setupTestCache(t)
	defer mr.Close()

	cache.SetPrefix("custom:")

	if cache.prefix != "custom:" {
		t.Errorf("prefix = %q, want 'custom:'", cache.prefix)
	}

	// Verify key building uses new prefix
	key := cache.key("test")
	if key != "custom:test" {
		t.Errorf("key = %q, want 'custom:test'", key)
	}
}

// ============================================================================
// Empty Value Tests
// ============================================================================

func TestEmptySubordinates(t *testing.T) {
	cache, mr := setupTestCache(t)
	defer mr.Close()

	ctx := context.Background()
	tenantID := "tenant1"
	userID := "user1"
	emptySubs := []string{}

	// Set empty subordinates
	if err := cache.SetSubordinates(ctx, tenantID, userID, emptySubs, time.Minute); err != nil {
		t.Fatalf("SetSubordinates() error = %v", err)
	}

	// Get subordinates - should return empty slice, not nil
	got, err := cache.GetSubordinates(ctx, tenantID, userID)
	if err != nil {
		t.Fatalf("GetSubordinates() error = %v", err)
	}

	if got == nil {
		t.Error("GetSubordinates() should return empty slice, not nil")
	}

	if len(got) != 0 {
		t.Errorf("GetSubordinates() len = %d, want 0", len(got))
	}
}

// ============================================================================
// JSON Serialization Tests
// ============================================================================

func TestCompiledPolicyJSON(t *testing.T) {
	policy := &CompiledPolicy{
		TenantID:  "tenant1",
		Version:   "v1.0.0",
		Data:      []byte(`{"key": "value"}`),
		UpdatedAt: time.Now().UTC().Truncate(time.Second),
	}

	data, err := json.Marshal(policy)
	if err != nil {
		t.Fatalf("Marshal() error = %v", err)
	}

	var decoded CompiledPolicy
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("Unmarshal() error = %v", err)
	}

	if decoded.TenantID != policy.TenantID {
		t.Errorf("TenantID = %q, want %q", decoded.TenantID, policy.TenantID)
	}
	if decoded.Version != policy.Version {
		t.Errorf("Version = %q, want %q", decoded.Version, policy.Version)
	}
}

func TestCompiledSchemaJSON(t *testing.T) {
	schema := &CompiledSchema{
		Version:   "v1.0.0",
		Data:      []byte(`{"collections": ["a", "b"]}`),
		UpdatedAt: time.Now().UTC().Truncate(time.Second),
	}

	data, err := json.Marshal(schema)
	if err != nil {
		t.Fatalf("Marshal() error = %v", err)
	}

	var decoded CompiledSchema
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("Unmarshal() error = %v", err)
	}

	if decoded.Version != schema.Version {
		t.Errorf("Version = %q, want %q", decoded.Version, schema.Version)
	}
}

// ============================================================================
// Concurrent Access Tests
// ============================================================================

func TestConcurrentAccess(t *testing.T) {
	cache, mr := setupTestCache(t)
	defer mr.Close()

	ctx := context.Background()
	tenantID := "tenant1"

	// Run concurrent operations
	done := make(chan bool, 10)

	for i := 0; i < 10; i++ {
		go func(idx int) {
			userID := string(rune('a' + idx))
			subs := []string{"sub1", "sub2"}

			cache.SetSubordinates(ctx, tenantID, userID, subs, time.Minute)
			cache.GetSubordinates(ctx, tenantID, userID)

			done <- true
		}(i)
	}

	// Wait for all goroutines
	for i := 0; i < 10; i++ {
		<-done
	}
}

// ============================================================================
// Default TTL Constants Tests
// ============================================================================

func TestDefaultTTLValues(t *testing.T) {
	if DefaultPolicyTTL != 60*time.Second {
		t.Errorf("DefaultPolicyTTL = %v, want 60s", DefaultPolicyTTL)
	}
	if DefaultHierarchyTTL != 300*time.Second {
		t.Errorf("DefaultHierarchyTTL = %v, want 300s", DefaultHierarchyTTL)
	}
	if DefaultSchemaTTL != 60*time.Second {
		t.Errorf("DefaultSchemaTTL = %v, want 60s", DefaultSchemaTTL)
	}
}

func TestDefaultPoolConfigValues(t *testing.T) {
	if DefaultPoolSize != 500 {
		t.Errorf("DefaultPoolSize = %d, want 500", DefaultPoolSize)
	}
	if DefaultMinIdleConns != 50 {
		t.Errorf("DefaultMinIdleConns = %d, want 50", DefaultMinIdleConns)
	}
	if DefaultPoolTimeout != 2*time.Second {
		t.Errorf("DefaultPoolTimeout = %v, want 2s", DefaultPoolTimeout)
	}
	if DefaultReadTimeout != 1*time.Second {
		t.Errorf("DefaultReadTimeout = %v, want 1s", DefaultReadTimeout)
	}
	if DefaultWriteTimeout != 1*time.Second {
		t.Errorf("DefaultWriteTimeout = %v, want 1s", DefaultWriteTimeout)
	}
	if DefaultDialTimeout != 2*time.Second {
		t.Errorf("DefaultDialTimeout = %v, want 2s", DefaultDialTimeout)
	}
}

func TestNewRedisCacheWithConfigPoolDefaults(t *testing.T) {
	// Test that zero values get defaults applied
	cache := NewRedisCacheWithConfig(RedisCacheConfig{
		URL: "localhost:6379",
		// All pool settings left at zero
	})
	if cache == nil {
		t.Fatal("expected non-nil cache")
	}

	// Verify client was created (we can't directly inspect pool settings,
	// but we can verify the client is functional)
	client := cache.GetClient()
	if client == nil {
		t.Fatal("expected non-nil client")
	}

	// Verify default prefix was applied
	if cache.prefix != "pm:" {
		t.Errorf("expected prefix 'pm:', got %q", cache.prefix)
	}
}

func TestNewRedisCacheWithConfigCustomPoolSettings(t *testing.T) {
	// Test that custom pool settings are respected
	cache := NewRedisCacheWithConfig(RedisCacheConfig{
		URL:          "localhost:6379",
		PoolSize:     100,
		MinIdleConns: 10,
		PoolTimeout:  5 * time.Second,
		ReadTimeout:  3 * time.Second,
		WriteTimeout: 3 * time.Second,
		DialTimeout:  5 * time.Second,
		Prefix:       "custom:",
	})
	if cache == nil {
		t.Fatal("expected non-nil cache")
	}

	// Verify custom prefix was applied
	if cache.prefix != "custom:" {
		t.Errorf("expected prefix 'custom:', got %q", cache.prefix)
	}
}

// ============================================================================
// Interface Compliance Test
// ============================================================================

func TestInterfaceCompliance(t *testing.T) {
	var _ CacheInterface = (*RedisCache)(nil)
}
