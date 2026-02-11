// Package api provides REST API handlers for Permission Mongo.
package api

import (
	"regexp"
	"strings"
	"sync"

	"github.com/valyala/fasthttp"
)

// Router handles HTTP request routing with path parameter support.
type Router struct {
	mu          sync.RWMutex
	routes      map[string][]*route // method -> routes
	middlewares []Middleware
	notFound    fasthttp.RequestHandler
}

// route represents a single route with its pattern and handler.
type route struct {
	pattern    string
	regex      *regexp.Regexp
	paramNames []string
	handler    fasthttp.RequestHandler
	isStatic   bool // true if no path parameters
}

// Middleware is a function that wraps a handler.
type Middleware func(fasthttp.RequestHandler) fasthttp.RequestHandler

// NewRouter creates a new Router instance.
func NewRouter() *Router {
	return &Router{
		routes:      make(map[string][]*route),
		middlewares: make([]Middleware, 0),
		notFound: func(ctx *fasthttp.RequestCtx) {
			WriteError(ctx, fasthttp.StatusNotFound, "NOT_FOUND", "route not found")
		},
	}
}

// Handle registers a handler for a method and pattern.
// Pattern supports path parameters with :param syntax (e.g., /:collection/:id).
func (r *Router) Handle(method, pattern string, handler fasthttp.RequestHandler) {
	r.mu.Lock()
	defer r.mu.Unlock()

	rt := r.compileRoute(pattern)
	rt.handler = handler

	if _, ok := r.routes[method]; !ok {
		r.routes[method] = make([]*route, 0)
	}
	r.routes[method] = append(r.routes[method], rt)
}

// compileRoute compiles a pattern into a route with regex matching.
func (r *Router) compileRoute(pattern string) *route {
	rt := &route{
		pattern:    pattern,
		paramNames: make([]string, 0),
		isStatic:   !strings.Contains(pattern, ":"),
	}

	if rt.isStatic {
		// Static route - no regex needed
		return rt
	}

	// Build regex from pattern
	parts := strings.Split(pattern, "/")
	regexParts := make([]string, 0, len(parts))

	for _, part := range parts {
		if part == "" {
			continue
		}
		if strings.HasPrefix(part, ":") {
			// Path parameter
			paramName := strings.TrimPrefix(part, ":")
			rt.paramNames = append(rt.paramNames, paramName)
			regexParts = append(regexParts, `([^/]+)`)
		} else {
			// Static part - escape special regex chars
			regexParts = append(regexParts, regexp.QuoteMeta(part))
		}
	}

	regexPattern := "^/" + strings.Join(regexParts, "/") + "$"
	rt.regex = regexp.MustCompile(regexPattern)

	return rt
}

// Use adds middleware to the router.
// Middleware is applied in the order it's added.
func (r *Router) Use(mw Middleware) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.middlewares = append(r.middlewares, mw)
}

// SetNotFound sets the handler for routes that are not found.
func (r *Router) SetNotFound(handler fasthttp.RequestHandler) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.notFound = handler
}

// Handler implements the fasthttp handler interface.
func (r *Router) Handler(ctx *fasthttp.RequestCtx) {
	r.mu.RLock()
	routes := r.routes[string(ctx.Method())]
	middlewares := r.middlewares
	notFound := r.notFound
	r.mu.RUnlock()

	path := string(ctx.Path())

	// Build the final handler (with middleware applied to all requests)
	var finalHandler fasthttp.RequestHandler

	// Find matching route
	routeFound := false
	for _, rt := range routes {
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

// matchRoute checks if a path matches a route and extracts parameters.
func (r *Router) matchRoute(rt *route, path string) (map[string]string, bool) {
	if rt.isStatic {
		if rt.pattern == path {
			return nil, true
		}
		return nil, false
	}

	matches := rt.regex.FindStringSubmatch(path)
	if matches == nil {
		return nil, false
	}

	params := make(map[string]string)
	for i, name := range rt.paramNames {
		if i+1 < len(matches) {
			params[name] = matches[i+1]
		}
	}

	return params, true
}

// GET registers a GET handler.
func (r *Router) GET(pattern string, handler fasthttp.RequestHandler) {
	r.Handle(fasthttp.MethodGet, pattern, handler)
}

// POST registers a POST handler.
func (r *Router) POST(pattern string, handler fasthttp.RequestHandler) {
	r.Handle(fasthttp.MethodPost, pattern, handler)
}

// PUT registers a PUT handler.
func (r *Router) PUT(pattern string, handler fasthttp.RequestHandler) {
	r.Handle(fasthttp.MethodPut, pattern, handler)
}

// DELETE registers a DELETE handler.
func (r *Router) DELETE(pattern string, handler fasthttp.RequestHandler) {
	r.Handle(fasthttp.MethodDelete, pattern, handler)
}

// PATCH registers a PATCH handler.
func (r *Router) PATCH(pattern string, handler fasthttp.RequestHandler) {
	r.Handle(fasthttp.MethodPatch, pattern, handler)
}

// OPTIONS registers an OPTIONS handler.
func (r *Router) OPTIONS(pattern string, handler fasthttp.RequestHandler) {
	r.Handle(fasthttp.MethodOptions, pattern, handler)
}

// HEAD registers a HEAD handler.
func (r *Router) HEAD(pattern string, handler fasthttp.RequestHandler) {
	r.Handle(fasthttp.MethodHead, pattern, handler)
}

// Group creates a route group with a common prefix.
func (r *Router) Group(prefix string) *RouteGroup {
	return &RouteGroup{
		router: r,
		prefix: prefix,
	}
}

// RouteGroup allows grouping routes with a common prefix.
type RouteGroup struct {
	router *Router
	prefix string
}

// Handle registers a handler for the group.
func (g *RouteGroup) Handle(method, pattern string, handler fasthttp.RequestHandler) {
	g.router.Handle(method, g.prefix+pattern, handler)
}

// GET registers a GET handler for the group.
func (g *RouteGroup) GET(pattern string, handler fasthttp.RequestHandler) {
	g.Handle(fasthttp.MethodGet, pattern, handler)
}

// POST registers a POST handler for the group.
func (g *RouteGroup) POST(pattern string, handler fasthttp.RequestHandler) {
	g.Handle(fasthttp.MethodPost, pattern, handler)
}

// PUT registers a PUT handler for the group.
func (g *RouteGroup) PUT(pattern string, handler fasthttp.RequestHandler) {
	g.Handle(fasthttp.MethodPut, pattern, handler)
}

// DELETE registers a DELETE handler for the group.
func (g *RouteGroup) DELETE(pattern string, handler fasthttp.RequestHandler) {
	g.Handle(fasthttp.MethodDelete, pattern, handler)
}

// PATCH registers a PATCH handler for the group.
func (g *RouteGroup) PATCH(pattern string, handler fasthttp.RequestHandler) {
	g.Handle(fasthttp.MethodPatch, pattern, handler)
}

// Use adds middleware to the group (affects all routes in group).
func (g *RouteGroup) Use(mw Middleware) {
	g.router.Use(mw)
}
