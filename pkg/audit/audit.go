// Package audit provides audit logging functionality with MongoDB and webhook support.
package audit

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"github.com/permission-mongo/permission-mongo/pkg/config"
	"github.com/permission-mongo/permission-mongo/pkg/logging"
	"github.com/permission-mongo/permission-mongo/pkg/metrics"
	"github.com/permission-mongo/permission-mongo/pkg/store"
	"go.mongodb.org/mongo-driver/bson"
)

// Common errors returned by the audit logger.
var (
	ErrLoggerNotStarted = errors.New("audit logger not started")
	ErrLoggerStopped    = errors.New("audit logger has been stopped")
	ErrWebhookFailed    = errors.New("webhook delivery failed")
	ErrInvalidEvent     = errors.New("invalid audit event")
)

// Action types for audit events.
const (
	ActionCreate  = "create"
	ActionRead    = "read"
	ActionUpdate  = "update"
	ActionDelete  = "delete"
	ActionRestore = "restore"
)

// Default constants for async MongoDB logging.
const (
	DefaultLogChannelSize = 10000
	DefaultMongoWorkers   = 4
	DefaultBatchSize      = 100
	DefaultFlushInterval  = 100 * time.Millisecond
)

// FieldChange represents a change to a single field in a document.
type FieldChange struct {
	Field string      `bson:"field" json:"field"`
	From  interface{} `bson:"from" json:"from"`
	To    interface{} `bson:"to" json:"to"`
}

// AuditEvent represents an audit event to be logged.
type AuditEvent struct {
	TenantID   string        `bson:"tenant_id" json:"tenant_id"`
	UserID     string        `bson:"user_id" json:"user_id"`
	UserRoles  []string      `bson:"user_roles" json:"user_roles"`
	Action     string        `bson:"action" json:"action"`
	Collection string        `bson:"collection" json:"collection"`
	DocID      string        `bson:"doc_id" json:"doc_id"`
	DocVersion int           `bson:"doc_version" json:"doc_version"`
	Changes    []FieldChange `bson:"changes,omitempty" json:"changes,omitempty"`
	RequestID  string        `bson:"request_id" json:"request_id"`
	IPAddress  string        `bson:"ip_address" json:"ip_address"`
	UserAgent  string        `bson:"user_agent" json:"user_agent"`
	LatencyMs  int64         `bson:"latency_ms" json:"latency_ms"`
	Success    bool          `bson:"success" json:"success"`
	Error      string        `bson:"error,omitempty" json:"error,omitempty"`
}

// AuditLog represents a stored audit log entry with additional metadata.
type AuditLog struct {
	ID         string        `bson:"_id" json:"id"`
	TenantID   string        `bson:"tenant_id" json:"tenant_id"`
	UserID     string        `bson:"user_id" json:"user_id"`
	UserRoles  []string      `bson:"user_roles" json:"user_roles"`
	Action     string        `bson:"action" json:"action"`
	Collection string        `bson:"collection" json:"collection"`
	DocID      string        `bson:"doc_id" json:"doc_id"`
	DocVersion int           `bson:"doc_version" json:"doc_version"`
	Changes    []FieldChange `bson:"changes,omitempty" json:"changes,omitempty"`
	RequestID  string        `bson:"request_id" json:"request_id"`
	IPAddress  string        `bson:"ip_address" json:"ip_address"`
	UserAgent  string        `bson:"user_agent" json:"user_agent"`
	Timestamp  time.Time     `bson:"timestamp" json:"timestamp"`
	LatencyMs  int64         `bson:"latency_ms" json:"latency_ms"`
	Success    bool          `bson:"success" json:"success"`
	Error      string        `bson:"error,omitempty" json:"error,omitempty"`
}

// AuditFilter represents filter criteria for querying audit logs.
type AuditFilter struct {
	TenantID   string
	UserID     string
	Collection string
	DocID      string
	Action     string
	Success    *bool
	StartTime  time.Time
	EndTime    time.Time
}

// QueryOpts represents pagination and sorting options for queries.
type QueryOpts struct {
	Limit   int64
	Skip    int64
	SortBy  string
	SortAsc bool
}

// WebhookBatch represents a batch of audit logs sent to a webhook.
type WebhookBatch struct {
	BatchID   string     `json:"batch_id"`
	Count     int        `json:"count"`
	Logs      []AuditLog `json:"logs"`
	Timestamp time.Time  `json:"timestamp"`
}

// AuditBuffer holds events pending webhook delivery.
type AuditBuffer struct {
	events []AuditLog
	mu     sync.Mutex
}

// NewAuditBuffer creates a new audit buffer.
func NewAuditBuffer() *AuditBuffer {
	return &AuditBuffer{
		events: make([]AuditLog, 0),
	}
}

// Add adds an event to the buffer.
func (b *AuditBuffer) Add(event AuditLog) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.events = append(b.events, event)
}

// Len returns the current number of events in the buffer.
func (b *AuditBuffer) Len() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return len(b.events)
}

// Drain removes and returns all events from the buffer.
func (b *AuditBuffer) Drain() []AuditLog {
	b.mu.Lock()
	defer b.mu.Unlock()
	events := b.events
	b.events = make([]AuditLog, 0)
	return events
}

// DrainN removes and returns up to n events from the buffer.
func (b *AuditBuffer) DrainN(n int) []AuditLog {
	b.mu.Lock()
	defer b.mu.Unlock()
	if n >= len(b.events) {
		events := b.events
		b.events = make([]AuditLog, 0)
		return events
	}
	events := b.events[:n]
	b.events = b.events[n:]
	return events
}

// Logger provides audit logging with MongoDB and webhook support.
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

	// Async MongoDB logging infrastructure
	logChan      chan AuditLog  // buffered channel for async logging
	droppedLogs  int64          // atomic counter for dropped logs when channel full
	mongoWorkers int            // number of worker goroutines
	mongoWg      sync.WaitGroup // wait group for mongo workers
}

// NewLogger creates a new audit logger.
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
		started:      false,
		stopped:      false,
		logChan:      make(chan AuditLog, DefaultLogChannelSize),
		droppedLogs:  0,
		mongoWorkers: DefaultMongoWorkers,
	}
}

// NewLoggerWithHTTPClient creates a new audit logger with a custom HTTP client.
func NewLoggerWithHTTPClient(cfg *config.AuditFullConfig, mongoStore *store.MongoStore, httpClient *http.Client) *Logger {
	logger := NewLogger(cfg, mongoStore)
	if httpClient != nil {
		logger.httpClient = httpClient
	}
	return logger
}

// Start starts background workers (webhook flusher and MongoDB workers).
func (l *Logger) Start() {
	l.mu.Lock()
	defer l.mu.Unlock()

	if l.started || l.stopped {
		return
	}

	l.started = true

	// Start webhook flusher if webhooks are enabled
	if l.config.Storage.Webhook.Enabled {
		go l.webhookFlusher()
	}

	// Start MongoDB workers if MongoDB is enabled
	if l.config.Storage.MongoDB.Enabled && l.store != nil {
		for i := 0; i < l.mongoWorkers; i++ {
			l.mongoWg.Add(1)
			go l.mongoWorker()
		}
	}
}

// Stop stops background workers and flushes remaining logs.
func (l *Logger) Stop() {
	l.mu.Lock()
	if !l.started || l.stopped {
		l.mu.Unlock()
		return
	}
	l.stopped = true
	l.mu.Unlock()

	// Close logChan to signal MongoDB workers to stop
	// This will cause workers to drain remaining logs and exit
	close(l.logChan)

	// Wait for MongoDB workers to finish
	l.mongoWg.Wait()

	// Signal stop for webhook flusher
	close(l.stopCh)

	// Wait for webhook flusher to finish if webhooks are enabled
	if l.config.Storage.Webhook.Enabled {
		<-l.doneCh
	}
}

// mongoWorker reads from logChan in batches and flushes to MongoDB.
func (l *Logger) mongoWorker() {
	defer l.mongoWg.Done()

	batch := make([]AuditLog, 0, DefaultBatchSize)
	ticker := time.NewTicker(DefaultFlushInterval)
	defer ticker.Stop()

	for {
		select {
		case logEntry, ok := <-l.logChan:
			if !ok {
				// Channel closed, flush remaining logs and exit
				if len(batch) > 0 {
					l.flushMongoBatch(batch)
				}
				return
			}

			batch = append(batch, logEntry)

			// Flush when batch is full
			if len(batch) >= DefaultBatchSize {
				l.flushMongoBatch(batch)
				batch = make([]AuditLog, 0, DefaultBatchSize)
			}

		case <-ticker.C:
			// Flush on timer if there are any logs
			if len(batch) > 0 {
				l.flushMongoBatch(batch)
				batch = make([]AuditLog, 0, DefaultBatchSize)
			}
		}
	}
}

// flushMongoBatch inserts a batch of logs into MongoDB.
func (l *Logger) flushMongoBatch(batch []AuditLog) {
	if len(batch) == 0 {
		return
	}

	// Record batch size metric
	metrics.AuditBatchSize.Observe(float64(len(batch)))
	// Update queue size after consuming batch
	metrics.AuditQueueSize.Set(float64(len(l.logChan)))

	collection := l.config.Storage.MongoDB.Collection
	if collection == "" {
		collection = "_pm_audit"
	}

	// Convert AuditLog to []interface{} for InsertMany
	docs := make([]interface{}, len(batch))
	for i, logEntry := range batch {
		doc := map[string]interface{}{
			"tenant_id":   logEntry.TenantID,
			"user_id":     logEntry.UserID,
			"user_roles":  logEntry.UserRoles,
			"action":      logEntry.Action,
			"collection":  logEntry.Collection,
			"doc_id":      logEntry.DocID,
			"doc_version": logEntry.DocVersion,
			"request_id":  logEntry.RequestID,
			"ip_address":  logEntry.IPAddress,
			"user_agent":  logEntry.UserAgent,
			"timestamp":   logEntry.Timestamp,
			"latency_ms":  logEntry.LatencyMs,
			"success":     logEntry.Success,
		}

		if logEntry.Error != "" {
			doc["error"] = logEntry.Error
		}

		if len(logEntry.Changes) > 0 {
			doc["changes"] = logEntry.Changes
		}

		docs[i] = doc
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := l.store.InsertMany(ctx, collection, docs); err != nil {
		// Log error but don't fail - audit logging should not block operations
		logging.Error("Failed to insert audit log batch",
			slog.Int("batch_size", len(batch)),
			slog.String("error", err.Error()),
		)
		// Increment failure metrics for each log in the batch
		for _, logEntry := range batch {
			metrics.AuditLogsTotal.WithLabelValues(logEntry.Action, "false").Inc()
		}
	}
}

// webhookFlusher runs in the background and periodically flushes the buffer.
func (l *Logger) webhookFlusher() {
	defer close(l.doneCh)

	flushInterval := time.Duration(l.config.Storage.Webhook.FlushIntervalSeconds) * time.Second
	if flushInterval <= 0 {
		flushInterval = 5 * time.Second
	}

	ticker := time.NewTicker(flushInterval)
	defer ticker.Stop()

	for {
		select {
		case <-l.stopCh:
			// Final flush on shutdown
			l.flushWebhook(context.Background())
			return
		case <-ticker.C:
			l.flushWebhook(context.Background())
		}
	}
}

// flushWebhook sends buffered events to the webhook.
func (l *Logger) flushWebhook(ctx context.Context) {
	batchSize := l.config.Storage.Webhook.BatchSize
	if batchSize <= 0 {
		batchSize = 100
	}

	for l.buffer.Len() > 0 {
		events := l.buffer.DrainN(batchSize)
		if len(events) == 0 {
			return
		}

		if err := l.sendWebhookBatch(ctx, events); err != nil {
			// On failure, put events back in buffer for retry
			// and increment failure metrics
			for _, event := range events {
				l.buffer.Add(event)
				metrics.AuditLogsTotal.WithLabelValues(event.Action, "false").Inc()
			}
			return
		}
	}
}

// sendWebhookBatch sends a batch of events to the webhook with retries.
func (l *Logger) sendWebhookBatch(ctx context.Context, events []AuditLog) error {
	batch := WebhookBatch{
		BatchID:   generateBatchID(),
		Count:     len(events),
		Logs:      events,
		Timestamp: time.Now().UTC(),
	}

	body, err := json.Marshal(batch)
	if err != nil {
		return fmt.Errorf("failed to marshal webhook batch: %w", err)
	}

	// Retry up to 3 times
	maxRetries := 3
	for attempt := 0; attempt < maxRetries; attempt++ {
		if attempt > 0 {
			// Exponential backoff
			time.Sleep(time.Duration(1<<attempt) * time.Second)
		}

		req, err := http.NewRequestWithContext(ctx, http.MethodPost, l.config.Storage.Webhook.URL, bytes.NewReader(body))
		if err != nil {
			return fmt.Errorf("failed to create webhook request: %w", err)
		}

		req.Header.Set("Content-Type", "application/json")
		// Add custom headers
		for k, v := range l.config.Storage.Webhook.Headers {
			req.Header.Set(k, v)
		}

		resp, err := l.httpClient.Do(req)
		if err != nil {
			continue
		}
		resp.Body.Close()

		if resp.StatusCode >= 200 && resp.StatusCode < 300 {
			return nil
		}

		// Non-retryable status codes
		if resp.StatusCode >= 400 && resp.StatusCode < 500 && resp.StatusCode != 429 {
			return fmt.Errorf("%w: status %d", ErrWebhookFailed, resp.StatusCode)
		}
	}

	return ErrWebhookFailed
}

// Log logs an audit event.
func (l *Logger) Log(ctx context.Context, event *AuditEvent) error {
	if event == nil {
		return ErrInvalidEvent
	}

	auditLog := l.eventToLog(event)

	// Store in MongoDB if enabled (async, non-blocking)
	if l.config.Storage.MongoDB.Enabled {
		select {
		case l.logChan <- auditLog:
			// Successfully queued
			metrics.AuditLogsTotal.WithLabelValues(event.Action, "true").Inc()
			metrics.AuditQueueSize.Set(float64(len(l.logChan)))
		default:
			// Channel full, increment dropped counter
			atomic.AddInt64(&l.droppedLogs, 1)
			metrics.AuditLogsDropped.Inc()
			metrics.AuditLogsTotal.WithLabelValues(event.Action, "false").Inc()
		}
	}

	// Add to webhook buffer if enabled
	if l.config.Storage.Webhook.Enabled {
		l.buffer.Add(auditLog)
		// Check if we should flush immediately
		if l.buffer.Len() >= l.config.Storage.Webhook.BatchSize {
			go l.flushWebhook(context.Background())
		}
	}

	return nil
}

// LogRead logs a read operation (if log_reads enabled).
func (l *Logger) LogRead(ctx context.Context, event *AuditEvent) error {
	if !l.config.LogReads {
		return nil
	}
	if event != nil {
		event.Action = ActionRead
	}
	return l.Log(ctx, event)
}

// LogWrite logs a write operation (if log_writes enabled).
func (l *Logger) LogWrite(ctx context.Context, event *AuditEvent) error {
	if !l.config.LogWrites {
		return nil
	}
	// Strip changes if include_changes is false
	if event != nil && !l.config.IncludeChanges {
		event.Changes = nil
	}
	return l.Log(ctx, event)
}

// LogFailed logs a failed permission check (if log_failed enabled).
func (l *Logger) LogFailed(ctx context.Context, event *AuditEvent) error {
	if !l.config.LogFailed {
		return nil
	}
	if event != nil {
		event.Success = false
	}
	return l.Log(ctx, event)
}

// eventToLog converts an AuditEvent to an AuditLog with timestamp.
func (l *Logger) eventToLog(event *AuditEvent) AuditLog {
	log := AuditLog{
		TenantID:   event.TenantID,
		UserID:     event.UserID,
		UserRoles:  event.UserRoles,
		Action:     event.Action,
		Collection: event.Collection,
		DocID:      event.DocID,
		DocVersion: event.DocVersion,
		RequestID:  event.RequestID,
		IPAddress:  event.IPAddress,
		UserAgent:  event.UserAgent,
		Timestamp:  time.Now().UTC(),
		LatencyMs:  event.LatencyMs,
		Success:    event.Success,
		Error:      event.Error,
	}

	// Only include changes if configured
	if l.config.IncludeChanges && event.Changes != nil {
		log.Changes = event.Changes
	}

	return log
}

// storeLog stores an audit log in MongoDB.
func (l *Logger) storeLog(ctx context.Context, log AuditLog) error {
	collection := l.config.Storage.MongoDB.Collection
	if collection == "" {
		collection = "_pm_audit"
	}

	doc := map[string]interface{}{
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
	}

	if log.Error != "" {
		doc["error"] = log.Error
	}

	if len(log.Changes) > 0 {
		doc["changes"] = log.Changes
	}

	_, err := l.store.Create(ctx, collection, doc)
	return err
}

// GetLogs retrieves audit logs matching the filter.
func (l *Logger) GetLogs(ctx context.Context, filter *AuditFilter, opts *QueryOpts) ([]*AuditLog, error) {
	collection := l.config.Storage.MongoDB.Collection
	if collection == "" {
		collection = "_pm_audit"
	}

	bsonFilter := l.buildFilter(filter)

	findOpts := &store.FindOptions{
		Sort: bson.D{{Key: "timestamp", Value: -1}},
	}

	if opts != nil {
		if opts.Limit > 0 {
			findOpts.Limit = opts.Limit
		}
		if opts.Skip > 0 {
			findOpts.Skip = opts.Skip
		}
		if opts.SortBy != "" {
			sortOrder := -1
			if opts.SortAsc {
				sortOrder = 1
			}
			findOpts.Sort = bson.D{{Key: opts.SortBy, Value: sortOrder}}
		}
	}

	docs, err := l.store.Find(ctx, collection, bsonFilter, findOpts)
	if err != nil {
		return nil, fmt.Errorf("failed to query audit logs: %w", err)
	}

	return l.docsToLogs(docs), nil
}

// GetLogsByDocument retrieves audit logs for a specific document.
func (l *Logger) GetLogsByDocument(ctx context.Context, collectionName, docID string) ([]*AuditLog, error) {
	return l.GetLogs(ctx, &AuditFilter{
		Collection: collectionName,
		DocID:      docID,
	}, &QueryOpts{
		SortBy:  "timestamp",
		SortAsc: false,
	})
}

// GetLogsByUser retrieves audit logs for a specific user.
func (l *Logger) GetLogsByUser(ctx context.Context, tenantID, userID string) ([]*AuditLog, error) {
	return l.GetLogs(ctx, &AuditFilter{
		TenantID: tenantID,
		UserID:   userID,
	}, &QueryOpts{
		SortBy:  "timestamp",
		SortAsc: false,
	})
}

// buildFilter builds a BSON filter from AuditFilter.
func (l *Logger) buildFilter(filter *AuditFilter) bson.M {
	f := bson.M{}

	if filter == nil {
		return f
	}

	if filter.TenantID != "" {
		f["tenant_id"] = filter.TenantID
	}
	if filter.UserID != "" {
		f["user_id"] = filter.UserID
	}
	if filter.Collection != "" {
		f["collection"] = filter.Collection
	}
	if filter.DocID != "" {
		f["doc_id"] = filter.DocID
	}
	if filter.Action != "" {
		f["action"] = filter.Action
	}
	if filter.Success != nil {
		f["success"] = *filter.Success
	}

	// Time range filter
	if !filter.StartTime.IsZero() || !filter.EndTime.IsZero() {
		timeFilter := bson.M{}
		if !filter.StartTime.IsZero() {
			timeFilter["$gte"] = filter.StartTime
		}
		if !filter.EndTime.IsZero() {
			timeFilter["$lte"] = filter.EndTime
		}
		f["timestamp"] = timeFilter
	}

	return f
}

// docsToLogs converts MongoDB documents to AuditLog structs.
func (l *Logger) docsToLogs(docs []map[string]interface{}) []*AuditLog {
	logs := make([]*AuditLog, len(docs))
	for i, doc := range docs {
		logs[i] = l.docToLog(doc)
	}
	return logs
}

// docToLog converts a MongoDB document to an AuditLog struct.
func (l *Logger) docToLog(doc map[string]interface{}) *AuditLog {
	log := &AuditLog{}

	if id, ok := doc["_id"].(string); ok {
		log.ID = id
	}
	if tenantID, ok := doc["tenant_id"].(string); ok {
		log.TenantID = tenantID
	}
	if userID, ok := doc["user_id"].(string); ok {
		log.UserID = userID
	}
	if roles, ok := doc["user_roles"].([]interface{}); ok {
		log.UserRoles = interfaceSliceToStringSlice(roles)
	}
	if action, ok := doc["action"].(string); ok {
		log.Action = action
	}
	if collection, ok := doc["collection"].(string); ok {
		log.Collection = collection
	}
	if docID, ok := doc["doc_id"].(string); ok {
		log.DocID = docID
	}
	if docVersion, ok := doc["doc_version"].(int); ok {
		log.DocVersion = docVersion
	} else if docVersion, ok := doc["doc_version"].(int32); ok {
		log.DocVersion = int(docVersion)
	} else if docVersion, ok := doc["doc_version"].(int64); ok {
		log.DocVersion = int(docVersion)
	}
	if requestID, ok := doc["request_id"].(string); ok {
		log.RequestID = requestID
	}
	if ipAddress, ok := doc["ip_address"].(string); ok {
		log.IPAddress = ipAddress
	}
	if userAgent, ok := doc["user_agent"].(string); ok {
		log.UserAgent = userAgent
	}
	if timestamp, ok := doc["timestamp"].(time.Time); ok {
		log.Timestamp = timestamp
	}
	if latencyMs, ok := doc["latency_ms"].(int64); ok {
		log.LatencyMs = latencyMs
	} else if latencyMs, ok := doc["latency_ms"].(int); ok {
		log.LatencyMs = int64(latencyMs)
	} else if latencyMs, ok := doc["latency_ms"].(int32); ok {
		log.LatencyMs = int64(latencyMs)
	}
	if success, ok := doc["success"].(bool); ok {
		log.Success = success
	}
	if errorMsg, ok := doc["error"].(string); ok {
		log.Error = errorMsg
	}

	// Parse changes
	if changes, ok := doc["changes"].([]interface{}); ok {
		log.Changes = make([]FieldChange, 0, len(changes))
		for _, c := range changes {
			if changeMap, ok := c.(map[string]interface{}); ok {
				fc := FieldChange{}
				if field, ok := changeMap["field"].(string); ok {
					fc.Field = field
				}
				fc.From = changeMap["from"]
				fc.To = changeMap["to"]
				log.Changes = append(log.Changes, fc)
			}
		}
	}

	return log
}

// EnsureIndexes creates required indexes on the audit collection.
func (l *Logger) EnsureIndexes(ctx context.Context) error {
	collection := l.config.Storage.MongoDB.Collection
	if collection == "" {
		collection = "_pm_audit"
	}

	ttlDays := l.config.Storage.MongoDB.TTLDays
	if ttlDays <= 0 {
		ttlDays = 90
	}
	ttl := time.Duration(ttlDays) * 24 * time.Hour

	indexes := []store.IndexConfig{
		// TTL index for automatic cleanup
		{
			Fields: []string{"timestamp"},
			Order:  []int{1},
			TTL:    &ttl,
			Name:   "timestamp_ttl",
		},
		// Compound index for tenant + user queries
		{
			Fields: []string{"tenant_id", "user_id"},
			Order:  []int{1, 1},
			Name:   "tenant_user",
		},
		// Compound index for document queries
		{
			Fields: []string{"collection", "doc_id"},
			Order:  []int{1, 1},
			Name:   "collection_doc",
		},
		// Index for action queries
		{
			Fields: []string{"action"},
			Order:  []int{1},
			Name:   "action",
		},
		// Index for request correlation
		{
			Fields: []string{"request_id"},
			Order:  []int{1},
			Sparse: true,
			Name:   "request_id",
		},
		// Compound index for time-based queries with tenant
		{
			Fields: []string{"tenant_id", "timestamp"},
			Order:  []int{1, -1},
			Name:   "tenant_timestamp",
		},
	}

	return l.store.EnsureIndexes(ctx, collection, indexes)
}

// GetCollection returns the audit collection name.
func (l *Logger) GetCollection() string {
	if l.config.Storage.MongoDB.Collection != "" {
		return l.config.Storage.MongoDB.Collection
	}
	return "_pm_audit"
}

// IsEnabled returns true if any audit storage is enabled.
func (l *Logger) IsEnabled() bool {
	return l.config.Storage.MongoDB.Enabled || l.config.Storage.Webhook.Enabled
}

// DroppedLogs returns the number of logs dropped due to full channel.
func (l *Logger) DroppedLogs() int64 {
	return atomic.LoadInt64(&l.droppedLogs)
}

// interfaceSliceToStringSlice converts []interface{} to []string.
func interfaceSliceToStringSlice(in []interface{}) []string {
	out := make([]string, 0, len(in))
	for _, v := range in {
		if s, ok := v.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

// generateBatchID generates a unique batch ID for webhook batches.
func generateBatchID() string {
	return fmt.Sprintf("batch-%d", time.Now().UnixNano())
}
