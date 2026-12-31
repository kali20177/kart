# CLAUDE.md

本文件为 Claude Code 与 ZCode 在此仓库工作的指引。项目事实以源码为准，设计文档在 `docs/`。

## 常用命令

| 命令 | 用途 |
| --- | --- |
| `npm run dev` | Vite 开发服务器，`localhost:5273`，浏览器形态 |
| `npm run build` | 类型检查加生产构建（`vue-tsc --noEmit && vite build`） |
| `npm run typecheck` | 只做类型检查 |
| `npm test` | Vitest 单次运行 |
| `npm run test:watch` | watch 模式 |
| `npm run lint` / `lint:fix` | ESLint |
| `npm run electron:dev` | Electron 开发模式，含 HMR；主进程改动重启、预加载改动触发页面重载 |
| `npm run electron:build` | 渲染层与主进程两套类型检查、构建、electron-builder 打包，输出 `release/` |
| `npm run preview` | Vite 预览生产构建 |
| `npm run electron:preview` | 构建后用 Electron 直接运行，不打包 |
| `npm run verify:terminal` | Playwright 无头 Chrome 直连 5273 验证终端视图 |
| `npm run verify:pty` | 用 node-pty 启动真实 shell，验证 vim 全屏 |
| `npm run verify:dockview` | 验证多会话布局 |
| `npm run verify:mcp` | 验证入站 MCP 服务器 |
| `npm run check:coupling` | dependency-cruiser 模块耦合检查 |

`scripts/` 下还有主题、启动页、Modbus、波形等专项验证脚本，按需直接 `node` 运行。

## 视觉委派

主模型可能不具备视觉能力。涉及图片、截图或图像内容的任务，一律通过 Agent 工具调用 `vision` 子代理，把图片路径传给它，由它描述后再继续。主模型不要直接 Read 图片。

## 项目概览

面向嵌入式调试的串口工具。Vue 3 单页应用，同一份渲染层代码支持浏览器与 Electron。浏览器使用 Web Serial，Electron 使用 serialport 原生库，打包覆盖 Windows、macOS、Linux。

| 维度 | 选型 |
| --- | --- |
| 框架 | Vue 3 `<script setup>` |
| 构建 | Vite 5、TypeScript strict、`@/` 指向 `src/` |
| 桌面 | Electron 31、vite-plugin-electron、electron-builder |
| 状态 | settings 与 commands 用 Pinia；会话状态用工厂函数加 `reactive()` |
| 布局 | dockview 与 dockview-vue（样式取自 dockview-core） |
| UI | Naive UI，zhCN |
| 国际化 | vue-i18n，预编译，CSP 下不用 `unsafe-eval` |
| 终端 | xterm.js 与 addon-fit，本地 shell 验证用 node-pty |
| 波形 | uPlot |
| 虚拟滚动 | vue-virtual-scroller |
| 测试 | Vitest、jsdom、Vue Test Utils、Playwright CDP |
| 升级 | electron-updater |
| AI 接入 | `@modelcontextprotocol/sdk` |

## 架构

### 进程边界

```
┌─ 渲染进程（Vue 3）──────────────────────────────┐
│ App、组件、会话 stores、主题、解码器、MCP 工具表  │
└──────────────────┬──────────────────────────────┘
                   │ window.electron.*（contextBridge）
┌─ 预加载 ─────────▼──────────────────────────────┐
│ serial、tcp、pty、recorder、log、persist、        │
│ updater、menu、mcp、platform                     │
└──────────────────┬──────────────────────────────┘
                   │ ipc invoke 与事件
┌─ 主进程（Node）───▼──────────────────────────────┐
│ SerialPortManager、TcpManager、PtyManager        │
│ JsonStore、menu、logger、Updater、McpServer      │
└─────────────────────────────────────────────────┘
```

渲染进程不直接接触原生库。主进程与预加载只复用 `src/utils/`、`src/types.ts` 与 `src/mcp/contract.ts` 这类无副作用模块，不 import 渲染层组件或会话代码。

### 传输接口

`src/types.ts` 的 `IoTransport` 是统一契约。端点用字符串标识，接收用 `onData(cb)` 订阅并返回取消函数。信号线方法 `getSignals`、`setSignals`、`setBreak` 是可选扩展：TCP 与 RTT 不实现，pty、mock 与 unsupported 有实现，界面只对 TCP/RTT 隐藏。

| 类型 | 文件 | 环境 | 说明 |
| --- | --- | --- | --- |
| `serialport` | `src/serial/SerialPortDriver.ts` | Electron | 经 IPC 使用主进程 serialport，返回真实端口名 |
| `webserial` | `src/serial/WebSerialDriver.ts` | 浏览器 | Web Serial API，需要安全上下文与用户授权 |
| `tcp` | `src/serial/TcpDriver.ts` | Electron | TCP 客户端，主进程 `net` |
| `rtt` | `src/serial/RttDriver.ts` | Electron | 复用 TCP 通路，type 标记为 `rtt`；默认端口 19021，服务端由用户外部启动 |
| `mock` | `src/mock/MockSerialSource.ts` | 任意 | `?mock` 或 `KART_MOCK=1` 触发，场景包括 AT、二进制帧、压测、Modbus、shell |
| `pty` | `src/serial/PtyDriver.ts` | Electron | node-pty 启动本地 shell，`?pty` 或 `KART_PTY=1` 触发 |
| `unsupported` | `src/serial/UnsupportedDriver.ts` | 不兼容浏览器 | 占位驱动，配合 `IncompatibleBrowser` 遮罩 |

用户可切换的传输类型是 `serial`、`rtt`、`tcp`（浏览器生产环境只有 `serial`）。`serial` 内部再按环境解析后端。`resolveDriverType` 的优先级：

```
?pty → ?mock → Electron（serialport）→ 非安全上下文（unsupported）
     → Web Serial 可用（webserial）→ 兜底 unsupported
```

pty 与 mock 是显式验证参数，打包产物同样可解析，不要求 DEV。普通用户不带参数启动 Electron 时不会落到 mock。

### 会话与视图

```
根 dockview
  └─ SessionPane（每个会话一个面板，id = session:<id>）
       ├─ ConnectionBar
       ├─ 内层 dockview：messages / waveform / terminal / dashboard
       └─ StatusBar
```

- `App.vue` 维护 `sessions` 与 `activeSessionId`，根级 dockview 承载会话面板。
- 每个 `SessionPane` 是独立子树，用 `provideSession()` 注入自己的会话。会话面板可拖动、并排、跨组移动。
- 内层 dockview 注册四个视图，默认打开消息、波形、终端，仪表盘从「＋」菜单按需打开；布局按端口持久化，键为 `kart:view-layout:v2:<port>`。`default-renderer="always"` 保证隐藏面板不卸载，波形缓冲、终端会话与仪表盘状态都保留。
- `createSession()` 在 detached `effectScope` 里组装 8 个会话 store：serial、messages、pause、waveform、recorder、transfer、terminal、dashboard。store 由工厂函数加依赖注入创建，用 `reactive()` 包装；`src/stores/singletons.ts` 只包装 messages、pause、waveform、serial 四个测试与兼容用单例；recorder 与 transfer 的包装在各自模块，dashboard 与 terminal 没有单例。
- settings 是全局共享的同一个 proxy；commands 是全局 Pinia。
- 全局区组件（MenuBar、快速命令面板）用 `useActiveSession()` 跟随活动会话；根层对话框记录打开时的 `openerSession`。
- 被其他会话占用的端口由 `provideOccupiedPorts()` 下发，ConnectionBar 禁用并标注。

### 数据流

```
driver.onData（Uint8Array）
      │
      ├─▶ serial store
      │     ├─▶ messages store
      │     │     ├─ FrameSplitter 切帧
      │     │     ├─ decoder（field / modbus-rtu）产出 fields
      │     │     └─ onDecode 广播 ─▶ dashboard store
      │     ├─▶ waveform store（文本行解析，时钟按传输域）
      │     ├─▶ terminal store（流式解码后写入 xterm）
      │     └─▶ recorder store
      └─▶ 统计与状态栏
```

字节只存一份 `Uint8Array`，ASCII 与 HEX 视图按需派生。高频数据经 `requestAnimationFrame` 批处理进入 messages store。

### 目录结构

```
src/renderer.ts          渲染层入口：createApp、Pinia、i18n、日志、首帧主题
src/App.vue              根布局：根 dockview、主题、右侧命令栏、全局对话框
src/session/             会话工厂、校验和配置、按端口持久化接线
src/stores/              10 个 store 模块 + singletons.ts（测试与兼容单例）
src/decoders/            解码器注册表与内置解码器（field、modbus-rtu）
src/serial/              传输驱动、注册表、类型判定
src/mcp/                 MCP 工具契约、渲染端注册表、会话注册表
src/mock/                模拟数据源与场景
src/composables/         useSession、useTheme、useUpdater、useMcpServer、useSendHistory 等 9 个
src/components/          30 个 Vue 组件
src/themes/              主题注册表、类型、迁移、终端配色、5 套内置主题
src/locales/             zh-CN、en-US
src/styles/              tokens、base、glass、fonts、dockview、themes/*.css
src/utils/               纯工具，按领域分目录
src/main/                Electron 主进程
src/preload/             预加载桥
```

`src/utils/` 的领域目录：

| 目录 | 内容 |
| --- | --- |
| `codec/` | hex、encoding、checksum、ascii-table、message-format |
| `transfer/` | chunk-source、chunk-framer、ack、rate-limit |
| `waveform/` | waveform-clock、waveform-parser、text-parser、export-waveform-csv |
| `session/` | search、command-vars、composer、frame-splitter、connect-hint、terminal-hint、reconnect、record-directory |
| `export/` | export-csv、export-json |
| `device/` | baud、usb-vendors |

根目录保留通用原语：storage、persist、logger、log-level、size、download、file-writer、fonts、updater、knowledge-base、dockview-events、dockview-theme。

### 组件与 store

| 组件 | 主要依赖 |
| --- | --- |
| `App.vue` | 根 dockview、settings 与 commands 全局 store、useTheme、useMcpServer |
| `SessionTab` | useSessions、useConnbarCollapse、useConnectFailure |
| `SessionAddAction` | useNewSessionHandler |
| `SessionPane` | useSession、内层 dockview、ViewTab、ViewAddAction |
| `ConnectionBar` | serial、recorder、解码与校验弹窗 |
| `MessagePanel`、`MessageList`、`MessageBubble`、`FileTransferBubble` | messages、transfer、dashboard（字段加为 widget）、codec 与 session 工具 |
| `TerminalPane` | terminal、serial、settings、useTheme |
| `TerminalInput` | serial、terminal、useSendHistory |
| `DashboardPane` | dashboard、session.decoder |
| `InputComposer`、`SendHistoryPopover` | serial、settings、useSendHistory |
| `QuickCommandsPanel` | commands、serial（经 useActiveSession） |
| `SettingsModal` | settings、serial、mcp 状态 |
| `DecoderSettingsModal` | 解码器注册表、session.decoder |
| `ChecksumSettingsModal` | session.checksum、解码器完整性能力位 |
| `StatusBar` | serial、messages、transfer、settings、recorder |
| `WaveformChart` | waveform、settings、pause、serial、useTheme、ViewEmptyState |
| `ExportDialog` | messages、settings、serial |
| `FileTransferDialog` | serial、transfer |
| `AsciiTable` | ascii-table |
| `KnowledgeBaseModal` | knowledge-base |
| `MenuBar` | settings、commands、useUpdater、useActiveSession、menu 桥 |
| `UpdateDialog` | useUpdater、useSessions（重启前的录制/下发检查） |
| `IncompatibleBrowser` | 驱动判定结果 |
| `ViewTab`、`ViewAddAction` | 内层 dockview 结构 |

允许组件直连全局单例 store 与 store 模块导出的纯函数、常量、类型。会话级 store 实例必须经 `useSession()`。

### 帧分割与存储

帧分割在 `src/utils/session/frame-splitter.ts`，是一个纯逻辑类，支持空闲超时、分隔符、定长三种策略，无定时器，可单独测试。

存储封装在 `src/utils/storage.ts`，同步读写 localStorage。用户数据经 `src/utils/persist.ts` 的 `persistNow` 落盘：同步写 localStorage，异步镜像到浏览器 IndexedDB 的 `kart-persist` 或 Electron 的 `userData/kart-settings.json`，并对超过 1.5MB 的快照给出提醒。布局与临时键仍走同步 `storage`。

## 功能总览

- **多会话**：根 dockview 可停靠、并排；每会话独立驱动与 8 个 store；末会话不可关闭。
- **视图**：每会话内消息、波形、终端、仪表盘四个面板可拖拽分栏；共享空态组件按场景给出下一步提示。
- **收发**：RX/TX 分色气泡，毫秒时间戳、帧间 Δt、校验失败标记；复制、HEX 复制、重发、标注、分隔线；超长帧折叠。
- **ASCII 与 HEX**：原始字节只存一份，切换视图即时重排。
- **搜索**：文本与 HEX 双模式，命中高亮（跨模式只过滤与导航，不内联高亮），上下导航，按当日时间筛选，不支持正则。
- **帧解码**：内置字段布局与 Modbus RTU；异常响应、byteCount 一致性、FC08/22/23/43 等结构化字段；配置按端口持久化。
- **仪表盘**：解码字段驱动，数字表、状态灯、字段总览表；阈值判定是纯函数；暂停时冻结。
- **发送**：行尾、循环、Ctrl/Cmd+Enter 发送、历史翻阅、HEX 容错解析、按会话默认算法计算校验和。
- **校验和**：发送与接收独立配置，按端口持久化；解码器可声明自带完整性校验，避免重复校验误报。
- **信号控制**：DTR、RTS、Break；断开时禁用，重连后重放 DTR/RTS（Break 是 250ms 一次性脉冲，不重放）。
- **自动重连**：物理掉线后固定 2 秒重试，重连前刷新端口；主动断开不重连。
- **TCP 与 RTT**：主进程 TCP 客户端，IPv6 校验，同端点并发用 connId；RTT 复用 TCP 通路，只做客户端。
- **终端**：xterm 渲染，char 直通与 line 本地编辑两种模式，主题配色随全局主题切换。
- **文件下发**：分片、三种封装、限速、ACK 流控、断点续传、循环、错误注入；文件气泡显示进度与速率。
- **快速命令**：增删改、排序、JSON 导入导出、点击发送；每条可覆盖校验和。
- **录制**：原始字节流写入 txt 或 csv，按端口命名，断线自动停止。
- **导出**：TXT、CSV、JSON、Binary；波形 CSV；快速命令 JSON。
- **波形**：uPlot 实时图，多通道自动检测，单游标读值，滚轮缩放与拖拽平移，暂停回看与 CSV 导出。
- **主题**：5 套内置主题，支持用户字体与聊天空背景覆盖。
- **应用自升级**：electron-updater，检查、下载、取消、重启安装；macOS 未签名时走手动下载。
- **入站 MCP**：15 个工具，Bearer token，`off`/`read-only`/`read-write` 三档。
- **帮助**：知识库、快捷键、关于与许可证、日志导出。

## Electron 集成

桌面打包由 vite-plugin-electron 完成，`ELECTRON=true` 打开。普通 `npm run dev` 与 `npm run build` 不设该变量，插件保持惰性。

| 模块 | 职责 |
| --- | --- |
| `src/main/index.ts` | 窗口、IPC 注册、生命周期 |
| `SerialPortManager` | 多端口 Map、占用探测、读写与信号 |
| `TcpManager` | TCP 客户端与 connId |
| `PtyManager` | node-pty 本地 shell |
| `JsonStore` | 设置持久化，防抖 500ms，原子写，退出前刷盘 |
| `Updater` | electron-updater 封装、状态机、启动检查 |
| `McpServer` | streamable-http、鉴权、模式 gate、桥 |
| `mcp-bridge` | callId、pending、15 秒超时 |
| `menu` | macOS 原生菜单模板与 IPC |
| `logger` | 按日轮转文件日志 |

IPC 通道覆盖 `serial:*`、`tcp:*`、`pty:*`、`recorder:*`、`updater:*`、`mcp:*`、`menu:*`、`log:*`、`persist:*`，另有不带前缀的 `toggle-devtools`。预加载暴露 `platform`、`versions`、`toggleDevTools`、`serial`、`pty`、`tcp`、`recorder`、`log`、`persist`、`updater`、`menu`、`mcp`。

- `vite.config.ts` 在 Electron 目标下把 `base` 设为 `'./'`，浏览器下为 `'/'`。
- 主进程与预加载强制输出 CommonJS（`.cjs`）。`package.json` 是 `type: module`，用 ESM 导入 CJS 的 electron 模块会触发互操作错误。
- `electron-builder.json` 输出到 `release/`，Windows NSIS，macOS DMG/ZIP，Linux AppImage/deb。
- macOS 使用原生应用菜单，其他平台由渲染层 MenuBar 自绘。编辑菜单刻意没有 undo/redo，查看菜单没有 reload，原因见「性能与实现注意事项」。

## 环境与排障

Electron 二进制下载、node-pty 编译、terser 压缩、`ELECTRON_RUN_AS_NODE`、Windows 打包、Linux 依赖与页面重载残留句柄，统一见 [docs/troubleshooting.md](docs/troubleshooting.md)。

## 待完成事项

1. 把剩余的 Blob 下载路径换成 Electron `dialog` 与 `fs`。快照导出已经走 dialog，其余下载仍用 Blob。

## 性能与实现注意事项

- **消息列表 bufferLimit**：调大上限不会硬冻结，但每次刷入仍对全部条目做 O(n) 重算。条目达到 5 万到 10 万时会渐进卡顿。要支撑超大缓冲，需要换成固定高度虚拟化或给条目数封顶。
- **gap-timeout 是静默阈值不是帧周期**：默认 20ms，连续流里每次收到字节都会重置计时，必须出现 20ms 空档才切帧，理论帧率上限约 50 帧/秒。压测灌满缓冲时要选分隔符策略。
- **巨型帧**：超过 4096B 折叠为 512B 预览。批量全量渲染前先评估截断策略。
- **波形时钟**：串口域按波特率位时间合成线缆时刻，批内均摊并保留批间空档；TCP 与 RTT 用到达时间。解析器构造时注入 `clock`，未来接二进制协议可复用。
- **页面重载**：reload 后主进程仍持有串口句柄，同端口再开会报占用。原生菜单因此不提供 reload。
- **构建压缩**：必须保持 terser。esbuild 会破坏 xterm 的 `requestMode`。
- **node-pty**：postinstall 会探测并自动重建，不要删除该钩子。

## 设计文档

| 文档 | 内容 |
| --- | --- |
| [multi-session-ui-design.md](docs/multi-session-ui-design.md) | 多会话布局与状态归属 |
| [multi-port-design.md](docs/multi-port-design.md) | 主进程多端口与 IPC 契约 |
| [terminal-mode-design.md](docs/terminal-mode-design.md) | xterm 终端与输入模型 |
| [dashboard-design.md](docs/dashboard-design.md) | 仪表盘数据流与 widget |
| [file-transfer-design.md](docs/file-transfer-design.md) | 文件下发引擎与协议 |
| [theme-system-design.md](docs/theme-system-design.md) | 主题系统与首帧 |
| [mcp-design.md](docs/mcp-design.md) | 入站 MCP 服务器 |
| [upgrade-design.md](docs/upgrade-design.md) | 应用自升级 |
| [module-coupling.md](docs/module-coupling.md) | 耦合规则与当前指标 |
| [DECISIONS.md](docs/DECISIONS.md) | 被否方案与取舍 |
| [troubleshooting.md](docs/troubleshooting.md) | 环境与排障 |
