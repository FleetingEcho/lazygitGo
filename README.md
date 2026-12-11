<p align="center">
  <img src="docs/icon.png" width="96" alt="lazygitGo icon">
</p>

<h1 align="center">lazygitGo</h1>

<p align="center">
  <strong>A native desktop Git client with Lazygit's engine, a visual history, and a built-in code editor.</strong>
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
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/graph.png">
    <source media="(prefers-color-scheme: light)" srcset="docs/screenshots/graph.png">
    <img src="docs/screenshots/graph.png" alt="lazygitGo Graph: contributors, commit activity, languages, branch health, code changes and the working tree">
  </picture>
</p>

## Why lazygitGo?

[Lazygit](https://github.com/jesseduffield/lazygit) is fast because you never
leave the keyboard. A graphical client is easier when you need to *see* a
history, a conflict, or a diff. lazygitGo gives you both: Lazygit's Git
command layer, wrapped in a native window with visual tools where they help.

|  |  |
| --- | --- |
| 🎯 **Precise commits** | Stage, unstage, discard or stash individual lines across hunks. The rest of your changes stay untouched. |
| 🌳 **Visual history** | Follow the commit graph and file history. Cherry-pick, squash, fix up, drop and reorder commits in batches. |
| 🧩 **Safer conflicts** | Resolve each hunk beside the diff with Keep HEAD, Take Incoming or Both, compare Base, Current and Incoming, edit the result, and undo or reset before staging. |
| 🔀 **Review PRs in the app** | List and filter pull and merge requests, then read their discussions, diffs and checks in the app. |
| 🏢 **Your own Git host** | GitHub, GitLab, Bitbucket and Gitea / Forgejo, including GitHub Enterprise, self-managed GitLab, Bitbucket Data Center and Codeberg. One form holds the server, project, issue links and web address, and **Test connection** checks it. |
| 🛟 **Recovery built in** | Reflog, a durable Safety Journal and per-file conflict recovery. Risky actions explain themselves and ask first. |
| 💻 **One workspace** | A code editor, search, terminal and SSH workspaces sit beside your repository tabs. |
| 🌏 **Your language** | The whole interface is translated into six languages: English, 简体中文, 繁體中文, 日本語, Español and Français. Switch any time in **Settings → Appearance**. |

## Performance

Opening and browsing a very large history, measured on the Linux kernel
repository (1,509,958 commits, 97,399 files, `.git` 6.7 GB), which anyone can
clone and repeat. Times are medians of five runs on a warm cache.

**What is timed.** The time from asking lazygitGo's repository layer for the
data to having it parsed and ready to show. That is almost entirely Git
itself: lazygitGo runs the `git` command and parses its output. The window's
drawing time is not included. The last column is plain `git` running the
comparable command alone, so you can see how little lazygitGo adds.

| Step | lazygitGo | `git` alone |
| --- | ---: | ---: |
| Open the repository | 46 ms | n/a |
| First page of commits (History) | 47 ms | 60 ms |
| Scroll to the next page | 51 ms | n/a |
| Page at depth 5,000 | 101 ms | 44 ms |
| Search commit messages | 43 ms | n/a |
| Commits, files and diff of the newest commit | 110 ms | n/a |
| Open the Graph (every parent after its children) | 0.71 s | 0.76 s |
| File history, first 300 commits (the drawer opens with these) | 115 ms | 79 ms |
| File history following renames (replaces the list when done) | 1.1 s | 1.1 s |

Where lazygitGo is slower than `git` alone, it asks Git for more per commit than the
bare command does (parents, refs, authors, dates) and parses it. The Graph and the rename-following file history cost
what Git costs: they walk the history, and a file with a long history takes
far longer (`drivers/extcon/devres.c` took 146 s in Git itself), which is why the
file history shows the quick list first and swaps in the followed one in the background.

Tested with lazygitGo commit `4d0ba8f2`, Git 2.56.0 and a MacBook with an Apple M3 Pro (12 cores,
18 GB), after `git commit-graph write --reachable`. [How these were measured, and how to
repeat them](docs/performance.md#opening-a-very-large-repository).

## Install

Install [Git](https://git-scm.com/), then download the package for your system from the [releases page](https://github.com/FleetingEcho/lazygitGo/releases).

| System | Package |
| --- | --- |
| macOS | `.dmg`: `-arm64` for Apple silicon, `-amd64` for Intel, or the one with no suffix for both (about twice the size) |
| Windows (AMD64, ARM64) | setup executable |
| Linux (AMD64, ARM64) | `.deb` (`sudo apt install ./lazygitgo_*.deb`) or archive |

**macOS first launch.** The app is not yet notarized, so macOS may say it cannot be verified or is damaged. It is not damaged. Drag it to Applications, then choose **Open Anyway** in **System Settings → Privacy & Security**, or run `xattr -cr /Applications/lazygitGo.app` once. A build you make yourself shows no prompt: see [Build from source](#build-from-source).

Then open a local repository, choose **Open SSH** for a remote Linux one, or **Clone** on Home. From a terminal, `lazygitGo .` opens a folder in the running window ([details](docs/guide.md#open-a-repository-from-the-terminal)). [ripgrep](https://github.com/BurntSushi/ripgrep) is optional and speeds up content search.

> **Compatibility.** Verification is tied to the Git and SSH versions in its logs. **Git 2.32 has not been verified.** See [version and capability evidence](docs/verification.md#version-and-capability-evidence).

## What you can do

- **Commit exactly what you mean.** Line-level staging, unified, side-by-side and image diffs, Custom Patch, and Change Courier to copy a patch to another worktree.
- **Understand history.** Commit graph, file history, blame in a tab or the editor, bisect, Compare refs, Reflog, Branches and Worktrees pages.
- **Reshape it safely.** Reword, squash, fixup, drop, reorder, edit an older commit, rebase `--onto`, a real Rebase TODO editor, and Undo that goes beyond commits.
- **Resolve conflicts where you review diffs.** A side-by-side resolver, guided mode, continue preflight checks, and durable recovery of each file's original conflict.
- **See the state at a glance.** Overview, contributors, commit heat map, branch health, Command Palette (`Ctrl/Cmd+Shift+P`), Activity Center and a Command Log of every Git command.
- **Code without leaving Git.** Editor with language servers, fzf quick open, content search (Zoekt, ripgrep or built-in), a docked terminal and SSH workspaces on a remote Linux host.
- **Review pull requests and use your own Git host.** Read-only in-app review for GitHub, GitLab, Bitbucket, Gitea and Forgejo, including self-hosted servers. Tokens stay in the system keychain.
- **Automate and customize.** Agent tasks in isolated worktrees with a local CLI/RPC, custom commands, 20 colour palettes and six interface languages: English, 简体中文, 繁體中文, 日本語, Español and Français.

Every workflow is described in the [guide](docs/guide.md).

## Screenshots

<table>
  <tr>
    <td colspan="2" align="center"><a href="docs/screenshots/overview.png"><img src="docs/screenshots/overview.png" alt="Overview: contributors, commit activity, languages, branch health and the working tree" width="50%"></a><br><sub>Overview</sub></td>
  </tr>
  <tr>
    <td width="50%"><a href="docs/screenshots/changes.png"><img src="docs/screenshots/changes.png" alt="Changes: staged and unstaged files, a commit box and a side-by-side diff"></a><br><sub>Changes</sub></td>
    <td width="50%"><a href="docs/screenshots/history.png"><img src="docs/screenshots/history.png" alt="History with the commit list, changed files and a side-by-side diff"></a><br><sub>History</sub></td>
  </tr>
  <tr>
    <td width="50%"><a href="docs/screenshots/graph.png"><img src="docs/screenshots/graph.png" alt="Commit graph with changed files and diff"></a><br><sub>Commit graph</sub></td>
    <td width="50%"><a href="docs/screenshots/branches.png"><img src="docs/screenshots/branches.png" alt="Branches: local and remote lists, the chosen branch's commits and a diff"></a><br><sub>Branches</sub></td>
  </tr>
  <tr>
    <td width="50%"><a href="docs/screenshots/compare_refs.png"><img src="docs/screenshots/compare_refs.png" alt="Compare refs: commits only in one ref, changed files and the diff"></a><br><sub>Compare refs</sub></td>
    <td width="50%"><a href="docs/screenshots/worktree.png"><img src="docs/screenshots/worktree.png" alt="Linked worktrees with the chosen worktree's uncommitted changes and diff"></a><br><sub>Worktrees</sub></td>
  </tr>
  <tr>
    <td width="50%"><a href="docs/screenshots/editor.png"><img src="docs/screenshots/editor.png" alt="Code editor with a file tree, open tabs and syntax highlighting"></a><br><sub>Editor</sub></td>
    <td width="50%"><a href="docs/screenshots/blame_in_editor.png"><img src="docs/screenshots/blame_in_editor.png" alt="Blame in the built-in editor, with a commit card over the blamed line"></a><br><sub>Blame in the editor</sub></td>
  </tr>
  <tr>
    <td width="50%"><a href="docs/screenshots/command_palette.png"><img src="docs/screenshots/command_palette.png" alt="Command Palette"></a><br><sub>Command Palette</sub></td>
    <td width="50%"><a href="docs/screenshots/keyboard_shortcuts.png"><img src="docs/screenshots/keyboard_shortcuts.png" alt="Searchable keyboard shortcut list"></a><br><sub>Keyboard shortcuts</sub></td>
  </tr>
  <tr>
    <td width="50%"><a href="docs/screenshots/commit_context_menu.png"><img src="docs/screenshots/commit_context_menu.png" alt="Commit context menu: custom patch, copy, rewrite history, reset, bisect, cherry-pick and compare"></a><br><sub>Commit menu</sub></td>
    <td width="50%"><a href="docs/screenshots/file_context_menu.png"><img src="docs/screenshots/file_context_menu.png" alt="Commit file context menu: open in the editor, blame in a tab or in the editor, find file histories"></a><br><sub>File menu</sub></td>
  </tr>
  <tr>
    <td width="50%"><a href="docs/screenshots/github_light_theme.png"><img src="docs/screenshots/github_light_theme.png" alt="GitHub light theme"></a><br><sub>Light theme</sub></td>
    <td width="50%"><a href="docs/screenshots/high_contrast_dark_theme.png"><img src="docs/screenshots/high_contrast_dark_theme.png" alt="High-contrast dark theme"></a><br><sub>High-contrast dark theme</sub></td>
  </tr>
</table>

<p align="center"><sub>Screenshots show the Linux kernel repository, plus a temporary worktree of it for the Worktrees view.</sub></p>

## Keyboard first

Press `?` for help on the current panel and `F1` for the searchable shortcut
reference. Uppercase means **Shift + letter**. Git keys follow the focused
panel, and text fields keep normal typing.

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
| [Agent workspaces](docs/agent-workspaces.md) · [Automation](docs/agent-automation.md) | Isolated task worktrees and the local CLI/RPC |
| [Verification](docs/verification.md) | CI matrix, tested Git versions and their limits |
| [Performance](docs/performance.md) | Large-repository refresh behaviour and measurements |
| [Release notes](docs/releases/) | What changed in each version |

## Build from source

Requires Go **1.27.3** and Git. On Linux, packages use GTK 3 and AppIndicator.

```sh
git clone https://github.com/FleetingEcho/lazygitGo.git
cd lazygitGo
go tool mygo dev      # run in development mode
go tool mygo build    # build on macOS or Linux
go tool mygo build -platform windows/amd64   # build the Windows installer
```

Before opening a pull request:

```sh
gofmt -l . && go vet ./... && go tool mygo vet . && CGO_ENABLED=0 go test ./...
```

New UI strings go through `tr(...)` and need a translation in every catalog under
`internal/app/i18n*.go`. See [Development](docs/guide.md#development) and
[Publishing signed updates](docs/guide.md#publishing-signed-updates).

**Architecture in brief:** the app is written in Go. [MyGo](https://github.com/egoist/mygo)
renders the native UI, and Lazygit provides the Git command layer. Views schedule
work and display repository snapshots, and MyGo's headless tester drives clicks,
typing, focus and layout in tests.

---

<p align="center">
  <a href="LICENSE">MIT License</a> · Built with <a href="https://github.com/egoist/mygo">MyGo</a> and <a href="https://github.com/jesseduffield/lazygit">Lazygit</a> ·
  <a href="https://github.com/FleetingEcho/lazygitGo/issues">Report an issue</a>
</p>
