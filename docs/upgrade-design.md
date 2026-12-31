# 应用自升级

> 现状文档：主链路已实现（P0 与 P1）。macOS 签名、P2 增强与一次完整的发布回归尚未完成。

## 目标与约束

- 应用启动后能发现新版本、下载并安装，不必让用户手动去 Releases 页。
- 绝不自动重启。用户可能正在录制、下发文件或连着设备，安装时机由用户决定。
- 下载可以在后台进行，最终安装需要确认。
- 平台能力不同：Windows 与 Linux AppImage 可自动安装，Linux deb 只能手动下载，macOS 在未签名前只能走手动下载兜底。

## 选型

使用 `electron-updater`，发布源为 GitHub Releases。Electron 内置的 `autoUpdater` 不支持 Linux，也没有 GitHub 集成；Gitee Releases 有单文件 100MB 限制，装不下部分安装包。详细取舍见 [DECISIONS.md](DECISIONS.md)。

## 架构

```
┌─ 渲染进程 ─────────────────────────────────────────┐
│ MenuBar「检查更新」                                 │
│ useUpdater：状态快照 + 动作                         │
│ UpdateDialog：checking / available / downloading /  │
│   downloaded / error / not-available               │
└───────────────┬────────────────────────────────────┘
                │ preload: getState / check / download /
                │ cancelDownload / quitAndInstall / openReleases / onState
┌─ 主进程 Updater ─▼─────────────────────────────────┐
│ electron-updater autoUpdater                       │
│ autoDownload=false                                 │
│ autoInstallOnAppQuit 视平台与签名                   │
│ 事件统一映射为完整状态快照，经 updater:event 推送     │
└───────────────┬────────────────────────────────────┘
                │
        GitHub Releases（公开仓库，免 token）
```

## 状态机

```
unavailable
idle ──check──▶ checking ──▶ not-available
                    │
                    └──▶ available ──download──▶ downloading ──▶ downloaded
                                                                   │
                                                                   └──▶ quitAndInstall
任一阶段出错 ──▶ error（可重试或手动下载）
```

`unavailable` 出现在三种情况：开发模式未打包、Linux 不是 AppImage、主进程桥不存在。

## 主进程

`src/main/Updater.ts` 是单例：

- 门槛：`app.isPackaged` 为 false 时不可用；Linux 只有存在 `APPIMAGE` 环境变量时才允许自动更新。
- `autoDownload = false`，下载必须由用户确认。
- `autoInstallOnAppQuit`：Windows 与 Linux 为 true；macOS 取决于 `MAC_APP_SIGNED`，当前为 false，因此「稍后」就是字面意义的稍后，退出时不会执行注定失败的 Squirrel 安装。
- 启动后延迟约 5 秒做一次静默检查；状态快照全量推送，渲染端只在发现更新或下载完成时弹窗。手动检查与自动检查共用同一通道，进行中直接返回当前状态。
- 事件统一映射为渲染端状态快照，经 `updater:event` 推送。渲染端挂载时先 `getState()` 同步一次，防止事件早于订阅。
- 日志写入主进程日志，包含检查、下载与错误信息。

## 渲染端

`src/composables/useUpdater.ts` 维护模块级状态与动作：`check`、`download`、`cancelDownload`、`quitAndInstall`、`openReleases`、`closeDialog`。桥不存在时状态恒为 `unavailable`。

`UpdateDialog` 的状态与操作：

| 状态 | 内容 | 操作 |
| --- | --- | --- |
| checking | 正在检查 | 无 |
| available | 当前版本、新版本、发布日期、包大小、发布说明 | 下载并安装 |
| downloading | 进度、速度、已下载与总量 | 后台下载，可取消 |
| downloaded | 下载完成 | 立即重启、稍后 |
| error | 错误原因与断网提示 | 重试、手动下载 |
| not-available | 不弹窗，toast 提示已是最新 | 无 |

- 发布说明来自 GitHub，先由 `sanitizeReleaseNotes()` 把 HTML 转成纯文本，渲染端不经过 `v-html`。
- 「立即重启」前检查所有会话：有录制或文件下发进行中时先弹确认框。
- 「稍后」文案说明更新将在下次退出时安装。

## 发布链路

| 环节 | 现状 |
| --- | --- |
| 打包配置 | `electron-builder.json` 配 GitHub provider（`kali20177/kart`） |
| 构建脚本 | `electron:build` 带 `--publish never`，只生成元数据，不主动上传 |
| CI 触发 | 构建在 push 与 PR 上跑；发布 job 只认 `v*` tag |
| 产物 | 三平台安装包加 `latest*.yml`，由 release job 一并上传 |
| 依赖 | `electron-updater` 在 dependencies，vite 主进程构建里 external |

发布纪律：

- 版本号只升不降，tag 与 `package.json` 版本一致。
- `artifactName` 已经定形为 `KART-${version}-${arch}.${ext}`，不要改。改名会让下一次差分更新找不到旧 blockmap，退化成全量下载。
- 预发布版本必须标成 GitHub prerelease，否则稳定版用户会收到提示。

差分下载在 NSIS、AppImage 与 macOS zip 上都有实现，deb 不参与。取不到旧 blockmap、本机没有旧安装包、解析失败或服务端不支持 Range 等任何异常，都会静默回退全量下载，日志里能看到回退原因。

## 平台差异

| 平台 | 自动更新 | 说明 |
| --- | --- | --- |
| Windows NSIS | 可以 | 未签名仍可更新，首次安装有 SmartScreen 提示 |
| Linux AppImage | 可以 | 需要 `APPIMAGE` 环境变量 |
| Linux deb | 不可以 | 只能手动下载 |
| macOS zip | 暂不可以 | 需要 Developer ID 签名；当前失败后引导手动下载 |

## 开发与验证

- `dev-app-update.yml` 加 `KART_UPDATE_DEV=1`：开发模式读取本地 feed，可验证检查、下载与下载完成，不覆盖安装。
- `KART_UPDATE_FEED`：任意模式覆盖 feed 地址，打包产物也能指向本地 HTTP 服务。
- electron-updater 有检查缓存，反复验证前先清 `~/Library/Caches/kart-updater`。
- 纯逻辑单测在 `src/utils/updater.spec.ts`，主进程状态机与 gate 在 `src/main/Updater.spec.ts`。

## 未完成

| 项 | 说明 |
| --- | --- |
| macOS 签名与公证 | 需要 Apple Developer 证书与 `hardenedRuntime` 配置 |
| 自动检查开关 | 目前启动必检，设置项未加 |
| channel 与预发布通道 | 未实现 |
| CDN 或镜像 provider | 未实现，国内网络依赖手动下载兜底 |
| 发布回归 | 发 tag 到旧版应用内升级的完整链路需要人工跑一次 |

electron-updater 依赖 Electron 运行时，saucer 迁移后不能直接使用。但渲染端的 `window.electron.updater.*` 契约与状态机可以原样保留，届时由 C++ 侧按同一契约实现传输层。
