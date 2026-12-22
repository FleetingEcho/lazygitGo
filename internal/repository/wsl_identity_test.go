package repository

import (
	"context"
	"os"
	"os/exec"
	"runtime"
	"slices"
	"strings"
	"testing"
)

func TestParseWSLPath(t *testing.T) {
	for _, test := range []struct {
		path, distribution, directory string
		ok                            bool
	}{
		{`\\wsl.localhost\Ubuntu\home\me\my repo`, "Ubuntu", "/home/me/my repo", true},
		{`//WSL$/Debian/srv/repo/`, "Debian", "/srv/repo", true},
		{`\\wsl.localhost\Ubuntu`, "Ubuntu", "/", true},
		{`\\wsl.localhost\`, "", "", false},
		{`\\server\share\repo`, "", "", false},
		{`C:\work\repo`, "", "", false},
		{`/home/me/repo`, "", "", false},
	} {
		distribution, directory, ok := parseWSLPath(test.path)
		if distribution != test.distribution || directory != test.directory || ok != test.ok {
			t.Errorf("parseWSLPath(%q) = %q, %q, %v", test.path, distribution, directory, ok)
		}
	}
}

func TestWSLCommandRouting(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows only")
	}
	cmd := exec.Command("git", "status", "--", "a b")
	cmd.Dir = "\\\\wsl.localhost\\Ubuntu\\home\\me\\my repo"
	cmd.Env = []string{"GIT_LITERAL_PATHSPECS=1", "HOME=C:/Windows"}
	routeWSLGit(cmd)
	want := []string{"wsl.exe", "--distribution", "Ubuntu", "--cd", "/home/me/my repo", "--exec", "env", "LC_ALL=C", "GIT_TERMINAL_PROMPT=0", "GIT_LITERAL_PATHSPECS=1", "git", "status", "--", "a b"}
	if !slices.Equal(cmd.Args, want) {
		t.Fatalf("got %q", cmd.Args)
	}
	if got := wslRevParsePaths(cmd.Dir, "/home/me/my repo\n"); got != cmd.Dir+"\n" {
		t.Fatalf("root %q", got)
	}
}

func TestWSLOpen(t *testing.T) {
	path := os.Getenv("TEST_WSL_REPO")
	if path == "" {
		t.Skip("set TEST_WSL_REPO to a WSL repository")
	}
	ctx := context.Background()
	session, err := (Opener{}).Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	s := session.(*gitSession)
	name, email, err := s.UserIdentity(ctx)
	if err != nil {
		t.Fatal(err)
	}
	snap, err := s.Snapshot(ctx)
	t.Log(snap.Root, snap.Branch, name, email, snap.Warnings)
	if err != nil {
		t.Fatal(err)
	}
	if !isWSLDir(snap.Root) {
		t.Fatalf("unexpected root %q", snap.Root)
	}
	distro, dir, _ := parseWSLPath(path)
	for key, got := range map[string]string{"user.name": name, "user.email": email} {
		out, err := exec.Command("wsl.exe", "-d", distro, "--cd", dir, "--exec", "git", "config", "--default", "", "--get", key).Output()
		if err != nil || strings.TrimSpace(string(out)) != got {
			t.Errorf("%s: got %q, WSL returned %q (%v)", key, got, out, err)
		}
	}
}
