package workbench

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// Discovery contains one location per common Git directory. Unreadable
// subfolders and invalid Git markers don't hide other results.
type Discovery struct {
	Repos   []Repo
	Skipped int
}

// Discover checks only candidate roots with Git. Continue walking inside
// working trees so nested repositories and submodules are included.
func (g Git) Discover(ctx context.Context, root string) (Discovery, error) {
	var out Discovery
	root = CleanPath(root)
	seen := map[string]int{}
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil {
			if path == root {
				return err
			}
			out.Skipped++
			return nil
		}
		if path == root && !entry.IsDir() {
			return &os.PathError{Op: "scan", Path: path, Err: errors.New("expected a directory")}
		}
		if entry.Type()&fs.ModeSymlink != 0 {
			return nil
		}
		dir := filepath.Dir(path)
		bare := false
		switch entry.Name() {
		case ".git":
			if !entry.IsDir() && !entry.Type().IsRegular() {
				return nil
			}
		case "HEAD":
			// Bare repositories have HEAD and objects directly at their root.
			if !entry.Type().IsRegular() {
				return nil
			}
			if info, e := os.Stat(filepath.Join(dir, "objects")); e != nil || !info.IsDir() {
				return nil
			}
			bare = true
		default:
			return nil
		}
		data, e := g.output(ctx, dir, "rev-parse", "--path-format=absolute", "--git-common-dir", "--is-bare-repository")
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if errors.Is(e, exec.ErrNotFound) {
			return e
		}
		common, isBare, ok := strings.Cut(strings.TrimSpace(string(data)), "\n")
		if e != nil || !ok || common == "" {
			out.Skipped++
		} else if bare == (strings.TrimSpace(isBare) == "true") {
			id := cleanGitDir(common)
			repo := Repo{ID: id, Path: dir, Bare: bare}
			if i, exists := seen[id]; !exists {
				seen[id] = len(out.Repos)
				out.Repos = append(out.Repos, repo)
			} else if entry.IsDir() || bare {
				// Prefer the primary checkout when a linked worktree sorted first.
				out.Repos[i] = repo
			}
			if bare {
				// SkipDir on the HEAD file skips the rest of the bare Git
				// directory, including its potentially large object database.
				return fs.SkipDir
			}
		}
		if entry.IsDir() {
			return fs.SkipDir
		}
		return nil
	})
	return out, err
}
