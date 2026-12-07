package repository

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/jesseduffield/lazygit/pkg/commands/git_commands"
	"github.com/jesseduffield/lazygit/pkg/commands/models"
)

type localStatus struct {
	files                                []*models.File
	branch, oid, upstream, ahead, behind string
	partialUntracked                     bool
}

func (s *gitSession) readLocalStatus(options git_commands.GetStatusFileOptions, includeBranch bool) (localStatus, string, error) {
	untracked := s.git.Config.GetShowUntrackedFiles()
	if untracked == "" || options.ForceShowUntracked {
		untracked = "all"
	}
	args := []string{"git", "status", "--porcelain=v2", "-z", "--untracked-files=" + untracked, s.statusRenameOption(options)}
	if includeBranch {
		args = append(args, "--branch", "--ahead-behind")
	}

	run := func(argv []string) (string, string, error) {
		cmd := s.cmd.New(argv).DontLog()
		if !options.Background {
			cmd.RemoveEnvVar(git_commands.OptionalLocksEnvVar)
		}
		return cmd.RunWithOutputs()
	}
	stdout, stderr, err := run(args)
	note := ""
	if retry, ok := s.filterRetryArgs(args, err, stderr); ok {
		stdout, stderr, err = run(retry)
		note = lfsUnavailableNote
	}
	if err != nil {
		return localStatus{}, "", fmt.Errorf("read working-tree status: %w: %s", err, strings.TrimSpace(stderr))
	}
	status, err := parseLocalStatus(stdout)
	if err != nil {
		return localStatus{}, "", err
	}
	if includeBranch && (status.branch == "" || status.oid == "") {
		return localStatus{}, "", fmt.Errorf("read working-tree status: missing HEAD information")
	}
	status.partialUntracked = untracked != "all"
	if len(status.files) == 0 {
		note = ""
	}
	s.setLocalConflictMarkerSizes(status.files)
	return status, note, nil
}

// Porcelain v2 terminates paths, including the source path of a rename or
// copy, with NUL. Spaces, tabs and newlines in either path are literal.
func parseLocalStatus(output string) (localStatus, error) {
	var result localStatus
	for len(output) > 0 {
		record, remaining, ok := strings.Cut(output, "\x00")
		if !ok || len(record) < 2 || record[1] != ' ' {
			return localStatus{}, fmt.Errorf("malformed porcelain v2 status record %q", record)
		}
		output = remaining
		if record[0] == '#' {
			key, value, _ := strings.Cut(record[2:], " ")
			switch key {
			case "branch.head":
				result.branch = value
			case "branch.oid":
				result.oid = value
			case "branch.upstream":
				result.upstream = value
			case "branch.ab":
				ahead, behind, _ := strings.Cut(value, " ")
				result.ahead = strings.TrimPrefix(ahead, "+")
				result.behind = strings.TrimPrefix(behind, "-")
			}
			continue
		}
		var xy, path, previous string
		switch record[0] {
		case '?', '!':
			xy, path = record[:1]+record[:1], record[2:]
		case '1', '2', 'u':
			fieldsCount := 9
			if record[0] == '2' {
				fieldsCount = 10
				previous, output, ok = strings.Cut(output, "\x00")
				if !ok || previous == "" {
					return localStatus{}, fmt.Errorf("porcelain v2 rename or copy has no previous path")
				}
			} else if record[0] == 'u' {
				fieldsCount = 11
			}
			fields := strings.SplitN(record, " ", fieldsCount)
			if len(fields) != fieldsCount || len(fields[1]) != 2 {
				return localStatus{}, fmt.Errorf("malformed porcelain v2 file record %q", record)
			}
			xy, path = strings.ReplaceAll(fields[1], ".", " "), fields[fieldsCount-1]
		default:
			return localStatus{}, fmt.Errorf("unknown porcelain v2 file record %q", record)
		}
		file := &models.File{Path: strings.TrimSuffix(path, "/"), PreviousPath: previous}
		models.SetStatusFields(file, xy)
		result.files = append(result.files, file)
	}
	return result, nil
}

func (s *gitSession) setLocalConflictMarkerSizes(files []*models.File) {
	var paths []string
	for _, file := range files {
		if file.HasInlineMergeConflicts {
			paths = append(paths, file.Path)
		}
	}
	if len(paths) == 0 {
		return
	}
	output, _, err := s.cmd.New([]string{"git", "check-attr", "-z", "--stdin", "conflict-marker-size"}).
		SetStdin(strings.Join(paths, "\x00")).DontLog().RunWithOutputs()
	if err != nil {
		return
	}
	sizes := make(map[string]int, len(paths))
	fields := strings.Split(output, "\x00")
	for i := 0; i+2 < len(fields); i += 3 {
		if size, err := strconv.Atoi(fields[i+2]); err == nil && size > 0 {
			sizes[fields[i]] = size
		}
	}
	for _, file := range files {
		file.ConflictMarkerSize = sizes[file.Path]
	}
}

func (s *gitSession) localHeadBranch(status localStatus) *Branch {
	if status.oid == "(initial)" {
		return nil
	}
	branch := &Branch{Name: status.branch, DisplayName: status.branch, Head: true, Ahead: "?", Behind: "?"}
	if status.upstream == "" {
		return branch
	}
	// The status header names a local tracking ref. Splitting it at a slash
	// would misidentify local upstreams, remote names containing slashes and
	// custom fetch refspecs. Ask Git for the configured pair without walking
	// either commit graph again.
	output, err := s.gitText("for-each-ref", "--format=%(upstream:remotename)%00%(upstream:remoteref)", "refs/heads/"+status.branch)
	remote, ref, ok := strings.Cut(output, "\x00")
	if err != nil || !ok {
		return nil
	}
	branch.UpstreamRemote, branch.UpstreamBranch = remote, strings.TrimPrefix(ref, "refs/heads/")
	if status.ahead == "" || status.behind == "" {
		branch.UpstreamGone = true
	} else {
		branch.Ahead, branch.Behind = status.ahead, status.behind
	}
	return branch
}
