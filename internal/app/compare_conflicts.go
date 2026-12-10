package app

import (
	"context"
	"errors"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// mergeCheckSession is optional: a session that cannot merge in memory has no
// Conflicts view to offer.
type mergeCheckSession interface {
	CheckMerge(ctx context.Context, base, compare string) (repository.MergeCheck, error)
	MergeCheckFile(ctx context.Context, tree, path string) (string, error)
}

// compareConflictsLines bounds the lines of a conflicted file the page draws.
const compareConflictsLines = 3000

// compareConflictsState is the Conflicts view's result: whether merging the
// second ref into the first would conflict, found without changing anything.
type compareConflictsState struct {
	check    repository.MergeCheck
	err      string
	selected int

	// text is the chosen file as the merge would write it, markers included.
	text        string
	textPath    string
	textLoading bool
	textErr     string
}

// compareMergeMode says the refs mean "merge To into From": the modes that
// look at what a merge would bring or do.
func (a *app) compareMergeMode() bool {
	return a.compare.mode == compareModeBranch || a.compare.mode == compareModeConflicts
}

// startConflictCheck reads, for beginCompare, whether merging `to` into `from`
// would conflict. Nothing in the repository changes.
func (a *app) startConflictCheck(from, to string) {
	a.compare.conflicts = compareConflictsState{selected: -1}
	session := a.session
	generation := a.generation
	token := a.compare.token
	ctx := a.repositoryWork.Context()
	go func() {
		defer a.recoverBackground()
		var check repository.MergeCheck
		var err error
		if checker, ok := session.(mergeCheckSession); ok {
			check, err = checker.CheckMerge(ctx, from, to)
		} else {
			err = repository.ErrMergeCheckUnsupported
		}
		a.updateChanged(func() bool {
			if generation != a.generation || token != a.compare.token {
				return false
			}
			a.compare.filesLoading = false
			switch {
			case errors.Is(err, repository.ErrMergeCheckUnsupported):
				a.compare.conflicts.err = tr("This Git cannot check a merge without doing it; Git 2.38 or newer is needed.")
			case err != nil:
				a.compare.conflicts.err = safeError(err)
			default:
				a.compare.conflicts.check = check
				if len(check.Conflicts) > 0 {
					a.selectConflict(0)
				}
			}
			return a.workspaceTab == sectionCompare
		})
	}()
}

// selectConflict chooses a conflicted file and reads its merged text.
func (a *app) selectConflict(index int) {
	state := &a.compare.conflicts
	if index < 0 || index >= len(state.check.Conflicts) {
		return
	}
	path := state.check.Conflicts[index].Path
	if state.selected == index && state.textPath == path {
		return
	}
	state.selected, state.textPath = index, path
	state.text, state.textErr, state.textLoading = "", "", true
	session := a.session
	generation := a.generation
	token := a.compare.token
	tree := state.check.Tree
	ctx := a.repositoryWork.Context()
	go func() {
		defer a.recoverBackground()
		var text string
		var err error
		if checker, ok := session.(mergeCheckSession); ok {
			text, err = checker.MergeCheckFile(ctx, tree, path)
		} else {
			err = repository.ErrMergeCheckUnsupported
		}
		a.updateChanged(func() bool {
			if generation != a.generation || token != a.compare.token || a.compare.conflicts.textPath != path {
				return false
			}
			a.compare.conflicts.textLoading = false
			if err != nil {
				a.compare.conflicts.textErr = safeError(err)
			} else {
				a.compare.conflicts.text = text
			}
			return a.workspaceTab == sectionCompare
		})
	}()
}

// mergeTargetIsCheckedOut says the first ref is the branch the repository has
// checked out, the only one a merge can be made into without switching to it.
func (a *app) mergeTargetIsCheckedOut() bool {
	from := strings.TrimSpace(a.compare.appliedFrom)
	branch := a.snapshot.Branch
	if from == "" || branch == "" {
		return false
	}
	return from == "HEAD" || from == branch || from == "refs/heads/"+branch
}

// confirmMergeChecked asks before merging the checked ref into the checked-out
// branch, saying which merges into which and how many files conflicted when it
// was checked.
func (a *app) confirmMergeChecked() {
	if a.actionBusy || a.session == nil || !a.mergeTargetIsCheckedOut() {
		return
	}
	into, from := shortCompareRef(a.compare.appliedFrom), shortCompareRef(a.compare.appliedTo)
	// Git writes the merged ref as given into the merge commit's message, so a
	// full "refs/heads/main" would read that way in the history.
	source := a.preferShortRef(strings.TrimSpace(a.compare.appliedTo))
	conflicts := len(a.compare.conflicts.check.Conflicts)
	detail := tr("The check found no conflicts. Git will create a merge commit when a fast-forward is not possible.")
	if conflicts > 0 {
		detail = trf("%d files conflicted in the check. Git will stop the merge with those files marked; resolve them in Changes, or abort the merge there.", conflicts)
	}
	a.askConfirm(confirmRequest{
		title:        "Merge Branch",
		message:      trf("Merge %[1]s into %[2]s?", from, into),
		detail:       detail,
		flow:         &confirmFlow{lead: tr("Merging"), source: from, link: tr("into"), target: into},
		badges:       []confirmBadge{{label: tr("Conflicting files"), value: strconv.Itoa(conflicts)}},
		confirmLabel: "Merge",
		run: func() {
			a.beginRepositoryActionMessage(trf("Merged %[1]s into %[2]s", from, into), "",
				func(ctx context.Context, session repository.Session) error {
					return requireBranchRemoteSession(session).MergeBranch(ctx, source)
				}, nil)
		},
	})
}

// compareMergeButton starts the merge the check was for. It only offers it for
// the checked-out branch, which is where a merge lands.
func (a *app) compareMergeButton() {
	ui.Spacer()
	ui.DynamicOn(live(a.mergeTargetIsCheckedOut), func(can bool) {
		button := compactTextButton(navPrimaryButton(tr("Merge now"))).Disabled(liveBool(func() bool { return a.actionBusy || !can }))
		if can {
			button.Tooltip(tr("Merge the second ref into the checked-out branch, after you confirm"))
		} else {
			button.Tooltip(trf("Check out %s first: a merge lands in the checked-out branch.", shortCompareRef(a.compare.appliedFrom)))
		}
		button.OnClick(handler(a.confirmMergeChecked))
	})
}

// compareConflictsView is the Conflicts tab's result: a read-only report of
// what merging the second ref into the first would do.
func (a *app) compareConflictsView() {
	type shown struct {
		loading, unread bool
		err, from, to   string
		conflicts       int
	}
	center := s.Of(s.Grow(1), s.Align(s.Center), s.Justify(s.Center))
	muted := s.TextColor(s.Palette.TextMuted)
	ui.DynamicOn(live(func() shown {
		return shown{a.compare.filesLoading, a.compare.appliedFrom == "", a.compare.conflicts.err,
			shortCompareRef(a.compare.appliedFrom), shortCompareRef(a.compare.appliedTo), len(a.compare.conflicts.check.Conflicts)}
	}), func(now shown) {
		switch {
		case now.loading:
			ui.Row().Style(center, s.Gap(8)).Children(func() {
				ui.Spinner().Label(tr("Checking for conflicts"))
				ui.Text(tr("Checking for conflicts…")).Style(muted)
			})
		case now.unread:
			a.emptyRegion("empty-compare", tr("Choose two refs, then Compare."), ui.Column().Style(center, s.Gap(6))).Children(func() {
				ui.Text(tr("Choose two refs, then Compare.")).Style(s.FontWeight(s.Bold))
				ui.Text(tr("Conflicts checks whether merging the second ref into the first would conflict.")).Style(muted)
			})
		case now.err != "":
			ui.Column().Style(center, s.Gap(10)).Children(func() {
				ui.Text(tr("The merge could not be checked.")).Style(s.FontWeight(s.Bold))
				ui.Text(now.err).Style(s.TextColor(s.Palette.Danger), s.TextAlign(s.Center))
				navButton(tr("Try again")).OnClick(handler(a.beginCompare))
			})
		default:
			ui.Column().Style(s.Grow(1), s.MinHeight(0), s.Gap(10)).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.Wrap(true)).Children(func() {
					badgePill(lockIcon, tr("Read-only"),
						tr("This check merges in memory. Nothing in your working tree, index or branches changes."), s.Palette.Accent)
					if now.conflicts == 0 {
						badgePill(commandSuccessIcon, trf("No conflicts: %[2]s merges into %[1]s cleanly", now.from, now.to), "", s.Palette.Success)
					} else {
						badgePill(conflictIcon, trf("%[3]d files would conflict merging %[2]s into %[1]s", now.from, now.to, now.conflicts), "", s.Palette.Warning)
					}
					a.compareMergeButton()
				})
				if now.conflicts == 0 {
					ui.Column().Style(center).Children(func() {
						ui.Text(tr("Nothing needs resolving before this merge.")).Style(muted)
					})
					return
				}
				ui.Row().Style(s.Grow(1), s.MinHeight(0), s.Gap(12)).Children(func() {
					a.compareConflictList(now.conflicts)
					a.compareConflictText()
				})
			})
		}
	})
}

func (a *app) compareConflictList(count int) {
	ui.ScrollView().Label(tr("Conflicted files")).Style(s.Width(320), s.NoShrink(true), s.MinHeight(0)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Gap(4), themed(func(t *ui.Theme) s.Attr { return s.Padding(0, scrollbarGutter(t), 0, 0) })).Children(func() {
			for index := range count {
				conflict := a.compare.conflicts.check.Conflicts[index]
				row := navButtonBase().Label(conflict.Path).Style(s.Width(s.Fill), s.MinWidth(0), s.Padding(6, 8), s.Gap(8),
					s.Align(s.Center), s.Justify(s.Start), themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) }),
					s.Dynamic(func() s.Attr {
						if a.compare.conflicts.selected == index {
							return s.Background(s.Palette.SurfaceHover)
						}
						return s.Of()
					})).OnClick(handler(func() { a.selectConflict(index) }))
				row.Children(func() {
					ui.Icon(conflictIcon).Style(s.FontSize(14), s.NoShrink(true), s.TextColor(s.Palette.Warning))
					ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(1)).Children(func() {
						ui.Text(conflict.Path).Style(s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0))
						if len(conflict.Messages) > 0 {
							ui.Text(conflictKind(conflict.Messages[0])).Style(s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0),
								s.TextColor(s.Palette.TextMuted), smallText(1))
						}
					})
				})
			}
		})
	})
}

// conflictKind is the part of Git's message that names the kind of conflict:
// "content", "modify/delete", "add/add".
func conflictKind(message string) string {
	if open := strings.Index(message, "("); open >= 0 {
		if end := strings.Index(message[open:], ")"); end > 0 {
			return message[open+1 : open+end]
		}
	}
	return message
}

func (a *app) compareConflictText() {
	type shown struct {
		path, text, err string
		loading         bool
	}
	ui.Column().Style(s.Grow(1), s.MinWidth(0), s.MinHeight(0), s.Gap(8)).Children(func() {
		ui.DynamicOn(live(func() shown {
			state := a.compare.conflicts
			return shown{state.textPath, state.text, state.textErr, state.textLoading}
		}), func(now shown) {
			switch {
			case now.loading:
				ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
					ui.Spinner().Label(tr("Reading the merged file"))
					ui.Text(tr("Reading the merged file…")).Style(s.TextColor(s.Palette.TextMuted))
				})
			case now.err != "":
				ui.Text(now.err).Style(s.TextColor(s.Palette.Danger))
			case now.path == "":
				ui.Text(tr("Select a file to see its conflict.")).Style(s.TextColor(s.Palette.TextMuted))
			default:
				ui.Text(now.path).Style(s.FontWeight(s.Bold), s.SingleLine(true), s.Ellipsis("…"))
				lines := strings.Split(strings.TrimRight(now.text, "\n"), "\n")
				cut := len(lines) > compareConflictsLines
				if cut {
					lines = lines[:compareConflictsLines]
				}
				ui.ScrollView().Label(tr("Merged file with conflict markers")).Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill)).Children(func() {
					ui.Column().Style(s.Width(s.Fill), s.NoShrink(true), themed(func(t *ui.Theme) s.Attr { return s.Padding(0, scrollbarGutter(t), 0, 0) })).Children(func() {
						for _, line := range lines {
							color := s.Palette.Text
							if strings.HasPrefix(line, "<<<<<<<") || strings.HasPrefix(line, "=======") || strings.HasPrefix(line, ">>>>>>>") || strings.HasPrefix(line, "|||||||") {
								color = s.Palette.Warning
							}
							ui.Text(line).Style(s.Font(a.settings.BufferFont), s.TextColor(color), s.MinHeight(18))
						}
						if cut {
							ui.Text(tr("The rest of the file is not shown.")).Style(s.TextColor(s.Palette.TextMuted), smallText(1))
						}
					})
				})
			}
		})
	})
}
