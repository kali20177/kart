# 入站 MCP 服务器

> 现状文档：已实现。外部 AI 客户端通过 streamable-http 连接正在运行的 Kart，读写会话数据。

## 目标与边界

- 复用 Kart 的会话能力：枚举端口、连接或断开、发送字节与文本、执行快速命令、暂停与清空。
- 共享同一份会话状态：工具直读渲染进程的 store，与界面看到的数据一致。
- 会话容器归用户：AI 不创建会话面板，只能在已有会话上操作。
- 本地访问：只绑 `127.0.0.1`，所有请求需要 Bearer token。

## 架构

```
┌─ AI 客户端 ─────────────────────────────────────┐
│ streamable-http + Authorization: Bearer <token> │
└────────────────────┬────────────────────────────┘
                     │ http://127.0.0.1:<port>/mcp
┌─ 主进程 McpServer ─▼────────────────────────────┐
│ @modelcontextprotocol/sdk                       │
│ 鉴权 → 模式 gate → list_tools 直接答契约         │
│ call_tool ──▶ McpBridge                         │
└────────────────────┬────────────────────────────┘
                     │ mcp:tool-call { callId, tool, args }
┌─ 渲染进程 ──────────▼───────────────────────────┐
│ src/mcp/session-registry.ts   会话 Map           │
│ src/mcp/registry.ts           createMcpToolRegistry().handle()
│ src/mcp/contract.ts           15 个工具定义      │
└─────────────────────────────────────────────────┘
                     │ mcp:tool-result { callId, ok, result | error }
```

主进程只负责传输、鉴权与桥转发，工具实现全部在渲染进程。原因是会话数据面在渲染进程，复制一份到主进程会形成第二份状态，与界面漂移。

## 工具集

定义在 `src/mcp/contract.ts`，主进程与渲染进程各自 import，`list_tools` 不依赖渲染进程启动。

| 读工具（8） | 说明 |
| --- | --- |
| `list_serial_ports` | 可用串口与占用状态 |
| `list_sessions` | 会话列表与连接、解码、统计摘要 |
| `get_session_status` | 单会话详情 |
| `get_recent_messages` | 最近帧，支持 ASCII/HEX 与解码字段 |
| `search_messages` | 复用现有搜索逻辑，limit 上限 100 |
| `get_waveform` | 波形通道与点列，上限 5000 |
| `get_dashboard` | 解码字段最新值与最近一帧 |
| `list_quick_commands` | 快速命令 id 与名称 |

| 写工具（7） | 说明 |
| --- | --- |
| `connect_serial` | 在已有会话上打开串口，与 ConnectionBar 同链路 |
| `disconnect` | 断开连接 |
| `send_bytes` | 原样发送字节 |
| `send_string` | 按会话编码发送文本，可选行尾 |
| `run_quick_command` | 复用命令的占位符、循环与校验和逻辑 |
| `set_paused` | 切换暂停 |
| `clear_messages` | 清空消息 |

工具描述里写明数值上限，实现侧再做 clamp。帧统一返回 HEX 字符串，可选 ASCII 与解码字段。

## 鉴权与模式

| 项 | 规则 |
| --- | --- |
| 绑定地址 | 只绑 `127.0.0.1` |
| 鉴权 | 包括 DELETE 在内的每个请求都校验 `Authorization: Bearer <token>`，失败返回 401 |
| token 生成 | 设置为空时，每次启动生成 24 字节随机值，不落盘，重启失效 |
| 静态 token | 用户可写入设置，便于客户端长期配置；「重新生成」会清空并重启 |
| 模式 | `off` / `read-only` / `read-write`，默认 `off` |
| 写门禁 | `read-only` 下调用带 `write` 标记的工具直接返回权限错误 |
| 连接确认 | `confirmConnect` 打开时，`connect_serial` 与 `disconnect` 都先弹确认框 |

token 走 Authorization 头，不依赖 cookie，天然避开 CSRF。只绑 loopback 仍要鉴权，因为本机其他进程也能访问 loopback。

## 桥协议

```
主进程 call_tool
  ├─ 分配递增 callId，写入 pending Map（resolver + 15s 计时器）
  └─ webContents.send('mcp:tool-call', { callId, tool, args })

渲染进程
  ├─ registry.handle(tool, args)
  └─ ipcRenderer.invoke('mcp:tool-result', { callId, ok, result | error })

主进程
  ├─ 按 callId 清理计时器并返回结果
  ├─ 超时返回 internal error，渲染进程崩溃时 server 本体仍存活
  └─ 超时后到达的 callId 静默丢弃
```

pending Map 支持并发调用。当前只支持单窗口；多窗口需要把桥定向到具体 `webContents`，尚未实现。

## 会话注册表

`src/mcp/session-registry.ts` 是一个模块级 `Map<number, Session>`。`App.vue` 创建会话时注册，`dispose()` 时注销。工具用 `sessionId` 路由，取不到时返回「会话不存在」。组件树的 `useSession()` 注入拿不到模块级 registry，所以需要这份独立注册表。

## 设置与界面

```ts
mcp: {
  mode: 'off' | 'read-only' | 'read-write'
  port: 19281
  token: string          // 空 = 每次启动随机
  confirmConnect: boolean
}
```

`useMcpServer()` 监听 `settings.mcp`，模式为 `off` 时停止，非 off 时确保运行；端口、模式或 token 变化时先停后起。启动失败写入 `error`，由设置面板展示，不抛未处理异常。

设置面板的「AI」页包含模式、端口、运行状态、URL、token 复制与重新生成、客户端配置复制、连接前确认。App.vue 通过 MenuBar 的插槽在服务运行时显示 MCP 小徽标。

## 安全与审计

- 每次工具调用写主进程日志，记录工具名与成功/失败结果；失败时附错误信息。
- AI 的连接状态实时显示在 ConnectionBar，与用户手动连接没有区别。
- 不做会话创建，不做解码器热改，不开放录制与文件下发启停。

## 测试

| 层 | 覆盖 |
| --- | --- |
| 契约 | `src/mcp/contract.spec.ts`：名称唯一、schema 合法、写标记 |
| 注册表 | `src/mcp/registry.spec.ts`：mock 会话下的读写与截断 |
| 主进程 | `src/main/McpServer.spec.ts`、`src/main/mcp-bridge.spec.ts`：鉴权、读写 gate、超时、并发、过期 callId |
| 端到端 | `npm run verify:mcp`：`KART_MOCK=1` 下用 fetch 直连，验证 `list_sessions`、`send_string`、`get_recent_messages` |

## 未实现

- `create_session`、TCP/RTT 驱动的 AI 连接、流式 notifications、resources。
- 多窗口桥路由。
- 局域网访问与白名单。
