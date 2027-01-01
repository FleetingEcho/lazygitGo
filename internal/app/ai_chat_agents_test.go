package app

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/agents"
)

func TestAIChatReadsWhatAnAgentChanged(t *testing.T) {
	w := newAgentWindow(t)
	s := w.s
	chat := &aiChat{ID: "ONE", Repo: w.root}
	use := func(chat *aiChat, args string) (text string, err error) {
		t.Helper()
		action, ok := aiActionByName(aiAgentWorkTool)
		if !ok {
			t.Fatal("no such tool")
		}
		done := false
		go func() {
			var found any
			found, err = s.aiCall(context.Background(), action, chat, json.RawMessage(args), false)
			text, _ = found.(string)
			s.postMain(func() { done = true })
		}()
		w.until("the tool", func() bool { return done })
		return text, err
	}
	if text, err := use(chat, `{}`); err != nil || !strings.Contains(text, "No agent") {
		t.Errorf("%s, %v", text, err)
	}
	putAgentFile(t, filepath.Join(w.root, "mine.txt"), "the user's\n")
	first := w.workingAgent("Add a file", func(git func(...string)) {
		putAgentFile(t, filepath.Join(w.root, "added.txt"), "new\n")
		git("add", "added.txt")
		git("commit", "-qm", "the agent's commit")
		git("status")
	})
	second := w.workingAgent("Add another", func(func(...string)) {
		putAgentFile(t, filepath.Join(w.root, "later.txt"), "password = \"hunter2hunter2\"\nmore\n")
	})
	refs := agentGit(t, w.root, "for-each-ref")
	text, err := use(chat, `{}`)
	if err != nil || !strings.Contains(text, "Pi: Add another") || !strings.Contains(text, "later.txt +2 -0") || strings.Contains(text, "mine.txt") || !strings.Contains(text, first.ID) || strings.Contains(text, second.ID) {
		t.Errorf("%s, %v", text, err)
	}
	putAgentFile(t, filepath.Join(w.root, "added.txt"), "changed since\n")
	text, err = use(chat, fmt.Sprintf(`{"work":%q}`, first.ID))
	if err != nil || !strings.Contains(text, "added.txt +1 -0 [changed again") || !strings.Contains(text, "the agent's commit") || !strings.Contains(text, "git commit -qm") || strings.Contains(text, "git status") {
		t.Errorf("%s, %v", text, err)
	}
	if text, err = use(chat, `{"patch":true}`); err != nil || !strings.Contains(text, "+more") || strings.Contains(text, "hunter2") {
		t.Errorf("%s, %v", text, err)
	}
	if _, err = use(chat, `{"file":"mine.txt"}`); err == nil {
		t.Error("the user's file is told as the agent's")
	}
	if _, err = use(chat, `{"work":"nothing"}`); err == nil {
		t.Error("there is no such work")
	}
	if now := agentGit(t, w.root, "for-each-ref"); now != refs {
		t.Errorf("reading left refs: %s", now)
	}
}

func TestAIChatKnowsTheAgentsInTheTerminals(t *testing.T) {
	st, a, tt, updated, refs := shellsReadOnce(t, 2)
	s := st.shell
	agentsInShells(t, st, refs)
	root := a.snapshot.Root
	agentGit(t, root, "init", "-b", "main") // its session is made up
	use := func(name string, chat *aiChat, args string) (text string, err error) {
		t.Helper()
		action, _ := aiActionByName(name)
		done := false
		go func() {
			var found any
			found, err = s.aiCall(context.Background(), action, chat, json.RawMessage(args), false)
			content, _ := json.Marshal(found)
			text = string(content)
			s.postMain(func() { done = true })
		}()
		terminalsWait(t, tt, updated, name, func() bool { return done })
		return text, err
	}
	entries := st.agentEntries()
	if len(entries) != 2 {
		t.Fatalf("%d agents", len(entries))
	}
	st.status[entries[1].pid].state, st.status[entries[1].pid].since = agents.Waiting, time.Now().Add(-5*time.Minute)
	st.status[entries[0].pid].state = agents.Working
	general := &aiChat{ID: "G"}
	text, err := use(aiAgentsTool, general, `{}`)
	var told struct {
		Need   int       `json:"need_user"`
		Agents []aiAgent `json:"agents"`
	}
	if json.Unmarshal([]byte(text), &told); err != nil || told.Need != 1 || len(told.Agents) != 2 || told.Agents[0].ID != entries[1].key ||
		told.Agents[0].State != "needs_user" || told.Agents[0].Minutes != 5 || told.Agents[1].State != "working" {
		t.Fatalf("%s, %v", text, err)
	}
	if got := told.Agents[0].Repository; !samePath(got, root) {
		t.Errorf("it works in %q, not %q", got, root)
	}
	a.term.active = 0
	if text, err = use(aiGoAgentTool, general, fmt.Sprintf(`{"agent":%q}`, entries[1].key)); err != nil || !strings.Contains(text, "needs_user") || a.activeTerminal().id != entries[1].session {
		t.Errorf("%s, %v", text, err)
	}
	if _, err = use(aiGoAgentTool, general, `{"agent":"9:9"}`); err == nil {
		t.Error("it went to an agent that is not there")
	}
	// A chat about one repository reads no other.
	if _, err = use(aiAgentWorkTool, &aiChat{ID: "R", Repo: aNamedRepository(t, "elsewhere")}, fmt.Sprintf(`{"agent":%q}`, entries[1].key)); err == nil || !strings.Contains(err.Error(), "another repository") {
		t.Errorf("%v", err)
	}
}

// The terminals of a workspace belong to no repository: what is uncommitted stands
// for the work there, and says so.
func TestAIChatTellsWorkThatWasNotRecorded(t *testing.T) {
	root := aNamedRepository(t, "loose")
	putAgentFile(t, filepath.Join(root, "file.txt"), "one\n")
	agentGit(t, root, "add", ".")
	putAgentFile(t, filepath.Join(root, "fresh.txt"), "two\n")
	sub := filepath.Join(root, "sub")
	if err := os.Mkdir(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	c := &agentCall{ctx: context.Background()}
	for _, one := range []struct {
		args aiWorkArgs
		want []string
	}{
		{aiWorkArgs{}, []string{"No record", "A  file.txt", "?? fresh.txt", "one"}},
		{aiWorkArgs{Patch: true}, []string{"No record", "+one", "never added"}},
	} {
		found, err := c.unrecordedWork(sub, "Claude Code", one.args)
		text, _ := found.(string)
		for _, want := range one.want {
			if err != nil || !strings.Contains(text, want) {
				t.Errorf("no %q in %s, %v", want, text, err)
			}
		}
	}
	if _, err := c.unrecordedWork(t.TempDir(), "", aiWorkArgs{}); err == nil {
		t.Error("there is no repository there")
	}
}
