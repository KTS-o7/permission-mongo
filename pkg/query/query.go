// Package query provides query building with automatic permission filtering.
package query

import "go.mongodb.org/mongo-driver/bson"

// Builder builds MongoDB queries with permission filters applied.
type Builder struct {
	// TODO: Add RBAC engine, schema validator, etc.
}

// NewBuilder creates a new query builder.
func NewBuilder() *Builder {
	return &Builder{}
}

// Query represents a query with permission context.
type Query struct {
	Collection string
	Filter     bson.M
	Sort       bson.D
	Skip       int64
	Limit      int64
	Projection bson.M
}

// Build builds a MongoDB query with permission filters applied.
func (b *Builder) Build(collection string, userFilter bson.M, userID string, roles []string) (*Query, error) {
	// TODO: Implement query building with permission injection
	return &Query{
		Collection: collection,
		Filter:     userFilter,
	}, nil
}

// BuildFieldFilter returns a field projection based on read permissions.
func (b *Builder) BuildFieldFilter(collection string, userID string, roles []string) (bson.M, error) {
	// TODO: Implement field-level filtering
	return nil, nil
}
