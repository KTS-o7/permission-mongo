// Package api provides REST API handlers for Permission Mongo.
package api

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"log"
	"runtime/debug"
	"strings"
	"time"

	"github.com/permission-mongo/permission-mongo/pkg/auth"
	"github.com/valyala/fasthttp"
)

// AuthMiddleware validates JWT tokens and sets the auth context.
func AuthMiddleware(validator *auth.JWTValidator) Middleware {
	return func(next fasthttp.RequestHandler) fasthttp.RequestHandler {
		return func(ctx *fasthttp.RequestCtx) {
			// Extract token from Authorization header
			authHeader := string(ctx.Request.Header.Peek("Authorization"))
			if authHeader == "" {
				WriteUnauthorized(ctx, "missing authorization header")
				return
			}

			// Check for Bearer prefix
			const bearerPrefix = "Bearer "
			if !strings.HasPrefix(authHeader, bearerPrefix) {
				WriteUnauthorized(ctx, "invalid authorization header format")
				return
			}

			tokenString := strings.TrimPrefix(authHeader, bearerPrefix)
			if tokenString == "" {
				WriteUnauthorized(ctx, "missing token")
				return
			}

			// Validate the token
			claims, err := validator.Validate(tokenString)
			if err != nil {
				switch err {
				case auth.ErrExpiredToken:
					WriteError(ctx, fasthttp.StatusUnauthorized, ErrCodeExpiredToken, "token has expired")
				case auth.ErrInvalidSignature:
					WriteError(ctx, fasthttp.StatusUnauthorized, ErrCodeInvalidToken, "invalid token signature")
				case auth.ErrInvalidIssuer:
					WriteError(ctx, fasthttp.StatusUnauthorized, ErrCodeInvalidToken, "invalid token issuer")
				case auth.ErrInvalidAudience:
					WriteError(ctx, fasthttp.StatusUnauthorized, ErrCodeInvalidToken, "invalid token audience")
				default:
					WriteError(ctx, fasthttp.StatusUnauthorized, ErrCodeInvalidToken, "invalid token")
				}
				return
			}

			// Create and set auth context
			authCtx := auth.FromClaims(claims)
			SetAuthContext(ctx, authCtx)

			next(ctx)
		}
	}
}

// OptionalAuthMiddleware tries to validate JWT but continues even if no token is provided.
// Useful for endpoints that behave differently for authenticated vs anonymous users.
func OptionalAuthMiddleware(validator *auth.JWTValidator) Middleware {
	return func(next fasthttp.RequestHandler) fasthttp.RequestHandler {
		return func(ctx *fasthttp.RequestCtx) {
			authHeader := string(ctx.Request.Header.Peek("Authorization"))
			if authHeader == "" {
				next(ctx)
				return
			}

			const bearerPrefix = "Bearer "
			if !strings.HasPrefix(authHeader, bearerPrefix) {
				next(ctx)
				return
			}

			tokenString := strings.TrimPrefix(authHeader, bearerPrefix)
			if tokenString == "" {
				next(ctx)
				return
			}

			// Try to validate - if it fails, just continue without auth
			claims, err := validator.Validate(tokenString)
			if err == nil {
				authCtx := auth.FromClaims(claims)
				SetAuthContext(ctx, authCtx)
			}

			next(ctx)
		}
	}
}

// DevAuthMiddleware sets a default admin auth context for development/testing.
// WARNING: Only use in development! This bypasses all authentication.
func DevAuthMiddleware(tenantID string) Middleware {
	// Use a valid ObjectId format for dev user
	devUserID := "000000000000000000000099"
	return func(next fasthttp.RequestHandler) fasthttp.RequestHandler {
		return func(ctx *fasthttp.RequestCtx) {
			// Only set auth if not already set
			if GetAuthContext(ctx) == nil {
				authCtx := &auth.AuthContext{
					UserID:   devUserID,
					TenantID: tenantID,
					Roles:    []string{"admin"},
					Claims: map[string]interface{}{
						"sub":       devUserID,
						"tenant_id": tenantID,
						"roles":     []string{"admin"},
						"dev_mode":  true,
					},
				}
				SetAuthContext(ctx, authCtx)
			}
			next(ctx)
		}
	}
}

// LoggingMiddleware logs request and response information.
func LoggingMiddleware() Middleware {
	return func(next fasthttp.RequestHandler) fasthttp.RequestHandler {
		return func(ctx *fasthttp.RequestCtx) {
			start := time.Now()

			// Process request
			next(ctx)

			// Log after response
			duration := time.Since(start)
			status := ctx.Response.StatusCode()
			method := string(ctx.Method())
			path := string(ctx.Path())
			requestID := GetRequestID(ctx)
			userAgent := string(ctx.Request.Header.UserAgent())
			clientIP := ctx.RemoteIP().String()

			// Log based on status code
			logMsg := fmt.Sprintf(
				"[%s] %s %s - %d (%v) - IP: %s - UA: %s",
				requestID,
				method,
				path,
				status,
				duration,
				clientIP,
				userAgent,
			)

			if status >= 500 {
				log.Printf("ERROR: %s", logMsg)
			} else if status >= 400 {
				log.Printf("WARN: %s", logMsg)
			} else {
				log.Printf("INFO: %s", logMsg)
			}
		}
	}
}

// RecoveryMiddleware recovers from panics and returns a 500 error.
func RecoveryMiddleware() Middleware {
	return func(next fasthttp.RequestHandler) fasthttp.RequestHandler {
		return func(ctx *fasthttp.RequestCtx) {
			defer func() {
				if r := recover(); r != nil {
					requestID := GetRequestID(ctx)
					stack := string(debug.Stack())
					log.Printf("PANIC: [%s] %v\n%s", requestID, r, stack)
					WriteInternalError(ctx, "internal server error")
				}
			}()

			next(ctx)
		}
	}
}

// CORSMiddleware handles Cross-Origin Resource Sharing.
func CORSMiddleware(allowedOrigins []string) Middleware {
	// Build origin lookup map for efficiency
	originSet := make(map[string]bool)
	allowAll := false
	for _, origin := range allowedOrigins {
		if origin == "*" {
			allowAll = true
			break
		}
		originSet[origin] = true
	}

	return func(next fasthttp.RequestHandler) fasthttp.RequestHandler {
		return func(ctx *fasthttp.RequestCtx) {
			origin := string(ctx.Request.Header.Peek("Origin"))

			// Check if origin is allowed
			var allowedOrigin string
			if allowAll {
				allowedOrigin = "*"
			} else if origin != "" && originSet[origin] {
				allowedOrigin = origin
			}

			// Set CORS headers if origin is allowed
			if allowedOrigin != "" {
				ctx.Response.Header.Set("Access-Control-Allow-Origin", allowedOrigin)
				ctx.Response.Header.Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, PATCH, OPTIONS")
				ctx.Response.Header.Set("Access-Control-Allow-Headers", "Authorization, Content-Type, X-Request-ID")
				ctx.Response.Header.Set("Access-Control-Expose-Headers", "X-Request-ID, X-Total-Count")
				ctx.Response.Header.Set("Access-Control-Max-Age", "86400") // 24 hours

				// Allow credentials if not wildcard
				if allowedOrigin != "*" {
					ctx.Response.Header.Set("Access-Control-Allow-Credentials", "true")
				}
			}

			// Handle preflight requests
			if string(ctx.Method()) == fasthttp.MethodOptions {
				ctx.SetStatusCode(fasthttp.StatusNoContent)
				return
			}

			next(ctx)
		}
	}
}

// RequestIDMiddleware adds a unique request ID to each request.
func RequestIDMiddleware() Middleware {
	return func(next fasthttp.RequestHandler) fasthttp.RequestHandler {
		return func(ctx *fasthttp.RequestCtx) {
			// Check if request ID is provided in header
			requestID := string(ctx.Request.Header.Peek("X-Request-ID"))
			if requestID == "" {
				// Generate a new request ID
				requestID = generateRequestID()
			}

			// Set request ID in context and response header
			SetRequestID(ctx, requestID)
			ctx.Response.Header.Set("X-Request-ID", requestID)

			next(ctx)
		}
	}
}

// generateRequestID generates a unique request ID.
func generateRequestID() string {
	bytes := make([]byte, 16)
	if _, err := rand.Read(bytes); err != nil {
		// Fallback to timestamp-based ID
		return fmt.Sprintf("%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(bytes)
}

// ContentTypeMiddleware ensures requests have the correct content type for write operations.
func ContentTypeMiddleware() Middleware {
	return func(next fasthttp.RequestHandler) fasthttp.RequestHandler {
		return func(ctx *fasthttp.RequestCtx) {
			method := string(ctx.Method())

			// Check content type for methods that typically have request bodies
			if method == fasthttp.MethodPost || method == fasthttp.MethodPut || method == fasthttp.MethodPatch {
				contentType := string(ctx.Request.Header.ContentType())
				if contentType != "" && !strings.HasPrefix(contentType, "application/json") {
					WriteBadRequest(ctx, "content-type must be application/json")
					return
				}
			}

			next(ctx)
		}
	}
}

// RateLimitMiddleware implements basic rate limiting.
// Note: For production, use a distributed rate limiter with Redis.
type RateLimitConfig struct {
	RequestsPerSecond int
	BurstSize         int
}

// TimeoutMiddleware sets a timeout for request processing.
// Note: This is a simple implementation - fasthttp has built-in timeout support.
func TimeoutMiddleware(timeout time.Duration) Middleware {
	return func(next fasthttp.RequestHandler) fasthttp.RequestHandler {
		return func(ctx *fasthttp.RequestCtx) {
			// For fasthttp, timeout is better handled at the server level
			// This middleware just sets a deadline header
			ctx.SetUserValue("request_deadline", time.Now().Add(timeout))
			next(ctx)
		}
	}
}

// TenantMiddleware extracts and validates tenant ID from the auth context.
// Ensures all requests are scoped to a valid tenant.
func TenantMiddleware() Middleware {
	return func(next fasthttp.RequestHandler) fasthttp.RequestHandler {
		return func(ctx *fasthttp.RequestCtx) {
			authCtx := GetAuthContext(ctx)
			if authCtx == nil {
				WriteUnauthorized(ctx, "authentication required")
				return
			}

			if authCtx.TenantID == "" {
				WriteForbidden(ctx, "tenant context required")
				return
			}

			next(ctx)
		}
	}
}

// ChainMiddleware chains multiple middleware together.
func ChainMiddleware(middlewares ...Middleware) Middleware {
	return func(final fasthttp.RequestHandler) fasthttp.RequestHandler {
		for i := len(middlewares) - 1; i >= 0; i-- {
			final = middlewares[i](final)
		}
		return final
	}
}

// HealthCheckBypass skips middleware for health check endpoints.
func HealthCheckBypass(mw Middleware, healthPaths ...string) Middleware {
	pathSet := make(map[string]bool)
	for _, p := range healthPaths {
		pathSet[p] = true
	}

	return func(next fasthttp.RequestHandler) fasthttp.RequestHandler {
		return func(ctx *fasthttp.RequestCtx) {
			path := string(ctx.Path())
			if pathSet[path] {
				// Skip middleware for health check paths
				next(ctx)
				return
			}
			// Apply middleware for other paths
			mw(next)(ctx)
		}
	}
}
