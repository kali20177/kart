# P0 准入 IME 缺陷修复记录（ticket 01 发送 / ticket 03 终端 preedit 与失焦残留）

状态（2026-12-31 23:20 CST）：**代码修复完成，headless / vivahead 回归通过；macOS 真实系统 IME 真机复测待解锁**（检查时 `CGSSessionScreenIsLocked=Yes`）。本文不改 [go-no-go.md](go-no-go.md)；P0 准入门槛是否关闭由 lead 依据本文与真机复测决定。

- 分支：`go-viva-imefix`（基于 `go-viva-integration` `2abec84`）。
- 缺陷证据：[ticket-01-ime-verification.md](ticket-01-ime-verification.md)「解锁后复验」步骤 10 / 逐项判定；[ticket-03-terminal-pty-vim.md](ticket-03-terminal-pty-vim.md)「解锁后真机复验：终端 IME 与剪贴板」的「组合中切到其它应用」与「内嵌 preedit 绘制」两行。
- 产物：[artifacts/ime-fix/](artifacts/ime-fix/)（verify 日志、vivahead 重放日志、无头截图、PTY 字节录制）。

## 1. 外壳：组合中点击「发送」提交未确认的原始拼音

### 根因

`native/internal/ui/shell.go` 之前把 `shell.Message` 直接绑定给 `vui.TextField(&shell.Message, ...)`（字符串绑定）。Viva v0.7.3 的字符串绑定在每次声明时把编辑器的**可见文本**写回 `*string`（`base/text_value.go:fieldOf`：`typed := bound.field.Text()`；`base/field.go:Snapshot`：`value := editor.String()`），而 `editor.String()` 包含输入法正在标记的 preedit；`CommittedString()` 才排除当前组合（`text/editor.go:174-217`）。点击「发送」时，按钮的 `Clicked()` 处理发生在同一帧的声明阶段，`shell.Message` 已含 preedit（真实 macOS 上即 `你好shi jie测试ni hao`，见 ticket-01 证据 17/18），`send()` 未区分组合中与已确认文本，于是把未确认的原始拼音发出。

Viva 的焦点交接（`app/painter.go:settleTextInput` / `syncTextInput`）对普通 `text.Editor` 字段只结束 tentative composition，不会替应用把 preedit 从 `editor.String()` 里排除；因此必须在应用侧持有编辑器并检查 `Composition()`。

### 修复（`native/internal/ui/shell.go`、`native/internal/app/app.go`）

- 两个输入框改用 `ui.Field` 并 `Bind` 到外壳自己持有的 `*text.Editor`；`Page()` 每次绘制开头把 `Message`/`Note` 同步为字段的可见文本（含 preedit），保持既有测试与状态行语义。
- `Shell.MessageComposing()` 读取 `messageEditor.Composition()`；`send()` 在组合中直接返回，不发送、不提交、不改状态；非组合时用 `messageEditor.CommittedString()` 作为发送草稿。
- **行为选择：忽略点击并保留组合**（未确认组合绝不发送；状态仍显示发送次数不变）。组合中点击「发送」后焦点会移到按钮；此时组合在编辑器里仍处于 active 状态，重新聚焦输入框（如 `access focus` 或 Tab 返回）可继续确认/取消。若用户用鼠标点回输入框内部，Viva 的 `SetSelection` 会按平台惯例结束组合并把可见 preedit 变成普通文本（`text/editor.go:255-272`）。
- 键盘路径：本外壳没有 Enter-to-send 功能；组合中 Enter 由 IME 处理、不触发发送（既有测试保持）。焦点在「发送」按钮上按 Enter 会触发按钮，与点击走同一个 `send()` 守卫；`TestImeTabDuringCompositionMovesFocusWithoutSending` 已覆盖（Tab 移焦到按钮后按 Enter，`Sent` 仍为 0、组合保留）。
- 焦点从「输入消息」移到「备注」：用 `ui.FocusBind` / `ui.FocusedValue`（`base/focus_bind.go`）检测，移到备注时 `messageEditor.Unmark()` 把可见 preedit 变成普通文本并结束组合——保留既有测试与真机记录的「源字段保留原始拼音」行为，之后点击发送按已提交文本发送。
- 窗口级失焦：`Shell.CancelComposition()` 对两个编辑器调用 `CancelComposition()`（恢复组合前文本、丢弃未确认 preedit）；`app.NewConfig` 的 `OnFocusLost` / `OnDeactivate` 调用它并在有变化时请求重绘。因此切到其它应用再回来，原始拼音不会残留成文本或留待下次确认。

### 行为对照

| 场景 | 修复前 | 修复后（headless / vivahead 断言） |
| --- | --- | --- |
| `前` + `Compose("ni")` → 点「发送」 | 无头：`Sent=1, LastSent="前ni"`；真机：一次点击提交并发送原始拼音 `…ni hao`（ticket-01 步骤 10） | `Sent=0`、状态仍「已发送 0 次」、`Message="前ni"`、`MessageComposing()==true`；见 `TestImeClickingSendWhileComposingNeverSendsRawPreedit` 与 `full-protocol.txt` 的 `compose nihao; click 发送; waitfor 已发送 1 次…` |
| 上一步后确认候选 `你好` → 点「发送」 | — | `Message="前你好"`、`Sent=1, LastSent="前你好"`、状态「已发送 1 次：前你好」 |
| 组合中 Tab 到「发送」再按 Enter | 路径会把含 preedit 的 `Message` 发出 | `Sent=0`、组合保留、状态不变 |
| 组合中切到「备注」 | 源字段保留可见 preedit 为普通文本 | 不变（`Unmark` 提交可见文本）；既有 `TestImeFocusSwitchCommitsToSourceFieldAndNeverLeaks` 保持通过 |
| 组合中窗口失焦 / 失活 | 组合留在编辑器状态；下次确认可能带上旧拼音 | 组合被取消：`前ni` → `前`，`MessageComposing()==false`；新组合 `hao` → `前hao`，确认得 `前好`；见 `TestImeWindowFocusLossCancelsUnconfirmedComposition` 与 `full-protocol.txt` 的 `blur; editor`（`value="…你好" selection=12,12`） |

说明：`go-no-go.md` 处置里写有「失焦不把拼音落地」。本修复把**窗口级失焦**改为取消组合（原始拼音不落地），但**焦点切到备注**仍按既有 ticket-01 真机记录与既有测试保留可见 preedit 为普通文本（`Unmark`），不改变该已验证行为；若产品要求切字段也取消，需要另行决策并改既有测试。

## 2. 终端：内嵌 preedit 只显示首字符

### 根因

`native/internal/ui/terminalview.go` 的 `textInput()` 把 `window.TextInput.Bounds` 设为光标单格（`cellW × cellH`）。Viva v0.7.3 的 macOS 后端按 `Bounds` 的宽高分配 preedit 纹理：`internal/platform/darwin/core_text.m:viva_text_input_bitmap` 中 `pixelWidth = ceil(frameSize.width * scale)`、`pixelHeight = ceil(frameSize.height * scale)`，终端 preedit 以左对齐绘制（`viva_draw_terminal_preedit`），超出 `Bounds` 的内容被裁掉；`native.m:updateTextInput` 又把 `_textFrame` 直接设为该 `Bounds`。因此组合串只露出首字符。无头编辑器不按 `Bounds` 裁剪，所以 headless 之前未暴露。

### 修复

`textInput()` 保持 `Bounds` 原点为光标格（`X = rect.X + cursor.X*cellW`、`Y = rect.Y + viewY*cellH`，候选窗定位 `firstRectForCharacterRange` 仍以该原点/光标偏移为锚点），把 `Width` 扩展为光标格到终端控件右边缘的剩余行宽（最小一格），`Height` 仍为一格。

- 现在 `ni hao` 这类组合的完整 preedit 在光标处按终端等宽字体显示，不再只显示 `n`。
- 回归：`TestTerminalPreeditSurfaceCoversTheCursorRow`（修复前红：`Bounds width = 8.5`、与 cell 宽相同；修复后绿：原点在光标格、`Width > 2*cellW`、右边缘不超出终端控件）。
- **限制**：Viva v0.7.3 的 preedit surface 是单行、不换行；组合串长于当前行剩余宽度时仍会在终端右边缘被裁。常见拼音/假名组合长度远小于剩余行宽，未观察到影响；若需完全消除需上游按终端网格绘制多行/换行 preedit，或在应用侧自绘 preedit（本次未做）。

## 3. 终端：组合中切到其它应用再返回残留旧组合

### 根因

终端控件用 `State`/`OnEvent` 自行维护 preedit（`TerminalView.onTextEvent`），未启用 Viva 的 tentative composition。Viva v0.7.3 的 macOS 后端只有在 `TextState.TentativeComposition` 为真时才会在窗口失活/失去第一响应者时结束原生组合并回调取消（`internal/platform/darwin/native.m:keyWindowChanged`、`resignFirstResponder`、`endOwnedNativeComposition`；`internal/platform/darwin/callback.go:compositionLost`）。普通 `State`/`OnEvent` 终端在窗口失活时，原生 marked text 被丢弃但应用侧 `preedit`/`State.Composing` 仍保留；返回后 Viva 按旧 `State` 重新展示 preedit，下一次确认会把旧候选与新候选一并提交（真机实测 `测试你好`）。窗口内焦点移到工具条按钮时同样不会清理应用侧 preedit。

### 修复

- `TerminalView.CancelComposition()`：清空 `preedit`，把 `state` 重置为 `window.TextState{Redraw: true}`；返回是否确实丢弃了组合。
- `TerminalView.Draw()`：当 `d.State.Focused == false`（键盘移到同窗口其它控件）时调用 `CancelComposition()`。
- `proto.NewConfig()`：`config.OnFocusLost` 与 `config.OnDeactivate` 调用 `m.view.CancelComposition()`，有变化时返回 `gfx.EventResult{Handled: true, Repaint: true}`（`app/driver.go:LoseFocus/DeactivateWindow` 的无头路径同样触发这两个回调）。
- 取消后下一次重绘时，`TerminalView.textInput()` 返回的 `State` 已不含 `Composing`/旧 `Value`；Viva 的 `presentTextInput`（`internal/platform/darwin/callback.go`）判定 `textInputKeepsComposition` 为假，走非 keep 的 `updateTextInput`，原生侧执行 `discardMarkedText`/deactivate 再 activate（`native.m:3880-3970`），从而丢弃输入法原生 marked text；返回后不会重现旧组合。这是公开 `app.Config` 回调 + `TextState` 同步路径，不需要改 Viva。
- 既有「组合中按键不进入 PTY」的保证保持不变：`onKey` 在 `state.Composing || preedit != ""` 时继续吞掉所有原始按键；取消后 `preedit==""`、`Composing==false`，正常按键/输入恢复。`onTextEvent` 的 `TextSetMarked`/`TextInsert`/`TextUnmark`/`TextCancelComposition` 语义未变。
- 备选（未采用）：启用 Viva v0.7.3 的 `TentativeComposition` 显式 opt-in（`text/composition.go`、`window/text_input.go` 的 `CompositionPhase`）。它需要为 `State` 提供稳定的 `CompositionIdentity`（类型字段未导出，需借助 `text.Editor` 取得身份）并处理 `CompositionCancel` 事件；跨平台路径更多，本次用更小的公开回调方案覆盖窗口失焦/失活与同窗口移焦。若真机复测发现原生 IME 在其它路径仍保留 marked text，可再评估该 opt-in 或上游补丁。

### 行为对照

| 场景 | 修复前 | 修复后（headless / vivahead 断言） |
| --- | --- | --- |
| 终端组合 `ni hao` 的内嵌 preedit | `Bounds` 8.5px（单格），只显首字符 | `Bounds` 覆盖光标右侧整行；回归 `TestTerminalPreeditSurfaceCoversTheCursorRow` |
| 组合 `ceshi` 后窗口失焦（`blur` / `LoseFocus`） | `Preedit()=="ceshi"`，状态保留 | `Preedit()==""`、`editor` 为 `ok value="" selection=0,0`；PTY 0 字节；新组合 `nihao` → `Preedit()=="nihao"`，提交 `你好` 只写入 6 字节 |
| 组合 `shijie` 后窗口失活（`DeactivateWindow`） | 组合保留 | `Preedit()==""`；重新激活后新组合独立提交 |
| 组合 `ceshi` 后点击工具条「回到底部」 | 应用侧 preedit 保留 | `Preedit()==""`；PTY 无字节；返回终端后新组合 `nihao` 提交 `你好` |
| vivahead 终端脚本 raw 录制 | 原为 `你好日本語`（15 字节） | 追加 `blur` 段后为 `你好日本語你好`（21 字节，`ime-raw.txt`），无 preedit/控制字节；日志含 `ok value="ceshi" selection=5,5` 后接 `ok value="" selection=0,0` |

无头驱动不能模拟真实 macOS IME「旧组合与新候选合并提交」的原生行为；本修复中「原生 marked text 被丢弃」的依据是 Viva 源码路径（上述）与真机待复测，不能仅凭 headless 结果写成真机已验证。

## 4. 验证命令与结果

全部在 `native/` 下执行（Go 1.26，macOS arm64，Viva v0.7.3）：

| 命令 | 结果 |
| --- | --- |
| `go test ./... -count=1` | 通过（所有包 ok；含 `internal/app`、`internal/proto`、`e2e`、`internal/terminal` 等） |
| `go test -tags vivahead ./... -count=1` | 通过（所有包 ok） |
| `go vet ./...` | 通过（`VET_OK`） |
| `go tool viva vet ./...` | 通过（`VIVAVET_OK`） |
| `gofmt -l .` | 无输出 |
| `KART_ARTIFACT_DIR=docs/m0/artifacts/ime-fix/headless ./scripts/verify-headless.sh` | `verify-headless: PASS`（日志 `artifacts/ime-fix/headless/`；含 `vivahead-full.log`、`vivahead-cpu.log`、截图） |
| `KART_ARTIFACT_DIR=docs/m0/artifacts/ime-fix/terminal ./scripts/verify-terminal.sh` | `verify-terminal: PASS`（含 `-race ./internal/terminal ./internal/proto`、基准/指标、vivahead 终端 e2e） |
| 手工重放 `cmd/kart` vivahead + `testdata/headless/full-protocol.txt` | 退出 0，无 `error` 行；日志 `artifacts/ime-fix/shell-replay/vivahead-full.log`：状态保持 `已发送 1 次：…` 后最终 `已发送 2 次：你好世界にほん日本語你好`，`blur` 后 `ok value="你好世界にほん日本語你好" selection=12,12` |
| 手工重放 `cmd/proto-terminal` vivahead + `testdata/headless/terminal.txt` | 退出 0，无 `error` 行；日志 `artifacts/ime-fix/terminal-replay/vivahead-terminal.log`：`ok value="ceshi" selection=5,5` → `ok value="" selection=0,0`；`ime-raw.txt` 21 字节 `你好日本語你好` |

### 修复前失败（红）记录

- `go test ./internal/proto -run 'TestTerminalPreeditSurfaceCoversTheCursorRow|TestIMECompositionIsDroppedWhenFocusLeaves' -count=1`：
  - `proto_test.go:431: preedit Bounds width = 8.5, only a cursor cell (cell width 8.5)`
  - `proto_test.go:481: preedit after losing the keyboard = "ceshi", want cleared`
- 外壳旧测试 `TestImeClickingSendWhileComposingSendsVisibleTextOnce` 断言旧行为（`Sent=1, LastSent="前ni"`）；新测试 `TestImeClickingSendWhileComposingNeverSendsRawPreedit` 在实现前因缺少 `MessageComposing()` 编译失败，实现后通过。旧测试已替换为新语义。

### 关键新增/修改测试

- `native/internal/app/app_test.go`：`TestImeClickingSendWhileComposingNeverSendsRawPreedit`、`TestImeWindowFocusLossCancelsUnconfirmedComposition`；`TestImeTabDuringCompositionMovesFocusWithoutSending` 追加 Enter 激活按钮断言。
- `native/internal/proto/proto_test.go`：`TestTerminalPreeditSurfaceCoversTheCursorRow`、`TestIMECompositionIsDroppedWhenFocusLeaves`。
- `native/testdata/headless/full-protocol.txt` + `native/e2e/vivahead_test.go`：组合中点发送不发送、确认后发送；`blur` 后编辑器值。
- `native/testdata/headless/terminal.txt` + `native/e2e/terminal_vivahead_test.go`：`compose ceshi` → `blur` → `editor` 为空 → 新组合 `nihao` + `你好`；raw 文件期望更新为 `你好日本語你好`。

## 5. 真机复测（待解锁）

2026-12-31 23:18 CST 检查 `ioreg -n Root -d1`：`CGSSessionScreenIsLocked=Yes`，桌面仍锁屏；未启动/操作任何 GUI，也未使用 computer-use。以下步骤在解锁后执行（沿用 ticket-01 / ticket-03 的解锁验证方法）：

1. 先把输入源切到「简体拼音」（SCIM ITABC），再启动原型；解锁并确认前台可用。
2. 构建：`cd native && go build -o build/kart-imefix ./cmd/kart && go build -o build/proto-terminal-imefix ./cmd/proto-terminal`。
3. 外壳（`build/kart-imefix`）：聚焦「输入消息」，输入 `你好` + 空格确认；输入 `nihao` 让候选窗/preedit 出现（不要确认）；点击「发送」→ 预期状态仍为「已发送 1 次：你好」（不新增发送），输入框仍显示 preedit `你好ni hao`；按空格或 `1` 确认 → 输入框 `你好你好`；再点「发送」→ 预期「已发送 2 次：你好你好」。另测：组合 `shijie` 时 `Cmd+Tab` 切到 Chrome 再切回 → 预期 preedit 消失、输入框只剩已确认文本，随后输入 `nihao` + 空格确认后发送，内容不含旧拼音 `shijie`。截图存 `artifacts/ime-fix/real/`。
4. 终端（`build/proto-terminal-imefix`）：在 `stty raw -echo; cat > raw.txt` 会话中聚焦终端，输入 `nihao` → 预期终端光标处内嵌 preedit 完整显示 `nihao`（不只 `n`），候选窗仍跟随光标格；按 Esc 取消 → raw 0 字节。再输入 `ceshi` 组合中切到 Chrome 再切回（不点击）→ 预期旧 preedit 不再显示；点击终端后输入 `nihao` + 空格确认 → raw 只增加 `你好` 6 字节（不是 `测试你好` 12 字节）。用 `xxd raw.txt` 核对字节并截图。
5. 把真机结果（通过/失败、截图、raw 字节）补记到本文与 ticket-01/ticket-03；在此之前真机项一律标注「待解锁复测」，不要写成通过。

## 6. 遗留与限制

- **真机复测待解锁**（上述两处）；本次无头/vivahead 回归不能替代真实 macOS IME 的候选窗、原生 marked text 与失焦路径验证。Windows/Linux/日语真实 IME 仍未认证。
- 终端 preedit 仍为单行，组合长于当前行剩余宽度会在终端右边缘裁剪（见 §2 限制）。
- 外壳「组合中切到备注」按既有行为把可见 preedit 提交为普通文本；窗口级失焦改为取消组合。候选窗遮住「发送」按钮时的点击拦截仍未测试。
- 未修改 `go-no-go.md`、旧 JS/Vue、`.scratch/`、ticket 文件与 ticket 状态；未推送远端；未删除工作树。
