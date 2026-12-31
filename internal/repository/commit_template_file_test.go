package repository

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCommitTemplateFilesAreSavedAndDropped(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(home, ".gitconfig"))
	dir, session := commitRequestRepo(t)
	templates, ctx := session.(CommitTemplateFileSession), context.Background()
	// A link into a folder of dotfiles stays a link.
	dotfile := filepath.Join(home, "dotfiles-message")
	if err := os.WriteFile(dotfile, []byte("old\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(home, ".gitmessage")
	if err := os.Symlink("dotfiles-message", link); err != nil {
		t.Skip(err)
	}
	for _, everywhere := range []bool{true, false} {
		file, err := templates.CommitTemplateFile(ctx, everywhere)
		if err != nil || file.Configured || everywhere && (file.Path != link || file.Content != "old\n") || !everywhere && file.Content != "" {
			t.Fatalf("at first %+v, %v", file, err)
		}
		if err := templates.SaveCommitTemplate(ctx, everywhere, "[KEY-] "); err != nil {
			t.Fatal(err)
		}
		file, err = templates.CommitTemplateFile(ctx, everywhere)
		if err != nil || !file.Configured || file.Content != "[KEY-] \n" {
			t.Errorf("saved as %+v, %v", file, err)
		}
	}
	if got := strings.TrimSpace(gitOutput(t, dir, "config", "--global", "commit.template")); got != "~/.gitmessage" {
		t.Errorf("everywhere's is %q", got)
	}
	if info, err := os.Lstat(link); err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Error("the link was replaced")
	}
	if text, _ := os.ReadFile(dotfile); string(text) != "[KEY-] \n" {
		t.Errorf("the linked file has %q", text)
	}
	if got := gitOutput(t, dir, "status", "--porcelain"); got != "" {
		t.Errorf("the repository's template shows as a change: %q", got)
	}
	if err := templates.DropCommitTemplate(ctx, false); err != nil {
		t.Fatal(err)
	}
	if file, err := templates.CommitTemplateFile(ctx, false); err != nil || file.Configured || file.Content == "" {
		t.Errorf("turned off: %+v, %v", file, err)
	}
	if file, _ := templates.CommitTemplateFile(ctx, true); !file.Configured {
		t.Error("everywhere's went too")
	}
	if templates.SaveCommitTemplate(ctx, false, " \n") == nil {
		t.Error("an empty template was saved")
	}
}
