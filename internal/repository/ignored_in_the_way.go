package repository

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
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
	return s.refuseUntracked(dir, append(names, written...), "checkout")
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
	wanted := names
	if s.remote == nil {
		root := dir
		if root == "" {
			root = s.git.RepoPaths.WorktreePath()
		} else if !filepath.IsAbs(root) {
			root = filepath.Join(s.git.RepoPaths.WorktreePath(), root)
		}
		names = pathsInTheWay(root, names)
	} else {
		names = withFolders(names)
	}
	if len(names) == 0 {
		return nil, nil
	}
	// Where file names differ in case only, they are one file.
	args, prefix := []string{"--literal-pathspecs"}, ""
	if folds, _ := s.gitNames(dir, "config", "--null", "--type=bool", "--get", "core.ignorecase"); slices.Equal(folds, []string{"true"}) {
		args, prefix = nil, ":(icase,literal)"
	}
	args = append(append(args, "ls-files", "--others", "--full-name", "-z"), options...)
	var found []string
	for len(names) > 0 {
		// A command line holds only so much.
		command, count, size := append(slices.Clone(args), "--"), 0, 0
		for count < len(names) && size < 24<<10 {
			command = append(command, prefix+names[count])
			size += len(prefix) + len(names[count]) + 1
			count++
		}
		here, err := s.gitNames(dir, command...)
		if err != nil {
			return nil, err
		}
		found, names = append(found, here...), names[count:]
	}
	slices.Sort(found)
	return overlapping(slices.Compact(found), wanted), nil
}

// withFolders adds the folders that the paths need, where a file may be now.
func withFolders(paths []string) []string {
	seen := make(map[string]bool, len(paths))
	var all []string
	for _, path := range paths {
		for !seen[path] {
			seen[path], all = true, append(all, path)
			cut := strings.LastIndexByte(path, '/')
			if cut < 0 {
				break
			}
			path = path[:cut]
		}
	}
	return all
}

// keepIgnored stands before every Git command the session runs. It has a
// checkout refuse to write over an ignored file, and refuses in its place what
// Git has no such option for. A hard reset and a forced checkout are asked for to
// throw work away, and see to a recovery point themselves.
func (s *gitSession) keepIgnored(command *oscommands.CmdObj) error {
	args := command.Args()
	at, dir := subcommandAt(args)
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
		if len(options) > 0 && options[0] == "--merge" {
			return s.ignoredInReturn(dir, "HEAD")
		}
		if len(options) < 2 || options[0] != "--keep" {
			return nil
		}
		added, err := s.addedIn(dir, options[1])
		if err != nil {
			return nil
		}
		return s.refuseIgnored(dir, added, "reset")
	case "merge":
		if slices.Contains(options, "--abort") {
			return s.ignoredInReturn(dir, "HEAD")
		}
	case "stash":
		if len(options) > 0 && (options[0] == "pop" || options[0] == "apply") {
			return s.ignoredInStash(dir, options[1:])
		}
	case "bisect":
		return s.ignoredInBisect(dir, options)
	case "submodule":
		if len(options) > 0 && options[0] == "update" {
			return s.ignoredInSubmodules(dir, options[1:])
		}
	case "cherry-pick", "revert", "am":
		if done, err := s.ignoredInStep(dir, options); done {
			return err
		}
		if args[at] != "am" {
			return s.ignoredInPick(dir, args[at], options)
		}
	case "rebase":
		if done, err := s.ignoredInStep(dir, options); done {
			return err
		}
		return s.ignoredInRebaseCommand(dir, options)
	}
	return nil
}

func (s *gitSession) refuseIgnored(dir string, names []string, by string) error {
	found, err := s.ignoredAmong(dir, names)
	if err != nil {
		return err
	}
	return overwritten(found, by)
}

// ignoredInReturn is for going back to a commit while the index holds something
// else, as an abort does: what the commit has and the index has not is written.
func (s *gitSession) ignoredInReturn(dir, target string) error {
	names, err := s.missingFromIndex(dir, target)
	if err != nil {
		return nil
	}
	return s.refuseIgnored(dir, names, "reset")
}

func (s *gitSession) missingFromIndex(dir, target string) ([]string, error) {
	return s.gitNames(dir, "diff", "--cached", "--name-only", "--no-renames", "--no-ext-diff", "--diff-filter=D", "-z", target, "--")
}

// ignoredInStash is for a stash put back over an ignored file: one the stash
// holds as new, or changed where the branch no longer has it. Git itself stops
// before those that were untracked when they were stashed.
func (s *gitSession) ignoredInStash(dir string, options []string) error {
	stash := "refs/stash"
	for _, option := range options {
		if !strings.HasPrefix(option, "-") {
			stash = option
		}
	}
	names, err := s.gitNames(dir, "diff", "--name-only", "--no-renames", "--no-ext-diff", "--diff-filter=d", "-z", stash+"^1", stash, "--")
	if err != nil {
		return nil
	}
	return s.refuseIgnored(dir, names, "merge")
}

// ignoredInBisect is for every commit a bisect may check out: a file that one of
// them has and the others have not is changed by some commit between them.
func (s *gitSession) ignoredInBisect(dir string, options []string) error {
	if len(options) == 0 || dir != "" {
		return nil
	}
	var revisions []string
	for _, option := range options[1:] {
		if option == "--" {
			break
		}
		if !strings.HasPrefix(option, "-") {
			revisions = append(revisions, option)
		}
	}
	var bad, good []string
	switch options[0] {
	case "reset":
		start, err := s.optionalOperationMetadataFile("BISECT_START")
		if start = strings.TrimSpace(start); err != nil || start == "" {
			return nil
		}
		return s.ignoredInReturn(dir, start)
	case "start":
		if len(revisions) > 0 {
			bad, good = revisions[:1], revisions[1:]
		}
	case "good", "bad", "skip":
		if text, err := s.gitText("for-each-ref", "--format=%(refname)", "refs/bisect/"); err == nil {
			for _, name := range strings.Fields(text) {
				if name == "refs/bisect/bad" || name == "refs/bisect/new" {
					bad = append(bad, name)
				} else if strings.HasPrefix(name, "refs/bisect/good-") || strings.HasPrefix(name, "refs/bisect/old-") {
					good = append(good, name)
				}
			}
		}
		if len(revisions) == 0 {
			revisions = []string{"HEAD"}
		}
		if options[0] == "bad" {
			bad = append(bad, revisions...)
		} else if options[0] == "good" {
			good = append(good, revisions...)
		}
	}
	if len(bad) == 0 || len(good) == 0 {
		return nil // nothing is checked out until both are known
	}
	args := append([]string{"log", "--name-only", "--no-renames", "--no-ext-diff", "--format=", "-z"}, bad...)
	names, err := s.gitNames(dir, append(append(append(args, "--not"), good...), "--")...)
	if err != nil {
		return nil
	}
	for _, revision := range slices.Concat(bad, good) {
		added, _ := s.addedIn(dir, revision)
		names = append(names, added...)
	}
	return s.refuseUntracked(dir, names, "checkout")
}

// refuseUntracked is refuseIgnored for what takes several steps. The first may
// bring a .gitignore by which an untracked file is ignored for the next.
func (s *gitSession) refuseUntracked(dir string, names []string, by string) error {
	found, err := s.untrackedAmong(dir, names)
	if err != nil {
		return err
	}
	return overwritten(found, by)
}

// ignoredInStep is for going on with, or giving up, a rebase, cherry-pick,
// revert or series of patches that stopped. done is false for a new one.
func (s *gitSession) ignoredInStep(dir string, options []string) (done bool, err error) {
	step := ""
	for _, option := range options {
		switch option {
		case "--continue", "--skip", "--abort", "--resolved":
			step = option
		case "--quit", "--edit-todo", "--show-current-patch":
			return true, nil
		}
	}
	if step == "" {
		return false, nil
	}
	if dir != "" {
		return true, nil
	}
	read := func(name ...string) string {
		text, _ := s.optionalOperationMetadataFile(name...)
		return strings.TrimSpace(text)
	}
	if step == "--abort" {
		target := "HEAD"
		for _, name := range [][]string{{"rebase-merge", "orig-head"}, {"rebase-apply", "orig-head"}, {"sequencer", "head"}} {
			if hash := read(name...); hash != "" {
				target = hash
				break
			}
		}
		if target == "HEAD" && read("rebase-apply", "next") != "" {
			target = "ORIG_HEAD"
		}
		return true, s.ignoredInReturn(dir, target)
	}
	if step == "--skip" {
		if err := s.ignoredInReturn(dir, "HEAD"); err != nil {
			return true, err
		}
	}
	names, picks := []string(nil), map[string][]string{}
	for _, name := range [][]string{{"rebase-merge", "git-rebase-todo"}, {"sequencer", "todo"}} {
		for i, line := range strings.Split(read(name...), "\n") {
			if i == 0 && name[0] == "sequencer" && step == "--skip" {
				continue // the one it stopped at
			}
			fields := strings.Fields(line)
			if len(fields) < 2 || strings.HasPrefix(fields[0], "#") {
				continue
			}
			switch fields[0] {
			case "reset", "t":
				added, _ := s.addedIn(dir, "refs/rewritten/"+fields[1])
				names = append(names, added...)
			case "exec", "x", "label", "l", "update-ref", "u", "break", "b", "noop", "drop", "d":
			default:
				action := "cherry-pick"
				if fields[0] == "revert" {
					action = "revert"
				}
				for _, field := range fields[1:min(len(fields), 3)] {
					if isHash(field) {
						picks[action] = append(picks[action], field)
						break
					}
				}
			}
		}
	}
	for action, commits := range picks {
		names = append(names, s.pickedNames(dir, action, "1", commits)...)
	}
	next, _ := strconv.Atoi(read("rebase-apply", "next"))
	last, _ := strconv.Atoi(read("rebase-apply", "last"))
	// The one it stopped at is done with.
	for next++; next > 1 && next <= last; next++ {
		patch, _ := s.optionalOperationMetadataFile("rebase-apply", fmt.Sprintf("%04d", next))
		names = append(names, s.patchedNames(patch)...)
	}
	return true, s.refuseUntracked(dir, names, "merge")
}

func isHash(text string) bool {
	return len(text) >= 4 && strings.Trim(text, "0123456789abcdef") == ""
}

// patchedNames are the files that a patch, or a series of them, is about.
func (s *gitSession) patchedNames(patch string) []string {
	if strings.TrimSpace(patch) == "" {
		return nil
	}
	output, _, err := s.cmd.New([]string{"git", "apply", "--numstat", "-z"}).SetStdin(patch).DontLog().RunWithOutputs()
	if err != nil {
		return nil // the action itself says what is wrong with it
	}
	var names []string
	for line := range strings.SplitSeq(output, "\x00") {
		if fields := strings.SplitN(line, "\t", 3); len(fields) == 3 && fields[2] != "" {
			names = append(names, fields[2])
		}
	}
	return names
}

func (s *gitSession) ignoredInRebaseCommand(dir string, options []string) error {
	onto, root, interactive := "", false, false
	var revisions []string
	for i := 0; i < len(options); i++ {
		switch option := options[i]; option {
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
			if _, err := s.gitNames(dir, "merge-base", "--is-ancestor", upstream, tip); err == nil {
				// Up to date: nothing is written, unless merges are undone.
				if merges, err := s.gitNames(dir, "rev-list", "--merges", "--max-count=1", upstream+".."+tip); err == nil && len(merges) == 0 {
					return nil
				}
			}
		}
	}
	return s.ignoredInRebase(dir, onto, upstream, tip)
}

// ignoredInPick is ignoredInTheWay for the commits that a cherry-pick or a
// revert with these arguments takes.
func (s *gitSession) ignoredInPick(dir, action string, options []string) error {
	parent := "1"
	var commits []string
	for i := 0; i < len(options); i++ {
		switch option := options[i]; {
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
	return s.refuseUntracked(dir, s.pickedNames(dir, action, parent, commits), "merge")
}

// pickedNames are the files that taking the commits, or taking them back,
// writes. A merge is compared with the parent chosen.
func (s *gitSession) pickedNames(dir, action, parent string, commits []string) []string {
	written := "--diff-filter=d"
	if action == "revert" {
		written = "--diff-filter=a"
	}
	var names []string
	add := func(args ...string) {
		// What cannot be read fails in the action itself, which says why.
		found, _ := s.gitNames(dir, append(args, "--")...)
		names = append(names, found...)
	}
	if parent == "1" {
		for part := range slices.Chunk(commits, 400) {
			add(append([]string{"log", "--no-walk", "-m", "--first-parent", "--name-only", "--no-renames", "--no-ext-diff", written, "--format=", "-z"}, part...)...)
		}
		return names
	}
	for _, commit := range commits {
		add("diff", "--name-only", "--no-renames", "--no-ext-diff", written, "-z", commit+"^"+parent, commit)
	}
	return names
}

// subcommandAt is where the subcommand of a Git command stands, or -1 for
// another command, and the other working tree that -C names, if any.
func subcommandAt(args []string) (at int, dir string) {
	if len(args) == 0 || args[0] != "git" {
		return -1, ""
	}
	for i := 1; i < len(args); i++ {
		switch {
		case args[i] == "-C":
			if i++; i < len(args) {
				dir = args[i]
			}
		case args[i] == "-c":
			i++
		case !strings.HasPrefix(args[i], "-"):
			return i, dir
		}
	}
	return -1, ""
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

// overlapping are the paths that are one of others, inside one or around one,
// whatever their case.
func overlapping(paths, others []string) []string {
	if len(paths) == 0 {
		return nil
	}
	exact, around := make(map[string]bool, len(others)), make(map[string]bool)
	for _, other := range others {
		other = strings.ToLower(other)
		exact[other] = true
		for at := strings.LastIndexByte(other, '/'); at > 0 && !around[other[:at]]; at = strings.LastIndexByte(other[:at], '/') {
			around[other[:at]] = true
		}
	}
	var both []string
	for _, path := range paths {
		name := strings.ToLower(strings.TrimSuffix(path, "/"))
		hit := exact[name] || around[name]
		for at := strings.LastIndexByte(name, '/'); !hit && at > 0; at = strings.LastIndexByte(name[:at], '/') {
			hit = exact[name[:at]]
		}
		if hit {
			both = append(both, path)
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
