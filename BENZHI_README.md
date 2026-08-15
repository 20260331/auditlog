# auditlog - Evaluation Guide

This Go project is prepared for an isolated coding task environment.

## Toolchain

- Container image: `golang:1.26.5-bookworm`
- `GOTOOLCHAIN=local`

## Standard commands

```bash
go build ./...
go run ./cmd/auditlog
go test -race ./...
```

## Docker

```bash
./build_benzhi_docker.sh auditlog-amd64 linux/amd64
./build_benzhi_docker.sh auditlog-arm64 linux/arm64
```

Start an interactive container with:

```bash
docker run -it auditlog-amd64:latest
```
