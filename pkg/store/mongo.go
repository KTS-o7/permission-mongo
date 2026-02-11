// Package store provides MongoDB data access layer with connection pooling and CRUD operations.
package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/permission-mongo/permission-mongo/pkg/metrics"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

// Common errors returned by the store.
var (
	ErrNotFound         = errors.New("document not found")
	ErrInvalidID        = errors.New("invalid document ID")
	ErrNotConnected     = errors.New("store not connected")
	ErrAlreadyConnected = errors.New("store already connected")
)

// FindOptions represents options for find operations.
type FindOptions struct {
	Limit      int64
	Skip       int64
	Sort       bson.D
	Projection bson.M
}

// IndexConfig represents configuration for creating an index.
type IndexConfig struct {
	Fields []string       // Field names to index
	Order  []int          // 1 = asc, -1 = desc (must match Fields length)
	Unique bool           // Whether the index enforces uniqueness
	Sparse bool           // Whether the index should be sparse
	TTL    *time.Duration // Time-to-live for documents (only for single-field indexes)
	Name   string         // Optional custom name for the index
}

// MongoStore implements the Store interface for MongoDB.
type MongoStore struct {
	client    *mongo.Client
	database  *mongo.Database
	uri       string
	dbName    string
	opts      *options.ClientOptions
	connected bool
}

// NewMongoStore creates a new MongoStore with default connection options.
func NewMongoStore(uri, database string) *MongoStore {
	opts := options.Client().
		ApplyURI(uri).
		SetMaxPoolSize(100).
		SetMinPoolSize(10).
		SetServerSelectionTimeout(5 * time.Second).
		SetConnectTimeout(10 * time.Second)

	return &MongoStore{
		uri:    uri,
		dbName: database,
		opts:   opts,
	}
}

// NewMongoStoreWithOptions creates a new MongoStore with custom connection options.
func NewMongoStoreWithOptions(uri, database string, opts *options.ClientOptions) *MongoStore {
	// Apply URI if not already set
	if opts == nil {
		opts = options.Client()
	}
	opts.ApplyURI(uri)

	return &MongoStore{
		uri:    uri,
		dbName: database,
		opts:   opts,
	}
}

// Connect establishes a connection to the MongoDB server.
func (s *MongoStore) Connect(ctx context.Context) error {
	if s.connected {
		return ErrAlreadyConnected
	}

	client, err := mongo.Connect(ctx, s.opts)
	if err != nil {
		return fmt.Errorf("failed to connect to MongoDB: %w", err)
	}

	// Verify connection
	if err := client.Ping(ctx, nil); err != nil {
		return fmt.Errorf("failed to ping MongoDB: %w", err)
	}

	s.client = client
	s.database = client.Database(s.dbName)
	s.connected = true

	return nil
}

// Disconnect closes the connection to the MongoDB server.
func (s *MongoStore) Disconnect(ctx context.Context) error {
	if !s.connected {
		return nil
	}

	if err := s.client.Disconnect(ctx); err != nil {
		return fmt.Errorf("failed to disconnect from MongoDB: %w", err)
	}

	s.client = nil
	s.database = nil
	s.connected = false

	return nil
}

// Ping checks if the connection to MongoDB is healthy.
func (s *MongoStore) Ping(ctx context.Context) error {
	if !s.connected {
		return ErrNotConnected
	}

	if err := s.client.Ping(ctx, nil); err != nil {
		return fmt.Errorf("ping failed: %w", err)
	}

	return nil
}

// Create inserts a new document into the specified collection.
// Returns the inserted document's ID as a string.
func (s *MongoStore) Create(ctx context.Context, collection string, doc map[string]interface{}) (string, error) {
	start := time.Now()

	if !s.connected {
		metrics.MongoErrors.WithLabelValues(collection, "insert").Inc()
		return "", ErrNotConnected
	}

	// Add timestamp
	now := time.Now().UTC()
	doc["created_at"] = now
	doc["updated_at"] = now

	// Generate ObjectId if not provided
	if _, ok := doc["_id"]; !ok {
		doc["_id"] = primitive.NewObjectID()
	}

	result, err := s.database.Collection(collection).InsertOne(ctx, doc)
	if err != nil {
		metrics.MongoErrors.WithLabelValues(collection, "insert").Inc()
		return "", fmt.Errorf("failed to insert document: %w", err)
	}

	duration := time.Since(start).Seconds()
	metrics.MongoOperationsTotal.WithLabelValues(collection, "insert").Inc()
	metrics.MongoOperationDuration.WithLabelValues(collection, "insert").Observe(duration)

	return objectIDToString(result.InsertedID)
}

// Get retrieves a document by its ID from the specified collection.
func (s *MongoStore) Get(ctx context.Context, collection string, id string) (map[string]interface{}, error) {
	start := time.Now()

	if !s.connected {
		metrics.MongoErrors.WithLabelValues(collection, "find_one").Inc()
		return nil, ErrNotConnected
	}

	objectID, err := primitive.ObjectIDFromHex(id)
	if err != nil {
		metrics.MongoErrors.WithLabelValues(collection, "find_one").Inc()
		return nil, ErrInvalidID
	}

	var result map[string]interface{}
	err = s.database.Collection(collection).FindOne(ctx, bson.M{"_id": objectID}).Decode(&result)
	if err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			metrics.MongoErrors.WithLabelValues(collection, "find_one").Inc()
			return nil, ErrNotFound
		}
		metrics.MongoErrors.WithLabelValues(collection, "find_one").Inc()
		return nil, fmt.Errorf("failed to get document: %w", err)
	}

	// Convert ObjectId to string for the _id field
	normalizeDocument(result)

	duration := time.Since(start).Seconds()
	metrics.MongoOperationsTotal.WithLabelValues(collection, "find_one").Inc()
	metrics.MongoOperationDuration.WithLabelValues(collection, "find_one").Observe(duration)

	return result, nil
}

// Update updates a document by its ID in the specified collection.
func (s *MongoStore) Update(ctx context.Context, collection string, id string, doc map[string]interface{}) error {
	start := time.Now()

	if !s.connected {
		metrics.MongoErrors.WithLabelValues(collection, "update").Inc()
		return ErrNotConnected
	}

	objectID, err := primitive.ObjectIDFromHex(id)
	if err != nil {
		metrics.MongoErrors.WithLabelValues(collection, "update").Inc()
		return ErrInvalidID
	}

	// Add updated timestamp
	doc["updated_at"] = time.Now().UTC()

	// Remove _id from update document if present (can't update _id)
	delete(doc, "_id")

	update := bson.M{"$set": doc}
	result, err := s.database.Collection(collection).UpdateOne(ctx, bson.M{"_id": objectID}, update)
	if err != nil {
		metrics.MongoErrors.WithLabelValues(collection, "update").Inc()
		return fmt.Errorf("failed to update document: %w", err)
	}

	if result.MatchedCount == 0 {
		metrics.MongoErrors.WithLabelValues(collection, "update").Inc()
		return ErrNotFound
	}

	duration := time.Since(start).Seconds()
	metrics.MongoOperationsTotal.WithLabelValues(collection, "update").Inc()
	metrics.MongoOperationDuration.WithLabelValues(collection, "update").Observe(duration)

	return nil
}

// Delete removes a document by its ID from the specified collection.
func (s *MongoStore) Delete(ctx context.Context, collection string, id string) error {
	start := time.Now()

	if !s.connected {
		metrics.MongoErrors.WithLabelValues(collection, "delete").Inc()
		return ErrNotConnected
	}

	objectID, err := primitive.ObjectIDFromHex(id)
	if err != nil {
		metrics.MongoErrors.WithLabelValues(collection, "delete").Inc()
		return ErrInvalidID
	}

	result, err := s.database.Collection(collection).DeleteOne(ctx, bson.M{"_id": objectID})
	if err != nil {
		metrics.MongoErrors.WithLabelValues(collection, "delete").Inc()
		return fmt.Errorf("failed to delete document: %w", err)
	}

	if result.DeletedCount == 0 {
		metrics.MongoErrors.WithLabelValues(collection, "delete").Inc()
		return ErrNotFound
	}

	duration := time.Since(start).Seconds()
	metrics.MongoOperationsTotal.WithLabelValues(collection, "delete").Inc()
	metrics.MongoOperationDuration.WithLabelValues(collection, "delete").Observe(duration)

	return nil
}

// InsertMany inserts multiple documents into the specified collection.
// This is a lightweight version that accepts []interface{} directly without
// adding timestamps or generating IDs - suitable for audit logs.
func (s *MongoStore) InsertMany(ctx context.Context, collection string, docs []interface{}) error {
	start := time.Now()

	if !s.connected {
		metrics.MongoErrors.WithLabelValues(collection, "insert_many").Inc()
		return ErrNotConnected
	}

	if len(docs) == 0 {
		return nil
	}

	_, err := s.database.Collection(collection).InsertMany(ctx, docs)
	if err != nil {
		metrics.MongoErrors.WithLabelValues(collection, "insert_many").Inc()
		return fmt.Errorf("failed to insert documents: %w", err)
	}

	duration := time.Since(start).Seconds()
	metrics.MongoOperationsTotal.WithLabelValues(collection, "insert_many").Inc()
	metrics.MongoOperationDuration.WithLabelValues(collection, "insert_many").Observe(duration)

	return nil
}

// CreateMany inserts multiple documents into the specified collection.
// Returns the inserted document IDs as strings.
func (s *MongoStore) CreateMany(ctx context.Context, collection string, docs []map[string]interface{}) ([]string, error) {
	start := time.Now()

	if !s.connected {
		metrics.MongoErrors.WithLabelValues(collection, "insert_many").Inc()
		return nil, ErrNotConnected
	}

	if len(docs) == 0 {
		return []string{}, nil
	}

	now := time.Now().UTC()
	documents := make([]interface{}, len(docs))

	for i, doc := range docs {
		// Add timestamps
		doc["created_at"] = now
		doc["updated_at"] = now

		// Generate ObjectId if not provided
		if _, ok := doc["_id"]; !ok {
			doc["_id"] = primitive.NewObjectID()
		}

		documents[i] = doc
	}

	result, err := s.database.Collection(collection).InsertMany(ctx, documents)
	if err != nil {
		metrics.MongoErrors.WithLabelValues(collection, "insert_many").Inc()
		return nil, fmt.Errorf("failed to insert documents: %w", err)
	}

	ids := make([]string, len(result.InsertedIDs))
	for i, id := range result.InsertedIDs {
		idStr, err := objectIDToString(id)
		if err != nil {
			metrics.MongoErrors.WithLabelValues(collection, "insert_many").Inc()
			return nil, fmt.Errorf("failed to convert inserted ID: %w", err)
		}
		ids[i] = idStr
	}

	duration := time.Since(start).Seconds()
	metrics.MongoOperationsTotal.WithLabelValues(collection, "insert_many").Inc()
	metrics.MongoOperationDuration.WithLabelValues(collection, "insert_many").Observe(duration)

	return ids, nil
}

// UpdateMany updates multiple documents matching the filter in the specified collection.
// Returns the number of documents modified.
func (s *MongoStore) UpdateMany(ctx context.Context, collection string, filter bson.M, update bson.M) (int64, error) {
	start := time.Now()

	if !s.connected {
		metrics.MongoErrors.WithLabelValues(collection, "update_many").Inc()
		return 0, ErrNotConnected
	}

	// Add updated timestamp to $set if present, otherwise create it
	if setVal, ok := update["$set"]; ok {
		if setMap, ok := setVal.(bson.M); ok {
			setMap["updated_at"] = time.Now().UTC()
		}
	} else {
		update["$set"] = bson.M{"updated_at": time.Now().UTC()}
	}

	result, err := s.database.Collection(collection).UpdateMany(ctx, filter, update)
	if err != nil {
		metrics.MongoErrors.WithLabelValues(collection, "update_many").Inc()
		return 0, fmt.Errorf("failed to update documents: %w", err)
	}

	duration := time.Since(start).Seconds()
	metrics.MongoOperationsTotal.WithLabelValues(collection, "update_many").Inc()
	metrics.MongoOperationDuration.WithLabelValues(collection, "update_many").Observe(duration)

	return result.ModifiedCount, nil
}

// DeleteMany removes multiple documents matching the filter from the specified collection.
// Returns the number of documents deleted.
func (s *MongoStore) DeleteMany(ctx context.Context, collection string, filter bson.M) (int64, error) {
	start := time.Now()

	if !s.connected {
		metrics.MongoErrors.WithLabelValues(collection, "delete_many").Inc()
		return 0, ErrNotConnected
	}

	result, err := s.database.Collection(collection).DeleteMany(ctx, filter)
	if err != nil {
		metrics.MongoErrors.WithLabelValues(collection, "delete_many").Inc()
		return 0, fmt.Errorf("failed to delete documents: %w", err)
	}

	duration := time.Since(start).Seconds()
	metrics.MongoOperationsTotal.WithLabelValues(collection, "delete_many").Inc()
	metrics.MongoOperationDuration.WithLabelValues(collection, "delete_many").Observe(duration)

	return result.DeletedCount, nil
}

// Find retrieves documents matching the filter from the specified collection.
func (s *MongoStore) Find(ctx context.Context, collection string, filter bson.M, opts *FindOptions) ([]map[string]interface{}, error) {
	start := time.Now()

	if !s.connected {
		metrics.MongoErrors.WithLabelValues(collection, "find").Inc()
		return nil, ErrNotConnected
	}

	findOpts := options.Find()
	if opts != nil {
		if opts.Limit > 0 {
			findOpts.SetLimit(opts.Limit)
		}
		if opts.Skip > 0 {
			findOpts.SetSkip(opts.Skip)
		}
		if opts.Sort != nil {
			findOpts.SetSort(opts.Sort)
		}
		if opts.Projection != nil {
			findOpts.SetProjection(opts.Projection)
		}
	}

	cursor, err := s.database.Collection(collection).Find(ctx, filter, findOpts)
	if err != nil {
		metrics.MongoErrors.WithLabelValues(collection, "find").Inc()
		return nil, fmt.Errorf("failed to find documents: %w", err)
	}
	defer cursor.Close(ctx)

	var results []map[string]interface{}
	if err := cursor.All(ctx, &results); err != nil {
		metrics.MongoErrors.WithLabelValues(collection, "find").Inc()
		return nil, fmt.Errorf("failed to decode documents: %w", err)
	}

	// Normalize ObjectIds in results
	for _, doc := range results {
		normalizeDocument(doc)
	}

	// Return empty slice instead of nil if no results
	if results == nil {
		results = []map[string]interface{}{}
	}

	duration := time.Since(start).Seconds()
	metrics.MongoOperationsTotal.WithLabelValues(collection, "find").Inc()
	metrics.MongoOperationDuration.WithLabelValues(collection, "find").Observe(duration)

	return results, nil
}

// FindOne retrieves a single document matching the filter from the specified collection.
func (s *MongoStore) FindOne(ctx context.Context, collection string, filter bson.M) (map[string]interface{}, error) {
	start := time.Now()

	if !s.connected {
		metrics.MongoErrors.WithLabelValues(collection, "find_one").Inc()
		return nil, ErrNotConnected
	}

	var result map[string]interface{}
	err := s.database.Collection(collection).FindOne(ctx, filter).Decode(&result)
	if err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			metrics.MongoErrors.WithLabelValues(collection, "find_one").Inc()
			return nil, ErrNotFound
		}
		metrics.MongoErrors.WithLabelValues(collection, "find_one").Inc()
		return nil, fmt.Errorf("failed to find document: %w", err)
	}

	normalizeDocument(result)

	duration := time.Since(start).Seconds()
	metrics.MongoOperationsTotal.WithLabelValues(collection, "find_one").Inc()
	metrics.MongoOperationDuration.WithLabelValues(collection, "find_one").Observe(duration)

	return result, nil
}

// Count returns the number of documents matching the filter in the specified collection.
func (s *MongoStore) Count(ctx context.Context, collection string, filter bson.M) (int64, error) {
	start := time.Now()

	if !s.connected {
		metrics.MongoErrors.WithLabelValues(collection, "count").Inc()
		return 0, ErrNotConnected
	}

	count, err := s.database.Collection(collection).CountDocuments(ctx, filter)
	if err != nil {
		metrics.MongoErrors.WithLabelValues(collection, "count").Inc()
		return 0, fmt.Errorf("failed to count documents: %w", err)
	}

	duration := time.Since(start).Seconds()
	metrics.MongoOperationsTotal.WithLabelValues(collection, "count").Inc()
	metrics.MongoOperationDuration.WithLabelValues(collection, "count").Observe(duration)

	return count, nil
}

// Aggregate performs an aggregation pipeline on the specified collection.
func (s *MongoStore) Aggregate(ctx context.Context, collection string, pipeline []bson.M) ([]map[string]interface{}, error) {
	start := time.Now()

	if !s.connected {
		metrics.MongoErrors.WithLabelValues(collection, "aggregate").Inc()
		return nil, ErrNotConnected
	}

	cursor, err := s.database.Collection(collection).Aggregate(ctx, pipeline)
	if err != nil {
		metrics.MongoErrors.WithLabelValues(collection, "aggregate").Inc()
		return nil, fmt.Errorf("failed to execute aggregation: %w", err)
	}
	defer cursor.Close(ctx)

	var results []map[string]interface{}
	if err := cursor.All(ctx, &results); err != nil {
		metrics.MongoErrors.WithLabelValues(collection, "aggregate").Inc()
		return nil, fmt.Errorf("failed to decode aggregation results: %w", err)
	}

	// Normalize ObjectIds in results
	for _, doc := range results {
		normalizeDocument(doc)
	}

	// Return empty slice instead of nil if no results
	if results == nil {
		results = []map[string]interface{}{}
	}

	duration := time.Since(start).Seconds()
	metrics.MongoOperationsTotal.WithLabelValues(collection, "aggregate").Inc()
	metrics.MongoOperationDuration.WithLabelValues(collection, "aggregate").Observe(duration)

	return results, nil
}

// Exists checks if any document matches the filter in the specified collection.
func (s *MongoStore) Exists(ctx context.Context, collection string, filter bson.M) (bool, error) {
	start := time.Now()

	if !s.connected {
		metrics.MongoErrors.WithLabelValues(collection, "exists").Inc()
		return false, ErrNotConnected
	}

	count, err := s.database.Collection(collection).CountDocuments(ctx, filter, options.Count().SetLimit(1))
	if err != nil {
		metrics.MongoErrors.WithLabelValues(collection, "exists").Inc()
		return false, fmt.Errorf("failed to check existence: %w", err)
	}

	duration := time.Since(start).Seconds()
	metrics.MongoOperationsTotal.WithLabelValues(collection, "exists").Inc()
	metrics.MongoOperationDuration.WithLabelValues(collection, "exists").Observe(duration)

	return count > 0, nil
}

// EnsureIndexes creates indexes on the specified collection if they don't exist.
func (s *MongoStore) EnsureIndexes(ctx context.Context, collection string, indexes []IndexConfig) error {
	if !s.connected {
		return ErrNotConnected
	}

	coll := s.database.Collection(collection)
	indexModels := make([]mongo.IndexModel, len(indexes))

	for i, cfg := range indexes {
		// Build the keys document
		keys := bson.D{}
		for j, field := range cfg.Fields {
			order := 1 // default ascending
			if j < len(cfg.Order) {
				order = cfg.Order[j]
			}
			keys = append(keys, bson.E{Key: field, Value: order})
		}

		// Build index options
		indexOpts := options.Index()
		if cfg.Unique {
			indexOpts.SetUnique(true)
		}
		if cfg.Sparse {
			indexOpts.SetSparse(true)
		}
		if cfg.TTL != nil {
			indexOpts.SetExpireAfterSeconds(int32(cfg.TTL.Seconds()))
		}
		if cfg.Name != "" {
			indexOpts.SetName(cfg.Name)
		}

		indexModels[i] = mongo.IndexModel{
			Keys:    keys,
			Options: indexOpts,
		}
	}

	_, err := coll.Indexes().CreateMany(ctx, indexModels)
	if err != nil {
		return fmt.Errorf("failed to create indexes: %w", err)
	}

	return nil
}

// Collection returns the underlying MongoDB collection for advanced queries.
func (s *MongoStore) Collection(name string) *mongo.Collection {
	if s.database == nil {
		return nil
	}
	return s.database.Collection(name)
}

// Database returns the underlying MongoDB database for advanced operations.
func (s *MongoStore) Database() *mongo.Database {
	return s.database
}

// IsConnected returns whether the store is currently connected.
func (s *MongoStore) IsConnected() bool {
	return s.connected
}

// objectIDToString converts a MongoDB ObjectId to a hex string.
func objectIDToString(id interface{}) (string, error) {
	switch v := id.(type) {
	case primitive.ObjectID:
		return v.Hex(), nil
	case string:
		return v, nil
	default:
		return "", fmt.Errorf("unexpected ID type: %T", id)
	}
}

// normalizeDocument converts ObjectIds in a document to strings for consistent handling.
func normalizeDocument(doc map[string]interface{}) {
	for key, val := range doc {
		switch v := val.(type) {
		case primitive.ObjectID:
			doc[key] = v.Hex()
		case map[string]interface{}:
			normalizeDocument(v)
		case []interface{}:
			normalizeArray(v)
		case primitive.A:
			// Convert primitive.A to []interface{} and normalize
			arr := []interface{}(v)
			normalizeArray(arr)
			doc[key] = arr
		}
	}
}

// normalizeArray converts ObjectIds in an array to strings.
func normalizeArray(arr []interface{}) {
	for i, val := range arr {
		switch v := val.(type) {
		case primitive.ObjectID:
			arr[i] = v.Hex()
		case map[string]interface{}:
			normalizeDocument(v)
		case []interface{}:
			normalizeArray(v)
		}
	}
}
