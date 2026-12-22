package app

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

func TestWSLCodeSearch(t *testing.T) {
	root := os.Getenv("TEST_WSL_REPO")
	if root == "" {
		t.Skip("set TEST_WSL_REPO to a WSL repository")
	}
	distro, dir, _ := repository.WSLLocation(root)
	in := func(line string) {
		if out, err := hidden(exec.Command("wsl.exe", "--distribution", distro, "--cd", dir, "--exec", "sh", "-c", line)).CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
	}
	t.Cleanup(func() { in("rm -rf search-test") })
	in(`mkdir -p 'search-test/a dir' && cd search-test && echo needle-one >'a dir/été file' && echo needle-two >-dash && ` +
		`printf 'needle\0bin' >nul && ln -s ./-dash link && head -c 9000000 /dev/zero | tr '\0' x >big && echo needle-hard >h1 && ln h1 h2`)
	paths := []string{"search-test/a dir/été file", "search-test/-dash", "search-test/nul", "search-test/link", "search-test/big",
		"search-test/h1", "search-test/h2", "search-test/gone"}
	ctx := context.Background()

	// Times must agree with the share's, or every file looks changed.
	stats, err := repository.WSLStat(ctx, root, paths)
	if err != nil {
		t.Fatal(err)
	}
	if len(stats) != 6 {
		t.Fatalf("%d regular files: %v", len(stats), stats)
	}
	for name, file := range stats {
		info, err := os.Stat(filepath.Join(root, filepath.FromSlash(name)))
		if err != nil || info.Size() != file.Size || !info.ModTime().Equal(file.ModTime) {
			t.Fatalf("%s: share %d %v, WSL %d %v", name, info.ModTime().UnixNano(), err, file.ModTime.UnixNano(), file.Size)
		}
	}

	index := filepath.Join(t.TempDir(), "index")
	if _, err := buildCodeSearchIndex(ctx, root, paths, nil, index); err != nil {
		t.Fatal(err)
	}
	live, err := openLiveFlit(ctx, ctx, index, root, paths, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer live.close()
	search := func() string {
		found, err := live.search(ctx, paths, workspaceSearchOptions{Query: "needle", IndexDirectory: index}, 100)
		if err != nil {
			t.Fatal(err)
		}
		var names []string
		for _, match := range found {
			names = append(names, strings.TrimPrefix(match.Path, "search-test/"))
		}
		sort.Strings(names)
		return strings.Join(names, ",")
	}
	if got := search(); got != "-dash,a dir/été file,h1,h2" {
		t.Fatal(got)
	}
	info, err := inspectCodeSearchIndex(ctx, root, paths, nil, index)
	if err != nil || info.status != codeSearchIndexReady {
		t.Fatal(info.status, err)
	}
	in("echo changed >search-test/-dash")
	if info, err = inspectCodeSearchIndex(ctx, root, paths, nil, index); err != nil || info.status == codeSearchIndexReady {
		t.Fatal("a changed file left the index current", err)
	}
	if got := search(); got != "a dir/été file,h1,h2" {
		t.Fatal(got)
	}
}
