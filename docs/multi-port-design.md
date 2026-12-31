# 串口多端口并发

> 现状文档：多端口已实现。本文描述主进程、预加载与渲染端驱动的当前契约。

## 目标

一个窗口内多个会话各占一个串口，互不干扰。渲染端的 `IoTransport` 接口不变，每个会话仍然持有一个独立的 `SerialPortDriver`，改动集中在主进程管理与 IPC 路由。

## 结构

```
会话 A                                会话 B
SerialPortDriver                      SerialPortDriver
  _openPath = /dev/cu.A                 _openPath = /dev/cu.B
      │ onData(data, path)                  │
      └──────────────┬──────────────────────┘
                     │ preload 用 Set 转发
              ┌──────▼───────┐
              │  IPC serial:* │  { path, data } / { path, msg }
              └──────┬───────┘
              ┌──────▼────────────┐
              │ SerialPortManager │  Map<path, PortEntry>
              └──────┬────────────┘
                     │ serialport
              /dev/cu.A        /dev/cu.B
```

## 契约

### 主进程 `src/main/SerialPortManager.ts`

| 操作 | 行为 |
| --- | --- |
| `open(path, options)` | `_ports` 中已有该 path 时 reject「串口已被占用: path」；成功后在 `open` 事件里写入 entry 并挂接数据转发 |
| `close(path)` | 先删除 entry 再触发 close，避免把主动关闭误报成掉线 |
| `write(path, data)` | entry 未打开时 reject「串口未打开」 |
| `getSignals(path)` | entry 不存在或未打开时返回全 false |
| `setSignals(path, s)` / `setBreak(path, active)` | entry 不存在时 reject「串口未打开」 |
| 数据与错误 | `webContents.send('serial:data', { path, data })`、`serial:error` 同形 |
| `destroy()` | 遍历并关闭全部端口 |

枚举端口时会做占用探测：KART 自己已打开的端口直接视为可用，其他进程占用的端口标记 `busy`，由 ConnectionBar 禁用。

### 预加载 `src/preload/index.ts`

- `serialDataHandlers` 与 `serialErrorHandlers` 是 `Set`，`onData` / `onError` 返回退订函数。多个驱动实例同时订阅时不会互相覆盖。
- `close` / `write` / `getSignals` 均接收 `portName`。
- 不再提供 `removeListeners` 与 `isOpen`。

### 渲染端 `src/serial/SerialPortDriver.ts`

- `open()` 成功后记录 `_openPath`，`close()` 先置空，防止在途事件误入。
- `onData` / `onError` 的回调按 `path !== _openPath` 过滤，只处理本实例的端口。
- 退订调用各自返回的取消函数，不再全局清空监听器。
- 断连检测链路不变：`onError` 置 `isOpen = false`，serial store 轮询发现后触发重连。

## 竞态处理

| 场景 | 处理 |
| --- | --- |
| 关闭后仍有在途数据 | 主进程推送前查 entry 是否仍打开，渲染端再按 `_openPath` 过滤一次 |
| 两个会话打开同一端口 | 第二个 `open` 直接 reject，错误经 serial store 的 `connect()` 冒到现有提示 |
| 一个会话掉线 | 只有该 path 的驱动收到 error，其他会话不受影响 |
| 窗口关闭 | `SerialPortManager.destroy()` 关闭该窗口的全部端口 |

## 测试

`src/main/SerialPortManager.spec.ts`（28 例）用 mock 的 `serialport` 覆盖多端口并存、同端口拒绝、跨进程占用探测与带 path 的事件载荷。渲染端仍由现有 spec 覆盖驱动工厂与注册表。真实链路验证可选用 `socat` 造虚拟串口对，再在 `electron:dev` 里手测两个会话互发。
