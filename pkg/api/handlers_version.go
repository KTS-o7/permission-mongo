// Package api provides REST API handlers for Permission Mongo.
package api

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/permission-mongo/permission-mongo/pkg/audit"
	"github.com/permission-mongo/permission-mongo/pkg/auth"
	"github.com/permission-mongo/permission-mongo/pkg/config"
	"github.com/permission-mongo/permission-mongo/pkg/hooks"
	"github.com/permission-mongo/permission-mongo/pkg/rbac"
	"github.com/permission-mongo/permission-mongo/pkg/store"
	"github.com/permission-mongo/permission-mongo/pkg/version"
	"github.com/valyala/fasthttp"
)

// VersionHandler handles version-related operations for collections.
type VersionHandler struct {
	store    *store.MongoStore
	rbac     *rbac.Engine
	schema   *config.SchemaConfig
	policy   *config.PolicyConfig
	hooks    *config.HooksConfig
	version  *version.Manager
	audit    *audit.Logger
	hooksMgr *hooks.Manager
}

// NewVersionHandler creates a new VersionHandler with the given dependencies.
func NewVersionHandler(deps *HandlerDeps) *VersionHandler {
	return &VersionHandler{
		store:    deps.Store,
		rbac:     deps.RBAC,
		schema:   deps.Schema,
		policy:   deps.Policy,
		hooks:    deps.Hooks,
		version:  deps.Version,
		audit:    deps.Audit,
		hooksMgr: deps.HooksMgr,
	}
}

// VersionMetadata provides metadata about a version.
type VersionMetadata struct {
	UpdatedBy string    `json:"updated_by"`
	UpdatedAt time.Time `json:"updated_at"`
}

// VersionResponse represents the response for a version request.
type VersionResponse struct {
	Data     map[string]interface{} `json:"data"`
	Metadata *VersionMetadata       `json:"metadata,omitempty"`
}

// DiffChange represents a single change between versions.
type DiffChange struct {
	Field string      `json:"field"`
	From  interface{} `json:"from"`
	To    interface{} `json:"to"`
}

// DiffResponse represents the response for a diff request.
type DiffResponse struct {
	FromVersion int          `json:"from_version"`
	ToVersion   int          `json:"to_version"`
	Changes     []DiffChange `json:"changes"`
}

// ListVersions handles GET /{collection}/{id}/versions - list all versions.
func (h *VersionHandler) ListVersions(ctx *fasthttp.RequestCtx) {
	// 1. Extract collection and id from path params
	collection := PathParamCollection(ctx)
	id := PathParamID(ctx)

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

	// 3. Check if collection exists in schema
	_, exists := h.schema.GetCollection(collection)
	if !exists {
		WriteErrorWithDetails(ctx, fasthttp.StatusNotFound, ErrCodeCollectionNotFound, "Collection not found", map[string]interface{}{
			"collection": collection,
		})
		return
	}

	// 4. Check RBAC: can user read this collection?
	if !h.canPerformAction(authCtx, collection, config.ActionRead, nil) {
		WriteErrorWithDetails(ctx, fasthttp.StatusForbidden, ErrCodeForbidden, "You don't have permission to perform this action", map[string]interface{}{
			"action":     "read",
			"collection": collection,
		})
		return
	}

	goCtx := context.Background()
	goCtx = auth.NewContext(goCtx, authCtx)

	// 5. Check document exists and user can access it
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

	// Check RBAC with document context
	if !h.canPerformAction(authCtx, collection, config.ActionRead, doc) {
		WriteErrorWithDetails(ctx, fasthttp.StatusForbidden, ErrCodeForbidden, "You don't have permission to access this document", map[string]interface{}{
			"action":     "read",
			"collection": collection,
		})
		return
	}

	// 6. Check if version manager is configured
	if h.version == nil {
		WriteErrorWithDetails(ctx, fasthttp.StatusNotImplemented, "VERSIONING_NOT_ENABLED", "Versioning is not enabled", nil)
		return
	}

	// 7. Get version list from version manager
	versions, err := h.version.GetVersions(goCtx, collection, id)
	if err != nil {
		if errors.Is(err, version.ErrNoVersions) {
			// Return empty list if no versions found
			WriteJSON(ctx, fasthttp.StatusOK, []interface{}{})
			return
		}
		WriteErrorWithDetails(ctx, fasthttp.StatusInternalServerError, ErrCodeInternalError, "Failed to retrieve versions", map[string]interface{}{
			"error": err.Error(),
		})
		return
	}

	// 8. Return version metadata (not full documents)
	// Return in reverse order (newest first)
	versionList := make([]map[string]interface{}, len(versions))
	for i, v := range versions {
		versionList[len(versions)-1-i] = map[string]interface{}{
			"version":    v.Version,
			"updated_by": v.UpdatedBy,
			"updated_at": v.UpdatedAt,
		}
		if v.ChangeReason != "" {
			versionList[len(versions)-1-i]["change_reason"] = v.ChangeReason
		}
	}

	WriteJSON(ctx, fasthttp.StatusOK, versionList)
}

// GetVersion handles GET /{collection}/{id}/versions/{v} - get specific version.
func (h *VersionHandler) GetVersion(ctx *fasthttp.RequestCtx) {
	// 1. Extract collection, id, and version from path params
	collection := PathParamCollection(ctx)
	id := PathParamID(ctx)
	versionStr := PathParamVersion(ctx)

	if collection == "" {
		WriteBadRequest(ctx, "Collection name is required")
		return
	}
	if id == "" {
		WriteBadRequest(ctx, "Document ID is required")
		return
	}
	if versionStr == "" {
		WriteBadRequest(ctx, "Version number is required")
		return
	}

	// Parse version number
	versionNum, err := strconv.Atoi(versionStr)
	if err != nil || versionNum < 1 {
		WriteErrorWithDetails(ctx, fasthttp.StatusBadRequest, ErrCodeBadRequest, "Invalid version number", map[string]interface{}{
			"version": versionStr,
		})
		return
	}

	// 2. Get auth context
	authCtx := h.getAuthContext(ctx)
	if authCtx == nil {
		WriteUnauthorized(ctx, "Authentication required")
		return
	}

	// 3. Check if collection exists in schema
	_, exists := h.schema.GetCollection(collection)
	if !exists {
		WriteErrorWithDetails(ctx, fasthttp.StatusNotFound, ErrCodeCollectionNotFound, "Collection not found", map[string]interface{}{
			"collection": collection,
		})
		return
	}

	// 4. Check RBAC: can user read this collection?
	if !h.canPerformAction(authCtx, collection, config.ActionRead, nil) {
		WriteErrorWithDetails(ctx, fasthttp.StatusForbidden, ErrCodeForbidden, "You don't have permission to perform this action", map[string]interface{}{
			"action":     "read",
			"collection": collection,
		})
		return
	}

	goCtx := context.Background()
	goCtx = auth.NewContext(goCtx, authCtx)

	// 5. Check document exists (for access check)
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

	// Check RBAC with document context
	if !h.canPerformAction(authCtx, collection, config.ActionRead, doc) {
		WriteErrorWithDetails(ctx, fasthttp.StatusForbidden, ErrCodeForbidden, "You don't have permission to access this document", map[string]interface{}{
			"action":     "read",
			"collection": collection,
		})
		return
	}

	// 6. Check if version manager is configured
	if h.version == nil {
		WriteErrorWithDetails(ctx, fasthttp.StatusNotImplemented, "VERSIONING_NOT_ENABLED", "Versioning is not enabled", nil)
		return
	}

	// 7. Get specific version from version manager
	versionDoc, err := h.version.GetVersion(goCtx, collection, id, versionNum)
	if err != nil {
		if errors.Is(err, version.ErrVersionNotFound) {
			WriteErrorWithDetails(ctx, fasthttp.StatusNotFound, ErrCodeVersionNotFound, "Version not found", map[string]interface{}{
				"collection": collection,
				"id":         id,
				"version":    versionNum,
			})
			return
		}
		WriteErrorWithDetails(ctx, fasthttp.StatusInternalServerError, ErrCodeInternalError, "Failed to retrieve version", map[string]interface{}{
			"error": err.Error(),
		})
		return
	}

	// 8. Get version data
	versionData, err := h.version.GetVersionData(goCtx, collection, id, versionNum)
	if err != nil {
		WriteErrorWithDetails(ctx, fasthttp.StatusInternalServerError, ErrCodeInternalError, "Failed to reconstruct version data", map[string]interface{}{
			"error": err.Error(),
		})
		return
	}

	// Add version number to data
	versionData["_version"] = versionNum

	// 9. Apply field policy to returned document
	versionData = h.applyFieldPolicy(authCtx, collection, versionData)

	// 10. Apply field masking
	versionData = h.applyFieldMasking(authCtx, collection, versionData)

	// 11. Return document with metadata
	response := map[string]interface{}{
		"data": versionData,
		"metadata": map[string]interface{}{
			"updated_by": versionDoc.UpdatedBy,
			"updated_at": versionDoc.UpdatedAt,
		},
	}

	WriteJSONRaw(ctx, fasthttp.StatusOK, response)
}

// DiffVersions handles GET /{collection}/{id}/diff/{v1}/{v2} - compare versions.
func (h *VersionHandler) DiffVersions(ctx *fasthttp.RequestCtx) {
	// 1. Extract collection, id, v1, and v2 from path params
	collection := PathParamCollection(ctx)
	id := PathParamID(ctx)
	v1Str := PathParamVersionV1(ctx)
	v2Str := PathParamVersionV2(ctx)

	if collection == "" {
		WriteBadRequest(ctx, "Collection name is required")
		return
	}
	if id == "" {
		WriteBadRequest(ctx, "Document ID is required")
		return
	}
	if v1Str == "" || v2Str == "" {
		WriteBadRequest(ctx, "Both version numbers (v1 and v2) are required")
		return
	}

	// Parse version numbers
	v1, err := strconv.Atoi(v1Str)
	if err != nil || v1 < 1 {
		WriteErrorWithDetails(ctx, fasthttp.StatusBadRequest, ErrCodeBadRequest, "Invalid version number v1", map[string]interface{}{
			"v1": v1Str,
		})
		return
	}

	v2, err := strconv.Atoi(v2Str)
	if err != nil || v2 < 1 {
		WriteErrorWithDetails(ctx, fasthttp.StatusBadRequest, ErrCodeBadRequest, "Invalid version number v2", map[string]interface{}{
			"v2": v2Str,
		})
		return
	}

	// 2. Validate v1 < v2
	if v1 >= v2 {
		WriteErrorWithDetails(ctx, fasthttp.StatusBadRequest, ErrCodeBadRequest, "v1 must be less than v2", map[string]interface{}{
			"v1": v1,
			"v2": v2,
		})
		return
	}

	// 3. Get auth context
	authCtx := h.getAuthContext(ctx)
	if authCtx == nil {
		WriteUnauthorized(ctx, "Authentication required")
		return
	}

	// 4. Check if collection exists in schema
	_, exists := h.schema.GetCollection(collection)
	if !exists {
		WriteErrorWithDetails(ctx, fasthttp.StatusNotFound, ErrCodeCollectionNotFound, "Collection not found", map[string]interface{}{
			"collection": collection,
		})
		return
	}

	// 5. Check RBAC: can user read this collection?
	if !h.canPerformAction(authCtx, collection, config.ActionRead, nil) {
		WriteErrorWithDetails(ctx, fasthttp.StatusForbidden, ErrCodeForbidden, "You don't have permission to perform this action", map[string]interface{}{
			"action":     "read",
			"collection": collection,
		})
		return
	}

	goCtx := context.Background()
	goCtx = auth.NewContext(goCtx, authCtx)

	// 6. Check document exists (for access check)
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

	// Check RBAC with document context
	if !h.canPerformAction(authCtx, collection, config.ActionRead, doc) {
		WriteErrorWithDetails(ctx, fasthttp.StatusForbidden, ErrCodeForbidden, "You don't have permission to access this document", map[string]interface{}{
			"action":     "read",
			"collection": collection,
		})
		return
	}

	// 7. Check if version manager is configured
	if h.version == nil {
		WriteErrorWithDetails(ctx, fasthttp.StatusNotImplemented, "VERSIONING_NOT_ENABLED", "Versioning is not enabled", nil)
		return
	}

	// 8. Get diff from version manager
	changes, err := h.version.DiffVersions(goCtx, collection, id, v1, v2)
	if err != nil {
		if errors.Is(err, version.ErrVersionNotFound) {
			WriteErrorWithDetails(ctx, fasthttp.StatusNotFound, ErrCodeVersionNotFound, "One or both versions not found", map[string]interface{}{
				"collection": collection,
				"id":         id,
				"v1":         v1,
				"v2":         v2,
			})
			return
		}
		WriteErrorWithDetails(ctx, fasthttp.StatusInternalServerError, ErrCodeInternalError, "Failed to compute diff", map[string]interface{}{
			"error": err.Error(),
		})
		return
	}

	// 9. Filter out changes to denied fields
	deniedFields := h.getDeniedFields(authCtx, collection)
	filteredChanges := make([]DiffChange, 0, len(changes))
	for _, change := range changes {
		// Check if the field is denied
		isDenied := false
		for _, denied := range deniedFields {
			if change.Field == denied || strings.HasPrefix(change.Field, denied+".") {
				isDenied = true
				break
			}
		}
		if !isDenied {
			filteredChanges = append(filteredChanges, DiffChange{
				Field: change.Field,
				From:  change.From,
				To:    change.To,
			})
		}
	}

	// 10. Return changes
	response := DiffResponse{
		FromVersion: v1,
		ToVersion:   v2,
		Changes:     filteredChanges,
	}

	WriteJSON(ctx, fasthttp.StatusOK, response)
}

// RestoreVersion handles POST /{collection}/{id}/restore/{v} - restore to version.
func (h *VersionHandler) RestoreVersion(ctx *fasthttp.RequestCtx) {
	// 1. Extract collection, id, and version from path params
	collection := PathParamCollection(ctx)
	id := PathParamID(ctx)
	versionStr := PathParamVersion(ctx)

	if collection == "" {
		WriteBadRequest(ctx, "Collection name is required")
		return
	}
	if id == "" {
		WriteBadRequest(ctx, "Document ID is required")
		return
	}
	if versionStr == "" {
		WriteBadRequest(ctx, "Version number is required")
		return
	}

	// Parse version number
	versionNum, err := strconv.Atoi(versionStr)
	if err != nil || versionNum < 1 {
		WriteErrorWithDetails(ctx, fasthttp.StatusBadRequest, ErrCodeBadRequest, "Invalid version number", map[string]interface{}{
			"version": versionStr,
		})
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

	// 4. Check RBAC: does user have `restore` action?
	if !h.canPerformAction(authCtx, collection, config.ActionRestore, nil) {
		WriteErrorWithDetails(ctx, fasthttp.StatusForbidden, ErrCodeForbidden, "You don't have permission to perform this action", map[string]interface{}{
			"action":     "restore",
			"collection": collection,
		})
		return
	}

	goCtx := context.Background()
	goCtx = auth.NewContext(goCtx, authCtx)

	// 5. Get existing document
	currentDoc, err := h.store.Get(goCtx, collection, id)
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

	// Check RBAC with document context for restore action
	if !h.canPerformAction(authCtx, collection, config.ActionRestore, currentDoc) {
		WriteErrorWithDetails(ctx, fasthttp.StatusForbidden, ErrCodeForbidden, "You don't have permission to restore this document", map[string]interface{}{
			"action":     "restore",
			"collection": collection,
		})
		return
	}

	// 6. Check if version manager is configured
	if h.version == nil {
		WriteErrorWithDetails(ctx, fasthttp.StatusNotImplemented, "VERSIONING_NOT_ENABLED", "Versioning is not enabled", nil)
		return
	}

	// 7. Get restore data from version manager
	restoreData, err := h.version.GetDataForRestore(goCtx, collection, id, versionNum)
	if err != nil {
		if errors.Is(err, version.ErrVersionNotFound) {
			WriteErrorWithDetails(ctx, fasthttp.StatusNotFound, ErrCodeVersionNotFound, "Version not found", map[string]interface{}{
				"collection": collection,
				"id":         id,
				"version":    versionNum,
			})
			return
		}
		WriteErrorWithDetails(ctx, fasthttp.StatusInternalServerError, ErrCodeInternalError, "Failed to retrieve version data", map[string]interface{}{
			"error": err.Error(),
		})
		return
	}

	// Preserve the document ID
	restoreData["_id"] = currentDoc["_id"]

	// Set updated_at and updated_by
	now := time.Now().UTC()
	restoreData["updated_at"] = now
	restoreData["updated_by"] = authCtx.UserID

	// 8. Execute pre_update hooks
	if h.hooksMgr != nil {
		hookEvent := &hooks.HookEvent{
			Collection: collection,
			Action:     "restore",
			UserID:     authCtx.UserID,
			Before:     currentDoc,
			After:      restoreData,
			Metadata: map[string]interface{}{
				"document_id":     id,
				"restore_version": versionNum,
			},
		}
		if err := h.hooksMgr.ExecutePre(goCtx, hookEvent); err != nil {
			WriteErrorWithDetails(ctx, fasthttp.StatusBadRequest, ErrCodeBadRequest, "Pre-restore hook failed", map[string]interface{}{
				"error": err.Error(),
			})
			return
		}
		// Update restoreData with any changes from hooks
		if hookEvent.After != nil {
			restoreData = hookEvent.After
		}
	}

	// 9. Save current state as new version (if versioning enabled)
	if collConfig.Versioning.Enabled {
		_ = h.version.SaveVersion(goCtx, &version.SaveVersionOpts{
			Collection:   collection,
			DocID:        id,
			TenantID:     authCtx.TenantID,
			Document:     currentDoc,
			UpdatedBy:    authCtx.UserID,
			Mode:         version.ModeFull,
			ChangeReason: "Pre-restore snapshot",
		})
	}

	// 10. Update document with restored data
	if err := h.store.Update(goCtx, collection, id, restoreData); err != nil {
		h.logAuditEvent(goCtx, authCtx, "restore", collection, id, currentDoc, restoreData, false, err.Error())
		WriteErrorWithDetails(ctx, fasthttp.StatusInternalServerError, ErrCodeInternalError, "Failed to restore document", map[string]interface{}{
			"error": err.Error(),
		})
		return
	}

	// 11. Execute post_update hooks
	if h.hooksMgr != nil {
		hookEvent := &hooks.HookEvent{
			Collection: collection,
			Action:     "restore",
			UserID:     authCtx.UserID,
			Before:     currentDoc,
			After:      restoreData,
			Metadata: map[string]interface{}{
				"document_id":     id,
				"restore_version": versionNum,
			},
		}
		// Post hooks are best-effort
		_ = h.hooksMgr.ExecutePost(goCtx, hookEvent)
	}

	// 12. Log to audit (action: "restore")
	h.logAuditEvent(goCtx, authCtx, "restore", collection, id, currentDoc, restoreData, true, "")

	// 13. Get the restored document (with new version number)
	restoredDoc, err := h.store.Get(goCtx, collection, id)
	if err != nil {
		// Use restoreData if we can't fetch the restored doc
		restoredDoc = restoreData
	}

	// Get new version number
	versions, _ := h.version.GetVersions(goCtx, collection, id)
	newVersion := 1
	if len(versions) > 0 {
		newVersion = versions[len(versions)-1].Version + 1
	}
	restoredDoc["_version"] = newVersion

	// 14. Apply field policy to response
	responseDoc := h.applyFieldPolicy(authCtx, collection, restoredDoc)

	// 15. Return restored document
	WriteJSON(ctx, fasthttp.StatusOK, responseDoc)
}

// Helper methods

// getAuthContext retrieves the auth context from the request.
func (h *VersionHandler) getAuthContext(ctx *fasthttp.RequestCtx) *auth.AuthContext {
	if authCtx, ok := ctx.UserValue("auth_context").(*auth.AuthContext); ok {
		return authCtx
	}
	return nil
}

// canPerformAction checks if the user can perform the given action on the collection/document.
func (h *VersionHandler) canPerformAction(authCtx *auth.AuthContext, collection string, action config.Action, doc map[string]interface{}) bool {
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
func (h *VersionHandler) evaluateCondition(condition string, authCtx *auth.AuthContext, doc map[string]interface{}) bool {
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
func (h *VersionHandler) authContextToMap(authCtx *auth.AuthContext) map[string]interface{} {
	return map[string]interface{}{
		"id":             authCtx.UserID,
		"tenant_id":      authCtx.TenantID,
		"roles":          authCtx.Roles,
		"subordinates":   authCtx.Subordinates,
		"direct_reports": authCtx.DirectReports,
		"ancestors":      authCtx.Ancestors,
	}
}

// applyFieldPolicy removes denied fields from the document.
func (h *VersionHandler) applyFieldPolicy(authCtx *auth.AuthContext, collection string, doc map[string]interface{}) map[string]interface{} {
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
		// Always allow _id and _version
		allowSet["_id"] = true
		allowSet["_version"] = true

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
func (h *VersionHandler) applyFieldMasking(authCtx *auth.AuthContext, collection string, doc map[string]interface{}) map[string]interface{} {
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
func (h *VersionHandler) maskValue(value string, maskType config.MaskType) string {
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

// getDeniedFields returns the fields that the user cannot read.
func (h *VersionHandler) getDeniedFields(authCtx *auth.AuthContext, collection string) []string {
	if h.policy == nil {
		return nil
	}

	var denyFields []string
	for _, role := range authCtx.Roles {
		rolePolicy := h.policy.GetRolePolicy(collection, role)
		if rolePolicy != nil && rolePolicy.Fields != nil {
			denyFields = append(denyFields, rolePolicy.Fields.Deny...)
		}
	}
	return denyFields
}

// logAuditEvent logs an audit event.
func (h *VersionHandler) logAuditEvent(ctx context.Context, authCtx *auth.AuthContext, action, collection, docID string, before, after map[string]interface{}, success bool, errMsg string) {
	if h.audit == nil {
		return
	}

	// Compute changes between before and after
	var changes []audit.FieldChange
	if before != nil && after != nil {
		changes = h.computeChanges(before, after)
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
func (h *VersionHandler) computeChanges(before, after map[string]interface{}) []audit.FieldChange {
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
		} else if !h.equalValues(beforeVal, afterVal) {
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
func (h *VersionHandler) equalValues(a, b interface{}) bool {
	// Simple equality check - for complex types, this may need enhancement
	return a == b
}
