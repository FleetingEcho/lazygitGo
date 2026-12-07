package app

import (
	"sync"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// settingsChanged stores a change and asks for the frame that shows it with
// the new theme or metrics.
func (a *app) settingsChanged() {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_settings.go
}

const (
	settingsPageAppearance = iota
	settingsPageTypography
	settingsPageBehavior
	settingsPageEditor
	settingsPageWorkspace
	settingsPageCommands
	settingsPageUpdates
	settingsPageSSHProfiles
	settingsPageCodeEditor
	settingsPageLSP
	settingsPageCache
)

func (a *app) openSettings() {
	a.loadGoLanguageServerDraft()
	a.settingsUI.conflictActionStyleChoice = conflictActionStyleChoice(a.settings.ConflictActionStyle)
	a.settingsUI.autoFetchChoice = a.settings.AutoFetchInterval
	if backgroundFetchCustomInterval(a.settingsUI.autoFetchChoice) {
		a.settingsUI.autoFetchChoice = backgroundFetchCustomChoice
	}
	a.settingsUI.open = true
}

// openSettingsSection opens settings on a specific page, used by the
// commands menu's way into the custom command editor.
func (a *app) openSettingsSection(page int) {
	a.loadGoLanguageServerDraft()
	a.settingsUI.conflictActionStyleChoice = conflictActionStyleChoice(a.settings.ConflictActionStyle)
	a.settingsUI.autoFetchChoice = a.settings.AutoFetchInterval
	if backgroundFetchCustomInterval(a.settingsUI.autoFetchChoice) {
		a.settingsUI.autoFetchChoice = backgroundFetchCustomChoice
	}
	if page != a.settingsUI.page {
		a.stopEditorShortcutRecording()
	}
	a.settingsUI.page = page
	a.settingsUI.searchQuery = ""
	a.settingsUI.revealShortcuts = page == settingsPageCodeEditor
	a.settingsUI.open = true
}

// themeButton is the header's theme control. Its icon shows the appearance in
// use — a sun on a light theme, a moon on a dark one — and a click opens the
// list of themes to choose from, with the current one marked.
func (a *app) themeButton() {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_settings.go
}

func (a *app) themeMenuButton(button ui.Element) {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_settings.go
}

// themeMenuItems writes the theme catalog into a menu, marking the chosen
// theme, and applies a pick. The picker's theme button and the workspace
// header's share it, so both list the same themes.
func (a *app) themeMenuItems(m *ui.Menu) {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_settings.go
}

// themeNamesByBrightness splits the built-in palettes, in menu order, into
// those with a light page and those with a dark one. System is left out: it
// follows the desktop and has its own entry.
func themeNamesByBrightness() (light, dark []string) {
	for _, name := range themeNames {
		if name == "System" {
			continue
		}
		if themeChoices[name].build().Dark {
			dark = append(dark, name)
		} else {
			light = append(light, name)
		}
	}
	return light, dark
}

func (a *app) closeSettings() {
	a.stopEditorShortcutRecording()
	a.cacheRepositories.close()
	a.settingsUI.close()
	a.closeSSHProfileForm()
	a.saveSettings()
}

// settingsModal is the preferences dialog: it sits over whatever page is
// showing, applies every change to the next frame, and stores it at once.
func (a *app) settingsModal() {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_settings.go
}

func (a *app) settingsHeader() {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_settings.go
}

// settingsGroup titles a block of related settings.
func settingsGroup(icon *ui.SVG, title, hint string, actions ...func()) {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_settings.go
}

// settingsSwitchControl renders a switch and its label without a wrapping
// row, so related preferences can also share a row without changing layout.
func settingsSwitchControl(label, tooltip string, value *bool) bool {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_settings.go
	return *new(bool)
}

// settingsSwitch keeps every boolean preference in the same compact form:
// the switch itself first, then its readable label. Returning Changed lets
// callers preserve their existing persistence or confirmation behavior.
func settingsSwitch(label, tooltip string, value *bool) bool {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_settings.go
	return *new(bool)
}

// settingRow is one labelled control, with its label and hint on the left and
// the control on the right.
func settingRow(label, hint string, control func()) {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_settings.go
}

// settingsBody is a small master/detail dialog: one stable category rail and
// one focused page. It replaces the old all-sections scroll, where controls
// became hard to scan and the footer disappeared below a long form.
func (a *app) settingsBody() {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_settings.go
}

func (a *app) settingsPageButton(page int, icon *ui.SVG, label string) {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_settings.go
}

func (a *app) cacheSettings() {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_settings.go
}

// codeSearchIndexLimitChoicesGiB are the per-repository budgets Settings offers.
var codeSearchIndexLimitChoicesGiB = []int{0, 1, 2, 5, 10, 20, 50}

func indexLimitLabel(gib int) string {
	if gib == 0 {
		gib = defaultCodeSearchIndexLimitGiB
	}
	return trf("%d GiB", gib)
}

// indexLimitSelect chooses how much source one repository may put into its
// Zoekt index. Repositories over it use ripgrep and the native search instead.
// Choosing again lets a repository that was too large try its index again.
func (a *app) indexLimitSelect() {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_settings.go
}

// applyIndexLimitChoice makes a chosen size the budget and stores it.
func (a *app) applyIndexLimitChoice(label string) {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_settings.go
}

func cacheInfoBadge(label, description string) {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_settings.go
}

func (a *app) appearanceSettings() {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_settings.go
}

// homeBackgroundPreview reuses Home's decoded bitmap rather than reading the
// selected file again while the dialog repaints. Its compact size leaves the
// whole Appearance page visible; Wrap on the setting row handles narrow windows.
func (a *app) homeBackgroundPreview() {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_settings.go
}

// typographyGroup keeps one typography domain inside its own card. The small
// inner indent makes the controls belong to the heading without flattening
// interface, code, and shared layout into one long form.
func typographyGroup(title, hint string, content func()) {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_settings.go
}

func (a *app) typographySettings() {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_settings.go
}

var backgroundFetchIntervals = []int{1, 5, 15, 30, 60}

const backgroundFetchCustomChoice = -1

func backgroundFetchCustomInterval(minutes int) bool {
	if minutes <= 0 {
		return false
	}
	for _, preset := range backgroundFetchIntervals {
		if minutes == preset {
			return false
		}
	}
	return true
}

func (a *app) behaviorSettings() {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_settings.go
}

// backgroundFetchIntervalChoice replaces a column of preset buttons with one
// selector. Custom keeps the persisted interval in minutes and exposes a
// bounded numeric editor, so a user's existing non-preset value round-trips.
func (a *app) backgroundFetchIntervalChoice() {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_settings.go
}

func (a *app) openCustomEditorForm() {
	a.settingsUI.customEditorFormOpen = true
	a.settingsUI.customEditorFormName = ""
	a.settingsUI.customEditorFormCommand = ""
	a.settingsUI.customEditorFormError = ""
}

func (a *app) closeCustomEditorForm() {
	a.settingsUI.closeCustomEditorForm()
}

func (a *app) submitCustomEditorForm() {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_settings.go
}

func (a *app) customEditorForm() {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_settings.go
}

func (a *app) editorSettings() {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_settings.go
}

func (a *app) codeEditorSettings() {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_settings.go
}

func (a *app) builtInEditorPreferenceSettings() {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_settings.go
}

// zoektSearchSettings is the per-repository opt-out for indexed search.
// It shares the Settings switch layout; only disabling asks for confirmation
// because that action also deletes this repository's index cache.
func (a *app) zoektSearchSettings() {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_settings.go
}

// searchExclusionSettings edits one durable list shared by content search.
// Entries are folder names rather than globs, which makes their behavior
// consistent at every repository depth and across both backends.
func (a *app) searchExclusionSettings() {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_settings.go
}

// settingsChoiceChip is the common enabled/disabled button used by Workspace
// selectors. A checkbox role preserves its accessible state without drawing a
// second, visually unrelated checkbox control beside the label.
func settingsChoiceChip(label, tooltip string, shown bool) ui.Element {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_settings.go
	return *new(ui.Element)
}

// settingsChoiceCard gives each related group of choices its own visual
// boundary and enough room to scan its heading independently.
func settingsChoiceCard(title, hint string, build func()) {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_settings.go
}

// toolbarActionChoices edits one toolbar without requiring a visible action.
// Every button defaults on, including when older settings have no saved list.
func (a *app) toolbarActionChoices(actions []toolbarAction, hidden []string, labelFormat string, update func([]string)) {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_settings.go
}

func toolbarActionIcon(id string) *ui.SVG {
	switch id {
	case "palette":
		return searchIcon
	case "fetch":
		return fetchIcon
	case "pull":
		return pullIcon
	case "push":
		return pushIcon
	case "refresh":
		return refreshIcon
	case "editor":
		return fileCodeIcon
	case "theme":
		return themeIcon
	case "settings":
		return settingsIcon
	case "pull-requests":
		return pullRequestIcon
	case "activity":
		return historyIcon
	case "terminal":
		return terminalIcon
	case "keyboard-shortcuts":
		return keyboardIcon
	case "command-log":
		return logIcon
	default:
		return settingsIcon
	}
}

func (a *app) workspaceSettings() {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_settings.go
}

// startSectionSelect chooses the page a newly opened repository starts on, among
// the pages the sidebar shows.
func (a *app) startSectionSelect() {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_settings.go
}

func (a *app) updatesSettings() {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_settings.go
}

// workspaceSectionChips toggles sidebar pages directly, keeping their state
// visible while users choose which pages to keep.
type workspaceSectionDrag struct{ id string }

func (a *app) workspaceSectionChips() {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_settings.go
}

// settingsSection groups the heading and rows of one settings part, so the
// modal can space the parts further apart than the rows inside them.
func settingsSection(build func()) {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_settings.go
}

// languageSelect is the interface language drop-down: every supported
// language is listed by its own name, and the stored code follows the choice.
func (a *app) languageSelect() {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_settings.go
}

// accentPicker starts with the palette's own color, then the colors that can
// replace it. One wrapping row lets the dialog's width choose the line breaks.
// Each swatch carries a check when it is the one in use, so the row answers
// without a name to read.
func (a *app) accentPicker() {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_settings.go
}

// accentThemeSwatch is the way back to the palette's own accent: a dot of that
// color on the surface, since it is a rule rather than a color of our own.
func (a *app) accentThemeSwatch(color s.Color) {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_settings.go
}

// accentSwatch is one color of the accent row: the fill of buttons once it is
// chosen, with a check on it and a ring under the pointer.
func (a *app) accentSwatch(name string) {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_settings.go
}

// themePreview draws the chosen palette's own colors, so a theme can be
// judged without leaving the dialog.
func (a *app) themePreview() {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_settings.go
}

func (a *app) themeSwatch(color s.Color, label string) {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_settings.go
}

func (a *app) confirmResetSettingsToDefaults() {
	if a.languageServerLifecycleBusy() {
		return
	}
	a.askConfirm(confirmRequest{
		title:        "Reset settings to defaults",
		message:      tr("Reset every setting to its default?"),
		detail:       tr("Custom themes, custom commands and SSH profiles are removed. Repository files and Git history are not changed."),
		confirmLabel: "Reset to defaults",
		destructive:  true,
		run:          a.resetSettingsToDefaults,
	})
}

func (a *app) resetSettingsToDefaults() {
	if a.languageServerLifecycleBusy() {
		return
	}
	a.invalidateHomeBackgroundWork()
	a.clearSSHProfileSecrets()
	a.closeSSHProfileForm()
	a.settings = defaultSettings()
	a.settingsUI.conflictActionStyleChoice = conflictActionStyleChoice(a.settings.ConflictActionStyle)
	a.loadGoLanguageServerDraft()
	a.applySettingsChange()
}

func (a *app) settingsFooter() {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_settings.go
}

// themeSelectButton is the Settings page's theme control: the same menu as the
// header's, with System, the light and dark themes in submenus and the custom
// ones, rather than one flat list of every palette.
func (a *app) themeSelectButton() {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_settings.go
}

var (
	activeGroupDotOnce sync.Once
	activeGroupDotIcon *mygo.MenuIcon
)

// activeGroupDot is the small dot shown at the left of a theme group that
// holds the active theme: the same mark a radio item gets, which a submenu
// item cannot show. It is made once, as menu icons are meant to be.
func activeGroupDot() ui.MenuIcon {
	activeGroupDotOnce.Do(func() {
		dot := ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16"><circle cx="8" cy="8" r="2.4" fill="#000"/></svg>`))
		activeGroupDotIcon, _ = mygo.NewMenuIconSVG(dot, true)
	})
	if activeGroupDotIcon == nil {
		return nil
	}
	return activeGroupDotIcon
}
