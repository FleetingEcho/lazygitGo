package app

import (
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
	case a.commitWords().empty():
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
		Style(smallText(1), s.NoShrink(true)).
		Disabled(liveBool(func() bool { return !a.commitAmend && !a.canAmendLast() || a.actionBusy }))
}

// commitBoxOptions is the line under the message: the tick that amends, and,
// as the box shows only the first line, a word that there is more.
func (a *app) commitBoxOptions() {
	ui.Row().Style(s.Align(s.Center), s.Gap(8), s.MinWidth(0), s.Wrap(true)).Children(func() {
		a.commitAmendCheckbox()
		ui.Spacer()
		a.commitDescriptionNote(func() string { return a.commitBody })
	})
}

// commitDescriptionNote says that the message has a description, and opens it.
func (a *app) commitDescriptionNote(body func() string) {
	ui.Show(live(func() bool { return strings.TrimSpace(body()) != "" }), func() {
		smallTextButton(navButton(tr("Has a description"))).Tooltip(live(body)).Style(smallText(1), s.NoShrink(true)).
			OnClick(handler(func() { a.openCommitForm(false) }))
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
		if a.jjMode() {
			return pasteCommitMessage(summary, text, a.jjBody, a.editJJBody)
		}
		return pasteCommitMessage(summary, text, func() string { return a.commitBody }, func(v string) { a.commitBody = v })
	}))
}
