package app

import (
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sync"
)

// searchPathResolver is resolveWorkspaceSearchPath for one pass over many
// files. Resolving every level of every path costs more than reading the file,
// above all on Windows, so each directory is resolved once and the file only
// looked at inside it. It remembers the directories, so it must not outlive the
// pass: one could be replaced by a link. Its methods may run concurrently.
type searchPathResolver struct {
	root string
	dirs sync.Map // directory name to its resolved path, "" when it has none
}

func newSearchPathResolver(root string) *searchPathResolver {
	return &searchPathResolver{root: root}
}

// resolve returns where the cleaned name leads and what is there; info is nil
// when nothing can be read. ok is false for a path that does not resolve or
// leads out of the root.
func (r *searchPathResolver) resolve(cleaned string) (filename string, info fs.FileInfo, ok bool) {
	if directory, ok := r.directory(path.Dir(cleaned)); ok {
		filename = filepath.Join(directory, path.Base(cleaned))
		if info, err := os.Lstat(filename); err == nil && info.Mode().IsRegular() {
			return filename, info, true
		}
	}
	// A link or anything else unusual takes the full resolution.
	filename, ok = resolveWorkspaceSearchPath(r.root, cleaned)
	if !ok {
		return "", nil, false
	}
	if info, err := os.Stat(filename); err == nil {
		return filename, info, true
	}
	return filename, nil, true
}

func (r *searchPathResolver) directory(name string) (string, bool) {
	if name == "." {
		return r.root, true
	}
	if cached, ok := r.dirs.Load(name); ok {
		resolved, _ := cached.(string)
		return resolved, resolved != ""
	}
	resolved, ok := resolveWorkspaceSearchPath(r.root, name)
	r.dirs.Store(name, resolved)
	return resolved, ok
}
