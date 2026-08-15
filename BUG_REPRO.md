# 缺陷复现

`POST /v1/evaluate` 只接受一个不超过 1 MiB 的 JSON 对象。空请求、`null`、未知字段和
尾随 JSON 必须返回 HTTP 400，超过大小限制的请求必须返回 HTTP 413。当前严格解码规则
大多正常，但超限请求被错误地归类为普通格式错误并返回 HTTP 400。

```sh
GOTOOLCHAIN=local go test ./internal/httpapi -run '^TestEvaluateEnforcesJSONEnvelope$' -count=20
```

修复后应用仍需能够正常构建：

```sh
GOTOOLCHAIN=local go build ./cmd/auditlog
```
