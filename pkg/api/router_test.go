package api

import (
	"testing"

	"github.com/valyala/fasthttp"
)

func TestRouter_StaticRoutes(t *testing.T) {
	router := NewRouter()

	// Register static routes
	router.GET("/health", func(ctx *fasthttp.RequestCtx) {
		ctx.SetStatusCode(200)
		ctx.SetBodyString("ok")
	})
	router.GET("/api/v1/users", func(ctx *fasthttp.RequestCtx) {
		ctx.SetStatusCode(200)
		ctx.SetBodyString("users")
	})
	router.POST("/api/v1/users", func(ctx *fasthttp.RequestCtx) {
		ctx.SetStatusCode(201)
		ctx.SetBodyString("created")
	})

	tests := []struct {
		name           string
		method         string
		path           string
		expectedStatus int
		expectedBody   string
	}{
		{
			name:           "GET /health",
			method:         "GET",
			path:           "/health",
			expectedStatus: 200,
			expectedBody:   "ok",
		},
		{
			name:           "GET /api/v1/users",
			method:         "GET",
			path:           "/api/v1/users",
			expectedStatus: 200,
			expectedBody:   "users",
		},
		{
			name:           "POST /api/v1/users",
			method:         "POST",
			path:           "/api/v1/users",
			expectedStatus: 201,
			expectedBody:   "created",
		},
		{
			name:           "not found",
			method:         "GET",
			path:           "/nonexistent",
			expectedStatus: 404,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := &fasthttp.RequestCtx{}
			ctx.Request.Header.SetMethod(tt.method)
			ctx.Request.SetRequestURI(tt.path)

			router.Handler(ctx)

			if ctx.Response.StatusCode() != tt.expectedStatus {
				t.Errorf("expected status %d, got %d", tt.expectedStatus, ctx.Response.StatusCode())
			}

			if tt.expectedBody != "" {
				body := string(ctx.Response.Body())
				if body != tt.expectedBody {
					t.Errorf("expected body %q, got %q", tt.expectedBody, body)
				}
			}
		})
	}
}

func TestRouter_PathParameters(t *testing.T) {
	router := NewRouter()

	// Register routes with path parameters
	router.GET("/:collection", func(ctx *fasthttp.RequestCtx) {
		collection := GetPathParam(ctx, "collection")
		ctx.SetStatusCode(200)
		ctx.SetBodyString("collection:" + collection)
	})

	router.GET("/:collection/:id", func(ctx *fasthttp.RequestCtx) {
		collection := GetPathParam(ctx, "collection")
		id := GetPathParam(ctx, "id")
		ctx.SetStatusCode(200)
		ctx.SetBodyString("collection:" + collection + ",id:" + id)
	})

	router.GET("/:collection/:id/versions", func(ctx *fasthttp.RequestCtx) {
		collection := GetPathParam(ctx, "collection")
		id := GetPathParam(ctx, "id")
		ctx.SetStatusCode(200)
		ctx.SetBodyString("versions:" + collection + ":" + id)
	})

	router.GET("/:collection/:id/versions/:v", func(ctx *fasthttp.RequestCtx) {
		collection := GetPathParam(ctx, "collection")
		id := GetPathParam(ctx, "id")
		v := GetPathParam(ctx, "v")
		ctx.SetStatusCode(200)
		ctx.SetBodyString("version:" + collection + ":" + id + ":" + v)
	})

	router.GET("/:collection/:id/diff/:v1/:v2", func(ctx *fasthttp.RequestCtx) {
		collection := GetPathParam(ctx, "collection")
		id := GetPathParam(ctx, "id")
		v1 := GetPathParam(ctx, "v1")
		v2 := GetPathParam(ctx, "v2")
		ctx.SetStatusCode(200)
		ctx.SetBodyString("diff:" + collection + ":" + id + ":" + v1 + ":" + v2)
	})

	tests := []struct {
		name         string
		path         string
		expectedBody string
	}{
		{
			name:         "single param - collection",
			path:         "/users",
			expectedBody: "collection:users",
		},
		{
			name:         "two params - collection and id",
			path:         "/users/123",
			expectedBody: "collection:users,id:123",
		},
		{
			name:         "versions list",
			path:         "/users/123/versions",
			expectedBody: "versions:users:123",
		},
		{
			name:         "specific version",
			path:         "/users/123/versions/5",
			expectedBody: "version:users:123:5",
		},
		{
			name:         "diff two versions",
			path:         "/users/123/diff/3/5",
			expectedBody: "diff:users:123:3:5",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := &fasthttp.RequestCtx{}
			ctx.Request.Header.SetMethod("GET")
			ctx.Request.SetRequestURI(tt.path)

			router.Handler(ctx)

			if ctx.Response.StatusCode() != 200 {
				t.Errorf("expected status 200, got %d", ctx.Response.StatusCode())
			}

			body := string(ctx.Response.Body())
			if body != tt.expectedBody {
				t.Errorf("expected body %q, got %q", tt.expectedBody, body)
			}
		})
	}
}

func TestRouter_HTTPMethods(t *testing.T) {
	router := NewRouter()

	router.GET("/resource", func(ctx *fasthttp.RequestCtx) {
		ctx.SetBodyString("GET")
	})
	router.POST("/resource", func(ctx *fasthttp.RequestCtx) {
		ctx.SetBodyString("POST")
	})
	router.PUT("/resource", func(ctx *fasthttp.RequestCtx) {
		ctx.SetBodyString("PUT")
	})
	router.DELETE("/resource", func(ctx *fasthttp.RequestCtx) {
		ctx.SetBodyString("DELETE")
	})
	router.PATCH("/resource", func(ctx *fasthttp.RequestCtx) {
		ctx.SetBodyString("PATCH")
	})
	router.OPTIONS("/resource", func(ctx *fasthttp.RequestCtx) {
		ctx.SetBodyString("OPTIONS")
	})
	router.HEAD("/resource", func(ctx *fasthttp.RequestCtx) {
		ctx.SetBodyString("HEAD")
	})

	methods := []string{"GET", "POST", "PUT", "DELETE", "PATCH", "OPTIONS", "HEAD"}

	for _, method := range methods {
		t.Run(method, func(t *testing.T) {
			ctx := &fasthttp.RequestCtx{}
			ctx.Request.Header.SetMethod(method)
			ctx.Request.SetRequestURI("/resource")

			router.Handler(ctx)

			body := string(ctx.Response.Body())
			if body != method {
				t.Errorf("expected body %q, got %q", method, body)
			}
		})
	}
}

func TestRouter_Middleware(t *testing.T) {
	router := NewRouter()

	// Add middleware that sets a header
	router.Use(func(next fasthttp.RequestHandler) fasthttp.RequestHandler {
		return func(ctx *fasthttp.RequestCtx) {
			ctx.Response.Header.Set("X-Middleware-1", "applied")
			next(ctx)
		}
	})

	router.Use(func(next fasthttp.RequestHandler) fasthttp.RequestHandler {
		return func(ctx *fasthttp.RequestCtx) {
			ctx.Response.Header.Set("X-Middleware-2", "applied")
			next(ctx)
		}
	})

	router.GET("/test", func(ctx *fasthttp.RequestCtx) {
		ctx.SetStatusCode(200)
		ctx.SetBodyString("handler")
	})

	ctx := &fasthttp.RequestCtx{}
	ctx.Request.Header.SetMethod("GET")
	ctx.Request.SetRequestURI("/test")

	router.Handler(ctx)

	if ctx.Response.StatusCode() != 200 {
		t.Errorf("expected status 200, got %d", ctx.Response.StatusCode())
	}

	if string(ctx.Response.Header.Peek("X-Middleware-1")) != "applied" {
		t.Error("middleware 1 was not applied")
	}

	if string(ctx.Response.Header.Peek("X-Middleware-2")) != "applied" {
		t.Error("middleware 2 was not applied")
	}
}

func TestRouter_MiddlewareOrder(t *testing.T) {
	router := NewRouter()
	var order []string

	// Middleware should be applied in order: first added = outermost
	router.Use(func(next fasthttp.RequestHandler) fasthttp.RequestHandler {
		return func(ctx *fasthttp.RequestCtx) {
			order = append(order, "before-1")
			next(ctx)
			order = append(order, "after-1")
		}
	})

	router.Use(func(next fasthttp.RequestHandler) fasthttp.RequestHandler {
		return func(ctx *fasthttp.RequestCtx) {
			order = append(order, "before-2")
			next(ctx)
			order = append(order, "after-2")
		}
	})

	router.GET("/test", func(ctx *fasthttp.RequestCtx) {
		order = append(order, "handler")
		ctx.SetStatusCode(200)
	})

	ctx := &fasthttp.RequestCtx{}
	ctx.Request.Header.SetMethod("GET")
	ctx.Request.SetRequestURI("/test")

	router.Handler(ctx)

	expected := []string{"before-1", "before-2", "handler", "after-2", "after-1"}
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

func TestRouter_RouteGroup(t *testing.T) {
	router := NewRouter()

	api := router.Group("/api/v1")
	api.GET("/users", func(ctx *fasthttp.RequestCtx) {
		ctx.SetBodyString("users")
	})
	api.GET("/users/:id", func(ctx *fasthttp.RequestCtx) {
		id := GetPathParam(ctx, "id")
		ctx.SetBodyString("user:" + id)
	})
	api.POST("/users", func(ctx *fasthttp.RequestCtx) {
		ctx.SetStatusCode(201)
		ctx.SetBodyString("created")
	})

	tests := []struct {
		name           string
		method         string
		path           string
		expectedStatus int
		expectedBody   string
	}{
		{
			name:           "GET /api/v1/users",
			method:         "GET",
			path:           "/api/v1/users",
			expectedStatus: 200,
			expectedBody:   "users",
		},
		{
			name:           "GET /api/v1/users/:id",
			method:         "GET",
			path:           "/api/v1/users/123",
			expectedStatus: 200,
			expectedBody:   "user:123",
		},
		{
			name:           "POST /api/v1/users",
			method:         "POST",
			path:           "/api/v1/users",
			expectedStatus: 201,
			expectedBody:   "created",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := &fasthttp.RequestCtx{}
			ctx.Request.Header.SetMethod(tt.method)
			ctx.Request.SetRequestURI(tt.path)

			router.Handler(ctx)

			if ctx.Response.StatusCode() != tt.expectedStatus {
				t.Errorf("expected status %d, got %d", tt.expectedStatus, ctx.Response.StatusCode())
			}

			body := string(ctx.Response.Body())
			if body != tt.expectedBody {
				t.Errorf("expected body %q, got %q", tt.expectedBody, body)
			}
		})
	}
}

func TestRouter_NotFoundHandler(t *testing.T) {
	router := NewRouter()

	router.SetNotFound(func(ctx *fasthttp.RequestCtx) {
		ctx.SetStatusCode(404)
		ctx.SetBodyString("custom not found")
	})

	router.GET("/exists", func(ctx *fasthttp.RequestCtx) {
		ctx.SetBodyString("exists")
	})

	tests := []struct {
		name           string
		path           string
		expectedStatus int
		expectedBody   string
	}{
		{
			name:           "existing route",
			path:           "/exists",
			expectedStatus: 200,
			expectedBody:   "exists",
		},
		{
			name:           "not found route",
			path:           "/nonexistent",
			expectedStatus: 404,
			expectedBody:   "custom not found",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := &fasthttp.RequestCtx{}
			ctx.Request.Header.SetMethod("GET")
			ctx.Request.SetRequestURI(tt.path)

			router.Handler(ctx)

			if ctx.Response.StatusCode() != tt.expectedStatus {
				t.Errorf("expected status %d, got %d", tt.expectedStatus, ctx.Response.StatusCode())
			}

			body := string(ctx.Response.Body())
			if body != tt.expectedBody {
				t.Errorf("expected body %q, got %q", tt.expectedBody, body)
			}
		})
	}
}

func TestRouteMatching_ComplexPatterns(t *testing.T) {
	router := NewRouter()

	// Register all the API patterns from the spec
	// Important: More specific routes (with literal segments) must be registered
	// BEFORE parameterized routes that could match them.

	// Version history endpoints (most specific, with multiple path segments)
	router.GET("/:collection/:id/diff/:v1/:v2", func(ctx *fasthttp.RequestCtx) {
		ctx.SetBodyString("diff")
	})
	router.GET("/:collection/:id/versions/:v", func(ctx *fasthttp.RequestCtx) {
		ctx.SetBodyString("get-version")
	})
	router.POST("/:collection/:id/restore/:v", func(ctx *fasthttp.RequestCtx) {
		ctx.SetBodyString("restore")
	})
	router.GET("/:collection/:id/versions", func(ctx *fasthttp.RequestCtx) {
		ctx.SetBodyString("list-versions")
	})

	// Batch operations (literal "batch" segment before parameterized :id)
	router.POST("/:collection/batch", func(ctx *fasthttp.RequestCtx) {
		ctx.SetBodyString("batch-create")
	})
	router.PUT("/:collection/batch", func(ctx *fasthttp.RequestCtx) {
		ctx.SetBodyString("batch-update")
	})
	router.DELETE("/:collection/batch", func(ctx *fasthttp.RequestCtx) {
		ctx.SetBodyString("batch-delete")
	})

	// Aggregation and count (literal segments)
	router.POST("/:collection/aggregate", func(ctx *fasthttp.RequestCtx) {
		ctx.SetBodyString("aggregate")
	})
	router.POST("/:collection/count", func(ctx *fasthttp.RequestCtx) {
		ctx.SetBodyString("count")
	})

	// Document CRUD with :id parameter
	router.GET("/:collection/:id", func(ctx *fasthttp.RequestCtx) {
		ctx.SetBodyString("get")
	})
	router.PUT("/:collection/:id", func(ctx *fasthttp.RequestCtx) {
		ctx.SetBodyString("update")
	})
	router.DELETE("/:collection/:id", func(ctx *fasthttp.RequestCtx) {
		ctx.SetBodyString("delete")
	})

	// Collection-level operations
	router.POST("/:collection", func(ctx *fasthttp.RequestCtx) {
		ctx.SetBodyString("create")
	})
	router.GET("/:collection", func(ctx *fasthttp.RequestCtx) {
		ctx.SetBodyString("list")
	})

	tests := []struct {
		method       string
		path         string
		expectedBody string
	}{
		{"POST", "/users", "create"},
		{"GET", "/users/123", "get"},
		{"PUT", "/users/123", "update"},
		{"DELETE", "/users/123", "delete"},
		{"GET", "/users", "list"},
		{"POST", "/users/batch", "batch-create"},
		{"PUT", "/users/batch", "batch-update"},
		{"DELETE", "/users/batch", "batch-delete"},
		{"POST", "/users/aggregate", "aggregate"},
		{"POST", "/users/count", "count"},
		{"GET", "/users/123/versions", "list-versions"},
		{"GET", "/users/123/versions/5", "get-version"},
		{"GET", "/users/123/diff/3/5", "diff"},
		{"POST", "/users/123/restore/5", "restore"},
	}

	for _, tt := range tests {
		t.Run(tt.method+" "+tt.path, func(t *testing.T) {
			ctx := &fasthttp.RequestCtx{}
			ctx.Request.Header.SetMethod(tt.method)
			ctx.Request.SetRequestURI(tt.path)

			router.Handler(ctx)

			body := string(ctx.Response.Body())
			if body != tt.expectedBody {
				t.Errorf("expected body %q, got %q", tt.expectedBody, body)
			}
		})
	}
}

func BenchmarkRouter_StaticRoute(b *testing.B) {
	router := NewRouter()
	router.GET("/health", func(ctx *fasthttp.RequestCtx) {
		ctx.SetStatusCode(200)
	})

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		ctx := &fasthttp.RequestCtx{}
		ctx.Request.Header.SetMethod("GET")
		ctx.Request.SetRequestURI("/health")
		router.Handler(ctx)
	}
}

func BenchmarkRouter_ParameterizedRoute(b *testing.B) {
	router := NewRouter()
	router.GET("/:collection/:id", func(ctx *fasthttp.RequestCtx) {
		ctx.SetStatusCode(200)
	})

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		ctx := &fasthttp.RequestCtx{}
		ctx.Request.Header.SetMethod("GET")
		ctx.Request.SetRequestURI("/users/12345")
		router.Handler(ctx)
	}
}

func BenchmarkRouter_WithMiddleware(b *testing.B) {
	router := NewRouter()
	router.Use(RequestIDMiddleware())
	router.Use(func(next fasthttp.RequestHandler) fasthttp.RequestHandler {
		return func(ctx *fasthttp.RequestCtx) {
			next(ctx)
		}
	})
	router.GET("/:collection/:id", func(ctx *fasthttp.RequestCtx) {
		ctx.SetStatusCode(200)
	})

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		ctx := &fasthttp.RequestCtx{}
		ctx.Request.Header.SetMethod("GET")
		ctx.Request.SetRequestURI("/users/12345")
		router.Handler(ctx)
	}
}
