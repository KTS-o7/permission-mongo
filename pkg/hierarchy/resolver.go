// Package hierarchy provides organizational hierarchy management.
package hierarchy

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/permission-mongo/permission-mongo/pkg/auth"
	"github.com/permission-mongo/permission-mongo/pkg/cache"
	"github.com/permission-mongo/permission-mongo/pkg/config"
	"github.com/permission-mongo/permission-mongo/pkg/store"
	"go.mongodb.org/mongo-driver/bson"
)

// Collection name for hierarchy data.
const HierarchyCollection = "_pm_hierarchy"

// Common errors returned by the resolver.
var (
	ErrCircularReference = errors.New("circular reference detected in hierarchy")
	ErrUserNotFound      = errors.New("user not found")
	ErrStoreNotConnected = errors.New("store not connected")
	ErrInvalidConfig     = errors.New("invalid hierarchy configuration")
)

// HierarchyRecord represents a record in the _pm_hierarchy collection.
// This implements a transitive closure table for efficient hierarchy queries.
type HierarchyRecord struct {
	TenantID   string `bson:"tenant_id" json:"tenant_id"`
	UserID     string `bson:"user_id" json:"user_id"`
	AncestorID string `bson:"ancestor_id" json:"ancestor_id"`
	Depth      int    `bson:"depth" json:"depth"` // 1 = direct report, 2+ = indirect
}

// Resolver manages organizational hierarchies for multi-tenant access control.
// It stores hierarchy relationships in a transitive closure table for efficient queries.
type Resolver struct {
	store *store.MongoStore
	cache *cache.RedisCache
	ttl   time.Duration
}

// DefaultTTL is the default cache TTL for hierarchy data.
const DefaultTTL = 5 * time.Minute

// NewResolver creates a new hierarchy resolver.
func NewResolver(mongoStore *store.MongoStore, redisCache *cache.RedisCache, ttl time.Duration) *Resolver {
	if ttl <= 0 {
		ttl = DefaultTTL
	}
	return &Resolver{
		store: mongoStore,
		cache: redisCache,
		ttl:   ttl,
	}
}

// GetSubordinates returns all subordinates (direct + indirect) for a user.
// Results are cached in Redis for performance.
func (r *Resolver) GetSubordinates(ctx context.Context, tenantID, userID string) ([]string, error) {
	// Check cache first
	if r.cache != nil {
		cached, err := r.cache.GetSubordinates(ctx, tenantID, userID)
		if err != nil {
			return nil, fmt.Errorf("cache error: %w", err)
		}
		if cached != nil {
			return cached, nil
		}
	}

	// Cache miss - query MongoDB
	if !r.store.IsConnected() {
		return nil, ErrStoreNotConnected
	}

	// Find all records where this user is an ancestor (meaning the user_id is their subordinate)
	filter := bson.M{
		"tenant_id":   tenantID,
		"ancestor_id": userID,
	}

	results, err := r.store.Find(ctx, HierarchyCollection, filter, nil)
	if err != nil {
		if errors.Is(err, store.ErrNotConnected) {
			return nil, ErrStoreNotConnected
		}
		return nil, fmt.Errorf("failed to query subordinates: %w", err)
	}

	subordinates := make([]string, 0, len(results))
	for _, doc := range results {
		if uid, ok := doc["user_id"].(string); ok {
			subordinates = append(subordinates, uid)
		}
	}

	// Cache the result
	if r.cache != nil {
		if err := r.cache.SetSubordinates(ctx, tenantID, userID, subordinates, r.ttl); err != nil {
			// Log but don't fail - cache is not critical
			_ = err
		}
	}

	return subordinates, nil
}

// GetDirectReports returns only direct reports for a user (depth = 1).
func (r *Resolver) GetDirectReports(ctx context.Context, tenantID, userID string) ([]string, error) {
	// Check cache first
	if r.cache != nil {
		cached, err := r.cache.GetDirectReports(ctx, tenantID, userID)
		if err != nil {
			return nil, fmt.Errorf("cache error: %w", err)
		}
		if cached != nil {
			return cached, nil
		}
	}

	// Cache miss - query MongoDB
	if !r.store.IsConnected() {
		return nil, ErrStoreNotConnected
	}

	// Find all records where this user is an ancestor with depth = 1
	filter := bson.M{
		"tenant_id":   tenantID,
		"ancestor_id": userID,
		"depth":       1,
	}

	results, err := r.store.Find(ctx, HierarchyCollection, filter, nil)
	if err != nil {
		if errors.Is(err, store.ErrNotConnected) {
			return nil, ErrStoreNotConnected
		}
		return nil, fmt.Errorf("failed to query direct reports: %w", err)
	}

	directReports := make([]string, 0, len(results))
	for _, doc := range results {
		if uid, ok := doc["user_id"].(string); ok {
			directReports = append(directReports, uid)
		}
	}

	// Cache the result
	if r.cache != nil {
		if err := r.cache.SetDirectReports(ctx, tenantID, userID, directReports, r.ttl); err != nil {
			_ = err
		}
	}

	return directReports, nil
}

// GetAncestors returns all managers above the user (sorted by depth, closest first).
func (r *Resolver) GetAncestors(ctx context.Context, tenantID, userID string) ([]string, error) {
	// Check cache first
	if r.cache != nil {
		cached, err := r.cache.GetAncestors(ctx, tenantID, userID)
		if err != nil {
			return nil, fmt.Errorf("cache error: %w", err)
		}
		if cached != nil {
			return cached, nil
		}
	}

	// Cache miss - query MongoDB
	if !r.store.IsConnected() {
		return nil, ErrStoreNotConnected
	}

	// Find all records for this user (their ancestors)
	filter := bson.M{
		"tenant_id": tenantID,
		"user_id":   userID,
	}

	// Sort by depth to get closest ancestors first
	opts := &store.FindOptions{
		Sort: bson.D{{Key: "depth", Value: 1}},
	}

	results, err := r.store.Find(ctx, HierarchyCollection, filter, opts)
	if err != nil {
		if errors.Is(err, store.ErrNotConnected) {
			return nil, ErrStoreNotConnected
		}
		return nil, fmt.Errorf("failed to query ancestors: %w", err)
	}

	ancestors := make([]string, 0, len(results))
	for _, doc := range results {
		if ancestorID, ok := doc["ancestor_id"].(string); ok {
			ancestors = append(ancestors, ancestorID)
		}
	}

	// Cache the result
	if r.cache != nil {
		if err := r.cache.SetAncestors(ctx, tenantID, userID, ancestors, r.ttl); err != nil {
			_ = err
		}
	}

	return ancestors, nil
}

// SyncUser updates hierarchy for a single user.
// It removes all existing records for the user and rebuilds them by walking up the manager chain.
func (r *Resolver) SyncUser(ctx context.Context, tenantID, userID, managerID string) error {
	if !r.store.IsConnected() {
		return ErrStoreNotConnected
	}

	// Step 1: Remove all existing records where user_id = userID
	deleteFilter := bson.M{
		"tenant_id": tenantID,
		"user_id":   userID,
	}

	if _, err := r.store.DeleteMany(ctx, HierarchyCollection, deleteFilter); err != nil {
		return fmt.Errorf("failed to delete existing hierarchy records: %w", err)
	}

	// Step 2: If no manager, we're done
	if managerID == "" {
		// Invalidate cache for this user and potentially affected managers
		if r.cache != nil {
			_ = r.cache.InvalidateUserHierarchy(ctx, tenantID, userID)
		}
		return nil
	}

	// Step 3: Walk up the manager chain, creating records
	// Use a map to detect circular references
	visited := make(map[string]bool)
	visited[userID] = true // Mark self as visited to prevent self-reference

	currentManagerID := managerID
	depth := 1

	// Collect affected users for cache invalidation
	affectedUsers := []string{userID}

	// Records to insert
	records := make([]map[string]interface{}, 0)

	for currentManagerID != "" {
		// Check for circular reference
		if visited[currentManagerID] {
			return ErrCircularReference
		}
		visited[currentManagerID] = true
		affectedUsers = append(affectedUsers, currentManagerID)

		// Create record
		record := map[string]interface{}{
			"tenant_id":   tenantID,
			"user_id":     userID,
			"ancestor_id": currentManagerID,
			"depth":       depth,
		}
		records = append(records, record)

		// Get the manager's manager by looking up existing hierarchy
		// Find the direct manager of currentManagerID (depth = 1)
		nextManagerFilter := bson.M{
			"tenant_id": tenantID,
			"user_id":   currentManagerID,
			"depth":     1,
		}

		result, err := r.store.FindOne(ctx, HierarchyCollection, nextManagerFilter)
		if err != nil {
			if errors.Is(err, store.ErrNotFound) {
				// No more managers in chain
				break
			}
			return fmt.Errorf("failed to find next manager: %w", err)
		}

		nextManager, ok := result["ancestor_id"].(string)
		if !ok || nextManager == "" {
			break
		}

		currentManagerID = nextManager
		depth++

		// Safety limit to prevent infinite loops
		if depth > 100 {
			return ErrCircularReference
		}
	}

	// Step 4: Insert all records
	if len(records) > 0 {
		if _, err := r.store.CreateMany(ctx, HierarchyCollection, records); err != nil {
			return fmt.Errorf("failed to create hierarchy records: %w", err)
		}
	}

	// Step 5: Invalidate cache for affected users
	if r.cache != nil {
		for _, uid := range affectedUsers {
			_ = r.cache.InvalidateUserHierarchy(ctx, tenantID, uid)
		}
	}

	return nil
}

// SyncAll rebuilds the entire hierarchy from the users collection.
// This is an expensive operation and should be used sparingly.
func (r *Resolver) SyncAll(ctx context.Context, tenantID string, userCollection string, hierarchyConfig *config.HierarchyConfig) error {
	if !r.store.IsConnected() {
		return ErrStoreNotConnected
	}

	if hierarchyConfig == nil || hierarchyConfig.UserIDField == "" || hierarchyConfig.ManagerField == "" {
		return ErrInvalidConfig
	}

	// Step 1: Clear all existing hierarchy records for this tenant
	deleteFilter := bson.M{
		"tenant_id": tenantID,
	}

	if _, err := r.store.DeleteMany(ctx, HierarchyCollection, deleteFilter); err != nil {
		return fmt.Errorf("failed to clear hierarchy: %w", err)
	}

	// Step 2: Fetch all users with their manager relationships
	userFilter := bson.M{}
	// If there's a tenant field in the user collection, filter by it
	// This assumes the user collection has a tenant_id field
	userFilter["tenant_id"] = tenantID

	users, err := r.store.Find(ctx, userCollection, userFilter, nil)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		return fmt.Errorf("failed to fetch users: %w", err)
	}

	// Build a map of user -> manager for quick lookup
	userManagerMap := make(map[string]string)
	for _, user := range users {
		userID, ok := user[hierarchyConfig.UserIDField].(string)
		if !ok {
			continue
		}

		managerID, _ := user[hierarchyConfig.ManagerField].(string)
		userManagerMap[userID] = managerID
	}

	// Step 3: For each user, build their complete ancestor chain
	allRecords := make([]map[string]interface{}, 0)

	for userID, directManagerID := range userManagerMap {
		if directManagerID == "" {
			continue // No manager, no hierarchy records
		}

		// Walk up the manager chain
		visited := make(map[string]bool)
		visited[userID] = true
		currentManagerID := directManagerID
		depth := 1

		for currentManagerID != "" {
			// Check for circular reference
			if visited[currentManagerID] {
				// Skip this user - circular reference detected
				break
			}
			visited[currentManagerID] = true

			// Create record
			record := map[string]interface{}{
				"tenant_id":   tenantID,
				"user_id":     userID,
				"ancestor_id": currentManagerID,
				"depth":       depth,
			}
			allRecords = append(allRecords, record)

			// Get next manager
			nextManager := userManagerMap[currentManagerID]
			currentManagerID = nextManager
			depth++

			// Safety limit
			if depth > 100 {
				break
			}
		}
	}

	// Step 4: Bulk insert all records
	if len(allRecords) > 0 {
		// Insert in batches to avoid overwhelming MongoDB
		batchSize := 1000
		for i := 0; i < len(allRecords); i += batchSize {
			end := i + batchSize
			if end > len(allRecords) {
				end = len(allRecords)
			}
			batch := allRecords[i:end]

			if _, err := r.store.CreateMany(ctx, HierarchyCollection, batch); err != nil {
				return fmt.Errorf("failed to insert hierarchy batch: %w", err)
			}
		}
	}

	// Step 5: Invalidate all hierarchy cache for this tenant
	if r.cache != nil {
		_ = r.cache.InvalidateHierarchy(ctx, tenantID)
	}

	return nil
}

// DeleteUser removes a user from hierarchy.
// This removes all records where the user appears (either as user_id or ancestor_id).
func (r *Resolver) DeleteUser(ctx context.Context, tenantID, userID string) error {
	if !r.store.IsConnected() {
		return ErrStoreNotConnected
	}

	// Collect affected users before deleting for cache invalidation
	affectedUsers := []string{userID}

	// Find all users who have this user as an ancestor (their cache needs invalidation)
	subordinateFilter := bson.M{
		"tenant_id":   tenantID,
		"ancestor_id": userID,
	}
	subordinates, err := r.store.Find(ctx, HierarchyCollection, subordinateFilter, nil)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		return fmt.Errorf("failed to find subordinates: %w", err)
	}
	for _, doc := range subordinates {
		if uid, ok := doc["user_id"].(string); ok {
			affectedUsers = append(affectedUsers, uid)
		}
	}

	// Find all ancestors of this user (their cache needs invalidation)
	ancestorFilter := bson.M{
		"tenant_id": tenantID,
		"user_id":   userID,
	}
	ancestorDocs, err := r.store.Find(ctx, HierarchyCollection, ancestorFilter, nil)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		return fmt.Errorf("failed to find ancestors: %w", err)
	}
	for _, doc := range ancestorDocs {
		if aid, ok := doc["ancestor_id"].(string); ok {
			affectedUsers = append(affectedUsers, aid)
		}
	}

	// Delete all records where user_id = userID (user's ancestors)
	if _, err := r.store.DeleteMany(ctx, HierarchyCollection, ancestorFilter); err != nil {
		return fmt.Errorf("failed to delete user's ancestor records: %w", err)
	}

	// Delete all records where ancestor_id = userID (user's subordinates' reference to this user)
	if _, err := r.store.DeleteMany(ctx, HierarchyCollection, subordinateFilter); err != nil {
		return fmt.Errorf("failed to delete subordinate records: %w", err)
	}

	// Invalidate cache for all affected users
	if r.cache != nil {
		for _, uid := range affectedUsers {
			_ = r.cache.InvalidateUserHierarchy(ctx, tenantID, uid)
		}
	}

	return nil
}

// PopulateAuthContext fills in Subordinates, DirectReports, Ancestors on AuthContext.
func (r *Resolver) PopulateAuthContext(ctx context.Context, authCtx *auth.AuthContext) error {
	if authCtx == nil {
		return nil
	}

	if authCtx.TenantID == "" || authCtx.UserID == "" {
		return nil
	}

	// Fetch subordinates
	subordinates, err := r.GetSubordinates(ctx, authCtx.TenantID, authCtx.UserID)
	if err != nil {
		return fmt.Errorf("failed to get subordinates: %w", err)
	}

	// Fetch direct reports
	directReports, err := r.GetDirectReports(ctx, authCtx.TenantID, authCtx.UserID)
	if err != nil {
		return fmt.Errorf("failed to get direct reports: %w", err)
	}

	// Fetch ancestors
	ancestors, err := r.GetAncestors(ctx, authCtx.TenantID, authCtx.UserID)
	if err != nil {
		return fmt.Errorf("failed to get ancestors: %w", err)
	}

	// Set the hierarchy data
	authCtx.SetHierarchy(subordinates, directReports, ancestors)

	return nil
}

// EnsureIndexes creates the necessary indexes for efficient hierarchy queries.
func (r *Resolver) EnsureIndexes(ctx context.Context) error {
	if !r.store.IsConnected() {
		return ErrStoreNotConnected
	}

	indexes := []store.IndexConfig{
		{
			Fields: []string{"tenant_id", "user_id"},
			Order:  []int{1, 1},
			Name:   "tenant_user_idx",
		},
		{
			Fields: []string{"tenant_id", "ancestor_id"},
			Order:  []int{1, 1},
			Name:   "tenant_ancestor_idx",
		},
		{
			Fields: []string{"tenant_id", "ancestor_id", "depth"},
			Order:  []int{1, 1, 1},
			Name:   "tenant_ancestor_depth_idx",
		},
		{
			Fields: []string{"tenant_id", "user_id", "depth"},
			Order:  []int{1, 1, 1},
			Unique: true,
			Name:   "tenant_user_depth_unique_idx",
		},
	}

	if err := r.store.EnsureIndexes(ctx, HierarchyCollection, indexes); err != nil {
		return fmt.Errorf("failed to create hierarchy indexes: %w", err)
	}

	return nil
}

// GetDirectManager returns the direct manager (depth=1 ancestor) for a user.
func (r *Resolver) GetDirectManager(ctx context.Context, tenantID, userID string) (string, error) {
	ancestors, err := r.GetAncestors(ctx, tenantID, userID)
	if err != nil {
		return "", err
	}

	if len(ancestors) == 0 {
		return "", nil
	}

	// Ancestors are sorted by depth, so first one is the direct manager
	return ancestors[0], nil
}

// IsSubordinate checks if targetUserID is a subordinate of managerUserID.
func (r *Resolver) IsSubordinate(ctx context.Context, tenantID, managerUserID, targetUserID string) (bool, error) {
	subordinates, err := r.GetSubordinates(ctx, tenantID, managerUserID)
	if err != nil {
		return false, err
	}

	for _, sub := range subordinates {
		if sub == targetUserID {
			return true, nil
		}
	}

	return false, nil
}

// IsDirectReport checks if targetUserID is a direct report of managerUserID.
func (r *Resolver) IsDirectReport(ctx context.Context, tenantID, managerUserID, targetUserID string) (bool, error) {
	directReports, err := r.GetDirectReports(ctx, tenantID, managerUserID)
	if err != nil {
		return false, err
	}

	for _, dr := range directReports {
		if dr == targetUserID {
			return true, nil
		}
	}

	return false, nil
}

// IsAncestor checks if targetUserID is an ancestor (manager/manager's manager/etc.) of userID.
func (r *Resolver) IsAncestor(ctx context.Context, tenantID, userID, targetUserID string) (bool, error) {
	ancestors, err := r.GetAncestors(ctx, tenantID, userID)
	if err != nil {
		return false, err
	}

	for _, anc := range ancestors {
		if anc == targetUserID {
			return true, nil
		}
	}

	return false, nil
}

// GetSubordinateCount returns the count of all subordinates for a user.
func (r *Resolver) GetSubordinateCount(ctx context.Context, tenantID, userID string) (int64, error) {
	if !r.store.IsConnected() {
		return 0, ErrStoreNotConnected
	}

	filter := bson.M{
		"tenant_id":   tenantID,
		"ancestor_id": userID,
	}

	return r.store.Count(ctx, HierarchyCollection, filter)
}

// GetDirectReportCount returns the count of direct reports for a user.
func (r *Resolver) GetDirectReportCount(ctx context.Context, tenantID, userID string) (int64, error) {
	if !r.store.IsConnected() {
		return 0, ErrStoreNotConnected
	}

	filter := bson.M{
		"tenant_id":   tenantID,
		"ancestor_id": userID,
		"depth":       1,
	}

	return r.store.Count(ctx, HierarchyCollection, filter)
}
