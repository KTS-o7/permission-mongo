// Package api provides REST API handlers for Permission Mongo.
package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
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
)

// HandlerDeps contains all dependencies required by CRUD handlers.
type HandlerDeps struct {
	Store     *store.MongoStore
	RBAC      *rbac.Engine
	Schema    *config.SchemaConfig
	Policy    *config.PolicyConfig
	Hooks     *config.HooksConfig
	Validator *schema.Validator
	Version   *version.Manager
	Audit     *audit.Logger
	HooksMgr  *hooks.Manager
}

// CRUDHandler handles CRUD operations for collections.
type CRUDHandler struct {
	store     *store.MongoStore
	rbac      *rbac.Engine
	schema    *config.SchemaConfig
	policy    *config.PolicyConfig
	hooks     *config.HooksConfig
	validator *schema.Validator
	version   *version.Manager
	audit     *audit.Logger
	hooksMgr  *hooks.Manager
}

// NewCRUDHandler creates a new CRUDHandler with the given dependencies.
func NewCRUDHandler(deps *HandlerDeps) *CRUDHandler {
	return &CRUDHandler{
		store:     deps.Store,
		rbac:      deps.RBAC,
		schema:    deps.Schema,
		policy:    deps.Policy,
		hooks:     deps.Hooks,
		validator: deps.Validator,
		version:   deps.Version,
		audit:     deps.Audit,
		hooksMgr:  deps.HooksMgr,
	}
}

// Create handles POST /{collection} - create a new document.
func (h *CRUDHandler) Create(ctx *fasthttp.RequestCtx) {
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

	// 5. Parse JSON body
	var doc map[string]interface{}
	if err := json.Unmarshal(ctx.PostBody(), &doc); err != nil {
		WriteErrorWithDetails(ctx, fasthttp.StatusBadRequest, ErrCodeBadRequest, "Invalid JSON body", map[string]interface{}{
			"error": err.Error(),
		})
		return
	}

	// 6. Set auto fields (created_by, company_id from auth)
	now := time.Now().UTC()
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

	// 7. Validate against schema
	if h.validator != nil {
		validationErrors := h.validator.ValidateDocument(collection, doc)
		if len(validationErrors) > 0 {
			h.writeValidationError(ctx, validationErrors)
			return
		}
	}

	// 8. Execute hooks (pre_create)
	goCtx := context.Background()
	goCtx = auth.NewContext(goCtx, authCtx)

	if h.hooksMgr != nil {
		hookEvent := &hooks.HookEvent{
			Collection: collection,
			Action:     "create",
			UserID:     authCtx.UserID,
			After:      doc,
			Metadata:   make(map[string]interface{}),
		}
		if err := h.hooksMgr.ExecutePre(goCtx, hookEvent); err != nil {
			WriteErrorWithDetails(ctx, fasthttp.StatusBadRequest, ErrCodeBadRequest, "Pre-create hook failed", map[string]interface{}{
				"error": err.Error(),
			})
			return
		}
		// Update doc with any changes from hooks
		if hookEvent.After != nil {
			doc = hookEvent.After
		}
	}

	// 9. Create document in MongoDB
	id, err := h.store.Create(goCtx, collection, doc)
	if err != nil {
		h.logAuditEvent(goCtx, authCtx, "create", collection, "", nil, doc, false, err.Error())
		WriteErrorWithDetails(ctx, fasthttp.StatusInternalServerError, ErrCodeInternalError, "Failed to create document", map[string]interface{}{
			"error": err.Error(),
		})
		return
	}

	// Set the ID in the document
	doc["_id"] = id

	// 10. Execute hooks (post_create)
	if h.hooksMgr != nil {
		hookEvent := &hooks.HookEvent{
			Collection: collection,
			Action:     "create",
			UserID:     authCtx.UserID,
			After:      doc,
			Metadata: map[string]interface{}{
				"document_id": id,
			},
		}
		// Post hooks are best-effort, don't fail the request
		_ = h.hooksMgr.ExecutePost(goCtx, hookEvent)
	}

	// 11. Log to audit
	h.logAuditEvent(goCtx, authCtx, "create", collection, id, nil, doc, true, "")

	// 12. Apply field policy to response
	responseDoc := h.applyFieldPolicy(authCtx, collection, doc)

	// 13. Return created document
	WriteCreated(ctx, responseDoc)
}

// Get handles GET /{collection}/{id} - retrieve a document.
func (h *CRUDHandler) Get(ctx *fasthttp.RequestCtx) {
	// 1. Extract collection and id from URL
	collection := h.extractCollection(ctx)
	id := h.extractID(ctx)

	if collection == "" {
		WriteBadRequest(ctx, "Collection name is required")
		return
	}
	if id == "" {
		WriteBadRequest(ctx, "Document ID is required")
		return
	}

	// 2. Get auth context
	authCtx := h.getAuthContext(ctx)
	if authCtx == nil {
		WriteUnauthorized(ctx, "Authentication required")
		return
	}

	// Check if collection exists
	collConfig, exists := h.schema.GetCollection(collection)
	if !exists {
		WriteErrorWithDetails(ctx, fasthttp.StatusNotFound, ErrCodeCollectionNotFound, "Collection not found", map[string]interface{}{
			"collection": collection,
		})
		return
	}

	// 3. Get document from MongoDB
	goCtx := context.Background()
	goCtx = auth.NewContext(goCtx, authCtx)

	doc, err := h.store.Get(goCtx, collection, id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			WriteErrorWithDetails(ctx, fasthttp.StatusNotFound, ErrCodeDocumentNotFound, "Document not found", map[string]interface{}{
				"collection": collection,
				"id":         id,
			})
			return
		}
		if errors.Is(err, store.ErrInvalidID) {
			WriteErrorWithDetails(ctx, fasthttp.StatusBadRequest, ErrCodeBadRequest, "Invalid document ID", map[string]interface{}{
				"id": id,
			})
			return
		}
		WriteErrorWithDetails(ctx, fasthttp.StatusInternalServerError, ErrCodeInternalError, "Failed to retrieve document", map[string]interface{}{
			"error": err.Error(),
		})
		return
	}

	// 4. Check RBAC: can user read this document?
	if !h.canPerformAction(authCtx, collection, config.ActionRead, doc) {
		WriteErrorWithDetails(ctx, fasthttp.StatusForbidden, ErrCodeForbidden, "You don't have permission to perform this action", map[string]interface{}{
			"action":     "read",
			"collection": collection,
		})
		return
	}

	// 5. Log to audit (if log_reads is enabled)
	h.logAuditEvent(goCtx, authCtx, "read", collection, id, nil, doc, true, "")

	// 6. Calculate virtual computed fields
	doc = h.calculateComputedFields(collConfig, doc)

	// 7. Apply field policy (hide denied fields)
	doc = h.applyFieldPolicy(authCtx, collection, doc)

	// 8. Apply field masking
	doc = h.applyFieldMasking(authCtx, collection, doc)

	// 9. Return document
	WriteJSON(ctx, fasthttp.StatusOK, doc)
}

// Update handles PUT /{collection}/{id} - update a document.
func (h *CRUDHandler) Update(ctx *fasthttp.RequestCtx) {
	// 1. Extract collection and id from URL
	collection := h.extractCollection(ctx)
	id := h.extractID(ctx)

	if collection == "" {
		WriteBadRequest(ctx, "Collection name is required")
		return
	}
	if id == "" {
		WriteBadRequest(ctx, "Document ID is required")
		return
	}

	// 2. Get auth context
	authCtx := h.getAuthContext(ctx)
	if authCtx == nil {
		WriteUnauthorized(ctx, "Authentication required")
		return
	}

	// Check if collection exists
	collConfig, exists := h.schema.GetCollection(collection)
	if !exists {
		WriteErrorWithDetails(ctx, fasthttp.StatusNotFound, ErrCodeCollectionNotFound, "Collection not found", map[string]interface{}{
			"collection": collection,
		})
		return
	}

	goCtx := context.Background()
	goCtx = auth.NewContext(goCtx, authCtx)

	// 3. Get existing document
	oldDoc, err := h.store.Get(goCtx, collection, id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			WriteErrorWithDetails(ctx, fasthttp.StatusNotFound, ErrCodeDocumentNotFound, "Document not found", map[string]interface{}{
				"collection": collection,
				"id":         id,
			})
			return
		}
		if errors.Is(err, store.ErrInvalidID) {
			WriteErrorWithDetails(ctx, fasthttp.StatusBadRequest, ErrCodeBadRequest, "Invalid document ID", map[string]interface{}{
				"id": id,
			})
			return
		}
		WriteErrorWithDetails(ctx, fasthttp.StatusInternalServerError, ErrCodeInternalError, "Failed to retrieve document", map[string]interface{}{
			"error": err.Error(),
		})
		return
	}

	// 4. Check RBAC: can user update this document?
	if !h.canPerformAction(authCtx, collection, config.ActionUpdate, oldDoc) {
		WriteErrorWithDetails(ctx, fasthttp.StatusForbidden, ErrCodeForbidden, "You don't have permission to perform this action", map[string]interface{}{
			"action":     "update",
			"collection": collection,
		})
		return
	}

	// 5. Parse JSON body
	var updateDoc map[string]interface{}
	if err := json.Unmarshal(ctx.PostBody(), &updateDoc); err != nil {
		WriteErrorWithDetails(ctx, fasthttp.StatusBadRequest, ErrCodeBadRequest, "Invalid JSON body", map[string]interface{}{
			"error": err.Error(),
		})
		return
	}

	// 6. Check deny_write fields
	deniedFields := h.getDenyWriteFields(authCtx, collection)
	for field := range updateDoc {
		for _, denied := range deniedFields {
			if field == denied {
				WriteErrorWithDetails(ctx, fasthttp.StatusForbidden, ErrCodeForbidden, "You don't have permission to modify this field", map[string]interface{}{
					"field": field,
				})
				return
			}
		}
	}

	// 7. Merge old and new document for validation
	mergedDoc := h.mergeDocuments(oldDoc, updateDoc)

	// Set updated_at
	mergedDoc["updated_at"] = time.Now().UTC()
	mergedDoc["updated_by"] = authCtx.UserID

	// 8. Validate against schema (including immutable field check)
	if h.validator != nil {
		validationErrors := h.validator.ValidateUpdate(collection, oldDoc, mergedDoc)
		if len(validationErrors) > 0 {
			h.writeValidationError(ctx, validationErrors)
			return
		}
	}

	// 9. Check immutable fields manually if validator didn't catch it
	immutableFields := collConfig.GetImmutableFields()
	for _, field := range immutableFields {
		if _, changed := updateDoc[field]; changed {
			oldVal, _ := oldDoc[field]
			newVal, _ := updateDoc[field]
			if oldVal != newVal {
				WriteErrorWithDetails(ctx, fasthttp.StatusBadRequest, ErrCodeSchemaValidation, "Cannot modify immutable field", map[string]interface{}{
					"field": field,
				})
				return
			}
		}
	}

	// 10. Execute hooks (pre_update)
	if h.hooksMgr != nil {
		hookEvent := &hooks.HookEvent{
			Collection: collection,
			Action:     "update",
			UserID:     authCtx.UserID,
			Before:     oldDoc,
			After:      mergedDoc,
			Metadata: map[string]interface{}{
				"document_id": id,
			},
		}
		if err := h.hooksMgr.ExecutePre(goCtx, hookEvent); err != nil {
			WriteErrorWithDetails(ctx, fasthttp.StatusBadRequest, ErrCodeBadRequest, "Pre-update hook failed", map[string]interface{}{
				"error": err.Error(),
			})
			return
		}
		// Update doc with any changes from hooks
		if hookEvent.After != nil {
			mergedDoc = hookEvent.After
		}
	}

	// 11. Save version snapshot (if versioning enabled)
	if collConfig.Versioning.Enabled && h.version != nil {
		h.saveVersionSnapshot(id, collection, oldDoc, authCtx.UserID)
	}

	// 12. Update document
	if err := h.store.Update(goCtx, collection, id, mergedDoc); err != nil {
		h.logAuditEvent(goCtx, authCtx, "update", collection, id, oldDoc, mergedDoc, false, err.Error())
		WriteErrorWithDetails(ctx, fasthttp.StatusInternalServerError, ErrCodeInternalError, "Failed to update document", map[string]interface{}{
			"error": err.Error(),
		})
		return
	}

	// 13. Execute hooks (post_update)
	if h.hooksMgr != nil {
		hookEvent := &hooks.HookEvent{
			Collection: collection,
			Action:     "update",
			UserID:     authCtx.UserID,
			Before:     oldDoc,
			After:      mergedDoc,
			Metadata: map[string]interface{}{
				"document_id": id,
			},
		}
		// Post hooks are best-effort
		_ = h.hooksMgr.ExecutePost(goCtx, hookEvent)
	}

	// 14. Log to audit
	h.logAuditEvent(goCtx, authCtx, "update", collection, id, oldDoc, mergedDoc, true, "")

	// 15. Get the updated document
	updatedDoc, err := h.store.Get(goCtx, collection, id)
	if err != nil {
		// Use merged doc if we can't fetch the updated one
		updatedDoc = mergedDoc
	}

	// 16. Apply field policy to response
	responseDoc := h.applyFieldPolicy(authCtx, collection, updatedDoc)

	// 17. Return updated document
	WriteJSON(ctx, fasthttp.StatusOK, responseDoc)
}

// Delete handles DELETE /{collection}/{id} - delete a document.
func (h *CRUDHandler) Delete(ctx *fasthttp.RequestCtx) {
	// 1. Extract collection and id from URL
	collection := h.extractCollection(ctx)
	id := h.extractID(ctx)

	if collection == "" {
		WriteBadRequest(ctx, "Collection name is required")
		return
	}
	if id == "" {
		WriteBadRequest(ctx, "Document ID is required")
		return
	}

	// 2. Get auth context
	authCtx := h.getAuthContext(ctx)
	if authCtx == nil {
		WriteUnauthorized(ctx, "Authentication required")
		return
	}

	// Check if collection exists
	collConfig, exists := h.schema.GetCollection(collection)
	if !exists {
		WriteErrorWithDetails(ctx, fasthttp.StatusNotFound, ErrCodeCollectionNotFound, "Collection not found", map[string]interface{}{
			"collection": collection,
		})
		return
	}

	goCtx := context.Background()
	goCtx = auth.NewContext(goCtx, authCtx)

	// 3. Get existing document
	doc, err := h.store.Get(goCtx, collection, id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			WriteErrorWithDetails(ctx, fasthttp.StatusNotFound, ErrCodeDocumentNotFound, "Document not found", map[string]interface{}{
				"collection": collection,
				"id":         id,
			})
			return
		}
		if errors.Is(err, store.ErrInvalidID) {
			WriteErrorWithDetails(ctx, fasthttp.StatusBadRequest, ErrCodeBadRequest, "Invalid document ID", map[string]interface{}{
				"id": id,
			})
			return
		}
		WriteErrorWithDetails(ctx, fasthttp.StatusInternalServerError, ErrCodeInternalError, "Failed to retrieve document", map[string]interface{}{
			"error": err.Error(),
		})
		return
	}

	// 4. Check RBAC: can user delete this document?
	if !h.canPerformAction(authCtx, collection, config.ActionDelete, doc) {
		WriteErrorWithDetails(ctx, fasthttp.StatusForbidden, ErrCodeForbidden, "You don't have permission to perform this action", map[string]interface{}{
			"action":     "delete",
			"collection": collection,
		})
		return
	}

	// 5. Execute hooks (pre_delete)
	if h.hooksMgr != nil {
		hookEvent := &hooks.HookEvent{
			Collection: collection,
			Action:     "delete",
			UserID:     authCtx.UserID,
			Before:     doc,
			Metadata: map[string]interface{}{
				"document_id": id,
			},
		}
		if err := h.hooksMgr.ExecutePre(goCtx, hookEvent); err != nil {
			WriteErrorWithDetails(ctx, fasthttp.StatusBadRequest, ErrCodeBadRequest, "Pre-delete hook failed", map[string]interface{}{
				"error": err.Error(),
			})
			return
		}
	}

	// 6. Save final version snapshot (if versioning enabled)
	if collConfig.Versioning.Enabled && h.version != nil {
		h.saveVersionSnapshot(id, collection, doc, authCtx.UserID)
	}

	// 7. Delete document
	if err := h.store.Delete(goCtx, collection, id); err != nil {
		h.logAuditEvent(goCtx, authCtx, "delete", collection, id, doc, nil, false, err.Error())
		WriteErrorWithDetails(ctx, fasthttp.StatusInternalServerError, ErrCodeInternalError, "Failed to delete document", map[string]interface{}{
			"error": err.Error(),
		})
		return
	}

	// 8. Execute hooks (post_delete)
	if h.hooksMgr != nil {
		hookEvent := &hooks.HookEvent{
			Collection: collection,
			Action:     "delete",
			UserID:     authCtx.UserID,
			Before:     doc,
			Metadata: map[string]interface{}{
				"document_id": id,
			},
		}
		// Post hooks are best-effort
		_ = h.hooksMgr.ExecutePost(goCtx, hookEvent)
	}

	// 9. Log to audit
	h.logAuditEvent(goCtx, authCtx, "delete", collection, id, doc, nil, true, "")

	// 10. Return success
	WriteJSON(ctx, fasthttp.StatusOK, map[string]interface{}{
		"deleted": true,
		"id":      id,
	})
}

// Helper methods

// extractCollection extracts the collection name from the URL path.
func (h *CRUDHandler) extractCollection(ctx *fasthttp.RequestCtx) string {
	// Path format: /{collection} or /{collection}/{id}
	path := string(ctx.Path())
	parts := strings.Split(strings.Trim(path, "/"), "/")
	if len(parts) > 0 && parts[0] != "" {
		return parts[0]
	}
	return ""
}

// extractID extracts the document ID from the URL path.
func (h *CRUDHandler) extractID(ctx *fasthttp.RequestCtx) string {
	// Path format: /{collection}/{id}
	path := string(ctx.Path())
	parts := strings.Split(strings.Trim(path, "/"), "/")
	if len(parts) > 1 {
		return parts[1]
	}
	return ""
}

// getAuthContext retrieves the auth context from the request.
func (h *CRUDHandler) getAuthContext(ctx *fasthttp.RequestCtx) *auth.AuthContext {
	// Try to get from request context (set by middleware)
	if authCtx, ok := ctx.UserValue("auth_context").(*auth.AuthContext); ok {
		return authCtx
	}
	return nil
}

// canPerformAction checks if the user can perform the given action on the collection/document.
func (h *CRUDHandler) canPerformAction(authCtx *auth.AuthContext, collection string, action config.Action, doc map[string]interface{}) bool {
	if h.policy == nil {
		// If no policy is configured, allow all actions
		return true
	}

	// Check each role the user has
	for _, role := range authCtx.Roles {
		if h.policy.HasAction(collection, role, action) {
			// Get the policy to check the "when" condition
			rolePolicy := h.policy.GetRolePolicy(collection, role)
			if rolePolicy == nil {
				continue
			}

			// If no "when" condition, the action is allowed
			if rolePolicy.When == "" {
				return true
			}

			// Evaluate the "when" condition
			if h.evaluateCondition(rolePolicy.When, authCtx, doc) {
				return true
			}
		}
	}

	return false
}

// evaluateCondition evaluates a RBAC condition expression.
func (h *CRUDHandler) evaluateCondition(condition string, authCtx *auth.AuthContext, doc map[string]interface{}) bool {
	if h.rbac == nil {
		// If no RBAC engine, allow by default
		return true
	}

	rbacCtx := rbac.Context{
		User:     h.authContextToMap(authCtx),
		Resource: doc,
		Action:   "",
	}

	result, err := h.rbac.Evaluate(condition, rbacCtx)
	if err != nil {
		// On error, deny by default
		return false
	}
	return result
}

// authContextToMap converts AuthContext to a map for RBAC evaluation.
func (h *CRUDHandler) authContextToMap(authCtx *auth.AuthContext) map[string]interface{} {
	return map[string]interface{}{
		"id":             authCtx.UserID,
		"tenant_id":      authCtx.TenantID,
		"roles":          authCtx.Roles,
		"subordinates":   authCtx.Subordinates,
		"direct_reports": authCtx.DirectReports,
		"ancestors":      authCtx.Ancestors,
	}
}

// getDenyWriteFields returns the fields that the user cannot write to.
func (h *CRUDHandler) getDenyWriteFields(authCtx *auth.AuthContext, collection string) []string {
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

// applyFieldPolicy removes denied fields from the document.
func (h *CRUDHandler) applyFieldPolicy(authCtx *auth.AuthContext, collection string, doc map[string]interface{}) map[string]interface{} {
	if h.policy == nil || doc == nil {
		return doc
	}

	// Create a copy of the document
	result := make(map[string]interface{})
	for k, v := range doc {
		result[k] = v
	}

	// Get denied fields from all roles
	var denyFields []string
	var allowFields []string

	for _, role := range authCtx.Roles {
		rolePolicy := h.policy.GetRolePolicy(collection, role)
		if rolePolicy != nil && rolePolicy.Fields != nil {
			denyFields = append(denyFields, rolePolicy.Fields.Deny...)
			allowFields = append(allowFields, rolePolicy.Fields.Allow...)
		}
	}

	// If allow list is specified, only keep those fields
	if len(allowFields) > 0 {
		allowSet := make(map[string]bool)
		for _, field := range allowFields {
			allowSet[field] = true
		}
		// Always allow _id
		allowSet["_id"] = true

		for field := range result {
			if !allowSet[field] {
				delete(result, field)
			}
		}
	}

	// Remove denied fields
	for _, field := range denyFields {
		delete(result, field)
	}

	return result
}

// applyFieldMasking applies masking to sensitive fields.
func (h *CRUDHandler) applyFieldMasking(authCtx *auth.AuthContext, collection string, doc map[string]interface{}) map[string]interface{} {
	if h.policy == nil || doc == nil {
		return doc
	}

	// Get mask config from all roles
	maskConfig := make(map[string]config.MaskType)
	for _, role := range authCtx.Roles {
		rolePolicy := h.policy.GetRolePolicy(collection, role)
		if rolePolicy != nil && rolePolicy.Fields != nil && rolePolicy.Fields.Mask != nil {
			for field, maskType := range rolePolicy.Fields.Mask {
				maskConfig[field] = maskType
			}
		}
	}

	// Apply masks
	for field, maskType := range maskConfig {
		if val, ok := doc[field]; ok {
			if strVal, isString := val.(string); isString {
				doc[field] = h.maskValue(strVal, maskType)
			}
		}
	}

	return doc
}

// maskValue applies a mask to a string value.
func (h *CRUDHandler) maskValue(value string, maskType config.MaskType) string {
	if value == "" {
		return value
	}

	switch maskType {
	case config.MaskEmail:
		// Show first char and domain: j***@example.com
		atIdx := strings.Index(value, "@")
		if atIdx <= 0 {
			return "***"
		}
		return string(value[0]) + "***" + value[atIdx:]

	case config.MaskPhone:
		// Show last 4 digits: ***-***-1234
		if len(value) <= 4 {
			return "***"
		}
		return "***" + value[len(value)-4:]

	case config.MaskPartial:
		// Show first and last char: j***n
		if len(value) <= 2 {
			return "***"
		}
		return string(value[0]) + "***" + string(value[len(value)-1])

	default:
		return "***"
	}
}

// calculateComputedFields calculates virtual computed fields for a document.
func (h *CRUDHandler) calculateComputedFields(collConfig *config.CollectionConfig, doc map[string]interface{}) map[string]interface{} {
	if collConfig == nil || doc == nil {
		return doc
	}

	// Get computed fields
	computedFields := collConfig.GetComputedFields()
	for _, fieldName := range computedFields {
		field, ok := collConfig.GetField(fieldName)
		if !ok || field.Computed == nil {
			continue
		}

		// Skip if the field should be stored (it's already computed)
		if field.Computed.Store {
			continue
		}

		// TODO: Implement expression evaluation for virtual computed fields
		// For now, we skip virtual computed fields
	}

	return doc
}

// mergeDocuments merges the update document into the original document.
func (h *CRUDHandler) mergeDocuments(original, update map[string]interface{}) map[string]interface{} {
	result := make(map[string]interface{})

	// Copy original
	for k, v := range original {
		result[k] = v
	}

	// Apply updates
	for k, v := range update {
		result[k] = v
	}

	return result
}

// saveVersionSnapshot saves a version snapshot of the document.
func (h *CRUDHandler) saveVersionSnapshot(docID, collection string, doc map[string]interface{}, userID string) {
	if h.version == nil {
		return
	}

	// Get collection config for versioning mode
	collConfig, exists := h.schema.GetCollection(collection)
	if !exists || !collConfig.Versioning.Enabled {
		return
	}

	mode := collConfig.Versioning.Mode
	if mode == "" {
		mode = "full"
	}

	// Extract tenant ID from document if available
	tenantID := ""
	if collConfig.Access.TenantField != "" {
		if tid, ok := doc[collConfig.Access.TenantField]; ok {
			tenantID = fmt.Sprintf("%v", tid)
		}
	}

	// Save the version asynchronously to not block the request
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()

		err := h.version.SaveVersion(ctx, &version.SaveVersionOpts{
			Collection: collection,
			DocID:      docID,
			TenantID:   tenantID,
			Document:   doc,
			UpdatedBy:  userID,
			Mode:       mode,
		})
		if err != nil {
			// Log the error but don't fail the request
			fmt.Printf("Warning: failed to save version for %s/%s: %v\n", collection, docID, err)
		}
	}()
}

// logAuditEvent logs an audit event.
func (h *CRUDHandler) logAuditEvent(ctx context.Context, authCtx *auth.AuthContext, action, collection, docID string, before, after map[string]interface{}, success bool, errMsg string) {
	if h.audit == nil {
		return
	}

	// Compute changes between before and after
	var changes []audit.FieldChange
	if before != nil && after != nil {
		changes = computeChanges(before, after)
	}

	event := &audit.AuditEvent{
		TenantID:   authCtx.TenantID,
		UserID:     authCtx.UserID,
		UserRoles:  authCtx.Roles,
		Action:     action,
		Collection: collection,
		DocID:      docID,
		Changes:    changes,
		Success:    success,
		Error:      errMsg,
	}

	_ = h.audit.Log(ctx, event)
}

// computeChanges computes the field-level changes between before and after documents.
func computeChanges(before, after map[string]interface{}) []audit.FieldChange {
	var changes []audit.FieldChange

	// Check for modified and deleted fields
	for key, beforeVal := range before {
		afterVal, exists := after[key]
		if !exists {
			// Field was deleted
			changes = append(changes, audit.FieldChange{
				Field: key,
				From:  beforeVal,
				To:    nil,
			})
		} else if !equalValues(beforeVal, afterVal) {
			// Field was modified
			changes = append(changes, audit.FieldChange{
				Field: key,
				From:  beforeVal,
				To:    afterVal,
			})
		}
	}

	// Check for new fields
	for key, afterVal := range after {
		if _, exists := before[key]; !exists {
			changes = append(changes, audit.FieldChange{
				Field: key,
				From:  nil,
				To:    afterVal,
			})
		}
	}

	return changes
}

// equalValues compares two values for equality (simple comparison).
func equalValues(a, b interface{}) bool {
	// Simple equality check - for complex types, this may need enhancement
	return fmt.Sprintf("%v", a) == fmt.Sprintf("%v", b)
}

// writeValidationError writes a validation error response.
func (h *CRUDHandler) writeValidationError(ctx *fasthttp.RequestCtx, errors []schema.ValidationError) {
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
