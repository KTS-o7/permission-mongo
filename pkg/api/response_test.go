package api

import (
	"encoding/json"
	"testing"

	"github.com/valyala/fasthttp"
)

func TestWriteJSON(t *testing.T) {
	ctx := &fasthttp.RequestCtx{}
	SetRequestID(ctx, "test-request-id")

	data := map[string]string{"hello": "world"}
	WriteJSON(ctx, 200, data)

	if ctx.Response.StatusCode() != 200 {
		t.Errorf("expected status 200, got %d", ctx.Response.StatusCode())
	}

	contentType := string(ctx.Response.Header.ContentType())
	if contentType != "application/json; charset=utf-8" {
		t.Errorf("expected content-type application/json, got %q", contentType)
	}

	var response Response
	if err := json.Unmarshal(ctx.Response.Body(), &response); err != nil {
		t.Fatalf("failed to unmarshal response: %v", err)
	}

	if response.Data == nil {
		t.Error("expected data in response")
	}

	if response.Meta == nil || response.Meta.RequestID != "test-request-id" {
		t.Error("expected request ID in meta")
	}
}

func TestWriteJSONRaw(t *testing.T) {
	ctx := &fasthttp.RequestCtx{}

	data := map[string]string{"hello": "world"}
	WriteJSONRaw(ctx, 200, data)

	if ctx.Response.StatusCode() != 200 {
		t.Errorf("expected status 200, got %d", ctx.Response.StatusCode())
	}

	var result map[string]string
	if err := json.Unmarshal(ctx.Response.Body(), &result); err != nil {
		t.Fatalf("failed to unmarshal response: %v", err)
	}

	if result["hello"] != "world" {
		t.Errorf("expected hello=world, got %v", result)
	}
}

func TestWriteJSONWithPagination(t *testing.T) {
	ctx := &fasthttp.RequestCtx{}
	SetRequestID(ctx, "test-request-id")

	data := []string{"a", "b", "c"}
	pagination := &Pagination{
		Total:      100,
		Page:       1,
		PageSize:   10,
		TotalPages: 10,
	}

	WriteJSONWithPagination(ctx, 200, data, pagination)

	var response Response
	if err := json.Unmarshal(ctx.Response.Body(), &response); err != nil {
		t.Fatalf("failed to unmarshal response: %v", err)
	}

	if response.Pagination == nil {
		t.Fatal("expected pagination in response")
	}

	if response.Pagination.Total != 100 {
		t.Errorf("expected total 100, got %d", response.Pagination.Total)
	}

	if response.Pagination.Page != 1 {
		t.Errorf("expected page 1, got %d", response.Pagination.Page)
	}
}

func TestWriteError(t *testing.T) {
	ctx := &fasthttp.RequestCtx{}
	SetRequestID(ctx, "test-request-id")

	WriteError(ctx, 400, "BAD_REQUEST", "invalid input")

	if ctx.Response.StatusCode() != 400 {
		t.Errorf("expected status 400, got %d", ctx.Response.StatusCode())
	}

	var response Response
	if err := json.Unmarshal(ctx.Response.Body(), &response); err != nil {
		t.Fatalf("failed to unmarshal response: %v", err)
	}

	if response.Error == nil {
		t.Fatal("expected error in response")
	}

	if response.Error.Code != "BAD_REQUEST" {
		t.Errorf("expected error code BAD_REQUEST, got %q", response.Error.Code)
	}

	if response.Error.Message != "invalid input" {
		t.Errorf("expected error message 'invalid input', got %q", response.Error.Message)
	}
}

func TestWriteErrorWithDetails(t *testing.T) {
	ctx := &fasthttp.RequestCtx{}
	SetRequestID(ctx, "test-request-id")

	details := map[string]interface{}{
		"field": "email",
		"error": "invalid format",
	}
	WriteErrorWithDetails(ctx, 422, "VALIDATION_ERROR", "validation failed", details)

	if ctx.Response.StatusCode() != 422 {
		t.Errorf("expected status 422, got %d", ctx.Response.StatusCode())
	}

	var response Response
	if err := json.Unmarshal(ctx.Response.Body(), &response); err != nil {
		t.Fatalf("failed to unmarshal response: %v", err)
	}

	if response.Error == nil {
		t.Fatal("expected error in response")
	}

	if response.Error.Details == nil {
		t.Fatal("expected details in error")
	}

	if response.Error.Details["field"] != "email" {
		t.Errorf("expected field 'email', got %v", response.Error.Details["field"])
	}
}

func TestWriteNoContent(t *testing.T) {
	ctx := &fasthttp.RequestCtx{}

	WriteNoContent(ctx)

	if ctx.Response.StatusCode() != 204 {
		t.Errorf("expected status 204, got %d", ctx.Response.StatusCode())
	}
}

func TestWriteCreated(t *testing.T) {
	ctx := &fasthttp.RequestCtx{}
	SetRequestID(ctx, "test-request-id")

	WriteCreated(ctx, map[string]string{"id": "123"})

	if ctx.Response.StatusCode() != 201 {
		t.Errorf("expected status 201, got %d", ctx.Response.StatusCode())
	}
}

func TestWriteAccepted(t *testing.T) {
	ctx := &fasthttp.RequestCtx{}
	SetRequestID(ctx, "test-request-id")

	WriteAccepted(ctx, map[string]string{"status": "processing"})

	if ctx.Response.StatusCode() != 202 {
		t.Errorf("expected status 202, got %d", ctx.Response.StatusCode())
	}
}

func TestErrorResponseHelpers(t *testing.T) {
	tests := []struct {
		name    string
		fn      func(*fasthttp.RequestCtx, string)
		status  int
		errCode string
	}{
		{"BadRequest", WriteBadRequest, 400, "BAD_REQUEST"},
		{"Unauthorized", WriteUnauthorized, 401, "UNAUTHORIZED"},
		{"Forbidden", WriteForbidden, 403, "FORBIDDEN"},
		{"NotFound", WriteNotFound, 404, "NOT_FOUND"},
		{"Conflict", WriteConflict, 409, "CONFLICT"},
		{"InternalError", WriteInternalError, 500, "INTERNAL_ERROR"},
		{"ServiceUnavailable", WriteServiceUnavailable, 503, "SERVICE_UNAVAILABLE"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := &fasthttp.RequestCtx{}
			SetRequestID(ctx, "test-request-id")

			tt.fn(ctx, "test message")

			if ctx.Response.StatusCode() != tt.status {
				t.Errorf("expected status %d, got %d", tt.status, ctx.Response.StatusCode())
			}

			var response Response
			if err := json.Unmarshal(ctx.Response.Body(), &response); err != nil {
				t.Fatalf("failed to unmarshal response: %v", err)
			}

			if response.Error.Code != tt.errCode {
				t.Errorf("expected error code %q, got %q", tt.errCode, response.Error.Code)
			}
		})
	}
}

func TestWriteUnprocessableEntity(t *testing.T) {
	ctx := &fasthttp.RequestCtx{}
	SetRequestID(ctx, "test-request-id")

	details := map[string]interface{}{
		"errors": []string{"field1 is required", "field2 must be positive"},
	}
	WriteUnprocessableEntity(ctx, "validation failed", details)

	if ctx.Response.StatusCode() != 422 {
		t.Errorf("expected status 422, got %d", ctx.Response.StatusCode())
	}

	var response Response
	if err := json.Unmarshal(ctx.Response.Body(), &response); err != nil {
		t.Fatalf("failed to unmarshal response: %v", err)
	}

	if response.Error.Code != "VALIDATION_ERROR" {
		t.Errorf("expected error code VALIDATION_ERROR, got %q", response.Error.Code)
	}
}

func TestPaginationStruct(t *testing.T) {
	p := &Pagination{
		Total:      1000,
		Page:       5,
		PageSize:   20,
		TotalPages: 50,
		NextCursor: "cursor_abc",
		PrevCursor: "cursor_xyz",
	}

	data, err := json.Marshal(p)
	if err != nil {
		t.Fatalf("failed to marshal pagination: %v", err)
	}

	var decoded Pagination
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("failed to unmarshal pagination: %v", err)
	}

	if decoded.Total != 1000 {
		t.Errorf("expected total 1000, got %d", decoded.Total)
	}

	if decoded.NextCursor != "cursor_abc" {
		t.Errorf("expected next cursor 'cursor_abc', got %q", decoded.NextCursor)
	}
}

func TestErrorBodyStruct(t *testing.T) {
	e := &ErrorBody{
		Code:    "TEST_ERROR",
		Message: "Test error message",
		Details: map[string]interface{}{
			"field": "value",
		},
	}

	data, err := json.Marshal(e)
	if err != nil {
		t.Fatalf("failed to marshal error body: %v", err)
	}

	var decoded ErrorBody
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("failed to unmarshal error body: %v", err)
	}

	if decoded.Code != "TEST_ERROR" {
		t.Errorf("expected code TEST_ERROR, got %q", decoded.Code)
	}

	if decoded.Details["field"] != "value" {
		t.Errorf("expected details field 'value', got %v", decoded.Details["field"])
	}
}

func TestMetaStruct(t *testing.T) {
	m := &Meta{
		RequestID: "req-123",
		Version:   "1.0.0",
	}

	data, err := json.Marshal(m)
	if err != nil {
		t.Fatalf("failed to marshal meta: %v", err)
	}

	var decoded Meta
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("failed to unmarshal meta: %v", err)
	}

	if decoded.RequestID != "req-123" {
		t.Errorf("expected request ID 'req-123', got %q", decoded.RequestID)
	}

	if decoded.Version != "1.0.0" {
		t.Errorf("expected version '1.0.0', got %q", decoded.Version)
	}
}

func BenchmarkWriteJSON(b *testing.B) {
	data := map[string]string{"hello": "world", "foo": "bar"}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		ctx := &fasthttp.RequestCtx{}
		WriteJSON(ctx, 200, data)
	}
}

func BenchmarkWriteError(b *testing.B) {
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		ctx := &fasthttp.RequestCtx{}
		WriteError(ctx, 400, "BAD_REQUEST", "test error message")
	}
}
