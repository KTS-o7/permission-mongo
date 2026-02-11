// Package rbac provides the RBAC engine and expression parser.
package rbac

// Role represents a role definition.
// Note: This type is kept for potential external usage, but the primary role
// definitions come from config.RoleDefinition.
type Role struct {
	Name        string            `yaml:"name" json:"name"`
	Permissions map[string]string `yaml:"permissions" json:"permissions"`
	Inherits    []string          `yaml:"inherits" json:"inherits"`
}

// Permission represents a permission expression.
type Permission struct {
	Expression string `yaml:"expression" json:"expression"`
}

// Context provides context for permission evaluation.
// Note: For RBAC engine operations, use auth.AuthContext instead.
type Context struct {
	User     map[string]interface{} `json:"user"`
	Resource map[string]interface{} `json:"resource"`
	Action   string                 `json:"action"`
}
