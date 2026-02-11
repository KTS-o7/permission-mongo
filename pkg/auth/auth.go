// Package auth provides JWT authentication and authorization.
package auth

import (
	"github.com/golang-jwt/jwt/v5"
)

// Authenticator handles JWT token validation and claims extraction.
type Authenticator struct {
	signingKey []byte
	// TODO: Add token expiry settings, etc.
}

// NewAuthenticator creates a new authenticator with the given configuration.
func NewAuthenticator(signingKey []byte) *Authenticator {
	return &Authenticator{
		signingKey: signingKey,
	}
}

// Claims represents the JWT claims for a user.
type Claims struct {
	jwt.RegisteredClaims
	UserID   string   `json:"user_id"`
	Roles    []string `json:"roles"`
	OrgID    string   `json:"org_id,omitempty"`
	TenantID string   `json:"tenant_id,omitempty"`
}

// ValidateToken validates a JWT token and returns the claims.
func (a *Authenticator) ValidateToken(tokenString string) (*Claims, error) {
	token, err := jwt.ParseWithClaims(tokenString, &Claims{}, func(token *jwt.Token) (interface{}, error) {
		return a.signingKey, nil
	})
	if err != nil {
		return nil, err
	}

	if claims, ok := token.Claims.(*Claims); ok && token.Valid {
		return claims, nil
	}

	return nil, jwt.ErrTokenInvalidClaims
}
