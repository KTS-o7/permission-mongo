// Package api provides REST API handlers for Permission Mongo.
package api

import (
	"context"
	"fmt"
	"net"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/permission-mongo/permission-mongo/pkg/auth"
	"github.com/permission-mongo/permission-mongo/pkg/cache"
	"github.com/permission-mongo/permission-mongo/pkg/config"
	"github.com/permission-mongo/permission-mongo/pkg/logging"
	"github.com/permission-mongo/permission-mongo/pkg/metrics"
	"github.com/permission-mongo/permission-mongo/pkg/rbac"
	"github.com/permission-mongo/permission-mongo/pkg/store"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"github.com/valyala/fasthttp"
	"github.com/valyala/fasthttp/fasthttpadaptor"
)

// Server represents the HTTP server for the Permission Mongo API.
type Server struct {
	config       *config.ServerConfigFile
	router       *Router
	httpServer   *fasthttp.Server
	listener     net.Listener
	handlers     *Handlers
	jwtValidator *auth.JWTValidator

	// Real handlers
	crudHandler    *CRUDHandler
	batchHandler   *BatchHandler
	queryHandler   *QueryHandler
	versionHandler *VersionHandler

	// Dev mode (bypasses auth for testing)
	devMode     bool
	devTenantID string

	mu       sync.Mutex
	running  bool
	shutdown chan struct{}
}

// Handlers holds all handler dependencies.
type Handlers struct {
	Store store.DataStore
	Cache *cache.Cache
	RBAC  *rbac.Engine
}

// ServerOption is a function that configures the server.
type ServerOption func(*Server)

// NewServer creates a new Server instance with the given configuration.
func NewServer(cfg *config.ServerConfigFile, opts ...ServerOption) *Server {
	s := &Server{
		config:   cfg,
		router:   NewRouter(),
		shutdown: make(chan struct{}),
	}

	// Apply options
	for _, opt := range opts {
		opt(s)
	}

	// Create HTTP server with high-performance settings
	s.httpServer = &fasthttp.Server{
		Handler:            s.router.Handler,
		Name:               "permission-mongo",
		ReadTimeout:        cfg.Server.ReadTimeout,
		WriteTimeout:       cfg.Server.WriteTimeout,
		MaxRequestBodySize: 10 * 1024 * 1024, // 10MB
		DisableKeepalive:   false,
		TCPKeepalive:       true,
		// High-performance settings
		Concurrency:                   256 * 1024, // Max concurrent connections (262,144)
		DisableHeaderNamesNormalizing: true,       // Skip header case normalization
		NoDefaultServerHeader:         true,       // Skip Server header
		NoDefaultDate:                 true,       // Skip Date header computation
		NoDefaultContentType:          true,       // We set Content-Type manually
		ReduceMemoryUsage:             false,      // Trade memory for speed
	}

	return s
}

// WithJWTValidator sets the JWT validator for the server.
func WithJWTValidator(validator *auth.JWTValidator) ServerOption {
	return func(s *Server) {
		s.jwtValidator = validator
	}
}

// WithHandlers sets the handlers for the server.
func WithHandlers(handlers *Handlers) ServerOption {
	return func(s *Server) {
		s.handlers = handlers
	}
}

// WithCRUDHandler sets the CRUD handler for the server.
func WithCRUDHandler(h *CRUDHandler) ServerOption {
	return func(s *Server) {
		s.crudHandler = h
	}
}

// WithBatchHandler sets the batch handler for the server.
func WithBatchHandler(h *BatchHandler) ServerOption {
	return func(s *Server) {
		s.batchHandler = h
	}
}

// WithQueryHandler sets the query handler for the server.
func WithQueryHandler(h *QueryHandler) ServerOption {
	return func(s *Server) {
		s.queryHandler = h
	}
}

// WithVersionHandler sets the version handler for the server.
func WithVersionHandler(h *VersionHandler) ServerOption {
	return func(s *Server) {
		s.versionHandler = h
	}
}

// SetHandlers sets all real handlers at once.
func (s *Server) SetHandlers(crud *CRUDHandler, batch *BatchHandler, query *QueryHandler, ver *VersionHandler) {
	s.crudHandler = crud
	s.batchHandler = batch
	s.queryHandler = query
	s.versionHandler = ver
}

// WithDevMode enables dev mode with a default admin user.
// WARNING: Only use for development/testing! Bypasses all authentication.
func WithDevMode(tenantID string) ServerOption {
	return func(s *Server) {
		s.devMode = true
		s.devTenantID = tenantID
		logging.Warn("Dev mode enabled - authentication is bypassed!", logging.ServerStart("", true)...)
	}
}

// Router returns the server's router for registering additional routes.
func (s *Server) Router() *Router {
	return s.router
}

// RegisterHandlers registers all API handlers.
func (s *Server) RegisterHandlers(handlers *Handlers) {
	s.handlers = handlers

	// Setup default middleware
	s.setupMiddleware()

	// Setup routes
	s.setupRoutes()

	// Build the router for lock-free request handling
	s.router.Build()
}

// setupMiddleware configures the middleware chain.
func (s *Server) setupMiddleware() {
	// Add middleware in order (first added = outermost)

	// Request ID should be first to ensure all logs have the request ID
	s.router.Use(RequestIDMiddleware())

	// Recovery should be early to catch panics in other middleware
	s.router.Use(RecoveryMiddleware())

	// Metrics middleware should be early to capture all request timings
	s.router.Use(MetricsMiddleware())

	// Logging should be after recovery and request ID
	s.router.Use(LoggingMiddleware())

	// CORS handling (if needed)
	// You can configure allowed origins from config
	s.router.Use(CORSMiddleware([]string{"*"}))

	// Content-Type validation
	s.router.Use(ContentTypeMiddleware())

	// Dev mode: auto-authenticate as admin (for testing only!)
	if s.devMode {
		s.router.Use(DevAuthMiddleware(s.devTenantID))
	}
}

// setupRoutes registers all API routes.
// Important: More specific routes must be registered BEFORE parameterized routes
// that could match them. Routes are checked in registration order.
func (s *Server) setupRoutes() {
	// Health check endpoints (no auth required)
	s.router.GET("/health", s.healthHandler)
	s.router.GET("/ready", s.readyHandler)

	// Prometheus metrics endpoint
	s.router.GET("/metrics", s.metricsHandler)

	// API routes - use real handlers if available, otherwise stubs

	// Version history endpoints (most specific, 5+ path segments)
	if s.versionHandler != nil {
		s.router.GET("/:collection/:id/diff/:v1/:v2", s.versionHandler.DiffVersions)
		s.router.GET("/:collection/:id/versions/:v", s.versionHandler.GetVersion)
		s.router.POST("/:collection/:id/restore/:v", s.versionHandler.RestoreVersion)
		s.router.GET("/:collection/:id/versions", s.versionHandler.ListVersions)
	} else {
		s.router.GET("/:collection/:id/diff/:v1/:v2", s.diffVersionsHandler)
		s.router.GET("/:collection/:id/versions/:v", s.getVersionHandler)
		s.router.POST("/:collection/:id/restore/:v", s.restoreVersionHandler)
		s.router.GET("/:collection/:id/versions", s.listVersionsHandler)
	}

	// Batch operations (specific literal path segment "batch")
	if s.batchHandler != nil {
		s.router.POST("/:collection/batch", s.batchHandler.BatchCreate)
		s.router.PUT("/:collection/batch", s.batchHandler.BatchUpdate)
		s.router.DELETE("/:collection/batch", s.batchHandler.BatchDelete)
	} else {
		s.router.POST("/:collection/batch", s.batchCreateHandler)
		s.router.PUT("/:collection/batch", s.batchUpdateHandler)
		s.router.DELETE("/:collection/batch", s.batchDeleteHandler)
	}

	// Aggregation and count (specific literal path segments)
	if s.queryHandler != nil {
		s.router.POST("/:collection/aggregate", s.queryHandler.Aggregate)
		s.router.POST("/:collection/count", s.queryHandler.Count)
	} else {
		s.router.POST("/:collection/aggregate", s.aggregateHandler)
		s.router.POST("/:collection/count", s.countHandler)
	}

	// Document CRUD operations (2 path segments with param)
	if s.crudHandler != nil {
		s.router.GET("/:collection/:id", s.crudHandler.Get)
		s.router.PUT("/:collection/:id", s.crudHandler.Update)
		s.router.DELETE("/:collection/:id", s.crudHandler.Delete)
	} else {
		s.router.GET("/:collection/:id", s.getDocumentHandler)
		s.router.PUT("/:collection/:id", s.updateDocumentHandler)
		s.router.DELETE("/:collection/:id", s.deleteDocumentHandler)
	}

	// Collection operations (1 path segment with param)
	if s.crudHandler != nil {
		s.router.POST("/:collection", s.crudHandler.Create)
	} else {
		s.router.POST("/:collection", s.createDocumentHandler)
	}

	if s.queryHandler != nil {
		s.router.GET("/:collection", s.queryHandler.List)
	} else {
		s.router.GET("/:collection", s.listDocumentsHandler)
	}
}

// Start starts the HTTP server.
func (s *Server) Start() error {
	s.mu.Lock()
	if s.running {
		s.mu.Unlock()
		return fmt.Errorf("server already running")
	}
	s.running = true
	s.mu.Unlock()

	addr := fmt.Sprintf("%s:%d", s.config.Server.Host, s.config.Server.Port)

	// Create listener
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		s.mu.Lock()
		s.running = false
		s.mu.Unlock()
		return fmt.Errorf("failed to listen on %s: %w", addr, err)
	}
	s.listener = ln

	logging.Info("Server starting", logging.ServerStart(addr, s.devMode)...)

	// Start serving in a goroutine
	errChan := make(chan error, 1)
	go func() {
		if err := s.httpServer.Serve(ln); err != nil {
			select {
			case <-s.shutdown:
				// Expected shutdown, ignore error
			default:
				errChan <- err
			}
		}
	}()

	// Wait a bit to check for immediate errors
	select {
	case err := <-errChan:
		s.mu.Lock()
		s.running = false
		s.mu.Unlock()
		return fmt.Errorf("server failed to start: %w", err)
	case <-time.After(100 * time.Millisecond):
		// Server started successfully
		logging.Info("Server is ready and listening", logging.ServerStart(addr, s.devMode)...)
		return nil
	}
}

// StartBlocking starts the server and blocks until it's shut down.
func (s *Server) StartBlocking() error {
	s.mu.Lock()
	if s.running {
		s.mu.Unlock()
		return fmt.Errorf("server already running")
	}
	s.running = true
	s.mu.Unlock()

	addr := fmt.Sprintf("%s:%d", s.config.Server.Host, s.config.Server.Port)

	logging.Info("Server starting (blocking)", logging.ServerStart(addr, s.devMode)...)

	// This blocks until the server shuts down
	err := s.httpServer.ListenAndServe(addr)
	if err != nil {
		s.mu.Lock()
		s.running = false
		s.mu.Unlock()
		return fmt.Errorf("server error: %w", err)
	}

	return nil
}

// Shutdown gracefully shuts down the server.
func (s *Server) Shutdown() error {
	s.mu.Lock()
	if !s.running {
		s.mu.Unlock()
		return nil
	}
	s.mu.Unlock()

	logging.Info("Server shutting down", logging.ServerShutdown("graceful")...)

	// Signal shutdown
	close(s.shutdown)

	// Graceful shutdown with timeout
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	// Shutdown the fasthttp server first - this will close connections gracefully
	if err := s.httpServer.ShutdownWithContext(ctx); err != nil {
		// Ignore "use of closed network connection" error as it's expected
		// when the listener is closed before all connections are done
		if !isClosedConnError(err) {
			return fmt.Errorf("server shutdown error: %w", err)
		}
	}

	s.mu.Lock()
	s.running = false
	s.mu.Unlock()

	logging.Info("Server shutdown complete", logging.ServerShutdown("complete")...)
	return nil
}

// isClosedConnError checks if an error is due to using a closed connection.
func isClosedConnError(err error) bool {
	if err == nil {
		return false
	}
	return strings.Contains(err.Error(), "use of closed network connection")
}

// IsRunning returns whether the server is currently running.
func (s *Server) IsRunning() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.running
}

// Address returns the address the server is listening on.
func (s *Server) Address() string {
	if s.listener != nil {
		return s.listener.Addr().String()
	}
	return fmt.Sprintf("%s:%d", s.config.Server.Host, s.config.Server.Port)
}

// Handler implementations (stubs - to be implemented in handler files)

func (s *Server) healthHandler(ctx *fasthttp.RequestCtx) {
	// Update server metrics
	metrics.GoroutinesCount.Set(float64(runtime.NumGoroutine()))

	WriteJSON(ctx, fasthttp.StatusOK, map[string]interface{}{
		"status":     "ok",
		"goroutines": runtime.NumGoroutine(),
	})
}

func (s *Server) readyHandler(ctx *fasthttp.RequestCtx) {
	// Check dependencies
	ready := true
	checks := make(map[string]string)

	// Check store connection
	if s.handlers != nil && s.handlers.Store != nil {
		if s.handlers.Store.IsConnected() {
			checks["mongodb"] = "ok"
		} else {
			checks["mongodb"] = "unavailable"
			ready = false
		}
	} else {
		checks["mongodb"] = "not_configured"
		ready = false
	}

	// Check cache connection if available
	if s.handlers != nil && s.handlers.Cache != nil {
		checks["redis"] = "ok" // Cache is optional, assume ok if configured
	} else {
		checks["redis"] = "not_configured"
	}

	status := fasthttp.StatusOK
	statusText := "ready"
	if !ready {
		status = fasthttp.StatusServiceUnavailable
		statusText = "not_ready"
	}

	WriteJSON(ctx, status, map[string]interface{}{
		"status":     statusText,
		"checks":     checks,
		"goroutines": runtime.NumGoroutine(),
	})
}

// metricsHandler serves Prometheus metrics.
func (s *Server) metricsHandler(ctx *fasthttp.RequestCtx) {
	// Update runtime metrics before serving
	metrics.GoroutinesCount.Set(float64(runtime.NumGoroutine()))

	// Use fasthttpadaptor to serve promhttp handler
	handler := fasthttpadaptor.NewFastHTTPHandler(promhttp.Handler())
	handler(ctx)
}

// Document CRUD handlers (stubs)

func (s *Server) createDocumentHandler(ctx *fasthttp.RequestCtx) {
	// Auth middleware should be applied here
	if s.jwtValidator != nil {
		authMw := AuthMiddleware(s.jwtValidator)
		authMw(s.doCreateDocument)(ctx)
	} else {
		s.doCreateDocument(ctx)
	}
}

func (s *Server) doCreateDocument(ctx *fasthttp.RequestCtx) {
	collection := PathParamCollection(ctx)
	WriteJSON(ctx, fasthttp.StatusCreated, map[string]string{
		"message":    "document created",
		"collection": collection,
	})
}

func (s *Server) getDocumentHandler(ctx *fasthttp.RequestCtx) {
	collection := PathParamCollection(ctx)
	id := PathParamID(ctx)
	WriteJSON(ctx, fasthttp.StatusOK, map[string]string{
		"collection": collection,
		"id":         id,
	})
}

func (s *Server) updateDocumentHandler(ctx *fasthttp.RequestCtx) {
	collection := PathParamCollection(ctx)
	id := PathParamID(ctx)
	WriteJSON(ctx, fasthttp.StatusOK, map[string]string{
		"message":    "document updated",
		"collection": collection,
		"id":         id,
	})
}

func (s *Server) deleteDocumentHandler(ctx *fasthttp.RequestCtx) {
	collection := PathParamCollection(ctx)
	id := PathParamID(ctx)
	WriteNoContent(ctx)
	_ = collection
	_ = id
}

func (s *Server) listDocumentsHandler(ctx *fasthttp.RequestCtx) {
	collection := PathParamCollection(ctx)
	WriteJSON(ctx, fasthttp.StatusOK, map[string]interface{}{
		"collection": collection,
		"data":       []interface{}{},
	})
}

// Batch operation handlers (stubs)

func (s *Server) batchCreateHandler(ctx *fasthttp.RequestCtx) {
	collection := PathParamCollection(ctx)
	WriteJSON(ctx, fasthttp.StatusCreated, map[string]interface{}{
		"message":    "batch created",
		"collection": collection,
		"count":      0,
	})
}

func (s *Server) batchUpdateHandler(ctx *fasthttp.RequestCtx) {
	collection := PathParamCollection(ctx)
	WriteJSON(ctx, fasthttp.StatusOK, map[string]interface{}{
		"message":    "batch updated",
		"collection": collection,
		"count":      0,
	})
}

func (s *Server) batchDeleteHandler(ctx *fasthttp.RequestCtx) {
	collection := PathParamCollection(ctx)
	WriteJSON(ctx, fasthttp.StatusOK, map[string]interface{}{
		"message":       "batch deleted",
		"collection":    collection,
		"deleted_count": 0,
	})
}

// Aggregation and count handlers (stubs)

func (s *Server) aggregateHandler(ctx *fasthttp.RequestCtx) {
	collection := PathParamCollection(ctx)
	WriteJSON(ctx, fasthttp.StatusOK, map[string]interface{}{
		"collection": collection,
		"result":     []interface{}{},
	})
}

func (s *Server) countHandler(ctx *fasthttp.RequestCtx) {
	collection := PathParamCollection(ctx)
	WriteJSON(ctx, fasthttp.StatusOK, map[string]interface{}{
		"collection": collection,
		"count":      0,
	})
}

// Version history handlers (stubs)

func (s *Server) listVersionsHandler(ctx *fasthttp.RequestCtx) {
	collection := PathParamCollection(ctx)
	id := PathParamID(ctx)
	WriteJSON(ctx, fasthttp.StatusOK, map[string]interface{}{
		"collection": collection,
		"id":         id,
		"versions":   []interface{}{},
	})
}

func (s *Server) getVersionHandler(ctx *fasthttp.RequestCtx) {
	collection := PathParamCollection(ctx)
	id := PathParamID(ctx)
	version := PathParamVersion(ctx)
	WriteJSON(ctx, fasthttp.StatusOK, map[string]interface{}{
		"collection": collection,
		"id":         id,
		"version":    version,
		"data":       map[string]interface{}{},
	})
}

func (s *Server) diffVersionsHandler(ctx *fasthttp.RequestCtx) {
	collection := PathParamCollection(ctx)
	id := PathParamID(ctx)
	v1 := PathParamVersionV1(ctx)
	v2 := PathParamVersionV2(ctx)
	WriteJSON(ctx, fasthttp.StatusOK, map[string]interface{}{
		"collection": collection,
		"id":         id,
		"v1":         v1,
		"v2":         v2,
		"diff":       map[string]interface{}{},
	})
}

func (s *Server) restoreVersionHandler(ctx *fasthttp.RequestCtx) {
	collection := PathParamCollection(ctx)
	id := PathParamID(ctx)
	version := PathParamVersion(ctx)
	WriteJSON(ctx, fasthttp.StatusOK, map[string]interface{}{
		"message":    "version restored",
		"collection": collection,
		"id":         id,
		"version":    version,
	})
}
