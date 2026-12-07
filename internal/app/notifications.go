package app

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// toastLifetime is how long a notification shows when nobody is pointing at it.
const toastLifetime = 3 * time.Second

// appToast is a notification queued by an action. Actions run while the
// window is neither building nor holding a context, so they queue the toast
// and the next frame adds it to MyGo's list, which owns its time and place.
type appToast struct {
	id          string
	kind        string
	title       string
	description string
	action      string
	onAction    func()
	moreActions []appToastAction
	timeout     time.Duration
}

// appToastAction adds a secondary action, such as Details beside Reveal,
// without hiding it in a notification's descriptive text.
type appToastAction struct {
	label    string
	onAction func()
}

// notifyToast queues a rich notification. A nonempty id replaces the visible
// notification in place, which keeps progress updates from accumulating.
// Descriptions must already be presentation-ready: translate known static text
// with tr/trf at the source, and leave dynamic paths and error payloads raw.
func (a *app) notifyToast(toast appToast) {
	toast.title = tr(toast.title)
	toast.description = shorten(repository.RedactSecrets(toast.description), 320)
	toast.action = tr(toast.action)
	for index := range toast.moreActions {
		toast.moreActions[index].label = tr(toast.moreActions[index].label)
	}
	// Hidden tabs may publish progress for a long time without building a
	// frame. Coalesce here as well as in MyGo so those updates cannot grow an
	// unbounded pending queue while no flushToasts call can run.
	if toast.id != "" && toast.timeout < 0 {
		for index := range a.pendingToasts {
			if a.pendingToasts[index].id == toast.id && a.pendingToasts[index].timeout < 0 {
				a.pendingToasts[index] = toast
				return
			}
		}
	}
	a.pendingToasts = append(a.pendingToasts, toast)
}

// notify queues a toast as the result of what the user just did. kind picks
// the color and icon: "success", "error", or anything else for an aside.
// Descriptions stay as written: they may be Git, server, OS, or user payloads,
// which must never be offered to the translation catalog as message keys.
func (a *app) notify(kind, title, description string) {
	a.pendingToasts = append(a.pendingToasts, appToast{
		kind:        kind,
		title:       tr(title),
		description: shorten(repository.RedactSecrets(description), 220),
		timeout:     4 * time.Second,
	})
}

// revealSavedFile shows a file in the desktop's file manager. It is a seam so a
// test can observe the request without opening a window.
var revealSavedFile = func(path string) { mygo.Shell.ShowItemInFolder(path) }

// notifySaved reports a file the user asked to save, with an Open action that
// shows it in the file manager. Files of a remote workspace are written on this
// computer too, so the action is always local.
func (a *app) notifySaved(title, path string) {
	a.notifyToast(appToast{
		kind:        "success",
		title:       title,
		description: path,
		action:      "Open",
		onAction:    func() { revealSavedFile(path) },
		timeout:     8 * time.Second,
	})
}

// notifyTranslated is the explicit boundary for a static, app-authored
// description. Formatted descriptions should use trf at their call site so
// only the known format string is translated, not its dynamic arguments.
func (a *app) notifyTranslated(kind, title, description string) {
	a.notify(kind, title, tr(description))
}

// notifyError reports a failed action, with the way to the command log that
// holds the command and the rest of its output. A known recovery becomes the
// primary action instead of leaving the user to find it in Git's output.
func (a *app) notifyError(err error, targets ...commandLogFailureTarget) {
	if err == nil {
		return
	}
	if errors.Is(err, repository.ErrPullRequestMissing) {
		a.notifyPullRequestMissing()
		return
	}
	if errors.Is(err, repository.ErrPullRequestSetup) && strings.Contains(strings.ToLower(err.Error()), "gitea") {
		// Like Bitbucket, Gitea access comes from a token saved in Git hosting
		// settings rather than a CLI login.
		a.notifyToast(appToast{
			kind:        "error",
			title:       "Set up Gitea access",
			description: tr("Add a Gitea access token, or the repository's owner/repository, in Git hosting settings, then retry. The server's answer is in the command log."),
			action:      "Git hosting settings",
			onAction:    a.openHostingAccess,
			moreActions: []appToastAction{{label: "View log", onAction: a.openGitCommandLog}},
			timeout:     12 * time.Second,
		})
		return
	}
	if errors.Is(err, repository.ErrPullRequestSetup) && strings.Contains(strings.ToLower(err.Error()), "bitbucket") {
		// Bitbucket has no CLI to install or sign in to: access comes from a
		// token saved in Git hosting settings.
		a.notifyToast(appToast{
			kind:        "error",
			title:       "Set up Bitbucket access",
			description: tr("Add a Bitbucket access token, or the repository's workspace/repository, in Git hosting settings, then retry. The server's answer is in the command log."),
			action:      "Git hosting settings",
			onAction:    a.openHostingAccess,
			moreActions: []appToastAction{{label: "View log", onAction: a.openGitCommandLog}},
			timeout:     12 * time.Second,
		})
		return
	}
	if errors.Is(err, repository.ErrPullRequestSetup) {
		tool := "gh"
		if strings.Contains(strings.ToLower(err.Error()), "glab") {
			tool = "glab"
		}
		a.notifyToast(appToast{
			kind:        "error",
			title:       trf("Set up %s for pull requests", tool),
			description: trf("Install %s or sign in with '%s auth login', then retry. The CLI output is in the command log.", tool, tool),
			action:      "View log",
			onAction:    a.openGitCommandLog,
			moreActions: []appToastAction{{label: "Set gh/glab path", onAction: a.openHostingToolPaths}},
			timeout:     12 * time.Second,
		})
		return
	}
	if errors.Is(err, repository.ErrPullDiverged) {
		a.notifyToast(appToast{
			kind:        "error",
			title:       "Choose how to pull",
			description: tr("Your local and remote branches have diverged. Merge preserves both histories; rebase replays your local commits on top of the remote tip."),
			action:      "Merge",
			onAction:    func() { a.confirmPullStrategy(repository.PullMerge) },
			moreActions: []appToastAction{
				{label: "Rebase", onAction: func() { a.confirmPullStrategy(repository.PullRebase) }},
				{label: "View log", onAction: a.openGitCommandLog},
			},
			timeout: 12 * time.Second,
		})
		return
	}
	if errors.Is(err, repository.ErrPushRejected) {
		a.notifyToast(appToast{
			kind:        "error",
			title:       "Pull first, then push",
			description: tr("The remote branch has changes you do not have locally. Pull and resolve any conflicts, then push again."),
			action:      "Pull now",
			onAction:    a.confirmPull,
			moreActions: []appToastAction{
				{label: "Force push with lease", onAction: a.confirmForcePushWithLease},
				{label: "View log", onAction: a.openGitCommandLog},
			},
			timeout: 12 * time.Second,
		})
		return
	}
	if denied, ok := repository.AsPermissionError(err); ok {
		// The operating system refused to change a file, which another user
		// owns. The same command with sudo runs in a terminal the user can see
		// and answer; nothing is run with more rights behind their back.
		a.notifyToast(appToast{
			kind:        "error",
			title:       "Permission denied",
			description: tr("Some files cannot be changed with your permissions. Run the same command with sudo in a terminal, where you can type your password."),
			action:      "Run as sudo",
			onAction:    func() { a.typeLineInNewTerminal("sudo " + denied.Command) },
			moreActions: []appToastAction{{label: "View log", onAction: a.openGitCommandLog}},
			timeout:     15 * time.Second,
		})
		return
	}
	if strings.Contains(err.Error(), ".lock") && strings.Contains(strings.ToLower(err.Error()), "file exists") {
		a.notifyToast(appToast{
			kind:        "error",
			title:       tr("Git is locked"),
			description: tr("Another Git process is running, or one stopped and left a .lock file in the .git folder. Wait for it to finish; if none is running, delete the lock file named in the log."),
			action:      tr("View log"),
			onAction:    a.openGitCommandLog,
			timeout:     12 * time.Second,
		})
		return
	}
	if lower := strings.ToLower(err.Error()); strings.Contains(lower, "could not apply") ||
		strings.Contains(lower, "conflict (") || strings.Contains(lower, "resolve all conflicts") ||
		strings.Contains(lower, "automatic merge failed") {
		// A rebase, merge, cherry-pick or revert that stops on a conflict is
		// a state to work in, not a failure: say so instead of echoing Git.
		a.notifyToast(appToast{
			kind:        "warning",
			title:       tr("Paused on a conflict"),
			description: tr("Resolve the conflicted files in Changes, then Continue, or Abort to go back."),
			action:      tr("Open Changes"),
			onAction:    func() { a.setWorkspaceTab(sectionChanges) },
			moreActions: []appToastAction{{label: "View log", onAction: a.openGitCommandLog}},
			timeout:     12 * time.Second,
		})
		return
	}
	openLog := a.openGitCommandLog
	if len(targets) > 0 {
		selected := targets[0]
		target := &selected
		openLog = a.openFailedCommandAction(target)
	}
	if toast, ok := a.remoteAccessToast(err, openLog); ok {
		a.notifyToast(toast)
		return
	}
	a.pendingToasts = append(a.pendingToasts, appToast{
		kind:        "error",
		title:       tr("Git action failed"),
		description: shorten(safeError(err), 220),
		action:      tr("View log"),
		onAction:    openLog,
		timeout:     8 * time.Second,
	})
}

// safeError is the presentation boundary for errors from Git and the OS.
// Keeping it beside the notification boundary makes it difficult for a new
// pane or action to accidentally display a credential-bearing remote URL.
func safeError(err error) string {
	if err == nil {
		return ""
	}
	return repository.RedactSecrets(err.Error())
}

// TODO(mygo 1.0): ui.Services is gone: take c := ui.Current() before a goroutine starts and change signals in c.Post
// notifyCopied writes text to the clipboard and says so, so a copy is never
// silent: what was copied is named, and the value itself shows for the ones
// that are hard to see (a hash, a branch name).
func (a *app) notifyCopied(services ui.Services, what, text string) {
	services.WriteClipboard(text)
	a.notify("success", tr("Copied ")+tr(what), text)
}

// shorten keeps a toast description to one readable line or two.
func shorten(text string, limit int) string {
	text = strings.TrimSpace(text)
	runes := []rune(text)
	if len(runes) <= limit {
		return text
	}
	return string(runes[:limit-1]) + "…"
}

// flushToasts turns the notifications actions queued into MyGo toasts, at the
// end of the build pass that has a context to add them with.
func (a *app) flushToasts() {
	c := ui.Current()
	for _, pending := range a.pendingToasts {
		// Every notification goes away after the same short time, whatever
		// asked for longer. The toolkit stops the clock while the pointer is
		// on it or focus is in it, so a notification being read stays. Only
		// a progress notification, which asks to stay until it is replaced
		// (a negative timeout), keeps showing.
		// A notification that asks the user to choose something (pull with
		// merge or rebase, open Changes) keeps the longer time it asked for:
		// three seconds is too short to read it and decide.
		offersChoice := (len(pending.moreActions) > 0 && pending.kind != "success") || pending.kind == "error"
		if pending.timeout >= 0 && !offersChoice {
			pending.timeout = toastLifetime
		}
		a.toastSeq++
		id := pending.id
		if id == "" {
			id = fmt.Sprintf("app-toast-%d", a.toastSeq)
		}
		c.AddToast(ui.Toast{
			ID:          id,
			Title:       pending.title,
			Description: pending.description,
			Type:        pending.kind,
			Timeout:     pending.timeout,
			Action:      pending.action,
			OnAction:    pending.onAction,
			Data:        pending.moreActions,
		})
	}
	a.pendingToasts = nil
}

// toastViewport gives the notifications the app's look: a card at the top
// right, below the window's own chrome, colored by what it reports, with a
// close control and the action the notification offers, such as opening the
// command log after a failure. The newest sits highest, where a new one
// always shows in the same place, clear of the work the eye was reading.
func (a *app) toastViewport(topInset float32) {
	c := ui.Current()
	theme := c.Theme()
	ui.ToastViewportBase(func(viewport ui.Element, toasts []ui.Toast) {
		// TODO(mygo 1.0): .Gap is an attribute now: put s.Gap(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Justify is an attribute now: put s.Justify(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .AlignItems is an attribute now: put s.Align(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
		viewport.Padding(topInset+16, 16, 16, 16).
			AlignItems(s.End).Justify(s.Start).Gap(8)
		for i := len(toasts) - 1; i >= 0; i-- {
			toast := toasts[i]
			// TODO(mygo 1.0): ui.ToastBase is gone: ToastViewportBase's toast function gets each toast's ToastParts, and c.AddToast adds one
			parts := ui.ToastBase(toast)
			icon, color := toastLook(theme, toast.Type)
			// TODO(mygo 1.0): .Shadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
			// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .MaxWidth is an attribute now: put s.MaxWidth(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Gap is an attribute now: put s.Gap(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .AlignItems is an attribute now: put s.Align(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Row is an attribute now: put s.Direction(s.Horizontal) in the element's Style, given a signal or a function of the state
			parts.Root.Row().AlignItems(s.Start).Gap(10).Padding(10, 12).
				Radius(theme.Radius+2).MaxWidth(400).
				Background(s.Palette.Surface).Border(1, color.Alpha(0.55)).
				Shadow(0, 8, 24, 0, s.RGBA(0, 0, 0, 0.22))
			parts.Root.Children(func() {
				// TODO(mygo 1.0): .TextColor(color) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Icon(icon).Style(s.FontSize(15), s.TextColor(color), s.Padding(1, 0))
				ui.Column().Style(s.Gap(3), s.Grow(1)).Children(func() {
					ui.Text(toast.Title).Style(s.FontWeight(s.Bold))
					if toast.Description != "" {
						ui.Text(toast.Description).Style(s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-1), s.MaxWidth(320))
					}
					extraActions, _ := toast.Data.([]appToastAction)
					if toast.Action != "" || len(extraActions) > 0 {
						ui.Row().Style(s.Gap(12), s.Align(s.Center)).Children(func() {
							if toast.Action != "" {
								action := navButtonBase().Label(toast.Action).Style(s.Padding(2, 0), s.Gap(4), s.AlignSelf(s.Start))
								// TODO(mygo 1.0): .TextColor is an attribute now: put s.TextColor(…) in the element's Style, given a signal or a function of the state
								action.TextColor(color)
								action.Children(func() {
									ui.Text(toast.Action).Style(s.FontSize(theme.FontSize-1), s.FontWeight(s.Bold))
								})
								action.OnClick(func() {
									if toast.OnAction != nil {
										toast.OnAction()
									}
									c.CloseToast(toast.ID)
								})
							}
							if actions, ok := toast.Data.([]appToastAction); ok {
								for _, extra := range actions {
									action := navButtonBase().Label(extra.label).Style(s.Padding(2, 0), s.AlignSelf(s.Start))
									// TODO(mygo 1.0): .TextColor is an attribute now: put s.TextColor(…) in the element's Style, given a signal or a function of the state
									action.TextColor(color)
									action.Children(func() {
										ui.Text(extra.label).Style(s.FontSize(theme.FontSize-1), s.FontWeight(s.Bold))
									})
									action.OnClick(func() {
										if extra.onAction != nil {
											extra.onAction()
										}
										c.CloseToast(toast.ID)
									})
								}
							}
						})
					}
				})
				dismiss := navButtonBase().Label(tr("Dismiss notification")).Style(s.Padding(2))
				dismiss.Children(func() {
					ui.Icon(closeIcon).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
				})
				dismiss.OnClick(func() {
					c.CloseToast(toast.ID)
				})
			})
		}
	})
}

// toastLook picks the icon and color a notification's kind shows with.
func toastLook(theme *ui.Theme, kind string) (*ui.SVG, s.Color) {
	switch kind {
	case "error":
		return conflictIcon, theme.Danger
	case "success":
		return commitIcon, theme.Success
	default:
		return appIcon, theme.Accent
	}
}

// notifyHostingNotApplied tells the user Git hosting is switched off for this
// repository and offers the way out: the configuration modal. One toast at a
// time, replaced in place, however many actions run into it.
func (a *app) notifyHostingNotApplied() {
	a.notifyToast(appToast{
		id:          "hosting-not-applied",
		kind:        "error",
		title:       "Git hosting is not applied",
		description: tr(hostingNotAppliedMessage),
		action:      "Set up configuration",
		onAction:    a.openHostingAccess,
		timeout:     12 * time.Second,
	})
}

// notifyPullRequestMissing keeps a non-existent PR distinct from a missing
// or unauthenticated CLI.
func (a *app) notifyPullRequestMissing() {
	a.notifyToast(appToast{
		kind:     "info",
		title:    tr("No pull request for this branch"),
		action:   "View log",
		onAction: a.openGitCommandLog,
		timeout:  10 * time.Second,
	})
}
