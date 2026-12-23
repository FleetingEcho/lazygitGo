<p align="center">
  <img src="docs/icon.png" width="96" alt="lazygitGo icon">
</p>

<h1 align="center">lazygitGo</h1>

<p align="center">
  <strong>A lightning-fast, feature-rich native client for Git and Jujutsu.</strong>
</p>

<p align="center">
  <a href="https://github.com/FleetingEcho/lazygitGo/releases"><img alt="Release" src="https://img.shields.io/github/v/release/FleetingEcho/lazygitGo?display_name=tag&color=2f81f7"></a>
  <a href="LICENSE"><img alt="License: MIT" src="https://img.shields.io/badge/license-MIT-3fb950"></a>
  <img alt="Platforms" src="https://img.shields.io/badge/platform-macOS%20%7C%20Windows%20%7C%20Linux-8957e5">
  <img alt="Go" src="https://img.shields.io/badge/built%20with-Go-00add8">
</p>

<p align="center">
  <a href="https://github.com/FleetingEcho/lazygitGo/releases"><b>Download</b></a> ·
  <a href="#install">Install</a> ·
  <a href="#what-you-can-do">Features</a> ·
  <a href="#keyboard-first">Shortcuts</a> ·
  <a href="docs/guide.md">Guide</a> ·
  <a href="README-CN.md">简体中文</a>
</p>

<p align="center">
  <img src="docs/demo/demo.gif" alt="lazygitGo in use">
</p>

## Why lazygitGo?

lazygitGo is a native desktop client for Git and Jujutsu that stays quick and light on very large repositories. It opens the Linux kernel (1.5 million commits) in 25 ms on macOS and about 120 ms on Windows, holding under 100 MB. Beside the usual staging, branches and history it adds what you want to *see*: the commit graph, line-by-line staging, conflict resolution next to the diff and pull request review, with a code editor and terminal in the same window.

**Workbench** manages every Git project on your machine from one page: all your repositories with their worktrees and branches, searched, filtered and compared at a glance, without opening them one by one. Pick a group and switch from **Repositories** to **Timeline** to search commits across that group and review a diff in place.

It is built on [Lazygit](https://github.com/jesseduffield/lazygit)'s Git command layer, so the operations are ones you already trust. [Jujutsu (jj)](https://github.com/jj-vcs/jj) repositories open in the same window.

| Feature | Description |
| --- | --- |
| 🗂️ **Workbench** | One page for every repository on your machine, with its linked worktrees and branches in a sortable table or a tree. Search by name, branch, folder, ticket number, commit hash or a nickname of your own, filter by changes, upstream or last commit, and see status, ahead and behind in one column. Open any of them in a tab, the editor or a terminal from its right-click menu. Scan a folder to add everything under it. It refreshes quietly in the background, and a linked worktree's status is read only when you need it, so a large collection stays smooth. |
| 🎯 **Precise commits** | Stage, unstage, discard or stash individual lines across hunks. The rest of your changes stay untouched. |
| 🥋 **Jujutsu too** | Read and change `.jj` and colocated repositories: working-copy changes, rewrites, bookmarks and the operation log. A colocated repository switches between jj and Git. |
| 🌳 **Visual history** | Follow the commit graph and file history. Cherry-pick, squash, fix up, drop and reorder commits in batches. |
| 🧩 **Safer conflicts** | Resolve each hunk beside the diff with Keep HEAD, Take Incoming or Both, compare Base, Current and Incoming, edit the result, and undo or reset before staging. |
| 🔀 **Review PRs in the app** | List and filter pull and merge requests, then read their discussions, diffs and checks in the app. |
| 🏢 **Your own Git host** | GitHub, GitLab, Bitbucket, Gitea / Forgejo and Gerrit, including GitHub Enterprise, self-managed GitLab, Bitbucket Data Center and Codeberg. One form holds the server, project, issue links and web address, and **Test connection** checks it. |
| 🪝 **Hooks** | Check a push, a commit or a branch deletion before it happens, in the app and, once installed as Git hooks, on the command line: secrets, large files, message format, protected branches, a co-author policy, or your own rule or command. An AI can write them from a prompt you copy. |
| 🔎 **Powerful filters** | One filter for Graph, History and Branches: author, co-author, path, time, base, and how history is walked. Saved filters, and the same filter on tags, stashes, worktrees, submodules, the reflog and pull requests. |
| 🛟 **Recovery built in** | Reflog, a durable Safety Journal and per-file conflict recovery. Risky actions explain themselves and ask first. |
| 🔍 **[Flit code search](#flit-code-search)** | Search local and SSH code with plain text or regular expressions. Flit updates its index as you or an AI assistant edit files. |
| 💻 **One workspace** | A code editor, search, terminal and SSH workspaces sit beside your repository tabs. |
| 🐧 **WSL on Windows** | Open a folder inside WSL and Git runs in that distribution, with its own identity, signing, SSH keys, credential helper and hooks ([details](docs/guide.md#repositories-inside-wsl)). |
| 🪶 **Light on memory** | A native Go app, not a browser shell. It holds under 100 MB after opening the Linux kernel repository, and a million-commit history stays in the hundreds of megabytes. See [Performance](#performance). |
| 🌏 **Your language** | The whole interface is translated into seven languages: English, 简体中文, 繁體中文, 日本語, **한국어 (Korean, new)**, Español and Français. Switch any time in **Settings → Appearance**. |

### What Lazygit does for us

lazygitGo uses [Lazygit](https://github.com/jesseduffield/lazygit) as a Go library for Git work. Its terminal interface is not used; the window, graph, filters, hooks and everything you see are lazygitGo's own.

| Where | What comes from Lazygit | What you get |
| --- | --- | --- |
| Changes and commits | Stage, unstage, discard, commit, amend, fixup and revert | Everyday operations that Lazygit users already rely on |
| Line-by-line staging | Patch parsing and rewriting | Exactly the chosen lines are staged or discarded |
| History editing | Interactive rebase: reword, squash, drop, reorder, author and co-author changes | Rewrites without writing a rebase TODO by hand |
| Branches, tags, remotes | Checkout, merge, fast-forward, push, pull and fetch | One well-used command path for risky steps |
| Stash, worktrees, submodules | Their create, apply and delete commands | The same behaviour as in Lazygit |
| Reading the repository | Commit, branch and remote loaders, repository paths and Git version checks | A proven base, tuned here for very large repositories |

## Performance

We measured Linux kernel checkouts on two machines. After one warm-up run, we took the median of five runs with a warm cache.

| | macOS | Windows |
| --- | --- | --- |
| Machine | MacBook, Apple M3 Pro (12 cores, 18 GB), macOS 27.2.1 | PC, AMD Ryzen 7 9800X3D (8 cores, 32 GB), Windows 11 |
| lazygitGo | `2811a02c`; Flit `7994e33e` | `bd6f4a4a`; memory table `584821ae`; Flit `7994e33e` |
| Git, Go | 2.56.0, 1.27.3 | 2.51.0, 1.27.3 |
| Kernel commit | `ce2a5e4ba8a6` (1,513,565 commits, 97,555 tracked files) | `204d9a62039b` (1,528,142 commits, 98,139 tracked files) |
| Commit-graph | `git commit-graph write --reachable` | `git commit-graph write --reachable` |

The two columns differ in lazygitGo version and kernel commit as well as in system, so they do not compare the systems alone.

**What is timed.** The time from asking lazygitGo's repository layer for the data to having it parsed and ready to show. Most of it is Git's own time, because lazygitGo runs the `git` command and parses its output. Drawing the window is not included.

| Step | macOS | Windows |
| --- | ---: | ---: |
| Open the repository | 25 ms | 121 ms |
| Load the first 300 commits in History | 31 ms | 113 ms |
| Scroll to the next 300 commits | 31 ms | 114 ms |
| Load 300 commits at depth 5,000 | 140 ms | 267 ms |
| Search commit messages | 64 ms | 75 ms |
| Load the newest commit, its files and the first file’s diff | 165 ms | 270 ms |
| Open the Graph (300 commits in topological order, first open) | 726 ms | 1.02 s |
| Load the first 300 commits for `Makefile` | 150 ms | 263 ms |

Git may need to walk the entire history to order the Graph or to list a file’s history under all its names. The file history drawer shows results for the current path first, then updates the list in the background once the earlier names are traced.

**Memory.** The same repository, driven through the app's own pages in a test window with the app's garbage-collector setting (`GOGC=50`). *RAM* is what the status bar shows: the memory the lazygitGo process itself holds (Go heap, stacks and runtime). The `git` processes it starts are separate and are not counted.

| Step | macOS | Windows |
| --- | ---: | ---: |
| Overview, with contributors and activity | 88 MB | 31 MB |
| Repository open (Code page, last file restored) | 96 MB | 79 MB |
| History, first page | 99 MB | 88 MB |
| History scrolled to 351,200 commits | 142 MB | 117 MB |
| History scrolled to 851,200 commits | 142 MB | 118 MB |
| After leaving History for Code | 103 MB | 90 MB |

Reading more history never starts over: each page reads only the commits after the ones shown. Leaving History or the Graph stops the read at once, keeps the newest 1,000 rows and gives the rest back, so the memory drops within seconds instead of staying at the scrolled depth.

[Benchmark method and earlier results](docs/performance.md#opening-a-very-large-repository).

### Flit code search

**Flit** is lazygitGo’s built-in Go search engine. It uses trigram lists for ordinary files and 1 MiB blocks for text over 8 MiB. Results from ordinary files can appear while Flit finishes searching large files. [How Flit works](docs/flit.md)

**Linux kernel worktree.**

| | macOS | Windows |
| --- | ---: | ---: |
| Kernel commit | `ce2a5e4ba8a6` | `204d9a62039b` |
| Files indexed (11 of them large) | 97,402 | 98,091 |
| All indexes ready | 14.17 s | 21.3 s |
| Index size, with manifest and block indexes | 103.6 MB | 100.8 MB |

Only `prompt` ignored case in this table.

| Query | Matches (macOS / Windows) | Files (macOS / Windows) | First 500: macOS | First 500: Windows | All results: macOS | All results: Windows |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| `spin_lock_irqsave` | 15,920 / 16,000 | 3,444 / 3,456 | 14.8 ms | 23.5 ms | 126.6 ms | 271.1 ms |
| `dma_alloc_coherent` | 2,028 / 2,010 | 852 / 849 | 37.7 ms | 81.6 ms | 70.8 ms | 169.2 ms |
| `TODO` | 6,425 / 6,467 | 3,184 / 3,201 | 143.9 ms | 270.4 ms | 1,482.7 ms | 3,224.4 ms |
| `prompt` | 1,120 / 1,118 | 331 / 329 | 345.5 ms | 597.0 ms | 452.1 ms | 796.3 ms |

**Large-file search** supports files up to 2 GiB each by default. Each synthetic file below contains one occurrence of `ConnectionTimeoutException`. Query times cover all results with the index ready.

| Fixture | Cache | Build: macOS | Build: Windows | Match case: macOS | Match case: Windows | Ignore case: macOS | Ignore case: Windows |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| 14 logs, 2.05 GiB total | 34.9 MB | 2.53 s | 2.90 s | 25.2 ms | 34.2 ms | 110.3 ms | 95.8 ms |
| 150 MiB single-line JSON | 2.61 MB | 394 ms | 405 ms | 0.26 ms | 1.57 ms | 2.92 ms | 4.09 ms |

Medians of five runs after one warm-up on the machines above. Queries include verification, ranking and list preparation, excluding typing delay and rendering. These synthetic files are repetitive. Frequent terms and regexes can require much more I/O. [Method, append latency and peak memory on macOS](docs/performance.md#flit-code-search)

## Install

Install [Git](https://git-scm.com/), then download the package for your system from the [releases page](https://github.com/FleetingEcho/lazygitGo/releases). For Jujutsu repositories, also install [jj](https://github.com/jj-vcs/jj).

| System | Package |
| --- | --- |
| macOS | `.dmg`: `-arm64` for Apple silicon, `-amd64` for Intel, or the one with no suffix for both (about twice the size) |
| Windows (AMD64, ARM64) | setup executable |
| Linux (AMD64, ARM64) | `.deb` (`sudo apt install ./lazygitgo_*.deb`) or archive |

**macOS first launch.** The app is not yet notarized, so macOS may say it cannot be verified or is damaged. It is not damaged. Drag it to Applications, then choose **Open Anyway** in **System Settings → Privacy & Security**, or run `xattr -cr /Applications/lazygitGo.app` once. A build you make yourself shows no prompt: see [Build from source](#build-from-source).

Then open a local repository, choose **Open SSH** for a remote Linux one, or **Clone** on Home. On Windows, a repository inside WSL opens like any local folder, from its `\\wsl.localhost\...` path ([details](docs/guide.md#repositories-inside-wsl)). From a terminal, `lazygitgo .` opens a folder in the running window ([details](docs/guide.md#open-a-repository-from-the-terminal)).

## Built for AI-assisted work

When an AI writes part of your code, the Git client is where you check it, reshape it and take it back. lazygitGo has no built-in model and sends nothing to any service. It gives you the controls an AI workflow needs:

- **Hooks** check a **push**, a **commit** or a **branch deletion** before it happens — notify, ask first or block. About twenty built-in checks: secrets and key files, conflict markers, large files, `wip` commits, commit message format, protected branches and more.
- **Your own rules** with a regex, globs, words, an expression (`total > 20 && !newBranch`) or your own command, so a linter or a test run can gate a commit.
- **Let an AI write them.** *Copy AI prompt* teaches any model every field and target; paste the JSON it returns into *Import hooks*. Nothing is added until it is checked, and **Test hooks** runs them on the current branch first.
- **In the app, and in Git too.** Install hooks as real Git hooks so `git commit` and `git push` from you, a script or an agent are checked as well. `--no-verify` still skips Git hooks, so protect important branches on the server too.

> **Compatibility.** Verification is tied to the Git and SSH versions in its logs. **Git 2.32 has not been verified.** See [version and capability evidence](docs/verification.md#version-and-capability-evidence).

## What you can do

### Commit exactly what you mean

- Stage, unstage, discard or stash single lines and hunks, and edit code right inside the diff. Be warned before committing a private key or a very large file, or run your own [hooks](#built-for-ai-assisted-work) before every commit and push.
- Collect files, hunks or lines from old commits into a **Custom Patch**, or send changes to another worktree. Apply and export patch and mailbox files.

### Understand history

- The commit list and branch graph with filters for message, author, path, time and the changed code itself; history of selected lines, file history that follows renames, blame, bisect and Compare refs.
- Press an author or a contributor for their photo, email and share of the history, and count their commits over any period.

### Reshape history safely

- Reword, squash, fixup, drop, reorder, cherry-pick and revert one commit or many, and change authors or dates — with a review of what each rewrite disturbs before anything changes.
- `rebase --onto`, a real Rebase TODO editor, stacked-branch pushes, and moving unpushed commits off the wrong branch.

### Branches, tags, stashes and worktrees

- See before merging whether it can fast-forward and which files would conflict; batch actions everywhere.
- Manage remotes, submodules and linked worktrees, and clone in full, blobless, treeless or shallow form.

### Resolve conflicts and recover

- A side-by-side resolver with Base, Current and Incoming, a guided mode and checks before you continue.
- Undo, redo, the Reflog, an optional **Safety Journal** with restore points, and per-file conflict recovery.

### Work with Jujutsu

- Open `.jj` and colocated repositories and switch a colocated one between jj and Git from the title bar.
- Describe, commit, rebase, squash, split and push bookmarks, down to single hunks and lines. Over SSH, only colocated repositories open with [limits](docs/guide.md#jj-repositories).

### Review pull requests on your own Git host

- List, filter and read pull and merge requests with their discussions, diffs and checks. The review is read-only.
- GitHub, GitLab, Bitbucket, Gitea, Forgejo and Gerrit, self-hosted servers included. Tokens stay in the system keychain; Gerrit changes are read through the built-in REST client, no Gerrit CLI required.

### Code without leaving the app

- An editor with language servers, formatting and Markdown preview; content search through a Flit index.
- A terminal docked on any side, and SSH workspaces where Git, files, search and terminals run on the remote Linux host.

### See the state at a glance

- The repository Overview shows contributors, a commit heat map, code changes and branch health. For activity across repositories, use **Workbench → Timeline**.
- A Command Palette (`Ctrl/Cmd+Shift+P`) for commands, branches, commits, files and repositories, and a log of every Git command.

### Automate and customize

- Custom commands with placeholders and shortcuts, rebindable keys and custom colour themes.
- Seven interface languages: English, 简体中文, 繁體中文, 日本語, 한국어, Español and Français. A searchable user guide sits in the status bar.

Every workflow is described in the [guide](docs/guide.md).

## Keyboard first

Press `?` for help on the current panel and `F1` for the searchable shortcut reference. Uppercase means **Shift + letter**. Git keys follow the focused panel, and text fields keep normal typing.

| Keys | Action |
| --- | --- |
| `Ctrl/Cmd+Shift+P` | Command Palette (`@` `#` `/` `~` `!` modes) |
| `Space` | Stage or unstage, including selected diff lines |
| `c` / `Ctrl+Enter` | Compose in the commit form / submit a commit |
| `p` / `P` | Pull / push |
| `z` / `Z` | Undo / redo eligible operations |
| `Ctrl+P` / `Ctrl+Shift+F` | Quick open / search contents in Editor |

[All shortcuts →](docs/guide.md#keyboard)

## Safety by design

- Consequential actions explain themselves and ask first. Force push uses a lease.
- History edits and recovery use **compare-and-swap** checks, so a stale view is refused instead of overwriting newer work.
- Check commands and `AssistCommand` helpers are **trusted local commands, not a sandbox**. Nothing runs unless you configure it.

Details: [operation recovery, history and assisted review](docs/guide.md#operation-recovery-history-and-assisted-review).

## Documentation

| | |
| --- | --- |
| [Guide](docs/guide.md) | Common workflows, Command Palette, Overview, recovery, shortcuts, development |
| [Verification](docs/verification.md) | CI matrix, tested Git versions and their limits |
| [Performance](docs/performance.md) | Large-repository refresh behaviour and measurements |
| [Release notes](docs/releases/) | What changed in each version |

## Build from source

Requires Go **1.27.3** and Git. On Linux, packages use GTK 3 and AppIndicator.

```sh
git clone https://github.com/FleetingEcho/lazygitGo.git
cd lazygitGo
```

**Windows** — Double-click [make.cmd](make.cmd) in the repository root to start development mode, or use PowerShell or Command Prompt. The first run downloads Go dependencies. Keep the terminal open for live reload.

```powershell
.\make.cmd
.\make.cmd help
.\make.cmd build
.\make.cmd test PKG=./internal/app RUN=Theme
```

**macOS and Linux** — Run `make` for live reload, `make help` to list commands and `make build` to build into `build/`.

Windows supports [all 12 targets](docs/guide.md#development-shortcuts) without installing Make. Replace `make` with `.\make.cmd`, including for `test` to test changed packages. Before opening a pull request, run `.\make.cmd check full-test` on Windows or `make check full-test` on macOS and Linux.

You can also use `go tool mygo dev` and `go tool mygo build` on all platforms. Use `go tool mygo build -platform windows/amd64` for a Windows AMD64 installer.

New UI strings go through `tr(...)` and need a translation in every catalog under `internal/app/i18n*.go`. See [Development](docs/guide.md#development) and [Publishing signed updates](docs/guide.md#publishing-signed-updates).

**Architecture in brief:** the app is written in Go. [MyGo](https://github.com/egoist/mygo) renders the native UI, and Lazygit provides the Git command layer. Views schedule work and display repository snapshots, and MyGo's headless tester drives clicks, typing, focus and layout in tests.

---

<p align="center">
  <a href="LICENSE">MIT License</a> · Built with <a href="https://github.com/egoist/mygo">MyGo</a> and <a href="https://github.com/jesseduffield/lazygit">Lazygit</a> ·
  <a href="https://github.com/FleetingEcho/lazygitGo/issues">Report an issue</a>
</p>
