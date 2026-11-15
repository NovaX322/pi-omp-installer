# Pi / OMP Windows Installer

一个全新的 Windows 安装器 MVP，用单个 `.cmd` 入口提供 Pi 或 OMP 的 CLI 选择，并调用对应的官方 PowerShell 安装器。

## 使用

在 `cmd.exe` 或资源管理器中运行：

```bat
install.cmd
```

也可以直接指定产品并执行无交互演练：

```bat
install.cmd -Product pi -DryRun
install.cmd -Product omp -DryRun
```

正式安装前会显示产品、版本通道、下载源、系统架构和 PowerShell 版本，并要求确认。`-Yes` 可用于自动确认，但仅适合受控环境。

## 当前范围

- Windows 10/11，AMD64 或 ARM64。
- Windows PowerShell 5.1 或 PowerShell 7+。
- 普通用户权限优先；安装器不主动请求管理员权限。
- 需要访问 `https://pi.dev/install.ps1` 和 `https://omp.sh/install.ps1`。
- 当前只允许 stable 正式版和官方源。
- Pi/OMP 的运行时、Node/Bun、Git Bash、PATH 以及具体安装目录由各自官方安装器负责。
- 当前没有修改镜像源、版本解析、卸载和自定义安装目录。

## 安全边界

安装器会下载并执行官方 PowerShell 脚本。首次正式执行前应审阅对应脚本内容，并确认下载域名、发布流程和校验策略符合预期。MVP 不会把任意用户输入拼接进下载 URL，也不会自动修改系统级执行策略。

## 验证记录

已完成静态检查目标：

1. `cmd.exe` 能启动 PowerShell 入口。
2. PowerShell 脚本包含 Windows、架构、PowerShell 版本和官方源连通性检查。
3. `-DryRun` 不执行官方安装器，仅输出将执行的动作。
4. 默认 CLI 在执行前展示摘要并要求确认。

尚需在 Execute 环境中验证：

- Windows 10 22H2 AMD64 干净虚拟机。
- Windows 11 AMD64 干净虚拟机。
- Windows 11 ARM64 或 ARM64 模拟环境。
- PowerShell 5.1 与 PowerShell 7+。
- 官方源不可达、代理拦截、拒绝权限、用户 PATH 尚未刷新等失败路径。
- Pi 与 OMP 正式安装后的 `pi --version` / `omp --version`。

## 后续 TUI 评估

CLI 已先于 TUI，因为它更容易在 `cmd.exe`、重定向输出和干净环境中诊断。TUI 可以在后续增加，但必须保留非交互 CLI 和 `-DryRun`，并测试 Windows Terminal、传统控制台、输出重定向和 Ctrl+C 行为。
