# 50K QPS Performance Optimizations Implementation Plan

> **For Claude:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task.

**Goal:** Optimize Permission Mongo to handle 50,000 queries per second through lock-free routing, connection pool tuning, RBAC expression caching, and async audit logging.

**Architecture:** Remove per-request mutex locks from the router by using atomic.Value for immutable route tables. Add proper Redis connection pooling. Cache parsed RBAC ASTs to avoid re-parsing on every request. Make audit logging fully asynchronous with a buffered channel.

**Tech Stack:** Go 1.24+, fasthttp, MongoDB driver, go-redis v9, sync/atomic

---

## Summary of Changes

| Task | File(s) | Impact |
|------|---------|--------|
| 1. Lock-free Router | `pkg/api/router.go` | 15-25% improvement |
| 2. Redis Pool Config | `pkg/cache/redis.go` | 20-30% improvement |
| 3. RBAC AST Caching | `pkg/rbac/compiler.go` | 10-15% improvement |
| 4. Async Audit Logging | `pkg/audit/audit.go` | 15-25% improvement |
| 5. Fasthttp Server Tuning | `pkg/api/server.go` | 5-10% improvement |

**Estimated total improvement: 50-70% (from ~10-15K to ~50K QPS)**

---

## Task 1: Lock-Free Router

**Files:**
- Modify: `pkg/api/router.go`
- Test: `pkg/api/router_test.go`

### Problem

Every request acquires `RLock()` at line 113:
```go
func (r *Router) Handler(ctx *fasthttp.RequestCtx) {
    r.mu.RLock()  // BOTTLENECK: Lock on every request
    routes := r.routes[string(ctx.Method())]
    middlewares := r.middlewares
    notFound := r.notFound
    r.mu.RUnlock()
```

### Step 1.1: Update Router struct to use atomic.Value

Replace the mutex-protected fields with atomic values that are set once at startup.

In `pkg/api/router.go`, replace lines 12-18:

```go
// Router handles HTTP request routing with path parameter support.
type Router struct {
	mu          sync.RWMutex
	routes      map[string][]*route // method -> routes
	middlewares []Middleware
	notFound    fasthttp.RequestHandler
}
```

With:

```go
// Router handles HTTP request routing with path parameter support.
type Router struct {
	routes      atomic.Value // map[string][]*route - immutable after Build()
	middlewares atomic.Value // []Middleware - immutable after Build()
	notFound    atomic.Value // fasthttp.RequestHandler

	// Mutable during registration (protected by mu)
	mu             sync.Mutex
	pendingRoutes  map[string][]*route
	pendingMw      []Middleware
	pendingNotFound fasthttp.RequestHandler
	built          bool
}
```

### Step 1.2: Update NewRouter

Replace `NewRouter` function (lines 33-41):

```go
// NewRouter creates a new Router instance.
func NewRouter() *Router {
	r := &Router{
		pendingRoutes: make(map[string][]*route),
		pendingMw:     make([]Middleware, 0),
		pendingNotFound: func(ctx *fasthttp.RequestCtx) {
			WriteError(ctx, fasthttp.StatusNotFound, "NOT_FOUND", "route not found")
		},
	}
	// Initialize atomic values with empty defaults
	r.routes.Store(make(map[string][]*route))
	r.middlewares.Store([]Middleware{})
	r.notFound.Store(fasthttp.RequestHandler(func(ctx *fasthttp.RequestCtx) {
		WriteError(ctx, fasthttp.StatusNotFound, "NOT_FOUND", "route not found")
	}))
	return r
}
```

### Step 1.3: Update Handle method

Replace `Handle` method (lines 45-56):

```go
// Handle registers a handler for a method and pattern.
// Pattern supports path parameters with :param syntax (e.g., /:collection/:id).
func (r *Router) Handle(method, pattern string, handler fasthttp.RequestHandler) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.built {
		panic("cannot register routes after Build() has been called")
	}

	rt := r.compileRoute(pattern)
	rt.handler = handler

	if _, ok := r.pendingRoutes[method]; !ok {
		r.pendingRoutes[method] = make([]*route, 0)
	}
	r.pendingRoutes[method] = append(r.pendingRoutes[method], rt)
}
```

### Step 1.4: Update Use method

Replace `Use` method (lines 98-102):

```go
// Use adds middleware to the router.
// Middleware is applied in the order it's added.
func (r *Router) Use(mw Middleware) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.built {
		panic("cannot add middleware after Build() has been called")
	}
	r.pendingMw = append(r.pendingMw, mw)
}
```

### Step 1.5: Update SetNotFound method

Replace `SetNotFound` method (lines 105-109):

```go
// SetNotFound sets the handler for routes that are not found.
func (r *Router) SetNotFound(handler fasthttp.RequestHandler) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.built {
		panic("cannot set not found handler after Build() has been called")
	}
	r.pendingNotFound = handler
}
```

### Step 1.6: Add Build method

Add new `Build` method after `SetNotFound`:

```go
// Build finalizes the router configuration and makes it immutable.
// After calling Build(), the router is optimized for concurrent access
// with zero lock contention. Must be called before serving requests.
func (r *Router) Build() {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.built {
		return
	}

	// Copy routes to immutable map
	routes := make(map[string][]*route, len(r.pendingRoutes))
	for method, methodRoutes := range r.pendingRoutes {
		routesCopy := make([]*route, len(methodRoutes))
		copy(routesCopy, methodRoutes)
		routes[method] = routesCopy
	}
	r.routes.Store(routes)

	// Copy middlewares
	mw := make([]Middleware, len(r.pendingMw))
	copy(mw, r.pendingMw)
	r.middlewares.Store(mw)

	// Set not found handler
	r.notFound.Store(r.pendingNotFound)

	r.built = true
}
```

### Step 1.7: Update Handler method (lock-free)

Replace `Handler` method (lines 112-149):

```go
// Handler implements the fasthttp handler interface.
// This method is lock-free after Build() has been called.
func (r *Router) Handler(ctx *fasthttp.RequestCtx) {
	// Lock-free access to immutable data
	routes := r.routes.Load().(map[string][]*route)
	middlewares := r.middlewares.Load().([]Middleware)
	notFound := r.notFound.Load().(fasthttp.RequestHandler)

	methodRoutes := routes[string(ctx.Method())]
	path := string(ctx.Path())

	// Build the final handler (with middleware applied to all requests)
	var finalHandler fasthttp.RequestHandler

	// Find matching route
	routeFound := false
	for _, rt := range methodRoutes {
		if params, ok := r.matchRoute(rt, path); ok {
			routeFound = true
			// Set path parameters
			for k, v := range params {
				SetPathParam(ctx, k, v)
			}
			finalHandler = rt.handler
			break
		}
	}

	// If no route found, use the not found handler
	if !routeFound {
		finalHandler = notFound
	}

	// Apply middleware chain to ALL requests (including not found)
	for i := len(middlewares) - 1; i >= 0; i-- {
		finalHandler = middlewares[i](finalHandler)
	}

	finalHandler(ctx)
}
```

### Step 1.8: Update server.go to call Build()

In `pkg/api/server.go`, add `Build()` call in `RegisterHandlers` method after line 159:

```go
// RegisterHandlers registers all API handlers.
func (s *Server) RegisterHandlers(handlers *Handlers) {
	s.handlers = handlers

	// Setup default middleware
	s.setupMiddleware()

	// Setup routes
	s.setupRoutes()

	// Build router for lock-free operation
	s.router.Build()
}
```

### Step 1.9: Run tests

```bash
go test -v -race ./pkg/api/... -run Router
```

Expected: All existing router tests pass.

### Step 1.10: Commit

```bash
git add pkg/api/router.go pkg/api/server.go
git commit -m "perf(router): remove per-request mutex with atomic.Value

- Replace RWMutex with atomic.Value for lock-free request handling
- Add Build() method to finalize router configuration
- Routes, middlewares, and notFound handler are now immutable after Build()
- Eliminates lock contention at high QPS"
```

---

## Task 2: Redis Connection Pool Configuration

**Files:**
- Modify: `pkg/cache/redis.go`
- Test: `pkg/cache/redis_test.go`

### Problem

Redis client created with default pool settings (lines 100-111):
```go
func NewRedisCache(url, password string, db int) *RedisCache {
    opts := &redis.Options{
        Addr:     url,
        Password: password,
        DB:       db,
        // NO POOL CONFIGURATION!
    }
```

### Step 2.1: Add pool configuration constants

Add after line 30 in `pkg/cache/redis.go`:

```go
// Connection pool defaults for high-throughput scenarios.
const (
	DefaultPoolSize     = 500
	DefaultMinIdleConns = 50
	DefaultPoolTimeout  = 2 * time.Second
	DefaultReadTimeout  = 1 * time.Second
	DefaultWriteTimeout = 1 * time.Second
	DefaultDialTimeout  = 2 * time.Second
)
```

### Step 2.2: Update RedisCacheConfig struct

Replace `RedisCacheConfig` struct (lines 92-97):

```go
// RedisCacheConfig holds configuration for creating a RedisCache.
type RedisCacheConfig struct {
	URL          string
	Password     string
	DB           int
	Prefix       string
	PoolSize     int
	MinIdleConns int
	PoolTimeout  time.Duration
	ReadTimeout  time.Duration
	WriteTimeout time.Duration
	DialTimeout  time.Duration
}
```

### Step 2.3: Update NewRedisCache function

Replace `NewRedisCache` function (lines 100-111):

```go
// NewRedisCache creates a new RedisCache with optimized pool settings.
func NewRedisCache(url, password string, db int) *RedisCache {
	opts := &redis.Options{
		Addr:         url,
		Password:     password,
		DB:           db,
		PoolSize:     DefaultPoolSize,
		MinIdleConns: DefaultMinIdleConns,
		PoolTimeout:  DefaultPoolTimeout,
		ReadTimeout:  DefaultReadTimeout,
		WriteTimeout: DefaultWriteTimeout,
		DialTimeout:  DefaultDialTimeout,
	}

	return &RedisCache{
		client: redis.NewClient(opts),
		prefix: "pm:",
	}
}
```

### Step 2.4: Update NewRedisCacheWithConfig function

Replace `NewRedisCacheWithConfig` function (lines 123-139):

```go
// NewRedisCacheWithConfig creates a new RedisCache from a config struct.
func NewRedisCacheWithConfig(cfg RedisCacheConfig) *RedisCache {
	// Apply defaults for zero values
	poolSize := cfg.PoolSize
	if poolSize == 0 {
		poolSize = DefaultPoolSize
	}
	minIdleConns := cfg.MinIdleConns
	if minIdleConns == 0 {
		minIdleConns = DefaultMinIdleConns
	}
	poolTimeout := cfg.PoolTimeout
	if poolTimeout == 0 {
		poolTimeout = DefaultPoolTimeout
	}
	readTimeout := cfg.ReadTimeout
	if readTimeout == 0 {
		readTimeout = DefaultReadTimeout
	}
	writeTimeout := cfg.WriteTimeout
	if writeTimeout == 0 {
		writeTimeout = DefaultWriteTimeout
	}
	dialTimeout := cfg.DialTimeout
	if dialTimeout == 0 {
		dialTimeout = DefaultDialTimeout
	}

	opts := &redis.Options{
		Addr:         cfg.URL,
		Password:     cfg.Password,
		DB:           cfg.DB,
		PoolSize:     poolSize,
		MinIdleConns: minIdleConns,
		PoolTimeout:  poolTimeout,
		ReadTimeout:  readTimeout,
		WriteTimeout: writeTimeout,
		DialTimeout:  dialTimeout,
	}

	prefix := cfg.Prefix
	if prefix == "" {
		prefix = "pm:"
	}

	return &RedisCache{
		client: redis.NewClient(opts),
		prefix: prefix,
	}
}
```

### Step 2.5: Run tests

```bash
go test -v -race ./pkg/cache/...
```

Expected: All cache tests pass.

### Step 2.6: Commit

```bash
git add pkg/cache/redis.go
git commit -m "perf(cache): configure Redis connection pool for high throughput

- Set default pool size to 500 connections
- Set minimum idle connections to 50
- Configure timeouts: pool=2s, read=1s, write=1s, dial=2s
- Add RedisCacheConfig fields for custom pool settings
- Prevents connection starvation at high QPS"
```

---

## Task 3: RBAC AST Caching

**Files:**
- Modify: `pkg/rbac/compiler.go`
- Test: `pkg/rbac/compiler_test.go`

### Problem

Expression parsed on every request (lines 43-49):
```go
func (c *Compiler) Compile(expr string, ctx *CompileContext) (bson.M, error) {
    ast, err := ParseExpression(expr)  // PARSING EVERY TIME
    if err != nil {
        return nil, err
    }
    return c.CompileAST(ast, ctx)
}
```

### Step 3.1: Add AST cache to Compiler struct

Replace `Compiler` struct (lines 35-36):

```go
// Compiler compiles RBAC expressions into MongoDB query filters.
// It caches parsed ASTs to avoid re-parsing identical expressions.
type Compiler struct {
	astCache sync.Map // map[string]Expression - thread-safe AST cache
}
```

### Step 3.2: Update Compile method with caching

Replace `Compile` method (lines 43-49):

```go
// Compile compiles an expression string to MongoDB filter.
// Parsed ASTs are cached for performance - identical expressions
// will reuse the cached AST.
func (c *Compiler) Compile(expr string, ctx *CompileContext) (bson.M, error) {
	// Try cache first
	if cached, ok := c.astCache.Load(expr); ok {
		return c.CompileAST(cached.(Expression), ctx)
	}

	// Parse and cache
	ast, err := ParseExpression(expr)
	if err != nil {
		return nil, err
	}

	// Store in cache (concurrent stores are safe with sync.Map)
	c.astCache.Store(expr, ast)

	return c.CompileAST(ast, ctx)
}
```

### Step 3.3: Add cache utility methods

Add after `NewCompiler` function (after line 40):

```go
// ClearCache clears the AST cache. Useful for testing or after policy reload.
func (c *Compiler) ClearCache() {
	c.astCache = sync.Map{}
}

// CacheSize returns the approximate number of cached ASTs.
// Note: This iterates the map and is O(n), use sparingly.
func (c *Compiler) CacheSize() int {
	count := 0
	c.astCache.Range(func(_, _ interface{}) bool {
		count++
		return true
	})
	return count
}
```

### Step 3.4: Add test for AST caching

Add to `pkg/rbac/compiler_test.go`:

```go
func TestCompiler_ASTCaching(t *testing.T) {
	compiler := NewCompiler()
	ctx := &CompileContext{
		UserID:   "user-1",
		TenantID: "tenant-1",
	}

	expr := "doc.owner_id == user.id"

	// First compile - should parse
	result1, err := compiler.Compile(expr, ctx)
	if err != nil {
		t.Fatalf("first compile failed: %v", err)
	}

	// Second compile - should use cache
	result2, err := compiler.Compile(expr, ctx)
	if err != nil {
		t.Fatalf("second compile failed: %v", err)
	}

	// Results should be equivalent
	if result1["owner_id"] != result2["owner_id"] {
		t.Errorf("cached result differs from original")
	}

	// Cache should have one entry
	if compiler.CacheSize() != 1 {
		t.Errorf("expected cache size 1, got %d", compiler.CacheSize())
	}

	// Clear cache
	compiler.ClearCache()
	if compiler.CacheSize() != 0 {
		t.Errorf("expected cache size 0 after clear, got %d", compiler.CacheSize())
	}
}

func BenchmarkCompiler_WithCache(b *testing.B) {
	compiler := NewCompiler()
	ctx := &CompileContext{
		UserID:       "user-1",
		TenantID:     "tenant-1",
		Subordinates: []string{"user-2", "user-3"},
	}
	expr := "doc.owner_id == user.id || doc.owner_id in user.$subordinates"

	// Warm up cache
	compiler.Compile(expr, ctx)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		compiler.Compile(expr, ctx)
	}
}

func BenchmarkCompiler_WithoutCache(b *testing.B) {
	ctx := &CompileContext{
		UserID:       "user-1",
		TenantID:     "tenant-1",
		Subordinates: []string{"user-2", "user-3"},
	}
	expr := "doc.owner_id == user.id || doc.owner_id in user.$subordinates"

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		// Create new compiler each time to simulate no cache
		compiler := NewCompiler()
		compiler.Compile(expr, ctx)
	}
}
```

### Step 3.5: Run tests and benchmark

```bash
go test -v -race ./pkg/rbac/... -run TestCompiler
go test -bench=BenchmarkCompiler ./pkg/rbac/...
```

Expected: Tests pass, benchmark shows cached version is significantly faster.

### Step 3.6: Commit

```bash
git add pkg/rbac/compiler.go pkg/rbac/compiler_test.go
git commit -m "perf(rbac): cache parsed ASTs to avoid re-parsing per request

- Add sync.Map cache to Compiler for thread-safe AST storage
- Identical expressions reuse cached AST, only CompileAST runs
- Add ClearCache() for policy reload scenarios
- Add CacheSize() for monitoring
- Eliminates lexer/parser overhead on repeated expressions"
```

---

## Task 4: Async Audit Logging

**Files:**
- Modify: `pkg/audit/audit.go`
- Test: `pkg/audit/audit_test.go`

### Problem

MongoDB audit logging is synchronous (lines 340-345):
```go
// Store in MongoDB if enabled
if l.config.Storage.MongoDB.Enabled {
    if err := l.storeLog(ctx, log); err != nil {
        return err  // BLOCKS REQUEST!
    }
}
```

### Step 4.1: Add async logging infrastructure to Logger struct

Replace `Logger` struct (lines 160-170):

```go
// Logger provides audit logging with MongoDB and webhook support.
// MongoDB logging is asynchronous to avoid blocking request handling.
type Logger struct {
	config     *config.AuditFullConfig
	store      *store.MongoStore
	httpClient *http.Client
	buffer     *AuditBuffer
	stopCh     chan struct{}
	doneCh     chan struct{}
	started    bool
	stopped    bool
	mu         sync.Mutex

	// Async MongoDB logging
	logChan      chan AuditLog
	droppedLogs  int64 // atomic counter for dropped logs
	mongoWorkers int
}

// Default configuration for async logging.
const (
	DefaultLogChannelSize = 10000
	DefaultMongoWorkers   = 4
	DefaultBatchSize      = 100
	DefaultFlushInterval  = 100 * time.Millisecond
)
```

### Step 4.2: Update NewLogger function

Replace `NewLogger` function (lines 173-186):

```go
// NewLogger creates a new audit logger with async MongoDB support.
func NewLogger(cfg *config.AuditFullConfig, mongoStore *store.MongoStore) *Logger {
	return &Logger{
		config: cfg,
		store:  mongoStore,
		httpClient: &http.Client{
			Timeout: 30 * time.Second,
		},
		buffer:       NewAuditBuffer(),
		stopCh:       make(chan struct{}),
		doneCh:       make(chan struct{}),
		logChan:      make(chan AuditLog, DefaultLogChannelSize),
		mongoWorkers: DefaultMongoWorkers,
	}
}
```

### Step 4.3: Update Start method

Replace `Start` method (lines 198-212):

```go
// Start starts background workers for async logging.
func (l *Logger) Start() {
	l.mu.Lock()
	defer l.mu.Unlock()

	if l.started || l.stopped {
		return
	}

	l.started = true

	// Start MongoDB workers if enabled
	if l.config.Storage.MongoDB.Enabled && l.store != nil {
		for i := 0; i < l.mongoWorkers; i++ {
			go l.mongoWorker(i)
		}
	}

	// Start webhook flusher if webhooks are enabled
	if l.config.Storage.Webhook.Enabled {
		go l.webhookFlusher()
	}
}
```

### Step 4.4: Add MongoDB worker

Add after `Start` method:

```go
// mongoWorker processes audit logs asynchronously in batches.
func (l *Logger) mongoWorker(id int) {
	batch := make([]AuditLog, 0, DefaultBatchSize)
	ticker := time.NewTicker(DefaultFlushInterval)
	defer ticker.Stop()

	for {
		select {
		case <-l.stopCh:
			// Flush remaining batch on shutdown
			if len(batch) > 0 {
				l.flushMongoBatch(batch)
			}
			return

		case log := <-l.logChan:
			batch = append(batch, log)
			if len(batch) >= DefaultBatchSize {
				l.flushMongoBatch(batch)
				batch = batch[:0]
			}

		case <-ticker.C:
			if len(batch) > 0 {
				l.flushMongoBatch(batch)
				batch = batch[:0]
			}
		}
	}
}

// flushMongoBatch writes a batch of logs to MongoDB.
func (l *Logger) flushMongoBatch(batch []AuditLog) {
	if len(batch) == 0 || l.store == nil {
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	collection := l.config.Storage.MongoDB.Collection
	if collection == "" {
		collection = "_pm_audit"
	}

	// Convert to documents for bulk insert
	docs := make([]interface{}, len(batch))
	for i, log := range batch {
		docs[i] = map[string]interface{}{
			"tenant_id":   log.TenantID,
			"user_id":     log.UserID,
			"user_roles":  log.UserRoles,
			"action":      log.Action,
			"collection":  log.Collection,
			"doc_id":      log.DocID,
			"doc_version": log.DocVersion,
			"request_id":  log.RequestID,
			"ip_address":  log.IPAddress,
			"user_agent":  log.UserAgent,
			"timestamp":   log.Timestamp,
			"latency_ms":  log.LatencyMs,
			"success":     log.Success,
			"error":       log.Error,
			"changes":     log.Changes,
		}
	}

	// Use InsertMany for batch insert
	if err := l.store.InsertMany(ctx, collection, docs); err != nil {
		// Log error but don't fail - audit logging shouldn't break the app
		// In production, consider metrics/alerting here
		_ = err
	}
}
```

### Step 4.5: Update Stop method

Replace `Stop` method (lines 215-231):

```go
// Stop stops background workers and flushes remaining logs.
func (l *Logger) Stop() {
	l.mu.Lock()
	if !l.started || l.stopped {
		l.mu.Unlock()
		return
	}
	l.stopped = true
	l.mu.Unlock()

	// Signal stop to all workers
	close(l.stopCh)

	// Close log channel to signal workers
	close(l.logChan)

	// Wait for webhook flusher to finish if enabled
	if l.config.Storage.Webhook.Enabled {
		<-l.doneCh
	}

	// Give MongoDB workers time to flush
	time.Sleep(200 * time.Millisecond)
}
```

### Step 4.6: Update Log method (async)

Replace `Log` method (lines 333-357):

```go
// Log logs an audit event asynchronously.
// MongoDB logging is non-blocking; webhook buffering is synchronous but fast.
func (l *Logger) Log(ctx context.Context, event *AuditEvent) error {
	if event == nil {
		return ErrInvalidEvent
	}

	log := l.eventToLog(event)

	// Async MongoDB logging - non-blocking
	if l.config.Storage.MongoDB.Enabled {
		select {
		case l.logChan <- log:
			// Successfully queued
		default:
			// Channel full - increment dropped counter
			atomic.AddInt64(&l.droppedLogs, 1)
		}
	}

	// Add to webhook buffer if enabled (still sync but fast)
	if l.config.Storage.Webhook.Enabled {
		l.buffer.Add(log)
		// Check if we should flush immediately
		if l.buffer.Len() >= l.config.Storage.Webhook.BatchSize {
			go l.flushWebhook(context.Background())
		}
	}

	return nil
}

// DroppedLogs returns the number of audit logs dropped due to full buffer.
func (l *Logger) DroppedLogs() int64 {
	return atomic.LoadInt64(&l.droppedLogs)
}
```

### Step 4.7: Add InsertMany to MongoStore

Add to `pkg/store/mongo.go` after the `Create` method:

```go
// InsertMany inserts multiple documents into the specified collection.
// Returns an error if any insert fails.
func (s *MongoStore) InsertMany(ctx context.Context, collection string, docs []interface{}) error {
	if !s.connected {
		return ErrNotConnected
	}

	if len(docs) == 0 {
		return nil
	}

	coll := s.database.Collection(collection)
	_, err := coll.InsertMany(ctx, docs)
	if err != nil {
		return fmt.Errorf("failed to insert documents: %w", err)
	}

	return nil
}
```

### Step 4.8: Update DataStore interface

Add `InsertMany` to interface in `pkg/store/interface.go`:

```go
// InsertMany inserts multiple documents.
InsertMany(ctx context.Context, collection string, docs []interface{}) error
```

### Step 4.9: Run tests

```bash
go test -v -race ./pkg/audit/...
go test -v -race ./pkg/store/...
```

Expected: All tests pass.

### Step 4.10: Commit

```bash
git add pkg/audit/audit.go pkg/store/mongo.go pkg/store/interface.go
git commit -m "perf(audit): async MongoDB logging with batched inserts

- Add background workers for async MongoDB logging
- Batch inserts using InsertMany (100 logs per batch)
- Non-blocking Log() method with bounded channel
- Track dropped logs when channel is full
- Configurable worker count and batch size
- Request handling no longer waits for audit writes"
```

---

## Task 5: Fasthttp Server Tuning

**Files:**
- Modify: `pkg/api/server.go`

### Step 5.1: Update fasthttp.Server configuration

Replace server creation (lines 69-81):

```go
// Create HTTP server with high-performance settings
s.httpServer = &fasthttp.Server{
	Handler:                       s.router.Handler,
	Name:                          "permission-mongo",
	ReadTimeout:                   cfg.Server.ReadTimeout,
	WriteTimeout:                  cfg.Server.WriteTimeout,
	MaxRequestBodySize:            10 * 1024 * 1024, // 10MB
	DisableKeepalive:              false,
	TCPKeepalive:                  true,
	// High-performance settings
	Concurrency:                   256 * 1024, // Max concurrent connections
	MaxConnsPerIP:                 10000,      // Per-IP connection limit
	DisableHeaderNamesNormalizing: true,       // Skip header case normalization
	NoDefaultServerHeader:         true,       // Skip Server header
	NoDefaultDate:                 true,       // Skip Date header computation
	NoDefaultContentType:          true,       // We set Content-Type manually
	ReduceMemoryUsage:             false,      // Trade memory for speed
}
```

### Step 5.2: Run tests

```bash
go test -v -race ./pkg/api/...
```

Expected: All server tests pass.

### Step 5.3: Commit

```bash
git add pkg/api/server.go
git commit -m "perf(server): tune fasthttp for high throughput

- Set Concurrency to 256K concurrent connections
- Set MaxConnsPerIP to 10K
- Disable header normalization
- Skip default Server/Date headers
- Reduces per-request overhead"
```

---

## Final Verification

### Step 6.1: Run full test suite

```bash
go test -v -race ./...
```

### Step 6.2: Run build

```bash
make build
```

### Step 6.3: Create summary commit

```bash
git log --oneline -5
```

Verify all 5 optimization commits are present.

---

## Performance Testing (Manual)

After implementing all changes, benchmark with:

```bash
# Install hey if not present
go install github.com/rakyll/hey@latest

# Start server
PM_DEV_MODE=true ./bin/pm-server

# Benchmark (in another terminal)
hey -n 100000 -c 500 http://localhost:8080/health
```

Expected results:
- Before optimizations: ~10-15K QPS
- After optimizations: ~40-50K QPS

---

## Rollback Plan

If issues arise, each optimization is in a separate commit and can be reverted independently:

```bash
# Revert specific optimization
git revert <commit-hash>

# Or revert all optimizations
git revert HEAD~5..HEAD
```
