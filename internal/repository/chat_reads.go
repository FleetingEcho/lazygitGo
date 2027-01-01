package repository

import (
	"context"
	"errors"
	"fmt"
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
}

// ChatDiff says which difference: what is staged, what is not, or that of a
// commit or between two refs.
type ChatDiff struct {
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
	args = append(args, hash, "--")
	if file != "" {
		args = append(args, file)
	}
	return s.chatGit(ctx, args...)
}

func (s *gitSession) ChatCommit(ctx context.Context, ref string) (string, error) {
	hash, err := s.chatRef(ctx, ref)
	if err != nil {
		return "", err
	}
	return s.chatGit(ctx, "show", "--no-color", "--no-ext-diff", "--no-textconv", "--no-show-signature", "--first-parent", "-m", "--date=iso",
		"--format=commit %H%nparents %P%nauthor %an, %ad%nrefs %D%n%n%B", "--stat=200", hash, "--")
}

func (s *gitSession) ChatBranches(ctx context.Context) (string, error) {
	output, err := s.chatGit(ctx, "for-each-ref", "--sort=-committerdate", "--count=200",
		"--format=%(if)%(symref)%(then)%(else)%(if)%(HEAD)%(then)* %(end)%(refname:short) %(objectname:short) %(committerdate:short) %(upstream:short) %(upstream:track) %(contents:subject)%(end)",
		"refs/heads", "refs/remotes")
	// What only points to another, as origin/HEAD does, is no branch.
	lines := slices.DeleteFunc(strings.Split(output, "\n"), func(line string) bool { return line == "" })
	return strings.Join(lines, "\n"), err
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
