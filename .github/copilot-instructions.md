# wheel 仓库级 instructions

wheel 是 keke 系服务共用的 Go 框架库（`github.com/afret0/wheel`），下游通过 git tag 消费。

## 提交与发布（用户 2026-12-21 确认，优先于全局「任务完成自动提交」规则）

- **不自动 commit、不自动 push、不自动打 tag**：改动完成且验证通过后，只 `git add` 显式路径入暂存，然后停下报告。`git commit` / `git push` / `make build` 全部由用户手动或当轮明确指示执行。
- 发布流程（手动）：交付新版本时同步 bump `Makefile` 的 `tag`（`v1.1.x`；agent 只改值不执行），用户执行 `make build` 完成 commit+push+打 tag，下游 go.mod 拉取。commit message 沿用 `<域>: <中文描述>`，带 `Co-authored-by: Copilot <223556219+Copilot@users.noreply.github.com>` trailer；不要写 `build`（那是 make build 的产物）。

## 日志开关（对外契约，默认全关）

开关统一走 `tool.EnvEnabled`（真值 `true/TRUE/1/yes/YES`）：

- `ENABLE_RES_LOG`：开时 request log 才携带完整 `res`（gRPC logInterceptor + gin loggerMiddleware）。**错误请求恒带 res，不受开关限制**：gRPC 侧 `err != nil`，gin 侧 HTTP status >= 400（业务错误是 HTTP 200 + code:0，不算在内）。
- `ENABLE_CALLER`：request log 带 caller/latency。convert opId 日志已彻底删除（2026-12-21 用户拍板），`tool.GrpcCtx/RenewCtx/ConvertOpId` 不再打任何日志，不要再加回。
- `TRACE`：otel 上报；`ENABLE_REPORT_TO_EMAIL` / `ENABLE_REPANIC`：panic 邮件上报 / repanic。
- 历史开关保持原样：`DEBUD=TRUE`（pubSub 消费者调试日志，拼写是历史契约不要纠正）、`RepositoryCacheOption.Debug`（db 缓存命中日志）。

框架成功路径静默：`request.Post/Get` 不打 done/cost（失败时错误自带 ≤512B body 片段），cacheInterceptor 不打缓存未命中。给框架新增任何按请求量放大的日志前，先与用户确认用量影响。

## 验证

- `go build ./...`、`go vet ./...`、`gofmt -l <本轮触碰文件>` 零输出。
- **`go test ./...` 会卡死**：`pubSub/svc_test.go`、`keyStats/counter_test.go` 硬编码直连公网阿里云 redis（历史遗留，凭据不要外传），本机必超时。按包跑离线测试：`go test ./grpc_interceptor/... ./gin_middleware/loggerMiddleware ./tool ./request ./grpcClient ./antsGroup ./frame/... ./tool/... ./weightRandom`（全绿；e2e 走 bufconn/httptest，无外部依赖）。
- 拦截器日志测试沿用既有模式：捕获 `log.GetMiddleWareLogger().Out` + `t.Setenv` 开关。loggerMiddleware 测试的路由方法必须与请求方法一致（POST 打到 GET 路由回 404，而 ≥400 恒带 res，会污染断言）。
- 无 miniredis 依赖：cacheInterceptor 无单测缝，靠 build+vet 验证，不要为它引入新依赖。