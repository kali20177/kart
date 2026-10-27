# 模块耦合规则与指标

> 现状文档。规则由 `.dependency-cruiser.cjs` 执行，`npm run check:coupling` 已进入 CI。历史审计快照见 [history/module-coupling-audit-2026-09-18.md](history/module-coupling-audit-2026-09-18.md)。

## 当前指标

| 项 | 值 |
| --- | --- |
| 模块数 | 145 |
| 依赖边 | 387 |
| 违规 | 0 |

数字随代码变化，以 `npm run check:coupling` 的实时输出为准。

## 规则

| 规则 | 级别 | 拦截内容 |
| --- | --- | --- |
| `no-circular` | error | 模块循环依赖 |
| `not-to-unresolvable` | error | 无法解析的导入，通常是路径错误或漏装依赖 |
| `no-orphans` | warn | 没有任何模块依赖的孤儿。构建入口 `src/main`、`src/preload`、`src/renderer.ts`、`src/test` 与声明文件除外 |
| `not-to-composables-from-stores-and-utils` | error | `stores/` 或 `utils/` 反向依赖 `composables/` |
| `not-to-session-from-utils` | error | `utils/` 依赖 `session/` |

后两条是层规则，用来防止 UI 组合层与底层工具互相穿透。它们曾经以 warn 起步，整改清零后升为 error，现在作为回归门禁。

## 分层

```
             ┌──────────────┐
             │  components  │
             └──────┬───────┘
                    │
             ┌──────▼───────┐        ┌──────────────┐
             │ composables  │        │    serial    │
             └──────┬───────┘        │   decoders   │
                    │                │    themes    │
        ┌───────────┴───────────┐    └──────┬───────┘
        │                       │           │
  ┌─────▼─────┐          ┌──────▼─────┐     │
  │  stores   │          │   utils    │◄────┘
  └─────┬─────┘          └──────┬─────┘
        │                       │
        └───────────┬───────────┘
                    │
             ┌──────▼───────┐
             │   session    │  组合根：创建会话、接线、销毁
             └──────────────┘
```

几个约束：

- `utils/` 是最底层叶子。`stores/` 只依赖 `utils/` 与同层单例，不反向依赖 `composables/`。
- `session/index.ts` 是组合根。它调用各 store 的工厂函数完成接线，组件通过 `useSession()` 取得会话实例。
- Electron 三进程不互相穿透：渲染层不 import `src/main` 或 `src/preload`；主进程与 preload 只复用 `utils/`、`types` 与 `mcp/contract` 这类纯声明层。

## 会话 store 的组装

```
createSession()
  ├─ effectScope（统一销毁 watcher 与订阅）
  ├─ createSerialStore ──┐
  ├─ createMessagesStore ─┤
  ├─ createPauseStore ────┤
  ├─ createWaveformStore ─┤   8 个会话 store，依赖由参数注入
  ├─ createRecorderStore ─┤
  ├─ createTransferStore ─┤
  ├─ createTerminalStore ─┤
  └─ createDashboardStore ┘
       │
       └─ 共享同一个 settings proxy（全局单例）
```

store 文件只导出工厂函数，不互相顶层 import。需要跨 store 读写的单例集中在 `src/stores/singletons.ts`，避免 `messages`、`pause`、`waveform`、`serial` 形成环。

## 组件直连 store 的边界

允许两种直连：

1. 全局单例 store，例如 MenuBar 与 QuickCommandsPanel 使用 `useCommandsStore()`，SettingsModal 使用 `useSettingsStore()`。
2. store 模块导出的纯函数、常量与类型，例如 DashboardPane 使用 `fieldStatus`，FileTransferDialog 使用 `PRESETS`。

会话级 store 实例必须经 `useSession()` 获取，不要直接调用单例。

## 复现

```bash
npm run check:coupling
npx depcruise src --config .dependency-cruiser.cjs -T err
npx depcruise src --config .dependency-cruiser.cjs -T dot | dot -T svg > /tmp/graph.svg
```
