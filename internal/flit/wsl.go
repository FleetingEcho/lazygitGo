package flit

import (
	"context"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// A workspace inside WSL is indexed and searched from what the distribution
// reports in bulk: one file at a time through the share is hundreds of times
// slower.

func IsWSL(root string) bool {
	_, _, ok := repository.WSLLocation(root)
	return ok
}

func wslSearchEntry(file repository.WSLFile) File {
	return File{Present: true, Size: file.Size, ModTime: file.ModTime.UnixNano()}
}

// wslSearchStats describes the regular files among the cleaned names.
func wslSearchStats(ctx context.Context, root string, names []string) (map[string]File, error) {
	files, err := repository.WSLStat(ctx, root, names)
	if err != nil {
		return nil, err
	}
	entries := make(map[string]File, len(files))
	for name, file := range files {
		entries[name] = wslSearchEntry(file)
	}
	return entries, nil
}

// wslSearchNames cleans the paths a search covers.
func wslSearchNames(paths, excluded []string) []string {
	filter := Options{ExcludedDirectories: excluded}
	names := make([]string, 0, len(paths))
	for _, candidate := range paths {
		if !filter.PathIncluded(candidate) {
			continue
		}
		if cleaned, ok := CleanPath(candidate); ok {
			names = append(names, cleaned)
		}
	}
	return names
}

// wslSearchRead reads the files among names that a search can hold, as
// readFile does one.
func wslSearchRead(ctx context.Context, root string, names []string) (map[string][]byte, error) {
	stats, err := wslSearchStats(ctx, root, names)
	if err != nil {
		return nil, err
	}
	var wanted []string
	for _, name := range names {
		if entry, ok := stats[name]; ok && !skipsFile(name, entry.Size) {
			wanted = append(wanted, name)
		}
	}
	contents := make(map[string][]byte, len(wanted))
	err = repository.WSLReadFiles(ctx, root, wanted, func(name string, _ repository.WSLFile, data []byte) error {
		if text, ok := SearchableText(data); ok && len(data) <= MaxFileSize {
			contents[name] = text
		}
		return nil
	})
	return contents, err
}
