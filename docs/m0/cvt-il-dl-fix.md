# cvt v1.1.0 偏移滚动区 IL/DL 光标缺陷修复记录

日期：2026-12-31（Asia/Shanghai）。工作树：`go-viva-cvtfix`，基线
`go-viva-integration` `2cde9da`。本页只记录该缺陷的复现、修复路径与回归证据，
不修改 `go-no-go.md`（复判由 lead 统一处理）。

## 结论

- **状态：已修复（本地 vendored 最小补丁 + 回归测试）。**
- `charm.land/cvt` 仍锁 **v1.1.0**，通过 `native/go.mod` 的
  `replace charm.land/cvt => ./third_party/cvt` 使用本地修补的 v1.1.0 源码。
  上游当时没有更新版本或修复提交（见下）。
- 修复点：`native/third_party/cvt/handlers.go` 的 CSI `L`（IL）与 CSI `M`（DL）
  两个处理分支；行内容逻辑未改动。Apache-2.0 许可与来源记录见
  `native/third_party/cvt/PATCHES.md`。
- 回归测试：`native/internal/terminal/kernel_test.go` 中
  `TestILDLInOffsetScrollRegionCursorPosition`、
  `TestILDLInScrollRegionClearsPendingWrap`、`TestScrollRegionInsertAndDeleteLines`
  在修复前失败、修复后通过（红→绿输出见下）。

## 缺陷与标准行为

复现（公开 `terminal.Kernel` 接口，6 行屏）：

1. 输出 `L1`…`L6` 填满 6 行。
2. `CSI 2;5r` 设置滚动区（1-based 第 2..5 行，顶边 0-based 索引 1）。
3. `CSI 2;5H` 把光标放到滚动区顶行（行索引 1、列索引 4）。
4. 执行 `CSI L`（IL）。

修复前行内容正确（第 2 行变空，原第 2 行起下移，滚动区外不变），但光标从
`(0,1)` 变成 `(0,2)`：Y 下移了“顶边行数”1。顶边为 0（默认全屏滚动区）时
`Min.Y + Y` 恰好不变，因此原有 vim/nano 路径和 cvt 自带测试都未暴露该问题。
DL 同样下移，且 `CSI 2;5r` 顶边更大时偏移更大（例如顶边 0-based 3、
光标行 3 时 IL 后变成行 5）。

标准行为（xterm / ECMA-48 / cvt 自己的 IL/DL 测试）：IL/DL 后**行不变**，
光标**列回到左边界**（无左右滚动区时为列 0；启用 DECLRMM/DECSLRM 时为
`scroll.Min.X`）。cvt v1.1.0 的 `emulator_test.go` 对 `IL Simple Insert Line`
和 `DL With Top/Bottom Scroll Regions` 都断言 `pos: uv.Pos(0,1)`，即列归零、
行保持；`IL With Left/Right Scroll Regions` 断言列在左边界 1。注意：**不是
保持原列不变**；原缺陷只影响行，列归位在顶边为 0 时是对的。

另一个同分支的边界缺陷：在右边界处于 pending-wrap（`atPhantom`）状态时执行
IL/DL，旧实现调用 `Screen.setCursorX` 不清除 `atPhantom`，随后打印的字符会先
换行并覆盖下一行；xterm 在 IL/DL 时清除 pending wrap。

## 修复路径调查（为什么不是升级）

| 检查 | 结果 |
| --- | --- |
| `go list -m -versions charm.land/cvt`（`native/`） | `charm.land/cvt v1.0.0 v1.0.1 v1.1.0`；没有更新版本 |
| 上游 `https://github.com/charmbracelet/cvt` 的 `main` | 2026-12-31 检查时 HEAD 为 `47f8fe90e81345a7170bc6dc8d9dbe85d5451f41`，与 `v1.1.0` tag 的提交相同；没有修复提交 |
| `v1.1.0` tag | annotated tag `770ec767875007591df9baed6db51d1e65d983a4` → commit `47f8fe90e81345a7170bc6dc8d9dbe85d5451f41` |
| 换 `charmbracelet/x/vt`？ | 需要迁移 `internal/terminal`/UI 对 cvt 的整套 API（Snapshot、选区、scrollback 等），侵入远大于两行上游补丁，且没有证据表明 x/vt 在此版本组合下无其他回归；不作为本次方案 |

因此选择：**复制 v1.1.0 源码到 `native/third_party/cvt`，只改两个 IL/DL 调用点，
用 `replace` 指向本地**。上游修复发布后按
`native/third_party/cvt/PATCHES.md` 的退出计划删除 vendored 目录并重锁版本；
回归测试留在 `internal/terminal`，不随退出而删除。

## 源码修改

`native/third_party/cvt/handlers.go`（唯一被修改的 vendored 源文件）：

```diff
 e.RegisterCsiHandler('L', func(params ansi.Params) bool {
 	// Insert Line [ansi.IL]
 	n := countParam(params)
 	if e.scr.InsertLine(n) {
-		// Move the cursor to the left margin.
-		e.scr.setCursorX(0, true)
+		_, y := e.scr.CursorPosition()
+		e.setCursor(e.scr.scroll.Min.X, y)
 	}
 	return true
 })
@@
 e.RegisterCsiHandler('M', func(params ansi.Params) bool {
 	// Delete Line [ansi.DL]
 	n := countParam(params)
 	if e.scr.DeleteLine(n) {
-		// If the line was deleted successfully, move the cursor to the
-		// left.
-		// Move the cursor to the left margin.
-		e.scr.setCursorX(0, true)
+		_, y := e.scr.CursorPosition()
+		e.setCursor(e.scr.scroll.Min.X, y)
 	}
 	return true
 })
```

根因：`setCursorX(0, true)` 把当前**绝对** `cur.Y` 传给 `setCursor(x, y,
margins=true)`，后者按 `s.scroll.Min.Y + y` 再叠加一次顶边；且 `setCursorX`
不重置 `Emulator.atPhantom`。`e.setCursor(x, y)` 使用绝对坐标并清除
`atPhantom`；`e.scr.scroll.Min.X` 保持左右滚动区下的左边界语义。完整 diff、
修改文件头部的 Apache-2.0 修改声明、来源 URL/版本/commit、退出计划以及上游
测试运行方式见 `native/third_party/cvt/PATCHES.md`。

`native/go.mod` 新增：

```go
// Local patch for charm.land/cvt v1.1.0 (IL/DL cursor in offset scroll
// regions and pending-wrap clearing). See third_party/cvt/PATCHES.md.
replace charm.land/cvt => ./third_party/cvt
```

`go.sum` 无需改动；`go list -m` 确认解析到
`charm.land/cvt v1.1.0 => <worktree>/native/third_party/cvt`。

## TDD 证据（修复前红 → 修复后绿）

先写回归测试，在未替换 cvt 的 v1.1.0 上运行（红）：

```text
$ cd native && go test ./internal/terminal -run 'TestILDLInOffsetScrollRegionCursorPosition|TestILDLInScrollRegionClearsPendingWrap' -v -count=1
=== RUN   TestILDLInOffsetScrollRegionCursorPosition/IL_keeps_row_and_moves_to_left_margin
    kernel_test.go:243: cursor after "\x1b[L" = (0,2), want (0,1)
=== RUN   TestILDLInOffsetScrollRegionCursorPosition/DL_keeps_row_and_moves_to_left_margin
    kernel_test.go:243: cursor after "\x1b[M" = (0,3), want (0,2)
=== RUN   TestILDLInOffsetScrollRegionCursorPosition/IL_with_top_margin_4
    kernel_test.go:243: cursor after "\x1b[L" = (0,5), want (0,3)
=== RUN   TestILDLInOffsetScrollRegionCursorPosition/DL_with_top_margin_2
    kernel_test.go:243: cursor after "\x1b[M" = (0,2), want (0,1)
=== RUN   TestILDLInOffsetScrollRegionCursorPosition/IL_count_2
    kernel_test.go:243: cursor after "\x1b[2L" = (0,3), want (0,2)
=== RUN   TestILDLInOffsetScrollRegionCursorPosition/DL_count_2
    kernel_test.go:243: cursor after "\x1b[2M" = (0,2), want (0,1)
=== RUN   TestILDLInOffsetScrollRegionCursorPosition/IL_outside_region_is_a_no-op
=== RUN   TestILDLInOffsetScrollRegionCursorPosition/DL_outside_region_is_a_no-op
=== RUN   TestILDLInOffsetScrollRegionCursorPosition/IL_moves_to_left_margin_with_left/right_margins
    kernel_test.go:255: cursor after IL with margins = (1,3), want (1,2)
--- FAIL: TestILDLInOffsetScrollRegionCursorPosition ...
--- FAIL: TestILDLInScrollRegionClearsPendingWrap/IL ...
    kernel_test.go:280: line 1 after \x1b[L and X = "", want "X" (next char must not wrap)
--- FAIL: TestILDLInScrollRegionClearsPendingWrap/DL ...
```

（`TestKnownCvtILDLMarginCursorDefect` 原先只 `t.Logf` 记录缺陷，故修复前也是
PASS；本次将它替换为严格断言，并删除 `TestScrollRegionInsertAndDeleteLines`
中为绕过缺陷而做的 DL 前显式重定位。）

替换为本地补丁后重跑同一命令（绿）：

```text
=== RUN   TestILDLInOffsetScrollRegionCursorPosition
--- PASS: TestILDLInOffsetScrollRegionCursorPosition (0.01s)
    --- PASS: .../IL_keeps_row_and_moves_to_left_margin
    --- PASS: .../DL_keeps_row_and_moves_to_left_margin
    --- PASS: .../IL_with_top_margin_4
    --- PASS: .../DL_with_top_margin_2
    --- PASS: .../IL_count_2
    --- PASS: .../DL_count_2
    --- PASS: .../IL_outside_region_is_a_no-op
    --- PASS: .../DL_outside_region_is_a_no-op
    --- PASS: .../IL_moves_to_left_margin_with_left/right_margins
=== RUN   TestILDLInScrollRegionClearsPendingWrap
    --- PASS: .../IL
    --- PASS: .../DL
PASS
ok  	github.com/kali20177/kart/native/internal/terminal
```

修复后的光标行为（与修复前对比）：

| 场景 | 修复前 | 修复后 |
| --- | --- | --- |
| 顶边 0-based 1，行 1，列 4，IL | `(0,2)` | `(0,1)` |
| 顶边 0-based 1，行 2，列 4，DL | `(0,3)` | `(0,2)` |
| 顶边 0-based 3，行 3，列 2，IL | `(0,5)` | `(0,3)` |
| 顶边 0-based 1，行 1，列 3，DL | `(0,2)` | `(0,1)` |
| 顶边 0-based 1，行 2，列 3，`CSI 2L` | `(0,3)` | `(0,2)` |
| 顶边 0-based 1，行 1，列 3，`CSI 2M` | `(0,2)` | `(0,1)` |
| 左右滚动区 Min.X=1，顶边 0-based 1，行 2，列 2，IL | `(1,3)` | `(1,2)` |
| 右边界 pending-wrap 后 IL/DL 再打印 `X` | 先换行，`X` 落到下一行并覆盖 | 停留在当前行左边界，`X` 写到该行首格 |

## 验证命令与结果

以下命令均在 `native/` 下执行（vendored cvt 的测试在
`native/third_party/cvt/`）：

| 命令 | 结果 |
| --- | --- |
| `gofmt -l .` | 无输出 |
| `go test ./... -count=1` | PASS（所有包，含 e2e、internal/terminal、internal/proto） |
| `go test -race ./internal/terminal/... -count=1` | PASS |
| `go vet ./...` | 退出码 0，无输出 |
| `go tool viva vet ./...` | 退出码 0，无输出 |
| `cd third_party/cvt && go test ./... -count=1` | PASS（上游自带测试在补丁上全部通过） |
| `./scripts/verify-terminal.sh` | PASS（退出码 0；含 gofmt、`go test ./...`、`go test -race ./internal/terminal ./internal/proto`、`go vet`、`go tool viva vet`、帧耗时/内存测试、内核基准、`-tags vivahead` 像素快照与真实 PTY/vim/nano/IME e2e；产物在 `native/build/terminal-verification/`） |

最终 `git merge go-viva-integration` 返回 `Already up to date.`；随后重跑了
`go test ./... -count=1`、`go test -race ./internal/terminal/... -count=1`、
`go vet ./...`、`go tool viva vet ./...` 与 `./scripts/verify-terminal.sh`，
全部通过（2026-12-31）。合并后工作区干净，未推送、未删除工作树。

## 上游 issue 记录（仓库内草案，未向 GitHub 提交）

标题：`IL/DL move the cursor down by the scroll-region top margin when the top
margin is not row 1 (and leave pending-wrap set)`

复现（cvt v1.1.0，6 行屏）：

```text
L1\r\nL2\r\nL3\r\nL4\r\nL5\r\nL6
CSI 2;5r   # scroll region rows 2..5 (1-based)
CSI 2;5H   # cursor row 2, col 5
CSI L      # IL
```

期望：行内容为 `L1,"",L2,L3,L4,L6`；光标在行索引 1、左边界列 `(0,1)`（xterm/
ECMA-48；cvt 自己的 `emulator_test.go` 对顶边为 0 的 IL/DL 也期望左边界列）。
实际：行内容正确，但光标 `(0,2)`，Y 多加了顶边 `scroll.Min.Y`；DL 同理。

根因：`handlers.go` 的 IL/DL 调用 `e.scr.setCursorX(0, true)`；`setCursorX`
把绝对 `cur.Y` 传给 `setCursor(x, y, margins=true)`，该分支计算
`scroll.Min.Y + y`。建议修复：`_, y := e.scr.CursorPosition();
e.setCursor(e.scr.scroll.Min.X, y)`（顺便清除 `atPhantom`，否则右边界
pending-wrap 状态下 IL/DL 后的下一个字符会先换行）。补测建议：把
`emulator_test.go` 中的 IL/DL 用例参数化到顶边 1、2、3 与左右滚动区，并加
pending-wrap 用例。
