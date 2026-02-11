// Package auth provides JWT authentication and authorization.
package auth

import (
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// Error types for JWT validation
var (
	ErrInvalidToken     = errors.New("invalid token")
	ErrExpiredToken     = errors.New("token has expired")
	ErrInvalidSignature = errors.New("invalid signature")
	ErrInvalidIssuer    = errors.New("invalid issuer")
	ErrInvalidAudience  = errors.New("invalid audience")
	ErrMissingClaims    = errors.New("missing required claims")
	ErrInvalidAlgorithm = errors.New("invalid algorithm")
	ErrInvalidKey       = errors.New("invalid key configuration")
)

// JWTConfig holds JWT configuration
type JWTConfig struct {
	Algorithm     string // RS256 or HS256
	PublicKeyFile string // Path to public key PEM file (for RS256)
	PublicKey     string // PEM encoded public key (alternative to file, for RS256)
	Secret        string // Shared secret (for HS256)
	Issuer        string // Expected issuer
	Audience      string // Expected audience
}

// JWTClaims represents validated JWT claims
type JWTClaims struct {
	Subject   string                 `json:"sub"`
	TenantID  string                 `json:"tenant_id"`
	Roles     []string               `json:"roles"`
	IssuedAt  time.Time              `json:"iat"`
	ExpiresAt time.Time              `json:"exp"`
	Issuer    string                 `json:"iss"`
	Audience  []string               `json:"aud"`
	Extra     map[string]interface{} `json:"-"` // Additional claims
}

// internalJWTClaims is the internal claims type used for JWT parsing
type internalJWTClaims struct {
	jwt.RegisteredClaims
	TenantID   string                 `json:"tenant_id"`
	Roles      []string               `json:"roles"`
	Department string                 `json:"department,omitempty"`
	Extra      map[string]interface{} `json:"-"`
}

// JWTValidator validates JWT tokens
type JWTValidator struct {
	algorithm string
	publicKey *rsa.PublicKey // For RS256
	secret    []byte         // For HS256
	issuer    string
	audience  string
}

// NewJWTValidator creates a new JWT validator from configuration
func NewJWTValidator(config *JWTConfig) (*JWTValidator, error) {
	if config == nil {
		return nil, fmt.Errorf("%w: config is nil", ErrInvalidKey)
	}

	algorithm := strings.ToUpper(config.Algorithm)
	if algorithm != "RS256" && algorithm != "HS256" {
		return nil, fmt.Errorf("%w: must be RS256 or HS256", ErrInvalidAlgorithm)
	}

	v := &JWTValidator{
		algorithm: algorithm,
		issuer:    config.Issuer,
		audience:  config.Audience,
	}

	switch algorithm {
	case "RS256":
		publicKey, err := loadPublicKey(config)
		if err != nil {
			return nil, err
		}
		v.publicKey = publicKey
	case "HS256":
		if config.Secret == "" {
			return nil, fmt.Errorf("%w: secret is required for HS256", ErrInvalidKey)
		}
		v.secret = []byte(config.Secret)
	}

	return v, nil
}

// loadPublicKey loads the RSA public key from config
func loadPublicKey(config *JWTConfig) (*rsa.PublicKey, error) {
	var pemData []byte
	var err error

	// Try to load from file first
	if config.PublicKeyFile != "" {
		pemData, err = os.ReadFile(config.PublicKeyFile)
		if err != nil {
			return nil, fmt.Errorf("%w: failed to read public key file: %v", ErrInvalidKey, err)
		}
	} else if config.PublicKey != "" {
		// Use PEM string directly
		pemData = []byte(config.PublicKey)
	} else {
		return nil, fmt.Errorf("%w: public key or public key file is required for RS256", ErrInvalidKey)
	}

	return parseRSAPublicKey(pemData)
}

// parseRSAPublicKey parses a PEM encoded RSA public key
func parseRSAPublicKey(pemData []byte) (*rsa.PublicKey, error) {
	block, _ := pem.Decode(pemData)
	if block == nil {
		return nil, fmt.Errorf("%w: failed to decode PEM block", ErrInvalidKey)
	}

	// Try parsing as PKIX public key first (most common format)
	pub, err := x509.ParsePKIXPublicKey(block.Bytes)
	if err == nil {
		rsaPub, ok := pub.(*rsa.PublicKey)
		if !ok {
			return nil, fmt.Errorf("%w: key is not RSA", ErrInvalidKey)
		}
		return rsaPub, nil
	}

	// Try parsing as PKCS1 public key
	rsaPub, err := x509.ParsePKCS1PublicKey(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("%w: failed to parse public key: %v", ErrInvalidKey, err)
	}

	return rsaPub, nil
}

// Validate validates a JWT token and returns claims
func (v *JWTValidator) Validate(tokenString string) (*JWTClaims, error) {
	if tokenString == "" {
		return nil, ErrInvalidToken
	}

	// Parse the token
	token, err := jwt.ParseWithClaims(tokenString, &internalJWTClaims{}, v.keyFunc)
	if err != nil {
		return nil, v.mapError(err)
	}

	if !token.Valid {
		return nil, ErrInvalidToken
	}

	// Extract claims
	jwtClaims, ok := token.Claims.(*internalJWTClaims)
	if !ok {
		return nil, ErrInvalidToken
	}

	// Validate issuer if configured
	if v.issuer != "" {
		if jwtClaims.Issuer != v.issuer {
			return nil, ErrInvalidIssuer
		}
	}

	// Validate audience if configured
	if v.audience != "" {
		if !v.hasAudience(jwtClaims.Audience) {
			return nil, ErrInvalidAudience
		}
	}

	// Validate required claims
	if jwtClaims.Subject == "" {
		return nil, fmt.Errorf("%w: sub claim is required", ErrMissingClaims)
	}

	// Convert to our JWTClaims type
	claims := &JWTClaims{
		Subject:  jwtClaims.Subject,
		TenantID: jwtClaims.TenantID,
		Roles:    jwtClaims.Roles,
		Issuer:   jwtClaims.Issuer,
		Audience: jwtClaims.Audience,
		Extra:    make(map[string]interface{}),
	}

	// Convert times
	if jwtClaims.IssuedAt != nil {
		claims.IssuedAt = jwtClaims.IssuedAt.Time
	}
	if jwtClaims.ExpiresAt != nil {
		claims.ExpiresAt = jwtClaims.ExpiresAt.Time
	}

	// Add extra claims (like department)
	if jwtClaims.Department != "" {
		claims.Extra["department"] = jwtClaims.Department
	}

	return claims, nil
}

// keyFunc returns the key for JWT validation
func (v *JWTValidator) keyFunc(token *jwt.Token) (interface{}, error) {
	// Verify the signing method
	switch v.algorithm {
	case "RS256":
		if _, ok := token.Method.(*jwt.SigningMethodRSA); !ok {
			return nil, fmt.Errorf("%w: expected RS256, got %v", ErrInvalidAlgorithm, token.Header["alg"])
		}
		return v.publicKey, nil
	case "HS256":
		if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("%w: expected HS256, got %v", ErrInvalidAlgorithm, token.Header["alg"])
		}
		return v.secret, nil
	default:
		return nil, ErrInvalidAlgorithm
	}
}

// hasAudience checks if the expected audience is in the token audiences
func (v *JWTValidator) hasAudience(audiences []string) bool {
	for _, aud := range audiences {
		if aud == v.audience {
			return true
		}
	}
	return false
}

// mapError maps JWT library errors to our error types
func (v *JWTValidator) mapError(err error) error {
	if errors.Is(err, jwt.ErrTokenExpired) {
		return ErrExpiredToken
	}
	if errors.Is(err, jwt.ErrSignatureInvalid) {
		return ErrInvalidSignature
	}
	if errors.Is(err, jwt.ErrTokenMalformed) {
		return ErrInvalidToken
	}
	if errors.Is(err, jwt.ErrTokenNotValidYet) {
		return ErrInvalidToken
	}
	// Check for algorithm mismatch
	if strings.Contains(err.Error(), "signing method") {
		return ErrInvalidAlgorithm
	}
	// Default to invalid token
	return fmt.Errorf("%w: %v", ErrInvalidToken, err)
}
