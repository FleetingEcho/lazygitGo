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
  <a href="#lazygitgo-and-lazygit">lazygitGo and Lazygit</a> ·
  <a href="#features">Features</a> ·
  <a href="#keyboard-first">Shortcuts</a> ·
  <a href="docs/guide.md">Guide</a> ·
  <a href="README-CN.md">简体中文</a>
</p>

<p align="center">
  <img src="docs/demo/demo.gif" alt="lazygitGo in use">
</p>

## What is lazygitGo?

A native desktop client for Git and [Jujutsu (jj)](https://github.com/jj-vcs/jj) that stays quick and light on very large repositories: it opens the Linux kernel (1.5 million commits) in 25 ms on macOS and about 120 ms on Windows, holding under 100 MB.

You get the commit graph, line-by-line staging, conflict resolution next to the diff and pull request review, with a code editor and terminal in the same window.

## lazygitGo and Lazygit

[Lazygit](https://github.com/jesseduffield/lazygit) is a popular terminal interface for Git. **lazygitGo is a separate desktop app that uses Lazygit's code as a Go library to carry out many Git operations.** It does not show or wrap Lazygit's terminal interface, and you do not need to install Lazygit.

```text
lazygitGo          the window and every feature you see
  ├─ Lazygit       Go library, compiled in: staging, history rewriting, branches, stashes …
  └─ git           the Git installed on your system, run by both
```

| Area | From Lazygit | Written by lazygitGo |
| --- | --- | --- |
| Changes and commits | Stage, unstage, discard, amend, fixup, revert | Status reading, new commits, the diff view and editor |
| Line-by-line staging | Patch parsing and rewriting | Selecting lines across hunks, Custom Patch |
| History rewriting | Interactive rebase (reword, squash, drop, reorder, authors), cherry-pick | Preview of what a rewrite disturbs, Rebase TODO editor, undo and Safety Journal |
| Branches and sync | Checkout, merge, fast-forward, rename, fetch, pull | Push, batch actions, merge previews, confirmations |
| Stashes, worktrees, submodules, tags | Their core Git commands | The pages, filters and Workbench |
| Reading the repository | Loaders for commits, branches, tags, stashes, remotes and worktrees | Graph drawing, file history, blame, bisect, large-repository tuning |
| Everything else | — | The window, hooks, pull request review, Flit search, terminal, SSH, WSL |

Jujutsu repositories are handled by `jj` itself, not by Lazygit.

## Features

| Area | What you can do |
| --- | --- |
| 🗂️ **Workbench** | See every repository on your machine, with its worktrees and branches, on one page. Search, filter and compare them without opening each one; **Timeline** searches commits across a group. |
| 🎯 **Commit precisely** | Stage, unstage, discard or stash single lines and hunks, and edit code inside the diff. A private key or very large file is flagged before you commit. |
| 🌳 **Understand history** | Commit graph, filters by message, author, path, time or changed code, history of selected lines, file history that follows renames, blame, bisect and Compare refs. |
| ✂️ **Reshape history** | Reword, squash, fixup, drop, reorder, cherry-pick and revert, one commit or many; change authors and dates; `rebase --onto`, stacked-branch pushes, and moving unpushed commits to the right branch. |
| 🌿 **Branches and more** | See before merging whether it fast-forwards and which files would conflict. Manage tags, stashes, remotes, submodules and linked worktrees; clone full, blobless, treeless or shallow. |
| 🧩 **Conflicts and recovery** | Resolve beside the diff with Base, Current and Incoming. Undo, redo, Reflog, an optional **Safety Journal** and per-file conflict recovery. |
| 🔀 **Pull requests** | Read, review and merge on GitHub, GitLab, Gitea / Forgejo and Gerrit, open new requests on the first three and push for review on Gerrit; Bitbucket is read-only. Self-hosted servers included. Tokens stay in the system keychain. |
| 🗂️ **Issues** | List, search and read a project's issues on GitHub, GitLab and Gitea / Forgejo; comment, close, reopen and create them. |
| 🔍 **[Flit code search](#flit-code-search)** | Plain text or regular expressions across local and SSH code; the index updates as you or an AI assistant edit. |
| 💻 **One workspace** | Editor with language servers, formatting and Markdown preview; a terminal on any side; SSH workspaces that work on the remote Linux host, with code search by Flit. |
| 🥋 **Jujutsu** | Open `.jj` and colocated repositories: describe, commit, rebase, squash, split and push bookmarks ([limits over SSH](docs/guide.md#jj-repositories)). |
| 🐧 **WSL on Windows** | Git runs inside the distribution, with its own identity, SSH keys, credential helper and hooks ([details](docs/guide.md#repositories-inside-wsl)). |
| 🎛️ **Make it yours** | Command Palette, custom commands, rebindable keys, colour themes, and seven languages: English, 简体中文, 繁體中文, 日本語, 한국어, Español and Français. |

Every workflow is described in the [guide](docs/guide.md).

## Built for AI-assisted work

When an AI writes part of your code, the Git client is where you check it, reshape it and take it back. lazygitGo has no built-in model and sends nothing to any service.

| Hooks | |
| --- | --- |
| **When** | Before a push, a commit or a branch deletion: notify, ask first or block |
| **Built-in checks** | About twenty: secrets and key files, conflict markers, large files, `wip` commits, message format, protected branches and more |
| **Your own rules** | A regex, globs, words, an expression (`total > 20 && !newBranch`) or your own command, such as a linter or test run |
| **Written by AI** | *Copy AI prompt*, paste the returned JSON into *Import hooks*, then **Test hooks** on the current branch |
| **Outside the app** | Install them as Git hooks so scripts and agents are checked too. `--no-verify` still skips them, so protect important branches on the server |

## Performance

We measured Linux kernel checkouts on two machines. After one warm-up run, we took the median of five runs with a warm cache.

<details>
<summary>Test environment (machines, versions, kernel commits)</summary>

| | macOS | Windows |
| --- | --- | --- |
| Machine | MacBook, Apple M3 Pro (12 cores, 18 GB), macOS 27.2.1 | PC, AMD Ryzen 7 9800X3D (8 cores, 32 GB), Windows 11 |
| lazygitGo | `2811a02c`; Flit `6f896f34` with the `FLT3` index changes | `bd6f4a4a`; memory table `584821ae`; Flit `0aa002bc` |
| Git, Go | 2.56.0, 1.27.3 | 2.51.0, 1.27.3 |
| Kernel commit | `ce2a5e4ba8a6` (1,513,565 commits, 97,555 tracked files); Flit `19ccdec18fd3` (98,370 tracked files) | `204d9a62039b` (1,528,142 commits, 98,139 tracked files) |
| Commit-graph | `git commit-graph write --reachable` | `git commit-graph write --reachable` |

The two columns differ in lazygitGo version and kernel commit as well as in system, so they do not compare the systems alone.

</details>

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
| Index format | `FLT3` | `FLT3` |
| Kernel commit | `19ccdec18fd3` | `204d9a62039b` |
| Files indexed (11 of them large) | 98,218 | 98,091 |
| All indexes ready | 12.67 s | 19.3 s |
| Index size, with manifest and block indexes | 123.0 MB | 119.6 MB |

<details>
<summary>Query times</summary>

The first three queries and the last three, which are regular expressions, match case. The others ignore it. The machines and kernel commits differ, so the columns do not compare the systems alone. A dash means fewer than 500 matches.

On the same Mac and checkout, the first engine (`FLT1`) took 3.8–4.6 s for the Chinese and mixed queries and 1.76 s for `properties`. On the same Windows PC and kernel commit, `FLT1` took 3.22 s for `TODO`, which now takes 218.4 ms.

| Query | Matches (macOS / Windows) | Files (macOS / Windows) | First 500: macOS | First 500: Windows | All results: macOS | All results: Windows |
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
<summary>Large-file search (logs, single-line JSON)</summary>

**Large-file search** supports files up to 2 GiB each by default. Each synthetic file below contains one occurrence of `ConnectionTimeoutException`. Query times cover all results with the index ready.

| Fixture | Cache | Build: macOS | Build: Windows | Match case: macOS | Match case: Windows | Ignore case: macOS | Ignore case: Windows |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| 14 logs, 2.05 GiB total | 34.9 MB | 2.66 s | 3.01 s | 25.3 ms | 35.6 ms | 112.7 ms | 96.3 ms |
| 150 MiB single-line JSON | 2.61 MB | 421 ms | 418 ms | 0.35 ms | 2.00 ms | 2.98 ms | 3.62 ms |

Medians of five runs after one warm-up on the machines above. Queries include verification, ranking and list preparation, excluding typing delay and rendering. These synthetic files are repetitive. Frequent terms, and regexes without fixed text, can require much more I/O. [Method, append latency and peak memory](docs/performance.md#flit-code-search)

</details>

## Install

Install [Git](https://git-scm.com/), then download the package for your system from the [releases page](https://github.com/FleetingEcho/lazygitGo/releases). For Jujutsu repositories, also install [jj](https://github.com/jj-vcs/jj).

| System | Package |
| --- | --- |
| macOS | `.dmg`: `-arm64` for Apple silicon, `-amd64` for Intel, or the one with no suffix for both (about twice the size) |
| Windows (AMD64, ARM64) | setup executable |
| Linux (AMD64, ARM64) | `.deb` (`sudo apt install ./lazygitgo_*.deb`) or archive |

**macOS first launch.** The app is not yet notarized, so macOS may say it cannot be verified or is damaged. It is not damaged. Drag it to Applications, then choose **Open Anyway** in **System Settings → Privacy & Security**, or run `xattr -cr /Applications/lazygitGo.app` once. A build you make yourself shows no prompt: see [Build from source](#build-from-source).

Then open a local repository, choose **SSH or Docker** for a remote Linux one or one in a Docker or Podman container ([details](docs/guide.md#repositories-in-containers)), or **Clone** on Home. On Windows, a repository inside WSL opens like any local folder, from its `\\wsl.localhost\...` path ([details](docs/guide.md#repositories-inside-wsl)). From a terminal, `lazygitgo .` opens a folder in the running window ([details](docs/guide.md#open-a-repository-from-the-terminal)).

> **Compatibility.** Verification is tied to the Git and SSH versions in its logs. **Git 2.32 has not been verified.** See [version and capability evidence](docs/verification.md#version-and-capability-evidence).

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

You can also use `go tool mygo dev` and `go tool mygo build` on all platforms, after `go run ./scripts/containerhelper` (the helper embedded for containers). Use `go tool mygo build -platform windows/amd64` for a Windows AMD64 installer.

New UI strings go through `tr(...)` and need a translation in every catalog under `internal/app/i18n*.go`. See [Development](docs/guide.md#development) and [Publishing signed updates](docs/guide.md#publishing-signed-updates).

**Architecture in brief:** the app is written in Go. [MyGo](https://github.com/egoist/mygo) renders the native UI, and Lazygit provides the Git command layer. Views schedule work and display repository snapshots, and MyGo's headless tester drives clicks, typing, focus and layout in tests.

---

<p align="center">
  <a href="LICENSE">MIT License</a> · Built with <a href="https://github.com/egoist/mygo">MyGo</a> and <a href="https://github.com/jesseduffield/lazygit">Lazygit</a> ·
  <a href="https://github.com/FleetingEcho/lazygitGo/issues">Report an issue</a>
</p>
