# Ticket 01 真实系统 IME 验证记录（阻塞，未认证）

状态：**【未认证】**。真实 macOS 简体拼音输入法下的组合输入、确认、取消与焦点切换全部**未执行**；本文记录尝试路径、环境事实与解锁后的复验步骤，不能作为验收项 2 真实 IME 部分的通过证据。

尝试时间：2026-12-31 12:48–13:00 CST（控制台会话自 12:24:22 CST 起处于锁屏）。

## 结论

- macOS 控制台会话处于锁屏（`CGSSessionScreenIsLocked=1`，`kCGSSessionSecureInputPID=424` 即 `loginwindow`）。KART 在 WindowServer 上创建了在屏 layer 0 窗口，但无法成为前台/键盘焦点窗口；CUA 报告 `sessionLocked: true` 并拒绝对话框操作，窗口截图与外部 AX 读取也不可用。
- 真实输入法事件因此无法送入“输入消息”/“备注”文本框，四项均为**未认证（被环境阻塞）**，不是功能失败；没有用无头 `compose/type/keys` 结果替代真机结果。
- 输入源切换本身已验证可用：`TISSelectInputSource` 把当前源从 `com.apple.keylayout.ABC` 切到 `com.apple.inputmethod.SCIM.ITABC`（状态 0，TIS 当前源与 `AppleSelectedInputSources` 均确认），随后已恢复 ABC。没有新增、删除或重置任何输入源。
- 未解锁、未向锁屏输入任何内容、未尝试密码。后续需在用户解锁桌面后按“复验步骤”补做。

## 环境事实

| 项目 | 值 |
| --- | --- |
| 机器 | Mac14,3，arm64（Apple Silicon） |
| 系统 | macOS 27.3.1（26C91） |
| Go | `go1.27.5 darwin/arm64` |
| 基线 | `go-viva-integration` @ `401141c`（Viva v0.7.3） |
| 工作树/分支 | `go-viva-ime`（从 `go-viva-integration` 建立） |
| 构建 | `go tool viva build` 成功：`native/build/kart`，7,750,386 B（7.39 MiB），stripped，darwin/arm64 |
| 窗口 | `owner=kart name=KART layer=0 onscreen=1`，bounds `X=607 Y=151 W=706 H=580`；干净构建后 `scripts/check-window.sh` 同样报 `owner=kart pid=… name=KART layer=0 onscreen=1 width=706 height=580` |
| 输入源（开始时） | 当前 `com.apple.keylayout.ABC`；已启用 `com.apple.keylayout.ABC` 与 `com.apple.inputmethod.SCIM.ITABC`（简体拼音）；`AppleSelectedInputSources` 仅含 ABC |
| 辅助功能/录屏权限 | System Events UI 脚本可用；CUA `permissions.accessibility=true`、`screenRecording=true` |
| 会话状态 | `kCGSSessionOnConsoleKey=1`，`CGSSessionScreenIsLocked=1`，锁屏起始 `CGSSessionScreenLockedTime=1798691062`（2026-12-31 12:24:22 CST / 04:24:22 UTC），`kCGSSessionSecureInputPID=424`（loginwindow） |
| 前台应用 | 开始时 DeepSeek Harness；KART 激活后为 `loginwindow`（pid 424） |

## 尝试过的路径与结果

原始命令输出见 [artifacts/ticket-01/ime/attempts.log](artifacts/ticket-01/ime/attempts.log)（10 节，含每条命令的结果）。摘要：

1. **构建并启动 KART**：`cd native && go tool viva build` 成功；后台启动 `./build/kart`。`CGWindowListCopyWindowInfo` 确认 `owner=kart pid=… name=KART id=… layer=0 onscreen=1`，说明窗口创建/在屏正常。
2. **试图把 KART 带到前台**：
   - `osascript … set frontmost of (first application process whose unix id is <pid>) to true` 后前台仍是 DeepSeek Harness；
   - `NSRunningApplication(processIdentifier:).activate(options: [.activateAllWindows, .activateIgnoringOtherApps])` 返回 `true`，但随后 `NSWorkspace.shared.frontmostApplication` 是 `loginwindow 424`，且 `app.isActive=false`；
   - `CGSessionCopyCurrentDictionary()` 显示 `CGSSessionScreenIsLocked=1`；CUA `getCapabilities()` 显示 `sessionLocked: true`，`cua.getApp("10966").getWindows()` 抛 `ToolCallError: SESSION_LOCKED: macOS is locked; unlock it and read fresh state before resuming`。按 computer-use 规则停止 UI 操作。
3. **输入源切换/验证**：Swift + Carbon TIS：
   - 当前 `com.apple.keylayout.ABC` → `TISSelectInputSource(com.apple.inputmethod.SCIM.ITABC)` 返回 `status=0`，当前源变为 `com.apple.inputmethod.SCIM.ITABC`，`AppleSelectedInputSources` 显示 `Input Mode = com.apple.inputmethod.SCIM.ITABC`；
   - `TISSelectInputSource(com.apple.keylayout.ABC)` 返回 `status=0`，当前源恢复 `com.apple.keylayout.ABC`，`AppleSelectedInputSources` 恢复为 ABC。
   - 结论：切输入源的路径可用；阻塞点不是输入源，而是会话锁屏导致 KART 无法获得键盘焦点。
4. **可访问性（AX）读取**：
   - System Events 报 `count of windows = 0`，进程 UI 元素只有 `AXApplication`、`AXMenuBar`；
   - `AXUIElementCopyAttributeValue(app, kAXWindowsAttribute)` 返回的元素 `role=AXApplication title=kart`，无 position/size；
   - `AXUIElementCopyElementAtPosition(app, 850, 408, …)` 命中的也是 `AXApplication`。
   - 在本机锁屏状态下，外部 AX 读不到 Viva 的文本框/按钮，“输入消息”“备注”的 `Value/Focused` 无法确认。
5. **窗口截图**：`screencapture -x -l 2458 …` 输出 `could not create image from window`，未生成文件；`CGWindowListCreateImage` 在 macOS 15+ SDK 已废弃不可用。因此无法保留候选窗/组合下划线/焦点截图。
6. **PID 定向事件注入实验**（仅为确认是否能在锁屏下取得真实 IME 证据）：
   - 期间在 `native/internal/ui/shell.go` 临时加入环境变量 `KART_IME_TRACE` 门控的状态日志（只在设置时写 `message/note/sent/last`），记录字段绑定值；**提交前已还原，不在分支差异中**。
   - `CGEventPostToPid` 向 KART 发送 Cmd+Q 使进程退出，说明事件能到达 `NSApplication` 并被菜单快捷键处理；
   - 但向 PID 发送普通 `a`、Tab 后 `a`，以及按窗口估算的“输入消息”坐标（850,408 等 7 个点，带窗口号字段）点击后发送 `a`，状态日志均无变化（始终 `message="" note="" sent=0`）。未再向 PID 注入拼音按键，因为无法验证文本框是否收到/IME 是否激活。
   - 这不是产品失败结论；只说明锁屏下后台进程无法被外部点击/键入聚焦，无法取得真实 IME 证据。
7. **未做的事**：未解锁会话，未向锁屏输入，未尝试密码，未用 HID 级全局事件（会操作锁屏），未改应用代码/输入源配置；未用无头结果冒充真实 IME。

## 逐项判定

| 验收项 | 判定 | 依据 |
| --- | --- | --- |
| 真实拼音组合输入（preedit/下划线/候选窗出现） | **✗ 未认证（阻塞）** | 会话锁屏；KART 无法前台/键盘聚焦；无截屏/ AX 读取能力；未发送真实 IME 按键 |
| 真实输入法确认（空格/数字选词，文本落为中文，不误发） | **✗ 未认证（阻塞）** | 同上，未进入组合阶段 |
| 真实输入法取消（Esc，候选窗关闭、组合文本撤销） | **✗ 未认证（阻塞）** | 同上 |
| 组合中焦点切换（点“备注”/“发送”/Tab，无残留误提交） | **✗ 未认证（阻塞）** | 同上；外部点击无法聚焦 |
| 候选窗位置/跟随光标、组合下划线渲染 | **✗ 未认证** | 无法截图观察 |
| 组合中 Backspace/方向键/Enter 被 IME 消费、不触发按钮 | **✗ 未认证** | 未执行 |
| 组合中首次点击“发送”是否被 IME 消费、组合文本是否随点击发送 | **✗ 未认证** | 未执行 |
| 真实剪贴板/编辑菜单交互 | **✗ 未认证** | 未执行 |
| 日语罗马字 IME | **✗ 未认证** | 未执行 |
| Windows 10/11 微软拼音、Linux IBus/Fcitx5 | **✗ 未认证** | 不在本机范围，未执行 |

ticket-01 已记录的 headless / vivahead 通路（`compose/type/keys`、可访问 `Value`、焦点切换）仍只是**无头模拟**，见 [ticket-01-viva-shell.md](ticket-01-viva-shell.md) “中文/日文 IME”一节；不能据此把上表任何一项改为“已验证”。

## 解锁后的复验步骤

1. 确认会话未锁定：`swift -e 'import CoreGraphics; print((CGSessionCopyCurrentDictionary() as? [String:Any])?["CGSSessionScreenIsLocked"] ?? "nil")'` 应输出 `0`；CUA `getCapabilities().sessionLocked` 应为 `false`。
2. `cd native && go tool viva build && ./scripts/check-window.sh`；再启动 `./build/kart`。用 `osascript -e 'tell application "System Events" to set frontmost of (first application process whose unix id is <pid>) to true'` 或点击窗口带到前台，确认 `NSWorkspace.shared.frontmostApplication` 为 `kart`/`KART`。
3. 记录输入源（`defaults read com.apple.HIToolbox AppleSelectedInputSources` 或 TIS 当前源）。用 Control+Space 或 `TISSelectInputSource` 切到 `com.apple.inputmethod.SCIM.ITABC`，并确认 TIS 当前源已是拼音。可用 `docs/m0/ticket-01-ime-verification.md` 同目录日志里的 TIS Swift 片段思路。
4. 按 [ticket-01-viva-shell.md](ticket-01-viva-shell.md) “人工验证步骤（macOS，真实中文/日文 IME）”第 3–9 步执行：
   - 点击“输入消息”，输入 `nihao`，观察候选窗位置与组合下划线；截图（`screencapture -x -l <KART window id> <artifact>`，并保留窗口 id 与坐标）；
   - 空格/数字选词，核对文本框文本为“你好”、状态仍为“已发送 0 次”；点“发送”后为“已发送 1 次：你好”；
   - 再次输入 `nihao` 后按 Esc，记录是否真正取消；组合中 Backspace/Enter 的行为；
   - 组合中点“备注”/Tab/“发送”，记录字段值与是否误发；
   - 日语罗马字 `nihon` 选“日本”重复。
5. 读取方式交叉核对：优先 System Events/AX 读文本框 `value` 与焦点；若解锁后 AX 仍读不到真实窗口控件，则记录为独立问题并改用截图/OCR 或人工观察，不要凭无头值写“已验证”。
6. 清理：清空测试文本，切回 `com.apple.keylayout.ABC`（确认 TIS 当前源与 `AppleSelectedInputSources`），退出 KART；把截图与命令日志存 `docs/m0/artifacts/ticket-01/ime/`。

## 证据与边界

- 原始尝试日志：[artifacts/ticket-01/ime/attempts.log](artifacts/ticket-01/ime/attempts.log)（环境、会话、窗口、激活、CUA、AX、截图、输入源切换、PID 事件探测）。
- 干净构建确认：`go tool viva build` 成功；`native/scripts/check-window.sh` 输出 `owner=kart pid=… name=KART layer=0 onscreen=1 width=706 height=580`。
- 本次未产生任何真实 IME 截图/候选窗图像；`ime/` 目录下除本日志外无伪造或替代证据。
- 未认证项与 ticket-01 原文一致，并新增“锁屏/无前台会话时无法取真实 IME 证据”的环境限制。
- 触发本记录的事件是控制台会话锁屏，与 KART/Viva 功能无关；但阻塞期间不能推断真实 IME 正常或异常。
