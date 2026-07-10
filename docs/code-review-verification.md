# Code Review Verification

验证时间：2026-07-02

输入报告：`/Users/mac/Downloads/code_review_report.md`

验证范围：当前工作区 Go/Swift 源码、测试、配置数据。

验证命令：

```bash
go test ./...
cd agent-macos && swift build
make v01-acceptance
```

结果：通过。

最终验证：

- `go test ./...` 通过。
- `cd agent-macos && swift build` 通过。
- `make v01-acceptance` 通过，包含 `v01-check`、真实 Agent socket smoke、合成输入 smoke、doctor acceptance report。

## 修复结果

本轮已修复或缓解所有“确认需要修复”的运行稳定性问题。

### F1. Agent 路径不再只依赖当前工作目录

修复项：P1 / H3

改动：

- `agentCommand()` 现在会优先查找：
  - 显式 `--agent` 参数。
  - 原开发路径 `agent-macos/.build/debug/keyghost-agent`。
  - `keyghost` 二进制同目录的 `keyghost-agent`。
  - `keyghost` 二进制相邻目录下的 `agent-macos/.build/debug/keyghost-agent`。
  - 可定位的 SwiftPM package path。
- 保留开发模式 fallback：`swift run --package-path agent-macos keyghost-agent`。

涉及文件：

- `cmd/keyghost/main.go`
- `cmd/keyghost/main_test.go`

验证：

- 新增 `TestAgentCommandFindsAgentNextToExecutable`。
- `go test ./cmd/keyghost` 通过。

### F2. Agent 早退时主进程立即报错

修复项：P1 / H4

改动：

- Go 主进程启动 Agent 后立即 watch 子进程。
- socket accept 等待期间同时监听 Agent exit。
- Agent 在连接前退出时，`runSocket` 立即返回 `agent exited before connecting`，不再等 10 秒 accept timeout。
- accept 超时时主动关闭 listener，避免 accept goroutine 滞留到外层 defer。

涉及文件：

- `cmd/keyghost/main.go`
- `cmd/keyghost/main_test.go`

验证：

- 新增 `TestRunSocketReturnsWhenAgentExitsBeforeConnecting`。
- `go test ./cmd/keyghost` 通过。

### F3. Agent 进程清理增加更强边界

修复项：P2 / H5 / H6

改动：

- Agent wait 结果由 `runningAgent` 统一 watch，避免重复 `Wait()`。
- shutdown 先发 interrupt，超时后 kill。
- kill 后增加第二段 wait timeout，避免极端情况下永久卡住。

涉及文件：

- `cmd/keyghost/main.go`

验证：

- 既有 `TestStopAgentProcessWaitsAfterInterrupt`、`TestStopAgentProcessKillsAfterTimeout` 通过。
- `go test ./cmd/keyghost` 通过。

### F4. Swift Agent socket 写失败不再静默

修复项：P1 / H2 / M3

改动：

- Swift Agent 启动时忽略 SIGPIPE。
- socket 输出从 `FileHandle.write` 改为 POSIX `write` 循环，处理 partial write。
- 写失败时打印错误并退出，避免 Agent 继续运行但事件静默丢失。
- 保持协议仍由 `JSONEncoder` 生成。

涉及文件：

- `agent-macos/Sources/KeyGhostAgent/main.swift`

验证：

- `cd agent-macos && swift build` 通过。

### F5. TUI 清空 pressed 时同步清空 modifiers

修复项：P2 / M12

改动：

- `clearPressed()` 现在同时清空聚合 modifiers。
- session change、permissionDenied、reset、socket EOF、heartbeat timeout 等路径都不会残留 modifier 状态。

涉及文件：

- `internal/tui/model.go`
- `internal/tui/model_test.go`

验证：

- 扩展 `TestSessionChangeClearsPressed`。
- 扩展 `TestHeartbeatTimeoutDisconnectsAndClearsPressed`。
- `go test ./internal/tui` 通过。

### F6. TUI history 和 seq warnings 增加上限

修复项：P2 / L1 相近问题

改动：

- `history` 上限：100。
- `seq warnings` 上限：50。
- 超出时丢弃最旧记录，避免长时间运行无限增长。

涉及文件：

- `internal/tui/model.go`
- `internal/tui/model_test.go`

验证：

- 新增 `TestHistoryAndSeqWarningsAreBounded`。
- `go test ./internal/tui` 通过。

### F7. Socket listen 顺序降低 TOCTOU 风险

修复项：P2 / M1

改动：

- `Server.Listen()` 现在先直接 `net.Listen`。
- 只有 listen 失败时才检查并清理 stale socket，然后重试。
- 正常无 socket 文件路径不再先 remove 再 listen。

涉及文件：

- `internal/socket/server.go`

验证：

- `go test ./internal/socket` 通过。

## 确认需要修复

### P1. Agent 路径依赖当前工作目录

报告项：H3

状态：确认。

当前 `agentCommand()` 使用相对路径 `agent-macos/.build/debug/keyghost-agent`，fallback 也使用 `swift run --package-path agent-macos`。如果用户从项目目录外执行 `keyghost`，Agent 可能找不到。

证据：

- `cmd/keyghost/main.go:322`
- `cmd/keyghost/main.go:336`

修复方向：

- 用 `os.Executable()` 找到 `keyghost` 二进制位置。
- 优先查找与二进制同目录或相邻目录中的 `keyghost-agent`。
- 开发模式保留当前项目相对路径 fallback。
- 增加测试覆盖“从非项目 cwd 启动时仍能定位 Agent”。

### P1. Agent 早退时主进程只能等 accept 超时

报告项：H4 的现象部分

状态：部分确认。

报告描述的“轮询 socket 文件 5 秒”不符合当前代码。当前流程是 Go 先 listen socket，再启动 Agent，然后 `acceptWithTimeout(10s)` 等 Agent 连接。如果 Agent 进程启动后立即退出，主进程不会立刻感知，只会等 accept 超时。

证据：

- `cmd/keyghost/main.go:272`
- `cmd/keyghost/main.go:1876`

修复方向：

- 启动 Agent 后同时 `Wait()` 进程。
- `acceptWithTimeout` 等待连接时也监听 Agent 早退。
- Agent 早退时返回包含 stderr/exit status 的错误，避免用户等 10 秒。

### P1. Agent 写 socket 断开路径不够明确

报告项：H2、M3

状态：确认核心风险。

当前 Agent 建立连接后没有重连机制。`send()` 只捕获 Swift `throw`，但 `FileHandle.write` 在断开的 socket 上的行为不适合作为稳定错误边界；也没有显式忽略 SIGPIPE。

证据：

- `agent-macos/Sources/KeyGhostAgent/main.swift:54`
- `agent-macos/Sources/KeyGhostAgent/main.swift:93`
- 未发现 `signal(SIGPIPE, SIG_IGN)` 或 `SO_NOSIGPIPE`。

修复方向：

- Agent 启动时忽略 SIGPIPE，或对 socket fd 设置 `SO_NOSIGPIPE`。
- 封装 socket writer，写失败时打印错误并退出，或进入有限重连。
- v0.1 建议先“写失败退出”，由 Go 主进程/TUI 进入 disconnected；重连可作为后续增强。

### P2. `acceptWithTimeout` 超时后 goroutine 可能滞留到 listener 关闭

报告项：H6 的相关风险

状态：部分确认。

当前 `acceptWithTimeout` 在 goroutine 中调用 `ln.Accept()`。超时时函数返回，但 goroutine 只有在外层 defer 关闭 listener 后才会结束。通常影响很小，但可以改得更干净。

证据：

- `cmd/keyghost/main.go:1876`

修复方向：

- 将 accept 超时逻辑内聚到函数里，超时时主动 close listener 或使用 deadline-capable listener。
- 或在 `runSocket` 中让 agent early-exit watcher 和 accept watcher 共用 context。

### P2. `stopAgentProcess` 可读性和边界还可以加强

报告项：H5、H6

状态：部分确认。

报告说 cleanup 双路径调用和 `Kill()` panic，不符合当前代码：当前没有信号处理 cleanup 双路径，`Process.Kill()` 返回 error 不会 panic。  
但 `stopAgentProcess()` 的等待流程仍然可以更稳：interrupt 超时后 kill，再等待 goroutine 结束；如果底层 `Wait()` 因异常长期不返回，函数会卡住。

证据：

- `cmd/keyghost/main.go:339`

修复方向：

- 保留单入口 cleanup。
- `stopAgentProcess` 加第二段 kill wait timeout。
- 如果 kill 后仍未 wait，返回错误并避免永久卡住。

### P2. TUI 历史和 seq warning 无上限

报告项：L1 的相近问题

状态：确认。

报告提到 `DebugLines` 不存在；当前真实字段是 `history` 和 `warnings`。它们会追加，没有上限。正常键盘可视化里 history 不应该无限增长。

证据：

- `internal/tui/model.go:34`
- `internal/tui/model.go:35`
- `internal/tui/model.go:87`
- `internal/tui/model.go:114`
- `internal/tui/model.go:197`
- `internal/tui/model.go:200`

修复方向：

- 给 `history` 和 `warnings` 增加固定容量，例如 history 100、seq warnings 50。
- 追加时裁剪最旧记录。
- 增加长时间输入测试。

### P2. `ClearPressed` 不清空聚合 modifiers

报告项：M12

状态：确认。

报告里的函数名 `ClearAllKeys` 不存在；当前是 `clearPressed()`。它只清空 pressed map，没有清空 `modifiers`。在 heartbeat timeout、socket EOF、session reset、permissionDenied 时，状态栏可能残留 modifier。

证据：

- `internal/tui/model.go:126`
- `internal/tui/model.go:209`

修复方向：

- 将 `clearPressed()` 改为同时清空 `m.modifiers`。
- 或新增 `resetInputState()`，在断连/session reset/reset/permissionDenied 使用。
- 增加断连后 modifiers 为 none 的测试。

### P2. Socket bind 仍存在 remove/listen 间隙

报告项：M1

状态：确认但风险低。

当前 `removeStaleSocket` 会先检查并删除 stale socket，然后再 `net.Listen`。删除与 listen 之间理论上存在 TOCTOU 窗口。

证据：

- `internal/socket/server.go:22`
- `internal/socket/server.go:46`

修复方向：

- v0.1 可保留现状，因为已有 active listener 检查。
- 后续可改成 per-process socket path，例如 `/tmp/keyghost-$UID-$PID.sock`，降低冲突风险。
- 或使用 runtime dir + 随机后缀，再通过参数传给 Agent。

## 已修复或不成立

### H1. Swift Agent 强制解包崩溃

状态：不成立。

当前 `CGEvent.tapCreate` 已使用 `guard let`，失败时抛 `AgentError.eventTapUnavailable`，没有强制解包。

证据：

- `agent-macos/Sources/KeyGhostAgent/main.swift:114`

### H7. `InitDefaults` 文件句柄泄漏

状态：不成立。

当前 `InitDefaultProfiles` / `InitDefaultThemes` 不使用 `filepath.Walk`、`os.Open`、`os.Create` 复制文件，而是生成结构后 `os.WriteFile` 写出。报告描述的泄漏路径不存在。

证据：

- `internal/profile/profile.go:378`
- `internal/profile/profile.go:415`
- 全局搜索未发现相关 `filepath.Walk` 复制逻辑。

### H8. 测试替换 `os.Stdin` 未恢复

状态：不成立。

当前测试没有替换 `os.Stdin`；profile select 测试使用 `io.Reader` 注入。

证据：

- 全局搜索 `os.Stdin` 只在生产路径调用 `runProfileSelect(out, os.Stdin)`，测试未替换。

### M2. `PressedKeys` 只增不减

状态：不成立。

当前模型没有 `PressedKeys` / `ActiveKeys` 字段，实际字段是 `pressed map[int]protocol.Event`。`keyUp` 会 delete，断开也会清空。

证据：

- `internal/tui/model.go:33`
- `internal/tui/model.go:91`
- `internal/tui/model.go:126`

### M4. Swift Agent JSON 拼接不转义

状态：不成立。

当前 Agent 使用 `JSONEncoder` 编码结构体，不是字符串拼接。

证据：

- `agent-macos/Sources/KeyGhostAgent/main.swift:55`
- `agent-macos/Sources/KeyGhostAgent/main.swift:94`

### M5. 未验证 `--source`

状态：不成立。

当前 `runTUI` 对 source 做 switch，未知值返回 `unsupported source`。

证据：

- `cmd/keyghost/main.go:176`

### M6. 全部 JSON 数据无验证

状态：大部分不成立。

当前 legacy layout、legacy theme、split profile 都有基础验证。仍可继续增强 effects 参数验证，但报告中“全部无验证”的结论不准确。

证据：

- `internal/layout/layout.go:35`
- `internal/layout/layout.go:55`
- `internal/theme/theme.go:29`
- `internal/theme/theme.go:40`
- `internal/profile/profile.go:747`

### M7. 错误处理不一致

状态：当前不是主要问题。

当前 Go CLI 基本是 `main()` 统一打印错误并退出，内部返回 error。未发现 `log.Fatal`。仍可后续继续统一 `%w`。

证据：

- `cmd/keyghost/main.go:27`
- 全局搜索未发现 `log.Fatal`。

### M8. Socket 路径硬编码，不支持多实例

状态：部分不成立。

默认值仍是 `/tmp/keyghost.sock`，但已支持 `--socket`、`KEYGHOST_SOCKET` 和 config 覆盖。多实例不是完全不支持，只是默认会冲突。

修复方向：

- v0.1 保持默认单实例。
- 后续可提供自动 socket path 或更清晰的多实例说明。

### M9. Profile 中 layout 重复存储

状态：设计取舍，不作为 bug。

当前 split profile 的目标就是让每个 profile 可独立编辑。layout 拷贝是用户配置可修改性的代价。

### M10. `SelectProfile` 不处理 EOF

状态：不成立。

当前 `runProfileSelect` 使用 reader，EOF 只在非 EOF 错误时报错；空输入走默认项。如果没有有效 profile 会返回 `ErrSelectRequired`。

证据：

- `cmd/keyghost/main.go:665`

### M11. `--max-runtime-ms` 计时起点错误

状态：不成立。

当前 timer 在 non-interactive socket 模式进入事件循环前创建，不是第一个事件后才开始。

证据：

- `cmd/keyghost/main.go:288`

### L2. nil Colors map panic

状态：未确认。

当前渲染路径多由 loader/defaults 保证 map 存在；需要额外构造零值 model/profile 才可能验证。暂不列为确认 bug。

### L3. fn 键缺失

状态：不成立或已部分支持。

协议 modifiers 包含 `fn`，Swift Agent 从 `.maskSecondaryFn` 填充，debug/modifier string 也显示 fn。是否能被 macOS 对具体硬件稳定捕获，需要实机验证。

证据：

- `agent-macos/Sources/KeyGhostAgent/main.swift:20`
- `internal/tui/render.go:559`

### L4/L5. TUI 空白或断开无提示

状态：不成立。

Tea model View 会渲染当前状态；断开消息会进入 `disconnected`，错误消息会显示 `error:`。

证据：

- `internal/tui/tea_model.go:74`
- `internal/tui/tea_model.go:77`
- `internal/tui/tea_model.go:96`

## 建议修复顺序

### 第一批：运行稳定性

1. 修复 Agent 路径定位，避免从非项目目录启动失败。
2. runSocket 同时监听 Agent early exit，避免 Agent 早退时等待 accept timeout。
3. Agent 增加 SIGPIPE 防护；写 socket 失败时退出或进入明确 disconnected 流程。
4. `stopAgentProcess` 增加 kill 后二次超时，避免极端情况下卡住。

### 第二批：状态机收口

1. `clearPressed` 同步清空 `modifiers`。
2. `history` / `warnings` 增加固定上限。
3. 补断连、heartbeat timeout、session reset 后 modifier 清空测试。

### 第三批：后续质量

1. Socket 默认路径后续改为 per-process 或 user-specific path，减少默认多实例冲突。
2. effects 参数做更细验证，例如 speed/duration/direction/colors。
3. 逐步拆分 `cmd/keyghost/main.go` 和 `internal/profile/profile.go`，先按命令边界拆，不改变行为。
4. 补真实 Agent 早退、socket 写失败、非项目 cwd 启动的测试。
