package app

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/sshintegration"
	"github.com/FleetingEcho/lazygitGo/internal/sshworkspace"
	"github.com/FleetingEcho/lazygitGo/internal/workspace"
)

func TestRemoteSearchIndexRealOpenSSH(t *testing.T) {
	server := sshintegration.Start(t)
	connector, err := sshworkspace.NewConnector(server.SecretStore, filepath.Join(t.TempDir(), "known_hosts"), func(sshworkspace.HostKeyInfo) (bool, error) { return true, nil })
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 60*time.Second)
	defer cancel()
	client, err := connector.Connect(ctx, server.Profile)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	root := t.TempDir()
	write := func(name, content string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(filepath.Join(root, name)), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, name), []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("子 目录/it's here.go", "needle one\n")
	write("-dash.txt", "needle two\n")
	write("other.txt", "nothing to see\n")
	write("tiny", "x")
	if out, err := exec.Command("git", "-C", root, "init", "-q").CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}

	a := newApp(fakeOpener{})
	a.pathUserData, a.pathCache = t.TempDir(), t.TempDir()
	a.state = stateReady
	a.location = workspace.Location{Kind: workspace.SSH, Root: root, ProfileID: server.Profile.ID}
	a.snapshot.Root = root
	a.plainRemote = &plainRemoteFolder{client: client, root: root}
	a.workspaceTab = sectionCode
	updates := newUpdates()
	a.update = updates.update
	defer a.repositoryWork.Cancel()
	a.code.searchIndexWanted = true
	a.requestCodeFiles()
	for a.code.filesLoading || a.code.searchIndex.busy {
		updates.waitForUpdate(t)
	}
	if state := a.code.searchIndex; state.status != codeSearchIndexReady || state.documents != 3 {
		t.Fatalf("index status=%d documents=%d err=%q", state.status, state.documents, state.err)
	}

	search := func(query string, want ...string) {
		t.Helper()
		a.code.searchQuery = query
		a.beginCodeSearch()
		for a.code.searchRunning {
			updates.waitForUpdate(t)
		}
		var got []string
		for _, match := range a.code.searchResults {
			got = append(got, match.Path)
		}
		slices.Sort(got)
		if a.code.searchError != "" || a.code.searchBackend != workspaceSearchBackendFlit || !slices.Equal(got, want) {
			t.Fatalf("search %q = %q backend=%d err=%q", query, got, a.code.searchBackend, a.code.searchError)
		}
	}
	search("needle", "-dash.txt", "子 目录/it's here.go")
	// Changed, new and deleted files, none of them indexed yet.
	write("other.txt", "a needle appeared\n")
	write("new.txt", "needle three\n")
	if err := os.Remove(filepath.Join(root, "-dash.txt")); err != nil {
		t.Fatal(err)
	}
	a.requestCodeFiles()
	for a.code.filesLoading {
		updates.waitForUpdate(t)
	}
	search("needle", "new.txt", "other.txt", "子 目录/it's here.go")

	// The index is there again after a restart, with the changes patched in.
	reopened := &remoteSearchIndex{directory: remoteSearchIndexDirectory(a.pathCache, a.location.String())}
	if !reopened.open() {
		t.Fatal("the saved index did not open")
	}
	defer reopened.close()
	kept, ok, _ := reopened.narrow(ctx, client, root, a.code.files, workspaceSearchOptions{Query: "appeared"})
	if !ok || !slices.Contains(kept, "other.txt") || slices.Contains(kept, "new.txt") || slices.Contains(kept, "子 目录/it's here.go") {
		t.Fatalf("narrowed to %q ok=%v", kept, ok)
	}
	if keys := codeSearchIndexKeysFor(a.location.String()); len(keys) != 1 || keys[0] != filepath.Base(reopened.directory) {
		t.Fatalf("cache cleanup keys %q do not name %q", keys, reopened.directory)
	}
}
