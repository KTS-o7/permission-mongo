// Package api provides REST API handlers for Permission Mongo.
package api

import (
	"encoding/json"

	"github.com/valyala/fasthttp"
)

// Response represents a standard API response.
type Response struct {
	Data       interface{} `json:"data,omitempty"`
	Pagination *Pagination `json:"pagination,omitempty"`
	Error      *ErrorBody  `json:"error,omitempty"`
	Meta       *Meta       `json:"meta,omitempty"`
}

// Pagination holds pagination metadata.
type Pagination struct {
	Total      int64  `json:"total"`
	Page       int    `json:"page"`
	PageSize   int    `json:"page_size"`
	TotalPages int    `json:"total_pages"`
	NextCursor string `json:"next_cursor,omitempty"`
	PrevCursor string `json:"prev_cursor,omitempty"`
}

// ErrorBody represents an error response body.
type ErrorBody struct {
	Code    string                 `json:"code"`
	Message string                 `json:"message"`
	Details map[string]interface{} `json:"details,omitempty"`
}

// Meta holds response metadata.
type Meta struct {
	RequestID string `json:"request_id,omitempty"`
	Version   string `json:"version,omitempty"`
}

// WriteJSON writes a JSON response with the given status code.
func WriteJSON(ctx *fasthttp.RequestCtx, status int, data interface{}) {
	ctx.SetContentType("application/json; charset=utf-8")
	ctx.SetStatusCode(status)

	resp := Response{
		Data: data,
		Meta: &Meta{
			RequestID: GetRequestID(ctx),
		},
	}

	body, err := json.Marshal(resp)
	if err != nil {
		// Fallback to error response
		ctx.SetStatusCode(fasthttp.StatusInternalServerError)
		ctx.SetBodyString(`{"error":{"code":"INTERNAL_ERROR","message":"failed to marshal response"}}`)
		return
	}

	ctx.SetBody(body)
}

// WriteJSONRaw writes a raw JSON response without wrapping in Response struct.
func WriteJSONRaw(ctx *fasthttp.RequestCtx, status int, data interface{}) {
	ctx.SetContentType("application/json; charset=utf-8")
	ctx.SetStatusCode(status)

	body, err := json.Marshal(data)
	if err != nil {
		ctx.SetStatusCode(fasthttp.StatusInternalServerError)
		ctx.SetBodyString(`{"error":{"code":"INTERNAL_ERROR","message":"failed to marshal response"}}`)
		return
	}

	ctx.SetBody(body)
}

// WriteJSONWithPagination writes a JSON response with pagination.
func WriteJSONWithPagination(ctx *fasthttp.RequestCtx, status int, data interface{}, pagination *Pagination) {
	ctx.SetContentType("application/json; charset=utf-8")
	ctx.SetStatusCode(status)

	resp := Response{
		Data:       data,
		Pagination: pagination,
		Meta: &Meta{
			RequestID: GetRequestID(ctx),
		},
	}

	body, err := json.Marshal(resp)
	if err != nil {
		ctx.SetStatusCode(fasthttp.StatusInternalServerError)
		ctx.SetBodyString(`{"error":{"code":"INTERNAL_ERROR","message":"failed to marshal response"}}`)
		return
	}

	ctx.SetBody(body)
}

// WriteError writes an error response.
func WriteError(ctx *fasthttp.RequestCtx, status int, code, message string) {
	ctx.SetContentType("application/json; charset=utf-8")
	ctx.SetStatusCode(status)

	resp := Response{
		Error: &ErrorBody{
			Code:    code,
			Message: message,
		},
		Meta: &Meta{
			RequestID: GetRequestID(ctx),
		},
	}

	body, err := json.Marshal(resp)
	if err != nil {
		ctx.SetBodyString(`{"error":{"code":"INTERNAL_ERROR","message":"failed to marshal error response"}}`)
		return
	}

	ctx.SetBody(body)
}

// WriteErrorWithDetails writes an error response with additional details.
func WriteErrorWithDetails(ctx *fasthttp.RequestCtx, status int, code, message string, details map[string]interface{}) {
	ctx.SetContentType("application/json; charset=utf-8")
	ctx.SetStatusCode(status)

	resp := Response{
		Error: &ErrorBody{
			Code:    code,
			Message: message,
			Details: details,
		},
		Meta: &Meta{
			RequestID: GetRequestID(ctx),
		},
	}

	body, err := json.Marshal(resp)
	if err != nil {
		ctx.SetBodyString(`{"error":{"code":"INTERNAL_ERROR","message":"failed to marshal error response"}}`)
		return
	}

	ctx.SetBody(body)
}

// WriteNoContent writes a 204 No Content response.
func WriteNoContent(ctx *fasthttp.RequestCtx) {
	ctx.SetStatusCode(fasthttp.StatusNoContent)
}

// WriteCreated writes a 201 Created response with the created resource.
func WriteCreated(ctx *fasthttp.RequestCtx, data interface{}) {
	WriteJSON(ctx, fasthttp.StatusCreated, data)
}

// WriteAccepted writes a 202 Accepted response.
func WriteAccepted(ctx *fasthttp.RequestCtx, data interface{}) {
	WriteJSON(ctx, fasthttp.StatusAccepted, data)
}

// WriteBadRequest writes a 400 Bad Request error response.
func WriteBadRequest(ctx *fasthttp.RequestCtx, message string) {
	WriteError(ctx, fasthttp.StatusBadRequest, "BAD_REQUEST", message)
}

// WriteUnauthorized writes a 401 Unauthorized error response.
func WriteUnauthorized(ctx *fasthttp.RequestCtx, message string) {
	WriteError(ctx, fasthttp.StatusUnauthorized, "UNAUTHORIZED", message)
}

// WriteForbidden writes a 403 Forbidden error response.
func WriteForbidden(ctx *fasthttp.RequestCtx, message string) {
	WriteError(ctx, fasthttp.StatusForbidden, "FORBIDDEN", message)
}

// WriteNotFound writes a 404 Not Found error response.
func WriteNotFound(ctx *fasthttp.RequestCtx, message string) {
	WriteError(ctx, fasthttp.StatusNotFound, "NOT_FOUND", message)
}

// WriteConflict writes a 409 Conflict error response.
func WriteConflict(ctx *fasthttp.RequestCtx, message string) {
	WriteError(ctx, fasthttp.StatusConflict, "CONFLICT", message)
}

// WriteUnprocessableEntity writes a 422 Unprocessable Entity error response.
func WriteUnprocessableEntity(ctx *fasthttp.RequestCtx, message string, details map[string]interface{}) {
	WriteErrorWithDetails(ctx, fasthttp.StatusUnprocessableEntity, "VALIDATION_ERROR", message, details)
}

// WriteInternalError writes a 500 Internal Server Error response.
func WriteInternalError(ctx *fasthttp.RequestCtx, message string) {
	WriteError(ctx, fasthttp.StatusInternalServerError, "INTERNAL_ERROR", message)
}

// WriteServiceUnavailable writes a 503 Service Unavailable error response.
func WriteServiceUnavailable(ctx *fasthttp.RequestCtx, message string) {
	WriteError(ctx, fasthttp.StatusServiceUnavailable, "SERVICE_UNAVAILABLE", message)
}

// Error codes for common errors.
const (
	ErrCodeBadRequest         = "BAD_REQUEST"
	ErrCodeUnauthorized       = "UNAUTHORIZED"
	ErrCodeForbidden          = "FORBIDDEN"
	ErrCodeNotFound           = "NOT_FOUND"
	ErrCodeConflict           = "CONFLICT"
	ErrCodeValidationError    = "VALIDATION_ERROR"
	ErrCodeInternalError      = "INTERNAL_ERROR"
	ErrCodeServiceUnavailable = "SERVICE_UNAVAILABLE"
	ErrCodeRateLimitExceeded  = "RATE_LIMIT_EXCEEDED"
	ErrCodeResourceExists     = "RESOURCE_EXISTS"
	ErrCodeInvalidToken       = "INVALID_TOKEN"
	ErrCodeExpiredToken       = "EXPIRED_TOKEN"
	ErrCodeInvalidPermission  = "INVALID_PERMISSION"
	ErrCodeCollectionNotFound = "COLLECTION_NOT_FOUND"
	ErrCodeDocumentNotFound   = "DOCUMENT_NOT_FOUND"
	ErrCodeVersionNotFound    = "VERSION_NOT_FOUND"
	ErrCodeSchemaValidation   = "SCHEMA_VALIDATION_ERROR"
)
