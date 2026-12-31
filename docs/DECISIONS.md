# 决策记录

本文件收已落地设计里不再沿用的方案、被否选项和取舍理由。设计文档只描述当前形态，过程留在这里。新增条目按主题追加，不改旧条目。

## 会话与布局

### 内层布局默认三面板

- 采用：默认打开消息、波形、终端，仪表盘从「＋」菜单按需打开；v2 布局键作废 v1 时期保存的四面板布局。
- 原因：仪表盘占满视图区过大，多数会话用不到。

### 多会话布局：v-show 标签页改为根级 dockview

- 采用：根级 dockview 承载会话面板，每个会话内部再嵌一个 dockview，承载消息、波形、终端、仪表盘四个面板。
- 被否：App.vue 手写标签条，每个会话用 `v-show` 切换。原因：停靠、并排、拖拽、跨组移动都要自己实现，dockview 已经提供；`v-show` 方案也无法表达多组并排。
- 遗留：`provideSession` 仍按会话子树注入；全局区组件改用 `useActiveSession()`。

### 会话 store：每会话独立 Pinia 实例改为工厂加 reactive

- 采用：`createSession()` 调用 `createXxxStore(deps)` 工厂创建 8 个会话 store，用 `reactive()` 包装，`effectScope` 统一销毁。
- 被否：每个会话一套独立 Pinia store。原因：会话可以在组件树之外创建和销毁，工厂注入依赖也更利于单测。
- 保留：settings、commands 仍是全局 Pinia；`stores/singletons.ts` 保留测试与兼容用单例。

### 端口参数落盘：每次修改写 localStorage 改为只读初始化

- 采用：多会话后停止写 `portOptions`，只保留首次读取，兼容旧数据。
- 被否：继续自动落盘。原因：多个会话同时改端口参数时，无法判断哪次写入代表用户意图。

## 串口与传输

### 同端口二次打开：拒绝

- 采用：`SerialPortManager.open()` 对已在 `_ports` 里的 path 直接拒绝，错误文案为「串口已被占用: path」。
- 被否：复用已有连接或隐式关闭旧连接。原因：物理设备同时只能被一个句柄持有，复用会掩盖两个会话争用同一端口的矛盾。

### IPC 事件载荷：对象

- 采用：`{ path, data }` 与 `{ path, msg }`。
- 被否：裸字节加额外 channel。原因：结构化克隆可以直接传 `Uint8Array`，对象比元组可读，单 channel 少一次订阅。

### `serial:is-open`：删除

- 原因：全仓没有消费方，驱动接口也没有对应方法，保留只会增加需要同步的签名。

## 终端

### 渲染与解析：自研改为 xterm.js

- 采用：`@xterm/xterm` 加 `@xterm/addon-fit`，terminal store 只做字节流解码与写入的薄桥。
- 被否：继续补齐自研 cell grid 与 ANSI 解析。原因：vim/nano 需要的 alt-screen、滚动区域、插入删除行、CPR/DA 应答、括号粘贴、鼠标上报，手写量接近重写一个终端模拟器。
- 代价：bundle 增加约 1MB；droppedLines 只能近似；GBK 需要自行流式解码。

### 输入模式：char 默认

- 采用：char 直通为默认，line 模式用于不回显设备。
- 被否：默认 line。原因：嵌入式 Linux console 与 Letter Shell 都是设备侧行编辑，char 才符合物理终端模型。

## 文件下发

### 限速与波特率的关系

- 采用：`bytesPerSecond` 是应用层节流，波特率是物理层上限，实际速度取两者较小值。
- 被否：只靠波特率。原因：设备 flash 写入速度通常远低于线路速度，瞬间灌满 OS 缓冲会导致设备丢包。

### 原设计假设「阶段 1 Mock 立即返回、阶段 2 才受波特率约束」

- 现状：所有驱动都已接入，这个阶段划分不再成立；限速逻辑对驱动无感。现行说明见 [file-transfer-design.md](file-transfer-design.md)。

### CRC 模块位置

- 采用：`src/utils/codec/checksum.ts` 提供 CRC16-Modbus、CRC32、SUM8、XOR8，文件下发与发送校验共用。
- 被否：独立的 `src/utils/crc.ts`。原因：同一套校验算法不应有两份实现。

## 主题

### 单态主题

- 采用：每个主题文件只定义一种配色，用 `isDark` 标记明暗。
- 被否：一个主题内保存 light/dark 两套 token。原因：偏科主题（OLED HUD、复古终端）没有对应的另一态，双态会强迫填凑数配色。

### 「跟随系统」：不做

- 原因：多主题后，系统明暗切换没有自明的目标主题。将来若恢复，需要 `themeMode` 字段与 `matchMedia` 解析。

### 像素字体：VT323 改为 Departure Mono

- 原因：VT323 在西文与中文混排时基线不稳，统一为 Departure Mono。

## 仪表盘

- 阈值 `warnLow/warnHigh` 已在 store 与判定函数中支持，表单未暴露，保留为扩展位。
- 文本行数值作为第二数据源未实现；绑定模型目前只有 `decoderId`/`fieldName`/`index`，`source` 仅是后续设想。

## 自升级

### 选型：electron-updater

- 被否：Electron 内置 `autoUpdater`。原因：只支持 macOS 和 Windows，不支持 Linux，且与 GitHub Releases 没有原生集成。
- 被否：Gitee Releases。原因：单文件 100MB 限制，AppImage 和 dmg 可能超出。

### macOS 无签名：手动下载兜底

- 采用：下载或安装失败时展示「手动下载」，`autoInstallOnAppQuit` 在 darwin 置 false。
- 未完成：Apple Developer 签名与公证；P2 的自动检查开关、channel、镜像 provider。
- 被否：为了自动更新强行做未签名安装。原因：Squirrel.Mac 要求 Developer ID 签名，未签名安装会在 Gatekeeper 处失败。

## MCP

### 服务端在主进程，工具实现在渲染进程

- 被否：渲染进程直接监听 HTTP，沙箱不允许；主进程复制一份数据面，会形成第二份状态并与 UI 漂移。
- 采用：主进程负责传输、鉴权、桥转发，工具 handler 直读会话 store。

### 鉴权：Bearer token

- 被否：只绑 loopback 不加鉴权（Lissio 做法）。原因：本机其他进程也能访问 loopback，串口写操作需要有凭据。

### 设计期接口与实现的差异

设计稿里的 `mcp:event`、`sessions.ts`、`registerMcpTool`、`settings.mcp.enabled` 均未按原样落地。实际接口是 `getState/start/stop/onToolCall` 请求应答、`src/mcp/session-registry.ts`、`createMcpToolRegistry()`，`settings.mcp` 没有 `enabled` 字段。当前契约以源码与 [mcp-design.md](mcp-design.md) 为准。

## 工程

### 耦合检查进入 CI

`check:coupling` 使用 dependency-cruiser，规则见 `.dependency-cruiser.cjs`。2026-09-18 的审计与整改快照见 [history/module-coupling-audit-2026-09-18.md](history/module-coupling-audit-2026-09-18.md)。

### 测试文件后缀统一 `.spec.ts`

原因：Vitest 默认同时匹配 `.spec` 与 `.test`，混用会让「全仓有多少测试」无法用一条 glob 回答。
