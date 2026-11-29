# Pi / OMP Windows Installer

Windows x64 / ARM64 预览版。数字菜单可选 Pi、OMP 或两者，也支持命令行参数用于自动化。安装默认使用当前用户的 `%LOCALAPPDATA%\PiOmpInstaller`，显式指定 `-Root` 可换目录。已有目录须由本安装器管理。

## 一行安装

打开 Windows **命令提示符（CMD）**，粘贴下面这一行并按回车。命令会自动获取安装器和所需依赖，无需预装 Node.js 或 npm，也不用手动下载或解压文件。

```bat
powershell -nop -c "irm https://pi.103322.xyz/i|iex"
```

在终端选 **1（Pi）**、**2（OMP）** 或 **3（两者）**，按回车采用默认目录，再输入 `y` 确认安装。安装完成后，打开新的终端运行 `pi` 或 `omp`。命令将启动器目录追加到当前用户的 PATH。已有同名命令时，可使用安装器输出的启动器路径。

可从 [安装页](https://pi.103322.xyz/) 复制同一条命令。引导脚本和 Windows 安装器文件均从 `pi.103322.xyz` 下载，启动前会校验固定的 SHA-256。选定产品后，安装器会访问产品及依赖的上游站点。

## 手动安装与本地构建

若当前网络无法访问 `pi.103322.xyz`，也可以在 CMD 使用 GitHub 直连命令：

```bat
powershell.exe -NoProfile -Command "$ErrorActionPreference='Stop'; $p=Join-Path ([IO.Path]::GetTempPath()) ([guid]::NewGuid().ToString('N')+'.ps1'); try { [Net.ServicePointManager]::SecurityProtocol=[Net.SecurityProtocolType]::Tls12; Invoke-WebRequest -UseBasicParsing 'https://github.com/NovaX322/pi-omp-installer/releases/download/v0.1.0/installer.ps1' -OutFile $p -TimeoutSec 60; & powershell.exe -NoProfile -ExecutionPolicy Bypass -File $p -AddToPath; exit $LASTEXITCODE } finally { Remove-Item -LiteralPath $p -ErrorAction SilentlyContinue }"
```

需要手动安装时，从安装域名下载 [便携 ZIP](https://pi.103322.xyz/downloads/v0.1.0/pi-omp-installer-v0.1.0-portable.zip) 和 [SHA256SUMS](https://pi.103322.xyz/downloads/v0.1.0/SHA256SUMS)，核对 ZIP 的 SHA-256，解压后运行 `install.cmd`。[GitHub 预发布页](https://github.com/NovaX322/pi-omp-installer/releases/tag/v0.1.0) 也提供这些文件。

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
- OMP 使用官方独立二进制。主源下载失败或 SHA-256 不符时尝试同版本 GitHub 资产，并使用同一 SHA-256 校验。
- 每个产品分别验证版本并切换当前版本指针。`-Action rollback` 在当前版本与上一版之间切换。安装器不迁移产品数据；安装多个产品时，每个产品独立提交。失败阶段与旧版本可能继续占用磁盘空间。
- 安装器标题按系统 UI 语言尝试中文、英语、西班牙语和日语，其他语言使用英语。其余提示部分使用英语及中英双语。产品翻译包和插件未随本版提供；显式请求 `-Translated` 会得到清晰错误。

## 验证范围

在 Windows 11 x64 与 Windows PowerShell 5.1 上通过 Go 单元测试、`go vet`、PowerShell 语法检查以及本地引导。已在带中文和空格的独立目录装好 Pi 1.6.1 / 1.7.0、OMP 19.2.1 / 19.3.0，并通过各自的 `.cmd --version` 验证重复安装及双向回退。Pi 的 npm 下载重试在真实断线后成功恢复。

Windows 10、干净系统、ARM64 实机、无 Git Bash 的便携依赖路径、用户 PATH 持久化和交互式产品会话仍需验证。当前为预览版。
