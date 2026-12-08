package app

import (
	"fmt"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// harness drives an app in a tester window, running the app's updates on the
// test goroutine as MyGo's Window.Update runs them on the UI loop.
type harness struct {
	app     *app
	tester  *ui.Tester
	updates *updates
}

// settle runs the updates queued so far, building a frame each time, until
// none is left. It also waits for the repository to open, which completes on a
// goroutine a plain drain can miss.
func (h *harness) settle(t *testing.T) {
	t.Helper()
	for range 8 {
		if h.app.state == stateReady && len(h.updates.done) == 0 {
			break
		}
		h.updates.waitForUpdate(t)
		h.app.changed()
	}
	h.refresh()
}

// refresh shows state a test or an update changed directly.
func (h *harness) refresh() {
	if h.app != nil {
		h.app.changed()
	}
	h.tester.Frame()
}

// press presses a key and settles the frame it changed.
func (h *harness) press(t *testing.T, key ui.Key) {
	t.Helper()
	h.refresh()
	h.tester.Key(0, key)
	h.tester.Frame()
	h.settle(t)
}

// rightClick opens the context menu of the element showing label.
func (h *harness) rightClick(t *testing.T, label string) {
	t.Helper()
	r, found := h.tester.Find(label)
	// A list row, when one has the name: the same text also shows in titles
	// and notices.
	if row, ok := h.tester.AccessByRole(ui.RoleListItem, label); ok {
		r, found = row.Bounds, true
	}
	if !found {
		t.Fatalf("no row shows %q", label)
	}
	h.tester.RightClickAt(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
	h.tester.Frame()
	h.settle(t)
}

func (h *harness) texts() []string { return h.tester.Texts() }

// waitFor runs updates and builds frames until cond holds.
func (h *harness) waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for !cond() {
		if !time.Now().Before(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		h.updates.waitForUpdate(t)
		h.refresh()
	}
}

// requireClean fails the test when the view read signals once, made effects
// that follow nothing, or wrote signals while it was being made.
func requireClean(t *testing.T, tt *ui.Tester) {
	t.Helper()
	if found := tt.Untracked(); len(found) > 0 {
		t.Errorf("untracked signal reads: %v", found)
	}
	if found := tt.StaticEffects(); len(found) > 0 {
		t.Errorf("effects that follow nothing: %v", found)
	}
	if found := tt.OwnedWrites(); len(found) > 0 {
		t.Errorf("signals written by a view: %v", found)
	}
}

func saveScreenshot(t *testing.T, dir, name string, tt *ui.Tester) {
	t.Helper()
	tt.Frame()
	path := filepath.Join(dir, name+".png")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, tt.Image()); err != nil {
		t.Fatal(err)
	}
}

// menuTestApp opens a repository with files and branches.
func menuTestApp(t *testing.T) *harness {
	t.Helper()
	h, _ := menuTestAppWithCalls(t)
	return h
}

// menuTestAppWithCalls opens the menu fixture and returns what its session was
// asked to do.
func menuTestAppWithCalls(t *testing.T) (*harness, *callRecorder) {
	t.Helper()
	calls := &callRecorder{}
	a := newApp(fakeOpener{calls: calls, result: openResult{snapshot: repository.Snapshot{
		Root:     "/work/project",
		Branch:   "main",
		HeadHash: "c2c2c2c2",
		Files: []repository.File{
			{Path: "one.txt", Status: "M ", Staged: true, Tracked: true},
			{Path: "two.txt", Status: "??", Unstaged: true, Added: true},
		},
		Branches: []repository.Branch{
			{Name: "main", DisplayName: "main (local)", Head: true, Subject: "Native history", UpstreamRemote: "origin", UpstreamBranch: "main", Ahead: "?", Behind: "?"},
			{Name: "feature", DisplayName: "feature", Subject: "Desktop work"},
		},
		Commits: []repository.Commit{
			{Hash: "c2c2c2c2", ShortHash: "c2c2c2c", Subject: "Second commit", AuthorName: "Ada", AuthorEmail: "ada@example.com", Parents: []string{"c1c1c1c1"}},
			{Hash: "c1c1c1c1", ShortHash: "c1c1c1c", Subject: "Initial commit", AuthorName: "Ada", AuthorEmail: "ada@example.com"},
		},
		Reflog: []repository.Commit{
			{Hash: "c2c2c2c2", ShortHash: "c2c2c2c", Subject: "checkout: moving from feature to main", AuthorName: "Ada", AuthorEmail: "ada@example.com"},
		},
		Remotes: []repository.Remote{
			{Name: "origin", URLs: []string{"git@example.com:team/project.git"}, Branches: []repository.RemoteBranch{{Name: "main", RemoteName: "origin"}, {Name: "feature/menus", RemoteName: "origin"}}},
		},
		Tags: []repository.Tag{
			{Name: "v2.0.0", Message: "Current release"},
			{Name: "build/interim", Message: "Interim build"},
			{Name: "v1.0.0", Message: "Previous release"},
		},
	}}})
	// Established interaction fixtures retain the pre-Overview landing and
	// numeric section positions. Fresh-profile migration has dedicated tests.
	a.settings.OpenRepositoriesOnOverview = false
	a.settings.SectionOrder = slices.Clone(workspaceSectionIDs)
	// Most navigation fixtures exercise Changes; app startup itself defaults to Code.
	a.workspaceTab = sectionChanges
	h := &harness{app: a, updates: newUpdates()}
	h.tester = ui.NewTester(a.view, 1280, 800)
	a.update = h.updates.update
	a.path = "/work/project"
	h.open(t)
	return h, calls
}

// requireMenuLabels checks that the drawn context menu shows every label of
// want. PopoverMenu draws the menu in the window instead of asking the system
// for one, so its labels show as texts.
func (h *harness) requireMenuLabels(t *testing.T, want ...string) {
	t.Helper()
	texts := h.texts()
	for _, label := range want {
		// An action the commit menu groups in a submenu is not drawn until the
		// group opens; its group being offered is what this can see.
		if group, grouped := commitMenuGroups[label]; grouped && !slices.Contains(texts, label) {
			label = group
		}
		if !slices.Contains(texts, label) {
			t.Errorf("menu missing %q, texts %q", label, texts)
		}
	}
}

// commitMenuGroups names the submenu each commit action sits in, so tests
// reach it as a person does: through the group.
var commitMenuGroups = func() map[string]string {
	groups := map[string][]string{
		"Custom Patch": {"Add all files to Custom Patch", "Review Custom Patch"},
		"Copy": {"Copy commit hash", "Copy short hash", "Copy subject", "Copy commit message",
			"Copy author", "Copy web URL", "Copy patch"},
		"Rewrite history": {"Mark as base commit for rebase", "Cancel marked base commit", "Open Rebase TODO",
			"Edit commit (pause rebase)", "Reword commit", "Change author…", "Reset author to me", "Add co-author…", "Drop commit", "Amend with staged changes",
			"Create fixup commit from staged changes", "Apply fixups from this commit through HEAD",
			"Squash into older commit", "Fixup into older commit", "Move commit toward HEAD",
			"Move commit toward older history"},
		"Reset": {"Undo latest commit and keep changes staged", "Undo latest commit and keep changes unstaged",
			"Soft reset to this commit", "Mixed reset to this commit", "Hard reset to this commit"},
		"Create": {"Create a tag here", "Create a branch here", "Create worktree here", "Export as mailbox patch"},
		"Bisect": {"Mark commit good (bisect)", "Mark commit bad (bisect)", "Skip commit (bisect)",
			"Start bisect from this commit"},
		"Compare": {"Compare commit with HEAD", "Compare first parent with commit"},
	}
	out := map[string]string{}
	for group, labels := range groups {
		for _, label := range labels {
			out[label] = group
		}
	}
	return out
}()

// menuOffers reports whether the open menu has label, in its submenu when the
// commit menu groups it. It chooses the item to find out, so call it where an
// absent item is the expected answer; the texts alone cannot say, because a
// submenu's items are not drawn until it opens.
func (h *harness) menuOffers(label string) bool {
	return chooseMenuPath(h.tester, label) == nil
}

// chooseMenuPath chooses label from the open menu, through its submenu when the
// commit menu groups it in one.
func chooseMenuPath(t *ui.Tester, label string) error {
	group, grouped := commitMenuGroups[label]
	if t.SystemMenu() == nil {
		// A menu drawn in the window: click its item, opening its group first.
		if !clickDrawnItem(t, label) && !(grouped && clickDrawnItem(t, group) && clickDrawnItem(t, label)) {
			return fmt.Errorf("ui: no drawn menu item %q: %q", label, t.Texts())
		}
		return nil
	}
	if err := t.ChooseMenuItem(label); err == nil {
		return nil
	} else if grouped {
		return t.ChooseMenuItem(group, label)
	} else {
		return err
	}
}

// clickDrawnItem clicks the enabled item named label of a menu drawn in the
// window, and reports whether one shows.
func clickDrawnItem(t *ui.Tester, label string) bool {
	for _, info := range t.AccessAll() {
		switch info.Role {
		case ui.RoleMenuItem, ui.RoleMenuItemCheckBox, ui.RoleMenuItemRadio:
			if info.Name == label && info.Bounds.W > 0 && !info.Disabled {
				t.ClickAt(ui.Point{X: info.Bounds.X + info.Bounds.W/2, Y: info.Bounds.Y + info.Bounds.H/2})
				t.Frame()
				return true
			}
		}
	}
	return false
}

// chooseMenuItem chooses the item from the open menu itself, rather than a
// matching button elsewhere in the frame (commit rows also have icon bars).
func (h *harness) chooseMenuItem(t *testing.T, label string) {
	t.Helper()
	if err := chooseMenuPath(h.tester, label); err != nil {
		t.Fatal(err)
	}
	h.tester.Frame()
	h.settle(t)
}

// changesTestApp opens a repository holding files in the Changes section, with
// a recorder the test reads to see what an icon asked the session to do.
func changesTestApp(t *testing.T, files []repository.File) (*harness, *callRecorder) {
	t.Helper()
	return changesTestAppIn(t, files, 1280, 800)
}

// changesTestAppIn is changesTestApp in a window of the given size, for the
// layouts both the default and the minimum window must hold.
func changesTestAppIn(t *testing.T, files []repository.File, width, height int) (*harness, *callRecorder) {
	t.Helper()
	calls := &callRecorder{}
	a := newApp(fakeOpener{result: openResult{snapshot: repository.Snapshot{
		Root:   "/work/project",
		Branch: "main",
		Files:  files,
		Commits: []repository.Commit{
			{Hash: "c1c1c1c1", ShortHash: "c1c1c1c", Subject: "Initial commit", AuthorName: "Ada", AuthorEmail: "ada@example.com"},
		},
	}}, calls: calls})
	a.workspaceTab = sectionChanges
	// The side-by-side resolver is the default pane; these tests cover the
	// plain-markers editor, which the setting still offers.
	a.settings.ConflictResolverOff = true
	h := &harness{app: a, updates: newUpdates()}
	h.tester = ui.NewTester(a.view, float32(width), float32(height))
	a.update = h.updates.update
	a.path = "/work/project"
	h.open(t)
	return h, calls
}

// historyHarness opens the menu fixture on the History section.
func historyHarness(t *testing.T) (*harness, *callRecorder) {
	t.Helper()
	h, calls := menuTestAppWithCalls(t)
	h.app.workspaceTab = sectionHistory
	h.tester.Frame()
	h.settle(t)
	return h, calls
}

// open reads the repository the app's path names, as the picker's field does.
func (h *harness) open(t *testing.T) {
	t.Helper()
	h.tester.Frame()
	h.app.beginOpen()
	h.app.changed()
	h.settle(t)
}

// expectNoConfirmForTest is for the actions that run at once: it fails if one
// still asks, and otherwise lets the action's work start.
func (h *harness) expectNoConfirmForTest(t *testing.T) {
	t.Helper()
	h.tester.Frame()
	if h.app.confirm != nil {
		t.Fatalf("the action asked for a confirmation: %q", h.app.confirm.title)
	}
}

func (h *harness) confirmAttentionForTest(t *testing.T) {
	t.Helper()
	h.waitFor(t, "operation confirmation", func() bool {
		return h.app.confirm != nil && !h.app.actionBusy && !h.app.confirm.disabled
	})
	if h.app.confirm == nil {
		t.Fatal("operation did not ask for confirmation")
	}
	if h.app.actionBusy {
		t.Fatal("operation started before confirmation")
	}
	h.refresh()
	if err := h.tester.Click("Continue"); err != nil {
		t.Fatal(err)
	}
}

// chosenCommit reports the commit a test's detail view shows, read again after
// every change as the pages' own choosers are.
func chosenCommit(commit *repository.Commit) func() (repository.Commit, bool) {
	return func() (repository.Commit, bool) { return *commit, true }
}

// dragTo moves the pointer by dy from (x, y) with the button held, one frame
// per move, then releases it.
func dragTo(t *testing.T, tester *ui.Tester, x, y, dx, dy float32) {
	t.Helper()
	tester.Press(ui.Point{X: x, Y: y}, 0)
	tester.MoveTo(ui.Point{X: x + dx, Y: y + dy})
	tester.Frame()
	tester.Release(ui.Point{X: x + dx, Y: y + dy})
	tester.Frame()
}

// dragVerticalPaneGrip uses the visible, accessible sash in the measured
// pane. Header text bounds and independently rounded list geometry make a
// synthetic edge point miss the native splitter at different font metrics.
func dragVerticalPaneGrip(t *testing.T, tester *ui.Tester, pane ui.Rect, dividerY, deltaY float32) {
	t.Helper()
	closest := math.Inf(1)
	var grip ui.Rect
	found := false
	for _, info := range tester.AccessAll() {
		bounds := info.Bounds
		if info.Name != tr("Drag to resize") || info.Offscreen || bounds.W <= bounds.H ||
			bounds.X+bounds.W/2 < pane.X || bounds.X+bounds.W/2 > pane.X+pane.W {
			continue
		}
		distance := math.Abs(float64(bounds.Y + bounds.H/2 - dividerY))
		if distance < closest {
			closest = distance
			grip = bounds
			found = true
		}
	}
	if !found {
		t.Fatalf("no vertical pane grip for %+v at Y=%v", pane, dividerY)
	}
	dragTo(t, tester, grip.X+grip.W/2, grip.Y+grip.H/2, 0, deltaY)
}

// newLiveShell builds the tabbed window on a repository that can change.
func newLiveShell(t *testing.T, opener repositoryOpener) (*shell, *ui.Tester, *updates) {
	t.Helper()
	s := newShell(opener)
	s.settings = legacyWorkflowPreferences(s.settings)
	s.pathUserData = t.TempDir()
	updated := newUpdates()
	s.update = updated.update
	s.invalidate = func() {}
	s.start("")
	tt := ui.NewTester(s.view, 1280, 800)
	tt.Frame()
	if a := s.activeApp(); a != nil && a.historyLoading {
		updated.waitForUpdate(t)
	}
	return s, tt, updated
}

func nestedTreeCommitFiles() []repository.CommitFile {
	return []repository.CommitFile{
		{Path: "README.md", Status: "M"},
		{Path: "src/main.go", Status: "M"},
		{Path: "src/ui/app.go", Status: "A"},
		{Path: "z.txt", Status: "D"},
	}
}

func visibleCommitTreePaths(rows []fileTreeRow) []string {
	paths := make([]string, len(rows))
	for i, row := range rows {
		paths[i] = row.path
	}
	return paths
}

// hasNamed reports whether something on screen has the accessible name, which
// is how a field whose placeholder repeats its label is found.
func (h *harness) hasNamed(name string) bool {
	_, ok := h.tester.AccessNamed(name)
	return ok
}

func requireRect(t *testing.T, tester *ui.Tester, label string) ui.Rect {
	t.Helper()
	r, ok := tester.Find(label)
	if !ok {
		t.Fatalf("missing %q: %q", label, tester.Texts())
	}
	return r
}
