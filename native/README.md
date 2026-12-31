# KART 原生版（Go + Viva）

`native/` 是 KART Go+Viva 重写的独立 Go 模块（`github.com/kali20177/kart/native`），精确锁定
`github.com/vivaui/viva v0.7.3`。当前内容为 ticket 01 的 M0 外壳：原生窗口、可访问文本输入与按钮、
5 套 KART 主题、界面字体切换、IME 无头通路与 `vivahead` 行协议测试骨架。旧 Electron/Vue 代码
（仓库根的 `src/` 等）只是行为金标，不在此模块内修改。

验证结果、测量数据、实物证据与未认证项见
[`docs/m0/ticket-01-viva-shell.md`](../docs/m0/ticket-01-viva-shell.md)。

## 环境

- Go 1.26+（实测 Go 1.27.5 darwin/arm64）
- macOS 需要 cgo 与 Xcode Command Line Tools（`CGO_ENABLED=0` 无法构建 macOS 窗口）
- 依赖由 `go.mod`/`go.sum` 锁定；本机 `GOPROXY=https://goproxy.cn`
- Windows/Linux 尚未在本模块认证

## 常用命令（都在 `native/` 下执行）

```sh
go test ./... -count=1                   # 无头查询/点击/输入/IME 测试（22 个，无需 vivahead 标签）
go test -tags vivahead ./... -count=1    # 额外包含离屏像素/截图测试（24 个；macOS 截图必须带此标签）
VIVA_SOFTWARE_RENDERING=1 go test -tags vivahead ./... -count=1   # CPU 离屏
go vet ./... && go tool viva vet ./...   # go vet 与 Viva 页面检查

go tool viva build                       # 发布构建 → build/kart（6.62 MiB，stripped）
./build/kart                             # 启动真实窗口
VIVA_SOFTWARE_RENDERING=1 ./build/kart   # 强制 CPU 光栅回退启动

./scripts/verify-headless.sh             # 一键：gofmt、测试、vet、vivahead 行协议（默认 + CPU）
./scripts/measure.sh                     # 发布构建 + 真实窗口冷启动/物理足迹/空闲 CPU（5 次/模式）
./scripts/check-window.sh                # 约 2 秒真实窗口，确认 WindowServer 上有在屏 layer 0 窗口
```

脚本与验证输出写到 `build/verification/`（已由 `.gitignore` 忽略）；可用 `KART_ARTIFACT_DIR` 改位置。
`verify-headless.sh` 需要本机可用的 `go`、`gofmt` 与 cgo 工具链；`measure.sh`/`check-window.sh`
需要 macOS 的 `footprint`/`vmmap` 或 `swift`。

### 手工重放 vivahead 行协议

```sh
go build -tags vivahead -o build/kart-vivahead ./cmd/kart
OUT="$PWD/build/verification"; mkdir -p "$OUT" "$PWD/build/home"
sed "s|@OUT@|$OUT|g" testdata/headless/full-protocol.txt \
  | HOME="$PWD/build/home" VIVA_HEADLESS=1 ./build/kart-vivahead
# CPU 光栅 + 缩放 1（720×560 PNG）
sed "s|@OUT@|$OUT|g" testdata/headless/cpu-raster.txt \
  | HOME="$PWD/build/home" VIVA_HEADLESS=1 VIVA_SOFTWARE_RENDERING=1 VIVA_HEADLESS_SCALE=1 ./build/kart-vivahead
```

行协议每条请求以单独一行 `ok ...` 或 `error ...` 结束；默认截图倍率为 2（720×560 窗口得到
1440×1120 PNG）。`-tags vivahead` 构建才导入 `headless/auto`，**不要**把 `vivahead` 写进
`viva.toml [build] tags`，否则发布产物也带行协议入口。

## 目录与后续约定

```
cmd/kart/            入口（main.go）与仅 vivahead 构建的 vivahead.go
internal/app/        唯一窗口配置入口 NewConfig(shell)；测试共用同一配置
internal/ui/         Shell 页面（可访问名、发送、切换主题/字体）与 gfx.Theme 适配
internal/theme/      5 套 KART 主题 token 与终端 16 色（纯数据，不导入 Viva）
e2e/                 构建并驱动 vivahead 二进制，校验协议回复与 PNG
testdata/headless/   可重放的协议脚本（@OUT@ 为截图目录占位符）
scripts/             验证、测量、窗口检查脚本
```

- 新页面/控件的无头测试放在 `internal/app`（或使用该页面的包）的 `*_test.go`，通过
  `headless.Open(app.NewConfig(...))` 加载真实页面，以可访问名称查找控件。
- 需要截图、`Image()`、录制的测试放 `//go:build vivahead` 文件；普通 `go test ./...` 不依赖离屏渲染器。
- 主题 token 只加到 `internal/theme`，到 Viva 的映射只加到 `internal/ui/theme.go`；不要直接把
  颜色散落到页面里。
- 界面字体是 Viva 的进程级设置：测试或嵌入运行结束时要恢复系统默认（`Shell.Close()` 已做）。
- 事件驱动输出目录为 `native/build/`；不要提交构建产物与本地截图缓存，长期保留的验证记录放
  `docs/m0/`。
- 已知限制（真实系统 IME 未认证、Linux 原生文本框 issue #75 等）与人工验证步骤见
  [`docs/m0/ticket-01-viva-shell.md`](../docs/m0/ticket-01-viva-shell.md)，不要在后续实现中把它们
  当作已通过。

## 串口原型（ticket 05）

`internal/serial` 是串口传输边界：带 `context` 的 `Read`/`Write`、`io` 泵与可取消写、`go.bug.st/serial` v1.7.1
后端（枚举/占用快照、参数、流控、DTR/RTS、250 ms Break）、结构化错误分类、进程内重复打开拒绝与可注入
时钟/连接器的自动重连状态机。结果、实测数据与未认证项见
[`docs/m0/ticket-05-serial-reconnect.md`](../docs/m0/ticket-05-serial-reconnect.md)。

```sh
go test ./internal/serial -count=1
go test -race ./internal/serial -count=1
go build -o build/proto-serial ./cmd/proto-serial
./build/proto-serial list
./build/proto-serial vpty                          # 自包含虚拟 PTY 往返/断开/重连测量
./build/proto-serial matrix /dev/cu.usbserial-2430 # 真实硬件参数矩阵（有设备时）
./scripts/verify-serial.sh                         # 全量验证并归档到 build/verification/ticket-05
```
