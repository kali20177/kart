# Ticket 07：三平台未签名打包、Linux 依赖与性能预检

- 日期：2026-12-31
- 环境：macOS 27.3.1（Build 26C91）arm64（Apple M2，Darwin 27.3.0）；Go 1.27.5 darwin/arm64；Viva v0.7.3（`go tool viva` 锁定）。
- 无 Windows 或 Linux 主机、无已配置的虚拟机或容器镜像（本机有 `qemu-system-x86_64` 可执行文件，但没有客户机镜像，未使用）；未派生额外子代理。
- 分支：`go-viva-t07`（起点 `go-viva-integration` @ `88d7c17`；完成前合并了含 ticket 05 的集成尖端 `f9b693e`，合并提交 `32b0fc6` 并重跑测试）。下列产物由合并后的干净工作区构建：`go version -m` 记录 `vcs.revision=32b0fc6c7bcee6369daf1a33274e852d98763778`、`vcs.modified=false`；之后的文档提交不改变应用源码。
- 产物与证据：安装包本体留在本机 `native/build/packages/`（不入库），manifest、日志、哈希与校验输出复制在 [`docs/m0/artifacts/ticket-07/`](artifacts/ticket-07/)。

**结论先行**：

- macOS arm64 DMG 已产出，并在本机完成挂载、复制到含空格与中文的路径、启动与在屏窗口冒烟（默认渲染与 CPU 光栅各一次）。
- Linux amd64 deb 已在 macOS 交叉产出，并通过归档结构、control 字段、`Installed-Size`、`md5sums` 与文件清单校验；**未**在 Ubuntu 上安装或启动。
- Windows NSIS **未构建**：本机没有 `makensis`，Viva 文档明确 Apple Silicon 上 Homebrew 版会崩溃；只做了 Windows 可执行文件的交叉编译与 PE 头核对。
- **spec 中“Viva v0.7.3 的 Linux 原生文本框缺鼠标选择与剪贴板编辑（issue #75）”这一已知边界已过时**：上游在 v0.2.2 修复，v0.7.3 已包含；但上游只在 X11/KDE 验证过，Wayland 与 GTK shell 未测，本票无 Linux 机器，因此目标 Ubuntu 上仍标【未认证】。
- 本文档不声称三平台 M0 已通过。按 spec：“未在某个目标平台实际执行的项目标注未认证，该平台不得发布”。

## 票面验收项对照

| # | 票面验收项 | 状态 | 依据 |
|---|---|---|---|
| 1 | 产出 macOS 12+ arm64 DMG、Windows 10/11 x64 NSIS、Ubuntu 22.04/24.04/26.04 amd64 deb 的未签名试样；记录各平台首次放行与 SmartScreen 的实测结果 | **部分完成**：macOS DMG【已验证（本机）】；Ubuntu deb【已验证（交叉构建与结构）】、安装运行【未认证】；Windows NSIS【未认证】未构建；macOS 首次打开已在真实 GUI 复验为「已损坏」拦截且系统不提供「仍要打开」（[real-window-verification.md](real-window-verification.md)），「仍要打开」路径未实测（系统不提供）；SmartScreen 实测【未认证】 | 见 §2、§3、§4 |
| 2 | 在 Linux 上验证或提出替代方案处理原生文本选择与剪贴板问题（上游 issue #75）；验证 zenity 或 kdialog 存在与缺失时的文件对话框行为 | **源码核对完成、方案已定；Linux 运行【未认证】**：#75 已在 v0.2.2 修复并包含于 v0.7.3，无需自绘替换；对话框/通知行为仅基于 v0.7.3 源码与可执行探针，未在 Linux 上运行 | 见 §5、§6 |
| 3 | Windows 10/11 实机或可用虚拟机启动冒烟；CPU 光栅在无 GPU 虚拟机中可用 | **【未认证】**：无 Windows 主机或镜像，无 NSIS 包；只验证了交叉编译与 PE 子系统版本 10.0。macOS 上打包产物的 CPU 光栅窗口冒烟【已验证】；Windows/Linux 无 GPU 虚拟机未测 | 见 §4、§7 |
| 4 | 收集可用目标平台机器的冷启动、热启动、空闲内存与安装包体积基线；未验证平台明确列出 | **macOS arm64【已验证】；Windows、Linux【未认证】** | 见 §8 |

## 1. 打包配置与可重复脚本

### 1.1 `native/viva.toml`

原有配置只有应用名、标识、版本、可执行名、包路径与 macOS 最低版本；本票补齐了三平台发布与包元数据，并由测试固定：

```toml
[app]
name = "KART"
id = "dev.kart.native"          # 新应用自己的标识，不同于旧 Electron 的 com.kart.app
version = "0.1.0"
executable = "kart"
package = "./cmd/kart"
icon = "../build/icon.png"      # 1024x1024 PNG；Viva 编译成 .icns / .ico / hicolor 尺寸
languages = ["zh-Hans", "en"]

[build]
out = "build"

[mac]
min_system = "12.0"
category = "public.app-category.developer-tools"
copyright = "Copyright © 2026 kali20177"

[windows]
publisher = "kali20177"
scope = "user"                   # per-user 安装，无需管理员权限
url = "https://github.com/kali20177/kart"

[linux]
category = "Development"
comment = "Native serial port debugging workbench"
maintainer = "kali20177 <2862606190@qq.com>"
homepage = "https://github.com/kali20177/kart"
keywords = ["serial", "uart", "modbus", "terminal", "waveform"]
depends = ["zenity | kdialog"]

[linux.locales.zh_CN]
name = "KART"
comment = "原生串口调试工作台"
keywords = ["串口", "终端", "波形", "Modbus"]
```

- 图标沿用仓库根已有的 `build/icon.png`（`build/icon.icns`、`build/icon.ico` 也仍在），没有复制新资产。1024×1024 方形 RGBA，编译产物 `AppIcon.icns` 为 177,730 B；Linux 包内是 48/64/128/256 四档 PNG。
- Windows `publisher` 使用旧 `electron-builder.json` 的 `author`（`kali20177`）；`url` 取自 git 的 GitHub 远端；Linux 维护者邮箱沿用旧 `electron-builder.json` 的 `linux.maintainer`。
- Linux `depends = ["zenity | kdialog"]`：Viva 先走 XDG desktop portal，没有 portal 时才回退 zenity/kdialog；把它声明成依赖，保证即使没有 portal 也有可用的文件对话框回退（依据见 §6）。M0 的 KART 还不发送通知，因此**没有**把 `libnotify-bin` 写进依赖；等 P0/P1 有调用 `app.SendNotification` 的功能时再补。

元数据测试在 `native/internal/app/packaging_test.go`（先写测试确认红，再改 `viva.toml` 转绿）：

| 测试 | 断言 |
|---|---|
| `TestReleaseManifest` | `name=KART`、`id=dev.kart.native`、合法数字版本、`executable=kart`、`package=./cmd/kart`、语言含 `zh-Hans` 与 `en` |
| `TestReleaseIcon` | `app.icon` 存在、可解码为 PNG、正方形、至少 1024 px |
| `TestMinimumPlatforms` | `mac.min_system=12.0`、macOS 分类与版权非空、Windows publisher 非空、scope 为 user/machine、https URL |
| `TestLinuxPackageMetadata` | Linux 分类、comment、`Name <email>` 维护者、https homepage、依赖含 `zenity | kdialog` |
| `TestWindowSizeBaseline` | 默认窗口配置 720×560、最小 520×420（性能基线的最小尺寸口径，见 §8） |

### 1.2 为什么需要后处理许可证

`viva package` 只写程序、图标、desktop 元数据，不复制许可证或第三方声明：

- `--file SRC=DEST` 只允许 Windows（Viva `cmd/viva/package.go` 在非 windows target 直接报 `--file is for Windows packages only`）。
- macOS bundle 只含 `Contents/MacOS/<exe>`、`Contents/Info.plist`、`Contents/Resources/AppIcon.icns`（`tools/appbundle`）。
- Linux deb 的 data.tar.gz 只有 `/usr/bin/kart`、desktop entry、hicolor 图标（有 file types 时还有 MIME 定义）。本票重建的 raw deb 的 data.tar.gz 已核对为 9 个文件，没有许可证。

因此新增 `native/scripts/packaging.py`（仅 Python 标准库，macOS/Linux/Windows 的 git-bash 可跑）：

1. `collect-notices`：运行 `go version -m <实际二进制>` 得到真正链接进程序的模块（darwin 22 个、linux 23 个；差异来自平台相关依赖），用 `go list -m -json all` 找到模块目录，收集各模块根部的 `LICENSE*`/`LICENCE*`/`COPYING*`/`NOTICE*`/`UNLICENSE*` 全文；附上 Viva 自己的 `THIRD_PARTY_NOTICES.md`（约 17 KB）。找不到某个已编译模块的目录时直接失败，不写空声明。生成的 `THIRD_PARTY_NOTICES.md`：macOS 包内 65,728 B，Linux 包内 77,107 B。
2. `inject-app` / `verify-app`：把 `LICENSE`、`THIRD_PARTY_NOTICES.md` 写入 `.app/Contents/Resources/`；校验 Info.plist（名称、标识、版本、最低系统、可执行名、图标存在）、可执行权限、许可证字节与仓库一致。
3. `inject-deb` / `verify-deb` / `extract-deb`：解析并重写 `.deb`（ar + control.tar.gz + data.tar.gz）：
   - 在 data.tar.gz 增加 `/usr/share/doc/kart/LICENSE`、`/usr/share/doc/kart/THIRD_PARTY_NOTICES.md`、`/usr/share/doc/kart/copyright`（DEP-5 头的 MIT 文本），模式 0644、root:root、mtime 1980-01-01（与 Viva 的 tarball 约定一致）；
   - 重算 `Installed-Size`（每个常规文件按 KiB 向上取整后求和，与 Viva `tools/debpkg` 相同）并重写 `md5sums`；
   - 以 `debian-binary`、`control.tar.gz`、`data.tar.gz` 顺序写回 ar；
   - `self-test` 用合成 deb 验证注入、字段、md5sums、ar 顺序，并验证输入缺失时失败且不留下半成品。
4. `verify-deb` 的检查项见 §3。

`package-macos.sh` 的 DMG 由 `hdiutil create -volname KART -srcfolder <KART.app + /Applications 符号链接> -format UDZO` 生成——等价于 `viva package --format dmg`，区别只是先从已注入声明的 `.app` 生成，因此没有 Viva 自带的 Finder 背景/图标位置布局（仅观感差异，不涉及内容）。DMG 不能逐字节重现（HFS+ 记录时间）；每次构建的 SHA-256 见 manifest。

### 1.3 脚本、探针与测试清单

| 文件 | 用途 | 本机状态 |
|---|---|---|
| `native/scripts/package-macos.sh` | 构建 `.app`、注入声明、用 hdiutil 生成 DMG、挂载校验、复制到含空格/中文路径启动、记录 codesign/spctl | 【已验证】执行成功 |
| `native/scripts/package-linux.sh` | 交叉构建 amd64 deb、提取二进制生成声明、注入并校验 deb、写证据 | 【已验证】执行成功 |
| `native/scripts/package-windows.sh` | Linux/Windows + `makensis` 构建 NSIS，`--file` 带 `LICENSE.txt` 与 `THIRD_PARTY_NOTICES.md` | 【未执行到打包】本机被前置检查拒绝（exit 2，见 §4） |
| `native/scripts/package-lib.sh` | 共享函数：读取 `viva.toml` 字符串、准备工作目录、记录命令退出码、sha256、Python 兼容（`python3` 或 `python`） | 【已验证】`bash -n` 与各脚本使用 |
| `native/scripts/packaging.py` | 声明生成、`.app`/`.deb` 注入与校验、self-test | 【已验证】`self-test`、真实产物注入/校验 |
| `native/scripts/verify-macos-gatekeeper.sh` | 挂载 DMG，分别用 `open -n` 启动无隔离副本与带 `com.apple.quarantine` 的副本，记录实际是否启动 | 【已验证】执行成功（结果见 §2） |
| `native/scripts/measure-package.sh` / `measure-package.py` / `window-ready.swift` | 从 DMG 复制 `.app`，测冷/热启动→窗口在屏、首次 Paint、footprint、vmmap、ps RSS、CPU、窗口尺寸 | 【已验证】结果见 §8 |
| `native/scripts/test-packaging.sh` | 快速检查：Python self-test、元数据 Go 测试、脚本 `bash -n`、`py_compile` | 【已验证】通过 |
| `native/cmd/probe-linux-deps/main.go` | 仅 `linux` build tag 的手工探针，调用 `app.OpenFiles`/`SaveFile`/`OpenDirectory`/`SendNotification` | 【已验证】`GOOS=linux GOARCH=amd64 go build/vet` 通过；运行【未认证】 |
| `.github/workflows/native-package.yml` | 三平台未签名包 CI 矩阵草案（artifacts 上传） | 仅 YAML 语法/结构检查；**未在 GitHub Actions 运行** |

常用命令（都在 `native/` 下）：

```sh
./scripts/test-packaging.sh          # 元数据自测 + 助手 self-test + 语法检查
./scripts/package-macos.sh           # macOS arm64 DMG（需 macOS arm64 + Xcode CLT）
./scripts/package-linux.sh           # Ubuntu amd64 deb（macOS/Linux 均可交叉构建）
./scripts/package-windows.sh         # 需 Linux/Windows + makensis；Apple Silicon 上拒绝
./scripts/verify-macos-gatekeeper.sh # 记录隔离副本的真实启动结果
./scripts/measure-package.sh         # 打包产物性能测量
```

产物默认写到 `native/build/packages/`，证据默认写到 `native/build/packages/evidence/`（均被 `native/.gitignore` 的 `build/` 忽略）；可用 `KART_PACKAGE_OUT`、`KART_PACKAGE_EVIDENCE` 覆盖。

## 2. macOS 12+ arm64 DMG【已验证（本机 macOS 27.3.1）】

### 2.1 构建与产物

命令：`native/scripts/package-macos.sh`（内部先 `go tool viva package --format app --no-sign`，再注入声明、`hdiutil` 生成 DMG）。Viva 的 `go tool viva package --format dmg --no-sign` 原始命令也已单独跑通（raw DMG 3,379,038 B，无许可证/声明、无注入；仅作对照，未保留）。

| 产物（本机，不入库） | 大小 | SHA-256 |
|---|---|---|
| `native/build/packages/kart-0.1.0-darwin-arm64.dmg` | 3,867,722 B（3.69 MiB） | `807f1f27857140436e3e5895ca01875b788e0d878c96a8a3f0d291dab299e7eb` |
| `KART.app`（bundle 内文件合计） | 7,996,140 B | — |
| `Contents/MacOS/kart` | 7,750,386 B | `424f34d7a8473388e3bb3f763ffee6a120e055fbddee92fcf61d5b0cd76b1322` |
| `Contents/Resources/AppIcon.icns` | 177,730 B | 见 `macos-resource-sha256.txt` |
| `Contents/Resources/LICENSE` | 1,087 B | 与仓库 `LICENSE` 字节一致（verify-app 比对） |
| `Contents/Resources/THIRD_PARTY_NOTICES.md` | 65,728 B | 见 `macos-resource-sha256.txt` |

存证：`macos-manifest.json`、`macos-app-verify.json`、`macos-build.log`、`macos-dmg-contents.txt`、`macos-info-plist.txt`、`macos-app-files.txt`、`macos-resource-sha256.txt`。

挂载 DMG 后的内容（`macos-dmg-contents.txt`）：

```
.
./Applications -> /Applications
./KART.app
./KART.app/Contents/Info.plist
./KART.app/Contents/MacOS/kart
./KART.app/Contents/Resources/AppIcon.icns
./KART.app/Contents/Resources/LICENSE
./KART.app/Contents/Resources/THIRD_PARTY_NOTICES.md
```

`Info.plist`（`macos-info-plist.txt`）：`CFBundleName=KART`、`CFBundleDisplayName=KART`、`CFBundleIdentifier=dev.kart.native`、`CFBundleExecutable=kart`、`CFBundleShortVersionString=0.1.0`、`CFBundleVersion=0.1.0`、`LSMinimumSystemVersion=12.0`、`CFBundleIconFile=AppIcon.icns`、`CFBundleLocalizations=[zh-Hans, en]`、`LSApplicationCategoryType=public.app-category.developer-tools`、`NSHumanReadableCopyright=Copyright © 2026 kali20177`。

### 2.2 启动冒烟（已验证）

把挂载卷里的 `KART.app` 用 `ditto` 复制到临时目录 `.../copy root 冒烟/安装 目录/KART.app`（路径含空格与中文），直接执行 bundle 内可执行文件并检查 WindowServer 的在屏 layer-0 窗口（`scripts/check-window.sh`）：

- 默认渲染：`owner=KART pid=… name=KART layer=0 onscreen=1 width=720 height=592`（`macos-copy-window.txt`）。
- `VIVA_SOFTWARE_RENDERING=1`（CPU 光栅）：同样 `layer=0 onscreen=1 width=720 height=592`（`macos-copy-window-cpu.txt`）。
- 两次 stderr 都出现一行 `sandbox_extension_issue_file_to_process failed for <临时路径>: 1 (Operation not permitted)`；窗口照常出现，应用保持运行。这是本机环境在临时目录直接启动时的非致命日志，未进一步定因，记录备查。
- 窗口尺寸 720×592 points 是 `CGWindowList` 的窗口外框（含标题栏），配置的内容默认尺寸是 720×560（见 §8）。
- 未用 computer-use 逐像素检查打包后的窗口内容；离屏像素、主题、IME 等由 ticket 01/02 的 vivahead 测试覆盖（同一页面与渲染管线）。打包二进制与 `go tool viva build` 构建的可执行文件哈希一致（原始构建为 7,750,386 B）。

### 2.3 签名事实与 Gatekeeper

`codesign -dv --verbose=4`（`macos-codesign-app.txt`）：

```
Identifier=a.out
Format=app bundle with Mach-O thin (arm64)
CodeDirectory … flags=0x20002(adhoc,linker-signed)
Signature=adhoc
Info.plist=not bound
TeamIdentifier=not set
Sealed Resources=none
```

- `codesign --verify --deep --strict` **exit 1**：`code has no resources but signature indicates they must be present`。本机对照：用 `go tool viva package --format app --no-sign` 重新产出**未注入**声明的 `RAW.app`，`codesign --verify` 与 `spctl --assess --type execute` 报同样的错——这是 Viva 未签名 bundle 的既有现象（Go 链接器 ad-hoc 签名、Info.plist 未绑定），不是注入 LICENSE/声明造成的。
- `spctl --assess --type execute --verbose=4` 对应用副本：exit 1，同上错误。
- `spctl --assess --type open --context context:primary-signature --verbose=4` 对 DMG：`rejected`，`source=no usable signature`，exit 3（`macos-spctl-dmg.txt`）。
- `spctl --status`：`assessments enabled`；SIP enabled。

**隔离属性与首次启动实测**（`verify-macos-gatekeeper.sh`，结果在 `macos-gatekeeper-*.txt`）：

1. 无隔离属性的副本：`xattr -l` 只有 `com.apple.provenance`；`open -n` 后 3 秒内出现进程（pid 65542，命令行指向该副本）→ `launched=yes`。LaunchServices 正常启动，之后脚本结束进程。
2. 带隔离属性的副本：`xattr -w com.apple.quarantine "0083;<unix 时间>;KART-ticket07;"`，`xattr -l` 显示该值；`spctl --assess --type execute` 仍 exit 1（同上错误）；随后 `open -n` **仍然在 3 秒内启动了进程**（pid 65615，命令行位于 `…/AppTranslocation/<UUID>/d/KART.app/Contents/MacOS/kart`，即系统做了 App Translocation）。**本自动化会话（macOS 27.3.1，无交互 GUI 观察）没有观察到 Gatekeeper 阻止启动**；`spctl --status` 为 enabled。
   - 这**不**证明“首次放行流程已验证”：本次设置的是合成隔离属性，系统可能已缓存本机对同一 ad-hoc 二进制的评估结果；也没有看到/点击任何 Gatekeeper 对话框，没有执行“仍要打开”（Open Anyway）或右键“打开”。干净 Mac、macOS 12–26、真实浏览器下载后的隔离属性均未测试 → 交互式首次放行【未认证】。
   - 不放宽结论：Viva 文档与 `spctl` 结果都指向“其他 Mac 上未签名/未公证的包会被 Gatekeeper 拦截，直至用户明确放行”；发布说明必须如实写。

**给发布说明/人工验收的首次放行步骤**（未在本票执行）：
- 在目标 Mac（macOS 12–14）：双击 DMG → 拖到 Applications → 第一次打开被拦时，在 Finder 中右键 `KART.app` → “打开” → 确认“打开”。
- macOS 15 及更新：第一次打开后到“系统设置 → 隐私与安全性”，在“安全性”区域对 KART 点“仍要打开”（Open Anyway），按提示验证；之后可正常启动。
- 验证后记录 `xattr -l`、`spctl` 输出与截图；本票只记录了上面的自动化结果。

**2026-12-31 真实 GUI 交互式复验**（详见 [real-window-verification.md](real-window-verification.md)，证据 `docs/m0/artifacts/real-window/gatekeeper/`）：用 `package-macos.sh` 重新产出的 DMG（3,867,715 B，SHA-256 `e339c19d5025fd57ddc2d108dafd9eefb66c2138369c29b2a3786c9515643839`）复制 `KART.app` 到临时目录并写入 `com.apple.quarantine "0083;…;KART-realwin;"` 后 `open -n`：进程从 AppTranslocation 启动但 CGWindowList 中无任何在屏窗口，屏幕弹出 `CoreServicesUIAgent` 提示「“KART.app”已损坏，无法打开。你应该将它移到废纸篓。“qi083”于未知日期下载了此文件。」，按钮只有 `取消`/`移到废纸篓`；点 `取消` 后进程消失。打开「系统设置 → 隐私与安全性」滚到「安全性」区域，没有 KART 的阻止条目，也没有「仍要打开」按钮。原因：当前 bundle 的可执行文件只有 linker ad-hoc 签名且 `Info.plist=not bound`（`Identifier=a.out`），被系统判为「已损坏」而非「无法验证开发者」，因此 Open Anyway 路径不存在。要验证/提供「仍要打开」，至少需先给 `.app` 做有效 bundle ad-hoc 重签（使提示变为「无法验证开发者」），或按发布要求做 Developer ID 签名与公证；本次未改包、未改系统安全设置，临时副本已删除。

**2026-12-31 ad-hoc 重签修复与首次放行复验**（详见 [gatekeeper-adhoc-verification.md](gatekeeper-adhoc-verification.md)，证据 `docs/m0/artifacts/ticket-07/gatekeeper-adhoc/`）：`package-macos.sh` 现在在注入 LICENSE/声明**之后**、`hdiutil create` **之前**对最终 `.app` 执行 ad-hoc 重签（`codesign --force --timestamp=none --options runtime --sign -`，随后 `codesign --verify --deep --strict` 校验）。重建 DMG **3,822,711 B**，SHA-256 `783e4c8510e4c04a15416a06350399a21be36fb565606a00368bd646f8fd5106`；manifest `signed=false, signing="ad-hoc", notarized=false`（无开发者证书、不公证）。`codesign -dv`：`Identifier=dev.kart.native`、`flags=0x10002(adhoc,runtime)`、`Signature=adhoc`、`Sealed Resources version=2 rules=13 files=3`；`codesign --verify --deep --strict` **exit 0**（`valid on disk` / `satisfies its Designated Requirement`）；`spctl --assess` 仍 **rejected**，DMG 仍 `source=no usable signature`。真实 GUI 复验：从 DMG 复制并写入 `com.apple.quarantine "0083;…;KART-adhoc;"` 的副本首次 `open -n` 弹出「**未打开“KART.app”——Apple 无法验证“KART.app”是否包含可能危害 Mac 安全或泄漏隐私的恶意软件**」（按钮 完成 / 移到废纸篓），**不再是「已损坏」**；点「完成」后进程消失，系统设置「隐私与安全性 → 安全性」出现「已阻止“KART.app”以保护 Mac」与「**仍要打开**」按钮；点「仍要打开」出现确认框「打开“KART.app”？…」，再点「仍要打开」后，约 2 分钟时再次 `open -n`，两个 AppTranslocation 实例均出现 **720×592 的 KART 在屏窗口**（原实例在确认后约 6 秒内未出窗，时序未进一步归因）。未改系统安全设置、未清隔离属性；macOS 12 真机、干净机器与真实浏览器下载隔离仍未认证；详见新文档 §3–§4。

**macOS 12 兼容性**：`LSMinimumSystemVersion=12.0` 已写入 Info.plist；构建仍有 Go 标准库对象以 13.0 构建、链接目标 12.0 的已知 `ld` 警告。本机是 macOS 27.3.1，没有 macOS 12 机器 → macOS 12 真机启动【未认证】。

## 3. Ubuntu 22.04 / 24.04 / 26.04 amd64 deb【交叉构建与结构已验证；安装运行未认证】

### 3.1 构建与产物

命令：`native/scripts/package-linux.sh`（在 macOS 27.3.1 arm64 上交叉构建；`viva package --target linux --arch amd64 --format deb --no-sign`）。

| 产物（本机，不入库） | 大小 | SHA-256 |
|---|---|---|
| 最终 `native/build/packages/kart_0.1.0_amd64.deb` | 3,805,544 B（3.63 MiB） | `dae6ca6acbcf83dea18371310d1f6a089a85b167da8a3367f62ed1aba479769e` |
| Viva 原始 `native/build/kart_0.1.0_amd64.deb`（未含声明） | 3,861,938 B（3.68 MiB） | `b9661d22ff42b4c567008427567da726c7a0c487402b4e3c2b3c158cc1565084` |
| 程序 `usr/bin/kart` | 9,048,291 B | 见 `linux-deb-verify.json` |
| `THIRD_PARTY_NOTICES.md` | 77,107 B | — |
| `LICENSE` | 1,087 B | 与仓库一致 |

存证：`linux-manifest.json`、`linux-deb-verify.json`、`linux-deb-control.txt`、`linux-deb-files.txt`、`linux-desktop-entry.txt`、`linux-raw-deb-sha256.txt`、`linux-build.log`、`linux-binary-elf.txt`、`linux-dpkg-deb-info.txt`、`linux-third-party-notices.md`。

程序为 Linux x86-64 ELF（`linux-binary-elf.txt`）：`CGO_ENABLED=0`、`GOOS=linux`、`GOARCH=amd64`、`GOAMD64=v1`、`-trimpath`、stripped；`llvm-readelf -d` 显示动态 `NEEDED` 为 `libdl.so.2`、`libpthread.so.0`、`libc.so.6`，未检出 `GLIBC_*` 版本化符号名。二进制实际在 Ubuntu 22.04/24.04/26.04 上加载未验证（且 `go.mod` 的模块 go 版本、glibc 兼容性须在实机确认）。

### 3.2 包内容

`linux-deb-files.txt`（data.tar.gz）：

```
0755    9048291  usr/bin/kart
0644        333  usr/share/applications/dev.kart.native.desktop
0644       1087  usr/share/doc/kart/LICENSE
0644      77107  usr/share/doc/kart/THIRD_PARTY_NOTICES.md
0644       1433  usr/share/doc/kart/copyright
0644       7918  usr/share/icons/hicolor/128x128/apps/kart.png
0644      20316  usr/share/icons/hicolor/256x256/apps/kart.png
0644       2239  usr/share/icons/hicolor/48x48/apps/kart.png
0644       3096  usr/share/icons/hicolor/64x64/apps/kart.png
```

control 字段（`linux-deb-control.txt`）：

```
Package: kart
Version: 0.1.0
Architecture: amd64
Maintainer: kali20177 <2862606190@qq.com>
Installed-Size: 8953
Depends: libxcb1, libcairo2, libfontconfig1, libpango-1.0-0, libpangocairo-1.0-0, libglib2.0-0, libgtk-3-0t64 | libgtk-3-0, zenity | kdialog
Recommends: libxcb-cursor0, libvulkan1
Section: utils
Priority: optional
Homepage: https://github.com/kali20177/kart
Description: Native serial port debugging workbench
```

- 默认的 `libxcb1`/`libcairo2`/`libfontconfig1`/`libpango*`/`libglib2.0-0` 与 `libgtk-3-0t64 | libgtk-3-0` 来自 Viva（X11 与 Wayland 两种后端所需库；t64 名称覆盖 24.04+，旧名覆盖 22.04）。
- `Recommends: libxcb-cursor0, libvulkan1` 来自 Viva：前者让指针跟随桌面主题与大小，后者提供 GPU 加速；两者都有回退（固定指针/CPU 渲染），不是硬依赖。
- `zenity | kdialog` 来自本票的 `[linux] depends`（见 §6）。

desktop entry（`linux-desktop-entry.txt`）：`Name=KART`、`Exec=kart`、`Icon=kart`、`Terminal=false`、`Categories=Development;`、`Keywords=serial;uart;modbus;terminal;waveform;`、中文 `Name[zh_CN]`/`Comment[zh_CN]`/`Keywords[zh_CN]`、`StartupWMClass=kart`。

### 3.3 本机实际做过的校验

- `packaging.py verify-deb`：ar 成员顺序 `debian-binary / control.tar.gz / data.tar.gz`；`debian-binary == "2.0\n"`；control 含 Package/Version/Architecture/Maintainer/Description/Depends；`Installed-Size` 8953 与重算一致；`md5sums` 与 data.tar.gz 中每个常规文件的 MD5 一致；`usr/bin/kart` 为 0755，doc 文件为 0644；`LICENSE` 与仓库字节一致；`THIRD_PARTY_NOTICES.md` 含 `github.com/vivaui/viva v0.7.3`。
- macOS 自带 `ar tv` 能列出三个成员；`file` 识别为 `Debian binary package (format 2.0), with control.tar.gz, data compression gz`。
- `dpkg-deb` 在本机不存在（`command -v dpkg-deb` 为空），所以**没有**用 dpkg 工具校验；`package-linux.sh` 在存在 `dpkg-deb` 的主机上会自动额外跑 `dpkg-deb --info` 与 `--contents`。

### 3.4 未认证项与实机步骤

【未认证】：在 Ubuntu 22.04 / 24.04 / 26.04 上用 apt/dpkg 安装（依赖解析）、X11 与 Wayland 启动、CPU 光栅、IME、串口设备、文件对话框/通知、桌面菜单与图标、卸载。同一个 `kart_0.1.0_amd64.deb` 作为三个版本的候选包；是否一个构建即可覆盖三个版本需逐一安装确认（尤其 `libgtk-3-0t64`/`libgtk-3-0` 与 glibc 行为）。Linux 包没有类似 Gatekeeper/SmartScreen 的首次放行，dpkg 包未签名是预期。

每个 Ubuntu 版本（干净虚拟机或实机）建议执行：

```sh
sudo apt-get update
sudo apt-get install -y ./kart_0.1.0_amd64.deb      # 或 sudo dpkg -i … && sudo apt-get -f install
dpkg -s kart
dpkg -L kart
ls -l /usr/share/doc/kart/                           # LICENSE, THIRD_PARTY_NOTICES.md, copyright
kart &                                               # 或从桌面菜单启动
```

- 在 X11 会话（`echo $XDG_SESSION_TYPE` 为 `x11`，或登录界面的 “Ubuntu on Xorg”）与 Wayland 会话各启动一次；再试 `VIVA_SOFTWARE_RENDERING=1 kart`（无 GPU/软件渲染）与 `timeout 10s xvfb-run -a kart`（无显示环境冒烟，CI 草案使用）。
- 检查窗口、最小尺寸、文件对话框（§6 的矩阵）、文本选择/剪贴板/IME（§5）、串口列表与连接、退出清理。
- 卸载：`sudo apt-get remove kart`，确认 `/usr/bin/kart`、desktop、图标被移除，用户数据目录按新应用约定保留。

## 4. Windows 10/11 x64 NSIS【未认证】

**未构建**。原因：

- 本机没有 `makensis`（`viva doctor` 提示；`command -v makensis` 为空）。
- Viva 文档明确：“Apple 芯片上 Homebrew 版的 `makensis` 会崩溃，所以请在 Linux 或 Windows 上构建 Windows 安装程序。”
- 按票面要求不安装/不修改系统，也没有 Linux/Windows 机器可用。

`native/scripts/package-windows.sh` 在 macOS arm64 上主动拒绝并说明原因（exit 2）：

```
package: Viva documents that the Homebrew makensis crashes on Apple Silicon; build the NSIS installer on Linux or Windows (Ubuntu: sudo apt-get install nsis; Windows: winget install NSIS.NSIS)
```

（`windows-precheck.txt`）在 Linux/Windows 上，它先要求 `makensis`，然后 `go tool viva build --target windows --arch amd64`、从生成的 exe 生成声明、再执行：

```sh
go tool viva package --target windows --arch amd64 --format nsis --no-sign \
  --file "$TMP/LICENSE.txt=LICENSE.txt" \
  --file "$TMP/THIRD_PARTY_NOTICES.md=THIRD_PARTY_NOTICES.md"
```

预期输出 `native/build/packages/kart-0.1.0-windows-amd64-setup.exe`（Viva 的命名 `kart-<version>-windows-amd64-setup.exe`）。

**本机实际验证到的部分**：

- `go tool viva build --target windows --arch amd64` 成功：`native/build/kart-windows-amd64.exe` 8,059,392 B（7.69 MiB），SHA-256 `f1e5ec9df88b7d1f3ad9853ecf14cad240db37b4ae8abe10a2381c08a282c331`（`windows-exe-sha256.txt`）。
- PE 头（`windows-pe.txt`）：PE32+、machine 0x8664（x86-64）、GUI 子系统、**subsystem version 10.0**。Viva 的 NSIS 构建器用 `ProgramWindows` 读 PE 子系统版本，10.0 对应 `AtLeastWin10`（拒绝 Windows 10 之前的系统），与 spec 的 Windows 10/11 x64 目标一致。这是交叉编译检查，不是 NSIS 安装包，也不是发布交付物（spec 不发布 zip）。
- `viva.toml` 的 `windows.publisher = "kali20177"`、`scope = "user"`、`url` 已写入并受测试约束；`--file` 的两份文件语义依据 Viva 源码/文档（`tools/winpkg/extra.go`），未实际打包。

**未认证**：NSIS 构建本身、安装器内容（程序、`LICENSE.txt`、`THIRD_PARTY_NOTICES.md`、卸载器、开始菜单快捷方式、per-user 安装路径）、在 Windows 10 与 11 上安装/启动/卸载、SmartScreen 警告实测、`Get-AuthenticodeSignature`（预期 NotSigned，未运行）、无 GPU 虚拟机下的 CPU 光栅、串口、文件对话框、单实例。**SmartScreen 没有实测结果，不编造。**

Windows 主机上的验收步骤（待执行）：

1. 安装 NSIS 3（`winget install NSIS.NSIS` 或 `choco install nsis -y`），确认 `makensis` 在 PATH（通常在 `C:\Program Files (x86)\NSIS`）。
2. 在 Git Bash：`cd native && ./scripts/package-windows.sh`；核对 `build/packages/kart-0.1.0-windows-amd64-setup.exe` 的 SHA-256 与 `evidence/windows-manifest.json`。
3. 干净 Windows 10 与 Windows 11 x64 虚拟机各装一次：把安装器复制过去，运行，预期出现 SmartScreen “Windows protected your PC” → “More info” → “Run anyway”；完成 per-user 安装（无需管理员），从开始菜单启动。检查安装目录有 `LICENSE.txt`、`THIRD_PARTY_NOTICES.md`。
4. 启动冒烟：默认窗口出现、CPU 光栅（无 GPU 虚拟机；`VIVA_SOFTWARE_RENDERING=1` 与默认回退都要试）、最小窗口尺寸、保存/打开对话框、文本选择与右键粘贴、I/O。记录截图与 `Get-AuthenticodeSignature` 输出。卸载并确认快捷方式与安装目录清理。

## 5. Linux 原生文本输入：issue #75 的核对与方案【源码核对完成；Linux 运行未认证】

### 5.1 上游实际状态（重要更正）

spec 的实现约束里写着 “Viva v0.7.3 的已知边界（2026-12-30 核对）：… Linux 原生文本框缺鼠标选择与剪贴板编辑（上游 issue #75）”。核对上游后的事实是：

- 上游 issue [#75](https://github.com/vivaui/viva/issues/75) 的标题为 “Linux: native text fields lack selection/clipboard editing and long-selection clipping”，**已关闭**。维护者 2026-11-01 评论：已在提交 `84a5024`（以及 `c4334ea`）实现，将包含在 v0.2.2；该评论同时说明“Verified in a real window on Linux (X11, KDE)… **Not tested on Wayland or in the GTK shell**”。
- Viva v0.7.3 的发布说明 `docs/releases/0.2.2.md` 第 22 行（中文）/第 40 行（英文）明确列出：“Linux 原生文本框补齐拖动选择、双击与三击选择、Ctrl+A、Home、End 与按词移动，长文本随插入符滚动并裁剪在框内”。
- v0.7.3 源码 `internal/platform/linux/text_input_linux.go` 已包含：
  - `pointer()`（第 590 行起）：按下、移动、抬起处理；`PointerMove` 时发 `TextSetSelection{Start: dragAnchor, End: index}`（第 621–624 行），即拖动选择；拖出输入框仍按最近端选择（注释与 `nearestTextIndex`）；
  - `ownsChord()`（第 490 行起）：非终端的聚焦文本框优先接管剪贴板与编辑组合键（Ctrl+C/X/V、Insert 等，见 `platform.TextClipboardAction`/`TextEditingCommand`），先于应用快捷键；
  - `rebuild()`（第 313 行起）：长文本按光标滚动（第 376 行 `state.scroll = state.scrollFor(...)`），标签设置 `Clipped` 与输入框裁剪矩形（第 382 行），选区/组合文本只在框内绘制。
- 因此**不需要为 v0.7.3 预先自绘一套文本输入**。spec 中这条边界来自旧版本观察，应更新为“v0.7.3 已修复选择/剪贴板；上游仅在 X11/KDE 验证，目标 Ubuntu 的 Wayland 与 GTK shell 仍待验证”。

### 5.2 仍需在目标 Ubuntu 上验证的内容【未认证】

没有 Linux 机器或 VM 镜像，本票无法运行任何 Linux GUI 测试；`vivahead` 无头驱动也不覆盖 Linux 原生事件路由。P0 平台验证票应在 Ubuntu 22.04、24.04、26.04 的 X11 与 Wayland（以及如启用 `-tags vivagtk` 的 GTK 3 外壳）上逐项确认：

- 普通输入框（搜索框、发送框、设置字段）：鼠标拖动选择；双击选词、三击全选；Shift+点击扩展；拖出框仍选择；
- Ctrl+A、Ctrl+C/X/V、Shift+Insert 等在输入框聚焦时由输入框处理，不被应用快捷键抢走；粘贴含换行的文本到单行/多行字段的行为符合预期；
- 长文本在框内水平滚动、选区/光标/组合文本不溢出到相邻控件；
- 密码/安全字段不暴露内容、剪贴板失败不删除已选文本；
- 中/日文 IME（IBus/Fcitx，X11 与 Wayland）组合、候选窗跟随、Esc 取消；
- 中键粘贴（X11 PRIMARY）：Viva 文档 `docs/system-integrations.md` 第 188 行说明“An application that selects text should call SetPrimarySelection as the selection changes and read PrimarySelection on a middle click; the native text editors do not do this themselves yet.”——即原生文本框尚未自动处理 PRIMARY 选区，中键粘贴是已知待确认点（普通 Ctrl+C/V 剪贴板不受影响）。

### 5.3 如果目标平台验证失败：可执行的替代方案（不预先实现）

若上述验证在 Ubuntu 上发现残留缺陷，则按下面的落地计划替换**原生编辑视觉/事件**，而不是整体 fork Viva 组件库：

1. 在 `internal/ui` 增加自有的 `TextField` 包装组件（保持现有可访问名称与 `ui.WithID` 不变，页面只依赖这一层）。
2. 在 Linux 上给 `app.Config.TextInput` / 页面的 `TextInput` 提供者返回**不带平台 Editor** 的输入：`OnEvent` 把所有 `TextEvent`（插入/删除/移动/剪贴板/组合）应用到 KART 自己持有的 `text.Editor`（`ui.Field` 已有 `Text()`/`SetText`/`Selection`/`SetSelection`/`Composition`，`ui.Field.Restrict` 可限长）；应用自己绘制文本、选区、光标与组合下划线。
3. 在组件内部用 `gfx.TextEngine`（`HitFace`/`CaretFace` 或 `OffsetAt`/`Caret`）做指针命中与光标定位，处理 pointer down/move/up、双击/三击与 Shift 扩展；点击位置按滚动偏移换算；文本、选区、光标与组合文本按组件边界裁剪并随光标水平滚动。
4. 剪贴板走 Viva 的 `ui.SetClipboardText` / `app.ClipboardText()`（`ui/edit_menu.go`、`app` 系统接口；Linux 上 X11/Wayland 都已有实现），不自己调 `xclip`/`wl-copy`。`Secure` 字段禁用复制/剪切。
5. IME 组合依赖 Viva 的 Linux IM 事件（`OnEvent` 中带 `Composing`/`Composition` 的 `TextEvent`）；若应用自绘路径拿不到 IME 组合事件，则保留“组合期间走原生输入框、提交后切回自绘”的混合方案，或在上游修复前不对 Linux 启用自绘字段——这一点需要在实施票里用 IBus/Fcitx 实机先验证。
6. 验收：§5.2 的全部用例 + `go test ./...` + 无头可访问性/焦点/粘贴测试；另立一张平台验证/实现票，工作量保守估计 1–2 人日（不含三版本实机复测）。优先跟进上游是更省成本的做法。

本票**没有**实现自绘替换；当前 KART 只有 ticket 01 的最小表单字段，v0.7.3 的原生路径已足够进入 P0，但必须在目标 Linux 上认证后才能发布。

## 6. Linux 文件对话框、通知与最小依赖【源码核对；运行未认证】

### 6.1 Viva v0.7.3 的实际行为（源码依据）

`internal/platform/linux/system_linux.go`：

- 文件对话框（`OpenFiles` 756 行、`OpenDirectories` 约 788 行、`SaveFile` 824 行）：**先**走会话总线上的 XDG desktop portal（`org.freedesktop.portal.FileChooser`，经 Viva 自带的轻量 D-Bus 客户端）。只有当 portal 返回 `errServiceMissing` 时才回退到 `zenity`，再回退到 `kdialog`（`fileDialogBackend()`，第 1002–1010 行）；两者都不存在时返回包装了 `ErrUnsupported` 的错误：`file dialogs require the xdg-desktop-portal service, zenity or kdialog`（第 1009 行）。如果 portal 存在但返回其他错误（拒绝、DBus 失败等），**不会**回退，直接返回该错误。
- 通知（`SendNotification`，第 916 行）：先走 `org.freedesktop.Notifications` 服务；服务缺失时回退到 `notify-send --app-name=<name> -- <title> <body>`；两者都没有时返回 `ErrUnsupported`（提示需要 `notify-send`）。Linux 上没有点击回调。
- 致命错误对话框（`ShowFatalError`，第 933 行）：依次尝试 `zenity --error`、`kdialog --error`；都没有时静默不弹（调用方已记录日志）。
- 文档 `docs/system-integrations.md` 的 “Linux Boundary” 一节确认：文件对话框与通知先走 portal/通知服务，缺少时回退到已安装的 zenity/kdialog 或 notify-send；“Viva does not bundle GTK, Qt, or those utilities”。
- 这些是**源码与文档依据**，本票没有 Linux 机器可实际运行。

### 6.2 包依赖策略与本票选择

- `[linux] depends` 加入 `zenity | kdialog`：即使最小系统没有 portal，`apt install` 也会装上其中之一起码保证文件对话框可用。声明位于 `viva.toml`，由 `TestLinuxPackageMetadata` 固定，并已出现在最终 deb 的 `Depends`。
- 不把 `libnotify-bin` 设为硬依赖：M0 的 KART 没有调用通知；如果后续功能使用 `app.SendNotification`，再把 `libnotify-bin` 加进 `[linux] depends`（或确认目标桌面自带通知服务）。是否接受在无通知服务的环境下返回错误/降级，应在加入该功能时决定。
- `zenity` 与 `kdialog` 的界面观感、过滤语法、取消返回值不同；Viva 已适配（`openDialogArguments`/`saveDialogArguments`/`dialogFilter`），但真实桌面上的过滤器和取消行为仍需实机确认。

### 6.3 验证矩阵与探针

新增 `native/cmd/probe-linux-deps`（`//go:build linux`，不进入发布二进制；已交叉编译与 `GOOS=linux go vet` 通过，见 `linux-probe-build.txt`）。在 Ubuntu 主机上：

```sh
go run ./cmd/probe-linux-deps -what open     # 打开文件对话框，取消即可结束
go run ./cmd/probe-linux-deps -what save     # 保存文件对话框，取消即可结束
go run ./cmd/probe-linux-deps -what dir      # 目录选择，取消即可结束
go run ./cmd/probe-linux-deps -what notify   # 发送一条通知
```

每行输出 `name: kind=<ok|canceled|unsupported|error> ...`。建议在干净的 Ubuntu 虚拟机里按矩阵跑 `open`/`save`/`dir`/`notify`：

| 场景 | portal 服务 | zenity | kdialog | notify-send | 预期（源码推导） |
|---|---|---|---|---|---|
| 1. 完整桌面 | 有 | 有/无 | 有/无 | 有/无 | 文件对话框走 portal；通知走通知服务；`kind=ok` 或用户取消 `kind=canceled` |
| 2. 仅 zenity | 停掉/缺失 | 有 | 无 | 无 | 文件对话框走 zenity；通知若无服务且无 notify-send → `kind=unsupported` |
| 3. 仅 kdialog | 缺失 | 无 | 有 | 无 | 文件对话框走 kdialog；同上 |
| 4. 三者皆无（最小环境） | 缺失 | 无 | 无 | 无 | 文件对话框 `kind=unsupported`，错误文本应包含 `file dialogs require the xdg-desktop-portal service, zenity or kdialog`；通知 `kind=unsupported` |
| 5. 有 portal 但返回错误 | 有（拒绝/失败） | 任意 | 任意 | 任意 | 直接返回 portal 的错误，不回退（`kind=error`） |
| 6. 仅 notify-send | 缺失 | 无 | 无 | 有 | `-what notify` → `kind=ok`（通知由 notify-send 发出） |

停止/禁用 portal 的命令因发行版与桌面而异（例如在测试 VM 中 `systemctl --user stop xdg-desktop-portal` 或在最小环境里不安装 `xdg-desktop-portal*`；不要在日常使用的机器上随意停服务）。移除 zenity/kdialog 可用 `sudo apt-get remove zenity`、`sudo apt-get install kdialog` 切换；移除 notify-send 用 `sudo apt-get remove libnotify-bin`。每次切换后用 `command -v zenity kdialog notify-send` 与 `probe-linux-deps` 复核并截图/留存输出。

KART M0 的界面还没有调用文件对话框/通知的地方（录制目录、导出等是 P0/P1 功能）；这个探针验证的是 Viva 的依赖路径，真正接入功能后还要在相同矩阵下复测对应的 KART 操作。**以上结果本票全部【未认证】**。

## 7. Windows 10/11 与 Ubuntu 实机冒烟（均未执行）

本机没有 Windows 或 Ubuntu 主机，也没有配置好的虚拟机/容器镜像；按 spec 不以“假设有额外资源”推进。

- Windows 10/11 的步骤见 §4（安装 NSIS、构建、干净 Win10 与 Win11 各装一次、SmartScreen 放行、启动、CPU 光栅、对话框、串口、卸载）。
- Ubuntu 22.04/24.04/26.04 的步骤见 §3.4（apt 安装、`dpkg -L`、X11 与 Wayland、CPU 光栅、§5 文本输入、§6 对话框矩阵、串口、卸载）。
- CI 草案（§9）包含 Linux 的 `xvfb-run` 启动冒烟与 Windows 的 NSIS 构建，但**未运行**；CI runner 也不是 Windows 10/11 桌面或 macOS 12，因此不能替代真机/虚拟机验收。
- macOS 上的 CPU 光栅已用 `VIVA_SOFTWARE_RENDERING=1` 验证（ticket 01 的无头测试 + 本票打包副本的在屏窗口冒烟）；“Windows/Linux 无 GPU 虚拟机中可用”未测。
- 需要的人在环步骤：SmartScreen 与 Gatekeeper 的对话框确认、首次放行、Wayland 会话切换、IME、真实串口设备接入。

## 8. 性能基线（macOS arm64，打包产物）【已验证；其他平台未认证】

### 8.1 方法

`native/scripts/measure-package.sh` 挂载最终 DMG，把 `KART.app` 复制出来，再用 `native/scripts/measure-package.py` 测量；窗口可见时刻由 `native/scripts/window-ready.swift` 轮询 CoreGraphics 的在屏窗口列表得到（`CGWindowListCopyWindowInfo`，每 2 ms 检查该 pid 的 layer-0、onscreen=1 窗口）。每次启动后等 3 秒再采样内存与 CPU。

- **冷启动**：每个 trial 用 `ditto` 从基准 `.app` 新复制一份副本，记录该副本的**第一次**启动。没有清内核页缓存（需要 root），所以不是“重启后第一次”。
- **热启动**：同一副本在冷启动之后再启动（每个副本 3 次，共 9 次）。
- `launch_to_window_ms`：父进程 Popen `Contents/MacOS/kart` 之前到 WindowServer 首次列出该 pid 的在屏 layer-0 窗口，含探针启动开销（约几毫秒到十几毫秒）。
- 内存以 macOS 物理足迹为准：`footprint -p` 的 `Footprint`/`phys_footprint_peak`，并用 `vmmap -summary` 的 `Physical footprint`/`(peak)` 交叉核对；`ps -o rss=,%cpu=` 仅作对照（RSS 含共享页）。

### 8.2 结果（最终 DMG，3 次冷启动、9 次热启动）

| 指标 | 冷启动（首次启动新副本） | 热启动（同一副本再次启动） |
|---|---|---|
| 启动→窗口在屏，中位数（范围） | **364.82 ms**（359.49–423.73，n=3） | **197.32 ms**（187.48–208.26，n=9） |
| 首次 Paint 内部中位数（`first-paint`，包初始化起） | 3.877 ms | 2.795 ms |
| 首次 Paint 外部中位数（Popen→读到 first-paint 行） | 164.48 ms | 11.20 ms |
| 物理足迹 `footprint` 中位数 | **28.0 MB** | **28.0 MB** |
| `phys_footprint_peak` 中位数 | 31.0 MB | 31.0 MB |
| `vmmap` 物理足迹 / 峰值中位数 | 27.8 / 31.3 MB | 27.7 / 31.2 MB |
| `ps` RSS（含共享页，仅对照） | 87.7 MB | 87.6 MB |
| 空闲 CPU（启动后约 3 s） | 0.0% | 0.0% |
| 窗口 bounds（points，含标题栏；中位数） | 720×592 | 720×592 |

完整逐次样本与定义见 `measure-package.json`、`measure-package.md`、`measure-package.log`。冷启动三次样本为 423.73、364.82、359.49 ms；热启动 9 次为 187.48–208.26 ms；未剔除任何样本。

### 8.3 安装包体积

| 产物 | 大小 |
|---|---|
| macOS DMG（最终，含声明） | 3,867,722 B（3.69 MiB） |
| `KART.app` bundle 合计 | 7,996,140 B（7.63 MiB） |
| macOS 发布可执行文件 | 7,750,386 B（7.39 MiB） |
| Linux deb 最终 | 3,805,544 B（3.63 MiB） |
| Linux deb 内程序 | 9,048,291 B（8.63 MiB） |
| （Windows 交叉编译 exe，非交付物） | 8,059,392 B（7.69 MiB） |

### 8.4 最小窗口尺寸与口径

- 默认内容窗口 720×560，最小 520×420：由 `internal/app/app.go` 的常量传给 `desktop.Configure`，由 `TestWindowSizeBaseline` 固定；默认窗口在 WindowServer 上的外框为 720×592（含标题栏）。
- 系统层面的最小尺寸拦截**未验证**：尝试用 System Events（AppleScript）读取/设置窗口尺寸，进程存在但 `count of windows` 为 0（Viva 自绘窗口不出现在 AX 窗口列表），无法自动把窗口拉小来验证。因此“最小窗口 520×420”目前是**配置值 + 测试**，不是 OS 实测结果 → 【未认证】。
- 探针只证明窗口出现在 WindowServer 的在屏列表，不证明像素内容；像素与可访问性由 ticket 01/02 的 vivahead 测试覆盖。

### 8.5 对照 spec 门禁（仅本机、单会话）

- 冷启动 < 1.5 s：本机 364.82 ms 中位（最大样本 423.73 ms）✓（口径为启动→窗口在屏；与 ticket 01 的首次 Paint 口径不同，后者约 3–5 ms）。
- 热启动 < 1 s：197.32 ms 中位 ✓。
- 空闲 CPU≈0%：0.0% ✓。
- 单会话空闲内存 ≤ 80 MiB：物理足迹 28 MB（峰值 31 MB）✓；`ps` RSS 约 87.6–87.7 MB 是共享页口径，不用于该门禁。
- 安装包 < 40 MiB：DMG 3.69 MiB、deb 3.63 MiB ✓；“较旧 Electron 版至少降低 50%”**未评估**——本票没有在本机实测旧 Electron 安装包基线（工作树没有 `release/` 产物）。需要单独测量旧版基线后才能下这个结论。
- 以上仅为空载启动基线；1 MiB/s 串口、20 万波形点、5000 条消息、5000 行终端、8 小时浸泡等性能/稳定性门禁不在本票范围。Windows 与 Linux 的同等基线【未认证】。

## 9. CI 矩阵草案（未运行）

新增 `.github/workflows/native-package.yml`（没有修改现有 `.github/workflows/ci.yml`）：
可用 `ruby -ryaml -e 'YAML.load_file(".github/workflows/native-package.yml")'` 解析；现有 `ci.yml` 也能解析。**没有在 GitHub Actions 上运行过**，不声称 CI 通过。

| job | runner | 做什么 | 上传 artifact |
|---|---|---|---|
| `metadata` | `ubuntu-24.04` | 安装 Go 1.27.5 与 Python 3.12；`native/scripts/test-packaging.sh`（元数据测试、Python self-test、shell `bash -n`、`py_compile`）；`go vet ./...`；`go tool viva vet ./...` | 无 |
| `macos-dmg` | `macos-15`（Apple Silicon） | `native/scripts/package-macos.sh`（构建、注入、hdiutil、挂载校验、含空格/中文路径的窗口冒烟、默认与 CPU 光栅） | `kart-macos-arm64-dmg`（`.dmg` + evidence） |
| `linux-deb` | `ubuntu-22.04` / `ubuntu-24.04` / `ubuntu-26.04` | `native/scripts/package-linux.sh`；随后草案步骤：`apt-get install ./kart_0.1.0_amd64.deb`、`dpkg -s/-L`、`timeout 10s xvfb-run -a kart`（124 视为仍在运行） | `kart-ubuntu-<版本>-amd64-deb`（`.deb` + evidence） |
| `windows-nsis` | `windows-2022` | `choco install nsis`、`native/scripts/package-windows.sh` | `kart-windows-x64-nsis`（`.exe` + evidence） |

注意事项（启用前）：

- `ubuntu-26.04` 的 GitHub 托管 runner 标签在编写时未确认可用；若没有，应改为在 `ubuntu-24.04` 上用 `ubuntu:26.04` 容器（或推迟该 job）。
- `windows-2022` runner 是 Windows Server，不是 Windows 10/11 桌面；它只能验证构建，不能替代 §4 的桌面验收与 SmartScreen。
- Linux 的 `xvfb-run` 冒烟是草案（X11、无真实桌面/文件对话框/IME），且 `package-linux.sh` 依赖的 deb 结构校验在 CI 里还会由 `dpkg-deb` 复核（当存在时）。
- macOS 的 Gatekeeper 首次放行与 `verify-macos-gatekeeper.sh`、`measure-package.sh` 没有放进 CI（需要 GUI 会话与性能安静环境）。
- CI 使用的 Go 版本固定为 `1.27.5`（与本次实测一致），升级需与 Viva 升级一起重新验证。

## 10. 本机最终验证命令

完成前合并最新 `go-viva-integration` 后重跑；输出日志在 `docs/m0/artifacts/ticket-07/`：`go-test.log`、`go-test-vivahead.log`、`go-vet.log`、`viva-vet.log`、`viva-build.log`、`test-packaging.log`。

| 命令 | 结果（2026-12-31 本机） |
|---|---|
| `go test ./... -count=1`（`native/`） | 通过：e2e 10.15s；internal/app 0.62s；internal/mcp 1.93s；internal/serial 0.60s（合并 ticket 05 后新增）；internal/proto、terminal、theme、tiling、tilingui、ui、waveform、waveformui 全部 ok（`go-test.log`） |
| `go test -tags vivahead ./... -count=1` | 通过（额外包含离屏像素/截图测试；`go-test-vivahead.log`） |
| `go vet ./...` | 通过（无输出；`go-vet.log`） |
| `go tool viva vet ./...` | 通过（无问题；`viva-vet.log`） |
| `go tool viva build` | 通过：`build/kart` darwin/arm64，7,750,386 B，stripped；有已知 `ld` 警告（对象为 macOS 13.0 构建、链接目标 12.0；`viva-build.log`） |
| `./scripts/test-packaging.sh` | 通过（元数据 5 个测试 + `packaging.py self-test` + `bash -n` + `py_compile`；`test-packaging.log`） |
| `GOOS=linux GOARCH=amd64 go build ./cmd/probe-linux-deps` 与 `go vet` | 通过（`linux-probe-build.txt`） |
| `./scripts/package-macos.sh` | 执行成功（exit 0）；DMG 3,867,722 B，manifest 见 §2 |
| `./scripts/package-linux.sh` | 执行成功（exit 0）；deb 3,805,544 B，manifest 见 §3 |
| `./scripts/verify-macos-gatekeeper.sh` | 执行成功；结果见 §2.3 |
| `./scripts/measure-package.sh` | 执行成功；结果见 §8 |
| `./scripts/package-windows.sh` | 在本机 macOS arm64 按设计拒绝（exit 2，缺 Linux/Windows + `makensis`）；`windows-precheck.txt` |
| `ruby -ryaml -e 'YAML.load_file(".github/workflows/native-package.yml")'` | 解析通过（语法/结构检查；未在 Actions 运行） |

## 11. 未认证项、风险与后续

1. **Windows**：NSIS 安装包未构建；Windows 10/11 实机或虚拟机的安装、启动、SmartScreen、CPU 光栅、串口、对话框、卸载均未认证；需要 Windows 或 Linux + `makensis` 构建机与 Windows VM/主机。
2. **Ubuntu**：22.04/24.04/26.04 三个版本的 apt/dpkg 安装、X11/Wayland 启动、IME、文件对话框、通知、串口、卸载均未认证；需要三台 VM/主机。deb 由 Python 重写，已通过结构与 md5 校验，但尚未经 `dpkg-deb`/`dpkg` 实跑。
3. **macOS**：macOS 12 真机未测（构建有已知 `ld` 警告）。交互式 Gatekeeper 首次打开已完成两轮真实 GUI 复验：未签产物被报「已损坏」、无「仍要打开」（[real-window-verification.md](real-window-verification.md)）；ad-hoc 重签后走标准「未打开 / Apple 无法验证 → 完成 → 系统设置 → 仍要打开 → 确认 → 仍要打开」路径，放行后再次 `open -n` 可见 720×592 在屏窗口（[gatekeeper-adhoc-verification.md](gatekeeper-adhoc-verification.md)）。确认框点「仍要打开」后原实例未在 6 秒内出窗，时序未归因；右键「打开」路径未单独测试。干净机器、真实浏览器下载隔离、macOS 13–26 的行为未测；此前无交互会话中合成隔离副本在 `spctl` 拒绝下仍被 `open` 启动（AppTranslocation）与 GUI 拦截相反，不能推广为“不会拦截”。
4. **最小窗口尺寸**：只有配置与单测（520×420），OS 层强制未验证。
5. **旧 Electron 基线**：本票未测，“较旧版降低 50%”未评估；DMG/deb 体积与启动/内存数据只能证明本实现自身的基线。
6. **CI 草案**：未在 GitHub Actions 运行；`ubuntu-26.04` runner 标签可用性待确认；CI 不能替代 Windows/macOS/Linux 人工验收。
7. **KART 功能与 Linux 依赖**：M0 的界面尚无文件对话框/通知调用点；接入后需按 §6 的矩阵复测。`libnotify-bin` 未列硬依赖，等有通知功能再决定。
8. **Linux 原生文本输入**：v0.7.3 已有修复（上游 X11/KDE 验证），但目标 Ubuntu 的 Wayland/GTK shell、IME、中键 PRIMARY 粘贴未验证；失败时的自绘替代方案与验收见 §5.3，尚未实现。
9. **签名**：已改为对注入声明后的 `.app` 做 bundle ad-hoc 重签（`codesign --sign -`，见 §2.3 与 [gatekeeper-adhoc-verification.md](gatekeeper-adhoc-verification.md)）；`codesign --verify --deep --strict` exit 0，隔离首次打开因此获得「仍要打开」路径。仍无 Developer ID 证书、未公证（按 spec 不做），`spctl --assess` 仍拒绝；ad-hoc 只在本机有效，不能替代发布签名。
10. **DMG 不逐字节可重现**（HFS+ 时间戳）；deb 的最终字节由 Python gzip 决定，跨 Python 版本可能不同；都需要记录每次构建的 SHA-256。

**对 M0 判断的建议**：macOS 侧已有可复核的 DMG、启动冒烟与性能基线；Linux 侧只有可复核的 deb 试样与结构校验；Windows 侧没有安装包。三平台 M0 门禁（尤其 Windows 10/11 实测与 Ubuntu X11/Wayland 实测）需在拿到对应主机/虚拟机后按本票的脚本与步骤补齐，本票不代填“已通过”。

## 12. CI 实跑（2026-12-31 夜，GitHub Actions）

GitHub Actions `Native packages` run **53007679509**（PR #1，提交 `9965fa8`）全部 6 个 job 成功，证据与日志摘录见 [ci-package-run.md](ci-package-run.md)。

- Windows x64 NSIS 在 `windows-2022` runner 构建成功（安装器 2,808,700 B），`/S` 安装退出 0，安装后的 `kart.exe` 启动 6 秒仍存活且主窗口标题 `KART`（handle 131466），保存截图，`/S` 卸载后 exe 消失。仍非 Windows 10/11 实机，SmartScreen/CPU 光栅 VM/串口未认证。
- Ubuntu 22.04 / 24.04 / 26.04 均完成 deb 构建与结构校验、apt 安装、Xvfb（X11）启动；`xdotool` 看到可见 `KART` 窗口 720x560，另一次 10s 超时运行保持存活。Wayland、真实桌面、IME、文件对话框、通知、串口与卸载残留未认证。
- macOS DMG 在 `macos-15` arm64 runner 构建成功并通过 `package-macos.sh` 的复制启动/窗口检查（默认与 CPU 光栅）；macOS 12 真机、干净机器与真实浏览器下载隔离仍未认证。
- 本轮修复了 vendored cvt 通知收集（`7a6f97e`）与 Windows 本机构建产物命名（`9965fa8`）两个 CI 问题；工作流补强见 `ecd10ff`。
