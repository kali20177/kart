# Ticket 08 结果：[M0] Go/No-Go 门槛冻结

- 汇总日期：2026-12-31
- 被测集成提交：`go-viva-integration` @ `bf6362c`（01–07 全部合入）；本工作树分支 `go-viva-t08`，只新增本文件与 `artifacts/ticket-08/`，不改应用代码
- 环境：Mac14,3（Apple M2，arm64）、macOS 27.3.1（26C91）、Go 1.27.5 darwin/arm64、Viva v0.7.3
- 范围：汇总 01–07 的产物、测量与结论；冻结门槛；给出是否进入 P0 的明确判定。未开始任何 P0 实现。

状态标记沿用既有票文档：**【已验证】**本机真实编译/运行并看到结果；**【未认证】**本机未在真实系统/对应平台执行；**【失败】**已复现的功能失败；**【缺口/未测】**M0 要求的证据尚未产生。

## 判定：**No-Go（M0 尚未通过；暂缓进入 P0，待补齐验证后复判）**

**依据：**

1. **已验证平台（macOS arm64）上的原型与自动化证据全部通过，未发现“已验证关键能力失败”。** 01–07 的 `go test ./...`、`go test -race ./...`、`go vet`、`go tool viva vet` 在集成尖端 `bf6362c` 通过；Viva 外壳/主题/CPU 光栅、平铺容器、cvt 终端 + 真实 vim/nano、200k 点波形、串口状态机 + 虚拟串口重连、MCP 最小服务、macOS DMG 打包与启动性能基线都有可复核产物。
2. **但 M0 票面要求的关键真机/真实系统验证尚未执行，不能把未认证写成通过。** 已验证平台自身仍有：真实系统中文 IME（ticket 01/03）、真实系统剪贴板与鼠标粘贴（ticket 03）、真实窗口交互与 60Hz/GPU 呈现（ticket 02/03/04）、真实 CH340 对端电气观测与物理拔线重连（ticket 05）、交互式 Gatekeeper 首次放行与 macOS 12 真机（ticket 07）未认证；Windows 10/11（NSIS 未构建、未安装运行）与 Ubuntu 22.04/24.04/26.04（deb 已交叉构建、未安装运行，X11/Wayland 未验证）整平台未认证。
3. **性能门禁尚未全部冻结/验证。** 旧版基线只取得 macOS 安装包体积（旧 DMG 104,306,515 B，新 DMG 较其降低 96.29%），**旧版冷/热启动与空闲内存未取得**；1 MiB/s 串口持续 10 分钟、5000 条消息的峰值与交互、8 小时浸泡均未测；5000 条消息负载峰值未记录，因此“加载 5000 条消息、200k 波形、5000 行终端后的峰值冻结为最终门禁”只完成了 200k 波形与 5000 行终端的部分记录。M0 未满足。

**判定边界（与规格/Ticket 08 对齐）：**

- 规格规定“M0 通过后进入 P0”“M0 通过后才允许开始任何 P0 功能工作”。当前结论是 **No-Go，不启动 P0**。
- 规格同时规定“M0 任一项关键能力失败，项目停止，不进入 P0，也不改换第二个原生框架重试”。当前没有已复现的已验证平台关键能力失败，**因此不立即触发停止项目条款**；本记录是“证据未齐、暂缓”，不是“关键能力失败”。若补齐验证后确认任一已验证平台的关键能力失败，则按规格停止项目并维持 No-Go；若补齐且无关键能力失败，复判为 Go 后才能进入 P0。
- 规格的“已验证平台上的阶段推进不受已验证平台之外未认证项影响”不能解除本判定：这里阻塞的还包括**已验证的 macOS 平台自身尚未执行的 M0 验证项**与未冻结的性能门禁，不只是 Windows/Linux 的跨平台项。
- **未认证平台不得发布**；已验证平台也不得把未认证项写成通过。

## 平台认证状态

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

### 冻结门槛与当前证据总表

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

## Ticket 08 验收项对照

| # | 票面验收项 | 状态 | 依据 |
| --- | --- | --- | --- |
| 1 | 01 到 07 每项都有产物、测量与通过或失败的结论，缺口逐项列出 | **已满足（本记录）** | 上节逐票汇总，全部附相对链接与证据文件；未认证/失败/缺口分列 |
| 2 | 性能门槛按旧版基线校准并冻结，包含包体积、冷启动与热启动、单会话内存、1 MiB/s 输入、200k 波形与 5000 消息和终端行的指标 | **部分满足，未完成** | 门槛表 G1–G5、G7–G12 的数值已冻结，G6 未冻结；macOS 包体积已按旧版校准；启动/内存旧基线未取得；5000 消息峰值未测/未冻结；1 MiB/s 10 分钟与 8 小时未测；G7/G8 的门槛由 M0 实测推导，待集成后复核 |
| 3 | 列出已验证平台与未认证平台；未认证平台不得发布，关键能力在已验证平台失败时给出停止结论 | **已列出；停止条款未触发** | 平台表中 macOS 部分已验证、Windows/Ubuntu 未认证、macOS 12 未认证；当前无已验证平台关键能力失败，故 No-Go 属暂缓；若补齐后失败则按规格停止项目。未认证平台不得发布 |
| 4 | 形成明确的 Go/No-Go 记录；通过后才允许开始任何 P0 功能工作 | **已记录：No-Go** | 判定见文首；未开始任何 P0 实现 |

## 未决/阻塞与补齐顺序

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
