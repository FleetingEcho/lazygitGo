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

**测的是什么。** 从向 lazygitGo 的仓库层请求数据，到数据解析完毕、可以显示的时间。这几乎全是 Git 本身的耗时：lazygitGo 运行 `git` 命令并解析输出。窗口绘制的时间不在其中。最后一列是单独运行 `git` 的同类命令，方便看出 lazygitGo 额外增加了多少。

| 步骤 | lazygitGo | 单独的 `git` |
| --- | ---: | ---: |
| 打开仓库 | 46 ms | 不适用 |
| 提交列表首屏（History） | 47 ms | 60 ms |
| 滚动加载下一页 | 51 ms | 不适用 |
| 深度 5,000 处的一页 | 101 ms | 44 ms |
| 按提交信息搜索 | 43 ms | 不适用 |
| 最新提交的信息、文件列表和 diff | 110 ms | 不适用 |
| 打开 Graph（父提交都排在子提交之后） | 0.71 s | 0.76 s |
| 文件历史前 300 条（抽屉先用它打开） | 115 ms | 79 ms |
| 文件历史跟随重命名（完成后替换列表） | 1.1 s | 1.1 s |

lazygitGo 比单独的 `git` 慢的地方，是因为它向 Git 要的内容比裸命令多（父提交、引用、作者、日期），还要解析。Graph 和跟随重命名的文件历史花的就是 Git 的时间：它们要遍历整个历史，历史很长的文件会慢得多（`drivers/extcon/devres.c` 在 Git 里就要 146 秒），所以文件历史先显示快速列表，再在后台换成跟随重命名的结果。

测试版本：lazygitGo 提交 `4d0ba8f2`，Git 2.56.0，Apple M3 Pro（12 核、18 GB 内存）的 MacBook，已执行 `git commit-graph write --reachable`。[测量方法与复现步骤](docs/performance.md#opening-a-very-large-repository)（英文）。

## 安装

先安装 [Git](https://git-scm.com/)，再从[发布页](https://github.com/FleetingEcho/lazygitGo/releases)下载适合你系统的安装包。

| 系统 | 安装包 |
| --- | --- |
| macOS | `.dmg`：Apple 芯片选 `-arm64`，Intel 选 `-amd64`，不带后缀的两种都能用（体积约大一倍） |
| Windows（AMD64、ARM64） | 安装程序 |
| Linux（AMD64、ARM64） | `.deb`（`sudo apt install ./lazygitgo_*.deb`）或压缩包 |

**macOS 首次打开。** 应用目前还没有经过 Apple 公证，macOS 可能提示无法验证或已损坏，实际并没有损坏。把它拖进“应用程序”后，到 **系统设置 → 隐私与安全性** 点击 **仍要打开**，或在终端执行一次 `xattr -cr /Applications/lazygitGo.app`。自己编译的应用不会弹出提示，见[从源码构建](#从源码构建)。

然后打开本地仓库，点击 **打开 SSH** 操作远程 Linux 仓库，或在首页点击 **克隆**。在终端里用 `lazygitGo .` 可以在已运行的窗口中打开目录（[详情（英文）](docs/guide.md#open-a-repository-from-the-terminal)）。可选安装 [ripgrep](https://github.com/BurntSushi/ripgrep) 加快内容搜索。

> **兼容性。** 验证结论只适用于日志中记录的 Git 和 SSH 版本。**Git 2.32 目前尚未验证。** 详见[版本与能力验证范围（英文）](docs/verification.md#version-and-capability-evidence)。

## 你可以做什么

- **准确提交你想提交的内容。** 逐行暂存，统一、左右对照和图片差异，自定义补丁，以及把补丁复制到另一个工作树的 Change Courier。
- **看懂历史。** 提交图、文件历史、在标签页或编辑器里 blame、二分查找、比较引用、引用日志，以及分支和工作树页面。
- **安全地整理历史。** 改写提交信息、squash、fixup、丢弃、重排、编辑较早的提交、`rebase --onto`、真实的 Rebase TODO 编辑器，以及不止于提交的撤销。
- **在审查差异的地方解决冲突。** 左右对照的解决器、引导模式、继续前的预检，以及对每个文件原始冲突的持久恢复。
- **一眼看清状态。** 概览、贡献者、提交热力图、分支健康、命令面板（`Ctrl/Cmd+Shift+P`）、活动中心，以及记录每条 Git 命令的命令日志。
- **不离开 Git 也能写代码。** 带语言服务器的编辑器、fzf 快速打开、内容搜索（Zoekt、ripgrep 或内置）、可停靠的终端，以及远程 Linux 主机上的 SSH 工作区。
- **评审拉取请求，并使用你自己的 Git 服务器。** 支持 GitHub、GitLab、Bitbucket、Gitea 和 Forgejo（含自建服务器）的只读应用内评审，令牌保存在系统钥匙串。
- **自动化与自定义。** 在独立工作树里运行的 Agent 任务及本地 CLI/RPC、自定义命令、20 套配色，以及六种界面语言：English、简体中文、繁體中文、日本語、Español 和 Français。

各个工作流的说明见[指南](docs/guide.md)（英文）。

## 截图

<table>
  <tr>
    <td colspan="2" align="center"><a href="docs/screenshots/overview.png"><img src="docs/screenshots/overview.png" alt="概览：贡献者、提交活动、语言、分支健康和工作区" width="50%"></a><br><sub>概览</sub></td>
  </tr>
  <tr>
    <td width="50%"><a href="docs/screenshots/changes.png"><img src="docs/screenshots/changes.png" alt="变更：已暂存和未暂存的文件、提交框与左右对照的差异"></a><br><sub>变更</sub></td>
    <td width="50%"><a href="docs/screenshots/history.png"><img src="docs/screenshots/history.png" alt="历史：提交列表、变更文件与左右对照的差异"></a><br><sub>历史</sub></td>
  </tr>
  <tr>
    <td width="50%"><a href="docs/screenshots/graph.png"><img src="docs/screenshots/graph.png" alt="提交图、变更文件与差异"></a><br><sub>提交图</sub></td>
    <td width="50%"><a href="docs/screenshots/branches.png"><img src="docs/screenshots/branches.png" alt="分支：本地与远程列表、所选分支的提交和差异"></a><br><sub>分支</sub></td>
  </tr>
  <tr>
    <td width="50%"><a href="docs/screenshots/compare_refs.png"><img src="docs/screenshots/compare_refs.png" alt="比较引用：只在某个引用里的提交、变更文件与差异"></a><br><sub>比较引用</sub></td>
    <td width="50%"><a href="docs/screenshots/worktree.png"><img src="docs/screenshots/worktree.png" alt="关联工作树及所选工作树的未提交更改与差异"></a><br><sub>工作树</sub></td>
  </tr>
  <tr>
    <td width="50%"><a href="docs/screenshots/editor.png"><img src="docs/screenshots/editor.png" alt="带文件树、多标签页和语法高亮的代码编辑器"></a><br><sub>编辑器</sub></td>
    <td width="50%"><a href="docs/screenshots/blame_in_editor.png"><img src="docs/screenshots/blame_in_editor.png" alt="内置编辑器里的 blame，被追溯的行上方显示提交卡片"></a><br><sub>编辑器内的 blame</sub></td>
  </tr>
  <tr>
    <td width="50%"><a href="docs/screenshots/command_palette.png"><img src="docs/screenshots/command_palette.png" alt="命令面板"></a><br><sub>命令面板</sub></td>
    <td width="50%"><a href="docs/screenshots/keyboard_shortcuts.png"><img src="docs/screenshots/keyboard_shortcuts.png" alt="可搜索的快捷键列表"></a><br><sub>快捷键</sub></td>
  </tr>
  <tr>
    <td width="50%"><a href="docs/screenshots/commit_context_menu.png"><img src="docs/screenshots/commit_context_menu.png" alt="提交右键菜单：自定义补丁、复制、改写历史、重置、二分查找、挑选与比较"></a><br><sub>提交菜单</sub></td>
    <td width="50%"><a href="docs/screenshots/file_context_menu.png"><img src="docs/screenshots/file_context_menu.png" alt="提交文件右键菜单：在编辑器中打开、在标签页或编辑器中 blame、查找文件历史"></a><br><sub>文件菜单</sub></td>
  </tr>
  <tr>
    <td width="50%"><a href="docs/screenshots/github_light_theme.png"><img src="docs/screenshots/github_light_theme.png" alt="GitHub 浅色主题"></a><br><sub>浅色主题</sub></td>
    <td width="50%"><a href="docs/screenshots/high_contrast_dark_theme.png"><img src="docs/screenshots/high_contrast_dark_theme.png" alt="高对比度深色主题"></a><br><sub>高对比度深色主题</sub></td>
  </tr>
</table>

<p align="center"><sub>截图中展示的是 Linux 内核仓库，工作树视图使用它的一个临时工作树。</sub></p>

## 键盘优先

按 `?` 查看当前面板的帮助，按 `F1` 打开可搜索的完整快捷键列表。大写字母表示 **Shift + 字母**。
Git 快捷键作用于当前聚焦的面板，文本输入框保留正常输入。

| 按键 | 操作 |
| --- | --- |
| `Ctrl/Cmd+Shift+P` | 命令面板（`@` `#` `/` `~` `!` 模式） |
| `Space` | 暂存或取消暂存，也适用于选中的差异行 |
| `c` / `Ctrl+Enter` | 在提交表单中编写 / 提交更改 |
| `p` / `P` | 拉取 / 推送 |
| `z` / `Z` | 撤销 / 重做支持的操作 |
| `Ctrl+P` / `Ctrl+Shift+F` | 在编辑器中快速打开 / 搜索内容 |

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
