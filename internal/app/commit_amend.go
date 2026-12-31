package app

import (
	"context"
	"strings"
	"time"
	"unicode"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// commitWords is a commit message as the commit box holds it.
type commitWords struct{ summary, body string }

func (w commitWords) empty() bool {
	return strings.TrimSpace(w.summary) == "" && strings.TrimSpace(w.body) == ""
}

func (w commitWords) same(other commitWords) bool {
	return strings.TrimSpace(w.summary) == strings.TrimSpace(other.summary) &&
		strings.TrimSpace(w.body) == strings.TrimSpace(other.body)
}

// commitAmendState is what "Amend last commit" needs while it is ticked: which
// commit it is about, the message read from it, and what the box held before.
type commitAmendState struct {
	head   string
	filled commitWords
	// draft is the message being written when the box was ticked. It comes back
	// when the tick is taken off.
	draft   commitWords
	loading bool
	token   int
	// kept is an edited message whose tick was taken off, for another tick on
	// the same commit.
	keptHead         string
	kept, keptFilled commitWords
}

func (a *app) commitWords() commitWords { return commitWords{a.commitSummary, a.commitBody} }

func (a *app) setCommitWords(w commitWords) { a.commitSummary, a.commitBody = w.summary, w.body }

// canAmendLast reports whether there is a last commit that can be amended now.
// Git refuses in the middle of a merge, and other operations make their own.
func (a *app) canAmendLast() bool {
	return !a.jjMode() && a.session != nil && !a.actionBusy && a.snapshot.HeadHash != "" && a.snapshot.Operation == ""
}

// setCommitAmend ticks or clears "Amend last commit". Ticked, the box holds the
// last commit's whole message; cleared, what was being written comes back.
func (a *app) setCommitAmend(on bool) {
	if on == a.commitAmend {
		return
	}
	if !on {
		a.leaveCommitAmend()
		return
	}
	if !a.canAmendLast() {
		return
	}
	state := &a.amend
	a.commitAmend = true
	state.head, state.draft = a.snapshot.HeadHash, a.commitWords()
	state.token++
	if state.keptHead == state.head {
		state.filled = state.keptFilled
		a.setCommitWords(state.kept)
		return
	}
	// The list knows only the subject. Until the whole message is read nothing
	// can be committed, or its description would be lost.
	state.loading, state.filled = true, commitWords{}
	a.setCommitWords(commitWords{})
	token, session, ctx := state.token, a.session, a.repositoryWork.Context()
	commit := repository.Commit{Hash: state.head}
	go func() {
		defer a.recoverBackground()
		message, err := requireHistorySession(session).CommitMessage(ctx, commit)
		a.update(func() {
			if token != a.amend.token || !a.commitAmend {
				return
			}
			a.amend.loading = false
			if err != nil {
				a.leaveCommitAmend()
				a.notifyToast(appToast{kind: "error", title: "Could not read the last commit's message", description: safeError(err)})
				return
			}
			a.amend.filled = commitWords{message.Summary, message.Description}
			a.setCommitWords(a.amend.filled)
		})
	}()
}

// leaveCommitAmend takes the tick off and brings the draft back. An edited
// message is kept in case the tick returns.
func (a *app) leaveCommitAmend() {
	if !a.commitAmend {
		return
	}
	state := &a.amend
	state.keptHead = ""
	if words := a.commitWords(); !state.loading && !words.same(state.filled) {
		state.keptHead, state.kept, state.keptFilled = state.head, words, state.filled
	}
	a.commitAmend = false
	a.setCommitWords(state.draft)
	state.token++
	state.loading, state.draft, state.filled = false, commitWords{}, commitWords{}
}

// finishCommitAmend is leaveCommitAmend after the amended commit was made.
func (a *app) finishCommitAmend() {
	a.leaveCommitAmend()
	a.amend = commitAmendState{token: a.amend.token}
}

// followCommitAmend takes the tick off when the last commit is another one, or
// an operation began: the message in the box is not about it. Nothing written is
// lost: edited words stay in the box, below the draft if there was one.
func (a *app) followCommitAmend() {
	if !a.commitAmend || a.actionBusy || a.snapshot.HeadHash == a.amend.head && a.snapshot.Operation == "" {
		return
	}
	words, edited := a.commitWords(), !a.amend.loading && !a.commitWords().same(a.amend.filled)
	a.leaveCommitAmend()
	a.amend.keptHead = "" // the edited words are in the box
	switch {
	case !edited || words.empty():
	case !a.commitWritten():
		a.setCommitWords(words)
	default:
		var parts []string
		for _, part := range []string{a.commitBody, words.summary, words.body} {
			if strings.TrimSpace(part) != "" {
				parts = append(parts, strings.TrimRightFunc(part, unicode.IsSpace))
			}
		}
		a.commitBody = strings.Join(parts, "\n\n")
		a.notifyToast(appToast{kind: "warning", title: "The last commit is no longer the one you were editing",
			description: tr("Your draft is back, and the message you edited was added to its description."), timeout: 12 * time.Second})
	}
}

// amendHasChanges reports whether amending would change the last commit: with
// nothing staged, its message has to be another one.
func (a *app) amendHasChanges() bool {
	return a.commitAmend && !a.amend.loading &&
		(hasStagedFiles(a.snapshot.Files) || !a.commitWords().same(a.amend.filled))
}

// commitHasContent reports whether a commit made now would hold something.
func (a *app) commitHasContent() bool {
	if a.commitAmend {
		return a.amendHasChanges()
	}
	return hasStagedFiles(a.snapshot.Files) || a.mergeCommitReady()
}

func (a *app) commitAmendCheckbox() {
	recordedInput(ui.Checkbox(bindFunc(func() bool { return a.commitAmend }, a.setCommitAmend), tr("Amend last commit"))).
		Label(tr("Amend last commit")).Tooltip(tr("Change the last commit: its message is filled in, and staged changes are added to it")).
		Style(smallText(1), s.NoShrink(true), s.TextColor(s.Palette.TextMuted)).
		Disabled(liveBool(func() bool { return !a.commitAmend && !a.canAmendLast() || a.actionBusy }))
}

const (
	amendDetail       = "This rewrites the latest commit with the staged changes and the entered message. Published history will require a force push."
	amendPushedDetail = "The last commit is already on a remote. Amending replaces it, so the branch will need a force push, and anyone who has the old commit will be affected."
)

// amendCheckTimeout is how long the question whether the last commit was pushed
// may take. An amend that cannot tell asks.
const amendCheckTimeout = 5 * time.Second

// amendAsking amends at once while the last commit is only here, and asks first
// when it was pushed: only then does it reach beyond this repository.
func (a *app) amendAsking(summary string, amend func()) {
	session, ok := a.session.(repository.HeadRemoteSession)
	if !ok {
		a.askAmend(summary, amendDetail, amend)
		return
	}
	if a.actionBusy || a.commitChecking {
		return
	}
	a.commitChecking = true
	generation, token := a.generation, a.amend.token
	parent := a.repositoryWork.Context()
	go func() {
		defer a.recoverBackground()
		ctx, cancel := context.WithTimeout(parent, amendCheckTimeout)
		defer cancel()
		pushed, err := session.HeadOnRemote(ctx)
		a.update(func() {
			if generation != a.generation {
				return
			}
			a.commitChecking = false
			switch {
			case !a.commitAmend || token != a.amend.token:
				// The tick was taken off meanwhile.
			case err != nil:
				a.askAmend(summary, amendDetail, amend)
			case pushed:
				a.askAmend(summary, amendPushedDetail, amend)
			default:
				amend()
			}
		})
	}()
}

// askAmend asks before the last commit is replaced, naming it.
func (a *app) askAmend(summary, detail string, amend func()) {
	target, detail := summary, tr(detail)
	if commit, ok := a.headCommit(); ok {
		target = trf("Rewrite commit %s “%s”?", commit.ShortHash, commit.Subject)
		detail = trf("New message: %s", summary) + "\n\n" + detail
	}
	a.askConfirm(confirmRequest{title: "Amend commit", message: target, detail: detail, confirmLabel: "Amend", destructive: true, run: amend})
}

// skipsHooks reports whether the next commit leaves the hooks out. An amend
// runs them.
func (a *app) skipsHooks() bool { return a.commitSkipHooks && !a.commitAmend }

const (
	skipChecksText = "Commit the staged changes without running the pre-commit and commit-msg hooks"
	skipAllText    = "Commit the staged changes without running any Git hook on this computer. This leaves out the hooks of Git LFS too; hooks on the server and CI still run."
)

// skippedHooksText says which hooks the tick leaves out.
func (a *app) skippedHooksText() string {
	if a.commitSkipAll {
		return skipAllText
	}
	return skipChecksText
}

func (a *app) commitSkipHooksCheckbox() {
	disabled := liveBool(func() bool { return a.commitAmend || a.actionBusy })
	ui.Row().Style(s.Align(s.Center), s.Gap(6), s.MinWidth(0), s.MaxWidth(s.Percent(100)), s.Wrap(true)).Children(func() {
		recordedInput(ui.Checkbox(bindFunc(a.skipsHooks, func(on bool) { a.commitSkipHooks, a.commitSkipAll = on, false }), tr("Skip verification"))).
			Label(tr("Skip verification")).Tooltip(live(func() string { return tr(a.skippedHooksText()) })).
			Style(smallText(1), s.NoShrink(true), s.TextColor(s.Palette.TextMuted)).
			Disabled(disabled)
		ui.Show(live(a.skipsHooks), func() { a.skippedHooksSelect(disabled) })
	})
}

// skippedHooksSelect chooses which hooks the ticked commit leaves out.
func (a *app) skippedHooksSelect(disabled func() bool) {
	names := map[bool]string{false: tr("Checks only"), true: tr("All local hooks")}
	rounded := themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) })
	selects := ui.SelectBase(bind(&a.commitSkipAll))
	selects.Trigger.Label(tr("Hooks to skip")).Tooltip(live(func() string { return tr(a.skippedHooksText()) })).Disabled(disabled).
		Style(smallText(1), s.MinWidth(0), s.Padding(1, 6), s.Gap(4), s.Align(s.Center), s.Background(s.Transparent),
			s.BorderWidth(1), s.BorderColor(s.Palette.Border), rounded)
	selects.Trigger.Children(func() {
		ui.Text(live(func() string { return names[a.commitSkipAll] })).Style(s.SingleLine(true), s.MinWidth(0), s.Ellipsis("…"))
		ui.Icon(chevronDownIcon).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
	})
	recordedInput(selects.Trigger)
	selects.Popup(func(panel ui.Element) {
		panel.Style(s.Padding(4), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border), rounded)
		for _, all := range []bool{false, true} {
			text := skipChecksText
			if all {
				text = skipAllText
			}
			selects.Item(all).Label(names[all]).Tooltip(tr(text)).
				Style(s.Padding(6, 10), s.Hover(s.Background(s.Palette.SurfaceHover)), s.Focused(s.Background(s.Palette.SurfaceHover))).
				Children(func() { ui.Text(names[all]).Style(smallText(1), s.SingleLine(true)) })
		}
	})
}

// commitOptionTicks are the ticks that change what the Commit button does.
func (a *app) commitOptionTicks() {
	ui.Row().Style(s.Align(s.Center), s.Gap(16), s.MinWidth(0), s.Wrap(true)).Children(func() {
		a.commitAmendCheckbox()
		a.commitSignOffCheckbox()
		a.commitSkipHooksCheckbox()
	})
}

// commitBoxOpen reports whether the description and the options show under the
// commit message.
func (a *app) commitBoxOpen() bool { return a.settings.CommitBoxOpen || a.commitBoxShown }

func (a *app) toggleCommitBox() {
	a.settings.CommitBoxOpen, a.commitBoxShown = !a.commitBoxOpen(), false
	a.saveSettings()
}

// commitFoldWidth is how wide the arrow before the message is. What it shows
// is indented by it, so everything written lines up.
const (
	commitFoldWidth = float32(22)
	commitCardGap   = float32(6)
)

// commitFieldStyle is the message field's: its text and padding alone give the
// folded card its height, the one of the search field below.
func commitFieldStyle() s.Attr {
	return s.Of(s.Grow(1), s.MinWidth(0), s.Background(s.Transparent), s.BorderWidth(0), s.Padding(6, 0))
}

// commitCardButton fits a button of the message's row into that height.
func commitCardButton(button ui.Element) ui.Element {
	return button.Style(s.NoShrink(true), s.Padding(2, 10))
}

// commitBoxFolded shows the buttons beside the message while nothing is below.
func (a *app) commitBoxFolded(buttons func()) {
	ui.Show(live(func() bool { return !a.commitBoxOpen() }), func() {
		ui.Row().Style(s.Gap(6), s.NoShrink(true)).Children(buttons)
	})
}

// commitCard is the one frame around the message, its description and options.
func commitCard(content func()) {
	ui.Column().Style(s.Padding(0, 3, 0, 4), s.Gap(commitCardGap), s.Background(s.Palette.Surface),
		s.BorderWidth(1), s.BorderColor(s.Palette.Border), cockpitRadius(2),
		s.FocusWithin(s.BorderColor(s.Palette.Accent))).Children(content)
}

// commitBoxFold is the arrow before the message. Folded, a dot on it tells that
// something in there is in use.
func (a *app) commitBoxFold(used func() bool) {
	word := live(func() string {
		if a.commitBoxOpen() {
			return tr("Hide the description and options")
		}
		return tr("Show the description and options")
	})
	button := navButtonBase()
	button.Label(word).Tooltip(word).Style(s.NoShrink(true), s.Position(s.Relative), s.Width(commitFoldWidth), s.Height(22), s.Padding(0),
		s.Align(s.Center), s.Justify(s.Center)).OnClick(handler(a.toggleCommitBox))
	button.Children(func() {
		ui.DynamicOn(live(a.commitBoxOpen), func(open bool) {
			arrow := chevronRightIcon
			if open {
				arrow = chevronDownIcon
			}
			ui.Icon(arrow).Style(s.FontSize(16), s.TextColor(s.Palette.TextMuted))
		})
		ui.Show(live(func() bool { return !a.commitBoxOpen() && used() }), func() {
			ui.Box().Style(s.Position(s.Absolute), s.Top(1), s.Right(1), s.Width(7), s.Height(7), cornerRadius(4), s.Background(s.Palette.Accent))
		})
	})
}

// commitBoxDetails is what the arrow shows: the description and, for Git, the
// options. The buttons come last, below all that is filled in.
func (a *app) commitBoxDetails(body *ui.Signal[string], disabled func() bool, options, buttons func()) {
	ui.Show(live(a.commitBoxOpen), func() {
		size := bind(&a.commitBodyHeight)
		height := func() float32 { return a.commitBodyShown(size.Get()) }
		indent := commitFoldWidth + commitCardGap
		line := func() {
			ui.Box().Style(s.Height(1), s.NoShrink(true), s.Margin(0, 0, 0, indent), s.Background(s.Palette.Border))
		}
		line()
		details := ui.TextAreaBase(body).Placeholder(a.descriptionHint("Description (optional)"))
		a.checksBody(details, body.Get)
		details.Label(tr("Commit description")).
			Style(s.Dynamic(func() s.Attr { return s.Height(height()) }), s.NoShrink(true), s.MinWidth(0), s.Margin(0, 0, 0, indent), s.Padding(2, 0), s.BorderWidth(0), s.Background(s.Transparent)).
			Disabled(liveBool(disabled))
		line()
		ui.Row().Style(s.Margin(0, 0, 0, indent), s.Gap(8), s.Align(s.End)).Children(func() {
			ui.Box().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Padding(2, 0)).Children(func() {
				if options != nil {
					options()
				}
			})
			ui.Row().Style(s.Gap(6), s.NoShrink(true)).Children(buttons)
		})
		commitBoxGrip(height, func(to float32) { size.Set(a.commitBodyShown(to)) })
	})
}

const (
	commitBodyUsual = float32(72)
	commitBodyLeast = float32(40)
	// commitBodyLeaves is what a tall description leaves the rest of the pane:
	// the header, the message, the options, and some of the files.
	commitBodyLeaves = float32(320)
)

// commitBodyShown is height within what the pane has room for. The height the
// user chose stays for when there is more.
func (a *app) commitBodyShown(height float32) float32 {
	if a.changesPaneSize != nil {
		if room := a.changesPaneSize.Get().Height; room > 0 {
			height = min(height, room-commitBodyLeaves)
		}
	}
	return max(height, commitBodyLeast)
}

// commitBoxGrip is the bottom edge of the open commit box. Dragging it gives the
// description more room or less, and a double click the usual.
func commitBoxGrip(height func() float32, resize func(float32)) {
	over, held := ui.NewSignal(false), ui.NewSignal(false)
	active := func() bool { return over.Get() || held.Get() }
	grip := ui.Row().Label(tr("Drag to resize the description")).Tooltip(tr("Drag to resize the description")).
		Style(s.Width(s.Fill), s.Height(paneResizeHitWidth), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorResizeNS))
	grip.OnHover(safeEvent(func(in bool) { over.Set(in) }))
	var from, start float32
	grip.OnPointer(safeEvent(func(event ui.PointerEvent) {
		switch event.Kind {
		case ui.PointerPress:
			if event.Button != 0 {
				return
			}
			if event.Clicks == 2 {
				held.Set(false)
				resize(commitBodyUsual)
				return
			}
			from, start = ui.Untrack(height), event.Window.Y
			held.Set(true)
		case ui.PointerMove:
			if held.Peek() && event.Window.Y != start {
				resize(from + event.Window.Y - start)
			}
		case ui.PointerRelease, ui.PointerCancel:
			held.Set(false)
		}
	}))
	grip.Children(func() {
		// It shows at rest, short and quiet, and as a line while it is used.
		ui.Box().PassThrough(true).Style(s.Height(3), cornerRadius(2), s.Dynamic(func() s.Attr {
			if active() {
				return s.Of(s.Width(s.Fill), s.Background(s.Palette.Accent))
			}
			return s.Of(s.Width(32), s.Background(s.Palette.Border))
		}))
	})
}

// pastedLineBreaks turns every way of ending a line into "\n", and drops the
// marks nobody sees that a file or a web page leaves at a line's start.
var pastedLineBreaks = strings.NewReplacer("\r\n", "\n", "\r", "\n", "\u2028", "\n", "\u2029", "\n", "\u0085", "\n",
	"\ufeff", "", "\u200b", "")

// splitPastedMessage takes a pasted message apart: the first line with words is
// the summary and what follows is the description, indents kept. As Git does,
// it lets blank lines go at both ends and leaves one of several between. lines
// is false for text without a line break, which is no message to split.
func splitPastedMessage(text string) (words commitWords, lines bool) {
	text = pastedLineBreaks.Replace(text)
	if !strings.Contains(text, "\n") {
		return commitWords{}, false
	}
	var body []string
	blank := false
	for line := range strings.SplitSeq(text, "\n") {
		line = strings.TrimRightFunc(line, unicode.IsSpace)
		switch {
		case line == "":
			blank = true
			continue
		case words.summary == "":
			words.summary = strings.TrimSpace(line)
		default:
			if blank && len(body) > 0 {
				body = append(body, "")
			}
			body = append(body, line)
		}
		blank = false
	}
	words.body = strings.Join(body, "\n")
	return words, true
}

// pasteCommitMessage puts a pasted message of several lines where it belongs:
// the summary over what is selected in the field, and the description after
// what there is of it. Text without a line break is left to the field.
func pasteCommitMessage(summary *ui.TextInputElement, text string, body func() string, setBody func(string)) bool {
	words, lines := splitPastedMessage(text)
	if !lines {
		return false
	}
	if words.summary == "" {
		return true // nothing but blank lines
	}
	if words.body != "" {
		description := words.body
		if old := strings.TrimRightFunc(body(), unicode.IsSpace); old != "" {
			description = old + "\n\n" + description
		}
		setBody(description)
	}
	start, end := summary.TextSelection()
	summary.ReplaceText(start, end, words.summary)
	return true
}

func (a *app) splitsPastedMessage(summary *ui.TextInputElement) {
	summary.OnPaste(safeEventBool(func(text string) bool {
		body, setBody := func() string { return a.commitBody }, func(v string) { a.commitBody = v }
		if a.jjMode() {
			body, setBody = a.jjBody, a.editJJBody
		}
		return pasteCommitMessage(summary, text, body, func(v string) {
			setBody(v)
			a.commitBoxShown = true
		})
	}))
}
