package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

// codeBlameFilesHeight shows about three changed files at once; the rest scroll.
const codeBlameFilesHeight = float32(104)

func codeBlameCardWidth() float32 {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_code_blame.go
	return *new(float32)
}

// A blame card must not inherit the language server's smaller scrolling
// container. The editor still owns anchoring, pointer capture and Escape.
func (a *app) renderCodeBlameHover(panel ui.Element, hover *editor.HoverCard) {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_code_blame.go
}

// Prefer the path recorded by blame at this commit, including renames. If
// that path is unavailable, use the currently open working-tree path.
func codeBlameCurrentFileIndex(hover *codeBlameHoverState) int {
	paths := []string{hover.blame.CommitPath, hover.path}
	for _, previous := range []bool{false, true} {
		for _, path := range paths {
			if path == "" {
				continue
			}
			for index, file := range hover.files {
				candidate := file.Path
				if previous {
					candidate = file.PreviousPath
				}
				if candidate == path {
					return index
				}
			}
		}
	}
	return -1
}

// codeBlameDetailsCard stays inside the editor-owned interactive hover, so
// moving into the card keeps it open and Escape returns to the editor.
func (a *app) codeBlameDetailsCard() {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_code_blame.go
}

func codeBlameDivider() {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_code_blame.go
}

func codeBlameDisclosure(label string, expanded bool, toggle func()) {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_code_blame.go
}

func codeBlameInfoRow(label, value, tooltip string) {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_code_blame.go
}

func codeBlameStatRow(label, value string, color s.Color) {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_code_blame.go
}
