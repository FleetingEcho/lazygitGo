package app

import (
	"image/color"
	"testing"

	"github.com/egoist/mygo/ui"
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
