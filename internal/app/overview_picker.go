package app

import (
	"strings"
)

const (
	overviewPickerHeaderHeight = 76
	overviewPickerFooterHeight = 64
	overviewPickerListPadding  = 24
	overviewPickerRowHeight    = 56
	overviewPickerRowGap       = 8
)

// overviewPickerState is the home page's list of saved Overviews, opened by its
// Overview entry. The set is read from disk each time it opens, so it is never
// older than the file.
type overviewPickerState struct {
	open   bool
	config overviewConfig
}

// openOverviewPicker is what the home page's Overview entry does. With saved
// Overviews it lists them; with none there is nothing to choose from, so it goes
// straight to making the first one.
func (a *app) openOverviewPicker() {
	config := loadOverviewConfig(a.dataDir())
	if len(config.Overviews) == 0 {
		a.newOverviewFromPicker()
		return
	}
	a.overviewPicker = overviewPickerState{open: true, config: config}
}

func (a *app) closeOverviewPicker() { a.overviewPicker = overviewPickerState{} }

// chooseOverview opens the Overview tab on one of the saved Overviews.
func (a *app) chooseOverview(id string, intent overviewIntent) {
	a.closeOverviewPicker()
	if a.openOverviewTab != nil {
		a.openOverviewTab(id, intent)
	}
}

// confirmDeleteOverviewByID asks before dropping a saved Overview. Only the saved
// list of repositories goes; the repositories themselves are never touched.
func (a *app) confirmDeleteOverviewByID(id string) {
	def := a.overviewPicker.config.byID(id)
	if def == nil {
		return
	}
	name := def.Name
	a.askConfirm(confirmRequest{
		title:        "Delete Overview",
		message:      trf("Delete the Overview %s?", name),
		detail:       "Only this list of repositories is removed. The repositories themselves are not touched.",
		confirmLabel: "Delete",
		destructive:  true,
		run:          func() { a.deleteOverviewByID(id) },
	})
}

// deleteOverviewByID removes the Overview from the saved file and from the list
// on screen. The Overview tab, if open, reads the file again the next time it is
// shown, so it never keeps a deleted one.
func (a *app) deleteOverviewByID(id string) {
	config := loadOverviewConfig(a.dataDir())
	kept := config.Overviews[:0:0]
	for _, def := range config.Overviews {
		if def.ID != id {
			kept = append(kept, def)
		}
	}
	config.Overviews = kept
	if config.Active == id {
		config.Active = ""
	}
	_ = saveOverviewConfig(a.dataDir(), config)
	if !a.overviewPicker.open {
		return
	}
	a.overviewPicker.config = config
	if len(config.Overviews) == 0 {
		a.closeOverviewPicker()
	}
}

// overviewSummary lists the first few repositories and the total.
func overviewSummary(def overviewDef) string {
	if len(def.Repos) == 0 {
		return tr("No repositories")
	}
	const shown = 3
	names := make([]string, 0, shown)
	for i, repo := range def.Repos {
		if i >= shown {
			break
		}
		names = append(names, repo.displayName())
	}
	summary := strings.Join(names, ", ")
	if extra := len(def.Repos) - shown; extra > 0 {
		summary += " " + trf("+%d more", extra)
	}
	count := trf("%d repositories", len(def.Repos))
	if len(def.Repos) == 1 {
		count = tr("1 repository")
	}
	return summary + " · " + count
}

func (a *app) overviewPickerModal() {
	// uiport: stub. Original: git show a64f6cf:internal/app/overview_picker.go
}

// overviewPickerRow keeps opening, editing and deleting in one card with
// separate controls for each action.
func (a *app) overviewPickerRow(def overviewDef) {
	// uiport: stub. Original: git show a64f6cf:internal/app/overview_picker.go
}
