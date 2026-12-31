# G9 真实窗口线程探针：1 MiB/s × 10 分钟

- 日期：2026-12-31（亚洲/上海）
- 分支：`go-viva-g9`，从 `go-viva-integration` @ `29c252c70744186b683f71530b9f727600109246` 建立
- 环境：Mac14,3（Apple M2，arm64）、macOS 27.3.1（26C91）、Go 1.27.5 darwin/arm64、Viva v0.7.3、8 GiB 内存；测量期间宿主同时运行其它代理（共享负载）
- 性质：**测量脚手架与口径记录，不是 P0 产品功能；本文件不改 `go-no-go.md`、旧 JS/Vue、`.scratch/` 或 ticket 文件。** G9 的最终判定由后续复判完成
- 状态标记：【已验证】本机真实编译/运行并取得记录；【无头】`app.Driver` CPU 侧，仅验证管线与字节守恒，**不能认证窗口线程**；【待解锁/未测】桌面锁屏导致真实窗口未运行；【未认证】未在对应条件执行

## 结论摘要

| 项目 | 状态 | 说明 |
| --- | --- | --- |
| 真实窗口线程探针 harness | **已实现**【已验证（编译/无头）】 | `internal/m0window` + `cmd/probe-window-load` + `scripts/g9-window-probe.sh`；真实 Viva 窗口下 60 Hz 自调度心跳、后台 1 MiB/s 喂入、自动退出写结果 |
| 真实窗口 10 分钟运行 | **未运行（待解锁）** | 2026-12-31 23:30、23:48、23:49 三次查询 `CGSSessionScreenIsLocked=Yes`；按任务约定不启动真实窗口、不填造数据；`locked-refusal.txt` 记录脚本拒绝（exit 3，未开窗） |
| 1 MiB/s × 20 秒无头验证 | **已运行**【无头】 | 实际 20.000 s、喂入 20,971,520 B（20.00 MiB）、0.99998 MiB/s、262,145 帧；策略外丢失 **0 B**、守恒 true；**不是 G9 认证** |
| 无头窗口线程心跳/页绘制 | **已运行**【无头】 | 1200 个心跳样本；页内 paint p95 0.035 ms、max 0.147 ms；VIVA_TRACE `paint+publish` p95 2.804 ms、max 6.441 ms；无头 `window_thread_block.max_ms=6.441`（**不可认证**，因无真实窗口/呈现） |
| 真实窗口线程“单次阻塞 <16 ms” | **未认证** | 需要在已解锁桌面运行 `./scripts/g9-window-probe.sh`；结果写入 `assessment.g9_pass` |
| 无策略外字节丢失（真实 10 分钟） | **未测** | 无头 20 s 已验证守恒与策略计数；真实 10 分钟待解锁运行 |
| 内存/CPU（真实窗口） | **未测** | 无头 20 s 记录见下；真实窗口含 Metal/呈现，数值将与无头不同 |

**一句话：** 探针、口径、无头验证与一键脚本已就绪；**真实窗口 10 分钟仍未运行（锁屏）**，因此 G9 的“窗口线程单次阻塞 <16 ms”和“1 MiB/s 真实窗口 10 分钟”仍【未认证/待解锁】，不能写成通过。

## 窗口线程阻塞的口径

### 测量对象

真实窗口模式（`-headless=false`）使用 Viva `app.RunApplication` 打开一个真实 Viva v0.7.3 窗口（1280×800，标题 `KART G9 窗口线程探针`），页面每次 paint 时：

1. 从输入环（`m0probe.InputPath`，容量 5000 帧的 `m0probe.Store`）取最新至多 64 条消息的浅拷贝；在 `p.mu` 下读取字节计数并在页面绘制时格式化（消息列表只绘制可见约 30 行）。
2. 绘制常驻 `waveform.Buffer`（200k×3 通道）的 5000 点窗口包络，以及 `terminal.Kernel`（98×34、5000 行 scrollback）的可见行快照。
3. 记录一次**窗口线程心跳**并调用 `vui.Canvas().RequestFrameIn(16.666 ms)` 请求下一帧。

喂入在**独立 goroutine**（不是窗口线程）：每 20 ms 生成计划字节（1 MiB/s 对应每批约 20,971.5 B，按计划时刻累计取整，总计 600 MiB），调用 `m0probe.InputPath.Feed`（换行分帧 + 入 5000 帧消息环 + 策略丢弃计数），并每批向波形追加 32 个样本、向终端写入 1 条带色中文/emoji 状态行作为常驻负载更新。窗口线程与喂入 goroutine 通过输入环的短临界区（`sync.Mutex`）共享计数/消息；波形与终端各自有锁。

### 心跳延迟（主证据之一）

- Viva 的帧定时器（`app/frame_timer.go`）从**帧开始时刻**（`frames.last`）计算下一次 `RequestFrameIn` 的到期时刻；本探针每次页面 paint 时以 `target = 16.666 ms` 请求下一帧，所以计划到期时刻 = 上一次 paint 开始时刻 + `target`。
- 对窗口线程上相邻两次 `Page()` 开始时刻 `t[i-1]`、`t[i]`：
  - `interval_i = t[i] - t[i-1]`
  - `lateness_i = max(0, interval_i - target)`
- **空闲等待被排除**：到期时刻由上一次 paint 开始时刻推导，不是“这次实际结束后再等 16 ms”。如果窗口线程空闲而只是等 V-Sync，下一次到期仍按计划触发，不会把整个 16.6 ms 的空闲计成阻塞；如果窗口线程在应到达的时刻被应用工作、GC STW、OS 调度或锁等待占用，paint 开始就会晚于到期，`lateness` 才增长。
- 心跳同时记录 `Page()` 自身墙钟耗时 `page_ms`（其中等待共享状态锁的时间单独记为 `lock_wait_ms`），作为窗口线程在应用页内的占用量参考。

### 帧工作（主证据之二，来自 `VIVA_TRACE=1`）

- 探针通过 `-trace-file` 以管道 tee 捕获 Viva 内置 `VIVA_TRACE=1` 输出；解析每帧：
  - `paint`：窗口线程上的页面声明/布局/Canvas 录制，**包含事件 pass 与重试 pass 的累计**（Viva `frametrace` 的定义）。
  - `publish`：窗口线程上把绘制结果对账、生成并交给平台的耗时。
  - `present`：交给平台到呈现完成（含显示路径等待），**不作为窗口线程阻塞**，仅作显示节奏上下文。
  - `present-interval`：相邻非空帧的呈现间隔，受 V-Sync、空闲间隔、输入注入节奏影响，**不是本探针的阻塞指标**。
- 每帧窗口线程工作量 `frame_work = paint + publish`（与 [waveform-first-frame-fix.md](waveform-first-frame-fix.md) 的 `paint+publish` 应用侧帧成本口径一致；那里明确 `present-interval` 不能当帧时间门禁）。

### 冻结的判定式

```text
window_thread_block.max_ms =
    max(heartbeat.lateness.max_ms, heartbeat.page.max_ms, trace.frame_work.max_ms)

window_thread_block.under_16ms = max_ms < 16.0
```

- **只有真实窗口 + VIVA_TRACE 帧存在 + 心跳样本 >0** 时 `certifiable=true`；缺 trace（例如未设 `VIVA_TRACE=1`）时 `certifiable=false`，`assessment.window_thread_block_under_16ms` 与 `g9_pass` 均为 false，并在 `reasons` 说明。
- `assessment.g9_pass` 还要求：`real_window=true`、无策略外丢失（守恒 true 且 `unexpected_lost_bytes=0`）、请求时长 ≥10 min、实际时长 ≥599.9 s 且实际喂入 ≥600 MiB。**无头模式永远不通过该判定**。
- **局限与不可混淆项**：
  1. 心跳 `lateness` 相对 60 Hz 目标；若显示器刷新率低于 60 Hz，正常呈现节奏本身会让 `interval` 系统性大于 16.666 ms，表现为每帧少量 `lateness`。本机刷新率 60 Hz；trace 同时给出 `present_interval` 中位供判别。若显示节奏显著低于 60 Hz，应以 `trace.paint+publish`（应用侧窗口线程工作）为主要证据，并把 `lateness` 视为含显示节奏。
  2. 若窗口被锁屏/最小化/完全遮挡，Viva 会跳过绘制（`skip hidden`），心跳样本会缺失或间隔巨大；所以脚本在锁屏时拒绝运行，真实测量必须在已解锁且前台/可见的桌面进行。
  3. `VIVA_TRACE=1` 每帧向 stderr 写一行并由窗口线程执行，是测量配置的一部分，带来额外开销；数值不能与关闭 trace 的运行直接等同。
  4. 心跳记录的是页面 `Page()` 开始到结束；Viva 在 Page 之外的其他窗口线程开销（事件处理、publish）由 trace 的 `paint`（事件 pass 计入 paint）与 `publish` 覆盖。若某帧没有 trace 行（被跳过/未呈现），`certifiable` 会因缺少帧而失败或由低频覆盖检查暴露。
  5. 这是 M0 测量脚手架（`m0probe.InputPath` + 常驻波形/终端数据面），不是 P0 集成应用，也不是真实串口/PTY 设备；输入是虚拟的 1 MiB/s 字节流。
  6. 帧的 `present` 不固定为零；macOS 的呈现由 Metal 完成，`present` 的等待不代表窗口线程被应用阻塞；本探针只把它列为诊断。

## Harness 组成

| 路径 | 内容 |
| --- | --- |
| [native/internal/m0window/heartbeat.go](../../native/internal/m0window/heartbeat.go) | `Heartbeat` 记录器（`Begin/End`、`Samples`）与 `SummarizeHeartbeat`：窗口内样本的 `interval`/`lateness`/`page`/`lock_wait` 分布、max、超限计数（4/8/16/100 ms 分桶） |
| [native/internal/m0window/trace.go](../../native/internal/m0window/trace.go) | `ParseTrace`：解析 `VIVA_TRACE=1` 的 open/close/event/frame 行，汇总 paint/publish/present/present-interval 与 `frame_work=paint+publish` |
| [native/internal/m0window/probe.go](../../native/internal/m0window/probe.go) | `Probe` 数据面与页面：输入环（5000 帧）、常驻 200k×3 波形、5000 行终端；消息只绘制可见行；`RequestFrameIn` 心跳；字节守恒快照 |
| [native/cmd/probe-window-load/main.go](../../native/cmd/probe-window-load/main.go)、[feed.go](../../native/cmd/probe-window-load/feed.go)、[real.go](../../native/cmd/probe-window-load/real.go)、[headless.go](../../native/cmd/probe-window-load/headless.go)、[env.go](../../native/cmd/probe-window-load/env.go) | 真实窗口/无头入口、1 MiB/s 计划喂入、采样、结果 JSON 与保守判定、自动退出 |
| [native/scripts/g9-window-probe.sh](../../native/scripts/g9-window-probe.sh) | 一键脚本：锁屏检查（拒绝 + exit 3）、构建、`VIVA_TRACE=1` 运行、环境记录 |
| [native/internal/m0window/heartbeat_test.go](../../native/internal/m0window/heartbeat_test.go)、[trace_test.go](../../native/internal/m0window/trace_test.go)、[probe_test.go](../../native/internal/m0window/probe_test.go) | TDD 单测：lateness 只计超出目标的部分、窗口过滤、页耗时/锁等待、trace 解析、守恒、无头驱动绘制、并发喂入+绘制无竞态 |

### 字节守恒口径

沿用 `m0probe.InputPath`（见 [m0-probe 文档](m0-load-probe.md)）：

```text
fed = framed + overlong_drop + pending
framed = retained + evicted
policy_dropped = evicted + overlong_drop
unexpected_lost = fed - framed - overlong_drop - pending   // 必须为 0
```

- 环满逐出（`evicted`）是**声明的策略丢弃**（只保留最新 5000 帧）；超长（>64 KiB 无换行）是声明的超长策略丢弃；两者都计数。
- 策略外丢字节 = `unexpected_lost_bytes`，必须为 0；`conservation_ok` 同时检查上述两个等式。
- 波形（每批 32 样本）与终端（每批 1 行）更新是常驻负载的额外工作量，不参与输入字节守恒；它们不改变输入流字节。
- 按 20 ms 批、1 MiB/s、10 分钟：计划 30,000 批 / 629,145,600 B / 约 7,864,321 帧（与 `m0-load-probe` 的同一 `LineStream` 生成器一致）；预期约 99.9% 字节按“环满逐出”策略丢弃，`pending` 最多 1 个未完整帧。

### 自动退出与结果

- 真实模式：`runFeed` 在后台 goroutine 等待 `probe.Ready()`（首次 paint）→ `-settle` 稳定期 → 按计划喂入 `-duration` → 停止采样、取守恒快照、GC 后内存采样 → 发送结果给主 goroutine 并调用 `application.Quit()`；`RunApplication` 在窗口关闭后返回，主程序写 JSON 并退出。无需人工关窗。
- 结果 JSON（`-out`）顶层字段：`configuration`、`feed`（时长/吞吐/守恒/喂入处理器耗时/迟到/慢 tick）、`conservation`、`heartbeat`、`trace`、`window_thread_block`、`runtime`（baseline/end/periodic 样本、平均 CPU、GC 后内存）、`assessment`（`g9_pass` 及各分项/原因）、`notes`。
- `-trace-file` 为空或环境未设 `VIVA_TRACE=1` 时，`window_thread_block.certifiable=false`、`assessment.g9_pass=false`；真实测量脚本始终设置 `VIVA_TRACE=1` 并传 `-trace-file`。
- 退出码：测量完成且守恒通过为 0（即使 `g9_pass=false`，Result 中给出原因）；守恒失败或探针错误为非 0；锁屏拒绝为 3。

## 无头 20 秒验证结果（只验证管线与采样，不是 G9 认证）

命令：

```sh
cd native
G9_ARTIFACT_DIR="$PWD/../docs/m0/artifacts/g9" G9_DURATION=20s ./scripts/g9-window-probe.sh headless
```

产物：[headless-20s.json](artifacts/g9/headless-20s.json)、[headless-20s-trace.log](artifacts/g9/headless-20s-trace.log)、[environment.txt](artifacts/g9/environment.txt)。环境：macOS 27.3.1 arm64，Go 1.27.5，`go build` 产物 SHA-256 见 `environment.txt`。

| 项目 | 实测 |
| --- | ---: |
| 模式 | `headless_cpu`（`app.Driver`，无真实窗口/无 GPU 呈现；`VIVA_TRACE=1`） |
| 请求 / 计划 / 实际时长 | 20 s / 20 s / **20.000431 s** |
| 计划 / 实喂字节 | 20,971,520 B / **20,971,520 B（20.00 MiB）** |
| 实际吞吐 | **0.999978 MiB/s**（1,048,553.39 B/s） |
| 完整帧 / 帧率 | 262,145 帧 / 13,106.97 帧/s |
| 分帧字节 / pending / overlong | 20,971,520 B / 0 B / 0 B |
| 保留（5000 帧环） | 5000 帧 / 399,920 B |
| 环满逐出（声明的策略丢弃） | 257,145 帧 / 20,571,600 B |
| **策略外丢失 / 守恒** | **0 B / `conservation_ok=true`** |
| 无头窗口线程 `window_thread_block.max_ms` | **6.441 ms**（`heartbeat_lateness=5.622`, `page=0.147`, `trace frame_work=6.441`；`certifiable=true` 仅指 trace 存在，最终 `g9_pass=false` 因 `headless_cpu` 且时长不足） |

心跳与页内时间（20 s 窗口，窗口线程为无头驱动调用线程）：

| 指标（ms） | trials | p50 | p95 | p99 | max |
| --- | ---: | ---: | ---: | ---: | ---: |
| 心跳间隔 `interval` | 1199 | 16.663 | 18.132 | 18.595 | 22.289 |
| 心跳迟到 `lateness` | 1199 | 0 | 1.466 | 1.929 | **5.622** |
| 页内 `page_ms` | 1200 | 0.0127 | 0.035 | 0.072 | **0.147** |
| 锁等待 `lock_wait_ms` | 1200 | 0.0012 | 0.0028 | 0.0044 | 0.106 |
| `VIVA_TRACE paint` | 1272 | 0.273 | 1.512 | 2.132 | 3.896 |
| `VIVA_TRACE publish` | 1272 | 0.130 | 1.476 | 1.830 | 3.772 |
| `VIVA_TRACE frame_work`（paint+publish） | 1272 | 0.399 | 2.804 | 3.378 | **6.441** |

- 超限计数：`lateness_over_4ms=1`（即最大 5.622 ms 那次）；`page_over_4ms=0`；无 >16 ms 的 lateness/page/frame work（无头）。`interval_over_16ms=594` 只是 60 Hz 调度/睡眠的正常相位，不作为阻塞；这正是为什么不用 `interval` 原值而用超出目标的 `lateness` 与 trace 工作。
- VIVA_TRACE `present` 在无头驱动不报告（`missing_present=1272`、`present` trials=0），因为 `app.Driver` 没有真实呈现路径；真实窗口的 trace 应含 `present`（用于显示节奏上下文，不进入阻塞判定）。

喂入侧诊断（后台 goroutine，不是窗口线程）：

| 指标（ms） | trials | p50 | p95 | p99 | max |
| --- | ---: | ---: | ---: | ---: | ---: |
| `Feed` 处理耗时（InputPath+波形+终端更新） | 1000 | 0.133 | 0.285 | 0.440 | **1.328** |
| 相对计划时刻迟到 | 1000 | 1.389 | 2.071 | 2.155 | 3.783 |

内存/CPU（无头 20 s；**不是真实窗口数值**）：

| 项目 | 实测 |
| --- | ---: |
| 基线 `footprint` / peak | 63,931,112 B（60.97 MiB）/ 同值 |
| 运行结束 `footprint` / peak | 73,302,760 B（69.91 MiB）/ 84,230,888 B（80.33 MiB） |
| 基线 / 最大 / 末次 `ps` RSS | 72,089,600 B / 88,768,512 B / 86,589,440 B |
| 平均进程 CPU（`ps cputime` 差 / 实际时长） | **7.10%**（0.21 s → 1.63 s / 20.000 s） |
| GC 后 `HeapAlloc`（结束强制 GC） | 33,192,424 B（31.65 MiB）；`TotalAlloc` 507,914,504 B；`NumGC` 22 |
| 周期样本（5 s 间隔，4 个） | `HeapAlloc` 最小 47,778,080 / 最大 61,403,512 B；goroutine 最大 5 |

无头验证还覆盖了单测：`go test ./internal/m0window`（含 `-race`）通过；`go test ./...` 全部包通过（见下“验证命令”）。

## 真实窗口 10 分钟运行：**待解锁**

### 锁屏证据

| 时间（CST） | 查询 | 结果 |
| --- | --- | --- |
| 2026-12-31 23:30 | `ioreg -n Root -d1` → `CGSSessionScreenIsLocked` | `Yes` |
| 2026-12-31 23:48:57 | 同上 | `Yes` |
| 2026-12-31 23:49:30 | `G9_ARTIFACT_DIR=docs/m0/artifacts/g9 ./scripts/g9-window-probe.sh` | 拒绝：`lock state is '"CGSSessionScreenIsLocked"=Yes'`，exit 3，**未打开窗口**；见 [locked-refusal.txt](artifacts/g9/locked-refusal.txt)、[environment-real-refusal.txt](artifacts/g9/environment-real-refusal.txt) |

按任务约定，锁屏时**不启动真实窗口、不做真实测量**；因此本文件没有任何真实窗口心跳、真实 Metal 呈现、真实 `present` 或真实 10 分钟数值。不得把无头 20 s 数字当作窗口线程认证。

### 解锁后一键运行

```sh
cd /Volumes/hiksemi/zcode-work/kart/.agents/worktrees/go-viva/.agents/worktrees/go-viva-g9/native
./scripts/g9-window-probe.sh
```

脚本会：

1. 记录日期、锁状态、系统/Go 版本与二进制 SHA-256 到 `../docs/m0/artifacts/g9/environment.txt`；
2. 若 `CGSSessionScreenIsLocked` 不为 `No`，打印原因并以 exit 3 退出（不打开窗口）；
3. `go build -o build/probe-window-load ./cmd/probe-window-load`；
4. `VIVA_TRACE=1 ./build/probe-window-load -duration 10m -settle 2s -out ../docs/m0/artifacts/g9/result.json -trace-file ../docs/m0/artifacts/g9/trace.log`；
5. 窗口在 10 分钟喂入结束后自动 `Quit` 并退出；结果在 `result.json`，原始 trace 在 `trace.log`。

解锁后可先做短时真实窗口冒烟（仍要求解锁），确认心跳与 trace 正常：

```sh
G9_DURATION=15s ./scripts/g9-window-probe.sh
# 结果写到 ../docs/m0/artifacts/g9/result.json（会覆盖 10 分钟结果，可先设置 G9_ARTIFACT_DIR 到单独目录）
G9_ARTIFACT_DIR=/tmp/g9-short G9_DURATION=15s ./scripts/g9-window-probe.sh
```

完整 10 分钟运行检查 `result.json`：

- `configuration.mode == "real_window"`、`assessment.real_window == true`
- `heartbeat.samples > 0`（约 36,000 个 60 Hz 样本；若样本远少或为 0，窗口被隐藏/遮挡/锁屏）
- `trace.available == true`、`trace.frames > 0`、`trace.missing_present` 接近 0（真实窗口应报告呈现）
- `window_thread_block.certifiable == true`、`max_ms < 16`、`under_16ms == true`
- `conservation.conservation_ok == true`、`unexpected_lost_bytes == 0`
- `assessment.g9_pass` 为 `true` 才算 G9 窗口线程与 10 分钟输入通过；否则 `assessment.reasons` 给出具体失败项

说明：脚本不阻止显示休眠/锁屏在运行中发生，也未调用系统“保持显示唤醒”（Viva `PreventSleep` 只防系统空闲睡眠，不保持屏幕）；运行前请保持桌面解锁并避免运行中锁屏；若心跳样本覆盖率不足或出现巨大 interval，结果会失败并在 reasons 中体现。不要在有他人在用的桌面上强制启动；本次任务未改系统安全/锁屏设置。

### 真实运行的预期数据规模（先验，不是实测）

按同一 `m0probe.LineStream` 与 `InputPath` 的 10 分钟计划：30,000 批、629,145,600 B（600 MiB）、约 7,864,321 帧；保留最新 5000 帧（约 400 KB），其余约 599.6 MiB 按“环满逐出”声明丢弃；策略外丢失应为 0；`pending` 为 0 或 1 个未完帧的余量；`actual_seconds` 约 600.00 s。真实窗口的 `trace.paint+publish`、`present`、内存/CPU 数值必须在解锁后实测取得，**本文件不预填**。

## 验证命令与当前结果

在 `native/` 执行（工作树 `go-viva-g9`）：

| 命令 | 结果 |
| --- | --- |
| `go test ./... -count=1` | 全部包通过（包括新增 `internal/m0window`；`cmd/probe-window-load` 无测试、编译通过） |
| `go test -race ./internal/m0window -count=1` | 通过，无 race 报告 |
| `go vet ./...` | 退出 0、无输出 |
| `go tool viva vet ./...` | 退出 0、无输出 |
| `G9_ARTIFACT_DIR=... G9_DURATION=20s ./scripts/g9-window-probe.sh headless` | exit 0；产物见上 |
| `./scripts/g9-window-probe.sh`（锁屏） | exit 3，拒绝且未开窗；见 `locked-refusal.txt` |

最终验证日志归档在 `docs/m0/artifacts/g9/`（`go-test.log`、`go-test-race-m0window.log`、`go-vet.log`、`viva-vet.log`）。本工作树未修改 `cmd/kart`、既有原型或测试；只在 `internal/m0window`、`cmd/probe-window-load`、`scripts/g9-window-probe.sh`、本文档与 `artifacts/g9/` 新增内容。

## 未认证/待办清单

1. **解锁 macOS 桌面后运行 `./scripts/g9-window-probe.sh` 的完整 10 分钟**，取得 `result.json` 与 `trace.log`，确认 `assessment.g9_pass`；若失败，按 `reasons` 与慢帧/trace 排查（例如 GC STW、共享宿主调度、锁竞争、显示节奏）。
2. 真实窗口的 `paint`/`publish`/`present`/`present-interval` 分布与无头数值可能显著不同；真实 Metal 呈现成本、GPU 上传、窗口遮挡/退后台行为本文件未测。
3. 本探针是虚拟 1 MiB/s 输入，不是 CH340/真机串口；真机 1 MiB/s 能力与电气仍是独立缺口（见 `go-no-go.md`）。
4. Windows/Linux 真实窗口路径未认证（真实运行脚本当前仅 macOS；`-headless` 可在其他平台做 CPU 冒烟，但不构成 G9 认证）。
5. 运行中锁屏/显示睡眠/窗口被完全遮挡会使 Viva 跳过绘制；需保持解锁可见桌面并确认心跳样本覆盖。

## 证据索引（`docs/m0/artifacts/g9/`）

| 文件 | 内容 |
| --- | --- |
| [headless-20s.json](artifacts/g9/headless-20s.json) | 20 s 无头完整结果（时长/吞吐/守恒/heartbeat/trace/内存/CPU/assessment） |
| [headless-20s-trace.log](artifacts/g9/headless-20s-trace.log) | 20 s 无头 `VIVA_TRACE=1` 原始逐帧 trace（供 `ParseTrace` 重算） |
| [environment.txt](artifacts/g9/environment.txt) | 无头运行日期、锁状态、系统/Go 版本、二进制 SHA-256 |
| [locked-refusal.txt](artifacts/g9/locked-refusal.txt) | 真实模式在锁屏时的拒绝输出（exit 3，未开窗） |
| [environment-real-refusal.txt](artifacts/g9/environment-real-refusal.txt) | 该次真实模式尝试的环境记录（锁 `Yes`） |
| `go-test.log`、`go-test-race-m0window.log`、`go-vet.log`、`viva-vet.log` | 最终验证命令原始输出（提交前生成） |
