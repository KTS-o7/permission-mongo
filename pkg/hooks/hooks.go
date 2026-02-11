// Package hooks provides pre and post operation hook execution.
package hooks

import "context"

// Manager manages hook registration and execution.
type Manager struct {
	preHooks  map[string][]Hook
	postHooks map[string][]Hook
}

// NewManager creates a new hook manager.
func NewManager() *Manager {
	return &Manager{
		preHooks:  make(map[string][]Hook),
		postHooks: make(map[string][]Hook),
	}
}

// Hook represents a hook function.
type Hook func(ctx context.Context, event *HookEvent) error

// HookEvent provides context for hook execution.
type HookEvent struct {
	Collection string
	Action     string // create, read, update, delete
	UserID     string
	Before     map[string]interface{}
	After      map[string]interface{}
	Metadata   map[string]interface{}
}

// RegisterPre registers a pre-operation hook.
func (m *Manager) RegisterPre(collection, action string, hook Hook) {
	key := collection + ":" + action
	m.preHooks[key] = append(m.preHooks[key], hook)
}

// RegisterPost registers a post-operation hook.
func (m *Manager) RegisterPost(collection, action string, hook Hook) {
	key := collection + ":" + action
	m.postHooks[key] = append(m.postHooks[key], hook)
}

// ExecutePre executes all pre-operation hooks.
func (m *Manager) ExecutePre(ctx context.Context, event *HookEvent) error {
	// TODO: Implement hook execution
	return nil
}

// ExecutePost executes all post-operation hooks.
func (m *Manager) ExecutePost(ctx context.Context, event *HookEvent) error {
	// TODO: Implement hook execution
	return nil
}
