# KeyGhost

macOS 终端键盘状态可视化工具。在 TUI 中实时显示当前按下的键、修饰键和键盘布局，适合放在 Ghostty 分屏中作为键盘监控面板。

v0.1 不记录按键日志、不上传事件、不还原输入文本。

## 预览

![NuPhy Air60 V2](keyghost.png)

## 快速开始

```bash
make build         # 构建 Go TUI + Swift Agent
make install       # 安装到 /usr/local/bin，全局可用
keyghost init      # 首次初始化配置
keyghost           # 启动
keyghost select    # 选择配列
```

首次启动若没有全局按键权限，会进入 `waitingPermission` 并自动打开 macOS 辅助功能设置页。给当前终端或 `keyghost-agent` 授权后重新启动即可。

```bash
keyghost -help # 查看全部命令
```
