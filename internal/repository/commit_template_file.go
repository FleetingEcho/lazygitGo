package repository

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// CommitTemplateFile is the template file of one configuration.
type CommitTemplateFile struct {
	// Configured says commit.template names it. Otherwise Path is where a new
	// one goes, and Content what is there already.
	Configured bool
	Path       string
	Content    string
}

// CommitTemplateFileSession edits the files commit.template names: the
// repository's own, or the user's for all repositories.
type CommitTemplateFileSession interface {
	CommitTemplateFile(ctx context.Context, everywhere bool) (CommitTemplateFile, error)
	// SaveCommitTemplate writes the file and has commit.template name it.
	SaveCommitTemplate(ctx context.Context, everywhere bool, content string) error
	// DropCommitTemplate takes commit.template away and leaves the file.
	DropCommitTemplate(ctx context.Context, everywhere bool) error
}

const everywhereCommitTemplate = "~/.gitmessage"

func templateScope(everywhere bool) string {
	if everywhere {
		return "--global"
	}
	return "--local"
}

func (s *gitSession) configText(ctx context.Context, args ...string) (string, error) {
	command, err := s.commandContext(ctx, append([]string{"git"}, args...))
	if err != nil {
		return "", err
	}
	value, err := s.runWithOutputContext(ctx, command.DontLog())
	return strings.TrimRight(value, "\x00"), err
}

func (s *gitSession) CommitTemplateFile(ctx context.Context, everywhere bool) (CommitTemplateFile, error) {
	var file CommitTemplateFile
	name, err := s.configText(ctx, "config", templateScope(everywhere), "--includes", "--null", "--path", "--default", "", "--get", "commit.template")
	if err != nil {
		return file, fmt.Errorf("read commit.template: %w", err)
	}
	file.Configured = name != ""
	switch {
	case name != "":
		file.Path = s.absoluteRemoteOrLocalPath(s.git.RepoPaths.WorktreePath(), name)
	case everywhere:
		// Git finds the home folder, on the machine the repository is on.
		file.Path, err = s.configText(ctx, "-c", "lazygitgo.path="+everywhereCommitTemplate, "config", "--null", "--path", "--get", "lazygitgo.path")
		if err != nil {
			return file, fmt.Errorf("find the home folder: %w", err)
		}
	default:
		// Beside the repository's configuration, which its worktrees share.
		file.Path = s.joinPath(s.git.RepoPaths.RepoGitDirPath(), "commit-template")
	}
	content, err := s.fileService().ReadFile(file.Path)
	if err != nil && !os.IsNotExist(err) {
		return file, fmt.Errorf("read the commit template: %w", err)
	}
	file.Content = strings.ReplaceAll(string(content), "\r\n", "\n")
	return file, nil
}

func (s *gitSession) SaveCommitTemplate(ctx context.Context, everywhere bool, content string) error {
	if strings.TrimSpace(content) == "" {
		return errors.New("the template is empty")
	}
	file, err := s.CommitTemplateFile(ctx, everywhere)
	if err != nil {
		return err
	}
	if !strings.HasSuffix(content, "\n") {
		content += "\n"
	}
	target, err := s.linkedFile(file.Path)
	if err != nil {
		return fmt.Errorf("write the commit template: %w", err)
	}
	mode := os.FileMode(0o644)
	if info, err := s.fileService().Stat(target); err == nil {
		mode = info.Mode().Perm()
	}
	if err := s.fileService().WriteFileAtomic(target, []byte(content), mode); err != nil {
		return fmt.Errorf("write the commit template: %w", err)
	}
	if file.Configured {
		return nil
	}
	name := file.Path
	if everywhere {
		name = everywhereCommitTemplate
	}
	return s.changeTemplateConfig(ctx, templateScope(everywhere), "--replace-all", "commit.template", name)
}

func (s *gitSession) DropCommitTemplate(ctx context.Context, everywhere bool) error {
	return s.changeTemplateConfig(ctx, templateScope(everywhere), "--unset-all", "commit.template")
}

func (s *gitSession) changeTemplateConfig(ctx context.Context, args ...string) error {
	command, err := s.commandContext(ctx, append([]string{"git", "config"}, args...))
	if err != nil {
		return err
	}
	if _, err := s.runWithOutputContext(ctx, command); err != nil {
		return fmt.Errorf("set commit.template: %w", err)
	}
	return nil
}

// linkedFile is the file a symbolic link leads to, so that writing it anew does
// not put a plain file in the link's place, as in a folder of dotfiles.
func (s *gitSession) linkedFile(name string) (string, error) {
	for range 16 {
		info, err := s.fileService().Lstat(name)
		if os.IsNotExist(err) || err == nil && info.Mode()&os.ModeSymlink == 0 {
			return name, nil
		}
		if err != nil {
			return "", err
		}
		target, err := s.fileService().Readlink(name)
		if err != nil {
			return "", err
		}
		dir := filepath.Dir(name)
		if s.sshClient != nil {
			dir = path.Dir(name)
		}
		name = s.absoluteRemoteOrLocalPath(dir, target)
	}
	return "", fmt.Errorf("%s: too many links", name)
}
