package auth

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// Test key pair for RS256 testing
var (
	testPrivateKey *rsa.PrivateKey
	testPublicKey  *rsa.PublicKey
	testPublicPEM  string
	testPrivatePEM string
)

func init() {
	// Generate test RSA key pair
	var err error
	testPrivateKey, err = rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		panic(err)
	}
	testPublicKey = &testPrivateKey.PublicKey

	// Encode public key to PEM
	pubBytes, err := x509.MarshalPKIXPublicKey(testPublicKey)
	if err != nil {
		panic(err)
	}
	pubBlock := &pem.Block{
		Type:  "PUBLIC KEY",
		Bytes: pubBytes,
	}
	testPublicPEM = string(pem.EncodeToMemory(pubBlock))

	// Encode private key to PEM
	privBytes := x509.MarshalPKCS1PrivateKey(testPrivateKey)
	privBlock := &pem.Block{
		Type:  "RSA PRIVATE KEY",
		Bytes: privBytes,
	}
	testPrivatePEM = string(pem.EncodeToMemory(privBlock))
}

// createHS256Token creates a test HS256 token
func createHS256Token(claims jwt.MapClaims, secret string) string {
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	tokenString, err := token.SignedString([]byte(secret))
	if err != nil {
		panic(err)
	}
	return tokenString
}

// createRS256Token creates a test RS256 token
func createRS256Token(claims jwt.MapClaims) string {
	token := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
	tokenString, err := token.SignedString(testPrivateKey)
	if err != nil {
		panic(err)
	}
	return tokenString
}

func TestNewJWTValidator_HS256(t *testing.T) {
	config := &JWTConfig{
		Algorithm: "HS256",
		Secret:    "test-secret",
		Issuer:    "test-issuer",
		Audience:  "test-audience",
	}

	validator, err := NewJWTValidator(config)
	if err != nil {
		t.Fatalf("NewJWTValidator failed: %v", err)
	}

	if validator == nil {
		t.Fatal("Expected validator to be non-nil")
	}
	if validator.algorithm != "HS256" {
		t.Errorf("Expected algorithm HS256, got %s", validator.algorithm)
	}
}

func TestNewJWTValidator_RS256(t *testing.T) {
	config := &JWTConfig{
		Algorithm: "RS256",
		PublicKey: testPublicPEM,
		Issuer:    "test-issuer",
		Audience:  "test-audience",
	}

	validator, err := NewJWTValidator(config)
	if err != nil {
		t.Fatalf("NewJWTValidator failed: %v", err)
	}

	if validator == nil {
		t.Fatal("Expected validator to be non-nil")
	}
	if validator.algorithm != "RS256" {
		t.Errorf("Expected algorithm RS256, got %s", validator.algorithm)
	}
}

func TestNewJWTValidator_RS256_FromFile(t *testing.T) {
	// Create a temp file with the public key
	tmpDir := t.TempDir()
	keyFile := filepath.Join(tmpDir, "public.pem")
	if err := os.WriteFile(keyFile, []byte(testPublicPEM), 0600); err != nil {
		t.Fatalf("Failed to write temp key file: %v", err)
	}

	config := &JWTConfig{
		Algorithm:     "RS256",
		PublicKeyFile: keyFile,
	}

	validator, err := NewJWTValidator(config)
	if err != nil {
		t.Fatalf("NewJWTValidator failed: %v", err)
	}

	if validator == nil {
		t.Fatal("Expected validator to be non-nil")
	}
}

func TestNewJWTValidator_NilConfig(t *testing.T) {
	_, err := NewJWTValidator(nil)
	if err == nil {
		t.Fatal("Expected error for nil config")
	}
}

func TestNewJWTValidator_InvalidAlgorithm(t *testing.T) {
	config := &JWTConfig{
		Algorithm: "INVALID",
	}

	_, err := NewJWTValidator(config)
	if err == nil {
		t.Fatal("Expected error for invalid algorithm")
	}
}

func TestNewJWTValidator_HS256_NoSecret(t *testing.T) {
	config := &JWTConfig{
		Algorithm: "HS256",
	}

	_, err := NewJWTValidator(config)
	if err == nil {
		t.Fatal("Expected error for missing secret")
	}
}

func TestNewJWTValidator_RS256_NoKey(t *testing.T) {
	config := &JWTConfig{
		Algorithm: "RS256",
	}

	_, err := NewJWTValidator(config)
	if err == nil {
		t.Fatal("Expected error for missing public key")
	}
}

func TestNewJWTValidator_RS256_InvalidKeyFile(t *testing.T) {
	config := &JWTConfig{
		Algorithm:     "RS256",
		PublicKeyFile: "/nonexistent/path/key.pem",
	}

	_, err := NewJWTValidator(config)
	if err == nil {
		t.Fatal("Expected error for nonexistent key file")
	}
}

func TestValidate_HS256_ValidToken(t *testing.T) {
	secret := "test-secret"
	config := &JWTConfig{
		Algorithm: "HS256",
		Secret:    secret,
		Issuer:    "test-issuer",
		Audience:  "test-audience",
	}

	validator, err := NewJWTValidator(config)
	if err != nil {
		t.Fatalf("NewJWTValidator failed: %v", err)
	}

	now := time.Now()
	claims := jwt.MapClaims{
		"sub":       "user-456",
		"tenant_id": "acme-corp",
		"roles":     []string{"manager"},
		"iat":       now.Unix(),
		"exp":       now.Add(time.Hour).Unix(),
		"iss":       "test-issuer",
		"aud":       []string{"test-audience"},
	}

	token := createHS256Token(claims, secret)
	result, err := validator.Validate(token)
	if err != nil {
		t.Fatalf("Validate failed: %v", err)
	}

	if result.Subject != "user-456" {
		t.Errorf("Expected subject user-456, got %s", result.Subject)
	}
	if result.TenantID != "acme-corp" {
		t.Errorf("Expected tenant_id acme-corp, got %s", result.TenantID)
	}
	if len(result.Roles) != 1 || result.Roles[0] != "manager" {
		t.Errorf("Expected roles [manager], got %v", result.Roles)
	}
	if result.Issuer != "test-issuer" {
		t.Errorf("Expected issuer test-issuer, got %s", result.Issuer)
	}
}

func TestValidate_RS256_ValidToken(t *testing.T) {
	config := &JWTConfig{
		Algorithm: "RS256",
		PublicKey: testPublicPEM,
		Issuer:    "test-issuer",
		Audience:  "test-audience",
	}

	validator, err := NewJWTValidator(config)
	if err != nil {
		t.Fatalf("NewJWTValidator failed: %v", err)
	}

	now := time.Now()
	claims := jwt.MapClaims{
		"sub":        "user-789",
		"tenant_id":  "corp-xyz",
		"roles":      []string{"admin", "editor"},
		"department": "engineering",
		"iat":        now.Unix(),
		"exp":        now.Add(time.Hour).Unix(),
		"iss":        "test-issuer",
		"aud":        []string{"test-audience"},
	}

	token := createRS256Token(claims)
	result, err := validator.Validate(token)
	if err != nil {
		t.Fatalf("Validate failed: %v", err)
	}

	if result.Subject != "user-789" {
		t.Errorf("Expected subject user-789, got %s", result.Subject)
	}
	if result.TenantID != "corp-xyz" {
		t.Errorf("Expected tenant_id corp-xyz, got %s", result.TenantID)
	}
	if len(result.Roles) != 2 {
		t.Errorf("Expected 2 roles, got %d", len(result.Roles))
	}
	// Check extra claim
	dept, ok := result.Extra["department"]
	if !ok {
		t.Error("Expected department in Extra claims")
	} else if dept != "engineering" {
		t.Errorf("Expected department engineering, got %v", dept)
	}
}

func TestValidate_EmptyToken(t *testing.T) {
	config := &JWTConfig{
		Algorithm: "HS256",
		Secret:    "test-secret",
	}

	validator, err := NewJWTValidator(config)
	if err != nil {
		t.Fatalf("NewJWTValidator failed: %v", err)
	}

	_, err = validator.Validate("")
	if err != ErrInvalidToken {
		t.Errorf("Expected ErrInvalidToken, got %v", err)
	}
}

func TestValidate_MalformedToken(t *testing.T) {
	config := &JWTConfig{
		Algorithm: "HS256",
		Secret:    "test-secret",
	}

	validator, err := NewJWTValidator(config)
	if err != nil {
		t.Fatalf("NewJWTValidator failed: %v", err)
	}

	_, err = validator.Validate("not-a-valid-token")
	if err == nil {
		t.Error("Expected error for malformed token")
	}
}

func TestValidate_ExpiredToken(t *testing.T) {
	secret := "test-secret"
	config := &JWTConfig{
		Algorithm: "HS256",
		Secret:    secret,
	}

	validator, err := NewJWTValidator(config)
	if err != nil {
		t.Fatalf("NewJWTValidator failed: %v", err)
	}

	// Create expired token
	claims := jwt.MapClaims{
		"sub": "user-456",
		"iat": time.Now().Add(-2 * time.Hour).Unix(),
		"exp": time.Now().Add(-1 * time.Hour).Unix(),
	}

	token := createHS256Token(claims, secret)
	_, err = validator.Validate(token)
	if err != ErrExpiredToken {
		t.Errorf("Expected ErrExpiredToken, got %v", err)
	}
}

func TestValidate_InvalidSignature(t *testing.T) {
	config := &JWTConfig{
		Algorithm: "HS256",
		Secret:    "correct-secret",
	}

	validator, err := NewJWTValidator(config)
	if err != nil {
		t.Fatalf("NewJWTValidator failed: %v", err)
	}

	// Create token with different secret
	claims := jwt.MapClaims{
		"sub": "user-456",
		"iat": time.Now().Unix(),
		"exp": time.Now().Add(time.Hour).Unix(),
	}

	token := createHS256Token(claims, "wrong-secret")
	_, err = validator.Validate(token)
	if err != ErrInvalidSignature {
		t.Errorf("Expected ErrInvalidSignature, got %v", err)
	}
}

func TestValidate_InvalidIssuer(t *testing.T) {
	secret := "test-secret"
	config := &JWTConfig{
		Algorithm: "HS256",
		Secret:    secret,
		Issuer:    "expected-issuer",
	}

	validator, err := NewJWTValidator(config)
	if err != nil {
		t.Fatalf("NewJWTValidator failed: %v", err)
	}

	claims := jwt.MapClaims{
		"sub": "user-456",
		"iat": time.Now().Unix(),
		"exp": time.Now().Add(time.Hour).Unix(),
		"iss": "wrong-issuer",
	}

	token := createHS256Token(claims, secret)
	_, err = validator.Validate(token)
	if err != ErrInvalidIssuer {
		t.Errorf("Expected ErrInvalidIssuer, got %v", err)
	}
}

func TestValidate_InvalidAudience(t *testing.T) {
	secret := "test-secret"
	config := &JWTConfig{
		Algorithm: "HS256",
		Secret:    secret,
		Audience:  "expected-audience",
	}

	validator, err := NewJWTValidator(config)
	if err != nil {
		t.Fatalf("NewJWTValidator failed: %v", err)
	}

	claims := jwt.MapClaims{
		"sub": "user-456",
		"iat": time.Now().Unix(),
		"exp": time.Now().Add(time.Hour).Unix(),
		"aud": []string{"wrong-audience"},
	}

	token := createHS256Token(claims, secret)
	_, err = validator.Validate(token)
	if err != ErrInvalidAudience {
		t.Errorf("Expected ErrInvalidAudience, got %v", err)
	}
}

func TestValidate_MissingSubject(t *testing.T) {
	secret := "test-secret"
	config := &JWTConfig{
		Algorithm: "HS256",
		Secret:    secret,
	}

	validator, err := NewJWTValidator(config)
	if err != nil {
		t.Fatalf("NewJWTValidator failed: %v", err)
	}

	// Token without subject
	claims := jwt.MapClaims{
		"iat": time.Now().Unix(),
		"exp": time.Now().Add(time.Hour).Unix(),
	}

	token := createHS256Token(claims, secret)
	_, err = validator.Validate(token)
	if err == nil {
		t.Error("Expected error for missing subject")
	}
}

func TestValidate_WrongAlgorithm(t *testing.T) {
	config := &JWTConfig{
		Algorithm: "RS256",
		PublicKey: testPublicPEM,
	}

	validator, err := NewJWTValidator(config)
	if err != nil {
		t.Fatalf("NewJWTValidator failed: %v", err)
	}

	// Create HS256 token but validator expects RS256
	claims := jwt.MapClaims{
		"sub": "user-456",
		"iat": time.Now().Unix(),
		"exp": time.Now().Add(time.Hour).Unix(),
	}

	token := createHS256Token(claims, "some-secret")
	_, err = validator.Validate(token)
	if err == nil {
		t.Error("Expected error for algorithm mismatch")
	}
}

func TestValidate_MultipleAudiences(t *testing.T) {
	secret := "test-secret"
	config := &JWTConfig{
		Algorithm: "HS256",
		Secret:    secret,
		Audience:  "target-audience",
	}

	validator, err := NewJWTValidator(config)
	if err != nil {
		t.Fatalf("NewJWTValidator failed: %v", err)
	}

	// Token with multiple audiences including the expected one
	claims := jwt.MapClaims{
		"sub": "user-456",
		"iat": time.Now().Unix(),
		"exp": time.Now().Add(time.Hour).Unix(),
		"aud": []string{"other-audience", "target-audience", "another-audience"},
	}

	token := createHS256Token(claims, secret)
	result, err := validator.Validate(token)
	if err != nil {
		t.Fatalf("Validate should succeed with multiple audiences: %v", err)
	}
	if result.Subject != "user-456" {
		t.Errorf("Expected subject user-456, got %s", result.Subject)
	}
}

func TestValidate_NoIssuerValidation(t *testing.T) {
	secret := "test-secret"
	config := &JWTConfig{
		Algorithm: "HS256",
		Secret:    secret,
		// No issuer configured - should not validate
	}

	validator, err := NewJWTValidator(config)
	if err != nil {
		t.Fatalf("NewJWTValidator failed: %v", err)
	}

	claims := jwt.MapClaims{
		"sub": "user-456",
		"iat": time.Now().Unix(),
		"exp": time.Now().Add(time.Hour).Unix(),
		"iss": "any-issuer",
	}

	token := createHS256Token(claims, secret)
	result, err := validator.Validate(token)
	if err != nil {
		t.Fatalf("Validate should succeed without issuer validation: %v", err)
	}
	if result.Issuer != "any-issuer" {
		t.Errorf("Expected issuer any-issuer, got %s", result.Issuer)
	}
}

func TestValidate_NoAudienceValidation(t *testing.T) {
	secret := "test-secret"
	config := &JWTConfig{
		Algorithm: "HS256",
		Secret:    secret,
		// No audience configured - should not validate
	}

	validator, err := NewJWTValidator(config)
	if err != nil {
		t.Fatalf("NewJWTValidator failed: %v", err)
	}

	claims := jwt.MapClaims{
		"sub": "user-456",
		"iat": time.Now().Unix(),
		"exp": time.Now().Add(time.Hour).Unix(),
		"aud": []string{"any-audience"},
	}

	token := createHS256Token(claims, secret)
	result, err := validator.Validate(token)
	if err != nil {
		t.Fatalf("Validate should succeed without audience validation: %v", err)
	}
	if len(result.Audience) != 1 || result.Audience[0] != "any-audience" {
		t.Errorf("Expected audience [any-audience], got %v", result.Audience)
	}
}

func TestValidate_CaseInsensitiveAlgorithm(t *testing.T) {
	tests := []struct {
		name      string
		algorithm string
	}{
		{"lowercase", "hs256"},
		{"uppercase", "HS256"},
		{"mixedcase", "Hs256"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			config := &JWTConfig{
				Algorithm: tt.algorithm,
				Secret:    "test-secret",
			}

			validator, err := NewJWTValidator(config)
			if err != nil {
				t.Fatalf("NewJWTValidator failed: %v", err)
			}
			if validator.algorithm != "HS256" {
				t.Errorf("Expected normalized algorithm HS256, got %s", validator.algorithm)
			}
		})
	}
}

func TestValidate_TimestampParsing(t *testing.T) {
	secret := "test-secret"
	config := &JWTConfig{
		Algorithm: "HS256",
		Secret:    secret,
	}

	validator, err := NewJWTValidator(config)
	if err != nil {
		t.Fatalf("NewJWTValidator failed: %v", err)
	}

	now := time.Now()
	exp := now.Add(time.Hour)
	claims := jwt.MapClaims{
		"sub": "user-456",
		"iat": now.Unix(),
		"exp": exp.Unix(),
	}

	token := createHS256Token(claims, secret)
	result, err := validator.Validate(token)
	if err != nil {
		t.Fatalf("Validate failed: %v", err)
	}

	// Check that times are correctly parsed (within a second tolerance)
	if result.IssuedAt.Unix() != now.Unix() {
		t.Errorf("IssuedAt mismatch: expected %d, got %d", now.Unix(), result.IssuedAt.Unix())
	}
	if result.ExpiresAt.Unix() != exp.Unix() {
		t.Errorf("ExpiresAt mismatch: expected %d, got %d", exp.Unix(), result.ExpiresAt.Unix())
	}
}

func TestParseRSAPublicKey_InvalidPEM(t *testing.T) {
	_, err := parseRSAPublicKey([]byte("not valid pem data"))
	if err == nil {
		t.Error("Expected error for invalid PEM data")
	}
}

func TestParseRSAPublicKey_PKCS1Format(t *testing.T) {
	// Create PKCS1 formatted public key
	pubBytes := x509.MarshalPKCS1PublicKey(testPublicKey)
	pubBlock := &pem.Block{
		Type:  "RSA PUBLIC KEY",
		Bytes: pubBytes,
	}
	pkcs1PEM := pem.EncodeToMemory(pubBlock)

	key, err := parseRSAPublicKey(pkcs1PEM)
	if err != nil {
		t.Fatalf("Failed to parse PKCS1 public key: %v", err)
	}
	if key == nil {
		t.Error("Expected non-nil key")
	}
}
