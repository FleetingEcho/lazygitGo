package container

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// A given path wins while it works, and detection takes over when it does not.
func TestGivenEnginePath(t *testing.T) {
	dir := t.TempDir()
	t.Cleanup(func() { SetPath(Docker, "") })
	command := filepath.Join(dir, commandName(Docker))
	if _, err := CheckPath(Docker, dir); !errors.Is(err, ErrPathEmptyFolder) {
		t.Errorf("an empty folder: %v", err)
	}
	if _, err := CheckPath(Docker, "docker"); !errors.Is(err, ErrPathMissing) {
		t.Errorf("a bare name: %v", err)
	}
	if err := os.WriteFile(command, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, entry := range []string{dir, command, `"` + command + `"`} {
		SetPath(Docker, entry)
		if found, ok := Find(Docker); !ok || found != command {
			t.Errorf("given %q: %q, %v", entry, found, ok)
		}
	}
	SetPath(Docker, filepath.Join(dir, "gone"))
	found, ok := Find(Docker)
	detected, detectedOK := Detect(Docker)
	if found != detected || ok != detectedOK {
		t.Errorf("a path that is gone: %q, %v; detected %q, %v", found, ok, detected, detectedOK)
	}
}
