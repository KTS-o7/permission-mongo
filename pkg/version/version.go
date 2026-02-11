// Package version provides document versioning functionality.
// This file contains the legacy Version type for backward compatibility.
package version

import "time"

// Version represents a document version (legacy type for backward compatibility).
// Use VersionDocument from manager.go for new code.
type Version struct {
	ID           string                 `bson:"_id" json:"id"`
	DocumentID   string                 `bson:"document_id" json:"document_id"`
	Collection   string                 `bson:"collection" json:"collection"`
	VersionNum   int                    `bson:"version_num" json:"version_num"`
	Data         map[string]interface{} `bson:"data" json:"data"`
	ChangedBy    string                 `bson:"changed_by" json:"changed_by"`
	ChangedAt    time.Time              `bson:"changed_at" json:"changed_at"`
	ChangeReason string                 `bson:"change_reason,omitempty" json:"change_reason,omitempty"`
}
