package app

import (
	"encoding/json"
	"path"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/FleetingEcho/lazygitGo/internal/agents"
)

// What agents did in the app lately, for the user to look over. It is kept until
// the app closes, and has no results: only which tool, on what, and how it ended.

const agentUsesKept = 200

type agentUse struct {
	at     time.Time
	agent  agents.Kind
	action string
	// about is what it was used on, in the caller's words.
	about string
	repo  string
	// status is the task's, and code why it failed.
	status, code string
}

// agentName is the agent behind the name its program gives of itself.
func agentName(client string) agents.Kind {
	if kind, ok := agents.KindOfClient(client); ok {
		return kind
	}
	name := strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, client))
	return agents.Kind{Name: shorten(name, 40)}
}

// record puts a task into the list. The desk is locked.
func (d *agentDesk) record(t *agentTask, s *shell, args json.RawMessage) {
	about, repo := agentUseAbout(args)
	t.told = &agentUse{at: t.since, agent: agentName(t.caller.Agent), action: t.action, about: about, repo: repo, status: t.status}
	if t.told.repo == "" {
		t.told.repo = path.Base(strings.ReplaceAll(t.caller.Folder, `\`, "/"))
	}
	d.uses = append(d.uses, t.told)
	if over := len(d.uses) - agentUsesKept; over > 0 {
		d.uses = slices.Delete(d.uses, 0, over)
	}
	if d.tell == nil {
		d.tell = func() { s.toFront(func(s *shell) { s.invalidate() }) }
	}
	go d.tell()
}

// note brings the list up to date. The desk is locked.
func (d *agentDesk) note(t *agentTask) {
	if t.told == nil {
		return
	}
	t.told.status, t.told.code = t.status, ""
	if t.failure != nil {
		t.told.code = t.failure.Code
	}
	go d.tell()
}

// lately are the last calls, the newest first.
func (d *agentDesk) lately() []agentUse {
	d.mu.Lock()
	defer d.mu.Unlock()
	told := make([]agentUse, 0, len(d.uses))
	for _, use := range slices.Backward(d.uses) {
		told = append(told, *use)
	}
	return told
}

// stopAll ends what agents still have under way, as the user turned them off.
func (d *agentDesk) stopAll() { d.stopThose(func(*agentTask) bool { return true }) }

func (d *agentDesk) stopThose(which func(*agentTask) bool) {
	d.mu.Lock()
	var open []*agentTask
	for _, t := range d.tasks {
		if !t.ended && which(t) {
			open = append(open, t)
		}
	}
	d.mu.Unlock()
	for _, t := range open {
		// Said first, or the task may end by itself with an error.
		d.set(t, agentCanceled, nil, nil)
		t.cancel()
	}
}

// agentUseAbout picks from the arguments what tells one call from another. What
// the agent wrote for a form is not among it.
func agentUseAbout(args json.RawMessage) (about, repo string) {
	var given map[string]any
	if json.Unmarshal(args, &given) != nil {
		return "", ""
	}
	text := func(key string) string {
		switch value := given[key].(type) {
		case string:
			return strings.Join(strings.Fields(value), " ")
		}
		return ""
	}
	if repo = text("repo"); repo != "" {
		repo = path.Base(strings.ReplaceAll(repo, `\`, "/"))
	}
	if base := text("base"); base != "" {
		head := text("head")
		if head == "" {
			head = "HEAD"
		}
		return shorten(redactDiagnostics(base+" → "+head), 120), repo
	}
	for _, key := range []string{"address", "path", "request", "issue", "commit", "file", "branch", "check", "name", "id", "question", "title", "text", "words", "state"} {
		if value := text(key); value != "" {
			return shorten(redactDiagnostics(value), 120), repo
		}
	}
	return "", repo
}
