package app

import "testing"

// The Graph can take the whole window by folding the sidebar and the commit
// details, which come back as they were.
func TestGraphFoldsItsDetailsAndTakesTheWindow(t *testing.T) {
	h := menuTestApp(t)
	h.app.setWorkspaceTab(sectionGraph)
	h.refresh()
	if _, ok := h.tester.Find("Maximize graph"); !ok {
		t.Fatalf("the Graph has no Maximize graph control: %q", h.texts())
	}
	if _, ok := h.tester.Find("Hide commit details"); ok {
		t.Fatal("the Graph still has a control that folds only the details")
	}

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
	if h.app.navPaneCollapsed || h.app.graphDetailCollapsed || h.app.graphMax.on {
		t.Fatalf("restore left sidebar folded %v, details folded %v, on %v", h.app.navPaneCollapsed, h.app.graphDetailCollapsed, h.app.graphMax.on)
	}

	// Leaving the Graph while it is maximized brings the panes back.
	if err := h.tester.Click("Maximize graph"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	h.app.setWorkspaceTab(sectionChanges)
	h.refresh()
	if h.app.graphMax.on || h.app.graphDetailCollapsed || h.app.navPaneCollapsed {
		t.Fatal("the Graph stays maximized on another page")
	}
}
