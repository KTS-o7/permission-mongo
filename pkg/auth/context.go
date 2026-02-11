package auth

import (
	"context"
)

// contextKey is a type for context keys to avoid collisions
type contextKey string

const (
	// authContextKey is the key used to store AuthContext in context.Context
	authContextKey contextKey = "auth_context"
)

// AuthContext represents the authenticated user context
type AuthContext struct {
	UserID   string
	TenantID string
	Roles    []string
	Claims   map[string]interface{}
	// These are populated later from hierarchy
	Subordinates  []string
	DirectReports []string
	Ancestors     []string
}

// FromClaims creates AuthContext from JWT claims
func FromClaims(claims *JWTClaims) *AuthContext {
	if claims == nil {
		return nil
	}

	ctx := &AuthContext{
		UserID:   claims.Subject,
		TenantID: claims.TenantID,
		Roles:    claims.Roles,
		Claims:   make(map[string]interface{}),
	}

	// Copy standard claims to Claims map
	ctx.Claims["sub"] = claims.Subject
	ctx.Claims["tenant_id"] = claims.TenantID
	ctx.Claims["roles"] = claims.Roles
	ctx.Claims["iss"] = claims.Issuer
	ctx.Claims["aud"] = claims.Audience

	if !claims.IssuedAt.IsZero() {
		ctx.Claims["iat"] = claims.IssuedAt.Unix()
	}
	if !claims.ExpiresAt.IsZero() {
		ctx.Claims["exp"] = claims.ExpiresAt.Unix()
	}

	// Copy extra claims
	for k, v := range claims.Extra {
		ctx.Claims[k] = v
	}

	return ctx
}

// HasRole checks if user has a specific role
func (ctx *AuthContext) HasRole(role string) bool {
	if ctx == nil || ctx.Roles == nil {
		return false
	}
	for _, r := range ctx.Roles {
		if r == role {
			return true
		}
	}
	return false
}

// HasAnyRole checks if user has any of the roles
func (ctx *AuthContext) HasAnyRole(roles ...string) bool {
	if ctx == nil || ctx.Roles == nil {
		return false
	}
	for _, role := range roles {
		if ctx.HasRole(role) {
			return true
		}
	}
	return false
}

// HasAllRoles checks if user has all of the specified roles
func (ctx *AuthContext) HasAllRoles(roles ...string) bool {
	if ctx == nil || ctx.Roles == nil {
		return false
	}
	for _, role := range roles {
		if !ctx.HasRole(role) {
			return false
		}
	}
	return true
}

// GetClaim gets a custom claim by key
func (ctx *AuthContext) GetClaim(key string) (interface{}, bool) {
	if ctx == nil || ctx.Claims == nil {
		return nil, false
	}
	v, ok := ctx.Claims[key]
	return v, ok
}

// GetClaimString gets a string claim by key
func (ctx *AuthContext) GetClaimString(key string) (string, bool) {
	v, ok := ctx.GetClaim(key)
	if !ok {
		return "", false
	}
	s, ok := v.(string)
	return s, ok
}

// GetClaimStringSlice gets a string slice claim by key
func (ctx *AuthContext) GetClaimStringSlice(key string) ([]string, bool) {
	v, ok := ctx.GetClaim(key)
	if !ok {
		return nil, false
	}

	// Try direct conversion first
	if ss, ok := v.([]string); ok {
		return ss, true
	}

	// Try conversion from []interface{}
	if arr, ok := v.([]interface{}); ok {
		result := make([]string, 0, len(arr))
		for _, item := range arr {
			if s, ok := item.(string); ok {
				result = append(result, s)
			}
		}
		return result, true
	}

	return nil, false
}

// IsSubordinate checks if the given user ID is a subordinate of the authenticated user
func (ctx *AuthContext) IsSubordinate(userID string) bool {
	if ctx == nil || ctx.Subordinates == nil {
		return false
	}
	for _, sub := range ctx.Subordinates {
		if sub == userID {
			return true
		}
	}
	return false
}

// IsDirectReport checks if the given user ID is a direct report of the authenticated user
func (ctx *AuthContext) IsDirectReport(userID string) bool {
	if ctx == nil || ctx.DirectReports == nil {
		return false
	}
	for _, dr := range ctx.DirectReports {
		if dr == userID {
			return true
		}
	}
	return false
}

// IsAncestor checks if the given user ID is an ancestor of the authenticated user
func (ctx *AuthContext) IsAncestor(userID string) bool {
	if ctx == nil || ctx.Ancestors == nil {
		return false
	}
	for _, ancestor := range ctx.Ancestors {
		if ancestor == userID {
			return true
		}
	}
	return false
}

// SetHierarchy populates the hierarchy fields from the provided data
func (ctx *AuthContext) SetHierarchy(subordinates, directReports, ancestors []string) {
	if ctx == nil {
		return
	}
	ctx.Subordinates = subordinates
	ctx.DirectReports = directReports
	ctx.Ancestors = ancestors
}

// NewContext creates a new context.Context with the AuthContext attached
func NewContext(parent context.Context, authCtx *AuthContext) context.Context {
	return context.WithValue(parent, authContextKey, authCtx)
}

// FromContext extracts the AuthContext from a context.Context
func FromContext(ctx context.Context) (*AuthContext, bool) {
	authCtx, ok := ctx.Value(authContextKey).(*AuthContext)
	return authCtx, ok
}

// MustFromContext extracts the AuthContext from a context.Context or panics if not found
func MustFromContext(ctx context.Context) *AuthContext {
	authCtx, ok := FromContext(ctx)
	if !ok {
		panic("auth: AuthContext not found in context")
	}
	return authCtx
}
