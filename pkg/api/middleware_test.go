package api

import (
	"strings"
	"testing"
	"time"

	"github.com/permission-mongo/permission-mongo/pkg/auth"
	"github.com/valyala/fasthttp"
)

func TestRequestIDMiddleware(t *testing.T) {
	mw := RequestIDMiddleware()

	t.Run("generates request ID when not provided", func(t *testing.T) {
		handler := mw(func(ctx *fasthttp.RequestCtx) {
			ctx.SetStatusCode(200)
		})

		ctx := &fasthttp.RequestCtx{}
		ctx.Request.Header.SetMethod("GET")
		ctx.Request.SetRequestURI("/test")

		handler(ctx)

		requestID := GetRequestID(ctx)
		if requestID == "" {
			t.Error("expected request ID to be generated")
		}

		headerID := string(ctx.Response.Header.Peek("X-Request-ID"))
		if headerID != requestID {
			t.Errorf("expected header X-Request-ID to match context, got %q vs %q", headerID, requestID)
		}
	})

	t.Run("uses provided request ID", func(t *testing.T) {
		handler := mw(func(ctx *fasthttp.RequestCtx) {
			ctx.SetStatusCode(200)
		})

		ctx := &fasthttp.RequestCtx{}
		ctx.Request.Header.SetMethod("GET")
		ctx.Request.SetRequestURI("/test")
		ctx.Request.Header.Set("X-Request-ID", "my-custom-id")

		handler(ctx)

		requestID := GetRequestID(ctx)
		if requestID != "my-custom-id" {
			t.Errorf("expected request ID %q, got %q", "my-custom-id", requestID)
		}
	})
}

func TestRecoveryMiddleware(t *testing.T) {
	mw := RecoveryMiddleware()

	t.Run("recovers from panic", func(t *testing.T) {
		handler := mw(func(ctx *fasthttp.RequestCtx) {
			panic("test panic")
		})

		ctx := &fasthttp.RequestCtx{}
		ctx.Request.Header.SetMethod("GET")
		ctx.Request.SetRequestURI("/test")

		// Should not panic
		handler(ctx)

		if ctx.Response.StatusCode() != 500 {
			t.Errorf("expected status 500, got %d", ctx.Response.StatusCode())
		}
	})

	t.Run("does not affect normal requests", func(t *testing.T) {
		handler := mw(func(ctx *fasthttp.RequestCtx) {
			ctx.SetStatusCode(200)
			ctx.SetBodyString("ok")
		})

		ctx := &fasthttp.RequestCtx{}
		ctx.Request.Header.SetMethod("GET")
		ctx.Request.SetRequestURI("/test")

		handler(ctx)

		if ctx.Response.StatusCode() != 200 {
			t.Errorf("expected status 200, got %d", ctx.Response.StatusCode())
		}

		body := string(ctx.Response.Body())
		if body != "ok" {
			t.Errorf("expected body %q, got %q", "ok", body)
		}
	})
}

func TestCORSMiddleware(t *testing.T) {
	tests := []struct {
		name              string
		allowedOrigins    []string
		requestOrigin     string
		method            string
		expectedOrigin    string
		expectedNoOrigin  bool
		expectedNoContent bool
	}{
		{
			name:           "allow all origins",
			allowedOrigins: []string{"*"},
			requestOrigin:  "http://example.com",
			method:         "GET",
			expectedOrigin: "*",
		},
		{
			name:           "allow specific origin",
			allowedOrigins: []string{"http://example.com"},
			requestOrigin:  "http://example.com",
			method:         "GET",
			expectedOrigin: "http://example.com",
		},
		{
			name:             "reject unknown origin",
			allowedOrigins:   []string{"http://example.com"},
			requestOrigin:    "http://evil.com",
			method:           "GET",
			expectedNoOrigin: true,
		},
		{
			name:              "preflight request",
			allowedOrigins:    []string{"*"},
			requestOrigin:     "http://example.com",
			method:            "OPTIONS",
			expectedOrigin:    "*",
			expectedNoContent: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mw := CORSMiddleware(tt.allowedOrigins)
			handler := mw(func(ctx *fasthttp.RequestCtx) {
				ctx.SetStatusCode(200)
				ctx.SetBodyString("ok")
			})

			ctx := &fasthttp.RequestCtx{}
			ctx.Request.Header.SetMethod(tt.method)
			ctx.Request.SetRequestURI("/test")
			ctx.Request.Header.Set("Origin", tt.requestOrigin)

			handler(ctx)

			origin := string(ctx.Response.Header.Peek("Access-Control-Allow-Origin"))

			if tt.expectedNoOrigin {
				if origin != "" {
					t.Errorf("expected no origin header, got %q", origin)
				}
			} else {
				if origin != tt.expectedOrigin {
					t.Errorf("expected origin %q, got %q", tt.expectedOrigin, origin)
				}
			}

			if tt.expectedNoContent {
				if ctx.Response.StatusCode() != 204 {
					t.Errorf("expected status 204, got %d", ctx.Response.StatusCode())
				}
			}
		})
	}
}

func TestContentTypeMiddleware(t *testing.T) {
	mw := ContentTypeMiddleware()

	tests := []struct {
		name           string
		method         string
		contentType    string
		expectedStatus int
	}{
		{
			name:           "GET without content-type",
			method:         "GET",
			contentType:    "",
			expectedStatus: 200,
		},
		{
			name:           "POST with application/json",
			method:         "POST",
			contentType:    "application/json",
			expectedStatus: 200,
		},
		{
			name:           "POST with application/json; charset=utf-8",
			method:         "POST",
			contentType:    "application/json; charset=utf-8",
			expectedStatus: 200,
		},
		{
			name:           "POST without content-type",
			method:         "POST",
			contentType:    "",
			expectedStatus: 200, // Empty content-type is allowed
		},
		{
			name:           "POST with text/plain",
			method:         "POST",
			contentType:    "text/plain",
			expectedStatus: 400,
		},
		{
			name:           "PUT with wrong content-type",
			method:         "PUT",
			contentType:    "text/html",
			expectedStatus: 400,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			handler := mw(func(ctx *fasthttp.RequestCtx) {
				ctx.SetStatusCode(200)
			})

			ctx := &fasthttp.RequestCtx{}
			ctx.Request.Header.SetMethod(tt.method)
			ctx.Request.SetRequestURI("/test")
			if tt.contentType != "" {
				ctx.Request.Header.SetContentType(tt.contentType)
			}

			handler(ctx)

			if ctx.Response.StatusCode() != tt.expectedStatus {
				t.Errorf("expected status %d, got %d", tt.expectedStatus, ctx.Response.StatusCode())
			}
		})
	}
}

func TestTenantMiddleware(t *testing.T) {
	mw := TenantMiddleware()

	t.Run("rejects request without auth context", func(t *testing.T) {
		handler := mw(func(ctx *fasthttp.RequestCtx) {
			ctx.SetStatusCode(200)
		})

		ctx := &fasthttp.RequestCtx{}
		ctx.Request.Header.SetMethod("GET")
		ctx.Request.SetRequestURI("/test")

		handler(ctx)

		if ctx.Response.StatusCode() != 401 {
			t.Errorf("expected status 401, got %d", ctx.Response.StatusCode())
		}
	})

	t.Run("rejects request without tenant ID", func(t *testing.T) {
		handler := mw(func(ctx *fasthttp.RequestCtx) {
			ctx.SetStatusCode(200)
		})

		ctx := &fasthttp.RequestCtx{}
		ctx.Request.Header.SetMethod("GET")
		ctx.Request.SetRequestURI("/test")

		// Set auth context without tenant ID
		authCtx := &auth.AuthContext{
			UserID: "user123",
		}
		SetAuthContext(ctx, authCtx)

		handler(ctx)

		if ctx.Response.StatusCode() != 403 {
			t.Errorf("expected status 403, got %d", ctx.Response.StatusCode())
		}
	})

	t.Run("allows request with tenant ID", func(t *testing.T) {
		handler := mw(func(ctx *fasthttp.RequestCtx) {
			ctx.SetStatusCode(200)
		})

		ctx := &fasthttp.RequestCtx{}
		ctx.Request.Header.SetMethod("GET")
		ctx.Request.SetRequestURI("/test")

		// Set auth context with tenant ID
		authCtx := &auth.AuthContext{
			UserID:   "user123",
			TenantID: "tenant456",
		}
		SetAuthContext(ctx, authCtx)

		handler(ctx)

		if ctx.Response.StatusCode() != 200 {
			t.Errorf("expected status 200, got %d", ctx.Response.StatusCode())
		}
	})
}

func TestChainMiddleware(t *testing.T) {
	var order []string

	mw1 := func(next fasthttp.RequestHandler) fasthttp.RequestHandler {
		return func(ctx *fasthttp.RequestCtx) {
			order = append(order, "mw1-before")
			next(ctx)
			order = append(order, "mw1-after")
		}
	}

	mw2 := func(next fasthttp.RequestHandler) fasthttp.RequestHandler {
		return func(ctx *fasthttp.RequestCtx) {
			order = append(order, "mw2-before")
			next(ctx)
			order = append(order, "mw2-after")
		}
	}

	chain := ChainMiddleware(mw1, mw2)
	handler := chain(func(ctx *fasthttp.RequestCtx) {
		order = append(order, "handler")
		ctx.SetStatusCode(200)
	})

	ctx := &fasthttp.RequestCtx{}
	ctx.Request.Header.SetMethod("GET")
	ctx.Request.SetRequestURI("/test")

	handler(ctx)

	expected := []string{"mw1-before", "mw2-before", "handler", "mw2-after", "mw1-after"}
	if len(order) != len(expected) {
		t.Errorf("expected %d calls, got %d", len(expected), len(order))
		return
	}

	for i, v := range expected {
		if order[i] != v {
			t.Errorf("at position %d: expected %q, got %q", i, v, order[i])
		}
	}
}

func TestHealthCheckBypass(t *testing.T) {
	var middlewareApplied bool

	mw := func(next fasthttp.RequestHandler) fasthttp.RequestHandler {
		return func(ctx *fasthttp.RequestCtx) {
			middlewareApplied = true
			next(ctx)
		}
	}

	bypass := HealthCheckBypass(mw, "/health", "/ready")
	handler := bypass(func(ctx *fasthttp.RequestCtx) {
		ctx.SetStatusCode(200)
	})

	tests := []struct {
		path                    string
		expectMiddlewareApplied bool
	}{
		{"/health", false},
		{"/ready", false},
		{"/api/users", true},
		{"/other", true},
	}

	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			middlewareApplied = false

			ctx := &fasthttp.RequestCtx{}
			ctx.Request.Header.SetMethod("GET")
			ctx.Request.SetRequestURI(tt.path)

			handler(ctx)

			if middlewareApplied != tt.expectMiddlewareApplied {
				t.Errorf("expected middleware applied=%v, got %v", tt.expectMiddlewareApplied, middlewareApplied)
			}
		})
	}
}

func TestTimeoutMiddleware(t *testing.T) {
	mw := TimeoutMiddleware(5 * time.Second)

	handler := mw(func(ctx *fasthttp.RequestCtx) {
		deadline := ctx.UserValue("request_deadline")
		if deadline == nil {
			t.Error("expected request deadline to be set")
		}
		ctx.SetStatusCode(200)
	})

	ctx := &fasthttp.RequestCtx{}
	ctx.Request.Header.SetMethod("GET")
	ctx.Request.SetRequestURI("/test")

	handler(ctx)

	if ctx.Response.StatusCode() != 200 {
		t.Errorf("expected status 200, got %d", ctx.Response.StatusCode())
	}
}

func TestLoggingMiddleware(t *testing.T) {
	mw := LoggingMiddleware()

	handler := mw(func(ctx *fasthttp.RequestCtx) {
		ctx.SetStatusCode(200)
		ctx.SetBodyString("ok")
	})

	ctx := &fasthttp.RequestCtx{}
	ctx.Request.Header.SetMethod("GET")
	ctx.Request.SetRequestURI("/test")

	// Just verify it doesn't panic and processes the request
	handler(ctx)

	if ctx.Response.StatusCode() != 200 {
		t.Errorf("expected status 200, got %d", ctx.Response.StatusCode())
	}
}

// Test helper for creating test JWT
func createTestJWTConfig() *auth.JWTConfig {
	return &auth.JWTConfig{
		Algorithm: "HS256",
		Secret:    "test-secret-key-that-is-at-least-32-bytes",
	}
}

func TestAuthMiddleware_MissingHeader(t *testing.T) {
	cfg := createTestJWTConfig()
	validator, _ := auth.NewJWTValidator(cfg)
	mw := AuthMiddleware(validator)

	handler := mw(func(ctx *fasthttp.RequestCtx) {
		ctx.SetStatusCode(200)
	})

	ctx := &fasthttp.RequestCtx{}
	ctx.Request.Header.SetMethod("GET")
	ctx.Request.SetRequestURI("/test")

	handler(ctx)

	if ctx.Response.StatusCode() != 401 {
		t.Errorf("expected status 401, got %d", ctx.Response.StatusCode())
	}

	body := string(ctx.Response.Body())
	if !strings.Contains(body, "missing authorization header") {
		t.Errorf("expected error message about missing header, got %s", body)
	}
}

func TestAuthMiddleware_InvalidFormat(t *testing.T) {
	cfg := createTestJWTConfig()
	validator, _ := auth.NewJWTValidator(cfg)
	mw := AuthMiddleware(validator)

	handler := mw(func(ctx *fasthttp.RequestCtx) {
		ctx.SetStatusCode(200)
	})

	ctx := &fasthttp.RequestCtx{}
	ctx.Request.Header.SetMethod("GET")
	ctx.Request.SetRequestURI("/test")
	ctx.Request.Header.Set("Authorization", "Basic token")

	handler(ctx)

	if ctx.Response.StatusCode() != 401 {
		t.Errorf("expected status 401, got %d", ctx.Response.StatusCode())
	}

	body := string(ctx.Response.Body())
	if !strings.Contains(body, "invalid authorization header format") {
		t.Errorf("expected error message about invalid format, got %s", body)
	}
}

func TestAuthMiddleware_EmptyToken(t *testing.T) {
	cfg := createTestJWTConfig()
	validator, _ := auth.NewJWTValidator(cfg)
	mw := AuthMiddleware(validator)

	handler := mw(func(ctx *fasthttp.RequestCtx) {
		ctx.SetStatusCode(200)
	})

	ctx := &fasthttp.RequestCtx{}
	ctx.Request.Header.SetMethod("GET")
	ctx.Request.SetRequestURI("/test")
	ctx.Request.Header.Set("Authorization", "Bearer ")

	handler(ctx)

	if ctx.Response.StatusCode() != 401 {
		t.Errorf("expected status 401, got %d", ctx.Response.StatusCode())
	}
}

func TestOptionalAuthMiddleware(t *testing.T) {
	cfg := createTestJWTConfig()
	validator, _ := auth.NewJWTValidator(cfg)
	mw := OptionalAuthMiddleware(validator)

	t.Run("continues without auth header", func(t *testing.T) {
		handler := mw(func(ctx *fasthttp.RequestCtx) {
			authCtx := GetAuthContext(ctx)
			if authCtx != nil {
				t.Error("expected nil auth context")
			}
			ctx.SetStatusCode(200)
		})

		ctx := &fasthttp.RequestCtx{}
		ctx.Request.Header.SetMethod("GET")
		ctx.Request.SetRequestURI("/test")

		handler(ctx)

		if ctx.Response.StatusCode() != 200 {
			t.Errorf("expected status 200, got %d", ctx.Response.StatusCode())
		}
	})

	t.Run("continues with invalid token", func(t *testing.T) {
		handler := mw(func(ctx *fasthttp.RequestCtx) {
			authCtx := GetAuthContext(ctx)
			if authCtx != nil {
				t.Error("expected nil auth context")
			}
			ctx.SetStatusCode(200)
		})

		ctx := &fasthttp.RequestCtx{}
		ctx.Request.Header.SetMethod("GET")
		ctx.Request.SetRequestURI("/test")
		ctx.Request.Header.Set("Authorization", "Bearer invalid-token")

		handler(ctx)

		if ctx.Response.StatusCode() != 200 {
			t.Errorf("expected status 200, got %d", ctx.Response.StatusCode())
		}
	})
}

func BenchmarkRequestIDMiddleware(b *testing.B) {
	mw := RequestIDMiddleware()
	handler := mw(func(ctx *fasthttp.RequestCtx) {
		ctx.SetStatusCode(200)
	})

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		ctx := &fasthttp.RequestCtx{}
		ctx.Request.Header.SetMethod("GET")
		ctx.Request.SetRequestURI("/test")
		handler(ctx)
	}
}

func BenchmarkRecoveryMiddleware(b *testing.B) {
	mw := RecoveryMiddleware()
	handler := mw(func(ctx *fasthttp.RequestCtx) {
		ctx.SetStatusCode(200)
	})

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		ctx := &fasthttp.RequestCtx{}
		ctx.Request.Header.SetMethod("GET")
		ctx.Request.SetRequestURI("/test")
		handler(ctx)
	}
}

func BenchmarkCORSMiddleware(b *testing.B) {
	mw := CORSMiddleware([]string{"http://example.com", "http://other.com"})
	handler := mw(func(ctx *fasthttp.RequestCtx) {
		ctx.SetStatusCode(200)
	})

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		ctx := &fasthttp.RequestCtx{}
		ctx.Request.Header.SetMethod("GET")
		ctx.Request.SetRequestURI("/test")
		ctx.Request.Header.Set("Origin", "http://example.com")
		handler(ctx)
	}
}
