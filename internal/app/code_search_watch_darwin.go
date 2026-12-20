package app

import (
	"path/filepath"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// FSEvents follows the tree without holding one descriptor per file.
func (l *liveFlit) watch(_ []string, ready chan struct{}) {
	stop, err := repository.WatchTreePaths(l.base.Root, func(path string, structural bool) {
		if path == "" {
			l.watchFailed()
			return
		}
		rel, err := filepath.Rel(l.base.Root, path)
		if err == nil && filepath.IsLocal(rel) {
			l.fileEvent(rel, structural)
		}
	})
	close(ready)
	if err != nil {
		l.watchFailed()
		return
	}
	defer stop()
	for {
		select {
		case <-l.ctx.Done():
			return
		case <-l.watchPaths: // Already recursive.
		}
	}
}
