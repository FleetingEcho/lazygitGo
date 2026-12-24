package app

import (
	"os"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

func TestSplitTaggedSubject(t *testing.T) {
	for _, test := range []struct {
		subject, label, rest string
		breaking             bool
	}{
		{"feat: add tags", "Feature", "add tags", false},
		{"Fix: keep output", "Fix", "keep output", false},
		{"fix(terminal): keep output", "Fix", "terminal: keep output", false},
		{"refactor(api)!: drop v1", "Refactor", "api: drop v1", true},
		{"hotfix: x", "Fix", "x", false},
		{"fix:修复崩溃", "Fix", "修复崩溃", false},
		{"feat：新增标签", "Feature", "新增标签", false},
		{"Merge branch 'main'", "", "Merge branch 'main'", false},
		{"ui: list co-authors", "", "ui: list co-authors", false},
		{"fix the build", "", "fix the build", false},
		{"fix:", "", "fix:", false},
		{"test::run is slow", "", "test::run is slow", false},
		{"docs://page moved", "", "docs://page moved", false},
		{"", "", "", false},
	} {
		tag, breaking, rest, ok := splitTaggedSubject(test.subject)
		if ok != (test.label != "") || ok && tag.label != test.label || breaking != test.breaking || rest != test.rest {
			t.Errorf("%q = %q %v %q %v", test.subject, tag.label, breaking, rest, ok)
		}
	}
	for _, kind := range commitTypes {
		if commitTypeTags[kind.Name].label == "" {
			t.Errorf("the type %q has no tag", kind.Name)
		}
	}
}

func TestCommitListsTagTypesUnlessTurnedOff(t *testing.T) {
	h, _ := historyHarness(t)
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
		if !h.tester.HasText("Fix") || !h.tester.HasText("terminal: keep output when the shell is lost") || !h.tester.HasText("Merge branch 'work'") {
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
		if h.tester.HasText("Feature") || h.tester.HasText("Performance") {
			t.Fatalf("section %d still tags the opened commit: %q", section, h.texts())
		}
		if h.tester.HasText("terminal: keep output when the shell is lost") || !h.tester.HasText("fix(terminal): keep output when the shell is lost") {
			t.Fatalf("section %d still tags: %q", section, h.texts())
		}
	}
}
