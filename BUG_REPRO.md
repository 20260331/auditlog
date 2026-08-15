# 缺陷复现

审计事件批次在处理中途被取消时，已经获得下游确认的事件必须保留处理进度，尚未确认的
事件则应由下一次请求继续处理。当前事件 1 已经确认后发生取消，重试却会再次交付事件 1，
破坏了每个事件只交付一次的约束。


```sh
GOTOOLCHAIN=local go test ./internal/core -run '^TestCancellationPreservesAcknowledgedProgress$' -count=20
```

修复后应用仍需能够正常构建：

```sh
GOTOOLCHAIN=local go build ./cmd/auditlog
```
