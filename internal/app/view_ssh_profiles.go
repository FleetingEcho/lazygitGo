package app

import (
	"github.com/egoist/mygo/ui"
)

func (a *app) sshProfileSettings() {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_ssh_profiles.go
}

// sshProfileForm is shared by Settings and Home's first-profile flow. Sensitive
// values are write-only drafts: editing never loads an existing secret into a
// visible field, and an empty field keeps the stored value.
func (a *app) sshProfileForm() {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_ssh_profiles.go
}

// sshAuthModeSelect keeps persisted SSH mode IDs stable while presenting each
// choice in the interface language, just like the language picker does.
func (a *app) sshAuthModeSelect() {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_ssh_profiles.go
}

func sshAuthModeName(mode string) string {
	switch mode {
	case sshAuthAgent:
		return tr("SSH agent")
	case sshAuthKey:
		return tr("Private key")
	case sshAuthPassword:
		return tr("Password")
	default:
		return mode
	}
}

// sshWorkspaceModal is Home's remote launcher and folder browser.
func (a *app) sshWorkspaceModal() {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_ssh_profiles.go
}

func (a *app) sshWorkspaceProfiles() {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_ssh_profiles.go
}

func (a *app) sshFolderBrowser() {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_ssh_profiles.go
}

func (a *app) sshBrowserFolderRow(name, label, target string, busy bool) {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_ssh_profiles.go
}

func (a *app) sshBrowserContextMenu(m *ui.Menu) {
	disabled := a.ssh.workspaceResolving || a.ssh.browser.Listing.Root == "" || a.ssh.workspaceRoot != a.ssh.browser.Listing.Root
	m.Item(tr("New Folder")).Disabled(disabled).OnClick(func() {
		a.beginSSHBrowserCreate(true)
	})
	m.Item(tr("New File")).Disabled(disabled).OnClick(func() {
		a.beginSSHBrowserCreate(false)
	})
}

func (a *app) sshBrowserCreateForm() {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_ssh_profiles.go
}
