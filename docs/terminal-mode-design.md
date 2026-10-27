# 终端模式

> 现状文档：xterm.js 迁移完成，终端配色已并入主题系统。文末列出尚未实现的部分。

## 定位

气泡视图适合「发指令、收数据」，不适合交互式 shell。嵌入式 Linux console 和 Letter Shell 都是设备侧行编辑加回显，输出是连续字节流，需要物理终端语义：按键即时下发、设备回显、屏幕按终端序列重绘。终端视图负责这类设备，同时保留消息、波形、录制三条并行链路。

## 为什么用 xterm.js

| 能力 | xterm.js | 自研解析器 |
| --- | --- | --- |
| cell 网格、光标、SGR、256 色、真彩 | 内置 | 需要自己实现 |
| 回滚、选区、复制 | 内置 | 需要自己实现 |
| alt-screen、滚动区域、插入删除行 | 内置 | vim/nano 必需，手写量大 |
| CPR/DA/窗口尺寸应答 | 内置 | 需要自己实现 |
| 括号粘贴、鼠标上报 | 内置 | 需要自己实现 |

代价也要说清楚：bundle 增加约 1MB；xterm 静默裁剪回滚，丢弃行数只能近似；GBK 不是 xterm 的原生编码，需要先流式解码再写入。

## 数据流

```
SerialDriver.onData（原始字节）
      │
      ├──▶ messages store（FrameSplitter → 帧气泡）
      ├──▶ waveform store
      └──▶ terminal store（薄桥）
              ├─ TextDecoder(enc, { stream: true })
              ├─ term.write(text) ──▶ xterm（cell 网格、SGR、回滚、alt-screen）
              ├─ rawDump（最近 400 字节 HEX，调试视图）
              └─ droppedLines（近似计数）

xterm onData（char 模式按键）
      └──▶ terminal store：映射行尾与退格 → sendRaw(bytes, record=false)
                  └──▶ driver.write → onTxData → recorder

TerminalInput（line 模式本地编辑）
      └──▶ sendRaw(encode(line) + 行尾)，echo 开启时 term.write(...)
```

终端发送不建 TX 气泡，避免污染消息日志；录制仍经 `onTxData` 正常工作。

## 会话与视图

- `Session` 装配 8 个 store：serial、messages、pause、waveform、recorder、transfer、terminal、dashboard。
- 终端是 `SessionPane` 内层 dockview 的四个面板之一，不再是独立的「第三视图」。
- 面板切换不会卸载内容（`default-renderer="always"`），终端会话、回滚缓冲和波形数据都保留。

## 输入模型

| 模式 | 编辑方 | 发送时机 | 适用设备 |
| --- | --- | --- | --- |
| `char`（默认） | 设备侧 | 按键经 xterm `onData` 即时下发 | 嵌入式 Linux console、Letter Shell |
| `line` | 本地输入条 | Enter 发送整行加行尾 | 不回显裸设备、AT 命令 |

- char 模式把 `\r` 映射为所选行尾，`\x7f` 在 `backspace=bs` 时映射为 `0x08`；本地回显开启时同时写入 xterm。
- line 模式复用发送历史，Ctrl 组合键透传控制字节，避免与设备侧编辑冲突。
- echo 默认关闭，因为目标设备通常自己回显，开启会双显。

## 模块

### terminal store `src/stores/terminal.ts`

- 依赖通过参数注入：`onData`、`sendRaw`、`paused`、`pauseStartTime`、`settings`、`useUtf8`。
- `useUtf8` 在 `driverType === 'pty'` 时为 true，本地 shell 固定按 UTF-8 解码，忽略用户的 GBK 设置。
- `ingest(bytes)` 负责解码与写入；暂停时直接返回。
- 其他方法：`sendBytes`、`echoText`、`clear`、`scrollbackText`、`setSize`。
- 生命周期绑在会话的 `effectScope` 上，销毁时退订并 `term.dispose()`。

### TerminalPane `src/components/TerminalPane.vue`

- `onMounted` 调 `term.open(host)`，加载 FitAddon 并首次 `fit()`；`ResizeObserver` 处理容器缩放与面板重新可见。
- `term.onScroll` 维护是否贴底；离开底部时显示「回到最新」。
- 工具栏提供 char/line 切换、回显、行尾、暂停、清空、复制全部、RX HEX 视图。
- 主题切换时把 `resolveTerminalPalette(theme)` 写入 `term.options.theme`，xterm 自绘不读 CSS 变量。

### TerminalInput `src/components/TerminalInput.vue`

仅 line 模式渲染。原生输入框加发送历史，Enter 发送并清空，Ctrl+C/Z/D 透传控制字节。

## 设置

```ts
terminal: {
  cols: number                 // 0 = 跟随容器宽度
  rows: number                 // 0 = 跟随容器高度
  fontScale: number            // 相对全局字号，默认 1
  transmitMode: 'line' | 'char'
  echo: boolean                // 默认 false
  backspace: 'del' | 'bs'
  lineEnding: LineEnding       // 默认 'cr'
  scrollbackLimit: number      // xterm options.scrollback，默认 5000
  fontFamily: string           // 经 Local Font Access 枚举，失败时手动输入
}
```

设置面板目前只暴露字体与字号缩放；传输模式、回显、行尾在终端工具栏切换，退格字节尚无 UI 入口，只能改默认配置。

## 边界与未完成

能力降级，属于设计取舍：

| 项 | 说明 |
| --- | --- |
| droppedLines | 近似值，xterm 没有精确丢弃事件 |
| GBK | 显示侧流式解码可用；发送侧按 UTF-8；pty 固定 UTF-8 |
| 暂停时并行采集 | 消息链路始终在跑，没有「暂停时停止帧切分」的开关 |

尚未实现：

| 项 | 说明 |
| --- | --- |
| line 模式本地 readline | Ctrl 组合键透传给设备 |
| 终端内搜索 | 检索需切回消息视图 |
| 暂停缺口标记 | 恢复时尚未插入暂停区间提示 |
| 导出终端文本 | `scrollbackText()` 已就绪，未接 UI |
| 括号粘贴断言 | xterm 支持，`verify:pty` 尚未断言 |
| 退格与回滚上限的设置项 | 无 UI 入口，只能改默认配置 |

## 验证

- `npm run verify:pty`：Electron 内用 node-pty 启动真实 shell，断言连接、xterm 挂载、shell prompt、`ls` 输出与 vim 全屏渲染。
- 浏览器可切到 mock 的 `shell` 场景，验证回显、退格与行模式；`npm run verify:terminal` 断言 banner、char 模式 `ls`、Tab 与 Backspace 擦除、CJK 退格与 RX 原始字节。
