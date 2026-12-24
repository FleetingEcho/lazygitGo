package app

import (
	"os"
	"slices"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

func TestSplitTaggedSubject(t *testing.T) {
	for _, test := range []struct {
		subject, word, rest string
		breaking            bool
	}{
		{"feat: add tags", "feat", "add tags", false},
		{"Fix: keep output", "Fix", "keep output", false},
		{"fix(terminal): keep output", "fix", "terminal: keep output", false},
		{"refactor(api)!: drop v1", "refactor", "api: drop v1", true},
		{"hotfix: x", "hotfix", "x", false},
		{"fix:修复崩溃", "fix", "修复崩溃", false},
		{"feat：新增标签", "feat", "新增标签", false},
		{"Merge branch 'main' into work", "Merge", "branch 'main' into work", false},
		{"Merge remote-tracking branch 'origin/main'", "Merge", "remote-tracking branch 'origin/main'", false},
		{"Merge pull request #12 from octo/fix", "Merge", "pull request #12 from octo/fix", false},
		{"Merged in fix/ssh (pull request #3)", "Merged", "in fix/ssh (pull request #3)", false},
		{"Merged PR 12: fix: keep output", "Merged", "PR 12: fix: keep output", false},
		{"merge: take main", "merge", "take main", false},
		{"Merge the two caches", "", "Merge the two caches", false},
		{"ui: list co-authors", "", "ui: list co-authors", false},
		{"fix the build", "", "fix the build", false},
		{"fix:", "", "fix:", false},
		{"test::run is slow", "", "test::run is slow", false},
		{"docs://page moved", "", "docs://page moved", false},
		{"", "", "", false},
	} {
		tag, breaking, rest, ok := splitTaggedSubject(test.subject)
		if ok != (test.word != "") || ok && tag.word != test.word || breaking != test.breaking || rest != test.rest {
			t.Errorf("%q = %q %v %q %v", test.subject, tag.word, breaking, rest, ok)
		}
	}
	for _, kind := range commitTypes {
		if _, ok := commitTypeTags[kind.Name]; !ok {
			t.Errorf("the type %q has no tag", kind.Name)
		}
	}
}

func TestCommitListsTagTypesUnlessTurnedOff(t *testing.T) {
	h, _ := historyHarness(t)
	// The tags are the commits' own words in every language.
	language := currentLanguage
	t.Cleanup(func() { currentLanguage = language })
	currentLanguage = "zh-Hans"
	commits := h.app.snapshot.Commits
	first := commits[0]
	subjects := []string{"feat: open folders from the Dock", "fix(terminal): keep output when the shell is lost", "perf: draw less of the aurora", "test: join cache writes",
		"refactor!: drop the old store", "docs: explain tags", "style: format", "build: update mygo", "ci: cache modules", "chore: tidy", "revert: open folders", "Merge branch 'work'"}
	var tagged []repository.Commit
	for i, subject := range subjects {
		commit := first
		commit.Subject = subject
		commit.Hash = string(rune('a'+i)) + commit.Hash[1:]
		commit.ShortHash = commit.Hash[:7]
		commit.Parents = nil
		if i+1 < len(subjects) {
			commit.Parents = []string{string(rune('a'+i+1)) + first.Hash[1:]}
		}
		tagged = append(tagged, commit)
	}
	for _, section := range []int{sectionHistory, sectionGraph} {
		h.app.settings.HideCommitTypeTags = false
		h.app.setWorkspaceTab(section)
		h.settle(t)
		h.app.snapshot.Commits = tagged
		h.app.historyFilter.matches, h.app.graphFilter.matches = tagged, tagged
		h.app.changed()
		h.refresh()
		h.refresh()
		if !h.hasExact("fix") || !h.hasExact("Merge") || !h.hasExact("refactor!") || !h.tester.HasText("terminal: keep output when the shell is lost") || !h.tester.HasText("Merge branch 'work'") {
			t.Fatalf("section %d has no tags: %q", section, h.texts())
		}
		if shots := os.Getenv("MYGO_SHOTS"); shots != "" {
			name := map[int]string{sectionHistory: "history", sectionGraph: "graph"}[section]
			rowShot(t, h, "Tokyo Night", name)
			rowShot(t, h, "GitHub Light", name)
		}
		h.app.settings.HideCommitTypeTags = true
		h.refresh()
		h.refresh()
		if h.hasExact("feat") || h.hasExact("perf") {
			t.Fatalf("section %d still tags the opened commit: %q", section, h.texts())
		}
		if h.tester.HasText("terminal: keep output when the shell is lost") || !h.tester.HasText("fix(terminal): keep output when the shell is lost") {
			t.Fatalf("section %d still tags: %q", section, h.texts())
		}
	}
}

// hasExact says a text on screen is want and nothing more.
func (h *harness) hasExact(want string) bool { return slices.Contains(h.texts(), want) }

// A type button of the commit form puts its type on the summary, and takes it
// off again.
func TestCommitFormTypeButtons(t *testing.T) {
	h, _ := menuTestAppWithCalls(t)
	h.app.showCommitForm = true
	h.refresh()
	rowShot(t, h, "Windows 98", "commit-form")
	for _, want := range []string{"fix: ", ""} {
		if err := h.tester.Click("fix"); err != nil {
			t.Fatal(err)
		}
		h.refresh()
		if got := h.app.commitTitle(); got != want {
			t.Fatalf("the summary is %q, want %q", got, want)
		}
		if want != "" {
			rowShot(t, h, "Windows 98", "commit-form-chosen")
			rowShot(t, h, "Tokyo Night", "commit-form-chosen")
		}
	}
}
