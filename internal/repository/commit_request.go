package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

// CommitRequest is one commit of what is staged.
type CommitRequest struct {
	Summary, Description string
	// Amend replaces the last commit. It always runs the hooks.
	Amend bool
	// SignOff adds a Signed-off-by line with the committer's name, unless the
	// message ends with it already (git commit --signoff).
	SignOff bool
	Skip    HookSkip
}

// CommitRequestSession commits with every option, and keeps what the commits of
// the repository have in common.
type CommitRequestSession interface {
	CommitWith(context.Context, CommitRequest) error
	// SetSignOff keeps in the repository's own configuration whether its commits
	// are signed off. AuthorSource reads it.
	SetSignOff(ctx context.Context, on bool) error
	// CommitTemplate reads the file that commit.template names.
	CommitTemplate(context.Context) (CommitTemplate, error)
}

// CommitTemplate is Git's commit.template file, ready for a message.
type CommitTemplate struct {
	Summary, Description string
	// Guide is the template's comments, which Git leaves out of the commit.
	Guide string
}

func (s *gitSession) CommitWith(ctx context.Context, request CommitRequest) error {
	if request.Amend && request.Skip != SkipNoHooks {
		return errors.New("an amend runs the hooks")
	}
	return s.commit(ctx, request)
}

func (s *gitSession) SetSignOff(ctx context.Context, on bool) error {
	return s.setLocalConfig(ctx, signOffKey, fmt.Sprint(on))
}

func (s *gitSession) CommitTemplate(ctx context.Context) (CommitTemplate, error) {
	read := func(args ...string) (string, error) {
		command, err := s.commandContext(ctx, append([]string{"git", "config", "--null", "--default", ""}, args...))
		if err != nil {
			return "", err
		}
		value, err := s.runWithOutputContext(ctx, command.DontLog())
		return strings.TrimRight(value, "\x00"), err
	}
	// Git expands a leading ~ itself, on the machine the repository is on.
	name, err := read("--path", "--get", "commit.template")
	if err != nil || name == "" {
		return CommitTemplate{}, err
	}
	content, err := s.fileService().ReadFile(s.absoluteRemoteOrLocalPath(s.git.RepoPaths.WorktreePath(), name))
	if err != nil {
		return CommitTemplate{}, fmt.Errorf("read the commit template: %w", err)
	}
	comment, err := read("--get", "core.commentchar")
	if err != nil {
		return CommitTemplate{}, err
	}
	if comment == "" || comment == "auto" {
		comment = "#"
	}
	return parseCommitTemplate(string(content), comment), nil
}

// parseCommitTemplate takes the comments out. The first line is the summary,
// unless a blank one was left before it to write the summary on.
func parseCommitTemplate(content, comment string) CommitTemplate {
	var template CommitTemplate
	var lines, guide []string
	for line := range strings.Lines(strings.ReplaceAll(content, "\r\n", "\n")) {
		line = strings.TrimSuffix(line, "\n")
		if text, ok := strings.CutPrefix(line, comment); ok {
			guide = append(guide, strings.TrimPrefix(text, " "))
			continue
		}
		lines = append(lines, line)
	}
	template.Guide = strings.TrimSpace(strings.Join(guide, "\n"))
	if len(lines) == 0 {
		return template
	}
	if strings.TrimSpace(lines[0]) != "" {
		template.Summary = lines[0]
	}
	template.Description = strings.Trim(strings.Join(lines[1:], "\n"), "\n")
	if strings.TrimSpace(template.Description) == "" {
		template.Description = ""
	}
	return template
}
