package repository

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"strconv"

	"github.com/FleetingEcho/lazygitGo/internal/sshworkspace"
	"github.com/jesseduffield/lazygit/pkg/commands/git_commands"
)

//go:embed ssh_core_batch.py
var sshCoreBatchScript string

//go:embed ssh_file_stats.py
var sshFileStatsScript string

// Git paths and ref names can contain non-UTF-8 bytes. The helper base64
// encodes Git output, so filenames reach the usual NUL-delimited parsers intact.
type sshCoreBatch struct {
	Branch, Head, Upstream, Unmerged, Status, Numstat []byte
}

// readSSHCoreBatch combines the ordinary attached-HEAD snapshot reads on the
// server. An unavailable interpreter, unusual HEAD or failed Git read falls
// back to the existing readers and their detailed error handling.
func (s *gitSession) readSSHCoreBatch(ctx context.Context, includeStats bool) *sshCoreBatch {
	if s.sshClient == nil || ctx.Err() != nil || s.sshBatchUnavailable.Load() {
		return nil
	}
	status := withoutLFSFilters(s.statusFileArgs(git_commands.GetStatusFileOptions{Background: true}))
	request := [][]string{status, nil}
	if includeStats {
		request[1] = s.diffLineStatsArgs(false, "HEAD")
	}
	var data sshCoreBatch
	if !s.runSSHBatch(ctx, sshCoreBatchScript, request, &data, upstreamTrackFormat, strconv.Itoa(MaxLineStatsFiles)) ||
		len(data.Head) == 0 || len(data.Branch) == 0 || data.Status == nil || data.Unmerged == nil {
		return nil
	}
	return &data
}

// Both helpers run with the same worktree and filtered environment as Git.
// The input carries raw filenames as base64 bytes and never as shell words.
func (s *gitSession) runSSHBatch(ctx context.Context, script string, request, response any, options ...string) bool {
	command := s.cmd.New([]string{"git"})
	env, err := s.remote.environment(command)
	if err != nil {
		return false
	}
	args := append(env, "python3", "-I", "-c", script)
	args = append(args, options...)
	input, err := json.Marshal(request)
	if err != nil {
		return false
	}
	var stdout bytes.Buffer
	result, err := s.remote.client.RunStreaming(ctx, sshworkspace.ExecOptions{
		Dir: command.GetCmd().Dir, Stdin: bytes.NewReader(input), Stdout: &stdout,
	}, "env", args...)
	if err != nil {
		if ctx.Err() == nil && result.ExitCode == 127 {
			s.sshBatchUnavailable.Store(true)
		}
		return false
	}
	return ctx.Err() == nil && json.Unmarshal(stdout.Bytes(), response) == nil
}

type sshUntrackedCount struct {
	Stamp string
	Lines int
}

type sshUntrackedPath struct {
	Path   []byte
	Cached sshUntrackedCount
}

type sshFileStats struct {
	Total, Staged, Unstaged []byte
	Untracked               []*sshUntrackedCount
	counts                  map[string]sshUntrackedCount
}

// Compute all requested diffs and untracked counts on the host in one trip.
// A failed diff remains nil so the usual Go reader can handle unborn branches
// and missing filters. An unreadable untracked file has zero display lines.
func (s *gitSession) readSSHFileStats(ctx context.Context, files []File, total, sides bool) sshFileStats {
	var request struct {
		Total, Staged, Unstaged []string
		Untracked               []sshUntrackedPath
	}
	if total {
		request.Total = s.diffLineStatsArgs(false, "HEAD")
	}
	if sides {
		request.Staged = s.diffLineStatsArgs(true, "HEAD")
		request.Unstaged = s.diffLineStatsArgs(false, "")
	}
	s.untrackedMu.Lock()
	cached := s.sshUntrackedCache
	s.untrackedMu.Unlock()
	for _, file := range files {
		if !file.Tracked && !file.Staged {
			request.Untracked = append(request.Untracked, sshUntrackedPath{
				Path: []byte(file.Path), Cached: cached[file.Path],
			})
		}
	}
	if !total && !sides && len(request.Untracked) == 0 {
		return sshFileStats{}
	}
	var data sshFileStats
	if !s.runSSHBatch(ctx, sshFileStatsScript, request, &data, strconv.Itoa(maxUntrackedLineStatsBytes)) ||
		len(data.Untracked) != len(request.Untracked) {
		return sshFileStats{}
	}
	if len(request.Untracked) > 0 {
		data.counts = make(map[string]sshUntrackedCount, len(request.Untracked))
		for i, count := range data.Untracked {
			if count != nil {
				data.counts[string(request.Untracked[i].Path)] = *count
			}
		}
		// Every reuse is validated with fresh host metadata. Concurrent reads
		// may replace this immutable map in either order without stale hits.
		s.untrackedMu.Lock()
		s.sshUntrackedCache = data.counts
		s.untrackedMu.Unlock()
	}
	return data
}
