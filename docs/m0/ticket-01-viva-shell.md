# Ticket 01 结果：Viva 外壳、主题、IME 与测试骨架（M0）

状态标记沿用探索笔记：**【已验证】** 本机真实编译/运行并看到结果；**【仅文档/源码】** 只读 Viva 文档或源码；**【未认证】** 本机未在真实输入法/对应平台执行。

实测日期：2026-12-31。本页只报告 macOS arm64 的实测；Windows、Linux 一律未认证。

## 结论摘要

`native/` 下已建立独立 Go 模块 `github.com/kali20177/kart/native`，精确锁定 `github.com/vivaui/viva v0.7.3`（`go.sum` 与 `tool` 指令已提交）。`cmd/kart` 能拉起不依赖 WebView 的原生窗口：720×560 逻辑像素内容区，含两个带可访问名称的文本输入（“输入消息”“备注”）与三个按钮（“切换主题”“切换字体”“发送”）。5 套 KART 主题与界面字体切换在离屏渲染中改变了像素；`VIVA_SOFTWARE_RENDERING=1` 的 CPU 路径可运行并出图；Viva 无头驱动与 `vivahead` 行协议（`-tags vivahead` + `VIVA_HEADLESS=1`）全通并保存了 PNG 截图。中文/日文 IME 的组合、提交与焦点切换通过 headless/vivahead 的 `compose/type/keys` 通路验证；**真实系统中文输入法已在 macOS 简体拼音（SCIM ITABC）下完成解锁后实测**（组合、空格/数字选词、发送、Esc 取消、焦点切换、候选窗与下划线、Backspace/Enter/方向键）；**日语罗马字及 Windows/Linux 真实 IME 仍未认证**，详见下文与人工验证步骤。

对本票 5 条验收项：第 1、3、4、5 条在本机 macOS arm64 上【已验证】；第 2 条的无头通路【已验证】，macOS 简体拼音真实系统 IME 于 2026-12-31 解锁后复验【已验证】（仅中文简体拼音；日语罗马字与 Windows/Linux 真实 IME【未认证】）。本票不代替 M0 全局判定（平铺容器、终端、波形、串口、打包等由其他票负责），也不构成“M0 通过”的结论。

## 环境

| 项目 | 值 |
| --- | --- |
| 机器 | Apple M2，arm64 |
| 系统 | macOS 27.3.1（26C91） |
| Go | `go1.27.5 darwin/arm64` |
| Viva | v0.7.3（`go tool viva version` → `viva v0.7.3 (go1.27.5 darwin/arm64)`） |
| 链接工具 | Xcode CLT `/Library/Developer/CommandLineTools`；clang 为 Homebrew clang 23.1.8 |
| 代理 | `GOPROXY=https://goproxy.cn`（仅影响模块下载，依赖已由 `go.sum` 锁定） |

`go tool viva doctor`：viva/go/xcode/clang/hdiutil/codesign/viva.toml/viva lib 全部 `ok`；`makensis`、`osslsigncode` 缺失（只影响 Windows 打包/签名，本票未用）。

## 交付物与模块布局

```
native/
├─ go.mod / go.sum            # module github.com/kali20177/kart/native，viva v0.7.3，tool viva
├─ viva.toml                  # name=KART，id=dev.kart.native（与旧 Electron 的 com.kart.app 不同），macOS 12.0+
├─ .gitignore                 # build/（viva build/package 输出与本地验证产物）
├─ cmd/kart/main.go           # 唯一入口：LockOSThread、组装 Shell、app.RunCanvas
├─ cmd/kart/vivahead.go       # //go:build vivahead，仅此文件导入 viva/headless/auto
├─ internal/theme/            # 5 套 KART 主题 token + 终端 16 色，仅数据，不导入 Viva
├─ internal/ui/               # Shell 页面、主题到 gfx.Theme 的适配、字体切换
├─ internal/app/              # 唯一窗口配置入口 NewConfig(shell)；无头测试与像素测试
├─ e2e/                       # 构建 -tags vivahead 二进制并驱动行协议、校验 PNG
├─ testdata/headless/         # 可重放的 full-protocol.txt / cpu-raster.txt
└─ scripts/                   # verify-headless.sh、measure.sh/.py、check-window.sh
```

布局说明：沿用探索笔记的建议用独立顶层 `native/`，与旧 Electron 的根 `build/`、npm 工具链隔离；`viva.toml` 的 `package = "./cmd/kart"`，`[build] out = "build"`。`vivahead` 不放进 `viva.toml [build] tags`，发布构建不含行协议入口。没有修改旧 JS/Vue 代码、`.scratch/` 或其它工作树。

## 复现命令

以下命令都在 `native/` 下执行（仓库根没有 `go.mod`；`go tool viva` 不会自动定位子模块）。

```sh
cd native

# 一条命令跑完：gofmt 检查、go test、go vet、go tool viva vet、
# 带/不带 vivahead 标签的测试、默认与 CPU 光栅的 vivahead 行协议脚本
./scripts/verify-headless.sh

# 发布构建 + 真实窗口启动/内存测量（KART_MEASURE_TRIALS=5 为本文档所用）
go tool viva build
KART_MEASURE_TRIALS=5 ./scripts/measure.sh

# 确认 WindowServer 上真的出现 owner=kart 的 layer 0 在屏窗口（约 2 秒）
./scripts/check-window.sh
```

单独重放 `vivahead` 行协议（不通过 Go 测试）：

```sh
cd native
go build -tags vivahead -o build/kart-vivahead ./cmd/kart
OUT="$PWD/build/verification"; mkdir -p "$OUT" "$PWD/build/home"
sed "s|@OUT@|$OUT|g" testdata/headless/full-protocol.txt \
  | HOME="$PWD/build/home" VIVA_HEADLESS=1 ./build/kart-vivahead > "$OUT/vivahead-full.log"
# 强制 CPU 光栅 + 缩放 1（720×560 PNG）
sed "s|@OUT@|$OUT|g" testdata/headless/cpu-raster.txt \
  | HOME="$PWD/build/home" VIVA_HEADLESS=1 VIVA_SOFTWARE_RENDERING=1 VIVA_HEADLESS_SCALE=1 \
      ./build/kart-vivahead > "$OUT/vivahead-cpu.log"
```

真实窗口的 CPU 回退启动方式：`VIVA_SOFTWARE_RENDERING=1 ./build/kart`（默认渲染器直接 `./build/kart`）。离屏 CPU 路径：`VIVA_SOFTWARE_RENDERING=1 go test -tags vivahead ./... -count=1`。

macOS 上截图/录制的构建说明：离屏渲染器只在 `-tags vivahead` 构建中存在（`headless/render_darwin.go` 的 build 约束；无该标签时 `Screenshot/Image/Record` 返回 `headless.ErrNoRenderer`）。因此像素测试放在 `internal/app/render_test.go`（`//go:build vivahead`），普通 `go test ./...` 仍可运行所有查询/点击/输入/IME 测试。这一约束来自 Viva 源码与探索笔记【仅文档/源码】，本票的实测是：无标签 `go test ./...` 22 个用例通过且不含渲染用例；`-tags vivahead ./...` 24 个用例通过并出 PNG。

## 验证命令与结果

| 命令 | 结果 |
| --- | --- |
| `go test ./... -count=1` | PASS，22 个用例（`internal/app` 12、`internal/theme` 5、`internal/ui` 3、`e2e` 2） |
| `go vet ./...` | 退出码 0，无输出 |
| `go tool viva vet ./...` | 退出码 0，无输出 |
| `go test -tags vivahead ./... -count=1` | PASS，24 个用例（增加 `render_test.go` 的 2 个像素用例） |
| `VIVA_SOFTWARE_RENDERING=1 go test -tags vivahead ./... -count=1` | PASS，24 个用例（CPU 离屏） |
| `go tool viva build` | 成功：`build/kart`，darwin/arm64（macOS 12.0 or later），**6,940,066 B（6.62 MiB），stripped**；有已知 ld 警告（见“风险”） |
| `./scripts/verify-headless.sh` | PASS；生成 `build/verification/` 下 10 张 PNG 与两份行协议日志 |
| `KART_MEASURE_TRIALS=5 ./scripts/measure.sh` | 成功，数据见下节与 [measure.md](artifacts/ticket-01/measure.md) |
| `./scripts/check-window.sh` | `owner=kart pid=… name=KART layer=0 onscreen=1 width=706 height=580`（WindowServer 在屏窗口存在；窗口外框几何非本票验收项，未深究） |

归档的原始证据在 [artifacts/ticket-01/](artifacts/ticket-01/)：`measure.md`、`measure.json`、`build.log`、`vivahead-full.log`、`vivahead-cpu.log`、10 张截图。

### 冷启动、空闲内存与空闲 CPU

口径（重要）：

- `launch_to_first_paint_ms`：父进程 `Popen` 开始到从 stderr 读到应用打印的 `first-paint <duration>` 的墙钟时间。
- `first_paint_internal_ms`：应用内从包初始化到第一次 `Config.Paint` 回调的 `time.Since`，由 KART 自埋点（`KART_TRACE_STARTUP=1`）输出；Viva 没有公开的 first-frame 回调。
- **两者都是“第一次绘制回调”的时刻，不是窗口在屏幕上可见的时刻**；在屏可见延迟未独立测量（【未认证】）。
- 内存以 macOS 物理足迹为准：`footprint -p <pid>` 的 `Footprint`/`phys_footprint_peak`，并用 `vmmap -summary <pid>` 的 `Physical footprint`/`(peak)` 交叉核对。`ps -o rss=` 含共享页，仅作对照，不用于规格的“空闲内存 ≤80 MiB”口径。
- 每模式 5 次；启动后等待 3 秒再采样；空闲 CPU 取 `ps -o %cpu=`。

| 模式 | 启动→首次 Paint 外部中位数（ms） | 首次 Paint 内部中位数（ms） | ps RSS 中位数（MB） | ps %CPU 中位数 | footprint 中位数（MB） | footprint peak（MB） | vmmap footprint（MB） | vmmap peak（MB） |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| 默认（本机为 Metal） | 12.29 | 5.007 | 86.4 | 0.0 | 27.0 | 31.0 | 26.8 | 30.7 |
| CPU 回退（`VIVA_SOFTWARE_RENDERING=1`） | 10.81 | 3.174 | 86.5 | 0.0 | 26.0 | 26.0 | 26.3 | 26.4 |

逐次样本（第一次启动含明显的冷盘/冷缓存离群值，全部保留；详见 `measure.json`）：

| 模式 | 次序 | 外部 ms | 内部 ms | footprint MB | peak MB | ps RSS KB | %CPU |
| --- | --- | --- | --- | --- | --- | --- | --- |
| 默认 | 1 | 262.30 | 6.607 | 27.0 | 30.0 | 88464 | 0.0 |
| 默认 | 2 | 15.03 | 6.671 | 27.0 | 31.0 | 77808 | 0.0 |
| 默认 | 3 | 12.29 | 5.007 | 27.0 | 31.0 | 88752 | 0.0 |
| 默认 | 4 | 10.61 | 3.324 | 27.0 | 31.0 | 88464 | 0.0 |
| 默认 | 5 | 10.35 | 3.209 | 27.0 | 31.0 | 88672 | 0.0 |
| CPU | 1 | 10.87 | 3.336 | 26.0 | 27.0 | 88656 | 0.0 |
| CPU | 2 | 10.19 | 3.061 | 26.0 | 26.0 | 88624 | 0.0 |
| CPU | 3 | 10.81 | 3.174 | 26.0 | 26.0 | 88544 | 0.0 |
| CPU | 4 | 10.96 | 3.204 | 26.0 | 26.0 | 88656 | 0.0 |
| CPU | 5 | 10.51 | 3.035 | 26.0 | 26.0 | 88608 | 0.0 |

说明与边界：

- 发布二进制 6,940,066 B（6.62 MiB），与探索实验的最小应用（6.57 MiB）同量级。本次没有做 DMG/NSIS/deb 打包，包体门槛留给打包票。
- 默认/CPU 两种模式都成功启动、第一次 Paint 回调发生、空闲 3 秒后进程仍存活。CPU 模式由 `VIVA_SOFTWARE_RENDERING=1` 强制；Viva 不打印当前渲染后端名称，所以“后端身份”只有源码/文档依据（【仅文档/源码】），本票直接观测到的是该环境变量下启动、绘制与离屏出图均正常（【已验证】其可用性）。
- 上述数据来自 CPU 空闲的桌面环境，未做 8 小时浸泡、长稳或 `go test -race`，也未测量加载 5000 消息/20 万波形/5000 终端行后的峰值（属于后续 M0/P0 项目）。

### 可访问性树示例

来自 [vivahead-full.log](artifacts/ticket-01/vivahead-full.log) 的 `tree`（初始帧，逻辑像素坐标；比例 2）：

```text
role=button    id=page/#0/#0/#16777216 label="切换主题" state=focusable x=24  y=103 w=83.5642 h=32
role=button    id=page/#0/#0/#16777217 label="切换字体" state=focusable x=115.5642 y=103 w=83.5642 h=32
role=textfield id=page/#0/#83886080    label="输入消息" state=focusable x=24  y=213 w=440     h=32
role=button    id=page/#0/#1/#16777216 label="发送"     state=focusable x=24  y=257 w=55.7821 h=32
role=textfield id=page/#0/#83886081    label="备注"     state=focusable x=24  y=301 w=440     h=32
```

（为可读性对齐了列，字段名与数值与归档日志一致；实际每行由协议输出，无表头。）

可访问状态在测试中被断言：`AccessByRole(gfx.RoleTextField, "输入消息")` 的 `Value` 随输入与 IME 提交变化（组合中为可见 preedit，提交后为候选文本）且 `Focused=true`；点击“发送”后 `focus` 回复指向 `label="发送"`；`CheckStrict` 无重复 ID/标签错误；`layout` 在初始、各主题、切字体后均为 `ok 0 problems`（`headless.CheckLayout` 同断言）。

### 主题与字体

- 5 套内置主题从旧 `src/themes/builtin/*.ts` 抄录为 `internal/theme` 的 token 表，id/名称与旧实现一致：`glass-industrial-dark`（Glass Industrial 暗色，默认）、`glass-industrial-light`（Glass Industrial 亮色）、`mondrian`（Mondrian 构成）、`oled-hud`（OLED HUD）、`retro-console`（Retro Console 像素）。表内含背景/面板/边框/文本/主色/状态色、圆角与终端 16 色，终端色目前仅为 P0 终端准备的纯数据。
- 适配层 `internal/ui/theme.go` 把 token 映射到 `gfx.Theme`（背景、前景、卡片、主色、状态色、图表色、圆角等）；主色/危险色上的文字前景按 WCAG 相对亮度选黑或白，测试断言对比度 ≥ 4.5。Viva 本身只有 Light/Dark/Blue 主题，KART 的 5 套是应用层数据。
- 切换行为【已验证】：`切换主题` 按钮按循环顺序切换；`render_test.go` 在 scale 1 下采样每套主题 `(4,4)` 像素并断言等于对应背景 sRGB（±2），5 套分别为 `(13,17,23)`、`(244,246,250)`、`(247,245,240)`、`(5,5,8)`、`(13,16,36)`；再点一次回到第一套；每套主题下 `CheckLayout` 为 0 问题。截图：`theme-0…theme-4*.png`。
- 字体【已验证（离屏像素）】：`切换字体` 循环 `系统默认` → `app.FontFamilies()` 中可用的首选族（本机首选为 `PingFang SC`，其后 Songti SC、Hiragino Sans GB、Kaiti SC、Helvetica Neue、Arial）→ 回到系统默认。首次点击才枚举字体，避免启动代价；字体是 Viva 进程级设置，切换后下一帧重排；`Shell.Close()` 与测试清理恢复系统默认。`render_test.go` 输入 `Hamburgefonstiv 0123456789 中文 日本語` 后切换，图像差异 **14,879 像素**（scale 1），标签由 `字体：系统默认` 变为 `字体：PingFang SC`；vivahead 日志中切换后 `layout` 仍为 `ok 0 problems`。截图：`font-0-system-default.png`、`font-1-family.png`。
- 真实窗口中的主题/字体切换没有用 computer-use 逐次点击取证；离屏与 vivahead 走的是同一页面与渲染管线，真实窗口的启动与首次绘制在 `measure.sh` 中验证。若 M0 判定要求真实窗口逐像素基线，可另做 computer-use 验收。
- 字体切换只验证了“界面字体族”；等宽字体、内嵌字体（`RegisterFont`）、Linux/Windows 字体列表与回退只在探索笔记中读过 API（【仅文档/源码】），本票未做。

### CPU 光栅回退

- 启动方式：真实窗口 `VIVA_SOFTWARE_RENDERING=1 ./build/kart`；离屏测试 `VIVA_SOFTWARE_RENDERING=1 go test -tags vivahead ./... -count=1`；行协议 `VIVA_SOFTWARE_RENDERING=1 VIVA_HEADLESS=1 ./build/kart-vivahead`。
- 【已验证】`VIVA_SOFTWARE_RENDERING=1 go test -tags vivahead ./...` 24 个用例全通过（含 5 主题像素、字体像素、真实 PNG 解码）；CPU 行协议脚本输出 `ok ready 720x560 scale=1`、`ok 0 problems`、`ok bye`，产出 720×560、39,577 B 的 `vivahead-cpu-raster.png`；真实窗口 CPU 模式启动并绘制（上表）。
- 边界：Viva 没有公开日志报告“当前是 Metal 还是 CPU 光栅”，后端身份依据 Viva 源码/文档与 `VIVA_SOFTWARE_RENDERING=1` 的行为判断；Windows 的 WARP 与 Linux 的无 Vulkan 自动回退、Linux `VIVA_LINUX_RENDERER` 等只读过文档（【仅文档/源码】/【未认证】）。

### 无头驱动与 vivahead 行协议

【已验证】

- 进程内驱动：`internal/app/*_test.go` 用 `headless.Open(app.NewConfig(shell), nil, headless.Options{})` 加载真实页面；`session.AccessByRole`/`ClickLabel`/`Type`/`Compose`/`Keys`/`Frame`/`Screenshot`/`Image` 均跑通；`app.NewDriver` 未单独使用（`headless` 内部即用它）。
- 行协议：`go build -tags vivahead -o build/kart-vivahead ./cmd/kart` 后以 `VIVA_HEADLESS=1` 启动，`testdata/headless/full-protocol.txt` 覆盖 `size`、`tree`、`texts`、`find`、`click`（按可访问名称）、`compose`、`type`、`key cmd+a`、`key enter`、`editor`、`waitfor`、`focus`、`layout`、`shot`、`settle`、`quit`；全部返回 `ok`，无 `error` 行，`layout` 两次均为 `ok 0 problems`，`quit` 返回 `ok bye`。
- 截图：默认 scale 2 → 1440×1120 的 `vivahead-light-dark.png`（101,989 B）与 `vivahead-light-cycle.png`（103,043 B）；CPU + `VIVA_HEADLESS_SCALE=1` → 720×560 的 `vivahead-cpu-raster.png`（39,577 B）；e2e 测试解码 PNG 并统计颜色数，确认不是空白帧。截图见 [artifacts/ticket-01/](artifacts/ticket-01/)。
- `e2e/vivahead_test.go` 把上述流程自动化（每个用例内 `go build -tags vivahead` 到临时目录，经 stdin 喂脚本并断言全部回复与 PNG），`/scripts/verify-headless.sh` 另外用 shell 重放同一份 testdata 脚本。

## 中文/日文 IME

### 已验证的无头通路（headless + `compose/type/keys`）

所有断言在 `internal/app/app_test.go`，使用 Viva 自己的 `TextField`（未自造输入控件）。

| 场景 | 操作 | 观测结果 | 判定 |
| --- | --- | --- | --- |
| 中文组合 → 候选提交 | 点击“输入消息”，`Compose("ni hao")`，`Type("你好")` | 组合中字段可见文本与无障碍 `Value` 为 `ni hao`（模型 `Message` 也为可见 preedit），`已发送 0 次`；`Type("你好")` 用候选替换标记文本 → `Message="你好"`；点“发送” → `已发送 1 次：你好` | 【已验证】 |
| 日文组合 → Enter 提交 | `Type("前")`，`Compose("にほん")`，`Keys("enter")` | `Message="前にほん"`，`Sent=0`；Enter 不触发按钮、不换行 | 【已验证】 |
| 日文候选替换 | 接上，`Compose("にほんご")`，`Type("日本語")` | 只替换当前标记段：`前にほん日本語`；无障碍值一致 | 【已验证】 |
| 删除组合（取消的等效路径） | `Type("前")`，`Compose("ni")`，`Keys("backspace")` | `前ni` → `前`；`Sent=0`；继续输入 `後` → `前後` | 【已验证，仅无头等效】 |
| 结束组合（空 compose） | `Compose("abc")`，`Compose("")`，再 `Type("A")` | 空 `compose` 让可见 preedit 以普通文本保留为 `abc`，再输入得到 `abcA` | 【已验证，非“取消”】 |
| Esc 在组合中 | `Compose("xyz")`，`Keys("esc")`，再 `Type("A")` | Esc 在无头驱动里不取消组合；`Message` 仍为 `xyz`，随后 `Type("A")` 替换标记文本得到 `A` | 【已验证为无头限制】 |
| 焦点切换到另一输入框 | `Message="前"` + `Compose("ni")` → 点“备注” | `Message="前ni"`（文档字段在交接时保留可见文本并转为普通文本），`Note=""`，`Sent=0`，焦点移到“备注”；输入 `あと` 只进 `Note`；点“发送”发的是 `前ni` | 【已验证】未泄漏到目标框、未误发 |
| Tab 切焦点 | `前` + `Compose("ni")` → `Keys("tab")` | `Message="前ni"`，焦点离开输入框，`Sent=0`，未误发 | 【已验证】 |
| 组合中点“发送” | `前` + `Compose("ni")` → 点“发送” | **修复前**：无头下一次点击完成“提交 preedit + 触发按钮”：`Sent=1`，`LastSent="前ni"`。**修复后**：点击被忽略、组合保留，`Sent=0`；重新聚焦确认候选 `你好` 后 `Message="前你好"`，再点发送 → `Sent=1`，`LastSent="前你好"`（真机复测待解锁） | 【已验证，仅无头语义；见 [ime-defects-fix.md](ime-defects-fix.md)】 |

要点：Viva 的字符串绑定与无障碍 `Value` 在组合期间都包含可见 preedit（标记文本），只有提交/替换后才成为确定内容；本外壳的“发送”只在按钮被点击时读取已提交文本，组合本身不会自动发送。**修复后**外壳改用 `ui.Field` 绑定 `text.Editor`，`send()` 在 `Composition()` 为真时忽略点击，只用 `CommittedString()` 发送；窗口级失焦取消组合，切到“备注”仍按既有行为把可见 preedit 转为普通文本。详见 [ime-defects-fix.md](ime-defects-fix.md)。

### 真实系统输入法：macOS 简体拼音已实测，其余未认证

**已实测（2026-12-31 19:24–19:35 CST，解锁后的 macOS 简体拼音 SCIM ITABC，真实系统 IME 事件）**【已验证】：

- 真实候选窗出现（`1 你好 2 👋 3 你好吗 4 你号 5 你 6 你哈 7 尼 …`）、组合下划线绘制、候选窗跟随光标/焦点定位（`输入消息` 与 `备注` 两个字段均跟随；`CGWindowList` 观测到候选窗 owner=kart、layer=20、bounds `X=790 Y=422 W=397 H=28`，紧贴输入框下沿）；证据 [02-compose-nihao.png](artifacts/ticket-01/ime/unlocked/02-compose-nihao.png)、[crop-02-compose-preedit-and-candidates.png](artifacts/ticket-01/ime/unlocked/crop-02-compose-preedit-and-candidates.png)、[28-compose-window-probe.png](artifacts/ticket-01/ime/unlocked/28-compose-window-probe.png)。
- 空格确认首候选 → 字段落为“你好”，状态仍“已发送 0 次”；数字选词（`nihao` + `3`）→ 备注落为“你好吗”；点“发送” → “已发送 1 次：你好”。证据 03、04、19、20 号截图与 `unlocked-attempts.log`。
- Esc 取消组合：`你好ni hao` + 候选窗 → Esc 后字段回到“你好”，候选窗消失，状态不变。证据 05、06 号截图。
- 组合中焦点切换：输入 `shijie` 候选可见时点“备注” → 输入消息保留为普通文本“你好shi jie”（Viva 将可见 preedit 以原始拼音提交，未转中文），备注为空、焦点在备注、未误发；在备注继续输入 `nihao` 空格确认得“你好”，切回输入消息输入 `ceshi` 空格确认得“测试”。证据 07–12 号截图。
- 组合中 Backspace 只删组合末尾字母（`ni hao`→`ni ha`）、Enter 提交原始拼音 `nihao`（无空格、不发送）、方向键被 IME 消费（preedit 不变、不误发）、Tab 被 IME 消费（preedit 变 `nī hao`、候选换为“妮/呢/…”）；非组合时 Tab 把焦点移到“发送”按钮但不触发发送。证据 13–16、21–24 号截图。
- 组合中点击“发送”（修复前记录）：**真实 macOS 下首次点击不会被 IME 吞掉**——同一次点击把未确认的 preedit 以原始拼音 `ni hao` 作为普通文本提交并立即发送（输入框 `你好shi jie测试ni hao`，状态“已发送 2 次：…”）。证据 17、18 号截图。**修复后**组合中点击发送被忽略、保留组合、不发送原始拼音（无头/vivahead 回归通过；真机复测待解锁，见 [ime-defects-fix.md](ime-defects-fix.md)）。

**仍未认证**：

- 日语罗马字 IME 的真实候选/取消/焦点切换（步骤 8 未执行）；
- Windows 10/11 微软拼音、Linux IBus/Fcitx5 的上述全部行为；
- 真实剪贴板的复制/粘贴、系统编辑菜单交互（仅验证了 `Cmd+A` 全选；未测复制/粘贴/菜单）；
- 组合中当候选窗位于最左（空字段时）遮住“发送”按钮上部时，点击按钮是否会被候选窗拦截（本次“组合中点击发送”是在候选窗随长文本右移后进行）；
- 终端/`RoleTerminal` 自绘控件的 IME preedit 路径（本票未实现终端控件）。

完整环境、步骤、逐项判定与证据见 [ticket-01-ime-verification.md](ticket-01-ime-verification.md) 的“解锁后复验”一节与 [artifacts/ticket-01/ime/unlocked/](artifacts/ticket-01/ime/unlocked/)；12:48–13:00 锁屏时段的阻塞记录保留在 [artifacts/ticket-01/ime/attempts.log](artifacts/ticket-01/ime/attempts.log)。

### 人工验证步骤（macOS，真实中文/日文 IME）

2026-12-31 解锁后已按本步骤 2–7 完成 macOS 简体拼音实测（步骤 8 日语未执行），结果见上文“真实系统输入法”；以下保留为人工/跨平台复验步骤。

1. `cd native && go tool viva build`，运行 `./build/kart`（或先 `go tool viva package --format dmg --no-sign` 安装 DMG 后的 `.app`，打包不在本票验证范围）。
2. 系统设置 → 键盘 → 输入法：添加“简体拼音”和“日语 - 罗马字”；用 🌐 或 Control+Space 切到拼音。
3. 点击“输入消息”，输入 `nihao`：预期出现系统候选窗（跟随输入框）和带下划线的组合文本；按数字/空格选择“你好”，确认输入框变为“你好”，状态仍为“已发送 0 次”（不应自动发送）。
4. 点击“发送”：预期状态“已发送 1 次：你好”。
5. 再点输入框，输入 `nihao` 后按 Esc：预期候选窗关闭、组合文本消失、输入框回到之前已提交的内容（真正取消）；记录与无头 `esc` 的差异。
6. 组合中按 Backspace：预期只删拼音字母/组合文本，不删已提交内容、不触发发送；组合中按 Enter：预期提交当前候选，不激活按钮。
7. 组合中点“备注”或按 Tab：记录源字段是否保留/提交 preedit、目标字段是否为空、是否误发；再验证组合中直接点“发送”时 macOS 是否先消费第一次点击。
8. 切到日语罗马字，输入 `nihon` 选“日本”，重复第 3–7 步；记录真实行为。
9. 在目标 Windows 10/11 与 Ubuntu 22.04/24.04/26.04（X11 与 Wayland）机器上重复，并补充屏幕阅读器与仅键盘流程。未在这些平台执行前，一律标注未认证。

### 已知限制与实现注意

- 【已验证】Viva 的标准文档字段在失焦/切换到其它字段时会把可见组合文本保留为普通文本（`settleTextInput` 对文档字段做 `CompositionCommit`；探索笔记与本次无头测试一致）；终端/`RoleTerminal` 则会丢弃 preedit。**已修复**：外壳改用 `ui.Field` 绑定 `text.Editor`（可读 `Composition()` / `CommittedString()`），组合中点击发送被忽略并保留组合，窗口级失焦取消组合；切到另一输入框仍保留可见 preedit 为普通文本。见 [ime-defects-fix.md](ime-defects-fix.md)。
- 【已验证】无头 `backspace` 在组合中一次删除整段标记文本（等效取消），而真实 IME 通常逐字母删除拼音；`Compose("")`（`TextUnmark`）保留可见文本、不是取消；无头 `esc` 不取消组合。这些是测试替代路径的语义，不等同于真实 IME 验收。
- 【已验证（修复前）】无头下组合中点击按钮会在同一手势里提交 preedit 并触发按钮；真实 macOS 是否如此未认证。**修复后**无头/行协议下组合中点击“发送”被忽略并保留组合（见 [ime-defects-fix.md](ime-defects-fix.md)）；真实 macOS 复测待解锁。
- 【已验证】模型与无障碍 `Value` 在组合中包含 preedit；不要把它当已提交内容做持久化或自动发送。
- 【仅文档/源码】Linux 普通 `TextField` 缺鼠标选择与标准剪贴板编辑、长选区可能溢出（Viva 上游 issue #75，无计划修复）；需要按规格在 M0 解决或替换（本票未处理）。Linux X11/Wayland 外壳、zenity/kdialog 依赖也未在本机验证。
- 【仅文档/源码】`VIVA_HEADLESS_METAL_DEVICE=low-power`、`VIVA_HEADLESS_SCALE` 等环境变量本票只实际用了 `VIVA_HEADLESS_SCALE=1`（验证为 720×560 PNG）。
- 【已验证】Viva 的界面字体是进程级设置；多窗口/测试需自行恢复（本外壳 `Shell.Close()` 做恢复）。

## 逐条验收

| # | 票面验收项 | 结论 | 证据与边界 |
| --- | --- | --- | --- |
| 1 | Go 与 Viva 骨架能启动原生窗口，不依赖 WebView；窗口包含至少一个文本输入与一个控件 | ✓【已验证】macOS arm64 | `cmd/kart` + Viva v0.7.3；`go tool viva build` 成功；`measure.sh` 真实窗口启动并绘制；`check-window.sh` 见在屏 layer 0 窗口 `owner=kart name=KART`；可访问树有 `role=textfield label="输入消息"`、`role=textfield label="备注"`、`role=button label="发送"` 等；`go.mod` 只依赖 Viva（无 WebView/Electron/Tauri）。Windows/Linux 未认证 |
| 2 | 文本框可通过中文 IME 组合输入、确认与取消；失败或焦点切换行为记录 | 无头通路 ✓【已验证】；macOS 简体拼音真实系统 IME ✓【已验证】（2026-12-31 解锁后复验）；日语/Windows/Linux 真实 IME 未认证 | 组合/提交（中、日）、删除组合等效取消、焦点切换与 Tab 不泄漏/不误发均在 headless 与 vivahead 脚本中验证；真实 macOS 简体拼音下候选窗/下划线/空格与数字选词/Esc 取消/焦点切换/Backspace/Enter/方向键已实测（证据见“中文/日文 IME”与 [ticket-01-ime-verification.md](ticket-01-ime-verification.md)）；**修复前**限制：组合中点击“发送”会以原始拼音提交并发送，焦点丢失时源字段保留原始拼音正常文本；**已修复**组合中点击发送不发送、窗口级失焦取消组合（headless/vivahead 回归通过，真机复测待解锁，见 [ime-defects-fix.md](ime-defects-fix.md)）；候选窗在最左时遮住“发送”上部仍未认证；日语/Windows/Linux/剪贴板未认证 |
| 3 | 主题与字体切换即时可见；CPU 光栅回退路径可用，并记录无可用的硬件 GPU 时的启动方式 | ✓【已验证】（离屏像素） | 5 套主题背景像素逐一断言并截图；字体切换改变 14,879 像素并更新标签；`check layout` 0 问题；CPU：`VIVA_SOFTWARE_RENDERING=1` 下 24 用例通过、行协议 720×560 PNG、真实窗口启动/内存数据；启动命令见上。后端名称无日志可读【仅文档/源码】 |
| 4 | Viva 无头驱动可加载真实页面、按可访问名称找到控件、执行点击与输入并保存截图；vivahead 行协议的通路已验证或明确记录不可用 | ✓【已验证】 | `headless.Open` 测试 + `e2e/vivahead_test.go` 构建 `-tags vivahead` 二进制，`VIVA_HEADLESS=1` 跑 `tree/texts/find/click/type/compose/key/editor/waitfor/focus/layout/shot/settle/quit`，输出归档日志与 PNG（1440×1120 与 720×560）；无标签构建的截图限制已记录 |
| 5 | 记录冷启动、空闲内存、可访问性树与中文 IME 的已知限制，并连同测量数据交给 M0 判定 | ✓ | 本文档 + `artifacts/ticket-01/`（measure.md/json、行协议日志、截图）；口径与未认证项已分列。M0 全局判定仍需其它票与跨平台实测，本票不自行给出“M0 通过” |

## 风险、未认证项与对 M0 判定的建议输入

1. **真实 IME 的剩余缺口**：macOS 简体拼音（中文）真实 IME 已于 2026-12-31 解锁后复验通过（组合/确认/取消/焦点切换/候选窗下划线/组合按键），但日语罗马字、Windows 10/11 与 Ubuntu（X11/Wayland）的真实 IME 仍未认证，交付前需在对应平台补测。已实测的真实行为限制（修复前）：组合中点击“发送”会把未确认的 preedit 以原始拼音提交并发送，焦点丢失时源字段保留原始拼音普通文本；**已修复**为组合中点击发送被忽略并保留组合、窗口级失焦取消组合、只用已提交文本发送（headless/vivahead 回归通过；真机复测待解锁，见 [ime-defects-fix.md](ime-defects-fix.md)）。
2. **Linux 文本框限制**（issue #75）不在本票范围但属于 M0 必解项（`M0 必须解决或替换`）；本票没有实证，不能视为通过。
3. `go tool viva build` 在 macOS 本机出现 ld 警告：链接目标 macOS 12.0，而 Go 标准库某对象按 13.0 构建；构建成功。macOS 12 真机运行未验证；浏览/打包产物也未在本票做（`package --format dmg` 未跑）。
4. “冷启动”数字只到首次 `Paint` 回调（外部中位 12.29 ms，含首次冷盘离群 262.30 ms；内部中位 5.01 ms），不等于窗口在屏可见时间；`ps RSS` 86.4 MB 含共享页，物理足迹为 27 MB（默认）/26 MB（CPU），与规格“单会话空闲内存 ≤80 MiB”比较时应使用物理足迹口径。
5. 字体枚举在第一次点“切换字体”时发生（测试中约 0.1–0.25 s，含在点击内），启动时未付此成本；若 P0 在设置里提供字体选择器，应在打开设置时异步枚举并缓存，避免首次点击卡顿。
6. 本票未做：Windows/Linux 构建与运行、GPU/CPU 后端身份日志、真实窗口 computer-use 点击取证、`go test -race`、长稳/高负载性能；这些不应被本文档的“已验证”误读。

已解决/已确认可用：原生窗口与 Viva 构建链、5 套主题到 `gfx.Theme` 的适配与像素切换、界面字体切换与重绘、CPU 回退环境的可用性、`-tags vivahead` + `VIVA_HEADLESS=1` 的完整行协议与截图、五种 headless 可测的 IME 行为路径、可重复脚本与原始证据归档。
