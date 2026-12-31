# Ticket 06 结果：MCP 最小服务原型（M0）

状态标记沿用 ticket 01–04：**【已验证】** 本机真实编译/运行并看到结果；**【仅文档/源码】** 只读 SDK/标准库文档或源码、未单独实测；**【未认证】** 本机未在真实交互、真实外部客户端或对应平台执行。实测日期：2026-12-31；本页只报告 macOS arm64 的结果，Windows、Linux 一律未认证。

## 结论摘要

在 `native/internal/mcp` 用官方 Go SDK `github.com/modelcontextprotocol/go-sdk` v1.9.1 实现了仅绑定 `127.0.0.1` 的 streamable HTTP MCP 最小服务原型：`/mcp` 路由、Bearer 鉴权中间件（含 GET/DELETE/OPTIONS）、官方 SDK streamable HTTP handler、两个原型工具 `ping` / `echo`、请求与工具日志（token 脱敏）、超时/取消/停机与连接清理。`native/cmd/proto-mcp` 提供独立可运行入口，`native/scripts/verify-proto-mcp.sh` 一条命令重跑测试、vet、viva vet、构建与真实 `curl` 冒烟。

对票面 3 条验收项：

1. 只绑定回环地址、官方 Go SDK、可被 MCP 客户端发现并调用至少一个工具：**【已验证】**。`Start` 用 `net.Listen("tcp4", "127.0.0.1:<port>")` 并校验监听 IP；官方 SDK 客户端真实完成 `initialize` → `notifications/initialized` → `tools/list` → `tools/call ping`；原始 `curl` 冒烟同样跑通。非回环网卡不可达的探测也通过。
2. streamable HTTP 的请求/响应/错误路径可重复测试；服务停止后端口释放、不留半开服务器：**【已验证】**。覆盖未授权 401（POST/GET/DELETE/OPTIONS）、错误 content-type/Accept/JSON/超限请求体/未知会话、删除会话后的 404、SSE 流随 DELETE 结束；停机后同端口可重新绑定、旧 URL 拒绝连接、goroutine 回到基线、SDK 会话计数归零、并发/重复 Shutdown 幂等。
3. 记录 SDK 版本、协议行为、并发、超时与鉴权接入点；原型不暴露真实会话能力：**【已验证】**（本页与测试、源码；只注册 `ping`/`echo`，未注册任何 P1 会话工具，调用 `send_bytes` 得到 JSON-RPC `-32602 unknown tool`）。

P1 的 14 个工具、`off`/`read-only`/`read-write` 门控、`confirmConnect`、token 轮换失效旧连接、设置界面等**未做**，见“P1 接入点与未做边界”。本票不代替 M0 全局判定。

## 环境

| 项目 | 值 |
| --- | --- |
| 机器 | Apple M2，arm64 |
| 系统 | macOS 27.3.1（26C91） |
| Go | `go1.27.5 darwin/arm64`（`native/go.mod` 声明 `go 1.26.0`） |
| 官方 MCP Go SDK | `github.com/modelcontextprotocol/go-sdk v1.9.1`（`go.mod` 直接依赖；入口包 `.../mcp`） |
| Viva | v0.7.3（未改动；`cmd/proto-mcp` 不依赖 Viva） |
| 依赖获取 | `GOPROXY=https://goproxy.cn`；新增依赖由 `go.sum` 锁定：`jsonschema-go v0.4.3`、`segmentio/encoding v0.5.4`、`segmentio/asm v1.1.3`、`yosida95/uritemplate/v3 v3.0.2`、`golang.org/x/oauth2 v0.35.0`、`golang.org/x/time v0.15.0` |

## 交付物与模块布局

只新增文件与 `native/go.mod` / `go.sum` 依赖；未改动 `cmd/kart`、`cmd/proto-*`、其他 `internal/*`、旧 JS/Vue、`.scratch/` 或 ticket 文件。

```
native/
├─ cmd/proto-mcp/main.go            # 独立入口：-port（默认 0=系统分配）、-token（空=随机）、-tool-timeout；信号停机
├─ internal/mcp/
│  ├─ server.go                     # Options、New/Start/Shutdown、/mcp 路由、连接跟踪；414 行
│  ├─ auth.go                       # Bearer 解析、SHA-256 摘要 + subtle 常量时间比较、401 中间件；66 行
│  ├─ tools.go                      # ping/echo 原型工具、工具超时 ctx、工具日志；136 行
│  ├─ httplog.go                    # 请求日志、statusRecorder（保留 Flush/Unwrap）；59 行
│  ├─ redact.go                     # 日志 token 脱敏 slog.Handler；79 行
│  ├─ server_test.go                # 回环地址/token/官方 SDK 客户端发现与 ping；200 行
│  ├─ http_test.go                  # 401 全方法、控制请求/错误路径、跨源；221 行
│  ├─ protocol_test.go              # 原始 net/http 会话 walkthrough、DELETE/SSE、DNS rebinding；284 行
│  ├─ tools_test.go                 # echo、工具 deadline、客户端取消、多会话并发；226 行
│  ├─ lifecycle_test.go             # 忙端口/重试/端口释放/goroutine/在途取消/慢连接/断开；424 行
│  ├─ logging_test.go               # 请求/工具日志字段与 token 不出现；90 行
│  └─ redact_test.go                # 脱敏 handler 单测；28 行
├─ scripts/verify-proto-mcp.sh      # 测试 + race + vet + viva vet + 构建 + curl 冒烟；207 行
docs/m0/ticket-06-mcp-minimal.md    # 本文件
docs/m0/artifacts/ticket-06/        # go-test-mcp.txt、go-test-race-mcp.txt、go-vet.txt、viva-vet.txt、smoke.txt、proto-mcp-server.log
```

规模：生产 Go 约 754 行（`internal/mcp`）+ 71 行（`cmd/proto-mcp`）；测试约 1,473 行、20 个测试函数；验证脚本 207 行。

## 如何复现

所有命令在 `native/` 下执行（仓库根没有 `go.mod`）。

```sh
cd native

# 一条命令：mcp 测试、race、go vet、go tool viva vet、构建 proto-mcp，
# 并对真实二进制做原始 curl 冒烟（401/204/405/initialize/tools/list/tools/call/DELETE/SIGTERM）
KART_ARTIFACT_DIR="$PWD/../docs/m0/artifacts/ticket-06" ./scripts/verify-proto-mcp.sh

# 仅包测试 / race
go test ./internal/mcp -count=1 -v
go test -race ./internal/mcp -count=1

# 全仓
go test ./... -count=1
go vet ./...
go tool viva vet ./...

# 手工运行原型（真实监听地址与一次性 token 打印到 stdout；日志在 stderr）
go run ./cmd/proto-mcp -port 0
# 或显式固定端口（被占用时启动失败并报出 127.0.0.1:<port>）
go run ./cmd/proto-mcp -port 19281
```

`cmd/proto-mcp` 的 stdout 是给本机操作者的配置信息（Endpoint 与 `Authorization: Bearer <token>`），这是原型唯一输出 token 的地方；服务日志（stderr）与归档产物均不含 token（冒烟脚本结尾用 `grep -R` 断言）。

## 设计与行为约定

### 生命周期（`server.go`）

- `New(Options)` 只校验参数并装配 SDK server / 工具 / HTTP handler，不开 socket。`Options{Port, Token, ToolTimeout, ReadHeaderTimeout, ReadTimeout, IdleTimeout, MaxHeaderBytes, Logger}`；零值可用：随机 token、系统分配端口、无日志输出。
- `Start()` 同步 `net.Listen("tcp4", "127.0.0.1:<port>")`，失败立即返回带 `127.0.0.1:<port>` 的错误，不静默换端口；失败后同一 `Server` 实例可重试（测试：先占用端口 → `Start` 失败 → 释放端口 → 重试成功并保持同一端口）。监听地址校验 `*net.TCPAddr` 的 IP 必须是 `127.0.0.1`。启动后 `Addr()`/`URL()` 返回实际地址，例如本次冒烟为 `http://127.0.0.1:54581/mcp`（每次运行端口可变；端口 0 时实际地址以 `Addr()`/日志/冒烟输出为准）。`Addr()`/`URL()` 在 `Start` 前与 `Shutdown` 开始后返回空串。
- `Shutdown(ctx)` 幂等且可并发：重复调用等待第一次结果并返回同一错误。步骤：①取消 server base context（在途工具 ctx 通过 `context.AfterFunc` 立即取消）；②快照并关闭 SDK 跟踪的所有会话（结束 standalone SSE 流）；③`http.Server.Shutdown` 并每 2 ms 关闭仍处于 `StateNew` 的空连接；④ctx 到期则 `http.Server.Close()` 强制断开；⑤等 `Serve` goroutine 退出；⑥再关一遍停机期间新产生的会话。`Shutdown` 过期时返回 context 错误，但端口与连接仍然已释放。`Start` 后不可再次 `Start`；`Shutdown` 后不可重启（新建 `Server`）。
- 关闭 `StateNew` 连接的原因【已验证】是 SDK v1.9.1 客户端在关闭会话时会额外拨一条尚未发请求的 TCP 连接，`http.Server.Shutdown` 会把 `StateNew` 连接按 5 秒宽限处理；未处理时并发测试的清理阶段稳定超时。用 `http.Server.ConnState` 跟踪连接、在停机循环中关闭 `StateNew` 后，10 次并发重复运行全部通过（测试本身现在不依赖这一时序）。
- SDK 的 `StreamableHTTPHandler` 没有导出的 `Close`；`closeAll` 未导出（源码 `mcp/streamable.go` 中标注 for tests）。因此停机通过公开 `Server.Sessions()` + `ServerSession.Close()` 关闭会话，再配合 `http.Server.Shutdown`。

### `/mcp` 路由与 HTTP 方法（`server.go`、`auth.go`）

| 请求 | 结果【已验证】 |
| --- | --- |
| 任何方法/路径，未带或带错误 `Authorization` | `401`，`Content-Type: application/json`，body `{"error":"unauthorized"}`，`WWW-Authenticate: Bearer realm="kart-mcp"`；包括 OPTIONS 与 `/other`；只认 Authorization 头，`?token=` 不生效 |
| `OPTIONS /mcp`（已鉴权） | `204 No Content`，`Allow: GET, POST, DELETE, OPTIONS`，无 body；不输出 CORS 头 |
| `POST /mcp`（已鉴权） | 交给 SDK streamable handler：新会话/既有会话、JSON-RPC 请求或通知 |
| `GET /mcp`（已鉴权） | 交给 SDK：需要 `Accept: text/event-stream` 与 `Mcp-Session-Id`，维持 standalone SSE 流 |
| `DELETE /mcp`（已鉴权） | 交给 SDK：需要 `Mcp-Session-Id`，终止会话返回 `204`，body 为空 |
| 其他方法（如 PUT，已鉴权） | `405`，`Allow: GET, POST, DELETE, OPTIONS` |
| 未知路径（已鉴权） | `404`（未鉴权仍先 `401`） |
| 带 `Origin: http://evil.example` 且 token 正确 | `403`（`http.NewCrossOriginProtection` 包装整个 mux；浏览器跨源请求被拒） |
| `Host: evil.example` 且 token 正确 | `403`（SDK v1.9.1 `StreamableHTTPHandler` 默认 localhost DNS-rebinding 防护，未关闭） |

未授权请求在鉴权中间件即返回，不进入 SDK handler；鉴权中间件挂在所有方法与所有路径之前（`withRequestLog(withAuth(crossOrigin(mux)))`），是 P1 的唯一鉴权接入点。

### 鉴权接入点（`auth.go`）

- 解析：`Authorization` 以大小写不敏感的 `Bearer ` 开头，后接非空且不含空白的凭据；`Basic`、缺失、空 Bearer、裸 token 都按未授权处理。
- 比较：`tokenHash = sha256.Sum256(token)` 在 `New` 时预计算；每个请求把凭据 SHA-256 后与预计算摘要做 `subtle.ConstantTimeCompare`，比较时间不依赖提交凭据的内容/长度。**行为路径已验证；常量时间属性本身未做计时测量【仅文档/源码】**。
- token：`Token` 为空时 `crypto/rand` 生成 24 字节并以 `RawURLEncoding` 编码为 32 字符（测试断言长度与 base64url 可解码）；不落盘。静态 token 可经 `Options.Token` 注入（测试统一使用静态 token 便于断言）。含空白的 token 在 `New` 被拒绝。
- 失败日志只记 `method`、`path`、`reason`（`missing_or_malformed`/`invalid`），不记 header、凭据或 token。401 响应不区分原因。
- P1 扩展点：模式门控（off/read-only/read-write）与写工具拒绝应放在 `withAuth` 之后、tool 注册/handler 层；token 轮换需要在此层替换 token 摘要并关闭旧会话（见“未做”）。

### 协议行为（官方 SDK v1.9.1，stateful streamable HTTP）

以下为原始 `net/http`/`curl` 与 SDK 客户端实测（`protocol_test.go`、`smoke.txt`、`go-test-mcp.txt`）：

- 入口：`/mcp`；使用 `mcp.NewStreamableHTTPHandler` 默认 **stateful** 模式（未启用 `Stateless`，未启用 `JSONResponse`），`SessionTimeout = 30m`，`MaxRequestBodyBytes = 1 MiB`。
- `initialize`：`POST` 无 `Mcp-Session-Id`，返回 `200`、`Content-Type: text/event-stream`、响应头 `Mcp-Session-Id: <会话 id>`；body 为 `event: message` + `data: {...}`。`InitializeResult` 实测：`protocolVersion = "2025-11-25"`，`serverInfo = {name:"kart-mcp-prototype", version:"0.0.1"}`，`capabilities = {tools:{listChanged:true}}`（SDK 从已注册工具推断 `tools`；显式传空 `ServerCapabilities` 避免默认的 `logging` 能力）。`protocolVersion` 不采用 SDK 最新的 `2026-07-28`：stateful handler 只接受 legacy 版本。
- SDK v1.9.1 客户端 `Connect` 默认先尝试 `server/discover`（2026-07-28 新协议），被本机 stateful handler 拒绝后回退 legacy `initialize`（SDK 源码 `client.go` 的 `protocolVersion >= protocolVersion20260728` 分支；测试只断言最终协商为 `2025-11-25`，该 discover 往返未单独断言）。
- `notifications/initialized`：`POST` 带会话 id → `202 Accepted`，空 body。
- `tools/list` / `tools/call`：`POST` 带 `Mcp-Session-Id` 与 `MCP-Protocol-Version: 2025-11-25` → `200`、`text/event-stream`；SSE `data:` 内是 JSON-RPC 响应。`tools/call ping` 返回 `result.content[0].text`（内容为 JSON 字符串）+ `result.structuredContent = {"pong":true,"note":"kart mcp prototype"}`。
- 工具错误：调用未注册工具（如 `send_bytes`）→ HTTP `200` 的 SSE 内 JSON-RPC `error.code = -32602`、`message = unknown tool "send_bytes"`（不是 MCP tool result）；参数类型不符合 schema（如 `text:123`）→ HTTP `200`，`result.isError = true` 的 tool result，文本为 SDK schema 校验错误；不存在 `result`。`echo` 的 `delay_ms` 越界由 handler 返回 `isError` tool result。
- `MCP-Protocol-Version` 请求头若出现且不在服务端支持列表（如 `1999-01-01`）→ `400 Bad Request: Unsupported protocol version`。
- standalone `GET`：带会话 id 与 `Accept: text/event-stream` 时为 `200 text/event-stream` 长连接；`DELETE` 该会话返回 `204` 后流以 EOF 结束（测试用 goroutine 验证 DELETE 前未结束、DELETE 后 5 秒内结束）。删除后对同一会话 id 的 `POST`/`GET`/`DELETE` 均 `404`，body `session not found`。
- 传输错误（SDK 行为）：`POST` 缺少 `Accept` 中的 `text/event-stream` 或缺少 `application/json` → `400`；`Content-Type` 非 `application/json` → `415`；`POST` 缺会话头的既有会话端点（GET/DELETE）→ `400`；未知会话 → `404`；请求体超过 1 MiB → `413`；空/畸形 JSON → `400`。
- HTTP 层限制：`ReadHeaderTimeout = 5s`、`ReadTimeout = 15s`、`IdleTimeout = 60s`、`MaxHeaderBytes = 64 KiB`（测试用更小值验证：慢头部连接约 152ms 被关闭、超大头部得到 Go 的 `431`；注意 net/http 对头部有约 4 KiB 额外余量，测试用 2 KiB 上限 + 16 KiB 头部触发）、`http.Server.ErrorLog` 经脱敏 slog。

### 原型工具（`tools.go`）

只注册两个诊断工具，均不接触会话、不读写任何 KART 数据面：

| 工具 | 输入 | 输出 | 说明 |
| --- | --- | --- | --- |
| `ping` | 无（空对象） | `{"pong":true,"note":"kart mcp prototype"}` | liveness；SDK 客户端测试与 `curl` 冒烟都调用 |
| `echo` | `text`（string，必填）；`delay_ms`（int，可选，0–10000） | `{"text":"<原样>","delay_ms":<值>}`（0 时省略） | `delay_ms` 仅用于验证并发/取消/超时；越界返回 tool error（`isError`） |

- 工具描述明确写 “Does not touch any session.”；`tools/list` 实测只含 `ping`、`echo`，测试断言 P1 的 `send_bytes`/`send_string`/`connect_serial`/`get_recent_messages`/`clear_messages` 不在列表中，`send_bytes` 调用得到 `-32602`。
- `echo` 延迟上限 10s；默认工具 deadline 15s（沿用旧桥的 15 秒概念），可在 `Options.ToolTimeout` 覆盖。

### 并发、超时、取消与客户端断开

- 并发：同一 `*mcp.Server` / 同一 SDK `Server` 实例服务多个会话（与 SDK 文档 “It is OK for getServer to return the same server multiple times” 一致）。`TestConcurrentToolCallsOnMultipleSessions`：3 个 SDK 客户端会话 × 12 个并发调用（24 个 `echo`，其中带 15ms 延迟；12 个 `ping`）全部成功，`go test -race ./internal/mcp` 通过；测试无共享可变状态在工具之间传递。
- 工具 deadline：`callContext` 用 `context.WithTimeoutCause(parent, ToolTimeout, errToolTimeout)` 并返回对应错误；`TestToolDeadlineReturnsToolError`（`ToolTimeout=150ms`、`delay_ms=1000`）在约 150ms 返回 tool result `isError=true`，文本 `echo: tool deadline exceeded after 150ms`，日志 `tool=echo result=error`；之后同会话 `ping` 仍成功。
- 客户端取消：SDK 客户端 `CallTool` 的 ctx 100ms 到期时，客户端取消请求，服务端 tool handler 的 ctx 被取消，`echo` 不再等满 3s；日志 `error="echo: canceled"`（`go-test-mcp.txt` 中 `client-canceled tool log`）；会话随后仍可 `ping`。
- 原始 TCP 断开（非 SDK 客户端）：【已验证的已知限制】legacy stateful handler 不会把裸 HTTP 断开传播给在途 tool handler；`TestRawClientDisconnectMidCall` 在 300ms 的 `echo` 中提前断开 TCP，服务端日志显示 `tool=echo duration≈300ms result=ok`，工具跑完、会话与后续 `ping` 仍可用，handler 不会永久卡住。P1 若继续用 legacy stateful 模式，需要额外接入「客户端断开」路径（或改用新协议 stateless + `PropagateRequestCancellation`），否则工具执行在调用方消失后仍会继续到完成/超时。当前由 `ToolTimeout` 兜底。
- 请求头慢客户端：`ReadHeaderTimeout` 生效（实测约 152ms 关闭，详见 `go-test-mcp.txt`）；请求体、头部大小上限见上。**未做**：并发数上限/信号量、按 IP 的速率限制、超长请求体/慢读 body 的专门吞吐测量（仅验证了超限 413 与头部超时/超限）。

### 日志（`httplog.go`、`redact.go`、`tools.go`）

- `mcp http request`：`method`、`path`、`status`、`duration`（SSE GET 在流结束时记录，duration 包含流存活时间）；未授权也会记录（status 401）。
- `mcp auth rejected`：`method`、`path`、`reason`。
- `mcp tool call`：`tool`、`result`（ok/error）、`error`（仅错误时）、`duration`；不记录参数与结果内容。
- 不记录任何 header、查询串或 body；也不会把会话 id 写进日志。`New` 把传入的 `slog.Logger` 套一层 `redactHandler`，消息、属性、group、`WithAttrs` 中的 token 都会替换为 `[redacted]`，并把该 logger 同时交给 SDK 的 `StreamableHTTPOptions.Logger`、`ServerOptions` 未传 logger（SDK server 保持静默）以及 `http.Server.ErrorLog`；`cmd/proto-mcp` 仅把一次性 token 打到 stdout 供本机配置，不写日志。
- 验证：`TestLogsIncludeToolAndRequestMetadataWithoutToken` 断言存在请求/工具字段（`msg="mcp http request"`、`method=POST`、`path=/mcp`、`status=200`、`status=204`、`status=401`、`tool=ping`、`tool=echo`、`result=ok`、`result=error`、`duration=`），并断言日志不含测试 token、`Bearer`、`Authorization`、`secret`。`redact_test.go` 单测脱敏 handler。冒烟脚本落盘后 `grep -R` 断言产物不含一次性 token。
- **未做**：按日轮转文件日志、token 字段的专门审计查询（P1 的日志模块）；原型只输出到调用方提供的 slog sink。

### 停机与端口释放（`server.go`、`lifecycle_test.go`）

已验证场景与结果：

- 忙端口：先 `net.Listen` 占住端口 → `Start` 返回非 nil 错误且错误包含 `127.0.0.1:<port>`，`Addr()==""`；释放占用后同一实例重试 `Start` 成功并保持端口，随后 SDK 客户端 `ping` 成功。
- 停机释放：`Shutdown(ctx 5s)` 后同端口立即 `net.Listen("tcp4", ...)` 成功；对旧 URL 的 `http.Get` 连接失败；`Addr()/URL()` 变空；二次 `Shutdown` 返回 nil；`Start` 再调用报 “already stopped”。
- goroutine 泄漏：连接 SDK 客户端、调用 `ping`、关闭客户端、`Shutdown` 后，`runtime.NumGoroutine()` 轮询回到 `基线+1` 以内（测试 4 秒上限）；`ActiveSessions()` 随客户端 `Close` 与 `Shutdown` 归零（`TestActiveSessionsCloseCleanly`）。
- 在途调用 + 打开的 SSE 客户端：一个 5s `echo` 在途、客户端 standalone SSE 打开时调用 `Shutdown(ctx 2s)`，在 ~150ms 内返回 nil；在途 `CallTool` 返回错误；端口可重绑。
- 并发/重复 Shutdown：两个 goroutine 同时调用都返回 nil；随后再调用仍返回 nil；从未 `Start` 的 `Server` 调用 `Shutdown` 为 no-op（并标记为已停止）。
- 会话计数：`ActiveSessions()` 0 → 连接 2 个 → 2；逐个 `Close` 后回到 1、0；留有会话时 `Shutdown` 后为 0（SDK 客户端 `Close` 发 DELETE，会话由 SDK handler 删除）。
- `TestListenerNotReachableOnNonLoopbackInterface`：枚举本机非回环 IPv4 网卡地址并拨号 `127.0.0.1` 端口，连接失败（无此类网卡时该测试 `t.Skip`，本机已执行通过）。

### 冒烟证据（`docs/m0/artifacts/ticket-06/smoke.txt`）

本次归档运行（`verify-proto-mcp.sh`）实际监听 `http://127.0.0.1:54581/mcp`（系统分配端口，每次运行不同）：

- 无 token 的 OPTIONS/GET/POST/DELETE 全部 `401`，`Www-Authenticate: Bearer realm="kart-mcp"`，body `{"error":"unauthorized"}`。
- 有 token 的 OPTIONS `204` + `Allow`；PUT `405` + `Allow`。
- initialize `200`、`Content-Type: text/event-stream`、`Mcp-Session-Id`，SSE 数据中 `protocolVersion:"2025-11-25"`、`serverInfo.name:"kart-mcp-prototype"`。
- `notifications/initialized` `202`；`tools/list` `200` SSE；`tools/call ping` 的 SSE 数据含 `"pong":true`；`tools/call echo` 含 `hello from curl`；未知工具 `send_bytes` 的 SSE 数据含 `"code":-32602`。
- `DELETE` `204`；用已删除会话再 `tools/list` 得到 `404 session not found`。
- `SIGTERM` 后旧端点 `curl: (7) Failed to connect ... Could not connect to server`；服务日志含 `mcp prototype server stopped`、`msg="mcp tool call" tool=echo`，且整个产物目录不含一次性 token。

## 证据文件

| 文件 | 内容 |
| --- | --- |
| `docs/m0/artifacts/ticket-06/go-test-mcp.txt` | `go test ./internal/mcp -count=1 -v`：20 个测试全 PASS，含慢头部 152ms、原始断开日志、客户端取消日志、协议头/SSE 原始响应摘录 |
| `docs/m0/artifacts/ticket-06/go-test-race-mcp.txt` | `go test -race ./internal/mcp -count=1`：`ok ... 3.4s` |
| `docs/m0/artifacts/ticket-06/go-vet.txt` / `viva-vet.txt` | 空输出（通过） |
| `docs/m0/artifacts/ticket-06/smoke.txt` | 真实 `proto-mcp` 二进制的原始 `curl` 会话（含响应头/状态/SSE body/停机后连接失败/服务日志） |
| `docs/m0/artifacts/ticket-06/proto-mcp-server.log` | 本次冒烟的 stderr 日志；无 token |

全仓验证（本机执行）：`go test ./... -count=1` 全部包通过（`cmd/*` 只列 `[no test files]`）；`go vet ./...` 通过；`go tool viva vet ./...` 通过。

## P1 接入点与未做边界

**接入点（已在代码中留出）**：

- `auth.go` 的 `withAuth` 是全方法/全路径的 Bearer 校验点：P1 在此之后加模式门控（off/read-only/read-write）和写工具权限判断；token 轮换/重新生成时应替换 `tokenHash` 并关闭全部会话（现有 `Shutdown` 已验证关闭会话的路径，但“换 token 不重启服务”未实现）。
- `server.go` 的 `mcpRoute` 明确控制 `/mcp` 的方法面与 Allow；`classify` 不用依赖 SDK 的 405；P1 的 DELETE/OPTIONS 鉴权规则已按规格实现并测试。
- `tools.go` 的 `registerPrototypeTools` 是唯一注册点：P1 的 14 个工具（`get_dashboard` 除外，属于 P2）应替换/追加在这里，工具实现只经会话命令邮箱，不复制数据面；当前 `ping`/`echo` 是唯一工具。
- 生命周期：忙端口失败、同实例重试成功、Shutdown 释放端口/清理 goroutine 已验证，可作为设置面板“重试启动”的底层。
- `Options.ToolTimeout`（默认 15s）对应旧桥概念；SDK `SessionTimeout` 目前固定 30m（未暴露为 Option，P1 可加）。

**未做/未认证（不要当作已支持）**：

- **未做 P1 工具与门控**：14 个工具的名称/参数/上限/HEX 约定、`off`/`read-only`/`read-write`、`confirmConnect` 同意/拒绝/超时/无窗口、`get_dashboard`（P2，未注册）、会话命令邮箱与 revision、`clear_messages` 语义等均未实现；原型不得被当成会话能力交付。
- **未做 token 轮换**：没有在运行中修改 token 的接口；旧 token/旧连接失效目前只能通过 `Shutdown`（关闭全部会话）后新建 `Server` 达成；“旧 token 与旧连接立即失效”的单调用路径未测试。
- **未做并发上限/速率限制**：没有信号量或按来源限流；只有请求体 1 MiB、头部大小、读头超时、工具 deadline 与 echo 延迟上限。未做“大请求、慢连接与未授权扫描受限”的完整安全测量（只验证了 413、431、慢头部关闭与 401）。
- **客户端断开**：原始 TCP 断开不会取消 legacy stateful 的在途工具（见上）；仅 SDK 客户端的取消通知路径已验证。
- **协议版本**：未启用 SDK 的 stateless `2026-07-28` 新协议；stateful 方式协商结果是 `2025-11-25`。SDK 客户端首次 `server/discover` 的具体响应未单独断言。
- **认证强度**：常量时间比较使用 `subtle.ConstantTimeCompare`（实现层面），但未做计时侧信道测量；TLS 未做（仅回环 HTTP）。
- **真实外部客户端**：只用了官方 Go SDK 客户端（真实 streamable HTTP）与 `curl`；未用 Claude Desktop、Codex 等其他 MCP 客户端真机连接验证。
- **平台**：只在 macOS arm64 运行；Windows/Linux 完全未认证。未与 Viva GUI/设置界面集成（`proto-mcp` 为独立 CLI 入口）；`viva.toml` 仍只打包 `cmd/kart`，未改变打包入口。
- **长期运行**：未做 8 小时浸泡或大量会话的 FD/内存曲线；goroutine 检查为测试内轮询基线+1。

## 对票面验收项的对应

- [x] **服务只绑定回环地址，使用官方 Go SDK，可被 MCP 客户端或测试客户端发现并调用至少一个工具。**
  【已验证】`net.Listen("tcp4","127.0.0.1:…")` + 监听 IP 断言 + 非回环网卡不可达测试；`github.com/modelcontextprotocol/go-sdk v1.9.1` 真实客户端完成 initialize/tools list/tools call ping（`server_test.go`、`protocol_test.go`）；独立二进制 curl 冒烟通过（`smoke.txt`）。P1 的固定端口/设置界面重试/14 工具未做，见上。
- [x] **streamable HTTP 的请求、响应与错误路径可重复测试；服务停止后端口释放，不留下半开服务器。**
  【已验证】`http_test.go`、`protocol_test.go`、`lifecycle_test.go` 覆盖 401/204/405/400/404/415/413/431/403、SSE 初始化与工具响应、未知工具 `-32602`、删除会话后 404 与 SSE 结束；停机后端口重绑、旧 URL 不可达、goroutine 基线、会话归零、在途工具取消（`go-test-mcp.txt`）。重复执行：脚本可重复运行，测试 `-count=10` 的并发用例通过。
- [x] **记录 SDK 版本、协议行为、并发、超时与鉴权接入点；原型不暴露真实会话能力。**
  【已验证】本页“SDK 版本/协议行为/并发、超时、取消/鉴权接入点/停机/日志”各节与源码注释；仅注册 `ping`/`echo`，测试断言 P1 工具未注册且 `send_bytes` 返回 `-32602`。未认证项与环境限制见上。

## 遗留问题与建议

1. P1 实现时决定是否继续使用 legacy stateful streamable HTTP（与旧 SDK 行为兼容、支持 GET SSE/DELETE 与 `Mcp-Session-Id`），还是切到 SDK v1.9.1 的新协议 stateless 模式。前者已经在本原型验证可用，但裸 TCP 断开不会取消工具，需要额外处理；后者需要重新验证会话/GET/DELETE 语义及职责边界（旧实现的行为金标是 stateful + session id）。
2. SDK v1.9.1 的 `StreamableHTTPHandler` 没有导出的关闭 API；`closeAll` 仅供测试。当前用公开 `Server.Sessions()` + `ServerSession.Close()` 实现停机，若 SDK 后续变更会话生命周期，需要复测 `TestShutdownWithInFlightToolAndConnectedClient` 与 goroutine 基线测试。
3. 停机时关闭 `StateNew` 连接是针对 SDK 客户端关闭阶段多拨一条连接、`http.Server.Shutdown` 5 秒宽限这一实测现象的规避；升级 SDK 或 Go 后应重跑并发/停机用例确认仍成立（若不再需要，可简化 `closeNewConns`）。
4. `cmd/proto-mcp` 仅为 M0 原型入口，不应作为 P1 交付形态；P1 由应用装配 MCP 模块（规格要求 MCP 服务与应用生命周期/设置集成，独立 goroutine，不提前暴露端口）。
