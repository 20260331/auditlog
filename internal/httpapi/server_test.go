package httpapi_test

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"example.com/auditlog/internal/core"
	"example.com/auditlog/internal/httpapi"
)

func TestEvaluateRejectsTrailingJSON(t *testing.T) {
	handler := httpapi.New(
		core.New(),
		slog.New(slog.NewTextHandler(io.Discard, nil)),
	)
	request := httptest.NewRequest(
		http.MethodPost,
		"/v1/evaluate",
		strings.NewReader(`{} {"unexpected":true}`),
	)
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusBadRequest {
		t.Fatalf("status=%d, want %d", response.Code, http.StatusBadRequest)
	}
}
