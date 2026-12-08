package app

import (
	"github.com/egoist/mygo/ui"
	"image/color"
	"testing"
)

func TestBatchMenuButtonAndClearSelection(t *testing.T) {
	h, _ := historyHarness(t)
	h.app.commitSelectionMode = true
	h.app.commitSelection = map[string]bool{"c2c2c2c2": true, "c1c1c1c1": true}
	h.refresh()
	if err := h.tester.Click("Batch actions"); err != nil {
		t.Fatal(err)
	}
	h.requireMenuLabels(t, "Cherry-pick selected commits", "Squash selected commits")
	h.tester.Key(0, ui.KeyEscape)
	h.tester.Frame()
	if err := h.tester.Click("Clear selection"); err != nil {
		t.Fatal(err)
	}
	h.tester.Frame()
	if h.app.commitSelectionMode || len(h.app.selectedCommitsForBatch()) != 0 {
		t.Fatal("cancel did not clear the selection and exit batch mode")
	}
	if _, found := h.tester.Find("Select commit for batch actions"); found {
		t.Fatal("cancel left batch checkboxes visible")
	}
}

func commitRowBackground(t *testing.T, h *harness, subject string) color.RGBA {
	t.Helper()
	// Sample the row's own left padding: the space right of the hash can hold a
	// ref badge (the Graph draws one on the branch tip), which has its own fill.
	row, ok := h.tester.AccessByRole(ui.RoleListItem, subject)
	if !ok {
		t.Fatalf("commit row %q is not visible", subject)
	}
	return color.RGBAModel.Convert(h.tester.Image().At(int(row.Bounds.X+3), int(row.Bounds.Y+row.Bounds.H/2))).(color.RGBA)
}

func TestBatchSelectionIgnoresHiddenCommits(t *testing.T) {
	h, _ := historyHarness(t)
	h.app.commitSelection = map[string]bool{"missing": true, "c2c2c2c2": true}
	if got := h.app.selectedCommitsForBatch(); len(got) != 0 {
		t.Fatalf("disabled selection mode returned hidden commits: %v", got)
	}
	h.app.commitSelectionMode = true
	got := h.app.selectedCommitsForBatch()
	if len(got) != 1 || got[0].Hash != "c2c2c2c2" {
		t.Fatalf("selection=%v", got)
	}
}

func TestBatchSelectionCheckboxAndKeyboard(t *testing.T) {
	h, _ := historyHarness(t)
	if err := h.tester.Click("Select multiple commits"); err != nil {
		t.Fatal(err)
	}
	h.tester.Frame()
	// The named checkbox is repeated per row; a direct coordinate targets the
	// first row's checkbox without relying on its shared accessibility label.
	r, ok := h.tester.Find("Select commit for batch actions")
	if !ok {
		t.Fatal("missing selection checkbox")
	}
	h.tester.ClickAt(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
	h.tester.Frame()
	if len(h.app.selectedCommitsForBatch()) != 1 {
		t.Fatal("checkbox did not select commit")
	}
	h.app.selectedCommit = 0
	h.tester.Key(ui.Ctrl, ui.KeySpace)
	h.tester.Frame()
	if len(h.app.selectedCommitsForBatch()) != 0 {
		t.Fatal("keyboard did not toggle selection off")
	}
	h.tester.Key(ui.Ctrl, ui.KeySpace)
	h.tester.Frame()
	if len(h.app.selectedCommitsForBatch()) != 1 {
		t.Fatal("keyboard did not toggle selection on")
	}
	if err := h.tester.Click("Select multiple commits"); err != nil {
		t.Fatal(err)
	}
	h.tester.Frame()
	h.tester.Key(ui.Ctrl, ui.KeySpace)
	h.tester.Frame()
	if !h.app.commitSelectionMode || len(h.app.selectedCommitsForBatch()) != 1 {
		t.Fatal("keyboard selection did not enter multi-select mode")
	}
	if _, found := h.tester.Find("Select commit for batch actions"); !found {
		t.Fatal("keyboard selection did not reveal its checkbox")
	}
}

func TestBatchSelectionBarUsesOneCompactRow(t *testing.T) {
	h, _ := historyHarness(t)
	h.app.commitSelectionMode = true
	h.app.commitSelection = map[string]bool{"c2c2c2c2": true}
	h.refresh()

	count, countOK := h.tester.Find("1 selected")
	batch, batchOK := h.tester.Find("Batch actions")
	clear, clearOK := h.tester.Find("Clear selection")
	if !countOK || !batchOK || !clearOK {
		t.Fatalf("the compact selection bar is incomplete: %q", h.texts())
	}
	if count.X >= batch.X || batch.X+batch.W > clear.X {
		t.Fatalf("selection controls are not ordered on one row: count=%+v batch=%+v clear=%+v", count, batch, clear)
	}
	countCenter := count.Y + count.H/2
	if countCenter != batch.Y+batch.H/2 || countCenter != clear.Y+clear.H/2 {
		t.Fatalf("selection controls are not centered on one row: count=%+v batch=%+v clear=%+v", count, batch, clear)
	}
	if clear.W != 34 || clear.H != 26 {
		t.Fatalf("clear selection is not a compact icon: %+v", clear)
	}
}

func TestBatchSelectionBarStaysVisibleWhenEmpty(t *testing.T) {
	h, _ := historyHarness(t)
	h.app.commitSelectionMode = true
	h.refresh()

	if !h.tester.HasText("0 selected") {
		t.Fatalf("empty batch mode hid its selection count: %q", h.texts())
	}
	batch, found := h.tester.AccessNamed("Batch actions")
	if !found || !batch.Disabled {
		t.Fatalf("batch actions are enabled without selected commits: %+v, found=%v", batch, found)
	}
	clear, found := h.tester.AccessNamed("Clear selection")
	if !found || clear.Disabled {
		t.Fatalf("clear selection is unavailable without selected commits: %+v, found=%v", clear, found)
	}
	h.app.selectedCommit = 1
	if err := h.tester.Click("Clear selection"); err != nil {
		t.Fatal(err)
	}
	h.tester.Frame()
	if h.app.commitSelectionMode || len(h.app.commitSelection) != 0 {
		t.Fatal("cancel at zero did not exit batch mode and discard its selection state")
	}
	if h.app.selectedCommit != 1 {
		t.Fatal("cancel moved the commit-detail selection")
	}
	if h.tester.HasText("0 selected") {
		t.Fatal("cancel left the batch-selection bar visible")
	}
}
