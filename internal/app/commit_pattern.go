package app

import (
	"regexp"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// conventionalCommitPattern is the Conventional Commits shape the pattern
// modal offers as a starting point.
const conventionalCommitPattern = `^(?<type>\w+)(?:\((?<scope>[^()]+)\))?(?<breaking>!)?:\s*(?<description>.+)`

// compileCommitPattern compiles a user pattern. An empty one is no pattern.
func compileCommitPattern(pattern string) (*regexp.Regexp, error) {
	if strings.TrimSpace(pattern) == "" {
		return nil, nil
	}
	return regexp.Compile(pattern)
}

// commitPattern is the pattern set for the open repository, "" when none is.
func (a *app) commitPattern() string {
	key := hostingBindingKey(a.remoteWebRepositoryKey())
	if key == "" {
		return ""
	}
	return a.settings.CommitPatterns[key]
}

// setCommitPattern stores the open repository's pattern; empty removes it.
func (a *app) setCommitPattern(pattern string) {
	key := hostingBindingKey(a.remoteWebRepositoryKey())
	if key == "" {
		return
	}
	if pattern == "" {
		delete(a.settings.CommitPatterns, key)
	} else {
		if a.settings.CommitPatterns == nil {
			a.settings.CommitPatterns = map[string]string{}
		}
		a.settings.CommitPatterns[key] = pattern
	}
	a.saveSettings()
}

// commitPatternRegexp is the compiled pattern the user applied, kept until it
// changes. A pattern that no longer compiles counts as none.
func (a *app) commitPatternRegexp() *regexp.Regexp {
	if pattern := a.commitPattern(); a.commitPatternSource != pattern {
		a.commitPatternSource = pattern
		a.commitPatternRe, _ = compileCommitPattern(pattern)
	}
	return a.commitPatternRe
}

// summaryMissesPattern says the summary is there and fails the applied
// pattern. It only informs: committing is never blocked by it.
func (a *app) summaryMissesPattern() bool {
	re := a.commitPatternRegexp()
	summary := strings.TrimSpace(a.commitSummary)
	return re != nil && summary != "" && !re.MatchString(summary)
}

// openCommitPattern opens the pattern modal on the pattern in force.
func (a *app) openCommitPattern() {
	a.commitPatternDraft = a.commitPattern()
	a.showCommitPattern = true
}

// applyCommitPattern stores the draft when it compiles, and leaves the modal
// open with the reason when it does not.
func (a *app) applyCommitPattern() {
	draft := strings.TrimSpace(a.commitPatternDraft)
	if _, err := compileCommitPattern(draft); err != nil {
		return
	}
	a.setCommitPattern(draft)
	a.showCommitPattern = false
}

// commitPatternModal lets the user write the pattern their commit summaries
// should follow, and check it against the summary they are typing.
func (a *app) commitPatternModal() {
	c := ui.Current()
	if !a.showCommitPattern {
		return
	}
	theme := c.Theme()
	_, err := compileCommitPattern(a.commitPatternDraft)
	a.repositoryFormModalWith(&a.showCommitPattern, 620, "Commit format check",
		"Warn when a summary does not match this repository's pattern. It never blocks a commit.", filterIcon, func() {
			// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep a.commitPatternDraft in a *ui.Signal and pass it
			field := recordedField(ui.TextInput(&a.commitPatternDraft)).Label(tr("Pattern")).
				Placeholder(conventionalCommitPattern).AutoFocus()
			field.OnSubmit(a.applyCommitPattern)
			// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			switch {
			case err != nil:
				ui.Text(tr("This is not a valid regular expression.")).Style(s.TextColor(s.Palette.Danger), s.FontSize(theme.FontSize-1))
			case strings.TrimSpace(a.commitPatternDraft) != "" && strings.TrimSpace(a.commitSummary) != "":
				re, _ := compileCommitPattern(a.commitPatternDraft)
				if re.MatchString(strings.TrimSpace(a.commitSummary)) {
					ui.Text(tr("Your current summary matches.")).Style(s.TextColor(s.Palette.Success), s.FontSize(theme.FontSize-1))
				} else {
					ui.Text(tr("Your current summary does not match.")).Style(s.TextColor(s.Palette.Warning), s.FontSize(theme.FontSize-1))
				}
			}
			ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
				// TODO(mygo 1.0): this handler changes a.commitPatternDraft, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				dialogSecondaryButton(tr("Use Conventional Commits")).OnClick(func() {
					a.commitPatternDraft = conventionalCommitPattern
				})
				// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
				if a.commitPattern() != "" && dialogSecondaryButton(tr("Turn off")).Clicked() {
					a.setCommitPattern("")
					a.showCommitPattern = false
				}
				ui.Spacer().Style(s.Grow(1))
				// TODO(mygo 1.0): this handler changes a.showCommitPattern, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				dialogSecondaryButton(tr("Cancel")).OnClick(func() {
					a.showCommitPattern = false
				})
				navPrimaryButton(tr("Apply")).Disabled(err != nil).OnClick(func() {
					a.applyCommitPattern()
				})
			})
		}, nil)
}
