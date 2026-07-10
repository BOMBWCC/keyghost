# KeyGhost 需求文档

## 1. 项目概述

**KeyGhost** 是一个运行在 Ghostty 终端中的 macOS 全局键盘状态可视化 TUI 工具。

目标是在 Ghostty 分屏环境中提供一个实时键盘监控面板。例如：

* 左上角运行 KeyGhost 键盘监控面板
* 右侧运行 Codex CLI
* 左下角运行普通 Shell
* 用户无论在 Codex CLI、Shell、Chrome、VSCode 或其他窗口中输入，KeyGhost 都能实时显示当前按下的键位

KeyGhost 不是录屏按键展示工具，也不是网页键盘测试器，而是一个面向 macOS + Ghostty 使用场景的全局键盘状态仪表盘。

---

## 2. 核心目标

### 2.1 实时全局按键显示

KeyGhost 需要能在任意应用获得焦点时实时捕获键盘事件，并在 Ghostty 中的 TUI 面板里显示：

* 普通按键按下
* 普通按键抬起
* 修饰键状态变化
* 多键组合状态
* 最近按键历史
* 当前按下中的键位集合

需要支持的典型场景：

```text
用户在右侧 Codex CLI 输入文字 → 左上角 KeyGhost 实时亮起对应按键
用户在左下角 Shell 输入命令 → 左上角 KeyGhost 实时亮起对应按键
用户切换到 Chrome 输入文字 → 左上角 KeyGhost 仍然实时亮起对应按键
```

---

### 2.2 Ghostty 原生观感

KeyGhost 不做 Ghostty 插件，而是作为普通 TUI 程序运行在 Ghostty 中。

Ghostty 负责：

* 终端窗口
* 分屏布局
* 字体
* 字体连字
* 背景透明
* padding
* 主题色
* tab / split 管理

KeyGhost 负责：

* 键盘布局渲染
* 按键状态显示
* 全局键盘事件订阅
* 布局配置
* 主题适配
* 最近按键历史

KeyGhost 的颜色策略应优先使用 ANSI 0-15 色，尽量继承 Ghostty 当前主题，而不是大量硬编码 RGB。

---

### 2.3 自定义键盘配列

KeyGhost 需要支持自定义键盘布局，尤其是 80 配列键盘。

目标不是只支持一个固定的 Mac ANSI 键盘，而是支持用户通过 JSON 定义自己的键盘布局。

需要支持：

* 80% 配列
* 75% 配列
* 65% 配列
* 60% 配列
* HHKB 类布局
* Alice 类布局
* MacBook 内置键盘布局
* 自定义外接键盘布局

第一版优先支持：

* Mac ANSI
* 80% ANSI

---

### 2.4 VIA-like TUI 编辑体验

KeyGhost 希望参考 VIA 的交互思路，但不是完整实现 VIA/QMK 通信。

KeyGhost 的 VIA-like 能力主要包括：

* 显示完整键盘布局
* 选中某个 keycap
* 编辑 keycap label
* 编辑 keycap 位置
* 编辑 keycap 宽度
* 编辑 keycap 高度
* 绑定 macOS keyCode
* 保存为 layout JSON
* 切换布局文件
* 后续支持导入 KLE / VIA-like JSON

第一阶段只做显示和配置，不做真实改键。

---

## 3. 非目标

第一版不做以下功能：

* 不做真实系统级改键
* 不做 QMK/VIA 固件通信
* 不做 WebHID
* 不做键盘固件烧录
* 不做按键内容持久化记录
* 不上传任何按键数据
* 不做录屏悬浮窗
* 不做鼠标手势显示
* 不绕过 macOS 安全输入保护
* 不监听密码输入场景中的受保护内容

真实改键后续可以考虑通过 Karabiner-Elements 生态实现，例如导出 Karabiner complex modifications JSON，而不是 KeyGhost 自己实现底层改键。

---

## 4. 使用场景

### 4.1 Ghostty 分屏工作流

用户在 Ghostty 中开启三个 pane：

```text
┌──────────────────────────┬──────────────────────────────┐
│ KeyGhost                 │ Codex CLI                    │
│                          │                              │
│ [esc] [1] [2] [3] ...    │ > 帮我改一下这个项目          │
│ [tab] [q] [w] [e] ...    │                              │
│ [caps] [a] [s] [d] ...   │                              │
│ [shift] [z] [x] ...      │                              │
│ [ctrl] [opt] [cmd] ...   │                              │
├──────────────────────────┴──────────────────────────────┤
│ Shell                                                    │
│ ❯ git status                                             │
└──────────────────────────────────────────────────────────┘
```

KeyGhost pane 不需要获得焦点，也能持续显示全局键盘状态。

---

### 4.2 键盘按键检测

用户想检查键盘某个键是否正常：

* 按下某键
* 对应 keycap 亮起
* 松开后 keycap 恢复
* 底部显示 keyCode、label、modifier 状态

---

### 4.3 自定义键盘布局

用户使用 80 配列外接键盘，但布局和标准 80% 不完全一致。

用户可以：

* 新建 layout JSON
* 调整键位位置
* 改 keycap 宽度
* 改显示 label
* 绑定 keyCode
* 保存为自己的布局

---

### 4.4 输入可视化辅助

用户和 Codex CLI 交互时，希望左上角实时显示自己按了哪些键，方便观察输入、快捷键、误触、组合键状态。

---

## 5. 技术架构

### 5.1 总体架构

KeyGhost 采用 Agent + TUI 的架构。

```text
macOS Global Keyboard Agent
        ↓
Local Event Channel
Unix Socket / localhost TCP / stdio pipe
        ↓
Ghostty TUI Dashboard
```

### 5.2 模块划分

```text
keyghost/
├── agent-macos/
│   ├── 全局键盘监听
│   ├── Accessibility 权限检测
│   ├── CGEventTap 事件捕获
│   ├── keyDown / keyUp / flagsChanged 解析
│   └── 事件广播
│
├── cmd/keyghost/
│   ├── TUI 启动入口
│   ├── 配置加载
│   ├── Agent 连接
│   └── 主事件循环
│
├── internal/tui/
│   ├── Bubble Tea Model
│   ├── Update
│   ├── View
│   ├── Keycap 渲染
│   └── 状态栏渲染
│
├── internal/layout/
│   ├── layout JSON 解析
│   ├── keycap 坐标计算
│   ├── keyCode 映射
│   └── 预设布局
│
├── internal/theme/
│   ├── ANSI 主题适配
│   ├── Ghostty mode 检测
│   ├── keycap normal style
│   ├── keycap active style
│   └── modifier style
│
├── internal/protocol/
│   ├── Agent -> TUI 事件结构
│   ├── JSON line protocol
│   └── 心跳 / 重连
│
├── layouts/
│   ├── mac-ansi.json
│   ├── ansi-80.json
│   └── examples/
│
├── themes/
│   ├── default.json
│   ├── ghostty-ansi.json
│   └── examples/
│
└── README.md
```

---

## 6. 技术选型

### 6.1 macOS Agent

推荐使用 Swift。

原因：

* 原生访问 macOS CoreGraphics 更自然
* 处理 Accessibility 权限更方便
* 处理 CGEventTap 更直接
* 处理 keyCode / flagsChanged 更清晰

Agent 需要使用：

* Swift
* CoreGraphics
* ApplicationServices
* CGEventTap
* Accessibility Permission

需要监听的事件：

```text
keyDown
keyUp
flagsChanged
```

关键数据：

```text
keyCode
event type
modifier flags
timestampMs
repeat state
```

---

### 6.2 TUI

推荐使用 Go。

原因：

* 项目结构简单
* 单文件二进制方便
* Bubble Tea / Lip Gloss 生态适合做漂亮 TUI
* 用户已有 Go TUI 经验
* 适合快速迭代

TUI 依赖：

* Go
* Bubble Tea
* Lip Gloss
* Bubbles
* Cobra，可选
* Viper，可选

主要职责：

* 渲染键盘布局
* 接收 Agent 事件
* 更新按键状态
* 显示历史记录
* 显示 keyCode 调试信息
* 支持 layout JSON
* 支持 theme JSON
* 支持 Ghostty theme-aware UI

---

### 6.3 本地通信

第一版推荐使用 JSON Lines over Unix Domain Socket。

Socket 角色必须固定：

* Go 主进程 / TUI 创建 Unix socket server
* `keyghost` 主进程生成或解析 socket path，并把 socket path 传给 Swift Agent
* Swift Agent 作为 Unix socket client 连接该 socket，并持续写入 JSON Lines
* socket EOF、断开、heartbeat 超时时，TUI 进入 `disconnected` 并清空 pressed 集合

Unix Socket 路径示例：

```text
/tmp/keyghost.sock
```

最小协议事件示例：

```json
{"version":1,"type":"keyDown","seq":12,"sessionId":"kg-20260625-abc123","source":"macos-agent","keyCode":0,"label":"A","modifiers":{"shift":true,"control":false,"option":false,"command":false,"capsLock":false,"fn":false},"isRepeat":false,"timestampMs":1782384000123}
```

```json
{"version":1,"type":"heartbeat","seq":13,"sessionId":"kg-20260625-abc123","source":"macos-agent","timestampMs":1782384001123}
```

字段规则：

* 所有协议事件必须包含 `version`、`type`、`seq`、`sessionId`、`source`、`timestampMs`
* 按键事件必须包含 `keyCode`
* 字段名统一使用 `keyCode`，不使用 `keycode`
* 时间字段统一使用 `timestampMs`，不使用 `timestamp`
* `modifiers` 使用对象形式，不使用数组形式
* `source` 第一版支持 `macos-agent` 和 `mock`，预留 `terminal`

优点：

* 本地通信
* 不暴露网络端口
* 简单
* 方便 TUI 重连
* Go 主进程可以明确管理 socket 生命周期和 Agent 子进程生命周期

Heartbeat 默认策略：

* Agent 每 1000ms 发送一次 `heartbeat`
* TUI 超过 3000ms 未收到 heartbeat，进入 `disconnected`，`reason` 为 `heartbeatTimeout`
* heartbeat 超时必须清空 pressed 集合
* `sessionId` 变化时按新 session 处理，清空 pressed，允许 `seq` 重新从 1 开始

`seq` 异常处理：

* `seq` 跳号只记录 dropped event warning
* `seq` 倒退只记录 out-of-order warning
* `sessionId` 变化后，`seq` 可以重新从 1 开始
* 任何 `seq` 异常都不能导致 TUI panic

---

## 7. 核心数据结构

### 7.1 KeyEvent

```go
type KeyEvent struct {
    Version     int       `json:"version"`
    Type        string    `json:"type"`      // keyDown, keyUp, flagsChanged, heartbeat, agentReady, permissionDenied, reset
    Seq         int64     `json:"seq"`
    SessionID   string    `json:"sessionId"`
    Source      string    `json:"source"`    // macos-agent, mock, terminal
    KeyCode     *int      `json:"keyCode,omitempty"`
    Label       string    `json:"label,omitempty"`
    Modifiers   Modifiers `json:"modifiers,omitempty"`
    IsRepeat    bool      `json:"isRepeat,omitempty"`
    TimestampMs int64     `json:"timestampMs"`
}

type Modifiers struct {
    Shift    bool `json:"shift"`
    Control  bool `json:"control"`
    Option   bool `json:"option"`
    Command  bool `json:"command"`
    CapsLock bool `json:"capsLock"`
    Fn       bool `json:"fn"`
}
```

控制事件如 `heartbeat` 不需要 `keyCode`。按键事件如 `keyDown`、`keyUp`、`flagsChanged` 必须包含 `keyCode`。

---

### 7.2 Keycap

```go
type Keycap struct {
    ID       string  `json:"id"`
    Label    string  `json:"label"`
    KeyCode  int     `json:"keyCode"`
    X        float64 `json:"x"`
    Y        float64 `json:"y"`
    W        float64 `json:"w"`
    H        float64 `json:"h"`
    Row      int     `json:"row,omitempty"`
    Col      int     `json:"col,omitempty"`
    Type     string  `json:"type,omitempty"` // normal, modifier, space, function
}
```

配置优先级：

```text
CLI flags > KEYGHOST_* 环境变量 > config.json > bundled defaults
```

默认路径：

* 配置文件：`~/.config/keyghost/config.json`
* 用户布局：`~/.config/keyghost/layouts/`
* 用户主题：`~/.config/keyghost/themes/`
* 默认 socket：`/tmp/keyghost.sock`
* 内置 layout/theme 可作为只读 bundled defaults，`keyghost init` 负责复制到用户配置目录

---

### 7.3 Layout JSON

示例：

```json
{
  "name": "ANSI 80",
  "description": "Standard 80 percent ANSI keyboard",
  "unit": 4,
  "keys": [
    {
      "id": "esc",
      "label": "esc",
      "keyCode": 53,
      "x": 0,
      "y": 0,
      "w": 1,
      "h": 1,
      "type": "function"
    },
    {
      "id": "a",
      "label": "A",
      "keyCode": 0,
      "x": 1.5,
      "y": 3,
      "w": 1,
      "h": 1,
      "type": "normal"
    },
    {
      "id": "left-shift",
      "label": "shift",
      "keyCode": 56,
      "x": 0,
      "y": 4,
      "w": 2.25,
      "h": 1,
      "type": "modifier"
    },
    {
      "id": "space",
      "label": "space",
      "keyCode": 49,
      "x": 5,
      "y": 5,
      "w": 6.25,
      "h": 1,
      "type": "space"
    }
  ]
}
```

坐标模型：

* layout 使用键盘单位坐标，`x`、`y`、`w`、`h` 为 float，不是像素
* 坐标原点为左上角，`x` 向右，`y` 向下
* renderer 根据终端尺寸把 layout unit 映射到字符网格
* Ghostty pane 空间不足时，TUI 可以进入 compact / overflow 显示策略
* 重叠 keycap、缺少 label、缺少 `keyCode`、重复 `keyCode` 应在 validate / doctor 中报错或 warning

---

### 7.4 Theme JSON

```json
{
  "name": "ghostty-ansi",
  "colors": {
    "background": "default",
    "foreground": "default",
    "border": "8",
    "keyNormalFg": "7",
    "keyNormalBg": "default",
    "keyActiveFg": "0",
    "keyActiveBg": "4",
    "keyModifierFg": "0",
    "keyModifierBg": "5",
    "keyPressedBorder": "6",
    "statusFg": "7",
    "statusBg": "0"
  },
  "style": {
    "roundedBorder": true,
    "showShadow": false,
    "compact": false
  }
}
```

颜色值优先支持：

```text
"default"
"0" 到 "15" 的 ANSI 颜色
"#RRGGBB" 自定义 RGB
```

默认主题尽量使用 ANSI 色，让 Ghostty 当前主题自然生效。

---

## 8. 功能需求

### 8.1 Monitor Mode

默认模式。

功能：

* 显示完整键盘布局
* 当前按下的 keycap 高亮
* 松开后恢复
* 多个键同时按下时同时高亮
* 显示最近按键历史
* 显示当前 modifier 状态
* 显示当前布局名称
* 显示 Agent 连接状态
* 显示 Ghostty 检测状态

状态栏连接状态：

* `starting`：TUI / Agent / socket 初始化中
* `waitingPermission`：Agent 已启动但 Accessibility 权限未授权
* `connected`：收到当前 session 的事件或 heartbeat
* `disconnected`：socket EOF、连接断开或 heartbeat 超时；heartbeat 超时使用 `reason: heartbeatTimeout`
* `degraded`：可运行但存在限制，例如 Secure Keyboard Entry、部分事件不可见、seq 异常
* `error`：配置、layout/theme、socket bind、Agent 启动等不可恢复错误

heartbeat 超时不使用独立 `stale` 状态，统一显示为 `disconnected`，并携带 `reason: heartbeatTimeout`。

按键状态机：

* `keyDown` 添加 pressed 状态
* `keyUp` 移除 pressed 状态
* `flagsChanged` 以 macOS modifier flags 作为修饰键聚合状态真值
* Agent 重启、`sessionId` 变化、heartbeat 超时、socket 重连、手动 reset 时，TUI 必须清空 pressed 集合
* 重复 `keyDown` 不重复加入 history
* 缺失 `keyUp` 通过 heartbeat 超时、session reset 和手动 reset 防止长期卡键

modifier 左右键规则：

* 物理 keycap 高亮优先使用 `keyCode` 区分 left/right
* 状态栏可显示聚合 modifier，例如 `shift`、`cmd`
* Debug Panel 同时显示 physical `keyCode` 与 aggregate flags
* flags 中某个 modifier 已消失时，TUI 清空该 modifier 的左右两侧 pressed 状态
* flags 表示 modifier 仍按下但无法判断左右侧时，仅显示聚合状态，不伪造某一侧物理 keycap

快捷键：

```text
ctrl+c         退出
ctrl+d         打开 debug panel
h              显示帮助
```

---

### 8.2 Debug Panel

用于开发和映射 keyCode。

显示：

* 最近一次事件类型
* keyCode
* label
* modifiers
* timestampMs
* isRepeat
* seq
* sessionId
* source
* raw JSON
* 当前所有 pressed keyCodes

用途：

* 调试不同键盘
* 绑定未知 keyCode
* 修复布局映射
* 粗略验证本机输入到 TUI 状态更新延迟

---

### 8.3 Profile Registry

用户配置使用 profile registry。

运行路径：

* 默认读取 `~/.config/keyghost/active-profile`
* `active-profile` 只保存上一次选择的 profile 文件夹名
* 实际配置位于 `~/.config/keyghost/profiles/<folder>/`
* 普通 `keyghost` 启动时只读取 active profile，不自动生成、不覆盖
* active profile 缺失、为空或目标不存在时进入 select 流程
* `KEYGHOST_PROFILE` 和 `--profile` 可覆盖 profile 路径，用于测试/开发
* profile 优先于旧 `layout + theme`

单个 profile 拆分为：

* `profile.json`：元信息和子文件引用
* `layout.json`：物理布局、matrix、`x/y/w/h`
* `bindings.json`：显示 label、interactive、input keyCode
* `colors.json`：每键 `fg` / `bg` / `border`、pressed 状态颜色、分区颜色
* `effects.json`：RGB-like 动效配置预留

TUI 不提供配置编辑入口。用户通过手动编辑 profile 目录内 JSON 修改显示、按键绑定、颜色和效果。

---

### 8.4 Profile Init

命令：

```bash
keyghost profile init ./docs/nuphy-air75-v2-via3.json
```

行为：

* 输入是厂商/VIA JSON
* 输出到 `~/.config/keyghost/profiles/<json-basename>/`
* 不覆盖已有 profile，重复导入时生成 `<json-basename>-1`、`<json-basename>-2`
* 不读取 VIA 灯效颜色
* 不修改键盘配置或固件
* 不写回厂商 JSON

生成字段：

* `id`
* `matrix`
* `x` / `y` / `w` / `h`
* `enabled`
* `visible`
* 空 `label`
* `interactive:false`
* `input.type:"none"`
* 默认 colors

---

### 8.5 Legacy Layout / Theme

旧 `layout + theme` 保留为内部兼容路径，避免一次性重构过大。

约束：

* profile 优先于 layout/theme
* README 面向用户只推荐 profile
* 后续可移除旧 layout/theme 用户入口
* 不再通过 TUI 修改 label/keyCode/位置/颜色

---

### 8.6 Keymap Edit Mode

后续功能。

用于编辑显示映射，不做真实改键。

功能：

* 修改 keycap label
* 修改 keyCode 绑定
* 保存 keymap
* 支持 layer 概念
* 支持显示层切换

示例：

```json
{
  "layers": [
    {
      "name": "base",
      "bindings": {
        "57": "Ctrl",
        "53": "Esc",
        "49": "Space"
      }
    }
  ]
}
```

---

### 8.7 Karabiner 导出

后续功能。

KeyGhost 不直接实现真实改键，而是可以导出 Karabiner-Elements complex modifications JSON。

目标：

```text
KeyGhost 负责可视化和编辑
Karabiner 负责真实系统改键
```

第一版不做。

---

## 9. 隐私与安全设计

由于 KeyGhost 使用全局键盘监听，必须明确隐私边界。

### 9.1 默认行为

* 不联网
* 不上传任何事件
* 不写入按键日志
* 不保存用户输入内容
* 不做后台远程服务
* 不记录完整文本
* 只维护当前按下状态
* 最近按键历史默认只在内存中保存
* 可配置关闭最近按键历史
* 未来任何落盘历史都必须 opt-in，并在 README 和配置中显式说明

---

### 9.2 历史显示限制

默认最近历史可以只显示按键名称，而不拼接成文本。

例如：

```text
A, B, C, Space, Enter
```

而不是：

```text
abc hello world
```

这样避免变成 keylogger。

---

### 9.3 密码与安全输入

KeyGhost 不绕过 macOS 安全输入机制。

当系统或终端启用 Secure Keyboard Entry 时，Agent 可能无法捕获某些事件，这是预期行为。

README 中需要明确说明：

```text
KeyGhost 是键盘状态可视化工具，不是密码监听工具，也不会尝试绕过系统安全输入保护。
```

---

### 9.4 权限提示

首次启动 raw monitor 时，应提示用户需要 macOS Accessibility 权限。

提示文案：

```text
KeyGhost needs Accessibility permission to receive global keyboard events.
This is required for showing key states while other apps are focused.
KeyGhost does not save, upload, or persist your keystrokes.
```

---

## 10. 配置路径

推荐配置路径：

```text
~/.config/keyghost/
├── config.json
├── layouts/
│   ├── mac-ansi.json
│   └── ansi-80.json
├── themes/
│   ├── ghostty-ansi.json
│   └── compact.json
└── keymaps/
    └── default.json
```

主配置示例：

```json
{
  "layout": "ansi-80",
  "theme": "ghostty-ansi",
  "socket": "/tmp/keyghost.sock",
  "history": {
    "enabled": true,
    "maxItems": 20,
    "persist": false
  },
  "privacy": {
    "hidePrintableHistory": false,
    "disableHistoryInPasswordFields": true
  },
  "ui": {
    "showDebug": false,
    "compact": false,
    "showGhosttyStatus": true
  }
}
```

---

## 11. CLI 设计

### 11.1 基础命令

```bash
keyghost
```

默认启动：

* Go TUI，并由主进程创建 Unix socket server
* SwiftPM macOS Agent 子进程
* 使用默认布局
* 使用默认主题
* 主进程把 socket path 传给 Agent

默认 `keyghost` 只清理自己拉起的 Agent 子进程，不误杀用户手动启动的其他 Agent。

---

### 11.2 独立启动 Agent

```bash
keyghost agent start
```

---

### 11.3 只启动 TUI

```bash
keyghost tui
```

---

### 11.4 指定布局

```bash
keyghost tui --layout ansi-80
```

---

### 11.5 指定主题

```bash
keyghost tui --theme ghostty-ansi
```

---

### 11.6 调试模式

```bash
keyghost tui --debug
```

---

### 11.7 Mock events 测试入口

```bash
keyghost tui --source mock --mock-events ./fixtures/events.jsonl
```

限制：

* 只读取 JSON Lines
* 不做精确时间回放
* 不录制真实输入
* 不做复杂 DSL
* 只作为开发和测试入口，不作为正式用户功能承诺

手动注入事件：

```bash
keyghost dev emit --socket /tmp/keyghost.sock --event '{"version":1,"type":"keyDown","seq":1,"sessionId":"mock-session","source":"mock","keyCode":0,"label":"A","modifiers":{"shift":false,"control":false,"option":false,"command":false,"capsLock":false,"fn":false},"isRepeat":false,"timestampMs":1782384000123}'
```

---

### 11.8 Doctor 诊断

```bash
keyghost doctor
keyghost doctor --json
```

检查内容：

* macOS 版本
* Ghostty 环境变量
* Accessibility 权限
* Agent 可执行文件
* socket 状态和 stale socket
* 配置文件
* layout/theme schema

---

### 11.9 初始化配置

```bash
keyghost init
```

生成：

```text
~/.config/keyghost/config.json
~/.config/keyghost/layouts/
~/.config/keyghost/themes/
```

---

## 12. 开发计划

## Phase 0：技术验证

目标：验证 macOS 全局键盘监听 + TUI 显示可行。

任务：

* Swift demo 捕获 keyDown
* Swift demo 捕获 keyUp
* Swift demo 捕获 flagsChanged
* 打印 keyCode 和 modifier flags
* 验证 Accessibility 权限申请流程
* Go demo 读取 mock JSON Lines event
* Go TUI 显示一个简化键盘
* Go TUI demo 创建 Unix socket server
* Swift Agent demo 作为 client 连接 socket 并写入 JSON Lines
* Agent 每 1000ms 发送 heartbeat
* TUI 超过 3000ms 未收到 heartbeat 后进入 `disconnected`，`reason` 为 `heartbeatTimeout`

验收标准：

* Go TUI demo 能创建 Unix socket server，并把 socket path 传给 SwiftPM Agent demo
* SwiftPM Agent demo 能作为 client 连接 socket，并写入 JSON Lines
* Agent 能在 Ghostty、Chrome、VSCode 中捕获 `keyDown`、`keyUp`、`flagsChanged`
* Agent 能正确发出包含 `version`、`seq`、`sessionId`、`source:"macos-agent"`、`timestampMs` 的协议事件；其中按键事件必须包含 `keyCode`
* Agent 每 1000ms 发送 heartbeat；TUI 超过 3000ms 未收到 heartbeat 后进入 `disconnected`，`reason` 为 `heartbeatTimeout`，并清空 pressed
* Go TUI demo 能读取 mock JSONL 并点亮至少 A、B、C、Shift、Command、Space
* Accessibility 未授权时能进入 `waitingPermission`，不会崩溃或假装已连接
* socket EOF、Agent 退出、heartbeat 超时后 TUI 进入 `disconnected` 并清空 pressed
* `sessionId` 变化后 pressed 清空，`seq` 可从 1 重新开始
* `seq` 跳号、倒退只产生 warning，不 panic
* Phase 0 产物可以是 demo，但协议、socket 角色、heartbeat 和状态机规则必须与 v0.1 保持一致

---

## Phase 1：MVP

目标：完成可用的 KeyGhost v0.1。

功能范围：

* macOS 全局键盘监听
* Ghostty TUI 显示
* ANSI 80 布局
* Mac ANSI 布局
* 按键按下高亮
* 按键抬起恢复
* modifier 高亮
* 最近按键历史
* Debug panel
* profile JSON 加载
* bundled 100% 默认 profile fallback
* `keyghost profile init` 从 VIA/NuPhy JSON 生成固定 profile
* 圆角彩色 keycap 渲染
* Ghostty mode 检测
* README

不做：

* Layout Edit Mode
* Karabiner 导出
* 完整 KLE/VIA spec 导入
* 真实改键
* LaunchAgent / 后台常驻服务
* 签名 notarization
* Homebrew 分发

验收标准：

* 在任意应用输入，Ghostty TUI 能实时显示按键状态
* 左右 Shift / Control / Option / Command 可以显示
* 普通字母、数字、符号可以显示
* Space、Enter、Esc、Tab、Backspace 可以显示
* 默认 NuPhy Air60/Air75/Air96 profile 能正确初始化和渲染
* active profile 缺失、为空或目标不存在时进入 select；select 空列表提示 `keyghost profile init-defaults`
* `keyghost profile init ./docs/nuphy-air75-v2-via3.json` 创建不覆盖的 profile 目录
* keycap 边框、文字、内部背景可分别配置；keycap 之间 spacing 不上色
* 不生成按键日志文件

---

## Phase 2：布局编辑器

目标：实现 VIA-like 的布局编辑能力。

功能范围：

* TUI 中选中 keycap
* 移动 keycap
* 修改 keycap 宽度
* 修改 keycap 高度
* 修改 label
* 修改 keyCode
* 新增 keycap
* 删除 keycap
* 保存 layout JSON
* 布局备份
* 多布局切换

验收标准：

* 用户能在 TUI 中修改 80 配列布局
* 修改后保存为 JSON
* 重启后能加载修改后的布局
* 支持根据 debug keyCode 绑定键位

---

## Phase 3：导入与生态

目标：减少手写 layout JSON 成本。

功能范围：

* 导入 KLE-like JSON
* 转换为 KeyGhost layout JSON
* 支持 VIA-like definition JSON 的部分字段
* 提供 layout validate 命令
* 提供 layout preview 命令

CLI：

```bash
keyghost layout import-kle ./keyboard-layout.json
keyghost layout validate ./layouts/my-80.json
keyghost layout preview ./layouts/my-80.json
```

验收标准：

* 能从常见 KLE JSON 生成可用布局
* 能检测 layout JSON 中的重复 keyCode
* 能检测 keycap 缺少 label/keyCode 的问题

---

## Phase 4：Keymap 与 Karabiner

目标：把显示映射和真实改键生态连接起来。

功能范围：

* Keymap Edit Mode
* Layer 概念
* 显示物理键与输出键的区别
* 导出 Karabiner complex modifications JSON
* 读取 Karabiner 配置，可选

验收标准：

* 用户可以在 KeyGhost 中编辑显示层
* 用户可以导出 Karabiner JSON
* KeyGhost 不直接修改系统键盘驱动

---

## 13. UI 草图

### 13.1 默认 Monitor Mode

```text
┌────────────────────────────── KeyGhost ───────────────────────────────┐
│ Ghostty · macOS Agent Connected · Layout: ANSI 80 · Theme: Ghostty ANSI │
├────────────────────────────────────────────────────────────────────────┤
│ [esc]   [F1] [F2] [F3] [F4]    [F5] [F6] [F7] [F8]    [F9] [F10] [F11] │
│ [`] [1] [2] [3] [4] [5] [6] [7] [8] [9] [0] [-] [=] [delete]          │
│ [tab]  [q] [w] [e] [r] [t] [y] [u] [i] [o] [p] [[ ] [] ] [\]          │
│ [caps]  [a] [s] [d] [f] [g] [h] [j] [k] [l] [;] [']    [return]       │
│ [shift]   [z] [x] [c] [v] [b] [n] [m] [,] [.] [/]       [shift]       │
│ [fn] [ctrl] [opt] [cmd] [              space              ] [cmd]     │
├────────────────────────────────────────────────────────────────────────┤
│ Pressed: cmd, shift, k                                                 │
│ Last: K · keyCode: 40 · type: keyDown · modifiers: cmd,shift           │
│ History: cmd+k, enter, g, i, t, space, s, t, a, t, u, s                │
└────────────────────────────────────────────────────────────────────────┘
```

---

### 13.2 Debug Panel

```text
┌──────────────── Debug ────────────────┐
│ Event Type: keyDown                   │
│ KeyCode:    0                         │
│ Label:      A                         │
│ Modifiers:  shift                     │
│ Repeat:     false                     │
│ Timestamp:  1710000000000             │
│ Raw: {"version":1,"type":"keyDown","keyCode":0}   │
└───────────────────────────────────────┘
```

---

## 14. 关键风险

### 14.1 macOS 权限风险

问题：

* 用户必须授予 Accessibility 权限
* 权限未授予时 Agent 无法工作
* CGEventTap 在 Secure Keyboard Entry、系统保留键、Fn / Globe / media keys、部分 IME 或硬件层按键场景下可能不可见或不完整

处理：

* 启动时检测权限
* 权限未授权时进入 `waitingPermission`
* 给出清晰提示
* 提供 terminal-only fallback mode，但明确功能受限
* 不绕过 macOS 安全机制
* 事件缺失时在 TUI / README 中作为限制展示

---

### 14.2 Keycode 映射差异

问题：

* ANSI / JIS / ISO 键盘 keyCode 可能不同
* 外接键盘和 MacBook 内置键盘可能存在差异

处理：

* 提供 debug mode
* 允许用户自定义 keyCode
* 提供多布局预设
* 支持从按键事件自动绑定 keyCode
* 物理 keycap 高亮优先使用 `keyCode` 区分 left/right
* 状态栏显示聚合 modifier，Debug Panel 显示 physical `keyCode` 与 aggregate flags

---

### 14.3 隐私误解

问题：

* 全局键盘监听容易被误解为 keylogger

处理：

* README 明确说明不保存、不上传
* 默认不写日志
* 历史只保存在内存
* 历史只显示按键名或组合键，例如 `cmd+k`、`space`
* 不拼接输入文本，不重构 `hello world` 这样的内容
* 提供关闭 history 的配置
* 未来任何落盘历史都必须 opt-in
* 代码开源

---

### 14.4 Socket 与子进程生命周期风险

问题：

* 默认 socket 可能残留 stale socket
* Agent 子进程可能在 TUI 退出后残留
* 用户可能手动启动多个 Agent 或多个 TUI

处理：

* 默认 socket 只允许一个主实例管理
* socket 存在但无法连接，且无活跃 owner 时，启动流程清理 stale socket
* TUI 退出时终止自己拉起的 Agent 子进程
* 不误杀用户手动启动的其他 Agent
* socket EOF、断开、heartbeat 超时统一进入 `disconnected` 并清空 pressed

---

### 14.5 TUI 尺寸限制

问题：

* Ghostty pane 太小时，完整 80 配列显示困难

处理：

* 支持 compact mode
* 支持自动缩放
* 支持隐藏功能键区
* 支持分区显示
* 支持横向滚动，后续可选

---

### 14.6 VIA/KLE 兼容范围膨胀

问题：

* 完整兼容 VIA/QMK/KLE 会导致范围过大

处理：

* 第一版只做 KeyGhost 自有 layout JSON
* 第二阶段支持 KLE-like 导入
* VIA 仅借鉴交互，不承诺完整兼容

---

## 15. 开发里程碑

### Milestone 1：Proof of Concept

产出：

* Swift Agent demo
* Go TUI demo
* Socket event demo

预计结果：

* 能在 TUI 中点亮 A、B、C、Shift、Command

---

### Milestone 2：KeyGhost v0.1

产出：

* 可运行 CLI
* macOS 全局监听
* 80 配列显示
* Ghostty theme-aware UI
* layout JSON
* theme JSON
* README

---

### Milestone 3：Layout Editor v0.2

产出：

* TUI 布局编辑器
* 保存自定义布局
* keyCode debug 绑定
* 多布局切换

---

### Milestone 4：Import / Export v0.3

产出：

* KLE-like import
* layout validate
* Karabiner export 初版
* Keymap Edit Mode 初版

---

## 16. 推荐初始任务拆分

### Task 1：创建项目骨架

```text
初始化 Go module
创建 Swift agent 目录
创建 internal/tui
创建 internal/layout
创建 internal/theme
创建 internal/protocol
加入 README
```

---

### Task 2：实现 layout JSON 加载

```text
定义 Keycap struct
定义 Layout struct
读取 layouts/ansi-80.json
校验 keycap 字段
输出解析结果
```

---

### Task 3：实现 TUI 静态键盘渲染

```text
使用 Bubble Tea + Lip Gloss
渲染 ANSI 80 键盘
支持 Ghostty/ANSI 颜色
支持窗口 resize
```

---

### Task 4：实现 mock event 高亮

```text
读取 mock JSON Lines event
mock event 使用完整协议结构
source 固定为 mock
不做精确时间回放
更新 pressed key map
点亮对应 keycap
显示 last key
显示 history
```

---

### Task 5：实现 macOS Agent demo

```text
Swift 捕获 keyDown
Swift 捕获 keyUp
Swift 捕获 flagsChanged
打印 keyCode
打印 modifier flags
生成 sessionId
生成单调递增 seq
每 1000ms 发送 heartbeat
检测 Accessibility 权限
```

---

### Task 6：实现 Unix Socket 通信

```text
Go TUI 创建 Unix socket server
keyghost 主进程把 socket path 传给 Swift Agent
Swift Agent 作为 client 连接 socket
Agent 写 JSON Lines
TUI 读 JSON Lines
socket EOF / 断开 / heartbeat 超时后进入 disconnected
heartbeat 超时 reason 为 heartbeatTimeout
断开后清空 pressed
sessionId 变化后清空 pressed
seq 跳号 / 倒退只记录 warning，不 panic
显示 starting / waitingPermission / connected / disconnected / degraded / error
```

---

### Task 7：整合 MVP

```text
keyghost 启动 TUI
keyghost 管理自己拉起的 SwiftPM Agent 子进程
keyghost agent start 启动 Agent
keyghost tui 只启动 TUI
keyghost doctor 检查权限、socket、配置、layout/theme
完成 README 使用说明
```

---

## 17. 第一版验收清单

KeyGhost v0.1 完成标准：

* [ ] 可以在 macOS 上启动
* [ ] 可以在 Ghostty 中运行 TUI
* [ ] 可以检测是否运行在 Ghostty 中
* [ ] 可以加载 layout JSON
* [ ] 可以加载 theme JSON
* [ ] 可以显示 ANSI 80 键盘布局
* [ ] 可以全局监听普通按键
* [ ] 可以全局监听 modifier 状态
* [ ] 物理 keycap 高亮优先按 `keyCode` 映射，能区分 left/right modifier
* [ ] 可以在 Chrome 输入时实时显示按键
* [ ] 可以在 Codex CLI 输入时实时显示按键
* [ ] 可以在 Shell 输入时实时显示按键
* [ ] 可以同时显示多键按下状态
* [ ] 可以显示最近按键历史
* [ ] 可以显示 keyCode debug 信息
* [ ] TUI 状态栏能显示 `starting`、`waitingPermission`、`connected`、`disconnected`、`degraded`、`error`
* [ ] heartbeat 超时不出现独立 `stale` 状态，而是 `disconnected` + `reason: heartbeatTimeout`
* [ ] 多键同时按下、左右 modifier、repeat keyDown、缺失 keyUp 均不会长期卡键
* [ ] stale socket 能被识别和清理
* [ ] 默认 `keyghost` 退出后无残留由它启动的 Agent 子进程
* [ ] `keyghost doctor` 能发现权限、socket、配置、layout/theme 问题
* [ ] mock source 只读取 JSON Lines，不录制真实输入，不做复杂 DSL
* [ ] 默认不保存按键日志
* [ ] README 说明权限、隐私和限制

非功能验收指标：

* [ ] 本机输入到 TUI 状态更新 p95 延迟目标低于 50ms
* [ ] v0.1 可通过 debug `timestampMs` 或人工压测粗略验证延迟，不要求引入复杂 benchmark 框架
* [ ] 空闲 CPU 占用目标低于 3%
* [ ] TUI + Agent 常驻内存目标低于 100MB
* [ ] 默认启动到可见 TUI 状态目标低于 1s

---

## 18. README 需要说明的限制

README 中需要明确：

```text
KeyGhost uses macOS Accessibility permission to receive global keyboard events.

It is designed for visualizing key states in a local Ghostty TUI.
It does not upload keystrokes.
It does not persist keystroke history by default.
It does not try to bypass Secure Keyboard Entry.
It is not a keylogger.
It does not reconstruct typed text from key events.
```

还需要说明：

```text
Terminal-only mode can only detect keys sent to the terminal.
Global mode requires Accessibility permission.
Some system-reserved keys may not be visible.
Fn / Globe / media keys may have limitations depending on macOS and keyboard hardware.
```

---

## 19. 总结

KeyGhost 的核心定位：

```text
A Ghostty-native macOS global keyboard state visualizer.
```

中文定位：

```text
一个运行在 Ghostty 里的 macOS 全局键盘状态可视化 TUI。
```

技术路线：

```text
Swift macOS Agent + Go Bubble Tea TUI + JSON Layout + Ghostty ANSI Theme
```

第一版重点：

```text
全局监听
实时亮键
80 配列
Ghostty 观感
自定义 layout JSON
隐私边界清晰
```

后续增强：

```text
布局编辑器
KLE/VIA-like 导入
Keymap 编辑
Karabiner 导出
```
