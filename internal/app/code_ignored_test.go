package app

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"testing"
)

func TestIgnoredFilesAndFoldersAreListedAndOpenedLazily(t *testing.T) {
	root := t.TempDir()
	run := func(args ...string) {
		t.Helper()
		if out, err := exec.Command("git", append([]string{"-C", root}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	run("init", "-q")
	write := func(name, content string) {
		t.Helper()
		full := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(".gitignore", ".env\n.venv/\n.cache/\n")
	write(".env", "A=1\n")
	write(".venv/bin/python", "x")
	write(".venv/lib/site.py", "x")
	write("src/main.py", "print(1)\n")
	run("add", ".gitignore", "src/main.py")

	files, directories := listCodeIgnored(root)
	if !reflect.DeepEqual(files, []string{".env"}) || !reflect.DeepEqual(directories, []string{".venv"}) {
		t.Fatalf("ignored files %v, folders %v; want [.env] and [.venv]", files, directories)
	}

	h := menuTestApp(t)
	h.app.snapshot.Root = root
	h.app.code.files = []string{".gitignore", "src/main.py"}
	h.app.code.ignoredFiles = files
	h.app.code.ignoredDirs = map[string]bool{".venv": false}
	h.app.syncCodeTree()
	has := func(path string) bool {
		for _, row := range h.app.code.rows {
			if row.path == path {
				return true
			}
		}
		return false
	}
	if !has(".env") || !has(".venv") || has(".venv/bin") {
		t.Fatalf("the tree must show .env and a folded .venv: %+v", h.app.code.rows)
	}
	h.app.toggleFileTreeDirectory(codeFileTreeScope, ".venv")
	h.app.syncCodeTree()
	if !has(".venv/bin") || !has(".venv/lib") {
		t.Fatalf("opening .venv did not list its folders: %+v", h.app.code.rows)
	}
	for _, file := range h.app.code.files {
		if file == ".env" {
			t.Fatal("ignored files must stay out of the search list")
		}
	}
}
