# 旧版 Electron/Vue KART（0.1.0，macOS arm64）基线测量

> 目的：给 [go-no-go.md](go-no-go.md) 的性能门槛（尤其 ticket 08 的旧版基线缺口）提供旧版实测数据。旧仓库 `/Volumes/hiksemi/zcode-work/kart` 的源码与交付物未改动（HEAD `6ce9403`，tracked 变更 0）；本文件与 `artifacts/old-baseline/` 是新增证据。新实现数值全部取自已有文档（ticket-01、ticket-07、go-no-go），未重测。

## 1. 摘要

| 指标 | 旧 Electron/Vue 0.1.0 | 新 Go+Viva（已归档） | 旧 / 新 |
| --- | --- | --- | --- |
| macOS DMG | **104,306,515 B**（99.47 MiB） | 3,867,722 B（3.69 MiB） | 26.97×；新较旧 **−96.29%** |
| `.app` bundle（逻辑字节合计） | **265,450,968 B**（253.15 MiB，271 文件） | 7,996,140 B（7.63 MiB） | 33.20×；**−96.99%** |
| 冷启动→窗口在屏（默认更新器，n=5） | 中位 **2,619.42 ms**（2,225.41–3,971.56） | 364.82 ms（n=3） | **7.18×** |
| 热启动→窗口在屏（默认更新器，n=5） | 中位 **925.85 ms**（787.06–1,407.63） | 197.32 ms（n=9） | **4.69×** |
| 空闲物理足迹，整个应用进程树（窗口后 15 s 等待，约 21 s 采样） | 中位 **251 MB**（冷 243–254；热有 132 MB 离群） | 28.0 MB（单进程，peak 31.0） | **≈9.0×** |
| 空闲物理足迹，仅主进程 | 51–52 MB | 28.0 MB（整个应用） | ≈1.8× |
| 空闲 CPU | `top` 瞬时 **0.0%**（仅首次冷启样本 1.9%）；`ps %cpu` 合计中位 0.0–0.3% | 0.0%（`ps`） | 均≈0 |

- 旧版进程树 = 主进程 + GPU helper + Renderer helper + Utility helper（4 个；更新弹窗出现时曾见 6 个）。**整应用比较应用进程树合计 footprint**；只看主进程会低估旧版 ~5 倍。
- 旧版在**解锁的**桌面会话中仍不能以交付原样启动：macOS 27.3.1 的 AMFI/ASP 拒绝其 linker-signed bundle（见 §3）。上表旧版数据来自**每个试验用 `ditto` 新复制、再 ad-hoc 重签**的临时副本；`app.asar`、`dist/`、`dist-electron/` 未改。因此这是“旧实现 + Electron 31.7.7”的性能基线，不等于旧 DMG 在 macOS 27 上可原样运行的证明。
- 旧版启动/内存结论在 5+5 默认运行与 3+3 受控运行（把旧版自带的更新检查指向不可达本地源，避免弹窗与网络）下一致；主要波动来自 Chromium 内存回收与自动更新网络结果。

## 2. 旧版产物与版本

- 旧仓库：`/Volumes/hiksemi/zcode-work/kart`，`git rev-parse HEAD` = `6ce94036e99a8027c2bb5a6a9a2475bb21b5545b`；`package.json` 版本 **0.1.2**；`release/` 的安装包与包内 `app.asar`、`Info.plist`、运行日志版本均为 **0.1.0**（`应用启动: v0.1.0 electron=31.7.7 chrome=126.0.6478.234 node=20.18.0 platform=darwin/arm64`，`boot: KART v0.1.0 (b363139)`）。即“源码 0.1.2 / 已打包产物 0.1.0”，本文所有基线对应已打包的 0.1.0。
- `release/` 内容：`KART-0.1.0-arm64.dmg`（104,306,515 B，SHA-256 `0ebeb1fe…dee3d71`）、`KART-0.1.0-arm64.zip`（99,559,447 B，SHA-256 `d6a76e89…5f29d5a0`）、两个 `.blockmap`、`latest-mac.yml`、`builder-debug.yml`、`builder-effective-config.yaml`；`release/mac-arm64/` 为空。**没有**旧 Windows/Linux 安装包。
- DMG 与 ZIP 的 `KART.app` 载荷逐文件 SHA-256 比对：**271/271 个文件完全一致，0 个不同**（`evidence/dmg-vs-zip.txt`）。DMG 镜像 `Total Bytes` 339,478,528 B（UDZO 压缩）；ZIP 与 DMG 包内含同一 `.app`。
- `.app`：`CFBundleIdentifier=com.kart.app`，`CFBundleShortVersionString=0.1.0`，`CFBundleVersion=0.1.0`，可执行 `Contents/MacOS/KART`（50,472 B，SHA-256 `ad7527ee…90fbd14`）；Electron 31.7.7。旧 `builder-effective-config.yaml` 写的是 `productName: serial-demo`、`appId: com.serial-demo.app`、`electronVersion: 31.7.7`（与包内 `com.kart.app` 不同，沿用 ticket-08 记录）。
- 体积构成（逻辑字节）：`Electron Framework` 150,573,632 B（143.6 MiB）、`app.asar` 24,048,439 B（22.93 MiB，SHA-256 `8e2fc08d…90fbd14` 见 `shipped-artifact.json`）、`libvk_swiftshader.dylib` 16,542,392 B、`icudtl.dat` 10,468,208 B、`libGLESv2.dylib` 7,266,992 B、`resources.pak` 5,547,170 B、`libffmpeg.dylib` 2,094,912 B、`locale.pak` 1,409,920 B。`du -sk` 为 260,308 KiB（266,555,392 B，块配额）。
- `app.asar` 内含 `dist/`、`dist-electron/`、`node_modules/`（serialport 绑定、node-pty 等）与 `package.json`。

## 3. 启动阻塞与测量副本

### 3.1 交付原样启动：macOS 27.3.1 拒绝（未修改原包）

解锁会话（截图/OCR 成功；无锁屏提示）下，把 ZIP 解到 `/tmp/kart-old-baseline/app/` 后直接执行 `Contents/MacOS/KART`（已取消 `ELECTRON_RUN_AS_NODE`、已隔离 `HOME` 与 `--user-data-dir`）：

- 主进程停在 `_dyld_start`（`sample` 调用栈只有 `_dyld_start`，RSS 约 16–32 KB，0 个子进程，0 个 CG 窗口，无 stdout/stderr）；等待 15–25 s 不变。
- 内核日志（`evidence/shipped-app-kernel-log.txt`）：
  `AMFI: '…/KART.app/Contents/MacOS/KART' has no CMS blob?` → `Unrecoverable CT signature issue, bailing out.` → `AppleSystemPolicy: ASP: Security policy would not allow process`。
- `codesign --verify --deep --strict` 失败（`code has no resources but signature indicates they must be present`）；`spctl --assess` 返回 `notarization indicates this code has been revoked`；签名仅为 `adhoc,linker-signed`、`Info.plist=not bound`（`evidence/shipped-app-rejection.txt`）。
- 因此上一轮 ticket-08 记录的“32 KB 进程、无窗口、无子进程”在解锁会话同样复现；**根因是签名/策略拒绝，不只是锁屏**。旧 DMG 在本机（macOS 27.3.1）无法开箱启动，这本身是一个需向 lead 报告的兼容性事实。

### 3.2 本次如何取得可运行副本（仅 /tmp 临时副本）

1. 从 ZIP 解出原包到 `/tmp/kart-old-baseline/app/KART.app`，未改任何文件。
2. 每个冷启动试验用 `ditto` 复制一份新副本到 `/tmp/kart-old-baseline/run1-work/cold-<n>/KART.app`，仅对副本执行：
   `codesign --force --deep --sign - --entitlements entitlements.plist <copy>`（entitlements：`allow-jit`、`allow-unsigned-executable-memory`、`allow-dyld-environment-variables`、`disable-library-validation`），然后 `codesign --verify --deep --strict` 通过。
3. 启动时清理环境变量 **`ELECTRON_RUN_AS_NODE`**（本会话 harness shell 默认导出为 1；不移除时 Electron 以普通 Node 运行，报 `bad option: --user-data-dir`，无窗口）。每个副本用 `--user-data-dir=<copy>/profile`、隔离 `HOME`、`TMPDIR`；所有启动日志确认写入副本的 `profile/logs/`，真实 `~/Library/Application Support/kart` 与 `com.kart.app` 未被写入（证据：`evidence/` 说明与实测 find 无近期文件）。早期一次未隔离的短探测只改动了 `~/Library/Preferences/com.kart.app.plist` 的 mtime（泛用 AppKit 键），未改旧版用户数据。
4. 以副本启动后：主进程 + 3 个 helper，窗口 `KART`，`CGWindowList` bounds 1100×760 pt，OCR 在窗口出现后约 15 s 确认完整主界面（见 §7.3）。

> 重签只改变副本的代码签名（可执行文件/框架/helpers 的签名页），不改 `app.asar`、`dist/`、`dist-electron/`、`package.json` 或业务代码；测量只读副本，结束后已删除副本与 profile。

## 4. 口径

与 ticket-07 的 `native/scripts/measure-package.py` 对齐，旧版适配如下（脚本见 `artifacts/old-baseline/scripts/measure-old.py`、`settled-check.py`、`window-probe.swift`）：

- **冷启动**：对每一轮用 `ditto` 新复制的 `.app`（新副本、新 `--user-data-dir` profile、新 `HOME`、新 `TMPDIR`）的**第一次**启动。没有清内核页缓存（需要 root），不是“重启后第一次”；`ditto`/`codesign` 会读一遍副本文件，也会预热缓存。`n=5`（默认更新器）+ 受控 `n=3`。
- **热启动**：同一副本、同一 profile 在冷启动试验结束后约 2 s 的**再次**启动。`n=5` / `n=3`。
- **启动→窗口在屏 `launch_to_window_ms`**：Popen `Contents/MacOS/KART` 之前到 CoreGraphics `CGWindowListCopyWindowInfo`（`.optionOnScreenOnly`）首次列出该 pid 的 **onscreen、layer-0** 窗口；`window-probe.swift` 每 2 ms 轮询，含探针进程启动开销（本次 `launch_to_window_ms − probe_ready_ms` 为 8.5–49.6 ms；每轮前预热过探针二进制）。窗口尺寸为 `CGWindowBounds`（points，1100×760；不含对像素内容的断言）。
- **空闲采样时刻**：窗口在屏后等待 **15 s**；随后 `ps -o rss=,%cpu=`（`top -l 2 -s 1` 取第二个样本的瞬时每进程 `%CPU`）；再对进程树每个进程执行 `footprint -p`（`Footprint`、`phys_footprint_peak`），主进程额外 `vmmap -summary`（`Physical footprint`、peak）交叉核对。内存采样完成于窗口后约 21 s（15 s 等待 + 2 s `top` + footprint 用时）；逐样本的 `footprint_sampled_after_window_s` 记录在 `measure-old.json`。
- **进程树**：主 pid 的递归子进程 + 命令行含本次唯一 profile 路径的 `KART.app`/`KART Helper` 进程（避免漏掉被重挂的 helper）。
- **物理足迹**：以 `footprint -p` 的 `Footprint` 为准，**整应用=树内所有进程之和**（同时给出仅主进程）；`vmmap -summary` 用于主进程交叉核对；`ps` RSS 含共享页、只作对照（本次 RSS 受内存压力影响波动很大，不能用于门禁判定）。
- **空闲 CPU**：`top -l 2` 第二样本的瞬时 `%CPU` 之和为主；`ps -o %cpu=` 是含启动期的衰减平均，单列。
- **稳定态检查**（`settled-check.py`）：同一路径在窗口后目标 15 s 截图并 OCR、随后在约 22 s 采内存；目标 30 s 再截图/OCR、约 36 s 采内存，用来确认 15 s 时 UI 已加载，并观察内存随时间/更新弹窗的变化。OCR 用 Vision（`ocr.swift`）。

## 5. 安装包体积

| 产物 | 字节 | MiB | 说明 |
| --- | ---: | ---: | --- |
| `KART-0.1.0-arm64.dmg` | 104,306,515 | 99.47 | UDZO，镜像总字节 339,478,528 |
| `KART-0.1.0-arm64.zip` | 99,559,447 | 94.95 | 仅存档对照；新实现不发布 ZIP |
| `KART.app`（逻辑合计，271 文件） | 265,450,968 | 253.15 | `du -sk` = 260,308 KiB |
| 其中 `app.asar` | 24,048,439 | 22.93 | Vue 渲染层 + 主进程 + node_modules |
| 其中 `Electron Framework` | 150,573,632 | 143.60 | |

对比新实现（ticket-07）：DMG 3,867,722 B（3.69 MiB）→ 较旧 **−96.29%**；ad-hoc 后 3,822,711 B → **−96.34%**；bundle 7,996,140 B → **−96.99%**；可执行 7,750,386 B。新实现没有 ZIP，旧 ZIP 与旧 DMG 相比新 DMG 为 **−96.12%**（仅参考）。旧 Windows/Linux 安装包不存在 → 这两个平台的体积基线仍未校准。

## 6. 启动时间

逐次样本（ms，`launch_to_window_ms`）：

| 条件 | 样本（按试验次序） | 中位 | 最小–最大 |
| --- | --- | ---: | --- |
| 冷启动，默认更新器（n=5） | 3971.56, 2333.19, 2619.42, 3379.49, 2225.41 | **2619.42** | 2225.41–3971.56 |
| 热启动，默认更新器（n=5） | 1407.63, 925.85, 1080.50, 860.94, 787.06 | **925.85** | 787.06–1407.63 |
| 冷启动，受控更新源（n=3） | 2664.22, 2453.82, 2343.26 | **2453.82** | 2343.26–2664.22 |
| 热启动，受控更新源（n=3） | 939.47, 927.34, 879.74 | **927.34** | 879.74–939.47 |

- 默认更新器=不设任何覆盖（旧版启动 5 s 后自动检查 GitHub 更新）；受控=设旧版自带的 `KART_UPDATE_FEED=http://127.0.0.1:9/`，检查在 ~5 s 以 `net::ERR_UNSAFE_PORT` 快速失败，不弹更新窗（旧代码把该环境变量定义为本地 e2e 覆盖项，见 `src/main/Updater.ts`）。
- 窗口尺寸全部样本为 1100×760 pt；探针就只有效样本记录（无失败、无超时）。所有样本保留，未剔除离群值：冷启动首个样本 3971.56 ms 是机器负载最高时（首次试验）的离群；热启动 1407.63 ms 是首次热启离群。
- 对比新版（ticket-07）：冷 364.82 ms（359.49–423.73，n=3）、热 197.32 ms（187.48–208.26，n=9）→ 旧版中位约为新版 **7.18×（冷）/ 4.69×（热）**。旧版冷启动样本的绝对离散（2.2–4.0 s）主要来自共享机器负载（8 核/8 GiB，测量期间 1 分钟 load average 3.1–7.7，Chrome/DSH/WindowServer/另一代理在建），不是测量脚本失败。

## 7. 空闲内存与 CPU

### 7.1 主测：默认更新器，5 冷 + 5 热，窗口后 15 s 等待（约 21 s 采样）

| 启动 | 次序 | 树 footprint MB | 树 peak MB | 主进程 footprint（peak）MB | 主进程 vmmap fp/peak MB | 树 RSS MB | 主进程 RSS MB | `ps` %CPU 合计 | `top` 瞬时 %CPU 合计 |
| --- | --- | ---: | ---: | ---: | --- | ---: | ---: | ---: | ---: |
| 冷 | 1 | 244 | 329 | 52 (55) | 52.0 / 54.5 | 180.0 | 50.2 | 0.1 | 1.9 |
| 冷 | 2 | 243 | 329 | 51 (55) | 50.8 / 54.5 | 168.8 | 59.5 | 0.1 | 0.0 |
| 冷 | 3 | 254 | 325 | 51 (51) | 50.9 / 51.3 | 202.7 | 77.1 | 0.3 | 0.0 |
| 冷 | 4 | 253 | 326 | 51 (51) | 50.9 / 51.3 | 94.3 | 35.9 | 0.0 | 0.0 |
| 冷 | 5 | 251 | 334 | 52 (54) | 52.4 / 54.5 | 227.4 | 69.2 | 0.2 | 0.0 |
| 热 | 1 | **132** | 137 | 50 (50) | 49.6 / 49.9 | 100.5 | 40.9 | 0.0 | 0.0 |
| 热 | 2 | 254 | 336 | 51 (51) | 50.9 / 51.1 | 272.5 | 88.5 | 0.0 | 0.0 |
| 热 | 3 | 254 | 317 | 54 (54) | 53.8 / 53.9 | 171.2 | 64.1 | 0.0 | 0.0 |
| 热 | 4 | 245 | 324 | 52 (52) | 51.5 / 51.5 | 321.3 | 107.9 | 0.0 | 0.0 |
| 热 | 5 | 252 | 334 | 52 (54) | 52.0 / 54.0 | 275.9 | 106.6 | 0.0 | 0.0 |

- 中位：冷树 **251 MB**（peak 329）、热树 **252 MB**（peak 324；含离群，若剔除 hot-1 则 252–254）；主进程 51–52 MB（peak 52–55）；vmmap 交叉：主进程 49.6–53.8 MB（peak 49.9–54.5 MB），与 `footprint` 同量级。
- `ps` RSS 仅对照：冷树 94.3–227.4 MB、热树 100.5–321.3 MB，离散很大且与 footprint 不同步（共享页 + 内存压缩/换出），不适合当门禁口径。
- 空闲 CPU：`top` 瞬时 10 个样本中 9 个为 0.0%，唯一非零是冷 1 的合计 1.9%（主进程 1.9%，与首次启动/更新检查期的残留活动一致）；`ps %cpu` 合计 0.0–0.3%。即**空闲 CPU≈0%**。
- 离群 hot-1（树 132 MB）保留在数据中：主 50、GPU 18、utility 13、renderer 51 MB；同副本随后热启为 254 MB。未定因；可能是 Chromium 刚启动后尚未分配/已快速回收的中间态。中位数/范围已同时给出，不把它当唯一代表，也不剔除。

### 7.2 受控：`KART_UPDATE_FEED=http://127.0.0.1:9/`，3 冷 + 3 热

| 启动 | 次序 | 树 footprint MB | 树 peak MB | 主进程 footprint（peak）MB | 主进程 vmmap fp/peak MB | 树 RSS MB | `ps` %CPU 合计 | `top` 瞬时 %CPU 合计 |
| --- | --- | ---: | ---: | ---: | --- | ---: | ---: | ---: |
| 冷 | 1 | 243 | 322 | 51 (51) | 50.9 / 51.3 | 165.6 | 0.2 | 0.0 |
| 冷 | 2 | 244 | 321 | 51 (51) | 50.9 / 51.3 | 208.2 | 0.2 | 0.0 |
| 冷 | 3 | 248 | 317 | 51 (51) | 50.8 / 51.2 | 195.2 | 0.2 | 0.0 |
| 热 | 1 | 247 | 334 | 51 (51) | 50.9 / 50.9 | 233.4 | 2.5 | 0.0 |
| 热 | 2 | 253 | 322 | 51 (51) | 50.8 / 51.0 | 266.0 | 0.0 | 0.0 |
| 热 | 3 | 243 | 329 | 51 (51) | 50.9 / 51.1 | 335.2 | 0.0 | 0.0 |

- 树 footprint 中位：冷 **244 MB**、热 **247 MB**（范围 243–253）；主进程恒 51 MB；树 peak 中位 321/329 MB；`top` 瞬时恒 0.0%。
- 受控运行去掉了自动更新网络/弹窗变量，内存范围收窄（243–253 vs 默认 244–254 + hot-1 132）。启动中位与默认一致（冷 2453.82 ms、热 927.34 ms）。

### 7.3 稳定态：窗口后目标 15 s / 30 s 的截图 + OCR（默认更新器）

内存采样因“截图+OCR”先后，实际完成于窗口后约 22 s 和 36 s；OCR 证明此时窗口内容已经是完整主界面（**不是**启动闪屏）：

| 运行 | 目标 15 s 截图 / ~22 s 树 footprint | 目标 30 s 截图 / ~36 s 树 footprint | 30 s OCR |
| --- | ---: | ---: | --- |
| 冷启动，新副本（`settled/cold-fresh`） | 235 MB（主 51） | 196 MB（主 50） | 完整主界面：`KART / 文件 帮助 / /dev/cu.usbserial-2430 / 串口 / 消息 / 波形 / 终端 / 115200 / 连接 / 帧解码 / 校验和 / 0帧 / 暂停 / 清空 / 导出`；无更新弹窗 |
| 热启动（`settled/hot-after-cold`） | 255 MB（主 51） | 197 MB（主 50） | 同上，无更新弹窗 |
| 热启动，复用 cold-2 副本（`settled/hot-reuse`） | 254 MB（主 51） | 205 MB（主 50） | 同上，无更新弹窗 |
| 热启动，复用 cold-2 副本，另一次（`settled/hot-reuse-with-update-dialog`） | **310.28 MB**（主 52；6 进程，GPU 105、renderer 126） | **216.28 MB**（主 50；GPU 61、renderer 78） | 完整主界面 **+ 更新弹窗**：`发现新版本 / 当前版本 0.1.0 → 0.1.2 / 发布日期：2026/9/12 20:27:20 / 大小：191 MB / 更新内容…` |

- 所有稳定态样本 `top` 瞬时 CPU 合计 0.0%；`ps %cpu` 偶尔显示 3.6–11.1%（衰减平均/截图期间活动），与瞬时值不一致，报告以 `top` 为主。
- 结论：在窗口可见后 15–36 s 内旧版树 footprint 从 ~250 MB 进一步回落到 ~200 MB，并随更新检查/弹窗与 Chromium 回收在 **196–310 MB** 间变化。固定的“15 s 等待”样本（§7.1/7.2）为 244–254 MB，是对齐 ticket-07 口径的推荐值；若以 30 s 为观察点则约 196–216 MB。

### 7.4 更新器行为（环境噪声来源，不是脚本改动）

旧版 `Updater.scheduleStartupCheck()` 在 `whenReady` 后 5 s 发起检查，无用户设置可关闭。默认运行的 10 次启动中，日志显示仅 3 次成功找到 `0.1.2`（copy-1 冷、copy-5 冷/热），其余为 `net::ERR_FAILED` 或 releases feed 解析失败——即网络在这个共享环境里不稳定。`useUpdater` 在 `status=available` 时弹出 `UpdateDialog`，稳定态 OCR 在 `hot-reuse-with-update-dialog` 第 30 s 实际捕获到该弹窗；此时 GPU/renderer footprint 比无弹窗时高（见 §7.3 两行对比）。受控运行把该检查导到不可达本地端口（`net::ERR_UNSAFE_PORT`）从而隔离此变量，**不影响应用业务代码**。

### 7.5 与新版同口径对照（新版数值取自已有文档，未重测）

| 指标 | 旧版（推荐取数） | 新版（ticket-07 / go-no-go） |
| --- | --- | --- |
| 启动→窗口在屏 冷 | 2,619.42 ms（默认，n=5）；2,453.82 ms（受控，n=3） | 364.82 ms（n=3，3 s 空闲等待前的启动口径） |
| 启动→窗口在屏 热 | 925.85 ms（默认，n=5）；927.34 ms（受控，n=3） | 197.32 ms（n=9） |
| 空闲物理足迹 | 树 251 MB（默认；受控 244–247；30 s 稳定态 196–216）；主进程 51–52 MB；树 peak 329 MB | 28.0 MB（peak 31.0 MB）；vmmap 27.8/31.3 MB；ticket-01 外壳 27/26 MB |
| `ps` RSS（含共享页，仅对照） | 树中位 180 MB（冷）/ 272.5 MB（热），范围 94–335 | 87.7 MB（外壳；终端空闲 86.3 MB） |
| 空闲 CPU | `top` 瞬时 0.0%（1 个样本 1.9%）；`ps` 中位 0.0–0.2% | 0.0%（`ps`，启动后约 3 s） |
| DMG | 104,306,515 B | 3,867,722 B（−96.29%） |

- 口径注意：新版的 footprint 是启动后约 3 s 的**单进程**值，旧版是窗口后 15 s 等待、约 21 s 的**4 进程合计**值（另有 30 s 稳定态与 3 s 冒烟）。旧版在更晚时刻采样且已观察到从 ~250 MB 回落到 ~200 MB，因此 9× 差距不是采样时刻偏袒旧版造成的；若在 3 s 采样旧版只会更高。
- 旧版启动/内存/CPU 的推荐冻结值（供 ticket 08 复判）：**冷启动中位 2.45–2.62 s（范围 2.23–3.97 s）、热启动中位 0.93 s（0.79–1.41 s）、空闲整应用 footprint 244–252 MB（15 s 等待；30 s 为 196–216 MB）、空闲 CPU 0.0%、DMG 104,306,515 B、bundle 265,450,968 B**。这与现有绝对门槛（冷 <1.5 s、热 <1 s、空闲 ≤80 MiB、DMG <40 MiB）相比，新版在冷启动、足迹、体积上有 2–33× 余量；热启动门槛 1 s 与旧版中位 0.93 s 接近，若要求相对旧版有显著余量，可考虑收紧（数值供 lead 决策，本文件不改 go-no-go）。

## 8. 局限、未认证与遗留

- **旧版交付原样未能在 macOS 27.3.1 启动**（AMFI/ASP 签名策略）；基线来自 ad-hoc 重签的 /tmp 副本。旧版在 macOS 12–15 等系统上可能可原样启动，未验证；重签副本与原始交付的运行差异（签名检查/公证）可能带来小幅启动差异。
- 冷/热是“新副本第一次启动 / 同一副本再次启动”，**未清内核页缓存**（需 root），不是重启后第一次；`ditto`/`codesign` 的读写也会预热缓存。
- 共享、繁忙的 8 核 / 8 GiB 机器：测量期间 1 分钟 load average 3.1–7.7，Chrome、DSH、WindowServer、其他代理均活跃；冷启动离散（2.2–4.0 s）与 RSS 离散主要来源于此。样本全保留，中位+范围已给出。离群 hot-1（132 MB）未定因。
- 主测截图在窗口后 +2 s 只捕获到启动闪屏（OCR：`KART / 串口调试助手`），故 UI 就绪证据用 15 s/30 s 稳定态 OCR；主测“窗口在屏”口径本身不受影响。稳定态的内存采样完成于约 22 s/36 s（不是恰好 15/30 s）。
- 旧版默认更新器会联网并可能弹“发现新版本”窗（30 s OCR 已捕获）；受控运行使用旧版自带的 `KART_UPDATE_FEED` 覆盖到不可达本地端口来隔离。旧版空闲内存随观察时刻和更新状态变化，建议以范围+口径使用。
- 仅 macOS arm64（本机 macOS 27.3.1，Mac mini 型号未记）；旧 Windows/Linux 包不存在，未测。macOS 12 兼容性、Windows/Linux 旧基线未取得。5000 消息加载、1 MiB/s 连续流、8 小时浸泡按要求**未做**。
- 真实用户配置隔离：所有记录样本用隔离 `HOME` + `--user-data-dir`；真实 `~/Library/Application Support/kart`、`com.kart.app` 未写入。早期一次未隔离的短探测仅触碰 `~/Library/Preferences/com.kart.app.plist` 的 mtime（泛用 AppKit 键，无业务配置）。
- 旧仓库未改动（HEAD `6ce9403`，无 tracked 变更）；未改 `.scratch/`、ticket 或 `go-no-go.md`。

## 9. 复现

脚本在 `artifacts/old-baseline/scripts/`（`measure-old.py`、`settled-check.py`、`window-probe.swift`、`ocr.swift`、`run-settled.sh`、`entitlements.plist`），路径按本次 `/tmp/kart-old-baseline` 写死，复现时可按需改根路径：

```bash
BASE=/tmp/kart-old-baseline
mkdir -p "$BASE/app"
unzip -q /Volumes/hiksemi/zcode-work/kart/release/KART-0.1.0-arm64.zip -d "$BASE/app"
# 复制脚本/entitlements 到 $BASE/scripts，编译探针与 OCR：
swiftc -O -o "$BASE/bin/window-probe" scripts/window-probe.swift
swiftc -O -o "$BASE/bin/ocr" scripts/ocr.swift
# 1) 默认更新器，5 冷 + 5 热，空闲 15 s：
python3 scripts/measure-old.py --out "$BASE/run1" --work "$BASE/run1-work" --cold 5 --hot 1 --idle-seconds 15
# 2) 受控更新源，3 冷 + 3 热：
python3 scripts/measure-old.py --out "$BASE/run2-noupdate" --work "$BASE/run2-work" --cold 3 --hot 1 --idle-seconds 15 --update-feed http://127.0.0.1:9/
# 3) 稳定态截图/OCR（15 s、30 s 目标）：
bash scripts/run-settled.sh
```

- 关键前置：Python 3；Xcode Command Line Tools（`swiftc`、`codesign`、`ditto`）；屏幕录制权限（`screencapture -l`；本次可用）；启动前 `env -u ELECTRON_RUN_AS_NODE` 已由脚本处理；关闭锁屏/保持桌面解锁。
- 原始 JSON：`run1-default/measure-old.json`、`run2-no-update/measure-old.json`；稳定态：`settled/*/settled.json`（更新弹窗那次为 `settled-reconstructed.json`，原因见 §7.3 证据目录）；逐样本原始 `ps.txt`、`top.txt`、`footprint-*.txt`、`vmmap-*.txt`、`stderr.log`、截图 PNG 在对应 `raw/` 或稳定态目录。

## 10. 证据索引（`docs/m0/artifacts/old-baseline/`）

| 文件/目录 | 内容 |
| --- | --- |
| `shipped-artifact.json` | 旧 DMG/ZIP/app 的字节数、SHA-256、版本、Info.plist、最大文件、DMG↔ZIP 一致性、与新版对比 |
| `evidence/shipped-app-rejection.txt` | 原包 codesign/spctl/xattr/版本与可执行文件哈希 |
| `evidence/shipped-app-kernel-log.txt` | AMFI/ASP 拒绝日志 + `_dyld_start` 调用栈 + 原包直接启动记录 |
| `evidence/dmg-vs-zip.txt` | DMG 与 ZIP 载荷 271 文件逐一哈希，0 差异 |
| `evidence/environment.txt` | macOS 版本、CPU/内存、`ELECTRON_RUN_AS_NODE`、旧仓库 HEAD、负载 |
| `run1-default/` | 默认 5+5：`measure-old.json`、`run.log`、`raw/cold-1..5/`、`raw/hot-1-1..5-1/`、截图、`app-log-*` |
| `run2-no-update/` | 受控 3+3：`measure-old.json`、`run.log`、`raw/` |
| `settled/cold-fresh/`、`hot-after-cold/`、`hot-reuse/`、`hot-reuse-with-update-dialog/` | 15 s/30 s 截图+OCR、约 22 s/36 s footprint/vmmap/ps/top 原始输出与 `settled.json` |
| `scripts/` | `measure-old.py`、`settled-check.py`、`window-probe.swift`、`ocr.swift`、`run-settled.sh`、`entitlements.plist` |

> `settled/hot-reuse-with-update-dialog` 的 `settled.json` 在首次清理时因当时脚本把父 shell 误当自进程而丢失；其原始 footprint/OCR/截图均保留，`settled-reconstructed.json` 由原始 `footprint-*.txt` 重算（树 310.28→216.28 MB）。之后脚本已修正为排除自身及祖先进程，其它稳定态运行均有脚本写的 `settled.json`。
