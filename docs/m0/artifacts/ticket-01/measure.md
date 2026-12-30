# KART M0 实测数据（自动生成）

- 时间：2026-12-31T00:20:15+0800
- 机器：arm64，macOS 27.3.1，go version go1.27.5 darwin/arm64
- 二进制：/Volumes/hiksemi/zcode-work/kart/.agents/worktrees/go-viva/.agents/worktrees/go-viva-t01/native/build/kart（6940066 B）
- 每模式 5 次；启动后等待 3s 再采样。

| 模式 | 启动→首次 Paint（外部，ms） | 首次 Paint（内部，ms） | ps RSS（MB） | ps %CPU | footprint（MB） | footprint peak（MB） | vmmap footprint（MB） | vmmap peak（MB） |
|---|---|---|---|---|---|---|---|---|
| gpu | 12.29 | 5.007 | 86.4 | 0.0 | 27.0 | 31.0 | 26.8 | 30.7 |
| cpu | 10.81 | 3.174 | 86.5 | 0.0 | 26.0 | 26.0 | 26.3 | 26.4 |

逐次样本（含首次启动的冷盘/冷缓存样本）：

| 模式 | 次序 | 外部 ms | 内部 ms | footprint MB | footprint peak MB | vmmap MB | ps RSS KB | %CPU |
|---|---|---|---|---|---|---|---|---|
| gpu | 1 | 262.3 | 6.607 | 27.0 | 30.0 | 26.8 | 88464 | 0.0 |
| gpu | 2 | 15.03 | 6.671 | 27.0 | 31.0 | 26.8 | 77808 | 0.0 |
| gpu | 3 | 12.29 | 5.007 | 27.0 | 31.0 | 27.0 | 88752 | 0.0 |
| gpu | 4 | 10.61 | 3.324 | 27.0 | 31.0 | 26.6 | 88464 | 0.0 |
| gpu | 5 | 10.35 | 3.209 | 27.0 | 31.0 | 27.1 | 88672 | 0.0 |
| cpu | 1 | 10.87 | 3.336 | 26.0 | 27.0 | 26.4 | 88656 | 0.0 |
| cpu | 2 | 10.19 | 3.061 | 26.0 | 26.0 | 25.8 | 88624 | 0.0 |
| cpu | 3 | 10.81 | 3.174 | 26.0 | 26.0 | 25.8 | 88544 | 0.0 |
| cpu | 4 | 10.96 | 3.204 | 26.0 | 26.0 | 26.4 | 88656 | 0.0 |
| cpu | 5 | 10.51 | 3.035 | 26.0 | 26.0 | 26.3 | 88608 | 0.0 |

口径：`launch_to_first_paint_ms` 为父进程 Popen 到读到首次 Paint 回调打印的墙钟时间；
`first_paint_internal_ms` 是应用内从包初始化到首次 `Config.Paint` 回调的时间；两者都不是窗口在屏幕上可见的时刻。
`ps RSS` 含共享页，仅作对照；macOS 物理足迹以 `footprint`/`vmmap` 的物理足迹为准。

完整机器可读样本见 `measure.json`。
