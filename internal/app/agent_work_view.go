package app

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"github.com/FleetingEcho/lazygitGo/internal/agents"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// The dialog with what agents did in a repository: on the left each stretch of
// work, and of the chosen one its files, with every change to look at and to take
// back, its commits, and the Git commands it ran.

const (
	agentWorkFiles = iota
	agentWorkCommits
	agentWorkCommands
)

// agentWorkFilesMost is how many files are listed.
const agentWorkFilesMost = 500

type agentWorkDialog struct {
	open   bool
	chosen string
	page   int
	// toNow compares with the files as they are now, rather than as the agent
	// left them.
	toNow bool
	// reads shows the commands that changed nothing as well.
	reads bool

	loading  bool
	failure  string
	token    int
	loadedOf string // what is shown was read for
	from, to string
	files    []repository.CommitFile
	commits  []repository.Commit
	lost     int
	review   repository.AgentWorkReview

	file        string
	patch       string
	diff        *editor.DiffState
	diffLoading bool
	diffFailure string
	cancel      context.CancelFunc
}

func (a *app) openAgentWork(id string) {
	d := &a.agentWorkDialog
	*d = agentWorkDialog{open: true, chosen: id, token: d.token + 1}
	a.shell().settleAgentWork(time.Now())
	a.chooseAgentWork(id)
}

func (a *app) closeAgentWork() {
	d := &a.agentWorkDialog
	if d.cancel != nil {
		d.cancel()
	}
	*d = agentWorkDialog{token: d.token + 1}
}

func (a *app) chosenAgentWork() *agentWork {
	list := a.shell().shownAgentWork(a)
	for _, work := range list {
		if work.ID == a.agentWorkDialog.chosen {
			return work
		}
	}
	if len(list) > 0 {
		return list[0]
	}
	return nil
}

func (a *app) chooseAgentWork(id string) {
	d := &a.agentWorkDialog
	d.chosen, d.file, d.files, d.commits, d.failure = id, "", nil, nil, ""
	d.patch, d.diff, d.diffFailure = "", nil, ""
	if work := a.chosenAgentWork(); work != nil {
		d.chosen = work.ID
	}
	a.loadAgentWork()
}

// agentWorkKey tells when what is shown has to be read again: the work ended, or
// the repository changed.
func (a *app) agentWorkKey() string {
	work := a.chosenAgentWork()
	if work == nil {
		return ""
	}
	key := fmt.Sprint(work.ID, work.Ended.UnixNano(), work.After.State, a.agentWorkDialog.toNow)
	if done := a.snapshot.Operations; len(done) > 0 {
		key += fmt.Sprint(done[0].ID, done[0].UndoneAt) // undone, or something else taken back
	}
	return key
}

// loadAgentWork reads the files and the commits of the chosen work.
func (a *app) loadAgentWork() {
	d := &a.agentWorkDialog
	work := a.chosenAgentWork()
	if d.cancel != nil {
		d.cancel()
		d.cancel = nil
	}
	d.loadedOf = a.agentWorkKey()
	d.token++
	session, ok := a.session.(agentWorkSession)
	if work == nil || !ok {
		d.loading = false
		return
	}
	d.loading, d.failure = true, ""
	token, toNow, goesOn := d.token, d.toNow, work.goesOn()
	id, before, after, left := work.ID, work.Before, work.After, work.Left
	ctx, cancel := context.WithCancel(a.repositoryWork.Context())
	d.cancel = cancel
	folder := a.shell().gitTraceFolder()
	go func() {
		defer a.recoverBackground()
		defer cancel()
		var review repository.AgentWorkReview
		var files []repository.CommitFile
		var commits []repository.Commit
		var commands []agents.GitCommand
		lost, to := 0, ""
		err := func() (err error) {
			commands = takeGitCommands(folder)
			if goesOn || toNow {
				point := "after"
				if !goesOn {
					point = "until"
				}
				now, err := session.KeepAgentWork(ctx, id, point)
				if err != nil {
					return err
				}
				if goesOn {
					after = now
				}
				to = now.State
				if commits, lost, err = agentCommits(ctx, session, before.Head, now.Head); err != nil {
					return err
				}
			} else if commits, lost, err = agentCommits(ctx, session, before.Head, after.Head); err != nil {
				return err
			}
			if review, err = session.ReviewAgentWork(ctx, id, before.State, after.State, left); err != nil {
				return err
			}
			to = cmp.Or(to, review.Left)
			files, err = session.CompareFiles(ctx, before.State, to, repository.DiffOptions{})
			return err
		}()
		a.updateChanged(func() bool {
			a.shell().giveGitCommands(commands, time.Now())
			if token != d.token || !d.open {
				return false
			}
			d.loading = false
			if err != nil {
				d.failure = safeError(err)
				return true
			}
			d.from, d.to, d.files, d.commits, d.lost, d.review = before.State, to, files, commits, lost, review
			if !goesOn && work.Left != review.Left {
				work.Left = review.Left
				if place := a.shell().placeOfWork(work); place != nil {
					a.shell().saveAgentWork(place)
				}
			}
			at := slices.IndexFunc(files, func(file repository.CommitFile) bool { return file.Path == d.file })
			if at < 0 && len(files) > 0 {
				at = 0
			}
			if at < 0 {
				d.file, d.diff, d.patch = "", nil, ""
				return true
			}
			a.chooseAgentFile(files[at])
			return true
		})
	}()
}

func (a *app) chooseAgentFile(file repository.CommitFile) {
	d := &a.agentWorkDialog
	if d.file != file.Path {
		d.diff = nil
	}
	d.file, d.diffLoading, d.diffFailure = file.Path, true, ""
	session, ok := a.session.(agentWorkSession)
	if !ok {
		return
	}
	token, from, to := d.token, d.from, d.to
	layout, wrap, ctx := a.diffLayout(), a.diffWrap, a.repositoryWork.Context()
	go func() {
		defer a.recoverBackground()
		diff, used, _, err := readWholeDiff(repository.DiffOptions{ContextLines: 3}, false, func(options repository.DiffOptions) (repository.Diff, error) {
			return session.CompareFileDiff(ctx, from, to, file, options)
		})
		var state *editor.DiffState
		if err == nil && diff.Patch != "" {
			state, err = buildDiffState(layout, wrap, repository.File{Path: file.Path}, diff, used)
		}
		a.updateChanged(func() bool {
			if token != d.token || d.file != file.Path {
				return false
			}
			d.diffLoading, d.patch, d.diff = false, diff.Patch, state
			if err != nil {
				d.diffFailure = safeError(err)
			}
			if state != nil {
				state.Font = selectedBufferFont(a.settings.DiffFont, a.settings.DiffFontSize, a.settings.DiffFontWeight)
				state.LineHeight = float32(a.settings.DiffLineHeight)
				state.HunkActions = a.takesBackAgentWork()
				state.RenderHunkActions = a.agentHunkActions
			}
			return true
		})
	}()
}

func (a *app) takesBackAgentWork() bool { return a.canMutateGitWorkspace() && a.session != nil }

func (a *app) agentHunkActions(bar ui.Element, act *editor.DiffHunkActions) {
	index := act.Index
	bar.Style(s.Direction(s.Horizontal), s.Gap(4), s.Align(s.Center))
	ui.Button(tr("Roll back")).Style(s.Padding(0, 8), s.Height(22), s.MinHeight(22), s.FontSize(11)).
		Label(tr("Roll this change back")).Tooltip(tr("Undo this change in the file. The Safety Journal can bring it back.")).
		Disabled(liveBool(func() bool { return a.actionBusy })).
		OnClick(handler(func() { a.takeBackAgentHunk(index) }))
}

func (a *app) takeBackAgentHunk(index int) {
	d := &a.agentWorkDialog
	at := slices.IndexFunc(d.files, func(file repository.CommitFile) bool { return file.Path == d.file })
	parsed, err := editor.ParsePatch(d.patch)
	if at < 0 || d.diff == nil || err != nil || len(parsed) != 1 {
		return
	}
	file := d.files[at]
	text, whole, err := partialPatchForIdentities(d.patch, repository.File{Path: file.Path}, customPatchHunkRunIdentities(parsed[0], index), true)
	if err != nil {
		a.notifyError(err)
		return
	}
	if whole {
		a.confirmTakeBackAgentFiles([]repository.CommitFile{file})
		return
	}
	if text == "" {
		return
	}
	a.takeBackAgentWork(repository.AgentTakeBack{Paths: []string{file.Path}, Patch: text, Summary: "Roll back an agent's change in " + file.Path},
		trf("Rolled back a change in %s", file.Path))
}

// confirmTakeBackAgentFiles asks first: later work in the files would go as well.
func (a *app) confirmTakeBackAgentFiles(files []repository.CommitFile) {
	d, work := &a.agentWorkDialog, a.chosenAgentWork()
	if len(files) == 0 || work == nil || a.actionBusy || !a.takesBackAgentWork() {
		return
	}
	var paths []string
	later := 0
	for _, file := range files {
		paths = append(paths, file.Path)
		if file.PreviousPath != "" && file.PreviousPath != file.Path {
			paths = append(paths, file.PreviousPath)
		}
		if !d.toNow && slices.Contains(d.review.Later, file.Path) {
			later++
		}
	}
	detail := tr("The files become what they were before the agent began. Commits stay: what they hold is undone as an edit that you can commit.")
	if later > 0 {
		detail += "\n" + oneOr(later, tr("1 of them was changed after that, and loses those changes too."), trf("%d of them were changed after that, and lose those changes too.", later))
	}
	if d.toNow {
		detail += "\n" + tr("This includes everything that was changed since, also by you.")
	}
	if work.goesOn() {
		detail += "\n" + tr("The agent is still at work and may change them again.")
	}
	if a.safetyJournalLevel() == repository.SafetyOff {
		detail += "\n" + tr("The safety journal is off, so what they hold now is lost.")
	} else {
		detail += "\n" + tr("What they hold now is saved first, so this can be undone.")
	}
	summary := fmt.Sprintf("Roll back %d files of %s", len(files), work.Agent.Name)
	if len(files) == 1 {
		summary = fmt.Sprintf("Roll back %s of %s", files[0].Path, work.Agent.Name)
	}
	a.askConfirm(confirmRequest{
		title:        "Roll back what the agent did",
		message:      oneOr(len(files), trf("Roll back %s?", files[0].Path), trf("Roll back %d files?", len(files))),
		detail:       detail,
		confirmLabel: "Roll back",
		destructive:  true,
		run: func() {
			a.takeBackAgentWork(repository.AgentTakeBack{Paths: paths, Summary: summary},
				oneOr(len(files), trf("Rolled back %s", files[0].Path), trf("Rolled back %d files", len(files))))
		},
	})
}

func (a *app) takeBackAgentWork(part repository.AgentTakeBack, done string) {
	d, work := &a.agentWorkDialog, a.chosenAgentWork()
	session, ok := a.session.(agentWorkSession)
	if work == nil || !ok || a.actionBusy {
		return
	}
	part.Before, part.After = d.from, d.to
	id, toNow := work.ID, d.toNow || work.goesOn()
	if toNow {
		id = ""
	}
	left := ""
	a.beginUndoableActionMessage(done, "", func(ctx context.Context, _ repository.Session) (err error) {
		left, err = session.TakeBackAgentWork(ctx, id, part)
		if errors.Is(err, repository.ErrChangedSinceAgent) {
			return errors.New(tr("These lines were changed after the agent's work, so they cannot be rolled back by themselves. Roll back the whole file, or edit it."))
		}
		return err
	}, func() {
		if !toNow {
			work.Left = left
			if place := a.shell().placeOfWork(work); place != nil {
				a.shell().saveAgentWork(place)
			}
		}
		if d.open {
			a.loadAgentWork()
		}
	})
}

// ---- View ---------------------------------------------------------------

func (a *app) agentWorkModal() {
	d := &a.agentWorkDialog
	modalOverlay(func() bool { return d.open }, func() {
		back := modalBackdrop()
		modalEnter(back)
		a.registerTerminalModalShortcuts(back)
		dismiss := handler(func() {
			if a.confirm == nil {
				a.closeAgentWork()
			}
		})
		back.OverlayShortcut(0, ui.KeyEscape, dismiss)
		back.Children(func() {
			panel := ui.Column().Role(ui.RoleDialog).Label(tr("What agents did")).Style(s.Width(1180), s.Height(760),
				s.MaxWidth(s.Percent(96)), s.MaxHeight(s.Percent(94)), s.Background(s.Palette.Background),
				s.BorderWidth(1), s.BorderColor(s.Palette.Border), cockpitRadius(4))
			// A press beside it does not close it: a notice with Undo is there.
			panel.Children(func() {
				ui.Row().Style(s.Padding(16, 20), s.Gap(12), s.Align(s.Center), s.NoShrink(true)).Children(func() {
					ui.Icon(historyIcon).Style(s.FontSize(19), s.TextColor(s.Palette.Accent), s.NoShrink(true))
					ui.Column().Style(s.Gap(2), s.Grow(1), s.MinWidth(0)).Children(func() {
						ui.Text(tr("What agents did")).Style(s.FontSize(18), s.FontWeight(s.Bold))
						agentMuted(tr("Of agents in this app's terminals: the files, commits and Git commands of each piece of work."))
					})
					iconButton("Refresh", "", refreshIcon, func() bool { return d.loading }, a.loadAgentWork)
					iconButton("Close", "Escape", closeIcon, nil, a.closeAgentWork)
				})
				ui.Divider()
				ui.Row().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
					ui.DynamicOn(live(func() bool { return a.chosenAgentWork() == nil }), func(none bool) {
						if none {
							a.agentWorkNone()
							return
						}
						a.agentWorkList()
						ui.Divider().Style(s.Width(1), s.Height(s.Fill))
						ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Height(s.Fill)).Children(a.agentWorkShown)
					})
				})
			})
		})
		// What is on screen follows the agent.
		ui.Watch(uiRevision().Get, func(_, _ int) {
			if d.open && !d.loading && d.loadedOf != a.agentWorkKey() {
				a.loadAgentWork()
			}
		})
	})
}

func (a *app) agentWorkNone() {
	ui.Column().Style(s.Grow(1), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Gap(8), s.Padding(30)).Children(func() {
		ui.Text(tr("No agent changed anything here yet")).Style(s.FontWeight(s.Bold))
		text := tr("Start a coding agent in a terminal of this repository. When it has worked, what it did is listed here.")
		if a.jjMode() {
			text = tr("This is not available in a Jujutsu repository.")
		}
		agentMuted(text).Style(s.MaxWidth(460), s.TextAlign(s.Center))
	})
}

func (a *app) agentWorkList() {
	d := &a.agentWorkDialog
	ui.ScrollView().Label(tr("What agents did")).Style(s.Width(268), s.NoShrink(true), s.Height(s.Fill)).Children(func() {
		ui.DynamicOn(live(func() string {
			key := strconv.Itoa(a.shell().agentWork.revision)
			for _, work := range a.shell().shownAgentWork(a) {
				key += fmt.Sprint(work.ID, work.goesOn(), relativeTime(work.Started), work.Title)
			}
			return key
		}), func(string) {
			ui.Column().Style(s.Width(s.Fill), s.NoShrink(true), s.Padding(10), s.Gap(3)).Children(func() {
				for _, work := range a.shell().shownAgentWork(a) {
					chosen := live(func() bool { return d.chosen == work.ID })
					title := cmp.Or(work.Title, work.Agent.Name)
					about := agentWorkSummary(work)
					row := navButtonBase().Label(title+", "+about).Style(s.Width(s.Fill), s.Padding(8, 10), s.Gap(9), s.Align(s.Center), s.Justify(s.Start), s.NoShrink(true), cornerRadius(6),
						restyled(func(*ui.Theme) s.Attr {
							if chosen() {
								return s.Of(s.Background(s.Palette.Accent.Alpha(0.18)))
							}
							return s.Of(s.Background(s.Transparent), s.Hover(s.Background(s.Palette.SurfaceHover)))
						}))
					row.Tooltip(title + "\n" + work.Agent.Name + " · " + work.Started.Format("2006-01-02 15:04")).
						OnClick(handler(func() { a.chooseAgentWork(work.ID) }))
					row.Children(func() {
						agentIcon(work.Agent, 18)
						ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
							ui.Text(title).Style(s.SingleLine(true), s.FontWeight(s.Medium))
							agentMuted(about).Style(s.SingleLine(true))
						})
						if work.goesOn() {
							ui.Spinner().Label(tr("Working")).Style(s.FontSize(11), s.NoShrink(true))
						}
					})
				}
			})
		})
	})
}

func agentWorkSummary(work *agentWork) string {
	if work.goesOn() {
		return tr("At work since") + " " + work.Started.Format("15:04")
	}
	parts := []string{relativeTime(work.Ended), oneOr(work.Files, tr("1 file"), trf("%d files", work.Files))}
	if work.Commits > 0 {
		parts = append(parts, oneOr(work.Commits, tr("1 commit"), trf("%d commits", work.Commits)))
	}
	return strings.Join(parts, " · ")
}

// agentChangingCommands are the commands that changed something.
func agentChangingCommands(work *agentWork) int {
	count := 0
	for _, command := range work.Commands {
		if !command.Reads() {
			count++
		}
	}
	return count
}

func (a *app) agentWorkShown() {
	d := &a.agentWorkDialog
	ui.Row().Style(s.Align(s.Center), s.Gap(10), s.Padding(12, 16), s.NoShrink(true)).Children(func() {
		ui.DynamicOn(live(func() string {
			work := a.chosenAgentWork()
			if work == nil {
				return ""
			}
			return fmt.Sprint(len(d.files), len(d.commits), agentChangingCommands(work))
		}), func(string) {
			work := a.chosenAgentWork()
			if work == nil {
				return
			}
			segmentedChoice("What to show", []string{
				tr("Files") + " " + strconv.Itoa(len(d.files)), tr("Commits") + " " + strconv.Itoa(len(d.commits)), tr("Git commands") + " " + strconv.Itoa(agentChangingCommands(work)),
			}, func() int { return d.page }, func(page int) { d.page = page })
		})
		ui.Spacer()
		ui.Show(liveBool(func() bool {
			work := a.chosenAgentWork()
			return work != nil && !work.goesOn() && d.page != agentWorkCommands
		}), func() {
			ui.Row().Tooltip(tr("The agent's own changes, or all that is different now from before it began, whoever changed it.")).Children(func() {
				segmentedChoice("Compare with", []string{"As it left them", "As they are now"}, func() int {
					if d.toNow {
						return 1
					}
					return 0
				}, func(i int) {
					if d.toNow != (i == 1) {
						d.toNow = i == 1
						a.loadAgentWork()
					}
				})
			})
		})
	})
	ui.Divider()
	ui.DynamicOn(live(func() string {
		return fmt.Sprint(d.page, d.failure, d.loading && d.files == nil && d.commits == nil, d.reads)
	}), func(string) {
		switch {
		case d.failure != "":
			ui.Text(d.failure).Selectable().Style(s.TextColor(s.Palette.Danger), s.Padding(16))
		case d.loading && d.files == nil && d.commits == nil && d.page != agentWorkCommands:
			ui.Row().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center)).Children(func() { ui.Spinner().Label(tr("Loading")) })
		case d.page == agentWorkCommits:
			a.agentWorkCommitsPage()
		case d.page == agentWorkCommands:
			a.agentWorkCommandsPage()
		default:
			a.agentWorkFilesPage()
		}
	})
}

func (a *app) agentWorkFilesPage() {
	d := &a.agentWorkDialog
	ui.Row().Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill)).Children(func() {
		ui.DynamicOn(live(func() string { return fmt.Sprint(d.to, d.token, len(d.files), len(d.review.Gone), len(d.review.Later)) }), func(string) {
			ui.Column().Style(s.Width(286), s.NoShrink(true), s.Height(s.Fill)).Children(func() { a.agentWorkFileList() })
		})
		ui.Divider().Style(s.Width(1), s.Height(s.Fill))
		a.agentWorkDiff()
	})
}

func (a *app) agentWorkFileList() {
	d := &a.agentWorkDialog
	ui.ScrollView().Label(tr("Files")).Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.NoShrink(true), s.Padding(8), s.Gap(1)).Children(func() {
			for _, file := range d.files[:min(len(d.files), agentWorkFilesMost)] {
				a.agentWorkFileRow(file)
			}
			if more := len(d.files) - agentWorkFilesMost; more > 0 {
				agentMuted(trf("%d more files", more)).Style(s.Padding(6, 8))
			}
			if len(d.files) == 0 {
				agentMuted(tr("Nothing of its changes is left in the files.")).Style(s.Padding(8))
			}
			if gone := len(d.review.Gone); gone > 0 && !d.toNow {
				agentMuted(oneOr(gone, tr("1 file is again as it was before."), trf("%d files are again as they were before.", gone))).
					Style(s.Padding(8)).Tooltip(strings.Join(d.review.Gone[:min(gone, 30)], "\n"))
			}
		})
	})
	if len(d.files) > 0 && a.takesBackAgentWork() {
		ui.Divider()
		ui.Row().Style(s.Padding(10), s.NoShrink(true)).Children(func() {
			navButton(tr("Roll everything back")).Style(s.Grow(1)).Tooltip(tr("Put every file back as it was before the agent began")).
				Disabled(liveBool(func() bool { return a.actionBusy || d.loading })).
				OnClick(handler(func() { a.confirmTakeBackAgentFiles(d.files) }))
		})
	}
}

func (a *app) agentWorkDiff() {
	d := &a.agentWorkDialog
	ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Height(s.Fill)).Children(func() {
		type shown struct {
			file, failure string
			loading       bool
			diff          *editor.DiffState
		}
		ui.DynamicOn(live(func() shown { return shown{d.file, d.diffFailure, d.diffLoading && d.diff == nil, d.diff} }), func(now shown) {
			switch {
			case now.file == "":
			case now.failure != "":
				ui.Text(now.failure).Selectable().Style(s.TextColor(s.Palette.Danger), s.Padding(16))
			case now.loading:
				ui.Row().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center)).Children(func() { ui.Spinner().Label(tr("Loading diff")) })
			case now.diff != nil:
				a.keyboardDiffViewerWithID(now.diff, "agent-work-diff")
			default:
				ui.Row().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center)).Children(func() { agentMuted(tr("No textual diff")) })
			}
		})
	})
}

func (a *app) agentWorkFileRow(file repository.CommitFile) {
	d := &a.agentWorkDialog
	chosen := live(func() bool { return d.file == file.Path })
	later := !d.toNow && slices.Contains(d.review.Later, file.Path)
	row := ui.Row().Style(s.Width(s.Fill), s.Gap(2), s.Align(s.Center), s.NoShrink(true), cornerRadius(5), restyled(func(*ui.Theme) s.Attr {
		if chosen() {
			return s.Of(s.Background(s.Palette.Accent.Alpha(0.18)))
		}
		return s.Of(s.Background(s.Transparent), s.Hover(s.Background(s.Palette.SurfaceHover)))
	}))
	row.Children(func() {
		tooltip := file.Path
		if file.PreviousPath != "" && file.PreviousPath != file.Path {
			tooltip = file.PreviousPath + " → " + file.Path
		}
		if later {
			tooltip += "\n" + tr("Changed again after the agent's work")
		}
		button := navButtonBase().Label(file.Path).Tooltip(tooltip).Style(s.Grow(1), s.MinWidth(0), s.Padding(6, 8), s.Gap(8), s.Align(s.Center), s.Justify(s.Start), s.Background(s.Transparent)).
			OnClick(handler(func() { a.chooseAgentFile(file) }))
		button.Children(func() {
			fileTypeMark(file.Path, 13, func() bool { return false })
			ui.Text(filepath.Base(filepath.FromSlash(file.Path))).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true))
			if later {
				ui.Box().Style(s.Width(7), s.Height(7), cornerRadius(4), s.NoShrink(true), s.Background(s.Palette.Warning))
			}
			commitFileDiffStat(file, false)
			ui.Text(statusLetter(file.Status)).Style(smallText(1), s.TextColor(s.Palette.Warning), s.NoShrink(true))
		})
		if a.takesBackAgentWork() {
			listRowButton(tr("Roll back")+": "+file.Path, "Put this file back as it was before the agent began", undoIcon, func() bool { return false }, true,
				func() { a.confirmTakeBackAgentFiles([]repository.CommitFile{file}) })
		}
	})
}

func agentWorkColumn(content func()) {
	ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.NoShrink(true), s.Padding(12, 16), s.Gap(4)).Children(content)
	})
}

func (a *app) agentWorkCommitsPage() {
	d := &a.agentWorkDialog
	ui.DynamicOn(live(func() string { return fmt.Sprint(d.token, d.loading, len(d.commits), d.lost) }), func(string) {
		agentWorkColumn(func() {
			if d.lost > 0 {
				ui.Row().Style(s.Padding(10, 14), cockpitRadius(2), s.NoShrink(true), tintedChip(s.Palette.Warning, 0.08, 0.3)).Children(func() {
					ui.Text(oneOr(d.lost, tr("1 commit from before is not on the branch any more: it was rewritten, reset or another branch is checked out. Reflog still has it."),
						trf("%d commits from before are not on the branch any more: they were rewritten, reset or another branch is checked out. Reflog still has them.", d.lost))).Style(smallText(1))
				})
			}
			if len(d.commits) == 0 {
				agentMuted(tr("It made no commits.")).Style(s.Padding(8, 0))
			}
			for _, commit := range d.commits {
				row := navButtonBase().Label(commit.Subject).Tooltip(tr("Show in History")).Style(s.Width(s.Fill), s.Padding(8, 10), s.Gap(10), s.Align(s.Center), s.Justify(s.Start), s.NoShrink(true),
					cornerRadius(5), s.Background(s.Transparent), s.Hover(s.Background(s.Palette.SurfaceHover))).
					OnClick(handler(func() { a.closeAgentWork(); a.revealCommit(commit.Hash) }))
				row.Children(func() {
					ui.Text(commit.ShortHash).Style(smallText(1), s.Font(a.settings.BufferFont), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
					ui.Text(commit.Subject).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true))
					agentMuted(commit.AuthorName).Style(s.NoShrink(true), s.SingleLine(true))
					agentMuted(relativeTime(time.Unix(commit.UnixTimestamp, 0))).Style(s.NoShrink(true), s.SingleLine(true))
				})
			}
		})
	})
}

func (a *app) agentWorkCommandsPage() {
	d := &a.agentWorkDialog
	ui.DynamicOn(live(func() string {
		work := a.chosenAgentWork()
		if work == nil {
			return ""
		}
		return fmt.Sprint(work.ID, len(work.Commands))
	}), func(string) {
		work := a.chosenAgentWork()
		if work == nil {
			return
		}
		agentWorkColumn(func() {
			if len(work.Commands) == 0 {
				agentMuted(tr("No Git command was noted. Those of an agent in a sandbox, in WSL or on another computer are not, nor are those in terminals opened before this was added.")).Style(s.Padding(8, 0))
				return
			}
			reads := len(work.Commands) - agentChangingCommands(work)
			if reads == len(work.Commands) {
				agentMuted(tr("It ran no command that changes the repository.")).Style(s.Padding(8, 0))
			}
			root := cleanRepoPath(a.snapshot.Root)
			for _, command := range work.Commands {
				if command.Reads() && !d.reads {
					continue
				}
				a.agentGitCommandRow(command, root)
			}
			if reads > 0 {
				label := oneOr(reads, tr("Show 1 command that only read"), trf("Show %d commands that only read", reads))
				if d.reads {
					label = tr("Hide commands that only read")
				}
				navButton(label).Style(s.AlignSelf(s.Start), s.Margin(8, 0, 0, 0)).OnClick(handler(func() { d.reads = !d.reads }))
			}
		})
	})
}

func (a *app) agentGitCommandRow(command agents.GitCommand, root string) {
	line := "git"
	for _, word := range command.Arguments {
		if word == "" || strings.ContainsAny(word, " \t\n\"'") {
			word = strconv.Quote(word)
		}
		line += " " + word
	}
	ui.Row().Role(ui.RoleGroup).Label(line).Style(s.Width(s.Fill), s.Gap(10), s.Align(s.Start), s.Padding(5, 8), s.NoShrink(true)).Children(func() {
		agentMuted(command.At.Format("15:04:05")).Style(s.NoShrink(true), s.Font(a.settings.BufferFont))
		text := ui.Text(line).Selectable().Style(s.Grow(1), s.MinWidth(0), smallText(1), s.Font(a.settings.BufferFont), s.MaxLines(4))
		if command.Reads() {
			text.Style(s.TextColor(s.Palette.TextMuted))
		}
		if command.Folder != "" && cleanRepoPath(command.Folder) != root {
			agentMuted(filepath.Base(command.Folder)).Style(s.NoShrink(true)).Tooltip(tr("In another folder") + "\n" + command.Folder)
		}
		if command.Code > 0 {
			ui.Text(trf("Failed (%d)", command.Code)).Style(smallText(1), s.TextColor(s.Palette.Danger), s.NoShrink(true))
		}
	})
}

// openAgentWorkOf shows what the agent of a terminal did, in the tab of its
// repository.
func (s *shell) openAgentWorkOf(key string) {
	entry, ok := s.terminals.agentEntry(key)
	if !ok {
		return
	}
	id := ""
	if work := s.agentWork.live[entry.pid]; work != nil && work.worked {
		id = work.ID
	} else if place := s.workPlaceOfEntry(entry); place != nil {
		for _, work := range slices.Backward(place.list) {
			if work.Terminal == terminalTraceID(entry) && (work.worked || !work.goesOn()) {
				id = work.ID
				break
			}
		}
	}
	t := entry.tab
	if t == nil || !entry.open {
		if t = s.tabForPath(entry.path, nil); t == nil {
			s.openTab(entry.path)
			if t = s.tabForPath(entry.path, nil); t == nil {
				return
			}
		}
	}
	s.activateTab(t)
	t.app.openAgentWork(id)
	s.invalidate()
}
