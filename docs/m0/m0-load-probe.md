# M0 负载探针：5000 条消息、组合峰值与 1 MiB/s 输入基线

- 测量日期：2026-12-31
- 被测代码：分支 `go-viva-perf` @ `3d0304d`（探针脚手架，未改应用代码）；起自集成分支 `go-viva-integration` @ `52a814b`
- 环境：Apple M2（arm64）、macOS 27.3.1（26C91）、Go 1.27.5 darwin/arm64、Viva v0.7.3、8 GiB 内存；测量期间宿主同时运行其它代理（含 GUI 验证），属共享负载
- 性质：**M0 探针数据与基线记录。探针是测量脚手架，不是 P0 产品功能；这里的数字不替代 [go-no-go.md](go-no-go.md) 的判定，也不能写成最终发布门禁通过。** 本文件不改 `go-no-go.md`、旧 JS/Vue、`.scratch/` 或 ticket 文件

状态标记：【已验证】本机真实编译/运行并取得记录；【探针】仅为探针页/纯 Go 数据面的结果，不等同于 P0 集成运行时；【未认证】未在真实窗口/GPU/硬件执行；【未测】本任务未产生数据。

## 结论摘要

| 场景 | 关键实测 | 口径与边界 |
| --- | --- | --- |
| 5000 条消息（独立数据进程） | GC 后 `HeapAlloc` **950,328 B（0.91 MiB）**，较基线增量 **656,912 B（0.63 MiB）**；`footprint` **11,223,736 B（10.70 MiB）**；`ps` RSS **18,513,920 B（17.66 MiB）** | 4999 条 32/64/96/128 B 帧 + 1 条 8192 B 长帧，原始字节合计 408,160 B；只保留一份原始字节，长帧显示切片前 512 B 不复制；追加 5000 条中位 0.926 ms，全文搜索中位 0.762 ms，清空中位 0.00175 ms |
| 组合负载（同一进程，仅数据） | GC 后 `HeapAlloc` **32,673,104 B（31.16 MiB）**；`footprint` **39,486,160 B（37.66 MiB）**；`ps` RSS **47,054,848 B（44.88 MiB）** | 5000 消息 + `internal/waveform` 3 通道 × 200k 点环（列存储 6,400,000 B）+ `internal/terminal` 5000 行 scrollback（98×34，彩色中文/emoji）；三个阶段叠加实测 |
| 组合负载（headless Viva 页面，同一页面） | 全页 `Paint` 60 帧 p50 **1.234 ms**、p95 **1.915 ms**、max **2.258 ms**；消息滚动（滚轮 + 整页重绘）240 步 p50 **2.431 ms**、p95 **3.433 ms**、max **3.873 ms**；GC 后 `HeapAlloc` **44,172,448 B（42.13 MiB）**，`footprint` **70,124,264 B（66.88 MiB）**，进程生命周期 `phys_footprint_peak` **88,965,864 B（84.84 MiB）**，RSS **97,435,648 B（92.92 MiB）** | 1280×800 页面；消息面板为 Canvas 虚拟列表，每帧仅格式化并绘制可见 30 行；波形面板复用 `internal/waveform` 的 `Buffer`/`Envelope`；终端面板绘制 98×34 内核快照的可见行。只在 `app.Driver` 内做页面声明、布局与 Canvas 记录（CPU 侧），无 GPU 光栅、无真实窗口、无真实帧节奏。每帧约 293,380 B / 310 次分配，主要来自终端 `Kernel.Snapshot()` 复制可见网格与逐行格式化 |
| 1 MiB/s 输入探针（真实时间 10 分钟） | 计划 600 s / 600 MiB；实际 **600.00 s**，喂入 **629,145,600 B（600 MiB）**，实际 **0.999990 MiB/s**；分帧 7,864,321 帧；策略外丢弃 **0 B**；守恒校验 true | 轻量会话输入路径探针（换行分帧 + 5000 帧环形消息环），非完整会话运行时；处理耗时近似单线程阻塞，见“1 MiB/s 输入探针”节与限制 |

**不构成最终门禁的声明**：上述结果只覆盖探针路径。G6 的 5000 条消息峰值、G9 的 1 MiB/s × 10 分钟、G10 的 5000 消息交互均仍缺 P0 集成/真实窗口证据；8 小时浸泡（G11）本任务完全未测。是否据此更新门槛由 lead/复判处理。

## 交付物

全部为新增文件，未修改 `cmd/kart`、既有原型、`internal/app`、`internal/ui` 或旧 JS/Vue：

| 路径 | 内容 |
| --- | --- |
| [native/internal/m0probe/messages.go](../../native/internal/m0probe/messages.go) | 最小消息环 `Store`（5000 条、逐出计数、`RetainedBytes`）与 `Message`；方向/时间戳/类型/原始字节；`DisplayBytes` 长帧折叠为 512 B 子切片；ASCII/HEX 视图按需派生 |
| [native/internal/m0probe/input.go](../../native/internal/m0probe/input.go) | 轻量输入路径 `InputPath`：换行分帧、跨批 carry、64 KiB 超长帧策略丢弃、5000 帧消息环、字节守恒与策略丢弃计数；确定性 `LineStream` 生成器 |
| [native/internal/m0probe/workload.go](../../native/internal/m0probe/workload.go) | 三个确定性负载：5000 消息（含 8192 B 长帧）、250k 点写入的 200k×3 波形环、5040 行彩色中文/emoji 终端流使 5000 行 scrollback 饱和 |
| [native/internal/m0probe/memory.go](../../native/internal/m0probe/memory.go) | GC 后 `runtime.MemStats`、`ps` RSS、macOS `footprint` 物理足迹采样；过程耗时摘要（min/median/p95/p99/max/mean） |
| [native/internal/m0probeui/proto.go](../../native/internal/m0probeui/proto.go) | M0 探针页：三面板布局、消息虚拟列表（滚动/可见行统计）、`waveform.Buffer`/`Envelope` 波形绘制、98×34 `terminal.Kernel` 快照绘制 |
| [native/internal/m0probeui/proto_test.go](../../native/internal/m0probeui/proto_test.go)、[render_test.go](../../native/internal/m0probeui/render_test.go) | headless 驱动命中/虚拟滚动/边界测试；`vivahead` 截图测试 |
| [native/cmd/probe-load/main.go](../../native/cmd/probe-load/main.go)、[page.go](../../native/cmd/probe-load/page.go) | `messages`、`combined`、`page`、`input` 四个子命令，输出 JSON |
| [native/scripts/m0-load-probe.sh](../../native/scripts/m0-load-probe.sh) | 一条命令重跑全部探针并归档日志/JSON；默认输入真实时间 10m，可用 `KART_INPUT_DURATION` 缩短冒烟（文件名会带实际时长） |
| [messages_test.go](../../native/internal/m0probe/messages_test.go) 等单测 | 消息环容量/逐出/清空/搜索/折叠不复制、输入守恒/超长丢弃、工作负载规模、内存解析等单测 |

## 测量口径

所有命令在 `native/` 下执行。

- **Go 堆**：`runtime.GC()` 连续两次后 `runtime.ReadMemStats`；`HeapAlloc` 是 GC 后的存活堆，`HeapInuse` 是已映射堆页，`TotalAlloc`/`Mallocs`/`NumGC` 是累计值。阶段差值按同进程前后两次采样计算。
- **进程 RSS**：`ps -o rss= -p <pid>`，macOS 返回 KiB，乘以 1024 记为字节；包含共享页，只作对照，不作为门禁判定口径。
- **物理足迹**：macOS `footprint --noCategories -f bytes <pid>` 的 `phys_footprint` 与 `phys_footprint_peak`；与 `go-no-go.md` 的 G5 口径一致。`peak` 是进程生命周期峰值，不等于 GC 后的存活足迹，二者在表中分列。
- **时间分位数**：与 ticket 02/04 的测试相同，排序后取 `sorted[len*50/100]`、`sorted[len*95/100]`、`sorted[min(len-1,len*99/100)]`、最大值取末样本；样本量见各表。每次操作都包含调用方的同步工作（例如追加耗时包含 5000 条负载的分配与入环）。
- **headless 帧时间**：`vivaapp.NewDriver` 的 `Paint()` 完成页面声明、布局与 Canvas 命令记录，不含 GPU 光栅、屏幕呈现或真实 60 Hz 节奏；滚动帧为一次 `Scroll` 事件加一次整页 `Paint`。这些是【探针】预证据，不是 G10 的正式采集。
- **1 MiB/s 输入探针**：1 MiB/s = 1,048,576 B/s；20 ms 批次即约 20,971.5 B/批，按真实时间 30,000 个调度时刻喂入，计划共 629,145,600 B（600 MiB）。生成器按换行分帧，帧长循环 32/48/64/80/96/112/128 B，批次可切在帧内任意位置；分帧器按 `\n` 切帧（分隔符计入帧字节），帧进入容量 5000 的消息环；环满时淘汰最旧帧并计为**声明的策略丢弃**，超过 65536 B 仍无换行的帧整帧计为超长策略丢弃。字节守恒要求 ` fed = framed + overlong_drop + pending ` 且 ` framed = retained + evicted `；不满足则探针以非零退出码结束。
- **阻塞近似口径**：`handler_block_approximation` 是每个批次上 `InputPath.Feed` 的墙钟耗时（分帧 + 入环 + 环满淘汰），Feed 在主循环 goroutine 上同步执行，因此它的单次最大/分布用来近似“处理线程单次阻塞”。`feed_lateness_vs_schedule` 是处理开始时刻相对计划时刻的迟到（含休眠唤醒与系统调度），不等同于处理工作耗时。探针没有 UI 窗口线程，也不测 UI 心跳或帧间隔；不能把它直接写成 G9 的窗口线程 <16 ms 已通过。

## 5000 条消息探针

**负载**：`m0probe.NewStore(5000)` + `LoadMessages`。第 i 条消息含方向（RX/TX 交替）、固定合成时间戳（`1,800,000,000,000 + i*20 ms`，不读系统时钟）、类型 `KindFrame` 与原始字节；典型长度 32/64/96/128 B 循环，索引 2500 为 8192 B 长帧（超过旧版 4096 B 折叠阈值）。原始字节合计 **408,160 B**，逐出 0 条。长帧保留完整 8192 B，`DisplayBytes()` 返回原始切片的 512 B 子切片（同一底层数组，测试断言无复制）；ASCII/HEX 视图只在需要时派生，不另存。

**内存**（[messages-5000.json](artifacts/m0-load-probe/messages-5000.json)，阶段 `baseline_after_ops` 与 `messages_5000`）：

| 指标 | 基线（操作计时后 GC） | 5000 条消息后 | 增量 |
| --- | ---: | ---: | ---: |
| `HeapAlloc` | 293,416 B | **950,328 B** | 656,912 B |
| `HeapInuse` | 802,816 B | 1,466,368 B | 663,552 B |
| `HeapObjects` | 753 | 5,766 | 5,013 |
| `TotalAlloc`（累计） | 58,605,152 B | 59,495,480 B | 890,328 B |
| `NumGC`（累计） | 21 | 23 | 2 |
| `footprint` | 11,223,736 B | **11,223,736 B** | 0 B（Go 堆已保留，采样分辨率未变） |
| `ps` RSS | 18,497,536 B | **18,513,920 B** | 16,384 B |

**基本操作耗时**（同一个已装载 5000 条消息的环；单位 ms）：

| 操作 | 试验数 | 中位 | p95 | 最大 | 说明 |
| --- | ---: | ---: | ---: | ---: | --- |
| 追加 5000 条（含分配） | 7 | 0.926 | 1.258 | 1.258 | 新建环并 `LoadMessages`，含 5000 次原始字节分配 |
| 文本搜索（单命中 `frame-2500`） | 20 | 0.895 | 1.748 | 1.748 | 派生 ASCII 视图后不区分大小写匹配；命中数 1 |
| 文本搜索（全命中 `frame-`） | 20 | 0.762 | 1.573 | 1.573 | 命中数 5000 |
| 字节搜索（单命中 `frame-2500`） | 20 | 0.138 | 0.550 | 0.550 | 原始字节子序列匹配；命中数 1 |
| ASCII 视图（8192 B 长帧） | 20 | 0.00463 | 0.0448 | 0.0448 | 只在显示时派生 |
| HEX 视图（8192 B 长帧） | 20 | 0.00975 | 0.0135 | 0.0135 | 只在显示时派生 |
| 清空 5000 条环 | 20 | 0.00175 | 0.00258 | 0.00258 | 只计 `Clear()`，装载在计时外完成 |

**headless 页面虚拟列表**：探针页（见“组合峰值”节）在同一页面里绘制 5000 条消息，消息面板只绘制可见行。1280×800 下 `VisibleRange()` 在顶部为 `(0, 30)`，`DrawnRows()=30`；滚轮步进（每一步 2 行）240 步从第 0 行到第 480 行，始终只绘制 30 行；滚到末尾时可见窗口覆盖 4970..4999，`first+count=5000`。长帧行只绘制其 512 B 预览并标注折叠字节数。滚动与整页重绘耗时见下一节。

## 组合峰值与页面帧时间

### 同进程、纯数据面（`probe-load combined`）

同一进程依次装载三份负载，每阶段之后强制 GC 后采样（[combined.json](artifacts/m0-load-probe/combined.json)）：

| 阶段 | `HeapAlloc` | `HeapInuse` | `footprint` | `phys_footprint_peak` | `ps` RSS | 备注 |
| --- | ---: | ---: | ---: | ---: | ---: | --- |
| 基线（空进程） | 276,032 B | 761,856 B | 5,276,320 B | 5,276,320 B | 12,288,000 B | 仅 Go 运行时 |
| + 5000 条消息 | 944,848 B | 1,449,984 B | 6,488,736 B | 6,505,120 B | 13,778,944 B | 环保留 408,160 B 原始字节，无逐出 |
| + 波形 200k×3 环 | 7,369,840 B | 7,880,704 B | 20,103,840 B | 20,103,840 B | 27,410,432 B | 追加 250,000 点后 `Len=200000`、`Dropped=50000`、列存储 6,400,000 B（6.10 MiB） |
| + 终端 5000 行 | **32,673,104 B** | **33,275,904 B** | **39,486,160 B** | **39,486,160 B** | **47,054,848 B** | 98×34、`ScrollbackLen=5000`、彩色中文/日文/emoji；goroutine 由 1 变 2（内核响应泵） |

波形环只占列存储 6,400,000 B；终端内核在 GC 后增加约 25.3 MB 堆（包含 cvt 单元格、scrollback 与内核状态）。组合数据面的 `HeapAlloc` 32.67 MB / `footprint` 39.49 MB / RSS 47.05 MB；相对基线，`footprint` 增量 34,209,840 B（32.62 MiB）。

### 同进程、同 headless 页面（`probe-load page`）

`m0probeui.New()` 建立三份负载，`vivaapp.NewDriver` 建立页面驱动；1280×800，无窗口。内存阶段（[page-headless.json](artifacts/m0-load-probe/page-headless.json)）：

| 阶段 | `HeapAlloc` | `HeapInuse` | `footprint` | `phys_footprint_peak` | `ps` RSS |
| --- | ---: | ---: | ---: | ---: | ---: |
| `baseline_before_page` | 275,856 B | 925,696 B | 5,571,232 B | 5,571,232 B | 12,746,752 B |
| `page_data_loaded`（+ 三份负载） | 32,670,192 B | 33,300,480 B | 35,635,920 B | 35,635,920 B | 43,237,376 B |
| `driver_ready`（+ `app.Driver`） | 45,471,496 B | 46,399,488 B | 61,784,784 B | 61,784,784 B | 70,008,832 B |
| `page_after_measurements`（强制 GC） | **44,172,448 B** | **45,080,576 B** | **70,124,264 B** | **88,965,864 B** | **97,435,648 B** |

`app.Driver` 与页面主题/布局基线在 `page_data_loaded` 之后增加约 12.8 MB 堆和约 26 MB footprint。测量结束时 GC 后存活 `HeapAlloc` 约 42.1 MiB、`footprint` 约 66.9 MiB；`phys_footprint_peak` 约 84.8 MiB，来自测量期间未回收的帧临时分配与驱动峰值，是进程生命周期峰值而非单会话空闲足迹，不能直接与 G5 的空闲口径比较。RSS 含共享页，约 92.9 MiB，只作对照。

帧耗时（`app.Driver.Paint`，单位 ms；分位口径见上）：

| 场景 | 帧/步数 | p50 | p95 | p99 | 最大 | 每帧/步分配 |
| --- | ---: | ---: | ---: | ---: | ---: | --- |
| 全页绘制，消息在顶部 | 60 | 1.234 | **1.915** | 2.258 | 2.258 | 293,380 B / 310 次 |
| 滚到 5000 条末尾后仅绘制 | 60 | 1.225 | 2.204 | 2.517 | 2.517 | 294,297 B / 346 次 |
| 消息滚动：每次 2 行滚轮 + 整页重绘 | 240 | 2.431 | **3.433** | 3.651 | 3.873 | 587,620 B / 656 次 |

每帧分配远高于 ticket 04 波形原型的 96 B/帧，原因是探针页的终端面板每帧调用 `terminal.Kernel.Snapshot()`（复制可见网格）并逐行拼接文本、消息面板每行派生 ASCII 字符串；这是探针页的事实数据，不能拿来评价 P0 终端的每帧分配预算。虚拟列表仍避免了与 5000 条消息成正比的绘制：无论位于列表顶部、底部还是滚动中，每帧都只绘制 30 行。headless 像素证据：[m0probe-page-top.png](artifacts/m0-load-probe/m0probe-page-top.png) 与滚动到第 2500 行后的 [m0probe-page-row-2500.png](artifacts/m0-load-probe/m0probe-page-row-2500.png)，截图测试断言两张图不同且页面文本包含三面板摘要。

## 1 MiB/s 输入探针（真实时间 10 分钟）

### 时长、吞吐与字节守恒（run2，仪器化）

命令：`./build/probe-load input -duration 10m -interval 20ms -rate 1048576 -store-limit 5000 -sample-every 5s -out ../docs/m0/artifacts/m0-load-probe/input-1mib-10m.json`。结果：[input-1mib-10m.json](artifacts/m0-load-probe/input-1mib-10m.json)，日志：[input-1mib-10m.stderr.log](artifacts/m0-load-probe/input-1mib-10m.stderr.log)。

| 项目 | 实测 |
| --- | --- |
| 请求 / 计划 / 实际时长 | 600 s / 600 s / **600.006 s**（真实时间） |
| 调度时刻 / 批间隔 | 30,000 / 20 ms |
| 喂入字节 | **629,145,600 B = 600.00 MiB** |
| 实际吞吐 | **0.999990 MiB/s**（目标 1.0；1,048,565.1 B/s） |
| 完整帧 / 帧率 | 7,864,321 帧 / 13,107.1 帧/s |
| 分帧字节与尾帧 | framed 629,145,584 B，pending 16 B |
| 环内保留 | 5,000 帧 / 399,952 B |
| 环满逐出（声明的策略丢弃） | 7,859,321 帧 / 628,745,632 B（599.58 MiB） |
| 超长帧策略丢弃 | 0 帧 / 0 B |
| 策略外丢字节 | **0 B** |
| 守恒校验 | `conservation_ok=true`；`fed = framed + pending`；`framed = retained + evicted` |

所有 600 MiB 都被计入“保留帧、环满策略逐出或尾帧 pending”，无未计数丢失。由于探针的消息环只保留最新 5000 帧，约 99.9% 的字节按声明策略逐出；这不是静默丢弃，计数字段为 `evicted_frames`/`evicted_bytes`/`policy_dropped_bytes`。

### 处理耗时与调度迟到

| 分布 | 样本 | 中位 | p95 | p99 | 最大 | >0.5 ms | >1 ms | >2 ms | >4 ms | >8 ms | >16 ms | >100 ms |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| `InputPath.Feed`（分帧 + 入环，ms） | 30,000 | 0.0900 | **0.1420** | 0.2268 | **28.8749** | 50 | 28 | 19 | 16 | 5 | 3 | 0 |
| 相对计划时刻的迟到（ms） | 30,000 | 1.0234 | 1.0450 | 1.0863 | 86.2115 | 27,135 | 23,586 | 143 | 105 | 82 | 43 | 0 |

Handler 的均值 0.1024 ms、总耗时 3,073 ms（600 s 中的约 0.5%）；p999 未单独计算，但从 >1 ms 仅 28 次可以看出主体分布远在 1 ms 以下。迟到主体约 1 ms（含 20 ms 定时器的唤醒与调度），最大 86.21 ms，且 `>8 ms` 的 82 次迟到与 `>4 ms` 的 105 次大部分是宿主调度停顿：例如 tick 1143 至 1145 的迟到为 63.3/44.8/25.1 ms，而对应 handler 仅 1.07/0.10/0.06 ms；tick 25763 至 25767 的迟到为 73.0/86.2/66.3/46.5/26.7 ms，而 handler 仅 0.075/0.056/0.055/0.084/0.086 ms。

**慢 tick 归因（117 个 tick 的 handler 或迟到至少 4 ms）**：

- Handler >8 ms 的 5 个样本：tick 12425（248.50 s，**28.8749 ms**）、16563（331.26 s，23.7960 ms）、26762（535.24 s，20.2983 ms）、14407（288.14 s，10.7048 ms）、16565（331.30 s，8.3119 ms）。这 5 个样本的 `gc_cycles_before` 与 `gc_cycles_after` 相等；最大 handler 样本之后隔一个 tick 出现 GC 周期完成（247→248）。
- 运行时 `/gc/pauses:seconds` 直方图共 1,200 次 GC 停顿：1,198 次低于 0.786 ms，1 次在 0.786 至 0.918 ms，1 次在 **25.166 至 29.360 ms**（与最大 handler 样本同量级）；`/sched/pauses/stopping/gc:seconds` 最大非零桶上界 0.393216 ms。`/sched/latencies:seconds` 最大非零桶上界 1.049 ms（仅 1 次），说明 Go 调度器可运行等待分布里没有几十毫秒的长队，长墙钟均值更符合 OS 级抢占/休眠唤醒而非 Go 运行时就绪排队。
- 因此不能把 28.87 ms 的单个 handler 墙钟样本当成稳定处理开销，也不能忽略它：它是真实墙钟堵塞（对同线程而言），但 30,000 个样本中只有 3 个超过 16 ms，且探针循环运行在共享宿主上（run1 完成后观察到 load average 9.89，run2 结束后观察到 13.94，8 核）。探针不记录 OS 调度事件，无法证明每个离群值都只是宿主抢占。

**对 G9 的边界**：本探针给出 `Feed` p95 0.142 ms、p99 0.227 ms、最大墙钟 28.87 ms；最大墙钟不满足“<16 ms”的严格上限，且这里的“处理线程”不是真实 Viva 窗口线程，也没有 UI 心跳/帧间隔。因此 G9 的“窗口线程单次阻塞 <16 ms”仍【未认证】，不能写成通过；本探针只建立了输入路径的吞吐与分布基线。

### 内存

周期采样（每 5 s，只读 `runtime.MemStats`，不强制 GC）共 120 个样本：`HeapAlloc` 最小 1,494,544 B、最大 **3,831,712 B（3.65 MiB）**、末值 1,870,360 B；`NumGC` 末值 598；`TotalAlloc` 末值 1,451,850,352 B（约 1.45 GB，600 s 内约 2.4 MB/s 分配）；goroutine 最多 2。

结束强制 GC 后：`HeapAlloc` **1,480,344 B**、`HeapInuse` 2,678,784 B、`HeapObjects` 5,983、`TotalAlloc` 1,451,894,944 B、`NumGC` 600、goroutine 1；`footprint` **12,649,144 B（12.06 MiB）**，`phys_footprint_peak` 同值，`ps` RSS 14,286,848 B（13.62 MiB）。600 秒内 GC 约 1 次/秒，堆按当前 5000 帧环与批次缓冲有界，未观察持续增长。

### 第一次 10 分钟运行（run1，带进程采样子进程）

run1 在加入 exceedance 统计前完成，运行期每 5 s 通过 `ps`、每 30 s 通过 `footprint` 采样进程指标（这些子进程现在已从 run2 定时采样中移除，结束时仍用同一 `SampleMemory` 取 footprint/RSS）。其 600 s / 600 MiB / 帧数 / 守恒结果与 run2 相同：实际 600.004 s、0.999993 MiB/s、7,864,321 帧、策略外丢字节 0、守恒校验 true。处理耗时 p50 0.0981 ms、p95 0.2895 ms、p99 0.7392 ms、最大 **78.3414 ms**；迟到最大 72.8557 ms；结束 `HeapAlloc` 1,464,624 B、`footprint` 11,829,800 B、RSS 13,107,200 B。run1 未记录各阈值超出次数、慢 tick 与运行时直方图，不能从该 JSON 得出 >16 ms 的出现次数。其原始证据保留在 [input-1mib-10m-run1-with-process-sampling.json](artifacts/m0-load-probe/input-1mib-10m-run1-with-process-sampling.json) 与 [stderr 日志](artifacts/m0-load-probe/input-1mib-10m-run1.stderr.log)；正式引用的 run2 数字以 `input-1mib-10m.json` 为准。

## 复现与验证

```sh
cd native
KART_ARTIFACT_DIR="$PWD/../docs/m0/artifacts/m0-load-probe" ./scripts/m0-load-probe.sh

# 单独运行
go build -o build/probe-load ./cmd/probe-load
./build/probe-load messages -out /tmp/messages.json
./build/probe-load combined -out /tmp/combined.json
./build/probe-load page -frames 60 -scroll-steps 240 -out /tmp/page.json
./build/probe-load input -duration 10m -interval 20ms -rate 1048576 -out /tmp/input.json

# 验证
go test ./... -count=1
go test -race ./internal/m0probe ./internal/m0probeui -count=1
go vet ./...
go tool viva vet ./...
KART_ARTIFACT_DIR="$PWD/../docs/m0/artifacts/m0-load-probe" go test -tags vivahead ./internal/m0probeui -run TestHeadlessCombinedPageScreenshot -count=1
```

完成前执行 `git merge go-viva-integration`，集成尖端仍为 `52a814b`，结果 `Already up to date`；随后在 `native/` 重跑以下命令并归档。本工作树（`go-viva-perf`，探针代码 @ `3d0304d`，加本文件与证据改动）实测：

| 命令 | 结果 | 证据 |
| --- | --- | --- |
| `go test ./... -count=1` | 全部包通过（`e2e` 12.619 s；`internal/m0probe` 0.452 s；`internal/m0probeui` 0.936 s；其余既有包通过） | [verify-go-test.log](artifacts/m0-load-probe/verify-go-test.log) |
| `go test -race ./internal/m0probe ./internal/m0probeui -count=1` | 通过，无 race 报告 | [verify-race.log](artifacts/m0-load-probe/verify-race.log) |
| `go vet ./...` | 退出 0，无输出 | [verify-go-vet.log](artifacts/m0-load-probe/verify-go-vet.log) |
| `go tool viva vet ./...` | 退出 0，无输出 | [verify-viva-vet.log](artifacts/m0-load-probe/verify-viva-vet.log) |
| `KART_ARTIFACT_DIR=... go test -tags vivahead ./internal/m0probeui -run TestHeadlessCombinedPageScreenshot -count=1 -v` | PASS，重新生成 [m0probe-page-top.png](artifacts/m0-load-probe/m0probe-page-top.png) 与 [m0probe-page-row-2500.png](artifacts/m0-load-probe/m0probe-page-row-2500.png) | [verify-vivahead.log](artifacts/m0-load-probe/verify-vivahead.log) |

探针脚本 `KART_ARTIFACT_DIR="$PWD/../docs/m0/artifacts/m0-load-probe" ./scripts/m0-load-probe.sh` 于 2026-12-31 20:36 至 20:46 本机时间完整执行（含真实时间 10m 输入），退出 0；环境与探针二进制 SHA-256（`19f37df6…`）记录在 [environment.txt](artifacts/m0-load-probe/environment.txt)。宿主负载观测见 [host-load-observed.txt](artifacts/m0-load-probe/host-load-observed.txt)。

## 未测、限制与不得外推的结论

- **不是最终门禁**：消息存储、输入路径和探针页都是 M0 测量脚手架，不是 P0 会话运行时或产品视图。G6 的最终冻结值、G9 的 10 分钟串口流、G10 的真实窗口交互仍需 P0 集成后的真实窗口/会话测量；不得把本页数字写成发布通过。
- **输入探针边界**：只测“给定批次字节 -> 换行分帧 -> 5000 帧环形消息环”的同步处理路径；不包含串口驱动/PTY 读取、Viva 窗口线程、波形解析与终端写入、录制落盘或 UI 心跳。`handler_block_approximation` 是 Feed 的墙钟耗时分布，不是窗口线程阻塞；`feed_lateness` 包含休眠唤醒与 OS 调度，不是应用工作耗时。策略丢弃是设计内的环满淘汰（保留最新 5000 帧）；探针不声称“0 丢弃”，只声称策略外丢字节 0、字节守恒成立。真实应用如何分发给消息/波形/终端多个有界消费者属于 P0 运行时范围。
- **终端负载数量**：ticket 03 的 5010 行测试运行在先前已有输出/更新的内核上（scrollback 已非空），故读到 `ScrollbackLen=5000`；本探针使用全新 98×34 内核，5010 行只能得到 4977 行 scrollback，故喂入 5040 行使 5000 行上限饱和，负载为 5000 行容量（多出的 40 行被 scrollback 上限淘汰）。
- **组合页绘制是探针实现**：消息虚拟列表与终端单元格绘制是 `m0probeui` 自己的 Canvas 代码，未复用生产 `TerminalView`；波形复用 `internal/waveform` 的 `Buffer` 与 `Envelope`。帧时间是 CPU 侧 `app.Driver` 预证据，没有真实窗口、GPU/60 Hz 节奏或真实鼠标设备输入。
- **未测项**：8 小时浸泡（G11）与多会话反复连接/断开/录制/下发；真实窗口 5000 消息滚动/搜索/视图切换的鼠标/键盘交互与真实帧间隔；搜索命中高亮与结果导航的绘制；HEX/ASCII 视图切换的整页帧时间；真实 CH340/PTY 在 1 MiB/s 的硬件可达性；Windows/Linux 及 macOS 12；旧 JS/Vue 实现的同负载基线对比；多次独立进程的 footprint 中位数与置信区间。
- **共享宿主**：测量期间另有 GUI 验证代理并行占用桌面与 CPU（run1 时 load average 最高约 9.89，8 核）；run2 的调度迟到分布与 slow ticks 见上，不要把迟到最大值当作应用阻塞值，也不要把本机数字外推到空闲或其它平台。
