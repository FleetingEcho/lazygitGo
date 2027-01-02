package repository

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// ChatReader is what the app's own AI chat may look at in a repository. Nothing
// in it changes anything, runs a program that the repository names, or leaves
// the files that Git knows or would add: what is ignored, such as a file of
// passwords, stays out.
type ChatReader interface {
	ChatStatus(ctx context.Context) (string, error)
	ChatDiff(ctx context.Context, ask ChatDiff) (string, error)
	ChatLog(ctx context.Context, ask ChatLog) (string, error)
	ChatCommit(ctx context.Context, ref string) (string, error)
	ChatBranches(ctx context.Context) (string, error)
	ChatFiles(ctx context.Context, folder string) ([]string, error)
	ChatFile(ctx context.Context, name, ref string) (string, error)
	ChatSearch(ctx context.Context, ask ChatSearch) (string, error)
	ChatBlame(ctx context.Context, ask ChatBlame) (string, error)
	ChatPickaxe(ctx context.Context, ask ChatPickaxe) (string, error)
}

// ChatDiff says which difference: all that is uncommitted, what is staged, what is
// not, or that of a commit or between two refs.
type ChatDiff struct {
	All        bool
	Staged     bool
	Commit     string
	Base, Head string
	File       string
	// Names lists the files with their counts instead.
	Names bool
}

type ChatLog struct {
	Ref, File, Author, Words, Since string
	Most                            int
}

type ChatSearch struct {
	Text, Folder string
	Regexp, Case bool
}

// ChatBlame asks for the commits of some lines, all where First and Last are 0.
type ChatBlame struct {
	File, Ref   string
	First, Last int
}

// ChatPickaxe asks for the commits that added or removed a text.
type ChatPickaxe struct {
	Text, File, Ref, Since string
	Regexp, Oldest         bool
	Most                   int
}

// ErrChatRef is for a name that is no commit.
var ErrChatRef = errors.New("there is no such commit, branch or tag")

// chatGit runs a Git command that only reads. The options keep it from starting
// programs of the repository's, asking a server or refreshing the index.
func (s *gitSession) chatGit(ctx context.Context, args ...string) (string, error) {
	command := append([]string{"git", "--no-optional-locks", "--literal-pathspecs", "-c", "core.quotePath=false", "-c", "core.fsmonitor=false"}, args...)
	output, stderr, err := s.runGitContext(ctx, command)
	if err != nil {
		if text := strings.TrimSpace(stderr); text != "" && ctx.Err() == nil && !strings.Contains(err.Error(), text) {
			return output, fmt.Errorf("%s: %w", text, err)
		}
		return output, err
	}
	return output, nil
}

var chatPlainDiff = []string{"--no-color", "--no-ext-diff", "--no-textconv", "--find-renames"}

// chatRef is the commit that a name stands for. No option gets through as one.
func (s *gitSession) chatRef(ctx context.Context, name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" || strings.ContainsAny(name, "\x00\n") {
		return "", ErrChatRef
	}
	hash, err := s.chatGit(ctx, "rev-parse", "--verify", "--quiet", "--end-of-options", name+"^{commit}")
	if hash = strings.TrimSpace(hash); err != nil || hash == "" {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		return "", fmt.Errorf("%w: %s", ErrChatRef, name)
	}
	return hash, nil
}

// chatPath checks a path of the repository, "" for all of it.
func chatPath(name string) (string, error) {
	name = strings.TrimSuffix(strings.TrimPrefix(strings.TrimSpace(name), "./"), "/")
	if name == "" || name == "." {
		return "", nil
	}
	return name, validateFileRecoveryPath(name)
}

func (s *gitSession) ChatStatus(ctx context.Context) (string, error) {
	return s.chatGit(ctx, "status", "--short", "--branch", "--untracked-files=normal", "--ignore-submodules=dirty")
}

func (s *gitSession) ChatDiff(ctx context.Context, ask ChatDiff) (string, error) {
	file, err := chatPath(ask.File)
	if err != nil {
		return "", err
	}
	if ask.All {
		return s.chatUncommitted(ctx, file, ask.Names)
	}
	args := append([]string{"diff"}, chatPlainDiff...)
	if ask.Names {
		args = append(args, "--stat=200", "--summary")
	}
	switch {
	case ask.Commit != "":
		hash, err := s.chatRef(ctx, ask.Commit)
		if err != nil {
			return "", err
		}
		args[0] = "show"
		args = append(args, "--format=", "--first-parent", "-m", hash)
	case ask.Base != "":
		base, err := s.chatRef(ctx, ask.Base)
		if err != nil {
			return "", err
		}
		head := ask.Head
		if head == "" {
			head = "HEAD"
		}
		if head, err = s.chatRef(ctx, head); err != nil {
			return "", err
		}
		args = append(args, base+"..."+head)
	case ask.Staged:
		args = append(args, "--cached")
	}
	args = append(args, "--")
	if file != "" {
		args = append(args, file)
	}
	return s.chatGit(ctx, args...)
}

const (
	// chatNewFiles is how many new files are shown, and chatNewFile and chatNewText
	// how many bytes of one and of all of them.
	chatNewFiles = 40
	chatNewFile  = 8_000
	chatNewText  = 20_000
)

// chatUncommitted is all that no commit has, in parts: a file may have changes in
// two of them, and Git's own diff leaves out new files. What is not shown is said.
func (s *gitSession) chatUncommitted(ctx context.Context, file string, names bool) (string, error) {
	var parts []string
	for _, part := range []struct {
		title  string
		staged bool
	}{{"Staged, for the next commit", true}, {"Changed, but not staged", false}} {
		text, err := s.ChatDiff(ctx, ChatDiff{Staged: part.staged, File: file, Names: names})
		if err != nil {
			return "", err
		}
		if strings.TrimSpace(text) != "" {
			parts = append(parts, "=== "+part.title+" ===\n"+strings.TrimRight(text, "\n"))
		}
	}
	args := []string{"ls-files", "-z", "--others", "--exclude-standard", "--"}
	if file != "" {
		args = append(args, file)
	}
	output, err := s.chatGit(ctx, args...)
	if err != nil {
		return "", err
	}
	if added := strings.FieldsFunc(output, func(r rune) bool { return r == 0 }); len(added) > 0 {
		// Their names come first, so that none is lost where the text is cut.
		list := "=== New files, not added to Git yet ===\n" + strings.Join(added[:min(len(added), 200)], "\n")
		if len(added) > 200 {
			list += fmt.Sprintf("\n(%d more)", len(added)-200)
		}
		parts = append([]string{list}, parts...)
		if !names {
			text, err := s.chatNewFiles(ctx, added)
			if err != nil {
				return "", err
			}
			parts = append(parts, text)
		}
	}
	return strings.Join(parts, "\n\n"), nil
}

func (s *gitSession) chatNewFiles(ctx context.Context, files []string) (string, error) {
	var text strings.Builder
	text.WriteString("=== What is in the new files ===")
	room := chatNewText
	for i, name := range files {
		if i == chatNewFiles || room <= 0 {
			fmt.Fprintf(&text, "\n(%d more new files are not shown here: read them one by one.)", len(files)-i)
			break
		}
		content, err := s.WorkingFile(ctx, name)
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		switch {
		case err != nil:
			fmt.Fprintf(&text, "\n--- %s\n(Not shown: %v)", name, err)
		case bytes.IndexByte(content[:min(len(content), 8000)], 0) >= 0:
			fmt.Fprintf(&text, "\n--- %s\n(Not shown: a binary file of %d bytes)", name, len(content))
		default:
			shown := strings.ToValidUTF8(string(content[:min(len(content), chatNewFile, room)]), "")
			fmt.Fprintf(&text, "\n--- %s\n%s", name, strings.TrimRight(shown, "\n"))
			if len(shown) < len(content) {
				fmt.Fprintf(&text, "\n(Cut here, at %d of %d bytes: read the file for the rest.)", len(shown), len(content))
			}
			room -= len(shown)
		}
	}
	return text.String(), nil
}

const chatLogFormat = "--format=%h %ad %an%d%n    %s"

func (s *gitSession) ChatLog(ctx context.Context, ask ChatLog) (string, error) {
	file, err := chatPath(ask.File)
	if err != nil {
		return "", err
	}
	args := []string{"log", "--no-color", "--no-show-signature", "--date=short", chatLogFormat, "-n", strconv.Itoa(min(max(ask.Most, 1), 200))}
	if ask.Author != "" {
		args = append(args, "--fixed-strings", "--regexp-ignore-case", "--author="+ask.Author)
	}
	if ask.Words != "" {
		args = append(args, "--fixed-strings", "--regexp-ignore-case", "--grep="+ask.Words)
	}
	if ask.Since != "" {
		args = append(args, "--since="+ask.Since)
	}
	ref := ask.Ref
	if ref == "" {
		ref = "HEAD"
	}
	hash, err := s.chatRef(ctx, ref)
	if err != nil {
		return "", err
	}
	if file == "" {
		return s.chatGit(ctx, append(args, hash, "--")...)
	}
	if kind, err := s.chatGit(ctx, "cat-file", "-t", hash+":"+file); err == nil && strings.TrimSpace(kind) == "tree" {
		return s.chatGit(ctx, append(args, hash, "--", file)...) // Git follows files only
	} else if ctx.Err() != nil {
		return "", ctx.Err()
	}
	names := []string{file}
	if ask.Author != "" || ask.Words != "" {
		// Git does not see a rename in a commit that these leave out.
		moves, err := s.chatGit(ctx, "log", "--no-color", "--no-show-signature", "--format=", "--follow", "--diff-filter=R", "--name-status", hash, "--", file)
		if err != nil {
			return "", err
		}
		for _, move := range chatMoves(moves) {
			names = append(names, move[0])
		}
		return s.chatGit(ctx, append(append(args, hash, "--"), names...)...)
	}
	output, err := s.chatGit(ctx, append(args, "--follow", "--name-status", hash, "--", file)...)
	if err != nil {
		return "", err
	}
	// Of the names only those matter that changed.
	var text strings.Builder
	for _, line := range strings.Split(output, "\n") {
		if moved := chatMoves(line); len(moved) > 0 {
			fmt.Fprintf(&text, "    renamed here from %s to %s\n", moved[0][0], moved[0][1])
		} else if line != "" && !chatNameStatus.MatchString(line) {
			text.WriteString(line + "\n")
		}
	}
	return text.String(), nil
}

var chatNameStatus = regexp.MustCompile(`^[A-Z]\d*\t`)

// chatMoves are the renames in what --name-status lists, each from and to.
func chatMoves(text string) (moves [][2]string) {
	for _, line := range strings.Split(text, "\n") {
		if parts := strings.Split(line, "\t"); len(parts) == 3 && strings.HasPrefix(parts[0], "R") {
			moves = append(moves, [2]string{parts[1], parts[2]})
		}
	}
	return moves
}

func (s *gitSession) ChatCommit(ctx context.Context, ref string) (string, error) {
	hash, err := s.chatRef(ctx, ref)
	if err != nil {
		return "", err
	}
	return s.chatGit(ctx, "show", "--no-color", "--no-ext-diff", "--no-textconv", "--no-show-signature", "--first-parent", "-m", "--date=iso",
		"--format=commit %H%nparents %P%nauthor %an, %ad%nrefs %D%n%n%B", "--stat=200", hash, "--")
}

// chatBranchesMost is how many branches are listed.
const chatBranchesMost = 200

func (s *gitSession) ChatBranches(ctx context.Context) (string, error) {
	output, err := s.chatGit(ctx, "for-each-ref", "--sort=-committerdate", "--count="+strconv.Itoa(chatBranchesMost+1),
		"--format=%(if)%(symref)%(then)%(else)%(refname)%09%(upstream)%09%(if)%(HEAD)%(then)* %(end)%(refname:short) %(objectname:short) %(committerdate:short) %(upstream:short) %(upstream:track) %(contents:subject)%(end)",
		"refs/heads", "refs/remotes")
	if err != nil {
		return "", err
	}
	listed, err := s.chatGit(ctx, "remote")
	if err != nil {
		return "", err
	}
	remotes := strings.Fields(listed)
	worktrees, err := s.chatWorktrees(ctx)
	merged := s.chatMerged(ctx)
	lines := []string{"(" + chatRemotesNote(remotes) + ")"}
	if err != nil {
		lines = append(lines, "(Which branches other worktrees have checked out could not be read: do not say that one can be deleted.)")
	}
	notes := len(lines)
	// All of them: the list may be cut before the one of the same name.
	refs, err := s.chatGit(ctx, "for-each-ref", "--format=%(refname)", "refs/remotes")
	if err != nil {
		return "", err
	}
	known := map[string]bool{}
	for _, ref := range strings.Fields(refs) {
		known[ref] = true
	}
	for _, line := range strings.Split(output, "\n") {
		parts := strings.SplitN(line, "\t", 3)
		if len(parts) < 3 {
			continue // What only points to another, as origin/HEAD does, is no branch.
		}
		ref, upstream, about := parts[0], parts[1], parts[2]
		if name, local := strings.CutPrefix(ref, "refs/heads/"); local {
			about += chatUpstreamNote(name, upstream, remotes, known)
			if path := worktrees[ref]; path != "" && !strings.HasPrefix(about, "* ") {
				about += " [checked out in the worktree " + path + ": Git does not delete it while it is]"
			}
		}
		if where := merged[ref]; where != "" {
			about += " [merged into " + where + "]"
		}
		if len(lines)-notes == chatBranchesMost {
			lines = append(lines, fmt.Sprintf("(Only the %d used last are listed: there are more.)", chatBranchesMost))
			break
		}
		lines = append(lines, about)
	}
	if len(lines) == notes {
		return "", nil
	}
	return strings.Join(lines, "\n"), nil
}

// chatRemotesNote says what the branches of a server that are listed are worth.
func chatRemotesNote(remotes []string) string {
	if len(remotes) == 0 {
		return "No remote is configured: there is nowhere to push to, and whether a branch was ever pushed cannot be told. A branch such as origin/main is only what was left of an earlier one."
	}
	return "Remotes: " + strings.Join(remotes, ", ") + ". Their branches are as last fetched, and may have changed since."
}

// chatUpstreamNote says of a local branch what its line leaves open about the server.
func chatUpstreamNote(name, upstream string, remotes []string, known map[string]bool) string {
	switch {
	case strings.HasPrefix(upstream, "refs/heads/"):
		return " [its upstream is a local branch: this says nothing of a server]"
	case upstream != "" || len(remotes) == 0:
		return ""
	}
	for _, remote := range remotes {
		if known["refs/remotes/"+remote+"/"+name] {
			return " [no upstream, but there is " + remote + "/" + name + "]"
		}
	}
	return " [no upstream, and no branch of this name on a remote as last fetched]"
}

// chatWorktrees are the folders in which branches are checked out, by their refs.
func (s *gitSession) chatWorktrees(ctx context.Context) (map[string]string, error) {
	output, err := s.chatGit(ctx, "worktree", "list", "--porcelain")
	if err != nil {
		return nil, err
	}
	folders, folder := map[string]string{}, ""
	for _, line := range strings.Split(output, "\n") {
		if path, found := strings.CutPrefix(line, "worktree "); found {
			folder = path
		} else if ref, found := strings.CutPrefix(line, "branch "); found {
			folders[ref] = folder
		}
	}
	return folders, nil
}

// chatMerged says for the branches whose commits the main branch all has which
// main branch that is: the one here and the one on the server may differ.
func (s *gitSession) chatMerged(ctx context.Context) map[string]string {
	main, names := "", []string{"main", "master"}
	if target, err := s.chatGit(ctx, "symbolic-ref", "--quiet", "refs/remotes/origin/HEAD"); err == nil {
		names = []string{strings.TrimPrefix(strings.TrimSpace(target), "refs/remotes/origin/")}
	}
	var bases []string
	for _, name := range names {
		for _, ref := range []string{"refs/heads/" + name, "refs/remotes/origin/" + name} {
			if _, err := s.chatGit(ctx, "rev-parse", "--verify", "--quiet", ref); err == nil {
				bases, main = append(bases, ref), name
			}
		}
		if main != "" {
			break
		}
	}
	in := map[string][]string{}
	for _, base := range bases {
		refs, err := s.chatGit(ctx, "for-each-ref", "--merged="+base, "--format=%(refname)", "refs/heads", "refs/remotes")
		if err != nil {
			continue
		}
		for _, ref := range strings.Fields(refs) {
			in[ref] = append(in[ref], base)
		}
	}
	merged := map[string]string{}
	for ref, found := range in {
		switch {
		case slices.Contains(bases, ref):
		case len(found) == len(bases):
			merged[ref] = main
		case strings.HasPrefix(found[0], "refs/heads/"):
			merged[ref] = "the local " + main + ", but not into origin/" + main
		default:
			merged[ref] = "origin/" + main + ", but not into the local " + main
		}
	}
	return merged
}

func (s *gitSession) ChatFiles(ctx context.Context, folder string) ([]string, error) {
	folder, err := chatPath(folder)
	if err != nil {
		return nil, err
	}
	args := []string{"ls-files", "-z", "--cached", "--others", "--exclude-standard", "--deduplicate", "--"}
	if folder != "" {
		args = append(args, folder)
	}
	output, err := s.chatGit(ctx, args...)
	if err != nil {
		return nil, err
	}
	return strings.FieldsFunc(output, func(r rune) bool { return r == 0 }), nil
}

// ChatFile is a file as it is now, or as it was in a commit.
func (s *gitSession) ChatFile(ctx context.Context, name, ref string) (string, error) {
	name, err := chatPath(name)
	if err != nil {
		return "", err
	}
	if name == "" {
		return "", errors.New("name a file")
	}
	if ref != "" {
		hash, err := s.chatRef(ctx, ref)
		if err != nil {
			return "", err
		}
		return s.chatGit(ctx, "cat-file", "blob", hash+":"+name)
	}
	known, err := s.ChatFiles(ctx, name)
	if err != nil {
		return "", err
	}
	if !slices.Contains(known, name) {
		return "", fmt.Errorf("%s is no file of this repository, or Git ignores it", name)
	}
	content, err := s.WorkingFile(ctx, name)
	return string(content), err
}

func (s *gitSession) ChatSearch(ctx context.Context, ask ChatSearch) (string, error) {
	folder, err := chatPath(ask.Folder)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(ask.Text) == "" || strings.ContainsRune(ask.Text, 0) {
		return "", errors.New("say what to look for")
	}
	if text, ok := strings.CutPrefix(ask.Text, "(?i)"); ok && ask.Regexp && text != "" {
		// Git does not know this, which most write out of habit.
		ask.Text, ask.Case = text, false
	}
	args := []string{"grep", "--no-color", "--line-number", "-I", "--untracked", "--exclude-standard", "--no-textconv", "--max-count=50"}
	if ask.Regexp {
		args = append(args, "--extended-regexp")
	} else {
		args = append(args, "--fixed-strings")
	}
	if !ask.Case {
		args = append(args, "--ignore-case")
	}
	args = append(args, "-e", ask.Text, "--")
	if folder != "" {
		args = append(args, folder)
	}
	output, err := s.chatGit(ctx, args...)
	if code, ok := commandExitCode(err); err != nil && ok && code == 1 && output == "" {
		return "", nil // Nothing was found.
	}
	return output, err
}

// ChatBlame tells the commit of each line. Lines of one commit that follow each
// other are told under it once.
func (s *gitSession) ChatBlame(ctx context.Context, ask ChatBlame) (string, error) {
	name, err := chatPath(ask.File)
	if err != nil {
		return "", err
	}
	if name == "" {
		return "", errors.New("name a file")
	}
	ref := ""
	if ask.Ref != "" {
		if ref, err = s.chatRef(ctx, ask.Ref); err != nil {
			return "", err
		}
	}
	if !s.blameSizeAllowed(ref, name) {
		return "", ErrBlameTooLarge
	}
	blame := func(options ...string) (string, error) {
		args := append([]string{"blame", "--line-porcelain", "--no-textconv"}, options...)
		if ask.First > 0 || ask.Last > 0 {
			lines := strconv.Itoa(max(ask.First, 1)) + ","
			if ask.Last > 0 {
				lines += strconv.Itoa(ask.Last)
			}
			args = append(args, "-L", lines)
		}
		if ref != "" {
			args = append(args, ref)
		}
		return s.chatGit(ctx, append(args, "--", name)...)
	}
	// As in the app, the commits that the repository lists as noise are looked
	// past.
	output, err := "", errNoIgnoreRevs
	if s.mayHaveIgnoreRevs() {
		output, err = blame("--ignore-revs-file=" + blameIgnoreRevsFile)
	}
	if err != nil && ctx.Err() == nil {
		output, err = blame()
	}
	if err != nil {
		return "", err
	}
	lines, err := parseBlamePorcelain(output)
	if err != nil {
		return "", err
	}
	var text strings.Builder
	for i, line := range lines {
		if i == 0 || lines[i-1].Hash != line.Hash {
			switch {
			case strings.Trim(line.Hash, "0") == "":
				text.WriteString("not committed yet\n")
			default:
				fmt.Fprintf(&text, "%s %s %s: %s", line.Hash[:min(len(line.Hash), 10)], line.Date, line.Author, line.Subject)
				if line.CommitPath != "" && line.CommitPath != name {
					fmt.Fprintf(&text, " (then in %s)", line.CommitPath)
				}
				text.WriteByte('\n')
			}
		}
		code := line.Text
		if len(code) > 300 {
			code = strings.ToValidUTF8(code[:300], "") + "…"
		}
		fmt.Fprintf(&text, "  %d\t%s\n", max(ask.First, 1)+i, code)
	}
	return text.String(), nil
}

// ChatPickaxe finds the commits that changed how often a text is there, with
// the files in which they did.
func (s *gitSession) ChatPickaxe(ctx context.Context, ask ChatPickaxe) (string, error) {
	file, err := chatPath(ask.File)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(ask.Text) == "" || strings.ContainsRune(ask.Text, 0) {
		return "", errors.New("say what to look for")
	}
	if ask.Ref == "" {
		ask.Ref = "HEAD"
	}
	hash, err := s.chatRef(ctx, ask.Ref)
	if err != nil {
		return "", err
	}
	const mark = "\x01"
	most := min(max(ask.Most, 1), 100)
	args := []string{"log", "--no-color", "--no-show-signature", "--no-ext-diff", "--no-textconv", "--date=short", "--name-only", "--format=%x01%h %ad %an%n    %s"}
	if ask.Regexp {
		args = append(args, "-G", ask.Text)
	} else {
		args = append(args, "-S", ask.Text)
	}
	if ask.Oldest {
		// Git would cut before it turns them around.
		args = append(args, "--reverse")
	} else {
		args = append(args, "-n", strconv.Itoa(most+1))
	}
	if ask.Since != "" {
		args = append(args, "--since="+ask.Since)
	}
	args = append(args, hash, "--")
	if file != "" {
		args = append(args, file)
	}
	output, err := s.chatGit(ctx, args...)
	if err != nil {
		return "", err
	}
	var text strings.Builder
	commits := strings.Split(output, mark)[1:]
	for _, commit := range commits[:min(len(commits), most)] {
		head, files, _ := strings.Cut(strings.TrimRight(commit, "\n"), "\n\n")
		text.WriteString(head + "\n")
		names := strings.Split(files, "\n")
		for _, name := range names[:min(len(names), 10)] {
			text.WriteString("    in " + name + "\n")
		}
		if len(names) > 10 {
			fmt.Fprintf(&text, "    and %d more files\n", len(names)-10)
		}
	}
	if len(commits) > most {
		text.WriteString("[There are more.]\n")
	}
	return text.String(), nil
}
