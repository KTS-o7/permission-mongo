// Package store provides MongoDB data access layer interfaces and implementations.
package store

import (
	"context"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
)

// DataStore defines the interface for MongoDB data access operations.
// This interface allows for easy mocking in tests and potential
// alternative implementations.
type DataStore interface {
	// Connection management
	Connect(ctx context.Context) error
	Disconnect(ctx context.Context) error
	Ping(ctx context.Context) error
	IsConnected() bool

	// CRUD operations
	Create(ctx context.Context, collection string, doc map[string]interface{}) (string, error)
	Get(ctx context.Context, collection string, id string) (map[string]interface{}, error)
	Update(ctx context.Context, collection string, id string, doc map[string]interface{}) error
	Delete(ctx context.Context, collection string, id string) error

	// Batch operations
	CreateMany(ctx context.Context, collection string, docs []map[string]interface{}) ([]string, error)
	InsertMany(ctx context.Context, collection string, docs []interface{}) error
	UpdateMany(ctx context.Context, collection string, filter bson.M, update bson.M) (int64, error)
	DeleteMany(ctx context.Context, collection string, filter bson.M) (int64, error)

	// Query operations
	Find(ctx context.Context, collection string, filter bson.M, opts *FindOptions) ([]map[string]interface{}, error)
	FindOne(ctx context.Context, collection string, filter bson.M) (map[string]interface{}, error)
	Count(ctx context.Context, collection string, filter bson.M) (int64, error)
	Aggregate(ctx context.Context, collection string, pipeline []bson.M) ([]map[string]interface{}, error)

	// Existence check
	Exists(ctx context.Context, collection string, filter bson.M) (bool, error)

	// Index management
	EnsureIndexes(ctx context.Context, collection string, indexes []IndexConfig) error

	// Raw access (for advanced queries)
	Collection(name string) *mongo.Collection
	Database() *mongo.Database
}

// Ensure MongoStore implements DataStore interface.
var _ DataStore = (*MongoStore)(nil)

// StoreConfig holds configuration for creating a MongoStore.
type StoreConfig struct {
	URI                    string
	Database               string
	MaxPoolSize            uint64
	MinPoolSize            uint64
	ServerSelectionTimeout time.Duration
	ConnectTimeout         time.Duration
}

// DefaultStoreConfig returns a StoreConfig with sensible defaults.
func DefaultStoreConfig(uri, database string) StoreConfig {
	return StoreConfig{
		URI:                    uri,
		Database:               database,
		MaxPoolSize:            100,
		MinPoolSize:            10,
		ServerSelectionTimeout: 5 * time.Second,
		ConnectTimeout:         10 * time.Second,
	}
}

// NewMongoStoreFromConfig creates a new MongoStore from configuration.
func NewMongoStoreFromConfig(cfg StoreConfig) *MongoStore {
	return NewMongoStore(cfg.URI, cfg.Database)
}
