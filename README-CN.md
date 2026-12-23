<p align="center">
  <img src="docs/icon.png" width="96" alt="lazygitGo 图标">
</p>

<h1 align="center">lazygitGo</h1>

<p align="center">
  <strong>极速、功能丰富的原生 Git 与 Jujutsu 客户端</strong>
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
  <img src="docs/demo/demo.gif" alt="lazygitGo 使用演示">
</p>

## 为什么选择 lazygitGo？

lazygitGo 是 Git 和 Jujutsu 的原生桌面客户端，在超大仓库上依然轻快、省内存。打开 Linux 内核（150 万个提交）macOS 上只要 25 ms，Windows 上约 120 ms，占用不到 100 MB。除了常规的暂存、分支和历史，它把适合“看”的部分做成了可视化：提交图、按行暂存、在差异旁解决冲突、评审 PR，代码编辑器和终端也在同一个窗口里。

**工作台（Workbench）** 在一个页面里管理本机所有 Git 项目：全部仓库连同它们的工作树和分支，一眼就能搜索、筛选和比较，不用一个个打开。选择仓库组后，从**仓库**切换到**时间线**，就能跨仓库搜索提交、直接查看差异。

Git 操作建立在 [Lazygit](https://github.com/jesseduffield/lazygit) 的命令层之上，所以做的是你已经信任的那些操作。[Jujutsu（jj）](https://github.com/jj-vcs/jj) 仓库也在同一个窗口里打开。

| 功能 | 说明 |
| --- | --- |
| 🗂️ **工作台** | 一个页面管理本机所有仓库，连同关联的工作树和分支，可以用可排序的表格或树形查看。按名称、分支、文件夹、工单号、提交哈希或你自己起的昵称搜索，按改动、上游或最近提交筛选，状态、领先和落后集中在一列。右键菜单可在标签页、编辑器或终端里打开任意一项。扫描一个文件夹就能把其中的仓库全部加进来。它在后台静默刷新，关联工作树的状态只在需要时才读取，所以仓库再多也依然流畅。 |
| 🎯 **精确提交** | 跨多个差异块，按行暂存、取消暂存、丢弃或储藏，其余修改保持不动。 |
| 🥋 **支持 Jujutsu** | 读写 `.jj` 仓库和与 Git 共存的仓库：工作副本改动、历史改写、书签和操作日志。共存仓库可在 jj 与 Git 之间切换。 |
| 🌳 **直观历史** | 沿着提交图和文件历史追踪变化，批量拣选、压缩、修正、丢弃和重排提交。 |
| 🧩 **更安全的冲突处理** | 在差异旁用 Keep HEAD、Take Incoming 或 Both 逐块解决，对照 Base、Current 和 Incoming，编辑结果，暂存前还能撤销或重置。 |
| 🔀 **在应用内评审 PR** | 列出和筛选拉取请求与合并请求，在应用内查看讨论、差异和检查。 |
| 🏢 **你自己的 Git 服务器** | 支持 GitHub、GitLab、Bitbucket、Gitea / Forgejo 和 Gerrit，包括 GitHub Enterprise、自建 GitLab、Bitbucket Data Center 和 Codeberg。一个表单管理服务器、项目、议题链接和网页地址，**测试连接**可检查结果。 |
| 🪝 **钩子** | 在应用里、以及安装为 Git 钩子后在命令行里，于推送、提交或删除分支之前先检查：密钥、大文件、提交信息格式、受保护分支、共同作者策略，或你自己的规则和命令。可以复制提示词，让 AI 来写。 |
| 🔎 **强大的过滤** | Graph、History、Branches 共用一个过滤：作者、共同作者、路径、时间、基准，以及历史的遍历方式。可保存过滤，标签、储藏、工作树、子模块、引用日志和拉取请求也用同样的过滤。 |
| 🛟 **内置恢复能力** | 引用日志、持久的安全日志和单文件冲突恢复。有风险的操作会先说明后果并请求确认。 |
| 🔍 **[Flit 代码搜索](#flit-代码搜索)** | 用文本或正则表达式搜索本地和 SSH 上的代码。你或 AI 助手修改文件时，Flit 会增量更新索引。 |
| 💻 **一个工作区** | 代码编辑器、搜索、终端和 SSH 工作区，与仓库标签页并排使用。 |
| 🐧 **Windows 上的 WSL** | 打开 WSL 里的目录，Git 就在那个发行版里运行，使用它自己的身份、签名、SSH 密钥、凭据助手和钩子（[详情（英文）](docs/guide.md#repositories-inside-wsl)）。 |
| 🪶 **占用内存低** | 原生 Go 应用，不是浏览器套壳。打开 Linux 内核仓库后只占不到 100 MB，上百万条提交的历史也只在几百 MB 之内。见[性能](#性能)。 |
| 🌏 **你的语言** | 整个界面已翻译成七种语言：English、简体中文、繁體中文、日本語、**한국어（韩语，新增）**、Español 和 Français，可随时在 **设置 → 外观** 中切换。 |

### Lazygit 为我们做了什么

lazygitGo 把 [Lazygit](https://github.com/jesseduffield/lazygit) 当作 Go 库来处理 Git 操作。它的终端界面没有用到；窗口、提交图、过滤、钩子和你看到的一切都是 lazygitGo 自己实现的。

| 用在哪里 | 来自 Lazygit 的部分 | 带来的好处 |
| --- | --- | --- |
| 改动与提交 | 暂存、取消暂存、丢弃、提交、修订、fixup 和 revert | 日常操作沿用 Lazygit 用户已经在依赖的实现 |
| 按行暂存 | 补丁的解析与改写 | 只暂存或丢弃选中的那几行 |
| 改写历史 | 交互式变基：改提交信息、压缩、丢弃、重排、修改作者和共同作者 | 不用手写 rebase TODO 就能改写历史 |
| 分支、标签、远程 | 检出、合并、快进、推送、拉取和获取 | 有风险的步骤走同一条久经使用的命令路径 |
| 储藏、工作树、子模块 | 创建、应用和删除命令 | 行为与 Lazygit 一致 |
| 读取仓库 | 提交、分支、远程的加载器，仓库路径和 Git 版本判断 | 以成熟实现为基础，再针对超大仓库做了优化 |

## 性能

在两台机器上用 Linux 内核仓库测试。预热一次后，在热缓存下运行 5 次，取中位数。

| | macOS | Windows |
| --- | --- | --- |
| 机器 | MacBook，Apple M3 Pro（12 核、18 GB），macOS 27.2.1 | PC，AMD Ryzen 7 9800X3D（8 核、32 GB），Windows 11 |
| lazygitGo | `2811a02c`；Flit 为 `7994e33e` | `bd6f4a4a`；内存表为 `584821ae`；Flit 为 `7994e33e` |
| Git、Go | 2.56.0、1.27.3 | 2.51.0、1.27.3 |
| 内核提交 | `ce2a5e4ba8a6`（1,513,565 个提交、97,555 个已跟踪文件） | `204d9a62039b`（1,528,142 个提交、98,139 个已跟踪文件） |
| commit-graph | `git commit-graph write --reachable` | `git commit-graph write --reachable` |

两列除了系统不同，lazygitGo 版本和内核提交也不同，所以不能单纯当作系统之间的对比。

**测的是什么。** 从向 lazygitGo 的仓库层请求数据，到数据解析完毕、可以显示的时间。其中大部分是 Git 自己的耗时，因为 lazygitGo 运行 `git` 命令并解析输出。窗口绘制的时间不在其中。

| 步骤 | macOS | Windows |
| --- | ---: | ---: |
| 打开仓库 | 25 ms | 121 ms |
| 加载 History 首屏（300 条提交） | 31 ms | 113 ms |
| 滚动加载下一页（300 条提交） | 31 ms | 114 ms |
| 跳过 5,000 条提交后加载 300 条 | 140 ms | 267 ms |
| 按提交信息搜索 | 64 ms | 75 ms |
| 读取最新提交、文件列表及首个文件的 diff | 165 ms | 270 ms |
| 打开 Graph（按拓扑顺序加载 300 条提交，首次打开） | 726 ms | 1.02 s |
| 加载 `Makefile` 的前 300 条历史记录 | 150 ms | 263 ms |

Git 按拓扑顺序排列提交或按文件用过的所有名字列出历史时，可能需要遍历整个提交历史。为减少等待，文件历史面板会先显示当前路径的记录，等后台查出旧名字后再更新列表。

**内存。** 同一个仓库，在测试窗口里通过应用自己的页面操作，并使用应用自身的垃圾回收设置（`GOGC=50`）。*RAM* 即状态栏显示的数值：lazygitGo 进程自身占用的内存（Go 堆、栈和运行时）；它启动的 `git` 进程是独立的，不计入。

| 步骤 | macOS | Windows |
| --- | ---: | ---: |
| 概览（含贡献者和活动） | 88 MB | 31 MB |
| 打开仓库（代码页，恢复上次打开的文件） | 96 MB | 79 MB |
| History 首屏 | 99 MB | 88 MB |
| History 滚动到 351,200 条提交 | 142 MB | 117 MB |
| History 滚动到 851,200 条提交 | 142 MB | 118 MB |
| 离开 History 回到代码页之后 | 103 MB | 90 MB |

继续向下读取历史时不会从头再读：每一页只读取已显示提交之后的部分。离开 History 或 Graph 会立即停止读取，只保留最新的 1,000 行并归还其余内存，所以几秒内内存就会回落，而不是停在滚动到的深度。

[测试方法与早期结果](docs/performance.md#opening-a-very-large-repository)（英文）。

### Flit 代码搜索

**Flit** 是 lazygitGo 内置的 Go 代码搜索引擎。普通文件用三元组索引筛选，大于 8 MiB 的文本按 1 MiB 分块搜索。普通文件的结果可以先显示，大文件命中随后合并。详见[Flit 是如何工作的](docs/flit-CN.md)。

**Linux 内核工作区。**

| | macOS | Windows |
| --- | ---: | ---: |
| 内核提交 | `ce2a5e4ba8a6` | `204d9a62039b` |
| 索引文件数（其中 11 个为分块索引） | 97,402 | 98,091 |
| 所有索引就绪 | 14.17 秒 | 21.3 秒 |
| 索引大小（含清单和分块索引） | 103.6 MB | 100.8 MB |

下表仅 `prompt` 忽略大小写。

| 搜索词 | 匹配数（macOS / Windows） | 文件数（macOS / Windows） | 前 500 条：macOS | 前 500 条：Windows | 全部结果：macOS | 全部结果：Windows |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| `spin_lock_irqsave` | 15,920 / 16,000 | 3,444 / 3,456 | 14.8 ms | 23.5 ms | 126.6 ms | 271.1 ms |
| `dma_alloc_coherent` | 2,028 / 2,010 | 852 / 849 | 37.7 ms | 81.6 ms | 70.8 ms | 169.2 ms |
| `TODO` | 6,425 / 6,467 | 3,184 / 3,201 | 143.9 ms | 270.4 ms | 1,482.7 ms | 3,224.4 ms |
| `prompt` | 1,120 / 1,118 | 331 / 329 | 345.5 ms | 597.0 ms | 452.1 ms | 796.3 ms |

**大文件搜索**默认支持单个文件最大 2 GiB。以下合成数据中，每个文件只有一处 `ConnectionTimeoutException`，查询耗时为索引就绪后返回全部结果的时间。

| 测试数据 | 缓存 | 建立索引：macOS | 建立索引：Windows | 区分大小写：macOS | 区分大小写：Windows | 忽略大小写：macOS | 忽略大小写：Windows |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| 14 个日志，共 2.05 GiB | 34.9 MB | 2.53 秒 | 2.90 秒 | 25.2 ms | 34.2 ms | 110.3 ms | 95.8 ms |
| 150 MiB 单行 JSON | 2.61 MB | 394 ms | 405 ms | 0.26 ms | 1.57 ms | 2.92 ms | 4.09 ms |

在上述两台机器上，每项预热一次后测 5 次，取中位数。查询包含匹配核对、排序和列表准备，不含输入防抖和界面绘制。合成数据重复度高，常见词或正则查询可能需要读取更多内容。[测试方法、追加日志耗时及 macOS 峰值内存](docs/performance.md#flit-code-search)（英文）。

## 安装

先安装 [Git](https://git-scm.com/)，再从[发布页](https://github.com/FleetingEcho/lazygitGo/releases)下载适合你系统的安装包。要使用 Jujutsu 仓库，还需安装 [jj](https://github.com/jj-vcs/jj)。

| 系统 | 安装包 |
| --- | --- |
| macOS | `.dmg`：Apple 芯片选 `-arm64`，Intel 选 `-amd64`，不带后缀的两种都能用（体积约大一倍） |
| Windows（AMD64、ARM64） | 安装程序 |
| Linux（AMD64、ARM64） | `.deb`（`sudo apt install ./lazygitgo_*.deb`）或压缩包 |

**macOS 首次打开。** 应用目前还没有经过 Apple 公证，macOS 可能提示无法验证或已损坏，实际并没有损坏。把它拖进“应用程序”后，到 **系统设置 → 隐私与安全性** 点击 **仍要打开**，或在终端执行一次 `xattr -cr /Applications/lazygitGo.app`。自己编译的应用不会弹出提示，见[从源码构建](#从源码构建)。

然后打开本地仓库，点击 **打开 SSH** 操作远程 Linux 仓库，或在首页点击 **克隆**。在 Windows 上，WSL 里的仓库用它的 `\\wsl.localhost\...` 路径像本地文件夹一样打开（[详情（英文）](docs/guide.md#repositories-inside-wsl)）。在终端里用 `lazygitgo .` 可以在已运行的窗口中打开目录（[详情（英文）](docs/guide.md#open-a-repository-from-the-terminal)）。

## 为 AI 协作而生

当 AI 写了你的一部分代码，Git 客户端就是你检查它、整理它、并在出错时收回它的地方。lazygitGo 没有内置模型，也不会把任何内容发给任何服务，它提供的是 AI 工作流需要的那些控制手段：

- **钩子**在**推送**、**提交**或**删除分支**之前先检查——只通知、先询问，或直接阻止。约二十项内置检查：密钥和密钥文件、冲突标记、大文件、`wip` 提交、提交信息格式、受保护分支等。
- **自定义规则**：正则、通配符、关键词、表达式（`total > 20 && !newBranch`）或你自己的命令，可以用 linter 或测试来把关一次提交。
- **让 AI 来写。** *复制 AI 提示词* 会让任何模型了解所有字段和目标，把它返回的 JSON 粘贴到 *导入钩子*；检查通过之前什么都不会添加，**测试钩子**还会先在当前分支上运行一遍。
- **在应用里，也在 Git 里。** 把钩子安装为仓库里真正的 Git 钩子，你、脚本或智能体在命令行敲的 `git commit` 和 `git push` 也会被检查。`--no-verify` 仍然能跳过 Git 钩子，所以重要分支也要在服务器端保护。

> **兼容性。** 验证结论只适用于日志中记录的 Git 和 SSH 版本。**Git 2.32 目前尚未验证。** 详见[版本与能力验证范围（英文）](docs/verification.md#version-and-capability-evidence)。

## 你可以做什么

### 准确提交你想提交的内容

- 按行、按代码块暂存、取消暂存、丢弃或储藏，直接在差异里改代码并保存。提交前发现私钥或超大文件会先提醒，也可以运行你自己的[钩子](#为-ai-协作而生)。
- 从旧提交里挑文件、代码块或几行组成**自定义补丁**，或把改动发送到另一个工作树；可应用和导出补丁与邮件补丁。

### 看懂历史

- 提交列表和分支图，可按说明、作者、路径、时间和改动代码本身过滤；所选行的历史、跟随重命名的文件历史、blame、二分查找和比较引用。
- 点提交作者或贡献者，查看头像、邮箱和在历史中的占比，还能按任意时间段统计提交数。

### 安全地整理历史

- 改说明、squash、fixup、丢弃、重排、cherry-pick 和 revert，单个或批量，并可更改作者或日期——在任何改写发生前，先列出它会影响什么。
- `rebase --onto`、真实的 Rebase TODO 编辑器、层叠分支的一并推送，以及把未推送的提交移到正确的分支。

### 分支、标签、储藏与工作树

- 合并前就能看到能否快进、哪些文件会冲突；各处都支持批量操作。
- 管理远程、子模块和关联工作树，克隆可选完整、blobless、treeless 或浅克隆。

### 解决冲突与找回

- 左右对照的解决器（Base、Current、Incoming）、引导模式，继续前先做检查。
- 撤销与重做、引用日志、可开启的**安全日志**恢复点，以及每个文件原始冲突的恢复。

### 使用 Jujutsu

- 打开 `.jj` 仓库和共存仓库，共存仓库在标题栏切换 jj 与 Git。
- 编辑描述、提交、rebase、squash、拆分并推送书签，细到单个代码块和行。通过 SSH 时只有共存仓库能用 jj 打开，[限制说明（英文）](docs/guide.md#jj-repositories)。

### 在自己的 Git 服务器上看拉取请求

- 列出、筛选并查看拉取请求与合并请求的讨论、差异和检查。应用内评审为只读。
- 支持 GitHub、GitLab、Bitbucket、Gitea、Forgejo 和 Gerrit，含自建服务器。令牌保存在系统钥匙串；Gerrit 变更通过内置 REST 客户端读取，无需外部 Gerrit CLI。

### 不离开应用也能写代码

- 编辑器支持语言服务器、格式化和 Markdown 预览；内容搜索使用 Flit 索引。
- 终端可停靠在任意一边；SSH 工作区里 Git、文件、搜索和终端都在远程 Linux 主机上运行。

### 一眼看清状态

- 仓库概览页显示贡献者、提交热力图、代码增减和分支健康。要查看多个仓库的提交，请打开**工作台 → 时间线**。
- 命令面板（`Ctrl/Cmd+Shift+P`）查命令、分支、提交、文件和仓库，还有每条 Git 命令的日志。

### 自动化与自定义

- 带占位符和快捷键的自定义命令、可改键的快捷键和自定义配色。
- 七种界面语言：English、简体中文、繁體中文、日本語、한국어、Español 和 Français；应用状态栏里有可搜索的使用文档。

各个工作流的说明见[指南](docs/guide.md)（英文）。

## 键盘优先

按 `?` 查看当前面板的帮助，按 `F1` 打开可搜索的完整快捷键列表。大写字母表示 **Shift + 字母**。Git 快捷键作用于当前聚焦的面板，文本输入框保留正常输入。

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
| [验证说明](docs/verification.md) | CI 矩阵、已验证的 Git 版本及其范围（英文） |
| [性能](docs/performance.md) | 大型仓库的刷新行为与实测数据（英文） |
| [发布说明](docs/releases/) | 各版本的变化（英文） |

## 从源码构建

需要 Go **1.27.3** 和 Git。Linux 安装包依赖 GTK 3 与 AppIndicator。

```sh
git clone https://github.com/FleetingEcho/lazygitGo.git
cd lazygitGo
```

**Windows**：双击仓库根目录的 [make.cmd](make.cmd) 启动开发模式，或在 PowerShell、命令提示符中运行以下命令。首次运行会下载 Go 依赖。开发时请保持终端开启。

```powershell
.\make.cmd
.\make.cmd help
.\make.cmd build
.\make.cmd test PKG=./internal/app RUN=Theme
```

**macOS 和 Linux**：运行 `make` 启动开发模式，`make help` 查看命令，`make build` 构建到 `build/`。

Windows 无需安装 Make。把 `make` 换成 `.\make.cmd` 即可使用[全部 11 个目标](docs/guide.md#development-shortcuts)，包括自动测试改动包的 `test`。提交拉取请求前，Windows 运行 `.\make.cmd check full-test`，macOS 和 Linux 运行 `make check full-test`。

所有平台都可直接用 `go tool mygo dev` 启动，或用 `go tool mygo build` 构建。构建 Windows AMD64 安装包可用 `go tool mygo build -platform windows/amd64`。

新增的界面文字需用 `tr(...)` 包裹，并在 `internal/app/i18n*.go` 的每个语言目录中补充翻译。详见[开发](docs/guide.md#development)与[发布签名更新](docs/guide.md#publishing-signed-updates)（英文）。

**架构概览：** 应用使用 Go 开发，由 [MyGo](https://github.com/egoist/mygo) 渲染原生界面，Lazygit 提供 Git 命令层。界面负责发起任务并展示仓库快照；MyGo 的无窗口测试工具可以模拟点击、输入、焦点移动，并检查布局。

---

<p align="center">
  <a href="LICENSE">MIT 许可证</a> · 基于 <a href="https://github.com/egoist/mygo">MyGo</a> 和 <a href="https://github.com/jesseduffield/lazygit">Lazygit</a> 构建 ·
  <a href="https://github.com/FleetingEcho/lazygitGo/issues">问题反馈</a>
</p>
