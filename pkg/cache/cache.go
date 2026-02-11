// Package cache provides Redis caching for permissions and queries.
package cache

import (
	"context"
	"time"

	"github.com/redis/go-redis/v9"
)

// Cache provides caching operations using Redis.
type Cache struct {
	client *redis.Client
	prefix string
}

// NewCache creates a new cache with the given Redis client.
func NewCache(client *redis.Client, prefix string) *Cache {
	return &Cache{
		client: client,
		prefix: prefix,
	}
}

// Get retrieves a value from the cache.
func (c *Cache) Get(ctx context.Context, key string) (string, error) {
	return c.client.Get(ctx, c.prefix+key).Result()
}

// Set stores a value in the cache with the given TTL.
func (c *Cache) Set(ctx context.Context, key, value string, ttl time.Duration) error {
	return c.client.Set(ctx, c.prefix+key, value, ttl).Err()
}

// Delete removes a value from the cache.
func (c *Cache) Delete(ctx context.Context, key string) error {
	return c.client.Del(ctx, c.prefix+key).Err()
}

// InvalidatePattern invalidates all keys matching a pattern.
func (c *Cache) InvalidatePattern(ctx context.Context, pattern string) error {
	iter := c.client.Scan(ctx, 0, c.prefix+pattern, 0).Iterator()
	for iter.Next(ctx) {
		if err := c.client.Del(ctx, iter.Val()).Err(); err != nil {
			return err
		}
	}
	return iter.Err()
}

// GetPermissions retrieves cached permissions for a user.
func (c *Cache) GetPermissions(ctx context.Context, userID string) ([]byte, error) {
	return c.client.Get(ctx, c.prefix+"perms:"+userID).Bytes()
}

// SetPermissions caches permissions for a user.
func (c *Cache) SetPermissions(ctx context.Context, userID string, perms []byte, ttl time.Duration) error {
	return c.client.Set(ctx, c.prefix+"perms:"+userID, perms, ttl).Err()
}
