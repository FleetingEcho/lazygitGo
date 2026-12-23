package container

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// A remote current context is remembered with its containers and passed to the
// engine; a local one is left to follow whatever is current.
func TestPlaces(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the stand-in engine is a shell script")
	}
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	write := func(endpoint string) {
		script := "#!/bin/sh\n" +
			"[ \"$1\" = context ] && { printf 'box\\ttrue\\t" + endpoint + "\\n-x\\tfalse\\ty\\n'; exit 0; }\n" +
			"[ \"$1\" = --context ] && { [ \"$3\" = ps ] && printf 'a\\tfar\\ti\\tUp\\n'; exit 0; }\n" +
			"[ \"$1\" = ps ] && printf 'b\\tnear\\ti\\tUp\\n'; exit 0\n"
		if err := os.WriteFile(filepath.Join(dir, Docker), []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	path := filepath.Join(dir, Docker)
	write("ssh://me@server")
	got := places(context.Background(), Docker, path)
	if len(got) != 1 || got[0] != (Place{Engine: Docker, Context: "box", Current: true, Remote: true}) {
		t.Fatalf("places: %+v", got)
	}
	found, err := list(context.Background(), Docker, path, remoteCurrent(context.Background(), Docker, path))
	if err != nil || len(found) != 1 || found[0].Name != "far" || found[0].Context != "box" {
		t.Errorf("a remote current context: %+v, %v", found, err)
	}
	write("unix:///var/run/docker.sock")
	if place := remoteCurrent(context.Background(), Docker, path); place != "" {
		t.Errorf("a local context was remembered: %q", place)
	}
	for address, remote := range map[string]bool{
		"ssh://core@127.0.0.1:49425/run/podman.sock": false,
		"tcp://10.0.0.2:2375":                        true,
		"npipe:////./pipe/docker_engine":             false,
	} {
		if remoteAddress(address) != remote {
			t.Errorf("%s: remote = %v", address, !remote)
		}
	}
}
