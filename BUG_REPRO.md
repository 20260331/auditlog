# 缺陷复现

批量下游可能只确认请求中的部分事件，而且确认结果不一定构成连续前缀。本例第一次调用
确认事件 1 和 3，但事件 2 失败：此时连续游标只能推进到 1，同时必须记住事件 3 已确认；
下一次重试只能发送事件 2，成功后游标应推进到 3。当前实现会跳过事件 2。

```sh
GOTOOLCHAIN=local go test ./internal/core -run '^TestRetryAfterNonContiguousAcknowledgement$' -count=20
```

修复后应用仍需能够正常构建：

```sh
GOTOOLCHAIN=local go build ./cmd/auditlog
```
