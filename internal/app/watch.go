package app

import (
	"context"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

func (a *app) foregroundRepositoryWatcher() repository.WatchingSession {
	if a.state != stateReady || a.location.IsRemote() ||
		a.repositoryWatchActive != nil && !a.repositoryWatchActive() {
		return nil
	}
	watched, _ := a.session.(repository.WatchingSession)
	return watched
}

// syncRepositoryWatch connects the foreground local repository's notifications
// to the same quiet refresh used by focus changes and the timer. Failure to
// watch is deliberately quiet: polling still keeps the repository current.
func (a *app) syncRepositoryWatch() {
	watched := a.foregroundRepositoryWatcher()
	if watched == nil {
		a.stopRepositoryWatch()
		return
	}
	if a.cancelRepositoryWatch != nil {
		return
	}
	ctx, cancel := context.WithCancel(a.repositoryWork.Context())
	// Register cancellation before starting any filesystem work. In particular,
	// closing a page while a large tree is being walked must stop that walk.
	a.cancelRepositoryWatch = cancel
	generation := a.generation
	go func() {
		defer a.recoverBackground()
		events, err := watched.Watch(ctx)
		if err != nil {
			cancel()
			return
		}
		for {
			select {
			case <-ctx.Done():
				return
			case _, ok := <-events:
				if !ok {
					return
				}
				a.updateChanged(func() bool {
					if ctx.Err() != nil || generation != a.generation {
						return false
					}
					// A shell refreshes only its visible, focused page. The
					// existing focus/tab hooks catch everything else up.
					if a.externalRefresh != nil {
						a.externalRefresh()
						return false
					}
					a.requestQuietRefresh()
					// The notification starts a read but changes no pixels. Its
					// result repaints only if the repository actually changed.
					return false
				})
			}
		}
	}()
}

// stopRepositoryWatch releases OS watchers before a tab is closed or its
// repository is replaced. Cancelling is idempotent, so every shutdown path can
// call it without coordinating with the watch goroutine.
func (a *app) stopRepositoryWatch() {
	if a.cancelRepositoryWatch != nil {
		a.cancelRepositoryWatch()
		a.cancelRepositoryWatch = nil
	}
}
