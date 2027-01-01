package repository

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"
)

// What a coding agent did is the difference between two states of the worktree:
// one from when it began, and one from when it rested. Both are commits that only
// a hidden ref holds, so the files of an agent that was never asked to commit can
// be looked at, and taken back, as well.

const agentWorkRefPrefix = "refs/lazygitgo/agent-work/"

// AgentWorkPoint is a state of the worktree.
type AgentWorkPoint struct {
	// State is a commit with all of its files, and Head the one that was checked
	// out, "" before the first.
	State  string `json:"state"`
	Head   string `json:"head,omitempty"`
	Branch string `json:"branch,omitempty"`
}

// AgentWorkReview is how the files of an agent's work are now.
type AgentWorkReview struct {
	// Now is a state of the worktree, and Left what remains of the work: without
	// what was taken back since.
	Now, Left string
	// Gone are files that are again as they were before, and Later those that
	// were changed after the work.
	Gone, Later []string
}

// AgentTakeBack is a part of an agent's work to undo in the files. Commits stay as
// they are: what they hold is undone as an edit on top.
type AgentTakeBack struct {
	// Before is the state to go back to, and After the one the work led to.
	Before, After string
	// Paths are whole files. With Patch it is the one file that the patch, a part
	// of the difference of the two states, is of.
	Paths []string
	Patch string
	// Summary names it in the Safety Journal.
	Summary string
}

// ErrChangedSinceAgent is for a change whose lines are not there any more.
var ErrChangedSinceAgent = errors.New("these lines were changed after the agent's work, so they cannot be taken back by themselves")

// AgentWorkSession keeps what coding agents did.
type AgentWorkSession interface {
	// KeepAgentWork records the state of the worktree now under a name.
	KeepAgentWork(ctx context.Context, id, point string) (AgentWorkPoint, error)
	ForgetAgentWork(ctx context.Context, id string) error
	// ReviewAgentWork compares the worktree with the work between two states. left
	// is what an earlier review, or TakeBackAgentWork, gave.
	ReviewAgentWork(ctx context.Context, id, before, after, left string) (AgentWorkReview, error)
	// TakeBackAgentWork undoes a part, and gives what remains of After. Without an
	// id that is not kept, as for a part of more than the agent's work.
	TakeBackAgentWork(ctx context.Context, id string, part AgentTakeBack) (string, error)
}

func (s *gitSession) KeepAgentWork(ctx context.Context, id, point string) (AgentWorkPoint, error) {
	var made AgentWorkPoint
	var err error
	if made.Head, err = s.gitText("rev-parse", "--verify", "HEAD^{commit}"); err != nil {
		made.Head = ""
	}
	made.Branch, _ = s.gitText("symbolic-ref", "--short", "-q", "HEAD")
	if made.State, err = s.WorktreeStateCommit(ctx, s.git.RepoPaths.WorktreePath()); err != nil {
		return made, err
	}
	return made, s.pinAgentWork(id, point, made.State)
}

func (s *gitSession) pinAgentWork(id, point, commit string) error {
	if id == "" || strings.Trim(id, "0123456789abcdefghijklmnopqrstuvwxyz") != "" {
		return fmt.Errorf("%q names no work of an agent", id)
	}
	_, err := s.gitText("update-ref", agentWorkRefPrefix+id+"/"+point, commit)
	return err
}

func (s *gitSession) ForgetAgentWork(ctx context.Context, id string) error {
	if err := ctx.Err(); err != nil || id == "" {
		return err
	}
	refs, err := s.gitText("for-each-ref", "--format=%(refname)", agentWorkRefPrefix+id+"/")
	for _, ref := range strings.Fields(refs) {
		if _, gone := s.gitText("update-ref", "-d", ref); gone != nil {
			err = errors.Join(err, gone)
		}
	}
	return err
}

// agentPaths are the files that differ between two commits, a renamed one under
// both of its names.
func (s *gitSession) agentPaths(ctx context.Context, from, to string, paths ...string) ([]string, error) {
	if from == to {
		return nil, nil
	}
	args := []string{"git", "--literal-pathspecs", "diff-tree", "-r", "--name-only", "--no-renames", "-z", from, to, "--"}
	output, _, err := s.runGitContext(ctx, append(args, paths...))
	if err != nil {
		return nil, err
	}
	return strings.FieldsFunc(output, func(r rune) bool { return r == 0 }), nil
}

func (s *gitSession) ReviewAgentWork(ctx context.Context, id, before, after, left string) (AgentWorkReview, error) {
	review := AgentWorkReview{Left: left}
	if left == "" {
		review.Left = after
	}
	var err error
	if review.Now, err = s.WorktreeStateCommit(ctx, s.git.RepoPaths.WorktreePath()); err != nil {
		return review, err
	}
	if err := s.pinAgentWork(id, "now", review.Now); err != nil {
		return review, err
	}
	changed, err := s.agentPaths(ctx, before, after)
	if err != nil {
		return review, err
	}
	differs := func(from string) (map[string]bool, error) {
		paths, err := s.agentPaths(ctx, from, review.Now)
		set := make(map[string]bool, len(paths))
		for _, name := range paths {
			set[name] = true
		}
		return set, err
	}
	fromBefore, err := differs(before)
	if err != nil {
		return review, err
	}
	fromAfter, err := differs(after)
	if err != nil {
		return review, err
	}
	// Undo may have brought back what was taken, and the user or another agent
	// undone a file by themselves.
	var back, gone []string
	for _, name := range changed {
		switch {
		case !fromAfter[name]:
			back = append(back, name)
		case !fromBefore[name]:
			gone = append(gone, name)
		}
	}
	review.Gone = gone
	if review.Left, err = s.undoneStates(ctx, review.Left, after, review.Now, changed); err != nil {
		return review, err
	}
	if review.Left, err = s.stateWith(ctx, review.Left, after, back); err != nil {
		return review, err
	}
	if review.Left, err = s.stateWith(ctx, review.Left, before, gone); err != nil {
		return review, err
	}
	if err := s.pinAgentWork(id, "left", review.Left); err != nil {
		return review, err
	}
	fromLeft, err := differs(review.Left)
	if err != nil {
		return review, err
	}
	for _, name := range changed {
		if fromLeft[name] {
			review.Later = append(review.Later, name)
		}
	}
	return review, nil
}

// undoneStates is what remains with the files that are again as they were at an
// earlier time: what was taken back of them since was undone. Each state was made
// from the one before it, its parent.
func (s *gitSession) undoneStates(ctx context.Context, left, after, now string, changed []string) (string, error) {
	differ, err := s.agentPaths(ctx, left, now)
	if err != nil || left == after {
		return left, err
	}
	open := slices.DeleteFunc(slices.Clone(changed), func(name string) bool { return !slices.Contains(differ, name) })
	if len(open) == 0 {
		return left, nil
	}
	earlier, err := s.gitText("rev-list", "--first-parent", "--max-count=50", "--skip=1", left, "^"+after)
	if err != nil {
		return left, err
	}
	for _, state := range strings.Fields(earlier) {
		if len(open) == 0 {
			break
		}
		differ, err := s.agentPaths(ctx, state, now)
		if err != nil {
			return left, err
		}
		var same []string
		open = slices.DeleteFunc(open, func(name string) bool {
			if slices.Contains(differ, name) {
				return false
			}
			same = append(same, name)
			return true
		})
		if left, err = s.stateWith(ctx, left, state, same); err != nil {
			return left, err
		}
	}
	return left, nil
}

// stateWith is a state with some of its files as another one has them.
func (s *gitSession) stateWith(ctx context.Context, state, other string, paths []string) (string, error) {
	if len(paths) == 0 || state == other {
		return state, nil
	}
	return s.editState(ctx, state, func(env []string) error {
		saved, err := s.savedFiles(ctx, other, "", paths)
		if err != nil {
			return err
		}
		return s.indexEntries(env, saved, paths, len(other))
	})
}

// indexEntries puts files into the index that env names, and takes out those that
// saved does not have.
func (s *gitSession) indexEntries(env []string, saved map[string]savedFile, paths []string, hash int) error {
	var input strings.Builder
	for _, name := range paths {
		if file, ok := saved[name]; ok {
			fmt.Fprintf(&input, "%s %s 0\t%s\x00", file.mode, file.object, name)
		} else {
			fmt.Fprintf(&input, "0 %s\t%s\x00", strings.Repeat("0", hash), name)
		}
	}
	output, err := s.cmd.New([]string{"git", "update-index", "-z", "--index-info"}).AddEnvVars(env...).SetStdin(input.String()).RunWithOutput()
	if err != nil {
		return fmt.Errorf("put the files together: %w: %s", err, strings.TrimSpace(output))
	}
	return nil
}

// editState makes a commit of a state's files after edit changed them in an index
// of its own.
func (s *gitSession) editState(ctx context.Context, state string, edit func(env []string) error) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	dir, err := s.worktreeStateDir()
	if err != nil {
		return "", err
	}
	defer s.fileService().RemoveAll(dir)
	env := []string{"GIT_INDEX_FILE=" + s.joinPath(dir, "index"),
		"GIT_AUTHOR_NAME=lazygitGo", "GIT_AUTHOR_EMAIL=lazygitgo@localhost",
		"GIT_COMMITTER_NAME=lazygitGo", "GIT_COMMITTER_EMAIL=lazygitgo@localhost"}
	git := func(args ...string) (string, error) {
		output, err := s.cmd.New(append([]string{"git"}, args...)).AddEnvVars(env...).RunWithOutput()
		if err != nil {
			return "", fmt.Errorf("%w: %s", err, strings.TrimSpace(output))
		}
		return strings.TrimSpace(output), nil
	}
	if _, err := git("read-tree", state); err != nil {
		return "", err
	}
	if err := edit(env); err != nil {
		return "", err
	}
	tree, err := git("write-tree")
	if err != nil {
		return "", err
	}
	if same, err := git("rev-parse", "--verify", state+"^{tree}"); err == nil && same == tree {
		return state, nil
	}
	return git("commit-tree", tree, "-p", state, "-m", "What remains of an agent's work")
}

func (s *gitSession) TakeBackAgentWork(ctx context.Context, id string, part AgentTakeBack) (string, error) {
	paths := slices.Compact(slices.Sorted(slices.Values(part.Paths)))
	if len(paths) == 0 || part.Patch != "" && len(paths) > 2 {
		return "", errors.New("choose what to take back")
	}
	for _, name := range paths {
		if err := snapshotRepositoryPath(name); err != nil {
			return "", err
		}
	}
	var saved map[string]savedFile
	var left string
	var err error
	if part.Patch == "" {
		if saved, err = s.savedFiles(ctx, part.Before, "", paths); err != nil {
			return "", err
		}
		for name, file := range saved {
			if file.kind != "blob" {
				return "", fmt.Errorf("%s is a submodule or a folder; it cannot be taken back here", name)
			}
		}
		left, err = s.stateWith(ctx, part.After, part.Before, paths)
	} else {
		left, err = s.editState(ctx, part.After, func(env []string) error { return s.reversePatch(part.Patch, env, "--cached") })
	}
	if err != nil {
		return "", err
	}
	err = s.withWorkspaceMutation(ctx, OperationTakeBack, part.Summary, false, func() error {
		staged, err := s.stagedAsTheyAre(ctx, paths)
		if err != nil {
			return err
		}
		if part.Patch != "" {
			if err := s.reversePatch(part.Patch, nil); err != nil {
				return fmt.Errorf("%w: %w", ErrChangedSinceAgent, err)
			}
		} else if err := s.restoreFiles(ctx, part.Before, saved, paths); err != nil {
			return err
		}
		if len(staged) == 0 {
			return nil
		}
		// What was staged and is now undone must not be committed after all.
		output, err := s.cmd.New([]string{"git", "update-index", "--add", "--remove", "-z", "--stdin"}).
			SetStdin(strings.Join(staged, "\x00") + "\x00").RunWithOutput()
		if err != nil {
			return fmt.Errorf("stage what remains: %w: %s", err, strings.TrimSpace(output))
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	if id == "" {
		return left, nil
	}
	return left, s.pinAgentWork(id, "left", left)
}

func (s *gitSession) reversePatch(text string, env []string, flags ...string) error {
	name, cleanup, err := s.temporaryFile("lazygitgo-agent-*.patch", []byte(text), 0o600)
	if err != nil {
		return fmt.Errorf("write the patch: %w", err)
	}
	defer cleanup()
	args := append([]string{"git", "apply", "--reverse", "--recount", "--whitespace=nowarn"}, flags...)
	output, err := s.cmd.New(append(args, name)).AddEnvVars(env...).RunWithOutput()
	if err != nil {
		return fmt.Errorf("%w: %s", err, strings.TrimSpace(output))
	}
	return nil
}

// stagedAsTheyAre are those of the files that are staged with nothing unstaged on
// top.
func (s *gitSession) stagedAsTheyAre(ctx context.Context, paths []string) ([]string, error) {
	names := func(args ...string) (map[string]bool, error) {
		argv := append([]string{"git", "--literal-pathspecs", "diff", "--name-only", "--no-renames", "--no-ext-diff", "-z"}, args...)
		output, _, err := s.runGitContext(ctx, append(append(argv, "--"), paths...))
		set := map[string]bool{}
		for name := range strings.SplitSeq(output, "\x00") {
			if name != "" {
				set[name] = true
			}
		}
		return set, err
	}
	staged, err := names("--cached")
	if err != nil || len(staged) == 0 {
		return nil, err
	}
	edited, err := names()
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(slices.Sorted(maps.Keys(staged)), func(name string) bool { return edited[name] }), nil
}

// restoreFiles writes files as a state has them, by Git, so that line endings and
// filters are as after a checkout. Those that it does not have are removed.
func (s *gitSession) restoreFiles(ctx context.Context, state string, saved map[string]savedFile, paths []string) error {
	var kept []string
	for _, name := range paths {
		if _, ok := saved[name]; ok {
			kept = append(kept, name)
			continue
		}
		filename, err := s.worktreeFilePath(s.git.RepoPaths.WorktreePath(), name)
		if err != nil {
			return err
		}
		info, err := s.fileService().Lstat(filename)
		switch {
		case os.IsNotExist(err):
			continue
		case err != nil:
			return err
		case info.IsDir():
			return fmt.Errorf("%s is a folder now; it was not removed", name)
		}
		if err := s.fileService().Remove(filename); err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("take back the files: %w", err)
		}
	}
	if len(kept) == 0 {
		return nil
	}
	output, err := s.cmd.New([]string{"git", "--literal-pathspecs", "restore", "--source=" + state, "--worktree", "--pathspec-from-file=-", "--pathspec-file-nul"}).
		SetStdin(strings.Join(kept, "\x00") + "\x00").RunWithOutput()
	if err != nil {
		return fmt.Errorf("take back the files: %w: %s", err, strings.TrimSpace(output))
	}
	return ctx.Err()
}
