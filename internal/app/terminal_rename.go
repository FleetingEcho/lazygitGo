package app

import (
	"strings"
)

const terminalNameLimit = 80

func (a *app) openTerminalRename(id uint64) {
	_, session := a.terminalSessionByID(id)
	if session == nil {
		return
	}
	a.term.renameID = id
	a.term.renameGroup = 0
	a.term.renameName = session.name
}

func (a *app) openTerminalGroupRename(group uint64) {
	if a.terminalGroupSession(group) == nil {
		return
	}
	a.term.renameID = 0
	a.term.renameGroup = group
	a.term.renameName = a.term.groupNames[group]
}

func (a *app) closeTerminalRename() {
	a.term.renameID = 0
	a.term.renameGroup = 0
	a.term.renameName = ""
}

func (a *app) beginTerminalRename() {
	name := normalizedTerminalName(a.term.renameName)
	if group := a.term.renameGroup; group != 0 {
		if a.terminalGroupSession(group) == nil {
			a.closeTerminalRename()
			return
		}
		if name == "" {
			delete(a.term.groupNames, group)
		} else {
			if a.term.groupNames == nil {
				a.term.groupNames = make(map[uint64]string)
			}
			a.term.groupNames[group] = name
		}
		a.closeTerminalRename()
		return
	}
	_, session := a.terminalSessionByID(a.term.renameID)
	if session == nil {
		a.closeTerminalRename()
		return
	}
	session.name = name
	a.closeTerminalRename()
}

func normalizedTerminalName(value string) string {
	name := strings.TrimSpace(value)
	runes := []rune(name)
	if len(runes) > terminalNameLimit {
		name = string(runes[:terminalNameLimit])
	}
	return name
}

// terminalRenameModal changes only the card's label. The shell process, its
// OSC title and its working directory remain independent of this name.
func (a *app) terminalRenameModal() {
	// uiport: stub. Original: git show a64f6cf:internal/app/terminal_rename.go
}
