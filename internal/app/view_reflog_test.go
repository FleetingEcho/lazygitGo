//go:build uiport

package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// Reflog can contain several identical reset entries recorded in the same
// second. They must still be separate list rows: sharing a key also shares
// hover and pressed state, which lights every duplicate at once.
func TestDuplicateReflogEntriesHaveDistinctRowIdentity(t *testing.T) {
	a := newApp(nil)
	entry := repository.Commit{
		Hash:          "c330bf9f",
		ShortHash:     "c330bf9f",
		Subject:       "reset: moving to HEAD",
		UnixTimestamp: 1_700_000_000,
	}
	a.snapshot.Reflog = []repository.Commit{entry, entry}

	first := a.reflogList.Key(0)
	second := a.reflogList.Key(1)
	if first == second {
		t.Fatalf("duplicate reflog rows share identity %v, so their hover state is shared", first)
	}
}

func TestReflogRowIdentitySurvivesEarlierInsert(t *testing.T) {
	a := newApp(nil)
	entry := repository.Commit{Hash: "c330bf9f", ShortHash: "c330bf9f", Subject: "reset: moving to HEAD", UnixTimestamp: 1_700_000_000}
	a.snapshot.Reflog = []repository.Commit{entry, entry}
	first, second := a.reflogList.Key(0), a.reflogList.Key(1)

	a.snapshot.Reflog = append([]repository.Commit{{Hash: "feedface", Subject: "different operation", UnixTimestamp: 1_800_000_000}}, a.snapshot.Reflog...)
	if first != a.reflogList.Key(1) || second != a.reflogList.Key(2) {
		t.Fatalf("reflog identities moved when a different entry was prepended: first=%v/%v second=%v/%v",
			first, a.reflogList.Key(1), second, a.reflogList.Key(2))
	}
}

func reflogHarness(t *testing.T) (*harness, *callRecorder) {
	t.Helper()
	h, calls := menuTestAppWithCalls(t)
	h.app.snapshot.Reflog = []repository.Commit{
		{Hash: "feedface", ShortHash: "feedfac", Subject: "reset: moving to HEAD", UnixTimestamp: time.Now().Add(-time.Hour).Unix()},
		{Hash: "cafebabe", ShortHash: "cafebab", Subject: "checkout: moving to main", UnixTimestamp: time.Now().Add(-2 * time.Hour).Unix()},
	}
	h.app.selectedReflog = 0
	h.app.workspaceTab = sectionReflog
	h.tester.Frame()
	return h, calls
}

func TestReflogMenuOffersRecoveryActions(t *testing.T) {
	h, _ := reflogHarness(t)
	h.rightClick(t, "reset: moving to HEAD")
	h.requireMenuLabels(t,
		"Copy commit hash",
		"Checkout commit (detached)",
		"Create a branch here",
		"Soft reset here",
		"Mixed reset here",
		"Hard reset here",
	)
}

func TestReflogCheckoutConfirmsAndDetaches(t *testing.T) {
	h, calls := reflogHarness(t)
	h.app.snapshot.Files = nil // a dirty tree stops at the uncommitted-changes warning instead
	h.rightClick(t, "reset: moving to HEAD")
	h.chooseMenuItem(t, "Checkout commit (detached)")
	if h.app.confirm == nil {
		t.Fatal("detached checkout asked no confirmation")
	}
	if err := h.tester.Click("Checkout commit"); err != nil {
		t.Fatal(err)
	}
	h.waitFor(t, "the reflog commit to be checked out", func() bool {
		return calls.has("checkout-commit:feedface")
	})
}

func TestReflogCanCreateBranchAtEntry(t *testing.T) {
	h, calls := reflogHarness(t)
	h.rightClick(t, "checkout: moving to main")
	h.chooseMenuItem(t, "Create a branch here")
	if !h.app.showCommitBranchForm || h.app.commitBranchCommit.Hash != "cafebabe" {
		t.Fatalf("branch form targets %#v, want cafebabe", h.app.commitBranchCommit)
	}
	h.app.commitBranchName = "recovered"
	h.tester.Frame()
	if err := h.tester.Click("Create and checkout"); err != nil {
		t.Fatal(err)
	}
	h.tester.Frame()
	if err := h.tester.Click("Create branch"); err != nil {
		t.Fatal(err)
	}
	h.waitFor(t, "the recovery branch to be created", func() bool {
		return calls.has("branch:recovered:cafebabe") && calls.has("checkout:recovered")
	})
}

func TestReflogMixedResetUsesSelectedEntry(t *testing.T) {
	h, calls := reflogHarness(t)
	if err := h.tester.Click("Mixed reset to reflog commit"); err != nil {
		t.Fatal(err)
	}
	h.tester.Frame()
	if h.app.confirm == nil {
		t.Fatal("mixed reset asked no confirmation")
	}
	if err := h.tester.Click("Mixed reset"); err != nil {
		t.Fatal(err)
	}
	h.waitFor(t, "the branch to be reset", func() bool {
		return calls.has("reset-mixed:feedface")
	})
}

// Reflog entries are all the same height with a gap between them: a long
// message is cut with an ellipsis instead of wrapping onto more lines, and its
// whole text is the row's tooltip.
func TestReflogRowsKeepOneHeightWithAGap(t *testing.T) {
	h, _ := reflogHarness(t)
	long := "checkout: moving from bc4b50f817a0b82393a872f96b04a77f769ae929 to aa331e52b8a0e5da03c59ee6b9bd1d2a9073618c"
	h.app.snapshot.Reflog = append([]repository.Commit{
		{Hash: "aa331e52", ShortHash: "aa331e5", Subject: long, UnixTimestamp: time.Now().Unix()},
	}, h.app.snapshot.Reflog...)
	h.tester.Frame()
	h.tester.Frame()

	var rows []ui.Rect
	for _, subject := range []string{long, "reset: moving to HEAD", "checkout: moving to main"} {
		info, ok := h.tester.AccessByRole(ui.RoleListItem, subject)
		if !ok {
			t.Fatalf("no reflog row for %q", subject)
		}
		rows = append(rows, info.Bounds)
	}
	for _, row := range rows[1:] {
		if row.H != rows[0].H {
			t.Errorf("row heights differ: %v and %v", rows[0].H, row.H)
		}
	}
	for i := 1; i < len(rows); i++ {
		if gap := rows[i].Y - (rows[i-1].Y + rows[i-1].H); gap < 4 {
			t.Errorf("gap between rows %d and %d = %v, want at least 4", i-1, i, gap)
		}
	}
	if !h.tester.HasText(long) {
		t.Error("the long reflog message is not drawn")
	}
}
