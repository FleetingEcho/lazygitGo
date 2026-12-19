package app

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/workbench"
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type workbenchScan struct {
	root       string
	busy, done bool
	// choosing is the folder picker being open.
	choosing          bool
	cancel            context.CancelFunc
	problem           string
	skipped, existing int
	// read counts the folders looked into so far.
	read    int64
	counted map[string]bool
	choices []*scanChoice
}

type scanChoice struct {
	id, path string
	selected bool
}

func (w *workbenchState) closeScan() {
	if w.scan != nil && w.scan.cancel != nil {
		w.scan.cancel()
	}
	w.scan = nil
}

func (a *app) startWorkbenchScan(w *workbenchState, scan *workbenchScan, browse bool) {
	if scan.busy || scan.choosing {
		return
	}
	if browse {
		// The scan starts once a folder is chosen, not while the picker is open.
		scan.choosing = true
		opts := mygo.OpenDialogOptions{Parent: a.window, Title: tr("Scan folder"), ButtonLabel: tr("Scan"), Directory: true}
		go func() {
			defer a.recoverBackground()
			paths, err := chooseRepositoryFolder(opts)
			a.update(func() {
				if a.workbench != w || w.scan != scan {
					return
				}
				scan.choosing = false
				if err != nil {
					scan.problem = err.Error()
					return
				}
				if len(paths) > 0 {
					scan.root = paths[0]
					a.startWorkbenchScan(w, scan, false)
				}
			})
		}()
		return
	}
	root := strings.TrimSpace(scan.root)
	if root == "" {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	*scan = workbenchScan{root: root, busy: true, cancel: cancel}
	git := w.git
	var scanned atomic.Int64
	// Each repository is listed as it is found, while the scan goes on.
	found := func(r workbench.Repo) {
		a.update(func() {
			if a.workbench != w || w.scan != scan || ctx.Err() != nil {
				return
			}
			scan.add(w, r)
		})
	}
	go func() {
		defer a.recoverBackground()
		tick := time.NewTicker(250 * time.Millisecond)
		defer tick.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
				n := scanned.Load()
				a.update(func() {
					if a.workbench == w && w.scan == scan {
						scan.read = n
					}
				})
			}
		}
	}()
	go func() {
		defer a.recoverBackground()
		defer cancel()
		var err error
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
				result, err = git.DiscoverWith(ctx, root, workbench.DiscoverOptions{Found: found, Scanned: &scanned})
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
			scan.read = scanned.Load()
			// What the scan settled on, in case a repository was reported under a
			// linked worktree first.
			for _, r := range result.Repos {
				scan.add(w, r)
			}
		})
	}()
}

// add lists a repository the scan found, or moves an entry already listed to
// the better path the scan has since found for it.
func (scan *workbenchScan) add(w *workbenchState, r workbench.Repo) {
	if w.hasRepoID(r.ID) || w.repoIndexByPath(r.Path) >= 0 {
		if !scan.counted[r.ID] {
			if scan.counted == nil {
				scan.counted = map[string]bool{}
			}
			scan.counted[r.ID] = true
			scan.existing++
		}
		return
	}
	for _, c := range scan.choices {
		if c.id == r.ID {
			c.path = r.Path
			return
		}
	}
	// Previously removed folders require an explicit opt-in.
	choice := &scanChoice{id: r.ID, path: r.Path, selected: !slices.Contains(w.config.Removed, r.Path)}
	at, _ := slices.BinarySearchFunc(scan.choices, choice, func(a, b *scanChoice) int { return strings.Compare(a.path, b.path) })
	scan.choices = slices.Insert(scan.choices, at, choice)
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
	a.actionDialog(func() bool { return w.scan != nil }, 780, "Scan repositories", w.closeScan, func(panel, back ui.Element) {
		scan := w.scan
		// Tall from the start, so the results have room as they come in.
		panel.Style(s.Height(s.Percent(80)), s.MinHeight(420))
		a.dialogHeader(searchIcon, tr("Scan folder"), func() string { return tr("Find Git repositories in this folder and its subfolders.") }, "Close scan", w.closeScan)
		ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
			submit := func() { a.startWorkbenchScan(w, scan, false) }
			input := ui.TextInput(bind(&scan.root)).Placeholder(tr("Enter a folder path")).OnSubmit(handler(submit)).OnChange(handler(func() { scan.done = false; scan.choices = nil; scan.problem = "" }))
			recordedField(input.Element).Label(tr("Folder path")).Disabled(live(func() bool { return scan.busy })).Style(s.Grow(1), s.MinWidth(0)).AutoFocus()
			iconTextButtonState("Browse", "Choose a folder to scan", folderIcon, false, func() bool { return scan.busy || scan.choosing }, func() { a.startWorkbenchScan(w, scan, true) })
			iconTextButtonState("Scan", "Scan this folder and its subfolders", searchIcon, false, func() bool { return scan.busy || strings.TrimSpace(scan.root) == "" }, submit)
		})
		ui.Show(live(func() bool { return scan.busy }), func() {
			ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
				ui.Spinner()
				ui.Text(live(func() string {
					return trf("Searching for repositories… %d folders read, %d found", scan.read, len(scan.choices)+scan.existing)
				}))
			})
		})
		ui.Show(live(func() bool { return scan.problem != "" }), func() {
			ui.Text(live(func() string { return scan.problem })).Style(s.TextColor(s.Palette.Danger))
		})
		ui.Show(live(func() bool { return scan.done || len(scan.choices) > 0 }), func() {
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
			}).Style(s.MinHeight(0), s.Grow(1))
		})
		ui.Show(live(func() bool { return len(scan.choices) == 0 }), func() {
			ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(6)).Children(func() {
				ui.Text(live(func() string {
					switch {
					case scan.busy:
						return tr("No repositories yet")
					case scan.done:
						return tr("No new repositories found")
					}
					return tr("No repositories yet")
				})).Style(s.FontSize(15), s.FontWeight(s.Semibold), s.TextColor(s.Palette.TextMuted))
				ui.Show(live(func() bool { return !scan.busy && !scan.done }), func() {
					ui.Text(tr("Choose a folder, then scan it.")).Style(smallText(1), s.TextColor(s.Palette.TextMuted.Alpha(.7)))
				})
			})
		})
		wbRule()
		ui.Row().Style(s.Align(s.Center), s.Justify(s.End), s.NoShrink(true), s.Gap(10)).Children(func() {
			dialogSecondaryButton(tr("Cancel")).OnClick(handler(w.closeScan))
			ui.Show(live(func() bool { return len(scan.choices) > 0 }), func() {
				navPrimaryButton(tr("Add")).Label(tr("Add selected")).Tooltip(tr("Add selected repositories to Workbench")).Disabled(liveBool(func() bool { return scan.selected() == 0 })).OnClick(handler(func() {
					var paths []string
					for _, c := range scan.choices {
						if c.selected {
							paths = append(paths, c.path)
						}
					}
					w.closeScan()
					w.mem.view, w.mem.query, w.mem.repoScope = 0, "", ""
					a.addWorkbenchPaths(w, paths)
				}))
			})
		})
	})
}
