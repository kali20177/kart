# 真实窗口 / GPU 帧节奏 / 交互与 Gatekeeper 首次放行复验（M0 补充）

- 日期：2026-12-31 20:21–20:57 CST（桌面已解锁，无锁屏）
- 机器：Apple M2（arm64），macOS 27.3.1（Build 26C91，Darwin 27.3.0），1920×1080 显示器、1× 缩放
- Go：`go1.27.5 darwin/arm64`；Viva：v0.7.3（`go.mod` 锁定）
- 分支：`go-viva-realwin`，起点与验证时 `go-viva-integration` 均为 `52a814b`；未改产品代码、旧 JS/Vue、`.scratch/` 与 ticket 文件；本文档与 artifacts 之外的改动仅是 4 个 ticket 结果文档里的未认证表述更新
- 环境、前台应用与电源状态：`artifacts/real-window/baseline.txt`。测试前前台为 Google Chrome；结束时已退出所有原型与系统设置窗口，并恢复 Chrome 前台，临时 Gatekeeper 副本已删除
- 操作通道：`CGEvent`（HID tap）做鼠标点击/拖拽/滚轮/键盘，`screencapture -l <windowid>` / `-x` 截图，`CGWindowListCopyWindowInfo` 取窗口 bounds，`VIVA_TRACE=1` 收集 Viva 内置逐帧追踪，`footprint`/`ps` 采样内存与 CPU。未改系统安全设置、未改输入源

## 测量口径与局限（先看）

- **帧追踪来自 Viva 内置 `VIVA_TRACE=1`**（`internal/frametrace`，macOS 窗口在真实 `CAMetalLayer` 上运行）。每帧记录 `reason`、`passes`、`paint`（页面声明+布局+Canvas 录制）、`publish`、`present`（交给平台到呈现完成）、`input-to-present`、`present-interval`（首个变化帧之后，相邻变化帧的呈现间隔）。这些是应用侧的真实窗口帧时间，**不是**屏幕光学/采集卡测量；`present` 含 Metal 提交与显示路径，`present-interval` 受显示刷新、V-Sync 与注入事件节奏共同约束。
- **输入由外部 CGEvent 注入**（每次 `usleep(16000)` 约 16 ms，实测到达间隔略高，约 14–19 ms），所以 `present-interval` 的中位数主要反映注入节奏 + V-Sync 锁定；判断是否掉帧看「注入事件数 ≈ 变化帧数」、`paint/publish/present` 是否远超 16.6 ms，以及 p95/max。所有数字只来自一次会话、短时采样，不是 8 小时长稳。
- 截图是 `screencapture -l` 窗口图（含系统阴影边距，窗口内容区在图中偏移 (56,70)）；Gatekeeper 截图做了裁剪并裁掉桌面其他内容。
- 波形与终端的内存/CPU 采样时 `VIVA_TRACE=1` 常开（会在 stderr 写帧日志，带来少量额外开销）；数值不能与 ticket 03 里关闭追踪的 57 MB 直接对比。

## Ticket 02：平铺容器真实窗口

构建：`cd native && go build -o build/proto-tiling ./cmd/proto-tiling`（10,762,642 B 级原型）；启动：

```sh
KART_TILING_STATE="$PWD/build/realwin/tiling-state.json" VIVA_TRACE=1 ./build/proto-tiling
```

窗口：CoreGraphics `x=480 y=125 w=960 h=672`（内容 960×640），标题 `KART 平铺容器原型`，layer 0、on-screen。默认渲染路径的进程映射里有 `Metal.framework`、`AGXMetalG14G.bundle`、`IOGPU.framework`、`IOAccelerator` 与 Metal shader 缓存（`tiling/tiling-vmmap-gpu.txt`），确认起的是 GPU/Metal 窗口而非 CPU 光栅。

### 拖动分割线（5 次，鼠标真实拖拽）

| 操作 | 注入 | 状态文件结果 | 变化帧数 |
| --- | --- | --- | --- |
| 根分割线右拖 +120 px | 48 步 / 约 700 ms | `ratio=0.6760504201680673`（=0.55+120/952） | 50 |
| 根分割线左拖 −260 px | 60 步 / 约 900 ms | `ratio=0.4029411764705883` | 62 |
| 右列纵向分割线下拖 +90 px | 40 步 / 约 600 ms | `right.ratio=0.6551724137931034`（=0.5+90/580） | 43 |
| 根分割线强拖到最左（越过最小宽度） | 40 步 / 约 600 ms | `ratio=0.18907563025210083`（=180/952，钳制） | 34 |
| 根分割线强拖到最右 | 50 步 / 约 700 ms | `ratio=0.8109243697478992`（=772/952，钳制） | 38 |

状态 JSON 由原型在拖动**释放时**原子写入，比例与公式逐一吻合；拖动过程中的每帧都变化。5 次拖动中发生可见变化的 227 帧（`tiling-trace.log`）：

| 指标 | p50 | p95 | max | mean |
| --- | --- | --- | --- | --- |
| paint | **0.072 ms** | 0.159 ms | 10.369 ms（含开始/结束结构帧） | 0.198 ms |
| publish | 0.016 ms | 0.033 ms | 0.877 ms | 0.029 ms |
| present | **0.561 ms** | 0.952 ms | 11.679 ms | 0.709 ms |
| input-to-present | **0.800 ms** | 7.673 ms | 37.958 ms（拖拽起止的边界帧） | 1.806 ms |
| present-interval（<100 ms） | **16.918 ms** | 23.839 ms | 94.647 ms（边界） | 18.940 ms |

结论：真实 Metal 窗口下拖拽重排+重绘的中位呈现间隔 16.9 ms（≈59 Hz），每输入帧对应一帧输出，页面 paint 中位 0.07 ms、present 0.56 ms，**没有可感知卡顿或掉帧积压**；首尾结构帧（慢的一帧 paint 10.4 ms）是拖动开始/结束的命中区与状态重建，肉眼不可感。截图：`tiling-01-window.png`（初始）、`tiling-02-drag-right.png`、`tiling-04-drag-vertical.png`、`tiling-05-clamp-left.png`、`tiling-06-clamp-right.png`。

### 关闭/重开、空态、重置与重启恢复

- 在波形块点「写入波形数据」→ `业务数据：1 条`；点 `关闭波形`：状态 `waveform.closed=true`、`active=terminal`、右列由终端占满，工具栏出现 `重开波形`（截图 `tiling-19-waveform-closed.png`）。
- 点 `重开波形`：`active=waveform`，回到右上槽位，`业务数据：1 条` 仍显示（截图 `tiling-20-waveform-reopened.png`）。
- 依次关闭波形、终端、消息（消息块全宽时关闭按钮移到工具栏最右，坐标随之变化）：三块 `closed=true`、`active=""`，空态显示「当前没有打开的视图」、说明文字与三个重开按钮（`tiling-23-empty-state.png`）；在空态点 `重开波形`，只显示波形块且 `active=waveform`（`tiling-24-empty-reopen-waveform.png`）。
- `重置布局` 后状态回到 `root.ratio=0.55`、`right.ratio=0.5`、`active=messages`。
- 重启恢复：先设置 `root.ratio=0.655042…`（+100 px 拖动）、关闭波形、`active=terminal`，结束进程后用同一 `KART_TILING_STATE` 重新启动（`tiling2-trace.log`）：新进程首帧即恢复 `active=terminal`、波形隐藏且右列被终端占满、分割线在拖后位置，工具栏显示 `重开波形`（`tiling-26-restored.png`）。状态 JSON 见 `tiling-state-pre-restart.json`。

### 焦点与活动块（真实窗口的实测与一个细微发现）

- 点击块内容立即切换活动块：点波形内容 → `active=waveform`、蓝色标题栏与 `活动块：波形`；点终端内容 → `active=terminal`。
- 点击块的 `关闭…`/`写入…` 按钮使该块成为活动块，关闭活动块后活动块移到下一可见块（与设计一致）。
- 模态框：点 `关于平铺` 打开，焦点在 `关闭弹窗`（截图为蓝色焦点环），Tab 循环不逃出；`Esc` 关闭后焦点归还到 `关于平铺`——随后按一次 Tab 焦点落到 `关闭消息`（与文档记录的焦点顺序一致，截图 `tiling-12-tab-after-esc.png`）；用 `关闭弹窗` 按钮关闭时 `active` 保持原块（`terminal` 复测），活动块不变。
- **发现（仅记录，未改代码）**：键盘 Tab 改变焦点后，焦点环当帧就到新控件，但活动块高亮/工具栏文字**落后一帧**（需要下一次重绘才生效）。证据：`VIVA_TRACE` 中 Tab 帧（frame 323）`reason=key ... changed=23`，但共享状态文件仍是 `active=terminal`；下一次按键帧（frame 325）`applyFocusToActive` 才把 `p.focus`（上一次 settle 写入的 `close:messages`）应用为 `active=messages`。根因是 Viva `FocusBind` 在 paint 结束的 `settleFocus` 才把焦点写回 `p.focus`，而原型在 `Page()` 开头调用 `applyFocusToActive`——headless 测试通常会再驱动一帧，所以此前用例都通过。真实窗口中快速 Tab 时，标题栏蓝色高亮会慢一拍，再有任何一次重绘即追上；这不影响点击关闭/重开/写入，也不影响模态框焦点归还。建议 P0 在容器组件里于焦点变化后请求一次重绘（或使用 `FocusedValue` 在丢弃前一帧同时更新活动块）。

## Ticket 03：终端真实窗口

构建 `go build -o build/proto-terminal ./cmd/proto-terminal`；启动：

```sh
KART_PROTO_SHELL=/bin/sh KART_PROTO_ARGS=-i VIVA_TRACE=1 ./build/proto-terminal
```

窗口 `x=510 y=125 w=900 h=672`（内容 900×640），标题 `KART 终端原型`，状态行 `主屏 · 98×34`（PTY 经真实 go-pty）。

### 真实键盘/鼠标下的内容与交互

- CGEvent 真实键盘输入 `echo HELLO-REALWIN-123` + Return：回显并输出 `HELLO-REALWIN-123`（`term-02-echo.png` 在 build 目录，归档略）。
- 16 色/粗体/256 色/真彩：`printf` 输出 `KART-COLOR`（红 `RED`、绿 `GREEN`）、`IDX46`、橙色 `TRUECOLOR` 均按色渲染（`term-03-color.png`）。
- 中文/日文/全角/emoji：`中文全角测试 日本語 😀 emoji-WIDE` 正确显示，无重叠/裂字（`term-04-wide.png`）。
- **真实窗口内驱动 vim 9.1**：`vim -u NONE -N -n -i NONE build/realwin/vim-test.txt` 进入 alt-screen，状态行 `alt-screen · 98×34`，显示 `VIM-FILE-CONTENT 中文行` 与 `second line`（`term-05-vim.png`）；`i` 后输入 `KART-VIM-中文` 显示在首行且块光标落在「文」上（`term-06-vim-insert.png`）；`Esc` + `:q!` 退出，状态行回 `主屏 · 98×34`，shell 提示符与已有输出恢复（`term-07-after-vim.png`）。
- **真实窗口内驱动 nano**：`nano build/realwin/nano-test.txt` 进入 alt-screen（`UW PICO 5.09`、文件名与 `NANO-FILE-CONTENT 中文行`、底部 `^G Get Help … ^X Exit`，`term-08-nano.png`）；`Ctrl+X` 退出并恢复主屏（`term-09-after-nano.png`）。注：本机 `/usr/bin/nano` 仍是 UW PICO 5.09，不是 GNU nano。
- **5000 行彩色/中文/emoji 文本**：脚本输出 5040 行（每行 16 色序号、真彩 `TRUECOLOR-n`、中文、emoji、粗体青色 `OK`），真实窗口渲染完成（`term-10-load5k.png`，状态行 `主屏 · 98×34`）。随后 60 次滚轮上滚 → 状态行 `回滚 180/5000`（`term-11-scrolled-up.png`），再 120 次上滚继续回看；点击 `回到底部` 回到末尾（状态 `已回到底部`、`term-13-bottom.png`）。
- 滚轮输入为约 60 Hz 注注入（每次 `wheel1=+40`，实测事件间隔约 16 ms）；在波形原型中滚轮方向相反（正值为放大），见 ticket 04。这是 CGEvent/Viva 的符号约定差异，不是功能缺陷。

### 帧耗时与滚动流畅度（真实窗口，VIVA_TRACE）

| 阶段 | 帧数 | paint p50 / p95 / max | publish p50 / p95 | present p50 / p95 | input-to-present p50 / p95 | present-interval p50 / p95 |
| --- | --- | --- | --- | --- | --- | --- |
| 60+120 次滚轮回看 | 180 | **0.510** / 0.990 / 5.806 ms | 0.132 / 0.193 ms | 0.783 / 1.170 ms | **1.611** / 2.459 ms | **18.186** / 24.431 ms（剔除两段闲置间隔） |
| 5040 行彩色宽字符渲染（14 帧） | 14 | 0.358 / **6.531** / 10.933 ms | 0.151 / 0.888 ms | 9.765 / 12.949 ms（max 22.318） | 24.169（1 帧） | 13.329 / 27.027 ms |
| 全部帧（去掉首帧 open） | 233 | 0.505 / 1.284 / 10.933 ms | 0.133 / 0.243 ms | 0.784 / 9.354 ms | 1.619 / 4.404 ms | 18.058 / 24.619 ms |

- 滚动时 `paint` 中位 0.51 ms、`present` 0.78 ms、`present-interval` 中位 18.2 ms（p95 24.4 ms，由注入节奏与 V-Sync 决定），180 次滚轮产生 180 帧，回看位置与状态行同步；**未见明显卡顿或丢帧**。
- 5040 行负载时最慢的帧是输出过程中的 1 帧 `paint=10.93 ms / present=22.32 ms`，其余 13 帧 `publish/present` 正常——真实窗口能跟上（注入耗时本身约 4 s，包含 shell 循环生成文本的时间）。
- 与 ticket 03 的 headless 口径对比：headless 纯重绘 p50 约 0.26–0.30 ms、p95 约 0.55–1.02 ms（不含 GPU 提交/呈现）；本机真实窗口（含 Metal `present`）p50 分别为 paint 0.51 ms、present 0.78 ms，数量级一致，真实呈现预算充裕。

### 内存/CPU（VIVA_TRACE 开启）

| 场景 | phys_footprint | peak | RSS | 空闲 CPU |
| --- | --- | --- | --- | --- |
| 启动真实 PTY，运行 vim/nano/颜色/中文并输出 5040 行后 | **67 MB** | 97 MB | 23,168 KB（约 22.6 MiB） | 3 秒采样 `ps %CPU=0.0` |

说明：ticket 03 文档在关闭追踪时的对应值为 57 MB / peak 66 MB；本次开启 `VIVA_TRACE` 且运行了较重的输入/滚动，**不能**把 67 MB 与 57 MB 的差异当作回归。原始输出 `terminal/terminal-footprint.txt`。

### 仍未认证

- Windows PowerShell/ConPTY、Linux 真实运行与 IME/剪贴板（与 ticket 03 原结论一致）。
- 本次未重做 IME/剪贴板（该部分已在 ticket 03 的「解锁后真机复验」中由真实简体拼音/系统剪贴板验证）；未测日文/韩文真实输入法。
- vim 插入的中文来自 CGEvent Unicode 投递，不是真实中文输入法；真实 IME 已在前一节单独验证。

## Ticket 04：波形真实窗口

构建 `go build -o build/proto-waveform ./cmd/proto-waveform`；启动 `VIVA_TRACE=1 ./build/proto-waveform`。窗口 `x=480 y=125 w=960 h=672`（内容 960×640），标题 `KART 波形原型`；初始空态「空数据：尚未收到可解析的采样」（`wave-01-empty.png`）。

### 200k 演示数据、60 Hz 重绘与缩放/平移

1. **载入 200000 点**：点 `载入演示数据` → 状态行 `点数：200000 / 200000 丢弃：0 窗口：5000 点`，三通道 `Sin`/`Cos`/`Pressure` 自动出现复选框，孤立 `Pressure=1400` 尖峰可见（`wave-02-demo200k.png`）。
   - **首帧一次性卡顿（已修复，见 [waveform-first-frame-fix.md](waveform-first-frame-fix.md)）**：`VIVA_TRACE` frame 7 `paint=167.276 ms publish=4.369 ms present=22.272 ms input-to-present=194.155 ms`，实例数由 13 增至 21,116（`changed=21108`），`passes=2`。后续定位表明 `paint` 是 event pass 与图表重绘两次页面绘制之和，且 event pass 的 `Clicked()` 回调内同步执行了 200,000 行演示文本的生成与解析：headless 实测 `LoadDemoData()` 单独耗时 132.6–136.2 ms（文本生成 54.3–61.0 ms、解析+追加 87.6–90.7 ms、200 次 refresh 约 0.05 ms），而载入后首次图表 `Driver.Paint` 仅 6.7–7.4 ms、`present` 4.0–6.8 ms；因此“这是把选中的 5000 点窗口首帧建实例/上传一次的成本”的归因不完整，主因是窗口线程上的同步文本往返。后续修复把演示数据直接写入已解码列（`Stream.AppendSamples`），同一驱动脚本、960×640 真实窗口 5 次复验：首帧 `paint` 11.2–20.9 ms（中位 14.6）、`input-to-present` 22.5–35.4 ms（中位 23.5）、`present` 3.5–9.5 ms，无 >100 ms 帧；稳态 60 Hz 指针重绘与缩放/暂停拖拽亦未退化（详见该文与 `artifacts/waveform-fix/`）。
2. **60 Hz 指针移动重绘**（移动 240 步，每步约 16 ms，覆盖 200k 环上的绘图区；每帧仍执行 `drawChart`，Viva 保留图表路径，仅游标/读值变化）：变化 238 帧（frame 9–246）

   | 指标 | p50 | p95 | max | mean |
   | --- | --- | --- | --- | --- |
   | paint | **1.662 ms** | 2.009 ms | 7.067 ms | 1.704 ms |
   | publish | 0.637 ms | 0.899 ms | 1.115 ms | 0.674 ms |
   | present | **0.340 ms** | 0.500 ms | 1.807 ms | 0.364 ms |
   | input-to-present | **2.848 ms** | 3.493 ms | 8.135 ms | 2.922 ms |
   | present-interval | **18.532 ms** | 24.596 ms | 32.376 ms | 18.727 ms |

3. **滚轮缩放（真实改变图表路径）**：20 次滚轮（每次 16 ms），`窗口：1698 点，缩放中`，工具栏出现 `重置缩放` 与 `回到最新` 的前置控件（`wave-05-zoomed-in.png`）；19 个变化帧（有一次合并/无变化）：

   | 指标 | p50 | p95 | max | mean |
   | --- | --- | --- | --- | --- |
   | paint | **1.026 ms** | 1.381 ms | 4.317 ms | 1.180 ms |
   | publish | 1.468 ms | 1.984 ms | 2.576 ms | 1.487 ms |
   | present | **1.211 ms** | 2.095 ms | 3.053 ms | 1.306 ms |
   | input-to-present | **3.981 ms** | 5.115 ms | 10.311 ms | 4.154 ms |
   | present-interval | **17.906 ms** | 21.536 ms | 21.601 ms | 17.157 ms |

   缩放时每帧重建约 9,000 个图表实例（`changed=~9000`），仍保持 ~18 ms 呈现节奏；单帧最慢 present 约 2.1 ms（p95）。
4. **暂停回看 + 拖拽平移 + 恢复**：点 `暂停回看` → 状态 `已暂停（回看中）`；在绘图区向右拖 60 步（从最新位置向历史回看）：状态 `窗口：1698 点，回看 386 点，缩放中`，工具栏出现 `回到最新`（`wave-09-paused-pan-right.png`）。59 帧：

   | 指标 | p50 | p95 | max | mean |
   | --- | --- | --- | --- | --- |
   | paint | **0.812 ms** | 0.977 ms | 8.680 ms | 1.067 ms |
   | publish | 0.964 ms | 1.256 ms | 4.640 ms | 1.026 ms |
   | present | **0.901 ms** | 1.532 ms | 4.590 ms | 1.081 ms |
   | input-to-present | **2.842 ms** | 6.253 ms | 16.681 ms | 3.422 ms |
   | present-interval（<100 ms） | **13.982 ms** | 19.218 ms | 75.122 ms（首帧边界） | 16.208 ms |

   向右拖为空操作（处于最新位置），向左拖只向历史方向移动（`dx>0` 增大回看偏移）；这是原型既定的拖拽方向语义。点 `恢复实时` 回到最新并显示橙色虚线 `恢复断点`（`wave-10-resumed2.png`）。拖拽/缩放/恢复期间未见卡顿；首帧 `paint=8.68 ms` 是拖拽起始的结构帧。

### CPU 与内存（真实窗口，VIVA_TRACE 开启）

| 场景 | 采样/结果 |
| --- | --- |
| 240 步 (~4.58 s) 60 Hz 指针重绘期间 CPU | `ps cputime` 0.85 s → 1.74 s，delta 0.89 s / 4.58 s ≈ **19.4%**（单进程单核百分比口径，含 `VIVA_TRACE`） |
| 运动后 footprint | **83 MB** phys_footprint，peak 85 MB（`waveform-footprint.txt`） |
| 全部交互结束、空闲 3 s | **69 MB** phys_footprint，peak **90 MB**；`ps RSS=12,880 KB`，空闲 `%CPU=0.0` |

说明：footprint 采样有波动（同一进程 69–83 MB），以峰值 90 MB 为准；200k × 3 通道环形缓冲理论内存 6.4 MB（ticket 04 已测），其余为 Viva/Metal/追踪开销。无 8 小时长稳/泄漏结论。

均满足 60 Hz 预算（16.6 ms/帧）：最重的稳态改变路径帧（缩放/平移重建 ~9k 实例）`paint+publish+present` 中位约 0.8–3.7 ms，`present-interval` 稳定在注入节奏（14–18 ms 中位、p95 19–22 ms）。注：`present-interval` 是相邻非空帧呈现时刻之差，包含输入注入/空闲等待与 V-Sync/显示刷新，不等同纯帧渲染成本；G10 指标映射与统一帧口径（`paint`/`publish`/`present`/`input-to-present` 的定义与建议）见 [waveform-first-frame-fix.md](waveform-first-frame-fix.md)。

## Ticket 07：交互式 Gatekeeper 首次放行复验

用 `native/scripts/package-macos.sh` 在本分支（`52a814b`）重新产出未签名 DMG：

- DMG `native/build/packages/kart-0.1.0-darwin-arm64.dmg`：**3,867,715 B**，SHA-256 `e339c19d5025fd57ddc2d108dafd9eefb66c2138369c29b2a3786c9515643839`；KART.app 7,996,140 B，可执行文件 7,750,386 B（SHA-256 `05764d4d83d45d939474f3f8927242c8d137de5768f12c33ce9cf97e4eeb6b4c`）；manifest `signed=false, notarized=false`。
- `spctl --assess --type execute --verbose=4 KART.app`：exit 1，`code has no resources but signature indicates they must be present`；`codesign -dv`：`Format=app bundle`, `flags=0x20002(adhoc,linker-signed)`, **`Identifier=a.out`**, `Info.plist=not bound`（与 ticket 07 原记录一致）。
- 复制流程：挂载 DMG → `ditto` 复制 `KART.app` 到 `/tmp/kart-gk-realwin.uRZbaZ/quarantine/` → `xattr -w com.apple.quarantine "0083;1798721561;KART-realwin;" KART.app`；`xattr -l` 显示 provenance + quarantine（可执行文件本身无 quarantine，bundle 带即可触发评估）。

实测（截图与日志在 `artifacts/real-window/gatekeeper/`）：

1. `open -n <quarantine>/KART.app` 返回 exit 0；3 秒后进程表出现 `…/T/AppTranslocation/93DAA2FF-E4A9-4D09-81A3-34ACD4AF5793/d/KART.app/Contents/MacOS/kart`，但 **CGWindowList 对该 pid 没有任何在屏窗口**；同时屏幕上出现 `CoreServicesUIAgent` 的 410×366 窗口（layer 8，屏幕坐标 x=755 y=164）。
2. 截图为中文系统提示：**「“KART.app”已损坏，无法打开。你应该将它移到废纸篓。“qi083”于未知日期下载了此文件。」**，按钮只有 **`取消` / `移到废纸篓`**，**没有「仍要打开」（Open Anyway）**（`gk-01-dialog-text.png`）。
3. 用 CGEvent 点击 `取消`：对话框关闭，KART 进程随即消失，全程未出现 KART 窗口。
4. 打开「系统设置 → 隐私与安全性」，滚动到「安全性」区域：可见 `允许以下来源的应用程序: App Store 与已知开发者`、`文件保险箱`、`后台安全改进`、`锁定模式`、`高级…`，**没有 KART 的「已阻止使用…」条目，也没有「仍要打开」按钮**（`gk-04-privacy-security-security-section.png`）。

**结果与原因**：本构建在带隔离属性首次打开时被 Gatekeeper 明确拦截；因为 Viva 未签名 bundle 的可执行文件只有 linker ad-hoc 签名且 Info.plist 未绑定，macOS 将其判定为「已损坏（签名无效）」而不是「无法验证开发者」，所以**不提供也不存在「仍要打开」路径**——用户无法通过右键打开或系统设置放行（移到废纸篓是唯一非取消选项）。此前 ticket 07 在无交互 GUI 会话中观察到「带隔离属性仍被 open 启动（AppTranslocation）」，本次带 GUI 的真实 `open` 得到的是拦截对话框；两者差异可能来自 GUI LaunchServices 的评估/缓存状态，不能推广为「不会拦截」。**交互式首次放行（仍要打开/右键打开）未认证：系统没有给出该路径**；要验证该路径，产物至少需要有效的 bundle ad-hoc 签名（`codesign --force --deep --sign - KART.app`）使系统提示为「无法验证开发者」，或按发布要求做 Developer ID 签名与公证；本次未改包、未改系统安全设置。

- 未认证/未测：macOS 12 真机（本机 27.3.1）、macOS 13–26、干净机器、经浏览器真实下载产生的隔离属性、Windows/Linux；签名/公证后的行为。
- 清理：临时 DMG 挂载已卸载、`/tmp/kart-gk-realwin.*` 已删除；系统设置已退出；未永久更改任何安全设置。

**同日后续（ad-hoc 重签修复）**：本节的「已损坏」问题已在后续分支修复——`package-macos.sh` 在注入声明后对最终 `.app` 做 ad-hoc 重签（`codesign --sign -`，非 Developer ID、不公证）。重建 DMG 3,822,711 B（SHA-256 `783e4c85…`）；隔离首次打开弹窗变为「未打开“KART.app”——Apple 无法验证…」，点「完成」后系统设置出现「仍要打开」，确认后再次 `open -n` 可见 720×592 的 KART 在屏窗口。详见 [gatekeeper-adhoc-verification.md](gatekeeper-adhoc-verification.md)（证据 `docs/m0/artifacts/ticket-07/gatekeeper-adhoc/`）。`spctl` 仍拒绝，macOS 12 真机等仍未认证。

## 收尾与清理

- 三个原型进程均已退出（`pgrep proto-*` 无结果），`System Settings` 已退出，前台已恢复为 Google Chrome。
- `native/build/` 为 git 忽略目录，保留构建产物（三个原型二进制、`build/packages/` 的 DMG 与 evidence、`build/realwin/` 原始截图与完整 trace）；可复核的长期证据已复制到 `docs/m0/artifacts/real-window/`。未删除不被允许的工作树或 ticket 状态。
- 未改产品代码；唯一代码/行为相关发现（tiling 键盘焦点活动块滞后一帧、波形载入首帧 167 ms）已记录在本文，供 P0 处理。其中波形载入首帧已在后续 [waveform-first-frame-fix.md](waveform-first-frame-fix.md) 修复（真实窗口首帧 paint 11–21 ms / input-to-present 22–35 ms）。
- 完成前已 `git merge go-viva-integration`（合入 `92e467a` 的 m0-load-probe 基线，合并提交 `48f802b`），合并后在 `native/` 重跑 `go test ./... -count=1`：全部包通过（e2e 13.2 s，含 m0probe/m0probeui 等 14 个 ok）。

## 证据索引（`docs/m0/artifacts/real-window/`）

| 路径 | 内容 |
| --- | --- |
| `baseline.txt` | 日期、系统、Go、显示器、前台应用与电源状态 |
| `measurements.txt`、`analyze.py` | 由三份 `VIVA_TRACE` 日志重算的统计（可重跑） |
| `tiling/` | 15 张窗口截图、`tiling-trace.log`、`tiling2-trace.log`、`tiling-session.log`、重启前状态 JSON、`tiling-vmmap-gpu.txt` |
| `terminal/` | 11 张窗口截图、`terminal-trace.log`、`terminal-session.log`、`terminal-footprint.txt` |
| `waveform/` | 7 张窗口截图、`waveform-trace.log`、`waveform-session.log`、`waveform-footprint.txt` |
| `gatekeeper/` | `gk-facts.txt`（quarantine/spctl/codesign）、`gk-open.log`、`gk-01-dialog-text.png`、`gk-04-privacy-security-security-section.png` |
| `packaging/` | 本次 DMG 的 manifest、build log、app/DMG verify、codesign/spctl、复制与窗口冒烟输出 |
