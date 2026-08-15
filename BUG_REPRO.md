# 缺陷复现

多个请求会共享同一个审计事件服务。无论请求如何并发，每个待处理事件都只能交付一次，
并且成功交付后游标必须准确推进。当前两个并发请求可能同时获得同一批待处理事件，
导致重复交付；该问题不依赖数据竞争报告，需要检查事件领取和游标提交的完整生命周期。

```sh
GOTOOLCHAIN=local go test -race ./internal/core -run '^TestConcurrentRunsDeliverEachEventOnce$' -count=20
```

修复后应用仍需能够正常构建：

```sh
GOTOOLCHAIN=local go build ./cmd/auditlog
```
