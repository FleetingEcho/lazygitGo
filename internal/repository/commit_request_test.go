package repository

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/gitignore"
)

func commitRequestRepo(t *testing.T) (string, Session) {
	t.Helper()
	dir := t.TempDir()
	runGit(t, dir, "init", "--initial-branch=main")
	runGit(t, dir, "config", "user.email", "desktop@example.com")
	runGit(t, dir, "config", "user.name", "Desktop")
	runGit(t, dir, "commit", "--allow-empty", "-m", "base")
	session, err := openFullRepositorySessionForTest((Opener{}).Open(context.Background(), dir))
	if err != nil {
		t.Fatal(err)
	}
	return dir, session
}

func TestCommitWithSignsOffOnce(t *testing.T) {
	t.Parallel()
	dir, session := commitRequestRepo(t)
	commits, ctx := session.(CommitRequestSession), context.Background()
	const line = "Signed-off-by: Desktop <desktop@example.com>"
	message := func() string { return strings.TrimSpace(gitOutput(t, dir, "log", "-1", "--format=%B")) }
	for _, skip := range []HookSkip{SkipNoHooks, SkipCheckHooks, SkipAllHooks} {
		if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte{byte('a' + skip)}, 0o600); err != nil {
			t.Fatal(err)
		}
		runGit(t, dir, "add", "a.txt")
		if err := commits.CommitWith(ctx, CommitRequest{Summary: "one", Description: "body", SignOff: true, Skip: skip}); err != nil {
			t.Fatal(err)
		}
		if got := message(); got != "one\n\nbody\n\n"+line {
			t.Errorf("skip %d: message %q", skip, got)
		}
	}
	// The message of an amend has the line already.
	if err := commits.CommitWith(ctx, CommitRequest{Summary: "two", Description: "body\n\n" + line, SignOff: true, Amend: true}); err != nil {
		t.Fatal(err)
	}
	if got := message(); got != "two\n\nbody\n\n"+line {
		t.Errorf("amended to %q", got)
	}
}

func TestSignOffAndTemplateComeWithTheAuthor(t *testing.T) {
	t.Parallel()
	dir, session := commitRequestRepo(t)
	commits, ctx := session.(CommitRequestSession), context.Background()
	runGit(t, dir, "remote", "add", "origin", "https://example.com/a/b.git")
	source := func() AuthorSource {
		t.Helper()
		got, err := session.(interface {
			AuthorSource(context.Context) (AuthorSource, error)
		}).AuthorSource(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if len(got.Remotes) != 1 || got.Name != "Desktop" {
			t.Errorf("author %+v", got)
		}
		return got
	}
	if got := source(); got.SignOff || got.Template != "" {
		t.Errorf("a new repository has %+v", got)
	}
	if template, err := commits.CommitTemplate(ctx); err != nil || template != (CommitTemplate{}) {
		t.Errorf("no template read as %+v, %v", template, err)
	}
	if err := commits.SetSignOff(ctx, true); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "config", "commit.template", "message.txt")
	if err := os.WriteFile(filepath.Join(dir, "message.txt"), []byte("# What changed\n\n# Why\nIssue: \n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := source(); !got.SignOff || got.Template != "message.txt" {
		t.Errorf("configured, it has %+v", got)
	}
	if template, err := commits.CommitTemplate(ctx); err != nil || template != (CommitTemplate{"", "Issue: ", "What changed\nWhy"}) {
		t.Errorf("template %+v, %v", template, err)
	}
	if err := commits.SetSignOff(ctx, false); err != nil {
		t.Fatal(err)
	}
	if source().SignOff {
		t.Error("the sign-off is still on")
	}
}

func TestParseCommitTemplate(t *testing.T) {
	for content, want := range map[string]CommitTemplate{
		"":                                {},
		"# only\n# comments\n":            {Guide: "only\ncomments"},
		"[KEY-] \r\n\r\nWhy:\r\n":         {Summary: "[KEY-] ", Description: "Why:"},
		"\n\nReviewed: \n":                {Description: "Reviewed: "},
		"# type: subject\nfeat: \n\n\n\n": {Summary: "feat: ", Guide: "type: subject"},
	} {
		if got := parseCommitTemplate(content, "#"); got != want {
			t.Errorf("%q: %+v, want %+v", content, got, want)
		}
	}
	if got := parseCommitTemplate("; hint\n#12 \n", ";"); got != (CommitTemplate{Summary: "#12 ", Guide: "hint"}) {
		t.Errorf("another comment character: %+v", got)
	}
}

func TestAddIgnoreTemplatesKeepsTheFileAndHidesFiles(t *testing.T) {
	t.Parallel()
	dir, session := commitRequestRepo(t)
	ignores, ctx := session.(IgnoreTemplateSession), context.Background()
	if rules, err := ignores.IgnoreRules(ctx); err != nil || rules != "" {
		t.Fatalf("no file read as %q, %v", rules, err)
	}
	file := filepath.Join(dir, ".gitignore")
	if err := os.WriteFile(file, []byte("mine\nnode_modules/"), 0o644); err != nil {
		t.Fatal(err)
	}
	var chosen []gitignore.Template
	for _, template := range gitignore.Templates() {
		if template.Name == "Node" || template.Name == "Python" {
			chosen = append(chosen, template)
		}
	}
	for range 2 {
		if err := ignores.AddIgnoreTemplates(ctx, chosen); err != nil {
			t.Fatal(err)
		}
	}
	content, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	text := string(content)
	if !strings.HasPrefix(text, "mine\nnode_modules/\n") || strings.Count(text, "node_modules/") != 1 || strings.Count(text, "### Python") != 1 {
		t.Errorf("the file is now\n%s", text)
	}
	for path, ignored := range map[string]bool{"node_modules/a.js": true, "__pycache__/a.pyc": true, ".env.local": true, ".env.example": false, "main.py": false} {
		if got := gitIgnores(dir, path); got != ignored {
			t.Errorf("%s ignored = %v", path, got)
		}
	}
}

func gitIgnores(dir, path string) bool {
	return exec.Command("git", "-C", dir, "check-ignore", "-q", "--no-index", path).Run() == nil
}
