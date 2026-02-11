// Package config provides configuration parsing and management.
package config

import (
	"fmt"
	"os"
	"regexp"
	"strings"

	"gopkg.in/yaml.v3"
)

// Action represents a permission action.
type Action string

// Supported actions.
const (
	ActionCreate    Action = "create"
	ActionRead      Action = "read"
	ActionUpdate    Action = "update"
	ActionDelete    Action = "delete"
	ActionRestore   Action = "restore"
	ActionAggregate Action = "aggregate"
)

// ValidActions is the set of all valid actions.
var ValidActions = map[Action]bool{
	ActionCreate:    true,
	ActionRead:      true,
	ActionUpdate:    true,
	ActionDelete:    true,
	ActionRestore:   true,
	ActionAggregate: true,
}

// MaskType represents a field masking type.
type MaskType string

// Supported mask types.
const (
	MaskEmail   MaskType = "email"
	MaskPhone   MaskType = "phone"
	MaskPartial MaskType = "partial"
)

// PolicyConfig represents the complete policy configuration.
type PolicyConfig struct {
	Version   string                      `yaml:"version"`
	Roles     map[string]*RoleDefinition  `yaml:"roles"`
	Templates map[string]PolicyTemplate   `yaml:"templates"`
	Policies  map[string]CollectionPolicy `yaml:"policies"`
	Defaults  DefaultsConfig              `yaml:"defaults"`
}

// RoleDefinition defines a role and its inheritance.
type RoleDefinition struct {
	Description string   `yaml:"description"`
	Inherits    []string `yaml:"inherits,omitempty"`
	// ResolvedInherits contains the full inheritance chain (populated during loading)
	ResolvedInherits []string `yaml:"-"`
}

// PolicyTemplate defines a reusable policy template.
// Templates contain role-based permissions that can be applied to collections.
type PolicyTemplate map[string]*RolePolicy

// CollectionPolicy defines policies for a collection.
type CollectionPolicy map[string]*RolePolicy

// RolePolicy defines permissions for a specific role on a collection.
type RolePolicy struct {
	Template string       `yaml:"template,omitempty"`
	Actions  []Action     `yaml:"actions"`
	When     string       `yaml:"when,omitempty"`
	Fields   *FieldPolicy `yaml:"fields,omitempty"`
}

// FieldPolicy defines field-level access restrictions.
type FieldPolicy struct {
	Allow     []string            `yaml:"allow,omitempty"`
	Deny      []string            `yaml:"deny,omitempty"`
	DenyWrite []string            `yaml:"deny_write,omitempty"`
	Mask      map[string]MaskType `yaml:"mask,omitempty"`
}

// DefaultsConfig defines default policy settings.
type DefaultsConfig struct {
	DenyAll  bool `yaml:"deny_all"`
	AuditLog bool `yaml:"audit_log"`
}

// policyEnvVarRegex matches ${ENV.VAR_NAME} patterns for policy config.
var policyEnvVarRegex = regexp.MustCompile(`\$\{ENV\.([A-Za-z_][A-Za-z0-9_]*)\}`)

// LoadPolicyConfig loads and parses a policy configuration from a YAML file.
func LoadPolicyConfig(path string) (*PolicyConfig, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("failed to read policy file: %w", err)
	}

	return ParsePolicyConfig(data)
}

// ParsePolicyConfig parses policy configuration from YAML data.
func ParsePolicyConfig(data []byte) (*PolicyConfig, error) {
	// Substitute environment variables
	content := substitutePolicyEnvVars(string(data))

	var cfg PolicyConfig
	if err := yaml.Unmarshal([]byte(content), &cfg); err != nil {
		return nil, fmt.Errorf("failed to parse policy YAML: %w", err)
	}

	// Validate the configuration
	if err := cfg.validate(); err != nil {
		return nil, fmt.Errorf("invalid policy configuration: %w", err)
	}

	// Resolve role inheritance
	if err := cfg.resolveRoleInheritance(); err != nil {
		return nil, fmt.Errorf("failed to resolve role inheritance: %w", err)
	}

	// Resolve policy templates
	if err := cfg.resolveTemplates(); err != nil {
		return nil, fmt.Errorf("failed to resolve templates: %w", err)
	}

	return &cfg, nil
}

// substitutePolicyEnvVars replaces ${ENV.VAR_NAME} patterns with environment variable values.
func substitutePolicyEnvVars(content string) string {
	return policyEnvVarRegex.ReplaceAllStringFunc(content, func(match string) string {
		// Extract variable name from ${ENV.VAR_NAME}
		matches := policyEnvVarRegex.FindStringSubmatch(match)
		if len(matches) < 2 {
			return match
		}
		varName := matches[1]
		if value, ok := os.LookupEnv(varName); ok {
			return value
		}
		return match // Keep original if not found
	})
}

// validate performs basic validation on the policy configuration.
func (cfg *PolicyConfig) validate() error {
	// Validate version
	if cfg.Version == "" {
		return fmt.Errorf("version is required")
	}

	// Validate roles exist
	if len(cfg.Roles) == 0 {
		return fmt.Errorf("at least one role must be defined")
	}

	// Validate role inheritance references
	for roleName, role := range cfg.Roles {
		for _, inheritedRole := range role.Inherits {
			if _, exists := cfg.Roles[inheritedRole]; !exists {
				return fmt.Errorf("role %q inherits from undefined role %q", roleName, inheritedRole)
			}
		}
	}

	// Validate actions in policies
	for collectionName, collectionPolicy := range cfg.Policies {
		for roleName, rolePolicy := range collectionPolicy {
			// Validate role exists (unless it's from a template)
			if rolePolicy.Template == "" {
				if _, exists := cfg.Roles[roleName]; !exists {
					return fmt.Errorf("policy for collection %q references undefined role %q", collectionName, roleName)
				}
			}

			// Validate actions
			for _, action := range rolePolicy.Actions {
				if !ValidActions[action] {
					return fmt.Errorf("invalid action %q in policy for collection %q, role %q", action, collectionName, roleName)
				}
			}

			// Validate mask types
			if rolePolicy.Fields != nil {
				for fieldName, maskType := range rolePolicy.Fields.Mask {
					if !isValidMaskType(maskType) {
						return fmt.Errorf("invalid mask type %q for field %q in collection %q, role %q",
							maskType, fieldName, collectionName, roleName)
					}
				}
			}
		}
	}

	// Validate templates
	for templateName, template := range cfg.Templates {
		for roleName, rolePolicy := range template {
			// Validate actions
			for _, action := range rolePolicy.Actions {
				if !ValidActions[action] {
					return fmt.Errorf("invalid action %q in template %q, role %q", action, templateName, roleName)
				}
			}
		}
	}

	return nil
}

// isValidMaskType checks if a mask type is valid.
func isValidMaskType(mt MaskType) bool {
	switch mt {
	case MaskEmail, MaskPhone, MaskPartial:
		return true
	default:
		return false
	}
}

// resolveRoleInheritance resolves the full inheritance chain for each role.
func (cfg *PolicyConfig) resolveRoleInheritance() error {
	for roleName := range cfg.Roles {
		resolved, err := cfg.resolveInheritanceChain(roleName, make(map[string]bool))
		if err != nil {
			return err
		}
		cfg.Roles[roleName].ResolvedInherits = resolved
	}
	return nil
}

// resolveInheritanceChain recursively resolves inheritance for a role.
func (cfg *PolicyConfig) resolveInheritanceChain(roleName string, visited map[string]bool) ([]string, error) {
	if visited[roleName] {
		return nil, fmt.Errorf("circular inheritance detected for role %q", roleName)
	}
	visited[roleName] = true

	role, exists := cfg.Roles[roleName]
	if !exists {
		return nil, fmt.Errorf("undefined role %q", roleName)
	}

	var resolved []string
	for _, inheritedRole := range role.Inherits {
		// Add the directly inherited role
		resolved = append(resolved, inheritedRole)

		// Recursively resolve inherited role's inheritance
		inheritedChain, err := cfg.resolveInheritanceChain(inheritedRole, copyMap(visited))
		if err != nil {
			return nil, err
		}
		resolved = append(resolved, inheritedChain...)
	}

	// Remove duplicates while preserving order
	return uniqueStrings(resolved), nil
}

// copyMap creates a copy of a map.
func copyMap(m map[string]bool) map[string]bool {
	result := make(map[string]bool, len(m))
	for k, v := range m {
		result[k] = v
	}
	return result
}

// uniqueStrings removes duplicates from a string slice while preserving order.
func uniqueStrings(slice []string) []string {
	seen := make(map[string]bool)
	var result []string
	for _, s := range slice {
		if !seen[s] {
			seen[s] = true
			result = append(result, s)
		}
	}
	return result
}

// resolveTemplates expands template references in policies.
func (cfg *PolicyConfig) resolveTemplates() error {
	for collectionName, collectionPolicy := range cfg.Policies {
		for roleName, rolePolicy := range collectionPolicy {
			if rolePolicy.Template != "" {
				template, exists := cfg.Templates[rolePolicy.Template]
				if !exists {
					return fmt.Errorf("policy for collection %q, role %q references undefined template %q",
						collectionName, roleName, rolePolicy.Template)
				}

				// Find the template role policy
				templateRolePolicy, exists := template[roleName]
				if !exists {
					return fmt.Errorf("template %q does not define policy for role %q (used in collection %q)",
						rolePolicy.Template, roleName, collectionName)
				}

				// Merge template with current policy (current policy overrides template)
				merged := mergeRolePolicies(templateRolePolicy, rolePolicy)
				cfg.Policies[collectionName][roleName] = merged
			}
		}
	}
	return nil
}

// mergeRolePolicies merges a template policy with an override policy.
// The override policy takes precedence for fields that are explicitly set.
func mergeRolePolicies(template, override *RolePolicy) *RolePolicy {
	result := &RolePolicy{
		Template: "", // Clear template reference after resolution
		Actions:  template.Actions,
		When:     template.When,
		Fields:   copyFieldPolicy(template.Fields),
	}

	// Override with explicit values from the override policy
	if len(override.Actions) > 0 {
		result.Actions = override.Actions
	}
	if override.When != "" {
		result.When = override.When
	}
	if override.Fields != nil {
		result.Fields = mergeFieldPolicies(result.Fields, override.Fields)
	}

	return result
}

// copyFieldPolicy creates a deep copy of a FieldPolicy.
func copyFieldPolicy(fp *FieldPolicy) *FieldPolicy {
	if fp == nil {
		return nil
	}
	result := &FieldPolicy{
		Allow:     copyStringSlice(fp.Allow),
		Deny:      copyStringSlice(fp.Deny),
		DenyWrite: copyStringSlice(fp.DenyWrite),
	}
	if fp.Mask != nil {
		result.Mask = make(map[string]MaskType, len(fp.Mask))
		for k, v := range fp.Mask {
			result.Mask[k] = v
		}
	}
	return result
}

// copyStringSlice creates a copy of a string slice.
func copyStringSlice(slice []string) []string {
	if slice == nil {
		return nil
	}
	result := make([]string, len(slice))
	copy(result, slice)
	return result
}

// mergeFieldPolicies merges two field policies.
func mergeFieldPolicies(base, override *FieldPolicy) *FieldPolicy {
	if base == nil {
		return copyFieldPolicy(override)
	}
	if override == nil {
		return base
	}

	result := copyFieldPolicy(base)

	if len(override.Allow) > 0 {
		result.Allow = override.Allow
	}
	if len(override.Deny) > 0 {
		result.Deny = override.Deny
	}
	if len(override.DenyWrite) > 0 {
		result.DenyWrite = override.DenyWrite
	}
	if len(override.Mask) > 0 {
		if result.Mask == nil {
			result.Mask = make(map[string]MaskType)
		}
		for k, v := range override.Mask {
			result.Mask[k] = v
		}
	}

	return result
}

// GetRolePolicy returns the policy for a specific role on a collection.
// It also checks inherited roles if the direct role doesn't have a policy.
func (cfg *PolicyConfig) GetRolePolicy(collection, role string) *RolePolicy {
	collectionPolicy, exists := cfg.Policies[collection]
	if !exists {
		return nil
	}

	// Check direct role policy
	if rolePolicy, exists := collectionPolicy[role]; exists {
		return rolePolicy
	}

	// Check inherited roles
	roleDefinition, exists := cfg.Roles[role]
	if !exists {
		return nil
	}

	for _, inheritedRole := range roleDefinition.ResolvedInherits {
		if rolePolicy, exists := collectionPolicy[inheritedRole]; exists {
			return rolePolicy
		}
	}

	return nil
}

// HasAction checks if a role has a specific action on a collection.
func (cfg *PolicyConfig) HasAction(collection, role string, action Action) bool {
	policy := cfg.GetRolePolicy(collection, role)
	if policy == nil {
		return false
	}

	for _, a := range policy.Actions {
		if a == action {
			return true
		}
	}
	return false
}

// GetAllRoles returns all defined role names.
func (cfg *PolicyConfig) GetAllRoles() []string {
	roles := make([]string, 0, len(cfg.Roles))
	for roleName := range cfg.Roles {
		roles = append(roles, roleName)
	}
	return roles
}

// GetAllCollections returns all collection names with policies.
func (cfg *PolicyConfig) GetAllCollections() []string {
	collections := make([]string, 0, len(cfg.Policies))
	for collectionName := range cfg.Policies {
		collections = append(collections, collectionName)
	}
	return collections
}

// InheritsFrom checks if roleA inherits from roleB (directly or indirectly).
func (cfg *PolicyConfig) InheritsFrom(roleA, roleB string) bool {
	roleDefinition, exists := cfg.Roles[roleA]
	if !exists {
		return false
	}

	for _, inheritedRole := range roleDefinition.ResolvedInherits {
		if inheritedRole == roleB {
			return true
		}
	}
	return false
}

// String returns a string representation of an action.
func (a Action) String() string {
	return string(a)
}

// ParseAction parses a string into an Action.
func ParseAction(s string) (Action, error) {
	action := Action(strings.ToLower(s))
	if !ValidActions[action] {
		return "", fmt.Errorf("invalid action: %s", s)
	}
	return action, nil
}

// String returns a string representation of a mask type.
func (m MaskType) String() string {
	return string(m)
}
