# 缺陷复现

审计事件 ID 单调递增但不保证连续。使用 `limit` 分页处理一组稀疏 ID 的事件时，每一页
都必须从上一页游标之后继续，最终不重不漏地交付全部事件。当前第一页可以正常返回，
后续页却会直接跳过仍未处理的事件。

```sh
GOTOOLCHAIN=local go test ./internal/core -run '^TestSparseEventIDsContinueAcrossPages$' -count=20
```

修复后应用仍需能够正常构建：

```sh
GOTOOLCHAIN=local go build ./cmd/auditlog
```
