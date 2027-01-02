package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/container"
	"github.com/FleetingEcho/lazygitGo/internal/sshworkspace"
)

func TestAgentReadsWhatWentWrong(t *testing.T) {
	w := newAgentWindow(t)
	a := w.s.activeApp()
	w.want(w.ask(w.bridge, "show_search", `{"text":"zzz"}`), agentDone, "")
	entries := a.commandLog.Entries()
	if len(entries) == 0 {
		t.Fatal("nothing was logged")
	}
	entry := entries[len(entries)-1]
	a.notifyError(errors.New("push to https://me:hunter2@example.invalid/x failed"), commandLogFailureTarget{a.commandLog, entry.ID()})
	w.frame()
	result := w.want(w.ask(w.bridge, "get_app_errors", `{}`), agentDone, "")
	errs := result["errors"].([]any)
	if len(errs) != 1 {
		t.Fatalf("errors: %v", errs)
	}
	told := errs[0].(map[string]any)
	if strings.Contains(told["text"].(string), "hunter2") || told["command"] == nil {
		t.Errorf("error: %v", told)
	}
	w.want(w.ask(w.bridge, "get_hook_runs", `{}`), agentDone, "")
	result = w.want(w.ask(w.bridge, "get_diagnostics", `{}`), agentDone, "")
	if result["window_responds"] != true || result["git"] == "" {
		t.Errorf("diagnostics: %v", result)
	}
	if result = w.want(w.ask(w.bridge, "get_resource_usage", `{}`), agentDone, ""); result["open_repositories"] != 1.0 {
		t.Errorf("resources: %v", result)
	}
	if result = w.want(w.ask(w.bridge, "get_repository_health", `{}`), agentDone, ""); result["performance"] == nil {
		t.Errorf("health: %v", result)
	}
	w.s.currentSettings().AgentLogs = false
	w.want(w.ask(w.bridge, "get_app_errors", `{}`), agentFailed, "disabled")
}

func TestAgentDiagnosticsAnswerForAHungWindow(t *testing.T) {
	w := newAgentWindow(t)
	w.want(w.ask(w.bridge, "list_repositories", `{}`), agentDone, "")
	// No frame runs, so nothing is done on the UI thread.
	answer := w.bridge.ask(t.Context(), "get_diagnostics", nil)
	if result := w.want(answer, agentDone, ""); result["window_responds"] != false {
		t.Errorf("diagnostics: %v", result)
	}
}

func TestAgentSeesTheSelectionOnlyWhenAllowed(t *testing.T) {
	w := newAgentWindow(t)
	w.want(w.ask(w.bridge, "get_selection", `{}`), agentFailed, "disabled")
	w.s.currentSettings().AgentSelection = true
	w.want(w.ask(w.bridge, "show_file", `{"file":"one.txt","line":2}`), agentDone, "")
	result := w.want(w.ask(w.bridge, "get_selection", `{}`), agentDone, "")
	if result["file"] != "one.txt" || result["page"] != "editor" || result["repository"] != w.root {
		t.Errorf("selection: %v", result)
	}
}

func TestAgentListsAndOpensRepositories(t *testing.T) {
	w := newAgentWindow(t)
	other := agentRepository(t)
	stranger := agentBridge{w.bridge.data, agentCaller{Session: "stranger", Folder: t.TempDir()}}
	result := w.want(w.ask(stranger, "list_repositories", `{}`), agentDone, "")
	if len(result["repositories"].([]any)) != 0 || result["open_but_not_allowed"] != 1.0 {
		t.Errorf("a stranger is told %v", result)
	}
	answer := w.ask(w.bridge, "open_repository", `{"address":`+strconv.Quote(other)+`}`)
	w.want(answer, agentAsking, "")
	w.until("the question", func() bool { return w.tt.Click("Allow") == nil })
	w.until("it is open", func() bool { return w.s.tabForPath(other, nil) != nil })
	w.want(w.ask(w.bridge, "get_task", `{"task_id":"`+answer.Task+`"}`), agentDone, "")
	result = w.want(w.ask(w.bridge, "list_repositories", `{}`), agentDone, "")
	if len(result["repositories"].([]any)) != 2 {
		t.Errorf("repositories: %v", result)
	}
}

func TestAgentOpensTheProjectItIsIn(t *testing.T) {
	w := newAgentWindow(t)
	inside := filepath.Join(w.root, "folder")
	if err := os.Mkdir(inside, 0o700); err != nil {
		t.Fatal(err)
	}
	mine := agentRepository(t)
	for _, one := range []struct{ folder, arguments, want string }{
		{w.root, `{}`, w.root}, {inside, `{"note":"Here"}`, w.root}, {w.root, `{"address":"."}`, w.root}, {inside, `{"path":".."}`, w.root},
		// It is not open yet, and needs no question: the agent works there.
		{mine, `{}`, mine},
	} {
		agent := agentBridge{w.bridge.data, agentCaller{Session: "one", Folder: one.folder}}
		answer := w.ask(agent, "open_repository", one.arguments)
		for answer.Status == agentRunning {
			answer = w.ask(agent, "get_task", `{"task_id":"`+answer.Task+`"}`)
		}
		if result := w.want(answer, agentDone, ""); result["repo"] != one.want || w.s.activeTab().path() != one.want {
			t.Errorf("%s in %s: %v", one.arguments, one.folder, result)
		}
	}
}

func TestAgentAddresses(t *testing.T) {
	before := agentContainers
	t.Cleanup(func() { agentContainers = before })
	agentContainers = func(context.Context) ([]container.Container, []string) {
		return []container.Container{
			{ID: "1", Engine: "docker", Name: "api", Workdir: "/workspace"},
			{ID: "2", Engine: "docker", Name: "sleepy", Paused: true},
			{ID: "3", Engine: "podman", Name: "two", Context: "a"}, {ID: "4", Engine: "podman", Name: "two", Context: "b"},
		}, nil
	}
	w := newAgentWindow(t)
	w.s.currentSettings().SSHProfiles = []sshworkspace.Profile{{ID: "p1", Name: "devbox", Host: "example.invalid", Username: "me", Port: 22}}
	ask := func(args openArguments) (address string, err error) {
		c := &agentCall{shell: w.s, ctx: t.Context(), who: w.bridge.caller}
		done := make(chan struct{})
		go func() { address, err = c.repositoryAddress(args); close(done) }()
		for {
			select {
			case <-done:
				return address, err
			default:
				w.frame()
			}
		}
	}
	container := func(engine, place, name, root string) string {
		return "ssh://" + sshworkspace.ContainerProfileAt(engine, place, name).ID + root
	}
	for _, test := range []struct {
		args       openArguments
		want, code string
	}{
		{openArguments{Address: "docker://api"}, container("docker", "", "api", "/workspace"), ""},
		{openArguments{Kind: "docker", Name: "api", Path: "/srv/x"}, container("docker", "", "api", "/srv/x"), ""},
		{openArguments{Kind: "podman", Name: "two", Context: "b", Path: "/x"}, container("podman", "b", "two", "/x"), ""},
		{openArguments{Kind: "podman", Name: "two", Path: "/x"}, "", "ambiguous"},
		{openArguments{Kind: "docker", Name: "sleepy", Path: "/x"}, "", "unsupported"},
		{openArguments{Kind: "docker", Name: "gone", Path: "/x"}, "", "repo_not_found"},
		{openArguments{Kind: "ssh", Name: "devbox", Path: "/srv/app"}, "ssh://p1/srv/app", ""},
		{openArguments{Address: "ssh://me@example.invalid/srv/app"}, "ssh://p1/srv/app", ""},
		{openArguments{Address: "ssh://me@other.invalid/srv/app"}, "", "target_not_found"},
		{openArguments{Address: "ssh://me:secret@example.invalid/srv"}, "", "invalid_params"},
		{openArguments{Address: "docker://api/x", Kind: "docker"}, "", "invalid_params"},
		{openArguments{Kind: "local", Path: filepath.Join(w.root, "x")}, filepath.Join(w.root, "x"), ""},
	} {
		got, err := ask(test.args)
		code := ""
		if err != nil {
			code = asAgentError(err).Code
		}
		if got != test.want || code != test.code {
			t.Errorf("%+v: %q %s (%v), want %q %s", test.args, got, code, err, test.want, test.code)
		}
	}
	// The other tools take the short form as well, and look for the container.
	for repo, code := range map[string]string{"docker://gone/x": "repo_not_found", "docker://sleepy/x": "unsupported", "podman://two/x": "ambiguous", "other://api/x": "invalid_params"} {
		w.want(w.ask(w.bridge, "show_graph", `{"repo":"`+repo+`"}`), agentFailed, code)
	}
	if got := readWSLList([]byte("U\x00b\x00u\x00n\x00t\x00u\x00\r\x00\n\x00")); !slices.Equal(got, []string{"Ubuntu"}) {
		t.Errorf("distributions: %q", got)
	}
}
