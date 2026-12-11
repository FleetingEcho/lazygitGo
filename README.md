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

Opening and browsing a very large history. Measured on the Linux kernel
repository (1,509,958 commits, 97,399 files, `.git` 6.7 GB), which anyone can
clone and repeat. Times are medians of five runs on a warm cache.

| Step | Time |
| --- | ---: |
| Open the repository | 4 ms |
| First page of commits (History) | 30 ms |
| Scroll to the next page | 36 ms |
| Page at depth 5,000 | 90 ms |
| Search commit messages | 35 ms |
| Commits, files and diff of the newest commit | 45 ms |
| Open the Graph (every parent after its children) | 2.1 s |

Tested with lazygitGo v1.39.1 plus commit `e9f4c7fd`, Git 2.43.0 and a 20-core,
30 GB Linux machine, after `git commit-graph write --reachable`. Without a
commit-graph file, the Graph's first page takes about 9 s. [How these were
measured, and how to repeat them](docs/performance.md#opening-a-very-large-repository).

## Install

1. Install [Git](https://git-scm.com/).
2. Download the package for your system from the [releases page](https://github.com/FleetingEcho/lazygitGo/releases).

| System | Package |
| --- | --- |
| macOS (Apple silicon, Intel) | `.dmg`, `-arm64` for Apple silicon, `-amd64` for Intel. The `.dmg` with no suffix runs on both and is about twice the size |
| Windows (AMD64, ARM64) | setup executable |
| Linux (AMD64, ARM64) | `.deb` or archive. Debian: `sudo apt install ./lazygitgo_*.deb` |

**macOS first launch.** The app is not yet notarized by Apple, so macOS may say it cannot verify the app, or that it is damaged and should be moved to the Trash. It is not damaged. Drag it to Applications, then either open **System Settings → Privacy & Security** and choose **Open Anyway**, or run this once in Terminal:

```bash
xattr -cr /Applications/lazygitGo.app
```

You only need this for a downloaded `.dmg`.

**Or build it yourself.** Clone the repository and build it with Go; an app you build on your own machine is not a download, so macOS does not show that prompt. See [Build from source](#build-from-source).

```bash
git clone https://github.com/FleetingEcho/lazygitGo.git
cd lazygitGo
go tool mygo build
```

3. Open a local repository, choose **Open SSH** for a remote Linux repository, or choose **Clone** on Home to clone an HTTPS or SSH URL with real progress. Cloning uses your existing Git credential helpers or SSH agent. Large repositories can clone blobless, treeless or shallow, for one branch, or with only some folders checked out.

**Optional:** install [ripgrep](https://github.com/BurntSushi/ripgrep) for faster
content search in large repositories.

### Open a repository from the terminal

```sh
lazygitGo .
lazygitGo "./repository with spaces"
```

The command returns immediately and reuses a running window, selecting an
existing tab or opening a new one. The Windows installer and Linux package add
the command; on macOS the app adds it, or asks once for a password
([details](docs/guide.md#open-a-repository-from-the-terminal)).

> **Compatibility note.** Verification is tied to the Git and SSH versions
> recorded in its logs. **Git 2.32 has not been verified.** See
> [version and capability evidence](docs/verification.md#version-and-capability-evidence).

## What you can do

### Commit exactly what you mean

- **Commit box with a description.** The maximize button beside the commit message opens a larger form with a summary and a description.
- **Line-level staging.** Click a diff line number to start a selection and Shift-click for a range. Press `m` for **Select changes**: stage, unstage or discard the current hunk or the lines you picked.
- **Unified, side-by-side, image and media diffs**, optional connector bands between the two sides, optional moved-line notes (off by default), patch export, and **Apply patch** for external `.patch` / `.diff` files (`Ctrl+I`).
- **Custom Patch.** Collect changes from commits and historical files, then export them, apply them to the working tree, or move them to another commit or the index.
- **Change Courier** previews a patch and copies it to another worktree as unstaged changes, with no history rewrite.

### Understand and reshape history

- **Commit graph and file history** with filtering, blame, and bisect (`b`, `g`, `k`, `R`). The Graph has compact one-line rows or roomy rows with avatars.
- **Branches** keeps a Local and a Remote list side by side, with a filter dialog, ahead/behind counts, remote management in the same page and **Open in graph**.
- **Worktrees** lists each linked worktree with its uncommitted changes and diff. Open one in its own tab, compare it, lock, move or remove it, or create a temporary one.
- **Compare refs** shows the commits only in each ref, the changed files and the diff, as branch changes or an exact difference.
- **Reflog** can be filtered by operation, text, author, hash and time.
- **Batch rewrites:** reword, squash, fixup, drop, reorder, edit an older commit (`e`), or rebase `--onto` a marked base.
- **Rebase TODO** shows Git's real interactive todo list and lets you edit it with compare-and-swap checks.
- **Sync stack** previews per-branch merge, rebase and update-ref plans, validates them, then optionally publishes each branch with a lease.
- **Edit commit message** is in every commit's menu. It is greyed out, with the reason, when the commit is not on the checked-out branch, an operation is in progress or HEAD is detached.
- **Undo** reverses more than commits: staging and unstaging, ignore rules, and creating or deleting a tag, each only while nothing else has touched the same file or ref.
- Manage remotes, tags, stashes, worktrees and submodules. Export or import `format-patch` series.

### Resolve conflicts where you review diffs

- **Side-by-side resolver.** Choose the left side (Base, HEAD or Incoming), then resolve each conflict with **Keep HEAD**, **Take Incoming** or **Both**, on the conflict itself or from the toolbar. Resolve every hunk at once, undo a step, or **Reset** to the conflict as first opened. The Command Palette can switch to the plain markers editor.
- A merge is finished from the commit box once every conflict is marked resolved.
- An operation card that reads Git's real state (merge, rebase, `am`, cherry-pick, revert) and offers only the valid **Continue**, **Skip** and **Abort**.
- **Guided mode** shows a live checklist: read the conflict, choose or edit Result, mark resolved, review staged, continue.
- **Continue preflight** can run your own required and optional checks (for example `go test ./...`) before an operation continues.
- **Durable recovery** keeps each file's original unresolved bytes and index stages, and refuses to overwrite newer work.
- Optional **Conflict Assistant** and **Change Splitter** call a helper command you configure. They only suggest, and nothing is staged or committed for you.

### See the state of the repository at a glance

- **Overview** is the landing page: what needs attention next, working tree and operation state, Agent tasks, and recent activity.
- **Contributors** (by period and branch), a clickable, zoomable **commit heat map**, **code changes** (lines added and removed) and **branch health** (merged, stale and far-behind branches).
- **Command Palette** (`Ctrl/Cmd+Shift+P`) runs any action, and several words match in any order (`open stash page`). Prefix it to switch modes: `@` branches, `#` commits, `/` files, `~` recent repositories, `!` shell.
- **Activity Center** (`Ctrl/Cmd+Shift+A`) gathers commands, Safety Journal records, Agent tasks, transfers and notices across open repositories.
- A filterable **Command Log** shows every Git command that ran, with its output.

### Code without leaving Git

- **Editor** with syntax highlighting, tabs, Markdown preview, image viewing, rename-aware buffers and optional **language servers** (completion, hover, diagnostics, go-to-definition, formatting).
- **Search.** `Ctrl+P` quick-opens files with fzf matching. `Ctrl+Shift+F` searches contents by case, whole word or regex, with include/exclude globs and folder scoping. On Windows, macOS and Linux a local [Zoekt](https://github.com/sourcegraph/zoekt) index is built in the background, so searches in large repositories stay fast. Without it, lazygitGo falls back to ripgrep, then to a built-in scanner. Search exclusions and the index are configurable in Settings. [Details →](docs/guide.md#code-search-backends-index-and-exclusions)
- **Files.** Create, rename, delete, drag and drop, and open any repository subfolder as the workspace root.
- **Built-in terminal** that can dock on any edge, plus one-click launch of your external editor.
- **SSH workspaces.** Git, editing, search, terminals and SFTP transfers run directly on a remote Linux host, with no mirror and no server agent.

### Review pull requests and use your own Git host

- **Pull requests and merge requests, in the app.** The **Pull Request** page lists them by Open, Merged, Closed or All, searches and filters them (state, author, labels and more), and opens one with **Overview, Commits, Changes** and **Checks** when the host reports results. Read side-by-side diffs, existing discussions and review activity. The in-app review is read-only. Click a request number to open its page on the host. For GitHub, GitLab and Gitea / Forgejo, **New pull request** opens the host’s creation page.
- **Private and self-hosted Git servers.** **Git hosting settings** (`Ctrl/Cmd+Shift+P`, then "Git hosting settings") hold the provider, server address (for example `https://gitlab.example.com`), project, issue links and every remote's web address in one form. Fill in **Remote host** when the Git remote uses another host name. Works with GitHub, GitHub Enterprise, GitLab.com, self-managed GitLab, Bitbucket Cloud, Bitbucket Data Center, Gitea, Forgejo and Codeberg. For a self-hosted Gitea or Forgejo whose host name contains neither word, add its profile there.
- **The token stays out of settings.** GitHub and GitLab can use the existing `gh` or `glab` login when the token field is empty. Bitbucket and Gitea / Forgejo use a built-in API client, and their private repositories require a token with read access (for Gitea and Forgejo, the `read:repository` and `read:user` scopes). Tokens are stored in the system keychain. For GitHub and GitLab, SSH workspaces use the remote machine’s login.
- **Several configurations.** A repository can use any saved configuration, and a different host is flagged before you pick it. **Test connection** checks the result.
- **Open on remote** first checks that the web page answers. If it does not, a notification takes you straight to Git hosting settings.

### Automate and customize

- **Agent tasks** give each task an isolated branch and worktree, with durable state and review. Drive them from a local `lazygitGo agent …` CLI or RPC. See [Agent workspaces](docs/agent-workspaces.md) and [automation](docs/agent-automation.md).
- Add **custom commands** with placeholders such as `{{branch}}` and `{{file}}`, and optional shortcuts.
- **Optimize repository performance** turns on Git's file system monitor, untracked cache, commit-graph and, if you choose, background maintenance. Large repositories get a one-time suggestion.
- Configurable background fetch and prune, 20 colour palettes, custom fonts and signed in-app updates.
- **Six interface languages**: English, 简体中文, 繁體中文, 日本語, Español and Français. Menus, dialogs, tooltips, errors and the command palette are all translated. See the screenshot below.

## Screenshots

<table>
  <tr>
    <td width="50%"><a href="docs/screenshots/overview.png"><img src="docs/screenshots/overview.png" alt="Overview: contributors, commit activity, languages, branch health and the working tree"></a><br><sub>Overview</sub></td>
    <td width="50%"><a href="docs/screenshots/history.png"><img src="docs/screenshots/history.png" alt="History with the commit list, changed files and a side-by-side diff"></a><br><sub>History</sub></td>
  </tr>
  <tr>
    <td width="50%"><a href="docs/screenshots/graph.png"><img src="docs/screenshots/graph.png" alt="Commit graph with changed files and diff"></a><br><sub>Commit graph</sub></td>
    <td width="50%"><a href="docs/screenshots/branches.png"><img src="docs/screenshots/branches.png" alt="Branches: local and remote lists, the chosen branch's commits and a diff"></a><br><sub>Branches</sub></td>
  </tr>
  <tr>
    <td width="50%"><a href="docs/screenshots/compare_refs.png"><img src="docs/screenshots/compare_refs.png" alt="Compare refs: commits only in one ref, changed files and the diff"></a><br><sub>Compare refs</sub></td>
    <td width="50%"><a href="docs/screenshots/reflog.png"><img src="docs/screenshots/reflog.png" alt="Reflog with its filter, the chosen entry's files and diff"></a><br><sub>Reflog</sub></td>
  </tr>
  <tr>
    <td width="50%"><a href="docs/screenshots/worktree.png"><img src="docs/screenshots/worktree.png" alt="Linked worktrees with the chosen worktree's uncommitted changes and diff"></a><br><sub>Worktrees</sub></td>
    <td width="50%"><a href="docs/screenshots/merge_conflict.png"><img src="docs/screenshots/merge_conflict.png" alt="Merge conflict resolver with Keep HEAD, Take Incoming and Both"></a><br><sub>Conflict resolver</sub></td>
  </tr>
  <tr>
    <td width="50%"><a href="docs/screenshots/review_pr.png"><img src="docs/screenshots/review_pr.png" alt="Pull Request page: a merged pull request with Overview, Commits, Changes and Checks"></a><br><sub>Review pull requests</sub></td>
    <td width="50%"><a href="docs/screenshots/support_private_git_host.png"><img src="docs/screenshots/support_private_git_host.png" alt="Add Git host form with provider, server address, project, issue links and an optional token"></a><br><sub>Private and self-hosted Git hosts</sub></td>
  </tr>
  <tr>
    <td width="50%"><a href="docs/screenshots/editor.png"><img src="docs/screenshots/editor.png" alt="Code editor with content search"></a><br><sub>Editor and search</sub></td>
    <td width="50%"><a href="docs/screenshots/git_blame.png"><img src="docs/screenshots/git_blame.png" alt="Inline blame with a commit card over the editor"></a><br><sub>Blame in the editor</sub></td>
  </tr>
  <tr>
    <td width="50%"><a href="docs/screenshots/file_history.png"><img src="docs/screenshots/file_history.png" alt="File history"></a><br><sub>File history</sub></td>
    <td width="50%"><a href="docs/screenshots/command_palette.png"><img src="docs/screenshots/command_palette.png" alt="Command Palette"></a><br><sub>Command Palette</sub></td>
  </tr>
  <tr>
    <td width="50%"><a href="docs/screenshots/keyboard_shortcuts.png"><img src="docs/screenshots/keyboard_shortcuts.png" alt="Searchable keyboard shortcut list"></a><br><sub>Keyboard shortcuts</sub></td>
    <td width="50%"><a href="docs/screenshots/terminal.png"><img src="docs/screenshots/terminal.png" alt="Built-in terminal docked beside the workspace"></a><br><sub>Built-in terminal</sub></td>
  </tr>
  <tr>
    <td colspan="2" align="center"><a href="docs/screenshots/i18n.png"><img src="docs/screenshots/i18n.png" alt="Chinese interface, light theme, with the commit menu open" width="50%"></a><br><sub>Interface languages · light theme</sub></td>
  </tr>
</table>

<p align="center"><sub>Screenshots show the open-source <a href="https://github.com/jesseduffield/lazygit">Lazygit</a> repository, plus a small demo repository for the conflict and worktree views.</sub></p>

## Keyboard first

Press `?` for help on the current panel and `F1` for the searchable shortcut
reference. Uppercase means **Shift + letter**. Git keys follow the focused
panel, and text fields keep normal typing.

| Keys | Action |
| --- | --- |
| `Ctrl/Cmd+Shift+P` | Command Palette (`@` `#` `/` `~` `!` modes) |
| `Ctrl/Cmd+Shift+A` | Activity Center |
| `Space` | Stage or unstage, including selected diff lines |
| `c` / `Ctrl+Enter` | Compose in the commit form / submit a commit |
| `p` / `P` | Pull / push |
| `z` / `Z` | Undo / redo eligible operations |
| `r` / `e` | Reword / pause a rebase to edit a commit |
| `m` | Select changes in a Changes diff |
| `Ctrl+B` / `B` | Add to / review Custom Patch |
| `Ctrl+P` / `Ctrl+Shift+F` | Quick open / search contents in Editor |
| `Ctrl+Tab` | Next repository tab |
| ``Ctrl+` `` / `Ctrl+,` | Terminal / Settings |
| `:` / `Ctrl+L` | One-off shell command / command log |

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
