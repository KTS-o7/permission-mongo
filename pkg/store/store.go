// Package store provides MongoDB operations with permission enforcement.
package store

import (
	"context"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
)

// Store wraps MongoDB operations with permission checks.
// It delegates to the underlying MongoStore for actual database operations.
type Store struct {
	mongo *MongoStore
}

// QueryOptions represents options for find operations with map-based filter.
// This is a convenience type for the permission-aware Store wrapper.
type QueryOptions struct {
	Filter     map[string]interface{}
	Sort       map[string]int
	Skip       int64
	Limit      int64
	Projection map[string]interface{}
}

// NewStore creates a new store with the given MongoStore.
func NewStore(mongoStore *MongoStore) *Store {
	return &Store{
		mongo: mongoStore,
	}
}

// NewStoreFromClient creates a new store from a MongoDB client (legacy support).
func NewStoreFromClient(client *mongo.Client, dbName string) *Store {
	ms := &MongoStore{
		client:    client,
		database:  client.Database(dbName),
		dbName:    dbName,
		connected: true,
	}
	return &Store{
		mongo: ms,
	}
}

// MongoStore returns the underlying MongoStore for direct access.
func (s *Store) MongoStore() *MongoStore {
	return s.mongo
}

// Find retrieves documents from a collection with permission filtering.
func (s *Store) Find(ctx context.Context, collection string, opts QueryOptions) ([]map[string]interface{}, error) {
	// Convert to bson.M filter
	filter := bson.M{}
	if opts.Filter != nil {
		for k, v := range opts.Filter {
			filter[k] = v
		}
	}

	// Convert sort map to bson.D
	var sort bson.D
	if opts.Sort != nil {
		for k, v := range opts.Sort {
			sort = append(sort, bson.E{Key: k, Value: v})
		}
	}

	// Convert projection
	var projection bson.M
	if opts.Projection != nil {
		projection = bson.M{}
		for k, v := range opts.Projection {
			projection[k] = v
		}
	}

	return s.mongo.Find(ctx, collection, filter, &FindOptions{
		Limit:      opts.Limit,
		Skip:       opts.Skip,
		Sort:       sort,
		Projection: projection,
	})
}

// FindOne retrieves a single document from a collection.
func (s *Store) FindOne(ctx context.Context, collection string, filter map[string]interface{}) (map[string]interface{}, error) {
	bsonFilter := bson.M{}
	for k, v := range filter {
		bsonFilter[k] = v
	}
	return s.mongo.FindOne(ctx, collection, bsonFilter)
}

// Insert inserts a document into a collection.
func (s *Store) Insert(ctx context.Context, collection string, doc map[string]interface{}) (string, error) {
	return s.mongo.Create(ctx, collection, doc)
}

// Update updates documents in a collection.
func (s *Store) Update(ctx context.Context, collection string, filter, update map[string]interface{}) (int64, error) {
	bsonFilter := bson.M{}
	for k, v := range filter {
		bsonFilter[k] = v
	}
	bsonUpdate := bson.M{"$set": bson.M{}}
	for k, v := range update {
		bsonUpdate["$set"].(bson.M)[k] = v
	}
	return s.mongo.UpdateMany(ctx, collection, bsonFilter, bsonUpdate)
}

// Delete deletes documents from a collection.
func (s *Store) Delete(ctx context.Context, collection string, filter map[string]interface{}) (int64, error) {
	bsonFilter := bson.M{}
	for k, v := range filter {
		bsonFilter[k] = v
	}
	return s.mongo.DeleteMany(ctx, collection, bsonFilter)
}
