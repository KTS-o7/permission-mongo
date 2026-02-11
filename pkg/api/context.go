// Package api provides REST API handlers for Permission Mongo.
package api

import (
	"github.com/permission-mongo/permission-mongo/pkg/auth"
	"github.com/valyala/fasthttp"
)

// Context keys for storing values in fasthttp.RequestCtx.UserValue
const (
	authContextKey = "auth_context"
	requestIDKey   = "request_id"
	pathParamsKey  = "path_params"
	collectionKey  = "collection"
)

// SetAuthContext stores the auth context in the request context.
func SetAuthContext(ctx *fasthttp.RequestCtx, authCtx *auth.AuthContext) {
	ctx.SetUserValue(authContextKey, authCtx)
}

// GetAuthContext retrieves the auth context from the request context.
func GetAuthContext(ctx *fasthttp.RequestCtx) *auth.AuthContext {
	v := ctx.UserValue(authContextKey)
	if v == nil {
		return nil
	}
	authCtx, _ := v.(*auth.AuthContext)
	return authCtx
}

// SetRequestID stores the request ID in the request context.
func SetRequestID(ctx *fasthttp.RequestCtx, id string) {
	ctx.SetUserValue(requestIDKey, id)
}

// GetRequestID retrieves the request ID from the request context.
func GetRequestID(ctx *fasthttp.RequestCtx) string {
	v := ctx.UserValue(requestIDKey)
	if v == nil {
		return ""
	}
	id, _ := v.(string)
	return id
}

// SetPathParam stores a path parameter in the request context.
func SetPathParam(ctx *fasthttp.RequestCtx, key, value string) {
	v := ctx.UserValue(pathParamsKey)
	var params map[string]string
	if v == nil {
		params = make(map[string]string)
	} else {
		params, _ = v.(map[string]string)
		if params == nil {
			params = make(map[string]string)
		}
	}
	params[key] = value
	ctx.SetUserValue(pathParamsKey, params)
}

// GetPathParam retrieves a path parameter from the request context.
func GetPathParam(ctx *fasthttp.RequestCtx, key string) string {
	v := ctx.UserValue(pathParamsKey)
	if v == nil {
		return ""
	}
	params, ok := v.(map[string]string)
	if !ok {
		return ""
	}
	return params[key]
}

// GetPathParams retrieves all path parameters from the request context.
func GetPathParams(ctx *fasthttp.RequestCtx) map[string]string {
	v := ctx.UserValue(pathParamsKey)
	if v == nil {
		return nil
	}
	params, _ := v.(map[string]string)
	return params
}

// SetCollection stores the collection name in the request context.
func SetCollection(ctx *fasthttp.RequestCtx, collection string) {
	ctx.SetUserValue(collectionKey, collection)
}

// GetCollection retrieves the collection name from the request context.
func GetCollection(ctx *fasthttp.RequestCtx) string {
	v := ctx.UserValue(collectionKey)
	if v == nil {
		return ""
	}
	collection, _ := v.(string)
	return collection
}

// PathParamCollection returns the collection path parameter.
func PathParamCollection(ctx *fasthttp.RequestCtx) string {
	return GetPathParam(ctx, "collection")
}

// PathParamID returns the id path parameter.
func PathParamID(ctx *fasthttp.RequestCtx) string {
	return GetPathParam(ctx, "id")
}

// PathParamVersion returns the version path parameter (v).
func PathParamVersion(ctx *fasthttp.RequestCtx) string {
	return GetPathParam(ctx, "v")
}

// PathParamVersionV1 returns the version v1 path parameter.
func PathParamVersionV1(ctx *fasthttp.RequestCtx) string {
	return GetPathParam(ctx, "v1")
}

// PathParamVersionV2 returns the version v2 path parameter.
func PathParamVersionV2(ctx *fasthttp.RequestCtx) string {
	return GetPathParam(ctx, "v2")
}
