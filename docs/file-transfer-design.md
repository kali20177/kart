# 文件下发

> 现状文档：功能已实现。本文描述当前引擎、协议与界面；历史设计取舍见 [DECISIONS.md](DECISIONS.md)。

## 场景

| 场景 | 设备侧行为 | 引擎需要 |
| --- | --- | --- |
| 原始整包下发 | 自行消费字节流 | 限速，可分片也可整包，无 ACK |
| bootloader 固件上传 | 收一包写 flash，回 ACK/NACK | 分包、封装、ACK 流控、重试、CRC |
| 鲁棒性压测 | 被动接收 | 循环、变速、错误注入 |
| 断点续传 | 掉线或复位后从指定偏移继续 | `startOffset` 与 seq 对齐 |

串口没有传输层可靠性，进度条背后的推进必须由 ACK 或实际写入字节驱动，不能按「写完即 100%」处理。

## 界面

入口在发送框的 📎 按钮与拖拽。一次下发只产生一条 TX 文件气泡，不按包刷屏：

```
┌─────────────────────────────────────────┐
│ TX ▸  14:32:05.120   📎 firmware.bin    │
│                     262,144 B           │
│ ┌─────────────────────────────────────┐ │
│ │██████████████░░░░░░░░░░░░  54%      │ │
│ └─────────────────────────────────────┘ │
│ 512/1024 包 · 12.4 KB/s · ETA 9s        │
│                     ⏸ ⟲ ⏹ ↻ 详情        │
└─────────────────────────────────────────┘
```

`FileTransferDialog` 负责文件、预设、分包、限速、协议、鲁棒性与错误注入配置。预设包括原始整包、STM32 ISP、ESP32、压测与自定义。`StatusBar` 在有活跃下发时显示紧凑进度条。

## 架构

```
┌─ UX ────────────────────────────────────────────┐
│ FileTransferDialog      FileTransferBubble      │
└──────────────────┬──────────────────────────────┘
                   │ start / pause / resume / abort
┌─ 引擎 ───────────▼──────────────────────────────┐
│ transfer store                                   │
│   ├─ utils/transfer/chunk-source.ts   随机切片读 │
│   ├─ utils/transfer/chunk-framer.ts   封装       │
│   ├─ utils/transfer/rate-limit.ts     限速       │
│   └─ utils/transfer/ack.ts            ACK 判定   │
└──────────────────┬──────────────────────────────┘
                   │ serial.sendRaw / serial.onData
┌─ 传输 ───────────▼──────────────────────────────┐
│ serialport / Web Serial / TCP / RTT / pty        │
└─────────────────────────────────────────────────┘
```

引擎不直接持有驱动，只经 `serial.sendRaw()` 与 `serial.onData()` 工作，因此对传输类型无感。文件通过 `fileSource(file)` 分片读取，内存占用与 `chunkSize` 同量级，不随文件大小增长。单测用 `memorySource(bytes)` 提供同语义的内存源。

## 类型

```ts
type TransferStatus = 'queued' | 'sending' | 'paused' | 'completed' | 'aborted' | 'error'
type ChunkFraming = 'raw' | 'len-prefix' | 'seq-crc'
type AckMode = 'any' | 'byte' | 'echo-crc'

interface FileTransferConfig {
  chunkSize: number
  interChunkDelay: number
  bytesPerSecond: number
  retries: number
  framing: ChunkFraming
  chunkSuffix: LineEnding
  waitForAck: boolean
  ackMode: AckMode
  ackByte: number
  ackTimeout: number
  startOffset: number
  repeat: number
  logEachChunk: boolean
  injectCorruptEveryN: number
  injectSkipAckEveryN: number
}
```

`Message` 增加 `kind?: 'frame' | 'file' | 'divider'` 与 `transferId`。文件气泡本身不存进度，进度从 transfer store 读取，避免每帧修改不可变的消息快照。

## 调度

单个活跃下发对应一个 async pump：

```
while 未完成且未中止
  ├─ 等待 resume 闸门（暂停时阻塞）
  ├─ 按 startOffset 与 seq 取下一片
  ├─ 按 framing 封装，必要时注入错误
  ├─ 写出发送；waitForAck 时等待 ACK
  ├─ 成功则推进 sent 与 seq，失败则重试或终止
  ├─ 按限速规则等待
  └─ 每帧最多刷新一次 UI 状态
```

暂停用可 resolve 的 Promise 闸门实现，恢复时 resolve；中止置标志位并释放闸门。

## 限速

两个旋钮，实际等待取更严者：

- `interChunkDelay`：每包后的固定延时，适合 bootloader。
- `bytesPerSecond`：按已发字节与理论进度计算差额，超前时 sleep。

字节速率与波特率作用在不同层：

```
应用层                OS 缓冲             UART              设备
write(64B)  ──────▶  按波特率出队  ───▶  线路 bit 流  ───▶  消费
   ↑
bytesPerSecond 限制这里
```

波特率是物理上限，字节速率用来匹配设备处理能力。设备 flash 每秒只能写几十字节时，只靠波特率会把 OS 缓冲灌满并丢包。对话框会显示当前串口参数对应的字节速率上限，超过时提示以波特率为准。

## 封装

| framing | 线格式 |
| --- | --- |
| `raw` | `payload` |
| `len-prefix` | `[len LE16]` + payload |
| `seq-crc` | `[seq LE16][len LE16]` + payload + `[crc16 LE16]` |

`chunkSuffix` 在封装后追加。CRC 来自 `src/utils/codec/checksum.ts`，与发送校验和共用实现。

## ACK 与重试

`waitForAck=true` 时：

| 模式 | 判定 |
| --- | --- |
| `any` | 收到任意字节即成功 |
| `byte` | 收到 `ackByte`（默认 0x06）成功，收到 NACK（0x15）立即重试 |
| `echo-crc` | 设备回吐两字节小端 CRC，与期望值比对 |

`echo-crc` 模式对首字节 0x15 设了宽限窗口 `min(ackTimeout/2, 50ms)`：CRC 低字节可能恰好等于 0x15，立即判失败会误伤正常应答。窗口内收到第二字节则按 CRC 比对，窗口结束才判定 NACK。`byte` 模式收到 0x15 立即判失败重试，没有宽限。

失败时按 `retries` 重发同一包，seq 不变，设备可以按 seq 去重。重试耗尽后状态置 `error` 并记录 `failedChunk`。ACK 订阅只在下发期间存在，结束即退订。

## 续传、循环与错误注入

- `startOffset` 决定起始切片与 seq，用于设备复位后的续传。
- `repeat > 0` 时完成一轮后重置 sent 与 seq，继续下一轮，界面显示轮次。
- `injectCorruptEveryN` 每 N 包翻转 CRC，触发设备 NACK。
- `injectSkipAckEveryN` 每 N 包忽略设备 ACK，触发超时重试。

后两项默认关闭，仅用于验证设备侧错误恢复。

## 生命周期

- `watch(serial.connected)`：断线时中止活跃下发，状态置 `error`，气泡标注连接断开。
- 同一时刻只允许一个活跃下发，串口是独占资源。
- 历史记录保留最近 20 条，支持重发。
- 进度字段用普通变量累积，每帧最多 `triggerRef` 一次；速率用指数移动平均平滑。

## 接入点

| 文件 | 职责 |
| --- | --- |
| `src/stores/transfer.ts` | pump、状态机、ACK、重试、续传、循环、错误注入 |
| `src/utils/transfer/chunk-source.ts` | 内存源与文件源的随机切片抽象 |
| `src/utils/transfer/chunk-framer.ts` | 分片与三种封装 |
| `src/utils/transfer/rate-limit.ts` | 包间延时与字节速率 |
| `src/utils/transfer/ack.ts` | NACK 字节、LE16、echo-crc 判定 |
| `src/stores/serial.ts` | `sendRaw`，文件引擎与重发共用 |
| `src/stores/messages.ts` | `addFileTransfer` 生成文件气泡 |
| `src/components/FileTransferDialog.vue` | 配置、预设、文件选择 |
| `src/components/FileTransferBubble.vue` | 进度与操作 |
| `src/components/StatusBar.vue` | 活跃下发的紧凑条 |

## 已知限制

| 项 | 说明 |
| --- | --- |
| 单活跃下发 | 串口独占，队列与并发留待后续 |
| 写入背压 | `driver.write` 返回即视为 OS 接收，未做逐包背压 |
| 哈希预览 | 对话框显示文件名与大小，SHA-256 预览未实现 |
| 续传声明帧 | 靠 `startOffset` 与 seq 表达，不发专门声明帧 |
| 进度精确性 | 原始模式按写入字节，ACK 模式按已确认字节 |

## 测试

纯逻辑与 store 各有 spec：`chunk-framer.spec.ts`、`rate-limit.spec.ts`、`ack.spec.ts`、`chunk-source.spec.ts`、`transfer.spec.ts`。覆盖三种封装的字节布局、末包、限速差额、`byte` 与 `echo-crc` 两种 ACK 判定、NACK 与 CRC 0x15 碰撞、重试耗尽、错误注入、异常兜底，以及文件源与内存源的字节一致。
