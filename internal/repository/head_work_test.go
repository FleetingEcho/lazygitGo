package repository

import (
	"bytes"
	"context"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestHeadWork(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	dir, session := newHistoryEditingSession(t)
	s := session.(HeadWorkSession)
	git := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
		var problem bytes.Buffer
		cmd.Stderr = &problem
		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, problem.String())
		}
		return strings.TrimSpace(string(out))
	}
	head := func() string { return git("rev-parse", "HEAD") }
	state := ""
	check := func(what string, unpushed, own int, fork string) HeadWork {
		t.Helper()
		work, changed, err := s.HeadWork(ctx, head(), state)
		if err != nil || !changed {
			t.Fatalf("%s: changed %v, %v", what, changed, err)
		}
		state = work.State
		if len(work.Unpushed) != unpushed || len(work.Own) != own || work.Fork != fork {
			t.Errorf("%s: %d unpushed, %d own, fork %q; want %d, %d, %q", what, len(work.Unpushed), len(work.Own), work.Fork, unpushed, own, fork)
		}
		if work.HasRemote {
			// Git's own answers, asked for one by one.
			if want := strings.Fields(git("rev-list", "HEAD", "--not", "--remotes")); !slices.Equal(work.Unpushed, want) {
				t.Errorf("%s: unpushed %v, Git says %v", what, work.Unpushed, want)
			}
			if want := strings.Fields(git("rev-list", "--branches", "HEAD", "--not", "--remotes")); !slices.Equal(work.Local, want) {
				t.Errorf("%s: local %v, Git says %v", what, work.Local, want)
			}
		}
		if _, changed, err := s.HeadWork(ctx, head(), state); changed || err != nil {
			t.Errorf("%s: read again with nothing moved: %v, %v", what, changed, err)
		}
		return work
	}

	writeHistoryCommit(t, dir, "a", "first", "first")
	base := head()
	if work := check("no remote, on main", 0, 0, ""); work.HasRemote || len(work.Local) > 0 {
		t.Errorf("without a remote: %+v", work)
	}
	git("checkout", "-q", "-b", "topic")
	writeHistoryCommit(t, dir, "b", "second", "second")
	check("no remote, on a topic", 0, 1, base)

	remote := filepath.Join(t.TempDir(), "remote.git")
	git("init", "--bare", remote)
	git("remote", "add", "origin", remote)
	git("push", "-q", "origin", "main")
	check("main pushed", 1, 1, base)
	writeHistoryCommit(t, dir, "c", "third", "third")
	check("one more", 2, 2, base)
	// Pushed under another name, with no upstream set.
	git("push", "-q", "origin", "HEAD:elsewhere")
	check("pushed", 0, 2, base)
	writeHistoryCommit(t, dir, "d", "fourth", "fourth")

	// main goes on, and is merged in: what came with it is not the topic's.
	git("checkout", "-q", "main")
	writeHistoryCommit(t, dir, "m", "on main", "on main")
	git("push", "-q", "origin", "main")
	writeHistoryCommit(t, dir, "n", "main, not pushed", "main, not pushed")
	git("checkout", "-q", "topic")
	git("merge", "-q", "--no-edit", "origin/main")
	work := check("main merged in", 2, 4, base)
	if len(work.Local) != 3 {
		t.Errorf("the unpushed commits of all branches = %v", work.Local)
	}

	// A fork whose main lags behind does not make the others' work the topic's.
	git("update-ref", "refs/remotes/fork/main", base)
	if work := check("a fork behind", 2, 4, base); !slices.Equal(work.Bases, []string{"fork/main", "origin/main"}) {
		t.Errorf("bases = %v", work.Bases)
	}
	git("push", "-q", "origin", "topic:elsewhere")
	check("all pushed", 0, 4, base)
	git("checkout", "-q", "--detach", "main")
	check("detached", 1, 1, git("rev-parse", "origin/main"))
}

func TestHeadWorkBases(t *testing.T) {
	t.Parallel()
	line := func(name, symref, current string) string {
		return name + "\x00abc\x00" + symref + "\x00" + current + "\n"
	}
	for name, c := range map[string]struct {
		refs   string
		want   []string
		remote bool
	}{
		"the remote's HEAD": {line("refs/heads/main", "", "*") + line("refs/remotes/origin/HEAD", "refs/remotes/origin/next", " ") +
			line("refs/remotes/origin/main", "", " ") + line("refs/remotes/origin/next", "", " "), []string{"refs/remotes/origin/next"}, true},
		"a HEAD that is gone": {line("refs/remotes/origin/HEAD", "refs/remotes/origin/old", " ") + line("refs/remotes/origin/main", "", " "),
			[]string{"refs/remotes/origin/main"}, true},
		"a branch that ends in main": {line("refs/remotes/origin/feature/main", "", " ") + line("refs/remotes/origin/master", "", " "),
			[]string{"refs/remotes/origin/master"}, true},
		"a remote with a slash": {line("refs/remotes/team/a/HEAD", "refs/remotes/team/a/main", " ") + line("refs/remotes/team/a/main", "", " "),
			[]string{"refs/remotes/team/a/main"}, true},
		"local only, on main":  {line("refs/heads/main", "", "*") + line("refs/heads/x", "", " "), nil, false},
		"local only, on topic": {line("refs/heads/main", "", " ") + line("refs/heads/x", "", "*"), []string{"refs/heads/main"}, false},
	} {
		if got, remote := headWorkBases(c.refs); !slices.Equal(got, c.want) || remote != c.remote {
			t.Errorf("%s: %v, %v; want %v, %v", name, got, remote, c.want, c.remote)
		}
	}
}
