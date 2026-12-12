package app

import "testing"

// The Graph can fold its commit details away, and can take the whole window by
// folding the sidebar too; both come back as they were.
func TestGraphFoldsItsDetailsAndTakesTheWindow(t *testing.T) {
	h := menuTestApp(t)
	h.app.setWorkspaceTab(sectionGraph)
	h.refresh()
	for _, label := range []string{"Hide commit details", "Maximize graph"} {
		if _, ok := h.tester.Find(label); !ok {
			t.Fatalf("the Graph has no %q control: %q", label, h.texts())
		}
	}

	if err := h.tester.Click("Hide commit details"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	if !h.app.graphDetailCollapsed || h.app.navPaneCollapsed {
		t.Fatalf("details folded %v, sidebar folded %v; want only the details folded", h.app.graphDetailCollapsed, h.app.navPaneCollapsed)
	}
	if _, ok := h.tester.Find("Show commit details"); !ok {
		t.Fatalf("the folded details have no control to show them: %q", h.texts())
	}

	// Maximizing from here and restoring must leave the details folded, as
	// they were before the maximize.
	if err := h.tester.Click("Maximize graph"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	if !h.app.navPaneCollapsed || !h.app.graphDetailCollapsed || !h.app.graphMax.on {
		t.Fatalf("maximize left sidebar folded %v, details folded %v, on %v", h.app.navPaneCollapsed, h.app.graphDetailCollapsed, h.app.graphMax.on)
	}
	if err := h.tester.Click("Restore panel"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	if h.app.navPaneCollapsed || !h.app.graphDetailCollapsed || h.app.graphMax.on {
		t.Fatalf("restore left sidebar folded %v, details folded %v, on %v", h.app.navPaneCollapsed, h.app.graphDetailCollapsed, h.app.graphMax.on)
	}

	if err := h.tester.Click("Show commit details"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	if h.app.graphDetailCollapsed {
		t.Fatal("the details stay folded after Show commit details")
	}

	// Leaving the Graph while it is maximized brings the panes back.
	if err := h.tester.Click("Maximize graph"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	h.app.navPaneCollapsed = true // the sidebar is folded; open another page by code
	h.app.setWorkspaceTab(sectionChanges)
	h.refresh()
	if h.app.graphMax.on {
		t.Fatal("the Graph stays maximized on another page")
	}
}
