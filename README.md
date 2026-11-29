# Pi / OMP Windows Installer

Windows x64 / ARM64 预览版。键盘菜单可选 Pi、OMP 或两者，也支持命令行参数用于自动化。安装默认使用当前用户的 `%LOCALAPPDATA%\PiOmpInstaller`，显式指定 `-Root` 可换目录。已有目录须由本安装器管理。

## 一行安装

打开 Windows **命令提示符（CMD）**，粘贴下面这一行并按回车。命令会自动获取安装器和所需依赖，无需预装 Node.js 或 npm，也不用手动下载或解压文件。

```bat
powershell -nop -c "irm https://pi.103322.xyz/i|iex"
```

用 **↑ / ↓** 选择产品，按 **Enter** 确认。安装目录留空即使用默认值。为每个产品选择原文或简体中文方案。安装器会对候选源下载小样本，显示实测速度和推荐结果。为每个产品手动确认下载源，按 **Space** 勾选 Pi 扩展，再核对目录、版本和下载源，选择「开始安装」。**Esc** 可退出菜单。普通终端会使用数字菜单。

交互安装成功后，可以在记事本中打开所装产品的模型配置，默认跳过。安装两款产品时可分别选择。要添加自定义模型，可以在打开的文件中填写服务商和模型信息。然后在新终端运行 `pi` 或 `omp`。一行安装命令会将启动器目录追加到当前用户的 PATH。已有同名命令时，可使用安装器输出的启动器路径。

可从 [安装页](https://pi.103322.xyz/) 复制同一条命令。引导脚本和 Windows 安装器文件均从 `pi.103322.xyz` 下载，启动前会校验固定的 SHA-256。选定产品后，安装器会访问产品及依赖的上游站点。

## 手动安装与本地构建

若当前网络无法访问 `pi.103322.xyz`，也可以在 CMD 使用 GitHub 直连命令：

```bat
powershell.exe -NoProfile -Command "$ErrorActionPreference='Stop'; $p=Join-Path ([IO.Path]::GetTempPath()) ([guid]::NewGuid().ToString('N')+'.ps1'); try { [Net.ServicePointManager]::SecurityProtocol=[Net.SecurityProtocolType]::Tls12; Invoke-WebRequest -UseBasicParsing 'https://github.com/NovaX322/pi-omp-installer/releases/download/v0.4.0/installer.ps1' -OutFile $p -TimeoutSec 60; & powershell.exe -NoProfile -ExecutionPolicy Bypass -File $p -AddToPath; exit $LASTEXITCODE } finally { Remove-Item -LiteralPath $p -ErrorAction SilentlyContinue }"
```

需要手动安装时，从安装域名下载 [便携 ZIP](https://pi.103322.xyz/downloads/v0.4.0/pi-omp-installer-v0.4.0-portable.zip) 和 [SHA256SUMS](https://pi.103322.xyz/downloads/v0.4.0/SHA256SUMS)，核对 ZIP 的 SHA-256，解压后运行 `install.cmd`。[GitHub 预发布页](https://github.com/NovaX322/pi-omp-installer/releases/tag/v0.4.0) 也提供这些文件。

在 Windows x64 上用 Go 1.24 或更新版本构建，再从 CMD 运行：

```bat
mkdir dist
go build -trimpath -o dist\pi-omp-installer-windows-amd64.exe .
install.cmd
```

ARM64 上把输出文件名改成 `pi-omp-installer-windows-arm64.exe`。若同目录下没有本地构建，`install.cmd` 会通过 `installer.ps1` 下载固定版本的 Release 产物并校验 SHA-256。直接下载失败时会尝试便携 ZIP。

```bat
install.cmd -Product both -DryRun
install.cmd -Product pi -Version 1.7.0 -Root "%LOCALAPPDATA%\PiOmpInstaller" -Yes
install.cmd -Product omp -Action status
install.cmd -Product omp -Action rollback
```

`-DryRun` 在选择 `latest` 时会查询版本元数据。指定版本时建议选一个产品，因为 Pi 和 OMP 的版本号各自独立。`-AddToPath` 将启动器目录追加到用户 PATH，新终端生效。若旧命令优先，可直接运行安装目录中的 `bin\pi.cmd` 或 `bin\omp.cmd`。

## 版本和下载

- 默认解析两个产品各自的稳定版本，并在一次安装内固定版本号。`-Version X.Y.Z` 可显式选版。
- Pi 使用官方版本清单和 npm 锁文件，缺失的完整性字段只从同版本官方清单按包名、版本及 URL 补齐。便携 Node 与所需的便携 Git Bash 均按上游 SHA-256 校验后使用。已安装于默认目录的 Git Bash 可复用。
- Pi 包可选 npm 官方源、npmmirror、华为云、腾讯云或 Yarn Registry。OMP 二进制可选 Stencil 官方源、GitHub Releases 或 GH-Proxy 第三方中转。各源依次下载同样的 2 MiB 安装文件样本，按包含首字节等待时间的实测速度推荐。安装使用用户确认的源，下载完整后按上游摘要校验。网络错误或校验失败时，可重新运行并手动选择源。Pi 的运行时和版本清单仍使用各自的上游站点。
- Pi 1.7.0 可选两个内置扩展，均默认不勾选。上下文余量显示在 Pi 状态栏，`/prompt-checklist` 显示技术提示词检查清单。扩展随当前安装版本加载。
- 每个产品分别验证版本并切换当前版本指针。`-Action rollback` 在当前版本与上一版之间切换。安装器不迁移产品数据；安装多个产品时，每个产品独立提交。失败阶段与旧版本可能继续占用磁盘空间。
- 安装器主菜单按系统 UI 语言显示中文、英语、西班牙语或日语，其他语言使用英语。部分下载日志和错误为英语。

## 产品简体中文

Pi 和 OMP 可分别选择。默认使用原文界面，翻译选项不影响下载源选择。

| 选项 | Pi（Windows x64） | OMP（Windows x64） |
| --- | --- | --- |
| 原文界面 | 最新稳定版 | 最新稳定版 |
| 安装支持汉化的最新版 | 1.6.1 | 19.2.1 |
| 在目标版本上使用旧版译文 | 1.7.0 | 19.3.0 |

确认页会显示实际版本。选择 `-Version` 或 `-Translated` 时要求翻译与目标版本精确匹配。未列入清单的版本和架构无法启用汉化。ARM64 当前提供原文。汉化覆盖部分界面，具体范围和验证结果见[汉化说明](translations/README.md)。

```bat
install.cmd -Product pi -PiLanguage adapted -PiExtensions context-meter,prompt-checklist -Yes
install.cmd -Product omp -OmpLanguage compatible -DryRun
```

## 验证范围

v0.4.0 已用实际文件验证五个 Pi 源和三个 OMP 源的测速，并通过华为云下载并按上游锁文件校验 Pi 1.7.0 的全部 122 个依赖，离线安装后版本检查通过。Windows 11 x64 实测通过 GH-Proxy 安装 OMP 19.3.0，校验完整文件后启动成功。安装后的模型配置菜单默认跳过，实测跳过时未创建文件。新建模板、路径覆盖和保护已有配置通过隔离测试。Pi 的完整安装受 Node.js 上游下载超时影响，本次验证覆盖 Pi 的选源、全部依赖校验及离线安装。

在 Windows 11 x64 与 Windows PowerShell 5.1 上通过 Go 单元测试、`go vet`、PowerShell 语法检查以及本地引导。已在带中文和空格的独立目录装好 Pi 1.6.1 / 1.7.0、OMP 19.2.1 / 19.3.0，并通过各自的 `.cmd --version` 验证重复安装及双向回退。Pi 的 npm 下载重试在真实断线后成功恢复。

v0.2.0 已在 Windows 11 x64 验证键盘菜单、无写入取消、Pi 1.7.0 镜像源安装和两个扩展、OMP 19.3.0 官方源安装，以及 OMP 的 GitHub 源断连时停止安装。ARM64 已完成交叉构建。Windows 10、干净系统、ARM64 实机和用户 PATH 持久化仍需验证。
