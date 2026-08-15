# Audit event forwarding service

auditlog is a standalone Go service with an HTTP API and an in-memory domain engine.

The service forwards pending audit events in order and advances its cursor only after
an event is accepted. A shared service instance is safe for concurrent HTTP requests.

## API

- `GET /healthz` returns the service health status.
- `POST /v1/evaluate` forwards pending events. The optional JSON field `fail_first`
  simulates a single sink rejection.

Requests larger than 1 MiB, unknown fields, malformed JSON, and trailing JSON values
are rejected.

## Run

```sh
GOTOOLCHAIN=local go run ./cmd/auditlog
```

## Verify

```sh
GOTOOLCHAIN=local go test -race ./...
go vet ./...
```

## Container

```sh
docker build -t auditlog .
docker run --rm -p 8080:8080 auditlog
```
