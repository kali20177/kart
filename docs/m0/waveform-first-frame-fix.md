# 波形首帧卡顿修复与帧时间口径（G10 / 200k 波形）

日期：2026-12-31。分支：`go-viva-wavefix`（基线 `go-viva-integration` @ `2cde9da`）。
环境：Apple M2（arm64）、macOS 27.3.1（26C91）、Go 1.27.5、Viva v0.7.3；测量期间宿主同时运行其它代理（共享负载）。
范围：只验证 macOS arm64 上的 `proto-waveform`；Windows/Linux、其它 macOS 版本、真实屏幕光学测量未认证。
证据目录：[artifacts/waveform-fix/](artifacts/waveform-fix/)；本文所有 trace 原始日志均在其中，统计由 `analyze.py` 重算。

状态标记：【已验证】本机真实编译/运行并取得记录；【headless】仅 `app.Driver` / 基准的 CPU 侧结果，不含 GPU 呈现；【未认证】未在对应平台/真实交互条件执行。

## 结论摘要

ticket 04 记录的 200k 波形载入首帧卡顿已修复：真实窗口点击“载入演示数据”后的首帧 `paint` 从 **139–148 ms** 降到 **11–21 ms**（中位 14.6 ms），`input-to-present` 从 **148–159 ms** 降到 **22–35 ms**（中位 23.5 ms），均低于 100 ms 门禁且有余量；稳态指针重绘与缩放/平移未退化。

| 指标（真实窗口，`VIVA_TRACE=1`，960×640） | 修复前（4 次） | 修复后（5 次） | 门禁 |
| --- | ---: | ---: | ---: |
| 200k 载入首帧 `paint` | 139.453–147.572 ms（中位 143.451） | **11.157–20.889 ms（中位 14.610）** | 单次卡顿 >100 ms 次数为 0 |
| 200k 载入首帧 `input-to-present` | 148.124–158.628 ms（中位 152.727） | **22.514–35.429 ms（中位 23.473）** | >100 ms 次数为 0 |
| 200k 载入首帧 `publish` | 3.692–5.108 ms | 4.774–4.982 ms | — |
| 200k 载入首帧 `present` | 4.006–6.837 ms | 3.533–9.525 ms | — |
| 首帧实例数（`instances` / `changed`） | 21,116 / 21,108 | 21,160 / 21,152 | — |
| 稳态指针重绘 `paint` p95 | 1.919 ms | 1.879–1.967 ms | p95 ≤16.6 ms（app 侧） |
| 稳态 `paint+publish` p95 | 2.672 ms | 2.632–2.722 ms | p95 ≤16.6 ms（app 侧） |
| 稳态 `input-to-present` p95 | 3.273 ms | 3.234–3.340 ms | — |

根因不是 Viva 首帧建立 2.1 万个实例本身，而是“载入演示数据”按钮在窗口线程的点击事件 pass 中**同步生成并解析 200,000 行文本**：修复前 headless 实测 `LoadDemoData()` 单独耗时 **134.7 ms**（文本生成 61.0 ms、解析+追加 87.6 ms、200 次 refresh 0.05 ms），而载入后的首次图表 `Driver.Paint` 仅约 7.4 ms（预热后 1.5 ms）。修复改为把合成演示数据直接作为已解码列写入环形缓冲，不再经过“格式化文本→再解析”的往返。

帧口径结论：G10 的“单次卡顿 >100 ms”应对应真实窗口的 **`input-to-present` 最大值**（用户可感知的输入到呈现延迟）与 **`paint` 最大值**（窗口线程阻塞）；“p95 帧时间 ≤16.6 ms”应对应活跃交互期间的 **`paint+publish` p95**（应用侧 CPU 帧成本），而不是 `present-interval`。`present-interval` 含输入注入节奏、空闲等待、V-Sync/显示刷新与平台呈现调度，不能直接当作帧时间门禁；详见“帧时间口径统一”。`go-no-go.md` 的复判由后续代理处理，本文不修改它。

## 1. 复现与定位

### 1.1 真实窗口测量方法

与 ticket 04 相同：`go build -o /tmp/.../proto-waveform ./cmd/proto-waveform`，`VIVA_TRACE=1` 启动真实 Metal 窗口（960×640），用 CGEvent 点击工具栏“载入演示数据”（页面坐标中心 800,24；窗口稳定后外层 960×672，内容起点 y=157）。驱动脚本归档在 [drive.swift](artifacts/waveform-fix/drive.swift)，用法：

```sh
swiftc -O -o drive docs/m0/artifacts/waveform-fix/drive.swift
./drive ./proto-waveform <trace.log> load        # 仅点击载入演示数据
./drive ./proto-waveform <trace.log> loadmotion  # 载入 + 240 步 ~60 Hz 指针移动
./drive ./proto-waveform <trace.log> full        # 载入 + 指针移动 + 20 次滚轮 + 暂停后拖拽 60 步
```

修复前二进制从集成分支主工作树 @ `2cde9da` 构建（未修改该工作树）；修复后二进制从本分支构建。全部 trace 日志在 `artifacts/waveform-fix/`，统计汇总见 [measurements.txt](artifacts/waveform-fix/measurements.txt)（`python3 analyze.py` 可重算）。

### 1.2 首帧 trace 与根因证据

修复前 `before-loadmotion.log` / `before-full.log` 的第 7 帧：

```text
frame 6 reason=pointer passes=1 ... instances=13 changed=1 ...
frame 7 reason=pointer passes=2 retries=0 paint=139.453ms publish=3.692ms
        input-age=143.353ms instances=21116 changed=21108 labels=25
        accessibility nodes=8 present=6.837ms input-to-present=150.191ms present-interval=161.877ms
```

- `passes=2`：帧 7 的 `paint` 是两次页面绘制之和——指针按下/抬起时的一次 **event pass**（在 `Clicked()` 回调中执行 `LoadDemoData`）加上图表真正重绘的那一次 pass。Viva v0.7.3 `internal/frametrace/frametrace.go` 明确把事件 pass 及其应用回调计入 `window.paint`（`Painted` 在每次 `paintCanvas` 累加），因此 `paint=139–167 ms` 包含演示数据生成/解析，而不是纯绘图。
- 点击前后 `instances` 13→21,116、`changed=21,108` 确实存在（3 通道、每通道约 7,000 个路径三角形），但这是 **event pass 内同步加载完成后** 首帧图表绘制/实例建立的结果；修复后即使计数为 21,160（显示尺寸/路径取整略有差异），帧 7 的 `paint` 也只有 11–21 ms、`present` 3.5–9.5 ms，说明实例建立/上传本身远低于 100 ms。
- 修复后 headless 的 `TestDemoLoadFirstFrameBudget` 测得 click→首次图表帧 13–18 ms（修复前 153.5 ms 失败），`BenchmarkLoadDemoData` 修复前 147.48 ms/op、89,067,516 B/op、815,530 allocs/op，修复后 5.09 ms/op、12,847,479 B/op、37 allocs/op。

### 1.3 成本拆分（修复前）

在基线源码副本（`git archive HEAD native` 到 `/tmp`，未改主工作树）上测得的各阶段（归因见 [before-headless-breakdown.txt](artifacts/waveform-fix/before-headless-breakdown.txt) 与 [first-chart-paint.txt](artifacts/waveform-fix/first-chart-paint.txt)）：

| 阶段（修复前） | 实测 | 占比/说明 |
| --- | ---: | --- |
| 生成 200,000 行文本（200 批 × 1,000 行，`fmt.Fprintf("%.3f")`） | 54.3–61.0 ms | 约 40–45% |
| 文本解析（`ParseTextSamples`，含标签/浮点解析；仅解析） | 84.3–87.7 ms | 约 60%；与生成/append 有缓存与 GC 波动，分项之和略大于总耗时 |
| 解析 + 追加（`Stream.Ingest` 200 批） | 87.6–90.7 ms | 环形缓冲 `Buffer.Append` 仅约 3 ms，主要仍是解析 |
| 200 次 `refresh()`（每批刷新状态字符串/通道） | 0.049–0.067 ms | 可忽略 |
| `Proto.LoadDemoData()` 合计 | **132.6–136.2 ms** | 根因主体，发生在窗口线程点击回调内 |
| 载入后首次图表 `Driver.Paint`（headless，冷） | 6.7–7.4 ms | 页面声明/布局 + `drawChart` 首次路径构建/镶嵌 + publish；预热后 1.5–2.0 ms |
| 其中 `drawChart` 单独（200k 缓冲 / 5000 点窗口） | 1.07–1.10 ms | `Envelope.Run` 约 58 µs，其余为路径构建/镶嵌；10 allocs/帧、72 B/帧 |
| 真实窗口首帧 `present` | 4.0–6.8 ms | 平台上传/提交/呈现，远小于 100 ms |

结论：修复前瓶颈是“演示数据文本往返”而不是包络查询、路径构建、布局或 GPU 呈现；ticket 04 把这些数字归因于“首帧建实例/上传一次的成本”只对了一小部分（`passes=2` 与 `LoadDemoData` 单独耗时就是反证）。后续如果运行时需要从真实串口/文本一次性灌入 200k 行，应把解析放到 worker/分帧执行，不要放在窗口线程的点击回调内（本票原型未改真实会话运行时）。

## 2. 修复内容

代码改动：

1. `native/internal/waveform/stream.go`：新增公开方法 `Stream.AppendSamples(xs []float64, perChannel [][]float64, labels []string)`，把**已解码**的样本批量写入缓冲，并同步缓冲标签、`Stream.labels` 以及解析器的 `labelIndex`/`lastSampleX` 锚点；后续文本 `Ingest` 仍沿用同名标签通道并从最后追加样本的 X 之后继续（未来二进制协议/合成数据也可用）。`parser.go` 增加内部 `adoptSamples`。
2. `native/internal/waveformui/proto.go`：`LoadDemoData`/`AppendDemoBatch` 改为直接生成数值列（Sin/Cos/Pressure 公式、三位小数舍入、`Pressure=1400` 孤立尖峰、标签与通道数和旧版一致）并调用 `AppendSamples`，每次载入只做一次 `refresh()`；不再在点击回调里格式化 200k 行文本再解析。X 仍按线缆时钟单调推进：以平均演示行宽 41 B 乘 `ByteTimeMs` 作为均匀步长（arrival 域仍为 1 ms/样本），`WireBatchXs` 保证非法波特率时不追加。
3. 未改绘制路径、包络算法、缩放/平移/暂停/游标逻辑与每帧分配（`drawChart` 10 allocs/72 B、整页 Driver 96 B/11 allocs 保持不变）。

演示加载器的行为说明（诚实标注，均不影响波形绘制语义）：

- 旧版演示 X 由每批实际格式化文本字节数决定（批间步长有约 ±5% 波动）；新版用均匀平均行宽，X 仍严格递增且同一线缆时钟量级，视觉与游标语义不变，但不再是逐批精确的旧时间戳。
- 演示样本直接写入数据面，不再经过文本解析器，因此不会再因演示加载而改变 parser 的 `carryover`/issues（例如标记模式下旧版会把 200k 行计为未命中，新版直接加载数据）；`Clear()` 仍会清空解析问题计数。
- 暂停状态下 `LoadDemoData` 仍保持冻结视图（不追加数据，与旧版不改变缓冲一致）；旧版还会把生成文本字节计入 `pausedDropped`，新版不增加该计数。`AppendDemoBatch` 暂停时仍直接返回。

## 3. 回归测试与基准

新增测试（TDD：先红后绿）：

- `internal/waveformui/perf_test.go::TestDemoLoadFirstFrameBudget`：通过 `app.Driver` 点击“载入演示数据”+ 首次整页 `Paint`，要求 ≤80 ms（给真实窗口 `present` 留余量）。修复前实测 **153.455 ms FAIL**（[before-headless-firstframe.txt](artifacts/waveform-fix/before-headless-firstframe.txt)）；修复后 **13.3–18.2 ms PASS**（[after-headless-firstframe.txt](artifacts/waveform-fix/after-headless-firstframe.txt)）。
- `internal/waveformui/perf_test.go::BenchmarkLoadDemoData`：见上；修复后输出归档 [after-headless-bench.txt](artifacts/waveform-fix/after-headless-bench.txt)。
- `internal/waveformui/proto_test.go::TestDemoDataValuesChannelsAndAnchorPreserved`：断言演示值（含索引 0/100/199500/199501/199999 的字面量）、通道标签、X 严格递增、孤立尖峰 1400，以及演示后文本 `Ingest` 延续锚点并正常丢弃最旧样本。
- `internal/waveform/stream_test.go::TestStreamAppendSamplesKeepsLabelsAndAnchor`：断言 `AppendSamples` 的缓冲/标签/通道、后续文本解析沿用标签并从追加锚点之后继续、空批无副作用。

修复后 headless 关键数值（200k 环、3 通道；`go test ./internal/waveformui -run 'TestDemoLoadFirstFrameBudget|TestDrawChartAllocationsAndCost|TestMeasureDriverPaint' -v -count=1`，[after-headless-measure.txt](artifacts/waveform-fix/after-headless-measure.txt)）：

| 项目 | 修复前 | 修复后 | 备注 |
| --- | ---: | ---: | --- |
| click→首帧整页 `Paint` | 153.455 ms（FAIL） | 13.3–18.2 ms（PASS） | headless CPU，不含 GPU present |
| `LoadDemoData` | 132.6–136.2 ms（147.48 ms/op benchmark） | 5.0–9.3 ms（benchmark 5.09 ms/op；verify 5.43 ms/op） | 每次重新分配约 12.8 MB 临时列/环，37 allocs/op |
| `LoadDemoData` 分配 | 89,067,516 B/op、815,530 allocs/op | **12,847,479 B/op、37 allocs/op** | 4 条 200k `float64` 列 + 环存储；非每帧分配 |
| `drawChart` 5000 点窗口 | 1.08–1.10 ms、10 allocs、72 B | 1.06–1.10 ms、10 allocs、72 B | 不变 |
| `drawChart` 全 200k 窗口 | 3.80–3.84 ms、10 allocs、72 B | 3.79–3.94 ms、10 allocs、72 B | 不变 |
| 整页 `Driver.Paint` 200k 环 p95 | 2.6–2.7 ms、96 B、11 allocs | 2.41–2.58 ms、96 B、11 allocs | 与 5000 环基线持平；预算是 16.6 ms |
| 整页 `Driver.Paint` 全窗 p95 | 5.6–5.8 ms | 5.64–5.82 ms（verify） | 一次宿主瞬时负载下曾 20.3 ms，见下 |

说明：一次 `go test ./...` 运行中既有的 `TestMeasureDriverPaint` 全窗 p95 出现 20.33 ms（>16.6 ms）失败，当时宿主 load average 3.0+、其它代理并行；立即单独重跑与随后完整验证脚本均通过（全窗 p95 5.64–5.82 ms，均值 4.86 ms），且该测试路径与本次改动无关。已按事实记录，未放宽既有预算阈值；共享宿主上的单次计时波动需要在复判时注意。

## 4. 真实窗口复验（修复后）

### 4.1 200k 载入首帧（每次均为稳定窗口 960×672 外层、内容 960×640）

| 运行 | `paint` ms | `publish` ms | `present` ms | `input-to-present` ms | `input-age` ms | `instances` / `changed` |
| --- | ---: | ---: | ---: | ---: | ---: | --- |
| before-loadmotion.log | 139.453 | 3.692 | 6.837 | 150.191 | 143.353 | 21116 / 21108 |
| before-load-1.log | 147.098 | 3.950 | 4.006 | 155.262 | 151.254 | 21116 / 21108 |
| before-load-2.log | 139.804 | 3.930 | 4.210 | 148.124 | 143.911 | 21116 / 21108 |
| before-full.log | 147.572 | 5.108 | 5.645 | 158.628 | 152.981 | 21116 / 21108 |
| after-loadmotion.log | 11.157 | 4.774 | 7.359 | 23.473 | 16.111 | 21160 / 21152 |
| after-load-1.log | 20.889 | 4.847 | 9.525 | 35.429 | 25.902 | 21160 / 21152 |
| after-load-2.log | 14.973 | 4.893 | 5.620 | 25.667 | 20.044 | 21160 / 21152 |
| after-load-3.log | 12.675 | 4.889 | 4.734 | 22.514 | 17.778 | 21160 / 21152 |
| after-full.log | 14.610 | 4.982 | 3.533 | 23.392 | 19.857 | 21160 / 21152 |

ticket 04 历史记录的 167.276 ms `paint` / 194.155 ms `input-to-present` 与本次基线 139–148 ms / 148–159 ms 的差异来自宿主负载与缓存/GC 状态，但量级和根因一致；门禁判定以修复后多次结果为准。修复后所有运行 `paint` 与 `input-to-present` 均 <100 ms；首帧 `passes=2` 仍存在（事件 pass + 重绘），但 `input-age` 已从 143–153 ms 降到 16–26 ms。

### 4.2 稳态：200k 满环上 240 步 ~60 Hz 指针重绘

| 场景（帧数） | 指标 | p50 ms | p95 ms | max ms | mean ms |
| --- | --- | ---: | ---: | ---: | ---: |
| 修复前 before-loadmotion（238） | `paint` | 1.319 | 1.919 | 2.244 | 1.411 |
|  | `publish` | 0.544 | 0.837 | 0.994 | 0.586 |
|  | `present` | 0.322 | 0.449 | 0.960 | 0.336 |
|  | `input-to-present` | 2.369 | 3.273 | 4.187 | 2.486 |
|  | `present-interval`（<100 ms） | 15.497 | 22.545 | 26.267 | 15.981 |
| 修复后 after-loadmotion（235） | `paint` | 1.629 | 1.967 | 2.409 | 1.639 |
|  | `publish` | 0.639 | 0.841 | 1.220 | 0.650 |
|  | `present` | 0.322 | 0.434 | 0.937 | 0.334 |
|  | `input-to-present` | 2.776 | 3.340 | 4.209 | 2.792 |
|  | `present-interval`（<100 ms） | 15.478 | 22.132 | 79.719 | 16.187 |
| 修复后 after-full（239） | `paint` | 1.597 | 1.879 | 2.363 | 1.623 |
|  | `publish` | 0.638 | 0.857 | 0.948 | 0.659 |
|  | `present` | 0.315 | 0.484 | 1.626 | 0.336 |
|  | `input-to-present` | 2.759 | 3.234 | 3.993 | 2.769 |
|  | `present-interval`（<100 ms，1 个 521.4 ms 空闲间隔已剔除并记录） | 15.565 | 21.754 | 24.421 | 15.985 |

稳态与修复前同量级（p50/p95 波动约 ±0.3 ms，属宿主/测量噪声），`paint+publish` p95 为 2.63–2.72 ms（修复前 2.67 ms），每帧仍 96 B/11 allocs（headless 口径）；没有出现 >100 ms 的 `paint` 或 `input-to-present`。

### 4.3 修复后 after-full：缩放与暂停拖拽

- 20 次滚轮缩放事件被 Viva 合并为 **1 个变化帧**（帧 248，`instances` 21160→21160 但 `changed=21156 shrink`；原始 trace 有 20 条 `event scroll`）：`paint=1.534 ms`、`publish=1.218 ms`、`present=1.983 ms`、`input-to-present=5.685 ms`。这本身也说明 `present-interval`/帧计数受事件合并与节奏影响，不能当纯渲染时间。
- 暂停后向右拖拽 60 步（帧 253–312，60 个重建图表路径的变化帧）：`paint` p50/p95/max = 1.373/1.611/2.737 ms，`publish` = 2.090/2.698/8.037 ms，`present` = 1.450/2.011/11.350 ms，`input-to-present` = 5.069/6.066/17.869 ms，`present-interval` = 15.631/23.007/79.121 ms；全部 <100 ms。
- 全程 `paint` >16.6 ms 的只有开窗首帧（19.5–23.2 ms，非交互帧），`input-to-present` >100 ms 为 0 次；修复前 before-full 的 >100 ms 仅帧 7（147.572/158.628 ms）。

## 5. 帧时间口径统一

以下定义以 Viva v0.7.3 源码为准（`app/painter.go` 的 `paintCanvas`/`publish`/`traceFrame`，`internal/frametrace/frametrace.go` 的 `Frame`/`Presented`，`internal/platform/darwin/callback.go` 的 `presentFrame`）。Viva 把 `VIVA_TRACE=1` 的逐帧日志写到 stderr，单位 ms：

| 指标 | 精确定义 | 包含 | 不包含 / 注意 |
| --- | --- | --- | --- |
| `paint` | 自上一帧日志以来**所有** `paintCanvas` 调用耗时之和（`window.paint` 累加，`passes` 为次数） | 页面声明、布局、Canvas 记录、路径平坦化/三角化（CPU）；输入事件 pass 及 `Clicked()` 等回调里的同步应用工作 | 不含 `publish`、GPU 上传/呈现。点击处理、同步数据加载若在回调里会全部计入；因此“paint 很大”不一定是绘图慢 |
| `publish` | `painter.publish()` 耗时：`framebuild.Build()` 将 Canvas 原语与保留场景对账（变化实例集合）、命中/焦点/游标/文本/无障碍同步，返回 `platform.Frame` | CPU 侧的保留场景差异计算与帧结构打包 | 不含 GPU；`changed`/`instances` 即该步产出的实例统计 |
| `present` | 从 `traceFrame`/帧交给平台（`handed=now`）到平台回调 `Presented()` 的墙钟时间 | 平台帧处理、渲染器上传/绘制/提交、等待呈现（在 macOS 上 `presentFrameOnce` 成功返回后调用 `framePresented`，可含显示/呈现调度等待） | 不含 paint/publish；不是纯 GPU 光栅时间 |
| `present-interval` | 相邻两个**非空变化帧**的 `Presented()` 时刻之差（`window.changed` 为真才更新 `previousPresent`） | 上一次呈现到下一次输入/调度等待 + 本次 paint+publish+present + 显示刷新/V-Sync 对齐 | 空闲间隔、输入事件注入节奏、事件合并（如 20 次滚轮并成一帧）都会进入；空闲后可能几百 ms 甚至几十秒。不能直接当“帧渲染时间”；ticket 04 统计时剔除 ≥100 ms 间隔是必要的但会改变分母，应显式列出剔除值 |
| `input-to-present` | 从窗口记录的最近输入事件时刻（`lastInput`，仅 Pointer/Scroll/Key/Text/Drop/Menu/Accessibility）到该输入导致的非空帧 `Presented()` 的墙钟时间 | 输入到达/队列延迟、事件 pass 回调、图表重绘、publish、present | 只对“该帧有输入归因且画面变化”输出；空闲/无变化帧不输出。包含平台输入调度与呈现等待，是用户感知延迟；本次 200k 载入首帧 150 ms 即此项 |
| `input-age` | 写帧日志时（paint+publish 结束、帧交给平台前）距最近输入事件的时间 | 输入到达 + 事件 pass/回调 + paint+publish | 是 `input-to-present` 的应用侧子集近似；可用来拆出 `present` |

### 5.1 G10 应对应哪些指标

- **“真实窗口单次卡顿 >100 ms 的次数为 0”**：应同时检查真实交互窗口内每帧的 **`input-to-present` max** 与 **`paint` max**（必要时加上 `publish` 看窗口线程总阻塞 `paint+publish`）。本修复前帧 7 两项都超 100 ms（148–159 / 139–148 ms，历史 194/167 ms）；修复后所有交互帧均远低于 100 ms（载入首帧最慢一次 `input-to-present=35.4 ms`、`paint=20.9 ms`）。只用 `present-interval` 判卡顿会把空闲/事件注入间隔误判为卡顿（after-full 有 521.4 ms 空闲间隔；ticket 04 文档中也有 32 s 空闲间隔），只用 `paint` 则会漏掉平台呈现慢的情况。
- **“p95 帧时间 ≤16.6 ms（60 Hz 预算）”**：活跃交互期间应使用 **`paint+publish` p95**（应用侧每帧 CPU 成本），并可辅以 `input-to-present` p95（用户延迟）。本次修复后指针重绘 `paint+publish` p95 为 2.63–2.72 ms、`input-to-present` p95 为 3.23–3.34 ms，远低于 16.6 ms；`present` p95 约 0.43–0.48 ms。这些是 Viva 应用侧追踪口径，`present` 仍含平台/Metal 提交，不代表屏幕光学刷新。
- **`present-interval` p95 23.8–27.0 ms（ticket 04 稳态）的解读**：它测量的是相邻呈现事件间隔，不是应用帧工作量。ticket 04 用 CGEvent 以约 16 ms 间隔注入指针移动，Viva 将移动合并到显示节奏；间隔会落在约 16.7 ms（1 个 60 Hz 周期）附近，p95 受注入抖动、合成器/显示刷新对齐、事件合并、宿主调度影响而抬到 20–27 ms 甚至偶发更高。它**包含 V-Sync/显示刷新与输入注入节奏**，不能用来证明或否定“应用每帧 ≤16.6 ms”。同理本报告 after-loadmotion 的 79.7 ms max 与 after-full 的 521.4 ms 空闲间隔都是节奏效应，不是渲染卡顿。
- **后续建议**：在 `go-no-go` 复判或 P0 门禁中固定三组指标并分别命名：(1) 长卡顿 = 交互窗口内 `paint` max、`input-to-present` max（记录次数与阈值 100 ms）；(2) 应用帧成本 = `paint+publish` p95 ≤16.6 ms，并给出样本帧数与是否持续输入饱和；(3) 显示节奏 = 在持续动画/无空闲条件下用 `present-interval` 或系统帧率工具测掉帧/卡顿，禁止把空闲间隔混入或未说明地剔除；所有剔除的空闲/异常间隔必须列出。`present-interval` 不应再被写作“稳态帧时间 p95”。

## 6. 验证命令与结果

在 `native/` 下执行（证据日志在 `artifacts/waveform-fix/verify-*.log`）：

| 命令 | 结果 |
| --- | --- |
| `go test ./... -count=1` | PASS（e2e 11.5 s、全部 14 个有测试包 ok；见 [verify-go-test.log](artifacts/waveform-fix/verify-go-test.log)） |
| `go vet ./...` | 退出 0，无输出（[verify-go-vet.log](artifacts/waveform-fix/verify-go-vet.log)，空文件） |
| `go tool viva vet ./...` | 退出 0，无输出（[verify-viva-vet.log](artifacts/waveform-fix/verify-viva-vet.log)，空文件） |
| `go test -tags vivahead ./... -count=1` | PASS（含 waveformui 像素快照，见 [verify-vivahead.log](artifacts/waveform-fix/verify-vivahead.log)） |
| `KART_ARTIFACT_DIR=/tmp/... ./scripts/verify-proto-waveform.sh` | 成功：test/viva vet/vivahead/基准/测量/race/waveform 两个包/build 全通过；输出见 [verify-proto-waveform.log](artifacts/waveform-fix/verify-proto-waveform.log)、[bench-waveformui-after.txt](artifacts/waveform-fix/bench-waveformui-after.txt)、[measure-waveformui-after.txt](artifacts/waveform-fix/measure-waveformui-after.txt) |
| `go test -race ./internal/waveform ./internal/waveformui -count=1` | PASS（verify 脚本内；perf 预算在 `!race` 构建标签下不参与） |
| `go test ./internal/waveformui -run TestDemoLoadFirstFrameBudget -v -count=1` | 修复后 PASS，13–18 ms；基线副本 FAIL 153.5 ms |

真实窗口命令见 1.1；原始 trace 与统计见 `artifacts/waveform-fix/`。未在 Windows/Linux/macOS 12 或真实屏幕光学/帧率工具下复测。

## 7. 未认证、边界与遗留

- **平台**：仅 macOS 27.3.1 / Apple M2 / Viva v0.7.3 / Metal 默认渲染器；Windows、Linux、其它 macOS 版本【未认证】。CPU 软件回退模式未复测。
- **测量性质**：`VIVA_TRACE` 是 Viva 应用侧逐帧追踪（含平台 present 回调），不是屏幕光学测量或系统帧率统计；`present` 已包含 Metal 提交/呈现等待，但仍不等于显示器实际扫描时刻。宿主同时运行其它代理，计时存在波动；一次既有全窗 headless 预算瞬时失败已如实记录（见第 3 节）。
- **场景范围**：本次覆盖 200k 演示载入首帧、稳态 60 Hz 指针重绘、滚轮缩放（事件合并成 1 帧）、暂停拖拽平移；**未**测 5000 消息与终端组合场景（属于其它票/M0 负载探针），未测 8 小时长稳/内存泄漏，未测真实串口 1 MiB/s 流下 200k 行文本分批解析。
- **运行时遗留**：`LoadDemoData` 的修复针对合成演示数据的同步文本往返；如果未来的真实会话仍把超大文本批次同步解析放在窗口线程，仍可能造成卡顿，应把解析移出窗口线程并分帧/增量更新（本票未改会话运行时，因为原型没有该接线）。
- **演示行为差异**：X 步长改为均匀平均行宽 41 B（arrival 仍 1 ms），不再逐批按实际文本长度；演示数据不经过文本解析器（不改变 parser issues；标记模式下也会直接加载数据）；暂停时加载不增加 `pausedDropped`（旧版会计入生成文本字节）。这些差异已在第 2 节标注，未影响现有测试与波形绘制语义。
- **文档/判定**：未修改 `go-no-go.md`、旧 JS/Vue、`.scratch/` 与 ticket 文件；ticket 04 与 `real-window-verification.md` 仅补充指向本文的修正说明，最终 G10 复判由后续代理基于统一口径处理。
