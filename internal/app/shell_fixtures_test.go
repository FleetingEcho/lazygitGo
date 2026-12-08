package app

import (
	"context"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"strings"
)

// pathOpener opens a repository rooted at the folder it was asked for, so a
// window with several pages can name each of them.
type pathOpener struct{ snapshot repository.Snapshot }

func (pathOpener) Init(context.Context, string) error { return nil }

func (o pathOpener) Open(_ context.Context, path string) (repository.Session, error) {
	snapshot := o.snapshot
	snapshot.Root = path
	return fakeSession{snapshot: snapshot}, nil
}

// newSettledShellTab constructs a test page without the unrelated asynchronous
// stored-history read. Tests that exercise history use the real newTab path.
func newSettledShellTab(s *shell, root string) *tab {
	dataDir := s.pathUserData
	s.pathUserData = ""
	t := s.newTab(root)
	s.pathUserData = dataDir
	t.app.pathUserData = dataDir
	t.app.historyLoaded = true
	return t
}

// readyShellTab adds a page already reading a repository, without a read on a
// goroutine: a test that is not about opening starts from a settled window.
func readyShellTab(s *shell, root string) *tab {
	t := newSettledShellTab(s, root)
	t.app.state = stateReady
	t.app.path = root
	t.app.snapshot = repository.Snapshot{Root: root, Branch: "main"}
	s.tabs = append(s.tabs, t)
	return t
}

// tabTitles names the pages for a failure message.
func (s *shell) tabTitles() string {
	titles := make([]string, 0, len(s.tabs))
	for _, t := range s.tabs {
		title := t.title()
		if t.pinned {
			title += "*"
		}
		titles = append(titles, title)
	}
	return strings.Join(titles, ", ")
}
