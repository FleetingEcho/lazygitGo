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
  <a href="#lazygitgo-与-lazygit">与 Lazygit 的关系</a> ·
  <a href="#功能">功能</a> ·
  <a href="#键盘优先">快捷键</a> ·
  <a href="docs/guide.md">指南（英文）</a> ·
  <a href="README.md">English</a>
</p>

<p align="center">
  <img src="docs/demo/demo.gif" alt="lazygitGo 使用演示">
</p>

## lazygitGo 是什么？

Git 和 [Jujutsu（jj）](https://github.com/jj-vcs/jj) 的原生桌面客户端，在超大仓库上依然轻快、省内存：打开 Linux 内核（150 万个提交）macOS 上只要 25 ms，Windows 上约 120 ms，占用不到 100 MB。

提交图、按行暂存、在差异旁解决冲突、评审 PR，代码编辑器和终端都在同一个窗口里。

## lazygitGo 与 Lazygit

[Lazygit](https://github.com/jesseduffield/lazygit) 是一款很受欢迎的 Git 终端界面工具。**lazygitGo 是独立的桌面应用，它把 Lazygit 的代码当作 Go 库，用来执行很多 Git 操作。** 它不显示、也不套壳 Lazygit 的终端界面，你也不需要安装 Lazygit。

```text
lazygitGo          窗口和你看到的所有功能
  ├─ Lazygit       编译进应用的 Go 库：暂存、改写历史、分支、储藏……
  └─ git           系统里安装的 Git，上面两者都调用它
```

| 范围 | 来自 Lazygit | lazygitGo 自己实现 |
| --- | --- | --- |
| 改动与提交 | 暂存、取消暂存、丢弃、修订、fixup、revert | 状态读取、新建提交、差异视图和编辑器 |
| 按行暂存 | 补丁的解析与改写 | 跨代码块选行、自定义补丁 |
| 改写历史 | 交互式变基（改提交信息、压缩、丢弃、重排、改作者）、cherry-pick | 改写影响预览、Rebase TODO 编辑器、撤销和安全日志 |
| 分支与同步 | 检出、合并、快进、重命名、获取、拉取 | 推送、批量操作、合并预览、操作确认 |
| 储藏、工作树、子模块、标签 | 它们的基础 Git 命令 | 各个页面、筛选和工作台 |
| 读取仓库 | 提交、分支、标签、储藏、远程和工作树的加载器 | 提交图绘制、文件历史、blame、二分查找、超大仓库优化 |
| 其他一切 | — | 窗口界面、钩子、PR 评审、Flit 搜索、终端、SSH、WSL |

Jujutsu 仓库由 `jj` 本身处理，不经过 Lazygit。

## 功能

| 范围 | 你可以做什么 |
| --- | --- |
| 🗂️ **工作台** | 一个页面看到本机所有仓库及其工作树和分支，不用逐个打开就能搜索、筛选和比较；**时间线**可跨一组仓库搜索提交。 |
| 🎯 **精确提交** | 按行、按代码块暂存、取消暂存、丢弃或储藏，直接在差异里改代码。提交前发现私钥或超大文件会提醒。 |
| 🌳 **看懂历史** | 提交图，按说明、作者、路径、时间或改动代码筛选，所选行的历史，跟随重命名的文件历史，blame、二分查找和比较引用。 |
| ✂️ **整理历史** | 改说明、squash、fixup、丢弃、重排、cherry-pick、revert，单个或批量；改作者和日期；`rebase --onto`、层叠分支推送、把未推送的提交移到正确分支。 |
| 🌿 **分支等** | 合并前就知道能否快进、哪些文件会冲突；管理标签、储藏、远程、子模块和关联工作树；完整、blobless、treeless 或浅克隆。 |
| 🧩 **冲突与找回** | 在差异旁对照 Base、Current、Incoming 解决冲突；撤销与重做、引用日志、可开启的**安全日志**和单文件冲突恢复。 |
| 🔀 **拉取请求** | 在 GitHub、GitLab、Gitea / Forgejo 和 Gerrit 上查看、评审和合并；前三者可新建请求，Gerrit 可推送评审；Bitbucket 只读。含自建服务器。令牌保存在系统钥匙串。 |
| 🗂️ **议题** | 在 GitHub、GitLab 和 Gitea / Forgejo 上列出、搜索、阅读项目议题，评论、关闭、重开和新建。 |
| 🔍 **[Flit 代码搜索](#flit-代码搜索)** | 用文本或正则搜索本地和 SSH 上的代码；你或 AI 助手改文件时索引随之更新。 |
| 💻 **一个工作区** | 带语言服务器、格式化和 Markdown 预览的编辑器；可停靠任意一边的终端；SSH 工作区直接操作远程 Linux 主机，代码搜索由 Flit 完成。 |
| 🥋 **Jujutsu** | 打开 `.jj` 仓库和共存仓库：编辑描述、提交、rebase、squash、拆分、推送书签（[SSH 限制（英文）](docs/guide.md#jj-repositories)）。 |
| 🐧 **Windows 上的 WSL** | Git 在发行版内运行，使用它自己的身份、SSH 密钥、凭据助手和钩子（[详情（英文）](docs/guide.md#repositories-inside-wsl)）。 |
| 🎛️ **按你的习惯** | 命令面板、自定义命令、改键、配色，以及七种语言：English、简体中文、繁體中文、日本語、한국어、Español 和 Français。 |

各个工作流的说明见[指南](docs/guide.md)（英文）。

## 为 AI 协作而生

当 AI 写了你的一部分代码，Git 客户端就是你检查它、整理它、并在出错时收回它的地方。lazygitGo 没有内置模型，也不会把任何内容发给任何服务。

| 钩子 | |
| --- | --- |
| **时机** | 推送、提交或删除分支之前：只通知、先询问，或直接阻止 |
| **内置检查** | 约二十项：密钥和密钥文件、冲突标记、大文件、`wip` 提交、提交信息格式、受保护分支等 |
| **自定义规则** | 正则、通配符、关键词、表达式（`total > 20 && !newBranch`）或你自己的命令，比如 linter 或测试 |
| **让 AI 来写** | *复制 AI 提示词*，把返回的 JSON 粘贴到 *导入钩子*，再用**测试钩子**在当前分支上试跑 |
| **应用之外** | 安装为 Git 钩子，脚本和智能体的操作也会被检查。`--no-verify` 仍可跳过，重要分支请在服务器端保护 |

## 性能

在两台机器上用 Linux 内核仓库测试。预热一次后，在热缓存下运行 5 次，取中位数。

<details>
<summary>测试环境（机器、版本、内核提交）</summary>

| | macOS | Windows |
| --- | --- | --- |
| 机器 | MacBook，Apple M3 Pro（12 核、18 GB），macOS 27.2.1 | PC，AMD Ryzen 7 9800X3D（8 核、32 GB），Windows 11 |
| lazygitGo | `2811a02c`；Flit 为 `6f896f34` 加上 `FLT3` 索引改动 | `bd6f4a4a`；内存表为 `584821ae`；Flit 为 `0aa002bc` |
| Git、Go | 2.56.0、1.27.3 | 2.51.0、1.27.3 |
| 内核提交 | `ce2a5e4ba8a6`（1,513,565 个提交、97,555 个已跟踪文件）；Flit 为 `19ccdec18fd3`（98,370 个已跟踪文件） | `204d9a62039b`（1,528,142 个提交、98,139 个已跟踪文件） |
| commit-graph | `git commit-graph write --reachable` | `git commit-graph write --reachable` |

两列除了系统不同，lazygitGo 版本和内核提交也不同，所以不能单纯当作系统之间的对比。

</details>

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
| 索引格式 | `FLT3` | `FLT3` |
| 内核提交 | `19ccdec18fd3` | `204d9a62039b` |
| 索引文件数（其中 11 个为分块索引） | 98,218 | 98,091 |
| 所有索引就绪 | 12.67 秒 | 19.3 秒 |
| 索引大小（含清单和分块索引） | 123.0 MB | 119.6 MB |

<details>
<summary>查询耗时</summary>

前三个查询和最后三个正则查询区分大小写，其余忽略大小写。两台机器的硬件和内核提交不同，所以不能单纯当作系统之间的对比。“—”表示结果不足 500 条。

在同一台 Mac 和同一份代码上，最早的引擎（`FLT1`）的中文和中英混合查询要 3.8–4.6 秒，`properties` 要 1.76 秒。在同一台 Windows 电脑和同一个内核提交上，`FLT1` 的 `TODO` 要 3.22 秒，现在是 218.4 ms。

| 搜索词 | 匹配数（macOS / Windows） | 文件数（macOS / Windows） | 前 500 条：macOS | 前 500 条：Windows | 全部结果：macOS | 全部结果：Windows |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| `spin_lock_irqsave` | 16,019 / 16,000 | 3,455 / 3,456 | 13.4 ms | 23.8 ms | 71.1 ms | 207.4 ms |
| `dma_alloc_coherent` | 2,009 / 2,010 | 848 / 849 | 33.9 ms | 70.8 ms | 51.1 ms | 139.3 ms |
| `TODO` | 6,484 / 6,467 | 3,205 / 3,201 | 13.1 ms | 21.1 ms | 62.4 ms | 218.4 ms |
| `prompt` | 1,122 / 1,118 | 333 / 329 | 219.9 ms | 390.2 ms | 278.6 ms | 513.2 ms |
| `properties` | 38,914 / 38,831 | 9,095 / 9,076 | 16.6 ms | 25.9 ms | 249.4 ms | 456.3 ms |
| `内存管理` | 47 / 45 | 24 / 23 | — | — | 11.6 ms | 18.1 ms |
| `错误` | 513 / 511 | 110 / 108 | 12.3 ms | 16.7 ms | 13.0 ms | 22.9 ms |
| `CPU 的` | 9 / 9 | 8 / 8 | — | — | 10.7 ms | 17.2 ms |
| `müller` | 4 / 4 | 3 / 3 | — | — | 10.3 ms | 16.9 ms |
| `spin_(lock\|unlock)_irqsave` | 16,019 / 16,000 | 3,455 / 3,456 | 14.7 ms | 23.5 ms | 118.2 ms | 224.1 ms |
| `static .*_probe\(` | 11,195 / 11,189 | 9,844 / 9,837 | 25.5 ms | 47.6 ms | 259.3 ms | 461.8 ms |
| `错误\|内存` | 1,970 / 1,960 | 189 / 187 | 11.9 ms | 14.7 ms | 16.1 ms | 31.8 ms |

</details>

<details>
<summary>大文件搜索（日志、单行 JSON）</summary>

**大文件搜索**默认支持单个文件最大 2 GiB。以下合成数据中，每个文件只有一处 `ConnectionTimeoutException`，查询耗时为索引就绪后返回全部结果的时间。

| 测试数据 | 缓存 | 建立索引：macOS | 建立索引：Windows | 区分大小写：macOS | 区分大小写：Windows | 忽略大小写：macOS | 忽略大小写：Windows |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| 14 个日志，共 2.05 GiB | 34.9 MB | 2.66 秒 | 3.01 秒 | 25.3 ms | 35.6 ms | 112.7 ms | 96.3 ms |
| 150 MiB 单行 JSON | 2.61 MB | 421 ms | 418 ms | 0.35 ms | 2.00 ms | 2.98 ms | 3.62 ms |

在上述两台机器上，每项预热一次后测 5 次，取中位数。查询包含匹配核对、排序和列表准备，不含输入防抖和界面绘制。合成数据重复度高，常见词和不含固定文字的正则可能需要读取更多内容。[测试方法、追加日志耗时及峰值内存](docs/performance.md#flit-code-search)（英文）。

</details>

## 安装

先安装 [Git](https://git-scm.com/)，再从[发布页](https://github.com/FleetingEcho/lazygitGo/releases)下载适合你系统的安装包。要使用 Jujutsu 仓库，还需安装 [jj](https://github.com/jj-vcs/jj)。

| 系统 | 安装包 |
| --- | --- |
| macOS | `.dmg`：Apple 芯片选 `-arm64`，Intel 选 `-amd64`，不带后缀的两种都能用（体积约大一倍） |
| Windows（AMD64、ARM64） | 安装程序 |
| Linux（AMD64、ARM64） | `.deb`（`sudo apt install ./lazygitgo_*.deb`）或压缩包 |

**macOS 首次打开。** 应用目前还没有经过 Apple 公证，macOS 可能提示无法验证或已损坏，实际并没有损坏。把它拖进“应用程序”后，到 **系统设置 → 隐私与安全性** 点击 **仍要打开**，或在终端执行一次 `xattr -cr /Applications/lazygitGo.app`。自己编译的应用不会弹出提示，见[从源码构建](#从源码构建)。

然后打开本地仓库，点击 **打开 SSH** 操作远程 Linux 仓库，点击 **打开容器** 操作 Docker 或 Podman 里的仓库（[详情（英文）](docs/guide.md#repositories-in-containers)），或在首页点击 **克隆**。在 Windows 上，WSL 里的仓库用它的 `\\wsl.localhost\...` 路径像本地文件夹一样打开（[详情（英文）](docs/guide.md#repositories-inside-wsl)）。在终端里用 `lazygitgo .` 可以在已运行的窗口中打开目录（[详情（英文）](docs/guide.md#open-a-repository-from-the-terminal)）。

> **兼容性。** 验证结论只适用于日志中记录的 Git 和 SSH 版本。**Git 2.32 目前尚未验证。** 详见[版本与能力验证范围（英文）](docs/verification.md#version-and-capability-evidence)。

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

Windows 无需安装 Make。把 `make` 换成 `.\make.cmd` 即可使用[全部 12 个目标](docs/guide.md#development-shortcuts)，包括自动测试改动包的 `test`。提交拉取请求前，Windows 运行 `.\make.cmd check full-test`，macOS 和 Linux 运行 `make check full-test`。

所有平台都可直接用 `go tool mygo dev` 启动，或用 `go tool mygo build` 构建（先运行一次 `go run ./scripts/containerhelper`，生成嵌入应用的容器辅助程序）。构建 Windows AMD64 安装包可用 `go tool mygo build -platform windows/amd64`。

新增的界面文字需用 `tr(...)` 包裹，并在 `internal/app/i18n*.go` 的每个语言目录中补充翻译。详见[开发](docs/guide.md#development)与[发布签名更新](docs/guide.md#publishing-signed-updates)（英文）。

**架构概览：** 应用使用 Go 开发，由 [MyGo](https://github.com/egoist/mygo) 渲染原生界面，Lazygit 提供 Git 命令层。界面负责发起任务并展示仓库快照；MyGo 的无窗口测试工具可以模拟点击、输入、焦点移动，并检查布局。

---

<p align="center">
  <a href="LICENSE">MIT 许可证</a> · 基于 <a href="https://github.com/egoist/mygo">MyGo</a> 和 <a href="https://github.com/jesseduffield/lazygit">Lazygit</a> 构建 ·
  <a href="https://github.com/FleetingEcho/lazygitGo/issues">问题反馈</a>
</p>
