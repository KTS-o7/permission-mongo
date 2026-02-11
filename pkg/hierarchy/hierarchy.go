// Package hierarchy provides organizational hierarchy management.
//
// This package implements two complementary hierarchy systems:
//
//  1. Resolver - User hierarchy management using a transitive closure table.
//     Supports manager-subordinate relationships with efficient queries for
//     subordinates, direct reports, and ancestors. Data is stored in the
//     _pm_hierarchy collection and cached in Redis.
//
//  2. Node-based hierarchy (planned) - Generic organizational hierarchy for
//     teams, departments, projects, etc. using a materialized path approach.
//
// The Resolver is the primary implementation for permission-mongo and supports:
//   - user.$subordinates - All users reporting to the current user (direct + indirect)
//   - user.$direct_reports - Only users directly reporting to the current user
//   - user.$ancestors - All managers above the current user in the chain
package hierarchy

// Node represents a node in a generic organizational hierarchy.
// This is planned for future use with teams, departments, etc.
// For user hierarchies, use the Resolver type instead.
type Node struct {
	ID       string   `bson:"_id" json:"id"`
	ParentID string   `bson:"parent_id" json:"parent_id,omitempty"`
	Type     string   `bson:"type" json:"type"` // org, team, project, etc.
	Name     string   `bson:"name" json:"name"`
	Path     []string `bson:"path" json:"path"` // Materialized path
}

// NodeCollection is the MongoDB collection name for generic hierarchy nodes.
const NodeCollection = "_pm_nodes"
