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

## 打包（ticket 07）

```sh
./scripts/package-macos.sh            # macOS arm64 DMG（需 macOS arm64 + Xcode CLT）
./scripts/package-linux.sh            # Ubuntu amd64 deb（macOS/Linux 均可交叉构建）
./scripts/package-windows.sh          # Windows x64 NSIS（需 Linux/Windows + makensis；Apple Silicon 上会拒绝）
./scripts/verify-macos-gatekeeper.sh  # 记录 codesign/spctl 结果与隔离副本的 open 行为（交互「仍要打开」不脚本伪造）
./scripts/measure-package.sh          # 从 DMG 复制 KART.app 后测冷/热启动→窗口在屏、空闲足迹、CPU、窗口尺寸
./scripts/test-packaging.sh           # 元数据断言 + 打包助手自测（macOS 上含 ad-hoc 签名自测；快速，不构建包）
```

- 产物默认写到 `build/packages/`，manifest/日志/哈希写到 `build/packages/evidence/`；
  `KART_PACKAGE_OUT`、`KART_PACKAGE_EVIDENCE` 可改位置。安装包本体不入库，构建命令、体积与
  SHA-256 存证见 [`docs/m0/ticket-07-platform-packaging.md`](../docs/m0/ticket-07-platform-packaging.md)。
- `viva.toml` 含三平台共享的应用标识、版本、图标（根目录 `build/icon.png`）、macOS 最低版本
  `12.0`、Windows 发布者与 per-user 安装范围、Linux 维护者/分类/依赖（含 `zenity | kdialog`），
  由 `internal/app/packaging_test.go` 固定。
- `viva package` 不把许可证放进 macOS/Linux 包（`--file` 只支持 Windows）。脚本先用
  `packaging.py collect-notices` 从实际二进制（`go version -m`）生成 `THIRD_PARTY_NOTICES.md`，
  再把 `LICENSE` 与声明注入 `.app/Contents/Resources` 或 `.deb` 的 `/usr/share/doc/kart/`（含
  `copyright`）；DMG 用 `hdiutil` 从注入后的 bundle 生成，`.deb` 用 `packaging.py inject-deb`
  重写 ar 归档并更新 `Installed-Size` 与 `md5sums`。
- macOS DMG 在注入 LICENSE/声明之后、生成 DMG 之前用 `codesign --force --timestamp=none
  --options runtime --sign -` 对最终 `.app` 做 **ad-hoc 重签**（`package_sign_adhoc_app`，仅本机
  有效；不是开发者证书签名、不公证）。隔离后的首次打开走系统标准「无法验证 → 仍要打开」路径
  （先点弹窗的「完成」，再到「系统设置 → 隐私与安全性 → 安全性」点「仍要打开」）；`spctl` 仍会
  拒绝，需要用户手动放行。Windows/Linux 产物仍未签名、不公证，Windows 会显示 SmartScreen 警告。
  不要把 `vivahead` 放进 `viva.toml`；也不要在 Apple Silicon 上用 Homebrew `makensis` 出 Windows 包。
- `cmd/probe-linux-deps`（仅 `linux` build tag，不进入发布二进制）用于在 Ubuntu 上手工核对
  portal / zenity / kdialog / notify-send 的有无：`go run ./cmd/probe-linux-deps -what open`、
  `-what save`、`-what dir`、`-what notify`。预期行为与测试矩阵见 ticket 07 文档（本机未认证）。

## 目录与后续约定

```
cmd/kart/            入口（main.go）与仅 vivahead 构建的 vivahead.go
cmd/probe-linux-deps/ Linux 文件对话框/通知依赖手工探针（//go:build linux）
internal/app/        唯一窗口配置入口 NewConfig(shell)；测试共用同一配置
internal/ui/         Shell 页面（可访问名、发送、切换主题/字体）与 gfx.Theme 适配
internal/theme/      5 套 KART 主题 token 与终端 16 色（纯数据，不导入 Viva）
e2e/                 构建并驱动 vivahead 二进制，校验协议回复与 PNG
testdata/headless/   可重放的协议脚本（@OUT@ 为截图目录占位符）
scripts/             验证、测量、窗口检查、打包（package-*.sh、packaging.py、measure-package.*）脚本
```

- 新页面/控件的无头测试放在 `internal/app`（或使用该页面的包）的 `*_test.go`，通过
  `headless.Open(app.NewConfig(...))` 加载真实页面，以可访问名称查找控件。
- 需要截图、`Image()`、录制的测试放 `//go:build vivahead` 文件；普通 `go test ./...` 不依赖离屏渲染器。
- 主题 token 只加到 `internal/theme`，到 Viva 的映射只加到 `internal/ui/theme.go`；不要直接把
  颜色散落到页面里。
- 界面字体是 Viva 的进程级设置：测试或嵌入运行结束时要恢复系统默认（`Shell.Close()` 已做）。
- 事件驱动输出目录为 `native/build/`；不要提交构建产物与本地截图缓存，长期保留的验证记录放
  `docs/m0/`。
- 已知限制（真实系统 IME 未认证等）与人工验证步骤见
  [`docs/m0/ticket-01-viva-shell.md`](../docs/m0/ticket-01-viva-shell.md)，不要在后续实现中把它们
  当作已通过。Linux 原生文本框 issue #75 已由上游在 v0.2.2 修复（v0.7.3 含拖动选择、剪贴板
  快捷键与裁剪）；上游只验证过 X11/KDE，Wayland 与 GTK shell 仍未认证，见 ticket 07 文档。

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
