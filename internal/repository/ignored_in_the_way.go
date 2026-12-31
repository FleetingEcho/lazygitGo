package repository

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"

	"github.com/jesseduffield/lazygit/pkg/commands/oscommands"
)

// Git takes an ignored file for one that can be made again, and writes over it
// without a word when a commit coming in tracks a file of that name. People
// keep settings and passwords in such files, so what this app brings in stops
// before them, as Git itself does before other untracked files. Git's own
// --no-overwrite-ignore holds for a checkout and a fast-forward alone.

// overwritten is Git's own refusal to write over untracked files, which the app
// knows how to explain. by is what would have done it.
func overwritten(files []string, by string) error {
	if len(files) == 0 {
		return nil
	}
	return errors.New("error: The following untracked working tree files would be overwritten by " + by + ":\n\t" +
		strings.Join(files, "\n\t") + "\nPlease move or remove them first.\nAborting")
}

// gitNames runs a Git command that lists paths, each ended by a NUL. dir is the
// working tree, "" for the session's own.
func (s *gitSession) gitNames(dir string, args ...string) ([]string, error) {
	command := []string{"git"}
	if dir != "" {
		command = append(command, "-C", dir)
	}
	output, _, err := s.cmd.New(append(command, args...)).DontLog().RunWithOutputs()
	return strings.FieldsFunc(output, func(r rune) bool { return r == 0 }), err
}

// ignoredInTheWay returns an error in Git's words, naming the ignored files that
// going from HEAD to target would write over, or nil. rebase says that target is
// checked out as it is and the own commits follow, rather than merged.
func (s *gitSession) ignoredInTheWay(dir, target string, rebase bool) error {
	if rebase {
		return s.ignoredInRebase(dir, target, target, "HEAD")
	}
	added, err := s.addedIn(dir, target)
	if err != nil {
		// Without a commit on either side there is nothing to compare, and
		// what comes next says what is wrong.
		return nil
	}
	found, err := s.ignoredAmong(dir, added)
	if err != nil {
		return err
	}
	if len(found) > 0 {
		// A merge leaves out what this branch deleted and the other did not
		// touch, such as a file that is no longer tracked and ignored instead.
		if changed, err := s.gitNames(dir, "diff", "--name-only", "--no-renames", "--no-ext-diff", "--diff-filter=d", "-z", "HEAD..."+target, "--"); err == nil {
			found = overlapping(found, changed)
		}
	}
	return overwritten(found, "merge")
}

// ignoredInRebase is ignoredInTheWay for the commits of tip that upstream does
// not have, taken onto another commit. They are written one after the other, so
// a file that one adds and a later one stops tracking is in the way too: it
// would be written over by the first and deleted by the second.
func (s *gitSession) ignoredInRebase(dir, onto, upstream, tip string) error {
	var names []string
	replayed := tip
	if upstream != "" {
		added, err := s.addedIn(dir, onto)
		if err != nil {
			return nil
		}
		names, replayed = added, upstream+".."+tip
	}
	written, err := s.gitNames(dir, "log", "--name-only", "--no-renames", "--no-ext-diff", "--diff-filter=d", "--format=", "-z", replayed, "--")
	if err != nil {
		return nil
	}
	found, err := s.ignoredAmong(dir, append(names, written...))
	if err != nil {
		return err
	}
	return overwritten(found, "checkout")
}

func (s *gitSession) addedIn(dir, target string) ([]string, error) {
	return s.gitNames(dir, "diff", "--name-only", "--no-renames", "--no-ext-diff", "--diff-filter=A", "-z", "HEAD", target, "--")
}

// ignoredAmong are the ignored files that writing the named ones would replace.
func (s *gitSession) ignoredAmong(dir string, names []string) ([]string, error) {
	return s.untrackedAmong(dir, names, "--ignored", "--exclude-standard")
}

// untrackedAmong is ignoredAmong for the files that git ls-files --others lists
// with the given options.
func (s *gitSession) untrackedAmong(dir string, names []string, options ...string) ([]string, error) {
	if s.remote == nil {
		root := dir
		if root == "" {
			root = s.git.RepoPaths.WorktreePath()
		}
		names = pathsInTheWay(root, names)
	} else {
		slices.Sort(names)
		names = slices.Compact(names)
	}
	var found []string
	for len(names) > 0 {
		// A command line holds only so much.
		count, size := 0, 0
		for count < len(names) && size < 24<<10 {
			size += len(names[count]) + 1
			count++
		}
		args := append([]string{"--literal-pathspecs", "ls-files", "--others", "--full-name", "-z"}, options...)
		here, err := s.gitNames(dir, append(append(args, "--"), names[:count]...)...)
		if err != nil {
			return nil, err
		}
		found, names = append(found, here...), names[count:]
	}
	slices.Sort(found)
	return slices.Compact(found), nil
}

// keepIgnored stands before every Git command the session runs. It has a
// checkout refuse to write over an ignored file, and refuses in its place what
// Git has no such option for: a rebase, a cherry-pick, a revert and a reset that
// keeps work. A hard reset and a forced checkout are asked for to throw work
// away, and see to a recovery point themselves.
func (s *gitSession) keepIgnored(command *oscommands.CmdObj) error {
	args := command.Args()
	at := subcommandAt(args)
	if at < 0 {
		return nil
	}
	options := args[at+1:]
	switch args[at] {
	case "checkout":
		names := slices.Index(options, "--")
		if names >= 0 && names < len(options)-1 || slices.Contains(options, "--force") || slices.Contains(options, "-f") {
			return nil
		}
		if cmd := command.GetCmd(); cmd != nil {
			cmd.Args = slices.Insert(slices.Clone(args), at+1, "--no-overwrite-ignore")
		}
	case "reset":
		if len(options) < 2 || options[0] != "--keep" {
			return nil
		}
		added, err := s.addedIn("", options[1])
		if err != nil {
			return nil
		}
		found, err := s.ignoredAmong("", added)
		if err != nil {
			return err
		}
		return overwritten(found, "reset")
	case "cherry-pick", "revert":
		return s.ignoredInPick(args[at], options)
	case "rebase":
		onto, root, interactive := "", false, false
		var revisions []string
		for i := 0; i < len(options); i++ {
			switch option := options[i]; option {
			case "--continue", "--skip", "--abort", "--quit", "--edit-todo", "--show-current-patch":
				return nil
			case "--root":
				root = true
			case "--interactive", "-i":
				interactive = true
			case "--onto":
				if i++; i < len(options) {
					onto = options[i]
				}
			default:
				if !strings.HasPrefix(option, "-") {
					revisions = append(revisions, option)
				}
			}
		}
		upstream, tip := "", "HEAD"
		if !root {
			if len(revisions) == 0 {
				return nil
			}
			upstream, revisions = revisions[0], revisions[1:]
		}
		if len(revisions) > 0 {
			tip = revisions[0]
		}
		if onto == "" {
			onto = upstream
			if !interactive && upstream != "" && tip == "HEAD" {
				if _, err := s.gitText("merge-base", "--is-ancestor", upstream, tip); err == nil {
					// Up to date: nothing is written, or only merges are undone.
					if merges, err := s.gitText("rev-list", "--merges", "--max-count=1", upstream+".."+tip); err == nil && strings.TrimSpace(merges) == "" {
						return nil
					}
				}
			}
		}
		return s.ignoredInRebase("", onto, upstream, tip)
	}
	return nil
}

// ignoredInPick is ignoredInTheWay for the commits that a cherry-pick or a
// revert with these arguments takes.
func (s *gitSession) ignoredInPick(action string, options []string) error {
	parent := "1"
	var commits []string
	for i := 0; i < len(options); i++ {
		switch option := options[i]; {
		case option == "--continue", option == "--skip", option == "--abort", option == "--quit":
			return nil
		case option == "-m":
			if i++; i < len(options) {
				parent = options[i]
			}
		case strings.HasPrefix(option, "-m"):
			parent = option[2:]
		case !strings.HasPrefix(option, "-"):
			commits = append(commits, option)
		}
	}
	// What a commit writes when it is taken, or taken back.
	written := "--diff-filter=d"
	if action == "revert" {
		written = "--diff-filter=a"
	}
	var names []string
	add := func(args ...string) {
		// What cannot be read fails in the action itself, which says why.
		found, _ := s.gitNames("", append(args, "--")...)
		names = append(names, found...)
	}
	if parent == "1" {
		for part := range slices.Chunk(commits, 400) {
			add(append([]string{"log", "--no-walk", "-m", "--first-parent", "--name-only", "--no-renames", "--no-ext-diff", written, "--format=", "-z"}, part...)...)
		}
	} else {
		for _, commit := range commits {
			add("diff", "--name-only", "--no-renames", "--no-ext-diff", written, "-z", commit+"^"+parent, commit)
		}
	}
	found, err := s.ignoredAmong("", names)
	if err != nil {
		return err
	}
	return overwritten(found, "merge")
}

// subcommandAt is where the subcommand of a Git command stands, or -1 for
// another command and for one in another worktree.
func subcommandAt(args []string) int {
	if len(args) == 0 || args[0] != "git" {
		return -1
	}
	for i := 1; i < len(args); i++ {
		switch {
		case args[i] == "-C":
			return -1
		case args[i] == "-c":
			i++
		case !strings.HasPrefix(args[i], "-"):
			return i
		}
	}
	return -1
}

// pathsInTheWay are the places among those of new files where something is
// already: the file itself, or one where the new file needs a folder.
func pathsInTheWay(root string, paths []string) []string {
	var taken []string
	seen := map[string]bool{}
	for _, path := range paths {
		for at := path; at != "." && at != ""; {
			info, err := os.Lstat(filepath.Join(root, filepath.FromSlash(at)))
			if err == nil && (at == path || !info.IsDir()) {
				if !seen[at] {
					seen[at], taken = true, append(taken, at)
				}
				break
			}
			if err == nil || !missingPath(err) {
				break
			}
			cut := strings.LastIndexByte(at, '/')
			if cut < 0 {
				break
			}
			at = at[:cut]
		}
	}
	return taken
}

// missingPath says that nothing is at a path, be it for want of its folder or
// because a file is where that would be.
func missingPath(err error) bool {
	return errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOTDIR)
}

// overlapping are the paths that are one of others, inside one or around one.
func overlapping(paths, others []string) []string {
	var both []string
	for _, path := range paths {
		for _, other := range others {
			if path == other || strings.HasPrefix(path, other+"/") || strings.HasPrefix(other, path+"/") {
				both = append(both, path)
				break
			}
		}
	}
	return both
}

// fastForwardTo moves the branch checked out ahead to ref.
func (s *gitSession) fastForwardTo(ref string) error {
	return s.cmd.New([]string{"git", "merge", "--ff-only", "--no-overwrite-ignore", ref}).Run()
}

// pullSettings are the settings under which a pull that could fast-forward does
// something else, or more.
const pullSettings = `^(pull\.(ff|twohead|octopus)|merge\.(ff|verifysignatures)|submodule\.recurse|branch\..*\.mergeoptions)$`

// pullAhead fetches the upstream branch and moves the branch checked out ahead
// to it, if that is all the pull has to do. If not, done is false, and git pull
// does the rest; it asks the remote again, but nothing ignored is in its way.
func (s *gitSession) pullAhead(remote, branch string, strategy PullStrategy, autostash bool) (done bool, err error) {
	if err := s.cmd.New([]string{"git", "fetch", remote, "refs/heads/" + branch}).PromptOnCredentialRequest(nil).Run(); err != nil {
		return false, err
	}
	const target = "FETCH_HEAD"
	if _, err := s.gitText("merge-base", "--is-ancestor", target, "HEAD"); err == nil {
		return true, nil
	}
	rebase := strategy == PullRebase
	if strategy == pullConfigured {
		rebase = s.pullRebases()
	}
	if _, err := s.gitText("merge-base", "--is-ancestor", "HEAD", target); err == nil && s.plainPull(rebase) {
		args := []string{"git", "merge", "--ff-only", "--no-overwrite-ignore"}
		if autostash {
			args = append(args, "--autostash")
		}
		return true, s.cmd.New(append(args, target)).AddEnvVars("GIT_REFLOG_ACTION=pull").Run()
	}
	return false, s.ignoredInTheWay("", target, rebase)
}

// pullRebases says that git pull rebases here unless told otherwise.
func (s *gitSession) pullRebases() bool {
	value := ""
	if name, err := s.gitText("symbolic-ref", "--quiet", "--short", "HEAD"); err == nil {
		value, _ = s.gitText("config", "--get", "branch."+name+".rebase")
	}
	if value == "" {
		value, _ = s.gitText("config", "--get", "pull.rebase")
	}
	switch strings.ToLower(value) {
	case "", "false", "no", "off", "0":
		return false
	}
	return true
}

// plainPull says that a pull which can fast-forward only does that. One that
// rebases first wants a clean tree, or stashes what is in it.
func (s *gitSession) plainPull(rebase bool) bool {
	if set, err := s.gitText("config", "--get-regexp", pullSettings); err == nil && set != "" {
		return false
	}
	if !rebase {
		return true
	}
	changed, err := s.gitText("status", "--porcelain", "--untracked-files=no")
	return err == nil && changed == ""
}
