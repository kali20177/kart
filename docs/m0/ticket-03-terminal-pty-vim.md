# Ticket 03 结果：cvt 终端、PTY 与真实 vim 原型（M0）

状态标记沿用探索笔记：**【已验证】** 本机真实编译/运行并看到结果；**【仅文档/源码】** 只读了依赖源码或文档；**【未认证】** 本机未在真实输入法、真实系统剪贴板或对应平台执行。

实测日期：2026-12-31。本页只报告 macOS arm64 的实测；Windows PowerShell/ConPTY 与 Linux 一律未认证（仅有交叉编译通过）。本票不代替 M0 全局判定（串口、波形、打包等由其他票负责）。

## 结论摘要

- 建立了独立于 `cmd/kart` 的终端原型：`internal/terminal`（`charm.land/cvt` v1.1.0 内核 + `github.com/aymanbagabas/go-pty` v0.2.3 PTY 会话）、`internal/ui/terminalview.go`（Viva Canvas 自绘单元格网格、SGR/256/真彩、宽字符、光标、选区、IME 预编辑与剪贴板）、`internal/proto`（页面与工具条）和 `cmd/proto-terminal` 入口。`cmd/kart` 与 ticket 01 的页面、测试未改动。
- 真实 `/bin/sh` PTY 的启动、输入、输出、退出码、`resize`（`stty size` 观察 cols/rows）全部【已验证】；真实 **vim 9.1** 与 **`/usr/bin/nano`**（本机实际是 `pico` 符号链接，UW PICO 5.09）在 PTY 中进入/退出 alt-screen、退出后恢复主屏并继续接受 shell 命令【已验证】。
- cvt 解析基准覆盖光标、滚动区、IL/DL、SGR、256/真彩、反显、粗体、下划线、OSC 标题、宽字符/中文/emoji/组合字符、alt-screen、5000 行 scrollback、回滚与新输出跟随、跨行/宽字符选区；Canvas 无头像素快照覆盖彩色输出、全角中文/emoji、块/下划线光标、选区与 alt-screen【已验证】。
- 中文/日文 IME 在终端聚焦时的组合→提交路径用 headless `compose/type/keys` 与 vivahead 行协议验证：headless 路径下组合中 Backspace/Left/Right/Enter/Esc 不进入 PTY，提交文本进入 PTY【已验证，仅无头】。**macOS 真实窗口 + 简体拼音（SCIM ITABC）已复验【已验证（macOS 实机）】**：候选窗、空格/数字选词、Esc 取消、组合中 Backspace/方向键不泄漏、点击应用内控件不残留均通过；真实 IME 下 Enter 不发送回车而提交原始拼音字母（5 B `nihao`），属于系统 IME 语义。**修复前**限制：终端内嵌 preedit 只显示首字符（Viva v0.7.3 按单格 `Bounds` 裁剪，候选窗正常）；组合中切到其它应用再返回会残留旧组合，下一次确认时把旧候选一并提交。**2026-12-31 23:20 更新**：两项已在代码修复（`Bounds` 扩到光标右侧整行；窗口失焦/失活/同窗口移焦取消组合），headless/vivahead 回归通过；**真机复测待解锁**，见 [ime-defects-fix.md](ime-defects-fix.md)。Windows/Linux 真实 IME 与日文真实输入法仍未认证。
- 选区拖选、Cmd+C 复制、Cmd+V/右键/工具条粘贴、复制全部在 macOS 真实窗口复验通过：真实鼠标拖选高亮、系统 `pbpaste` 与选区字节一致（中文不裂字、无多余换行）、Cmd+V/右键/工具条粘贴到 PTY 的字节与剪贴板精确一致【已验证（macOS 实机）】；Windows/Linux 真实系统剪贴板、系统菜单复制粘贴与其它应用/输入法仍未认证。
- **cvt v1.1.0 偏移滚动区 IL/DL 光标缺陷已修复**：滚动区顶边不为 1 时，CSI L/M（插入/删除行）原先把光标向下移动“顶边行数”（行内容正确）；2026-12-31 以 `native/third_party/cvt` 的本地最小补丁修复并补回归，详见 [cvt-il-dl-fix.md](cvt-il-dl-fix.md) 与“缺失 API、适配与已知缺陷”。没有删掉 vim/alt-screen 或滚动区要求。

## 环境与依赖

| 项目 | 值 |
| --- | --- |
| 机器 | Apple M2，arm64 |
| 系统 | macOS 26/27 系（`uname -r`：`Darwin 27.3.0 … RELEASE_ARM64_T8112 arm64`） |
| Go | `go1.27.5 darwin/arm64` |
| Viva | v0.7.3（精确锁定） |
| 终端内核 | `charm.land/cvt v1.1.0`（直接依赖；锁定版本） |
| PTY | `github.com/aymanbagabas/go-pty v0.2.3`（直接依赖；其 Unix 实现使用间接依赖 `creack/pty v1.1.24`） |
| 颜色/宽度辅助 | `github.com/charmbracelet/ultraviolet v0.0.0-20261216112014-4a8c41abade1`、`github.com/charmbracelet/x/ansi v0.12.1`（cvt 的公开类型依赖，随 cvt 锁定） |
| vim | VIM 9.1（macOS arm64） |
| nano | `/usr/bin/nano -> pico`，UW PICO 5.09（macOS 自带；不是 GNU nano） |

`go.mod` 已由 `go mod tidy` 固化 cvt、go-pty、ultraviolet、x/ansi 为直接依赖，其余为间接依赖；`go.sum` 一并提交。

## 交付物与布局

```text
native/
├─ internal/terminal/
│  ├─ kernel.go        # cvt 适配：互斥锁、Snapshot、调色板解析、选区、滚动、按键/粘贴编码、响应泵
│  ├─ palette.go       # KART 16 色/视口色、PaletteFromTheme、ParseHex
│  ├─ pty.go           # go-pty 会话：真实 PTY、读取/等待/响应回写、Resize、exit code、Close
│  ├─ kernel_test.go   # 解析/光标/滚动区/IL-DL/宽字符/alt-screen/标题/5000 行/选区/按键/响应
│  ├─ pty_test.go      # 真实 shell 输入输出退出码、resize、vim/nano alt-screen、5000 行流、中文选区
│  └─ bench_test.go    # 内核解析/快照基准
├─ internal/ui/terminalview.go  # Viva Canvas 渲染、选区、IME、剪贴板快捷键/右键、光标、滚轮
├─ internal/proto/
│  ├─ proto.go         # 原型页面、工具条、状态行、NewConfig、OptionsFromEnv
│  ├─ proto_test.go    # headless：焦点/角色、真实 shell 输出、拖选/Cmd+C/Cmd+V/右键/工具条、IME 不泄漏、resize
│  ├─ render_test.go   # //go:build vivahead：彩色/中文/光标/选区/alt-screen 像素快照与像素断言
│  └─ metrics_test.go  # 帧耗时与 5000 行 heap 指标（headless layout+paint）
├─ cmd/proto-terminal/
│  ├─ main.go          # 独立入口（不触碰 cmd/kart）
│  └─ vivahead.go      # //go:build vivahead，仅此文件导入 headless/auto
├─ e2e/terminal_vivahead_test.go  # 构建 -tags vivahead 的 proto-terminal，跑真实 PTY/vim/nano/IME 行协议脚本并校验 PNG/PTY 字节
├─ testdata/headless/terminal.txt # 可重放的 vivahead 脚本
└─ scripts/
   ├─ verify-terminal.sh   # 一键验证（测试/竞态/vet/基准/像素/e2e）
   └─ terminal-load.sh     # 5010 行彩色中文负载，供 footprint 测量
docs/m0/ticket-03-terminal-pty-vim.md
docs/m0/artifacts/ticket-03/（PNG、日志、指标、PTY 原始字节）
```

未修改旧 JS/Vue、`.scratch/`、ticket 文件、`cmd/kart` 或 `internal/app` 的现有测试。完成前已 `git merge go-viva-integration`（带入 ticket 02 的 tiling 原型，无冲突）并重跑全部测试、`go vet`、`go tool viva vet` 与 `scripts/verify-terminal.sh`，均通过。

## 复现命令与结果

以下命令都在 `native/` 下执行：

```sh
cd native
./scripts/verify-terminal.sh                 # 全量验证；产物到 build/terminal-verification/
KART_ARTIFACT_DIR="$PWD/../docs/m0/artifacts/ticket-03" ./scripts/verify-terminal.sh
```

| 命令 | 结果 |
| --- | --- |
| `go test ./... -count=1` | PASS（合并 `go-viva-integration` 后 74 个用例，含 ticket 01 原有用例与合并进来的 ticket 02 用例） |
| `go test -race ./internal/terminal ./internal/proto -count=1` | PASS（修复 go-pty 并发 Close 竞态后无 race 报告） |
| `go vet ./...` | 退出码 0，无输出 |
| `go tool viva vet ./...` | 退出码 0，无输出 |
| `go test -tags vivahead ./internal/proto -run TestCanvasPixels -count=1` | PASS，生成 4 张 900×640 PNG 并做像素断言 |
| `KART_ARTIFACT_DIR=../docs/m0/artifacts/ticket-03 go test ./e2e -run TestVivaheadTerminalPrototype -count=1` | PASS，跑真实 PTY 脚本，6 张 900×640 PNG + `ime-raw.txt=="你好日本語"` |
| `go tool viva build` | 成功（`cmd/kart` 仍可构建；本票没有改 viva.toml，原型用 `go build ./cmd/proto-terminal`） |
| `GOOS=windows GOARCH=amd64 go build ./internal/terminal ./internal/proto` | 编译通过（未运行，PowerShell/ConPTY 未认证） |
| `GOOS=linux GOARCH=amd64 go build ./internal/terminal` | 编译通过（未运行，未认证） |
| `./scripts/verify-terminal.sh` | PASS（完整输出归档在 `docs/m0/artifacts/ticket-03/verify-terminal.log`；合并后重跑仍 PASS） |

注：`-race` 查出了一个真实竞态——go-pty 的 `unixPty.Close` 用普通 `bool` 标记 closed，`Session.Close` 与退出等待协程可能同时调用它。`pty.go` 的 `closePty` 用 `sync.Once` 把 PTY 关闭串行化后竞态消失。其余 UI 状态都在窗口线程访问。

## 终端内核能力矩阵（cvt v1.1.0 适配）

| 能力 | 实现/验证 | 结论 |
| --- | --- | --- |
| 光标定位/移动/CUP/保存恢复 | `kernel_test.go: TestCursorMovementVisibilityAndStyle`；cvt `CursorPosition`；Snapshot 光标换算到滚动视图 | 【已验证】 |
| 光标隐藏/显示与样式 | CSI ?25l/h、DECSCUSR（block/underline/bar）→ Snapshot；Canvas 绘制块/下划线/竖线光标并截图像素断言 | 【已验证】；闪烁为静态（见缺陷/限制） |
| 滚动区（DECSTBM）与滚动 | 设置 2..5 行区域、底部换行只滚区域；整屏滚动进入 scrollback | 【已验证】 |
| 插入/删除行（IL/DL） | 区域内容正确移位；`TestILDLInOffsetScrollRegionCursorPosition`、`TestILDLInScrollRegionClearsPendingWrap`、`TestScrollRegionInsertAndDeleteLines` 覆盖偏移滚动区、左右滚动区与 pending-wrap；本地 vendored 补丁见 [cvt-il-dl-fix.md](cvt-il-dl-fix.md) | 【已验证】（本地补丁后） |
| SGR 粗体/斜体/下划线/反显 | Snapshot 标记与解析颜色（反显交换 fg/bg）；渲染 TextRun 权重/斜体/下划线；像素快照验证红色/绿色/橙色与反显文字存在 | 【已验证】；删除线/隐藏/淡显走同一解析与渲染路径并做了单元样式断言（删除线未单独像素断言） |
| 16 色 / 256 色 / 真彩 | 16 色走 KART 主题调色板；`38;5;n`/`48;5;n` ≥16 走 cvt `IndexedColor`（支持 OSC 4 覆盖）；`38;2` RGB 直通；内核测试断言具体 RGB，Canvas 像素断言红/绿/橙与真彩背景 | 【已验证】 |
| 宽字符/中文/emoji/组合字符 | 中文占 2 列 + 0 宽占位；emoji 2 列；`e`+组合重音合为一格；宽字符贴右边自动换行；Canvas 用 `LabelRuns` 按列与 `Cells` 绘制；中文/emoji 行像素断言 | 【已验证】 |
| alt-screen 进出与主屏恢复 | CSI ?1049h/l；cvt 主/副屏隔离，alt 中不滚主屏 scrollback；真实 vim/nano 进出并恢复主屏标记；Canvas 截图 alt-screen 状态 | 【已验证】 |
| 滚动历史 5000 行 | `SetScrollbackSize(5000)`；5015 行后 `ScrollbackLen==5000`，最老保留 `L0013`；回滚到顶、新输出跟随（偏移增长且顶部文本不变）、`ScrollToBottom`、负 Y 选区 | 【已验证】 |
| 选中文本不裂字 | `cvt.Text(start,end)`：宽字符任一格被选即整字；软换行连接；跨屏/scrollback；Snapshot 对宽字符两列同时高亮；真实 PTY 输出中文选区测试 | 【已验证】 |
| OSC 标题 | cvt 仅通过 `Callbacks.Title` 暴露（无 getter）；适配层回调写入内核状态；测试 OSC 2 设置标题、状态行显示、vivahead 等待 `标题：KART 标题` | 【已验证】 |
| 括号粘贴 | `cvt.Paste`：程序开 CSI ?2004h 时包 `\x1b[200~…\x1b[201~`；内核测试验证两种模式；UI Cmd+V/右键/工具条经同一路径 | 【已验证（内核与 UI 调用链）】；真实应用读取括号粘贴未单独验证 |
| 按键编码 | `cvt.SendKey`：普通/应用光标模式方向键、Ctrl/Alt 组合、Home/End/PgUp/PgDn/F1-F12、Tab、Enter、Backspace；内核测试与 Ctrl+C 到真实 SIGINT（UI 测试） | 【已验证】；AltSendsEscape 开启，Kitty 键盘协议/KeyReleases 未启用 |
| 终端应答（CPR/DA…） | 内核 `OnResponse` 泵读取 cvt 输入管道；PTY 会话把应答写回子进程；CPR（CSI 6n）测试断言 `\x1b[2;3R` | 【已验证（CPR）】；DA/OSC52 等未单独测试 |
| 搜索 | cvt `Search` 存在；本票未接线（不在票面要求） | 【仅文档/源码】 |

## 真实 PTY 会话与 vim/nano 基准

测试文件：`native/internal/terminal/pty_test.go`（直接驱动 go-pty+cvt，不经过 UI），以及 `e2e/terminal_vivahead_test.go`（走完整 Viva 页面与行协议）。

【已验证】（macOS arm64）：

- **真实 shell 输入/输出/退出码**：`/bin/sh -i` 在 PTY 中接收 `printf 'READY-%s\n' 42`、`echo 中文-$((6*7))`，输出 `READY-42`/`中文-42`；`exit 7` 后 `WaitExit` 返回 7。
- **resize**：初始 cols=20 rows=6，子进程 `stty size` 输出 `6 20`（stty 打印 rows cols）；调用 `Session.Resize(37,11)` 后输出 `11 37`。UI 层 `session.Resize(1000,700)` 重排 → 容器测量新 cols/rows → 调 PTY Resize 的链路也通过（`TestResizeReachesKernelAndPTY` 用 `stty size` 对照内核尺寸）。
- **vim**：启动 `/bin/sh -i`，先 `printf 'MAIN-BEFORE-VIM\n'`；再运行 `vim -u NONE -N -n -i NONE <file>`，等待 Snapshot `AltScreen==true` 且屏幕含文件内容 `VIM-FILE-CONTENT`；`i` 输入 `KART-VIM-中文` 后屏幕出现；Esc + `:q!` 退出后等待 `AltScreen==false` 且 `MAIN-BEFORE-VIM` 回到主屏；随后 `echo AFTER-VIM` 仍能执行，`exit` 退出码 0。
- **nano**：本机 `/usr/bin/nano` 实际指向 `pico`（UW PICO 5.09）。启动 `nano <file>` 后 `AltScreen==true` 且显示 `NANO-FILE-CONTENT`；Ctrl+X 退出后 `AltScreen==false`、主屏 `MAIN-BEFORE-NANO` 恢复、`echo AFTER-NANO` 可执行。**GNU nano 未安装/未测试**；若验收要求 GNU nano 需另装后重跑同一基准。
- **5000 行流**：真实 shell 循环输出 5100 行编号文本，滚入 scrollback 达到 5000 上限；回滚到顶显示 `L` 编号行；随后真实输出 `你A好`，按格子定位（`你` 宽 2、`A` 1、`好` 宽 2）选中 4 列（x..x+3）得到 `你A好`，证明真实 PTY→cvt→选区不裂字。
- **TERM 适配**：从非交互环境继承到的 `TERM=dumb` 会让 vim/nano 不发 smcup/rmcup（最初 vivahead e2e 因此看不到 alt-screen）。`buildEnv` 在 TERM 缺失/空/`dumb`/`unknown` 时改为 `TERM=xterm-256color` 并补 `COLORTERM=truecolor`；显式传入 Env 的测试可覆盖。UTF-8 locale 缺失时补 `LANG=en_US.UTF-8`（PTY 固定 UTF-8）。
- **响应回写**：PTY 读协程把 child 输出送入 `Kernel.Feed`；cvt 的应答输入管道由 `pumpResponses` 读出并写回 PTY。`OnUpdate` 触发 Viva `Invalidator`，窗口/无头 `WaitFor` 泵到下一帧。

【未认证】：

- Windows PowerShell + ConPTY 的启动、UTF-8、resize、vim/nano；代码仅交叉编译通过（`GOOS=windows` `internal/terminal`、`internal/proto`）。
- Linux 运行、终端 resize/窗口管理器行为、Linux 剪贴板与 IME（Viva issue #75 对原生文本框的影响不因本自绘终端自动解决，仍需按 M0 要求处理）。
- 【2026-12-31 补充复验】macOS 真实 GUI 窗口内的 vim/nano 交互：已在真实窗口中用 CGEvent 键盘驱动 vim 9.1（alt-screen、插入 `KART-VIM-中文`、`:q!` 后主屏恢复）与 nano（UW PICO 5.09，Ctrl+X 退出），并复验彩色/中文/emoji、5040 行输出与 60 Hz 滚轮回看帧耗时；详见 [real-window-verification.md](real-window-verification.md)。

## Canvas 渲染与像素快照

渲染器在 `internal/ui/terminalview.go`：

- 背景：先填主题终端背景，再按连续同 BG 的单元格合并 `Canvas.Fill` 矩形；真彩/256/16 色背景均由 Snapshot 解析成 `0xRRGGBB`。
- 选区：在背景层之上、文字之下用主题 `Selection`（rgba 30% 等）按连续选中格合并填充；宽字符占位格继承基格样式并一起高亮。
- 文字：每行用 Viva `Canvas.LabelRuns(value, bounds, TextStyle{Mono:true, MonoFace:MonoSystem, Size:14}, cellW, runs)` 画固定格线；ASCII 同色连续段合并为一个 `TextRun`，非 ASCII（中文/emoji/组合字符）每字符独立 `TextRun` 且 `Cells=c.Width`，避免宽字符落错列。反显已交换颜色，粗体→Weight 700，斜体、下划线、删除线、隐藏（空格）与淡显（向 BG 混合）都在 TextRun/绘制中体现。行文本值注册进 Canvas，因此 `vivahead` 的 `texts`/`waitfor` 与无头 `HasText` 可查询。
- 光标：块光标填主题 Cursor 色并在格内重绘反色字符（`CursorAccent`）；下划线/竖线只画底/左侧条；光标在滚动回看时按 `scrollOffset` 换算，滚出视口自动隐藏（cvt `CursorHidden` 也生效）。
- 控件：`ui.Control("终端", handlers)` + `RoleTerminal`、`Cursor=PointerCursorText`；`Draw` 中每帧测量 `MonoCellSize`，把容器算出的 cols/rows 同步到内核和 PTY（只在变化时调用，避免循环重绘）。`AutoFocus()` 让原型打开即可输入；点击/按钮后可用 `click "终端"` 恢复焦点。
- 选区与剪贴板：左键按下清空旧选区并记锚点，拖过其它格才形成选区（单纯点击不产生单格选区）；移动/抬起更新 `SetSelection`（逻辑坐标，负数 Y 表示 scrollback），滚轮后选区仍锚在内容上；右键（Secondary）读 `app.ClipboardText` 后 `Session.Paste`；Cmd+C（或 Ctrl+Shift+C）复制选区、Cmd+V（或 Ctrl+Shift+V）粘贴；`TextInput.CopyOverride/CopyText` 把选区文本暴露给 Viva 原生复制路径；工具条有“复制选中/复制全部/粘贴/回到底部”，全部走 Viva `app.SetClipboardText`/`app.ClipboardText`。
- 滚轮：`ScrollEvent.StepYIn(cellH, height)` 换算行数；内容向下滚动（正 DeltaY）→ offset 减小；视图顶部/底部钳制；alt-screen 中 `ScrollBy` 返回 0（cvt 语义）。工具条“回到底部”与状态行 `回滚 n/5000` 提供可见反馈；未绘制滚动条。

### 像素快照断言（`internal/proto/render_test.go`，`-tags vivahead`，Scale=1，900×640）

【已验证】：

- 颜色：粗体 16 色红 `#ff7b72`、256 色绿（index 46 `(0,255,0)`）、真彩橙 `(250,100,20)` 在相应文字格内存在像素；真彩背景 `(10,120,200)` 空格格中心像素等于断言值（±3）；中文/emoji 行有不小于 200 个非背景墨迹像素；反显/斜体/下划线行文本出现在 Canvas `texts` 与截图。
- 光标：块光标在空白格中心为 Cursor 色 `(88,166,255)`±6；`?25l` 后该格恢复终端背景 `(22,27,34)`；`?25h` + DECSCUSR 4（下划线）后中心为背景、底部 2px 为 Cursor 色；截图 `terminal-color.png`、`terminal-underline-cursor.png`。
- 选区：选中 `RED` 三格后左上角像素颜色变化且更偏蓝（选中混合 `rgba(88,166,255,0.30)` 后约 `(42,69,100)`），状态行出现 `选中 3 字符`；截图 `terminal-selection.png`。
- alt-screen：`?1049h` 后状态行变 `alt-screen` 且显示 `ALT-SCREEN-内容`；`?1049l` 后主屏文本（`中文全角测试 😀`）与 `主屏` 恢复；截图 `terminal-alt-screen.png`。

### vivahead 行协议脚本（`testdata/headless/terminal.txt` + `e2e/terminal_vivahead_test.go`）

【已验证】`KART_PROTO_SHELL=/bin/sh KART_PROTO_ARGS=-i VIVA_HEADLESS=1 VIVA_HEADLESS_SCALE=1` 运行真实原型二进制，脚本覆盖：

- `size`（`ok 900x640 scale=1`）、`tree`（`role=terminal label="终端" state=focused,focusable` + 可读按钮）、初始/末端 `layout` 均 `ok 0 problems`；
- 真实 shell `printf` 输出彩色 + 全角中文 → `waitfor` → 截图 `vivahead-terminal-color.png`；OSC 标题 → `waitfor "标题：KART 标题"`；
- 真实 vim 进入 alt-screen → `texts` 捕获 `alt-screen · 98×34 · 标题：KART 标题`、截图 `vivahead-terminal-vim.png`；`i` 输入 `KART-VIM-中文` → 截图 `vivahead-terminal-vim-insert.png`；`:q!` → `waitfor "主屏"` → `echo AFTER-VIM-E2E` 成功 → 截图 `vivahead-terminal-after-vim.png`；
- 真实 nano（pico）alt-screen → 截图 `vivahead-terminal-nano.png`；Ctrl+X 退出并回到 `主屏`；
- IME：`stty raw -echo; echo KART-RAW-42; cat > @OUT@/ime-raw.txt` 记录 PTY 字节；`compose nihao` 后 `editor` 返回 `ok value="nihao" selection=5,5`，截图 `vivahead-terminal-ime-compose.png`；组合中 `key backspace/left/enter` 不改变 PTY 文件；提交 `你好`、`compose にほん`（`editor` 为 `value="にほん"`）后 `type 日本語`；退出后 `ime-raw.txt` 精确为 UTF-8 `你好日本語`（15 字节），没有 preedit/控制字节。脚本日志见 `vivahead-terminal.log`（无 `error` 行，`ok bye`）。

截图均为 900×640、带 ≥42 种颜色（非空白帧），由 `checkPNG` 解码校验。完整清单与大小见 `docs/m0/artifacts/ticket-03/`。

## IME、选区与剪贴板细节

### 已验证的无头/行协议路径

- 终端控件用 `RoleTerminal` + `Handlers.Text` 返回 `window.TextInput`，`Bounds` 设为光标格（随光标位置/滚动换算），`AltSendsEscape:true`、`CopyOverride:true`、`CopyText` 返回选区文本。`OnEvent` 把 `TextSetMarked` 记为 preedit，`TextInsert/TextPaste` 才送 PTY，`TextUnmark/TextCancelComposition` 只清 preedit；返回的 `TextState` 带 `Value`/`Composing`，因此 `editor` 能看到正在组合的 `nihao`/`にほん`。
- **组合按键不透传**：headless 驱动在终端模式会把命名键作为原始 `gfx.KeyEvent` 交给 `Handlers.Key`，即使 `State.Composing` 为真；`TerminalView.onKey` 在 `state.Composing || preedit != ""` 时吞掉所有原始按键（不编码）。真实平台上 Viva 原生文本系统在组合期间会把按键交给 IME；这个守卫让无头行为与目标一致。结果：`Compose("nihao")` 后 `backspace/left/right/enter/esc` 期间 PTY 录制文件为空；`Compose("")`（无提交结束）也不发送；`Type("日本語")`/`Type("你好")` 提交后文件精确为 `日本語你好`。真实系统拼音 IME 中 Enter 的组合语义不同（提交原始拼音字母，不发送 CR/LF），见下节实测。
- 纯中文/日文提交均按 UTF-8 送给 PTY；PTY 固定 UTF-8，不沿用串口 GBK 设置。
- 选区拖选：真实 shell 输出 `COPY-中文-123` 后按格坐标 `Press → Move → Release`，`SelectionText()` 精确得到整串（含两个宽字符不裂），状态行出现 `选中 11 字符`；`cmd+c` 后 headless 驱动私有剪贴板等于该串；`cmd+v` 经 `TextPaste` 事件走 `Session.Paste` 并在屏幕回显 `PASTED-中文`；右键粘贴 `RIGHT-CLICK-中文` 回显；`复制全部` 的剪贴板包含三类输出；`粘贴` 按钮把 `BUTTON-PASTE` 送入 PTY。
- 工具条状态 `已复制…/已粘贴…/已回到底部` 作为可访问文案反馈；纯点击终端光标会清空旧选区，拖选才建立选区。

### 限制与跨平台未认证（macOS 实机复验见下一节）

- **真实系统 IME（跨平台）**：Windows 微软拼音、Linux IBus/Fcitx、日文/韩文真实输入法本次未验证；macOS 简体拼音的实测结果、候选窗/提交/取消/焦点行为与两项限制见下一节。真实系统 IME 的 preedit 裁剪与失焦残留是本机实测发现，不能再用无头结果代替。
- **真实系统剪贴板（跨平台）**：Windows/Linux 真实剪贴板、系统菜单复制粘贴、macOS 系统菜单复制粘贴与其它应用仍未验证；macOS 真实窗口的鼠标拖选/快捷键/右键/工具条已复验（下一节）。Linux Viva issue #75 对普通文本框的影响不在本票解决范围，自绘终端的选区不依赖原生文本框，但 Linux 菜单/剪贴板与 IME 未认证。
- **IME preedit 绘制**：无头 `vivahead-terminal-ime-compose.png` 由无头编辑器绘制；macOS 真实窗口中 Viva v0.7.3 的原生 preedit 修复前只显示首字符（见下一节）。**已修复**：`TerminalView.textInput` 把 `Bounds` 从光标单格扩为光标右侧整行（仍以光标格为原点），无头回归 `TestTerminalPreeditSurfaceCoversTheCursorRow` 通过；真机复测待解锁，见 [ime-defects-fix.md](ime-defects-fix.md)。
- 选区仅支持鼠标拖选（无双击选词、无键盘扩展选区、拖选越界无自动滚动）；滚动条未绘制（工具条“回到底部”+ 状态行 `回滚 n/5000` 提供替代）；`Handlers.TextSelection` 未接线，无障碍值不包含终端网格或选区文本（角色/标签/按钮可读，完整逐格语义不在 P0 承诺范围）；终端聚焦时 Tab 作为 `\t` 送给程序，不能用 Tab 移出焦点（可用鼠标或 Shift+Tab？本实现 Shift+Tab 编码为 CSI Z 也送 PTY，因此键盘移出终端焦点未实现，需 P0 补无障碍替代）。

## 解锁后真机复验：终端 IME 与剪贴板

复验日期：2026-12-31 19:43–20:06 CST，macOS 桌面已解锁（无锁屏）。机器 Apple M2 arm64，macOS 27.3.1（Darwin 27.3.0，build 26C91），Go 1.27.5 darwin/arm64，Viva v0.7.3；基线为 `go-viva-integration` `cfee6c2`，工作分支 `go-viva-ime3`（未改代码）。在 `native/` 下 `go build -o build/proto-terminal ./cmd/proto-terminal`，以 `KART_PROTO_SHELL=/bin/sh KART_PROTO_ARGS=-i ./build/proto-terminal` 启动真实窗口（900×672，屏幕位置 (510,125)，终端 98×34 格）。预制条件：输入源 ABC 与简体拼音 `com.apple.inputmethod.SCIM.ITABC` 已启用；测试前前台为 Google Chrome（pid 1236）。操作通道：CGEvent（HID tap）做点击、按键与鼠标拖拽，`screencapture` 截图，`pbpaste`/`pbcopy` 核对系统剪贴板，TIS API 切换/读取输入源；未使用 CUA 授权或其它 GUI 代理。收尾已退出原型、恢复输入源 ABC、恢复 Chrome 前台并把剪贴板置空（`baseline.txt`、`cleanup.log`）。

复现提示：本次先把输入源切到简体拼音再启动原型，候选窗立即生效；原型已运行时从 ABC 切到拼音，当前窗口仍把字母直接送给 shell，重启原型后才进入组合（原因未深入定位）。复现时请先选拼音再启动/重开窗口。

### 真实中文 IME（简体拼音，SCIM ITABC）

PTY 字节录制：通过剪贴板粘贴命令 `rm -f /tmp/.../raw2.txt; stty -echo -icanon min 1 time 0; echo RAW2-READY; cat > /tmp/.../raw2.txt`，再在终端聚焦时做 IME 操作；`cat` 把 PTY 收到的字节原样落盘，所以能区分“IME 组合/取消”与“真正写入 PTY”。

| 项目 | 结果 | 实测证据与行为 |
| --- | --- | --- |
| 组合与候选窗 | ✓ | 在终端聚焦输入 `nihao`：候选窗出现（`1 你好 2 👋 3 你好吗 4 你号 5 你 6 你哈 …`），为原型进程的独立 layer-20 窗口；实测窗口位置 X=574,Y=253（首行光标）及 X=502,Y=349（下移后的光标），随光标格移动。截图 `01-compose-nihao-candidates.png`、`04-raw-compose-nihao.png`、`02-compose-preedit-zoom.png`。 |
| 空格确认第一候选 | ✓ | `nihao` + 空格：`raw2.txt` 增加 6 字节 `e4bda0e5a5bd` = `你好`；正常 echo 模式下提示符回显 `sh-3.2$ 你好`（截图 `03-confirmed-nihao-shell-echo.png`）。 |
| 数字选词 | ✓ | `shijie` 的候选序号会随使用频次重排：较早会话候选第 4 项为 `师姐`，按 `4` 写入 6 字节 `e5b888e5a790`（截图 `08-compose-shijie-candidates.png`）；干净录制 raw2 中候选已变为 `1 师姐 2 世界 3 🔎 4 时节 …`（截图 `09-compose-shijie-reordered-candidates.png`），按 `4` 写入 `时节` 的 6 字节 `e697b6e88a82`。数字键按当前显示序号选词。 |
| Esc 取消组合 | ✓ | `ceshi` 组合中按 Esc：候选窗关闭、`raw2.txt` 长度不变；随后重新输入 `nihao` + 空格又能正确写入 `你好`（`ime-raw2.log`，截图 `07-raw-after-esc.png`、`23-raw-clean-capture-displayed.png`）。 |
| 组合中 Backspace / 方向键 | ✓ | `nihao` 组合中按 Backspace：候选变为 `你哈` 等（`niha`），`raw2.txt` 仍 0 字节；补回 `o` 后再按 Left×2、Right、Up、Down：候选窗仍在（箭头可切换/展开候选网格），`raw2.txt` 始终 0 字节，没有 `0x7f`、`ESC [` 等控制序列进入 PTY。截图 `05-raw-after-backspace.png`、`06-raw-after-arrows-candidate-grid.png`；`ime-raw2.log`。 |
| 组合中 Enter | ✓（语义与无头不同） | `nihao` 组合中按 Enter：`raw2.txt` 增加 5 字节 `6e6968616f` = ASCII `nihao`，候选窗关闭；没有 `0x0a`/`0x0d`。即真实系统 IME 把原始拼音字母提交给 PTY，而不是向 shell 发送回车。无头脚本中“Enter 不改变 PTY 文件”的结论不适用于真实 IME。 |
| 点击应用内其它控件（“回到底部”） | ✓ | `shijie` 组合中点击工具条“回到底部”：候选窗消失、PTY 0 字节、状态显示“已回到底部”；重新点击终端并输入 `nihao` + 空格时只写入 `你好` 6 字节，没有旧组合残留（`ime-session.log` F 段；截图 `10-toolbar-click-before.png`、`11-toolbar-click-after.png`）。 |
| 组合中切到其它应用 | ✗ 残留（修复前记录；**已修复，真机复测待解锁**） | `ceshi` 组合中激活 Chrome：候选窗隐藏、PTY 仍 0 字节；重新激活原型窗口（不点击）后光标格仍显示旧 preedit 首字母 `c`（截图 `13-app-reactivated-no-click.png`、`13b-app-reactivated-preedit-zoom.png`）；点击终端后再输入 `nihao` + 空格，PTY 一次写入 12 字节 = `测试`（`e6b58be8af95`）+ `你好`（`e4bda0e5a5bd`），即旧组合的首候选在下一次确认时一并提交。两次独立复验结果相同（`ime-session.log` G、G2 段；`ime-raw-focus-residue.bin` 的 `测试` 段）。**修复**：`TerminalView.CancelComposition` + `OnFocusLost`/`OnDeactivate` + `Draw` 检测焦点移走时清空 preedit/State；无头回归 `TestIMECompositionIsDroppedWhenFocusLeaves` 与 vivahead `blur` 段通过；真机复测待解锁（见 [ime-defects-fix.md](ime-defects-fix.md)）。 |
| 内嵌 preedit 绘制 | ✗ 仅显示首字符（修复前记录；**已修复，真机复测待解锁**） | 组合 `nihao`/`shijie`/`ceshi` 时，终端光标格只显示首字符（`n`/`s`/`c`，蓝底白字），其余组合字母不可见；候选窗只列候选词，不显示完整拼音串。根因核对：Viva v0.7.3 `internal/platform/darwin/core_text.m` 的 `viva_text_input_bitmap` 以 `frameSize.width * scale` 作为纹理宽，而 `TerminalView.textInput` 按 Viva 终端约定把 `Bounds` 设为单格光标（`cellW×cellH`），故组合串被裁到一个格；无头编辑器按多格绘制，未暴露此问题。提交、取消与候选窗本身不受影响（截图 `02-compose-preedit-zoom.png`、`08-compose-shijie-candidates.png`、`04-raw-compose-nihao.png`）。**修复**：`Bounds` 原点保持光标格、宽度扩到光标右侧整行（仍限制在终端控件内）；无头回归 `TestTerminalPreeditSurfaceCoversTheCursorRow` 通过；长于行剩余宽度的组合仍会在右边缘裁剪；真机复测待解锁（见 [ime-defects-fix.md](ime-defects-fix.md)）。 |

真实窗口内未观察到组合下划线单独绘制：preedit 首字符直接覆盖在终端块光标上（蓝底白字）。纯中文、混合 ASCII+中文的提交均按 UTF-8 到达 PTY；raw2 干净录制 23 字节为 `nihao你好时节你好`（`6e6968616f e4bda0e5a5bd e697b6e88a82 e4bda0e5a5bd`），与操作日志逐项对应（`ime-raw-clean.bin`、`ime-raw-clean.hex`、`ime-raw2.log`）。

### 真实 macOS 选区、复制与粘贴

终端清屏后用 `printf 'KART复制测试 ABC 123\n' | tee ...` 输出一行可读文本（`clip-source.txt` 25 B，含换行）。用 CGEvent 左键从该行第 0 列中心拖到第 19 列中心，选区蓝底高亮，状态行显示“选中 16 字符”（16 个 Unicode 标量、20 个显示列；宽字符占位格一起高亮）。

| 操作 | 结果 | 实测证据与行为 |
| --- | --- | --- |
| 鼠标拖拽选区 | ✓ | 拖选 `KART复制测试 ABC 123`；状态行“选中 16 字符”，截图 `16-drag-selection-highlight.png`。中文两列宽字符未被拆开。 |
| Cmd+C 复制 | ✓ | 系统 `pbpaste` 为 24 字节 `4b415254 e5a48de588b6 e6b58be8af95 20414243 20313233`，与选区逐字节相同（无换行、复/制/测/试 的 UTF-8 均完整）；状态行“已复制选中 16 字符”，截图 `17-after-cmd-c.png`、`clipboard-checks.log`。 |
| 工具条“复制选中” | ✓ | 先把剪贴板覆盖为哨兵串，点击后 `pbpaste` 仍为上述 24 字节选区文本；状态行“已复制选中 16 字符”，截图 `18-copy-selected-button.png`。 |
| 工具条“复制全部” | ✓ | 状态行“已复制全部 553 字符”；`pbpaste` 共 605 字节（`all.txt`），包含整屏/回滚文本，`KART复制测试 ABC 123` 出现 2 次（粘贴的命令行与输出行），中文未裂；截图 `19-copy-all-button.png`。 |
| Cmd+V 粘贴 | ✓ | 剪贴板设为 `PASTED-中文-你好-789\n`，在 `cat > cmdv.txt` 运行时按 Cmd+V，Ctrl+D 结束；`cmdv.txt` 与该剪贴板字节完全一致（`cmp` 相同，25 字节）；截图 `20-cmd-v-paste-into-cat.png`。Cmd+V 经 Viva `TextPaste` 事件走 `Session.Paste`，不更新工具条“已粘贴”状态。 |
| 右键粘贴 | ✓ | 剪贴板设为 `RIGHT-中文-你好-321\n`，在终端空区右键：直接粘贴（不弹右键菜单），状态行“已粘贴 16 字符”；`rightclick.txt` 与该剪贴板字节完全一致（24 字节）；截图 `21-rightclick-paste.png`。 |
| 工具条“粘贴” | ✓ | 剪贴板设为 `BUTTON-中文-粘贴-654\n`，点击“粘贴”按钮：状态行“已粘贴 17 字符”；`buttonpaste.txt` 与该剪贴板字节完全一致（25 字节）；截图 `22-toolbar-paste-button.png`。 |

即真实 macOS 系统剪贴板与终端选区是双向打通的：拖选→Cmd+C/按钮→`pbpaste` 字节一致；`pbcopy` 写入 UTF-8 文本→Cmd+V/右键/按钮→shell/cat 收到逐字节相同的内容。点终端空白处会清空旧选区；右键没有上下文菜单，固定走“直接粘贴”路径。

### 仍未认证与仍存限制

- 【未认证】Windows 微软拼音/ConPTY、Linux IBus/Fcitx（X11/Wayland）的真实 IME；日文/韩文真实输入法（本次仅简体拼音）；Windows/Linux 与 macOS 系统“编辑”菜单的复制/粘贴路径（本次走终端快捷键、右键、工具条）；不同缩放比/多显示器下候选窗位置；真实 `vim`/nano 内的 IME 组合与粘贴（本次 IME/剪贴板在 shell 与 `cat` 录制会话中验证）。
- 【限制，**已修复（真机复测待解锁）**】终端内嵌 preedit 只显示首字符：Viva v0.7.3 原生编辑器纹理宽等于 `TextInput.Bounds.Width`，而 `TerminalView.textInput` 曾传 `cellW×cellH` 单格光标（上游注释也建议终端传光标格）。候选窗与最终提交正常，但长拼音的 inline 组合过程不可见。**修复**：原型侧把 `Bounds` 原点保持在光标格、宽度扩到光标右侧整行（`TerminalView.textInput`），无头回归 `TestTerminalPreeditSurfaceCoversTheCursorRow` 通过；仍为单行、超长组合在右边缘裁剪。真机复测待解锁，见 [ime-defects-fix.md](ime-defects-fix.md)。
- 【限制，**已修复（真机复测待解锁）**】组合中切到其它应用再返回：候选窗隐藏但组合未取消，旧 preedit 首字符仍显示；下一次确认会把旧组合与本次组合一起提交（实测 `ceshi` 残留后输入 `nihao`，PTY 收到 `测试你好`）。**修复**：`TerminalView.CancelComposition` + `proto.NewConfig` 的 `OnFocusLost`/`OnDeactivate` + `Draw` 检测同窗口焦点移走时清空 preedit 与 `TextState`；Viva 随后以非 keep 的文本输入更新丢弃原生 marked text。无头回归 `TestIMECompositionIsDroppedWhenFocusLeaves` 与 vivahead `blur` 段通过；真机复测待解锁，见 [ime-defects-fix.md](ime-defects-fix.md)。
- 【行为】真实系统 IME 的组合中 Enter 是“提交原始拼音字母”（ASCII，无 CR/LF），不是无头环境中的“丢弃且不写入 PTY”；组合中空格/数字提交候选，Esc 取消，Backspace/方向键只作用于 IME，不向 PTY 泄漏字节。
- 【行为】右键直接粘贴、无上下文菜单；Cmd+V 走 TextPaste 不更新工具条状态，右键/工具条粘贴会显示“已粘贴 N 字符”；输入源需在原型启动前选为拼音（运行中切换后重开窗口才生效）。

证据目录：`docs/m0/artifacts/ticket-03/ime-clipboard/`（`00-initial-window.png` … `24-focus-residue-clean-display.png`，`ime-raw-clean.bin`/`.hex`/`.txt`、`ime-raw-focus-residue.bin`/`.hex`/`.txt`、`baseline.txt`、`cleanup.log`、`ime-session.log`、`ime-raw2.log`、`clipboard-checks.log`、`clip-source.txt`/`all.txt`/`cmdv.txt`/`rightclick.txt`/`buttonpaste.txt`）。证据中的原始字节与文件哈希/内容见 `clipboard-checks.log`；截图来自 `screencapture -x -R` 或 `-l`，未裁剪原图（放大图仅用于目视首字符，文件名含 `zoom`）。

### 补充：真实窗口 vim/nano 与滚动帧节奏（2026-12-31，[real-window-verification.md](real-window-verification.md)）

在已解锁 macOS 桌面用 `KART_PROTO_SHELL=/bin/sh KART_PROTO_ARGS=-i VIVA_TRACE=1 ./build/proto-terminal` 启动 900×640 真实 Metal 窗口（CGEvent 键盘/鼠标，窗口截图 `docs/m0/artifacts/real-window/terminal/`）：

- 真实窗口内 `vim -u NONE -N -n -i NONE build/realwin/vim-test.txt` 进入 alt-screen（状态行 `alt-screen · 98×34`，显示 `VIM-FILE-CONTENT 中文行`），`i` 输入 `KART-VIM-中文` 后块光标落在「文」上，`Esc` + `:q!` 退出后恢复主屏与 shell；`nano`（UW PICO 5.09）同样进入/退出 alt-screen。彩色 16/256/真彩、中文/日文/emoji 宽字符渲染正确。
- 5040 行彩色/中文/emoji 输出后，60+120 次 60 Hz 滚轮回看产生 180 个变化帧：paint p50 0.510 / p95 0.990 ms、publish p50 0.132 ms、present p50 0.783 / p95 1.170 ms、input-to-present p50 1.611 / p95 2.459 ms、present-interval p50 18.186 / p95 24.431 ms（剔除闲置间隔；由注入节奏 + V-Sync 决定），未见卡顿/掉帧；5040 行渲染过程 14 帧里最慢一帧 paint 10.933 ms / present 22.318 ms。
- 进程 footprint（`VIVA_TRACE` 开启、运行 vim/nano 并输出 5040 行后）：phys_footprint 67 MB、peak 97 MB、RSS 23,168 KB、空闲 CPU 0.0%；关闭追踪时原记录为 57 MB，数值不可直接比较。

口径仍是 `VIVA_TRACE` 应用侧逐帧追踪，不是屏幕光学测量；Windows/Linux 与 GNU nano 仍未测。

## 性能与内存测量

### 复现与结果（2026-12-31，Apple M2，macOS arm64）

证据：`docs/m0/artifacts/ticket-03/metrics.txt`；内核基准可重跑 `go test ./internal/terminal -run '^$' -bench BenchmarkKernel -benchmem -count=1`。

**内核解析/快照基准**（`BenchmarkKernel*`，120×40 内核、5000 scrollback）：

| 基准 | 结果 |
| --- | --- |
| `BenchmarkKernelFeedColored`（彩色+SGR 256/真彩+中文行） | 约 2.7–3.1 µs/op（42–47 MB/s），1 alloc/op，约 80–90 B/op |
| `BenchmarkKernelFeedChinese`（宽字符/日文行） | 约 5.9–6.3 µs/op（29–31 MB/s），0 allocs/op，约 380–420 B/op（payload `[]byte` 自身） |
| `BenchmarkKernelSnapshot`（120×40 冻结快照含选区） | 约 100–114 µs/op，`379,937 B/op`，42 allocs/op |
| `BenchmarkKernelScroll5000Snapshot`（滚回 2500 行，含 scrollback 行） | 约 72–77 µs/op，`379,904 B/op`，41 allocs/op |

**无头 Canvas 帧耗时**（`TestTerminalFrameTimingAndMemory`，104×34 格，每格/行彩色真彩中文+emoji，5000 行 scrollback）：

| 指标 | 结果（归档运行一次；不同运行有抖动） |
| --- | --- |
| 纯重绘帧 200 次 | p50 约 0.26–0.30 ms，p95 约 0.55–1.02 ms，max 约 0.9–2.9 ms，mean 约 0.32–0.45 ms |
| Feed+Frame 80 次（到达一行彩色中文并重绘） | p50 约 0.50–0.58 ms，p95 约 0.91–1.25 ms，max 约 1.1–2.1 ms |
| 5000 行彩色中文 scrollback 堆变化（GC 后 `HeapAlloc`） | 6,013,240 B → 26,325,112 B，delta 20,311,872 B（约 19.8 MiB）；`TotalAlloc` 累计约 357 MB（含测试期间 200+80 次帧分配与 5000 行负载）；goroutines 5 |
| 说明 | 口径是 Viva headless 的声明+布局+Canvas 绘制的 `Frame()`，不含离屏 GPU/Metal 光栅化与 PNG 编码，也不含真实窗口 vsync/呈现；真实可见帧时间未测量 |

阈值：指标测试断言 paint 与 feed+frame 的 p95 均 <100 ms、max <250 ms；本机远低于阈值。快照每帧约 380 KB 复制是当前主要 GC 来源，P0 可改为复用缓冲/只输出可见脏区；但 M0 单帧 <1 ms。

**真实窗口进程内存**（`go build -o build/proto-terminal ./cmd/proto-terminal`，12,689,810 B；macOS `footprint`/`ps`；启动后 4 秒采样一次，非多次中位数；`ps RSS` 含共享页，不能与规格 80 MiB 混用）：

| 场景 | `footprint` / `phys_footprint` | peak | `ps rss` | `ps %cpu` |
| --- | --- | --- | --- | --- |
| 空闲终端（`/bin/sh -i` PTY，默认暗色主题，900×640） | **33 MB** | 36 MB | 88,320 KB（约 86.3 MiB） | 0.0% |
| 5010 行彩色中文/日文/emoji 输出后（`KART_PROTO_SHELL=scripts/terminal-load.sh`） | **57 MB** | 66 MB | 117,728 KB（约 115 MiB） | 0.0% |

真实窗口的单次启动采样满足“单会话空闲内存 ≤80 MiB”（以物理足迹计，空闲 33 MB、5000 行负载后 57 MB）；未做 8 小时浸泡、多次重复统计或 1 MiB/s 持续流压测（属于 P0/其他票）。

## 缺失 API、适配与已知缺陷

### 已适配（cvt/go-pty 没有直接 API 或需要桥接）

1. **OSC 标题无 getter**：`cvt` 仅 `Callbacks.Title`；适配层在 `SetCallbacks` 中捕获到内核字段，`Snapshot.Title` 只读暴露给状态行/测试。不是功能缺失。
2. **滚动视图无公开 cell 读取**：`cvt.Emulator.CellAt` 只读实时屏，`Draw` 才画滚动视图。适配层用 `Emulator.CellAt` + `Scrollback().Line` 在自身 RWMutex 下构造冻结 `Snapshot`（行/列/宽字符占位/颜色/标记/选区高亮），并复制光标/scroll offset/alt 状态；窗口线程只读快照。`SafeEmulator` 的逐方法锁不足以一次一致地读取整屏，故用裸 Emulator + 适配层锁。
3. **调色板**：cvt 默认 16 色为 xterm 标准色且 `BasicColor/IndexedColor` 的 `RGBA()` 不感知 KART 主题；适配层把 0-15 索引映射到 KART `theme.Terminal` 16 色，16+ 走 cvt `IndexedColor`（含 OSC 4 覆盖），RGB 直通；反显在解析时交换。主题切换在 P0 再接到 5 套主题（本原型固定 Glass Industrial 暗色）。
4. **键盘接线**：cvt 的 `SendKey` 接受 ultraviolet `KeyPressEvent`；`TerminalView` 把 Viva `gfx.KeyEvent` 映射为 `terminal.KeyEvent`（命名键/修饰键/未知键+文本），Cmd/Ctrl+Shift 的复制/粘贴在 UI 层先处理；Cmd+V 由 Viva 变成 `TextPaste` 事件后走 `Paste`；AltSendsEscape 使 Option/Alt 字符以 ESC 前缀发送。组合态原始按键在 UI 层吞掉（headless 驱动不模拟 IME 拦截）；Tab 送 PTY（见无障碍限制）。
5. **PTY 环境**：子进程继承环境若 TERM 为 `dumb`/空/unknown，必须替换成 `xterm-256color`，否则 vim/nano 不切换 alt-screen、无颜色；补 `COLORTERM=truecolor` 与缺失的 UTF-8 `LANG`。PTY 固定 UTF-8。
6. **go-pty 并发 Close 竞态**：`unixPty.Close` 的 `closed` 是普通 bool；用 `sync.Once` 串行化关闭，`-race` 通过。
7. **go-pty 退出与输出排空**：`waitLoop` 等子进程退出后先等读协程把 PTY 最后字节排空（最多 250 ms），再关闭 PTY、上报 exit code，避免丢失最后输出；`WaitExit` 对非零退出码返回 code + nil error（信号终止为 -1）。
8. **颜色/字体**：Canvas 使用 `MonoSystem` + `LabelRuns` 固定格；中文/emoji 依赖 Viva 的系统 CJK 回退（本机像素验证可显示），未嵌入字体；字体族/字号可配置项留 P0。

### cvt v1.1.0 偏移滚动区 IL/DL 光标缺陷（已修复：本地 vendored 补丁 + 回归）

**IL/DL 在滚动区顶边不为 1 时移动光标**：

- 现象（修复前记录）：6 行屏、`CSI 2;5r` 设滚动区（顶边 1-based 第 2 行）、`CSI 2;1H` 光标在行索引 1；执行 `CSI L`（IL）后行内容正确（第 2 行空、原第 2 行下移），但 `CursorPosition().Y` 从 1 变成 2（下移了顶边行数 1）；`CSI M` 同理再下移。原测试 `TestKnownCvtILDLMarginCursorDefect` 只 `t.Logf` 记录该缺陷。
- 原因（cvt 源码核对）：`handlers.go` 的 IL/DL 处理调用 `e.scr.setCursorX(0, true)`，而 `Screen.setCursorX` 把当前绝对 `cur.Y` 传给 `setCursor(x,y,margins=true)`；`setCursor` 在 margins 为真时按 `s.scroll.Min.Y + y` 计算，导致顶边偏移。顶边为 0 时无影响，所以常规全屏 vim/nano 路径未受影响（真实 vim/nano 基准通过）。同一调用也没有清除 `atPhantom`（pending wrap），右边界状态下 IL/DL 后下一字符会先换行。
- 影响：依赖偏移滚动区 + IL/DL 的程序（某些分屏/状态栏 TUI）可能把后续输出写错行；光标位置不准。
- 处理（2026-12-31）：检查时上游只有 `v1.1.0`（`main` HEAD 与 tag 同为 `47f8fe9`），无修复版本可升级；因此把 v1.1.0 源码 vendored 到 `native/third_party/cvt`，仅修改 `handlers.go` 两处 IL/DL 分支，用 `e.setCursor(e.scr.scroll.Min.X, y)` 移到同一行左边界并清除 pending wrap；`native/go.mod` 通过 `replace charm.land/cvt => ./third_party/cvt` 使用该源码。未换 `x/vt`。Apache-2.0 署名、来源版本/commit、修改点与退出计划见 `native/third_party/cvt/PATCHES.md`；完整前后输出、diff 与验证命令见 [cvt-il-dl-fix.md](cvt-il-dl-fix.md)。
- 回归：`TestKnownCvtILDLMarginCursorDefect` 替换为严格断言 `TestILDLInOffsetScrollRegionCursorPosition`（顶边 2/4、IL/DL/计数、区域外 no-op、左右滚动区；断言行内容与光标 `(x,y)`，列回到左边界、行保持）；新增 `TestILDLInScrollRegionClearsPendingWrap`；`TestScrollRegionInsertAndDeleteLines` 删除为绕过缺陷而做的 DL 前重定位并断言 IL/DL 后光标。修复前红（Y 下移、pending-wrap 下字符覆盖下一行），本地补丁后绿。

### 能力缺项/未接线（本原型范围外，需在 P0 评估）

- **OSC 52 剪贴板**：cvt 有 `WriteClipboard/ReadClipboard` 回调，原型未接；程序主动读写系统剪贴板不支持。
- **鼠标上报**：cvt 支持 `SendMouse`/模式，原型未接；终端内 vim 鼠标、点击选择等只走本地选区。
- **Kitty 键盘协议 / key releases / modifyOtherKeys**：cvt 支持，原型只开 `AltSendsEscape`，未开 `KeyReleases`；复杂按键协议未验证。
- **同步输出（DEC 2026）**：cvt 支持并返回快照；原型未实现 cvt 文档要求的 `SyncTimeout` 延迟重绘定时器。程序若在最后一段输出中保持同步模式，界面要等下一次 invalidate/输出才刷新，可能短暂停留旧帧。
- **光标/文字闪烁**：cvt 暴露 `CursorStyle`/`blink` 与 SGR blink，但渲染是静态帧（无定时器）；光标 blink 和闪烁文字不闪烁。
- **图形/超链接/搜索**：cvt 支持 sixel/kitty images、OSC 8 链接、regex Search，原型未渲染图形/链接命中/搜索 UI；`Snapshot.Cell.Link` 保留 URL 但未展示。
- **终端内文本无障碍**：`RoleTerminal` + 可读工具栏按钮已提供；未将网格/选区写入 `Handlers.TextSelection` 或可访问 `Value`，Tab 被终端消费，键盘移出焦点/逐格朗读需 P0 补（规格只要求不承诺逐格完整语义且提供复制文本、可读工具栏名称与键盘可达替代；当前键盘可达替代不完整，需后续补）。

## 逐条验收

| # | 票面验收项 | 结论 | 证据与边界 |
| --- | --- | --- | --- |
| 1 | PTY 可启动 Unix shell，Windows 可验证 PowerShell 与 ConPTY，输出进入 cvt 并显示在 Viva Canvas 网格 | Unix macOS arm64 ✓【已验证】；Windows PowerShell/ConPTY【未认证】 | `/bin/sh -i` 真实 PTY 输入输出/退出码 7、resize `stty size` 6 20→11 37；PTY 输出经 `Kernel.Feed` 进入 cvt，Canvas `LabelRuns` 绘制并经像素快照/`vivahead` 截图验证；Windows 仅 `GOOS=windows` 交叉编译通过，未运行 PowerShell/ConPTY |
| 2 | vim 与 nano 可进入和退出 alt-screen，画面恢复；颜色与 SGR、宽字符与中文显示正确，滚动区、插入删除行与光标行为通过基准 | vim/nano/颜色/宽字符/中文/光标基准 ✓【已验证】；cvt 偏移滚动区 IL/DL 光标缺陷已修复（本地 vendored 补丁）；GNU nano 未安装 | 真实 vim 9.1 与 `/usr/bin/nano`（UW PICO 5.09）PTY 进出 alt-screen、主屏标记恢复、退出后 shell 可继续；内核解析基准覆盖光标/滚动区/IL-DL/SGR/256/真彩/反显/粗体/下划线/OSC 标题/宽字符中文/emoji/组合字符；像素快照覆盖彩色/中文/光标/选区/alt-screen；**cvt v1.1.0 偏移滚动区 IL/DL 光标缺陷**已用 `native/third_party/cvt` 补丁修复并转为回归（修复前红、修复后绿，见 [cvt-il-dl-fix.md](cvt-il-dl-fix.md)），未换内核。GNU nano 未安装；真实 GUI 窗口内 vim/nano 已补充复验（[real-window-verification.md](real-window-verification.md)） |
| 3 | 中文和日文 IME 组合输入可以在终端聚焦时完成，组合按键不误发到 shell；选区与复制粘贴可用 | 无头/行协议路径 ✓【已验证】；macOS 真实简体拼音 IME 与真实系统剪贴板/鼠标选区 ✓【已验证（macOS 实机），附限制】；Windows/Linux 与日文真实 IME【未认证】 | headless 测试与 vivahead：中文/日文 preedit 经 `editor` 可见，组合中 backspace/left/right/enter/esc 不进入 PTY（raw 文件为空），提交后 raw 文件精确 `日本語你好`/`你好日本語`；拖选中文不裂、Cmd+C/Cmd+V/右键/复制全部/粘贴按钮通过 headless 私有剪贴板验证。真实窗口（macOS 27.3.1，SCIM ITABC）：候选窗、空格/数字选词、Esc 取消、Backspace/方向键不泄漏、点击工具条取消无残留、Enter 提交原始拼音（无 CR/LF）；真实鼠标拖选 `KART复制测试 ABC 123` 高亮，Cmd+C/复制选中/复制全部/Cmd+V/右键/粘贴按钮经 `pbpaste` 与落盘文件字节校验一致。**修复前**限制：终端内嵌 preedit 只显示首字符；切到其它应用再返回会残留旧组合并在下次确认时一并提交（见“解锁后真机复验”）。**已修复**（无头/vivahead 回归通过，真机复测待解锁，见 [ime-defects-fix.md](ime-defects-fix.md)）。Windows/Linux、日文真实 IME、系统菜单复制粘贴未认证 |
| 4 | 测试包含解析基准与可选的无头像素快照；记录帧耗时、内存与缺失 API 的适配或替代方案 | ✓【已验证】 | 解析基准/内核测试、benchmark（table）、`-tags vivahead` 像素快照与断言（4+6 张 PNG）、e2e 行协议脚本；帧耗时（headless paint p95 约 0.55–1.0 ms，feed+frame p95 约 0.91–1.25 ms）、heap（5000 行 delta 约 19.8 MiB）、真实窗口 footprint（空闲 33 MB、5000 行后 57 MB，peak 36/66 MB）；缺失 API 见上一节（标题 getter、滚动视图 cell、主题调色板、IME 守卫、TERM、go-pty 竞态、cvt IL/DL 缺陷及本地修复、OSC52/鼠标/Kitty/同步输出/闪烁/图形/无障碍缺项） |
| 5 | 任何关键能力缺失都被报告，不悄悄删掉 vim 或 alt-screen 要求 | ✓【已验证】 | 本页“已知缺陷/能力缺项”逐项列出；vim/nano/alt-screen 真实 PTY 与 vivahead 像素均保留；cvt IL/DL 光标缺陷（已修复，vendored 补丁与回归）、macOS 真实 IME/剪贴板的两项限制与跨平台未认证均明确标注；未用删除能力的方式通过测试 |

## 风险、未决与对 M0 判定的建议输入

1. **cvt v1.1.0 IL/DL 偏移滚动区光标缺陷已修复**（本地 vendored 最小补丁 + 回归，见 [cvt-il-dl-fix.md](cvt-il-dl-fix.md)）；上游当时无新版本/修复提交，退出计划见 `native/third_party/cvt/PATCHES.md`。建议在 M0 复判时复核该修复与回归，并注意该补丁属于本地维护，上游发布修复后应删 vendored 目录并重锁版本。
2. **真实系统 IME 与真实系统剪贴板**：macOS 简体拼音与真实剪贴板/鼠标选区已在真实窗口复验（见“解锁后真机复验”），第 3 条在 macOS 上不再只是 headless 证据；仍须在 Windows 10/11、Ubuntu X11/Wayland 复验 IME/剪贴板。本次发现的两项 macOS 限制（终端内嵌 preedit 单格裁剪、失焦残留旧组合）**已在代码修复并有 headless/vivahead 回归，真机复测待解锁**（见 [ime-defects-fix.md](ime-defects-fix.md)）；Linux 原生文本框 issue #75 仍需按 M0 要求解决/替换（本票未处理）。
3. **Windows/Linux 未运行**：仅交叉编译通过；PowerShell + ConPTY 的 UTF-8/TERM/resize/vim/nano 未认证，Linux 运行与剪贴板/IME 未认证（Windows/Linux 真实 IME/剪贴板同样未认证）。
4. **GNU nano 未安装**：本机 `/usr/bin/nano` 是 macOS 的 UW PICO 5.09 符号链接；如果验收特指 GNU nano，需要另装后重跑 `TestPTYNanoEntersLeavesAltScreenAndRestoresMain` 与 `testdata/headless/terminal.txt` 的 nano 段（协议同为 CSI ?1049h/l，预期成立但未实测）。
5. **性能口径**：帧耗时是 headless `Frame()`（声明/布局/Canvas 绘制），不是真实窗口在屏呈现/GPU 光栅时间；内存为单次 `footprint` 采样与 GC 后 heap，未做长时间、1 MiB/s 串口持续流、或多会话压力测试；快照每帧约 380 KB 分配是 P0 优化点。
6. **未接线能力**：OSC 52、鼠标上报、Kitty 键盘协议/KeyReleases、同步输出重绘定时器、光标闪烁、图形/超链接、终端网格无障碍/键盘移出焦点；均记录在上一节，P0 应按需要补齐，本票未声称支持。
7. 真实窗口已完成启动、footprint、真实 IME/剪贴板/鼠标拖选复验（见“解锁后真机复验”）以及真实窗口内 vim/nano 交互、彩色/宽字符与 60 Hz 滚动帧节奏复验（见 [real-window-verification.md](real-window-verification.md)）；Windows/Linux 与 GNU nano 仍未测。

### 归档证据（`docs/m0/artifacts/ticket-03/`）

- `terminal-color.png`、`terminal-underline-cursor.png`、`terminal-selection.png`、`terminal-alt-screen.png`：`-tags vivahead` 离屏像素快照（900×640，Scale=1；新增无头像素测试生成）。
- `vivahead-terminal-color.png`、`vivahead-terminal-vim.png`、`vivahead-terminal-vim-insert.png`、`vivahead-terminal-after-vim.png`、`vivahead-terminal-nano.png`、`vivahead-terminal-ime-compose.png`：`cmd/proto-terminal` 经 vivahead 行协议驱动真实 PTY/vim/nano 的截图（900×640，Scale=1）。
- `vivahead-terminal.log`（脚本完整应答，无 `error`，`ok bye`）、`ime-raw.txt`（PTY 原始 15 字节 `你好日本語`）、`metrics.txt`（帧/堆/基准/footprint 原始输出）、`verify-terminal.log`（`verify-terminal.sh` 全量输出）。
- `ime-clipboard/`：解锁后真实窗口的简体拼音 IME 与 macOS 选区/剪贴板复验（26 张 PNG，以及原始 PTY 字节、操作日志、系统剪贴板/文件 `cmp` 检查 `clipboard-checks.log`）；索引与结论见“解锁后真机复验：终端 IME 与剪贴板”。
