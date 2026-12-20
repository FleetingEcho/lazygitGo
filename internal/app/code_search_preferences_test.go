package app

import (
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

func TestZoektPreferenceDefaultsOnAndNormalizesDisabledRoots(t *testing.T) {
	root := cacheTestRepository(t, t.TempDir(), "repo")
	a := newApp(nil)
	a.snapshot.Root = root
	if !a.zoektCodeSearchEnabled() {
		t.Fatal("a repository with no stored preference must enable Flit by default")
	}
	disabled := normalizeZoektDisabledRepositories([]string{root, root, ""})
	if len(disabled) != 1 || disabled[0] != root {
		t.Fatalf("normalized disabled roots = %v, want only %q", disabled, root)
	}
	// Search needs the index: an opt-out saved by an earlier version is ignored.
	a.settings.ZoektDisabledRepositories = disabled
	if !a.zoektCodeSearchEnabled() {
		t.Fatal("an old opt-out still disables the index")
	}
}

func TestZoektPreferenceCancelsSameRepositoryBuildersAcrossTabs(t *testing.T) {
	s, _, _ := newShellTester(t, repository.Snapshot{})
	const shared = "/work/shared-zoekt-repo"
	first := readyShellTab(s, shared)
	second := readyShellTab(s, shared)
	unrelated := readyShellTab(s, "/work/unrelated-zoekt-repo")
	root := first.app.currentZoektRepositoryRoot()
	s.activeApp().settings.ZoektDisabledRepositories = []string{root}

	firstCancelled, secondCancelled, unrelatedCancelled := 0, 0, 0
	first.app.code.searchIndex.cancel = func() { firstCancelled++ }
	second.app.code.searchIndex.cancel = func() { secondCancelled++ }
	unrelated.app.code.searchIndex.cancel = func() { unrelatedCancelled++ }

	s.activeApp().onZoektPreferenceChanged(root)
	if firstCancelled != 1 || secondCancelled != 1 || unrelatedCancelled != 0 {
		t.Fatalf("builder cancellation across tabs = same(%d,%d), unrelated %d", firstCancelled, secondCancelled, unrelatedCancelled)
	}
	for _, tab := range []*tab{first, second} {
		if len(tab.app.settings.ZoektDisabledRepositories) != 1 || tab.app.settings.ZoektDisabledRepositories[0] != root {
			t.Errorf("same-repository tab did not receive disabled preference: %+v", tab.app.settings.ZoektDisabledRepositories)
		}
	}
}
