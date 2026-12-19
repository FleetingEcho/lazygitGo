package app

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/FleetingEcho/lazygitGo/internal/workbench"
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type workbenchScan struct {
	root              string
	busy, done        bool
	cancel            context.CancelFunc
	problem           string
	skipped, existing int
	choices           []*scanChoice
}

type scanChoice struct {
	path     string
	selected bool
}

func (w *workbenchState) closeScan() {
	if w.scan != nil && w.scan.cancel != nil {
		w.scan.cancel()
	}
	w.scan = nil
}

func (a *app) startWorkbenchScan(w *workbenchState, scan *workbenchScan, browse bool) {
	if scan.busy {
		return
	}
	root := strings.TrimSpace(scan.root)
	if !browse && root == "" {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	*scan = workbenchScan{root: root, busy: true, cancel: cancel}
	git := w.git
	opts := mygo.OpenDialogOptions{Parent: a.window, Title: tr("Scan folder"), ButtonLabel: tr("Scan"), Directory: true}
	go func() {
		defer a.recoverBackground()
		defer cancel()
		var err error
		if browse {
			var paths []string
			paths, err = chooseRepositoryFolder(opts)
			root = ""
			if len(paths) > 0 {
				root = paths[0]
			}
		}
		var result workbench.Discovery
		if root != "" && err == nil && ctx.Err() == nil {
			if root == "~" || strings.HasPrefix(root, "~/") {
				var home string
				home, err = os.UserHomeDir()
				if err == nil {
					root = filepath.Join(home, strings.TrimPrefix(root, "~"))
				}
			}
			if err == nil {
				root = workbench.CleanPath(root)
				result, err = git.Discover(ctx, root)
			}
		}
		if ctx.Err() != nil {
			return
		}
		a.update(func() {
			if a.workbench != w || w.scan != scan {
				return
			}
			scan.busy = false
			if root != "" {
				scan.root = root
			}
			if err != nil {
				scan.problem = err.Error()
				return
			}
			if root == "" {
				return
			}
			scan.done = true
			scan.skipped = result.Skipped
			for _, r := range result.Repos {
				if w.hasRepoID(r.ID) || w.repoIndexByPath(r.Path) >= 0 {
					scan.existing++
					continue
				}
				// Previously removed folders require an explicit opt-in.
				scan.choices = append(scan.choices, &scanChoice{path: r.Path, selected: !slices.Contains(w.config.Removed, r.Path)})
			}
		})
	}()
}

func (scan *workbenchScan) selected() int {
	n := 0
	for _, choice := range scan.choices {
		if choice.selected {
			n++
		}
	}
	return n
}

func (a *app) workbenchScanDialog(w *workbenchState) {
	a.actionDialog(func() bool { return w.scan != nil }, 700, "Scan repositories", w.closeScan, func(panel, back ui.Element) {
		scan := w.scan
		a.dialogHeader(searchIcon, tr("Scan folder"), func() string { return tr("Find Git repositories in this folder and its subfolders.") }, "Close scan", w.closeScan)
		ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
			submit := func() { a.startWorkbenchScan(w, scan, false) }
			input := ui.TextInput(bind(&scan.root)).Placeholder(tr("Enter a folder path")).OnSubmit(handler(submit)).OnChange(handler(func() { scan.done = false; scan.choices = nil; scan.problem = "" }))
			recordedField(input.Element).Label(tr("Folder path")).Disabled(live(func() bool { return scan.busy })).Style(s.Grow(1), s.MinWidth(0)).AutoFocus()
			iconTextButtonState("Browse", "Choose a folder to scan", folderIcon, false, func() bool { return scan.busy }, func() { a.startWorkbenchScan(w, scan, true) })
			iconTextButtonState("Scan", "Scan this folder and its subfolders", searchIcon, false, func() bool { return scan.busy || strings.TrimSpace(scan.root) == "" }, submit)
		})
		ui.Show(live(func() bool { return scan.busy }), func() {
			ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() { ui.Spinner(); ui.Text(tr("Searching for repositories…")) })
		})
		ui.Show(live(func() bool { return scan.problem != "" }), func() {
			ui.Text(live(func() string { return scan.problem })).Style(s.TextColor(s.Palette.Danger))
		})
		ui.Show(live(func() bool { return scan.done }), func() {
			ui.Text(live(func() string {
				return trf("New repositories: %d   ·   Already in Workbench: %d   ·   Skipped: %d", len(scan.choices), scan.existing, scan.skipped)
			})).Style(s.TextColor(s.Palette.TextMuted))
			if len(scan.choices) == 0 {
				return
			}
			ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Checkbox(bindFunc(func() bool { return scan.selected() == len(scan.choices) }, func(v bool) {
					for _, c := range scan.choices {
						c.selected = v
					}
				}), tr("Select all"))
				ui.Box().Style(s.Grow(1))
				ui.Text(live(func() string { return trf("%d selected", scan.selected()) })).Style(smallText(1), s.TextColor(s.Palette.TextMuted))

			})
			ui.List(live(func() []*scanChoice { return scan.choices }), func(c *scanChoice) string { return c.path }, func(c *scanChoice, _ ui.ListRow) {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(14), s.Padding(6, 4)).Children(func() {
					ui.Checkbox(bind(&c.selected), filepath.Base(c.path))
					ui.Text(c.path).Style(s.SingleLine(true), s.MinWidth(0), smallText(1), s.TextColor(s.Palette.TextMuted)).TooltipTruncated()
				})
			}).Style(s.Height(float32(min(len(scan.choices), 8)*38)), s.MinHeight(0))
		})
		wbRule()
		ui.Row().Style(s.Align(s.Center), s.Justify(s.End), s.NoShrink(true), s.Gap(10)).Children(func() {
			dialogSecondaryButton(tr("Cancel")).OnClick(handler(w.closeScan))
			ui.Show(live(func() bool { return scan.done && len(scan.choices) > 0 }), func() {
				iconTextButtonState("Add selected", "Add selected repositories to Workbench", plusIcon, true, func() bool { return scan.selected() == 0 }, func() {
					var paths []string
					for _, c := range scan.choices {
						if c.selected {
							paths = append(paths, c.path)
						}
					}
					w.closeScan()
					w.mem.view, w.mem.query, w.mem.repoScope = 0, "", ""
					a.addWorkbenchPaths(w, paths)
				})
			})
		})
	})
}
