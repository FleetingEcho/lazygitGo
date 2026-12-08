//go:build uiport

package app

import (
	"fmt"
	"testing"

	"github.com/egoist/mygo/ui"
)

// The files beside a diff are a list, so a commit of hundreds of them builds
// only the rows in view: a scroll of the diff repaints this list every frame.
func TestDiffZenFileListBuildsOnlyVisibleRows(t *testing.T) {
	a := newApp(fakeOpener{})
	a.fileTreeMode = false
	const n = 950
	paths := make([]string, n)
	for i := range paths {
		paths[i] = fmt.Sprintf("pkg/file%05d.go", i)
	}
	src := diffFileSource{scope: "x", count: n, label: func(i int) string { return paths[i] }, current: 0, choose: func(int) {}}
	tt := ui.NewTester(func() { c := ui.Current(); a.diffZenFileList(c.Theme(), src) }, 1000, 600)
	tt.Frame()
	if _, ok := tt.Find(paths[0]); !ok {
		t.Fatalf("the first file %q is not listed", paths[0])
	}
	if _, ok := tt.Find(paths[n-1]); ok {
		t.Errorf("the last of %d files is built though far out of view", n)
	}
}

func BenchmarkDiffZenFileListFrame(b *testing.B) {
	a := newApp(fakeOpener{})
	a.fileTreeMode = true
	const n = 950
	paths := make([]string, n)
	for i := range paths {
		paths[i] = fmt.Sprintf("pkg%02d/sub%03d/file%05d.go", i%23, i%211, i)
	}
	src := diffFileSource{scope: "x", count: n, label: func(i int) string { return paths[i] }, current: 3, choose: func(int) {}}
	tt := ui.NewTester(func() { c := ui.Current(); a.diffZenFileList(c.Theme(), src) }, 1400, 900)
	for range 3 {
		tt.Frame()
	}
	b.ReportAllocs()
	for b.Loop() {
		tt.Frame()
	}
}
