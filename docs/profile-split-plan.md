# KeyGhost Split Profile Plan

## 当前状态

KeyGhost 目前已经具备 Phase 0 / v0.1 的核心雏形：

- Go CLI/TUI 可以启动 mock 或 socket source。
- Go 主进程创建 Unix socket server。
- Swift Agent 作为 Unix socket client 写入 JSON Lines。
- 协议已有 `version / seq / sessionId / source / timestampMs / keyCode / modifiers`。
- TUI 有 pressed 状态机、session reset、seq warning、heartbeat timeout。
- runtime profile 默认读取 `active-profile + profiles/<folder>/`。
- runtime profile 已改为 split profile：`profile.json` 引用 `layout/bindings/colors/effects`。
- 当前没有 active profile 时进入 select 流程；select 空列表时提示执行 `profile init-defaults`。
- `keyghost profile init-defaults` 会把三套内置 preset 初始化到用户 `profiles/` 目录，`keyghost profile use` 用于切换 active profile。
- VIA JSON 导入已能读取 `layouts.keymap` 的物理位置和 `w/h`，但不推断具体按键语义。
- 当前配置模型是 profile registry。用户配置统一放到 `~/.config/keyghost/profiles/<folder>/`，`active-profile` 只保存上一次选择的 profile 文件夹名。

## 新目标

下一阶段把配置模型调整为“物理布局优先”，重点支持更多键盘配列：

- 75%、80%、65%、60%、HHKB、Alice、分体、正交、异形配列。
- 有 VIA JSON 时导入物理布局。
- 没有 VIA JSON 时，用户也可以手动修改默认 JSON 实现布局。
- 用户 profile 目录默认可初始化 NuPhy Air60 V2、NuPhy Air75 V2、NuPhy Air96 V2 三套配置。
- 初次没有 active profile 时进入 select；select 空列表时提示 `keyghost profile init-defaults`。
- 三套默认配置初始化到用户 `~/.config/keyghost/profiles/` 后就是普通用户配置，可修改、复制、删除。
- 导入不再推断具体按键功能。
- 用户手动配置显示文字、输入 keyCode、颜色和动态效果。

## 目标运行配置结构

用户侧只暴露一个 profile 集合目录：

```text
~/.config/keyghost/
├── active-profile
└── profiles/
    ├── NuPhy-Air60-V2/
    │   ├── profile.json
    │   ├── layout.json
    │   ├── bindings.json
    │   ├── colors.json
    │   └── effects.json
    ├── NuPhy-Air75-V2/
    └── NuPhy-Air96-V2/
```

规则：

- `active-profile` 只保存文件夹名，例如 `NuPhy-Air75-V2`。
- profile 文件夹名是唯一存储 ID；`profile.json.name` 只作为显示名，允许重复、允许和文件夹名不同。
- 默认三套 NuPhy profile 初始化到用户 `profiles/` 目录后，就是普通用户配置。用户可以改、复制、删除。
- 不再把 `profiles/presets/60|80|100` 作为用户概念；源码内的默认配置只用于 `profile init-defaults` 复制到用户目录。
- 普通 `keyghost` 启动加载 `active-profile` 指向的 profile。
  - `keyghost select` 扫描 `profiles/` 并显示"文件夹名 + profile.json.name"供选择。
- 选择后写入 `active-profile`，再启动该 profile。

异常规则：

- `active-profile` 缺失、为空或指向不存在的文件夹：进入 select。
- `profiles/` 不存在或为空：select 显示空列表，并提示 `keyghost profile init-defaults`。
  - active profile 损坏，例如缺少 `profile.json`、子文件缺失或 JSON 无效：普通启动报错，并提示 `keyghost select`。
  - `keyghost select` 中 invalid profile 可以显示为 invalid，选择时给出具体错误。
- 不使用 `.initialized` 标记，不自动判断首次安装还是用户删除。
- 恢复默认三套配置使用显式命令：`keyghost profile init-defaults`，默认不覆盖已有同名目录；后续可加 `--force`。

计划命令：

```bash
keyghost
keyghost select
keyghost profile list
keyghost profile use NuPhy-Air75-V2
keyghost profile init-defaults
keyghost profile validate
```

## 配置拆分

新增拆分配置模板位于：

- `profiles/templates/profile.jsonc`
- `profiles/templates/layout.jsonc`
- `profiles/templates/bindings.jsonc`
- `profiles/templates/colors.jsonc`
- `profiles/templates/effects.jsonc`

旧的单文件示例已归档到：

- `profiles/templates/monolithic/profile-v2.example.jsonc`
- `profiles/templates/monolithic/profile-v2.example.zh-CN.jsonc`

单个 profile 目录形态：

```text
~/.config/keyghost/profiles/<profile-folder>/
├── profile.json
├── layout.json
├── bindings.json
├── colors.json
└── effects.json
```

`profile.json` 作为入口文件，只记录元信息和子文件引用。

## 字段职责

### profile.json

负责 profile 元信息和子文件引用：

- `version`
- `profileId`
- `name`
- `description`
- `generator`
- `generatedAt`
- `source`
- `files`
- `mergePolicy`

### layout.json

负责物理布局：

- `matrix.rows`
- `matrix.cols`
- `layout.unit`
- `layout.coordinateSystem`
- `layout.bounds`
- `layout.keys[].id`
- `layout.keys[].matrix`
- `layout.keys[].x/y/w/h`
- `layout.keys[].source`
- `layout.keys[].enabled`
- `layout.keys[].visible`
- `layout.controls[].id`
- `layout.controls[].type`
- `layout.controls[].label`
- `layout.controls[].x/y/w/h`
- `layout.controls[].enabled`
- `layout.controls[].visible`

布局渲染要求：

- 普通 key 使用 `x/y/w/h` 描述位置和大小。
- TUI 必须支持 `h > 1` 的竖向大键，例如 numpad `+`、numpad `Enter`。
- 竖向大键仍然是一个 key id、一份颜色配置、一份输入绑定；按下高亮、主题颜色和 `keyCode` 识别都按单个 key 处理。
- 支持 `layout.controls` 作为特殊控件模型，旋钮/encoder 不伪装成普通 keycap。
- control 协议事件使用 `type:"control"`，通过 `controlId` 匹配 `layout.controls[].id`，通过 `action` 表示动作。
- encoder 第一版动作使用 `clockwise`、`counterClockwise`、`press`。
- TUI 收到 control 事件后记录最近 control 事件，并对匹配的 control 使用 pressed 颜色显示为激活状态。
- Swift/macOS Agent 对真实硬件旋钮或系统媒体事件的实际接入后续单独验证，不在当前配置模型里强行承诺。

control mock JSONL 示例：

```json
{"version":1,"type":"control","seq":20,"sessionId":"mock-session","source":"mock","controlId":"encoder0","action":"clockwise","timestampMs":1000}
```

新 VIA 导入时，key id 使用物理矩阵 ID：

```text
m{row}_{col}
```

例如：

```json
{ "id": "m0_0", "matrix": "0,0" }
```

### bindings.json

负责显示和输入监听：

- `bindings[keyId].defaultId`
- `bindings[keyId].label`
- `bindings[keyId].interactive`
- `bindings[keyId].input.type`
- `bindings[keyId].input.platform`
- `bindings[keyId].input.backend`
- `bindings[keyId].input.keyCode`
- `bindings[keyId].input.code`

VIA 初次导入默认：

```json
{
  "label": "",
  "interactive": false,
  "input": {
    "type": "none",
    "platform": "macos",
    "backend": "cg-event",
    "keyCode": null,
    "code": ""
  }
}
```

### colors.json

负责静态颜色：

- `keyGroups[keyId]`
- `colors.defaults`
- `colors.groups`
- `colors.keys`

颜色优先级固定：

```text
colors.keys[key.id] > colors.groups[keyGroups[key.id]] > colors.defaults
```

### effects.json

负责类似键盘 RGB 的动态效果配置：

- `effects.enabled`
- `effects.active`
- `effects.priority`
- `effects.presets.static`
- `effects.presets.breathing`
- `effects.presets.wave`
- `effects.presets.rainbow`
- `effects.presets.reactive`

第一版实现 `static + pressed 高亮`、`reactive`、`breathing`、`wave`、`rainbow`。其中 reactive 覆盖按下颜色；breathing/wave/rainbow 基于帧时间渲染颜色。

### 主题模型

当前 `colors.json` 和 `effects.json` 都在每个 profile 目录下，因此三套默认 profile 各自带一份默认颜色和动效配置。主题模型把“键盘默认配置”和“可切换主题”分开：

- profile 内的 `colors.json` 保留为该键盘配置的默认静态颜色。
- profile 内的 `effects.json` 保留为该键盘配置的默认动态效果。
- 独立静态主题目录：

```text
~/.config/keyghost/themes/static/
├── default.json
├── dark.json
├── nuphy-gray.json
└── import-neutral.json
```

- 独立动态主题目录：

```text
~/.config/keyghost/themes/dynamic/
├── default.json
├── static.json
├── reactive.json
├── breathing.json
├── wave.json
└── rainbow.json
```

- 主题选择分成三类：
  - `default`：使用当前 profile 自带的 `colors.json` / `effects.json`。
  - static theme：从静态主题目录读取，并应用到当前 profile 的颜色。
  - dynamic theme：从动态主题目录读取，并应用到当前 profile 的动效。
- 主题 JSON 必须包含 `name` 和 `type`。
- 主题 `name` 必须和 JSON 文件名一致，例如 `dark.json` 中必须是 `"name": "dark"`。
- 主题 `type` 必须和目录一致：`themes/static/*.json` 使用 `"type": "static"`，`themes/dynamic/*.json` 使用 `"type": "dynamic"`。
- 不符合 `name/type` 校验的主题文件不会进入可选列表，强行加载也必须报错。
- 主题选择记录在当前 profile 的 `profile.json`，不会覆盖 profile 自带的 `colors.json` / `effects.json`。
- 交互类似 profile select：

```bash
keyghost profile theme select
```

选择流程分两级：

```text
Theme: default / static / dynamic
Static theme: dark / ...
Dynamic theme: wave / rainbow / ...
```

- `default` 直接回到当前 profile 自带主题。
- `static` 进入静态主题列表。
- `dynamic` 进入动态主题列表。
- 主题列表支持翻页，避免主题较多时一次铺满终端。
- 不保留额外 `theme list/use/show/create` 用户命令；复制、创建、查看主题文件由用户直接在文件夹中操作。

- 第一版不需要复杂主题市场或在线下载，只读取本地主题文件夹。
- 主题文件不应该修改键盘布局、按键绑定或 keyCode，只影响颜色和动效。

## 行为规则

- `enabled=false`：整体禁用。程序忽略该 key，不显示，不响应。
- `visible=false`：保留配置，但 TUI 不显示。
- `interactive=false`：TUI 显示，但不响应输入事件高亮。
- `input.type="none"`：默认不参与监听，通常 `interactive=false`。
- `input.type="system"`：按 `platform/backend/keyCode` 参与事件匹配。
- `input.type="custom"`：保留给 Fn、MO(1) 等系统可能监听不到的虚拟键。

## 旧配置策略

当前项目尚未对外发布，不需要保持旧单文件 profile 兼容。

- 运行配置使用 split profile registry。
- `keyghost profile init <via.json>` 生成 split profile。
- 使用 `keyghost profile init-defaults` 初始化三套用户 profile，使用 `keyghost profile use <folder>` 切换 active。

## 实施计划

### Phase A: 配置模型

- 新增 split profile 数据结构。
- 增加 split profile loader：读取 `profile.json` 后加载 `files.layout/bindings/colors/effects`。
- 增加 defaults：缺失 `interactive/input/platform/backend` 时自动补默认值。
- 增加测试覆盖新拆分文件、字段缺省、颜色优先级。

### Phase B: VIA 导入生成

- 修改 `keyghost profile init <via.json>` 输出拆分配置文件。
- VIA 导入只生成物理布局：`matrix / x / y / w / h / id / source`。
- 不再生成具体按键语义 label。
- 不再生成 macOS keyCode。
- `bindings.json` 为每个 key 生成空 label 和 `input.type="none"`。
- `colors.json` 生成默认配色和基础 keyGroups。
- `effects.json` 生成 disabled static 配置。
- 覆盖前分别备份现有 profile/layout/bindings/colors/effects。

### Phase C: TUI 使用新模型

- 渲染时使用 layout keys + bindings label + colors。
- `enabled=false` 不渲染不响应。
- `visible=false` 不渲染。
- `interactive=false` 不响应高亮。
- `input.keyCode=null` 不参与匹配。
- 不保留旧 profile 渲染兼容。

### Phase D: 配置体验

- README 更新为拆分配置说明。
- `keyghost doctor` 检查拆分文件是否存在、JSON 是否有效、matrix 是否越界/重复。
- 增加 `doctor --json` 的 split profile 字段。
- 增加 mock source 使用 split profile 的测试。

### Phase F: Profile Registry / Select

- 已实现用户配置根目录：`~/.config/keyghost/`。
- 已实现 profile 集合目录：`~/.config/keyghost/profiles/`。
- 已实现 `active-profile` 文件，只保存上一次选择的 profile 文件夹名。
- 已实现首次或空配置时进入 select；select 空列表时提示 `keyghost profile init-defaults`。
- 已实现 `keyghost select`，列出文件夹名和 `profile.json.name`，支持数字和文件夹名选择。
- 已实现 `keyghost profile list`。
- 已实现 `keyghost profile use <folder>`。
- 已实现 `keyghost profile init-defaults`，把三套 NuPhy 默认 profile 写入用户 `profiles/`，默认不覆盖已有同名目录。
- 已实现 `keyghost profile validate [--profile path|--name folder]`。
- 已实现 `keyghost profile init <via.json>` 生成到 `profiles/<derived-folder>/`，重复导入使用递增后缀。
- 已保留 `--profile` 和 `KEYGHOST_PROFILE` 作为开发/测试覆盖路径。

### Phase E: 效果

- 已实现 `static`、`reactive`、`breathing`、`wave`、`rainbow`。
- `reactive` 用于按键触发颜色覆盖。
- `breathing`、`wave`、`rainbow` 基于帧时间渲染 TUI 背景色。
- 未知 active effect 保持 validate warning，不导致 TUI panic。

## 暂不做

- 不读取 QMK keymap。
- 不读取 VIA dynamic keymap。
- 不做真实改键。
- 不做固件通信。
- 不做 TUI 内配置编辑。
- 不实现复杂动画编辑器或厂商 RGB 灯效导入。

## 风险点

- 拆分文件会提升灵活性，但也会引入引用路径和 merge 复杂度。
- 用户手动改 layout 后，bindings/colors 里可能残留不存在的 key id，需要 doctor 检查。
- Alice/分体/异形配列依赖 `x/y/w/h` 渲染稳定性，需要避免浮点分行问题。
- 旧单文件 profile 不再作为 runtime 目标，避免两套模型长期分叉。

## 待处理记录

- 三套默认 NuPhy profile 已改为源码内 preset，并由 `profile init-defaults` 复制到用户配置目录。
- 安装/分发前的默认配置恢复流程已通过 `profile init-defaults` 和 `init-defaults --force` 保留为显式命令，不自动覆盖用户配置。
- 2026-07-01 已跑完整自动验收入口 `make v01-acceptance`：通过 `go test ./...`、Swift Agent/Go CLI 构建、临时 HOME profile flow、三套 NuPhy profile validate、real Agent socket smoke、synthetic input smoke、doctor acceptance report。
- v0.1 手工验收仍由 `doctor --manual-checklist` 输出；真实硬件旋钮/厂商特殊事件接入不作为当前 v0.1 完成条件。

## 当前 TODO

- [x] 改善 profile validate / doctor warning 规则：显示但不响应的 Fn、MO、截图、灯效等按键不再 warning；只对 interactive 缺 keyCode、重复 keyCode、不可见/禁用但 interactive 等配置风险提示。
- [x] 完善大键模型：TUI 支持 `h > 1` 的竖向大键，numpad `+` / `Enter` 作为一个 key id、一份颜色和一份输入绑定处理。
- [x] 完善特殊控件模型：已增加 `layout.controls`，旋钮/encoder 可作为独立 control 显示，不伪装成普通 keycap。
- [x] 完善特殊控件协议/TUI 事件模型：已支持 `type:"control"`、`controlId`、`action`，encoder 动作使用 `clockwise`、`counterClockwise`、`press`，TUI 可显示最近 control 事件并高亮对应 control。
- [x] 后续验证记录：真实 macOS 硬件旋钮、媒体键或厂商特殊事件能否被 CGEventTap 捕获，已移入 `docs/v0.1-follow-up.md`，不作为当前 v0.1 完成条件。
- [x] 配置编辑辅助继续补：`profile show`、`profile unbind`、`profile group`、`profile color`。
- [x] 增加动效：已支持 reactive、breathing、wave、rainbow 的基础 TUI 渲染。
- [x] 主题模型：保留 profile 自带默认 `colors.json` / `effects.json`，新增独立 static/dynamic theme 文件夹，并提供类似 select 的主题选择流程。
- [x] 收尾文档：README 已精简为普通用户启动、主题和帮助入口；后续功能记录到 `docs/v0.1-follow-up.md`。
- [x] 收尾验收：`make v01-acceptance` 已通过；普通启动路径、profile select/use、真实 Agent socket smoke、synthetic input smoke、三套 profile validate 和 doctor acceptance report 已验证。
