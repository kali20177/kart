# 多会话布局

> 现状文档：已实现。根级 dockview 承载会话面板，每个会话内部再挂一个 dockview 承载四个视图。早期 `v-show` 标签页方案见 [DECISIONS.md](DECISIONS.md)。

## 布局

```
┌ MenuBar ────────────────────────────────────────────────────────────────┐
├ 会话标签条 ─────────────────────────────────────────────────────────────┤
│ [会话1 ●COM5] [会话2 ○RTT] [＋]                                          │
├──────────────────────────────────────────────────┬──────────────────────┤
│ SessionPane                                      │ QuickCommandsPanel   │
│ ┌ ConnectionBar ───────────────────────────────┐ │ （全局共享，发送到  │
│ │ [端口] [波特率] [连接] [校验和] [解码]        │ │   当前活动会话）     │
│ └──────────────────────────────────────────────┘ │                      │
│ ┌ 内层 dockview ──────────────────────────────┐ │                      │
│ │ [消息][波形][终端][仪表盘][＋]               │ │                      │
│ │                                              │ │                      │
│ │            当前视图面板内容                   │ │                      │
│ └──────────────────────────────────────────────┘ │                      │
│ ┌ StatusBar ───────────────────────────────────┐ │                      │
│ └──────────────────────────────────────────────┘ │                      │
└──────────────────────────────────────────────────┴──────────────────────┘
```

会话面板可以拖到任意位置，也可以并排成多个组。内层视图同样支持拖拽、分栏和关闭。

## 会话面板

- `App.vue` 维护 `sessions` 数组与 `activeSessionId`，`activeSession` 是两者派生的 computed。
- 根级 dockview 的面板 id 为 `session:<id>`。面板切换时 `onDidActivePanelChange` 把 `activeSessionId` 同步到对应会话。
- `SessionTab` 是自定义标签组件，显示连接状态与端口名；`SessionAddAction` 渲染在每组标签条末尾，点「＋」就在该组新建会话。
- 关闭会话时先从 `sessions` 数组移除并注销 MCP 注册表，再 `dispose()`。最后一个会话不允许关闭；数组意外为空时会补建一个新会话，避免界面失去会话上下文。
- 全局区组件（MenuBar、QuickCommandsPanel）通过 `useActiveSession()` 跟随当前活动会话。
- 设置与文件传输对话框记录打开时的会话 `openerSession`，打开后切标签不会改变目标；ASCII 表不绑定会话，插入始终作用于当前活动会话。

## 会话内的四个视图

`SessionPane` 内部再挂一个 dockview，面板固定为四个：

| 面板 | 内容 |
| --- | --- |
| `messages` | 消息列表与发送框，默认打开 |
| `waveform` | 实时波形，默认打开 |
| `terminal` | xterm 终端，默认打开 |
| `dashboard` | 解码字段仪表盘，从「＋」菜单按需打开 |

- `ViewTab` 负责标签外观与活动态，`ViewAddAction` 提供「＋」菜单，已打开的面板显示 ✓，未打开的显示＋，选中后聚焦或新建。
- 布局按端口持久化到 `kart:view-layout:v2:<port>`（未选端口时用 `default`），400ms 防抖；端口切换时重新载入对应布局。
- 内外两层 dockview 都用 `default-renderer="always"`，隐藏面板保持挂载，波形缓冲、终端会话和仪表盘状态都不会因为切视图而丢失。

## 状态归属

| 状态 | 归属 | 持久化 |
| --- | --- | --- |
| 编码、帧策略、缓冲上限、波形参数、终端字体、自动重连等 | 全局 settings | 全局 |
| 快速命令 | 全局 commands store | 全局 |
| serial、messages、pause、waveform、recorder、transfer、terminal、dashboard | 每个会话一套工厂实例 | 不持久化 |
| 校验和配置 | `session.checksum` | 按端口 |
| 帧解码配置 | `session.decoder` | 按端口 |
| 仪表盘 widget | dashboard store | 按端口 |
| 视图布局 | 内层 dockview | 按端口 |
| 发送框草稿与 ASCII/HEX 模式 | 会话内 | 不持久化 |
| 右侧命令栏宽度 | App | localStorage |
| 右侧命令栏折叠态 | App | 仅内存 |
| 端口参数 | 会话内存 | 只读兼容旧 `portOptions` |

## 组件如何取得会话

| 位置 | 接口 | 说明 |
| --- | --- | --- |
| `SessionPane` 子树内 | `useSession()` | 取当前标签对应的会话 |
| 全局区组件 | `useActiveSession()` | 取活动会话的 ref，切标签自动跟随 |
| 根层对话框 | `openerSession` prop | 绑定打开对话框时的会话 |
| 会话标签组件 | `useSessions()` | 读取会话数量与序号 |
| 新建会话按钮 | `useNewSessionHandler()` | 回调带回所在 dockview 组 |
| 端口下拉 | `useOccupiedPorts()` | 禁用被其他会话占用的端口 |

## 验证

`npm run verify:dockview` 用 Playwright CDP 驱动 Electron，覆盖新建、并排、关闭与视图标签切换；活动会话切换后的全局操作跟随只在手动验证里检查。手动验证重点四项：两个会话连接不同端口后数据互不串；切标签后各会话状态保留；关闭非活动会话不影响其他会话；最后一个会话的关闭按钮不可用。
