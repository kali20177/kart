# macOS ad-hoc 签名与隔离首次放行复验（ticket 07 补正）

- 日期：2026-12-31 21:08–21:36 CST（桌面已解锁）
- 工作树：`.agents/worktrees/go-viva/.agents/worktrees/go-viva-sign`，分支 `go-viva-sign`，起点 `go-viva-integration` @ `b274a04`
- 机器：Apple M2（arm64），macOS 27.3.1（Build 26C91，Darwin 27.3.0），1920×1080；Go `go1.27.5 darwin/arm64`；Viva v0.7.3
- 系统状态：`spctl --status` = assessments enabled，SIP enabled；**未**修改任何安全设置（未 `spctl --master-disable`、未清隔离属性、未绕过 Gatekeeper）
- 操作通道：`open -n`（LaunchServices）与 shell 取证；弹窗/系统设置用 System Events 与 `screencapture -l`（本会话为委派子代理，CUA 对系统进程 `CoreServicesUIAgent` 返回 `APP_APPROVAL_UNAVAILABLE`，按任务说明改用 AppleScript/System Events 完成点击与读取）

## 1. 问题与签名方案

上一轮真实 GUI 复验（[real-window-verification.md](real-window-verification.md) §Ticket 07）中，隔离后的 `KART.app` 被报「已损坏，无法打开」，只有「取消 / 移到废纸篓」，没有「仍要打开」。原因是 DMG 由 `package-macos.sh` 生成，脚本先 `go tool viva package --format app --no-sign`，再注入 `LICENSE` 与 `THIRD_PARTY_NOTICES.md`；可执行文件只保留 Go 链接器的 ad-hoc 存根（`Identifier=a.out`、`Info.plist=not bound`），macOS 因此把它判为签名无效，而不是「无法验证开发者」。

Viva v0.7.3 的 `package`/`sign` 支持 `--sign-identity -`（ad-hoc，只对 `windows` 目标有独立 `sign` 子命令；macOS 走 `package --sign-identity -`）。但 Viva 的签名发生在 `viva package` 内、资源注入之前，注入会破坏已封存的资源，所以本修复**在注入声明之后、`hdiutil create` 之前**对最终 `.app` 重签：

```sh
codesign --force --timestamp=none --options runtime --sign - "$APP"
codesign --verify --deep --strict "$APP"
```

- `--sign -` 是 ad-hoc 身份，**不是**开发者证书签名，也不是公证；`--timestamp=none` 与 `--options runtime` 与 Viva 自身 ad-hoc 路径的 `signPath` 一致（`vendor` 源码 `github.com/vivaui/viva@v0.7.3/cmd/viva/package_sign.go`）。
- 签名封装束内资源（`Sealed Resources version=2 rules=13 files=3`：`AppIcon.icns`、`LICENSE`、`THIRD_PARTY_NOTICES.md`），并绑定 `Info.plist`，所以 `Identifier` 从 `a.out` 变为 `dev.kart.native`。
- 助手函数在 `native/scripts/package-lib.sh`（`package_sign_adhoc_app`）；`package-macos.sh` 调用它并写入 `macos-build.log`；`verify-macos-gatekeeper.sh` 增加 `codesign -dv` / `--verify` / 隔离后 `--verify` 的记录。
- manifest 记录 `"signed": false`（无开发者证书、非发布签名）、`"signing": "ad-hoc"`、`"notarized": false`。

改动文件：`native/scripts/package-lib.sh`、`native/scripts/package-macos.sh`、`native/scripts/verify-macos-gatekeeper.sh`、`native/scripts/test-packaging.sh`、`native/internal/app/packaging_test.go`、`native/README.md`、本文件与既有文档链接/表述。Linux/Windows 脚本未改。

## 2. 重建产物与签名事实

`cd native && ./scripts/package-macos.sh` → exit 0。DMG 证据已归档到 `docs/m0/artifacts/ticket-07/gatekeeper-adhoc/`（文件清单见 §5）。

| 项 | 结果 |
|---|---|
| DMG | **3,822,711 B**（3.65 MiB），SHA-256 `783e4c8510e4c04a15416a06350399a21be36fb565606a00368bd646f8fd5106` |
| KART.app（bundle 文件合计） | **7,954,158 B** |
| `Contents/MacOS/kart` | **7,705,488 B**，SHA-256 `d77cb8e75bdf9b22ffc1e22395620a9945272b94537ea99e76fd6e8642f7cdc4` |
| manifest | `signed=false, signing="ad-hoc", notarized=false` |

`codesign -dv --verbose=4`（抽取关键行；完整输出见 `macos-codesign-app.txt`）：

```
Identifier=dev.kart.native
Format=app bundle with Mach-O thin (arm64)
CodeDirectory v=20500 size=15248 flags=0x10002(adhoc,runtime) hashes=470+3 location=embedded
Signature=adhoc
Info.plist entries=16
TeamIdentifier=not set
Sealed Resources version=2 rules=13 files=3
Total signatures=1
[exit 0]
```

`codesign --verify --deep --strict --verbose=2`（DMG 挂载后复制到含空格/中文路径的副本，`macos-codesign-verify.txt`）：

```
KART.app: valid on disk
KART.app: satisfies its Designated Requirement
[exit 0]
```

- `spctl --assess --type execute --verbose=4 KART.app`：**rejected（exit 3）**；`spctl --assess --type open … DMG`：**rejected, source=no usable signature（exit 3）**。这是没有 Developer ID 的预期结果，ad-hoc 签名不等于 Gatekeeper 自动放行。
- 打包脚本内的窗口冒烟（直接执行副本内二进制，Metal 与 CPU 光栅）：均见 `owner=KART pid=… name=KART layer=0 onscreen=1 width=720 height=592`（`macos-copy-window.txt`、`macos-copy-window-cpu.txt`）。

## 3. 隔离首次打开实测（真实 GUI）

1. 从 DMG `ditto` 复制 `KART.app` 到 `/tmp/kart-gk-adhoc.Cb50I5/quarantine/KART.app`，写入 `com.apple.quarantine "0083;1798722804;KART-adhoc;"`。`xattr -l`：`com.apple.provenance` + `com.apple.quarantine`；`codesign --verify --deep --strict` 在该隔离副本上仍 **exit 0**（`valid on disk` / `satisfies its Designated Requirement`）。
2. `open -n <quarantine>/KART.app` 返回 exit 0；数秒后出现 AppTranslocation 进程 `…/AppTranslocation/95727DB6-…/d/KART.app/Contents/MacOS/kart`，无在屏 KART 窗口，屏幕出现 `CoreServicesUIAgent` 窗口（410×385，layer 8，x=755 y=159）。
3. **弹窗 1（不再是「已损坏」）**，System Events 读取的 AX 文本（`01-unverified-dialog-ax.txt`、`01-unverified-dialog.png`）：

   > 未打开“KART.app”
   > Apple无法验证“KART.app”是否包含可能危害Mac安全或泄漏隐私的恶意软件。

   按钮：**帮助 / 完成 / 移到废纸篓**。没有「仍要打开」按钮（macOS 27 的流程是先点「完成」，再到系统设置放行）。
4. 点「完成」：弹窗关闭，KART 进程消失（被阻止，未启动），前台回到 Chrome。
5. 打开「系统设置 → 隐私与安全性」，滚到「安全性」区域（`02-system-settings-open-anyway.png`）：

   > 允许以下来源的应用程序：App Store 与已知开发者
   > 已阻止“KART.app”以保护Mac。　[仍要打开]
   > Apple无法验证“KART.app”是否包含可能危害Mac安全或泄漏隐私的恶意软件。

6. 点「仍要打开」：立刻出现新的 `CoreServicesUIAgent` 确认框（410×469，`03-open-anyway-confirmation.png`）：

   > 打开“KART.app”？
   > Apple无法验证其是否包含可能危害Mac安全或泄漏隐私的恶意软件。除非你确定其来源可靠，否则请勿打开。

   按钮：**帮助 / 移到废纸篓 / 仍要打开 / 完成**。同时系统已拉起被挂起的 `kart` 进程（AppTranslocation 新路径 `…/AppTranslocation/858D8424-…/d/KART.app/Contents/MacOS/kart`，pid 33705），此时停在 `_dyld_start`、无窗口（`sample` 与 `ps` 可见）。
7. 点确认框的「仍要打开」：确认框消失。约 6 秒内原进程仍未出现窗口；约 2 分钟后再次 `open -n <同一个隔离副本>`（exit 0），4 秒内出现新实例 pid 35326，**原实例 pid 33705 也同时出现窗口**。两个实例均从 AppTranslocation 运行，`CGWindowList` 均为 `owner=KART … name=KART layer=0 onscreen=1 bounds=720×592`；窗口截图见 `04-kart-window-first-instance.png`（pid 33705）、`05-kart-window-second-instance.png`（pid 35326），界面正常显示 KART 首页（「Viva 原生外壳验证 · M0」、主题/字体按钮、输入框、已发送计数等）。
8. 放行后的事实（`06-post-approval-state.txt`）：副本的 `com.apple.quarantine` 被系统改写为 `00c3;17987228;q/0083;1798722804;KART-adhoc;`（用户已批准）；`codesign --verify --deep --strict` 仍 exit 0；`spctl --assess` 仍 rejected（ADHOC 不等于 Developer ID）；没有清除隔离属性、没有修改安全设置。

**结论**：ad-hoc 重签后，带 `com.apple.quarantine` 的副本首次 `open` 走的是标准「Apple 无法验证 → 完成 → 系统设置 → 仍要打开 → 确认 → 仍要打开」路径，不再是「已损坏」；经该路径放行后 KART 能启动并显示 720×592 的在屏窗口。**注意时序事实**：确认框点「仍要打开」后原进程没有在 6 秒内出窗，是再次 `open -n` 后观察到窗口（原进程与新实例都出现窗口）；未进一步归因（可能为批准传播/LaunchServices 重试时序），不宣称「点完确认框立刻自动出窗」。

## 4. 未认证 / 边界

- 仅本机 **macOS 27.3.1 arm64** 验证；**macOS 12 真机未认证**（ticket 07 的已知差距）；macOS 13–26 未逐一测试。
- 干净机器、经真实浏览器下载产生的隔离属性未测；本次是合成 `com.apple.quarantine` 属性。
- 未做 Developer ID 签名、未公证：`spctl --assess` 仍拒绝；ad-hoc 签名只在本地有效，不能替代发布签名。
- 「点确认框后立即自动出窗」未稳定复现，仅验证到「批准后再次打开能启动」；右键「打开」路径未单独测试。
- Windows/Linux 产物与首次运行仍按原文档未认证；本次未改 Linux/Windows 打包路径。
- 未修改 `/etc`、`spctl`、SIP、Gatekeeper 配置；临时副本与隔离文件已删除，KART 进程已结束，系统设置已退出，Chrome 已恢复前台。

## 5. 证据索引（`docs/m0/artifacts/ticket-07/gatekeeper-adhoc/`）

| 文件 | 内容 |
|---|---|
| `00-first-open-blocked.log` | 首次 `open -n` 的时间、exit 0、AppTranslocation 进程 |
| `01-unverified-dialog-ax.txt` / `01-unverified-dialog.png` | 弹窗 1 的 AX 文本与截图（未打开 KART.app / Apple 无法验证） |
| `02-system-settings-ax.txt` / `02-system-settings-open-anyway.png` | 系统设置「隐私与安全性 → 安全性」的「已阻止 KART.app」与「仍要打开」 |
| `03-open-anyway-confirmation-ax.txt` / `03-open-anyway-confirmation.png` | 确认框「打开 KART.app？」的 AX 文本与截图 |
| `04-kart-window-first-instance.png` / `05-kart-window-second-instance.png` | 放行后两个实例的 KART 窗口截图（720×592，界面可见） |
| `06-post-approval-state.txt` | 放行后的进程、窗口列表、隔离属性变化、`codesign --verify` 与 `spctl` 结果 |
| `07-open-after-approval.log` | 批准后再次 `open -n` 的日志与窗口/进程事实 |
| `macos-manifest.json`、`macos-build.log` | 本次 DMG 的 manifest（`signing: ad-hoc`）、构建与重签日志 |
| `macos-codesign-app.txt`、`macos-codesign-verify.txt`、`macos-spctl-app.txt`、`macos-spctl-dmg.txt` | `codesign -dv`、`--verify --deep --strict`、`spctl` 的原始输出 |
| `macos-app-verify.json`、`macos-dmg-app-verify.json`、`macos-resource-sha256.txt`、`macos-dmg-contents.txt`、`macos-copy-window*.txt` | 注入/内容校验、资源哈希、DMG 内容与窗口冒烟 |
| `environment.txt` | 环境与日期 |

复现要点：`cd native && ./scripts/test-packaging.sh`（含新 Go 断言与 macOS ad-hoc 助手自测）；`./scripts/package-macos.sh`（重建）；`./scripts/verify-macos-gatekeeper.sh <dmg>`（记录签名与 spctl/隔离 `open` 事实；交互「仍要打开」按 §3 手工/GUI 步骤）。
