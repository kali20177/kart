# M0 G11 8 小时浸泡：探针、后台运行与进行中记录

- 记录时间：2026-12-31 23:17 CST（Asia/Shanghai）
- 状态：**进行中——8 小时尚未跑完，G11 未完成、未通过、未认证。** 截至本记录完成时后台进程只运行了约 5 分钟（6 个样本：baseline + 5 个每 60 s 周期样本）；本文件给出初始样本、初步观察和收尾方法，不把未完成的运行写成通过。
- 被测代码/工具：分支 `go-viva-soak`，起自集成分支 `go-viva-integration` @ `2abec84`；探针与脚本提交 `e025b4a`（`feat(m0probe): add 8h soak harness and offline summary`）；本文件与 `artifacts/soak-8h/` 为后续 docs 提交。未修改 `go-no-go.md`、旧 JS/Vue、`.scratch/` 或 ticket 文件。
- 环境：Apple M2（Mac14,3 级 arm64，hostname `kali-mufasadeMac-mini.local`）、macOS 27.3.1（26C91）、Go 1.27.5 darwin/arm64、8 核、8 GiB 内存；实测环境输出见 [artifacts/soak-8h/environment.txt](artifacts/soak-8h/environment.txt)。宿主同时有其他代理/进程活动，属共享负载。探针二进制 SHA-256 以 `environment.txt` 为准（`bc179a16…`）。

> **为什么这不是 G11 通过**：本探针是纯命令行、无 Viva 窗口/真实窗口线程的浸泡 harness，只覆盖“1 MiB/s 输入路径 + 常驻 5000 消息环 + 200k×3 波形环 + 5000 行终端 scrollback”的资源曲线与输入处理延迟。它**不包含**多会话反复连接/断开/录制/下发、真实串口、UI 帧/心跳、停载 60 s 后的 goroutine/FD 回基线检查；即使 8 h 跑完，也只是 G11 的部分证据，不能代替完整协议的认证（见“G11 对照与未覆盖项”）。

## 后台运行信息（当前活跃运行）

| 项目 | 值 |
| --- | --- |
| 启动命令 | `cd native && ./scripts/m0-soak-8h.sh start --dir /tmp/kart-m0-soak-8h --duration 8h --sample-every 60s --heap-profile-every 1h` |
| PID | **11887**（`/tmp/kart-m0-soak-8h/soak.pid`） |
| 输出目录 | **`/tmp/kart-m0-soak-8h/`**（稳定目录，不在工作树内、不随工作树删除） |
| 开始时间 | **2026-12-31T23:10:11.471883+08:00** |
| 预计结束 | **2027-01-01T07:10:11.471883+08:00**（8 h） |
| 采样 | 每 60 s（比 G11 冻结口径“每 5 分钟”更密；5 分钟点包含在其中）；每次强制两次 GC 后读堆，同时取进程 footprint/RSS/FD/CPU |
| 常驻负载 | 输入环保留最新 5000 帧（实时 1 MiB/s 流）；波形 200000 点×3 通道环（`m0probe.LoadWaveform`，每采样追加 1000 点使其持续回绕）；终端 5000 行彩色中文/emoji scrollback（`m0probe.LoadTerminal`） |
| 配方 | 区间 20 ms、1,048,576 B/s、总计划 28,800 s / 30,198,988,800 B（28,800 MiB）、1,440,000 个 tick |
| 程序 | `native/build/probe-load soak`（`m0probe` + `internal/m0soak`；脚本自动构建） |
| 结束方式 | 正常跑完最后 tick 自动收尾；或 `./scripts/m0-soak-8h.sh stop --dir /tmp/kart-m0-soak-8h`（SIGTERM，优雅停止并写 final/profile） |

输出文件（`/tmp/kart-m0-soak-8h/`）：

- `soak-samples.jsonl`：每行一个样本，逐行写入；崩溃/中断后仍可读（截断的尾行会被 summary 计数跳过）。
- `soak-meta.json`：PID、起止计划、配置、常驻负载说明。
- `soak-final.json`：仅在优雅退出时写入（`status: complete` 或 `stopped`；含累计守恒/延迟/直方图/final sample）。
- `heap.pprof` 与每小时 `heap-<时间>.pprof`：pprof 堆 profile（`-heap-profile-every 1h`）。
- `soak.stderr.log` / `soak.stdout.log`：进度与最终统计。
- `soak-summary.json`：`summary` 子命令生成。

> 透明记录：第一次尝试（PID 8334，23:06:21 启动）在约 217 s 时被优雅停止，原因是发现两处 harness 问题——进度日志误用会清零窗口的 snapshot、以及 Go `/cpu/classes/total:cpu-seconds` 在本机给出与 `ps` CPU 时间矛盾的读数（见下“实现与修复”）。其输出被脚本留在 `/tmp/kart-m0-soak-8h.prev-20261231-231010/`，**不属于**上述 8 h 运行，也没有提交。修复后于 23:10:11 重新启动 PID 11887。

## 初始样本（截至 2026-12-31T23:15:11+08:00，seq 1–6；observed 300 s）

以下来自 `/tmp/kart-m0-soak-8h/soak-samples.jsonl` 在 2026-12-31T23:15:31+08:00 的 6 行快照（副本见 [artifacts/soak-8h/initial-samples.jsonl](artifacts/soak-8h/initial-samples.jsonl)、[initial-summary.txt](artifacts/soak-8h/initial-summary.txt)、[initial-summary.json](artifacts/soak-8h/initial-summary.json)）。heap 是两次强制 GC 后的存活值；footprint 为 macOS `phys_footprint`（`footprint --noCategories -f bytes`）；RSS 为 `ps -o rss=`（含共享页，仅对照）；FD 为 `lsof -p PID -F f` 的数字描述符数；CPU 的区间值来自 `ps -o time=` 累计 CPU 时间差的百分比（单核为 100%）。最后一次采样 elapsed=300.0 s，是首次达到 summary 的“稳定基线”定义（首个 elapsed ≥300 s 的样本）的点。

| seq | kind | elapsed s | HeapAlloc B | HeapInuse B | HeapSys B | Footprint B | RSS B | goroutines | open FDs | proc CPU % (interval) | 窗口 feed 调用 |
| ---: | --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| 1 | baseline | 0 | 32,270,672 | 32,964,608 | 41,320,448 | 34,980,536 | 42,713,088 | 3 | 7 | — | 0 |
| 2 | periodic | 60.000 | 32,896,280 | 34,209,792 | 70,615,040 | 67,273,424 | 59,342,848 | 4 | 7 | 1.68 | 2,999 |
| 3 | periodic | 120.000 | 32,847,064 | 34,168,832 | 70,615,040 | 58,704,592 | 67,567,616 | 4 | 7 | 1.80 | 3,000 |
| 4 | periodic | 180.000 | 32,857,120 | 34,160,640 | 70,516,736 | 62,079,720 | 62,193,664 | 4 | 7 | 1.72 | 3,001 |
| 5 | periodic | 240.000 | 32,857,776 | 34,168,832 | 70,516,736 | 41,386,728 | 65,028,096 | 4 | 7 | 1.77 | 3,000 |
| 6 | periodic | 300.000 | 32,859,056 | 34,201,600 | 70,516,736 | 41,698,024 | 65,388,544 | 4 | 7 | 1.73 | 2,999 |

输入、延迟与常驻负载（同一快照）：

| seq（elapsed s） | fed B | frames | evicted B（声明的环策略丢弃） | pending B | store_len / retained B | 波形 dropped / appended | feed p50 / p95 / max ms | 窗口 feed >16 / >100 ms | lateness max ms / >100 ms |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| 1（0 s） | 0 | 0 | 0 | 0 | 0 / 0 | 51,000 / 251,000 | — | — | — |
| 2（60 s） | 62,893,588 | 786,169 | 62,493,424 | 116 | 5,000 / 400,048 | 52,000 / 252,000 | 0.104 / 0.183 / 3.124 | 0 / 0 | 22.438 / 0 |
| 3（120 s） | 125,808,148 | 1,572,603 | 125,408,160 | 4 | 5,000 / 399,984 | 53,000 / 253,000 | 0.115 / 0.188 / 1.660 | 0 / 0 | 23.577 / 0 |
| 4（180 s） | 188,743,680 | 2,359,297 | 188,343,712 | 16 | 5,000 / 399,952 | 54,000 / 254,000 | 0.106 / 0.185 / 4.226 | 0 / 0 | 27.113 / 0 |
| 5（240 s） | 251,658,240 | 3,145,728 | 251,258,144 | 80 | 5,000 / 400,016 | 55,000 / 255,000 | 0.113 / 0.196 / 3.863 | 0 / 0 | 28.629 / 0 |
| 6（300 s） | 314,551,828 | 3,931,898 | 314,151,744 | 68 | 5,000 / 400,016 | 56,000 / 256,000 | 0.108 / 0.188 / 2.047 | 0 / 0 | 16.136 / 0 |

所有 6 个样本 `conservation_ok=true`、`unexpected_lost_bytes=0`、`overlong_drop_bytes=0`、`policy_dropped_bytes` 等于 `evicted_bytes`；终端 scrollback 始终 5,000 行，波形点始终 200,000（dropped 51,000→56,000 随追加递增），输入环始终 5,000 帧（约 400 KB）。300 s 时累计 `num_gc=37`、`total_alloc_bytes=769,944,304`；summary 从最后样本读取的 STW（`/sched/pauses/stopping/gc:seconds`，bucket 上界近似）p50 **0.0015 ms** / p95 **0.0492 ms** / max **0.7864 ms**，GC pause（`/gc/pauses:seconds`）p50 0.0246 / p95 0.3277 / max 1.0486 ms。

### 初步观察（仅前 5 分钟数据，不作通过结论）

- **字节守恒成立**：6 个样本 `conservation_ok=true`、`unexpected_lost_bytes=0`、`overlong_drop_bytes=0`；`fed = framed + pending + overlong`，`framed = retained + evicted`。`evicted_bytes` 是输入环“只保留最新 5000 帧”的声明策略丢弃，不是静默丢失。每 60 s 窗口的 `fed_bytes` 与窗口结束时的 tick 位置相关（例如 300 s 样本 fed 314,551,828 B 比理想 300 MiB 少 4 个 20,971 B 批次——样本恰在整秒边界略早于最后几个 tick 取到）；`soak-final.json` 结束时给出完整 fed/实际时长/吞吐。首 5 分钟的 `retained_bytes` 约 400 KB，`pending_bytes` 仅 4–116 B。
- **常驻负载有界**：波形点恒为 200,000（dropped 每样本 +1,000）、输入环恒为 5,000 帧、终端 scrollback 恒为 5,000 行；FD 恒为 7，goroutine 为 4（baseline 3 + 运行期 1）；每窗口 feed 调用约 3,000 次（偶发 2,999/3,001 来自采样与 tick 的边界竞争）。
- **堆稳定、进程内存先升后落**：GC 后 HeapAlloc 在 32.27 MB（baseline）→ 32.90 MB（60 s）后基本稳定在 32.85–32.86 MB；HeapSys 41.3 MB → 70.6 MB 后不再增长；footprint 35.0 → 67.3（60 s）→ 58.7 → 62.1 → 41.4（240 s）→ 41.7 MB（300 s），RSS 42.7 → 59.3 → 67.6 → 62.2 → 65.0 → 65.4 MB。前 1–4 分钟的 footprint/RSS 波动是 Go 运行时扩堆/回收与进程页统计的早期阶段，**不能据此判定泄漏，也不能判定长期稳定**。按 summary 定义，300 s 样本成为首个“稳定基线”：heap 32,859,056 B、footprint 41,698,024 B、RSS 65,388,544 B；`last_vs_steady_pct` 当前为 0%。仍需 8 h（尤其末 4 h）样本验证无单调增长与末值 ≤ 基线 +10%。
- **处理延迟**：前 5 个窗口 `InputPath.Feed` p95 0.183–0.196 ms、窗口 max 1.66–4.23 ms；窗口调度迟到 max 16.1–28.6 ms（含休眠唤醒/宿主调度）。累计 feed >16 ms=0、>100 ms=0，lateness >100 ms=0。这**不是** Viva 窗口线程或 UI 帧测量。
- **尚未验证**：8 h 完成、末 4 h 无增长、末值 ≤ 首次稳定基线 +10%、停载 60 s 回基线、pprof 解释保留内存、多会话/录制/下发、UI 帧。**截至本记录 G11 状态仍为未完成/未认证。**

## 实现与口径

代码与脚本（提交 `e025b4a`）：

| 路径 | 内容 |
| --- | --- |
| [native/internal/m0soak/summary.go](../../native/internal/m0soak/summary.go) | `Sample`/`Meta`/`Final` 类型；`Summarize(dir, alive)` 读 `soak-meta.json`/`soak-final.json`/`soak-samples.jsonl`（缺失 final 容忍、坏行计数跳过），计算首尾/稳态基线/末 4 h 趋势；`Text()` 人类可读输出 |
| [native/internal/m0soak/histogram.go](../../native/internal/m0soak/histogram.go) | 读取 `runtime/metrics` 的 `/gc/pauses:seconds`、`/sched/pauses/stopping/gc:seconds` 直方图，给 p50/p95/max（bucket 上界近似，保守） |
| [native/cmd/probe-load/soak.go](../../native/cmd/probe-load/soak.go) | `probe-load soak`：真实时间 1 MiB/s 喂入（复用 `m0probe.InputPath` 换行分帧 + 5000 帧环）、常驻波形/终端、JSONL/meta/final 落盘、SIGTERM/SIGINT 优雅收尾、周期性及最终 pprof、窗口延迟统计；`soak-summary` 子命令 |
| [native/cmd/probe-load/main.go](../../native/cmd/probe-load/main.go) | 分派 `soak`、`soak-summary` 模式 |
| [native/scripts/m0-soak-8h.sh](../../native/scripts/m0-soak-8h.sh) | `start|status|summary|stop`；python3 `start_new_session=True`（等价 setsid；无 python3 时退回 `nohup ... &`）脱离调用 shell；PID 文件、环境记录、旧输出目录改名为 `*.prev-<时间>` 保留 |
| [native/internal/m0soak/summary_test.go](../../native/internal/m0soak/summary_test.go)、[native/cmd/probe-load/soak_test.go](../../native/cmd/probe-load/soak_test.go) | summary 的部分运行/8 h 完成/短运行/优雅停止测试；soak 短运行（600 ms 真实时间，默认测试 <1 s）与 SIGTERM 测试；8 h 累计字节不发生 int64 溢出测试；`ps -o time=` 解析测试 |

`soak` 关键 flags（均有默认值）：`-out-dir`、`-duration 8h`、`-interval 20ms`、`-rate 1048576`、`-store-limit 5000`、`-max-frame 65536`、`-sample-every 60s`、`-heap-profile-every 1h`、`-waveform-churn 1000`、`-load-terminal`、`-progress-every 30s`、`-seed 1`。

口径与实现说明：

- **真实时间节拍**：每 tick 目标累计字节按 `rate*interval` 的分子先除后乘计算（8 h 累计 30,198,988,800 B 不溢出 int64）；落后时立即追 ticks，不跳过。
- **GC 后堆**：每个样本 `runtime.GC()` 两次后 `ReadMemStats`；`TotalAlloc`/`NumGC` 为累计值。`heap_objects`/`HeapInuse` 同步记录。
- **进程指标**：`footprint --noCategories -f bytes`（macOS `phys_footprint`/`phys_footprint_peak`）；`ps -o rss=,%cpu=,time=`（RSS 含共享页仅对照；`ps %cpu` 为衰减平均值；区间 CPU% 由累计 `time=` 差值计算，单核 100%）；`lsof -p PID -F f` 计数字 `f<数字>`；工具缺失时对应 `*_available=false`。
- **处理延迟**：`feed_*` 是每 tick 的 `InputPath.Feed` 墙钟耗时（与 `m0-load-probe` 的 handler 口径一致），`lateness_*` 是 tick 相对计划时刻的迟到；窗口延迟在两次采样之间统计（p50/p95/p99/max 由 `m0probe.SummarizeDurations` nearest-rank 计算），不保留全量 tick 切片。样本还记录累计 `>16 ms`/`>100 ms` 计数。**不是 Viva 窗口线程/UI 心跳/帧间隔**。
- **采样自身开销**：强制 GC、`ps`/`lsof`/`footprint`、`heap profile` 在独立采样 goroutine 中执行，可能与 feed 竞争 CPU/触发 STW；因此样本中 `sample_duration_ms` 和偶发 feed/lateness 尖峰要结合该背景解读。第一分钟窗口 feed max 3.1 ms 即可能包含此类干扰。
- **修复记录**：第一次运行发现（1）进度日志误调用会清空窗口统计的 snapshot → 已改为只读 `progress()`，修复后窗口调用数为 2,999/3,000（60 s）；（2）Go `/cpu/classes/total:cpu-seconds` 在本机显示 8 核满载（60 s 增 480 s），而 `ps -o time=` 显示进程仅用约 2 s CPU → 已弃用该 Go 指标，改由 `ps -o time=` 差值计算区间 CPU%，并记录累计 `proc_cpu_seconds_total`。
- **不提交大文件**：`soak-samples.jsonl` 完整 8 h 约 480 行（数百 KB）留在 `/tmp`；仓库只提交小体积 meta/initial summary/验证日志等（见下）。

## summary 语义与收尾方法

`probe-load soak-summary -dir DIR [-alive true|false]`（脚本 `summary` 会自动构建二进制并探测 PID）：

- 读取 `soak-meta.json`、`soak-final.json`（都可缺失）、`soak-samples.jsonl`；空行忽略，无法解析的行计入 `malformed_lines` 并跳过（崩溃截断的尾行不会毁掉已有样本）。
- `status`：`complete_8h`（final 为 `complete` 且 `actual_seconds ≥ 28800`，这是唯一 `complete_8h: true` 的情况）、`complete_shorter_than_8h`、`stopped`、`failed`、`in_progress`（无 final 且脚本探测到进程存活）、`partial_no_final`、`no_samples`。
- 指标：`heap_alloc_bytes`、`heap_inuse_bytes`、`heap_objects`、`footprint_bytes`、`rss_bytes`、`goroutines`、`open_fds`、`retained_bytes`、`store_len`、`pending_bytes`、`waveform_points`。每个给出 first/last/min/max/mean、last_vs_first、`steady`（首个 elapsed ≥300 s 的样本；不足 5 分钟时退回首样本并加以说明）、末 4 h 窗口（covers_4h、first/last/delta/slope_per_hour、monotonic_non_decreasing、strictly_increasing、增减步数）。`slope_per_hour` 为最小二乘斜率。
- `gate`（仅探针指标）：8 h 时长是否满足、是否 complete_8h、守恒、窗口 feed/lateness 最大值与超阈值窗口数、是否覆盖末 4 h。**不是 G11 判定**；脚本/文档中的“通过”只表示该探针条件是否满足。

### 8 小时跑完后的收尾步骤

1. 等到 **2027-01-01T07:10:11+08:00** 之后检查：
   ```sh
   cd native
   ./scripts/m0-soak-8h.sh status --dir /tmp/kart-m0-soak-8h
   ```
   期望 `alive: no`（进程自然退出）、`final: present`；查看 `soak.stderr.log` 末行 `soak: status=complete ...`。
2. 生成最终摘要与看门狗检查：
   ```sh
   ./scripts/m0-soak-8h.sh summary --dir /tmp/kart-m0-soak-8h
   # 期望：status: complete_8h；complete_8h: true；conservation ok=true; unexpected_lost_bytes=0
   # 检查末 4 h：footprint_bytes/heap_alloc_bytes 的 last_vs_steady_pct、last4h 趋势、strictly_increasing/monotonic_non_decreasing
   python3 -c 'import json; s=json.load(open("/tmp/kart-m0-soak-8h/soak-summary.json")); print(s["status"], s["complete_8h"], s["gate"]); [print(m["name"], "steady=", m["steady_baseline"], "last=", m["last"], "last_vs_steady_pct=", m["last_vs_steady_pct"], "last4h=", m.get("last_4h")) for m in s["metrics"] if m["name"] in ("heap_alloc_bytes","footprint_bytes","goroutines","open_fds")]'
   ```
3. 检查 pprof 与 GC/STW：
   ```sh
   go tool pprof -top /tmp/kart-m0-soak-8h/heap.pprof | head -30
   ls -l /tmp/kart-m0-soak-8h/heap-*.pprof
   python3 -c 'import json; f=json.load(open("/tmp/kart-m0-soak-8h/soak-final.json")); print(f["status"], f["actual_seconds"], f["fed_bytes"], f["actual_mib_per_second"], f["conservation_ok"]); print(f["latency"]); print(f["runtime_histograms"])'
   ```
4. 把“最终”小体积证据复制到仓库并更新本文件（覆盖本文件中的进行中状态与初始样本；保留历史初值段落并明确标注）：
   ```sh
   cp /tmp/kart-m0-soak-8h/soak-meta.json /tmp/kart-m0-soak-8h/soak-final.json \
      /tmp/kart-m0-soak-8h/soak-summary.json /tmp/kart-m0-soak-8h/environment.txt \
      /tmp/kart-m0-soak-8h/soak.stderr.log \
      ../docs/m0/artifacts/soak-8h/
   # 可另存完整 JSONL（数百 KB，按需）：cp /tmp/kart-m0-soak-8h/soak-samples.jsonl ../docs/m0/artifacts/soak-8h/final-samples.jsonl
   ```
   在 `docs/m0/soak-8h.md` 写清实际起止、实际时长、最终样本数、首/稳态基线/末值对比、末 4 h 趋势、GC/STW、pprof 结论、任何超过阈值的窗口/原因、以及尚未覆盖的 G11 项；**只有 8 h 完整跑完才把时长项写成满足；G11 完整协议仍缺的多会话/录制/下发/UI 等要保留为缺口**。
5. 收尾验证（合并且重跑）：
   ```sh
   cd native && go test ./... -count=1 && go test -race ./internal/m0soak ./cmd/probe-load -count=1 && go vet ./... && go tool viva vet ./...
   cd .. && git add docs/m0/soak-8h.md docs/m0/artifacts/soak-8h && git commit -m "docs(m0): record 8h soak results"
   ```
6. 不要删除 `/tmp/kart-m0-soak-8h/`（除非已归档）；不要改 `go-no-go.md`（由 lead/复判处理）。

### 运行中检查/提前停止

```sh
cd native
./scripts/m0-soak-8h.sh status  --dir /tmp/kart-m0-soak-8h   # PID 是否存活、样本数、stderr 尾部
./scripts/m0-soak-8h.sh summary --dir /tmp/kart-m0-soak-8h   # 任意时刻可运行；无 final 时为 in_progress/partial
./scripts/m0-soak-8h.sh stop    --dir /tmp/kart-m0-soak-8h   # SIGTERM；写 final.json/heap.pprof 后退出
```

若进程中途死亡或机器重启，`summary` 仍读取已有 JSONL（状态 `partial_no_final` 或 `stopped`），不会报告 `complete_8h`；按“中断后读取已有采样”的要求，用实际 `observed` 时长与样本写记录，不能写成 8 h 通过。

## 验证记录（本次已执行）

合并与重跑：完成前执行 `git merge go-viva-integration`，集成分支仍为 `2abec84`，结果 `Already up to date.`；随后在 `native/` 重跑下列命令。日志已复制到 [artifacts/soak-8h/](artifacts/soak-8h/)：

| 命令 | 结果 | 证据 |
| --- | --- | --- |
| `go test ./... -count=1` | 全部包通过（`e2e` 13.365 s；`cmd/probe-load` 1.549 s（含 soak 短运行/SIGTERM/溢出/ps time 解析测试）；`internal/m0soak` 0.356 s） | [verify-go-test.log](artifacts/soak-8h/verify-go-test.log) |
| `go vet ./...` | 退出 0，无输出 | [verify-go-vet.log](artifacts/soak-8h/verify-go-vet.log) |
| `go tool viva vet ./...` | 退出 0，无输出 | [verify-viva-vet.log](artifacts/soak-8h/verify-viva-vet.log) |
| `go test -race ./internal/m0soak ./cmd/probe-load -count=1` | 通过，无 race 报告 | [verify-race.log](artifacts/soak-8h/verify-race.log) |
| `GOOS=windows go build ./cmd/probe-load`、`GOOS=linux go build ./cmd/probe-load` | 交叉编译通过（未运行） | 本次终端输出（未单独存档） |
| 短时端到端冒烟 | `soak` 600 ms 真实运行 + 30 s SIGTERM 停止测试断言守恒/final/summary；脚本 2 分钟 `start`/`status`/`summary`/`stop` 手工冒烟通过 | [soak_test.go](../../native/cmd/probe-load/soak_test.go)、[soak_test.go 对应的测试运行日志见 verify-go-test.log](artifacts/soak-8h/verify-go-test.log) |

`go test ./...` 与 `-race` 运行期间宿主同时运行本次 8 h 浸泡进程（与其它代理共享负载）；测试全部通过、无 race 报告。测试本身不运行 8 h 模式（长时模式仅通过 `-duration 8h` 显式启动）。

## G11 对照与未覆盖项（截至进行中状态）

| G11 冻结要求 | 本探针覆盖 | 状态 |
| --- | --- | --- |
| 连续 8 h | `soak -duration 8h` 后台运行中（PID 11887，23:10:11 启动，预计 2027-01-01 07:10:11 结束） | **未完成**（记录时约 3 分钟） |
| 多会话反复连接/断开/录制/下发 | 未实现（无会话/录制/下发运行时） | **缺口** |
| 每 5 分钟采样 footprint、GC 后 HeapAlloc、goroutine、FD | 每 60 s 采样上述全部并含更多字段；5 分钟点包含其中 | 已实现（探针进程） |
| 停载 60 s 后 goroutine/FD 回基线 +5 | 未实现停载/卸载阶段，仅记录运行期曲线；可另行 SIGTERM 后看 final，但不等同 | **缺口** |
| 末 4 h footprint/堆无单调增长且末值 ≤ 首次稳定基线 +10% | summary 计算末 4 h 趋势（covers_4h、slope、monotonic/strict、last_vs_steady_pct）；运行满 5 分钟后 steady=首个 ≥300 s 样本 | 未评估（数据不足 8 h） |
| pprof 堆 profile 可解释主要保留内存 | 最终 `heap.pprof` + 每小时 profile；尚未到 1 h，尚未分析 | 待分析 |
| 记录 GC 次数、TotalAlloc、STW p50/p95/max | 每样本记录 NumGC/TotalAlloc 及 `/gc/pauses:seconds`、`/sched/pauses/stopping/gc:seconds` 直方图分位（bucket 上界近似） | 已实现（探针进程） |
| 任一 >100 ms 界面卡顿即失败 | 仅记录输入路径 `InputPath.Feed` 窗口 p95/max 与累计 >16/>100 ms 计数、tick 迟到；**无 UI 线程/帧** | 不覆盖 UI 卡顿 |
| 真实 1 MiB/s 串口/PTY 与硬件 | 合成换行字节流直接进 `InputPath`，不经串口驱动/PTY/真实会话；`evicted` 为环策略丢弃 | 仅数据路径预证据 |
| 多平台 | 仅在 macOS arm64 运行；Windows/Linux 仅交叉编译 | 未认证 |

**结论边界**：这份记录交付的是“可重复的浸泡 harness + 已启动且持续运行的 8 h 后台进程 + 初始样本与收尾方法”。它不是 G11 通过证据；只有 8 h 正常结束、最终样本/摘要/pprof 经检查且 lead 按完整协议评估后，才能更新 G11 状态。当前 G11 仍为**未完成/未认证**。
