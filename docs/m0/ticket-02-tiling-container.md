# Ticket 02 结果：轻量平铺容器原型（M0）

状态标记沿用 ticket 01：**【已验证】** 本机真实编译/运行并看到结果；**【仅文档/源码】** 只读 Viva 文档或源码；**【未认证】** 本机未在真实交互/对应平台执行。实测日期：2026-12-31；本页只报告 macOS arm64 的结果，Windows、Linux 一律未认证。

## 结论摘要

新增独立原型入口 `cmd/proto-tiling` 与两个新包：`internal/tiling`（纯布局树/几何/最小尺寸/关闭重开/持久化/业务数据，不导入 Viva）与 `internal/tilingui`（Viva 页面、分割线拖动、焦点/活动块、模态框）。默认布局由两次递归二分产生三块：根节点左右二分（消息 | 右侧列），右侧列上下二分（波形 / 终端）。拖动分割线、最小尺寸钳制、每块标题栏关闭、关闭后数据保留、重开回到保留的树槽位、全部关闭空态与三个重开按钮、全局重置、布局树（含关闭状态、比例与活动块）跨进程重启恢复、Tab/活动块联动、模态框焦点陷阱与关闭后的焦点归还，均在 headless 与 vivahead 真实页面通路上验证。原型没有使用 Viva Dock/嵌套停靠，只使用 `ui.Control` 自绘分割线、绝对定位面板、`ui.Button`、`ui.FocusBind`、`ui.Modal` 与离屏/无头驱动。

对票面 4 条验收项：第 1 条【已验证】（无头/离屏 CPU 侧拖动性能与截图；**真实窗口 GPU 帧节奏、鼠标拖动与关闭/重开/焦点/Modal 已由 [real-window-verification.md](real-window-verification.md) 补充复验**）；第 2、3、4 条【已验证】。真实窗口在 2026-12-31 用 CGEvent 鼠标/键盘逐项操作，默认 Metal 路径下 5 次拖动共 227 个变化帧：paint p50 0.072 ms、present p50 0.561 ms、present-interval p50 16.918 ms，比例/钳制/关闭重开/重启恢复实测通过；键盘 Tab 时活动块高亮滞后一帧的细微问题见该文。详见下文“未认证项与边界”。

## 环境

| 项目 | 值 |
| --- | --- |
| 机器 | Apple M2，arm64 |
| 系统 | macOS 27.3.1（26C91） |
| Go | `go1.27.5 darwin/arm64` |
| Viva | v0.7.3（`go.mod` 锁定；与 ticket 01 相同） |
| 代理 | `GOPROXY=https://goproxy.cn`（只影响依赖下载，`go.sum` 已提交） |

## 交付物与模块布局

只新增文件，未修改 `cmd/kart`、`internal/app`、`internal/ui`、`internal/theme` 及旧 JS/Vue、`.scratch/`、ticket 文件；`go test ./...` 中 ticket 01 的测试全部照常通过。

```
native/
├─ cmd/proto-tiling/
│  ├─ main.go                 # 独立入口：LockOSThread、Proto、app.RunCanvas
│  └─ vivahead.go             # //go:build vivahead，仅此文件导入 headless/auto
├─ internal/tiling/           # 纯模型（不导入 Viva）
│  ├─ layout.go               # 递归二分树、默认布局、Geometry、最小尺寸、DragRatio/SetRatio、Close/Reopen/Active/Reset
│  ├─ state.go                # JSON schema v1 编码/校验、原子 SaveFile、LoadFile（缺失→默认；损坏→默认+诊断）
│  ├─ data.go                 # 原型业务数据（按 PanelID 计数，关闭视图不改动）
│  ├─ layout_test.go / state_test.go / data_test.go / bench_test.go
├─ internal/tilingui/         # Viva 页面与交互
│  ├─ proto.go                # Proto：工具栏、面板、标题栏、关闭/重开、空态、自绘分割线、拖动/键盘、焦点、Modal
│  ├─ proto_test.go           # 初始三块几何/可访问树/拖动/钳制/键盘
│  ├─ proto_interaction_test.go  # 关闭重开数据保留、空态、重置、Tab/活动块、Modal
│  ├─ proto_state_test.go     # 重启恢复、全关重启、重置持久化、损坏状态回退
│  ├─ driver_test.go          # 直接经 app.Driver + Snapshot.Hits 驱动真实页面
│  ├─ perf_test.go            # 无头驱动下一次拖动 Move+Paint 成本
│  └─ render_test.go          # //go:build vivahead：保存 7 张离屏截图并做像素变化断言
├─ testdata/proto-tiling/
│  ├─ session1.txt            # vivahead 行协议：拖动、关闭、重开、再关闭
│  └─ session2.txt            # 同一 HOME 的新进程：恢复、空态、重置、Modal 焦点
├─ e2e/proto_tiling_test.go   # 构建 -tags vivahead 的 proto-tiling 二进制并驱动两个进程
├─ scripts/verify-proto-tiling.sh  # 一条命令重跑 test/vet/viva vet/vivahead/benchmark
└─ （docs/m0/artifacts/ticket-02/ 为归档截图、日志与测量原始输出）
```

实现成本（`wc -l`，含注释/空行）：生产 Go 约 **1,441 行**（纯模型 757 = `layout.go` 522 + `state.go` 196 + `data.go` 39；Viva 页面 646；入口 38）；测试约 **2,160 行** Go + 2 个 vivahead 脚本（54 行）+ 验证脚本 28 行。

## 如何复现

所有命令在 `native/` 下执行（仓库根没有 `go.mod`）。

```sh
cd native

# 一条命令：go test、go vet、go tool viva vet、-tags vivahead 测试（含截图/e2e）、
# 布局基准、无头拖动成本；产物写到 native/build/verification/ticket-02（git 忽略）
./scripts/verify-proto-tiling.sh

# 生成并归档到 docs/m0/artifacts/ticket-02 的同一组 vivahead 证据
KART_ARTIFACT_DIR="$PWD/../docs/m0/artifacts/ticket-02" go test -tags vivahead ./... -count=1 -v

# 单独跑基准与拖动成本
go test ./internal/tiling/ -bench . -benchmem -run '^$' -count=5
go test ./internal/tilingui/ -run TestMeasureDragMoveCost -v -count=5

# 构建原型真实窗口（不使用 go tool viva build；viva.toml 仍只打包 cmd/kart）
go build -o build/proto-tiling ./cmd/proto-tiling
./scripts/check-window.sh "$PWD/build/proto-tiling"
./build/proto-tiling          # 交互原型；布局状态写到用户配置目录，见“持久化”
```

手工重放 vivahead 行协议（与 e2e 测试脚本相同；两个进程共享同一个临时 HOME 才能看到重启恢复）：

```sh
cd native
go build -tags vivahead -o build/proto-tiling-vivahead ./cmd/proto-tiling
OUT="$PWD/build/verification/ticket-02"; HOME_DIR="$PWD/build/proto-home"; rm -rf "$HOME_DIR"; mkdir -p "$OUT" "$HOME_DIR"
sed "s|@OUT@|$OUT|g" testdata/proto-tiling/session1.txt \
  | HOME="$HOME_DIR" VIVA_HEADLESS=1 VIVA_HEADLESS_SCALE=1 ./build/proto-tiling-vivahead > "$OUT/proto-session1.log"
sed "s|@OUT@|$OUT|g" testdata/proto-tiling/session2.txt \
  | HOME="$HOME_DIR" VIVA_HEADLESS=1 VIVA_HEADLESS_SCALE=1 ./build/proto-tiling-vivahead > "$OUT/proto-session2.log"
```

## 设计与行为约定

### 布局树与递归二分

- 节点是 `leaf{panel, closed}` 或 `split{id, axis, ratio, first, second}`。`axis` 只有 `horizontal`（first 在左、second 在右，拖动竖线改宽度）与 `vertical`（first 在上、second 在下，拖动横线改高度）两种。
- 默认树：`root` 横向 ratio 0.55 → `[messages | right]`；`right` 纵向 ratio 0.5 → `[waveform | terminal]`。三块由两次递归二分产生。面板 ID 是稳定字符串 `messages` / `waveform` / `terminal`，不使用数组下标。
- `Geometry(area, thickness)` 是纯函数：按树递归计算可见面板矩形与分割线矩形。`tiling.Divider` 带 `Span`（分割所在容器的轴向尺寸），UI 用它在拖动/键盘时做钳制，不需要回读布局结果。
- 关闭某个叶子时，它仍留在树中（`closed: true`）。渲染时若一侧子树没有可见叶子，该分割折叠，另一侧占满；两侧都不可见则该节点不产生任何矩形。**重开就是把 `closed` 置回 false，因此视图回到它保留的树槽位**；用户拖过的比例也保留。修改比例/关闭状态不改变树结构。

### 最小尺寸与钳制

| 常量 | 值（逻辑像素） | 位置 |
| --- | --- | --- |
| 面板最小宽度 `MinPanelWidth` | 180 | `internal/tiling/layout.go` |
| 面板最小高度 `MinPanelHeight` | 140 | 同上 |
| 分割线厚度 `DividerThickness` | 8 | 同上 |
| 标题栏高度 `TitleBarHeight` | 34 | `internal/tilingui/proto.go` |
| 工具栏高度 `ToolbarHeight` | 52 | 同上 |
| 窗口默认 / 最小 | 960×640 / 720×500 | 同上（`NewConfig` 的 `MinWidth`/`MinHeight`） |
| 键盘方向键步长 / 重开按钮焦点步长 | 16px / — | `keyStep` |

- 一个子树沿某轴的**最小范围** `MinExtent(node, axis, thickness)`：可见叶子取 180（宽）或 140（高）；同轴分割 = 两子最小范围之和 + 8；异轴分割 = 两者较大值；不可见子树为 0。
- 分割比例写成**偏好值**（严格在 (0,1) 内），绘制时才按当前容器尺寸钳制：`first = clamp(ratio·(span−8), minFirst, span−8−minSecond)`。窗口变窄时只钳制显示，不改写比例；窗口恢复后回到用户选的比例（`TestSetRatioStoresPreferenceAndGeometryClampsWithoutForgettingIt`）。
- 若容器小到 `span−8 < minFirst+minSecond`，两侧按最小范围比例分配（不溢出），这是极端尺寸的兜底；在最小窗口 720×500 下不会触发：根分割 180+8+180=368 ≤ 720，右侧上下 140+8+140=288 ≤ 448（扣除工具栏 52 后）。
- 拖动：指针位移 `delta` 映射为 `ratio = clamp(startRatio + delta/(span−8))`；`DragRatio` 是纯函数，测试覆盖超出两端（拖到最小/最大）、未知/折叠分割（不变）、上下与左右两种轴。键盘：聚焦分割线后 Left/Up 减 16px、Right/Down 加 16px、Home/End 到最小/最大，使用同一钳制。

### 关闭、重开、空态与全局重置

- 每块标题栏显示视图名与 `关闭消息`/`关闭波形`/`关闭终端` 按钮（可访问名唯一、可聚焦）。点击关闭按钮只置 `closed`，不触碰 `internal/tiling/data.go` 的业务数据。
- 关闭当前活动块时，活动块移到树序中“之后第一个可见块”，若没有则移到“之前最后一个可见块”；全关则为空。键盘焦点随活动块移动（见下）。
- 有块可见且存在隐藏块时，工具栏显示对应的 `重开消息`/`重开波形`/`重开终端`；**全部关闭**时工具栏不再显示重开按钮，改为空态：“当前没有打开的视图”“消息、波形与终端均已关闭；业务数据仍保留在会话运行时。”以及三个 `重开…` 按钮（保证同一帧内可交互标签不重复，`CheckStrict` 通过）。
- 重开（工具栏或空态）把该视图的 `closed` 置 false、设其为活动块，并把焦点移到它的内容区；隐藏前写入的数据仍在（headless/vivahead 均验证 `业务数据：1 条` 在关闭后不可见、重开后恢复）。
- 工具栏 `重置布局` 恢复默认树（三块可见、默认比例、消息为活动块、焦点到消息内容），并写回状态文件。

### 焦点与活动块

- 焦点用 `ui.FocusBind` 绑定到单一字段；绑定值类型区分块内容（`body:<id>`）、关闭按钮（`close:<id>`）、写入数据按钮（`write:<id>`）、分割线（`divider:<splitID>`）与重开按钮（`reopen:<id>`）。焦点落在块内任一控件（内容、关闭、写入）时，该块成为活动块并在工具栏显示 `活动块：<标题>`；分割线/工具栏控件不改变活动块。
- 启动与重启恢复后，活动块自动获得键盘焦点（空态时为 `重开消息`）；`Tab`/`Shift+Tab` 的实测顺序（默认布局）为：`写入波形数据` → `关闭终端` → `终端内容` → `写入终端数据` → `调整消息与右侧分区的大小` → `调整波形与终端的大小` → `重置布局` → `关于平铺` → `关闭消息` → `消息内容` → `写入消息数据` → `关闭波形` → `波形内容`（循环）。每进入一个块，活动块随之切换，分割线与工具栏不切换。
- 块的内容区是 `RoleGroup` 的可聚焦命中区域；仅点击内容区（不点按钮）即聚焦并激活该块。
- **实现注意（成本项）**：Viva 的元素 ID 是声明顺序派生的位置 ID，同一帧内关闭/重开/重置会改变后续元素 ID。若在结构性变化的同一帧写 `p.focus`，`FocusBind` 解析出的目标 ID 在下一帧会指向别的控件（实测点“关闭消息”后焦点落到终端）。因此 `requestFocus(target)` 先把字段清空、记下 `pendingFocus`，用 `ui.After` 请求下一帧，再在新一帧（结构稳定、绑定 ID 正确）写入目标，由 `FocusBind` 解析并请求焦点。这是原型里最不直观的一处成本，P0 应把它封装在容器组件里而不是每个动作重复。

### 模态框与焦点归还

- 工具栏 `关于平铺` 打开 `ui.Modal(&modalOpen, "关于平铺容器", ui.ModalSpec{Width: 520}, …)`，正文两句说明，底部一个 `关闭弹窗` 按钮。打开时焦点进入 Modal（`关闭弹窗`，可访问树中 Viva 自带的关闭按钮名为 `Close dialog`），Tab 循环不会逃出 Modal；按 Esc 或点 `关闭弹窗` 关闭后焦点归还到打开它的 `关于平铺`，活动块保持不变（在活动块为波形时打开验证）。Modal 关闭过程中有过渡动画：离屏/行协议截图需让动画到静止（`headless.Session.Rest()`/行协议 `wait`）才看到最终画面；第一次只用 `Frame()` 时模态框尚未绘制出来（已记录在实现成本中）。
- 【未认证】点击背景遮罩关闭 Modal 的焦点归还路径未单独测试（Viva 文档称遮罩点击也会关闭；本原型只测了 Esc 与按钮两条）。

### 持久化

- **全局唯一一份**：`KART_TILING_STATE` 环境变量可覆盖；否则 `os.UserConfigDir()/kart/proto-tiling-layout.json`（macOS 实测为 `~/Library/Application Support/kart/proto-tiling-layout.json`）。不按端口、不按会话、不随视图拆分；没有旧 JS 数据迁移。
- JSON：`{"schemaVersion":1,"tree":{…含 ratio 与每个 leaf 的 closed…},"active":"terminal"}`，格式化后以换行结尾。**只含布局树、比例、关闭状态与活动块，不含业务数据**（测试断言文件中不出现“业务数据/波形数据”）。创建后未做任何布局改动时不会提前写文件；每次关闭/重开/重置/拖动释放/键盘移动比例/活动块切换都会原子写入。
- 写入：同目录临时文件 + `Sync` + `Rename`（`os.CreateTemp` + `os.Chmod(0644)`），失败时清理临时文件并报错；`SaveFile` 失败在工具栏显示 `保存失败`、`NoticeDetail()` 保留诊断，不使窗口崩溃。原子性只在正常写入/覆盖/目录不可写路径验证；**未做进程被 kill 时的半文件注入测试**（【未认证】）。
- 读取：文件缺失 → 默认布局且无提示；JSON 损坏/schemaVersion 不符/未知 panel/缺 panel/重复 panel/重复 split ID/非法 axis/ratio∉(0,1)/缺子节点 → 返回默认布局并带错误；页面显示 `状态文件无效，已恢复默认布局`（`NoticeDetail()` 保留完整错误），下一次成功保存会修复文件并清除提示。
- 重启恢复验证分两层：headless 中新建 `Proto` 读同一路径（`proto_state_test.go`）；以及 **vivahead 两个真实进程共享同一 HOME**（`e2e/proto_tiling_test.go`，`proto-session1.log` / `proto-session2.log` 已归档）：进程 1 拖动根分割线 +100px、关闭波形、让终端活动后退出；进程 2 开局即以 `活动块：终端` 显示、终端内容区获得焦点且 `x=632.6`（拖动后布局）、根分割线 `x=623.6`、树中没有波形内容/关闭波形、没有 `业务数据：1 条`（数据不跨进程），重开波形后回到右上槽位并恢复为活动块。

## 验证命令与结果

| 命令 | 结果 |
| --- | --- |
| `go test ./... -count=1` | PASS（6 个含测试的包 + 2 个命令包无测试）；无标签 63 条 `--- PASS`（含子测试） |
| `go vet ./...` | 退出码 0，无输出 |
| `go tool viva vet ./...` | 退出码 0，无输出 |
| `go test -tags vivahead ./... -count=1` | PASS，66 条 `--- PASS`（新增离屏像素走查 + e2e 两进程测试）；归档日志 `test-vivahead.log` |
| `go test -race ./internal/tiling/ -count=1` | PASS（纯模型；未对 Viva 窗口/headless 做 race） |
| `go build ./cmd/proto-tiling` | 成功，`build/proto-tiling` 10,762,642 B（未 strip；仅原型入口，不经 `viva build` 打包） |
| `./scripts/check-window.sh build/proto-tiling` | `owner=proto-tiling pid=… name=KART 平铺容器原型 layer=0 onscreen=1 width=864 height=606`（真实在屏原生窗口，约 1.5s 后退出） |
| `KART_ARTIFACT_DIR=… go test -tags vivahead ./... -count=1 -v` | PASS，9 张 e2e PNG + 7 张离屏走查 PNG、两份 vivahead 会话日志与测试日志归档 |

归档原始证据在 [artifacts/ticket-02/](artifacts/ticket-02/)：`test-headless.log`、`test-vivahead.log`、`bench-layout.txt`、`drag-move.txt`、`window-check.txt`、`proto-session1.log`、`proto-session2.log`、`01-initial.png`…`07-modal-closed.png`、`e2e-01-initial.png`…`e2e-09-modal-closed.png`。所有 PNG 为 960×640（离屏测试与 vivahead 均设 scale 1），由测试解码并断言非空白（≥8 色）与预期状态间的像素变化量。

### 拖动性能与布局成本（本机实测）

**纯模型基准**（`go test ./internal/tiling/ -bench . -benchmem -run '^$' -count=5`，Apple M2；原始值见 `bench-layout.txt`）：

| 基准 | 5 次范围 | 分配 |
| --- | --- | --- |
| `BenchmarkGeometryDefault`（三块默认树一次完整几何） | 209.5–218.2 ns/op | 576 B/op，5 allocs/op |
| `BenchmarkDragRatio`（一次拖动比例计算+最小尺寸钳制） | 44.95–45.48 ns/op | 0 B/op，0 allocs/op |
| `BenchmarkDragStepAndGeometry`（一次拖动步 + SetRatio + 完整几何） | 280.7–314.0 ns/op | 576 B/op，5 allocs/op |

**无头驱动拖动成本**（`go test ./internal/tilingui/ -run TestMeasureDragMoveCost -v -count=5`，含 `driver.Move` + `driver.Paint` 一次完整页面声明/布局；原始值见 `drag-move.txt`）：每次移动平均 **34–44 µs**，p50 31–38 µs，p95 36–103 µs，最大 47–374 µs。窗口为 960×640、三次二分、一次拖动 120 个移动点。

口径与边界：

- 上述“拖动成本”只测 **CPU 侧的布局/声明/命中区重建**。`app.Driver` 不做真实 GPU/Metal 光栅化，也不包含真实显示器 vsync、合成器与系统指针事件延迟；真实窗口的逐帧帧时间、是否丢帧与 60 Hz 下的手感 **未认证**。`bench-layout.txt` 的 5 次分配来自 `Geometry` 返回新的面板/分割线切片；若 P0 对每帧分配有硬约束，可把 `Geometry` 改为写入调用方提供的复用切片（当前未做）。
- 拖动过程中每帧只重算几何并重绘/重排；在拖动释放时才写状态文件（键盘每次按键写；活动块切换也写），避免指针移动期间触发磁盘写。

## 实现成本与结论

- **自建平铺的增量成本可控**：纯逻辑 757 行覆盖递归二分、两种轴、最小尺寸钳制、折叠/重开、活动块规则、JSON 校验、原子写、损坏回退与基准所需的数据结构；Viva 侧 646 行覆盖三块 UI、自绘分割线（`ui.Control` + `Draw` + Pointer/Key handlers）、关闭/重开/空态/重置、焦点绑定与 Modal。没有实现浮动窗、拖拽交换、标签组或持久化停靠，也没有引入第三方布局库。
- **未依赖 Viva Dock 嵌套**：新代码中无 `ui.Dock`/`Dock(` 调用；Viva 只提供基础控件、`ui.Control` 自绘区域、`FocusBind` 与 `Modal`；布局几何完全由 `internal/tiling` 的纯函数给出，面板用绝对定位落在几何矩形上，分割线是 8px 的 `RoleSeparator` 自定义控件。
- **主要实现陷阱**（P0 复用时应内化）：① Viva 元素 ID 的声明位置稳定性 → 结构性变化后的焦点请求需延后一帧（`requestFocus`）；② Modal 有入场动画，离屏/行协议截图与焦点断言前需等到静止/`wait`；③ 分割线容器跨度需要显式携带（`tiling.Divider.Span`），不能用分割线自身矩形的另一维猜；④ 可交互标签必须全局唯一，因此同一帧只出现一组重开按钮（空态时隐藏工具栏重开入口）；⑤ 工具栏固定高度使“剩余区域”可直接由 `PageBounds()` 计算，避免两遍测量。
- **M0 建议**：本原型足以支持“自建轻量平铺容器”进入 P0；P0 可把 `internal/tiling` 原样作为布局内核，把 `tilingui` 中“焦点→活动块”“pendingFocus”“分割线控件”抽成可复用组件，再接入真实消息/波形/终端视图与会话运行时。

## 逐条验收

| # | 票面验收项 | 结论 | 证据与边界 |
| --- | --- | --- | --- |
| 1 | 至少三块平铺区域由递归左右/上下二分产生，可拖动分割线调整大小，绘制更新无明显卡顿 | ✓【已验证】（无头/离屏 CPU 侧；真实窗口帧节奏【已验证（应用侧 VIVA_TRACE，2026-12-31）】） | 默认 root 横向 + right 纵向二分产生 messages/waveform/terminal 三块（`layout_test.go` 几何断言、可访问树与截图）；拖动根分割线 +100px 使左右内容宽度同步 ±100px、比例按 `100/952` 更新；拖到两端在最小宽度 180/最小高度 140 处停止；Home/End 同样到边界；无头每移动 Move+Paint 平均 34–44 µs、纯几何 ~0.21 µs；`CheckLayout` 0 问题。真实窗口金属路径拖动 227 个变化帧 present-interval p50 16.918 ms / p95 23.839 ms（见 [real-window-verification.md](real-window-verification.md)）；屏幕光学口径未测 |
| 2 | 每块标题栏有关闭按钮；关闭不销毁业务数据，重开后恢复显示并回到约定位置 | ✓【已验证】 | `关闭消息`/`关闭波形`/`关闭终端` 均为标题栏内可聚焦按钮；关闭波形后其内容与关闭按钮从可访问树消失、终端占满右列；`业务数据：1 条` 在关闭后不可见、重开后恢复（headless 与 vivahead 两进程日志）；重开波形后其矩形与初始右上槽位一致（±1px）、终端回到其下方，活动块与焦点到波形；全部关闭显示空态文本与三个重开按钮（`CheckStrict` 通过、无重复标签）；`重置布局` 恢复默认三块 |
| 3 | 布局树在原型重启后恢复；焦点、活动块与模态框关闭后的焦点归还行为正确 | ✓【已验证】（遮罩点击路径【未认证】） | 单一全局状态文件含完整树（closed）、比例与活动块，原子写；两进程 vivahead 验证新进程恢复终端活动/焦点、根分割线 x=623.6、波形隐藏且折叠其分割线、重开波形回到右上；全关状态跨重启仍为空态并聚焦 `重开消息`；损坏/非法状态回退默认并显示提示、下次保存修复；点击块内容与 Tab 均移动活动块，分割线/工具栏不改变活动块；模态框打开时焦点在 `关闭弹窗` 且 Tab 不出框，Esc 与 `关闭弹窗` 后焦点回到 `关于平铺`，活动块保持为波形；`CheckLayout` 0 问题 |
| 4 | 记录最小尺寸、拖动性能与实现成本；不依赖 Viva Dock 的嵌套能力 | ✓【已验证】 | 本文档“最小尺寸与钳制”“拖动性能与布局成本”“实现成本与结论”与归档 `bench-layout.txt`、`drag-move.txt`；代码无 `ui.Dock` 调用，布局由纯 `internal/tiling` 递归二分 + 自绘 `RoleSeparator` 控件 + 绝对定位面板完成 |

## 未认证项、边界与未做

1. **真实交互（2026-12-31 已复验）**：真实 Metal 窗口用 CGEvent 鼠标/键盘完成了 5 次分割线拖动（含两端钳制）、点关闭/重开、全部关闭空态、重置、Tab 焦点、Modal 开合与重启恢复，状态 JSON 与截图逐项吻合；详见 [real-window-verification.md](real-window-verification.md)。Windows/Linux 的 WindowServer/指针捕获与键盘焦点仍未认证。
2. **真实 GPU 拖动性能（2026-12-31 已复验）**：`VIVA_TRACE=1` 在同一默认 Metal 窗口采集到 227 个拖动变化帧：paint p50 0.072 ms / p95 0.159 ms、present p50 0.561 ms / p95 0.952 ms、input-to-present p50 0.800 ms / p95 7.673 ms、present-interval p50 16.918 ms / p95 23.839 ms，无掉帧积压。口径为应用侧帧追踪（非屏幕光学测量）；`VIVA_SOFTWARE_RENDERING=1` 的 CPU 离屏在本票的新页面仍未单独复跑（ticket 01 已验证其可用性）。
3. **平台**：全部结果来自 macOS arm64；Windows 10/11、Linux（X11/Wayland）未构建或运行；高 DPI/多显示器/缩放变化未测（PNG 均为 scale 1）。
4. **Modal 背景点击**与**真实输入法**：遮罩点击关闭后的焦点归还、真实系统 IME 不在本原型范围（页面没有文本输入）；Viva 自带 Modal 关闭按钮的可访问名为英文 `Close dialog`，自定义控件为中文，P0 若要全中文需本地化该名称。
5. **持久化边界**：未做 `kill -9` 中途写入的半文件注入；`SaveFile` 依赖同目录 `Rename` 的原子性（POSIX）；Windows 上的替换语义、隐藏文件/权限与目录只读组合未在 Windows 实测。不同 `schemaVersion` 只拒绝并回退默认，没有迁移；不测试旧版 JS `kart:view-layout` 数据。
6. **业务数据**：原型数据是内存计数，**不跨进程恢复**（这是“关闭/重开保留数据”的测试替身；P0 的业务数据属于会话运行时，重启后由真实会话模型决定）；关闭视图不销毁数据仅由 `data.go` 与 UI 测试证明。
7. **明确不做**：浮动窗、拖拽交换/拖拽停靠、跨会话并排、按端口或按会话的多套布局、标签组、布局 schema 迁移、撤销/重做、分割线双击复位。
8. 真实窗口检查显示外框 `864×606`（窗口内容 960×640 被系统限制缩放）；本票不对窗口几何/最小尺寸拖拽做系统级断言，最小窗口约束只在 `NewConfig` 字段与布局钳制逻辑中体现。

## 对 M0 判定的输入

- **已验证可进入 P0 原型复用**：递归二分布局内核（`internal/tiling`）、纯几何/最小尺寸/比例偏好语义、关闭仅隐藏与重开回槽位、全关空态、全局单文件持久化与损坏回退、活动块随焦点移动、Modal 焦点陷阱与归还（Esc/按钮）。
- **P0 需内化/继续验证**：结构性变化后的焦点请求延后一帧；工具栏固定高度与剩余区域计算；唯一可交互标签；真实窗口的鼠标拖动、键盘焦点与 GPU 帧节奏用 computer-use 在打包产物上复验；Windows/Linux 与高 DPI；Modal 背景点击与本地化关闭按钮名。
