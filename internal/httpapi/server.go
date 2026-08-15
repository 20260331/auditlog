package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"

	"example.com/auditlog/internal/core"
)

func New(service *core.Service, logger *slog.Logger) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("POST /v1/evaluate", func(w http.ResponseWriter, r *http.Request) {
		input, err := decodeRequest(w, r)
		if err != nil {
			writeJSON(w, decodeErrorStatus(err), map[string]string{"error": "invalid request"})
			return
		}
		result, err := service.Run(r.Context(), input)
		if err != nil {
			logger.Info("evaluation rejected", "error", err)
			writeJSON(w, http.StatusUnprocessableEntity, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, result)
	})
	return mux
}

var errNullRequest = errors.New("request must be a JSON object")

func decodeRequest(w http.ResponseWriter, r *http.Request) (core.Request, error) {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	decoder.DisallowUnknownFields()

	var input *core.Request
	if err := decoder.Decode(&input); err != nil {
		return core.Request{}, &decodeError{stage: "request object", cause: err}
	}
	if input == nil {
		return core.Request{}, errNullRequest
	}
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		return core.Request{}, &decodeError{stage: "request trailer", cause: err}
	}
	return *input, nil
}

type decodeError struct {
	stage string
	cause error
}

func (e *decodeError) Error() string {
	return "decode " + e.stage + ": " + e.cause.Error()
}

func (e *decodeError) Unwrap() error {
	return e.cause
}

func decodeErrorStatus(err error) int {
	var maxBytesError *http.MaxBytesError
	if errors.As(err, &maxBytesError) {
		return http.StatusRequestEntityTooLarge
	}
	return http.StatusBadRequest
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
