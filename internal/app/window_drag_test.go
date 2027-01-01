package app

import (
	"image"
	"testing"

	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
)

func dropTitles(s *shell) (names string) {
	for _, t := range s.tabs {
		names += t.title() + " "
	}
	return names
}

func TestATabIsDraggedToAPlaceInItsStrip(t *testing.T) {
	w := newTwoWindows(t)
	s := w.first // Home, one, two
	home, one, two := s.tabs[0], s.tabs[1], s.tabs[2]
	const room = 900
	step := s.tabLayout(room).width + tabStripGap
	edge := float32(10)
	if systemWindowControls {
		edge = 18
	}
	at := func(tabs float32) ui.Point { return ui.Point{X: edge + tabs*step, Y: 20} }

	if index, x := s.tabDropPlace(two, at(0.3), room, 0); index != 0 || x < 0 || x > edge {
		t.Errorf("at the front: %d, line at %v", index, x)
	}
	if index, x := s.tabDropPlace(home, at(9), room, 0); index != 3 || x < edge+3*step-tabStripGap || x > edge+3*step {
		t.Errorf("past the end: %d, line at %v", index, x)
	}
	for _, where := range []float32{0.9, 1.4, 1.9} {
		if index, x := s.tabDropPlace(one, at(where), room, 0); index >= 0 || x >= 0 {
			t.Errorf("where it is already, at %v: %d", where, index)
		}
	}
	if index, _ := s.tabDropPlace(one, ui.Point{X: 20, Y: 300}, room, 0); index >= 0 {
		t.Error("its own page takes a tab")
	}
	// Another window takes it on its page too, behind the last, but no picker.
	if index, x := w.second.tabDropPlace(one, ui.Point{X: 20, Y: 300}, room, 0); index != 1 || x < step/2 {
		t.Errorf("on the page of another window: %d, line at %v", index, x)
	}
	if index, _ := w.second.tabDropPlace(home, at(0), room, 0); index >= 0 {
		t.Error("another window takes a picker")
	}

	// A pinned tab goes among the pinned, and another behind them.
	s.togglePin(two)
	if index, _ := s.tabDropPlace(one, at(0), room, 0); index != 1 {
		t.Errorf("before a pinned tab: %d", index)
	}
	if index, _ := s.tabDropPlace(two, at(3), room, 0); index >= 0 {
		t.Errorf("a pinned tab behind the others: %d", index)
	}
	if index, _ := w.second.tabDropPlace(two, at(3), room, 0); index != 0 {
		t.Errorf("a pinned tab in another window: %d", index)
	}
}

func TestPlacingATab(t *testing.T) {
	w := newTwoWindows(t)
	s := w.first
	shown := s.activeTab()
	for _, step := range []struct {
		tab, at int
		want    string
	}{
		{0, 3, "one two Home "}, {2, 0, "Home one two "}, {1, 1, "Home one two "}, {1, 2, "Home one two "}, {0, 2, "one Home two "}, {2, -4, "two one Home "},
	} {
		s.placeTab(s.tabs[step.tab], step.at)
		if got := dropTitles(s); got != step.want || s.activeTab() != shown {
			t.Fatalf("moving %d before %d gave %q, showing %q", step.tab, step.at, got, s.activeTab().title())
		}
	}
	s.togglePin(s.tabs[1])
	s.placeTab(s.tabs[0], 3)
	s.placeTab(s.tabs[2], 0)
	if !s.tabs[0].pinned {
		t.Fatalf("a tab went before a pinned one: %q", dropTitles(s))
	}
}

// The system drags a tab: what is let go where decides at the end.
func TestLettingATabGo(t *testing.T) {
	w := newTwoWindows(t)
	s, tt := w.first, w.firstUI
	var opened []*shell
	besideSeam(s, &opened)
	one := s.tabs[1]
	drag := func(name string, drop tabDrop, r transfer.Result) {
		t.Helper()
		pill, ok := tt.Find(name)
		if !ok {
			t.Fatalf("no tab %s", name)
		}
		c := pill.Center()
		tt.Press(c, 0)
		tt.MoveTo(ui.Point{X: c.X + 30, Y: c.Y})
		tt.Frame()
		dragged := tt.DataDrag()
		if dragged == nil {
			t.Fatal("the system does not drag the tab")
		}
		if got, ok := dragged.Local.(tabDrag); !ok || got.tab.title() != name {
			t.Fatalf("dragging %v", dragged.Local)
		}
		if !dragged.Options.DropAnywhere {
			t.Fatal("the system shows a tab let go outside as a failure")
		}
		s.tabDrop = drop
		tt.FinishDataDrag(r)
		tt.Release(ui.Point{X: c.X + 30, Y: c.Y})
		w.settle()
	}
	drag("one", tabDrop{tab: one, in: s, at: 3}, transfer.Result{Operation: transfer.Copy})
	if got := dropTitles(s); got != "Home two one " {
		t.Fatalf("moved along the strip: %q", got)
	}
	// Given up, or let go on a page: nothing.
	drag("one", tabDrop{}, transfer.Result{Canceled: true, Escaped: true, Point: image.Pt(5000, 5000)})
	drag("one", tabDrop{}, transfer.Result{Operation: transfer.Copy})
	if s.indexOf(one) != 2 || len(opened) != 0 {
		t.Fatal("a drag that was given up moved the tab")
	}
	drag("one", tabDrop{tab: one, in: w.second, at: 0}, transfer.Result{Operation: transfer.Copy})
	if w.second.indexOf(one) != 0 || w.second.activeTab() != one || !w.second.isFront() || s.indexOf(one) >= 0 {
		t.Fatalf("first %q, second %q", dropTitles(s), dropTitles(w.second))
	}
	two := s.tabs[1]
	drag("two", tabDrop{}, transfer.Result{Canceled: true, Point: image.Pt(5000, 5000)})
	if len(opened) != 1 || opened[0].activeTab() != two || len(s.tabs) != 1 {
		t.Fatalf("let go outside: %d windows", len(opened))
	}
	// A window with that tab alone goes along, and no other opens.
	opened[0].tabLetGo(two, tabDrop{}, transfer.Result{Canceled: true})
	if len(opened) != 1 || opened[0].indexOf(two) != 0 {
		t.Fatal("a tab alone in its window got another")
	}
}
