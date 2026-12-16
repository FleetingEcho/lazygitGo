package app

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/hooks"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// gitHooksState is where the open repository's Git hooks stand, as last read.
type gitHooksState struct {
	status repository.GitHooksStatus
	loaded bool
	busy   bool
	// loading is set while the status is being read, so a view that finds it
	// missing asks for it once.
	loading bool
	err     string
	// generation is the repository the state was read for.
	generation uint64
}

// gitHookBinary is the path of the app the Git hook files hand over to. A
// variable so tests can name a file of their own.
var gitHookBinary = func() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	return exe, nil
}

// gitHooksSession is the open repository when its Git hooks can be managed: a
// local Git repository, not an SSH workspace, whose hook files would have to
// run on a computer that has no lazygitGo.
func (a *app) gitHooksSession() (repository.GitHookSession, bool) {
	if a.session == nil || a.jjMode() || a.location.IsRemote() {
		return nil, false
	}
	session, ok := a.session.(repository.GitHookSession)
	return session, ok
}

// refreshGitHooks reads where the repository's Git hooks stand, behind the
// window: the files are read, nothing is run.
func (a *app) refreshGitHooks() {
	session, ok := a.gitHooksSession()
	if !ok || a.hooksRun.git.busy || a.hooksRun.git.loading {
		return
	}
	a.hooksRun.git.loading = true
	binary, err := gitHookBinary()
	if err != nil {
		binary = ""
	}
	generation := a.generation
	ctx := a.repositoryWork.Context()
	go func() {
		defer a.recoverBackground()
		status, err := session.GitHooksStatus(ctx, binary)
		a.update(func() {
			a.hooksRun.git.loading = false
			if ctx.Err() != nil || generation != a.generation {
				return
			}
			st := &a.hooksRun.git
			st.generation, st.loaded, st.status, st.err = generation, true, status, ""
			if err != nil {
				st.err = safeError(err)
			}
		})
	}()
}

// gitHookPlan is what an install would do, in words the question and the panel
// share: which hooks go into Git, which stay, and why a file is refused.
type gitHookPlan struct {
	inGit, partly, appOnly []string
	// problem is why nothing can be written, "" when it can.
	problem string
}

func (a *app) gitHookPlan(status repository.GitHooksStatus) gitHookPlan {
	var plan gitHookPlan
	for _, h := range a.hookList() {
		if !h.Enabled {
			continue
		}
		switch hooks.GitCoverageOf(h).Fit {
		case hooks.GitFull:
			plan.inGit = append(plan.inGit, tr(h.Name))
		case hooks.GitPart:
			plan.partly = append(plan.partly, tr(h.Name))
		default:
			plan.appOnly = append(plan.appOnly, tr(h.Name))
		}
	}
	switch {
	case status.Blocked != "":
		plan.problem = trf("Git is told to read hooks from %s, which another tool manages. lazygitGo does not write there.", status.Blocked)
	case len(status.Foreign()) > 0:
		plan.problem = trf("%s already exists and was not written by lazygitGo. It was left as it is, and nothing was installed.", strings.Join(status.Foreign(), ", "))
	case len(plan.inGit)+len(plan.partly) == 0:
		plan.problem = tr("None of the hooks that are on can run in Git. They only work inside lazygitGo.")
	}
	return plan
}

// confirmInstallGitHooks asks before writing hook files, and says what goes
// into Git and what stays behind.
func (a *app) confirmInstallGitHooks() {
	session, ok := a.gitHooksSession()
	if !ok || a.confirm != nil || a.hooksRun.git.busy {
		return
	}
	binary, err := gitHookBinary()
	if err != nil {
		a.notifyError(err)
		return
	}
	status, err := session.GitHooksStatus(a.repositoryWork.Context(), binary)
	if err != nil {
		a.notifyError(err)
		return
	}
	a.hooksRun.git.status, a.hooksRun.git.loaded = status, true
	plan := a.gitHookPlan(status)
	if plan.problem != "" {
		a.notify("warning", "Git hooks", plan.problem)
		return
	}
	var items []string
	if len(plan.inGit) > 0 {
		items = append(items, trf("Run in Git too: %s", strings.Join(plan.inGit, ", ")))
	}
	if len(plan.partly) > 0 {
		items = append(items, trf("Partly in Git (not for deleting a branch): %s", strings.Join(plan.partly, ", ")))
	}
	if len(plan.appOnly) > 0 {
		items = append(items, trf("Only in lazygitGo: %s", strings.Join(plan.appOnly, ", ")))
	}
	// The limits are sentences, which the notice's one-line rows would cut off,
	// so they are the question's own wrapped text.
	detail := strings.Join([]string{
		trf("Writes %s in %s.", strings.Join(repository.GitHookNames, ", "), status.Dir),
		tr("Commits and pushes made inside lazygitGo are judged by the app itself, so Git does not ask twice."),
		tr("Commits made while rebasing, merging or cherry-picking, and pushes of tags or deletions, are not checked."),
		tr("git commit --no-verify and git push --no-verify skip these hooks, as they skip any Git hook."),
		tr("Hooks that only ask need someone at a terminal to answer. Without one they stop the commit or push."),
		tr("If lazygitGo is moved or removed, the hook files do nothing until they are installed again."),
	}, "\n")
	found := confirmNotice{title: tr("What this does"), items: items, warn: true}
	label := "Install"
	if status.Any() {
		label = "Update"
	}
	a.askConfirm(confirmRequest{
		title:        "Run your hooks in Git too",
		message:      tr("Install your hooks as Git hooks in this repository, so commits and pushes made with git on the command line, by a script or by an agent are checked as well?"),
		confirmLabel: label,
		detail:       detail,
		notice:       func() confirmNotice { return found },
		run:          func() { a.installGitHooks(binary) },
	})
}

// installGitHooks writes the files, then runs each once the way Git would. A
// file that does not reach the app is taken out again: a hook that cannot take
// effect is worse than none, because it looks like protection.
func (a *app) installGitHooks(binary string) {
	session, ok := a.gitHooksSession()
	if !ok || a.hooksRun.git.busy {
		return
	}
	a.hooksRun.git.busy = true
	generation := a.generation
	ctx := a.repositoryWork.Context()
	go func() {
		defer a.recoverBackground()
		err := session.InstallGitHooks(ctx, binary)
		rolledBack := false
		if err == nil {
			if verr := session.VerifyGitHooks(ctx); verr != nil {
				_ = session.RemoveGitHooks(context.WithoutCancel(ctx))
				err, rolledBack = verr, true
			}
		}
		status, _ := session.GitHooksStatus(context.WithoutCancel(ctx), binary)
		a.update(func() {
			a.hooksRun.git.busy = false
			if generation != a.generation {
				return
			}
			a.hooksRun.git.status, a.hooksRun.git.loaded, a.hooksRun.git.err = status, true, ""
			switch {
			case err == nil:
				a.notify("", "Git hooks", tr("Your hooks now run in Git too. Each file was run once and reached lazygitGo."))
			case rolledBack:
				a.notify("error", "Git hooks", trf("The hook files did not work, so they were removed again and nothing is installed: %s", safeError(err)))
			default:
				a.notify("error", "Git hooks", trf("The hooks were not installed: %s", safeError(err)))
			}
		})
	}()
}

// confirmRemoveGitHooks asks before taking lazygitGo's hook files out.
func (a *app) confirmRemoveGitHooks() {
	session, ok := a.gitHooksSession()
	if !ok || a.confirm != nil || a.hooksRun.git.busy {
		return
	}
	a.askConfirm(confirmRequest{
		title:        "Remove Git hooks",
		message:      tr("Remove lazygitGo's Git hooks from this repository? Commits and pushes made on the command line are no longer checked. Files that someone else wrote are not touched."),
		confirmLabel: "Remove",
		destructive:  true,
		run: func() {
			generation := a.generation
			ctx := a.repositoryWork.Context()
			a.hooksRun.git.busy = true
			go func() {
				defer a.recoverBackground()
				err := session.RemoveGitHooks(ctx)
				a.update(func() {
					a.hooksRun.git.busy = false
					if generation != a.generation {
						return
					}
					if err != nil {
						a.notifyError(err)
					} else {
						a.notify("", "Git hooks", tr("lazygitGo's Git hooks were removed."))
					}
					a.hooksRun.git.loaded = false
					a.refreshGitHooks()
				})
			}()
		},
	})
}

// syncGitHookRuns brings the runs Git hooks made, outside the app, into the
// hook history.
func (a *app) syncGitHookRuns() {
	runs := readGitHookRuns(a.dataDir())
	kept := a.hooksRun.log[:0:0]
	for _, e := range a.hooksRun.log {
		if !strings.HasPrefix(e.source, "Git ") {
			kept = append(kept, e)
		}
	}
	for _, r := range runs {
		kept = append(kept, &hookLogEntry{when: r.When, branch: r.Branch, hooks: r.Hooks, outcome: r.Outcome, source: r.Source, lines: r.Lines})
	}
	sortHookLog(kept)
	if len(kept) > hookLogLimit {
		kept = kept[:hookLogLimit]
	}
	a.hooksRun.log = kept
}

func sortHookLog(list []*hookLogEntry) {
	for i := 1; i < len(list); i++ {
		for j := i; j > 0 && list[j].when.After(list[j-1].when); j-- {
			list[j], list[j-1] = list[j-1], list[j]
		}
	}
}

// gitHooksPanel shows whether the hooks also run in Git, and installs or
// removes them.
func (a *app) gitHooksPanel() {
	muted := s.TextColor(s.Palette.TextMuted)
	ui.DynamicOn(live(func() string {
		st := a.hooksRun.git
		return fmt.Sprintf("%v|%v|%s|%v|%d|%s", st.loaded, st.busy, st.err, st.status.Files, len(a.hookList()), st.status.Blocked)
	}), func(string) {
		_, available := a.gitHooksSession()
		// The status is read when the panel first shows it, and again for
		// another repository: the page can be reached in more than one way.
		if available && (!a.hooksRun.git.loaded || a.hooksRun.git.generation != a.generation) {
			a.hooksRun.git.loaded = false
			a.refreshGitHooks()
		}
		st := a.hooksRun.git
		ui.Column().Style(s.Width(s.Fill), s.Gap(6), s.Padding(12, 14), settingsCard(0.4, 4)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Align(s.Center)).Children(func() {
				ui.Text(tr("Git hooks")).Style(s.FontWeight(s.Bold))
				state, color := gitHooksStateName(available, st)
				hookChip(state, color)
				ui.Spacer()
				if available && st.loaded {
					ui.Show(func() bool { return !st.busy }, func() {
						if st.status.Any() {
							iconTextButton("Remove", "Remove lazygitGo's Git hooks from this repository", trashIcon, false, a.confirmRemoveGitHooks)
						}
						label := "Install in Git"
						if st.status.Any() && !st.status.Installed() {
							label = "Update"
						}
						if !st.status.Installed() {
							iconTextButton(label, "Run the hooks that are on in Git too, so the command line and agents are checked", hookIcon, true, a.confirmInstallGitHooks)
						}
					})
				}
			})
			switch {
			case !available:
				ui.Text(tr("Git hooks are written into a local Git repository. Open one to install them.")).Style(muted, smallText(1))
			case st.err != "":
				ui.Text(st.err).Style(s.TextColor(s.Palette.Danger), smallText(1))
			case !st.loaded:
				ui.Text(tr("Checking the repository's hooks…")).Style(muted, smallText(1))
			default:
				plan := a.gitHookPlan(st.status)
				ui.Text(trf("%d of the hooks that are on also run in Git, %d only in part, and %d only inside lazygitGo.", len(plan.inGit), len(plan.partly), len(plan.appOnly))).
					Style(muted, smallText(1))
				if plan.problem != "" && !st.status.Installed() {
					ui.Text(plan.problem).Style(s.TextColor(s.Palette.Warning), smallText(1))
				}
				ui.Text(tr("A commit or push made with git, by a script or by an agent, is checked. --no-verify skips it, as it skips any Git hook.")).Style(muted, smallText(1))
			}
		})
	})
}

func gitHooksStateName(available bool, st gitHooksState) (string, s.Color) {
	switch {
	case !available:
		return tr("Not available"), s.Palette.TextMuted
	case !st.loaded || st.busy:
		return tr("Working…"), s.Palette.TextMuted
	case st.status.Blocked != "" || len(st.status.Foreign()) > 0:
		return tr("Cannot install"), s.Palette.Warning
	case st.status.Installed():
		return tr("Installed"), s.Palette.Success
	case st.status.Any():
		return tr("Needs an update"), s.Palette.Warning
	}
	return tr("Not installed"), s.Palette.TextMuted
}

// hookGitChip says in a hook's row whether it also runs in Git.
func hookGitChip(h hooks.Hook) {
	c := hooks.GitCoverageOf(h)
	switch c.Fit {
	case hooks.GitFull:
		ui.Text(tr("Also in Git")).Style(smallText(2), s.TextColor(s.Palette.Accent), s.SingleLine(true), s.Padding(0, 7), s.Radius(999),
			s.Background(s.Palette.Accent.Alpha(0.14)), s.NoShrink(true)).Tooltip(tr("Runs in Git hooks too, once they are installed"))
	case hooks.GitPart:
		ui.Text(tr("Partly in Git")).Style(smallText(2), s.TextColor(s.Palette.Warning), s.SingleLine(true), s.Padding(0, 7), s.Radius(999),
			s.Background(s.Palette.Warning.Alpha(0.14)), s.NoShrink(true)).Tooltip(tr("Pushes and commits are checked in Git. Deleting a branch is only checked in lazygitGo, because Git has no hook for it."))
	default:
		ui.Text(tr("App only")).Style(smallText(2), s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.Padding(0, 7), s.Radius(999),
			s.Background(s.Palette.TextMuted.Alpha(0.14)), s.NoShrink(true)).Tooltip(tr("Only works inside lazygitGo: Git has no hook for deleting a branch."))
	}
}
