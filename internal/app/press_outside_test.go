package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestPressInADrawnMenuIsNotOutsideItsPanel(t *testing.T) {
	closed, chosen := 0, 0
	tt := ui.NewTester(func() {
		ui.Current().SetMenuPresentation(ui.PopoverMenus)
		ui.Overlay(func() {
			back := modalBackdrop()
			back.Children(func() {
				panel := ui.Column().Style(s.Width(200), s.Height(60))
				onPressOutside(panel, func() { closed++ })
				panel.Children(func() {
					ui.Text("The row").ContextMenu(func(m *ui.Menu) {
						for _, name := range []string{"One", "Two", "Three", "Four"} {
							m.Item(name).OnClick(func() { chosen++ })
						}
					})
				})
			})
		})
	}, 800, 600)
	t.Cleanup(tt.Close)
	tt.Frame()
	if err := tt.RightClick("The row"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	// The last item hangs below the panel.
	if !clickDrawnItem(tt, "Four") {
		t.Fatalf("no menu: %q", tt.Texts())
	}
	if closed != 0 || chosen != 1 {
		t.Errorf("closed %d times, chosen %d", closed, chosen)
	}
	tt.Frame()
	tt.ClickAt(ui.Point{X: 5, Y: 5})
	if closed != 1 {
		t.Errorf("a press beside the panel closed it %d times", closed)
	}
}

// A panel that asks for presses outside it directly closes under its own menu.
func TestPanelsUseTheSharedPressOutside(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range files {
		if strings.HasSuffix(file, "_test.go") {
			continue
		}
		content, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		most := 0
		if file == "view_dialog.go" {
			most = 1
		}
		if strings.Count(string(content), ".OnPressOutside(") > most {
			t.Errorf("%s: use onPressOutside", file)
		}
	}
}
