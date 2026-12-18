package app

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

type editorScope int

const (
	scopeWorkspace editorScope = iota
	scopeOpen
	scopeChanged
	scopeStaged
	scopeUnstaged
	scopeUnreviewed
	scopeMain
	scopeAdded
	scopeRemoved
	scopeBoth
)

func (a *app) editorSearchScope() {
	names := []string{tr("All files"), tr("Open files on disk"), tr("Changed files"), tr("Staged files"), tr("Unstaged files"), tr("Unreviewed files"), tr("Files changed from main to HEAD"), tr("Added lines"), tr("Removed lines"), tr("Added and removed lines")}
	if a.editorOnlyWorkspace() {
		names = names[:2]
	}
	choice := bindFunc(func() string { return names[min(int(a.code.scope), len(names)-1)] }, func(name string) {
		i := slices.Index(names, name)
		if i < 0 {
			return
		}
		a.code.scope = editorScope(i)
		a.code.searchReplaceOpen = false
		a.code.searchReplaceError = ""
		a.code.searchReplaceStatus = ""
		a.beginCodeSearch()
	})
	recordedInput(ui.Select(choice, names)).Label(tr("Search scope"))
}

func (a *app) scopedEditorFiles(scope editorScope) []repository.File {
	var files []repository.File
	if scope == scopeOpen {
		seen := map[string]bool{}
		for _, p := range a.code.allTabs() {
			if validCodeRelativePath(p) && !isScratchCodePath(p) && !seen[p] {
				files = append(files, repository.File{Path: p})
				seen[p] = true
			}
		}
		return files
	}
	for _, f := range a.snapshot.Files {
		if scope == scopeStaged && !f.Staged || scope == scopeUnstaged && !f.Unstaged || scope == scopeUnreviewed && a.review.files[f.Path] {
			continue
		}
		files = append(files, f)
	}
	return files
}

type editorPatchMatch struct {
	patch      *editor.FilePatch
	hunk       int
	sign, kind string
}
type editorDiffReader interface {
	Diff(context.Context, repository.File, repository.DiffOptions) (repository.Diff, error)
}

func searchEditorDiff(ctx context.Context, reader editorDiffReader, files []repository.File, scope editorScope, opts workspaceSearchOptions, limit int) ([]workspaceSearchMatch, error) {
	expr, err := opts.regularExpression()
	if err != nil {
		return nil, err
	}
	if reader == nil {
		return nil, fmt.Errorf("diff search unavailable")
	}
	var hits []workspaceSearchMatch
	for _, file := range files {
		if !opts.pathIncluded(file.Path) {
			continue
		}
		sides := []repository.File{file}
		if file.Staged && file.Unstaged {
			staged := file
			staged.Unstaged = false
			sides = append(sides, staged)
		}
		for _, side := range sides {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			d, err := reader.Diff(ctx, side, repository.DiffOptions{ContextLines: 3})
			if err != nil {
				return nil, err
			}
			if d.Patch == "" {
				continue
			}
			patches, err := editor.ParsePatch(d.Patch)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", file.Path, err)
			}
			for i := range patches {
				p := &patches[i]
				run := -1
				for _, h := range p.Hunks {
					inRun := false
					old, newLine := h.OldStart, h.NewStart
					for _, raw := range h.Lines {
						if ctx.Err() != nil {
							return nil, ctx.Err()
						}
						if raw == "" {
							continue
						}
						if raw[0] == ' ' {
							inRun = false
						}
						if !inRun && (raw[0] == '+' || raw[0] == '-') {
							run++
							inRun = true
						}
						var n int
						switch raw[0] {
						case ' ':
							old++
							newLine++
							continue
						case '+':
							n = newLine
							newLine++
							if scope == scopeRemoved {
								continue
							}
						case '-':
							n = old
							old++
							if scope == scopeAdded {
								continue
							}
						default:
							continue
						}
						line := strings.TrimSuffix(raw[1:], "\r")
						for _, r := range workspaceSearchLineAllRanges(line, opts, expr) {
							hits = append(hits, workspaceSearchMatch{Path: file.Path, Line: n, Column: r[0] + 1, Text: workspaceSearchSnippet(line, r[0]), diff: &editorPatchMatch{p, run, raw[:1], d.Kind}})
							if len(hits) >= limit {
								return hits, nil
							}
						}
					}
				}
			}
		}
	}
	return hits, nil
}

type editorCompareReader interface {
	CompareFiles(context.Context, string, string, repository.DiffOptions) ([]repository.CommitFile, error)
}

func editorMainPaths(ctx context.Context, reader editorCompareReader) ([]string, error) {
	if reader == nil {
		return nil, fmt.Errorf("branch comparison unavailable")
	}
	files, err := reader.CompareFiles(ctx, "main", "HEAD", repository.DiffOptions{})
	if err != nil {
		return nil, err
	}
	paths := make([]string, 0, len(files))
	for _, f := range files {
		if !strings.HasPrefix(f.Status, "D") {
			paths = append(paths, f.Path)
		}
	}
	return paths, nil
}

// Limit bulk edits to files that actually appeared in the completed search.
// Open tabs, review flags and Git status can change before confirmation.
func (a *app) editorReplaceTargets() map[string]bool {
	if a.code.scope == scopeWorkspace {
		return nil
	}
	allowed := map[string]bool{}
	for _, match := range a.code.searchResults {
		allowed[match.Path] = true
	}
	return allowed
}
