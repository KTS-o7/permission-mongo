// Package version provides document versioning functionality.
package version

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"sort"
	"strings"
	"time"

	"github.com/permission-mongo/permission-mongo/pkg/config"
	"github.com/permission-mongo/permission-mongo/pkg/store"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

const (
	// VersionsCollection is the name of the collection storing all versions.
	VersionsCollection = "_pm_versions"

	// ModeFull stores complete document snapshots.
	ModeFull = "full"
	// ModeDiff stores only the changes between versions.
	ModeDiff = "diff"

	// OpSet represents a field set/change operation.
	OpSet = "set"
	// OpUnset represents a field removal operation.
	OpUnset = "unset"
)

// Common errors returned by the version manager.
var (
	ErrVersionNotFound    = errors.New("version not found")
	ErrNoVersions         = errors.New("no versions found for document")
	ErrInvalidVersion     = errors.New("invalid version number")
	ErrStoreNotConnected  = errors.New("store not connected")
	ErrMissingBaseVersion = errors.New("missing base version (version 1 must be full mode)")
	ErrInvalidMode        = errors.New("invalid versioning mode")
	ErrDocumentMissing    = errors.New("document is required for versioning")
	ErrCollectionMissing  = errors.New("collection name is required")
	ErrDocIDMissing       = errors.New("document ID is required")
)

// Manager handles document versioning operations.
type Manager struct {
	store *store.MongoStore
}

// NewManager creates a new version manager.
func NewManager(st *store.MongoStore) *Manager {
	return &Manager{
		store: st,
	}
}

// SaveVersionOpts contains options for saving a version.
type SaveVersionOpts struct {
	Collection   string                 // Target collection name
	DocID        string                 // Document ID
	TenantID     string                 // Tenant ID for multi-tenancy
	Document     map[string]interface{} // Current document (before update)
	UpdatedBy    string                 // User who made the change
	Mode         string                 // "full" or "diff"
	NewDocument  map[string]interface{} // For diff mode - the new document
	ChangeReason string                 // Optional reason for the change
}

// VersionInfo provides summary information about a version.
type VersionInfo struct {
	Version      int       `json:"version" bson:"version"`
	UpdatedBy    string    `json:"updated_by" bson:"updated_by"`
	UpdatedAt    time.Time `json:"updated_at" bson:"updated_at"`
	ChangeReason string    `json:"change_reason,omitempty" bson:"change_reason,omitempty"`
}

// VersionDocument represents a stored version record.
type VersionDocument struct {
	ID           primitive.ObjectID     `json:"_id" bson:"_id"`
	Collection   string                 `json:"collection" bson:"collection"`
	DocID        string                 `json:"doc_id" bson:"doc_id"`
	Version      int                    `json:"version" bson:"version"`
	Mode         string                 `json:"mode" bson:"mode"`
	Data         map[string]interface{} `json:"data,omitempty" bson:"data,omitempty"`
	Changes      []FieldChange          `json:"changes,omitempty" bson:"changes,omitempty"`
	TenantID     string                 `json:"tenant_id,omitempty" bson:"tenant_id,omitempty"`
	UpdatedBy    string                 `json:"updated_by" bson:"updated_by"`
	UpdatedAt    time.Time              `json:"updated_at" bson:"updated_at"`
	ChangeReason string                 `json:"change_reason,omitempty" bson:"change_reason,omitempty"`
}

// FieldChange represents a single field change in diff mode.
type FieldChange struct {
	Field string      `json:"field" bson:"field"`
	Op    string      `json:"op" bson:"op"` // set, unset
	From  interface{} `json:"from,omitempty" bson:"from,omitempty"`
	To    interface{} `json:"to,omitempty" bson:"to,omitempty"`
}

// SaveVersion saves a version snapshot before an update.
func (m *Manager) SaveVersion(ctx context.Context, opts *SaveVersionOpts) error {
	if err := m.validateSaveOpts(opts); err != nil {
		return err
	}

	if !m.store.IsConnected() {
		return ErrStoreNotConnected
	}

	// Get the next version number
	nextVersion, err := m.getNextVersion(ctx, opts.Collection, opts.DocID)
	if err != nil {
		return fmt.Errorf("failed to get next version: %w", err)
	}

	// Build the version document
	versionDoc := map[string]interface{}{
		"_id":        primitive.NewObjectID(),
		"collection": opts.Collection,
		"doc_id":     opts.DocID,
		"version":    nextVersion,
		"mode":       opts.Mode,
		"updated_by": opts.UpdatedBy,
		"updated_at": time.Now().UTC(),
	}

	if opts.TenantID != "" {
		versionDoc["tenant_id"] = opts.TenantID
	}

	if opts.ChangeReason != "" {
		versionDoc["change_reason"] = opts.ChangeReason
	}

	// Handle based on mode
	switch opts.Mode {
	case ModeFull:
		versionDoc["data"] = opts.Document
	case ModeDiff:
		// First version must always be full
		if nextVersion == 1 {
			versionDoc["mode"] = ModeFull
			versionDoc["data"] = opts.Document
		} else {
			changes := CalculateDiff(opts.Document, opts.NewDocument)
			versionDoc["changes"] = changes
		}
	default:
		return ErrInvalidMode
	}

	// Insert the version document directly to avoid automatic timestamps
	coll := m.store.Collection(VersionsCollection)
	if coll == nil {
		return ErrStoreNotConnected
	}

	_, err = coll.InsertOne(ctx, versionDoc)
	if err != nil {
		return fmt.Errorf("failed to save version: %w", err)
	}

	return nil
}

// GetVersions lists all versions for a document.
func (m *Manager) GetVersions(ctx context.Context, collection, docID string) ([]*VersionInfo, error) {
	if collection == "" {
		return nil, ErrCollectionMissing
	}
	if docID == "" {
		return nil, ErrDocIDMissing
	}
	if !m.store.IsConnected() {
		return nil, ErrStoreNotConnected
	}

	filter := bson.M{
		"collection": collection,
		"doc_id":     docID,
	}

	results, err := m.store.Find(ctx, VersionsCollection, filter, &store.FindOptions{
		Sort: bson.D{{Key: "version", Value: 1}},
	})
	if err != nil {
		return nil, fmt.Errorf("failed to get versions: %w", err)
	}

	versions := make([]*VersionInfo, 0, len(results))
	for _, doc := range results {
		info := &VersionInfo{}

		if v, ok := doc["version"].(int32); ok {
			info.Version = int(v)
		} else if v, ok := doc["version"].(int64); ok {
			info.Version = int(v)
		} else if v, ok := doc["version"].(int); ok {
			info.Version = v
		}

		if v, ok := doc["updated_by"].(string); ok {
			info.UpdatedBy = v
		}

		if v, ok := doc["updated_at"].(primitive.DateTime); ok {
			info.UpdatedAt = v.Time()
		} else if v, ok := doc["updated_at"].(time.Time); ok {
			info.UpdatedAt = v
		}

		if v, ok := doc["change_reason"].(string); ok {
			info.ChangeReason = v
		}

		versions = append(versions, info)
	}

	return versions, nil
}

// GetVersion retrieves a specific version.
func (m *Manager) GetVersion(ctx context.Context, collection, docID string, version int) (*VersionDocument, error) {
	if collection == "" {
		return nil, ErrCollectionMissing
	}
	if docID == "" {
		return nil, ErrDocIDMissing
	}
	if version < 1 {
		return nil, ErrInvalidVersion
	}
	if !m.store.IsConnected() {
		return nil, ErrStoreNotConnected
	}

	filter := bson.M{
		"collection": collection,
		"doc_id":     docID,
		"version":    version,
	}

	result, err := m.store.FindOne(ctx, VersionsCollection, filter)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return nil, ErrVersionNotFound
		}
		return nil, fmt.Errorf("failed to get version: %w", err)
	}

	return m.docToVersionDocument(result)
}

// GetVersionData reconstructs document at a specific version.
func (m *Manager) GetVersionData(ctx context.Context, collection, docID string, version int) (map[string]interface{}, error) {
	if collection == "" {
		return nil, ErrCollectionMissing
	}
	if docID == "" {
		return nil, ErrDocIDMissing
	}
	if version < 1 {
		return nil, ErrInvalidVersion
	}
	if !m.store.IsConnected() {
		return nil, ErrStoreNotConnected
	}

	// Get the target version first to check its mode
	targetVersion, err := m.GetVersion(ctx, collection, docID, version)
	if err != nil {
		return nil, err
	}

	// If it's full mode, return the data directly
	if targetVersion.Mode == ModeFull {
		return targetVersion.Data, nil
	}

	// For diff mode, we need to reconstruct from version 1
	// Get all versions up to and including the target version
	filter := bson.M{
		"collection": collection,
		"doc_id":     docID,
		"version":    bson.M{"$lte": version},
	}

	results, err := m.store.Find(ctx, VersionsCollection, filter, &store.FindOptions{
		Sort: bson.D{{Key: "version", Value: 1}},
	})
	if err != nil {
		return nil, fmt.Errorf("failed to get versions: %w", err)
	}

	if len(results) == 0 {
		return nil, ErrNoVersions
	}

	// Convert to version documents
	versions := make([]*VersionDocument, 0, len(results))
	for _, doc := range results {
		vd, err := m.docToVersionDocument(doc)
		if err != nil {
			return nil, err
		}
		versions = append(versions, vd)
	}

	// First version must be full mode
	if versions[0].Mode != ModeFull || versions[0].Data == nil {
		return nil, ErrMissingBaseVersion
	}

	// Start with base document (deep copy)
	data := deepCopyMap(versions[0].Data)

	// Apply diffs in order
	for i := 1; i < len(versions); i++ {
		v := versions[i]
		if v.Mode == ModeFull {
			// If we encounter another full version, use it as new base
			data = deepCopyMap(v.Data)
		} else {
			// Apply diff changes
			applyChanges(data, v.Changes)
		}
	}

	return data, nil
}

// DiffVersions compares two versions and returns the changes between them.
func (m *Manager) DiffVersions(ctx context.Context, collection, docID string, v1, v2 int) ([]FieldChange, error) {
	if collection == "" {
		return nil, ErrCollectionMissing
	}
	if docID == "" {
		return nil, ErrDocIDMissing
	}
	if v1 < 1 || v2 < 1 {
		return nil, ErrInvalidVersion
	}
	if !m.store.IsConnected() {
		return nil, ErrStoreNotConnected
	}

	// Get data for both versions
	data1, err := m.GetVersionData(ctx, collection, docID, v1)
	if err != nil {
		return nil, fmt.Errorf("failed to get version %d: %w", v1, err)
	}

	data2, err := m.GetVersionData(ctx, collection, docID, v2)
	if err != nil {
		return nil, fmt.Errorf("failed to get version %d: %w", v2, err)
	}

	return CalculateDiff(data1, data2), nil
}

// GetDataForRestore gets document data for restoring to a version.
func (m *Manager) GetDataForRestore(ctx context.Context, collection, docID string, version int) (map[string]interface{}, error) {
	return m.GetVersionData(ctx, collection, docID, version)
}

// CleanupVersions removes old versions based on retention policy.
func (m *Manager) CleanupVersions(ctx context.Context, collection string, cfg *config.CollectionVersioningConfig) error {
	if collection == "" {
		return ErrCollectionMissing
	}
	if !m.store.IsConnected() {
		return ErrStoreNotConnected
	}
	if cfg == nil {
		return nil // Nothing to clean up without config
	}

	// Get all unique doc_ids in this collection
	pipeline := []bson.M{
		{"$match": bson.M{"collection": collection}},
		{"$group": bson.M{"_id": "$doc_id"}},
	}

	docIDs, err := m.store.Aggregate(ctx, VersionsCollection, pipeline)
	if err != nil {
		return fmt.Errorf("failed to get document IDs: %w", err)
	}

	for _, doc := range docIDs {
		docID, ok := doc["_id"].(string)
		if !ok {
			continue
		}

		if err := m.cleanupDocumentVersions(ctx, collection, docID, cfg); err != nil {
			return fmt.Errorf("failed to cleanup versions for %s/%s: %w", collection, docID, err)
		}
	}

	return nil
}

// cleanupDocumentVersions cleans up versions for a single document.
func (m *Manager) cleanupDocumentVersions(ctx context.Context, collection, docID string, cfg *config.CollectionVersioningConfig) error {
	// Get all versions for this document
	filter := bson.M{
		"collection": collection,
		"doc_id":     docID,
	}

	results, err := m.store.Find(ctx, VersionsCollection, filter, &store.FindOptions{
		Sort: bson.D{{Key: "version", Value: -1}}, // Newest first
	})
	if err != nil {
		return err
	}

	if len(results) == 0 {
		return nil
	}

	var idsToDelete []interface{}
	now := time.Now().UTC()

	for i, doc := range results {
		// Never delete version 1 (base version)
		version := getVersionNumber(doc)
		if version == 1 {
			continue
		}

		shouldDelete := false

		// Check max_versions limit
		if cfg.MaxVersions > 0 && i >= cfg.MaxVersions {
			shouldDelete = true
		}

		// Check retention_days
		if cfg.RetentionDays > 0 {
			updatedAt := getUpdatedAt(doc)
			if !updatedAt.IsZero() {
				age := now.Sub(updatedAt)
				if age > time.Duration(cfg.RetentionDays)*24*time.Hour {
					shouldDelete = true
				}
			}
		}

		if shouldDelete {
			if id, ok := doc["_id"]; ok {
				idsToDelete = append(idsToDelete, id)
			}
		}
	}

	if len(idsToDelete) > 0 {
		deleteFilter := bson.M{"_id": bson.M{"$in": idsToDelete}}
		_, err := m.store.DeleteMany(ctx, VersionsCollection, deleteFilter)
		if err != nil {
			return err
		}
	}

	return nil
}

// EnsureIndexes creates required indexes on _pm_versions.
func (m *Manager) EnsureIndexes(ctx context.Context) error {
	if !m.store.IsConnected() {
		return ErrStoreNotConnected
	}

	indexes := []store.IndexConfig{
		{
			Fields: []string{"collection", "doc_id", "version"},
			Order:  []int{1, 1, 1},
			Unique: true,
			Name:   "collection_doc_id_version_unique",
		},
		{
			Fields: []string{"collection", "doc_id"},
			Order:  []int{1, 1},
			Name:   "collection_doc_id",
		},
		{
			Fields: []string{"tenant_id"},
			Order:  []int{1},
			Sparse: true,
			Name:   "tenant_id_sparse",
		},
		{
			Fields: []string{"updated_at"},
			Order:  []int{1},
			Name:   "updated_at",
		},
	}

	return m.store.EnsureIndexes(ctx, VersionsCollection, indexes)
}

// validateSaveOpts validates SaveVersionOpts.
func (m *Manager) validateSaveOpts(opts *SaveVersionOpts) error {
	if opts == nil {
		return errors.New("options cannot be nil")
	}
	if opts.Collection == "" {
		return ErrCollectionMissing
	}
	if opts.DocID == "" {
		return ErrDocIDMissing
	}
	if opts.Document == nil {
		return ErrDocumentMissing
	}
	if opts.Mode != ModeFull && opts.Mode != ModeDiff {
		return ErrInvalidMode
	}
	if opts.Mode == ModeDiff && opts.NewDocument == nil {
		// For diff mode after version 1, we need the new document
		// But this will be checked later when we know the version number
	}
	return nil
}

// getNextVersion returns the next version number for a document.
func (m *Manager) getNextVersion(ctx context.Context, collection, docID string) (int, error) {
	filter := bson.M{
		"collection": collection,
		"doc_id":     docID,
	}

	results, err := m.store.Find(ctx, VersionsCollection, filter, &store.FindOptions{
		Sort:  bson.D{{Key: "version", Value: -1}},
		Limit: 1,
	})
	if err != nil {
		return 0, err
	}

	if len(results) == 0 {
		return 1, nil
	}

	lastVersion := getVersionNumber(results[0])
	return lastVersion + 1, nil
}

// docToVersionDocument converts a raw document to VersionDocument.
func (m *Manager) docToVersionDocument(doc map[string]interface{}) (*VersionDocument, error) {
	vd := &VersionDocument{}

	if id, ok := doc["_id"].(primitive.ObjectID); ok {
		vd.ID = id
	} else if idStr, ok := doc["_id"].(string); ok {
		oid, err := primitive.ObjectIDFromHex(idStr)
		if err == nil {
			vd.ID = oid
		}
	}

	if v, ok := doc["collection"].(string); ok {
		vd.Collection = v
	}

	if v, ok := doc["doc_id"].(string); ok {
		vd.DocID = v
	}

	vd.Version = getVersionNumber(doc)

	if v, ok := doc["mode"].(string); ok {
		vd.Mode = v
	}

	if v, ok := doc["data"].(map[string]interface{}); ok {
		vd.Data = v
	}

	if changes, ok := doc["changes"].(primitive.A); ok {
		vd.Changes = make([]FieldChange, 0, len(changes))
		for _, c := range changes {
			if changeMap, ok := c.(map[string]interface{}); ok {
				fc := FieldChange{}
				if f, ok := changeMap["field"].(string); ok {
					fc.Field = f
				}
				if op, ok := changeMap["op"].(string); ok {
					fc.Op = op
				}
				fc.From = changeMap["from"]
				fc.To = changeMap["to"]
				vd.Changes = append(vd.Changes, fc)
			}
		}
	} else if changes, ok := doc["changes"].([]interface{}); ok {
		vd.Changes = make([]FieldChange, 0, len(changes))
		for _, c := range changes {
			if changeMap, ok := c.(map[string]interface{}); ok {
				fc := FieldChange{}
				if f, ok := changeMap["field"].(string); ok {
					fc.Field = f
				}
				if op, ok := changeMap["op"].(string); ok {
					fc.Op = op
				}
				fc.From = changeMap["from"]
				fc.To = changeMap["to"]
				vd.Changes = append(vd.Changes, fc)
			}
		}
	}

	if v, ok := doc["tenant_id"].(string); ok {
		vd.TenantID = v
	}

	if v, ok := doc["updated_by"].(string); ok {
		vd.UpdatedBy = v
	}

	vd.UpdatedAt = getUpdatedAt(doc)

	if v, ok := doc["change_reason"].(string); ok {
		vd.ChangeReason = v
	}

	return vd, nil
}

// CalculateDiff calculates the changes between two documents.
func CalculateDiff(old, new map[string]interface{}) []FieldChange {
	changes := make([]FieldChange, 0)
	calculateDiffRecursive("", old, new, &changes)

	// Sort changes by field name for consistent ordering
	sort.Slice(changes, func(i, j int) bool {
		return changes[i].Field < changes[j].Field
	})

	return changes
}

// calculateDiffRecursive recursively calculates diffs with dot notation for nested fields.
func calculateDiffRecursive(prefix string, old, new map[string]interface{}, changes *[]FieldChange) {
	// Track all keys from both maps
	allKeys := make(map[string]bool)
	for k := range old {
		allKeys[k] = true
	}
	for k := range new {
		allKeys[k] = true
	}

	for key := range allKeys {
		fieldPath := key
		if prefix != "" {
			fieldPath = prefix + "." + key
		}

		oldVal, oldExists := old[key]
		newVal, newExists := new[key]

		if !oldExists {
			// Field was added
			*changes = append(*changes, FieldChange{
				Field: fieldPath,
				Op:    OpSet,
				From:  nil,
				To:    newVal,
			})
		} else if !newExists {
			// Field was removed
			*changes = append(*changes, FieldChange{
				Field: fieldPath,
				Op:    OpUnset,
				From:  oldVal,
				To:    nil,
			})
		} else if !deepEqual(oldVal, newVal) {
			// Check if both are maps for recursive diff
			oldMap, oldIsMap := oldVal.(map[string]interface{})
			newMap, newIsMap := newVal.(map[string]interface{})

			if oldIsMap && newIsMap {
				calculateDiffRecursive(fieldPath, oldMap, newMap, changes)
			} else {
				// Field was changed
				*changes = append(*changes, FieldChange{
					Field: fieldPath,
					Op:    OpSet,
					From:  oldVal,
					To:    newVal,
				})
			}
		}
	}
}

// applyChanges applies a list of field changes to a document.
func applyChanges(doc map[string]interface{}, changes []FieldChange) {
	for _, change := range changes {
		applyChange(doc, change)
	}
}

// applyChange applies a single field change to a document.
func applyChange(doc map[string]interface{}, change FieldChange) {
	parts := strings.Split(change.Field, ".")

	if len(parts) == 1 {
		// Simple field
		switch change.Op {
		case OpSet:
			doc[change.Field] = change.To
		case OpUnset:
			delete(doc, change.Field)
		}
		return
	}

	// Nested field - navigate to parent
	current := doc
	for i := 0; i < len(parts)-1; i++ {
		part := parts[i]
		if next, ok := current[part].(map[string]interface{}); ok {
			current = next
		} else {
			// Create intermediate map if needed for set operations
			if change.Op == OpSet {
				newMap := make(map[string]interface{})
				current[part] = newMap
				current = newMap
			} else {
				// Can't navigate further for unset
				return
			}
		}
	}

	// Apply change to final key
	finalKey := parts[len(parts)-1]
	switch change.Op {
	case OpSet:
		current[finalKey] = change.To
	case OpUnset:
		delete(current, finalKey)
	}
}

// deepEqual compares two values for equality.
func deepEqual(a, b interface{}) bool {
	return reflect.DeepEqual(a, b)
}

// deepCopyMap creates a deep copy of a map.
func deepCopyMap(src map[string]interface{}) map[string]interface{} {
	if src == nil {
		return nil
	}

	dst := make(map[string]interface{}, len(src))
	for k, v := range src {
		dst[k] = deepCopyValue(v)
	}
	return dst
}

// deepCopyValue creates a deep copy of a value.
func deepCopyValue(v interface{}) interface{} {
	switch val := v.(type) {
	case map[string]interface{}:
		return deepCopyMap(val)
	case []interface{}:
		return deepCopySlice(val)
	case primitive.A:
		return deepCopySlice([]interface{}(val))
	default:
		// Primitive types are immutable, return as-is
		return v
	}
}

// deepCopySlice creates a deep copy of a slice.
func deepCopySlice(src []interface{}) []interface{} {
	if src == nil {
		return nil
	}

	dst := make([]interface{}, len(src))
	for i, v := range src {
		dst[i] = deepCopyValue(v)
	}
	return dst
}

// getVersionNumber extracts version number from a document.
func getVersionNumber(doc map[string]interface{}) int {
	if v, ok := doc["version"].(int32); ok {
		return int(v)
	}
	if v, ok := doc["version"].(int64); ok {
		return int(v)
	}
	if v, ok := doc["version"].(int); ok {
		return v
	}
	if v, ok := doc["version"].(float64); ok {
		return int(v)
	}
	return 0
}

// getUpdatedAt extracts updated_at from a document.
func getUpdatedAt(doc map[string]interface{}) time.Time {
	if v, ok := doc["updated_at"].(primitive.DateTime); ok {
		return v.Time()
	}
	if v, ok := doc["updated_at"].(time.Time); ok {
		return v
	}
	return time.Time{}
}
