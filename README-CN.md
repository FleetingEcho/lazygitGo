<p align="center">
  <img src="docs/icon.png" width="96" alt="lazygitGo 图标">
</p>

<h1 align="center">lazygitGo</h1>

<p align="center">
  <strong>原生桌面 Git 客户端：Lazygit 的引擎、可视化的提交历史，以及内置代码编辑器。</strong>
</p>

<p align="center">
  <a href="https://github.com/FleetingEcho/lazygitGo/releases"><img alt="Release" src="https://img.shields.io/github/v/release/FleetingEcho/lazygitGo?display_name=tag&color=2f81f7"></a>
  <a href="LICENSE"><img alt="License: MIT" src="https://img.shields.io/badge/license-MIT-3fb950"></a>
  <img alt="Platforms" src="https://img.shields.io/badge/platform-macOS%20%7C%20Windows%20%7C%20Linux-8957e5">
  <img alt="Go" src="https://img.shields.io/badge/built%20with-Go-00add8">
</p>

<p align="center">
  <a href="https://github.com/FleetingEcho/lazygitGo/releases"><b>下载</b></a> ·
  <a href="#安装">安装</a> ·
  <a href="#你可以做什么">功能</a> ·
  <a href="#键盘优先">快捷键</a> ·
  <a href="docs/guide.md">指南（英文）</a> ·
  <a href="README.md">English</a>
</p>

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/graph.png">
    <source media="(prefers-color-scheme: light)" srcset="docs/screenshots/graph.png">
    <img src="docs/screenshots/graph.png" alt="lazygitGo graph">
  </picture>
</p>

## 为什么选择 lazygitGo？

[Lazygit](https://github.com/jesseduffield/lazygit) 之所以快，是因为手不用离开键盘；
而当你需要*看清*一段历史、一处冲突或一份差异时，图形界面更直观。
lazygitGo 两者兼顾：沿用 Lazygit 的 Git 命令层，放进原生窗口，并在真正需要的地方提供可视化工具。

|  |  |
| --- | --- |
| 🎯 **精确提交** | 跨多个差异块，按行暂存、取消暂存、丢弃或储藏，其余修改保持不动。 |
| 🌳 **直观历史** | 沿着提交图和文件历史追踪变化，批量拣选、压缩、修正、丢弃和重排提交。 |
| 🧩 **更安全的冲突处理** | 在差异旁用 Keep HEAD、Take Incoming 或 Both 逐块解决，对照 Base、Current 和 Incoming，编辑结果，暂存前还能撤销或重置。 |
| 🔀 **在应用内评审 PR** | 列出和筛选拉取请求与合并请求，在应用内查看讨论、差异和检查。 |
| 🏢 **你自己的 Git 服务器** | 支持 GitHub、GitLab、Bitbucket 和 Gitea / Forgejo，包括 GitHub Enterprise、自建 GitLab、Bitbucket Data Center 和 Codeberg。一个表单管理服务器、项目、议题链接和网页地址，**测试连接**可检查结果。 |
| 🛟 **内置恢复能力** | 引用日志、持久的安全日志和单文件冲突恢复。有风险的操作会先说明后果并请求确认。 |
| 💻 **一个工作区** | 代码编辑器、搜索、终端和 SSH 工作区，与仓库标签页并排使用。 |
| 🌏 **你的语言** | 整个界面已翻译成六种语言：English、简体中文、繁體中文、日本語、Español 和 Français，可随时在 **设置 → 外观** 中切换。 |

## 性能

打开并浏览超大历史的耗时。测试对象是 Linux kernel 仓库（1,509,958 个提交、97,399 个文件、`.git` 6.7 GB），任何人都可以克隆并复现。数字是热缓存下 5 次的中位数。

| 步骤 | 耗时 |
| --- | ---: |
| 打开仓库 | 4 ms |
| 提交列表首屏（History） | 30 ms |
| 滚动加载下一页 | 36 ms |
| 深度 5,000 处的一页 | 90 ms |
| 按提交信息搜索 | 35 ms |
| 最新提交的信息、文件列表和 diff | 45 ms |
| 打开 Graph（父提交都排在子提交之后） | 2.1 s |

测试版本：lazygitGo v1.39.1 加提交 `e9f4c7fd`，Git 2.43.0，20 核、30 GB 内存的 Linux 机器，已执行 `git commit-graph write --reachable`。没有 commit-graph 文件时，Graph 首屏约 9 s。[测量方法与复现步骤](docs/performance.md#opening-a-very-large-repository)（英文）。

## 安装

1. 安装 [Git](https://git-scm.com/)。
2. 从 [发布页](https://github.com/FleetingEcho/lazygitGo/releases)下载适合你系统的安装包。

| 系统 | 安装包 |
| --- | --- |
| macOS（Apple 芯片、Intel） | `.dmg`，Apple 芯片选 `-arm64`，Intel 选 `-amd64`。不带后缀的 `.dmg` 两种芯片都能用，体积约大一倍 |
| Windows（AMD64、ARM64） | 安装程序 |
| Linux（AMD64、ARM64） | `.deb` 或压缩包。Debian：`sudo apt install ./lazygitgo_*.deb` |

**macOS 首次打开。** 应用目前还没有经过 Apple 公证，所以 macOS 可能提示无法验证开发者，或提示“已损坏，请移到废纸篓”。应用并没有损坏。把它拖进“应用程序”后，可以到 **系统设置 → 隐私与安全性** 点击 **仍要打开**，或在终端执行一次：

```bash
xattr -cr /Applications/lazygitGo.app
```

只有下载的 `.dmg` 需要这样做。

**或者自己编译。** 克隆仓库后用 Go 编译即可；在自己机器上编译出来的应用不是下载来的，macOS 不会弹出上面的提示。详见[从源码构建](#从源码构建)。

```bash
git clone https://github.com/FleetingEcho/lazygitGo.git
cd lazygitGo
go tool mygo build
```

3. 打开本地仓库；点击 **打开 SSH** 操作远程 Linux 仓库；或在首页点击 **克隆**，通过 HTTPS 或 SSH 地址克隆并查看真实进度。克隆使用你现有的 Git 凭据助手或 SSH Agent。大型仓库可以选择无 Blob、无 Tree 或浅克隆，只取一个分支，或只检出部分文件夹。

**可选：** 安装 [ripgrep](https://github.com/BurntSushi/ripgrep)，可加快大型仓库中的内容搜索。

### 通过终端打开仓库

```sh
lazygitGo .
lazygitGo "./包含空格的仓库"
```

命令会立即返回，并复用正在运行的窗口：已打开的仓库切换到对应标签页，否则新建标签页。
macOS 和 Windows 需要[一次性配置（英文）](docs/guide.md#open-a-repository-from-the-terminal)。

> **兼容性说明。** 验证结论只适用于日志中记录的 Git 和 SSH 版本。**Git 2.32 目前尚未验证。**
> 详见[版本与能力验证范围（英文）](docs/verification.md#version-and-capability-evidence)。

## 你可以做什么

### 准确提交你想提交的内容

- **带说明的提交框。** 提交信息旁的最大化按钮会打开更大的表单，可分别填写摘要和说明。
- **按行暂存。** 点击差异的行号开始选择，Shift 点击选择连续范围。按 `m` 开启**选择更改**：对当前差异块或选中的行暂存、取消暂存或丢弃。
- 支持**统一、左右对照、图片及媒体差异**、左右两侧之间可选的连接带、可选的移动行提示（默认关闭）、补丁导出，以及 **Apply patch** 应用外部 `.patch` / `.diff` 文件（`Ctrl+I`）。
- **自定义补丁。** 汇集多个提交和历史文件中的修改，再导出、应用到工作区，或移到其他提交或索引。
- **Change Courier** 预览补丁，并作为未暂存更改复制到另一个工作树，不改写历史。

### 看懂并整理历史

- **提交图与文件历史**，支持筛选、blame 和 bisect（`b`、`g`、`k`、`R`）。提交图可用紧凑的单行，也可用带头像的宽松行。
- **分支**页并排显示本地和远程两个列表，带筛选对话框、领先／落后计数，远程仓库的管理也在同一页，并可**在图中打开**。
- **工作树**页列出每个关联工作树及其未提交的更改和差异，可在单独的标签页中打开、比较、锁定、移动或删除，也能创建临时工作树。
- **比较引用**显示只在某个引用里的提交、变更文件和差异，可按分支变更或精确差异查看。
- **引用日志**可按操作、文本、作者、哈希和时间筛选。
- **批量改写：** 修改信息、压缩、修正、丢弃、重排，暂停并编辑旧提交（`e`），或基于标记的基点执行 `--onto` 变基。
- **Rebase TODO** 显示 Git 实际的交互式待办列表，并通过 CAS 校验后再编辑。
- **Sync stack** 预览逐分支的合并、变基和 ref 更新计划，校验后可按租约逐分支发布。
- 每个提交的菜单里都有**编辑提交信息**。提交不在当前检出的分支上、有进行中的操作或 HEAD 处于分离状态时，该项会置灰并说明原因。
- **撤销**不只针对提交：暂存与取消暂存、忽略规则、创建或删除标签也能撤销，前提是同一个文件或引用没有被改动过。
- 管理远程仓库、标签、储藏、工作树和子模块；导出或导入 `format-patch` 系列补丁。

### 在审查差异的地方解决冲突

- **并排解决器。** 先选左侧版本（Base、HEAD 或 Incoming），再在冲突本身或工具栏上用 **Keep HEAD**、**Take Incoming** 或 **Both** 逐个解决；也可一次解决所有差异块、撤销一步，或**重置**为刚打开时的冲突。可在命令面板里切换回纯标记编辑器。
- 所有冲突都标记为已解决后，直接在提交框里完成合并。
- 操作卡片读取 Git 的真实状态（合并、变基、`am`、拣选、还原），只提供当前确实可用的 **Continue**、**Skip** 和 **Abort**。
- **Guided 模式**提供实时清单：读冲突、选择或编辑 Result、标记已解决、检查暂存、继续。
- **Continue preflight** 可在继续操作前运行你配置的必需和可选检查（例如 `go test ./...`）。
- **持久恢复**保留每个文件最初的冲突内容和索引阶段，发现有较新的修改就拒绝覆盖。
- 可选的 **Conflict Assistant** 和 **Change Splitter** 会调用你配置的 helper 命令。它们只给出建议，不会替你暂存或提交。

### 一眼看清仓库状态

- **概览**是默认首页：接下来该处理什么、工作区与操作状态、Agent 任务和近期活动。
- **贡献者**（可按时间段和分支查看）、可点击、可缩放的**提交热力图**、**代码更改**（新增与删除的行数）和**分支健康**（已合并、陈旧和严重落后的分支）。
- **命令面板**（`Ctrl/Cmd+Shift+P`）可运行任何操作，输入多个词即可不分顺序匹配（`open stash page`）；加前缀可切换模式：`@` 分支、`#` 提交、`/` 文件、`~` 最近的仓库、`!` shell。
- **活动中心**（`Ctrl/Cmd+Shift+A`）汇总所有已打开仓库的命令、安全日志、Agent 任务、传输和通知。
- 可筛选的**命令日志**记录每条已运行的 Git 命令及其输出。

### 不离开 Git，也能写代码

- **编辑器**支持语法高亮、标签页、Markdown 预览、图片查看、随重命名更新的缓冲区，以及可选的**语言服务器**（补全、悬停文档、诊断、跳转到定义、格式化）。
- **搜索。** `Ctrl+P` 通过 fzf 快速打开文件；`Ctrl+Shift+F` 搜索内容，支持区分大小写、全词、正则、包含／排除 glob 和文件夹范围。在 macOS 和 Linux 上，会在后台为仓库建立本地 [Zoekt](https://github.com/sourcegraph/zoekt) 索引，大型仓库中的搜索依然很快；没有索引时依次回退到 ripgrep 和内置扫描器。搜索排除项和索引可在设置中调整。[详情（英文）→](docs/guide.md#code-search-backends-index-and-exclusions)
- **文件管理。** 新建、重命名、删除、拖放，并可把仓库的任意子文件夹打开为工作区根目录。
- **内置终端**可停靠在任意一侧，也可一键启动外部编辑器。
- **SSH 工作区。** Git、编辑、搜索、终端和 SFTP 传输直接在远程 Linux 主机上执行，无需本地镜像，也无需服务器代理。

### 评审拉取请求，并使用你自己的 Git 服务器

- **在应用内处理拉取请求与合并请求。** **Pull Request** 页面按“打开／已合并／已关闭／全部”列出，可搜索和筛选（状态、作者、标签等），打开单个请求后可查看**概览、提交和变更**，托管服务提供检查结果时也会显示**检查**标签。应用内评审为只读，可查看左右对照的差异、已有讨论和评审活动。点击请求编号可在浏览器打开详情。对于 GitHub、GitLab 和 Gitea / Forgejo，**新建拉取请求**会打开托管网站的创建页面。
- **私有和自建的 Git 服务器。** **代码托管设置**（`Ctrl/Cmd+Shift+P`，再选“代码托管设置”）把提供方、服务器地址（例如 `https://gitlab.example.com`）、项目、议题链接和每个远端的网页地址放在同一个表单里。Git 远端使用另一个主机名时，填写**远端主机**。适用于 GitHub、GitHub Enterprise、GitLab.com、自建 GitLab、Bitbucket Cloud、Bitbucket Data Center、Gitea、Forgejo 和 Codeberg。自建的 Gitea 或 Forgejo 如果主机名里不含这两个词，请在这里添加配置。
- **令牌不会写入设置。** GitHub 和 GitLab 的令牌留空时，可使用 `gh` 或 `glab` 的现有登录。Bitbucket 和 Gitea / Forgejo 使用内置 API 客户端，私有仓库需要有读取权限的令牌（Gitea 和 Forgejo 需要 `read:repository` 和 `read:user` 权限范围）。令牌保存在系统钥匙串。GitHub 和 GitLab 的 SSH 工作区使用远程机器上的登录。
- **多套配置。** 仓库可使用任何已保存的配置，主机不一致时会在选择前标出。**测试连接**可检查结果。
- **在远端打开**会先检查网页能否访问；不能时，通知会直接带你去代码托管设置。

### 自动化与自定义

- **Agent 任务**为每个任务提供独立的分支和工作树，状态持久保存并可审查；可通过本地 `lazygitGo agent …` CLI 或 RPC 驱动。详见 [Agent 工作区](docs/agent-workspaces.md)与[自动化](docs/agent-automation.md)（英文）。
- 自定义命令支持 `{{branch}}`、`{{file}}` 等占位符和可选快捷键。
- **优化仓库性能**：开启 Git 文件系统监视器、未跟踪缓存、commit-graph，并可选择开启后台维护。大型仓库打开时会提示一次。
- 可配置的后台获取与清理、20 种配色、自定义字体，以及带签名验证的应用内更新。
- **六种界面语言**：English、简体中文、繁體中文、日本語、Español 和 Français。菜单、对话框、提示、错误信息和命令面板均已翻译，见下方截图。

## 截图

<table>
  <tr>
    <td width="50%"><a href="docs/screenshots/overview.png"><img src="docs/screenshots/overview.png" alt="概览：贡献者、提交活动、语言、分支健康和工作区"></a><br><sub>概览</sub></td>
    <td width="50%"><a href="docs/screenshots/history.png"><img src="docs/screenshots/history.png" alt="历史：提交列表、变更文件与左右对照的差异"></a><br><sub>历史</sub></td>
  </tr>
  <tr>
    <td width="50%"><a href="docs/screenshots/graph.png"><img src="docs/screenshots/graph.png" alt="提交图、变更文件与差异"></a><br><sub>提交图</sub></td>
    <td width="50%"><a href="docs/screenshots/branches.png"><img src="docs/screenshots/branches.png" alt="分支：本地与远程列表、所选分支的提交和差异"></a><br><sub>分支</sub></td>
  </tr>
  <tr>
    <td width="50%"><a href="docs/screenshots/compare_refs.png"><img src="docs/screenshots/compare_refs.png" alt="比较引用：只在某个引用里的提交、变更文件与差异"></a><br><sub>比较引用</sub></td>
    <td width="50%"><a href="docs/screenshots/reflog.png"><img src="docs/screenshots/reflog.png" alt="引用日志：筛选、所选条目的文件与差异"></a><br><sub>引用日志</sub></td>
  </tr>
  <tr>
    <td width="50%"><a href="docs/screenshots/worktree.png"><img src="docs/screenshots/worktree.png" alt="关联工作树及所选工作树的未提交更改与差异"></a><br><sub>工作树</sub></td>
    <td width="50%"><a href="docs/screenshots/merge_conflict.png"><img src="docs/screenshots/merge_conflict.png" alt="合并冲突解决器：Keep HEAD、Take Incoming 与 Both"></a><br><sub>冲突解决器</sub></td>
  </tr>
  <tr>
    <td width="50%"><a href="docs/screenshots/review_pr.png"><img src="docs/screenshots/review_pr.png" alt="Pull Request 页面：已合并的拉取请求，含概览、提交、变更和检查"></a><br><sub>评审拉取请求</sub></td>
    <td width="50%"><a href="docs/screenshots/support_private_git_host.png"><img src="docs/screenshots/support_private_git_host.png" alt="添加 Git 服务器表单：提供方、服务器地址、项目、议题链接和可选令牌"></a><br><sub>私有和自建 Git 服务器</sub></td>
  </tr>
  <tr>
    <td width="50%"><a href="docs/screenshots/editor.png"><img src="docs/screenshots/editor.png" alt="代码编辑器与内容搜索"></a><br><sub>编辑器与搜索</sub></td>
    <td width="50%"><a href="docs/screenshots/git_blame.png"><img src="docs/screenshots/git_blame.png" alt="编辑器内的行内 blame 与提交卡片"></a><br><sub>编辑器内的 blame</sub></td>
  </tr>
  <tr>
    <td width="50%"><a href="docs/screenshots/file_history.png"><img src="docs/screenshots/file_history.png" alt="文件历史"></a><br><sub>文件历史</sub></td>
    <td width="50%"><a href="docs/screenshots/command_palette.png"><img src="docs/screenshots/command_palette.png" alt="命令面板"></a><br><sub>命令面板</sub></td>
  </tr>
  <tr>
    <td width="50%"><a href="docs/screenshots/keyboard_shortcuts.png"><img src="docs/screenshots/keyboard_shortcuts.png" alt="可搜索的快捷键列表"></a><br><sub>快捷键</sub></td>
    <td width="50%"><a href="docs/screenshots/terminal.png"><img src="docs/screenshots/terminal.png" alt="停靠在工作区旁的内置终端"></a><br><sub>内置终端</sub></td>
  </tr>
  <tr>
    <td colspan="2" align="center"><a href="docs/screenshots/i18n.png"><img src="docs/screenshots/i18n.png" alt="中文界面，浅色主题，已打开提交菜单" width="50%"></a><br><sub>界面语言 · 浅色主题</sub></td>
  </tr>
</table>

<p align="center"><sub>截图中展示的是开源项目 <a href="https://github.com/jesseduffield/lazygit">Lazygit</a> 的仓库，冲突和工作树视图使用一个小型演示仓库。</sub></p>

## 键盘优先

按 `?` 查看当前面板的帮助，按 `F1` 打开可搜索的完整快捷键列表。大写字母表示 **Shift + 字母**。
Git 快捷键作用于当前聚焦的面板，文本输入框保留正常输入。

| 按键 | 操作 |
| --- | --- |
| `Ctrl/Cmd+Shift+P` | 命令面板（`@` `#` `/` `~` `!` 模式） |
| `Ctrl/Cmd+Shift+A` | 活动中心 |
| `Space` | 暂存或取消暂存，也适用于选中的差异行 |
| `c` / `Ctrl+Enter` | 在提交表单中编写 / 提交更改 |
| `p` / `P` | 拉取 / 推送 |
| `z` / `Z` | 撤销 / 重做支持的操作 |
| `r` / `e` | 修改提交信息 / 暂停变基以编辑提交 |
| `m` | 在 Changes 差异中开启“选择更改” |
| `Ctrl+B` / `B` | 加入 / 审阅自定义补丁 |
| `Ctrl+P` / `Ctrl+Shift+F` | 在编辑器中快速打开 / 搜索内容 |
| `Ctrl+Tab` | 下一个仓库标签页 |
| ``Ctrl+` `` / `Ctrl+,` | 终端 / 设置 |
| `:` / `Ctrl+L` | 运行一次性 shell 命令 / 命令日志 |

[全部快捷键（英文）→](docs/guide.md#keyboard)

## 安全设计

- 有重要影响的操作会先说明后果并请求确认；强制推送使用租约保护。
- 历史编辑与恢复都使用 **CAS（比较并交换）** 校验：现场已变化时会拒绝执行，而不是覆盖较新的工作。
- 检查命令和 `AssistCommand` 都是**用户信任的本地命令，不是沙箱**；未经你配置，不会运行任何命令。

详见[操作恢复、历史与辅助审查（英文）](docs/guide.md#operation-recovery-history-and-assisted-review)。

## 文档

| | |
| --- | --- |
| [指南](docs/guide.md) | 常用工作流、命令面板、概览、恢复、快捷键、开发（英文） |
| [Agent 工作区](docs/agent-workspaces.md) · [自动化](docs/agent-automation.md) | 独立的任务工作树与本地 CLI/RPC（英文） |
| [验证说明](docs/verification.md) | CI 矩阵、已验证的 Git 版本及其范围（英文） |
| [性能](docs/performance.md) | 大型仓库的刷新行为与实测数据（英文） |
| [发布说明](docs/releases/) | 各版本的变化（英文） |

## 从源码构建

需要 Go **1.27.3** 和 Git。Linux 安装包依赖 GTK 3 与 AppIndicator。

```sh
git clone https://github.com/FleetingEcho/lazygitGo.git
cd lazygitGo
go tool mygo dev      # 开发模式
go tool mygo build    # 在 macOS 或 Linux 上构建
go tool mygo build -platform windows/amd64   # 构建 Windows 安装包
```

提交拉取请求之前：

```sh
gofmt -l . && go vet ./... && go tool mygo vet . && CGO_ENABLED=0 go test ./...
```

新增的界面文字需用 `tr(...)` 包裹，并在 `internal/app/i18n*.go` 的每个语言目录中补充翻译。
详见[开发](docs/guide.md#development)与[发布签名更新](docs/guide.md#publishing-signed-updates)（英文）。

**架构概览：** 应用使用 Go 开发，由 [MyGo](https://github.com/egoist/mygo) 渲染原生界面，
Lazygit 提供 Git 命令层。界面负责发起任务并展示仓库快照；MyGo 的无窗口测试工具可以模拟点击、输入、焦点移动，并检查布局。

---

<p align="center">
  <a href="LICENSE">MIT 许可证</a> · 基于 <a href="https://github.com/egoist/mygo">MyGo</a> 和 <a href="https://github.com/jesseduffield/lazygit">Lazygit</a> 构建 ·
  <a href="https://github.com/FleetingEcho/lazygitGo/issues">问题反馈</a>
</p>
