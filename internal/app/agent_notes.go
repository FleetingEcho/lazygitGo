package app

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// Notes on lines of code between the user and a coding agent. They are kept in
// the app's data folder and never enter the repository. A note finds its lines
// by what they say, so it follows them when code above changes, and shows in
// every diff that has them.

const (
	noteOpen      = "open"
	noteAddressed = "addressed"
	noteClosed    = "closed"

	noteLinesMost = 40
	noteTextMost  = 4000
	notesMost     = 500 // of one repository
	noteLifetime  = 30 * 24 * time.Hour
)

type localNote struct {
	ID string `json:"id"`
	// Home is the repository, the same for all its worktrees.
	Home  string `json:"home"`
	Agent bool   `json:"agent,omitempty"`
	Path  string `json:"path"`
	// Old says that the lines are on the old side: those a change takes out.
	Old bool `json:"old,omitempty"`
	// Line and End count from 1, where the lines were when it was written, and
	// Code is what they say.
	Line   int       `json:"line"`
	End    int       `json:"end"`
	Code   []string  `json:"code"`
	Commit string    `json:"commit,omitempty"`
	Text   string    `json:"text"`
	At     time.Time `json:"at"`
	State  string    `json:"state"`
	// Reply is what the agent says it did.
	Reply   string    `json:"reply,omitempty"`
	Changed time.Time `json:"changed"`
}

// noteStore keeps them all. Only the UI thread uses it.
type noteStore struct {
	path string
	all  []localNote
	read bool
	// revision changes with them, so that a diff knows to place them anew.
	revision int
}

func (n *noteStore) load() {
	if n.read {
		return
	}
	n.read = true
	if content, err := os.ReadFile(n.path); err == nil {
		var held struct{ Notes []localNote }
		if json.Unmarshal(content, &held) == nil {
			n.all = held.Notes
		}
	}
}

func (n *noteStore) of(home string) []localNote {
	if n == nil {
		return nil
	}
	n.load()
	var found []localNote
	for _, note := range n.all {
		if note.Home == home {
			found = append(found, note)
		}
	}
	return found
}

// change applies fn to the notes and keeps them.
func (n *noteStore) change(fn func([]localNote) []localNote) error {
	n.load()
	n.all = slices.DeleteFunc(fn(slices.Clone(n.all)), func(note localNote) bool {
		return note.State != noteOpen && time.Since(note.Changed) > noteLifetime
	})
	n.revision++
	if err := os.MkdirAll(filepath.Dir(n.path), 0o700); err != nil {
		return err
	}
	return writeFileWhole(n.path, func(to io.Writer) error {
		return json.NewEncoder(to).Encode(struct{ Notes []localNote }{n.all})
	})
}

func (n *noteStore) edit(id string, fn func(*localNote)) error {
	return n.change(func(all []localNote) []localNote {
		if at := slices.IndexFunc(all, func(note localNote) bool { return note.ID == id }); at >= 0 {
			fn(&all[at])
			all[at].Changed = time.Now()
		}
		return all
	})
}

func (n *noteStore) remove(id string) error {
	return n.change(func(all []localNote) []localNote {
		return slices.DeleteFunc(all, func(note localNote) bool { return note.ID == id })
	})
}

func (n *noteStore) add(note localNote) (localNote, error) {
	if len(n.of(note.Home)) >= notesMost {
		return note, agentFail("rate_limited", "this repository has %d notes; close some of them first", notesMost)
	}
	note.ID, note.At, note.Changed, note.State = strings.ToLower(rand.Text()[:10]), time.Now(), time.Now(), noteOpen
	return note, n.change(func(all []localNote) []localNote { return append(all, note) })
}

func noteHome(a *app) string {
	if home := a.openedMainWorktreePath(); home != "" {
		return home
	}
	return a.snapshot.Root
}

// find is where the lines of a note are among those of a text, nearest to want,
// both from 0; -1 where they are not.
func (note localNote) find(count int, line func(int) string, want int) int {
	if len(note.Code) == 0 || count < len(note.Code) {
		return -1
	}
	fits := func(at int) bool {
		if at < 0 || at+len(note.Code) > count {
			return false
		}
		for i, text := range note.Code {
			if strings.TrimRight(line(at+i), "\r") != text {
				return false
			}
		}
		return true
	}
	if fits(want) {
		return want
	}
	for apart := 1; want-apart >= 0 || want+apart < count; apart++ {
		if fits(want - apart) {
			return want - apart
		}
		if fits(want + apart) {
			return want + apart
		}
	}
	return -1
}

type toldNote struct {
	ID    string `json:"id"`
	By    string `json:"by"`
	File  string `json:"file"`
	Side  string `json:"side,omitempty"`
	Line  int    `json:"line"`
	End   int    `json:"end_line,omitempty"`
	Code  string `json:"code"`
	Text  string `json:"text"`
	State string `json:"state"`
	Reply string `json:"reply,omitempty"`
	At    string `json:"at"`
	// Outdated says that the lines are no longer in the file.
	Outdated bool `json:"outdated,omitempty"`
}

func (note localNote) tell() toldNote {
	told := toldNote{ID: note.ID, By: "user", File: note.Path, Line: note.Line, Code: repository.RedactSecrets(strings.Join(note.Code, "\n")), Text: note.Text,
		State: note.State, Reply: note.Reply, At: note.At.Format(time.RFC3339)}
	if note.Agent {
		told.By = "agent"
	}
	if note.Old {
		told.Side = "old"
	}
	if note.End > note.Line {
		told.End = note.End
	}
	return told
}

func tellNotes(notes []localNote) []toldNote {
	told := make([]toldNote, 0, len(notes))
	for _, note := range notes {
		told = append(told, note.tell())
	}
	return told
}

// noteText reads a file as it is in the working tree, or in a commit.
func noteText(ctx context.Context, session repository.Session, commit, name string) ([]string, error) {
	var content []byte
	if commit == "" {
		files, ok := session.(repository.AgentSession)
		if !ok {
			return nil, agentFail("unsupported", "the files of this repository cannot be read")
		}
		var err error
		if content, err = files.WorkingFile(ctx, name); err != nil {
			return nil, agentFail("target_not_found", "%s", shorten(redactDiagnostics(err.Error()), 300))
		}
	} else {
		trees, ok := session.(repository.CommitTreeSession)
		if !ok {
			return nil, agentFail("unsupported", "the commits of this repository cannot be read")
		}
		file, err := trees.CommitTreeFile(ctx, commit, name)
		if err != nil {
			return nil, err
		}
		if file.Missing || file.Data == nil {
			return nil, agentFail("target_not_found", "that commit has no text of %s", name)
		}
		content = file.Data
	}
	return strings.Split(strings.ReplaceAll(string(content), "\r\n", "\n"), "\n"), nil
}

func addAnnotationAction(c *agentCall) (any, error) {
	var args struct {
		File, Text, Side, Commit, Repo string
		Line                           int
		End                            int `json:"end_line"`
	}
	if err := c.read(&args); err != nil {
		return nil, err
	}
	text, err := agentProse(args.Text, noteTextMost)
	if err != nil {
		return nil, err
	}
	if args.End == 0 {
		args.End = args.Line
	}
	switch {
	case text == "" || args.File == "" || args.Line < 1:
		return nil, agentFail("invalid_params", "file, line and text are required, and line counts from 1")
	case args.End < args.Line || args.End-args.Line >= noteLinesMost:
		return nil, agentFail("invalid_params", "a note is on 1 to %d lines", noteLinesMost)
	case args.Side != "" && args.Side != "new" && args.Side != "old":
		return nil, agentFail("invalid_params", "side must be new or old")
	}
	target, err := c.openTarget(args.Repo)
	if err != nil {
		return nil, err
	}
	a := target.tab.app
	var session repository.Session
	note := localNote{Agent: true, Old: args.Side == "old", Line: args.Line, End: args.End, Text: text}
	if err := c.onMain(func() (err error) {
		session, note.Home = a.session, noteHome(a)
		note.Path, err = agentPath(a.snapshot.Root, args.File)
		return err
	}); err != nil {
		return nil, err
	}
	from := strings.TrimSpace(args.Commit)
	switch {
	case from != "":
		if note.Commit, err = resolveRef(c.ctx, session, from); err != nil {
			return nil, err
		}
		if from = note.Commit; note.Old {
			from += "^"
		}
	case note.Old:
		from = "HEAD"
	}
	lines, err := noteText(c.ctx, session, from, note.Path)
	if err != nil {
		return nil, err
	}
	if note.End > len(lines) {
		return nil, agentFail("invalid_params", "%s has %d lines there", note.Path, len(lines))
	}
	note.Code = slices.Clone(lines[note.Line-1 : note.End])
	var told toldNote
	return &told, c.onMain(func() error {
		note, err := c.shell.notes.add(note)
		told = note.tell()
		c.shell.invalidate()
		return err
	})
}

func listAnnotationsAction(c *agentCall) (any, error) {
	var args struct{ State, File, Repo string }
	if err := c.read(&args); err != nil {
		return nil, err
	}
	states := map[string][]string{"": {noteOpen}, noteOpen: {noteOpen}, noteAddressed: {noteAddressed}, noteClosed: {noteClosed}, "all": {noteOpen, noteAddressed, noteClosed}}[args.State]
	if states == nil {
		return nil, agentFail("invalid_params", "state must be open, addressed, closed or all")
	}
	target, err := c.openTarget(args.Repo)
	if err != nil {
		return nil, err
	}
	var notes []localNote
	var session repository.Session
	if err := c.onMain(func() error {
		a := target.tab.app
		file, err := agentPath(a.snapshot.Root, args.File)
		if err != nil {
			return err
		}
		session = a.session
		for _, note := range c.shell.notes.of(noteHome(a)) {
			if slices.Contains(states, note.State) && (file == "" || note.Path == file) {
				notes = append(notes, note)
			}
		}
		return nil
	}); err != nil {
		return nil, err
	}
	// Each is told of where its lines are now.
	texts := map[string][]string{}
	result := struct {
		Notes []toldNote `json:"annotations"`
		Note  string     `json:"note"`
	}{[]toldNote{}, "A note by the user is a request about that code. Call resolve_annotation once you have dealt with it; only the user closes it."}
	for _, note := range notes {
		told := note.tell()
		if !note.Old {
			lines, read := texts[note.Path]
			if !read {
				lines, _ = noteText(c.ctx, session, "", note.Path)
				texts[note.Path] = lines
			}
			at := note.find(len(lines), func(i int) string { return lines[i] }, note.Line-1)
			if told.Outdated = at < 0; at >= 0 {
				told.Line = at + 1
				if note.End > note.Line {
					told.End = told.Line + note.End - note.Line
				}
			}
		}
		result.Notes = append(result.Notes, told)
	}
	return result, c.ctx.Err()
}

func resolveAnnotationAction(c *agentCall) (any, error) {
	var args struct{ ID, Reply, Repo string }
	if err := c.read(&args); err != nil {
		return nil, err
	}
	reply, err := agentProse(args.Reply, noteTextMost)
	if err != nil {
		return nil, err
	}
	if reply == "" {
		return nil, agentFail("invalid_params", "reply is required: say what you did, or why you did nothing")
	}
	target, err := c.openTarget(args.Repo)
	if err != nil {
		return nil, err
	}
	var told toldNote
	return &told, c.onMain(func() error {
		notes := c.shell.notes.of(noteHome(target.tab.app))
		at := slices.IndexFunc(notes, func(note localNote) bool { return note.ID == args.ID })
		if at < 0 {
			return agentFail("target_not_found", "there is no such annotation in this repository")
		}
		if notes[at].State == noteClosed {
			return agentFail("denied", "the user has closed it")
		}
		notes[at].State, notes[at].Reply = noteAddressed, reply
		told = notes[at].tell()
		c.shell.invalidate()
		return c.shell.notes.edit(args.ID, func(note *localNote) { note.State, note.Reply = noteAddressed, reply })
	})
}
