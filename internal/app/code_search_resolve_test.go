package app

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSearchPathResolverStaysInsideRoot(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	outside := t.TempDir()
	for _, name := range []string{filepath.Join(root, "src", "a.go"), filepath.Join(outside, "secret")} {
		if err := os.MkdirAll(filepath.Dir(name), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, []byte("text"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	links := os.Symlink(outside, filepath.Join(root, "out")) == nil &&
		os.Symlink(filepath.Join(outside, "secret"), filepath.Join(root, "src", "leak")) == nil
	resolver := newSearchPathResolver(root)
	check := func(name string, want bool) {
		t.Helper()
		// Twice: the second answer comes from the remembered directory.
		for range 2 {
			_, info, ok := resolver.resolve(name)
			if got := ok && info != nil; got != want {
				t.Fatalf("resolve(%q) = %v, want %v", name, got, want)
			}
		}
	}
	check("src/a.go", true)
	check("src/missing.go", false)
	check("missing/a.go", false)
	if links {
		check("out/secret", false)
		check("src/leak", false)
	} else {
		t.Log("cannot make symbolic links here; the escapes were not checked")
	}
}
