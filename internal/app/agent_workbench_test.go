package app

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/workbench"
)

// workbenchOf puts repositories into the Workbench of a data folder.
func workbenchOf(t *testing.T, data string, paths ...string) {
	t.Helper()
	config := workbench.Config{}
	config.AddPaths(paths)
	if err := workbench.NewStore(data).SaveConfig(config); err != nil {
		t.Fatal(err)
	}
}

// commitIn makes a commit in a folder, by an author, so many hours ago.
func commitIn(t *testing.T, root, subject, email string, hours int) {
	t.Helper()
	at := time.Now().Add(-time.Duration(hours) * time.Hour).Format(time.RFC3339)
	t.Setenv("GIT_COMMITTER_DATE", at)
	agentGit(t, root, "-c", "user.name=Someone", "-c", "user.email="+email, "commit", "--allow-empty", "--date", at, "-m", subject)
	os.Unsetenv("GIT_COMMITTER_DATE")
}

func newWorkbenchRepository(t *testing.T, name string) string {
	t.Helper()
	root := filepath.Join(cleanRepoPath(t.TempDir()), name)
	if err := os.Mkdir(root, 0o755); err != nil {
		t.Fatal(err)
	}
	agentGit(t, root, "init", "-b", "main")
	agentGit(t, root, "config", "user.email", "me@example.com")
	return root
}

func rowsOf(t *testing.T, result map[string]any, list string) []map[string]any {
	t.Helper()
	var rows []map[string]any
	all, _ := result[list].([]any)
	for _, one := range all {
		rows = append(rows, one.(map[string]any))
	}
	return rows
}

func TestAgentSearchesTheWorkbench(t *testing.T) {
	w := newAgentWindow(t)
	ledger, billing := newWorkbenchRepository(t, "ledger"), newWorkbenchRepository(t, "billing")
	commitIn(t, ledger, "old", "me@example.com", 24*40)
	agentGit(t, ledger, "checkout", "-q", "-b", "fix/1234567-login")
	commitIn(t, ledger, "newest", "me@example.com", 1)
	commitIn(t, billing, "theirs", "you@example.com", 2)
	commitIn(t, billing, "mine", "me@example.com", 3)
	if err := os.WriteFile(filepath.Join(billing, "new.txt"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	workbenchOf(t, w.bridge.data, ledger, billing, filepath.Join(ledger, "gone"))

	// It is off until the user turns it on, and nobody is asked instead.
	for _, tool := range []string{"search_workbench", "list_recent_commits", "show_workbench"} {
		w.want(w.ask(w.bridge, tool, `{}`), agentFailed, "disabled")
	}
	w.s.currentSettings().AgentWorkbench = true

	result := w.want(w.ask(w.bridge, "search_workbench", `{}`), agentDone, "")
	rows := rowsOf(t, result, "repositories")
	if len(rows) != 3 || rows[0]["name"] != "ledger" || rows[0]["latest_branch"] != "fix/1234567-login" || rows[0]["branches"] != 2.0 || rows[1]["name"] != "billing" {
		t.Errorf("repositories: %v", rows)
	}
	if problems := rowsOf(t, result, "problems"); len(problems) != 1 || !strings.HasSuffix(problems[0]["path"].(string), "gone") {
		t.Errorf("problems: %v", problems)
	}

	result = w.want(w.ask(w.bridge, "search_workbench", `{"words":"1234567"}`), agentDone, "")
	rows = rowsOf(t, result, "branches")
	if len(rows) != 1 || rows[0]["repository"] != "ledger" || rows[0]["checked_out_in"] != ledger || rows[0]["branch"] != "fix/1234567-login" {
		t.Errorf("branches: %v", result)
	}

	// Uncommitted files are counted when they are asked for, never guessed.
	result = w.want(w.ask(w.bridge, "search_workbench", `{"state":"uncommitted"}`), agentDone, "")
	if rows = rowsOf(t, result, "branches"); len(rows) != 1 || rows[0]["repository"] != "billing" || rows[0]["uncommitted_files"] != 1.0 || rows[0]["uncommitted_read_at"] == nil {
		t.Errorf("uncommitted: %v", result)
	}

	result = w.want(w.ask(w.bridge, "search_workbench", `{"days":7}`), agentDone, "")
	if rows = rowsOf(t, result, "branches"); len(rows) != 2 || rows[0]["branch"] != "fix/1234567-login" {
		t.Errorf("days: %v", result)
	}
	result = w.want(w.ask(w.bridge, "search_workbench", `{"limit":1,"skip":1}`), agentDone, "")
	if rows = rowsOf(t, result, "repositories"); len(rows) != 1 || rows[0]["name"] != "billing" || result["more"] != 1.0 {
		t.Errorf("the second page: %v", result)
	}
	w.want(w.ask(w.bridge, "search_workbench", `{"state":"messy"}`), agentFailed, "invalid_params")

	subjects := func(arguments string) (list []string) {
		t.Helper()
		for _, row := range rowsOf(t, w.want(w.ask(w.bridge, "list_recent_commits", arguments), agentDone, ""), "commits") {
			list = append(list, row["repository"].(string)+": "+row["subject"].(string))
		}
		return list
	}
	for arguments, want := range map[string][]string{
		`{}`:                                   {"ledger: newest", "billing: mine", "ledger: old"},
		`{"author":"anyone"}`:                  {"ledger: newest", "billing: theirs", "billing: mine", "ledger: old"},
		`{"author":"you@"}`:                    {"billing: theirs"},
		`{"since":"1 week ago","words":"NEW"}`: {"ledger: newest"},
		`{"limit":1}`:                          {"ledger: newest"},
	} {
		if got := subjects(arguments); !slices.Equal(got, want) {
			t.Errorf("%s: %q, want %q", arguments, got, want)
		}
	}
}

func TestAgentRecentCommitsJoinClones(t *testing.T) {
	first := newWorkbenchRepository(t, "first")
	commitIn(t, first, "shared", "me@example.com", 5)
	second := filepath.Join(filepath.Dir(first), "second")
	agentGit(t, first, "clone", "-q", first, second)
	empty := newWorkbenchRepository(t, "empty")
	// Work on no branch counts too.
	agentGit(t, first, "checkout", "-q", "--detach")
	commitIn(t, first, "loose", "me@example.com", 1)
	repos := []workbench.Repo{{ID: first, Path: first}, {ID: second, Path: second}, {ID: empty, Path: empty}}
	repos, problems, err := readWorkbench(t.Context(), repos, false, false)
	if err != nil || len(problems) != 0 {
		t.Fatal(err, problems)
	}
	found, err := recentCommits(t.Context(), repos, workbench.Recent{Author: agentAnyone, Most: 10})
	if err != nil || len(found.Problems) != 0 || len(found.Commits) != 2 {
		t.Fatalf("%+v, %v", found, err)
	}
	if loose, shared := found.Commits[0], found.Commits[1]; loose.Subject != "loose" || loose.Branch != "" ||
		shared.Subject != "shared" || shared.Branch != "main" || !slices.Equal(shared.Also, []string{second}) {
		t.Errorf("%+v", found.Commits)
	}
	stopped, stop := context.WithCancel(t.Context())
	stop()
	if _, err := recentCommits(stopped, repos, workbench.Recent{Most: 10}); err == nil {
		t.Error("it went on after it was stopped")
	}
}

func TestAgentShowsTheWorkbenchAndTheUserGoesBack(t *testing.T) {
	w := newAgentWindow(t)
	ledger, billing := newWorkbenchRepository(t, "ledger"), newWorkbenchRepository(t, "billing")
	commitIn(t, ledger, "one", "me@example.com", 1)
	commitIn(t, billing, "one", "me@example.com", 1)
	workbenchOf(t, w.bridge.data, ledger, billing)
	w.s.currentSettings().AgentWorkbench = true
	was := w.s.activeTab()
	w.want(w.ask(w.bridge, "show_workbench", `{"repository":"/nowhere"}`), agentFailed, "target_not_found")
	if w.s.activeTab() != was {
		t.Fatal("it opened for nothing")
	}
	w.want(w.ask(w.bridge, "show_workbench", `{"words":"ledger","note":"Look here"}`), agentDone, "")
	a := w.s.activeApp()
	t.Cleanup(a.stopWorkbench)
	if a.workbench == nil || a.workbench.mem.query != "ledger" || len(a.workbench.results.Repos) != 1 {
		t.Fatalf("the Workbench is not there: %+v", a.workbench)
	}
	// What the open page knows is what is searched now.
	result := w.want(w.ask(w.bridge, "show_workbench", `{"repository":`+strconvQuote(billing)+`}`), agentDone, "")
	if selected := a.workbench.mem.selected; a.workbench.mem.query != "" || !strings.HasPrefix(selected.repo, billing) {
		t.Errorf("%+v is selected; %v", selected, result)
	}
	w.s.leaveAgentPage()
	if w.s.activeTab() != was {
		t.Error("the way back leads somewhere else")
	}
}
