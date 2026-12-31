# Ticket 05 结果：串口、信号与自动重连原型（M0）

状态标记沿用 ticket 01/02/04：**【已验证】** 本机真实编译/运行并看到结果；**【仅文档/源码】** 只读依赖文档或源码；**【未认证】** 本机未在真实交互、真实硬件或对应平台执行。实测日期：2026-12-31；本页只报告 macOS arm64 的结果，Windows、Linux 一律未认证（仅做交叉编译检查）。

## 结论摘要

在 `native/internal/serial` 实现了不依赖 Viva 的串口传输边界：统一 `Transport`/`Port` 接口（带 `context` 的 `Read`/`Write`、`Close`）、阻塞平台 I/O 独立 goroutine、取消/关闭唤醒阻塞读写、串行写队列、`go.bug.st/serial` v1.7.1 后端（枚举与占用快照、波特率含自定义、数据位/停止位/校验、DTR/RTS、250 ms Break 脉冲）、结构化错误分类、进程内同端口拒绝、以及可注入时钟/连接器的自动重连状态机。另在 `native/cmd/proto-serial` 提供可重复执行的枚举/参数矩阵/信号/Break/占用/重连测量工具，在 `native/scripts/verify-serial.sh` 一键验证并归档证据。

对票面 4 条验收项：

1. 真实与虚拟串口按参数读写、收发字节一致；枚举区分占用/权限不足/缺失快照：**【已验证】**（虚拟 PTY 字节一致、真实 CH340 参数矩阵/写入/占用实测、错误分类表与真实探针）。**真实 CH340 上"收发字节一致"【未认证】**：本机只有一块 CH340，无 TX/RX 回环也无对端设备，只能验证打开/配置/写入成功；读取无数据（300 ms 超时为 `context deadline exceeded`）。PTY 对端收发字节逐字节一致。
2. DTR/RTS 对端可观测；Break 一次 250 ms 脉冲且自动释放；自动重连不重放 Break：命令面与状态机 **【已验证】**（CH340 上 SetDTR/SetRTS 成功、Break 实测 252.864 ms（多次运行 251.7–253.7 ms）、库源码确认自动释放、重连后新端口 Break 调用数为 0）；**DTR/RTS/Break 的对端电气观测【未认证】**（无回环/示波器/第二串口；CH340 的 modem 输入线不随输出线变化，PTY 在 macOS 不支持 modem ioctl）。
3. 意外断开且开关开启时每 2 秒重试、重试前刷新端口、成功后重放 DTR/RTS；主动断开与关闭开关立即停止：**【已验证】**（假时钟状态机全转换测试；真实 PTY 上断开→重连实测：检测约 1–3 ms、首次重试 2.00 s、第二次重试 4.00 s 恢复，恢复后回环再次通过）。**真实 CH340 拔线/重新枚举的恢复时延【未认证】**（无物理拔插/可控 USB hub）。
4. 状态机可注入假时钟、不使用 sleep；记录真实硬件断开恢复时延及错误分类：假时钟/无 sleep **【已验证】**；错误分类 **【已验证】**（真实 CH340 的占用/权限/缺失/非法端口/无效参数/流控不支持实测）；**真实 CH340 断开/恢复时延【未认证】**（未拔线，见手工步骤）；虚拟 PTY 的断开检测与恢复时延已实测记录。

## 环境

| 项目 | 值 |
| --- | --- |
| 机器/系统 | Mac mini（Apple M2，arm64），macOS 27.3.1（26C91） |
| Go | `go1.27.5 darwin/arm64` |
| 串口依赖 | `go.bug.st/serial v1.7.1`（精确锁定，`go.mod` 直接依赖） |
| 测试 PTY | `github.com/creack/pty v1.1.24`（测试/原型工具直接依赖） |
| 硬件 | `/dev/cu.usbserial-2430`，USB VID:PID `1A86:7523`（QinHeng CH340，产品名 `USB Serial`），未接对端/回环 |
| 其它工具 | `socat 1.8.1.3`（仅探测阶段使用）、`python3` |

## 交付物与模块布局

只新增/修改下列文件；未修改旧 JS/Vue（`src/` 等）、`.scratch/`、ticket 文件与既有 `cmd/*`：

```
native/
├─ internal/serial/
│  ├─ config.go              # Config/Parity/StopBits/FlowControl/Signals/ModemStatus、校验与解析、默认值
│  ├─ errors.go              # ErrorKind、结构化 Error、ClassifyError/KindOf、哨兵错误
│  ├─ transport.go           # 统一 Transport/Port 接口、rawPort/backend 平台缝、BreakPulseDuration
│  ├─ port.go                # 读写泵 goroutine、串行写队列、上下文/关闭唤醒、Break、信号/Modem
│  ├─ backend.go             # go.bug.st/serial 真实后端、详细枚举回退、流控接入
│  ├─ flow_darwin.go / flow_linux.go / flow_other.go  # post-open CRTSCTS 设置与读回校验
│  ├─ nonblock_unix.go / nonblock_other.go            # open 后设置 O_NONBLOCK（可取消写）
│  ├─ write_unix.go / write_other.go                  # 可取消写：EAGAIN 后 poll(POLLOUT)，响应 ctx/关闭
│  ├─ handle_unix.go         # 从锁定的 v1.7.1 端口对象取 fd（流控/非阻塞写共用）
│  ├─ manager.go             # Manager：Open/Enumerate、同进程重复打开拒绝、探针快照、路径规范化
│  ├─ session.go             # 自动重连状态机、Clock/Timer 注入、事件与状态快照
│  ├─ config_test.go / errors_test.go / port_test.go
│  ├─ manager_test.go / session_test.go / fakes_test.go
│  ├─ pty_test.go            # 真实 PTY + go.bug.st/serial 集成：参数/读写/流控/关闭唤醒
│  └─ pty_termios_{darwin,linux}_test.go             # termios 读回断言辅助
├─ cmd/proto-serial/
│  ├─ main.go                # list/probe/echo/signals/break/hold/matrix/reconnect
│  ├─ vpty_unix.go           # 自包含虚拟 PTY 往返/断开/重连测量（darwin/linux）
│  └─ vpty_other.go          # 非 unix 占位
└─ scripts/verify-serial.sh  # 一键验证、实测与归档
docs/m0/
├─ ticket-05-serial-reconnect.md   # 本文件
└─ artifacts/ticket-05/            # 原始测试/实测/归档日志（见文末）
```

`native/go.mod` 新增/提升直接依赖：`go.bug.st/serial v1.7.1`、`golang.org/x/sys v0.50.0`、`github.com/creack/pty v1.1.24`（后两者原先为间接依赖）。Go 代码规模：`internal/serial` 生产代码约 2,170 行、测试约 2,620 行；`cmd/proto-serial` 约 1,020 行；验证脚本 120 行。

## 如何复现

所有命令在 `native/` 下执行（仓库根没有 `go.mod`）：

```sh
cd native

# 一条命令：gofmt 检查、serial 单测、-race、全量 go test、go vet、viva vet、
# 交叉编译、vpty 断开重连测量、错误分类探针，以及检测到 USB 串口时的真实硬件实测
KART_ARTIFACT_DIR="$PWD/../docs/m0/artifacts/ticket-05" ./scripts/verify-serial.sh

# 单独运行
go test ./internal/serial -count=1 -v
go test -race ./internal/serial -count=1
go test ./... -count=1
go vet ./... && go tool viva vet ./...

# 构建原型工具
go build -o build/proto-serial ./cmd/proto-serial
./build/proto-serial list
./build/proto-serial vpty
./build/proto-serial matrix /dev/cu.usbserial-2430
./build/proto-serial probe --write "KART-PROBE-115200" /dev/cu.usbserial-2430
./build/proto-serial echo --payload "PING" /dev/cu.usbserial-2430   # 无回环/对端时超时
```

脚本检测 `KART_SERIAL_HW` 或 `/dev/cu.usbserial-*`/`/dev/cu.usbmodem*`/`/dev/ttyUSB*`/`/dev/ttyACM*`；没有硬件时跳过真实硬件段并明确打印（相关项应保持未认证）。脚本在计算自身 `$OUT` 后 `unset KART_ARTIFACT_DIR`，避免其它票的 e2e/vivahead 截图写进本票证据目录。

## 设计与行为约定

### 统一传输与串口（`transport.go`、`port.go`）

- `Transport`：`Read(ctx, []byte) (int, error)`、`Write(ctx, []byte) (int, error)`、`Close() error`；`Port` 追加 `SetSignals(ctx, Signals)`、`ModemStatus(ctx)`、`BreakPulse(ctx)`、`Path()`。
- 每个端口启动两个独立 goroutine：`readLoop` 独占底层 `Read`，`writeLoop` 独占底层 `Write`。客户端 `Read` 从通道取数据（支持缓冲区小于一次读取的 leftover），`Write` 把整次写入排入单一写队列，保证**整次写入不交错、顺序等于入队顺序**。读写锁与状态锁互不交叉持有；状态机在调用 I/O 时不持锁。
- `Read`/`Write` 的调用方在 `ctx` 取消/超时、`Close` 或平台错误时立即返回，不依赖下一次数据到达。取消一次阻塞读不会破坏后续读（传输仍可用）。
- 写取消/关闭：底层 fd 在 open 后用 `O_NONBLOCK`（macOS/Linux）；`writeContext` 遇到部分写继续循环，遇 `EAGAIN` 用 `poll(POLLOUT)` 50 ms 分片等待，同时检查 `ctx` 与端口关闭通道。这样大写入在输出缓冲满时不会卡死 Close。**未取消的在途写可能已写入部分字节**；后续写仍排在其后，保持字节顺序。平台函数返回的阻塞写若不在上述路径（Windows 未实现非阻塞写），仍是原始阻塞行为（未认证）。
- 本地 `Close` 幂等：先置关闭标志并关闭通知通道唤醒所有等待者，再（等待活动 Break 释放后）关闭句柄唤醒平台 Read/Write，最后等两个 goroutine 退出并只调用一次 `onClose`。`Close` 返回后不会再有新的写进入平台；已在进行中的平台写会被关闭唤醒/收敛。`Close` 在 Break 脉冲进行中最多等待其 250 ms 释放，避免对已关闭/复用的 fd 发送 `TIOCCBRK`。
- 无数据时平台 `Read` 返回的 `EAGAIN`（非阻塞 fd 的伪唤醒）在 `readLoop` 中重试，不作为终止错误。终止读错误会粘滞：先按顺序交付已缓存数据，再返回错误，后续 `Read` 继续返回该错误而不挂起。
- `Port.SetSignals` 先设 DTR 再设 RTS；失败返回带 `Kind` 的错误。`Port.ModemStatus` 读取 CTS/DSR/DCD/RI（库不提供 RI 的旧 Electron 实现为 false；本实现按库真实返回）。

### 配置与流控（`config.go`、`backend.go`、`flow_*.go`）

- `DefaultConfig()`：115200、8 数据位、1 停止位、无校验、无流控；`InitialSignals == nil` 表示打开时不动输出线（macOS PTY 不支持 modem ioctl，虚拟串口必须保持 nil）。校验范围：波特率 1..10,000,000（含自定义，旧 UI 同范围）、数据位 5..8、停止位 1/1.5/2、校验 none/odd/even/mark/space、流控 none/hardware。默认值外的不合法值在打开前被拒绝为 `KindInvalidConfig`。
- 打开用 `go.bug.st/serial.Open` + `Mode`；`InitialSignals` 非 nil 时映射到 `InitialStatusBits`（原子设置）。`FlowControlHardware`：由于 v1.7.1 的 `Mode` 没有流控字段且 `nativeOpen` 会显式清除 `CRTSCTS`，在打开后对**同一个 fd** 设置 `CRTSCTS` 并读回 termios 校验；驱动若不保留该标志则关闭端口并返回 `ErrFlowControlUnsupported`（`KindUnsupported`），绝不静默忽略。设置/读回通过 `portHandle` 从锁定的 v1.7.1 `unixPort.handle`（或内嵌 `Port` 字段）取 fd。
- 非阻塞写同样依赖 `portHandle`（见上）。`go.mod` 精确锁定 `go.bug.st/serial v1.7.1`；升级依赖时若内部字段变化，流控/非阻塞写相关测试与 PTY 集成测试会暴露（`portHandle` 不可用会返回错误或回退失败）。
- 1.5 停止位/mark/space 校验在 Unix 上库会拒绝：`nativeOpen` 把内层 `InvalidStopBits`/`InvalidParity` 包成外层 `InvalidSerialPort` 且不暴露 cause，本实现按库的稳定消息短语把这类"参数可修正"错误归类回 `KindInvalidConfig`（其余仍为 `KindInvalidPort`）。

### 枚举、占用快照与进程内占用（`manager.go`）

- `Manager.Enumerate(ctx)` 每次调用都重新 `List()` 并对每个未由本进程打开的端口做一次短打开探针（9600 8N1、DTR=false、RTS=false、1 s 超时、`InitialSignals` 非 nil 的 false/false）；无缓存。探针仅按错误类别判定：**只有锁定类**（`serial.PortBusy`/`EBUSY`/`EAGAIN`、以及 lock/busy/in use/temporarily unavailable/exclusive 等字符串）是 `busy`；权限不足→`permission-denied`，ENOENT→`not-found`，其它→`unknown`；三者均 `Busy=false`、`Selectable()==true`。超时同样不判占用（`unknown`），晚到的成功打开会在探针 goroutine 关闭句柄（`TestEnumerateProbeTimeoutIsNotBusyAndClosesLatePort` 覆盖）。
- 枚举结果反映瞬时快照；`list-busy`→持有者释放后 `list-after-release` 立即恢复 `available`（真实 CH340 实测）。`Manager` 自己已打开的端口跳过探针并按可用返回（旧实现同为 `busy:false`）；端口是否被本应用占用由上层 `occupied` 逻辑处理。
- 路径规范化：darwin 下把 `/dev/tty.*` 换算为 `/dev/cu.*`；过滤 `debug-console` 与 `Bluetooth-Incoming-Port` 伪终端；按规范化路径去重并保留已有元数据（详细枚举失败或为空时回退到 `serial.GetPortsList`）。`Manager.Open` 以规范化路径为该进程的占用键，同一物理端口的第二次打开（含 `tty`/`cu` 别名）直接返回 `KindAlreadyOpen`/`ErrAlreadyOpen`；后端打开失败会释放预约；端口 Close 后释放。真实 CH340 的跨进程占用由 OS 的 `EBUSY` 返回（`kind=busy`），PTY 不强制 `TIOCEXCL`（见限制）。
- 探针打开失败的错误分类真实实测：占用（另一进程 `hold` 时）→ `kind=busy`；`/dev` 不存在 → `kind=not-found`；`chmod 000` 临时文件 → `kind=permission`；普通文件 → `kind=invalid-port`。

### 错误分类（`errors.go`）

`Error{Kind, Op, Path, Err}` 是结构化错误，`Unwrap` 保留 cause；`errors.Is(err, ErrClosed)` 等哨兵可用。`KindOf` 先取结构化 `Kind`，否则 `ClassifyError`：

| 类别 | 触发（示例） | 是否判占用 |
| --- | --- | --- |
| `busy` | `PortBusy`、`EBUSY`、`EAGAIN`、lock/busy/in use/temporarily unavailable/exclusive 文案 | 是（仅此列） |
| `permission` | `PermissionDenied`、`EACCES`/`EPERM`、permission denied/access is denied | 否 |
| `not-found` | `PortNotFound`、`ENOENT`、no such file/not found/does not exist | 否 |
| `disconnected` | `PortClosed`（非本地关闭）、`EIO`/`ENXIO`/`ENODEV`/`EPIPE`/`ECONNRESET`/EOF、device not configured/port has been closed/unplugged 等 | 否 |
| `invalid-config` | `InvalidSpeed`/`InvalidDataBits`/`InvalidParity`/`InvalidStopBits`/`InvalidTimeoutValue`，以及外层 `InvalidSerialPort` 携带这些内层消息 | 否 |
| `invalid-port` | `InvalidSerialPort`（非参数原因，如普通文件） | 否 |
| `unsupported` | `FunctionNotImplemented`、`ErrFlowControlUnsupported`、ENOTTY/不支持类文案（如 PTY 的 modem ioctl） | 否 |
| `timeout`/`canceled` | `ETIMEDOUT`/`context.DeadlineExceeded`、`context.Canceled` | 否 |
| `closed`/`not-connected`/`already-open`/`io` | 本地关闭、无连接、进程内重复打开、其余 I/O/内部错误 | 否 |

本地 `Close` 造成的读/写结束由传输层返回 `ErrClosed`（`KindClosed`），不会误报设备断开；物理/对端断开（如 PTY master 关闭时库返回 `Port has been closed`）归类 `disconnected`。

### Break（`port.go`、`session.go`）

- `BreakPulse` 固定 250 ms（`BreakPulseDuration`），每次仅调用一次 `raw.Break(250ms)`（库实现：`TIOCSBRK` → sleep 250 ms → `TIOCCBRK`，自动释放）；重叠脉冲用 `TryLock` 立即返回 `ErrBreakInProgress`，不触碰平台。`ctx` 取消时调用方立即返回，但后台脉冲仍完成释放；`Close` 会等释放后关闭 fd（≤250 ms）。
- Break 不属于期望信号状态，不写入 `desired`，不会在重连后重放；信号重放只包含 DTR/RTS。

### 自动重连状态机（`session.go`）

- 导出 `Clock`（`Now`、`AfterFunc`）、`Timer`、`Connector`（`Open`、`Enumerate`）注入点；`NewSession` 默认 `AutoReconnect=false`；`ReconnectInterval = 2s` 固定。
- 状态与转换与规格一致：
  - `Connect`：Disconnected→Connected；首次失败/取消停留 Disconnected（不排重试）；已连接时 no-op。Connect 会取消挂起重连/在途尝试并递增 epoch，使晚到的旧打开被关闭。
  - 意外 `Read`/`Write` 非上下文错误（包括写失败）→ 立即 `handleTransportFailure`：关闭旧端口、epoch++；开关开启→`Reconnecting` 并排程 `now+2s`；开关关闭→`Disconnected` 且不排程。取消/超时的读或写不会触发断开（`context.Canceled`/`DeadlineExceeded` 直接返回）。
  - `Reconnecting` 定时触发：`attempts++`；**先 `Connector.Enumerate` 刷新端口**，刷新成功但目标端口不在列表→ `ErrPortMissing`（`KindNotFound`）不打开并排程下一个 2 s；刷新本身失败不致命，仍尝试 `Open`。`Open` 失败→记录 `LastError`、按固定 2 s 排下一次；成功→在标记 `Connected` 前应用期望 DTR/RTS（`signalsConfigured` 时，即使为 false/false），应用失败只发 `EventSignalReplayFailed` 仍保持连接（与旧版告警不失败一致），成功发 `EventSignalsReplayed`；整个过程 epoch/开关/断开检查使晚到结果关闭端口并被丢弃。
  - `Disconnect`（主动断开）：关闭端口、取消定时器与在途尝试、epoch++、→`Disconnected`，永不重连。
  - `SetAutoReconnect(false)`：若正在 `Reconnecting`，立即取消定时器与在途尝试（取消 context + epoch++）、→`Disconnected`；若 `Connected` 仅关开关，不断开当前连接；若在途 `Open` 已返回，其端口在完成检查时被关闭。
  - `SetSignals`/`SetDTR`/`SetRTS`：连接中调用 port 并更新期望值，失败时不更新（旧值保留）；未连接/重连中仅记录意图并返回 nil（旧 store 语义），下次连接/重连成功后应用。默认 `Signals{false,false}` 且 `signalsConfigured=false`，未设置过信号时不额外下发；设置过则重放当前期望（含均为 false 的情况）。
  - `Read`/`Write`/`BreakPulse`/`ModemStatus` 在无连接时返回 `ErrNotConnected`（`KindNotConnected`）。
- `Events()` 为有界缓冲（64）的非阻塞事件流：`state-changed`、`reconnect-scheduled`、`reconnect-attempt`、`signals-replayed`、`signal-replay-failed`；`Status()` 提供只读快照（State、AutoReconnect、ReconnectAttempts、NextRetryAt、DesiredSignals、SignalsConfigured、LastError/Kind）。事件可能在被消费不及时丢弃，状态以 `Status()`/`State()` 为准。

## 实测结果

### 单元/集成测试与静态检查（本机全部实际运行）

- `go test ./internal/serial -count=1`：通过（67 个顶层测试函数，含参数化子测试）；覆盖配置校验、错误分类表、传输取消/关闭唤醒、串行写、Break、Manager 枚举/探针/端口注册表、状态机全部转换，以及真实 PTY 集成。
- `go test -race ./internal/serial -count=1`：通过（约 1.4–1.7 s）。
- `go test ./... -count=1`：全部包通过（含 e2e、app、terminal、waveform 等既有测试）。
- `go vet ./...`、`go tool viva vet ./...`：通过（无输出）。
- 交叉编译：`GOOS=linux/windows GOARCH=amd64 CGO_ENABLED=0 go build ./internal/serial` 与 `./cmd/proto-serial` 均通过；**仅编译，未在 Linux/Windows 运行**。
- 状态机测试完全使用假时钟 `fakeClock.Advance` 与注入的 `fakeConnector`/`fakePort`，`session_test.go` 中无 `time.Sleep`（仅有安全超时 `time.After` 与通道同步）。
- PTY 集成（真实 `go.bug.st/serial` + 内核 PTY）：115200 8N1、230400 8N1、115200 7E2、115200 5O1、115200 6N2 + hardware flow 双向字节一致，termios 读回的数据位/停止位/校验与配置一致，流控打开时 `CRTSCTS` 读回为真、关闭时为假；真实阻塞 Read 与 1 MiB 阻塞 Write 都能被 Close/ctx 取消唤醒（Close 约 0.10 s 内完成）；1.5 停止位被库拒绝并正确归类 `invalid-config`。

### 真实 CH340 参数矩阵（`matrix.log`）

`./build/proto-serial matrix /dev/cu.usbserial-2430` 逐项打开/关闭；12 项 PASS，4 项按预期报告不支持（不是静默成功）：

| 项目 | 结果 |
| --- | --- |
| 115200 / 921600 / 230400 / 250000（自定义）/ 460800 / 1000000 8N1 | PASS，open 约 3.4–4.2 ms，close 约 1.1–1.4 ms |
| 115200 8E1 / 8O1 / 8N2 / 7E2 / 6N1 / 5N1 | PASS，open 约 3.6–4.2 ms，close 约 1.1–1.4 ms |
| 115200 mark parity / space parity | FAIL `kind=invalid-config`：库/Unix 不支持 mark/space（`Port parity invalid or not supported`） |
| 115200 stop 1.5 | FAIL `kind=invalid-config`：库/Unix 不支持 1.5 停止位 |
| 115200 hardware flow | FAIL `kind=unsupported`：`driver did not retain CRTSCTS`（macOS CH340 驱动不保留） |

真实 CH340 写入：115200 与 921600 各写入 17 字节成功（`WRITE ok n=17`，写入耗时 33–86 µs / 40–58 µs，打开约 4.0–4.9 ms，关闭约 1.1–1.7 ms）。`echo` 在无回环/对端时 300 ms 超时并归类 `timeout`（符合预期）；**未验证收到对端数据**。

### 信号与 Break（`signals.log`、`break.log`）

- CH340：`signals --dtr on --rts off --modem` → `DTR set=true ok`、`RTS set=false ok`、`DESIRED dtr=true rts=false`、`MODEM cts=false dsr=false dcd=false ri=false`；交换电平同样成功。`SetDTR/SetRTS` 调用与返回已验证；modem 输入线不变（无回环/对端），**对端观测未认证**。
- `break /dev/cu.usbserial-2430`：最终归档 `BREAK ok elapsed=252.864ms want=250ms`（多次运行 251.735–253.66 ms）；库源码确认自动释放；**TX 线对端观测未认证**。
- 状态机单测：重连成功后新端口收到上一次 DTR/RTS 期望（`[{true,true}]` 或重连等待期间改成的 `[{false,true}]`），新端口 Break 调用数为 0；Break 只影响当前端口；首次连接前设置的信号会在 Connect 成功后应用。

### 占用与错误分类（`list*.log`、`probe-*.log`）

| 场景 | 实测结果 |
| --- | --- |
| 空闲枚举 | `available / busy=false`，枚举耗时约 11–12 ms（最终 12.10 ms） |
| 另一进程 `hold` 占用时枚举 | `busy / busy=true`，耗时约 3–6 ms；第二次 `probe` 返回 `kind=busy`（`Serial port busy`） |
| 释放后刷新枚举 | `available / busy=false`，耗时约 10–12 ms（最终 11.63 ms；每次刷新重新探测，无缓存） |
| 设备不存在 `/dev/kart-no-such-port` | `kind=not-found`（`no such file or directory`） |
| 权限不足（`chmod 000` 临时文件） | `kind=permission`（`Permission denied`） |
| 普通文件 | `kind=invalid-port`（`Invalid serial port`） |
| 枚举/连接错误类别 | 见上；真实 PTY 对端关闭返回 `Port has been closed` → `disconnected`；PTY 上 modem ioctl 返回 `inappropriate ioctl` → `unsupported` |

### 虚拟 PTY 断开/恢复时延（`vpty.log`）

`./build/proto-serial vpty` 用真实 PTY + 真实串口后端 + 真实 Session 状态机 + 真实时钟（2 s 固定重试）：

- 初始连接/回环：open 178 µs；`roundtrip-before ok`（写→对端收到 6 字节、对端回写→Session 读到 `reply:before`）。
- 对端挂断/移除路径：`READ-ERROR` 事件 + `state-changed reconnecting` 与挂断同时间戳（归档运行 t=0 ms；另一运行 1 ms）；轮询观测 `disconnect-detected=12 µs`（另一运行 2.535 ms，取决于调度与 2 ms 轮询粒度，约 0–3 ms）。
- 第一次重试：`attempt-1-at=2.002 s`，刷新结果端口缺失（`ErrPortMissing`，`kind=not-found`），未尝试打开；下一重试排到 `+4.001 s`。
- 在约 2.004 s 时用新 PTY 对端原子替换符号链接（模拟设备重新枚举）；`attempt 2` 于 4.002 s 成功连接（`ports=1`）；`recovered-after-restore=1.999 s`（另一运行取整为 2 s），**从挂断到恢复总计 4.002 s**（另一运行 4.003 s；两次 2 s 重试节奏）。
- 恢复后 `roundtrip-after ok` 再次通过。
- PTY 上 `SetDTR` 返回 `kind=unsupported`（`inappropriate ioctl for device`），符合平台限制，不影响连接。

> 说明：vpty 的刷新连接器用"符号链接是否存在"模拟枚举（[cmd/proto-serial/vpty_unix.go](../../native/cmd/proto-serial/vpty_unix.go)），因为 macOS 的 OS 串口枚举不会列出临时 PTY；打开/读写/状态机/时钟均为真实实现。生产 `Manager.Enumerate` 的 OS 枚举由单元测试与 CH340 实测覆盖。

### 复现产物

`docs/m0/artifacts/ticket-05/` 下的原始日志：`go-test-serial.log`、`go-test-serial-race.log`、`go-test-all.log`、`go-vet.log`、`viva-vet.log`、`cross-build.log`、`vpty.log`、`matrix.log`、`signals.log`、`break.log`、`list.log`/`list-busy.log`/`list-after-release.log`/`list.json`、`hold.log`、`probe-busy.log`、`probe-missing.log`、`probe-permission.log`、`probe-invalid-port.log`、`probe-write-115200.log`、`probe-write-921600.log`、`echo-hw.log`。

## 已知限制与未认证项

| 项 | 状态 | 说明/原因 | 手工验证步骤（本机未执行） |
| --- | --- | --- | --- |
| CH340 物理拔线→重新枚举→重连与 DTR/RTS 重放 | **未认证** | 无物理拔插操作、无可控 USB hub；`/dev/cu.usbserial-2430` 只有一块适配器且未接对端 | `./build/proto-serial reconnect --duration 60s --heartbeat 1s --dtr on --rts on /dev/cu.usbserial-2430`：运行中拔线，观察 `READ error`→`reconnecting`→每 2 s `reconnect-attempt`（缺失端口 `kind=not-found`），插回后观察 `state=connected` 与 `signals-replayed`；用 RTS→CTS、DTR→DSR 回环或万用表/示波器确认重放。记录从拔线到 Connected 的时延与 `events`。 |
| DTR/RTS 对端电气可观测 | **未认证** | CH340 无回环（modem 输入恒 false）；PTY（macOS）不支持 TIOCM* ioctl；无示波器/第二串口 | 在适配器/目标板上短接 RTS→CTS 与 DTR→DSR，运行 `./build/proto-serial signals --dtr on --rts off --modem /dev/cu.usbserial-2430`（应见 `MODEM cts=true`/`dsr=true` 随电平变化）；或示波器测引脚。PTY 侧可在 Linux 上用 `TIOCMGET` 观测，本机未做。 |
| Break 对端电气观测（TX 拉低 250 ms） | **未认证** | 无示波器/逻辑分析仪/第二串口接收；PTY 不暴露 break 条件 | 用示波器/逻辑分析仪测 TX（或接第二串口/USB-UART 对端，观察 framing/break 或 0x00 中断）；运行 `./build/proto-serial break /dev/cu.usbserial-2430` 同步触发；核对低电平宽度约 250 ms 且只出现一次、随后释放。 |
| 真实 CH340 收发字节一致 | **未认证** | 本机无 TX/RX 回环、无反端 MCU；已验证写入成功与读取超时，虚拟 PTY 已逐字节验证 | 短接适配器 TX↔RX（或接对端设备），运行 `./build/proto-serial echo --payload KART-ECHO /dev/cu.usbserial-2430`（或用 `probe --baud 921600` 等逐项）确认 `match=true`。 |
| 真实 CH340 的硬件流控（RTS/CTS） | **未认证/不支持** | macOS CH340 驱动不保留 `CRTSCTS`，实现按设计返回 `ErrFlowControlUnsupported`（不静默忽略）；PTY 上仅验证了 termios 标志可置位 | 换用保留 `CRTSCTS` 的适配器/驱动（如 Linux 下的 FTDI/CP210x/CH340）或目标平台，运行 `matrix` 中 hardware flow 项并接回环验证 RTS/CTS 流控行为。 |
| 其他平台（Windows、Linux）运行行为 | **未认证** | 仅交叉编译通过；Linux 未接真实串口运行；Windows 未运行，且 Windows 上的可取消非阻塞写未实现（仍走阻塞 raw.Write，Close 唤醒写未认证；POSIX 流控/句柄反射不适用于 Windows，hardware flow 会返回不支持） | 在 Linux/Windows 实机重复 `go test ./...`、`proto-serial matrix`、`vpty`（Linux 有 creack/pty；Windows 无 vpty 实现）与回环/占用/断线步骤，并记录平台差异。 |
| 真实 CH340 的运行时拔线错误类别（不经过关闭） | **未认证** | 无法在本机触发硬件拔出；类型化错误表覆盖 `PortClosed`/EIO/ENXIO/ENODEV/EPIPE/EOF 等并映射 `disconnected`；PTY 对端挂断实测返回 `Port has been closed`→`disconnected` | 拔线时观察 `reconnect` 工具输出中的 `kind=...` 与 `reconnect-attempt` 的 `err`，确认归类 `disconnected`，并补充到测试/文档。 |
| 真实硬件断开/恢复时延 | **未认证** | 同上；虚拟 PTY 实测挂断检测约 0–3 ms、恢复总计约 4.00 s（两次 2 s 节奏） | 同第一项，用 `reconnect` 记录 `READ error` 与 `CONNECTED` 的时间戳差。 |

实现层面的已知限制/取舍：

- **macOS PTY 限制**：不能通过 `IOSSIOSPEED` 配置 921600/460800/250000 等非标准/高速率（返回 `inappropriate ioctl for device`），因此虚拟串口测试只覆盖 115200/230400（以及 5/6/7/8 位、1/2 停止位、none/even/odd）；921600、250000、460800、1000000 在真实 CH340 上打开成功。PTY 也不支持 DTR/RTS/modem ioctl 与 TIOCEXCL 锁（跨进程占用测试在真实 CH340 上验证）。
- **macOS CH340 驱动**：不保留 `CRTSCTS`（`stty` 读回仍为 `-crtscts`）；本实现明确报不支持。mark/space 校验与 1.5 停止位在 Unix 库层不支持，归类 `invalid-config`。
- **流控/非阻塞写的句柄访问**：依赖 `go.bug.st/serial v1.7.1` 的内部 `unixPort.handle` 字段（固定版本），通过反射读取；升级库版本必须重跑 `internal/serial`（尤其 PTY/flow 测试）。Windows 上 `setNonblocking` 为空操作、`applyHardwareFlowControl` 返回 `ErrFlowControlUnsupported`。
- **Close 与 Break**：活动 Break 期间 Close 最多等待 250 ms 以安全释放线路；不等待会用已关闭/可能复用的 fd 发 `TIOCCBRK`。取消在途写后平台可能仍已写入部分字节，后续写保持顺序。
- **探针超时**：`serial.Open` 是同步 ioctl，超时后 goroutine 仍会等到打开返回并关闭晚到句柄（有测试覆盖清理）；极端卡死的驱动可能留下一个阻塞的探针 goroutine。
- **枚举失败语义**：`Manager.Enumerate` 对 `List` 失败返回结构化错误（旧实现返回空列表）；调用方需自行决定是否展示旧快照。
- **DTR/RTS 默认**：`Config.InitialSignals=nil` 打开时不动输出线；Session 的期望信号默认 false/false 且未设置过时不额外下发；设置过（含显式 false/false）后重连成功前重放。这与旧 store 的意图记录/重放语义一致，但初次打开不会主动把两条线拉低（与旧 serialport 默认 true/true 的物理初值不同；旧 UI 状态为 false 而实际库默认 true 的不一致未被复制）。

## 未决/阻塞

- 无实现阻塞；票面依赖的硬件/跨平台验证项如上保持【未认证】，不影响本原型本身通过自动化验收。没有修改旧 JS/Vue、`.scratch/`、ticket 文件或既有 `cmd/kart`/`cmd/proto-*`；未推送远端、未删除工作树、未改 ticket 状态（由 lead 维护）。

## 参考

- 规格：`.scratch/go-viva-refactor/spec.md`「传输与连接」「M0 技术验证」「Testing Decisions/传输集成」
- 设计：[docs/go-viva-refactor-design.md](../go-viva-refactor-design.md)
- 旧行为金标：`src/main/SerialPortManager.ts`、`src/stores/serial.ts`、`src/stores/serial.spec.ts`、`src/utils/session/reconnect.ts`、`docs/multi-port-design.md`
- 依赖：`go.bug.st/serial v1.7.1`（`serial_unix.go` 的 Break/Close/Read、`serial_darwin.go`、`enumerator`）、`github.com/creack/pty v1.1.24`
- 本票证据：[`docs/m0/artifacts/ticket-05/`](artifacts/ticket-05/) 与验证脚本 [`native/scripts/verify-serial.sh`](../../native/scripts/verify-serial.sh)
