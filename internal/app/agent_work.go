package app

import (
	"cmp"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/agents"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/FleetingEcho/lazygitGo/internal/safego"
)

// What the agents in the terminals did is kept for each repository: the state of
// the worktree from when one began and from when it rested, and the Git commands
// that it ran in between. agent_work_view.go shows it.
//
// A stretch of work goes from when an agent is given something to do until it
// rests. Of an agent that does not say what it is doing it is all of its time.

const (
	agentWorkKept    = 40
	agentWorkAge     = 30 * 24 * time.Hour
	agentWorkWait    = 2 * time.Minute
	agentGitMost     = 400
	agentGitEvery    = 5 * time.Second
	agentGitQuiet    = time.Minute
	agentGitSlack    = 3 * time.Second
	agentGitArgument = 400
)

type agentWork struct {
	ID       string      `json:"id"`
	Agent    agents.Kind `json:"agent"`
	Title    string      `json:"title,omitempty"`
	Terminal string      `json:"terminal,omitempty"`
	PID      int         `json:"pid,omitempty"`
	Birth    int64       `json:"birth,omitempty"`
	Started  time.Time   `json:"started"`
	// Ended is zero while it goes on.
	Ended  time.Time                 `json:"ended,omitzero"`
	Before repository.AgentWorkPoint `json:"before"`
	After  repository.AgentWorkPoint `json:"after,omitzero"`
	// Left is what remains of After, "" for all of it.
	Left     string              `json:"left,omitempty"`
	Commands []agents.GitCommand `json:"commands,omitempty"`
	Files    int                 `json:"files,omitempty"`
	Commits  int                 `json:"commits,omitempty"`

	// worked says the agent was seen at work, and resting that it was seen at
	// rest before that.
	worked, resting bool
	// queue ends with the last job about the files, which go one after another.
	queue chan struct{}
}

func (w *agentWork) goesOn() bool { return w.Ended.IsZero() }

// told says there is something to show: not of an agent that only rests.
func (w *agentWork) told() bool {
	return w.Before.State != "" && (!w.goesOn() && w.After.State != "" || w.goesOn() && (w.worked || !w.resting))
}

// agentWorkPlace is a repository, or a worktree of one.
type agentWorkPlace struct {
	root string
	file string
	list []*agentWork // the newest last
	// loaded is when the list was read: what was unfinished then is taken up by
	// its agent soon, or is over.
	loaded time.Time
}

type agentWorkDesk struct {
	places map[string]*agentWorkPlace
	// live is what goes on, by shell.
	live map[int]*agentWork
	// early are commands from just before their work was noticed.
	early    []agents.GitCommand
	read     time.Time
	reading  bool
	revision int
}

// agentWorkSession is what the files are asked of.
type agentWorkSession interface {
	repository.AgentWorkSession
	repository.HistorySession
}

// workPlaceOf is the repository that a tab shows, nil for none that is followed.
func (s *shell) workPlaceOf(a *app) *agentWorkPlace {
	if a == nil || a.cardOnly || a.state != stateReady || a.session == nil || a.jjMode() {
		return nil
	}
	if _, ok := a.session.(agentWorkSession); !ok {
		return nil
	}
	_, root := a.keptPlace()
	if !a.location.IsRemote() {
		root = cleanRepoPath(root)
	}
	return s.workPlace(root)
}

func (s *shell) workPlace(root string) *agentWorkPlace {
	data := s.pathUserData
	if a := s.activeApp(); data == "" && a != nil {
		data = a.dataDir()
	}
	if root == "" || data == "" {
		return nil
	}
	d := &s.agentWork
	if place := d.places[root]; place != nil {
		return place
	}
	sum := sha256.Sum256([]byte(root))
	place := &agentWorkPlace{root: root, file: filepath.Join(data, "agent-work", hex.EncodeToString(sum[:8])+".json"), loaded: time.Now()}
	if content, err := os.ReadFile(place.file); err == nil {
		var kept struct{ Work []*agentWork }
		if err := json.Unmarshal(content, &kept); err != nil {
			log.Printf("read what agents did: %v", err)
		}
		place.list = slices.DeleteFunc(kept.Work, func(work *agentWork) bool { return work == nil || work.ID == "" || work.Before.State == "" })
	}
	if d.places == nil {
		d.places = map[string]*agentWorkPlace{}
	}
	d.places[root] = place
	return place
}

func (s *shell) saveAgentWork(place *agentWorkPlace) {
	s.agentWork.revision++
	kept := slices.DeleteFunc(slices.Clone(place.list), func(work *agentWork) bool { return work.Before.State == "" })
	content, err := json.Marshal(struct {
		Root string
		Work []*agentWork
	}{place.root, kept})
	if err == nil {
		err = os.MkdirAll(filepath.Dir(place.file), 0o700)
	}
	if err == nil {
		err = writeFileWhole(place.file, func(out io.Writer) error { _, err := out.Write(content); return err })
	}
	if err != nil {
		log.Printf("keep what agents did: %v", err)
	}
	s.invalidate()
}

// workSession runs a job with a session for the place: that of a tab, or for a
// local repository without one, such as of an agent in the background, its own.
func (s *shell) workSession(place *agentWorkPlace) func(context.Context, func(agentWorkSession) error) error {
	for _, t := range s.allTabs() {
		if t.app != nil && s.workPlaceOf(t.app) == place {
			session := t.app.session.(agentWorkSession)
			return func(_ context.Context, do func(agentWorkSession) error) error { return do(session) }
		}
	}
	return func(ctx context.Context, do func(agentWorkSession) error) error {
		if !filepath.IsAbs(place.root) {
			return errors.New("the repository is not open")
		}
		opened, err := repository.Opener{}.Open(ctx, place.root)
		if err != nil {
			return err
		}
		if closer, ok := opened.(io.Closer); ok {
			defer closer.Close()
		}
		session, ok := opened.(agentWorkSession)
		if jj, is := opened.(interface{ JJ() bool }); !ok || is && jj.JJ() {
			return errors.New("the work of agents is not followed here")
		}
		return do(session)
	}
}

// onAgentWork does a job about the files of a stretch of work, after those before
// it, and then done on the main thread.
func (s *shell) onAgentWork(place *agentWorkPlace, work *agentWork, job func(context.Context, agentWorkSession) error, done func(error)) {
	with, before, over := s.workSession(place), work.queue, make(chan struct{})
	work.queue = over
	go func() {
		defer safego.Recover()
		if before != nil {
			select {
			case <-before:
			case <-time.After(agentWorkWait):
			}
		}
		ctx, cancel := context.WithTimeout(context.Background(), agentWorkWait)
		defer cancel()
		err := with(ctx, func(session agentWorkSession) error { return job(ctx, session) })
		// The next one builds on what done notes.
		s.postMain(func() {
			defer close(over)
			done(err)
		})
	}()
}

// followAgentWork takes in what an agent does, as followTerminals reads it.
func (s *shell) followAgentWork(entry agentEntry, status *agentStatus, now time.Time) {
	d := &s.agentWork
	work := d.live[entry.pid]
	if work != nil && (work.PID != status.pid || work.Birth != status.birth || work.Agent != status.kind) {
		s.endAgentWork(entry.pid, now)
		work = nil
	}
	busy := status.state == agents.Working || status.state == agents.Waiting
	if work == nil {
		place := s.workPlaceOfEntry(entry)
		if place == nil {
			return
		}
		if work = s.takeUpAgentWork(place, entry, status, now); work == nil {
			work = &agentWork{ID: strings.ToLower(rand.Text()), Agent: status.kind, Terminal: terminalTraceID(entry), PID: status.pid, Birth: status.birth, Started: now}
			place.list = append(place.list, work)
			s.beginAgentWork(place, work)
		}
		if d.live == nil {
			d.live = map[int]*agentWork{}
		}
		d.live[entry.pid] = work
	}
	if title := agentTitle(entry.title); title != "" && (busy || work.Title == "") {
		work.Title = title
	}
	switch {
	case busy && !work.worked:
		work.worked = true
		// What the user did while it rested is not its work.
		if work.resting {
			work.Started = now
			s.beginAgentWork(s.placeOfWork(work), work)
		}
	case status.state == agents.Idle && work.worked:
		s.endAgentWork(entry.pid, now)
	case status.state == agents.Idle:
		work.resting = true
	}
}

// workPlaceOfEntry is the repository that a terminal belongs to.
func (s *shell) workPlaceOfEntry(entry agentEntry) *agentWorkPlace {
	if entry.tab != nil {
		if place := s.workPlaceOf(entry.tab.app); place != nil || entry.tab.app.location.IsRemote() {
			return place
		}
	}
	if entry.path == "" || entry.run.Away {
		return nil
	}
	root := cleanRepoPath(entry.path)
	if _, err := os.Stat(filepath.Join(root, ".git")); err != nil {
		return nil
	}
	if _, err := os.Stat(filepath.Join(root, ".jj")); err == nil {
		return nil
	}
	return s.workPlace(root)
}

func (s *shell) placeOfWork(work *agentWork) *agentWorkPlace {
	for _, place := range s.agentWork.places {
		if slices.Contains(place.list, work) {
			return place
		}
	}
	return nil
}

// terminalTraceID is what the terminal calls itself to Git.
func terminalTraceID(entry agentEntry) string {
	if entry.ref.ID != "" {
		return entry.ref.ID
	}
	if entry.tab != nil {
		if _, session := entry.tab.app.terminalSessionByID(entry.session); session != nil {
			return session.traceID
		}
	}
	return ""
}

// takeUpAgentWork finds the work of an agent that went on while the app was
// closed.
func (s *shell) takeUpAgentWork(place *agentWorkPlace, entry agentEntry, status *agentStatus, now time.Time) *agentWork {
	for _, work := range place.list {
		if work.goesOn() && work.PID == status.pid && work.Birth == status.birth && work.Terminal == terminalTraceID(entry) && !s.isLive(work) {
			work.worked = true
			return work
		}
	}
	return nil
}

func (s *shell) isLive(work *agentWork) bool {
	for _, one := range s.agentWork.live {
		if one == work {
			return true
		}
	}
	return false
}

func (s *shell) beginAgentWork(place *agentWorkPlace, work *agentWork) {
	if place == nil {
		return
	}
	var before repository.AgentWorkPoint
	s.onAgentWork(place, work, func(ctx context.Context, session agentWorkSession) (err error) {
		before, err = session.KeepAgentWork(ctx, work.ID, "before")
		return err
	}, func(err error) {
		if err != nil {
			log.Printf("keep the files before an agent's work: %v", err)
			if work.Before.State == "" {
				s.dropAgentWork(place, work)
			}
			return
		}
		work.Before = before
		s.saveAgentWork(place)
	})
}

// endAgentWork closes the work of a shell's agent. Nothing is kept of one that did
// nothing.
func (s *shell) endAgentWork(shell int, now time.Time) {
	d := &s.agentWork
	work := d.live[shell]
	delete(d.live, shell)
	if place := s.placeOfWork(work); work != nil && place != nil {
		s.finishAgentWork(place, work, now)
	}
}

func (s *shell) finishAgentWork(place *agentWorkPlace, work *agentWork, now time.Time) {
	work.Ended = now
	var after repository.AgentWorkPoint
	var commands []agents.GitCommand
	files, commits := 0, 0
	folder := s.gitTraceFolder()
	s.onAgentWork(place, work, func(ctx context.Context, session agentWorkSession) (err error) {
		if after, err = session.KeepAgentWork(ctx, work.ID, "after"); err != nil {
			return err
		}
		commands = takeGitCommands(folder)
		changed, err := session.CompareFiles(ctx, work.Before.State, after.State, repository.DiffOptions{})
		if err != nil {
			return err
		}
		made, _, err := agentCommits(ctx, session, work.Before.Head, after.Head)
		files, commits = len(changed), len(made)
		return err
	}, func(err error) {
		s.giveGitCommands(commands, time.Now())
		if err != nil {
			log.Printf("keep the files after an agent's work: %v", err)
		}
		changing := slices.ContainsFunc(work.Commands, func(command agents.GitCommand) bool { return !command.Reads() })
		if work.Before.State == "" || after.State == "" || files == 0 && commits == 0 && !changing {
			s.dropAgentWork(place, work)
			return
		}
		work.After, work.Files, work.Commits = after, files, commits
		s.saveAgentWork(place)
		s.limitAgentWork(place)
	})
}

// agentCommits are the commits from one to another, and whether some that were
// there are not any more.
func agentCommits(ctx context.Context, session agentWorkSession, from, to string) (made []repository.Commit, lost int, err error) {
	switch {
	case to == "" || from == to:
		return nil, 0, nil
	case from == "":
		made, err = session.(interface {
			BranchCommits(context.Context, string, int) ([]repository.Commit, error)
		}).BranchCommits(ctx, to, 100)
		return made, 0, err
	}
	found, err := session.(interface {
		CompareCommits(context.Context, string, string, int) (repository.CommitComparison, error)
	}).CompareCommits(ctx, from, to, 200)
	return found.Ahead, len(found.Behind), err
}

func (s *shell) dropAgentWork(place *agentWorkPlace, work *agentWork) {
	place.list = slices.DeleteFunc(place.list, func(one *agentWork) bool { return one == work })
	for shell, one := range s.agentWork.live {
		if one == work {
			delete(s.agentWork.live, shell)
		}
	}
	s.onAgentWork(place, work, func(ctx context.Context, session agentWorkSession) error {
		return session.ForgetAgentWork(ctx, work.ID)
	}, func(error) {})
	s.saveAgentWork(place)
}

// limitAgentWork lets the oldest go.
func (s *shell) limitAgentWork(place *agentWorkPlace) {
	var old []*agentWork
	over := len(place.list) - agentWorkKept
	for i, work := range place.list {
		if !work.goesOn() && (i < over || time.Since(work.Ended) > agentWorkAge) {
			old = append(old, work)
		}
	}
	for _, work := range old {
		s.dropAgentWork(place, work)
	}
}

// settleAgentWork closes what was unfinished when the app ended, and whose agent
// did not turn up again.
func (s *shell) settleAgentWork(now time.Time) {
	for _, place := range s.agentWork.places {
		if now.Sub(place.loaded) < 20*time.Second {
			continue
		}
		for _, work := range slices.Clone(place.list) {
			if work.goesOn() && !s.isLive(work) {
				s.finishAgentWork(place, work, now)
			}
		}
	}
}

// ---- Git's notes --------------------------------------------------------

func (s *shell) gitTraceFolder() string {
	a := s.activeApp()
	if a == nil {
		return ""
	}
	store := a.terminalStore()
	if store.Dir == "" {
		return ""
	}
	return store.GitTraces()
}

func takeGitCommands(folder string) []agents.GitCommand {
	if folder == "" {
		return nil
	}
	return agents.TakeGitCommands(folder)
}

// readGitCommands reads them every now and then, so that the folder stays small.
func (s *shell) readGitCommands(now time.Time) {
	d := &s.agentWork
	every := agentGitQuiet
	if len(d.live) > 0 {
		every = agentGitEvery
	}
	folder := s.gitTraceFolder()
	if d.reading || folder == "" || now.Sub(d.read) < every {
		return
	}
	d.reading, d.read = true, now
	go func() {
		defer safego.Recover()
		commands := takeGitCommands(folder)
		s.postMain(func() {
			d.reading = false
			s.giveGitCommands(commands, now)
		})
	}()
}

// giveGitCommands gives each command to the work it was a part of. Those that the
// user ran belong to none, and are forgotten.
func (s *shell) giveGitCommands(commands []agents.GitCommand, now time.Time) {
	d := &s.agentWork
	commands = append(d.early, commands...)
	d.early = nil
	changed := map[*agentWorkPlace]bool{}
	for _, command := range commands {
		place, work := s.workOfCommand(command)
		if work == nil {
			if now.Sub(command.At) < 30*time.Second {
				d.early = append(d.early, command)
			}
			continue
		}
		if other := command.Repository(); filepath.IsAbs(other) && !pathWithin(place.root, other) {
			// OpenCode keeps snapshots in a repository of its own.
			continue
		}
		if len(work.Commands) >= agentGitMost {
			// What changed something matters more.
			at := slices.IndexFunc(work.Commands, agents.GitCommand.Reads)
			if at < 0 {
				continue
			}
			work.Commands = slices.Delete(work.Commands, at, at+1)
		}
		for i, word := range command.Arguments {
			command.Arguments[i] = shorten(redactDiagnostics(word), agentGitArgument)
		}
		work.Commands = append(work.Commands, command)
		changed[place] = true
	}
	for place := range changed {
		s.saveAgentWork(place)
	}
}

func (s *shell) workOfCommand(command agents.GitCommand) (*agentWorkPlace, *agentWork) {
	for _, place := range s.agentWork.places {
		for _, work := range slices.Backward(place.list) {
			if work.Terminal == command.Terminal && command.At.After(work.Started.Add(-agentGitSlack)) &&
				(work.goesOn() || command.At.Before(work.Ended.Add(time.Second))) {
				return place, work
			}
		}
	}
	return nil, nil
}

// shownAgentWork is the list for a repository, the newest first, without agents
// that only rest.
func (s *shell) shownAgentWork(a *app) []*agentWork {
	place := s.workPlaceOf(a)
	if place == nil {
		return nil
	}
	var list []*agentWork
	for _, work := range place.list {
		if work.told() {
			list = append(list, work)
		}
	}
	slices.SortStableFunc(list, func(a, b *agentWork) int { return cmp.Compare(b.Started.UnixNano(), a.Started.UnixNano()) })
	return list
}
