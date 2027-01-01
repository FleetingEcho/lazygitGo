# Privacy Policy

Last updated: January 1, 2027 · [简体中文](#隐私政策)

This policy covers the lazygitGo desktop app for Windows, macOS and Linux, published by [FleetingEcho](https://github.com/FleetingEcho) at [github.com/FleetingEcho/lazygitGo](https://github.com/FleetingEcho/lazygitGo).

## In short

- **We collect nothing.** lazygitGo has no analytics, no telemetry, no advertising and no account with us. We run no server that receives your data.
- **Your data stays on your computer**, apart from what the app sends to the services described below. Most of these are services you choose, such as your Git host.
- **Passwords and tokens are kept in your system's credential store**, never in the settings file.

## What is stored on your computer

- **Settings and history:** preferences, the repositories you opened, connection details of SSH and Git hosts, and recently used commands.
- **Credentials you enter in the app:** access tokens, SSH passwords, key passphrases and AI service keys. They go to the Windows Credential Manager, the macOS Keychain or the Secret Service on Linux. If that store is unavailable, they are kept in memory until the app closes. Git, SSH, GitHub CLI and GitLab CLI manage their own credentials.
- **Copies that protect your work:** unsaved edits, earlier versions of files you edited, and recovery records. Recovery records of Git operations are inside the repository's `.git` folder. These copies can contain your code.
- **Caches:** search indexes, author names and email addresses from commits, author pictures, and images pasted into a terminal.
- **AI chats and notes for coding agents**, if you use them. They are not encrypted.
- **Terminal text**, only if you turn on **Restore the text of terminals**. It includes any secret shown on screen.
- **Crash and error logs.** The app never uploads them.

## What is sent over the network

Any service the app connects to sees your IP address and the usual details of a web request, as with any internet connection.

**Automatically, while the app runs**

| What for | Where to | What is sent |
| --- | --- | --- |
| Checking for and downloading updates | GitHub | A request for the latest release, with no personal data added |
| Updating the rules that recognize coding agents in a terminal, about once a day | GitHub | A request for one public file |
| Author pictures | GitHub, or the GitLab-compatible server of the repository's remote, and the picture host it names, such as Gravatar | The commit author's email address. For GitHub also the repository's name, or a commit ID where there is no email address |
| Background fetch (can be turned off) | The remotes of the open repository | What Git sends for a fetch, with your credentials for that remote |
| Notifications about reviews and checks (can be turned off) | Git hosts you are signed in to | Requests for your pull requests, with your credentials for that host |

**When you use a feature**

- **Git, pull requests and issues:** your commits, comments and other content go to the Git host you work with.
- **SSH hosts, containers and WSL:** the app connects to the machines you choose, and runs commands and transfers files there.
- **Documents and comments with pictures or videos:** media on the web is loaded from the address in the document.
- **Language servers:** version lists and downloads come from their publishers and package registries, such as GitHub, npm, PyPI and HashiCorp. A language server is a separate program and may connect to the internet itself.
- **AI chat:** it is off until you add a service. Your questions, what the app shows as attached to them, and the code and repository details the model looks up go directly to the service you chose. The app tries to remove passwords and tokens from what it attaches and looks up, but this cannot catch everything, and the text you type is sent as it is.
- **Coding agents:** if you connect an agent, it can read repository data through the app, and may send it to its own provider.
- **Problem reports:** the app opens a GitHub page with a draft that you can review first. Nothing is posted until you submit it there. Issues on GitHub are public.

These services handle the data under their own privacy policies. We do not receive it, sell it or share it. The exception is what you post publicly to our GitHub repository, such as an issue, which we can read like anyone else.

## Your choices

- Turn off **Background fetch** and **Show system notifications** in **Settings**. There is currently no setting to turn off update checks, agent rule updates or author pictures.
- Delete AI chats in the app, or remove a saved server, SSH profile or AI service to delete its stored credential.
- Clear caches, logs and the Safety Journal's records in **Settings → Storage & cache**.
- Uninstalling does not delete your data. To remove the rest, delete the folders below, the `lazygitgo` folder inside a repository's `.git` folder, the Git references under `refs/lazygitgo/` in that repository, and any lazygitGo entries in your system's credential store.

| System | Data and settings | Cache | Logs |
| --- | --- | --- | --- |
| Windows | `%AppData%\lazygitGo` | `%LocalAppData%\lazygitGo` | `%AppData%\lazygitGo\logs` |
| macOS | `~/Library/Application Support/lazygitGo` | `~/Library/Caches/lazygitGo` | `~/Library/Logs/lazygitGo` |
| Linux | `~/.config/lazygitGo` | `~/.cache/lazygitGo` | `~/.config/lazygitGo/logs` |

## Changes and contact

Changes to this policy are published on this page, and its [history](https://github.com/FleetingEcho/lazygitGo/commits/main/PRIVACY.md) is public. For questions, please [open an issue](https://github.com/FleetingEcho/lazygitGo/issues), and leave out anything private, as issues are public.

---

# 隐私政策

最后更新：2027 年 1 月 1 日 · [English](#privacy-policy)

本政策适用于 Windows、macOS 和 Linux 上的 lazygitGo 桌面应用，由 [FleetingEcho](https://github.com/FleetingEcho) 在 [github.com/FleetingEcho/lazygitGo](https://github.com/FleetingEcho/lazygitGo) 发布。

## 概要

- **我们不收集任何数据。** lazygitGo 不含统计、遥测或广告，也无需向我们注册账号。我们没有接收用户数据的服务器。
- **数据保存在您的电脑上**，仅在下文所述情形中发送给相应服务，其中大多由您自行选择，例如您的 Git 托管平台。
- **密码和令牌保存在系统的凭据存储中**，不会写入设置文件。

## 保存在您电脑上的数据

- **设置与历史记录：** 偏好设置、打开过的仓库、SSH 主机和 Git 服务器的连接信息，以及最近使用的命令。
- **您在应用中填写的凭据：** 访问令牌、SSH 密码、密钥口令和 AI 服务密钥，保存在 Windows 凭据管理器、macOS 钥匙串或 Linux 的 Secret Service 中。如果系统凭据存储不可用，则仅保留在内存中，直至应用关闭。Git、SSH、GitHub CLI 和 GitLab CLI 各自管理自己的凭据。
- **用于保护工作成果的副本：** 未保存的编辑内容、编辑过的文件的历史版本，以及恢复记录。其中 Git 操作的恢复记录位于仓库的 `.git` 文件夹内。这些副本可能包含您的代码。
- **缓存：** 搜索索引、提交记录中的作者姓名和邮箱、作者头像，以及粘贴到终端的图片。
- **AI 对话和给编程 Agent 的批注**（如果您使用这些功能），未加密。
- **终端文字：** 仅在您开启“恢复终端里的文字”后保存，屏幕上显示的密码等敏感内容也会包含在内。
- **崩溃与错误日志：** 应用绝不会上传。

## 通过网络发送的数据

与任何网络连接一样，应用所连接的服务会获知您的 IP 地址和网络请求的常规信息。

**应用运行时自动进行**

| 用途 | 发送至 | 发送内容 |
| --- | --- | --- |
| 检查和下载更新 | GitHub | 查询最新版本的请求，不附加个人数据 |
| 更新用于识别终端中编程 Agent 的规则，约每天一次 | GitHub | 读取一个公开文件的请求 |
| 显示作者头像 | GitHub，或仓库远程地址所在的 GitLab 兼容服务器，以及其指定的图片服务（如 Gravatar） | 提交作者的邮箱。对 GitHub 还包括仓库名称；没有邮箱时发送提交编号 |
| 后台抓取（可关闭） | 当前打开仓库的远程地址 | Git 抓取操作所需的数据，以及您在该远程的凭据 |
| 评审与检查结果通知（可关闭） | 您已登录的 Git 托管平台 | 查询您的拉取请求，以及您在该平台的凭据 |

**使用相应功能时进行**

- **Git、拉取请求和 Issue：** 您的提交、评论等内容会发送到您所使用的 Git 托管平台。
- **SSH 主机、容器和 WSL：** 应用会连接您选择的机器，并在其中执行命令、传输文件。
- **含图片或视频的文档和评论：** 网络媒体会从文档中给出的地址加载。
- **语言服务器：** 版本列表和安装文件来自其发布者和软件包仓库，例如 GitHub、npm、PyPI 和 HashiCorp。语言服务器是独立程序，可能会自行联网。
- **AI 对话：** 在您添加服务之前不会启用。您的提问、界面上标明随提问附带的内容，以及模型查阅的代码和仓库信息，会直接发送给您选择的服务。应用会尽量去除附带和查阅内容中的密码与令牌，但无法保证全部识别；您输入的文字会原样发送。
- **编程 Agent：** 连接 Agent 后，它可以通过应用读取仓库数据，并可能将其发送给自己的服务商。
- **问题反馈：** 应用会先让您检查草稿，再打开 GitHub 页面。在您于该页面提交之前，不会发布任何内容。GitHub 上的 Issue 是公开的。

上述服务依照各自的隐私政策处理数据。我们不会接收、出售或分享这些数据。唯一的例外是您在我们的 GitHub 仓库中公开发布的内容（例如 Issue），我们与其他人一样可以看到。

## 您的选择

- 可在**设置**中关闭**后台抓取**和**显示系统通知**。目前没有关闭更新检查、Agent 规则更新和作者头像的设置。
- 可在应用中删除 AI 对话；移除已保存的服务器、SSH 配置或 AI 服务时，其凭据会一并删除。
- 可在**设置 → 存储与缓存**中清除缓存、日志和安全日志记录。
- 卸载应用不会删除您的数据。如需彻底清除，请删除下列文件夹、各仓库 `.git` 文件夹内的 `lazygitgo` 文件夹和 `refs/lazygitgo/` 下的 Git 引用，以及系统凭据存储中与 lazygitGo 相关的条目。

| 系统 | 数据与设置 | 缓存 | 日志 |
| --- | --- | --- | --- |
| Windows | `%AppData%\lazygitGo` | `%LocalAppData%\lazygitGo` | `%AppData%\lazygitGo\logs` |
| macOS | `~/Library/Application Support/lazygitGo` | `~/Library/Caches/lazygitGo` | `~/Library/Logs/lazygitGo` |
| Linux | `~/.config/lazygitGo` | `~/.cache/lazygitGo` | `~/.config/lazygitGo/logs` |

## 变更与联系方式

本政策如有变更，将在本页面公布，[修改历史](https://github.com/FleetingEcho/lazygitGo/commits/main/PRIVACY.md)公开可查。如有疑问，欢迎[提交 Issue](https://github.com/FleetingEcho/lazygitGo/issues)。Issue 是公开的，请勿填写私密信息。
