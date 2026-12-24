package app

import (
	"maps"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/safego"
)

// The system's file notifications can be late, and can be lost without a word.
// So after a search every file's size and times are compared with the index's.
// If something the search did not see has changed, the search runs once more.

// requestVerify asks for a comparison after a search. It never waits.
func (l *liveFlit) requestVerify() {
	if next := l.next.Load(); next != nil {
		// A newer index took over while the search used this one.
		next.queue.Lock()
		next.unseen = true
		next.queue.Unlock()
		next.requestVerify()
		return
	}
	select {
	case l.verify <- struct{}{}:
	default:
	}
}

// verifyInterval keeps a search per keystroke from comparing every file each
// time; the last one is always followed by a comparison.
func (l *liveFlit) verifyInterval() time.Duration {
	if isWSLSearchRoot(l.base.Root) {
		return 30 * time.Second
	}
	return 5 * time.Second
}

// noteChange records that the index took in a file. The last search may lack its
// matches, unless it read the file itself.
func (l *liveFlit) noteChange(name string) {
	l.queue.Lock()
	if read, ok := l.seen[name]; !ok || read != l.pending[name] {
		l.unseen = true
	}
	l.queue.Unlock()
}

func (l *liveFlit) unseenChange() bool {
	l.queue.Lock()
	defer l.queue.Unlock()
	return l.unseen
}

// verifyFiles brings the index up to date with files that changed unannounced.
// relist says there are files the index does not know of, or some it should no
// longer have. It is called by the single writer.
func (l *liveFlit) verifyFiles() (relist bool) {
	names, directories := l.staleFiles()
	if l.ctx.Err() != nil {
		return false
	}
	resolver := newSearchPathResolver(l.base.Root)
	for _, name := range names {
		l.refresh(resolver, name, false)
	}
	relist = directories == nil || l.directories == nil
	for name, modified := range directories {
		relist = relist || l.directories[name] != modified
	}
	l.directories = directories
	if relist && l.list != nil {
		// Folders also change with temporary files. Bother the rest of the app
		// only when the list is another.
		if paths, err := l.list(); err == nil {
			relist = !maps.Equal(l.members(paths), l.files)
		}
	}
	l.awaitingList = relist
	if l.unseenChange() {
		l.rerun.Store(true)
	}
	return relist
}

// staleFiles finds the files that differ from the index, and when each folder
// last gained or lost an entry; that is nil where it is not known.
func (l *liveFlit) staleFiles() ([]string, map[string]int64) {
	files := make([]string, 0, len(l.files))
	folders := map[string]int64{".": 0}
	for name := range l.files {
		files = append(files, name)
		for folder := path.Dir(name); folder != "."; folder = path.Dir(folder) {
			if _, ok := folders[folder]; ok {
				break
			}
			folders[folder] = 0
		}
	}
	differs := func(name string, now codeSearchIndexFile) bool {
		old := l.entry(name)
		return now.Present != old.Present || now.Size != old.Size || now.ModTime != old.ModTime || now.ChangeTime != old.ChangeTime
	}
	if isWSLSearchRoot(l.base.Root) {
		stats, err := wslSearchStats(l.ctx, l.base.Root, files)
		if err != nil {
			return nil, nil
		}
		return slices.DeleteFunc(files, func(name string) bool {
			now, old := stats[name], l.entry(name)
			return now.Present == old.Present && now.Size == old.Size && now.ModTime == old.ModTime
		}), nil
	}
	resolver := newSearchPathResolver(l.base.Root)
	// Half the processors: this runs behind the results already shown.
	workers := max(1, min(runtime.GOMAXPROCS(0)/2, 4))
	found := make([][]string, workers)
	var next atomic.Int64
	var group safego.Group
	for worker := range workers {
		group.Go(func() {
			for l.ctx.Err() == nil {
				end := int(next.Add(256))
				start := end - 256
				if start >= len(files) {
					return
				}
				for _, name := range files[start:min(end, len(files))] {
					var now codeSearchIndexFile
					if _, info, ok := resolver.resolve(name); ok && info != nil && info.Mode().IsRegular() {
						now = codeSearchIndexFile{Present: true, Size: info.Size(), ModTime: info.ModTime().UnixNano(), ChangeTime: searchChangeTime(info)}
					}
					if differs(name, now) {
						found[worker] = append(found[worker], name)
					}
				}
			}
		})
	}
	if group.Wait() != nil {
		return nil, nil
	}
	for name := range folders {
		if info, err := os.Stat(filepath.Join(l.base.Root, filepath.FromSlash(name))); err == nil {
			folders[name] = info.ModTime().UnixNano()
		}
	}
	return slices.Concat(found...), folders
}

// localCodeFileList returns what lists the files as the Code page does. It is
// called on the UI thread, since tests replace listCodeFiles.
func localCodeFileList(root string, plain bool) func() ([]string, error) {
	list := listCodeFiles
	return func() ([]string, error) {
		if plain {
			found, err := listPlainCodeFiles(root)
			return found.Paths, err
		}
		return list(root)
	}
}

// recheckCodeSearch runs the last search again after files it did not see
// changed. The results stay on screen until the new ones replace them.
func (a *app) recheckCodeSearch() {
	if a.code.searchSubmittedOptions.Query == "" || a.code.searchSubmitted != strings.TrimSpace(a.code.searchQuery) ||
		a.code.searchRunning || a.code.searchReplaceRunning ||
		a.code.scope != scopeWorkspace && a.code.scope != scopeTags {
		return
	}
	a.code.searchRechecking = true
	a.startCodeSearch(codeSearchAllResults, true)
}
