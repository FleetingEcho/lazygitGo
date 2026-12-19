package repository

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

// ClearSafetyJournal deletes the finished entries of the safety journal kept in
// one Git directory (the repository's .git, or a linked worktree's folder in
// it), without opening a session. An entry of an operation still running, or a
// paused rebase's, is kept: its continuation state lives there. It returns the
// bytes freed and how many entries had to stay. Recovery snapshots have their
// own lifetime and are not touched.
func ClearSafetyJournal(gitDir string) (freed int64, kept int) {
	dir := filepath.Join(gitDir, "lazygitgo", "journal")
	entries, err := os.ReadDir(dir)
	if err != nil {
		return 0, 0
	}
	remove := func(name string) {
		path := filepath.Join(dir, name)
		info, statErr := os.Stat(path)
		if statErr != nil || os.Remove(path) != nil {
			return
		}
		freed += info.Size()
	}
	live := make(map[string]bool)
	for _, entry := range entries {
		id, ok := strings.CutSuffix(entry.Name(), ".json")
		if entry.IsDir() || !ok || !validOperationID(id) {
			continue
		}
		var record OperationRecord
		if data, readErr := os.ReadFile(filepath.Join(dir, entry.Name())); readErr == nil &&
			json.Unmarshal(data, &record) == nil && record.ID == id && !record.CanDelete() {
			live[id] = true
			kept++
			continue
		}
		// A damaged entry is deletable, as DeleteOperation allows.
		remove(id + ".before")
		remove(entry.Name())
	}
	// A saved "before" copy whose entry is gone is of no use.
	for _, entry := range entries {
		if id, ok := strings.CutSuffix(entry.Name(), ".before"); ok && validOperationID(id) && !live[id] {
			remove(entry.Name())
		}
	}
	return freed, kept
}
