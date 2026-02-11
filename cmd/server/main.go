// Package main provides the entry point for the Permission Mongo server.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/permission-mongo/permission-mongo/pkg/api"
	"github.com/permission-mongo/permission-mongo/pkg/audit"
	"github.com/permission-mongo/permission-mongo/pkg/cache"
	"github.com/permission-mongo/permission-mongo/pkg/config"
	"github.com/permission-mongo/permission-mongo/pkg/hierarchy"
	"github.com/permission-mongo/permission-mongo/pkg/hooks"
	"github.com/permission-mongo/permission-mongo/pkg/rbac"
	"github.com/permission-mongo/permission-mongo/pkg/schema"
	"github.com/permission-mongo/permission-mongo/pkg/store"
	"github.com/permission-mongo/permission-mongo/pkg/version"
)

var (
	Version   = "dev"
	BuildTime = "unknown"
)

func main() {
	// Parse flags
	configDir := flag.String("config", "./config", "Path to configuration directory")
	showVersion := flag.Bool("version", false, "Show version and exit")
	flag.Parse()

	if *showVersion {
		fmt.Printf("Permission Mongo Server\nVersion: %s\nBuild Time: %s\n", Version, BuildTime)
		os.Exit(0)
	}

	fmt.Println("Permission Mongo Server")
	fmt.Printf("Version: %s\n", Version)

	if err := run(*configDir); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
}

func run(configDir string) error {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Load configuration
	fmt.Printf("Loading configuration from: %s\n", configDir)
	cfg, err := config.LoadConfigDir(configDir)
	if err != nil {
		return fmt.Errorf("failed to load configuration: %w", err)
	}

	// Connect to MongoDB
	fmt.Println("Connecting to MongoDB...")
	mongoURI := os.Getenv("MONGO_URI")
	if mongoURI == "" {
		mongoURI = cfg.Server.MongoDB.URI
	}
	mongoDatabase := os.Getenv("MONGO_DATABASE")
	if mongoDatabase == "" {
		mongoDatabase = cfg.Server.MongoDB.Database
	}

	mongoStore := store.NewMongoStore(mongoURI, mongoDatabase)
	if err := mongoStore.Connect(ctx); err != nil {
		return fmt.Errorf("failed to connect to MongoDB: %w", err)
	}
	defer mongoStore.Disconnect(ctx)
	fmt.Println("MongoDB connected successfully")

	// Connect to Redis
	fmt.Println("Connecting to Redis...")
	redisURL := os.Getenv("REDIS_URL")
	if redisURL == "" {
		redisURL = cfg.Server.Redis.URL
	}

	redisCache := cache.NewRedisCache(redisURL, cfg.Server.Redis.Password, cfg.Server.Redis.DB)
	if err := redisCache.Connect(ctx); err != nil {
		return fmt.Errorf("failed to connect to Redis: %w", err)
	}
	defer redisCache.Close()
	fmt.Println("Redis connected successfully")

	// Create schema validator
	fmt.Println("Initializing schema validator...")
	schemaValidator := schema.NewValidator(cfg.Schema)

	// Create hierarchy resolver (used by RBAC for manager hierarchy checks)
	fmt.Println("Initializing hierarchy resolver...")
	hierTTL := time.Duration(cfg.Server.Cache.HierarchyTTLSeconds) * time.Second
	hierResolver := hierarchy.NewResolver(mongoStore, redisCache, hierTTL)
	_ = hierResolver // Available for hierarchy-based permission checks

	// Create RBAC engine
	fmt.Println("Initializing RBAC engine...")
	rbacEngine := rbac.NewEngine(cfg.Policy)

	// Create version manager
	fmt.Println("Initializing version manager...")
	versionMgr := version.NewManager(mongoStore)

	// Create audit logger
	fmt.Println("Initializing audit logger...")
	auditLogger := audit.NewLogger(&cfg.Server.Audit, mongoStore)

	// Create hooks manager (optional)
	var hooksMgr *hooks.Manager
	if cfg.Hooks != nil {
		fmt.Println("Initializing hooks manager...")
		hooksMgr = hooks.NewManager()
	}

	// Create handler dependencies
	handlerDeps := &api.HandlerDeps{
		Store:     mongoStore,
		RBAC:      rbacEngine,
		Schema:    cfg.Schema,
		Policy:    cfg.Policy,
		Hooks:     cfg.Hooks,
		Validator: schemaValidator,
		Version:   versionMgr,
		Audit:     auditLogger,
		HooksMgr:  hooksMgr,
	}

	// Create real handlers
	fmt.Println("Initializing API handlers...")
	crudHandler := api.NewCRUDHandler(handlerDeps)
	batchHandler := api.NewBatchHandler(handlerDeps)
	queryHandler := api.NewQueryHandler(&api.QueryHandlerDeps{
		Store:       mongoStore,
		RBAC:        rbacEngine,
		Schema:      cfg.Schema,
		Policy:      cfg.Policy,
		Hooks:       cfg.Hooks,
		Validator:   schemaValidator,
		Version:     versionMgr,
		Audit:       auditLogger,
		HooksMgr:    hooksMgr,
		Scalability: &cfg.Server.Scalability,
	})
	versionHandler := api.NewVersionHandler(handlerDeps)

	// Create server options
	serverOpts := []api.ServerOption{
		api.WithCRUDHandler(crudHandler),
		api.WithBatchHandler(batchHandler),
		api.WithQueryHandler(queryHandler),
		api.WithVersionHandler(versionHandler),
		api.WithHandlers(&api.Handlers{
			Store: mongoStore,
			RBAC:  rbacEngine,
		}),
	}

	// Enable dev mode if PM_DEV_MODE is set (for testing without JWT)
	if os.Getenv("PM_DEV_MODE") == "true" {
		devTenantID := os.Getenv("PM_DEV_TENANT_ID")
		if devTenantID == "" {
			devTenantID = "000000000000000000000001" // Default dev tenant
		}
		serverOpts = append(serverOpts, api.WithDevMode(devTenantID))
		fmt.Println("WARNING: Dev mode enabled - authentication bypassed!")
	}

	// Create and configure server with real handlers
	server := api.NewServer(cfg.Server, serverOpts...)

	// Register handlers (sets up middleware and routes)
	server.RegisterHandlers(&api.Handlers{
		Store: mongoStore,
		RBAC:  rbacEngine,
	})

	// Start server
	host := cfg.Server.Server.Host
	port := cfg.Server.Server.Port
	addr := fmt.Sprintf("%s:%d", host, port)

	fmt.Printf("Starting HTTP server on %s\n", addr)

	// Handle graceful shutdown
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)

	// Start server (non-blocking)
	if err := server.Start(); err != nil {
		return fmt.Errorf("failed to start server: %w", err)
	}

	fmt.Println("Server ready - all handlers initialized")

	// Wait for shutdown signal
	sig := <-sigChan
	fmt.Printf("\nReceived signal %v, shutting down...\n", sig)

	// Graceful shutdown
	if err := server.Shutdown(); err != nil {
		return fmt.Errorf("shutdown error: %w", err)
	}
	fmt.Println("Server shutdown complete")

	return nil
}
