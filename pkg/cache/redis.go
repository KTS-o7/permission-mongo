// Package cache provides Redis caching for permissions and queries.
package cache

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/permission-mongo/permission-mongo/pkg/metrics"
	"github.com/redis/go-redis/v9"
)

// Default TTL values as specified in the spec.
const (
	DefaultPolicyTTL    = 60 * time.Second
	DefaultHierarchyTTL = 300 * time.Second
	DefaultSchemaTTL    = 60 * time.Second
)

// Cache key patterns as specified in the spec section 14.
const (
	keyPolicyCompiled = "policy:%s:compiled" // pm:policy:{tenant_id}:compiled
	keyPolicyVersion  = "policy:%s:version"  // pm:policy:{tenant_id}:version
	keyHierSubs       = "hier:%s:%s:subs"    // pm:hier:{tenant_id}:{user_id}:subs
	keyHierDirect     = "hier:%s:%s:direct"  // pm:hier:{tenant_id}:{user_id}:direct
	keyHierAncestors  = "hier:%s:%s:anc"     // pm:hier:{tenant_id}:{user_id}:anc
	keySchemaCompiled = "schema:compiled"    // pm:schema:compiled
)

// Default connection pool configuration for high throughput.
// These values are tuned for 50K QPS workloads.
const (
	DefaultPoolSize     = 500
	DefaultMinIdleConns = 50
	DefaultPoolTimeout  = 2 * time.Second
	DefaultReadTimeout  = 1 * time.Second
	DefaultWriteTimeout = 1 * time.Second
	DefaultDialTimeout  = 2 * time.Second
)

// ErrCacheMiss is returned when a key is not found in the cache.
var ErrCacheMiss = errors.New("cache miss")

// CacheInterface defines the complete cache interface for permission mongo.
type CacheInterface interface {
	// Connection management
	Connect(ctx context.Context) error
	Close() error
	Ping(ctx context.Context) error

	// Generic operations
	Get(ctx context.Context, key string) ([]byte, error)
	Set(ctx context.Context, key string, value []byte, ttl time.Duration) error
	Delete(ctx context.Context, keys ...string) error
	Exists(ctx context.Context, key string) (bool, error)

	// Policy cache
	GetPolicy(ctx context.Context, tenantID string) (*CompiledPolicy, error)
	SetPolicy(ctx context.Context, tenantID string, policy *CompiledPolicy, ttl time.Duration) error
	InvalidatePolicy(ctx context.Context, tenantID string) error

	// Hierarchy cache
	GetSubordinates(ctx context.Context, tenantID, userID string) ([]string, error)
	SetSubordinates(ctx context.Context, tenantID, userID string, subs []string, ttl time.Duration) error
	GetDirectReports(ctx context.Context, tenantID, userID string) ([]string, error)
	SetDirectReports(ctx context.Context, tenantID, userID string, reports []string, ttl time.Duration) error
	GetAncestors(ctx context.Context, tenantID, userID string) ([]string, error)
	SetAncestors(ctx context.Context, tenantID, userID string, ancestors []string, ttl time.Duration) error
	InvalidateHierarchy(ctx context.Context, tenantID string) error
	InvalidateUserHierarchy(ctx context.Context, tenantID, userID string) error

	// Schema cache
	GetSchema(ctx context.Context) (*CompiledSchema, error)
	SetSchema(ctx context.Context, schema *CompiledSchema, ttl time.Duration) error
	InvalidateSchema(ctx context.Context) error
}

// CompiledPolicy represents a cached compiled policy for a tenant.
type CompiledPolicy struct {
	TenantID  string    `json:"tenant_id"`
	Version   string    `json:"version"`
	Data      []byte    `json:"data"`
	UpdatedAt time.Time `json:"updated_at"`
}

// CompiledSchema represents a cached compiled schema.
type CompiledSchema struct {
	Version   string    `json:"version"`
	Data      []byte    `json:"data"`
	UpdatedAt time.Time `json:"updated_at"`
}

// RedisCache implements CacheInterface using Redis.
type RedisCache struct {
	client    *redis.Client
	prefix    string
	connected bool
}

// RedisCacheConfig holds configuration for creating a RedisCache.
type RedisCacheConfig struct {
	URL      string
	Password string
	DB       int
	Prefix   string

	// Connection pool settings
	PoolSize     int
	MinIdleConns int
	PoolTimeout  time.Duration
	ReadTimeout  time.Duration
	WriteTimeout time.Duration
	DialTimeout  time.Duration
}

// NewRedisCache creates a new RedisCache with the given configuration.
// Uses default pool settings optimized for high throughput.
func NewRedisCache(url, password string, db int) *RedisCache {
	opts := &redis.Options{
		Addr:         url,
		Password:     password,
		DB:           db,
		PoolSize:     DefaultPoolSize,
		MinIdleConns: DefaultMinIdleConns,
		PoolTimeout:  DefaultPoolTimeout,
		ReadTimeout:  DefaultReadTimeout,
		WriteTimeout: DefaultWriteTimeout,
		DialTimeout:  DefaultDialTimeout,
	}

	return &RedisCache{
		client: redis.NewClient(opts),
		prefix: "pm:",
	}
}

// NewRedisCacheWithClient creates a RedisCache using an existing Redis client.
func NewRedisCacheWithClient(client *redis.Client) *RedisCache {
	return &RedisCache{
		client:    client,
		prefix:    "pm:",
		connected: true,
	}
}

// NewRedisCacheWithConfig creates a new RedisCache from a config struct.
// Zero values for pool settings are replaced with defaults.
func NewRedisCacheWithConfig(cfg RedisCacheConfig) *RedisCache {
	// Apply defaults for zero values
	poolSize := cfg.PoolSize
	if poolSize == 0 {
		poolSize = DefaultPoolSize
	}

	minIdleConns := cfg.MinIdleConns
	if minIdleConns == 0 {
		minIdleConns = DefaultMinIdleConns
	}

	poolTimeout := cfg.PoolTimeout
	if poolTimeout == 0 {
		poolTimeout = DefaultPoolTimeout
	}

	readTimeout := cfg.ReadTimeout
	if readTimeout == 0 {
		readTimeout = DefaultReadTimeout
	}

	writeTimeout := cfg.WriteTimeout
	if writeTimeout == 0 {
		writeTimeout = DefaultWriteTimeout
	}

	dialTimeout := cfg.DialTimeout
	if dialTimeout == 0 {
		dialTimeout = DefaultDialTimeout
	}

	opts := &redis.Options{
		Addr:         cfg.URL,
		Password:     cfg.Password,
		DB:           cfg.DB,
		PoolSize:     poolSize,
		MinIdleConns: minIdleConns,
		PoolTimeout:  poolTimeout,
		ReadTimeout:  readTimeout,
		WriteTimeout: writeTimeout,
		DialTimeout:  dialTimeout,
	}

	prefix := cfg.Prefix
	if prefix == "" {
		prefix = "pm:"
	}

	return &RedisCache{
		client: redis.NewClient(opts),
		prefix: prefix,
	}
}

// SetPrefix sets a custom key prefix for the cache.
func (c *RedisCache) SetPrefix(prefix string) {
	c.prefix = prefix
}

// key builds a full cache key from parts.
func (c *RedisCache) key(parts ...string) string {
	return c.prefix + strings.Join(parts, ":")
}

// Connect establishes a connection to Redis.
func (c *RedisCache) Connect(ctx context.Context) error {
	if c.connected {
		return nil
	}

	if err := c.client.Ping(ctx).Err(); err != nil {
		return fmt.Errorf("failed to connect to Redis: %w", err)
	}

	c.connected = true
	return nil
}

// Close closes the Redis connection.
func (c *RedisCache) Close() error {
	if c.client != nil {
		c.connected = false
		return c.client.Close()
	}
	return nil
}

// Ping checks if Redis is reachable.
func (c *RedisCache) Ping(ctx context.Context) error {
	return c.client.Ping(ctx).Err()
}

// Get retrieves a value by key.
// Returns ErrCacheMiss if the key does not exist.
func (c *RedisCache) Get(ctx context.Context, key string) ([]byte, error) {
	start := time.Now()
	result, err := c.client.Get(ctx, c.key(key)).Bytes()
	metrics.CacheOperationDuration.WithLabelValues("get").Observe(time.Since(start).Seconds())
	if err != nil {
		if errors.Is(err, redis.Nil) {
			metrics.CacheMisses.WithLabelValues("generic").Inc()
			return nil, ErrCacheMiss
		}
		return nil, fmt.Errorf("redis get failed: %w", err)
	}
	metrics.CacheHits.WithLabelValues("generic").Inc()
	return result, nil
}

// Set stores a value with the given TTL.
func (c *RedisCache) Set(ctx context.Context, key string, value []byte, ttl time.Duration) error {
	start := time.Now()
	err := c.client.Set(ctx, c.key(key), value, ttl).Err()
	metrics.CacheOperationDuration.WithLabelValues("set").Observe(time.Since(start).Seconds())
	if err != nil {
		return fmt.Errorf("redis set failed: %w", err)
	}
	return nil
}

// Delete removes one or more keys from the cache.
func (c *RedisCache) Delete(ctx context.Context, keys ...string) error {
	if len(keys) == 0 {
		return nil
	}

	fullKeys := make([]string, len(keys))
	for i, k := range keys {
		fullKeys[i] = c.key(k)
	}

	err := c.client.Del(ctx, fullKeys...).Err()
	if err != nil {
		return fmt.Errorf("redis delete failed: %w", err)
	}
	return nil
}

// Exists checks if a key exists in the cache.
func (c *RedisCache) Exists(ctx context.Context, key string) (bool, error) {
	result, err := c.client.Exists(ctx, c.key(key)).Result()
	if err != nil {
		return false, fmt.Errorf("redis exists failed: %w", err)
	}
	return result > 0, nil
}

// ============================================================================
// Policy Cache Operations
// ============================================================================

// GetPolicy retrieves a cached compiled policy for a tenant.
// Returns nil (not error) on cache miss.
func (c *RedisCache) GetPolicy(ctx context.Context, tenantID string) (*CompiledPolicy, error) {
	start := time.Now()
	key := fmt.Sprintf(keyPolicyCompiled, tenantID)
	data, err := c.client.Get(ctx, c.key(key)).Bytes()
	if err != nil {
		if errors.Is(err, redis.Nil) {
			metrics.CacheOperationDuration.WithLabelValues("get_policy").Observe(time.Since(start).Seconds())
			metrics.CacheMisses.WithLabelValues("policy").Inc()
			return nil, nil // Cache miss, not an error
		}
		return nil, fmt.Errorf("failed to get policy: %w", err)
	}

	var policy CompiledPolicy
	if err := json.Unmarshal(data, &policy); err != nil {
		return nil, fmt.Errorf("failed to unmarshal policy: %w", err)
	}

	metrics.CacheOperationDuration.WithLabelValues("get_policy").Observe(time.Since(start).Seconds())
	metrics.CacheHits.WithLabelValues("policy").Inc()
	return &policy, nil
}

// SetPolicy caches a compiled policy for a tenant.
func (c *RedisCache) SetPolicy(ctx context.Context, tenantID string, policy *CompiledPolicy, ttl time.Duration) error {
	start := time.Now()
	defer func() {
		metrics.CacheOperationDuration.WithLabelValues("set_policy").Observe(time.Since(start).Seconds())
	}()

	if policy == nil {
		return fmt.Errorf("policy cannot be nil")
	}

	data, err := json.Marshal(policy)
	if err != nil {
		return fmt.Errorf("failed to marshal policy: %w", err)
	}

	key := fmt.Sprintf(keyPolicyCompiled, tenantID)
	if err := c.client.Set(ctx, c.key(key), data, ttl).Err(); err != nil {
		return fmt.Errorf("failed to set policy: %w", err)
	}

	// Also store the version for quick invalidation checks
	versionKey := fmt.Sprintf(keyPolicyVersion, tenantID)
	if err := c.client.Set(ctx, c.key(versionKey), policy.Version, ttl).Err(); err != nil {
		return fmt.Errorf("failed to set policy version: %w", err)
	}

	return nil
}

// InvalidatePolicy removes a tenant's policy from the cache.
func (c *RedisCache) InvalidatePolicy(ctx context.Context, tenantID string) error {
	keys := []string{
		c.key(fmt.Sprintf(keyPolicyCompiled, tenantID)),
		c.key(fmt.Sprintf(keyPolicyVersion, tenantID)),
	}

	if err := c.client.Del(ctx, keys...).Err(); err != nil {
		return fmt.Errorf("failed to invalidate policy: %w", err)
	}
	return nil
}

// GetPolicyVersion retrieves just the version string for quick cache validation.
func (c *RedisCache) GetPolicyVersion(ctx context.Context, tenantID string) (string, error) {
	key := fmt.Sprintf(keyPolicyVersion, tenantID)
	version, err := c.client.Get(ctx, c.key(key)).Result()
	if err != nil {
		if errors.Is(err, redis.Nil) {
			return "", nil // Cache miss
		}
		return "", fmt.Errorf("failed to get policy version: %w", err)
	}
	return version, nil
}

// ============================================================================
// Hierarchy Cache Operations
// ============================================================================

// GetSubordinates retrieves cached subordinates for a user.
// Returns nil (not error) on cache miss.
func (c *RedisCache) GetSubordinates(ctx context.Context, tenantID, userID string) ([]string, error) {
	start := time.Now()
	key := fmt.Sprintf(keyHierSubs, tenantID, userID)
	data, err := c.client.Get(ctx, c.key(key)).Bytes()
	if err != nil {
		if errors.Is(err, redis.Nil) {
			metrics.CacheOperationDuration.WithLabelValues("get_subordinates").Observe(time.Since(start).Seconds())
			metrics.CacheMisses.WithLabelValues("hierarchy").Inc()
			return nil, nil // Cache miss
		}
		return nil, fmt.Errorf("failed to get subordinates: %w", err)
	}

	var subs []string
	if err := json.Unmarshal(data, &subs); err != nil {
		return nil, fmt.Errorf("failed to unmarshal subordinates: %w", err)
	}

	metrics.CacheOperationDuration.WithLabelValues("get_subordinates").Observe(time.Since(start).Seconds())
	metrics.CacheHits.WithLabelValues("hierarchy").Inc()
	return subs, nil
}

// SetSubordinates caches subordinates for a user.
func (c *RedisCache) SetSubordinates(ctx context.Context, tenantID, userID string, subs []string, ttl time.Duration) error {
	start := time.Now()
	defer func() {
		metrics.CacheOperationDuration.WithLabelValues("set_subordinates").Observe(time.Since(start).Seconds())
	}()

	data, err := json.Marshal(subs)
	if err != nil {
		return fmt.Errorf("failed to marshal subordinates: %w", err)
	}

	key := fmt.Sprintf(keyHierSubs, tenantID, userID)
	if err := c.client.Set(ctx, c.key(key), data, ttl).Err(); err != nil {
		return fmt.Errorf("failed to set subordinates: %w", err)
	}
	return nil
}

// GetDirectReports retrieves cached direct reports for a user.
// Returns nil (not error) on cache miss.
func (c *RedisCache) GetDirectReports(ctx context.Context, tenantID, userID string) ([]string, error) {
	start := time.Now()
	key := fmt.Sprintf(keyHierDirect, tenantID, userID)
	data, err := c.client.Get(ctx, c.key(key)).Bytes()
	if err != nil {
		if errors.Is(err, redis.Nil) {
			metrics.CacheOperationDuration.WithLabelValues("get_direct_reports").Observe(time.Since(start).Seconds())
			metrics.CacheMisses.WithLabelValues("hierarchy").Inc()
			return nil, nil // Cache miss
		}
		return nil, fmt.Errorf("failed to get direct reports: %w", err)
	}

	var reports []string
	if err := json.Unmarshal(data, &reports); err != nil {
		return nil, fmt.Errorf("failed to unmarshal direct reports: %w", err)
	}

	metrics.CacheOperationDuration.WithLabelValues("get_direct_reports").Observe(time.Since(start).Seconds())
	metrics.CacheHits.WithLabelValues("hierarchy").Inc()
	return reports, nil
}

// SetDirectReports caches direct reports for a user.
func (c *RedisCache) SetDirectReports(ctx context.Context, tenantID, userID string, reports []string, ttl time.Duration) error {
	start := time.Now()
	defer func() {
		metrics.CacheOperationDuration.WithLabelValues("set_direct_reports").Observe(time.Since(start).Seconds())
	}()

	data, err := json.Marshal(reports)
	if err != nil {
		return fmt.Errorf("failed to marshal direct reports: %w", err)
	}

	key := fmt.Sprintf(keyHierDirect, tenantID, userID)
	if err := c.client.Set(ctx, c.key(key), data, ttl).Err(); err != nil {
		return fmt.Errorf("failed to set direct reports: %w", err)
	}
	return nil
}

// GetAncestors retrieves cached ancestors for a user.
// Returns nil (not error) on cache miss.
func (c *RedisCache) GetAncestors(ctx context.Context, tenantID, userID string) ([]string, error) {
	start := time.Now()
	key := fmt.Sprintf(keyHierAncestors, tenantID, userID)
	data, err := c.client.Get(ctx, c.key(key)).Bytes()
	if err != nil {
		if errors.Is(err, redis.Nil) {
			metrics.CacheOperationDuration.WithLabelValues("get_ancestors").Observe(time.Since(start).Seconds())
			metrics.CacheMisses.WithLabelValues("hierarchy").Inc()
			return nil, nil // Cache miss
		}
		return nil, fmt.Errorf("failed to get ancestors: %w", err)
	}

	var ancestors []string
	if err := json.Unmarshal(data, &ancestors); err != nil {
		return nil, fmt.Errorf("failed to unmarshal ancestors: %w", err)
	}

	metrics.CacheOperationDuration.WithLabelValues("get_ancestors").Observe(time.Since(start).Seconds())
	metrics.CacheHits.WithLabelValues("hierarchy").Inc()
	return ancestors, nil
}

// SetAncestors caches ancestors for a user.
func (c *RedisCache) SetAncestors(ctx context.Context, tenantID, userID string, ancestors []string, ttl time.Duration) error {
	start := time.Now()
	defer func() {
		metrics.CacheOperationDuration.WithLabelValues("set_ancestors").Observe(time.Since(start).Seconds())
	}()

	data, err := json.Marshal(ancestors)
	if err != nil {
		return fmt.Errorf("failed to marshal ancestors: %w", err)
	}

	key := fmt.Sprintf(keyHierAncestors, tenantID, userID)
	if err := c.client.Set(ctx, c.key(key), data, ttl).Err(); err != nil {
		return fmt.Errorf("failed to set ancestors: %w", err)
	}
	return nil
}

// InvalidateHierarchy removes all hierarchy cache entries for a tenant.
func (c *RedisCache) InvalidateHierarchy(ctx context.Context, tenantID string) error {
	pattern := c.key(fmt.Sprintf("hier:%s:*", tenantID))

	iter := c.client.Scan(ctx, 0, pattern, 0).Iterator()
	for iter.Next(ctx) {
		if err := c.client.Del(ctx, iter.Val()).Err(); err != nil {
			return fmt.Errorf("failed to delete hierarchy key %s: %w", iter.Val(), err)
		}
	}

	if err := iter.Err(); err != nil {
		return fmt.Errorf("failed to scan hierarchy keys: %w", err)
	}

	return nil
}

// InvalidateUserHierarchy removes hierarchy cache entries for a specific user.
func (c *RedisCache) InvalidateUserHierarchy(ctx context.Context, tenantID, userID string) error {
	keys := []string{
		c.key(fmt.Sprintf(keyHierSubs, tenantID, userID)),
		c.key(fmt.Sprintf(keyHierDirect, tenantID, userID)),
		c.key(fmt.Sprintf(keyHierAncestors, tenantID, userID)),
	}

	if err := c.client.Del(ctx, keys...).Err(); err != nil {
		return fmt.Errorf("failed to invalidate user hierarchy: %w", err)
	}
	return nil
}

// ============================================================================
// Schema Cache Operations
// ============================================================================

// GetSchema retrieves the cached compiled schema.
// Returns nil (not error) on cache miss.
func (c *RedisCache) GetSchema(ctx context.Context) (*CompiledSchema, error) {
	start := time.Now()
	data, err := c.client.Get(ctx, c.key(keySchemaCompiled)).Bytes()
	if err != nil {
		if errors.Is(err, redis.Nil) {
			metrics.CacheOperationDuration.WithLabelValues("get_schema").Observe(time.Since(start).Seconds())
			metrics.CacheMisses.WithLabelValues("schema").Inc()
			return nil, nil // Cache miss
		}
		return nil, fmt.Errorf("failed to get schema: %w", err)
	}

	var schema CompiledSchema
	if err := json.Unmarshal(data, &schema); err != nil {
		return nil, fmt.Errorf("failed to unmarshal schema: %w", err)
	}

	metrics.CacheOperationDuration.WithLabelValues("get_schema").Observe(time.Since(start).Seconds())
	metrics.CacheHits.WithLabelValues("schema").Inc()
	return &schema, nil
}

// SetSchema caches a compiled schema.
func (c *RedisCache) SetSchema(ctx context.Context, schema *CompiledSchema, ttl time.Duration) error {
	start := time.Now()
	defer func() {
		metrics.CacheOperationDuration.WithLabelValues("set_schema").Observe(time.Since(start).Seconds())
	}()

	if schema == nil {
		return fmt.Errorf("schema cannot be nil")
	}

	data, err := json.Marshal(schema)
	if err != nil {
		return fmt.Errorf("failed to marshal schema: %w", err)
	}

	if err := c.client.Set(ctx, c.key(keySchemaCompiled), data, ttl).Err(); err != nil {
		return fmt.Errorf("failed to set schema: %w", err)
	}
	return nil
}

// InvalidateSchema removes the schema from the cache.
func (c *RedisCache) InvalidateSchema(ctx context.Context) error {
	if err := c.client.Del(ctx, c.key(keySchemaCompiled)).Err(); err != nil {
		return fmt.Errorf("failed to invalidate schema: %w", err)
	}
	return nil
}

// ============================================================================
// Utility Methods
// ============================================================================

// InvalidateAll removes all keys matching the cache prefix.
// Use with caution in production.
func (c *RedisCache) InvalidateAll(ctx context.Context) error {
	pattern := c.prefix + "*"

	iter := c.client.Scan(ctx, 0, pattern, 0).Iterator()
	for iter.Next(ctx) {
		if err := c.client.Del(ctx, iter.Val()).Err(); err != nil {
			return fmt.Errorf("failed to delete key %s: %w", iter.Val(), err)
		}
	}

	if err := iter.Err(); err != nil {
		return fmt.Errorf("failed to scan keys: %w", err)
	}

	return nil
}

// GetClient returns the underlying Redis client for advanced operations.
func (c *RedisCache) GetClient() *redis.Client {
	return c.client
}

// Stats returns cache statistics.
type CacheStats struct {
	Connected bool   `json:"connected"`
	PoolStats string `json:"pool_stats,omitempty"`
}

// Stats returns basic cache statistics.
func (c *RedisCache) Stats(ctx context.Context) (*CacheStats, error) {
	stats := &CacheStats{
		Connected: c.connected,
	}

	if c.connected {
		poolStats := c.client.PoolStats()
		stats.PoolStats = fmt.Sprintf("hits=%d misses=%d timeouts=%d total=%d idle=%d stale=%d",
			poolStats.Hits, poolStats.Misses, poolStats.Timeouts,
			poolStats.TotalConns, poolStats.IdleConns, poolStats.StaleConns)
	}

	return stats, nil
}

// Ensure RedisCache implements CacheInterface.
var _ CacheInterface = (*RedisCache)(nil)
