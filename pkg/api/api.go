// Package api provides REST API handlers for Permission Mongo.
package api

import (
	"github.com/valyala/fasthttp"
)

// Handler handles HTTP requests for the Permission Mongo API.
type Handler struct {
	// TODO: Add dependencies (store, cache, auth, etc.)
}

// NewHandler creates a new API handler with the given dependencies.
func NewHandler() *Handler {
	return &Handler{}
}

// Health handles health check requests.
func (h *Handler) Health(ctx *fasthttp.RequestCtx) {
	ctx.SetStatusCode(fasthttp.StatusOK)
	ctx.SetBodyString(`{"status":"ok"}`)
}
