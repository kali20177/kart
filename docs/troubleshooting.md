# 环境与排障

> 运行环境的常见问题与处理方式。项目结构与开发约定见 [CLAUDE.md](../CLAUDE.md)。

## Electron 二进制下载失败

症状：`electron:dev` 报 `Electron failed to install correctly`，`node_modules/electron/path.txt` 或 `dist/version` 缺失，macOS 只剩 49KB 的 stub。

npm 会提示 `.npmrc` 里的 `electron_mirror` 等键是未知配置。当前 11.x 仍会把它们注入为环境变量（`npm_config_electron_mirror`），但下一个大版本将停止注入。若下载失败，先确认变量是否被注入：`npm run env | grep electron_mirror`。

```sh
npm approve-scripts electron
ELECTRON_MIRROR="https://npmmirror.com/mirrors/electron/" npm install electron@31.7.7
```

仍然失败时手动下载并解压：

```sh
rm -rf node_modules/electron/dist node_modules/electron/path.txt ~/Library/Caches/electron/

# macOS arm64
curl -L -o /tmp/electron-v31.7.7-darwin-arm64.zip \
  "https://npmmirror.com/mirrors/electron/31.7.7/electron-v31.7.7-darwin-arm64.zip"
mkdir -p node_modules/electron/dist
unzip -o /tmp/electron-v31.7.7-darwin-arm64.zip -d node_modules/electron/dist/
printf 'Electron.app/Contents/MacOS/Electron' > node_modules/electron/path.txt
printf '%s' '31.7.7' > node_modules/electron/dist/version

# Linux x64
curl -L -o /tmp/electron-v31.7.7-linux-x64.zip \
  "https://npmmirror.com/mirrors/electron/31.7.7/electron-v31.7.7-linux-x64.zip"
mkdir -p node_modules/electron/dist
unzip -o /tmp/electron-v31.7.7-linux-x64.zip -d node_modules/electron/dist/
printf 'electron' > node_modules/electron/path.txt
printf '%s' '31.7.7' > node_modules/electron/dist/version
```

`package.json` 的 `allowScripts` 已允许 electron 的 postinstall，新环境安装时会自动触发。

## node-pty 编译

`spawn` 报 `posix_spawnp failed` 且没有 errno 时，重建本地 binding：

```sh
cd node_modules/node-pty && npx node-gyp rebuild
```

`postinstall` 的 `scripts/check-node-pty.mjs` 会真实 spawn 探测一次，损坏时自动重建。node-pty 用 N-API，Node 与 Electron 共用同一产物。

## 构建压缩必须用 terser

`vite.config.ts` 的 `build.minify` 必须保持 `terser`。vite 默认的 esbuild 压缩会重命名冲突，破坏 xterm 6.0.0 的 `requestMode`，真实 shell 发 DECRQM 时抛 `ReferenceError`，vim 无法渲染。dev 模式不压缩，所以 mock 测试发现不了。

## ELECTRON_RUN_AS_NODE

部分本机会全局设置该变量，导致 Electron 退化为纯 Node。Electron 按变量是否存在判断，置空或置 0 无效，必须删除。项目已在 `vite.config.ts` 与 `scripts/start-electron.mjs` 里删除它，根治办法是从系统环境变量移除。

## Windows 打包

`electron:build` 首次解压 winCodeSign 时需要创建 macOS 符号链接。非管理员且未开启开发者模式会报「客户端没有所需的特权」。开启开发者模式后重跑，或手动把归档解压到 `%LOCALAPPDATA%\electron-builder\Cache\winCodeSign\winCodeSign-2.6.0`（排除 darwin 目录）。

未做代码签名，安装包会触发 SmartScreen 提示，属于预期行为。

## Linux / WSL

```sh
sudo apt install -y libgtk-3-0 libnotify4 libnss3 libxss1 libxtst6 xdg-utils
```

WSL2 加 WSLg 可以直接跑窗口；旧版 WSL 需要 X server，并追加 `--no-sandbox`。打包目标为 AppImage 与 deb；在 WSL 里构建 Windows NSIS 需要安装 wine。

## 页面重载残留串口句柄

`page.reload` 或 `location.reload` 后，主进程仍持有已打开的串口，同端口再次 open 会报占用，必须重启应用。原生菜单因此不提供 reload 与 forceReload。开发期改渲染层走 HMR，改主进程走插件自动重启。
