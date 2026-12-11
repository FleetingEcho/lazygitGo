package repository

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// A view token pins reads of mutable jj names to the operation that supplied
// the snapshot. Explicit commit IDs already identify immutable versions.
type repositoryViewKey struct{}

func (s Snapshot) ReadContext(ctx context.Context) context.Context {
	if s.jjOperation == "" {
		return ctx
	}
	return context.WithValue(ctx, repositoryViewKey{}, s.jjOperation)
}

func (s *gitSession) jjRead(ctx context.Context, args ...string) (string, error) {
	operation, _ := ctx.Value(repositoryViewKey{}).(string)
	if operation == "" {
		operation = "@"
	}
	return s.jjOutput(ctx, append([]string{"--at-operation=" + operation, "--ignore-working-copy"}, args...)...)
}

func (s *gitSession) jjSearchCommits(ctx context.Context, filter CommitFilter) ([]Commit, error) {
	if filter.Limit <= 0 {
		return nil, fmt.Errorf("search commits: no limit chosen")
	}
	since, until, err := commitFilterBounds(filter)
	if err != nil {
		return nil, err
	}
	query := strings.TrimSpace(filter.Query)
	if filter.OnlyCommit && query != "" {
		revset := jjIDRevset(query)
		if revset == "" {
			return nil, nil
		}
		entries, err := s.jjLog(ctx, revset, 2)
		if err != nil || len(entries) != 1 {
			return nil, err
		}
		return []Commit{entries[0].commit()}, nil
	}

	scope := "visible()"
	if branch := strings.TrimSpace(filter.Branch); branch != "" {
		scope = jjBranchRevset(branch)
	} else if !filter.Topological {
		value, err := s.jjRead(ctx, "config", "get", "revsets.log")
		if err != nil {
			return nil, err
		}
		scope = strings.TrimSpace(value)
	}
	parts := []string{"(" + scope + ")", "visible()", "~root()"}
	if author := strings.TrimSpace(filter.Author); author != "" {
		pattern := "substring-i:" + jjQuote(author)
		parts = append(parts, "(author_name("+pattern+") | author_email("+pattern+"))")
	}
	if path := strings.Trim(strings.TrimSpace(filter.Path), "/"); path != "" {
		pattern := "root:" + jjQuote(path) + " | glob:" + jjQuote("**/"+path) + " | glob:" + jjQuote("**/"+path+"/**")
		parts = append(parts, "files("+pattern+")")
	}
	if !since.IsZero() {
		parts = append(parts, "committer_date(after:"+jjQuote(since.UTC().Format(time.RFC3339))+")")
	}
	if !until.IsZero() {
		// The upper bound used by Git is inclusive to the second.
		parts = append(parts, "committer_date(before:"+jjQuote(until.Add(time.Second).UTC().Format(time.RFC3339))+")")
	}
	if query == "" {
		entries, err := s.jjLog(ctx, strings.Join(parts, " & "), filter.Limit)
		return jjEntryCommits(entries), err
	}
	// A short ID can be ambiguous and can also occur as ordinary prose.
	// Resolve it independently so an ambiguous prefix cannot fail text search.
	var pinned []Commit
	if id := jjIDRevset(query); len(query) >= 4 && id != "" && strings.TrimSpace(filter.Path) == "" {
		entries, err := s.jjLog(ctx, strings.Join(append(parts, id), " & "), 2)
		if err == nil && len(entries) == 1 {
			pinned = jjEntryCommits(entries)
		}
	}
	parts = append(parts, "description(substring-i:"+jjQuote(query)+")")
	entries, err := s.jjLog(ctx, strings.Join(parts, " & "), filter.Limit)
	if err != nil {
		return nil, err
	}
	return pinCommitsFirst(pinned, jjEntryCommits(entries), filter.Limit), nil
}

func jjBranchRevset(branch string) string {
	if branch == "@" || branch == "HEAD" {
		return "::@"
	}
	if remote, ok := strings.CutPrefix(branch, "refs/remotes/"); ok {
		name, bookmark, _ := strings.Cut(remote, "/")
		return "::remote_bookmarks(exact:" + jjQuote(bookmark) + ", remote=exact:" + jjQuote(name) + ")"
	}
	if tag, ok := strings.CutPrefix(branch, "refs/tags/"); ok {
		return "::tags(exact:" + jjQuote(tag) + ")"
	}
	if local, ok := strings.CutPrefix(branch, "refs/heads/"); ok {
		return "::bookmarks(exact:" + jjQuote(local) + ")"
	}
	local := "bookmarks(exact:" + jjQuote(branch) + ")"
	if remote, bookmark, ok := strings.Cut(branch, "/"); ok {
		return "::coalesce(" + local + ", remote_bookmarks(exact:" + jjQuote(bookmark) + ", remote=exact:" + jjQuote(remote) + "))"
	}
	return "::" + local
}

func jjIDRevset(id string) string {
	if id == "" {
		return ""
	}
	if strings.Trim(id, "0123456789abcdefABCDEF") == "" {
		return "commit_id(" + jjQuote(strings.ToLower(id)) + ")"
	}
	if strings.Trim(strings.ToLower(id), "zyxwvutsrqponmlk") == "" {
		return "change_id(" + jjQuote(strings.ToLower(id)) + ")"
	}
	return ""
}

func jjQuote(value string) string {
	return "\"" + jjStringEscapes.Replace(value) + "\""
}

var jjStringEscapes = strings.NewReplacer("\\", "\\\\", "\"", "\\\"", "\n", "\\n", "\r", "\\r", "\t", "\\t")

func (s *gitSession) jjFileDiff(ctx context.Context, revision string, paths []string, options DiffOptions, kind string) (Diff, error) {
	if options.ContextLines < 0 {
		return Diff{}, fmt.Errorf("diff context cannot be negative")
	}
	args := []string{"diff", "--git", "--context", strconv.Itoa(options.ContextLines), "-r", revision}
	if options.IgnoreWhitespace {
		args = append(args, "--ignore-all-space")
	}
	args = append(args, "--")
	for _, path := range paths {
		args = append(args, "root-file:"+jjQuote(path))
	}
	patch, err := s.jjRead(ctx, args...)
	return Diff{Patch: patch, Kind: kind}, err
}

const jjDiffFilesTemplate = `self.diff().files().map(|file|
	"{\"path\":" ++ json(file.path()) ++ ",\"previous\":" ++ json(file.source().path()) ++
	",\"status\":" ++ json(file.status_char()) ++ ",\"conflict\":" ++ json(file.target().conflict()) ++ "}\n"
).join("")`

const jjConflictedFilesTemplate = `self.conflicted_files().map(|file|
	"{\"path\":" ++ json(file.path()) ++ ",\"status\":\"M\",\"conflict\":true}\n"
).join("")`

const jjDiffStatsTemplate = `self.diff().stat().files().map(|file|
	"{\"path\":" ++ json(file.path()) ++ ",\"added\":" ++ json(file.lines_added()) ++
	",\"removed\":" ++ json(file.lines_removed()) ++ "}\n"
).join("")`

type jjFileEntry struct {
	Path, Previous, Status string
	Conflict               bool
	Added, Removed         int
}

func (s *gitSession) jjFiles(ctx context.Context, revision, template string) ([]jjFileEntry, error) {
	output, err := s.jjRead(ctx, "log", "--no-graph", "-r", revision, "-T", template)
	if err != nil {
		return nil, err
	}
	return parseJSONLines[jjFileEntry](output)
}

func (s *gitSession) jjCoreSnapshot(ctx context.Context, deferFileStats bool) (Snapshot, error) {
	if err := s.jjSnapshot(ctx); err != nil {
		return Snapshot{}, fmt.Errorf("record the jj working copy: %w", err)
	}
	operation, err := s.jjOperationID(ctx)
	if err != nil {
		return Snapshot{}, err
	}
	snapshot := Snapshot{Root: s.git.RepoPaths.WorktreePath(), Head: "@", jjOperation: operation}
	ctx = snapshot.ReadContext(ctx)
	snapshot.Branch, snapshot.HeadHash, err = s.jjHeadLabel(ctx)
	if err != nil {
		return Snapshot{}, fmt.Errorf("read the jj working copy: %w", err)
	}
	entries, err := s.jjFiles(ctx, "@", jjDiffFilesTemplate+" ++ "+jjConflictedFilesTemplate)
	if err != nil {
		return Snapshot{}, fmt.Errorf("list jj working-copy files: %w", err)
	}
	seen := make(map[string]bool, len(entries))
	for _, entry := range entries {
		if seen[entry.Path] {
			continue
		}
		seen[entry.Path] = true
		file := File{
			Path: entry.Path, Status: entry.Status, Unstaged: true, Tracked: true,
			Added: entry.Status == "A", Deleted: entry.Status == "D",
			JJConflict: entry.Conflict, jjCommit: snapshot.HeadHash,
		}
		if entry.Previous != entry.Path {
			file.PreviousPath = entry.Previous
		}
		snapshot.Files = append(snapshot.Files, file)
	}
	snapshot.FileStatsDeferred = deferFileStats && len(snapshot.Files) > 0 && len(snapshot.Files) <= MaxLineStatsFiles
	if !deferFileStats {
		err = s.jjFillFileStats(ctx, snapshot.Files)
	}
	return snapshot, err
}

func (s *gitSession) jjFillFileStats(ctx context.Context, files []File) error {
	if len(files) == 0 || len(files) > MaxLineStatsFiles {
		return nil
	}
	stats, err := s.jjFileStats(ctx, jjIDRevset(files[0].jjCommit))
	if err != nil {
		return err
	}
	for i, file := range files {
		stat := stats[file.Path]
		files[i].LinesAdded, files[i].LinesDeleted = stat.Added, stat.Deleted
		files[i].UnstagedLinesAdded, files[i].UnstagedLinesDeleted = stat.Added, stat.Deleted
	}
	return nil
}

func (s *gitSession) jjFileStats(ctx context.Context, revset string) (map[string]CommitLineCount, error) {
	entries, err := s.jjFiles(ctx, revset, jjDiffStatsTemplate)
	if err != nil {
		return nil, err
	}
	stats := make(map[string]CommitLineCount, len(entries))
	for _, entry := range entries {
		stats[entry.Path] = CommitLineCount{Added: entry.Added, Deleted: entry.Removed}
	}
	return stats, nil
}

func (s *gitSession) jjCommitFiles(ctx context.Context, commit Commit) ([]CommitFile, error) {
	template := jjDiffFilesTemplate
	if commit.Conflict {
		template += " ++ " + jjConflictedFilesTemplate
	}
	entries, err := s.jjFiles(ctx, jjIDRevset(commit.Hash), template)
	if err != nil {
		return nil, err
	}
	files := make([]CommitFile, 0, len(entries))
	seen := make(map[string]bool, len(entries))
	for _, entry := range entries {
		if seen[entry.Path] {
			continue
		}
		seen[entry.Path] = true
		file := CommitFile{Path: entry.Path, Status: entry.Status}
		if entry.Previous != entry.Path {
			file.PreviousPath = entry.Previous
		}
		files = append(files, file)
	}
	return files, nil
}

func commitUsesJJDiff(commit Commit) bool {
	return commit.WorkingCopy || commit.Conflict || len(commit.Parents) > 1
}

// OperationID identifies a jj repository operation independently of a commit.
type OperationID string

// ReflogID identifies either a jj operation or a Git reflog entry's commit.
func (c Commit) ReflogID() string {
	if c.OperationID != "" {
		return string(c.OperationID)
	}
	return c.Hash
}

type OperationDetailsSession interface {
	OperationDetails(context.Context, OperationID) (string, error)
}

func (s *gitSession) OperationDetails(ctx context.Context, id OperationID) (string, error) {
	if !s.jj.enabled() || id == "" || strings.Trim(string(id), "0123456789abcdef") != "" {
		return "", fmt.Errorf("read jj operation: invalid ID")
	}
	return s.jjRead(ctx, "op", "show", "--no-graph", "--summary", string(id))
}
