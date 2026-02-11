package api

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/permission-mongo/permission-mongo/pkg/config"
	"github.com/valyala/fasthttp"
)

func createTestServerConfig() *config.ServerConfigFile {
	return &config.ServerConfigFile{
		Version: "1.0",
		Server: config.HTTPServerConfig{
			Host:         "127.0.0.1",
			Port:         0, // Let OS assign a port
			ReadTimeout:  30 * time.Second,
			WriteTimeout: 30 * time.Second,
		},
		MongoDB: config.MongoDBFullConfig{
			URI:         "mongodb://localhost:27017",
			Database:    "test",
			MaxPoolSize: 10,
		},
		Redis: config.RedisFullConfig{
			URL:      "redis://localhost:6379",
			PoolSize: 10,
		},
	}
}

func TestNewServer(t *testing.T) {
	cfg := createTestServerConfig()
	server := NewServer(cfg)

	if server == nil {
		t.Fatal("expected non-nil server")
	}

	if server.config != cfg {
		t.Error("server config not set correctly")
	}

	if server.router == nil {
		t.Error("server router not initialized")
	}

	if server.httpServer == nil {
		t.Error("server httpServer not initialized")
	}
}

func TestServer_RouterMethods(t *testing.T) {
	cfg := createTestServerConfig()
	server := NewServer(cfg)

	router := server.Router()
	if router == nil {
		t.Fatal("expected non-nil router")
	}

	// Verify we can add routes
	router.GET("/test", func(ctx *fasthttp.RequestCtx) {
		ctx.SetStatusCode(200)
	})
}

func TestServer_StartAndShutdown(t *testing.T) {
	cfg := createTestServerConfig()
	cfg.Server.Port = 0 // Use random available port

	server := NewServer(cfg)
	server.RegisterHandlers(&Handlers{})

	// Start server
	err := server.Start()
	if err != nil {
		t.Fatalf("failed to start server: %v", err)
	}

	// Verify server is running
	if !server.IsRunning() {
		t.Error("server should be running")
	}

	// Get the actual address
	addr := server.Address()
	if addr == "" {
		t.Error("expected non-empty address")
	}

	// Make a request to verify it's working
	resp, err := http.Get("http://" + addr + "/health")
	if err != nil {
		t.Fatalf("failed to make request: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != 200 {
		t.Errorf("expected status 200, got %d", resp.StatusCode)
	}

	// Shutdown
	err = server.Shutdown()
	if err != nil {
		t.Fatalf("failed to shutdown server: %v", err)
	}

	if server.IsRunning() {
		t.Error("server should not be running after shutdown")
	}
}

func TestServer_HealthEndpoint(t *testing.T) {
	cfg := createTestServerConfig()
	cfg.Server.Port = 0

	server := NewServer(cfg)
	server.RegisterHandlers(&Handlers{})

	err := server.Start()
	if err != nil {
		t.Fatalf("failed to start server: %v", err)
	}
	defer server.Shutdown()

	addr := server.Address()

	resp, err := http.Get("http://" + addr + "/health")
	if err != nil {
		t.Fatalf("failed to make request: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != 200 {
		t.Errorf("expected status 200, got %d", resp.StatusCode)
	}

	var result map[string]interface{}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}

	data, ok := result["data"].(map[string]interface{})
	if !ok {
		t.Fatal("expected data object in response")
	}

	if data["status"] != "ok" {
		t.Errorf("expected status 'ok', got %v", data["status"])
	}
}

func TestServer_ReadyEndpoint(t *testing.T) {
	cfg := createTestServerConfig()
	cfg.Server.Port = 0

	server := NewServer(cfg)
	server.RegisterHandlers(&Handlers{})

	err := server.Start()
	if err != nil {
		t.Fatalf("failed to start server: %v", err)
	}
	defer server.Shutdown()

	addr := server.Address()

	resp, err := http.Get("http://" + addr + "/ready")
	if err != nil {
		t.Fatalf("failed to make request: %v", err)
	}
	defer resp.Body.Close()

	// Without a real store, should return not ready
	if resp.StatusCode != 503 {
		t.Errorf("expected status 503 without store, got %d", resp.StatusCode)
	}
}

func TestServer_MethodNotAllowed(t *testing.T) {
	cfg := createTestServerConfig()
	cfg.Server.Port = 0

	server := NewServer(cfg)
	server.RegisterHandlers(&Handlers{})

	err := server.Start()
	if err != nil {
		t.Fatalf("failed to start server: %v", err)
	}
	defer server.Shutdown()

	addr := server.Address()

	// Note: /:collection matches any single path segment, so /nonexistent would
	// match as collection="nonexistent". We test method not found instead.
	req, _ := http.NewRequest("PATCH", "http://"+addr+"/users", nil)
	client := &http.Client{}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("failed to make request: %v", err)
	}
	defer resp.Body.Close()

	// PATCH on /users doesn't exist, so should return 404
	if resp.StatusCode != 404 {
		t.Errorf("expected status 404, got %d", resp.StatusCode)
	}
}

func TestServer_StartAlreadyRunning(t *testing.T) {
	cfg := createTestServerConfig()
	cfg.Server.Port = 0

	server := NewServer(cfg)
	server.RegisterHandlers(&Handlers{})

	err := server.Start()
	if err != nil {
		t.Fatalf("failed to start server: %v", err)
	}
	defer server.Shutdown()

	// Try to start again
	err = server.Start()
	if err == nil {
		t.Error("expected error when starting already running server")
	}
}

func TestServer_ShutdownNotRunning(t *testing.T) {
	cfg := createTestServerConfig()
	server := NewServer(cfg)

	// Shutdown without starting - should not error
	err := server.Shutdown()
	if err != nil {
		t.Errorf("unexpected error shutting down non-running server: %v", err)
	}
}

func TestServer_RequestID(t *testing.T) {
	cfg := createTestServerConfig()
	cfg.Server.Port = 0

	server := NewServer(cfg)
	server.RegisterHandlers(&Handlers{})

	err := server.Start()
	if err != nil {
		t.Fatalf("failed to start server: %v", err)
	}
	defer server.Shutdown()

	addr := server.Address()

	resp, err := http.Get("http://" + addr + "/health")
	if err != nil {
		t.Fatalf("failed to make request: %v", err)
	}
	defer resp.Body.Close()

	requestID := resp.Header.Get("X-Request-ID")
	if requestID == "" {
		t.Error("expected X-Request-ID header")
	}
}

func TestServer_CORS(t *testing.T) {
	cfg := createTestServerConfig()
	cfg.Server.Port = 0

	server := NewServer(cfg)
	server.RegisterHandlers(&Handlers{})

	err := server.Start()
	if err != nil {
		t.Fatalf("failed to start server: %v", err)
	}
	defer server.Shutdown()

	addr := server.Address()

	// Test preflight request
	req, _ := http.NewRequest("OPTIONS", "http://"+addr+"/health", nil)
	req.Header.Set("Origin", "http://example.com")
	req.Header.Set("Access-Control-Request-Method", "GET")

	client := &http.Client{}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("failed to make request: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != 204 {
		t.Errorf("expected status 204 for preflight, got %d", resp.StatusCode)
	}

	allowOrigin := resp.Header.Get("Access-Control-Allow-Origin")
	if allowOrigin != "*" {
		t.Errorf("expected CORS origin '*', got %q", allowOrigin)
	}
}

// Test /metrics endpoint returns Prometheus metrics format
func TestServer_MetricsEndpoint(t *testing.T) {
	cfg := createTestServerConfig()
	cfg.Server.Port = 0

	server := NewServer(cfg)
	server.RegisterHandlers(&Handlers{})

	err := server.Start()
	if err != nil {
		t.Fatalf("failed to start server: %v", err)
	}
	defer server.Shutdown()

	addr := server.Address()

	resp, err := http.Get("http://" + addr + "/metrics")
	if err != nil {
		t.Fatalf("failed to make request: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != 200 {
		t.Errorf("expected status 200, got %d", resp.StatusCode)
	}

	// Verify Content-Type is text/plain (Prometheus format)
	contentType := resp.Header.Get("Content-Type")
	if contentType == "" {
		t.Error("expected Content-Type header")
	}

	// Read body and verify it contains expected metrics
	body := make([]byte, 32768)
	n, _ := resp.Body.Read(body)
	bodyStr := string(body[:n])

	// Check for some expected metrics
	expectedMetrics := []string{
		"permission_mongo_http_requests_total",
		"permission_mongo_http_request_duration_seconds",
		"permission_mongo_server_goroutines",
	}

	for _, metric := range expectedMetrics {
		found := false
		for _, line := range []string{bodyStr} {
			if contains(line, metric) {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("expected metrics output to contain %q", metric)
		}
	}
}

// helper function for string contains
func contains(s, substr string) bool {
	return len(s) >= len(substr) && (s == substr || len(s) > 0 && containsAt(s, substr))
}

func containsAt(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}

// Integration test for all API endpoints
func TestServer_APIEndpoints(t *testing.T) {
	cfg := createTestServerConfig()
	cfg.Server.Port = 0

	server := NewServer(cfg)
	server.RegisterHandlers(&Handlers{})

	err := server.Start()
	if err != nil {
		t.Fatalf("failed to start server: %v", err)
	}
	defer server.Shutdown()

	addr := server.Address()

	tests := []struct {
		method string
		path   string
		status int
	}{
		{"GET", "/health", 200},
		{"GET", "/users", 200},          // list
		{"GET", "/users/123", 200},      // get
		{"POST", "/users", 201},         // create
		{"PUT", "/users/123", 200},      // update
		{"DELETE", "/users/123", 204},   // delete
		{"POST", "/users/batch", 201},   // batch create
		{"PUT", "/users/batch", 200},    // batch update
		{"DELETE", "/users/batch", 200}, // batch delete
		{"POST", "/users/aggregate", 200},
		{"POST", "/users/count", 200},
		{"GET", "/users/123/versions", 200},
		{"GET", "/users/123/versions/5", 200},
		{"GET", "/users/123/diff/3/5", 200},
		{"POST", "/users/123/restore/5", 200},
	}

	client := &http.Client{}
	for _, tt := range tests {
		t.Run(tt.method+" "+tt.path, func(t *testing.T) {
			req, _ := http.NewRequest(tt.method, "http://"+addr+tt.path, nil)
			resp, err := client.Do(req)
			if err != nil {
				t.Fatalf("failed to make request: %v", err)
			}
			defer resp.Body.Close()

			if resp.StatusCode != tt.status {
				t.Errorf("expected status %d, got %d", tt.status, resp.StatusCode)
			}
		})
	}
}
