package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"strings"
)

const hostingAccessListHeight float32 = 280

// hostingSettingRow keeps the form compact: explanations live in an info
// badge instead of permanently taking several lines beside each control.
func hostingSettingRow(label, explanation string, control func()) {
	ui.Row().Style(s.Align(s.Center), s.Gap(16), s.MinHeight(42)).Children(func() {
		ui.Box().Style(s.Width(154)).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
				ui.Text(tr(label)).Style(s.FontWeight(s.Bold), s.Shrink(1), s.MinWidth(0))
				ui.Box().Style(s.NoShrink(true)).Children(func() { cacheInfoBadge(label, explanation) })
			})
		})
		ui.Row().Style(s.Grow(1), s.Align(s.Center), s.Gap(8), s.Wrap(true)).Children(control)
	})
}

// hostingAccessModal first presents the saved configurations, then opens a
// separate add/edit layer. Tokens remain in the keychain rather than settings.
func (a *app) hostingAccessModal() {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_hosting_access.go
}

// hostingNoneAppliedWarning is shown while saved configurations exist but this
// repository uses none of them.
const hostingNoneAppliedWarning = "No configuration is applied to this repository. Pull requests, Open on remote and the remote's web links may not work until you select one."

func (a *app) hostingAccessList() {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_hosting_access.go
}

func (a *app) hostingRepositoryUsagePopover(account hostingAccount) {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_hosting_access.go
}

func (a *app) hostingAccessEditor() {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_hosting_access.go
}

// hostingModeTabs switches the add dialog between the form and a box for a
// configuration pasted as JSON.
func (a *app) hostingModeTabs() {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_hosting_access.go
}

// hostingJSONEditor takes a configuration pasted as JSON, in the file format
// Export and Copy make, and adds and applies it as a new configuration.
func (a *app) hostingJSONEditor() {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_hosting_access.go
}

// applyHostingJSON checks the pasted text with the same rules as an imported
// file, then adds and applies what it holds.
func (a *app) applyHostingJSON() {
	state := &a.hostingAccess
	imports, err := parseHostingTransfer([]byte(state.jsonText))
	if err != nil {
		state.err = safeError(err)
		return
	}
	state.jsonText = ""
	a.addImportedHostingProfiles(imports)
}

// hostingJSONExample is the shape the JSON box asks for. It is built, not
// written as one literal, because it is sample data and not text to translate.
func hostingJSONExample() string {
	return strings.Join([]string{
		"{",
		`  "provider": "gitlab",`,
		`  "url": "https://gitlab.example.com",`,
		`  "token": "…"`,
		"}",
	}, "\n")
}
