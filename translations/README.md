# Windows 产品简体中文预览

安装器按产品、版本和架构匹配 [catalog.json](catalog.json) 中的条目。每项记录上游文件及应用译文后的 SHA-256。安装器从你选定的源下载，在暂存目录验证并应用译文，启动 `--version` 成功后切换当前版本。校验失败时保留当前版本。

| 产品 | 架构 | 兼容版 | 旧译文适配版 | 已实测界面 |
| --- | --- | --- | --- | --- |
| Pi | Windows x64 | 1.6.1 | 1.7.0 | 模型服务商登录提示和 `/hotkeys` 命令 |
| OMP | Windows x64 | 19.2.1 | 19.3.0 | 首次设置中的「输入搜索」和「未找到服务商」 |

汉化仅覆盖部分界面。Pi 使用 [pi-zh.json](pi-zh.json) 中的 39 条固定文本映射，译文源自 [pi-zh](https://github.com/jiangnanquan/pi-zh/tree/2ef421f6cb839f8240e6b332098075ff7288cb7f)，保留 [MIT 许可](LICENSE.pi-zh)。OMP 在安装时将清单中的 9 条自编简体中文译文应用到官方 Windows x64 程序的固定数据位置。

Windows 11 x64 和 PowerShell 5.1 上，为四个版本分别执行了实际安装、版本命令及隔离终端验证。Pi 1.7.0 的上下文余量和 `/prompt-checklist` 扩展运行正常。两个产品的版本回退均已验证。使用上游二进制夹具模拟 OMP 译文散列错误，当前版本指针仍有效。Pi 1.7.0 在系统 PATH 不含 Node.js、npm 或 Git 的进程中安装成功。缺少系统 Git Bash 的测试在下载上游文件时超时。全新 Windows、Windows 10 和 ARM64 实机仍待验证。
