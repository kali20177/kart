# Ticket 04 结果：波形时钟、20 万点缓冲与绘制原型（M0）

状态标记沿用 ticket 01/02：**【已验证】** 本机真实编译/运行并看到结果；**【仅文档/源码】** 只读 Viva 文档或源码；**【未认证】** 本机未在真实交互、真实硬件或对应平台执行。实测日期：2026-12-31；本页只报告 macOS arm64 的结果，Windows、Linux 一律未认证。

## 结论摘要

在 `native/internal/waveform` 实现了不依赖 Viva 的纯数据面：串口合成线缆时钟、到达时间域、两种文本行模式与标记/宽松解析、每通道 `maxHistoryPoints` 默认 200000 的列式环形缓冲、`drop` 差值计数、可复用的 min/max 包络查询与序列化视图状态机；在 `native/internal/waveformui` 实现了 Viva Canvas 原型页面（多通道折线、图例、坐标轴、单游标读值、暂停断点、滚轮缩放、暂停拖拽平移、恢复实时、通道显隐、默认 5000 点滚动窗口、空数据/解析错误空态），并在 `native/cmd/proto-waveform` 提供独立入口。旧 TS 的 `waveform-clock.spec.ts`、`text-parser.spec.ts`、`waveform-parser.spec.ts` 用例已逐条移植为 Go 表驱动测试，未修改旧 JS/Vue、`.scratch/` 与 ticket 文件。

对票面 4 条验收项：

1. 批内步长、批间空档、半行跨批字节归属、单调 epoch 毫秒：**【已验证】**（纯函数与解析器表驱动测试；真实串口硬件突发与约 1 秒空档未复跑，见“未认证”）。
2. 串口/模拟串口合成、TCP/RTT/PTY 到达、域切换单调、波特率下一批生效、空批不推进锚点：**【已验证】**（`ResolveClockDomain` + wire/arrival 解析器测试）；真实 TCP/RTT/PTY 传输接线属于后续会话运行时票，本票未做端到端传输认证。
3. 每通道 200000 点环形缓冲有界；min/max 包络与暴力参考一致且保留尖峰；60 Hz 重绘不出现每帧大分配：**【已验证】**（随机/边界/尖峰用例、内存与分配测量）。
4. 空数据、解析错误与通道自动检测的显示通过原型测试；记录内存、查询延迟与绘制耗时：**【已验证】**（headless/app.Driver 状态不变量与 `-tags vivahead` 像素快照）。“真实窗口 60 Hz 的 GPU 呈现节奏”已在 2026-12-31 用真实 Metal 窗口 + VIVA_TRACE 补充复验（见 [real-window-verification.md](real-window-verification.md)：缩放/拖拽重建 ~9k 实例时 paint p50 0.81–1.03 ms、present p50 0.90–1.21 ms、present-interval p50 14.0–17.9 ms；载入 200k 首帧 paint 167 ms 的一次性卡顿已记录）。该 200k 首帧卡顿已由后续 [waveform-first-frame-fix.md](waveform-first-frame-fix.md) 修复：根因是点击回调内同步生成/解析 200k 行文本（`LoadDemoData()` 约 134.7 ms），不是实例建立/上传本身；改为直接写入已解码列后真实窗口首帧 paint 11–21 ms、input-to-present 22–35 ms（5 次，稳态未退化）。

本票不代替 M0 全局判定（终端、真实串口、打包等由其他票负责）。

## 环境

| 项目 | 值 |
| --- | --- |
| 机器 | Apple M2，arm64 |
| 系统 | macOS 27.3.1（26C91） |
| Go | `go1.27.5 darwin/arm64` |
| Viva | v0.7.3（`go.mod` 锁定；与 ticket 01 相同） |
| 代理 | 依赖已由 `go.sum` 锁定；评测期间使用本机模块缓存 |

## 交付物与模块布局

只新增文件，未修改 `cmd/kart`、`cmd/proto-tiling`、`internal/app`、`internal/ui`、`internal/tiling*`、旧 JS/Vue、`.scratch/` 或 ticket 文件；ticket 01/02 的测试照常通过。

```
native/
├─ cmd/proto-waveform/
│  ├─ main.go                 # 独立入口：LockOSThread、Proto、app.RunCanvas
│  └─ vivahead.go             # //go:build vivahead，仅此文件导入 headless/auto
├─ internal/waveform/         # 纯数据面（不导入 Viva、不读系统时钟、不做 I/O）
│  ├─ clock.go                # ClockDomain、WireClockConfig、BitsPerByte、ByteTimeMs、ResolveClockDomain、WireBatchXs
│  ├─ textparse.go            # ParseTextSamples、MAX_REMAINDER=8192、宽松/标记模式、NaN、标签、标记/截断计数
│  ├─ parser.go               # TextLineParser：carryover 字节归属、标签映射、X 锚点、issues、Reset
│  ├─ ring.go                 # Buffer 列式环形缓冲（float64 X 列 + 每通道 float64 列）、Snapshot、IndexAt/SampleAt、Envelope
│  ├─ stream.go               # Stream：parser + buffer + 标签同步 + Reset
│  ├─ view.go                 # 纯视图状态机：maxPoints/Size/Offset/Zoomed/Paused/ResumeBreakX
│  ├─ clock_test.go / textparse_test.go / parser_test.go / ring_test.go / stream_test.go / view_test.go
│  └─ bench_test.go           # 追加、满窗/窗口包络、wire 解析基准
├─ internal/waveformui/       # Viva 页面与交互
│  ├─ proto.go                # Proto：页面、工具栏、通道栏、游标栏、空态、Canvas 绘制、指针/滚轮/键盘处理
│  ├─ proto_test.go           # 空态/解析错误/通道自动检测/演示 200k 环/到达时钟
│  ├─ proto_interaction_test.go # 缩放、拖拽平移、暂停/恢复断点、显隐、清空语义、单游标、键盘
│  ├─ driver_test.go          # 直接经 app.Driver 驱动真实页面
│  ├─ perf_test.go            # //go:build !race：整页 driver.Paint 帧耗时/字节/分配
│  ├─ draw_perf_test.go       # //go:build !race：drawChart 分配/耗时 + 基准
│  └─ render_test.go          # //go:build vivahead：9 张状态截图与像素变化断言
├─ scripts/verify-proto-waveform.sh  # 一条命令重跑 test/vet/viva vet/vivahead/测量/race/build
└─ （docs/m0/artifacts/ticket-04/ 为归档截图、日志与测量原始输出）
```

实现规模（`wc -l`，含注释/空行）：生产 Go 约 2,427 行（纯数据面 1,302 行：`clock.go` 87 + `textparse.go` 373 + `parser.go` 149 + `ring.go` 417 + `stream.go` 85 + `view.go` 191；Viva 页面 `proto.go` 1,087 行；`cmd/proto-waveform` 38 行）；测试约 2,736 行 Go（含 vivahead 渲染测试与 perf 基准），另有验证脚本约 50 行。

## 如何复现

所有命令在 `native/` 下执行（仓库根没有 `go.mod`）。

```sh
cd native

# 一条命令：go test、go vet、go tool viva vet、-tags vivahead 全量测试、
# 测量/基准（写入 $OUT）、race（波形包）与原型二进制构建
KART_ARTIFACT_DIR="$PWD/../docs/m0/artifacts/ticket-04" ./scripts/verify-proto-waveform.sh

# 仅生成/归档原型像素快照（只跑波形页面，避免其他票的截图写进本目录）
KART_ARTIFACT_DIR="$PWD/../docs/m0/artifacts/ticket-04" \
  go test -tags vivahead ./internal/waveformui -run TestRenderedWalkthrough -count=1 -v

# 单独查看测量
go test ./internal/waveform -run 'TestBufferDefaultCapacityAndMemoryBound|TestEnvelopeReusedScratchAllocsAndLatency' -v -count=1
go test ./internal/waveformui -run 'TestDrawChartAllocationsAndCost|TestMeasureDriverPaint' -v -count=1
go test ./internal/waveform -run '^$' -bench . -benchmem -count=1
go test ./internal/waveformui -run '^$' -bench . -benchmem -count=1

# 真实窗口原型（交互原型；viva.toml 仍只打包 cmd/kart）
go build -o build/proto-waveform ./cmd/proto-waveform
./build/proto-waveform
```

`-tags vivahead` 构建的原型行协议入口（需 `VIVA_HEADLESS=1`）见下方“vivahead 行协议实跑”。

## 设计与行为约定

### 时钟（`internal/waveform/clock.go`、`parser.go`）

- `BitsPerByte(dataBits, parity, stopBits)` = 1 起始位 + 数据位 + 校验位（有校验时 1）+ 停止位（可为 1.5）；`ByteTimeMs = bits / baud * 1000`。`ResolveClockDomain` 把 `serialport`、`webserial`、模拟串口节奏的 `mock` 归为 `wire`，`tcp`、`rtt`、`pty` 等归为 `arrival`。
- wire 域每批：`payloadBytes = 本批字节 + 上一批遗留 carryover 字节 − 本批新遗留字节`（下限 0），`step = payloadBytes * 每字节位时间 / 样本数`；`X_i = max(now, lastSampleX) + i*step`（从 1 起）。批内严格递增；同毫秒连续批从上一批末样本继续；批间空档由 `max(now, lastSampleX)` 保留。
- arrival 域：首样本 `max(now, lastSampleX + 1)`，批内逐行 `+1ms`，与旧 TS 历史行为一致；两域共用 `lastSampleX` 单调下限，域切换不回跳。
- `now` 是调用方给的 epoch 毫秒（原型/测试用固定 epoch 或 `time.Now().UnixMilli()`）；X 始终为 epoch 毫秒。空批（`n=0`）或非法步长（`<=0`、NaN、Inf，如 `baud=0`）返回空样本且不推进锚点；`baud`/数据位/校验/停止位每次 `Ingest` 通过 `clock()` 回调实时读取，下一批生效。
- 时钟配置、标记前缀都是回调提供：原型用 `SetClock`/`SetLinePrefix` 修改，同一解析器实例下一批生效，不需要重建。

### 文本行解析（`textparse.go`、`parser.go`）

- 宽松模式（默认）：按 `\r\n` / `\n` / `\r` 切行；token 由逗号、分号或 Unicode 空白分隔；支持 `[+-]?digits[.digits][e[+-]digits]`（含 `.25`、`1.`、`3e-2`），必须整串消耗且为有限数（`12abc`、`1.2.3`、`NaN`、`Infinity`、`1e999` 拒绝）；非法 token 逐个跳过；整行无有效值不产生样本。`label:value` 按标签映射通道，无标签 token 按位置落位，通道数随标签/位置自动扩容，缺失通道补 NaN；`perChannel[c]` 可因新通道晚出现而为锯齿（新通道历史补 NaN 在环形缓冲完成）。不传标签表（`labelIndex == nil`）时全部按位置解析。标签索引用旧实现语义（按标签表大小分配），无标签位置通道与标签通道共享索引空间。
- 标记模式（`LinePrefix` 非空）：标记必须是行内第一个可打印内容——行首，或紧跟在不可打印控制字节之后（`<0x20` 且不是 `\t`，或 `0x7f`）；普通文本/缩进后的标记不算。只有带标记的行进入解析；标记行去掉前缀后 token 必须全部合法（至少 1 个），否则整行作废并记入 `rejected`（保留最近一条用于提示）。未命中的非空行计入 `unmarkedLines`；宽松模式恒为 0。
- carryover 上限 `MaxRemainder = 8192`（按 UTF-16 码元计数，与旧 `String.length` 一致；CJK 每字 1、BMP 以外每字 2），超过则丢弃 remainder 并计 `truncated`；恰好 8192 不丢。rejected / unmarkedLines / truncated 三类计数分别上报，解析器 `Issues` 累计，`Reset` 归零。
- 文本解码按 UTF-8；carryover 字节归属按 Go 字符串的 UTF-8 字节长度计算（正常文本与旧 TS 一致；非法 UTF-8 残片时旧 TS 先经 `TextDecoder` 替换为 U+FFFD，字节数可能不同，本票未将其纳入金标）。

### 列式环形缓冲与查询（`ring.go`、`stream.go`）

- `Buffer`：共享 `X` 列 + 每通道一个紧凑 `float64` 列；容量在构造时确定（`<=0` 用 `DefaultMaxHistoryPoints = 200000`），`len` 恒 ≤ 容量；写入满后覆盖最旧样本，`Dropped()` 每次覆盖/超容追加 +1，恒有 `Dropped == Total − Len`。`MemoryBytes()` 为 `(1+channels) * capacity * 8` 字节，通道出现后不随追加增长；`Reset()` 释放列并归零样本/通道/标签/drop/issues。内置 `sync.RWMutex`，并发 Append 与 Query/Snapshot 安全。
- `Append(xs, perChannel)`：`len(xs)` 个样本；通道缺失或比批短（新通道锯齿）时对齐到批尾、前补 NaN；新通道历史槽位填 NaN，保证列等长。
- `Snapshot()` 复制 X、各通道、标签、Dropped/Total（测试/导出/诊断用；不用于每帧绘制）。`IndexAt(x)` 按时间二分最近样本（并列取较早），`SampleAt(i,dst)` 读取单样本。
- `Envelope.Run(buf, start, end, width)`（`Buffer.Envelope` 是一次性便捷包装）：窗口 `[start,end]` 闭区间内样本按时间等分为 `width` 个桶（`width<1` 按 1；`end<=start` 全部进桶 0；`x==end` 进最后一桶）；每个非 NaN 样本更新所在桶的 `Min/Max/Count`，绝不做每 N 点抽头，因此尖峰必留；同时输出每通道可见 `YMin/YMax/ChannelValid` 与全局 `Min/Max/AnyValid`。切片在 `Envelope` 上复用，同一 `width`/通道数下不再分配。`width` 建议取绘图区像素宽，绘制时每个有效桶画完整 `max..min` 竖段并连接相邻桶。`Run` 持缓冲读锁，扫描前对 X 做二分定位，窗口外样本不扫描。

### 视图状态机（`view.go`）

- 默认 `MaxPoints = 5000`（默认滚动窗口），`MinViewPoints = 2`；`Size` 为窗口样本数，`Offset` 为窗口末端距最新的样本数（0=跟随最新）；`Window(histLen)` 返回 `[histLen-offset-size, histLen-offset)` 并按历史长度钳制；不变量 `2<=Size<=MaxPoints`、`0<=Offset<=max(0,histLen-Size)`、实时状态下 `Offset==0`。
- 缩放：`Zoom(factor, anchorFraction, histLen)`；运行中锚定最新（`Offset=0`）；暂停时可传指针分数，缩放前后锚点样本在窗口中的比例不变；`Size` 钳制到 `[MinViewPoints, MaxPoints]`，缩到 `MaxPoints` 时清除 `Zoomed`。
- 暂停/恢复：暂停时原型不解析输入字节（丢弃并按字节计数显示）；恢复时回到最新（`Offset=0`）并把暂停前最后样本 X 记为 `ResumeBreakX`（空历史为 -1），绘制为虚线“恢复断点”。`ClearView()` 重置缩放/偏移/断点，但保留暂停开关与 `MaxPoints`。
- 原型 `Clear()` 同时重置解析器、缓冲、通道/标签、issues、dropped、游标、暂停丢弃字节数与视图状态；**通道显隐按名称保留**（`visibility map[string]*bool`，复选框绑定稳定指针；清空后同名通道重新出现仍沿用原显隐）。暂停中清空仍保持暂停，恢复空历史无断点。

### Viva Canvas 原型（`internal/waveformui/proto.go`）

- 窗口 960×640（最小 720×500），自上而下固定四行：标题工具栏（48 高，暂停回看/恢复实时、缩放中才出现的“重置缩放”、回看中才出现的“回到最新”、清空波形、载入演示数据、追加数据）、状态/通道栏（36 高，状态、点数/容量/丢弃、窗口、通道复选框 `通道 <名称>`；名称缺失回退 `CH1`…）、游标栏（28 高，单游标读值文本，空闲时“游标：移动指针读取样本”）、内容区（数据为空时显示空态，否则 `ui.Control("波形图")` 自绘 Canvas）。
- 每通道复选框即图例控制（`ui.Checkbox`，可访问角色与 Checked 状态）；Canvas 顶部同时绘制彩色线段图例，隐藏通道图例变暗。全隐藏时绘图区显示“所有通道已隐藏”，不画折线。
- Canvas 绘制：卡片/绘图区背景，5 条水平网格与 Y 轴刻度、5 条垂直网格与 HH:MM:SS(.mmm) X 轴时间标签；每个可见通道用 `gfx.Canvas.PathBuilder` + `DrawPath` 画 min/max 包络折线（按主题 `Chart[0..4]` 循环配色）；暂停恢复断点为 `PathStyle.Dashed` 虚线 + “恢复断点”文字；单游标画竖线与每通道实际值圆点；游标值/时间缓存字符串显示在游标栏，不放在 Canvas 文本里以避免溢出。
- 交互：
  - 滚轮：`factor = exp(deltaY*0.0018)`；运行中锚定最新，暂停时锚定指针所在窗口分数；始终 `Handled` 防止页面滚动。
  - 拖拽平移：仅暂停时在绘图区按下主键并拖动，`samplesPerPx = Size / plotWidth`，按 `round(dx*samplesPerPx)` 调整 `Offset` 并按历史钳制；实时状态下拖拽不平移。
  - 单游标：指针在绘图区移动时按窗口时间范围映射到最近真实样本（`IndexAt`），`CursorInfo{Active,Index,X,Values,Readout}` 与 `SampleAt` 一致；指针移到绘图区外（含图表边距）或窗口级指针回调发现离开图表时隐藏；实时新数据到达时按原样本 X 重新吸附（未满环时逻辑索引不变，满环时随最旧样本出队平移）。
  - 键盘：图表获得焦点后 Space 暂停/恢复，暂停时 Left/Right 按 10% 窗口平移，Home 重置缩放与偏移，End 回到最新；`+`/`=`/`-`/`_` 可打印键缩放（代码已实现，未单独列为验收测试，标注【仅实现】）。
  - 暂停按钮文案切换为“暂停回看”/“恢复实时”；暂停期间 `Ingest` 直接丢弃并不解析，状态栏显示“已暂停（回看中），暂停丢弃 N 字节”。
- 空态：无样本且无问题时显示标题“空数据：尚未收到可解析的采样”与输入提示；标记模式只有未命中行时标题“未匹配到标记行：没有可绘制的波形数据”；有被拒/截断时标题“解析错误：没有可绘制的波形数据”，详情列出“被拒 X 行，未命中标记 Y 行，截断 Z 行”与截断的“最近被拒：…”；有数据后解析问题计数仍显示在工具栏（`解析问题：…`）。
- 原型按钮“载入演示数据”生成确定性 200000 样本三通道（`Sin`/`Cos`/`Pressure`，在默认窗口内埋入一个 `Pressure=1400` 孤立尖峰），用来在真实窗口里直接看满环与尖峰；“追加数据”追加 1000 样本触发丢弃计数。
- 主题用 `theme.All()[0]`（Glass Industrial 暗色）经 `kartui.VivaTheme` 适配；无持久化、无 CSV 导出（票 04 未要求；规格中的可视/全量 CSV 属于 P0 波形完整实现）。

## 验证命令与结果

| 命令 | 结果 |
| --- | --- |
| `go test ./... -count=1` | PASS：e2e、internal/app、theme、tiling、tilingui、ui、waveform、waveformui 全部通过（`go test` 输出见下/重复运行） |
| `go vet ./...` | 退出码 0，无输出 |
| `go tool viva vet ./...` | 退出码 0，无输出 |
| `go test -tags vivahead ./... -count=1` | PASS（含本票 9 张像素快照用例；其他票截图写入测试临时目录，不污染本票 artifacts） |
| `KART_ARTIFACT_DIR=…/ticket-04 go test -tags vivahead ./internal/waveformui -count=1` | PASS，生成 01–09 快照与断言像素变化/布局检查 |
| `go test -race ./internal/waveform ./internal/waveformui -count=1` | PASS（perf 预算测试以 `//go:build !race` 排除，避免 race 插桩改变计时/分配预算；非 perf 全部用例含并发 Append/Query 测试在 race 下通过） |
| `go build ./cmd/proto-waveform` + `go build -tags vivahead ./cmd/proto-waveform` | 成功（另由 verify 脚本输出到 `native/build/`，该目录 git 忽略） |
| `KART_ARTIFACT_DIR=…/ticket-04 ./scripts/verify-proto-waveform.sh` | 成功，归档 `measure-*.txt`、`bench-*.txt`、截图 |

本页引用的原始输出归档在 [artifacts/ticket-04/](artifacts/ticket-04/)：`measure-waveform.txt`、`bench-waveform.txt`、`measure-waveformui.txt`、`bench-waveformui.txt`、`vivahead-demo.log` 与 12 张 PNG。

### 测量结果（2026-12-31，Apple M2/macOS arm64，CPU 侧；非 GPU 呈现）

#### 缓冲内存与丢弃

- 环形缓冲 200000 点 × 3 通道：`MemoryBytes() = 6,400,000 B`（6.10 MiB，公式 `(1+3)*200000*8`，即 X 列 1.6 MB + 每通道 1.6 MB）。1 通道为 3.2 MB、4 通道为 8.0 MB。
- 200000 容量、3 通道下追加 250000 点（250 批 × 1000）：测试总耗时约 **6 ms**（测试机波动；`TestBufferDefaultCapacityAndMemoryBound` 日志），`Len=200000`、`Dropped=50000`（加 10 次额外追加后 50010）、`Total=250010`，`Dropped == Total − Len`；额外追加前后 `MemoryBytes()` 不变（6,400,000 B）。
- 有界裁剪与差值、单批大于容量、通道扩容补 NaN、清空重置均在 `ring_test.go` 断言。

#### 解析吞吐（不参与每帧路径）

- `BenchmarkIngestWireBatch100Lines2ch`（100 行 `12.5,34.75`，115200 8N1 wire 时钟）：**16.4 µs/op**，**67.15 MB/s**，13,864 B/op、128 allocs/op（每批 2 通道 100 样本，解析在会话/worker 内进行，不在绘制回调）。
- 时钟与解析金标：`go test ./internal/waveform` 覆盖旧 TS 的 `waveform-clock.spec.ts`、`text-parser.spec.ts`、`waveform-parser.spec.ts` 全部用例（含符号/科学计数法、`.25`、`1.`、`12abc`、CRLF/CR、carryover、标签重排/新标签/混用、宽松日志污染、标记前缀/前导不可打印字节/制表符不跳过/非法 token 整行拒绝/未命中计数、8192 边界与丢弃后恢复、到达与 wire 步长、批间空档、波特率热更新、域切换、空批与非法 baud 不推进锚点、Reset、issues 累计与清零、通道扩展）。

#### min/max 包络查询

- `BenchmarkEnvelope200k3chFullWidth1000`（200000 点 × 3 通道，全窗口，1000 桶）：**2.31 ms/op**，**0 B/op，0 allocs/op**。
- `BenchmarkEnvelope200k3chWindow5000Width1000`（从 200k 环中查最后 5000 点窗口）：**58.2 µs/op**，**0 B/op，0 allocs/op**；5000 点独立缓冲 `BenchmarkEnvelopeWindow5000Width1000` 为 57.2 µs，0 alloc。
- 复用 scratch 的 `TestEnvelopeReusedScratchAllocsAndLatency`：200k×3 全窗口 **~2.29 ms/query**；`testing.AllocsPerRun = 0`；100 次复用查询堆总分配增量 < 16 KiB（实测通过）；单次查询上限守卫 150 ms。
- 正确性：`TestEnvelopeMatchesBruteForceRandomAndBoundaries` 用独立暴力扫描对照 12 组窗口（全窗、1px、宽桶 > 样本、中间放大、单桶、数据前/后、左右部分、`start==end`、反向窗口、width=0），逐桶比较 `Valid/Count/Min/Max`；复用同一 `Envelope` 先大后小再换宽度无残留；专门断言孤立尖峰 `9999` 出现在包络中。`TestEnvelopeYRangeAndEmpty` 断言 NaN 跳过、每通道/全局 Y 范围与空缓冲。
- 注意：`Envelope.Run` 的“0 alloc”依赖复用同一 `Envelope` 且 `width` 不增大；测试/UI 每次改变窗口宽度最多扩容一次。

#### 绘制与帧耗时/分配

| 测量 | 结果 |
| --- | --- |
| `drawChart` 单独（Canvas.Reset + 绘制，960×528，200k 缓冲，默认 5000 点窗口，3 通道） | **~1.04 ms/帧**，**10 allocs/帧**，**72 B/帧**（`TestDrawChartAllocationsAndCost`；`BenchmarkDrawChartWindow5000`：1.03 ms/op、72 B/op、10 allocs/op） |
| `drawChart` 最坏情况：整环 200000 点全窗口可见 | **~3.60 ms/帧**，**10 allocs/帧**，**72 B/帧**（`BenchmarkDrawChartFullSpan200k`：3.57 ms/op、72 B/op、10 allocs/op） |
| 整页 `app.Driver.Paint`（页面声明+布局+Canvas 录制；200k 环，默认 5000 窗口，3 通道，60 帧） | mean **1.54 ms**，p50 1.53 ms，**p95 1.63 ms**，max 1.66 ms；**96 B/帧，11 allocs/帧** |
| 整页 `app.Driver.Paint` 基线（5000 点环，默认 5000 窗口，60 帧） | mean 1.54 ms，p50 1.53 ms，p95 1.63 ms，max 1.66 ms；96 B/帧，11 allocs/帧 |
| 整页 `app.Driver.Paint` 最坏情况（整环 200000 点可见，30 帧） | mean **4.53 ms**，p50 4.50 ms，**p95 4.92 ms**，max 5.01 ms；96 B/帧，11 allocs/帧 |

- 60 Hz 预算为 16.6 ms/帧；默认窗口 p95 1.63 ms（约占 10%），最坏全环 p95 4.92 ms（约 30%），且每帧 96 B/11 次分配，与 5000 点基线完全持平，说明重绘没有随 200k 历史做拷贝或大分配（包络桶/路径/图例/游标值全部复用或小对象）。
- 口径限制：以上是进程内 `app.Driver` CPU 侧（含页面声明、布局与 Canvas 录制）与 `drawChart` 单测，不含 GPU/Metal 光栅、窗口合成、vsync 与真实显示器呈现；**真实窗口 60 Hz 帧节奏与 GPU 呈现耗时已在 2026-12-31 补充复验**（[real-window-verification.md](real-window-verification.md)），口径为 Viva `VIVA_TRACE` 应用侧帧追踪，仍非屏幕光学测量。也未做 8 小时长稳/内存泄漏浸泡（属于 M0/P0 长稳项）。

### UI 与交互验证（headless / app.Driver / vivahead）

- `proto_test.go`：初始空态与布局 `CheckLayout` 0 问题；标记模式解析错误空态（被拒/未命中/截断计数、最近被拒、工具栏摘要，无效数据不声明图表）；仅未命中标记的提示；自动通道检测（`Sin`/`Cos` 标签→复选框、未标签 4 token 扩成 `CH3`/`CH4` 且新通道历史为 NaN）；“载入演示数据”填满 `200000/200000` 且无丢弃，“追加数据”后 `丢弃 1000`；到达时钟经原型保持单调。
- `proto_interaction_test.go`：运行中拖拽不平移；滚轮放大仍跟随最新、缩放中重置按钮出现、重置后恢复 5000；深度放大约束到 2 点；暂停后字节被丢弃（不解析、不改缓冲）且显示丢弃字节数；暂停拖拽平移按 `round(dx*Size/plotWidth)` 1:1 且钳制到最旧页；回看后“回到最新”；暂停中滚轮锚定指针处样本比例（0.5 保持 ±0.02）；恢复实时回到最新并记录/绘制暂停前最后样本为断点（新数据到来后断点仍在可见范围）；通道复选框显隐、全隐藏提示、清空保留按名称的显隐、清空清零 parser/issues/dropped/通道/缩放/偏移/断点且保留暂停与（暂停中清空）暂停态；单游标 `Cursor()` 的 Index/X/Values 与实际 `Snapshot` 一致、读值文本可访问、移动后换样本、实时追加 100 样本后仍吸附原样本 X、离开绘图区隐藏并恢复空闲文案；键盘 Space 暂停/恢复、Left/Right 平移 10% 窗口、End 回到最新、Home 重置缩放/偏移。
- `driver_test.go`：直接 `app.Driver`（无 `headless.Session`）按 Snapshot.Hits 命中按钮/图表/复选框，原始 `Press/Move/Release` 拖拽暂停平移，`Scroll` 缩放，点击暂停/恢复/清空。
- `render_test.go`（`-tags vivahead`）真实页面离屏像素快照（scale 1，960×640，PNG 最短 4KB 且 ≥8 种颜色），断言状态间像素变化、`HasText` 可访问文本、`CheckStrict` 与 `CheckLayout`：`01-empty.png` 空态；`02-parse-error.png` 解析错误空态（与空态像素差 ≥1000）；`03-channels.png` 三通道标签折线；`04-cursor.png` 单游标（与 03 差 ≥100 px）；`05-zoomed.png` 滚轮放大（与 04 差 ≥500 px）；`06-hidden-channel.png` 隐藏 `Cos`（与 05 差 ≥100 px）；`07-paused-pan.png` 暂停拖拽回看（与 06 差 ≥500 px）；`08-resumed-break.png` 恢复后新数据与“恢复断点”虚线/文字（与 07 差 ≥500 px，`HasText("恢复断点")`）；`09-dense-200k.png` 演示 200000 点满环（与空态差 ≥20000 px，与测试数据差 ≥2000 px）。
- vivahead 行协议实跑（真实二进制 `build/proto-waveform-vivahead`，`VIVA_HEADLESS=1 VIVA_HEADLESS_SCALE=1`）：`size`、`tree`、`click "载入演示数据"`、`shot 10-vivahead-demo.png`、`scroll 480 350 0 -300`、`shot 11-vivahead-zoom.png`、`click "暂停回看"`、`click "恢复实时"`、`shot 12-vivahead-resume.png`、`quit` 全部 `ok`，退出码 0，无 `error` 行，日志见 `vivahead-demo.log`，三张 PNG 均为 960×640。该流程为手工重放（记录在日志），未做成自动化 Go e2e 测试（本票自动化覆盖已由 headless/app.Driver 测试承担）。

### 真实窗口复验（2026-12-31 补充，详见 [real-window-verification.md](real-window-verification.md)）

`go build -o build/proto-waveform ./cmd/proto-waveform` + `VIVA_TRACE=1 ./build/proto-waveform`，960×640 真实 Metal 窗口，CGEvent 鼠标/滚轮：

- 点 `载入演示数据` → 200000/200000、丢弃 0、窗口 5000 点、三通道 Sin/Cos/Pressure 与孤立尖峰可见。**首帧代价（历史记录，已由后续修复）**：`paint=167.276 ms / publish=4.369 ms / present=22.272 ms / input-to-present=194.155 ms`，实例 13→21,116（`changed=21108`）。后续定位（[waveform-first-frame-fix.md](waveform-first-frame-fix.md)）表明该帧 `passes=2`，`paint` 主要来自点击回调内同步生成并解析 200,000 行文本（`LoadDemoData()` 134.7 ms：文本生成约 61 ms、解析+追加约 87.6 ms），而非 Viva 首帧实例建立/上传本身（载入后首次 `Driver.Paint` 约 7 ms、`present` 4–7 ms）；修复为直接写入已解码样本后，真实窗口首帧 `paint` 11–21 ms、`input-to-present` 22–35 ms（5 次），稳态指标未退化。
- 60 Hz 指针移动重绘 238 帧：paint p50 1.662 / p95 2.009 ms、publish p50 0.637 ms、present p50 0.340 / p95 0.500 ms、input-to-present p50 2.848 / p95 3.493 ms、present-interval p50 18.532 / p95 24.596 ms（每帧仍执行 drawChart；图表路径被 Viva 保留，仅游标/读值变化）。
- 滚轮放大 20 次（每帧重建 ~9k 实例）19 个变化帧：paint p50 1.026 ms、publish p50 1.468 ms、present p50 1.211 ms、input-to-present p50 3.981 ms、present-interval p50 17.906 ms。
- 暂停回看 + 向右拖拽平移 60 步（回看 386 点，59 帧）：paint p50 0.812 ms、publish p50 0.964 ms、present p50 0.901 ms、input-to-present p50 2.842 ms、present-interval p50 13.982 ms；恢复实时后 `恢复断点` 虚线显示。
- CPU/内存：240 步约 4.58 s 指针重绘期间 cputime 0.85→1.74 s ≈ 19.4%（单进程单核口径，含追踪）；footprint 69–83 MB（peak 90 MB），空闲 RSS 12,880 KB、`%CPU=0.0`。均远低于 60 Hz 预算，未见可感知卡顿；仅一次短时采样，非长稳结论。

## 未认证项与边界（诚实标注）

- **真实窗口 GPU/呈现 60 Hz（2026-12-31 已复验）**：真实 Metal 窗口的滚轮缩放、暂停拖拽平移、60 Hz 指针重绘与 200k 演示数据已实测，数值见上；口径为 `VIVA_TRACE` 应用侧逐帧追踪（paint/publish/present/present-interval），不是屏幕光学测量。发现载入 200k 首帧 paint 167 ms / input-to-present 194 ms 的一次性卡顿（后续帧 1 ms 级），列为本票遗留性能项；该卡顿已由后续 [waveform-first-frame-fix.md](waveform-first-frame-fix.md) 修复（根因为点击回调内同步文本生成/解析，非实例建立/上传；修复后真实窗口首帧 paint 11–21 ms、input-to-present 22–35 ms，帧口径统一定义见该文）。
- **真机串口时钟**：【未认证】。没有连接 CH340/CP210x/FTDI 真机复跑“串口突发与约 1 秒空档”12 项；本票仅用表驱动单测验证批内步长/批间空档/半行归属/域切换/波特率热更新/空批锚点规则。真实 `serialport`、`webserial`、TCP、RTT、PTY 与会话运行时的接线属于后续票，本票用 `ResolveClockDomain` 与 wire/arrival 解析器测试验证规则。
- **Windows/Linux**：【未认证】。只在 macOS arm64 实测；Viva 的 CPU 回退/线程要求等沿用 ticket 01 结论。
- **长稳与内存泄漏浸泡**：未做 8 小时录制/运行；本票只证明 200k 环形缓冲有界、每帧小分配且结果稳定。
- **键盘 `+`/`-` 缩放**：实现存在但未列入自动化验收；验收测试覆盖 Space/Left/Right/Home/End。
- **CSV 导出**：票 04 交付清单未含导出；原型未实现可视/全量 CSV（规格中波形 CSV 在 P0 完整波形中，由后续票实现）。
- **非法 UTF-8 carryover 字节归属**：Go 按原始字节计数，旧 TS 经 `TextDecoder` 替换后计数可能不同（正常 UTF-8 文本一致）；未纳入金标。
- **主题**：原型只用默认暗色主题；5 套主题切换是 ticket 01 的范围，本票未逐个主题出波形截图。
- **数据/解析不在绘制回调**：本票把解析与缓冲追加放在 `Proto.Ingest` 命令入口，绘制回调只做查询/包络/路径与文字缓存；真实会话运行时/worker 接线属于后续票。

## 与 ticket 02 及旧实现的兼容性

- 未改动 `cmd/kart`、`cmd/proto-tiling`、`internal/app`、`internal/ui`、`internal/tiling*`；`go test ./...` 与 `go test -tags vivahead ./...` 全部通过，ticket 01/02 的 e2e 与截图用例均通过。
- 旧 TS 解析器测试用例、时钟测试用例与波形 parser 测试用例全部移植为 Go 用例并作为金标；行为差异只包括规格明确要求的修正：非法步长（含 baud=0 的 Inf）不推进锚点、非法有限数值拒绝（`1e999` 等）与 Go 侧原始字节 carryover 计数（见“未认证项与边界”）。
