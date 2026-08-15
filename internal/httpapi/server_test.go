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

func TestEvaluateEnforcesJSONEnvelope(t *testing.T) {
	tests := []struct {
		name   string
		body   string
		status int
	}{
		{name: "single object", body: `{}`, status: http.StatusOK},
		{name: "empty body", body: ``, status: http.StatusBadRequest},
		{name: "null", body: `null`, status: http.StatusBadRequest},
		{name: "unknown field", body: `{"unexpected":true}`, status: http.StatusBadRequest},
		{name: "trailing object", body: `{} {"unexpected":true}`, status: http.StatusBadRequest},
		{name: "oversized body", body: `{}` + strings.Repeat(" ", 1<<20), status: http.StatusRequestEntityTooLarge},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			handler := httpapi.New(
				core.New(),
				slog.New(slog.NewTextHandler(io.Discard, nil)),
			)
			request := httptest.NewRequest(
				http.MethodPost,
				"/v1/evaluate",
				strings.NewReader(test.body),
			)
			response := httptest.NewRecorder()

			handler.ServeHTTP(response, request)

			if response.Code != test.status {
				t.Fatalf("status=%d, want %d", response.Code, test.status)
			}
		})
	}
}
