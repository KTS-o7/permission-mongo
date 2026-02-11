// Package api provides REST API handlers for Permission Mongo.
package api

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"strconv"
	"strings"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"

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

// QueryHandlerDeps contains all dependencies required by query handlers.
type QueryHandlerDeps struct {
	Store       *store.MongoStore
	RBAC        *rbac.Engine
	Schema      *config.SchemaConfig
	Policy      *config.PolicyConfig
	Hooks       *config.HooksConfig
	Validator   *schema.Validator
	Version     *version.Manager
	Audit       *audit.Logger
	HooksMgr    *hooks.Manager
	Scalability *config.ScalabilityConfig
}

// QueryHandler handles query operations for collections.
type QueryHandler struct {
	store                *store.MongoStore
	rbac                 *rbac.Engine
	schema               *config.SchemaConfig
	policy               *config.PolicyConfig
	hooks                *config.HooksConfig
	validator            *schema.Validator
	version              *version.Manager
	audit                *audit.Logger
	hooksMgr             *hooks.Manager
	maxResultSize        int
	maxAggregationStages int
	defaultLimit         int
}

// NewQueryHandler creates a new QueryHandler with the given dependencies.
func NewQueryHandler(deps *QueryHandlerDeps) *QueryHandler {
	maxResultSize := 10000
	maxAggregationStages := 20
	defaultLimit := 20

	if deps.Scalability != nil {
		if deps.Scalability.MaxResultSize > 0 {
			maxResultSize = deps.Scalability.MaxResultSize
		}
		if deps.Scalability.MaxAggregationStages > 0 {
			maxAggregationStages = deps.Scalability.MaxAggregationStages
		}
	}

	return &QueryHandler{
		store:                deps.Store,
		rbac:                 deps.RBAC,
		schema:               deps.Schema,
		policy:               deps.Policy,
		hooks:                deps.Hooks,
		validator:            deps.Validator,
		version:              deps.Version,
		audit:                deps.Audit,
		hooksMgr:             deps.HooksMgr,
		maxResultSize:        maxResultSize,
		maxAggregationStages: maxAggregationStages,
		defaultLimit:         defaultLimit,
	}
}

// CursorData represents the data encoded in a pagination cursor.
type CursorData struct {
	ID         string                 `json:"_id"`
	SortValues map[string]interface{} `json:"sort_values,omitempty"`
}

// EncodeCursor encodes a cursor from the last document and sort fields.
func EncodeCursor(lastDoc map[string]interface{}, sortFields []string) string {
	if lastDoc == nil {
		return ""
	}

	cursor := CursorData{
		SortValues: make(map[string]interface{}),
	}

	// Get _id
	if id, ok := lastDoc["_id"]; ok {
		cursor.ID = toString(id)
	}

	// Get sort field values
	for _, field := range sortFields {
		// Strip the sort direction prefix
		fieldName := strings.TrimPrefix(field, "-")
		if val, ok := lastDoc[fieldName]; ok {
			cursor.SortValues[fieldName] = val
		}
	}

	data, err := json.Marshal(cursor)
	if err != nil {
		return ""
	}

	return base64.URLEncoding.EncodeToString(data)
}

// DecodeCursor decodes a cursor string into CursorData.
func DecodeCursor(cursor string) (*CursorData, error) {
	if cursor == "" {
		return nil, nil
	}

	data, err := base64.URLEncoding.DecodeString(cursor)
	if err != nil {
		return nil, err
	}

	var cursorData CursorData
	if err := json.Unmarshal(data, &cursorData); err != nil {
		return nil, err
	}

	return &cursorData, nil
}

// List handles GET /{collection} - list documents with filtering and pagination.
func (h *QueryHandler) List(ctx *fasthttp.RequestCtx) {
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

	// 4. Check RBAC: can user read this collection?
	if !h.canPerformAction(authCtx, collection, config.ActionRead, nil) {
		WriteErrorWithDetails(ctx, fasthttp.StatusForbidden, ErrCodeForbidden, "You don't have permission to perform this action", map[string]interface{}{
			"action":     "read",
			"collection": collection,
		})
		return
	}

	// 5. Parse query parameters into filter
	filter, sortFields, limit, cursor, fields, err := h.parseQueryParams(ctx)
	if err != nil {
		WriteBadRequest(ctx, err.Error())
		return
	}

	// 6. Get RBAC query filter and combine with user filter
	rbacFilter, err := h.getRBACQueryFilter(authCtx, collection, schema.ActionRead)
	if err != nil {
		WriteInternalError(ctx, "Failed to get permission filter")
		return
	}

	combinedFilter := h.combineFilters(filter, rbacFilter)

	// 7. Apply cursor-based pagination
	if cursor != "" {
		cursorData, err := DecodeCursor(cursor)
		if err != nil {
			WriteBadRequest(ctx, "Invalid cursor")
			return
		}
		if cursorData != nil {
			cursorFilter := h.buildCursorFilter(cursorData, sortFields)
			combinedFilter = h.combineFilters(combinedFilter, cursorFilter)
		}
	}

	// 8. Build sort specification
	sort := h.buildSort(sortFields)

	// 9. Execute query with limit+1 to detect hasMore
	goCtx := context.Background()
	goCtx = auth.NewContext(goCtx, authCtx)

	findOpts := &store.FindOptions{
		Limit: int64(limit + 1),
		Sort:  sort,
	}

	// Apply field projection if specified
	if len(fields) > 0 {
		projection := make(bson.M)
		for _, field := range fields {
			projection[field] = 1
		}
		// Always include _id for cursor
		projection["_id"] = 1
		findOpts.Projection = projection
	}

	docs, err := h.store.Find(goCtx, collection, combinedFilter, findOpts)
	if err != nil {
		h.logAuditEvent(goCtx, authCtx, "read", collection, "", nil, nil, false, err.Error())
		WriteErrorWithDetails(ctx, fasthttp.StatusInternalServerError, ErrCodeInternalError, "Failed to query documents", map[string]interface{}{
			"error": err.Error(),
		})
		return
	}

	// 10. Determine hasMore and trim results
	hasMore := len(docs) > limit
	if hasMore {
		docs = docs[:limit]
	}

	// 11. Calculate virtual computed fields, apply field policy and masking for each doc
	for i, doc := range docs {
		doc = h.calculateComputedFields(collConfig, doc)
		doc = h.applyFieldPolicy(authCtx, collection, doc)
		doc = h.applyFieldMasking(authCtx, collection, doc)
		docs[i] = doc
	}

	// 12. Get total count (optional - can be expensive for large collections)
	var total int64 = -1 // -1 indicates not computed
	// Only compute total for first page (no cursor)
	if cursor == "" {
		total, err = h.store.Count(goCtx, collection, combinedFilter)
		if err != nil {
			// Don't fail the request, just skip total
			total = -1
		}
	}

	// 13. Build next cursor
	var nextCursor string
	if hasMore && len(docs) > 0 {
		lastDoc := docs[len(docs)-1]
		nextCursor = EncodeCursor(lastDoc, sortFields)
	}

	// 14. Log to audit
	h.logAuditEvent(goCtx, authCtx, "read", collection, "", nil, nil, true, "")

	// 15. Return paginated results
	pagination := &Pagination{
		NextCursor: nextCursor,
	}
	if hasMore {
		pagination.TotalPages = -1 // Unknown
	}
	if total >= 0 {
		pagination.Total = total
	}

	// Use custom response format matching the spec
	response := map[string]interface{}{
		"data": docs,
		"pagination": map[string]interface{}{
			"cursor":   nextCursor,
			"has_more": hasMore,
		},
	}
	if total >= 0 {
		response["pagination"].(map[string]interface{})["total"] = total
	}

	WriteJSONRaw(ctx, fasthttp.StatusOK, response)
}

// Aggregate handles POST /{collection}/aggregate - execute aggregation pipeline.
func (h *QueryHandler) Aggregate(ctx *fasthttp.RequestCtx) {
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
	_, exists := h.schema.GetCollection(collection)
	if !exists {
		WriteErrorWithDetails(ctx, fasthttp.StatusNotFound, ErrCodeCollectionNotFound, "Collection not found", map[string]interface{}{
			"collection": collection,
		})
		return
	}

	// 4. Check RBAC: can user aggregate this collection?
	if !h.canPerformAction(authCtx, collection, config.ActionAggregate, nil) {
		WriteErrorWithDetails(ctx, fasthttp.StatusForbidden, ErrCodeForbidden, "You don't have permission to perform this action", map[string]interface{}{
			"action":     "aggregate",
			"collection": collection,
		})
		return
	}

	// 5. Parse pipeline from body
	var request struct {
		Pipeline []bson.M `json:"pipeline"`
	}
	if err := json.Unmarshal(ctx.PostBody(), &request); err != nil {
		WriteErrorWithDetails(ctx, fasthttp.StatusBadRequest, ErrCodeBadRequest, "Invalid JSON body", map[string]interface{}{
			"error": err.Error(),
		})
		return
	}

	// 6. Validate pipeline length against max_aggregation_stages
	if len(request.Pipeline) > h.maxAggregationStages {
		WriteErrorWithDetails(ctx, fasthttp.StatusBadRequest, ErrCodeBadRequest, "Aggregation pipeline exceeds maximum allowed stages", map[string]interface{}{
			"max_stages":    h.maxAggregationStages,
			"actual_stages": len(request.Pipeline),
		})
		return
	}

	// 7. CRITICAL: Inject RBAC filter as first $match stage
	rbacFilter, err := h.getRBACQueryFilter(authCtx, collection, schema.ActionAggregate)
	if err != nil {
		WriteInternalError(ctx, "Failed to get permission filter")
		return
	}

	// Build final pipeline with RBAC filter at the start
	var pipeline []bson.M
	if len(rbacFilter) > 0 {
		// If there's already a $match as the first stage, merge the filters
		if len(request.Pipeline) > 0 {
			if firstStage, ok := request.Pipeline[0]["$match"]; ok {
				// Merge RBAC filter with existing first $match
				if firstMatch, ok := firstStage.(bson.M); ok {
					mergedMatch := h.combineFilters(firstMatch, rbacFilter)
					pipeline = append(pipeline, bson.M{"$match": mergedMatch})
					pipeline = append(pipeline, request.Pipeline[1:]...)
				} else {
					// First $match is not a bson.M, prepend RBAC filter
					pipeline = append(pipeline, bson.M{"$match": rbacFilter})
					pipeline = append(pipeline, request.Pipeline...)
				}
			} else {
				// First stage is not a $match, prepend RBAC filter
				pipeline = append(pipeline, bson.M{"$match": rbacFilter})
				pipeline = append(pipeline, request.Pipeline...)
			}
		} else {
			// No pipeline provided, just use RBAC filter
			pipeline = append(pipeline, bson.M{"$match": rbacFilter})
		}
	} else {
		// No RBAC filter, use the pipeline as-is
		pipeline = request.Pipeline
	}

	// 8. Execute aggregation
	goCtx := context.Background()
	goCtx = auth.NewContext(goCtx, authCtx)

	results, err := h.store.Aggregate(goCtx, collection, pipeline)
	if err != nil {
		h.logAuditEvent(goCtx, authCtx, "aggregate", collection, "", nil, nil, false, err.Error())
		WriteErrorWithDetails(ctx, fasthttp.StatusInternalServerError, ErrCodeInternalError, "Failed to execute aggregation", map[string]interface{}{
			"error": err.Error(),
		})
		return
	}

	// 9. Check result size
	if len(results) > h.maxResultSize {
		WriteErrorWithDetails(ctx, fasthttp.StatusBadRequest, ErrCodeBadRequest, "Aggregation result exceeds maximum allowed size", map[string]interface{}{
			"max_size":    h.maxResultSize,
			"actual_size": len(results),
		})
		return
	}

	// 10. Log to audit
	h.logAuditEvent(goCtx, authCtx, "aggregate", collection, "", nil, nil, true, "")

	// 11. Return results
	response := map[string]interface{}{
		"data": results,
	}
	WriteJSONRaw(ctx, fasthttp.StatusOK, response)
}

// Count handles POST /{collection}/count - count documents matching filter.
func (h *QueryHandler) Count(ctx *fasthttp.RequestCtx) {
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

	// 5. Parse filter from body
	var request struct {
		Filter bson.M `json:"filter"`
	}
	// Body is optional for count
	if len(ctx.PostBody()) > 0 {
		if err := json.Unmarshal(ctx.PostBody(), &request); err != nil {
			WriteErrorWithDetails(ctx, fasthttp.StatusBadRequest, ErrCodeBadRequest, "Invalid JSON body", map[string]interface{}{
				"error": err.Error(),
			})
			return
		}
	}

	// 6. Get RBAC query filter and combine with user filter
	rbacFilter, err := h.getRBACQueryFilter(authCtx, collection, schema.ActionRead)
	if err != nil {
		WriteInternalError(ctx, "Failed to get permission filter")
		return
	}

	combinedFilter := h.combineFilters(request.Filter, rbacFilter)

	// 7. Execute count
	goCtx := context.Background()
	goCtx = auth.NewContext(goCtx, authCtx)

	count, err := h.store.Count(goCtx, collection, combinedFilter)
	if err != nil {
		h.logAuditEvent(goCtx, authCtx, "count", collection, "", nil, nil, false, err.Error())
		WriteErrorWithDetails(ctx, fasthttp.StatusInternalServerError, ErrCodeInternalError, "Failed to count documents", map[string]interface{}{
			"error": err.Error(),
		})
		return
	}

	// 8. Log to audit
	h.logAuditEvent(goCtx, authCtx, "count", collection, "", nil, nil, true, "")

	// 9. Return count
	response := map[string]interface{}{
		"data": map[string]interface{}{
			"count": count,
		},
	}
	WriteJSONRaw(ctx, fasthttp.StatusOK, response)
}

// Helper methods

// extractCollection extracts the collection name from the URL path.
func (h *QueryHandler) extractCollection(ctx *fasthttp.RequestCtx) string {
	// Path format: /{collection} or /{collection}/aggregate or /{collection}/count
	path := string(ctx.Path())
	parts := strings.Split(strings.Trim(path, "/"), "/")
	if len(parts) > 0 && parts[0] != "" {
		return parts[0]
	}
	return ""
}

// getAuthContext retrieves the auth context from the request.
func (h *QueryHandler) getAuthContext(ctx *fasthttp.RequestCtx) *auth.AuthContext {
	if authCtx, ok := ctx.UserValue("auth_context").(*auth.AuthContext); ok {
		return authCtx
	}
	return nil
}

// canPerformAction checks if the user can perform the given action on the collection/document.
func (h *QueryHandler) canPerformAction(authCtx *auth.AuthContext, collection string, action config.Action, doc map[string]interface{}) bool {
	if h.policy == nil {
		return true
	}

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
func (h *QueryHandler) evaluateCondition(condition string, authCtx *auth.AuthContext, doc map[string]interface{}) bool {
	if h.rbac == nil {
		return true
	}

	rbacCtx := rbac.Context{
		User:     h.authContextToMap(authCtx),
		Resource: doc,
		Action:   "",
	}

	result, err := h.rbac.Evaluate(condition, rbacCtx)
	if err != nil {
		return false
	}
	return result
}

// authContextToMap converts AuthContext to a map for RBAC evaluation.
func (h *QueryHandler) authContextToMap(authCtx *auth.AuthContext) map[string]interface{} {
	return map[string]interface{}{
		"id":             authCtx.UserID,
		"tenant_id":      authCtx.TenantID,
		"roles":          authCtx.Roles,
		"subordinates":   authCtx.Subordinates,
		"direct_reports": authCtx.DirectReports,
		"ancestors":      authCtx.Ancestors,
	}
}

// parseQueryParams parses query parameters from the request.
// Returns filter, sortFields, limit, cursor, fields, error
func (h *QueryHandler) parseQueryParams(ctx *fasthttp.RequestCtx) (bson.M, []string, int, string, []string, error) {
	filter := make(bson.M)
	var sortFields []string
	limit := h.defaultLimit
	var cursor string
	var fields []string

	ctx.QueryArgs().VisitAll(func(key, value []byte) {
		k := string(key)
		v := string(value)

		switch k {
		case "_sort":
			sortFields = strings.Split(v, ",")
		case "_limit":
			if l, err := strconv.Atoi(v); err == nil {
				limit = l
			}
		case "_cursor":
			cursor = v
		case "_fields":
			fields = strings.Split(v, ",")
		default:
			// Regular filter field
			if !strings.HasPrefix(k, "_") {
				// Try to parse as JSON value for complex types
				var parsedValue interface{}
				if err := json.Unmarshal([]byte(v), &parsedValue); err != nil {
					// Not JSON, use as string
					filter[k] = v
				} else {
					filter[k] = parsedValue
				}
			}
		}
	})

	// Apply max limit
	if limit > h.maxResultSize {
		limit = h.maxResultSize
	}
	if limit <= 0 {
		limit = h.defaultLimit
	}

	// Default sort by _id if not specified
	if len(sortFields) == 0 {
		sortFields = []string{"_id"}
	}

	return filter, sortFields, limit, cursor, fields, nil
}

// getRBACQueryFilter gets the RBAC query filter for the collection and action.
func (h *QueryHandler) getRBACQueryFilter(authCtx *auth.AuthContext, collection string, action schema.Action) (bson.M, error) {
	if h.rbac == nil {
		return bson.M{}, nil
	}

	return h.rbac.GetQueryFilter(authCtx, collection, action)
}

// combineFilters combines two filters using $and.
func (h *QueryHandler) combineFilters(filter1, filter2 bson.M) bson.M {
	if len(filter1) == 0 && len(filter2) == 0 {
		return bson.M{}
	}
	if len(filter1) == 0 {
		return filter2
	}
	if len(filter2) == 0 {
		return filter1
	}

	return bson.M{
		"$and": []bson.M{filter1, filter2},
	}
}

// buildCursorFilter builds a filter for cursor-based pagination.
func (h *QueryHandler) buildCursorFilter(cursorData *CursorData, sortFields []string) bson.M {
	if cursorData == nil || cursorData.ID == "" {
		return bson.M{}
	}

	// For simple _id-based pagination
	if len(sortFields) == 0 || (len(sortFields) == 1 && sortFields[0] == "_id") {
		objectID, err := primitive.ObjectIDFromHex(cursorData.ID)
		if err != nil {
			// Use string comparison as fallback
			return bson.M{"_id": bson.M{"$gt": cursorData.ID}}
		}
		return bson.M{"_id": bson.M{"$gt": objectID}}
	}

	// For multi-field sort, build a more complex filter
	// This implements the "seek method" for cursor pagination
	var orConditions []bson.M

	for i, field := range sortFields {
		fieldName := strings.TrimPrefix(field, "-")
		isDesc := strings.HasPrefix(field, "-")

		condition := make(bson.M)

		// All previous fields must be equal
		for j := 0; j < i; j++ {
			prevField := strings.TrimPrefix(sortFields[j], "-")
			if val, ok := cursorData.SortValues[prevField]; ok {
				condition[prevField] = val
			}
		}

		// Current field must be greater (or less for descending)
		if val, ok := cursorData.SortValues[fieldName]; ok {
			op := "$gt"
			if isDesc {
				op = "$lt"
			}
			condition[fieldName] = bson.M{op: val}
		} else if fieldName == "_id" {
			objectID, err := primitive.ObjectIDFromHex(cursorData.ID)
			op := "$gt"
			if isDesc {
				op = "$lt"
			}
			if err != nil {
				condition["_id"] = bson.M{op: cursorData.ID}
			} else {
				condition["_id"] = bson.M{op: objectID}
			}
		}

		if len(condition) > 0 {
			orConditions = append(orConditions, condition)
		}
	}

	if len(orConditions) == 0 {
		return bson.M{}
	}

	if len(orConditions) == 1 {
		return orConditions[0]
	}

	return bson.M{"$or": orConditions}
}

// buildSort builds a MongoDB sort specification from sort fields.
func (h *QueryHandler) buildSort(sortFields []string) bson.D {
	if len(sortFields) == 0 {
		return bson.D{{Key: "_id", Value: 1}}
	}

	sort := bson.D{}
	hasID := false

	for _, field := range sortFields {
		order := 1
		fieldName := field

		if strings.HasPrefix(field, "-") {
			order = -1
			fieldName = strings.TrimPrefix(field, "-")
		}

		if fieldName == "_id" {
			hasID = true
		}

		sort = append(sort, bson.E{Key: fieldName, Value: order})
	}

	// Always include _id at the end for stable pagination
	if !hasID {
		sort = append(sort, bson.E{Key: "_id", Value: 1})
	}

	return sort
}

// calculateComputedFields calculates virtual computed fields for a document.
func (h *QueryHandler) calculateComputedFields(collConfig *config.CollectionConfig, doc map[string]interface{}) map[string]interface{} {
	if collConfig == nil || doc == nil {
		return doc
	}

	computedFields := collConfig.GetComputedFields()
	for _, fieldName := range computedFields {
		field, ok := collConfig.GetField(fieldName)
		if !ok || field.Computed == nil {
			continue
		}

		if field.Computed.Store {
			continue // Already computed and stored
		}

		// TODO: Implement expression evaluation for virtual computed fields
	}

	return doc
}

// applyFieldPolicy removes denied fields from the document.
func (h *QueryHandler) applyFieldPolicy(authCtx *auth.AuthContext, collection string, doc map[string]interface{}) map[string]interface{} {
	if h.policy == nil || doc == nil {
		return doc
	}

	result := make(map[string]interface{})
	for k, v := range doc {
		result[k] = v
	}

	var denyFields []string
	var allowFields []string

	for _, role := range authCtx.Roles {
		rolePolicy := h.policy.GetRolePolicy(collection, role)
		if rolePolicy != nil && rolePolicy.Fields != nil {
			denyFields = append(denyFields, rolePolicy.Fields.Deny...)
			allowFields = append(allowFields, rolePolicy.Fields.Allow...)
		}
	}

	if len(allowFields) > 0 {
		allowSet := make(map[string]bool)
		for _, field := range allowFields {
			allowSet[field] = true
		}
		allowSet["_id"] = true

		for field := range result {
			if !allowSet[field] {
				delete(result, field)
			}
		}
	}

	for _, field := range denyFields {
		delete(result, field)
	}

	return result
}

// applyFieldMasking applies masking to sensitive fields.
func (h *QueryHandler) applyFieldMasking(authCtx *auth.AuthContext, collection string, doc map[string]interface{}) map[string]interface{} {
	if h.policy == nil || doc == nil {
		return doc
	}

	maskConfig := make(map[string]config.MaskType)
	for _, role := range authCtx.Roles {
		rolePolicy := h.policy.GetRolePolicy(collection, role)
		if rolePolicy != nil && rolePolicy.Fields != nil && rolePolicy.Fields.Mask != nil {
			for field, maskType := range rolePolicy.Fields.Mask {
				maskConfig[field] = maskType
			}
		}
	}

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
func (h *QueryHandler) maskValue(value string, maskType config.MaskType) string {
	if value == "" {
		return value
	}

	switch maskType {
	case config.MaskEmail:
		atIdx := strings.Index(value, "@")
		if atIdx <= 0 {
			return "***"
		}
		return string(value[0]) + "***" + value[atIdx:]

	case config.MaskPhone:
		if len(value) <= 4 {
			return "***"
		}
		return "***" + value[len(value)-4:]

	case config.MaskPartial:
		if len(value) <= 2 {
			return "***"
		}
		return string(value[0]) + "***" + string(value[len(value)-1])

	default:
		return "***"
	}
}

// logAuditEvent logs an audit event.
func (h *QueryHandler) logAuditEvent(ctx context.Context, authCtx *auth.AuthContext, action, collection, docID string, before, after map[string]interface{}, success bool, errMsg string) {
	if h.audit == nil {
		return
	}

	var changes []audit.FieldChange
	if before != nil && after != nil {
		changes = computeQueryChanges(before, after)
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

// computeQueryChanges computes the field-level changes between before and after documents.
func computeQueryChanges(before, after map[string]interface{}) []audit.FieldChange {
	var changes []audit.FieldChange

	for key, beforeVal := range before {
		afterVal, exists := after[key]
		if !exists {
			changes = append(changes, audit.FieldChange{
				Field: key,
				From:  beforeVal,
				To:    nil,
			})
		} else if !queryEqualValues(beforeVal, afterVal) {
			changes = append(changes, audit.FieldChange{
				Field: key,
				From:  beforeVal,
				To:    afterVal,
			})
		}
	}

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

// queryEqualValues compares two values for equality.
func queryEqualValues(a, b interface{}) bool {
	return toString(a) == toString(b)
}

// toString converts a value to string representation.
func toString(v interface{}) string {
	switch val := v.(type) {
	case string:
		return val
	case primitive.ObjectID:
		return val.Hex()
	default:
		data, _ := json.Marshal(v)
		return string(data)
	}
}
