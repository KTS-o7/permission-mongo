package api

import (
	"testing"

	"github.com/permission-mongo/permission-mongo/pkg/auth"
	"github.com/valyala/fasthttp"
)

func TestAuthContext(t *testing.T) {
	ctx := &fasthttp.RequestCtx{}

	// Initially nil
	if GetAuthContext(ctx) != nil {
		t.Error("expected nil auth context initially")
	}

	// Set auth context
	authCtx := &auth.AuthContext{
		UserID:   "user123",
		TenantID: "tenant456",
		Roles:    []string{"admin", "user"},
	}
	SetAuthContext(ctx, authCtx)

	// Retrieve auth context
	retrieved := GetAuthContext(ctx)
	if retrieved == nil {
		t.Fatal("expected non-nil auth context")
	}

	if retrieved.UserID != "user123" {
		t.Errorf("expected user ID %q, got %q", "user123", retrieved.UserID)
	}

	if retrieved.TenantID != "tenant456" {
		t.Errorf("expected tenant ID %q, got %q", "tenant456", retrieved.TenantID)
	}

	if len(retrieved.Roles) != 2 {
		t.Errorf("expected 2 roles, got %d", len(retrieved.Roles))
	}
}

func TestRequestID(t *testing.T) {
	ctx := &fasthttp.RequestCtx{}

	// Initially empty
	if GetRequestID(ctx) != "" {
		t.Error("expected empty request ID initially")
	}

	// Set request ID
	SetRequestID(ctx, "req-123")

	// Retrieve request ID
	if GetRequestID(ctx) != "req-123" {
		t.Errorf("expected request ID %q, got %q", "req-123", GetRequestID(ctx))
	}
}

func TestPathParams(t *testing.T) {
	ctx := &fasthttp.RequestCtx{}

	// Initially empty
	if GetPathParam(ctx, "id") != "" {
		t.Error("expected empty path param initially")
	}

	// Set path params
	SetPathParam(ctx, "collection", "users")
	SetPathParam(ctx, "id", "123")
	SetPathParam(ctx, "v", "5")

	// Retrieve path params
	if GetPathParam(ctx, "collection") != "users" {
		t.Errorf("expected collection %q, got %q", "users", GetPathParam(ctx, "collection"))
	}

	if GetPathParam(ctx, "id") != "123" {
		t.Errorf("expected id %q, got %q", "123", GetPathParam(ctx, "id"))
	}

	if GetPathParam(ctx, "v") != "5" {
		t.Errorf("expected v %q, got %q", "5", GetPathParam(ctx, "v"))
	}

	// Non-existent param
	if GetPathParam(ctx, "nonexistent") != "" {
		t.Error("expected empty for non-existent param")
	}

	// Get all params
	params := GetPathParams(ctx)
	if len(params) != 3 {
		t.Errorf("expected 3 params, got %d", len(params))
	}
}

func TestPathParamHelpers(t *testing.T) {
	ctx := &fasthttp.RequestCtx{}

	SetPathParam(ctx, "collection", "users")
	SetPathParam(ctx, "id", "doc123")
	SetPathParam(ctx, "v", "5")
	SetPathParam(ctx, "v1", "3")
	SetPathParam(ctx, "v2", "7")

	if PathParamCollection(ctx) != "users" {
		t.Errorf("expected collection %q, got %q", "users", PathParamCollection(ctx))
	}

	if PathParamID(ctx) != "doc123" {
		t.Errorf("expected id %q, got %q", "doc123", PathParamID(ctx))
	}

	if PathParamVersion(ctx) != "5" {
		t.Errorf("expected version %q, got %q", "5", PathParamVersion(ctx))
	}

	if PathParamVersionV1(ctx) != "3" {
		t.Errorf("expected v1 %q, got %q", "3", PathParamVersionV1(ctx))
	}

	if PathParamVersionV2(ctx) != "7" {
		t.Errorf("expected v2 %q, got %q", "7", PathParamVersionV2(ctx))
	}
}

func TestCollection(t *testing.T) {
	ctx := &fasthttp.RequestCtx{}

	// Initially empty
	if GetCollection(ctx) != "" {
		t.Error("expected empty collection initially")
	}

	// Set collection
	SetCollection(ctx, "users")

	// Retrieve collection
	if GetCollection(ctx) != "users" {
		t.Errorf("expected collection %q, got %q", "users", GetCollection(ctx))
	}
}

func TestPathParams_MultipleSets(t *testing.T) {
	ctx := &fasthttp.RequestCtx{}

	// Set initial params
	SetPathParam(ctx, "a", "1")
	SetPathParam(ctx, "b", "2")

	// Override a param
	SetPathParam(ctx, "a", "new")

	if GetPathParam(ctx, "a") != "new" {
		t.Errorf("expected param a to be %q, got %q", "new", GetPathParam(ctx, "a"))
	}

	if GetPathParam(ctx, "b") != "2" {
		t.Errorf("expected param b to be %q, got %q", "2", GetPathParam(ctx, "b"))
	}
}

func BenchmarkSetPathParam(b *testing.B) {
	ctx := &fasthttp.RequestCtx{}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		SetPathParam(ctx, "id", "123")
	}
}

func BenchmarkGetPathParam(b *testing.B) {
	ctx := &fasthttp.RequestCtx{}
	SetPathParam(ctx, "id", "123")

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		GetPathParam(ctx, "id")
	}
}
