# KeyGhost

KeyGhost 是一个 macOS 终端键盘状态显示工具。它会在 TUI 中显示当前按下的键、修饰键和键盘布局，适合放在 Ghostty 这类终端里作为键盘可视化面板。

v0.1 默认不记录按键日志、不上传事件、不还原输入文本。

## 启动

构建：

```bash
make build
```

首次初始化配置：

```bash
./bin/keyghost init
```

选择键盘配置：

```bash
./bin/keyghost select
```

启动：

```bash
./bin/keyghost
```

第一次启动如果没有全局按键权限，KeyGhost 会进入 `waitingPermission`，并尝试打开 macOS Accessibility 设置页。然后给当前终端或 `keyghost-agent` 授权，再重新启动。

## 主题

选择主题：

```bash
./bin/keyghost theme select
```

主题分三类：

- `default`：使用当前键盘配置自带的颜色和动效。
- `static`：选择静态颜色主题。
- `dynamic`：选择动态主题，例如 breathing、wave、rainbow。

主题文件目录：

```text
~/.config/keyghost/themes/static/
~/.config/keyghost/themes/dynamic/
```

## 帮助

查看全部命令：

```bash
./bin/keyghost -help
```

也可以用：

```bash
./bin/keyghost help
./bin/keyghost --help
```

## 配置

用户配置目录：

```text
~/.config/keyghost/
├── active-profile
├── profiles/
└── themes/
```

当前键盘配置在：

```text
~/.config/keyghost/profiles/<profile-folder>/
├── profile.json
├── layout.json
├── bindings.json
├── colors.json
└── effects.json
```

修改 JSON 后，重新启动 `./bin/keyghost` 即可生效。
