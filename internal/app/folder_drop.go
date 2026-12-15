package app

import (
	"os"
	"path/filepath"
	"strings"
	"sync"

	st "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// externalOpenFiles receives paths opened by the OS (such as folders dropped on
// the macOS Dock icon) before and after the main window exists.
var externalOpenFiles = &externalOpenQueue{}

type externalOpenQueue struct {
	mu      sync.Mutex
	shell   *shell
	pending []string
}

func (q *externalOpenQueue) enqueue(path string) {
	path = strings.TrimSpace(path)
	if path == "" {
		return
	}
	q.mu.Lock()
	s := q.shell
	if s == nil {
		q.pending = append(q.pending, path)
		q.mu.Unlock()
		return
	}
	q.mu.Unlock()
	s.update(func() { s.openExternalPaths([]string{path}) })
}

func (q *externalOpenQueue) attach(s *shell) []string {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.shell = s
	if len(q.pending) == 0 {
		return nil
	}
	queued := append([]string(nil), q.pending...)
	q.pending = nil
	return queued
}

func (q *externalOpenQueue) detach(s *shell) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.shell == s {
		q.shell = nil
	}
}

// resolveDroppedPaths filters a drag-and-drop or OS open-file batch down to
// unique folder paths. When no folder is present in the batch, it returns the
// first non-empty path so the existing non-folder dialog can explain why it
// cannot be opened as a workspace.
func resolveDroppedPaths(paths []string) []string {
	var dirs []string
	var fallback string
	seen := make(map[string]struct{}, len(paths))
	for _, raw := range paths {
		p := strings.TrimSpace(raw)
		if p == "" {
			continue
		}
		cleaned := filepath.Clean(p)
		if _, dup := seen[cleaned]; dup {
			continue
		}
		seen[cleaned] = struct{}{}
		if fallback == "" {
			fallback = cleaned
		}
		if info, err := os.Stat(cleaned); err == nil && info.IsDir() {
			dirs = append(dirs, cleaned)
		}
	}
	if len(dirs) > 0 {
		return dirs
	}
	if fallback != "" {
		return []string{fallback}
	}
	return nil
}

// openDroppedPaths opens each dropped folder in a new tab (or focuses its
// existing tab). Plain folders open in the Editor just like CLI launches.
func (s *shell) openDroppedPaths(paths []string) {
	for _, target := range resolveDroppedPaths(paths) {
		s.openTabWithPolicy(target, openAllowPlainEditor)
	}
}

// dropPaths takes what was dropped on the window: files open in the Editor
// when it is the page in front, and everything else opens as a folder.
func (s *shell) dropPaths(paths []string) {
	if a := s.activeApp(); a != nil && a.takesDroppedFiles() {
		paths = a.openDroppedFiles(paths)
	}
	s.openDroppedPaths(paths)
}

// openExternalPaths handles folders handed to the app by the OS (for example
// dropped on the macOS Dock icon), opening each in a tab and bringing the
// window forward.
func (s *shell) openExternalPaths(paths []string) {
	s.openDroppedPaths(paths)
	if s.window != nil {
		s.window.Show()
		s.window.Focus()
	}
}

func (s *shell) fileDropOverlayView() {
	ui.DynamicOn(func() bool { trackUI(); return s.fileDragOver }, func(active bool) {
		if !active {
			return
		}
		ui.Box().PassThrough(true).Style(
			st.Position(st.Absolute), st.Left(0), st.Top(0), st.Right(0), st.Bottom(0),
			st.Padding(18), st.Align(st.Center), st.Justify(st.Center),
			themed(func(t *ui.Theme) st.Attr {
				return st.Background(t.Background.Alpha(0.72))
			}),
		).Children(func() {
			ui.Column().PassThrough(true).Style(
				st.Padding(20, 28), st.Gap(8), st.Align(st.Center), st.Justify(st.Center),
				st.Background(st.Palette.Surface), st.BorderWidth(2), st.BorderColor(st.Palette.Accent),
				themed(func(t *ui.Theme) st.Attr { return st.Radius(t.Radius + 6) }),
			).Children(func() {
				hint := "Drop folder to open in a new tab"
				if a := s.activeApp(); a != nil && a.takesDroppedFiles() {
					hint = "Drop a file to open it, or a folder for a new tab"
				}
				ui.Text(tr(hint)).
					Style(st.FontSize(15), st.FontWeight(st.Bold), st.TextColor(st.Palette.Text))
			})
		})
	})
}
