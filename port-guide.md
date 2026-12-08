# lazygitGo 迁移到 MyGo 1.0

这份指南记录如何接手目前的移植，以及每个页面从旧实现迁到 retained UI 时需要保留的行为。迁移快照 `da39307` 已合入 `main`，代码仍处于移植阶段。不要把能编译当成页面可用，也不要把占位函数数量当成完成百分比。

## 从现有工作树接手

| 路径 | 当前用途 |
| --- | --- |
| `~/work/lazygitGo` | 主工作树，后续从包含迁移快照 `da39307` 的 `main` 开始 |
| `~/work/lazygitGo-ui1` | Claude 留下的 `ui-1.0` 分支，停在 `d4ba7ab`。提供已移植的公共控件、键盘导航和窗口外壳 |
| `~/work/lazygitGo-port-{A,B,C,D,E,J,L}` | 七个批次的原始未提交补丁。依次涉及首页、设置、命令面板、仓库总览、diff、PR、终端与 Agent |
| `~/work/lazygitGo-mygo1-integration` | 集成快照的工作树。七批补丁、编译修复和后续移植已在分支 `ui-1.0-integration` 提交为 `da39307`，并合入 `main` |
| `~/work/mygo` | fork 的 `lazygitGo-development` 工作树，在 `f8bfc429` |
| `~/work/mygo-1.0` | fork 的 `lazygitGo-1.0` 工作树，在 `01acd3be`。记录时远端同名分支在 `a12c22fb` |

先查工作树，尤其是另一个会话可能自动继续时。保留其他会话的未提交改动。七批补丁已进入 `main`。继续移植时，从 `main` 开新的工作分支。

```sh
cd ~/work/lazygitGo
git status --short --branch
git worktree list
git diff --check
git diff --stat
git log -6 --oneline
```

以 `6290ff7` 为旧应用行为基线。迁移占位旁的注释会指出旧文件路径。文件同名但签名或逻辑改变时，两边的实现和对应测试一起读。

```sh
git show 6290ff7:internal/app/view_history.go
git show 6290ff7:internal/app/commits_test.go
rg -n 'uiport: stub' internal/app
rg -l '^//go:build uiport' internal/app -g '*_test.go'
```

## 目前迁到了哪里

- 公共层已有 retained UI 实现。窗口入口、键盘区域、共享控件以及 app 到 signals 的过渡层在 `view_shell.go`、`shell.go`、`keyboard_*.go`、`ui_state.go` 和 `ui_list.go`。
- 七批补丁已一起编译。首页及最近目录的布局、搜索、滚动和键盘导航恢复了相关用例。仓库总览接上提交历史、活动格、折线缩放及按日期范围打开提交的弹窗。跨仓库 Overview 的 `overview.go` 仍有一批占位。
- 变更页接上筛选、文件选择、批量操作、提交表单、diff、块级和行级操作、文件编辑入口、冲突的 Git stage 与 Result、引导和中断操作卡片。暂存／取消暂存筛选结果、折线缩放、冲突 stage 和快捷键面板有无窗口测试覆盖。变更、冲突及快捷键的其它旧用例和实际窗口仍需检查。
- 设置、命令面板、PR、终端、Agent 和 diff 的补丁是后续验证的起点。不要把整个批次视为已完成。特别检查父视图能否到达子页面、操作能否真正触发，以及切主体后的状态是否刷新。
- 交接时剩 **379** 个 `uiport: stub` 标记、**223** 个带 `uiport` build tag 的测试文件。History、Graph、分支、Compare、Editor、Stash、Reflog、Worktrees、SSH、主题和其他设置子页仍有工作。计数只覆盖这些显式标记。上次停在阅读 History 旧实现，尚未开始写 History。

## MyGo 依赖与参考

先读 [官方移植记录](https://mygo.run/docs/rfc/porting)，再读 fork 内的应用迁移指南 `~/work/mygo-1.0/docs/ui/migration.md` 和 `ui/doc.go`。官方页面适合查某个控件在 1.0 的替代方案。应用迁移指南列出了能编译但行为改变的 API。修改 fork 前读其 `AGENTS.md` 和 `docs/architecture.md`。

当前应用的 `require` 是 `github.com/egoist/mygo v1.0.0-beta.4`，`replace` 钉在公开的 fork 版本 `v0.10.1-0.20261208020721-f8bfc4290dba`。虽然 fork 的伪版本前缀是 `v0.10.1`，这个版本已同时包含 retained `ui` 和旧 `legacy/ui`。实际使用哪套 UI 看 import 路径和解析后的模块。用这一版本验证应用可以复现本次结果。

```sh
GOWORK=off go list -m -json github.com/egoist/mygo
GOWORK=off go list -m -f '{{.Dir}}' github.com/egoist/mygo
GOWORK=off go tool mygo version
```

`01acd3be` 在本地 fork 上有 retained editor 长行和 Markdown 锚点修复。直接解析其完整 SHA 时远端返回 `unknown revision`。需要验证它时，可在临时目录建 `go.work`，让该 workspace 只列出应用与本地 fork，通过绝对 `GOWORK` 路径运行。正常验收仍用 `GOWORK=off`。最终 bump 时，先确认经授权推送的 fork SHA 已能从远端解析，再更新 `go.mod` 的伪版本并 tidy。源码中不要留下本地路径 replace。

```sh
GOWORK=off GOFLAGS=-mod=mod GOPROXY=direct go list -m -json github.com/FleetingEcho/mygo@<已推送的完整SHA>
```

## 逐个迁移页面

1. **从正常入口追依赖。** 从 `workspaceContentView`、窗口层或设置导航进入页面。记录加载、空态、有数据、失败、重试、关闭和离开后再进的预期。对照旧列表、键盘、菜单和测试。查看真正使用的 fork 代码，确认 API。大批量自动改写前可运行 `go tool mygo migrate-ui .` 预览，当前工作树已有大量人工移植，避免在其上全树运行 `-write`。
2. **使视图反应于数据。** 构造函数改成 `ui.Row()` 等。视图只在挂载时执行一次，事件交给 `.OnClick`／`.OnKey`／`.OnSubmit`。动态文本、禁用状态和主题使用绑定。用 `ui.Show` 控制存在与否。结构确实改变时，以只含必要字段的可比较 key 驱动 `ui.DynamicOn`。用 `ui.For` 或列表自身的 identity 保持不变的行。避免为一次状态更新重建整个编辑器、弹窗或正在输入的搜索框。
3. **复用 app 的过渡层。** `live`／`liveBool` 让绑定跟随 app 修订信号，`handler`／`a.changed()` 发布字段变化，`bind`／`bindFunc` 桥接输入字段，`updateChanged` 发布后台结果。优先把状态变化放在原有动作处理函数里。在 `ui.Watch` 的计算部分只读，apply 部分再工作。生产和测试都不能假设调用一次 `Frame()` 就会重新读取被修改的普通字段。
4. **控件身份跟着数据。** 长列表使用 `appList` 或 `a.keyboardList`，给提交、文件、PR 等对象稳定唯一的 key。让行选择及焦点沿现有 pane/stop 登记走。处理同一路径同时有 staged 和 unstaged 两行的场景，按路径和 side 确认目标。右键先选中行动目标，批量模式保持原有选择语义。挂载时可保存 retained 元素引用给页面内回调，移除视图时清理跨组件引用和 timer。避免把失效元素用作下次打开页面的焦点或菜单锚点。
5. **在挂载时取得尺寸 reader。** 用 `size := el.Size()` 一次，之后在绑定里读 `size.Get().Width`。每次调用 `el.Size()` 都会创建 reader，在绑定内反复写 `el.Size().Get()` 会一直读到初始值。冲突引导和操作卡片的宽窄布局测试曾因此一直走窄版。测量变化后按实际需要等待下一帧。把已经归零的按钮查到有 label 也不代表它能点击。用 `Find` 或 `AccessNamed` 看矩形和命中，再检查是否需要稳定挂载区域或改为只跟随布局 key。
6. **Git I/O 与 UI 状态在各自的线程。** 工作协程保留读取仓库、解析 patch、生成纯数据的步骤。绑定、依赖 signals 的 editor API 和元素操作进 UI 更新回调。选择文件变化时取消旧读，发布前核对仓库 generation、请求 token、路径和 side。这个分支上已证实 `DiffState.Hunks()` 会读 reactive 全局状态，后台调用 `Hunks`／`GoToHunk` 会引发竞态和上下文栈崩溃。定位首次 hunk 和恢复 hunk 已搬入 `actions.go` 的 `updateChanged`。迁 History、Compare、Stash 和文件历史时逐个查相似调用。
7. **从业务逻辑保留安全语义。** 继续使用现有确认、预览、fingerprint、恢复记录和操作方法。确认按钮的 disabled 只是展示，实际操作也必须重新检查状态。筛选后的 Stage all／Unstage all 只处理可见文件，清理、丢弃和改历史继续使用原有确认。PR 页仍维持项目当前的只读规则。编辑器必须保留未保存文本、焦点、Undo 历史和 Markdown 的局部写回语义。
8. **移植原测试和文本。** 单文件具备完整覆盖条件后再去掉 `//go:build uiport`。旧 `SetSize` 用 `Resize`，旧 `ClickAt(x,y)` 用 `ClickAt(ui.Point{...})`，访问命名元素用 `Find`、`AccessNamed` 或 `AccessByRole`。直接修改测试模型后用 harness 的 `refresh` 或发布 revision。操作行为尽量通过真实点击、键盘和既有 fakes 验证，保留原断言。新增用户可见文本要过翻译目录与源码审计。

### 保留原功能的检查点

| 区域 | 迁完后要验证 |
| --- | --- |
| History、Graph、分支 | 默认分支筛选与切换、分页、批量选择不影响详情、详情文件和 diff 同一提交、旧请求不能抢回新选择、历史改写权限 |
| Changes、冲突和 diff | 筛选后的暂存范围、文件/块/行操作、只读 stage 不改 Result、Result Undo、恢复动作与 fingerprint、缩窄后仍能操作 |
| Editor、Markdown、文件历史 | 编辑脏状态、大文件、布局、内容更新、菜单与快捷键、文档持久化。Notion 每次只变被编辑的源文本，使用真实 diff 覆盖表格、邻块、无损 HTML、撤销与重做 |
| 设置、命令面板、终端、PR | 验证子页入口、输入焦点和设置保存。终端检查切页、分屏、搜索和关闭，PR 检查远程加载、搜索历史和 diff |

## 推荐续做顺序

1. 先复现上一轮组合测试中失败的 guided Skip 用例。它单独在冲突分组通过，组合执行有一次没有记录到带 fingerprint 的操作调用。查 toolbar 布局到确认、fake 更新队列的整条路径。
2. 接 History 主列表、筛选和选择，然后完成共享的 `commitDetailViewState`、详情文件列表与 diff。用 `view_history.go` 作为入口，复用 `a.keyboardList` 和已移植的 diff。接着把 Graph、分支、Stash、Compare、Reflog 和文件历史一一接上共享详情。History 的旧实现和 Graph 对它的调用都需要看。
3. 移植 Editor 及 Markdown，验证 fork 的 retained 编辑器补丁。从代码树、打开和切换工作区、读写与未保存状态的入口开始，再接层级、搜索、历史、预览、编辑和快捷键。避免同时在 fork 和应用里各写一套相同功能。
4. 补完首页的跨仓库 Overview、仓库总览剩余卡片、设置子页、终端/Agent、SSH、Worktrees、Submodules 等各块。按入口往下重新扫一遍 `uiport: stub` 和隐藏在非空函数里的 TODO。对七批已有补丁逐块恢复测试，别依赖上一轮编译通过。
5. 启用所有已迁用例后，在真实开发窗口用一次性仓库验证主要流程和窄窗布局。已合入的快照可以继续迭代。全量验证、打包、后续推送与发布按仓库约束和当前授权执行。任何提交都不添加共同作者或工具署名。

## 验证记录和复跑方法

- 当前工作树 `git diff --check`、`go tool mygo vet .` 通过。命令入口做过编译检查。
- 代表性的 diff 导航竞态回归 `TestChangedFileNavigationButtonsAndShortcuts` 在修复后用 `-race -count=3` 通过。
- 冲突定向分组的 70 个测试条目（含子测试）通过。最后一次扩大组合回归里，211 个条目通过，1 个截图用例按条件跳过，`TestGuidedStyleKeepsExistingOperationDrivers/skip` 失败，其父测试也记为失败。报错为 `guided skip bypassed the fingerprint driver: []`，见 `/tmp/lazygitgo-mygo1-handoff-tests.jsonl`。目前没有完成全量测试、真实窗口或打包。
- SSH 集成用例的 checkout 保持在用户 home 下，系统 sshd 对 `/private/tmp` 下的测试路径曾拒绝鉴权。仓库操作验证用 fixture 或一次性仓库。

```sh
cd ~/work/lazygitGo
GOWORK=off CGO_ENABLED=0 go test ./cmd/... -run '^$'
GOWORK=off go tool mygo vet .
GOWORK=off CGO_ENABLED=0 go test ./internal/app -run 'Test.*(GuidedOperation|OperationContext|OperationControls|GuidedStyle|MergeDoesNotOfferSkip|GuidedConflict|ThreeWayConflict)' -count=1
GOWORK=off CGO_ENABLED=0 go test ./internal/app -run 'Test.*(Home|Settings|Palette|Diff|PullRequest|Terminal|Cockpit|HeatLine|HeaderStageAll|StageAllKeyActsOnly|Keybindings|Hunk|SelectedLines|LineSelection|ClickingLineNumbers|TranslationSourceKeysAreCataloged)' -count=1
GOWORK=off CGO_ENABLED=1 go test -race ./internal/app -run '^TestChangedFileNavigationButtonsAndShortcuts$' -count=3
```
