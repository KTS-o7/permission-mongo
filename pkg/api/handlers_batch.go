// Package api provides REST API handlers for Permission Mongo.
package api

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/permission-mongo/permission-mongo/pkg/audit"
	"github.com/permission-mongo/permission-mongo/pkg/auth"
	"github.com/permission-mongo/permission-mongo/pkg/config"
	"github.com/permission-mongo/permission-mongo/pkg/hooks"
	"github.com/permission-mongo/permission-mongo/pkg/rbac"
	"github.com/permission-mongo/permission-mongo/pkg/schema"
	"github.com/permission-mongo/permission-mongo/pkg/store"
	"github.com/permission-mongo/permission-mongo/pkg/version"
	"github.com/valyala/fasthttp"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

// Default batch size limit if not configured
const defaultMaxBatchSize = 1000

// BatchHandler handles batch CRUD operations for collections.
type BatchHandler struct {
	store        *store.MongoStore
	rbac         *rbac.Engine
	schema       *config.SchemaConfig
	policy       *config.PolicyConfig
	hooks        *config.HooksConfig
	validator    *schema.Validator
	version      *version.Manager
	audit        *audit.Logger
	hooksMgr     *hooks.Manager
	maxBatchSize int
}

// NewBatchHandler creates a new BatchHandler with the given dependencies.
func NewBatchHandler(deps *HandlerDeps) *BatchHandler {
	return &BatchHandler{
		store:        deps.Store,
		rbac:         deps.RBAC,
		schema:       deps.Schema,
		policy:       deps.Policy,
		hooks:        deps.Hooks,
		validator:    deps.Validator,
		version:      deps.Version,
		audit:        deps.Audit,
		hooksMgr:     deps.HooksMgr,
		maxBatchSize: defaultMaxBatchSize,
	}
}

// NewBatchHandlerWithConfig creates a new BatchHandler with custom max batch size.
func NewBatchHandlerWithConfig(deps *HandlerDeps, maxBatchSize int) *BatchHandler {
	h := NewBatchHandler(deps)
	if maxBatchSize > 0 {
		h.maxBatchSize = maxBatchSize
	}
	return h
}

// BatchCreateRequest represents the request body for batch create.
type BatchCreateRequest struct {
	Documents []map[string]interface{} `json:"documents"`
}

// BatchCreateResponse represents the response for batch create.
type BatchCreateResponse struct {
	Created []string       `json:"created"`
	Failed  []BatchFailure `json:"failed,omitempty"`
}

// BatchFailure represents a failed document in a batch operation.
type BatchFailure struct {
	Index int        `json:"index"`
	Error BatchError `json:"error"`
}

// BatchError represents an error for a failed batch item.
type BatchError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// BatchUpdateRequest represents the request body for batch update.
type BatchUpdateRequest struct {
	IDs    []string               `json:"ids,omitempty"`
	Filter map[string]interface{} `json:"filter,omitempty"`
	Update map[string]interface{} `json:"update"`
}

// BatchUpdateResponse represents the response for batch update.
type BatchUpdateResponse struct {
	Matched  int64          `json:"matched"`
	Modified int64          `json:"modified"`
	Failed   []BatchFailure `json:"failed,omitempty"`
}

// BatchDeleteRequest represents the request body for batch delete.
type BatchDeleteRequest struct {
	IDs    []string               `json:"ids,omitempty"`
	Filter map[string]interface{} `json:"filter,omitempty"`
}

// BatchDeleteResponse represents the response for batch delete.
type BatchDeleteResponse struct {
	Deleted int64 `json:"deleted"`
}

// BatchCreate handles POST /{collection}/batch - batch create documents.
func (h *BatchHandler) BatchCreate(ctx *fasthttp.RequestCtx) {
	// 1. Extract collection from URL
	collection := h.extractCollection(ctx)
	if collection == "" {
		WriteBadRequest(ctx, "Collection name is required")
		return
	}

	// 2. Get auth context
	authCtx := h.getAuthContext(ctx)
	if authCtx == nil {
		WriteUnauthorized(ctx, "Authentication required")
		return
	}

	// 3. Check if collection exists in schema
	collConfig, exists := h.schema.GetCollection(collection)
	if !exists {
		WriteErrorWithDetails(ctx, fasthttp.StatusNotFound, ErrCodeCollectionNotFound, "Collection not found", map[string]interface{}{
			"collection": collection,
		})
		return
	}

	// 4. Check RBAC: can user create in this collection?
	if !h.canPerformAction(authCtx, collection, config.ActionCreate, nil) {
		WriteErrorWithDetails(ctx, fasthttp.StatusForbidden, ErrCodeForbidden, "You don't have permission to perform this action", map[string]interface{}{
			"action":     "create",
			"collection": collection,
		})
		return
	}

	// 5. Parse request body
	var req BatchCreateRequest
	if err := json.Unmarshal(ctx.PostBody(), &req); err != nil {
		WriteErrorWithDetails(ctx, fasthttp.StatusBadRequest, ErrCodeBadRequest, "Invalid JSON body", map[string]interface{}{
			"error": err.Error(),
		})
		return
	}

	// 6. Validate batch size
	if len(req.Documents) == 0 {
		WriteErrorWithDetails(ctx, fasthttp.StatusBadRequest, ErrCodeBadRequest, "At least one document is required", nil)
		return
	}
	if len(req.Documents) > h.maxBatchSize {
		WriteErrorWithDetails(ctx, fasthttp.StatusBadRequest, ErrCodeBadRequest, fmt.Sprintf("Batch size exceeds maximum limit of %d", h.maxBatchSize), map[string]interface{}{
			"max_batch_size": h.maxBatchSize,
			"requested":      len(req.Documents),
		})
		return
	}

	// 7. Prepare documents and validate
	now := time.Now().UTC()
	var validDocs []map[string]interface{}
	var failures []BatchFailure
	validIndices := make(map[int]int) // maps original index to validDocs index

	for i, doc := range req.Documents {
		// Set auto fields
		doc["created_by"] = authCtx.UserID
		doc["created_at"] = now
		doc["updated_at"] = now

		// Set tenant/company_id from auth if configured
		if collConfig.Access.TenantField != "" {
			doc[collConfig.Access.TenantField] = authCtx.TenantID
		}
		if collConfig.Access.OwnerField != "" {
			doc[collConfig.Access.OwnerField] = authCtx.UserID
		}

		// Validate against schema
		if h.validator != nil {
			validationErrors := h.validator.ValidateDocument(collection, doc)
			if len(validationErrors) > 0 {
				failures = append(failures, BatchFailure{
					Index: i,
					Error: BatchError{
						Code:    ErrCodeSchemaValidation,
						Message: validationErrors[0].Error(),
					},
				})
				continue
			}
		}

		validIndices[i] = len(validDocs)
		validDocs = append(validDocs, doc)
	}

	// 8. Execute pre_create hooks for each valid document
	goCtx := context.Background()
	goCtx = auth.NewContext(goCtx, authCtx)

	if h.hooksMgr != nil {
		var preHookFailures []int
		for i, doc := range validDocs {
			hookEvent := &hooks.HookEvent{
				Collection: collection,
				Action:     "create",
				UserID:     authCtx.UserID,
				After:      doc,
				Metadata:   make(map[string]interface{}),
			}
			if err := h.hooksMgr.ExecutePre(goCtx, hookEvent); err != nil {
				// Find original index
				origIdx := -1
				for orig, validIdx := range validIndices {
					if validIdx == i {
						origIdx = orig
						break
					}
				}
				failures = append(failures, BatchFailure{
					Index: origIdx,
					Error: BatchError{
						Code:    ErrCodeBadRequest,
						Message: fmt.Sprintf("Pre-create hook failed: %s", err.Error()),
					},
				})
				preHookFailures = append(preHookFailures, i)
			} else if hookEvent.After != nil {
				validDocs[i] = hookEvent.After
			}
		}

		// Remove documents that failed pre-hooks
		if len(preHookFailures) > 0 {
			validDocs = h.removeIndices(validDocs, preHookFailures)
			// Update validIndices
			validIndices = h.rebuildIndices(req.Documents, failures)
		}
	}

	// 9. Batch insert
	var createdIDs []string
	if len(validDocs) > 0 {
		ids, err := h.store.CreateMany(goCtx, collection, validDocs)
		if err != nil {
			h.logAuditEvent(goCtx, authCtx, "batch_create", collection, "", nil, nil, false, err.Error())
			WriteErrorWithDetails(ctx, fasthttp.StatusInternalServerError, ErrCodeInternalError, "Failed to create documents", map[string]interface{}{
				"error": err.Error(),
			})
			return
		}
		createdIDs = ids

		// Set IDs in the documents for post hooks
		for i, id := range ids {
			validDocs[i]["_id"] = id
		}
	}

	// 10. Execute post_create hooks (best-effort)
	if h.hooksMgr != nil {
		for i, doc := range validDocs {
			hookEvent := &hooks.HookEvent{
				Collection: collection,
				Action:     "create",
				UserID:     authCtx.UserID,
				After:      doc,
				Metadata: map[string]interface{}{
					"document_id": createdIDs[i],
				},
			}
			_ = h.hooksMgr.ExecutePost(goCtx, hookEvent)
		}
	}

	// 11. Log to audit
	h.logAuditEvent(goCtx, authCtx, "batch_create", collection, "", nil, map[string]interface{}{
		"created_count": len(createdIDs),
		"failed_count":  len(failures),
	}, true, "")

	// 12. Return response
	response := BatchCreateResponse{
		Created: createdIDs,
		Failed:  failures,
	}

	WriteCreated(ctx, response)
}

// BatchUpdate handles PUT /{collection}/batch - batch update documents.
func (h *BatchHandler) BatchUpdate(ctx *fasthttp.RequestCtx) {
	// 1. Extract collection from URL
	collection := h.extractCollection(ctx)
	if collection == "" {
		WriteBadRequest(ctx, "Collection name is required")
		return
	}

	// 2. Get auth context
	authCtx := h.getAuthContext(ctx)
	if authCtx == nil {
		WriteUnauthorized(ctx, "Authentication required")
		return
	}

	// 3. Check if collection exists in schema
	collConfig, exists := h.schema.GetCollection(collection)
	if !exists {
		WriteErrorWithDetails(ctx, fasthttp.StatusNotFound, ErrCodeCollectionNotFound, "Collection not found", map[string]interface{}{
			"collection": collection,
		})
		return
	}

	// 4. Check RBAC: can user update in this collection?
	if !h.canPerformAction(authCtx, collection, config.ActionUpdate, nil) {
		WriteErrorWithDetails(ctx, fasthttp.StatusForbidden, ErrCodeForbidden, "You don't have permission to perform this action", map[string]interface{}{
			"action":     "update",
			"collection": collection,
		})
		return
	}

	// 5. Parse request body
	var req BatchUpdateRequest
	if err := json.Unmarshal(ctx.PostBody(), &req); err != nil {
		WriteErrorWithDetails(ctx, fasthttp.StatusBadRequest, ErrCodeBadRequest, "Invalid JSON body", map[string]interface{}{
			"error": err.Error(),
		})
		return
	}

	// 6. Validate request
	if len(req.IDs) == 0 && len(req.Filter) == 0 {
		WriteErrorWithDetails(ctx, fasthttp.StatusBadRequest, ErrCodeBadRequest, "Either 'ids' or 'filter' must be provided", nil)
		return
	}
	if len(req.Update) == 0 {
		WriteErrorWithDetails(ctx, fasthttp.StatusBadRequest, ErrCodeBadRequest, "Update data is required", nil)
		return
	}
	if len(req.IDs) > h.maxBatchSize {
		WriteErrorWithDetails(ctx, fasthttp.StatusBadRequest, ErrCodeBadRequest, fmt.Sprintf("Batch size exceeds maximum limit of %d", h.maxBatchSize), map[string]interface{}{
			"max_batch_size": h.maxBatchSize,
			"requested":      len(req.IDs),
		})
		return
	}

	// 7. Check deny_write fields
	deniedFields := h.getDenyWriteFields(authCtx, collection)
	for field := range req.Update {
		for _, denied := range deniedFields {
			if field == denied {
				WriteErrorWithDetails(ctx, fasthttp.StatusForbidden, ErrCodeForbidden, "You don't have permission to modify this field", map[string]interface{}{
					"field": field,
				})
				return
			}
		}
	}

	// 8. Validate update data against schema (partial validation)
	if h.validator != nil {
		validationErrors := h.validator.ValidatePartialDocument(collection, req.Update)
		if len(validationErrors) > 0 {
			h.writeValidationError(ctx, validationErrors)
			return
		}
	}

	// 9. Build filter
	goCtx := context.Background()
	goCtx = auth.NewContext(goCtx, authCtx)

	var filter bson.M
	if len(req.IDs) > 0 {
		// Convert string IDs to ObjectIDs
		objectIDs := make([]primitive.ObjectID, 0, len(req.IDs))
		for _, id := range req.IDs {
			oid, err := primitive.ObjectIDFromHex(id)
			if err != nil {
				WriteErrorWithDetails(ctx, fasthttp.StatusBadRequest, ErrCodeBadRequest, "Invalid document ID", map[string]interface{}{
					"id": id,
				})
				return
			}
			objectIDs = append(objectIDs, oid)
		}
		filter = bson.M{"_id": bson.M{"$in": objectIDs}}
	} else {
		filter = h.convertFilter(req.Filter)
	}

	// 10. Combine with RBAC query filter
	rbacFilter := h.getRBACQueryFilter(authCtx, collection, config.ActionUpdate)
	if len(rbacFilter) > 0 {
		filter = bson.M{"$and": []bson.M{filter, rbacFilter}}
	}

	// 11. For version-enabled collections, save versions first
	if collConfig.Versioning.Enabled && h.version != nil {
		// Fetch documents to save versions
		docs, err := h.store.Find(goCtx, collection, filter, nil)
		if err == nil {
			for _, doc := range docs {
				if id, ok := doc["_id"].(string); ok {
					h.saveVersionSnapshot(id, collection, doc, authCtx.UserID)
				}
			}
		}
	}

	// 12. Set updated_at and updated_by
	req.Update["updated_at"] = time.Now().UTC()
	req.Update["updated_by"] = authCtx.UserID

	// 13. Execute bulk update
	update := bson.M{"$set": h.convertToBsonM(req.Update)}
	modifiedCount, err := h.store.UpdateMany(goCtx, collection, filter, update)
	if err != nil {
		h.logAuditEvent(goCtx, authCtx, "batch_update", collection, "", nil, nil, false, err.Error())
		WriteErrorWithDetails(ctx, fasthttp.StatusInternalServerError, ErrCodeInternalError, "Failed to update documents", map[string]interface{}{
			"error": err.Error(),
		})
		return
	}

	// 14. Get matched count
	matchedCount, _ := h.store.Count(goCtx, collection, filter)

	// 15. Log to audit
	h.logAuditEvent(goCtx, authCtx, "batch_update", collection, "", nil, map[string]interface{}{
		"matched":  matchedCount,
		"modified": modifiedCount,
		"filter":   req.Filter,
		"ids":      req.IDs,
	}, true, "")

	// 16. Return response
	response := BatchUpdateResponse{
		Matched:  matchedCount,
		Modified: modifiedCount,
	}

	WriteJSON(ctx, fasthttp.StatusOK, response)
}

// BatchDelete handles DELETE /{collection}/batch - batch delete documents.
func (h *BatchHandler) BatchDelete(ctx *fasthttp.RequestCtx) {
	// 1. Extract collection from URL
	collection := h.extractCollection(ctx)
	if collection == "" {
		WriteBadRequest(ctx, "Collection name is required")
		return
	}

	// 2. Get auth context
	authCtx := h.getAuthContext(ctx)
	if authCtx == nil {
		WriteUnauthorized(ctx, "Authentication required")
		return
	}

	// 3. Check if collection exists in schema
	collConfig, exists := h.schema.GetCollection(collection)
	if !exists {
		WriteErrorWithDetails(ctx, fasthttp.StatusNotFound, ErrCodeCollectionNotFound, "Collection not found", map[string]interface{}{
			"collection": collection,
		})
		return
	}

	// 4. Check RBAC: can user delete in this collection?
	if !h.canPerformAction(authCtx, collection, config.ActionDelete, nil) {
		WriteErrorWithDetails(ctx, fasthttp.StatusForbidden, ErrCodeForbidden, "You don't have permission to perform this action", map[string]interface{}{
			"action":     "delete",
			"collection": collection,
		})
		return
	}

	// 5. Parse request body
	var req BatchDeleteRequest
	if err := json.Unmarshal(ctx.PostBody(), &req); err != nil {
		WriteErrorWithDetails(ctx, fasthttp.StatusBadRequest, ErrCodeBadRequest, "Invalid JSON body", map[string]interface{}{
			"error": err.Error(),
		})
		return
	}

	// 6. Validate request
	if len(req.IDs) == 0 && len(req.Filter) == 0 {
		WriteErrorWithDetails(ctx, fasthttp.StatusBadRequest, ErrCodeBadRequest, "Either 'ids' or 'filter' must be provided", nil)
		return
	}
	if len(req.IDs) > h.maxBatchSize {
		WriteErrorWithDetails(ctx, fasthttp.StatusBadRequest, ErrCodeBadRequest, fmt.Sprintf("Batch size exceeds maximum limit of %d", h.maxBatchSize), map[string]interface{}{
			"max_batch_size": h.maxBatchSize,
			"requested":      len(req.IDs),
		})
		return
	}

	// 7. Build filter
	goCtx := context.Background()
	goCtx = auth.NewContext(goCtx, authCtx)

	var filter bson.M
	if len(req.IDs) > 0 {
		// Convert string IDs to ObjectIDs
		objectIDs := make([]primitive.ObjectID, 0, len(req.IDs))
		for _, id := range req.IDs {
			oid, err := primitive.ObjectIDFromHex(id)
			if err != nil {
				WriteErrorWithDetails(ctx, fasthttp.StatusBadRequest, ErrCodeBadRequest, "Invalid document ID", map[string]interface{}{
					"id": id,
				})
				return
			}
			objectIDs = append(objectIDs, oid)
		}
		filter = bson.M{"_id": bson.M{"$in": objectIDs}}
	} else {
		filter = h.convertFilter(req.Filter)
	}

	// 8. Combine with RBAC query filter
	rbacFilter := h.getRBACQueryFilter(authCtx, collection, config.ActionDelete)
	if len(rbacFilter) > 0 {
		filter = bson.M{"$and": []bson.M{filter, rbacFilter}}
	}

	// 9. For version-enabled collections, save versions before delete
	if collConfig.Versioning.Enabled && h.version != nil {
		docs, err := h.store.Find(goCtx, collection, filter, nil)
		if err == nil {
			for _, doc := range docs {
				if id, ok := doc["_id"].(string); ok {
					h.saveVersionSnapshot(id, collection, doc, authCtx.UserID)
				}
			}
		}
	}

	// 10. Execute pre_delete hooks (best-effort for batch)
	if h.hooksMgr != nil {
		docs, _ := h.store.Find(goCtx, collection, filter, nil)
		for _, doc := range docs {
			hookEvent := &hooks.HookEvent{
				Collection: collection,
				Action:     "delete",
				UserID:     authCtx.UserID,
				Before:     doc,
				Metadata:   make(map[string]interface{}),
			}
			// Pre-delete hooks are best-effort in batch mode
			_ = h.hooksMgr.ExecutePre(goCtx, hookEvent)
		}
	}

	// 11. Execute bulk delete
	deletedCount, err := h.store.DeleteMany(goCtx, collection, filter)
	if err != nil {
		h.logAuditEvent(goCtx, authCtx, "batch_delete", collection, "", nil, nil, false, err.Error())
		WriteErrorWithDetails(ctx, fasthttp.StatusInternalServerError, ErrCodeInternalError, "Failed to delete documents", map[string]interface{}{
			"error": err.Error(),
		})
		return
	}

	// 12. Execute post_delete hooks (best-effort)
	if h.hooksMgr != nil {
		hookEvent := &hooks.HookEvent{
			Collection: collection,
			Action:     "delete",
			UserID:     authCtx.UserID,
			Metadata: map[string]interface{}{
				"deleted_count": deletedCount,
			},
		}
		_ = h.hooksMgr.ExecutePost(goCtx, hookEvent)
	}

	// 13. Log to audit
	h.logAuditEvent(goCtx, authCtx, "batch_delete", collection, "", nil, map[string]interface{}{
		"deleted": deletedCount,
		"filter":  req.Filter,
		"ids":     req.IDs,
	}, true, "")

	// 14. Return response
	response := BatchDeleteResponse{
		Deleted: deletedCount,
	}

	WriteJSON(ctx, fasthttp.StatusOK, response)
}

// Helper methods

// extractCollection extracts the collection name from the URL path.
func (h *BatchHandler) extractCollection(ctx *fasthttp.RequestCtx) string {
	// Try path parameter first
	if collection := PathParamCollection(ctx); collection != "" {
		return collection
	}

	// Fallback to extracting from path
	path := string(ctx.Path())
	parts := splitPath(path)
	if len(parts) > 0 && parts[0] != "" {
		return parts[0]
	}
	return ""
}

// splitPath splits a URL path into parts
func splitPath(path string) []string {
	// Trim leading and trailing slashes
	path = trimSlashes(path)
	if path == "" {
		return nil
	}
	// Split by slash
	var parts []string
	start := 0
	for i := 0; i <= len(path); i++ {
		if i == len(path) || path[i] == '/' {
			if i > start {
				parts = append(parts, path[start:i])
			}
			start = i + 1
		}
	}
	return parts
}

// trimSlashes removes leading and trailing slashes
func trimSlashes(s string) string {
	start := 0
	end := len(s)
	for start < end && s[start] == '/' {
		start++
	}
	for end > start && s[end-1] == '/' {
		end--
	}
	return s[start:end]
}

// getAuthContext retrieves the auth context from the request.
func (h *BatchHandler) getAuthContext(ctx *fasthttp.RequestCtx) *auth.AuthContext {
	return GetAuthContext(ctx)
}

// canPerformAction checks if the user can perform the given action on the collection.
func (h *BatchHandler) canPerformAction(authCtx *auth.AuthContext, collection string, action config.Action, doc map[string]interface{}) bool {
	if h.policy == nil {
		// If no policy is configured, allow all actions
		return true
	}

	// Check each role the user has
	for _, role := range authCtx.Roles {
		if h.policy.HasAction(collection, role, action) {
			rolePolicy := h.policy.GetRolePolicy(collection, role)
			if rolePolicy == nil {
				continue
			}
			if rolePolicy.When == "" {
				return true
			}
			if h.evaluateCondition(rolePolicy.When, authCtx, doc) {
				return true
			}
		}
	}

	return false
}

// evaluateCondition evaluates a RBAC condition expression.
func (h *BatchHandler) evaluateCondition(condition string, authCtx *auth.AuthContext, doc map[string]interface{}) bool {
	if h.rbac == nil {
		return true
	}

	rbacCtx := rbac.Context{
		User:     h.authContextToMap(authCtx),
		Resource: doc,
	}

	result, err := h.rbac.Evaluate(condition, rbacCtx)
	if err != nil {
		return false
	}
	return result
}

// authContextToMap converts AuthContext to a map for RBAC evaluation.
func (h *BatchHandler) authContextToMap(authCtx *auth.AuthContext) map[string]interface{} {
	return map[string]interface{}{
		"id":             authCtx.UserID,
		"tenant_id":      authCtx.TenantID,
		"roles":          authCtx.Roles,
		"subordinates":   authCtx.Subordinates,
		"direct_reports": authCtx.DirectReports,
		"ancestors":      authCtx.Ancestors,
	}
}

// getDenyWriteFields returns fields that the user cannot write to.
func (h *BatchHandler) getDenyWriteFields(authCtx *auth.AuthContext, collection string) []string {
	if h.policy == nil {
		return nil
	}

	var denyWrite []string
	for _, role := range authCtx.Roles {
		rolePolicy := h.policy.GetRolePolicy(collection, role)
		if rolePolicy != nil && rolePolicy.Fields != nil {
			denyWrite = append(denyWrite, rolePolicy.Fields.DenyWrite...)
		}
	}
	return denyWrite
}

// getRBACQueryFilter returns the RBAC query filter for the collection.
func (h *BatchHandler) getRBACQueryFilter(authCtx *auth.AuthContext, collection string, action config.Action) bson.M {
	if h.policy == nil {
		return nil
	}

	for _, role := range authCtx.Roles {
		rolePolicy := h.policy.GetRolePolicy(collection, role)
		if rolePolicy == nil || !h.policy.HasAction(collection, role, action) {
			continue
		}

		if rolePolicy.When == "" {
			// No filter needed
			return nil
		}

		// Compile the when clause to a MongoDB filter
		if h.rbac != nil {
			filter, err := h.rbac.GetQueryFilter(authCtx, collection, schema.Action(action))
			if err == nil {
				return filter
			}
		}
	}

	// No applicable filter found
	return nil
}

// convertFilter converts a generic filter to bson.M
func (h *BatchHandler) convertFilter(filter map[string]interface{}) bson.M {
	if filter == nil {
		return bson.M{}
	}
	return bson.M(filter)
}

// convertToBsonM converts a map to bson.M
func (h *BatchHandler) convertToBsonM(m map[string]interface{}) bson.M {
	if m == nil {
		return bson.M{}
	}
	return bson.M(m)
}

// saveVersionSnapshot saves a version snapshot of the document.
func (h *BatchHandler) saveVersionSnapshot(docID, collection string, doc map[string]interface{}, userID string) {
	if h.version == nil {
		return
	}
	// Placeholder for version manager integration
	_ = docID
	_ = collection
	_ = doc
	_ = userID
}

// logAuditEvent logs an audit event.
func (h *BatchHandler) logAuditEvent(ctx context.Context, authCtx *auth.AuthContext, action, collection, docID string, before, after map[string]interface{}, success bool, errMsg string) {
	if h.audit == nil {
		return
	}

	event := &audit.AuditEvent{
		TenantID:   authCtx.TenantID,
		UserID:     authCtx.UserID,
		UserRoles:  authCtx.Roles,
		Action:     action,
		Collection: collection,
		DocID:      docID,
		Success:    success,
		Error:      errMsg,
	}

	if before != nil || after != nil {
		// Include metadata in changes
		event.Changes = []audit.FieldChange{
			{
				Field: "_metadata",
				From:  before,
				To:    after,
			},
		}
	}

	_ = h.audit.Log(ctx, event)
}

// writeValidationError writes a validation error response.
func (h *BatchHandler) writeValidationError(ctx *fasthttp.RequestCtx, errors []schema.ValidationError) {
	details := make(map[string]interface{})
	errList := make([]map[string]interface{}, len(errors))
	for i, err := range errors {
		errList[i] = map[string]interface{}{
			"field":   err.Field,
			"code":    string(err.Code),
			"message": err.Message,
		}
	}
	details["validation_errors"] = errList

	WriteErrorWithDetails(ctx, fasthttp.StatusBadRequest, ErrCodeSchemaValidation, "Validation failed", details)
}

// removeIndices removes elements at specified indices from a slice.
func (h *BatchHandler) removeIndices(docs []map[string]interface{}, indices []int) []map[string]interface{} {
	// Create a set of indices to remove
	removeSet := make(map[int]bool)
	for _, idx := range indices {
		removeSet[idx] = true
	}

	var result []map[string]interface{}
	for i, doc := range docs {
		if !removeSet[i] {
			result = append(result, doc)
		}
	}
	return result
}

// rebuildIndices rebuilds the validIndices map after removing failed documents.
func (h *BatchHandler) rebuildIndices(originalDocs []map[string]interface{}, failures []BatchFailure) map[int]int {
	// Create a set of failed original indices
	failedSet := make(map[int]bool)
	for _, f := range failures {
		failedSet[f.Index] = true
	}

	validIndices := make(map[int]int)
	validIdx := 0
	for origIdx := range originalDocs {
		if !failedSet[origIdx] {
			validIndices[origIdx] = validIdx
			validIdx++
		}
	}
	return validIndices
}
