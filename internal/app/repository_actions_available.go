package app

import "github.com/FleetingEcho/lazygitGo/internal/repository"

func (a *app) repositoryCapabilities() repository.RepositoryCapabilities {
	if a != nil {
		if session, ok := a.session.(interface {
			Capabilities() repository.RepositoryCapabilities
		}); ok {
			return session.Capabilities()
		}
	}
	return repository.RepositoryCapabilities{MutateGitWorkspace: true, SyncCurrentBranch: true}
}

func (a *app) canMutateGitWorkspace() bool {
	return a.repositoryCapabilities().MutateGitWorkspace
}

func (a *app) canSyncCurrentBranch() bool {
	return a.repositoryCapabilities().SyncCurrentBranch
}

func (a *app) allowsRepositoryShortcut(command keyboardCommand) bool {
	if a.canMutateGitWorkspace() {
		return true
	}
	switch command.group {
	case "Everywhere":
		return a.canSyncCurrentBranch() && (command.keys == "p" || command.keys == "P")
	case "Changes":
		switch command.keys {
		case "f", "b", "e", "y", "Y", "r", "R", "Alt+J", "Alt+K":
			return true
		}
		return false
	case "History and graph", "Historical files":
		switch command.keys {
		case "y", "h", "H", "T", "Ctrl+Space":
			return true
		}
		return false
	case "Branches":
		return command.keys == "y" || command.keys == "Shift+G"
	case "Remote branches", "Stash", "Submodules":
		return false
	case "Worktrees":
		switch command.keys {
		case "Space", "o", "e", "t", "f":
			return true
		}
		return false
	}
	return true
}
