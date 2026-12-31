# Ticket 08 结果：[M0] Go/No-Go 门槛冻结

- 汇总日期：2026-12-31
- 被测集成提交：`go-viva-integration` @ `bf6362c`（01–07 全部合入）；本工作树分支 `go-viva-t08`，只新增本文件与 `artifacts/ticket-08/`，不改应用代码
- 环境：Mac14,3（Apple M2，arm64）、macOS 27.3.1（26C91）、Go 1.27.5 darwin/arm64、Viva v0.7.3
- 范围：汇总 01–07 的产物、测量与结论；冻结门槛；给出是否进入 P0 的明确判定。未开始任何 P0 实现。

状态标记沿用既有票文档：**【已验证】**本机真实编译/运行并看到结果；**【未认证】**本机未在真实系统/对应平台执行；**【失败】**已复现的功能失败；**【缺口/未测】**M0 要求的证据尚未产生。

> **历史与复判**：本文件保留 2026-12-31 上午原判定（No-Go）及其平台表、冻结门槛表、逐票汇总和同日补记，作为判定沿革。**最新复判见文末「复判（2026-12-31 夜间，被测提交 57fc510）」；凡与本文件前文冲突处，以文末复判为准。**

## 原判定（2026-12-31 上午）：**No-Go（M0 尚未通过；暂缓进入 P0，待补齐验证后复判）**

**依据：**

1. **已验证平台（macOS arm64）上的原型与自动化证据全部通过，未发现“已验证关键能力失败”。** 01–07 的 `go test ./...`、`go test -race ./...`、`go vet`、`go tool viva vet` 在集成尖端 `bf6362c` 通过；Viva 外壳/主题/CPU 光栅、平铺容器、cvt 终端 + 真实 vim/nano、200k 点波形、串口状态机 + 虚拟串口重连、MCP 最小服务、macOS DMG 打包与启动性能基线都有可复核产物。
2. **但 M0 票面要求的关键真机/真实系统验证尚未执行，不能把未认证写成通过。** 已验证平台自身仍有：真实系统中文 IME（ticket 01/03）、真实系统剪贴板与鼠标粘贴（ticket 03）、真实窗口交互与 60Hz/GPU 呈现（ticket 02/03/04）、真实 CH340 对端电气观测与物理拔线重连（ticket 05）、交互式 Gatekeeper 首次放行与 macOS 12 真机（ticket 07）未认证；Windows 10/11（NSIS 未构建、未安装运行）与 Ubuntu 22.04/24.04/26.04（deb 已交叉构建、未安装运行，X11/Wayland 未验证）整平台未认证。
3. **性能门禁尚未全部冻结/验证。** 旧版基线只取得 macOS 安装包体积（旧 DMG 104,306,515 B，新 DMG 较其降低 96.29%），**旧版冷/热启动与空闲内存未取得**；1 MiB/s 串口持续 10 分钟、5000 条消息的峰值与交互、8 小时浸泡均未测；5000 条消息负载峰值未记录，因此“加载 5000 条消息、200k 波形、5000 行终端后的峰值冻结为最终门禁”只完成了 200k 波形与 5000 行终端的部分记录。M0 未满足。

**判定边界（与规格/Ticket 08 对齐）：**

- 规格规定“M0 通过后进入 P0”“M0 通过后才允许开始任何 P0 功能工作”。当前结论是 **No-Go，不启动 P0**。
- 规格同时规定“M0 任一项关键能力失败，项目停止，不进入 P0，也不改换第二个原生框架重试”。当前没有已复现的已验证平台关键能力失败，**因此不立即触发停止项目条款**；本记录是“证据未齐、暂缓”，不是“关键能力失败”。若补齐验证后确认任一已验证平台的关键能力失败，则按规格停止项目并维持 No-Go；若补齐且无关键能力失败，复判为 Go 后才能进入 P0。
- 规格的“已验证平台上的阶段推进不受已验证平台之外未认证项影响”不能解除本判定：这里阻塞的还包括**已验证的 macOS 平台自身尚未执行的 M0 验证项**与未冻结的性能门禁，不只是 Windows/Linux 的跨平台项。
- **未认证平台不得发布**；已验证平台也不得把未认证项写成通过。

## 平台认证状态（原判定，2026-12-31 上午；复判见文末）

| 平台 | 构建/安装产物 | 实际执行情况 | 状态 | 是否可发布 |
| --- | --- | --- | --- | --- |
| macOS 12+ arm64 | DMG 已产出并校验：3,867,722 B；bundle 7,996,140 B；可执行 7,750,386 B | 在本机 macOS 27.3.1 挂载、复制到含空格与中文的路径、启动冒烟（默认 Metal 与 CPU 光栅）通过；性能基线已测；macOS 12 真机未测；交互式 Gatekeeper 首次放行未测；真实系统 IME/剪贴板未认证 | **部分已验证**（原型/打包/空载性能）；M0 仍有关键项未认证 | **否**（M0 未通过；未认证项补齐前不得发布） |
| macOS 12 | 与上同一构建（`LSMinimumSystemVersion=12.0`） | 未在 macOS 12 真机启动；构建有 Go 标准库对象按 13.0 构建、链接目标 12.0 的已知 ld 警告 | **未认证** | 否 |
| Windows 10/11 x64 | **NSIS 未构建**；仅交叉编译 exe 8,059,392 B，PE32+、x64、GUI 子系统版本 10.0 | 未安装、未启动；SmartScreen/CPU 光栅/串口/对话框均未测；本机无 `makensis`，且 Viva 文档明确 Apple Silicon 上 Homebrew 版会崩溃 | **未认证** | 否 |
| Ubuntu 22.04 / 24.04 / 26.04 amd64 | `kart_0.1.0_amd64.deb` 3,805,544 B，在 macOS 交叉构建并校验 ar/control/Installed-Size/md5sums/文件清单；未用 `dpkg-deb` 实跑（本机没有） | 未在任一 Ubuntu 安装或启动；X11、Wayland、GTK shell、IME、文件对话框、通知、卸载均未测 | **未认证**（仅构建与结构已验证） | 否 |

## 01–07 逐票汇总

### Ticket 01：Viva 外壳、主题、IME 与测试骨架

- **产物**：`native/` Go 模块（Viva v0.7.3 精确锁定）、`cmd/kart` 原生窗口、5 套主题与字体切换、CPU 光栅回退、headless 驱动与 `vivahead` 行协议、`verify-headless.sh` / `measure.sh`。
- **测量**：`go test ./...` 22 用例通过，`-tags vivahead` 24 用例通过，CPU 光栅同样通过；窗口逻辑尺寸 720×560，`go tool viva build` 产物 6,940,066 B；`measure.sh` 5 次：启动→首次 Paint 外部中位 12.29 ms（默认）/10.81 ms（CPU），内部 5.007/3.174 ms（首样本 262.30 ms 冷盘离群保留）；footprint 27/26 MB（peak 31/26 MB），`ps` RSS 86.4/86.5 MB，空闲 CPU 0.0%；`check-window.sh` 见在屏 layer 0 窗口。详见 [measure.md](artifacts/ticket-01/measure.md)、[measure.json](artifacts/ticket-01/measure.json)。
- **结论**：**【已验证】**macOS arm64 的 Viva 原生窗口不依赖 WebView、5 套主题/字体切换（离屏像素）、CPU 光栅可用、可访问性树、无头/vivahead 通路；**【未认证】**真实系统中文/日文 IME 的候选窗、下划线、Esc 取消、组合按键消费、焦点切换行为：验证时 macOS 会话锁屏（`CGSSessionScreenIsLocked=1`），无法把 KART 变为前台/键盘焦点，未用无头结果替代真机，见 [ticket-01-ime-verification.md](ticket-01-ime-verification.md) 与 [attempts.log](artifacts/ticket-01/ime/attempts.log)；**【缺口】**Windows/Linux 未测；首次 Paint 不等于窗口在屏时间；未做 8 小时浸泡、未加载 5000 消息/200k 波形/5000 行终端、ticket 01 本身未做 `-race`（ticket 08 已在集成尖端补跑全仓 `-race` 通过）。
- **证据**：[ticket-01-viva-shell.md](ticket-01-viva-shell.md)、[ticket-01-ime-verification.md](ticket-01-ime-verification.md)、[artifacts/ticket-01/](artifacts/ticket-01/)。

### Ticket 02：轻量平铺容器原型

- **产物**：纯逻辑 `internal/tiling`（递归二分、比例、最小尺寸、关闭/重开、JSON 原子持久化、损坏回退、基准）+ Viva 页面 `internal/tilingui`（分割线拖动/键盘、焦点、Modal）+ `cmd/proto-tiling`；未使用 Viva Dock 嵌套。
- **测量**：无标签 63 条、`-tags vivahead` 66 条 `--- PASS`；`go test -race ./internal/tiling/` 通过（纯模型）；纯几何 209.5–218.2 ns/op、拖动步 280.7–314.0 ns/op；无头驱动每次拖动 Move+Paint 平均 34–44 µs，p50 31–38 µs，p95 36–103 µs，最大 47–374 µs（CPU 侧）；真实窗口 `check-window.sh` 见在屏 layer 0 窗口（864×606 外框）；9 张 e2e PNG + 7 张离屏大图。详见 [bench-layout.txt](artifacts/ticket-02/bench-layout.txt)、[drag-move.txt](artifacts/ticket-02/drag-move.txt)。
- **结论**：**【已验证】**三块递归二分、拖动/最小尺寸钳制、关闭保留数据并重开回槽位、全关空态、单文件布局持久化与两进程恢复、焦点/活动块、Modal 焦点陷阱与 Esc/按钮归还；**【未认证】**真实窗口鼠标拖动/键盘/焦点与真实 GPU 帧节奏（只测 headless CPU 侧）、Modal 背景遮罩点击、Windows/Linux、高 DPI；**【缺口】**未做 `kill -9` 半文件注入；原型业务数据是内存计数、不跨进程恢复。无功能失败。
- **证据**：[ticket-02-tiling-container.md](ticket-02-tiling-container.md)、[artifacts/ticket-02/](artifacts/ticket-02/)。

### Ticket 03：cvt 终端、PTY 与真实 vim 原型

- **产物**：`internal/terminal`（`charm.land/cvt` v1.1.0 + `go-pty` v0.2.3 适配、PTY、键盘/粘贴/响应泵）、`internal/ui/terminalview.go`（Viva Canvas 网格、SGR/256/真彩、宽字符、选区、IME 预编辑、剪贴板）、`internal/proto` 与 `cmd/proto-terminal`。
- **测量**：`go test ./...` 全部通过，`go test -race ./internal/terminal ./internal/proto` 通过；真实 `/bin/sh` PTY 输入输出、退出码 7、resize（`stty size` 6 20→11 37）；真实 vim 9.1 与 `/usr/bin/nano`（实际为 UW PICO 5.09）进出 alt-screen 并恢复主屏；`-tags vivahead` 像素快照与 e2e：paint-only p50 258.6 µs、p95 602 µs、max 905 µs，feed+frame p50 497 µs、p95 913 µs、max 1.112 ms；5000 行彩色中文 scrollback 堆增量 20,311,872 B（约 19.37 MiB），测试期 GCs=61、TotalAlloc≈357 MB；真实窗口 footprint 空闲 33 MB（peak 36）、5010 行后 57 MB（peak 66），`ps` RSS 86.3 / 115 MiB、CPU 0.0%。详见 [metrics.txt](artifacts/ticket-03/metrics.txt)、[verify-terminal.log](artifacts/ticket-03/verify-terminal.log)、[ime-raw.txt](artifacts/ticket-03/ime-raw.txt)。
- **结论**：**【已验证】**macOS arm64 的 PTY/真实 shell、vim/nano alt-screen、解码/SGR/宽字符/中文/emoji、选区、无头 IME 组合不泄漏（组合中 backspace/left/right/enter/esc 不进 PTY，提交后 raw 文件精确为 `你好日本語`）、剪贴板走 Viva 接口（headless 私有剪贴板）；**【未认证】**真实系统 IME（候选窗/组合下划线/真实按键拦截）、真实系统剪贴板与鼠标右键粘贴、Windows PowerShell/ConPTY、Linux 终端与剪贴板/IME、真实 GUI 窗口逐项操作；GNU nano 未安装；真实可见帧时间未测；**【失败/已记录缺陷】**cvt v1.1.0 在滚动区顶边不为 1 时，IL/DL 会把光标向下移动顶边行数（`TestKnownCvtILDLMarginCursorDefect` 可复现；行内容正确，光标 Y 错），本票未修复、未换内核；进入 P0 前必须决定上游修复/重锁版本或适配层补丁并补回归；**【缺口】**OSC 52、鼠标上报、Kitty/KeyReleases、同步输出重绘定时器、光标闪烁、图形/超链接、终端网格无障碍/键盘移出焦点未接线或未测；单次 footprint 采样、未做 8 小时/1 MiB/s 压测。
- **证据**：[ticket-03-terminal-pty-vim.md](ticket-03-terminal-pty-vim.md)、[artifacts/ticket-03/](artifacts/ticket-03/)、[artifacts/ticket-03/ime-raw.txt](artifacts/ticket-03/ime-raw.txt)。

### Ticket 04：波形时钟、20 万点缓冲与绘制原型

- **产物**：纯数据面 `internal/waveform`（串口合成线缆时钟/到达时钟、文本解析、每通道 200000 点列式环形缓冲、min/max 包络、视图状态机）+ `internal/waveformui`（Viva Canvas 多通道、游标、暂停/恢复、缩放/拖拽、通道显隐、空态/错误态）+ `cmd/proto-waveform`；旧 TS 时钟/解析金标已逐条移植。
- **测量**：`go test ./...` 全通过；`go test -race ./internal/waveform ./internal/waveformui` 通过（perf 预算测试以 `!race` 排除计时）；200k×3 通道缓冲 `MemoryBytes=6,400,000 B`（6.10 MiB）；追加 250k 点约 6 ms，`Dropped=50010`，`Dropped==Total−Len`；200k×3 全窗包络 2.31 ms/次、0 alloc，5000 点窗口 58.2 µs/次；`drawChart` 960×528 默认 5000 点窗口 1.04 ms/帧、10 alloc/帧、72 B/帧，整环 200k 全窗 3.60 ms/帧；整页 `app.Driver.Paint` 200k 环默认窗口 p95 1.63 ms（max 1.66），全环 p95 4.92 ms（max 5.01），96 B/帧、11 alloc/帧；解析 `BenchmarkIngestWireBatch100Lines2ch` 16.4 µs/op、67.15 MB/s；9 张离屏像素快照 + 3 张 vivahead 手工重放 PNG。详见 [measure-waveform.txt](artifacts/ticket-04/measure-waveform.txt)、[measure-waveformui.txt](artifacts/ticket-04/measure-waveformui.txt)、[bench-waveform.txt](artifacts/ticket-04/bench-waveform.txt)、[bench-waveformui.txt](artifacts/ticket-04/bench-waveformui.txt)。
- **结论**：**【已验证】**macOS arm64 CPU 侧的时钟/解析金标、200k 有界缓冲、包络与暴力对照（含孤立尖峰保留）、视图/暂停/缩放/显隐/空态、每帧小分配、headless/离屏像素；**【未认证】**真实窗口 60 Hz/GPU 呈现与真实鼠标/滚轮操作、真机串口突发与 1 秒空档、Windows/Linux、集成后真实会话运行时接线；**【缺口】**未做 8 小时浸泡；CSV 导出未实现（原型范围）；键盘 `+`/`-` 缩放未列入自动化验收。无功能失败。
- **证据**：[ticket-04-waveform-prototype.md](ticket-04-waveform-prototype.md)、[artifacts/ticket-04/](artifacts/ticket-04/)。

### Ticket 05：串口、信号与自动重连原型

- **产物**：`internal/serial`（`go.bug.st/serial` v1.7.1 后端、读写泵/串行写队列/可取消写、错误分类、DTR/RTS、250 ms Break、占用探针与进程内拒绝、可注入时钟/连接器的自动重连状态机）+ `cmd/proto-serial` + `verify-serial.sh`。
- **测量**：`internal/serial` 67 个顶层测试通过，`go test -race ./internal/serial` 通过，全仓 `go test ./...` 通过；真实 PTY 参数矩阵（115200/230400/115200 7E2/5O1/6N2、硬件流控 termios 读回）双向字节一致；真实 CH340：12 项参数打开通过，mark/space、1.5 停止位被库拒绝并归类 `invalid-config`，硬件流控因 macOS CH340 不保留 `CRTSCTS` 返回 `unsupported`；115200/921600 写入 17 字节成功；Break 实测 252.864 ms（多次 251.735–253.66 ms）；真实 CH340 枚举 11–12 ms、另一进程占用探测 3–6 ms；虚拟 PTY 挂断检测 12 µs（另一次 2.535 ms，约 0–3 ms），首次重试 2.001–2.002 s（端口缺失），第二次 4.002 s 恢复，总恢复 4.002 s；PTY `SetDTR` 返回 `unsupported`（macOS 限制）。详见 [vpty.log](artifacts/ticket-05/vpty.log)、[matrix.log](artifacts/ticket-05/matrix.log)、[break.log](artifacts/ticket-05/break.log)、[signals.log](artifacts/ticket-05/signals.log)、[go-test-serial-race.log](artifacts/ticket-05/go-test-serial-race.log)。
- **结论**：**【已验证】**macOS arm64 的 PTY 与真实 CH340 打开/配置/写入、错误分类与占用快照、DTR/RTS/Break 命令面、250 ms 脉冲自动释放、假时钟状态机全转换、真实 PTY 掉线→2 s 节奏重试→恢复、重连后重放 DTR/RTS 且不重放 Break；**【未认证】**真实 CH340 的 TX/RX 字节一致（无回环/对端，只验证写入成功与读取超时）、DTR/RTS/Break 对端电气观测（无示波器/回环/第二串口）、真实物理拔线→重新枚举→重连时延与运行时错误分类、macOS CH340 硬件流控（驱动不支持）、Windows/Linux 运行（仅交叉编译；Windows 可取消非阻塞写未实现）；**【缺口】**DTR/RTS 初值语义（旧库默认 true/true vs 新实现打开时不动线）已记录；极端卡死驱动可能留下探针 goroutine。无已复现功能失败。
- **证据**：[ticket-05-serial-reconnect.md](ticket-05-serial-reconnect.md)、[artifacts/ticket-05/](artifacts/ticket-05/)。

### Ticket 06：MCP 最小服务原型

- **产物**：`internal/mcp`（官方 Go SDK v1.9.1 streamable HTTP、仅 `127.0.0.1`、Bearer 鉴权、`/mcp` 路由、`ping`/`echo` 原型工具、请求/工具日志与 token 脱敏、超时/取消/停机/连接清理）+ `cmd/proto-mcp` + `verify-proto-mcp.sh`。
- **测量**：`go test ./internal/mcp` 20 个测试通过，`-race` 通过；真实 `curl` 冒烟与 SDK 客户端：initialize 协商 `2025-11-25`，`notifications/initialized` 202，`tools/list` 仅 `ping`/`echo`，`ping` 返回 `pong`，未知工具 `send_bytes` 返回 JSON-RPC `-32602`；未授权 OPTIONS/GET/POST/DELETE 均 401，已授权 OPTIONS 204、PUT 405、未知路径 404、跨源 403、超限体 413、慢头 152 ms 被关；3 会话×12 并发调用通过；工具 deadline 150 ms 返回 `isError` 且会话仍可 `ping`；SDK 客户端取消生效；停机后端口可重绑、旧 URL 不可达、goroutine 回基线+1、ActiveSessions 归零；原始 TCP 断开不取消在途工具（known limitation）。详见 [smoke.txt](artifacts/ticket-06/smoke.txt)、[go-test-mcp.txt](artifacts/ticket-06/go-test-mcp.txt)、[go-test-race-mcp.txt](artifacts/ticket-06/go-test-race-mcp.txt)。
- **结论**：**【已验证】**macOS arm64 的回环绑定、官方 SDK 发现/调用、streamable HTTP 请求/错误/会话/停机路径、鉴权与日志脱敏、并发与超时基础；**【未认证】**真实外部 MCP 客户端（Claude Desktop/Codex 等）、Windows/Linux、平台集成、常量时间属性计时测量（实现用 `subtle.ConstantTimeCompare`，未做侧信道测量）、8 小时/大量会话 FD 曲线；**【未做/缺口】**P1 的 14 个工具、模式门控、`confirmConnect`、token 轮换失效旧连接、并发上限/速率限制、大请求/慢连接安全完整测量、`get_dashboard`（P2）；本票原型不暴露真实会话能力，不得当作 P1 交付。
- **证据**：[ticket-06-mcp-minimal.md](ticket-06-mcp-minimal.md)、[artifacts/ticket-06/](artifacts/ticket-06/)。

### Ticket 07：三平台未签名打包、Linux 依赖与性能预检

- **产物**：`viva.toml` 三平台元数据与图标/声明；`package-macos.sh`（DMG + 声明注入 + 挂载校验 + 冒烟）、`package-linux.sh`（交叉构建 deb + 结构校验）、`package-windows.sh`（本机因无 `makensis`/Apple Silicon 限制拒绝）、`packaging.py`、`probe-linux-deps`、`verify-macos-gatekeeper.sh`、`measure-package.sh/.py`、CI 矩阵草案（未运行）。
- **测量**：macOS DMG 3,867,722 B（SHA-256 `807f1f27…`）、bundle 7,996,140 B、可执行 7,750,386 B；DMG 挂载后复制到含空格/中文路径，默认与 CPU 光栅启动均见在屏 layer 0 窗口（720×592 外框）；打包产物性能：冷启动→在屏窗口中位 **364.82 ms**（359.49–423.73，n=3），热启动 **197.32 ms**（187.48–208.26，n=9），首次 Paint 内部 3.877/2.795 ms，物理足迹 28 MB（peak 31 MB），`ps` RSS 87.7/87.6 MB，空闲 CPU 0.0%；Linux deb 3,805,544 B，ar 顺序/control/Installed-Size 8953/md5sums/文件清单/许可证校验通过，`usr/bin/kart` 9,048,291 B，ELF x86-64，动态依赖 libdl/libpthread/libc；Windows 交叉编译 exe 8,059,392 B，PE32+ x86-64、GUI 子系统版本 10.0；**NSIS 未构建**；macOS `codesign --verify` 失败（ad-hoc/linker-signed，`Info.plist=not bound`），`spctl` 拒绝 DMG；合成隔离副本经 `open -n` 仍启动（AppTranslocation），**不等于首次放行流程已验证**。详见 [macos-manifest.json](artifacts/ticket-07/macos-manifest.json)、[linux-manifest.json](artifacts/ticket-07/linux-manifest.json)、[measure-package.json](artifacts/ticket-07/measure-package.json)、[macos-gatekeeper-plain-open.txt](artifacts/ticket-07/macos-gatekeeper-plain-open.txt)、[macos-gatekeeper-quarantined-open.txt](artifacts/ticket-07/macos-gatekeeper-quarantined-open.txt)、[windows-precheck.txt](artifacts/ticket-07/windows-precheck.txt)、[windows-pe.txt](artifacts/ticket-07/windows-pe.txt)。
- **结论**：**【已验证】**macOS arm64 DMG 构建/挂载/含空格中文路径启动/CPU 光栅/空载性能；Linux deb 交叉构建与结构校验；Windows exe 交叉编译与 PE 头；Viva v0.7.3 Linux 文本选择/剪贴板（上游 issue #75）已在 v0.2.2 修复并包含，源码核对无需预自绘替换；Linux 文件对话框源码顺序为 portal→zenity→kdialog，通知先通知服务再 notify-send，`[linux] depends` 已加 `zenity | kdialog`；**【未认证】**Linux/Windows 整平台运行与安装、Windows NSIS（本机未构建）、SmartScreen、macOS 12 真机、交互式 Gatekeeper 首次放行、最小 Linux 环境的对话框/通知矩阵与目标 Ubuntu 上 X11/Wayland/GTK shell 的文本输入/IME/中键 PRIMARY、macOS 最小窗口 OS 级约束、CI 草案未在 GitHub Actions 运行；**【缺口】**旧版启动/内存基线未测（ticket 08 尝试后仍未取得，见下）；Windows/Linux 无旧版安装包可作体积基线；Linux/Windows 旧版对比未评估。
- **证据**：[ticket-07-platform-packaging.md](ticket-07-platform-packaging.md)、[artifacts/ticket-07/](artifacts/ticket-07/)。

## 性能门槛冻结

以下门槛自本记录起冻结为 M0→P0 与发布门禁（带“临时/未校准”的项在补齐后更新本记录）。**门槛值来源分三类**：规格明确的绝对门槛、由规格要求“记录后冻结”的测量推导的门槛、以及本票为可执行化补充的测量协议；后者均逐项标注。

### 口径冲突：物理足迹 vs `ps` RSS

**采用 macOS 物理足迹 `footprint`（`Footprint`/`phys_footprint_peak`，`vmmap -summary` 的 `Physical footprint`/`peak` 交叉核对）作为“单会话空闲内存 ≤80 MiB”的判定口径；`ps -o rss=` 仅作对照，不用于判定。** 原因：

- `ps` RSS 包含共享库/共享只读页，会把多个进程/框架共享的干净页重复计入应用；新外壳物理足迹 28 MB 时 `ps` RSS 约 87.7 MB，终端空闲物理足迹 33 MB 时 `ps` RSS 约 86.3 MiB。用 RSS 会把实际 28–33 MB 内存的应用误判为超过 80 MiB 门禁；而且同一应用的不同进程组合会因共享页重复计数而不可比。
- 物理足迹反映进程实际占用的物理内存（含压缩/脏页），与规格“单会话空闲内存”目标一致。
- 两个数值都列出，避免把口径差异当挡箭牌：macOS 外壳空闲 `footprint` 27–28 MB / `ps` RSS ≈86–88 MB；终端空闲 `footprint` 33 MB / `ps` RSS ≈86.3 MiB；5010 行后 `footprint` 57 MB / `ps` RSS ≈115 MiB。
- 跨平台补测口径：Windows 用 Private Working Set（或等价排除共享页的私有工作集），Linux 用 `/proc/<pid>/smaps_rollup` 的 PSS，均同时记录 RSS 作对照；Windows/Linux 尚未实测，口径待首次认证时落证据。若平台工具只能取 RSS，须并列报告私有/共享拆分，不得只报 RSS 声称达标。

### 计时与其他口径

- **冷启动**：打包产物（DMG 中 `KART.app`）用 `ditto` 复制出全新副本，记录该副本**第一次**启动的 `Popen(Contents/MacOS/kart)` → CoreGraphics 首次列出该 pid 的**在屏 layer-0 窗口**（`window-ready.swift`，2 ms 轮询，含探针启动开销）的墙钟时间。没有清内核页缓存（无 root），不是“重启后第一次”。
- **热启动**：同一副本在冷启动之后再次启动（同一口径）。
- **首次 Paint**（ticket 01/07 的 `first-paint` 内部/外部）只作诊断，不作为启动门禁；它不是窗口在屏可见时间。
- **空闲 CPU**：冻结为启动后 3 s 起、以 1 s 间隔连续 3 次 `ps -o %cpu=` 每次 ≤1.0%（规格“接近 0%”的可执行化；显示精度 0.1%）。当前证据多为启动后 3 s 单次采样 0.0%，完整 3 次复验尚未执行（见门槛表）。
- **帧时间/卡顿**：最终验证必须在**真实打包窗口**（非 headless/离屏）上采集；p95 帧时间门槛取 60 Hz 帧预算 ≤16.6 ms（规格要求“记录 p95 帧时间”，此处将 60 Hz 预算冻结为上限）；单次界面卡顿 >100 ms 计为失败。无头 CPU 侧数据仅作 M0 预证据，不能替代真实呈现认证。
- **5000 条消息/200k 波形/5000 行终端的峰值**：规格要求在 M0 记录并冻结为最终门禁。M0 内只有波形与终端原型可测；**5000 条消息没有原型/测量，数值未冻结**（临时上限沿用单会话 ≤80 MiB 物理足迹），这是阻断项。
- **1 MiB/s 串口 10 分钟**：以应用接收路径实际收到 1 MiB/s（10 分钟共 600 MiB）为准；除明确声明并计数的策略性丢弃（如暂停模式主动丢弃）外丢失 0 字节；窗口线程单次阻塞 <16 ms（以 UI 心跳/帧间隔最大值判定）。可用虚拟串口/PTY 注入，但必须标注“虚拟/真机”；真机硬件能否达到 1 MiB/s 另行记录。当前未测。
- **8 小时浸泡**：冻结为连续 8 h + 多会话反复连接/断开/录制/下发；每 5 分钟采样物理足迹、GC 后 `HeapAlloc`、goroutine 数、FD 数；停载 60 s 后 goroutine 与 FD 回到基线 +5 以内；末 4 小时物理足迹/堆无单调增长且末值不超过首次稳定基线 +10%；pprof 堆 profile 可解释主要保留内存；记录 GC 次数、`TotalAlloc` 与 STW p50/p95/max，出现 >100 ms 界面卡顿即失败并需减少分配后复测。当前未测（ticket 03 的测试期 GCs=61、TotalAlloc≈357 MB 只是测试内记录，不是长稳曲线）。
- **`go test -race`**：每个里程碑 `go test -race ./... -count=1` 全部通过、0 race 报告；ticket 08 在集成尖端 `bf6362c` 已实测通过（见下）。

### 冻结门槛与当前证据总表（原判定，2026-12-31 上午；复判见文末）

| 编号 | 门槛（冻结值） | 当前实测（证据） | 状态 |
| --- | --- | --- | --- |
| G1 安装包体积 | 较旧版降低 ≥50% **且** <40 MiB（41,943,040 B）。旧版 macOS DMG 104,306,515 B → 50% 上限 52,153,257.5 B；两项取严 = 41,943,040 B | 新 macOS DMG 3,867,722 B（3.69 MiB），较旧版 **−96.29%**；旧版 ZIP 99,559,447 B（94.95 MiB）不对应新 ZIP（不发布）。Linux deb 3,805,544 B（3.63 MiB，仅交叉构建/结构校验）；Windows NSIS 未构建 | macOS **【已验证】达标**；Linux 体积达标但运行未认证；Windows **【缺口/未测】**；Windows/Linux 旧版基线缺失，50% 项**未校准** |
| G2 冷启动 | <1.5 s（Popen→在屏 layer-0 窗口；新副本首启，n≥3 取中位） | macOS 打包 DMG：**364.82 ms** 中位（359.49–423.73，n=3）；首次 Paint 内部 3.877 ms 仅诊断 | macOS **【已验证】达标**；Windows/Linux/macOS 12 **【未认证】**；旧版冷启动基线未取得，门槛为规格绝对值、**未按旧版校准** |
| G3 热启动 | <1 s（同一副本再次启动，n≥3 取中位） | macOS 打包 DMG：**197.32 ms** 中位（187.48–208.26，n=9）；首次 Paint 内部 2.795 ms 仅诊断 | macOS **【已验证】达标**；Windows/Linux/macOS 12 **【未认证】**；旧版热启动基线未取得、未按旧版校准 |
| G4 空闲 CPU | 启动 3 s 后连续 3 次（间隔 1 s）`ps -o %cpu=` 均 ≤1.0%（“接近 0%”的可执行化） | 启动约 3 s 后单次采样 **0.0%**（ticket 01 外壳、ticket 07 冷/热各 trial、ticket 03 终端）；未做 3 次/60 s 连续采样 | macOS **【已验证】单次采样达标**；完整冻结口径待复验；Windows/Linux **【未认证】** |
| G5 单会话空闲内存 | ≤80 MiB；macOS 用物理足迹（`footprint`/`phys_footprint_peak`，`vmmap` 交叉），Windows Private Working Set，Linux PSS；`ps` RSS 仅对照 | 外壳空闲物理足迹 **28 MB**（peak 31；n=3 冷/9 热），`ps` RSS 87.7/87.6 MB；ticket 01 外壳 27/26 MB（CPU）与 `ps` RSS 86.4/86.5 MB；终端空闲物理足迹 33 MB（peak 36）、5010 行后 57 MB（peak 66），`ps` RSS 86.3/115 MiB；CPU 0.0% | macOS **【已验证】达标**（空载外壳与终端单会话）；P0 完整会话（消息等组件集成后）**未测**；Windows/Linux **【未认证】**；旧版内存基线未取得 |
| G6 5000 条消息峰值 | 规格要求 M0 记录并冻结最终门禁；**数值未冻结（M0 未测）**；临时上限：单会话 ≤80 MiB 物理足迹，并记录 GC 后堆峰值 | **未测**（M0 没有消息列表/5000 条消息视图原型；5000 条消息的滚动/搜索/视图切换也未测） | **【缺口/未测】阻断 M0 完成** |
| G7 200k 波形点峰值与绘制 | 200k 点/通道、3 通道环形缓冲 ≤8 MiB；延迟页绘制 p95 ≤16.6 ms（含整环 200k 全窗最坏情形）；每帧大分配为 0（小对象 ≤256 B、≤20 allocs/帧） | 200k×3 缓冲 **6,400,000 B（6.10 MiB）**；整页 driver.Paint 默认 5000 点窗口 p95 **1.63 ms**（max 1.66）、整环 200k 全窗 p95 **4.92 ms**（max 5.01）；`drawChart` 1.04/3.60 ms；**96 B、11 allocs/帧**；全窗包络 2.31 ms、0 alloc；解析 16.4 µs/op | macOS headless CPU **【已验证】达标**（缓冲/延迟/分配）；真实窗口 60 Hz/GPU 呈现 **【未认证】**；P0 集成后整应用峰值未测；Windows/Linux **【未认证】** |
| G8 5000 行终端 | 5000 行彩色中文/日文/emoji scrollback；GC 后堆增量 ≤25 MiB；5000 行后进程物理足迹 ≤80 MiB；真实窗口重绘 p95 ≤16.6 ms | 堆增量 **20,311,872 B（19.37 MiB）**（测试期 `HeapAlloc` 6,013,240→26,325,112 B）；真实窗口 footprint **57 MB**（peak 66）、空闲 33 MB（peak 36）；headless paint-only p95 **602 µs**（max 905 µs）、feed+frame p95 **913 µs**（max 1.112 ms）；测试期 GCs=61 | 本机 headless/真实窗口单次采样 **【已验证】达标**（堆/足迹/CPU 侧延迟）；真实窗口帧时间/GPU **【未认证】**；单次 footprint 非多次中位；Windows/Linux **【未认证】** |
| G9 1 MiB/s 串口持续输入 | 1 MiB/s 持续 10 分钟（共 600 MiB），策略外字节丢失 **0**；策略性丢弃须列出并计数；窗口线程单次阻塞 **<16 ms**；记录吞吐与最大 UI 间隔 | **未测**（ticket 05 只验证 PTY 双向字节一致、取消/关闭唤醒、1 MiB 阻塞写可取消；未做持续 10 分钟 1 MiB/s 流） | **【未测/未认证】** |
| G10 交互流畅 | 5000 消息滚动/搜索/视图切换、200k 波形实时与缩放平移、5000 行终端输出；真实窗口单次卡顿 **>100 ms 的次数为 0**；**p95 帧时间 ≤16.6 ms**（60 Hz 预算） | 仅 headless CPU 预证据：波形整页 p95 1.63 ms（默认窗口）/4.92 ms（200k 全环），终端 paint p95 602 µs/feed+frame 913 µs；**5000 条消息场景未测**；真实窗口帧时间未测 | **【缺口/未测】**（5000 消息、真实呈现、p95 正式采集均缺）；headless 预证据未发现 >100 ms |
| G11 8 小时浸泡 | 8 h 连续 + 多会话反复连接/断开/录制/下发；每 5 分钟采样；停载 60 s 后 goroutine/FD ≤基线+5；末 4 h 物理足迹与 GC 后 HeapAlloc 无单调增长且末值 ≤首次稳定值+10%；堆 profile 可解释；记录 GC 次数/STW p50/p95/max；任一 >100 ms 卡顿为失败 | **未测**（ticket 03 仅有测试期 GCs=61/TotalAlloc≈357 MB，不是长稳曲线；ticket 06 仅 goroutine 回基线+1 的单次停机测试） | **【未测/未认证】** |
| G12 `go test -race` | 每个里程碑 `go test -race ./... -count=1` 全部通过、0 race 报告 | 集成尖端 `bf6362c`：全仓通过（`e2e`、`internal/app`、`mcp`、`proto`、`serial`、`terminal`、`theme`、`tiling`、`tilingui`、`ui`、`waveform`、`waveformui` 全部 ok），见 [go-test-race.log](artifacts/ticket-08/go-test-race.log) | **【已验证】**（macOS arm64 / Go 1.27.5） |

### 门槛冻结说明与未校准项

- **已按旧版基线校准的唯一项是 macOS 安装包体积**：旧 `release/KART-0.1.0-arm64.dmg` 实测 104,306,515 B，新 DMG 3,867,722 B，降幅 96.29%（≥50% 且 <40 MiB）。旧版 ZIP 99,559,447 B 仅存档对照，新实现不发布 ZIP。
- **冷启动、热启动、空闲 CPU、空闲内存的门槛值来自规格的绝对门槛**（1.5 s、1 s、≈0%、80 MiB），不是从旧版基线推导；旧版冷/热启动与空闲内存基线**未取得**（见下），所以这些项**未按旧版基线校准**。安装包体积的 Windows/Linux 50% 对比也因缺少旧版安装包而未校准。
- **G6 的 5000 条消息峰值最终门禁未冻结**；G10 的 5000 消息交互、G9 的 10 分钟串口流、G11 的 8 小时浸泡均属于 M0/P0 门禁但 M0 未测。G7/G8 的峰值门槛由 M0 原型实测结果推导（8 MiB / 25 MiB / 16.6 ms），不是旧版校准；集成后的整应用峰值仍需在 M0 补测并重新确认。
- 所有 p95/帧时间门槛都是 CPU 侧或 headless 预证据，**不能替代真实打包窗口的呈现/帧时间认证**。
- 队列满、慢磁盘、MCP 并发、大文件导出等异常负载下“不拖死界面且不静默丢关键数据”的门禁：MCP 并发/超时/慢头/超限体已在 ticket 06 原型覆盖一部分；队列满、慢磁盘、大文件导出均未测（属 P0/P1 功能），记录为缺口。

## 旧版基线核查（Ticket 08 新增，限时）

**已取得（macOS 安装包体积）**：

- 旧仓库 `/Volumes/hiksemi/zcode-work/kart` 的 `release/` 有现成构建产物：`KART-0.1.0-arm64.dmg`（104,306,515 B，99.47 MiB，SHA-256 `0ebeb1fe159ed5f4ebae067841b7532da0c3cb8290b7d2922f634183cdee3d71`，2026-08-16 19:42）、`KART-0.1.0-arm64.zip`（99,559,447 B，94.95 MiB）。`builder-effective-config.yaml` 显示旧版为 Electron 31.7.7、builder `productName: serial-demo`、`appId: com.serial-demo.app`；DMG 内 `KART.app` 的 bundle id 为 `com.kart.app`、可执行文件 `Contents/MacOS/KART`、版本 0.1.0（磁盘占用约 254 MiB）。`dist/` 与 `dist-electron/` 是未打包的渲染/主进程产物，无安装包。旧仓库 `git HEAD` 为 `6ce9403`，旧数据/代码未改动。
- 新 macOS DMG 3,867,722 B vs 旧 DMG 104,306,515 B：**降低 96.29%**，且 <40 MiB；macOS 体积门槛已按旧版校准并通过。旧版仅 macOS 安装包存在，旧 Windows/Linux 安装包不在 `release/`（`builder-effective-config.yaml` 虽列出 win nsis、linux AppImage/deb 目标，但无产物），故 Windows/Linux 的 50% 体积基线无法评估。

**未取得（旧版冷/热启动与空闲内存）**：

- 尝试时间约 2026-12-31 17:04–17:09 CST。把旧 DMG 挂载后复制 `KART.app` 到 `/tmp/t08-oldbase/base/`（原仓库未改），用临时 `--user-data-dir` 启动：直接执行 `Contents/MacOS/KART` 做了 2 次冷启动（新副本首启）+ 3 次热启动（同一副本再次启动），每次用 `window-ready` 的 25 s 在屏 layer-0 窗口探针；另用 `open -n -a` 重试一次。**全部未出现任何 CG 窗口，且无 Electron 辅助进程**：主进程存活但 RSS 仅 32 KB、footprint 80 KB、%CPU 0.0%，没有窗口、无子进程。同时刻 `CGSSessionScreenIsLocked=1`（控制台会话锁屏，与 ticket 01 真实 IME 被阻塞为同一环境状态）。该 32 KB 进程不是“带 UI 的空闲应用”，不能拿来填基线数值，因此**不采用、不编造**。
- 原始尝试记录：[old-baseline.json](artifacts/ticket-08/old-baseline.json)。
- 后续取得方式：在解锁的交互式 macOS 桌面会话（或另一台可用 Apple Silicon Mac）上挂载旧 DMG，复制 app 到临时目录，用 `--user-data-dir=<临时目录>` 启动，记录 Popen→在屏 layer-0 窗口（至少 3 次冷、3 次热）、启动后 3 s 的 `footprint` 与 `ps -o rss=,%cpu=`，并与新 DMG 同一脚本同一口径对比；若旧版在 macOS 27 上仍不出窗口，记录为旧版兼容性问题，改在旧版支持的 macOS 上测。
- 结论：**旧版基线取得状态 = 仅 macOS 包体积；旧版冷/热启动与空闲内存未取得；旧版 Windows/Linux 包缺失**。因此 Ticket 08 验收项“性能门槛按旧版基线校准并冻结”在本轮**未完全满足**，不能声称已全部校准。

## Ticket 08 验收项对照（原判定；复判见文末）

| # | 票面验收项 | 状态 | 依据 |
| --- | --- | --- | --- |
| 1 | 01 到 07 每项都有产物、测量与通过或失败的结论，缺口逐项列出 | **已满足（本记录）** | 上节逐票汇总，全部附相对链接与证据文件；未认证/失败/缺口分列 |
| 2 | 性能门槛按旧版基线校准并冻结，包含包体积、冷启动与热启动、单会话内存、1 MiB/s 输入、200k 波形与 5000 消息和终端行的指标 | **部分满足，未完成** | 门槛表 G1–G5、G7–G12 的数值已冻结，G6 未冻结；macOS 包体积已按旧版校准；启动/内存旧基线未取得；5000 消息峰值未测/未冻结；1 MiB/s 10 分钟与 8 小时未测；G7/G8 的门槛由 M0 实测推导，待集成后复核 |
| 3 | 列出已验证平台与未认证平台；未认证平台不得发布，关键能力在已验证平台失败时给出停止结论 | **已列出；停止条款未触发** | 平台表中 macOS 部分已验证、Windows/Ubuntu 未认证、macOS 12 未认证；当前无已验证平台关键能力失败，故 No-Go 属暂缓；若补齐后失败则按规格停止项目。未认证平台不得发布 |
| 4 | 形成明确的 Go/No-Go 记录；通过后才允许开始任何 P0 功能工作 | **已记录：No-Go** | 判定见文首；未开始任何 P0 实现 |

## 未决/阻塞与补齐顺序（原判定；复判更新见文末）

1. **解锁 macOS 会话，补齐已验证平台的真机验证**：真实中文/日文 IME（ticket 01 步骤、ticket 03 终端 IME 步骤）、真实系统剪贴板/右键粘贴与鼠标拖选、真实窗口内的平铺/终端/波形交互与 60Hz 呈现（computer-use/人工）；同时重试旧 Electron 启动/内存基线（可同机完成）。这是解除“已验证平台自身未认证”阻断的第一步。
2. **处理 cvt v1.1.0 偏移滚动区 IL/DL 光标缺陷**：向上游提修复/等修复版本重锁，或在 `internal/terminal` 输入层做局部适配补丁；必须补回归并重跑 `internal/terminal`、`internal/proto`、e2e + `-race`，在记录中明确“已修复/已重锁”或“有约束接受”（当前均未发生，不得声称 P0 后仍可忽略）。
3. **串口真机与电气**：CH340 TX/RX 回环（或对端 MCU）验证收发字节一致；RTS→CTS、DTR→DSR 回环/示波器观测；TX Break 250 ms 观测；真实拔线→重新枚举→重连、DTR/RTS 重放与错误分类的实际时延；Windows/Linux 串口运行。
4. **Windows 与 Ubuntu 实机/VM 验收**：在 Linux/Windows + NSIS 构建机产出 `kart-0.1.0-windows-amd64-setup.exe`；Windows 10/11 安装/卸载、SmartScreen、CPU 光栅、串口、对话框；Ubuntu 22.04/24.04/26.04 安装/卸载、X11+Wayland 启动、IME、文本选择/剪贴板、文件对话框/通知矩阵（portal 缺失时 zenity/kdialog/均无）、串口、CPU 光栅；macOS 12 真机与交互式 Gatekeeper 首次放行、真实下载隔离。
5. **补齐性能门禁的缺失测量**：5000 条消息的加载峰值/滚动/搜索/视图切换（需先有消息视图原型或 P0 首票；在 M0 补测并冻结最终值）；真实窗口内 5000 消息/200k 波形/5000 终端行的 p95 帧时间与 >100 ms 卡顿计数；1 MiB/s 串口 10 分钟（虚拟/真机标注）与窗口线程 <16 ms；8 小时浸泡（goroutine/FD/物理足迹/堆/GC 停顿/pprof）；Windows/Linux 的同等基线；旧版 Windows/Linux 安装包体积（若可取得）与旧版冷/热启动/内存。
6. **复判**：上述证据补齐后，重跑 `go test ./...`、`go test -race ./...`、真实窗口检查与门槛测量，更新本记录。只有在 01–07 的 M0 关键项全部通过、性能门禁全部有证据且未发现关键能力失败时，才把本记录改为 **Go** 并允许开始 P0；若出现已验证平台关键能力失败，保持 **No-Go** 并按规格停止项目，不改换第二个原生框架重试。

## Ticket 08 本机集成验证（新增证据）

在本工作树（起点与 `go-viva-integration` 同为 `bf6362c`，仅 docs 变更）于 `native/` 执行：

| 命令 | 结果 | 证据 |
| --- | --- | --- |
| `go test ./... -count=1` | 全部包通过（`e2e`、`internal/app`、`mcp`、`proto`、`serial`、`terminal`、`theme`、`tiling`、`tilingui`、`ui`、`waveform`、`waveformui`；`cmd/*` 无测试） | [go-test.log](artifacts/ticket-08/go-test.log) |
| `go test -race ./... -count=1` | 全部包通过、无 race 报告（`e2e` 14.120s 等） | [go-test-race.log](artifacts/ticket-08/go-test-race.log) |
| `go vet ./...` | 退出码 0，无输出 | [go-vet.log](artifacts/ticket-08/go-vet.log) |
| `go tool viva vet ./...` | 退出码 0，无输出 | [viva-vet.log](artifacts/ticket-08/viva-vet.log) |
| 旧版基线核查 | 取得旧 DMG 体积并计算降幅；旧版启动/内存因锁屏无窗口未取得 | [old-baseline.json](artifacts/ticket-08/old-baseline.json) |

**复现**：`cd native && go test ./... -count=1 && go test -race ./... -count=1 && go vet ./... && go tool viva vet ./...`。本次未改应用代码、未改旧 JS/Vue 或旧数据、未推送、未删除工作树、未改 `.scratch/` 与 ticket 文件。

## 2026-12-31 补记：macOS ad-hoc 签名与首次放行

后续 `native/scripts/package-macos.sh` 在注入 LICENSE/声明后对最终 `.app` 做 ad-hoc 重签（`codesign --sign -`，**不是** Developer ID，不公证）。重建 DMG **3,822,711 B**（SHA-256 `783e4c8510e4c04a15416a06350399a21be36fb565606a00368bd646f8fd5106`）；`codesign --verify --deep --strict` 现为 exit 0（`Identifier=dev.kart.native`、`flags=0x10002(adhoc,runtime)`），`spctl --assess` 仍拒绝。隔离后的首次打开已用真实 GUI 复验：弹窗从「已损坏」变为「未打开 KART.app——Apple 无法验证…」→ 完成 → 系统设置「隐私与安全性 → 安全性」的「仍要打开」→ 确认框「仍要打开」；约 2 分钟后再次 `open -n`，两个 AppTranslocation 实例均出现 720×592 在屏窗口（确认后原实例 6 秒内未出窗，时序未归因）。详见 [gatekeeper-adhoc-verification.md](gatekeeper-adhoc-verification.md)。macOS 12 真机、干净机器、真实浏览器下载隔离仍未认证；**本文档的 No-Go 判定与其余阻断项不变**。

---

# 复判（2026-12-31 夜间，被测提交 57fc510）

- 复判日期/时间：2026-12-31 22:15–22:45 CST（Asia/Shanghai）
- 被测集成提交：`go-viva-integration` @ `57fc510f1eb86f3870d75870eef13a15afabd15d`（tickets 01–08 与后续真机/负载/基线验证均已合入）；复判分支 `go-viva-rejudge` 从该提交建立，复判前 `git rev-parse HEAD == git rev-parse go-viva-integration`。
- 环境：Mac14,3（Apple M2，arm64）、macOS 27.3.1（26C91）、Go 1.27.5 darwin/arm64、Viva v0.7.3、8 GiB 内存；各专项测量期间宿主同时运行其它代理/GUI 验证，属共享负载（旧版与 1 MiB/s 探针文档已注明）。
- 范围：只更新判据与证据记录（`docs/m0/go-no-go.md` 与 `docs/m0/artifacts/rejudge/` 测试日志），不改产品代码、旧 JS/Vue、`.scratch/` 与 ticket 文件；未开始任何 P0 实现，未推送，未删除工作树。
- 各专项实测的当时基线（ticket 01 解锁复验 `861f497`、ticket 03 解锁复验 `cfee6c2`、真窗口/负载基线 `52a814b`、Gatekeeper ad-hoc `b274a04`、负载探针 `3d0304d`、旧版基线 `57fc510` 合入）均已包含在 `57fc510` 中；以下引用的是新证据文件本身。
- 本轮在 `native/` 重跑并归档：
  - `go test ./... -count=1`：全部包通过（含 `e2e`、`internal/app`、`internal/m0probe`、`internal/m0probeui`、`internal/mcp`、`internal/proto`、`internal/serial`、`internal/terminal`、`internal/theme`、`internal/tiling`、`internal/tilingui`、`internal/ui`、`internal/waveform`、`internal/waveformui`），见 [go-test.log](artifacts/rejudge/go-test.log)。
  - `go test -race ./... -count=1`：全部包通过、0 race 报告，见 [go-test-race.log](artifacts/rejudge/go-test-race.log)。
  - `go vet ./...` 与 `go tool viva vet ./...`：均 exit 0、无输出，见 [go-vet.log](artifacts/rejudge/go-vet.log)、[viva-vet.log](artifacts/rejudge/viva-vet.log)；环境记录见 [environment.txt](artifacts/rejudge/environment.txt)。

## 复判结论：**No-Go（M0 仍未通过，不启动任何 P0）**

**一句话依据：** 新证据关闭了原判定的大部分“未认证”项，且**没有发现已验证平台（macOS arm64）上的关键能力失败**（故不触发规格的“关键能力失败→停止项目”条款），但已验证平台自身仍有 M0 关键项与冻结门禁未完成或未达标，因此按规格“M0 通过后才允许开始任何 P0”，仍为 **No-Go**。

1. **已关闭的原缺口（新证据）**：macOS 简体拼音真实 IME（外壳与终端）、真实系统剪贴板/鼠标选区与粘贴、三个原型的真实 Metal 窗口交互与逐帧追踪、ad-hoc 修复后的交互式 Gatekeeper 首次放行、旧版 macOS 冷/热启动/空闲内存/CPU 基线、以及 5000 消息与 1 MiB/s 输入探针基线，均已取得可复核证据（详见下节）。
2. **已验证平台（macOS 27.3.1 arm64）仍需补齐或未达标的 M0 项/门禁**：
   - **G11 8 小时浸泡未测**；
   - **G9 的“窗口线程单次阻塞 <16 ms”未认证**；探针处理路径 `InputPath.Feed` 的墙钟最大值 **28.8749 ms**（3 次 >16 ms、16 次 >4 ms、5 次 >8 ms），虽 p95 0.1420 ms、p99 0.2268 ms，且它不是窗口线程，但严格上限未满足，不能写成通过；
   - **G10 未达标**：真实窗口 200k 波形载入首帧 `paint=167.276 ms`、`input-to-present=194.155 ms`（**>100 ms 的界面卡顿**）；真实窗口 `present-interval` p95 为 **23.839 ms（tiling）/24.431 ms（终端滚动）/24.596 ms（波形 60 Hz 指针）**，按原冻结的“p95 帧时间 ≤16.6 ms”字面**未达标**（应用侧 paint/publish/present 中位约 0.8–3.7 ms，详见口径说明）；**5000 条消息的真实窗口滚动/搜索/视图切换未测**（只有 headless 探针页）；
   - **G6 的 5000 消息最终门禁未在真实集成会话冻结**：探针已取得基线，但探针文档明确“不构成最终门禁”；headless 组合页峰值 `phys_footprint_peak=88,965,864 B（84.84 MiB）` 已超过原临时 80 MiB 上限，不能写成通过；
   - **G4 冻结的“启动 3 s 后连续 3 次、间隔 1 s、每次 ≤1.0%”口径仍未执行**（仍只有启动后约 3 s 的单次 0.0% 采样）；
   - **真实 CH340 电气观测与物理拔线重连仍未认证**（TX/RX 回环或对端字节一致、RTS→CTS/DTR→DSR、Break 250 ms 电气观测、拔线→重新枚举→重连时延）；
   - **缺陷未闭环**：cvt v1.1.0 偏移滚动区 IL/DL 光标偏移、外壳组合中点“发送”/失焦提交原始拼音、终端内嵌 preedit 只显示首字符、终端失焦残留旧组合并在下次确认时一并提交——均已归类为**非关键可修复缺陷→P0 准入门槛**（不触发停止项目，但在闭环前不具备进入 P0 的条件）。
3. **平台边界**：macOS 12 真机、干净机器、真实浏览器下载隔离、Windows 10/11（NSIS 未构建）、Ubuntu 22.04/24.04/26.04（仅交叉构建/结构校验）仍【未认证】，**这些平台不得发布**。按规格，已验证平台之外的未认证项不单独阻断已验证平台的阶段推进；但本复判的阻断同时来自已验证的 macOS 自身尚未完成的 M0 项/门禁，故整体仍为 No-Go。
4. **停止条款**：本次判定是“证据/门禁未齐、门禁未达标”，**不是“关键能力失败”**。若后续在已验证平台复现任一关键能力整体失败（例如终端无法满足 vim/alt-screen/中文、真实 IME 无法使用、串口/自动重连核心不可用），则按规格停止项目并维持 No-Go，不改换第二个原生框架重试。

## 原判定缺口逐项关闭情况（复判）

| 原判定缺口 | 新证据（链接） | 复判结论 |
| --- | --- | --- |
| 真实系统中文 IME（ticket 01/03） | [ticket-01-ime-verification.md](ticket-01-ime-verification.md)「解锁后复验」（2026-12-31 19:24–19:35，SCIM ITABC）；[ticket-03-terminal-pty-vim.md](ticket-03-terminal-pty-vim.md)「解锁后真机复验」（19:43–20:06）；截图/日志 [artifacts/ticket-01/ime/unlocked/](artifacts/ticket-01/ime/unlocked/)、[artifacts/ticket-03/ime-clipboard/](artifacts/ticket-03/ime-clipboard/) | **关闭（限 macOS 简体拼音）**。外壳：组合 preedit/下划线/候选窗、空格与数字选词、Esc 取消、点发送、焦点切换、Tab/Backspace/Enter/方向键均实测；终端：候选窗、空格/数字确认、Esc 取消、组合中 Backspace/方向键不泄漏、点击应用内工具条不残留、PTY 字节逐项核对。**新发现缺陷**见下节；日语/韩语、Windows/Linux 真实 IME 仍【未认证】 |
| 真实系统剪贴板与鼠标粘贴（ticket 03） | 同上 ticket-03 解锁后真机复验；[clipboard-checks.log](artifacts/ticket-03/ime-clipboard/clipboard-checks.log) | **关闭（限 macOS 终端原型）**：真实鼠标拖选（中文不裂字）、Cmd+C 与工具条“复制选中/复制全部”、Cmd+V、右键粘贴、工具条“粘贴”，`pbpaste` 与 PTY 落盘文件逐字节一致（含中文）；系统“编辑”菜单复制/粘贴路径、Windows/Linux、其它应用、不同缩放比/多显示器仍未认证 |
| 真实窗口交互与 60 Hz/GPU 呈现（ticket 02/03/04） | [real-window-verification.md](real-window-verification.md) 与 [artifacts/real-window/](artifacts/real-window/)（VIVA_TRACE 逐帧、CGEvent HID 注入、Metal 路径核验） | **部分关闭**。平铺：5 次真实鼠标拖动、关闭/重开/空态/重置/重启恢复、焦点与模态框；终端：真实窗口 vim 9.1/nano、颜色/宽字符/中文/emoji、5040 行与 60+120 次滚轮回看；波形：200k 载入、60 Hz 指针重绘、缩放、暂停拖拽平移与恢复，均为真实 Metal 窗口。**但** 200k 首帧 194.155 ms、`present-interval` p95 23.8–27.0 ms、5000 消息真实窗口未测 → G10 见下；Tab 活动块高亮滞后一帧 |
| 真实 CH340 电气观测与物理拔线重连（ticket 05） | 无新证据（ticket 05 文档未变） | **未关闭（未认证）**。仍只有 PTY 双向字节一致、真实 CH340 参数打开/配置/写入与 Break 时延（252.864 ms）、虚拟 PTY 掉线→2 s 节奏重试→恢复；**没有** CH340 TX/RX 回环或对端 MCU 的字节一致、RTS→CTS/DTR→DSR 电气观测、Break 电气观测、真实物理拔线→重新枚举→重连时延 |
| 交互式 Gatekeeper 首次放行（ticket 07） | [gatekeeper-adhoc-verification.md](gatekeeper-adhoc-verification.md)、[artifacts/ticket-07/gatekeeper-adhoc/](artifacts/ticket-07/gatekeeper-adhoc/)；[ticket-07-platform-packaging.md](ticket-07-platform-packaging.md) §2.3 已更新 | **关闭（限本机 macOS 27.3.1）**。注入声明后对最终 `.app` 做 ad-hoc 重签：`codesign --verify --deep --strict` exit 0（`Identifier=dev.kart.native`、`flags=0x10002(adhoc,runtime)`），`spctl --assess` 仍 rejected（无 Developer ID，预期）。隔离首次打开从「已损坏」变为「未打开 KART.app——Apple 无法验证…」→ 完成 → 系统设置「仍要打开」→ 确认框「仍要打开」→ 再次 `open -n` 后两个 AppTranslocation 实例均出现 720×592 在屏窗口（确认后原实例 6 秒内未出窗，时序未归因，不宣称立即自动出窗）。macOS 12、干净机器、真实浏览器下载隔离未认证 |
| 旧版冷/热启动与空闲内存基线（ticket 08 原缺口） | [old-electron-baseline.md](old-electron-baseline.md)、[artifacts/old-baseline/](artifacts/old-baseline/) | **关闭（限 macOS arm64）**。旧 DMG 104,306,515 B、ZIP 99,559,447 B、app 265,450,968 B；冷启动中位 **2,619.42 ms**（n=5，默认更新器；受控 2,453.82 ms，n=3）、热启动中位 **925.85 ms**（n=5；受控 927.34 ms，n=3）；空闲整应用进程树 footprint 中位 **251 MB**（15 s 等待；30 s 稳定态 196–216 MB；主进程 51–52 MB）、空闲 CPU≈0%。旧包在 macOS 27.3.1 交付原样因 AMFI/ASP 拒绝 linker-signed bundle 无法启动，数据来自每个试验新复制并 ad-hoc 重签的 /tmp 副本。旧 Windows/Linux 包不存在 → 这两平台体积/启动/内存基线未校准 |
| 5000 条消息峰值（G6） | [m0-load-probe.md](m0-load-probe.md)、[artifacts/m0-load-probe/](artifacts/m0-load-probe/)（`messages-5000.json`、`combined.json`、`page-headless.json`） | **部分关闭**。数据面：GC 后 heap **950,328 B（0.91 MiB）**（增量 656,912 B）、footprint **11,223,736 B（10.70 MiB）**、RSS 18,513,920 B（17.66 MiB）；组合数据面：heap 32,673,104 B、footprint 39,486,160 B、RSS 47,054,848 B；headless 组合页：heap 44,172,448 B、footprint 70,124,264 B、`phys_footprint_peak` **88,965,864 B（84.84 MiB）**、paint p95 1.915 ms、滚动 p95 3.433 ms。**最终门禁未冻结、真实集成/真实窗口峰值未测**；探针文档明确“不构成最终门禁”；headless 页峰值已超过原临时 80 MiB 上限 |
| 1 MiB/s × 10 分钟（G9） | [m0-load-probe.md](m0-load-probe.md)「1 MiB/s 输入探针」；[input-1mib-10m.json](artifacts/m0-load-probe/input-1mib-10m.json)（run2） | **部分关闭**。真实时间 600.006 s、喂入 629,145,600 B（600 MiB）、0.999990 MiB/s、7,864,321 帧、策略外丢字节 **0**、守恒校验 true；环满逐出 628,745,632 B 为声明的策略丢弃（保留最新 5000 帧）。但 `InputPath.Feed` 墙钟 max **28.8749 ms**（3 次 >16 ms）、相对计划到达迟到 max 86.2115 ms；**没有真实窗口线程/UI 心跳/GPU/串口**；G9 的“窗口线程单次阻塞 <16 ms”仍【未认证】，严格上限未满足 |
| 8 小时浸泡（G11） | 无新证据 | **未关闭（未测）** |
| G4 空闲 CPU 的 3 次连续采样口径 | 仍只有启动后约 3 s 单次 0.0%（ticket 01/03/07、真窗口终端/波形） | **未按冻结口径完成**：启动 3 s 后、间隔 1 s 连续 3 次 `ps -o %cpu=` 每次 ≤1.0% 未执行 |
| Windows 10/11、Ubuntu 22.04/24.04/26.04 | ticket 07 未变；无实机/VM 运行 | **未关闭（未认证）**：Windows NSIS 未构建，仅交叉编译 exe 8,059,392 B；Ubuntu deb 3,805,544 B 仅交叉构建/结构校验，未用 `dpkg-deb`/dpkg 实跑、未安装启动；Windows/Linux 不得发布 |
| macOS 12 真机 | 无新增；仍只在 macOS 27.3.1 验证 | **未关闭（未认证）**：构建 `LSMinimumSystemVersion=12.0` 且有 Go 标准库对象按 13.0 构建/链接目标 12.0 的已知 ld 警告；macOS 12–26 未逐一测试，macOS 12 不得宣称/发布支持 |

## 缺陷与未达标分类（关键能力失败 / 可修复缺陷 / 未达标门禁）

**总判断：**

- **关键能力失败→停止项目：0 项。** 规格 M0 列举的关键能力在已验证的 macOS arm64 上均有成功实测：Viva 外壳/主题/字体/CPU 光栅与真实中文 IME；平铺容器真实交互；cvt 终端真实 PTY/vim/nano/alt-screen/宽字符/中文/选区/剪贴板/真实 IME 基本路径；200k 波形有界缓冲、实时重绘、缩放/平移/暂停；串口状态机、PTY 自动重连、CH340 配置/写入/Break 命令面；MCP 最小服务；macOS 打包与首次放行。未发现“能力整体不可用或必须改换第二个原生框架”的失败，故**不触发停止项目条款**。
- **未达标门禁（已测出超过冻结门槛，非关键能力失败）：** G10 的 200k 波形首帧 194.155 ms >100 ms；G9 探针 handler max 28.8749 ms >16 ms（窗口线程仍【未认证】）；G10 原冻结口径下的 `present-interval` p95 19.2–27.0 ms >16.6 ms（受外部 CGEvent ~16 ms 注入节奏与 V-Sync 支配，见下）。这些阻断 Go，但属于性能/口径问题，不是关键能力失败。
- **未认证/未测（阻断）：** G11 8 小时；G9 真实窗口线程与真实串口 1 MiB/s；G10 的 5000 消息真实窗口交互；G6 真实集成会话最终门禁；G4 完整 3 次采样口径；真实 CH340 回环/电气/物理拔线；macOS 12（以及 Windows、Ubuntu 整平台——未认证平台不得发布）。
- **非关键可修复缺陷→P0 准入门槛（阻断 Go，闭环前不具备进入 P0 的条件）：** cvt v1.1.0 偏移滚动区 IL/DL 光标缺陷；外壳组合中点“发送”/失焦提交原始拼音；终端内嵌 preedit 只显示首字符；终端失焦残留旧组合并在下次确认时一并提交。**带入 P0、不单独阻断 Go 的修复/决策项：** tiling Tab 活动块高亮滞后一帧；终端组合中 Enter 提交原始拼音的语义（系统 IME 行为，需产品决定接受或拦截）。

| 项 | 新证据与数值 | 归类 | 依据与处置 |
| --- | --- | --- | --- |
| cvt v1.1.0：滚动区顶边≠1 时 CSI L/M 使光标下移顶边行数 | [ticket-03-terminal-pty-vim.md](ticket-03-terminal-pty-vim.md)「cvt v1.1.0 已知缺陷」；`TestKnownCvtILDLMarginCursorDefect` 可复现；行内容正确，`CursorPosition().Y` 从 1→2 再下移；全屏 vim/nano 顶边为 1 不受影响 | **非关键可修复缺陷 → P0 准入门槛（阻断 Go）** | 不触发停止：M0 明确要求的真实 vim/nano/alt-screen/宽字符/中文、真实 IME 基本路径均通过；但 ticket 03 验收项 2 包含“滚动区、插入删除行与光标行为”，属已知正确性缺陷。处置：上游修复/重锁 cvt 版本，或 `internal/terminal` 适配层局部补丁，把该复现转为回归；修复前不得在 P0 声称任意偏移滚动区 IL/DL 光标正确 |
| 外壳（ticket 01 页）：组合中点“发送”或失焦时，未确认的 preedit 以原始拼音提交；点发送还会立即发送 | [ticket-01-ime-verification.md](ticket-01-ime-verification.md) 解锁后步骤 5、10：输入 `nihao` 组合中点发送，状态变“已发送 2 次：你好shi jie测试ni hao”（发送原始拼音 `ni hao`，保留空格）；切到备注时源字段保留 `shi jie` 为普通文本 | **非关键可修复缺陷 → P0 准入门槛（阻断 Go）** | 真实 IME 的组合、确认、取消、发送后确认文本均正常，故非能力失败；但“未确认组合被当作正文发送”是数据正确性问题。处置：P0 改用 `ui.Field` 或自绘控件/IME guard，确保未确认组合不发送、失焦不把拼音落地；补真实 IME 回归。候选窗遮住“发送”时的点击拦截本次未测，并入 P0 复验 |
| 终端内嵌 preedit 只显示首字符 | [ticket-03-terminal-pty-vim.md](ticket-03-terminal-pty-vim.md) 解锁后「内嵌 preedit 绘制」：组合 `nihao`/`shijie`/`ceshi` 只显示 `n`/`s`/`c`；根因 Viva v0.7.3 编辑器纹理宽=`TextInput.Bounds.Width`，而 `TerminalView.textInput` 传单格 `cellW×cellH`；候选窗/提交/取消正常 | **非关键可修复缺陷 → P0 准入门槛（阻断 Go）** | 是可见缺陷但不是能力失败（候选窗与提交正常）。处置：P0 在原型侧按组合宽度扩展 `Bounds`，或请上游按终端网格绘制完整 preedit；补回归并重测 macOS 真实 IME |
| 终端组合中切到其它应用再返回：旧组合残留，下次确认一并提交 | 同上「组合中切到其它应用」：`ceshi` 残留后输入 `nihao`+空格，PTY 一次收到 12 字节 `测试你好`；点击应用内工具条不会触发 | **非关键可修复缺陷 → P0 准入门槛（阻断 Go）** | 会向 shell/PTY 提交非预期文本，属正确性问题；范围限于应用失焦。处置：在 Viva 或终端原型侧于失焦时结束/取消 marked text（或守卫确认），补真机回归 |
| 终端组合中 Enter 提交原始拼音字母（无 CR/LF） | 同上「组合中 Enter」：`nihao` 组合中 Enter 向 PTY 写入 5 字节 `nihao`，不写入 0x0a/0x0d；真实 IME 语义与无头断言不同 | **行为差异/需产品决定 → 带入 P0（不单独阻断 Go）** | 不是数据泄漏或回车误发，组合确认/Esc 取消均正常。P0 需明确：接受系统 IME 语义并更新金标断言，或在 UI 层拦截并定义期望行为；修复前不得继续用与真实 IME 不一致的无头结论声称通过 |
| 平铺容器：键盘 Tab 改变焦点后活动块高亮/工具栏文字落后一帧 | [real-window-verification.md](real-window-verification.md)「焦点与活动块」：frame 323 Tab 后共享状态仍 `active=terminal`，frame 325 才应用焦点；click 关闭/重开/写入、模态框焦点归还、滚动等不受影响 | **非关键可修复缺陷 → 带入 P0 修复（不阻断 Go）** | 纯视觉滞后、下一帧自愈，不影响核心交互与数据。建议 P0 在焦点变化后请求一次重绘，或用 `FocusedValue` 同帧更新活动块 |
| 波形 200k 载入首帧 `paint=167.276 ms`、`input-to-present=194.155 ms` | [real-window-verification.md](real-window-verification.md)「200k 演示数据」frame 7；实例数 13→21,116、`changed=21108`；之后同负载回到 1 ms 级；稳态指针重绘 paint p50 1.662/p95 2.009 ms、present p50 0.340/p95 0.500 ms、input-to-present p50 2.848/p95 3.493 ms | **未达标门禁（G10 的 >100 ms 界面卡顿）→ 阻断 Go；非关键能力失败** | 真实窗口用户可见约 0.2 s 载入停顿，违反“无超过 100 ms 的界面卡顿”；稳态 60 Hz 实时/缩放/平移正常，不是能力失败。处置：分批/分帧建立实例或降低首帧实例数，真实打包窗口复测并要求 0 次 >100 ms |
| G9 探针 `InputPath.Feed` 墙钟 max 28.8749 ms（3 次 >16 ms、5 次 >8 ms、16 次 >4 ms）；迟到 max 86.2115 ms | [m0-load-probe.md](m0-load-probe.md)「处理耗时与调度迟到」：p50 0.0900/p95 0.1420/p99 0.2268 ms；5 个 >8 ms handler 样本跨 248–535 s；运行时 1,200 次 GC 停顿中 1 次落在 25.166–29.360 ms 桶；宿主共享负载 load average 9.89–13.94（8 核） | **未达标门禁/未认证（G9 的“窗口线程单次阻塞 <16 ms”）→ 阻断 Go；非关键能力失败** | handler 不是 Viva 窗口线程，但其墙钟最大值已超严格 16 ms，且窗口线程/UI 心跳/帧间隔完全未测；不能写成通过。处置：在真实窗口线程/真实 PTY 或 CH340 上采 UI 心跳与帧间隔最大值，排查 GC/OS 抢占离群，修复或证明后按 <16 ms 复测；探针 p95/p99 远低于预算仅作分布基线 |
| 真实窗口 `present-interval` p95 >16.6 ms（tiling 23.839 ms、终端滚动 24.431 ms、波形 60 Hz 指针 24.596 ms、终端 5040 行（14 帧）27.027 ms） | [real-window-verification.md](real-window-verification.md)：各原型 `present-interval` p50 14–18.5 ms，p95 19.2–27.0 ms；文档归因为外部 CGEvent 注入约 16 ms 节奏 + V-Sync；应用侧 paint/publish/present 中位约 0.8–3.7 ms，远低于 16.6 ms | **未达标/口径待冻结（G10）→ 阻断 Go；非关键能力失败** | 按原冻结字面“p95 帧时间 ≤16.6 ms”未达标；复判**不擅自放宽门槛**。需 lead 明确“帧时间”口径（应用侧帧工作 vs 呈现间隔），以真实输入/无注入节奏的证据重测并修订记录；在口径与证据补齐前按未达标处理，不得写成通过 |
| 5000 条消息的真实窗口滚动/搜索/视图切换未测 | 只有 headless 探针页：paint p95 1.915 ms、滚动 p95 3.433 ms、每帧 293,380 B/310 次分配；无真实窗口/GPU/真实鼠标键盘，无搜索与视图切换耗时 | **未认证/未测（G6/G10）→ 阻断 Go** | 探针页自绘虚拟列表只画可见 30 行，是【探针】预证据，不等于 P0 集成运行时；需在真实打包窗口补滚动/搜索/视图切换与帧时间、>100 ms 卡顿计数 |
| G11 8 小时浸泡与多会话反复连接/断开/录制/下发 | 无新证据；ticket 03 的 GCs=61/TotalAlloc≈357 MB 是测试期记录，ticket 06 仅单次停机 goroutine 回基线+1 | **未测 → 阻断 Go** | 需按 T8 冻结协议采样 footprint/GC 后 HeapAlloc/goroutine/FD/GC 次数与 STW p50/p95/max/pprof，停载 60 s 回基线+5，末 4 h 无单调增长，任一 >100 ms 卡顿即失败 |
| 真实 CH340 电气与物理拔线 | ticket 05 未新增实机电气证据 | **未认证（M0 关键项）→ 阻断 Go；不是已复现失败** | 需 CH340 TX/RX 回环或对端 MCU 字节一致、RTS→CTS 与 DTR→DSR 回环/示波器、TX Break 250 ms 观测、真实拔线→重新枚举→重连时延与 DTR/RTS 重放；Windows/Linux 串口运行同样未认证 |
| macOS 12 / Windows / Ubuntu 未认证 | 见平台表 | **未认证（平台）→ 相关平台不得发布；不单独阻断已验证平台推进，但 macOS 12 属 macOS 发布目标最低版本，不得宣称支持/发布** | 按规格“未在某个目标平台实际执行的项目标注未认证，该平台不得发布”；补齐对应平台安装/启动/IME/剪贴板/串口/显示/首次放行等实机证据后方可认证 |

> **口径说明（不得误读为通过）**：真实窗口 `present-interval` 的 p95 被外部 CGEvent 约 16 ms 注入节奏与 V-Sync 抬高，而 `paint`/`publish`/`present` 本身远低于 16.6 ms 预算；这解释了为什么稳态交互“未见卡顿”，但**不能把原冻结的“p95 帧时间 ≤16.6 ms”直接改写成通过**。同样，1 MiB/s 探针的 p95/p99 很好，也不能替代“窗口线程单次阻塞 <16 ms”的认证。200k 首帧 194.155 ms 是明确的 >100 ms 用户可见卡顿，不能因稳态正常而忽略。

## 平台认证状态（复判）

| 平台 | 构建/安装产物 | 实际执行（含新证据） | 状态 | 是否可发布 |
| --- | --- | --- | --- | --- |
| macOS 12+ arm64（实测 macOS 27.3.1） | ad-hoc 重签后的最终 DMG **3,822,711 B**（SHA-256 `783e4c85…`）；bundle 7,954,158 B、可执行 7,705,488 B；`codesign --verify --deep --strict` exit 0；`spctl --assess` 仍 rejected（无 Developer ID，预期）；manifest `signed=false, signing="ad-hoc", notarized=false` | 本机挂载、复制到含空格/中文路径、启动；默认 Metal 与 CPU 光栅；真实简体拼音 IME（外壳与终端）；真实系统剪贴板/鼠标选区；三个原型真实 Metal 窗口交互/逐帧；交互式 Gatekeeper「无法验证开发者→完成→系统设置→仍要打开→确认」路径（放行后再次 `open -n` 出窗）；旧版基线；`go test`/`-race`/`vet` 通过 | **部分已验证**：macOS 27.3.1 arm64 的关键能力/首次放行已验证；macOS 12–26、干净机器、真实浏览器下载隔离未认证；M0 门禁未过、缺陷未闭环 | **否**（M0 No-Go；未认证项补齐前不得发布；macOS 12 不得宣称支持） |
| macOS 12 | 同 macOS 构建（`LSMinimumSystemVersion=12.0`；已知 Go 标准库对象按 13.0 构建、链接目标 12.0 的 ld 警告） | 未在 macOS 12 真机启动；macOS 13–26 未逐一测试 | **未认证** | 否 |
| Windows 10/11 x64 | **NSIS 未构建**；仅交叉编译 exe 8,059,392 B（PE32+、x64、GUI 子系统 10.0） | 未安装、未启动；SmartScreen、CPU 光栅、串口、对话框、卸载均未测；本机无 `makensis`，且 Viva 文档明确 Apple Silicon 上 Homebrew 版会崩溃 | **未认证** | 否 |
| Ubuntu 22.04 / 24.04 / 26.04 amd64 | `kart_0.1.0_amd64.deb` 3,805,544 B，在 macOS 交叉构建，ar/control/Installed-Size/md5sums/文件清单校验通过；未用 `dpkg-deb` 实跑（本机没有） | 未在任一 Ubuntu 安装/启动；X11、Wayland、GTK shell、IME、剪贴板、文件对话框、通知、串口、卸载均未测 | **未认证**（仅构建与结构已验证） | 否 |

## 性能门槛复判表（门槛值沿用原冻结值）

| 编号 | 门槛（冻结值） | 新证据/复判实测 | 复判状态 |
| --- | --- | --- | --- |
| G1 安装包体积 | 较旧版降低 ≥50% 且 <40 MiB（41,943,040 B） | 新 macOS ad-hoc DMG **3,822,711 B** vs 旧 DMG 104,306,515 B → **−96.34%**；新 bundle 7,954,158 B vs 旧 app 265,450,968 B；旧 ZIP 99,559,447 B 仅存档对照；Linux deb 3,805,544 B（仅交叉构建/结构）；Windows NSIS 未构建 | macOS **【已验证】达标**（旧版 DMG/ZIP/app 基线已取得）；Linux 体积达标但运行未认证；Windows **【未认证/缺口】**；Windows/Linux 旧安装包缺失，50% 项**未校准** |
| G2 冷启动 | <1.5 s（打包产物新副本首次启动→在屏 layer-0 窗口，n≥3 取中位） | 新 **364.82 ms**（n=3，359.49–423.73）；旧 **2,619.42 ms**（n=5，默认更新器；受控 2,453.82 ms，n=3）→ 新版约 **7.18×** 快 | macOS **【已验证】达标**；Windows/Linux/macOS 12 **【未认证】**；旧版冷启动基线已取得（旧版数据来自 ad-hoc 重签副本） |
| G3 热启动 | <1 s（同一副本再次启动，n≥3 取中位） | 新 **197.32 ms**（n=9，187.48–208.26）；旧 **925.85 ms**（n=5，默认更新器；受控 927.34 ms，n=3）→ 新版约 **4.69×** 快 | macOS **【已验证】达标**；Windows/Linux/macOS 12 **【未认证】**；旧版热启动基线已取得 |
| G4 空闲 CPU | 启动 3 s 后连续 3 次（间隔 1 s）`ps -o %cpu=` 均 ≤1.0% | 启动约 3 s 后单次采样 **0.0%**（外壳、终端、打包冷/热、真窗口终端/波形）；旧版 `top` 瞬时 0.0%（首次冷启 1.9% 除外）、`ps` 中位 0.0–0.3%；**3 次连续采样未执行** | macOS **【部分已验证】单次采样达标；冻结口径未完成**；Windows/Linux **【未认证】** |
| G5 单会话空闲内存 | ≤80 MiB 物理足迹（macOS `footprint`；Windows Private Working Set；Linux PSS） | 新外壳空闲 **28 MB**（peak 31）；旧版整树中位 **251 MB**（15 s 等待；30 s 196–216 MB；主进程 51–52 MB）；终端空闲 33 MB、5010 行后 57 MB（关闭追踪；开启 VIVA_TRACE 为 67 MB/peak 97 MB）；波形真窗口交互后 69 MB、运动后 83 MB、peak 90 MB（VIVA_TRACE 开启，不能与关闭追踪值直接对比） | macOS 空载外壳/终端空闲 **【已验证】达标**；P0 完整会话与 5000 消息真实集成 **【未测】**；波形 90 MB 是开启追踪的峰值，不是空闲基准；Windows/Linux **【未认证】**；旧版内存基线已取得 |
| G6 5000 条消息峰值 | 规格要求 M0 记录并冻结最终门禁；原临时上限 ≤80 MiB 物理足迹，并记录 GC 后堆峰值 | 探针数据面 heap 950,328 B（增量 656,912 B）、footprint 11,223,736 B、RSS 18,513,920 B；组合数据面 heap 32,673,104 B、footprint 39,486,160 B；headless 组合页 heap 44,172,448 B、footprint 70,124,264 B、峰值 **88,965,864 B（84.84 MiB）**、paint p95 1.915 ms、滚动 p95 3.433 ms（每帧 293,380 B/310 次分配）；真实集成/真实窗口未测 | **【探针基线已取得；最终门禁未冻结，阻断 M0】**；headless 页峰值已超原临时 80 MiB 上限；探针文档明确不能写成最终门禁通过；需真实集成会话复测并冻结 |
| G7 200k 波形点峰值与绘制 | 200k 点/通道、3 通道环形缓冲 ≤8 MiB；延迟页绘制 p95 ≤16.6 ms；每帧大分配 0（小对象 ≤256 B、≤20 allocs/帧） | 缓冲 6,400,000 B（6.10 MiB）；headless 整页 p95 1.63 ms（默认窗）/4.92 ms（整环）；真窗口稳态指针重绘 paint p50 1.662/p95 2.009 ms、publish p50 0.637/p95 0.899 ms、present p50 0.340/p95 0.500 ms、input-to-present p50 2.848/p95 3.493 ms、present-interval p50 18.532/p95 24.596 ms；缩放 19 帧 paint p95 1.381 ms、平移 59 帧 paint p95 0.977 ms；**载入 200k 首帧 paint 167.276 ms / input-to-present 194.155 ms**；60 Hz 指针期间 CPU 19.4%；footprint 运动后 83 MB、空闲 3 s 69 MB、peak 90 MB（VIVA_TRACE 开启）；每帧分配 headless 96 B/11 allocs（波形原型） | **缓冲与稳态应用侧绘制【已验证】达标**；**首帧 >100 ms 卡顿 → G10 未达标**；按原冻结字面 G10 的 present-interval p95 **未达标**；P0 集成后整应用峰值未测；Windows/Linux **【未认证】** |
| G8 5000 行终端 | 5000 行彩色中文/日文/emoji scrollback；GC 后堆增量 ≤25 MiB；5000 行后物理足迹 ≤80 MiB；真实窗口重绘 p95 ≤16.6 ms | 堆增量 **20,311,872 B（19.37 MiB）**；真窗口 footprint 57 MB（peak 66，关闭追踪）/67 MB（peak 97，VIVA_TRACE 开启）；headless paint-only p95 602 µs、feed+frame p95 913 µs；真窗口 5040 行 14 帧：paint p50 0.358/p95 6.531/max 10.933 ms、present p50 9.765/p95 12.949/max 22.318 ms、present-interval p50 13.329/p95 27.027 ms；180 次滚轮回看：paint p50 0.510/p95 0.990 ms、present p50 0.783/p95 1.170 ms、present-interval p50 18.186/p95 24.431 ms；空闲 CPU 0.0% | 堆/足迹/应用侧重绘 **【已验证】达标**；G10 的 present-interval p95 按原口径**未达标**（注入节奏/V-Sync 支配）；Windows/Linux **【未认证】**；无 8 小时长稳结论 |
| G9 1 MiB/s 串口持续输入 | 1 MiB/s 持续 10 分钟（600 MiB），策略外字节丢失 0；策略性丢弃列出并计数；窗口线程单次阻塞 <16 ms；记录吞吐与最大 UI 间隔 | 探针（非真实窗口/串口）600.006 s、629,145,600 B、0.999990 MiB/s；策略外丢字节 **0**、守恒 true；环满策略逐出 628,745,632 B；`InputPath.Feed` p50 0.0900/p95 0.1420/p99 0.2268 ms、**max 28.8749 ms（3 次 >16 ms）**；迟到 max 86.2115 ms（43 次 >16 ms）；GC 1,200 次停顿中 1 次落 25.166–29.360 ms 桶；end heap 1,480,344 B、footprint 12,649,144 B；**真实窗口线程/UI 心跳/真实串口/CH340 未测** | **吞吐与策略外零丢失（探针）【已验证】**；**窗口线程 <16 ms 【未认证/严格上限未满足】→ 阻断**；不能把 handler 近似值当作窗口线程通过；真实串口 1 MiB/s 硬件可达性未测 |
| G10 交互流畅 | 5000 消息滚动/搜索/视图切换、200k 波形实时与缩放平移、5000 行终端输出；真实窗口单次卡顿 **>100 ms 次数为 0**；**p95 帧时间 ≤16.6 ms** | 真实窗口：平铺 227 变化帧 present-interval p50 16.918/p95 23.839 ms；终端 180 滚动帧 p50 18.186/p95 24.431 ms；波形 238 帧 p50 18.532/p95 24.596 ms；**200k 波形载入首帧 paint 167.276 ms / input-to-present 194.155 ms（>100 ms 卡顿 1 次）**；应用侧 paint/publish/present 中位约 0.8–3.7 ms、p95 均在预算内（≤16.6 ms）；headless 5000 消息探针页 paint p95 1.915 ms、滚动 p95 3.433 ms；**5000 消息真实窗口滚动/搜索/视图切换未测** | **【未达标】→ 阻断 Go**：>100 ms 卡顿已实测出现；按原冻结 p95 口径 present-interval p95 19.2–27.0 ms >16.6 ms（口径争议见上，不得擅自判通过）；5000 消息真实交互未测；headless 预证据不能替代真实打包窗口 |
| G11 8 小时浸泡 | 8 h 连续 + 多会话反复连接/断开/录制/下发；每 5 分钟采样；停载 60 s 后 goroutine/FD ≤基线+5；末 4 h footprint/GC 后 HeapAlloc 无单调增长且末值 ≤首次稳定值+10%；堆 profile 可解释；记录 GC/STW；任一 >100 ms 卡顿为失败 | **未测** | **【未测】→ 阻断 Go** |
| G12 `go test -race` | 每个里程碑 `go test -race ./... -count=1` 全部通过、0 race 报告 | 集成提交 `57fc510`：`go test ./... -count=1` 全部包通过；`go test -race ./... -count=1` 全部包通过、0 race；`go vet ./...`、`go tool viva vet ./...` exit 0 | **【已验证】**（macOS arm64 / Go 1.27.5），见 [artifacts/rejudge/](artifacts/rejudge/) |

> 门槛值本身不复判修改；G10 的 `present-interval` 口径需要 lead 以修订记录明确（见“剩余缺口与最小下一步”）。G1–G3 的旧版对照已取得 macOS 基线；Windows/Linux 旧包缺失。G6 的最终数值、G9 的窗口线程、G10 的真实 5000 消息交互与 G11 仍未完成，不能写成通过。

## 复判后的剩余缺口与最小下一步

1. **修复真实窗口 200k 波形载入首帧卡顿（G10/G7）**：当前 `paint=167.276 ms`、`input-to-present=194.155 ms`。最小处置：分批/分帧建立图表实例或降低首帧实例数（当前首帧实例数 13→21,116），在真实打包窗口中复测载入，要求 0 次 >100 ms。
2. **冻结/澄清 G10 的“p95 帧时间”口径并补 5000 消息真实窗口交互**：原口径为 p95 ≤16.6 ms，而真实窗口 `present-interval` p95 为 19.2–27.0 ms（外部 CGEvent ~16 ms 注入 + V-Sync）；应用侧帧工作（paint+publish+present）中位 0.8–3.7 ms。需 lead 记录口径修订（明确测的是应用侧帧工作还是呈现间隔），并用真实输入/无注入节奏的证据重测；同时补真实窗口的 5000 消息滚动、搜索、视图切换（含真实鼠标/键盘）与 >100 ms 卡顿计数、p95。未澄清前按未达标处理。
3. **补齐 G9 的窗口线程与真实串口证据**：在真实 Viva 窗口 + 真实 PTY/CH340 上跑 1 MiB/s × 10 分钟（若用虚拟串口/PTY 必须标注），记录 UI 心跳/帧间隔最大值与吞吐；**要求窗口线程单次阻塞 <16 ms**。排查探针 `Feed` max 28.8749 ms 与 25.166–29.360 ms GC 停顿桶（共享宿主负载/OS 抢占/GC），必要时减少分配后重测。
4. **补齐 G11 8 小时浸泡**：按冻结协议运行（多会话反复连接/断开/录制/下发），每 5 分钟采样物理足迹、GC 后 HeapAlloc、goroutine、FD，记录 GC 次数与 STW p50/p95/max、堆 profile；停载 60 s 后 goroutine/FD 回基线 +5；末 4 h 无单调增长；>100 ms 卡顿为失败。
5. **补齐 G4**：启动 3 s 后以 1 s 间隔连续 3 次 `ps -o %cpu=` 每次 ≤1.0%；Windows Private Working Set / Linux PSS 口径同步记录。
6. **在真实集成会话冻结 G6 最终门禁**：用 P0 集成后的真实会话（不是 `m0probe` 探针页）加载 5000 消息 + 200k 波形 + 5000 行终端，记录 GC 后 heap、footprint 峰值并冻结为最终门禁；解释 headless 组合页峰值 84.84 MiB 与原临时 80 MiB 上限的差异，给出最终数字与余量。
7. **修复 M0 缺陷（P0 准入门槛，闭环前不得进入 P0）**：
   - cvt IL/DL 偏移滚动区光标：上游修复/重锁版本或 `internal/terminal` 适配层补丁，把 `TestKnownCvtILDLMarginCursorDefect` 转为回归；
   - 外壳组合中点“发送”/失焦提交原始拼音：改用 `ui.Field` 或自绘控件/IME guard，确保未确认组合不发送、失焦不落地拼音；
   - 终端内嵌 preedit 仅首字符：按组合宽度扩展 `TextInput.Bounds` 或请上游按终端网格绘制；
   - 终端失焦残留旧组合并在下次确认一并提交：失焦时结束/取消 marked text 或加确认守卫，补真机回归。
   - 带入 P0、不单独阻断 Go：tiling Tab 活动块高亮一帧（焦点变化后请求重绘/`FocusedValue`）；终端 Enter 提交原始拼音的语义定案并更新测试金标。
8. **补齐串口真机证据**：CH340 TX/RX 回环或对端 MCU 字节一致、RTS→CTS 与 DTR→DSR 回环/示波器、TX Break 250 ms 电气观测、真实拔线→重新枚举→重连时延、DTR/RTS 重放、运行时错误分类；Windows/Linux 串口运行。
9. **补齐平台认证**：macOS 12 真机、干净机器、真实浏览器下载隔离；Windows 构建 NSIS + Windows 10/11 安装/启动/SmartScreen/CPU 光栅/串口/对话框/卸载；Ubuntu 22.04/24.04/26.04 的 dpkg 安装、X11/Wayland 启动、IME、剪贴板、文件对话框/通知（含最小依赖）、串口、卸载。未认证平台不得发布。
10. **再次复判**：以上完成后（或达到 lead 认可的阶段性证据后）重跑 `go test ./... -count=1`、`go test -race ./... -count=1`、`go vet ./...`、`go tool viva vet ./...`，更新本记录。只有在已验证的 macOS 平台 M0 关键项/冻结门禁全部有证据且未发现关键能力失败、缺陷闭环后，才可改判 **Go** 并进入 P0；若验收出现关键能力失败，按规格停止项目，不改换第二个原生框架重试。

## Ticket 08 验收项复判

| # | 票面验收项 | 复判状态 | 依据 |
| --- | --- | --- | --- |
| 1 | 01 到 07 每项都有产物、测量与通过或失败的结论，缺口逐项列出 | **已满足（本记录 + 新证据）** | 原逐票汇总保留；新证据见复判各节，未认证/失败/缺口分列 |
| 2 | 性能门槛按旧版基线校准并冻结，包含包体积、冷启动与热启动、单会话内存、1 MiB/s 输入、200k 波形与 5000 消息和终端行的指标 | **部分满足，仍未完成** | macOS 旧版基线已取得：DMG 104,306,515 B、冷 2,619.42 ms、热 925.85 ms、整树 footprint 251 MB、CPU≈0%；G1–G3 已对照旧版且达标；G5 已对照；但 G6 最终门禁未在真实集成会话冻结、G9 窗口线程/真串口未认证且探针 handler max 28.875 ms >16 ms、G10 未达标（含 194.155 ms 首帧卡顿与原口径 p95）、G11 未测；Windows/Linux 旧包缺失，未校准 |
| 3 | 列出已验证平台与未认证平台；未认证平台不得发布，关键能力在已验证平台失败时给出停止结论 | **已列出；停止条款未触发** | 平台表：macOS 27.3.1 部分已验证、macOS 12–26/Windows/Ubuntu 未认证；未发现已验证平台关键能力失败，故不触发停止；未认证平台不得发布 |
| 4 | 形成明确的 Go/No-Go 记录；通过后才允许开始任何 P0 功能工作 | **已记录：No-Go** | 结论见本节；未开始任何 P0 实现 |

## 复判证据索引与复现

**新证据（均在 `docs/m0/` 下）：**

- 真实 IME：[ticket-01-ime-verification.md](ticket-01-ime-verification.md)（「解锁后复验」）与 [artifacts/ticket-01/ime/unlocked/](artifacts/ticket-01/ime/unlocked/)；[ticket-03-terminal-pty-vim.md](ticket-03-terminal-pty-vim.md)（「解锁后真机复验」）与 [artifacts/ticket-03/ime-clipboard/](artifacts/ticket-03/ime-clipboard/)。
- 真实窗口：[real-window-verification.md](real-window-verification.md) 与 [artifacts/real-window/](artifacts/real-window/)（tiling/terminal/waveform/gatekeeper/packaging）。
- Gatekeeper 与打包：[gatekeeper-adhoc-verification.md](gatekeeper-adhoc-verification.md)、[artifacts/ticket-07/gatekeeper-adhoc/](artifacts/ticket-07/gatekeeper-adhoc/)、[ticket-07-platform-packaging.md](ticket-07-platform-packaging.md)（更新后的 §2.3、§11）。
- 负载与吞吐：[m0-load-probe.md](m0-load-probe.md) 与 [artifacts/m0-load-probe/](artifacts/m0-load-probe/)。
- 旧版基线：[old-electron-baseline.md](old-electron-baseline.md) 与 [artifacts/old-baseline/](artifacts/old-baseline/)。
- 本轮复判测试日志：[artifacts/rejudge/](artifacts/rejudge/)（`environment.txt`、`go-test.log`、`go-test-race.log`、`go-vet.log`、`viva-vet.log`）。

**复现命令（`native/` 下，测得于 `57fc510`）：**

```sh
go test ./... -count=1
go test -race ./... -count=1
go vet ./...
go tool viva vet ./...
```

以上四条均 exit 0（`go vet` 与 `viva vet` 无输出）。本轮未改应用代码、未改旧 JS/Vue 或旧数据、未推送、未删除工作树、未改 `.scratch/` 与 ticket 文件；复判工作树为 `go-viva-rejudge`（从 `go-viva-integration` @ `57fc510` 建立），完成前再次合入 `go-viva-integration`。
