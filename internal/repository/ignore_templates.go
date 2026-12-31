package repository

import (
	"context"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/FleetingEcho/lazygitGo/internal/gitignore"
)

// IgnoreTemplateSession adds ready rules to the .gitignore at the root.
type IgnoreTemplateSession interface {
	// IgnoreRules is the .gitignore's content, "" when there is none.
	IgnoreRules(context.Context) (string, error)
	// AddIgnoreTemplates adds the templates' rules that the file lacks.
	AddIgnoreTemplates(context.Context, []gitignore.Template) error
}

func (s *gitSession) IgnoreRules(ctx context.Context) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	content, err := s.fileService().ReadFile(s.joinPath(s.git.RepoPaths.WorktreePath(), ".gitignore"))
	if os.IsNotExist(err) {
		return "", nil
	}
	return string(content), err
}

func (s *gitSession) AddIgnoreTemplates(ctx context.Context, templates []gitignore.Template) error {
	names := make([]string, len(templates))
	for i, template := range templates {
		names[i] = template.Name
	}
	filename := s.joinPath(s.git.RepoPaths.WorktreePath(), ".gitignore")
	return s.mutateFile(ctx, OperationIgnore, "Ignore "+strings.Join(names, ", "), filename, func() error {
		content, err := s.IgnoreRules(ctx)
		if err != nil {
			return fmt.Errorf("add ignore rules: %w", err)
		}
		missing := gitignore.Missing(content, templates)
		if missing == "" {
			return nil
		}
		file, err := s.fileService().OpenAppend(filename, 0o644)
		if err != nil {
			return fmt.Errorf("add ignore rules: %w", err)
		}
		_, writeErr := io.WriteString(file, missing)
		if err := file.Close(); writeErr == nil {
			writeErr = err
		}
		if writeErr != nil {
			return fmt.Errorf("add ignore rules: %w", writeErr)
		}
		return nil
	})
}
