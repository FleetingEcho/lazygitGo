package agents

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// Git itself can note each of its commands in a folder, a file for each
// (trace2). The terminals of the app ask it to, and name themselves in the note,
// so what an agent ran is known however it ran it. Only what an agent ran is
// kept: the files are read and removed.

// GitTraceOwn names a terminal that has no other name.
const GitTraceOwn = "LAZYGITGO_GIT_TERMINAL"

// GitTraceVariables have Git note its commands in a folder, which has to be there.
// named are the variables that tell the terminal.
func GitTraceVariables(folder string, named ...string) []string {
	return []string{"GIT_TRACE2_EVENT=" + folder, "GIT_TRACE2_ENV_VARS=" + strings.Join(named, ","), "GIT_TRACE2_MAX_FILES=5000"}
}

// GitCommand is one that was run.
type GitCommand struct {
	// Arguments are those after "git".
	Arguments []string  `json:"arguments"`
	Folder    string    `json:"folder,omitempty"`
	At        time.Time `json:"at"`
	// Code is what it ended with, -1 where that is not known.
	Code int `json:"code"`
	// Terminal is the one it ran in.
	Terminal string `json:"-"`
	name     string
}

// maxTrace is far more than one command notes of what is read here.
const maxTrace = 1 << 20

// TakeGitCommands reads the commands that were noted, in their order, and removes
// the notes. One that is not over is left for the next time.
func TakeGitCommands(folder string) []GitCommand {
	entries, _ := os.ReadDir(folder)
	var commands []GitCommand
	for _, entry := range entries {
		file := filepath.Join(folder, entry.Name())
		info, err := entry.Info()
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		command, ended, own := readGitTrace(file)
		if !ended && time.Since(info.ModTime()) < 10*time.Minute {
			continue
		}
		if os.Remove(file) == nil && own && command.Terminal != "" {
			commands = append(commands, command)
		}
	}
	slices.SortStableFunc(commands, func(a, b GitCommand) int { return a.At.Compare(b.At) })
	return commands
}

// readGitTrace reads one note. own is false for what Git started by itself.
func readGitTrace(file string) (command GitCommand, ended, own bool) {
	f, err := os.Open(file)
	if err != nil {
		return command, false, false
	}
	defer f.Close()
	command.Code = -1
	lines := bufio.NewScanner(&limitedReader{f, maxTrace})
	lines.Buffer(nil, maxTrace)
	for lines.Scan() {
		var event struct {
			Event, SID, Worktree, Name, Param string
			Value                             json.RawMessage
			Time                              time.Time
			Argv                              []string
			Code                              int
		}
		if json.Unmarshal(lines.Bytes(), &event) != nil {
			continue
		}
		switch event.Event {
		case "start":
			own = !strings.Contains(event.SID, "/") && len(event.Argv) > 1
			command.At = event.Time.Local()
			if own {
				command.Arguments = event.Argv[1:]
			}
		case "def_repo":
			if command.Folder == "" {
				command.Folder = filepath.FromSlash(event.Worktree)
			}
		case "cmd_name":
			command.name = event.Name
		case "def_param":
			if event.Param == GitTraceOwn || event.Param == "LAZYGITGO_PANE_ID" {
				_ = json.Unmarshal(event.Value, &command.Terminal)
			}
		case "exit", "atexit":
			command.Code, ended = event.Code, true
		}
	}
	return command, ended, own
}

type limitedReader struct {
	file *os.File
	left int
}

func (r *limitedReader) Read(into []byte) (int, error) {
	n, err := r.file.Read(into[:min(len(into), max(r.left, 1))])
	if r.left -= n; r.left <= 0 && err == nil {
		err = os.ErrInvalid
	}
	return n, err
}

// gitReads are commands that change nothing, and those of which the words decide.
var gitReads = []string{"status", "diff", "log", "show", "rev-parse", "rev-list", "ls-files", "ls-tree", "ls-remote", "cat-file", "blame", "annotate",
	"grep", "describe", "shortlog", "for-each-ref", "show-ref", "merge-base", "diff-tree", "diff-index", "diff-files", "name-rev", "check-ignore",
	"check-attr", "check-ref-format", "var", "version", "help", "count-objects", "fsck", "whatchanged", "cherry", "range-diff", "show-branch",
	"verify-commit", "verify-tag", "get-tar-commit-id", "merge-tree", "hash-object", "archive", "credential", "column", "interpret-trailers",
	"stripspace", "fmt-merge-msg", "difftool", "request-pull", "format-patch", "bugreport", "diagnose", "web--browse", "show-index"}

// Repository is the one that the command names itself (--git-dir), if it does.
func (c GitCommand) Repository() string {
	for i, word := range c.Arguments {
		if value, ok := strings.CutPrefix(word, "--git-dir="); ok {
			return filepath.FromSlash(value)
		}
		if word == "--git-dir" && i+1 < len(c.Arguments) {
			return filepath.FromSlash(c.Arguments[i+1])
		}
		if !strings.HasPrefix(word, "-") && (i == 0 || c.Arguments[i-1] != "-c" && c.Arguments[i-1] != "-C") {
			break
		}
	}
	return ""
}

// Name is the command's own, such as "commit", without the options before it.
func (c GitCommand) Name() string {
	name, _ := c.split()
	return name
}

func (c GitCommand) split() (string, []string) {
	for i := 0; i < len(c.Arguments); i++ {
		switch word := c.Arguments[i]; {
		case word == "-C" || word == "-c" || word == "--git-dir" || word == "--work-tree" || word == "--namespace" || word == "--config-env" || word == "--exec-path":
			i++
		case word == "--version" || word == "--help" || word == "-v" || word == "-h":
			return strings.TrimLeft(word, "-"), nil
		case !strings.HasPrefix(word, "-"):
			return word, c.Arguments[i+1:]
		}
	}
	return "", nil
}

// Reads says that the command changes nothing in the repository.
func (c GitCommand) Reads() bool {
	name, rest := c.split()
	first := ""
	if len(rest) > 0 {
		first = rest[0]
	}
	has := func(words ...string) bool {
		return slices.ContainsFunc(rest, func(word string) bool {
			word, _, _ = strings.Cut(word, "=")
			return slices.Contains(words, word)
		})
	}
	plain := !slices.ContainsFunc(rest, func(word string) bool { return !strings.HasPrefix(word, "-") })
	switch name {
	case "", "v", "h":
		return true
	case "branch":
		return has("--list", "-l", "--show-current", "--contains", "--no-contains", "--merged", "--no-merged", "--points-at") ||
			plain && !has("-d", "-D", "-m", "-M", "-c", "-C", "--delete", "--move", "--copy", "--unset-upstream", "--edit-description", "-u", "--set-upstream-to")
	case "init":
		// There is a repository already. OpenCode runs it for its snapshots.
		return len(rest) == 0
	case "tag":
		return len(rest) == 0 || has("-l", "--list", "-n", "--contains", "--points-at", "--merged", "-v", "--verify")
	case "stash":
		return first == "list" || first == "show"
	case "remote":
		return len(rest) == 0 || slices.Contains([]string{"-v", "--verbose", "show", "get-url"}, first)
	case "worktree", "bundle", "notes":
		return slices.Contains([]string{"list", "show", "verify", "list-heads"}, first) || name == "notes" && first == ""
	case "submodule":
		return first == "" || first == "status" || first == "summary"
	case "reflog":
		return first != "expire" && first != "delete" && first != "drop"
	case "bisect":
		return first == "log" || first == "view" || first == "visualize"
	case "config":
		return first == "get" || first == "list" || has("--get", "--get-all", "--get-regexp", "--get-urlmatch", "--list", "-l") ||
			len(rest) == 1 && !strings.HasPrefix(first, "-") && first != "edit"
	case "symbolic-ref":
		return len(slices.DeleteFunc(slices.Clone(rest), func(word string) bool { return strings.HasPrefix(word, "-") })) < 2 && !has("-d", "--delete")
	case "apply":
		return has("--check", "--stat", "--numstat", "--summary") && !has("--apply")
	case "add", "push", "fetch", "rm", "clean":
		return has("--dry-run") || name != "fetch" && has("-n")
	}
	return slices.Contains(gitReads, name)
}
