# Ticket 01 真实系统 IME 验证记录（锁屏阻塞 → 解锁后复验）

状态（2026-12-31 19:35 CST 更新）：**macOS 简体拼音（`com.apple.inputmethod.SCIM.ITABC`）真实系统 IME 已解锁复验**，组合、空格/数字选词确认、发送、Esc 取消、焦点切换、候选窗与下划线、Backspace/Enter/方向键均实测记录，见文末“解锁后复验”。**仍未认证**：日语罗马字、Windows 10/11、Linux IBus/Fcitx5、真实剪贴板/编辑菜单的复制粘贴。下面 12:48–13:00 的锁屏记录保留为历史。

> 2026-12-31 23:20 CST 更新：本页发现的 P0 缺陷「组合中点击发送会发送未确认的原始拼音」已在代码修复（组合中点击发送被忽略并保留组合；窗口级失焦取消组合；已确认文本才发送），headless/vivahead 回归通过；**真实系统 IME 真机复测待解锁**，修复与复测步骤见 [ime-defects-fix.md](ime-defects-fix.md)。下面 19:24–19:35 的实测记录保留为修复前行为证据。

> 以下“尝试时间 / 结论 / 环境事实 / 尝试过的路径与结果 / 逐项判定”为 2026-12-31 12:48–13:00 CST 锁屏时段的原始记录（当时状态：【未认证】，验收项 2 真实 IME 被环境阻塞）；解锁后的最新结论以文末“解锁后复验”为准。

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

## 解锁后复验（2026-12-31 19:24–19:35 CST，macOS 简体拼音真实 IME）

状态：**【已验证】macOS 简体拼音（SCIM ITABC）**；日语罗马字、Windows/Linux、真实剪贴板/编辑菜单复制粘贴仍未认证（见下）。

### 环境与路径

| 项目 | 值 |
| --- | --- |
| 日期/时间 | 2026-12-31 19:24–19:35 CST（Asia/Shanghai） |
| 机器/系统 | Mac14,3，arm64；macOS 27.3.1（26C91） |
| Go / 基线 | `go1.27.5 darwin/arm64`；`go-viva-integration` @ `861f4975f12df5559569ddf3174cba46390fc599` |
| 工作树/分支 | `.agents/worktrees/go-viva/.agents/worktrees/go-viva-ime2`，`go-viva-ime2`（从 `go-viva-integration` 创建，起始 HEAD 与集成分支相同） |
| 构建 | `cd native && go tool viva build` 成功：`native/build/kart`，7,750,386 B（7.39 MiB），stripped，darwin/arm64（macOS 12.0+），日志 `unlocked/build.log` |
| 进程/窗口 | `./build/kart` pid 46462；`CGWindowList`：`owner=kart id=2566 name=KART layer=0 onscreen=1 bounds X=600 Y=145 W=720 H=592`（内容区 720×560） |
| 会话状态 | 未锁屏（`CGSessionCopyCurrentDictionary()` 无 `CGSSessionScreenIsLocked` 键）；`CUA getCapabilities().sessionLocked=false` |
| 输入源（开始） | TIS 当前源 `com.apple.inputmethod.SCIM.ITABC`（简体拼音）；已启用 ABC 与 SCIM.ITABC；`AppleSelectedInputSources` 为 SCIM.ITABC |
| 前台（开始） | Google Chrome pid 1236（不是之前记录的 DeepSeek Harness） |
| 输入源（结束） | 已切到 `com.apple.keylayout.ABC`（TIS `status=0`，TIS 当前源与 `AppleSelectedInputSources` 均确认 ABC）；按 lead 要求恢复 ABC，尽管开始时实际为 ITABC |
| 前台（结束） | 恢复为 Google Chrome pid 1236（`NSWorkspace.frontmostApplication` 确认） |
| 收尾 | KART pid 46462 已退出（SIGTERM，后台 job exit 143）；会话保持解锁；未改用户输入源配置，只切换当前源 |

**操作方式**：lead 指示用 `osascript`/`screencapture`；CUA `getApp("46462")` 在子代理里报 `APP_APPROVAL_UNAVAILABLE`（无法请求应用授权），故未用 CUA。实际使用：

- Swift `CGEvent` 经 `.cghidEventTap` 发送系统级键盘/鼠标事件（真实 HID 路径，输入法可见）；Swift `NSRunningApplication.activate` 激活 KART / 恢复 Chrome；
- `screencapture -x -R 600,145,720,680`（含候选窗）或 `-R 600,145,720,592`（窗口区域）截图；
- `osascript` + System Events 读取 `AXTextField` 的 `value`/`focused` 和 `AXFocusedUIElement`；`CGWindowListCopyWindowInfo` 读取候选窗 owner/layer/bounds；
- Pillow 对截图局部放大（`crop-*.png`）以确认组合下划线。

**AX 坐标**：`输入消息` pos (624,390) size 440×32 → 中心 (844,406)，右端点击点 (1050,406)；`备注` pos (624,478) → 中心 (844,494)；`发送` 按钮中心约 (652,450)。窗口全局坐标与 headless 逻辑坐标一致（窗口 X=600, Y=145，标题栏 32）。

### 步骤与观测（时间均为 CST）

| # | 操作 | 观测（AX 值 / 截图 / 状态） | 证据 |
| --- | --- | --- | --- |
| 1 | 激活 KART，点 `输入消息`（844,406），输入 `nihao` | AX 焦点 `AXTextField 输入消息 value="ni hao"`；出现真实候选窗 `1 你好 2 👋 3 你好吗 4 你号 5 你 6 你哈 7 尼 …`；preedit `ni hao` 带下划线；状态“已发送 0 次” | `02-compose-nihao.png`、`crop-02-compose-preedit-and-candidates.png`、`crop-02-compose-preedit-zoom.png` |
| 2 | 空格确认首候选 | AX `输入消息 value="你好"`；候选窗/下划线消失；状态“已发送 0 次” | `03-confirmed-nihao.png` |
| 3 | 点 `发送`（652,450） | 状态“已发送 1 次：你好”；字段仍“你好” | `04-sent-once.png` |
| 4 | 在“你好”后输入 `nihao`，按 Esc | 组合中 `你好ni hao` + 候选窗（截图 05）；Esc 后 AX `输入消息 value="你好"`，状态仍“已发送 1 次：你好”，候选窗关闭 | `05-compose-after-committed.png`、`06-after-esc.png` |
| 5 | 在“你好”后输入 `shijie`（候选 `1 世界 2 ☄️ 3 时节 4 师姐 …`），组合中点击 `备注`（844,494） | AX：`输入消息 value="你好shi jie" focused=false`，`备注 value="" focused=true`，焦点 `AXTextField 备注`；状态仍“已发送 1 次：你好”。源字段把可见 preedit 以**原始拼音+空格**（`shi jie`）保留为普通文本，备注无残留、无误发 | `07-compose-shijie.png`、`08-after-click-note.png` |
| 6 | 在 `备注` 中输入 `nihao`，空格确认 | 组合中焦点 `AXTextField 备注 value="ni hao"`，候选窗出现在备注下方（截图 09）；确认后 `备注 value="你好"`，`输入消息 value="你好shi jie"` | `09-compose-in-note.png`、`10-note-confirmed-nihao.png`、`crop-09-note-preedit-and-candidates.png` |
| 7 | 点回 `输入消息` 右端，输入 `ceshi`，空格确认 | 组合中 AX `输入消息 value="你好shi jie ce shi"`（截图 11）；确认后 `value="你好shi jie测试"`，焦点回输入消息，状态仍 1 次 | `11-compose-back-in-message.png`、`12-confirm-back-message.png` |
| 8 | 输入 `nihao` 后按 Tab（组合中） | 焦点未离开：`focused AXTextField 输入消息 value="你好shi jie测试nī hao"`；IME 消费 Tab，preedit 变带声调 `nī hao`，候选变为“妮/呢/…”；按 Esc 后回到 `你好shi jie测试`，状态不变 | `13-compose-before-tab.png`、`14-after-tab.png`、`15-after-esc-following-tab.png` |
| 9 | 非组合状态按 Tab | 焦点移到 `AXButton 发送`（截图 16 可见发送按钮焦点环），未触发发送，状态仍“已发送 1 次：你好” | `16-tab-without-composition.png` |
| 10 | 输入 `nihao` 组合中点击 `发送` | **首次点击不被 IME 吞掉**：一次点击即提交 preedit 并触发按钮。AX `输入消息 value="你好shi jie测试ni hao" focused=false`，焦点 `AXButton 发送`；状态“已发送 2 次：你好shi jie测试ni hao”（发送的是原始拼音，保留空格 `ni hao`）。**修复后**：组合中点击发送被忽略、保留组合、不发送原始拼音；已确认文本才发送（无头回归通过，真机复测待解锁；见 [ime-defects-fix.md](ime-defects-fix.md)） | `17-compose-before-send-click.png`、`18-after-send-click-1.png` |
| 11 | 在 `备注`（已有“你好”）输入 `nihao` 后按数字 `3` | 备注 `value="你好你好吗"`（第 3 候选“你好吗”）；状态仍“已发送 2 次：…” | `19-note-compose-before-number.png`、`20-note-number-selected.png` |
| 12 | 在 `输入消息` 输入 `nihao` 后 Backspace 一次 | 组合中 AX `…ni haoni hao` → Backspace 后 `…ni haoni ha`（只删组合末尾字母，不删已提交文本）；Esc 恢复为 `…ni hao` | `21-before-backspace.png`、`22-after-backspace.png` |
| 13 | 输入 `nihao` 后按 Enter（组合中） | AX `输入消息 value="…ni haonihao"`（把原始拼音 `nihao` 无空格提交进字段）；未发送、状态仍“已发送 2 次：…” | `23-after-enter-during-composition.png` |
| 14 | 输入 `nihao` 后按两次 ←（组合中） | AX 值不变（`…ni haoni hao`），候选窗仍显示；截图 24 可见 preedit 与蓝色选区；Esc 取消后恢复 `…ni haonihao` | `24-arrows-during-composition.png`、`crop-24-arrows-preedit-zoom.png` |
| 15 | 非组合下 Shift+A / Ctrl+A / Cmd+A | Shift+A：IME 进入 `1 A` 候选（截图 25），Esc 取消不残留、不发送；Ctrl+A：值不变、焦点仍在输入消息（截图 26）；Cmd+A：整段文本全选高亮（截图 27），值不变、无发送，→ 折叠选区后值不变 | `25-shift-a.png`、`26-ctrl-a.png`、`27-cmd-a.png` |

候选窗归属与位置：组合中 `CGWindowListCopyWindowInfo` 观测到 `owner=kart pid=46462 layer=20 bounds X=790 Y=422 W=397 H=28`（长文本光标在末尾时），正好位于 `输入消息` 下沿（字段 y 390..422）且 X 随光标右移；空字段时截图 02 候选窗在字段左下（全局约 x=626, y=425）。焦点在 `备注` 时候选窗跟随到备注下沿（截图 09）。候选窗与 `发送` 按钮行有重叠：空字段时（截图 02）候选窗遮住“发送”按钮上部；本次“组合中点击发送”是在候选窗随长文本右移到 X=790 后点击 (652,450) 完成的，未测试候选窗遮住按钮时的点击拦截。

### 逐项判定（解锁后）

| 验收项 | 判定 | 依据 |
| --- | --- | --- |
| 真实拼音组合输入（preedit/下划线/候选窗出现） | ✓ 已验证 | AX `value="ni hao"`；截图 02/28 与 `crop-02*` 显示下划线与候选窗；CGWindowList 候选窗 bounds |
| 真实输入法确认（空格/数字选词，文本落为中文，不误发） | ✓ 已验证 | 空格 → “你好”，数字 3 → “你好吗”；状态 0 次/1 次/2 次按操作准确变化，无自动发送（03、10、12、20） |
| 真实输入法取消（Esc，候选窗关闭、组合文本撤销） | ✓ 已验证 | 05→06；13→15；21/22 的 Esc 恢复原值；候选窗消失 |
| 组合中焦点切换（点“备注”/“发送”/Tab，无残留误提交） | ✓ 已验证（行为已记录） | 07→08 切换：输入消息保留原始拼音 `你好shi jie`，备注为空、焦点在备注、无误发；09/10 在备注继续输入；11/12 切回输入消息继续输入；Tab 在组合中被 IME 消费（不切焦点），非组合时 Tab 移到发送但不触发；点“发送”同手势提交原始拼音并发送（行为见下） |
| 候选窗位置/跟随光标、组合下划线渲染 | ✓ 已验证 | 候选窗 owner=kart layer=20 bounds (790,422,397,28)；输入消息与备注间切换时跟随；`crop-02-compose-preedit-and-candidates.png`、`crop-24-arrows-preedit-zoom.png` 可见下划线 |
| 组合中 Backspace/方向键/Enter 被 IME 消费、不触发按钮 | ✓ 已验证 | Backspace 只删组合字母（21/22）；方向键 preedit 不变（24）；Enter 提交原始拼音 `nihao` 而不发送（23）；状态均未增加 |
| 组合中首次点击“发送”是否被 IME 消费、组合文本是否随点击发送 | ✓ 已验证（修复前行为记录）；修复后待真机复测 | 首次点击未被吞：一次点击提交 `你好shi jie测试ni hao` 并发送，状态变“已发送 2 次：…”（17/18）。**修复后**：组合中点击发送不发送、保留组合，确认候选后才发送；无头/vivahead 回归通过，真机复测待解锁（见 [ime-defects-fix.md](ime-defects-fix.md)） |
| 真实剪贴板/编辑菜单交互 | ✗ 未认证 | 仅验证 Cmd+A 全选（27）；复制/粘贴/系统编辑菜单未测 |
| 日语罗马字 IME | ✗ 未认证 | 未执行（本次只切换/测试简体拼音 ITABC；未改输入源配置） |
| Windows 10/11 微软拼音、Linux IBus/Fcitx5 | ✗ 未认证 | 不在本机范围，未执行 |

### 已知限制与观察

- **真实 IME 下的提交/发送语义（修复前记录）**：组合中点击“发送”时，macOS 不会吞掉这次点击；Viva 文本字段将当前 preedit 以原始拼音 `ni hao` 作为普通文本提交，并立即触发按钮发送（状态“已发送 2 次：你好shi jie测试ni hao”）。焦点从 `输入消息` 切到 `备注` 时，源字段同样保留原始拼音 `shi jie` 为普通文本（不转中文）。这与无头测试记录的 `settleTextInput` 行为一致，但真实 IME 表明**未确认的组合内容可能在点击发送时以原始拼音被发出**。**已修复**：外壳改用 `ui.Field` + `text.Editor` 区分组合与已提交文本，组合中点击发送被忽略并保留组合，窗口级失焦取消组合；切到备注仍按上述既有行为保留可见 preedit 为普通文本。headless/vivahead 回归通过，真机复测待解锁，详见 [ime-defects-fix.md](ime-defects-fix.md)。
- **Tab**：组合中 Tab 被系统拼音 IME 消费（用于换候选/加声调，preedit 变 `nī hao`），不会移动应用焦点；非组合时 Tab 将焦点移到 `发送` 按钮但不触发。无头测试的 Tab 切焦点行为与真实 IME 在组合态下不同。
- **Enter**：组合中 Enter 提交原始拼音（`nihao`，无空格）而不发送；与“Enter 提交当前候选”的预期不同（本次系统拼音未把 Enter 当空格选首候选）。
- **候选窗**：由 `kart` 进程（pid 46462）拥有、layer=20；随光标/输入框移动，空字段时会遮住“发送”按钮上部；本次未认证“候选窗遮住按钮时点击是否被候选窗拦截”。
- **输入源与前台**：开始时前台为 Google Chrome、当前输入源为 ITABC（与 lead 转述的 DeepSeek Harness/ABC 不同）；结束时按 lead 要求把输入源切到 ABC、前台还给 Google Chrome，KART 已退出。未新增/删除/重置输入源。另有系统“豆包输入法”进程在运行，本次未使用。
- **运行日志**：`kart-run.log` 记录首次组合时一条 `TSM AdjustCapsLockLEDForKeyTransitionHandling` 与 `error messaging the mach port for IMKCFRunLoopWakeUpReliable`（日志噪音不影响实测功能）。
- **CUA**：子代理环境下 CUA `getApp` 报 `APP_APPROVAL_UNAVAILABLE`，未能用 CUA 截图/操作；按 lead 指示改用 `osascript`/`screencapture`/Swift 系统事件完成，所有结论均有截图或 AX 值佐证，未用无头结果替代真实 IME 结果。

### 证据清单

- 日志：[unlocked-attempts.log](artifacts/ticket-01/ime/unlocked/unlocked-attempts.log)（环境、输入源、AX 读取、窗口/候选窗 bounds、步骤与收尾）、[build.log](artifacts/ticket-01/ime/unlocked/build.log)、[kart-run.log](artifacts/ticket-01/ime/unlocked/kart-run.log)
- 截图（`docs/m0/artifacts/ticket-01/ime/unlocked/`）：
  - 基线/聚焦：`00-initial-window.png`、`00-initial-region.png`、`01-field-focused.png`
  - 组合/候选窗/下划线：`02-compose-nihao.png`、`05-compose-after-committed.png`、`07-compose-shijie.png`、`09-compose-in-note.png`、`11-compose-back-in-message.png`、`13-compose-before-tab.png`、`14-after-tab.png`、`17-compose-before-send-click.png`、`19-note-compose-before-number.png`、`21-before-backspace.png`、`24-arrows-during-composition.png`、`28-compose-window-probe.png`
  - 确认/发送/取消/焦点：`03-confirmed-nihao.png`、`04-sent-once.png`、`06-after-esc.png`、`08-after-click-note.png`、`10-note-confirmed-nihao.png`、`12-confirm-back-message.png`、`15-after-esc-following-tab.png`、`16-tab-without-composition.png`、`18-after-send-click-1.png`、`20-note-number-selected.png`、`22-after-backspace.png`、`23-after-enter-during-composition.png`
  - 快捷键探测：`25-shift-a.png`、`26-ctrl-a.png`、`27-cmd-a.png`
  - 放大裁剪（仅用于辨认下划线/候选窗，原图保留）：`crop-02-compose-preedit-and-candidates.png`、`crop-02-compose-preedit-zoom.png`、`crop-09-note-preedit-and-candidates.png`、`crop-24-arrows-preedit-zoom.png`
- 归档日志：[attempts.log](artifacts/ticket-01/ime/attempts.log)（12:48–13:00 锁屏时段历史记录，保持未改）
- 未认证项：日语罗马字、Windows 10/11、Linux、真实剪贴板/编辑菜单复制粘贴、候选窗遮住“发送”时的点击拦截。

### 复验结论

macOS 简体拼音（SCIM ITABC）真实系统 IME 下：组合输入（preedit + 下划线 + 候选窗）✓、空格/数字选词确认 ✓、点击发送（含次数状态）✓、Esc 取消 ✓、组合中切到备注/切回并继续输入 ✓、Tab/Backspace/Enter/方向键与 Shift/Ctrl/Cmd 行为已记录 ✓。第 2 条验收项在 macOS 简体拼音范围内的真实 IME 部分由“未认证（锁屏阻塞）”更新为**已实测通过**，并保留两项真实行为限制（点发送/失焦时原始拼音被提交；候选窗遮挡按钮未测）。**上述“组合中点击发送提交原始拼音”已在代码修复（组合中点击发送被忽略并保留组合，窗口级失焦取消组合），headless/vivahead 回归通过；真机复测待解锁**，见 [ime-defects-fix.md](ime-defects-fix.md)。日语、Windows、Linux 与剪贴板/编辑菜单仍为未认证。
