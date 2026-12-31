# 主题系统

> 现状文档：主题系统已实现，内置 5 套主题。设计取舍见 [DECISIONS.md](DECISIONS.md)。

## 目标与约束

- 组件不感知主题，只消费 `var(--token)` 与 Naive UI 的 theme overrides。
- 主题是纯数据，每个主题导出一个 `ThemeDefinition`，不含逻辑。
- 切换时 CSS 变量、Naive UI、终端配色、dockview 外观同步更新，不重载页面。
- 首帧不闪白：启动脚本在应用挂载前就把主题刷到 `<html>`。

## 内置主题

| id | 名称 | 明暗 | 特征 |
| --- | --- | --- | --- |
| `glass-industrial-dark` | 玻璃工业（暗） | 暗 | 默认主题，毛玻璃面板 |
| `glass-industrial-light` | 玻璃工业（亮） | 亮 | 同一套形状语言，亮色底 |
| `mondrian` | 蒙德里安 | 亮 | 白画布、黑格线、红黄蓝色面 |
| `oled-hud` | OLED HUD | 暗 | 霓虹绿/青，毛玻璃映射为实色 |
| `retro-console` | 复古终端 | 暗 | 直角、硬边框、阶梯阴影、Departure Mono |

每个主题只定义一种明暗。偏科主题没有对应态，双态模型会强迫填凑数配色，因此不采用。

## 主题定义

```ts
interface ThemeDefinition {
  id: string
  name: string
  description?: string
  isDark: boolean
  tokens: ThemeTokens                 // CSS 变量
  terminal?: TerminalPalette          // xterm 配色
  naiveOverrides?: GlobalThemeOverrides
}
```

`ThemeTokens` 的键来自 `TOKEN_KEYS` 联合类型，拼错键会在 `vue-tsc` 阶段报错。`Partial` 允许主题只覆盖关心的变量，其余回落到 `tokens.css`。

当前 token 分组：

| 类别 | 变量 |
| --- | --- |
| 背景 | `--bg`、`--bg-panel`、`--bg-elevated`、`--chat-bg` |
| 文本 | `--text`、`--text-dim` |
| 边框与形状 | `--border`、`--border-width`、`--radius`、`--radius-sm/md/lg/xl`、`--pill-radius` |
| 强调 | `--accent`、`--accent-cyan`、`--accent-teal`、`--accent-violet` |
| 语义 | `--ok`、`--warn`、`--err` |
| 收发方向 | `--rx-bg/border/text`、`--tx-bg/border/text` |
| 毛玻璃 | `--glass-bg`、`--glass-border`、`--glass-blur`、`--glass-blur-sm`、`--glass-highlight` |
| 阴影与间距 | `--shadow-sm/md/lg`、`--gap` |
| 搜索 | `--search-highlight-bg/text`、`--search-active-bg/text` |
| 字体 | `--mono-font`、`--ui-font`、`--display-font`、`--display-letter-spacing`、`--ascii-btn-font` |

`--bubble-font-size` 不是主题变量，由 settings 的字号设置动态写入。

## 应用链路

```
settings.themeId ──▶ useTheme
                      ├─ applyTheme(theme, themeOverrides)
                      │    ├─ 移除上一轮写入 :root 的 inline 变量
                      │    ├─ 写入主题 tokens
                      │    ├─ 叠加用户覆盖（空串视为清除）
                      │    ├─ data-theme = dark | light
                      │    └─ data-theme-id = 主题 id
                      ├─ applyFonts(theme)          预加载 display/mono/ui 字体
                      ├─ naiveTheme / naiveOverrides ──▶ NConfigProvider
                      └─ resolveTerminalPalette(theme) ──▶ xterm options.theme
```

dockview 的外观由两层拼成：`createKartDockTheme(isDark)` 只提供主题类名与明暗方案，具体配色由 `src/styles/dockview.css` 把 `--dv-*` 变量映射到页面 token，因此跟随主题切换。

### 首帧

`index.html` 先加载 `public/splash-theme.js`，用 localStorage 里的 `themeId` 给启动页上色。`src/renderer.ts` 在 `createApp` 之前再次读取设置，调用 `applyTheme()` 与 `applyFonts()`，因此应用挂载时变量已经就位。`useTheme` 里的 `watch(..., { immediate: true })` 只做兜底。

`tokens.css` 保留全部变量的默认值，作为最后一级 fallback。暗色层与默认主题一致；亮色层是历史遗留值，与当前亮色主题存在少量差异，实际显示以注入的 inline 变量为准。

### 用户覆盖

`settings.themeOverrides` 是一个 `Record<string, string>`，叠在主题 tokens 之上，用于自定义全局字体、聊天空背景等。修改通过 `requestAnimationFrame` 合并，每帧最多重写一次，避免字体输入框每敲一个字符就全量刷新。清空输入框会删除对应覆盖并回落到主题值。

### 每主题特征 CSS

`src/styles/themes/<id>.css` 以 `[data-theme-id="<id>"]` 为选择器，处理 token 覆盖不到的角落，例如 Naive 组件内部、hover/focus 状态、像素风的硬切过渡。当前有 `mondrian.css` 与 `retro-console.css`。

## 字体

字体由 `src/styles/fonts.css` 的 `@font-face` 声明，`applyFonts()` 只是提前触发下载，避免 FOIT。主题不依赖外链字体的加载结果，`--mono-font` 与 `--ui-font` 都带系统字体栈兜底；CSP 也不允许把视觉建立在远程字体上。

## 迁移

`migrateLegacyThemeFields()` 是 `renderer.ts` 与 settings store 共用的唯一实现，幂等：

| 旧字段 | 处理 |
| --- | --- |
| `theme: 'dark' \| 'light'` | 转为对应 `themeId`，删除旧字段 |
| `themeMode: 'dark' \| 'light'` | 仅在缺少 `themeId` 时转换 |
| 未知或被删除的 `themeId` | 回退 `glass-industrial-dark` |

## 持久化

`themeId` 与 `themeOverrides` 是普通 settings 字段，遵循 `autoSave` 开关。关闭自动保存时切主题不会落盘。

## 验证

| 项 | 方式 |
| --- | --- |
| 全部主题截图 | `node scripts/verify-themes-all.mjs`，脚本通过 dev 钩子自动发现 `listThemes()`，新增主题无需改脚本 |
| 启动页配色 | `node scripts/verify-splash.mjs` |
| 主题逻辑 | `src/themes/*.spec.ts`、`src/themes/splash-theme.spec.ts` |
| 手动 | `window.__theme.setTheme('<id>')`，仅 dev 环境暴露 |
