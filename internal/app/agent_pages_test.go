package app

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

func TestAgentShowsPages(t *testing.T) {
	w := newAgentWindow(t)
	a := w.s.activeApp()
	head := agentGit(t, w.root, "rev-parse", "HEAD")

	result := w.want(w.ask(w.bridge, "show_commit", `{"commit":"feature","file":"two.txt","line":1}`), agentDone, "")
	if result["commit"] != head || a.workspaceTab != sectionHistory || result["entries"] != 2.0 {
		t.Errorf("commit: %v, section %d", result, a.workspaceTab)
	}
	w.until("the file asked for", func() bool { return a.commitDiffPath == "two.txt" })
	w.want(w.ask(w.bridge, "show_commit", `{"commit":"feature","file":"none.txt"}`), agentFailed, "target_not_found")
	w.want(w.ask(w.bridge, "show_commit", `{"commit":"feature","file":"../x"}`), agentFailed, "invalid_params")

	w.want(w.ask(w.bridge, "show_file", `{"file":"two.txt","line":1}`), agentDone, "")
	if a.workspaceTab != sectionCode || a.code.documents["two.txt"] == nil {
		t.Error("the file did not open")
	}
	result = w.want(w.ask(w.bridge, "show_file_history", `{"file":"one.txt"}`), agentDone, "")
	if result["entries"] != 2.0 {
		t.Errorf("file history: %v", result)
	}
	a.closeFileHistory()
	result = w.want(w.ask(w.bridge, "show_file_history", `{"file":"one.txt","first_line":2}`), agentDone, "")
	if result["entries"] != 1.0 {
		t.Errorf("line history: %v", result)
	}
	a.closeLineHistory()
	result = w.want(w.ask(w.bridge, "show_search", `{"text":"second"}`), agentDone, "")
	if result["entries"] != 1.0 {
		t.Errorf("search: %v", result)
	}
	w.want(w.ask(w.bridge, "show_search", `{}`), agentFailed, "invalid_params")
	w.want(w.ask(w.bridge, "show_search", `{"since":"yesterday"}`), agentFailed, "invalid_params")
	w.want(w.ask(w.bridge, "show_page", `{"page":"tags"}`), agentDone, "")
	if a.workspaceTab != sectionTags {
		t.Error("the page did not open")
	}
	w.want(w.ask(w.bridge, "show_page", `{"page":"nowhere"}`), agentFailed, "invalid_params")
	w.want(w.ask(w.bridge, "show_journal_entry", `{"id":"nothing"}`), agentFailed, "target_not_found")
	w.want(w.ask(w.bridge, "show_issue", `{"issue":"what"}`), agentFailed, "target_not_found")
}

func TestAgentShowsAChangedFile(t *testing.T) {
	w := newAgentWindow(t)
	a := w.s.activeApp()
	if err := os.WriteFile(filepath.Join(w.root, "one.txt"), []byte("one\nchanged\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	a.refreshRepositoryCaches()
	w.until("the change", func() bool { return len(a.snapshot.Files) == 1 })
	a.fileSearch = "something else"
	w.want(w.ask(w.bridge, "show_changes", `{"file":"one.txt","line":2}`), agentDone, "")
	if at := a.selectedFile; at < 0 || at >= len(a.changeRows) || a.changeRows[at].file.Path != "one.txt" {
		t.Error("the file is not chosen")
	}
	w.until("the line", func() bool { return a.changesDiffTarget == nil })
	w.want(w.ask(w.bridge, "show_changes", `{"file":"two.txt"}`), agentFailed, "target_not_found")
}

// What an agent has just done in the repository is there when it shows it, also
// where nothing watches the files, as on another machine.
func TestAgentShowsWhatItHasJustDone(t *testing.T) {
	w := newAgentWindow(t)
	a := w.s.activeApp()
	w.until("a quiet repository", func() bool { return !a.refreshBusy && !a.repositoryDetailsLoading })
	write := func(name string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(w.root, name), []byte("new\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("fresh.txt")
	w.want(w.ask(w.bridge, "show_changes", `{"file":"fresh.txt"}`), agentDone, "")
	agentGit(t, w.root, "add", "fresh.txt")
	w.want(w.ask(w.bridge, "prepare_commit", `{"title":"Fresh"}`), agentAsking, "")
	if !slices.ContainsFunc(a.snapshot.Files, func(f repository.File) bool { return f.Path == "fresh.txt" && f.Staged }) {
		t.Error("the commit form does not know of the staged file")
	}

	// While the user works there the repository is not read, and the answer says so.
	write("later.txt")
	a.blameLoading = true
	answer := w.ask(w.bridge, "show_changes", `{"file":"later.txt"}`)
	a.blameLoading = false
	if answer.Error == nil || !strings.Contains(answer.Error.Message, "could not read the repository again") {
		t.Errorf("the answer hides that it is old: %+v %+v", answer, answer.Error)
	}
}

func TestHostingItem(t *testing.T) {
	for text, want := range map[string]struct {
		issue   bool
		project string
		number  int
	}{
		"12": {false, "", 12}, "#12": {true, "", 12}, "!7": {false, "", 7},
		"https://github.com/a/b/pull/3/files":             {false, "https://github.com/a/b", 3},
		"https://gitlab.com/a/b/c/-/merge_requests/4":     {false, "https://gitlab.com/a/b/c", 4},
		"https://gitlab.com/a/b/-/issues/5":               {true, "https://gitlab.com/a/b", 5},
		"https://bitbucket.org/a/b/pull-requests/6/title": {false, "https://bitbucket.org/a/b", 6},
	} {
		if project, number, ok := hostingItem(text, want.issue); !ok || project != want.project || number != want.number {
			t.Errorf("%s: %q %d %v", text, project, number, ok)
		}
	}
	for _, text := range []string{"", "0", "x", "https://github.com/a/b/issues/3", "ftp://github.com/a/b/pull/3", "https://u:p@github.com/a/b/pull/3"} {
		if _, _, ok := hostingItem(text, false); ok {
			t.Errorf("%q was read", text)
		}
	}
}

func TestAgentPathsStayInside(t *testing.T) {
	root := t.TempDir()
	if got, err := agentPath(root, filepath.Join(root, "a", "b")); err != nil || got != "a/b" {
		t.Errorf("%q %v", got, err)
	}
	for _, name := range []string{"../x", "/etc/passwd", ".git/config", "a/../../x", "."} {
		if got, err := agentPath(root, name); err == nil {
			t.Errorf("%q became %q", name, got)
		}
	}
}

// A file can have changes that the next commit has and others that it has not:
// an agent says which of them the user is to see.
func TestAgentShowsTheSideOfAChangeItNames(t *testing.T) {
	w := newAgentWindow(t)
	a := w.s.activeApp()
	w.until("a quiet repository", func() bool { return !a.refreshBusy && !a.repositoryDetailsLoading })
	write := func(name, text string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(w.root, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("one.txt", "one\nstaged text\n")
	agentGit(t, w.root, "add", "one.txt")
	write("one.txt", "one\nlater text\n")
	write("two.txt", "only later\n")
	show := func(arguments, side, other, text string) {
		t.Helper()
		result := w.want(w.ask(w.bridge, "show_changes", arguments), agentDone, "")
		if got, _ := result["also_changed"].(string); result["side"] != side || got != other || result["file"] != "one.txt" {
			t.Errorf("%s: %v", arguments, result)
		}
		w.until(arguments, func() bool {
			w.settle()
			return a.cancelDiff == nil && a.changeRows[a.selectedFile].sideKey() == side && strings.Contains(a.diffPatch, "+"+text)
		})
		w.until("the line to be gone to", func() bool { w.settle(); return a.changesDiffTarget == nil })
	}
	show(`{"file":"one.txt"}`, "unstaged", "staged", "later text")
	show(`{"file":"one.txt","side":"staged","line":2}`, "staged", "unstaged", "staged text")
	show(`{"file":"one.txt","side":"unstaged","line":2}`, "unstaged", "staged", "later text")
	// Without a file it is the first one there.
	show(`{"side":"staged"}`, "staged", "unstaged", "staged text")

	w.want(w.ask(w.bridge, "show_changes", `{"file":"two.txt","side":"staged"}`), agentFailed, "target_not_found")
	w.want(w.ask(w.bridge, "show_changes", `{"side":"both"}`), agentFailed, "invalid_params")
	agentGit(t, w.root, "reset", "-q")
	w.want(w.ask(w.bridge, "show_changes", `{"side":"staged"}`), agentFailed, "target_not_found")
	if result := w.want(w.ask(w.bridge, "show_changes", `{}`), agentDone, ""); result["side"] != nil {
		t.Errorf("%v", result)
	}
}

func TestAPageHasOneNameForAgents(t *testing.T) {
	pages := agentPageNames()
	for section, id := range workspaceSectionIDs {
		name := agentSectionName(section)
		if strings.Contains(name, "-") || agentSectionNamed(name) != section || agentSectionNamed(id) != section {
			t.Errorf("%s is called %s", id, name)
		}
		for _, page := range agentPages {
			if page.part == "" && page.section == section && page.open == nil && page.id != name {
				t.Errorf("show_page calls %s %s", name, page.id)
			}
		}
	}
	if agentSectionNamed("nowhere") != -1 || agentSectionNamed("") != -1 || len(pages) == 0 {
		t.Error("it finds a page of no name")
	}
}
