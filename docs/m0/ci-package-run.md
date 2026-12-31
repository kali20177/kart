# Ticket 07 CI 三平台打包与安装/启动验证

- 运行：GitHub Actions `Native packages` run **53007679509**（success，2026-12-31 17:22:54Z 创建，17:25:07Z 完成）
  - https://github.com/kali20177/kart/actions/runs/53007679509
  - PR：#1 https://github.com/kali20177/kart/pull/1
  - 被测提交：`9965fa8931bf4c66c0d4f2a5f4639ef132625bfc`（`go-viva-integration`）
- 工作流：`.github/workflows/native-package.yml`（`workflow_dispatch` / `pull_request` / `push master`；本次由 PR 触发）
- 环境：GitHub-hosted ephemeral runners；Go 1.27.5、Python 3.12；未改签名策略（macOS ad-hoc，Windows/Linux 未签名）。
- 说明：这是 CI 虚拟环境证据，不替代真机/真实桌面人工验收；未认证项见文末。

## 结果总览

| Job | Runner | 结果 | 产物（artifact） | 关键动作 |
| --- | --- | --- | --- | --- |
| 打包元数据与助手自检 | ubuntu-24.04 | success | — | `scripts/test-packaging.sh`、`go vet`、`go tool viva vet` |
| macOS arm64 DMG | macos-15（Apple Silicon） | success | `kart-macos-arm64-dmg` 3,842,495 B | `package-macos.sh`：构建 app、注入 LICENSE/声明、ad-hoc 签名、DMG、复制到含空格/中文路径并启动、默认与 CPU 光栅窗口检查 |
| Ubuntu 22.04 amd64 deb | ubuntu-22.04 | success | `kart-ubuntu-22.04-amd64-deb` 3,826,222 B | 构建/结构校验、`apt install` 安装 deb、Xvfb 下 X11 启动与窗口检查、超时保活 |
| Ubuntu 24.04 amd64 deb | ubuntu-24.04 | success | `kart-ubuntu-24.04-amd64-deb` 3,826,214 B | 同上 |
| Ubuntu 26.04 amd64 deb | ubuntu-26.04 | success | `kart-ubuntu-26.04-amd64-deb` 3,826,217 B | 同上 |
| Windows x64 NSIS | windows-2022（x64） | success | `kart-windows-x64-nsis` 2,938,643 B | `package-windows.sh` 构建 NSIS、`/S` 安装、启动安装后的 exe、窗口句柄/截图、`/S` 卸载 |

## 关键日志证据

### Windows（windows-2022，job 164129538362）

```text
installer=D:\a\kart\kart\native\build\packages\kart-0.1.0-windows-amd64-setup.exe bytes=2808700 sha256=EB357B1465049CF6F6C5F7C5932A482AF51840DD8A351B8758AE832280BF534D
installer exit=0
installed exe=C:\Users\runneradmin\AppData\Local\Programs\KART\kart.exe bytes=8083456
app pid=7492 hasExited=False mainWindowHandle=131466 title='KART'
screenshot=saved
uninstaller exit=0
exe still present=False
```

### Ubuntu 24.04（ubuntu-24.04，job 164129538357；22.04/26.04 同流程）

```text
+ xdotool search --onlyvisible --name KART
     0x200000 "KART": ("kart" "kart")  720x560+0+0  +0+0
kart X11 smoke exited 0
kart under Xvfb exited 124 (124 = still running at timeout)
```

### macOS（macos-15，job 164129538364）

`package-macos.sh` 完成 ad-hoc 签名、DMG 生成、挂载、复制到含空格/中文路径并启动；`macos-copy-window.txt` 与 `macos-copy-window-cpu.txt` 为窗口检查输出，job 成功并上传 artifact。

## 本轮修复的 CI 问题

1. **vendored cvt 的通知收集**：`go version -m` 把本地 replace 报为 `./third_party/cvt (devel)`，`packaging.py collect-notices` 原先只接受绝对路径，导致三平台打包在通知收集阶段退出。改为相对 `native/` 解析本地 replace，并把标题规范为 `charm.land/cvt v1.1.0` + “Vendored at ./third_party/cvt …”。提交 `7a6f97e`。
2. **Windows 本机构建产物命名**：Windows 上 `go tool viva build --target windows --arch amd64` 写 `build/kart.exe`，交叉构建才写 `build/kart-windows-amd64.exe`；`package-windows.sh` 原先只认后者。现兼容两种命名。提交 `9965fa8`。
3. **工作流补强**（提交 `ecd10ff`）：Linux 安装 `xvfb xdotool x11-utils` 并要求看到可见 `KART` 窗口（另保留 10s 超时保活）；Windows 增加安装/启动/截图/卸载冒烟并上传 `windows-smoke.txt/png`。

首次运行 `53005617344` 在 Ubuntu 24.04 上因问题 1 失败（其余 job 同因）；修复后 `53006324774` 的 Ubuntu 22.04/24.04/26.04 与 macOS 均通过，仅 Windows 因问题 2 失败；再修后 `53007679509` 全绿。

## 仍未认证（CI 不能替代）

- Windows **10/11 实机**、SmartScreen 交互警告、CPU 光栅无 GPU 虚拟机、Windows 对话框/串口；本次是 Windows Server 2022 runner。
- Ubuntu 的 **Wayland**、真实桌面会话（X11/Wayland 桌面而非 Xvfb）、IME、文件对话框（zenity/kdialog/portal）、notify-send、串口、卸载后残留检查的完整人工流程。
- macOS 12 真机、干净机器首次下载隔离/真实浏览器下载、Gatekeeper 交互式「仍要打开」路径（本机已另行验证，见 [gatekeeper-adhoc-verification.md](gatekeeper-adhoc-verification.md)）、macOS 13–26 行为。
- Windows/Linux 性能基线（冷/热启动、空闲内存）与真实串口。
- CI 产物为未签名（macOS ad-hoc），不能替代发布签名；artifact 保留期受 GitHub 设置限制。
