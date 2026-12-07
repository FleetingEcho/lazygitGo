package app

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

func (a *app) codeView() {
	a.code.searchIndexWanted = true
	a.syncCodeRecovery()
	a.applyPendingCodeActions()
	a.ensureCodeFiles()
	a.ensureCodeSearchIndex()
	a.syncGoLanguageServer()
	if a.code.filter != a.code.appliedFilter || a.code.treeDirty {
		a.syncCodeTree()
	}
	// File-index loads and folder reveals sync explicitly. Steady-state frames
	// retain the sorted rows; MyGo virtualizes their painting and hit testing.
	a.collapsibleContentPaneSplit(&a.code.paneWidth, &a.workspacePaneCollapsed[sectionCode],
		"Expand file explorer", func() {
			a.codeSidebar()
		}, func() {
			a.codeEditorPane()
		})
}

func (a *app) codeSidebar() {
	islandCard(ui.Column().Style(s.Grow(1), s.Gap(8), s.Padding(10))).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(5)).Children(func() {
			a.codeWorkspaceFolderButton()
			if a.code.searchFolder != "" {
				flatIconButton("Open entire repository", "Clear the workspace folder scope", arrowUpIcon, 14, 4, false, func() {
					a.openCodeWorkspaceFolderInExplorer("")
				})
			}
			a.repositoryExternalEditorButton()
			a.codeSearchIndexButton()
			flatIconButton("Refresh files", "Reload the repository file list", refreshIcon, 14, 4,
				a.code.filesLoading || a.code.fileOperationBusy, func() {
					a.code.filesLoaded = false
					a.requestCodeFiles()
				})
			paneCollapseButton(&a.workspacePaneCollapsed[sectionCode], "Collapse file explorer")
			a.codeEditorActionsButton()
		})
		// TODO(mygo 1.0): ui.Segmented takes a signal in 1.0, not a pointer: keep a.code.sidebar in a *ui.Signal and pass it
		recordedChoice(ui.Segmented(&a.code.sidebar, tr("Files"), tr("Search")), &a.code.sidebar, 2).Label(tr("Code sidebar"))
		if a.code.sidebar == codeSidebarSearch {
			a.codeSearchSidebar()
			return
		}
		a.codeFileExplorer()
	})
}

func (a *app) codeFileExplorer() {
	c := ui.Current()
	theme := c.Theme()
	// The filter keeps its own breathing room below; the root row and the
	// tree rows are consecutive list rows, not another 8-pixel column gap.
	explorer := ui.Column().Style(s.Grow(1), s.Gap(0))
	explorer.Children(func() {
		// TODO(mygo 1.0): ui.SearchField takes a signal in 1.0, not a pointer: keep a.code.filter in a *ui.Signal and pass it
		// TODO(mygo 1.0): Bind is gone: keep the element with .Ref(&el)
		field := recordedField(ui.SearchField(&a.code.filter)).Bind(&a.sectionSearch[sectionCode]).
			Label(tr("Quick open")).Placeholder(tr("Filter files (Ctrl+P)")).Style(s.Margin(0, 0, 8, 0))
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		if field.Changed() && (a.code.treeDirty || a.code.appliedFilter != a.code.filter) {
			// codeView may already have consumed this bound edit earlier in the
			// same build pass. Do not rank and rebuild the entire tree twice.
			a.syncCodeTree()
		}
		field.OnSubmit(func() {
			a.openSelectedCodeFile()
		})
		if strings.TrimSpace(a.code.filter) == "" {
			a.codeRepositoryRootRow(theme)
			if a.code.rootCollapsed {
				return
			}
		}
		if a.code.filesLoading {
			loadingPane("Loading files", "Loading files…")
			return
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if a.code.filesTruncated {
			ui.Text(trf("Too many files; showing the first %d in this folder", plainFileLimit)).
				Style(s.FontSize(theme.FontSize-1), s.TextColor(s.Palette.Warning))
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if a.code.filesError != "" {
			ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(8), s.Padding(8)).Children(func() {
				ui.Text(tr("The file list could not be read.")).Style(s.FontWeight(s.Bold), s.TextAlign(s.Center))
				ui.Text(a.code.filesError).Style(s.TextColor(s.Palette.Danger), s.TextAlign(s.Center))
				navButton(tr("Try again")).OnClick(func() {
					a.requestCodeFiles()
				})
			})
			return
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if len(a.code.rows) == 0 {
			message := "This repository has no files"
			if a.editorOnlyWorkspace() {
				message = "This folder has no files"
			}
			if strings.TrimSpace(a.code.filter) != "" {
				message = "No files match this filter"
			}
			// An empty folder is all blank area: it offers the same menu.
			empty := ui.Column().Style(s.Grow(1), s.Width(s.Fill)).Label(tr("Workspace folder"))
			empty.PopoverMenu(func(m *ui.Menu) {
				// TODO(mygo 1.0): c.Services is gone: take c := ui.Current() before a goroutine starts and change signals in c.Post
				a.codeWorkspaceMenu(m, c.Services())
			})
			empty.Children(func() { listSearchEmpty(message) })
			return
		}
		guides := treeGuideGroups(a.code.rows)
		marks := a.codeChangeMarks()
		highlight := !a.settings.NoHighlightChanges
		// Under the root row the tree sits one step in, so it reads as the
		// root's children instead of a sibling list.
		indent := float32(0)
		if strings.TrimSpace(a.code.filter) == "" {
			indent = treeIndentStep
		}
		// TODO(mygo 1.0): .Rows is not in 1.0: see docs/ui/migration.md
		list := a.keyboardList(&a.code.list, len(a.code.rows)).Style(s.Grow(1), s.Padding(0, 0, 0, indent)).Rows(func(row ui.ListRow) {
			if row.Index < 0 || row.Index >= len(a.code.rows) {
				return
			}
			item := a.code.rows[row.Index]
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if item.isDirectory() {
				var tint *s.Color
				if color, changed := marks.folderColor(theme, item.path); highlight && changed {
					tint = &color
				}
				directory := a.tintedDirectoryRow(row.Context, codeFileTreeScope, item, row.Selected(), tint, func() {
					a.selectCodeRow(row.Index)
					// fileTreeDirectoryRow toggles folding after this callback. Defer
					// the one necessary rebuild until the next build pass.
					a.code.treeDirty = true
				})
				guides.decorate(directory, item, row).Drag(codeExplorerDrag{path: item.path})
				if a.remoteTransfersAvailable() {
					// TODO(mygo 1.0): .MinHeight is an attribute now: put s.MinHeight(…) in the element's Style, given a signal or a function of the state
					directory.MinHeight(38)
				}
				directory.ObserveInput(a.rightClickChooses(func() { a.selectCodeRow(row.Index) })).PopoverMenu(func(m *ui.Menu) {
					a.codeExplorerMenu(m, item, row.Context.Services())
					a.remoteTransferExplorerMenu(m, item)
				})
				directory.Children(func() {
					a.remoteTransferExplorerHover(row.Context, directory, item)
				})
				// TODO(mygo 1.0): ui.DragOver is gone: use el.OnDragOver(func(v T, over bool) { … })
				if _, over := ui.DragOver[codeExplorerDrag](directory); over {
					// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
					directory.Background(s.Palette.Accent.Alpha(0.16))
				}
				// TODO(mygo 1.0): ui.Drop is gone: use el.OnDrop(func(v T, at ui.Point) { … })
				if dropped, ok := ui.Drop[codeExplorerDrag](directory); ok && !a.code.fileOperationBusy {
					a.code.pendingMoveSource = dropped.path
					a.code.pendingMoveTarget = item.path
				}
				a.workspaceTransferDropTarget(directory, item.path, s.Palette.Accent.Alpha(0.16))
				return
			}
			// TODO(mygo 1.0): .Padding(float32(8 + 16*item.depth)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			button := ui.ButtonBase(row.Context).Style(s.Grow(1), s.Gap(6), s.Padding(6, 8, 6, float32(8+16*item.depth))).
				Label(tr("Open") + " " + item.path).
				Drag(codeExplorerDrag{path: item.path}).
				ObserveInput(a.rightClickChooses(func() { a.selectCodeRow(row.Index) })).
				PopoverMenu(func(m *ui.Menu) {
					a.codeExplorerMenu(m, item, row.Context.Services())
					a.remoteTransferExplorerMenu(m, item)
				})
			if a.remoteTransfersAvailable() {
				// TODO(mygo 1.0): .MinHeight is an attribute now: put s.MinHeight(…) in the element's Style, given a signal or a function of the state
				button.MinHeight(38)
			}
			guides.decorate(button, item, row).Children(func() {
				fileTypeMark(row.Context, item.path, 13, row.Selected())
				name := ui.Text(row.Context, item.name).Style(s.Grow(1), s.SingleLine(true))
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if file, changed := marks.files[item.path]; changed {
					color := s.Palette.Warning
					if highlight {
						color = statusColor(theme, file)
						if !row.Selected() {
							// TODO(mygo 1.0): .TextColor is an attribute now: put s.TextColor(…) in the element's Style, given a signal or a function of the state
							name.TextColor(color)
						}
					}
					if status := strings.TrimSpace(file.Status); status != "" {
						if row.Selected() {
							color = s.Palette.AccentText
						}
						ui.Text(row.Context, status).Style(s.FontSize(theme.FontSize-1), s.FontWeight(s.Bold), s.TextColor(color))
					}
				}
				a.remoteTransferExplorerHover(row.Context, button, item)
			})
			// TODO(mygo 1.0): DoubleClicked() is gone: use .OnPointer and the event's click count
			// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
			if button.DoubleClicked() {
				a.selectCodeRow(row.Index)
				a.openPinnedCodeFile(item.path, 0)
			} else if button.Clicked() {
				a.selectCodeRow(row.Index)
				a.openCodeFile(item.path, 0)
			}
		})
		if a.keyboardListChanged(&a.code.list, list) {
			a.selectCodeRow(a.code.selectedRow)
		}
	})
	// Files and folders dropped between rows belong to the visible workspace
	// root. More specific folder rows still receive their own drops first.
	a.workspaceTransferDropTarget(explorer, a.code.searchFolder, s.Palette.Accent.Alpha(0.16))
}

// codeRepositoryRootRow makes the opened workspace root a real creation and
// drop target. A nested workspace has no ancestor rows outside that root.
func (a *app) codeRepositoryRootRow(theme *ui.Theme) {
	c := ui.Current()
	folder := a.code.searchFolder
	label := tr("Repository root")
	tooltip := a.snapshot.Root
	if a.editorOnlyWorkspace() {
		// A plain folder is named by its own name; the full path waits in the tooltip.
		label = filepath.Base(filepath.Clean(a.snapshot.Root))
		if label == "." || label == string(filepath.Separator) || label == "" {
			label = a.snapshot.Root
		}
	}
	if folder != "" {
		label = tr("Workspace root") + " " + folder
		tooltip = a.repositoryPath(folder)
	}
	// The root row is laid out like a directory row (arrow, icon, name at the
	// same left edge) so the tree reads as one column, and it folds the lot.
	action := "Collapse directory"
	if a.code.rootCollapsed {
		action = "Expand directory"
	}
	// TODO(mygo 1.0): .Radius(theme.Radius) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	root := navButtonBase().Style(s.Width(s.Fill), s.Gap(7), s.Align(s.Center), s.Padding(6, 8), s.Radius(theme.Radius)).
		Label(tr(action) + " " + label).Tooltip(tooltip)
	// The foldable row has no list highlighting it, so hover paints its own
	// face; the sibling tree rows underneath already get this from the list.
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if root.Hovered() {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		root.Background(theme.SurfaceHover)
	}
	root.Children(func() {
		treeDisclosure(a.code.rootCollapsed, theme.TextMuted)
		// TODO(mygo 1.0): .TextColor(theme.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Icon(folderOpenIcon).Style(s.FontSize(13), s.TextColor(theme.Accent), s.NoShrink(true))
		ui.Text(label).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.Ellipsis("…"))
	})
	// TODO(mygo 1.0): this handler changes a.code.rootCollapsed, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
	root.OnClick(func() {
		a.code.rootCollapsed = !a.code.rootCollapsed
	})
	root.PopoverMenu(func(m *ui.Menu) {
		// TODO(mygo 1.0): c.Services is gone: take c := ui.Current() before a goroutine starts and change signals in c.Post
		a.codeWorkspaceMenu(m, c.Services())
	})
	// TODO(mygo 1.0): ui.DragOver is gone: use el.OnDragOver(func(v T, over bool) { … })
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if _, over := ui.DragOver[codeExplorerDrag](root); over {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		root.Background(theme.Accent.Alpha(0.16))
	}
	// TODO(mygo 1.0): ui.Drop is gone: use el.OnDrop(func(v T, at ui.Point) { … })
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if dropped, ok := ui.Drop[codeExplorerDrag](root); ok && !a.code.fileOperationBusy {
		a.code.pendingMoveSource = dropped.path
		a.code.pendingMoveTarget = folder
	}
	a.workspaceTransferDropTarget(root, folder, theme.Accent.Alpha(0.16))
}

// codeWorkspaceFolderButton keeps the current workspace in the compact header.
// Editing lives in a dialog so navigation cannot change the path accidentally.
func (a *app) codeWorkspaceFolderButton() {
	c := ui.Current()
	theme := c.Theme()
	workspacePath := a.snapshot.Root
	if folder, ok := normalizedCodeSearchFolder(a.code.searchFolder); ok && folder != "" {
		workspacePath = filepath.Join(workspacePath, filepath.FromSlash(folder))
	}
	button := navButtonBase().Style(s.Grow(1), s.MinWidth(0), s.Gap(7), s.Padding(4), s.Radius(theme.Radius)).
		Label(tr("Change workspace folder")).Tooltip(workspacePath)
	button.Children(func() {
		ui.Icon(folderOpenIcon).Style(s.FontSize(15), s.TextColor(s.Palette.TextMuted))
		ui.Text(filepath.Base(filepath.Clean(workspacePath))).Style(s.FontWeight(s.Bold), s.Grow(1), s.SingleLine(true), s.Ellipsis("…"))
	})
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if button.Hovered() {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		button.Background(s.Palette.SurfaceHover)
	}
	button.OnClick(func() {
		a.openCodeWorkspaceFolderForm()
	})
}

func (a *app) codeEditorActionsButton() {
	c := ui.Current()
	theme := c.Theme()
	button := navButtonBase().Style(s.Padding(4), s.Radius(theme.Radius)).
		Label(tr("More actions")).Tooltip(tr("More actions"))
	button.Children(func() {
		ui.Icon(moreIcon).Style(s.FontSize(15), s.TextColor(s.Palette.TextMuted))
	})
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if button.Hovered() {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		button.Background(s.Palette.SurfaceHover)
	}
	button.PopoverMenuButton(func(m *ui.Menu) {
		m.Item(tr("New File")).Disabled(a.code.fileOperationBusy).OnClick(func() {
			a.openCodeFileForm(codeFileFormNewFile, a.selectedCodeDirectory(), "")
		})
		m.Item(tr("New Folder")).Disabled(a.code.fileOperationBusy).OnClick(func() {
			a.openCodeFileForm(codeFileFormNewFolder, a.selectedCodeDirectory(), "")
		})
	})
}

func (a *app) codeSearchSidebar() {
	c := ui.Current()
	theme := c.Theme()
	ui.Row().Style(s.Align(s.Center)).Children(func() {
		// TODO(mygo 1.0): ui.SearchField takes a signal in 1.0, not a pointer: keep a.code.searchQuery in a *ui.Signal and pass it
		// TODO(mygo 1.0): Bind is gone: keep the element with .Ref(&el)
		input := recordedField(ui.SearchField(&a.code.searchQuery)).Bind(&a.code.searchFocus).
			Label(tr("Search in files")).Placeholder(tr("Search in files")).Style(s.Grow(1))
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		if input.Changed() {
			a.codeSearchQueryChanged()
		}
		input.OnSubmit(func() {
			a.beginCodeSearch()
		})
	})
	// Match options stay left-aligned; disclosure and filters form a quiet
	// toolbar on the right, following the familiar editor-search layout.
	ui.Row().Style(s.Align(s.Center), s.Gap(3)).Children(func() {
		a.codeSearchOptionButton("Aa", "Match case", &a.code.searchCaseSensitive)
		a.codeSearchOptionButton("ab", "Match whole word", &a.code.searchWholeWord)
		a.codeSearchOptionButton(".*", "Use regular expression", &a.code.searchRegularExpr)
		ui.Spacer()
		hasFilters := strings.TrimSpace(a.code.searchInclude) != "" || strings.TrimSpace(a.code.searchExclude) != ""
		flatToggleIconButton("File filters", "Show or hide include and exclude globs", filterIcon, 12, 3,
			a.code.searchFiltersOpen || hasFilters, func() {
				a.code.searchFiltersOpen = !a.code.searchFiltersOpen
			})
		flatToggleIconButton("Toggle replace", "Show or hide replace", chevronDownIcon, 12, 3,
			a.code.searchReplaceOpen, func() {
				a.code.searchReplaceOpen = !a.code.searchReplaceOpen
				a.code.searchReplaceError = ""
				a.code.searchReplaceStatus = ""
			})
	})
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if a.code.searchFiltersOpen {
		// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep a.code.searchInclude in a *ui.Signal and pass it
		include := recordedField(ui.TextInput(&a.code.searchInclude)).Label(tr("Files to include")).Placeholder(tr("files to include"))
		include.OnSubmit(func() {
			a.beginCodeSearch()
		})
		// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep a.code.searchExclude in a *ui.Signal and pass it
		exclude := recordedField(ui.TextInput(&a.code.searchExclude)).Label(tr("Files to exclude")).Placeholder(tr("files to exclude"))
		exclude.OnSubmit(func() {
			a.beginCodeSearch()
		})
	}
	// Replacement is the final input row, below both optional file filters.
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if a.code.searchReplaceOpen {
		ui.Box().Style(s.Height(1), s.Background(s.Palette.Border), s.Margin(2, 0))
		ui.Row().Style(s.Align(s.Center), s.Gap(5)).Children(func() {
			ui.Icon(replaceAllIcon).Style(s.FontSize(14), s.TextColor(s.Palette.TextMuted))
			// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep a.code.searchReplaceQuery in a *ui.Signal and pass it
			input := recordedField(ui.TextInput(&a.code.searchReplaceQuery)).Bind(&a.code.searchReplaceFocus).
				Label(tr("Replace in files")).Placeholder(tr("Replace with")).Style(s.Grow(1))
			input.OnSubmit(func() {
				a.requestCodeSearchReplaceAll()
			})
			if a.code.searchReplaceRunning {
				ui.Spinner().Label(tr("Replacing matches"))
			}
			a.codeSearchToggleButton("AB", "Preserve case", &a.code.searchPreserveCase, false)
			disabled := a.code.searchReplaceRunning || a.code.searchRunning || a.code.filesLoading ||
				a.code.searchSubmitted == "" || a.code.searchSubmitted != strings.TrimSpace(a.code.searchQuery)
			tooltip := tr("Replace all matches in the selected files")
			// A disabled MyGo anchor suppresses its own tooltip. The enabled,
			// non-interactive wrapper preserves the explanation without
			// making the replacement action itself clickable.
			ui.Row().Tooltip(tooltip).Children(func() {
				primaryIconButton("Replace All", "Replace all matches in the selected files", replaceAllIcon,
					disabled, a.requestCodeSearchReplaceAll)
			})
		})
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if a.code.searchReplaceError != "" {
		ui.Text(a.code.searchReplaceError).Style(s.TextColor(s.Palette.Danger), s.FontSize(theme.FontSize-1), s.SingleLine(true), s.Ellipsis("…")).Tooltip(a.code.searchReplaceError)
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if a.code.searchReplaceStatus != "" {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Text(a.code.searchReplaceStatus).Style(s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-1), s.SingleLine(true), s.Ellipsis("…"), s.Grow(1), s.MinWidth(0)).Tooltip(a.code.searchReplaceStatus)
			if len(a.code.searchReplaceUndo.files) > 0 && !a.code.searchReplaceRunning {
				navButton(tr("Undo")).Label(tr("Undo Replace All")).
					Tooltip(tr("Put back the original text in the files this replacement changed on disk")).
					OnClick(a.undoCodeSearchReplace)
			}
		})
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if a.code.searchError != "" {
		ui.Text(a.code.searchError).Style(s.TextColor(s.Palette.Danger), s.FontSize(theme.FontSize-1), s.SingleLine(true), s.Ellipsis("…")).Tooltip(a.code.searchError)
	}
	if a.code.filesLoading || (a.code.searchRunning && !a.code.searchLoadingMore) {
		label := tr("Searching files")
		if a.code.filesLoading {
			label = tr("Loading files")
		}
		loadingPane(label, label+"…")
		return
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if a.code.searchSubmitted == "" {
		ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(8), s.Padding(24)).Children(func() {
			ui.Icon(searchIcon).Style(s.FontSize(28), s.TextColor(s.Palette.TextMuted))
			ui.Text(tr("Search your workspace")).Style(s.FontWeight(s.Bold))
			ui.Text(tr("Type to find text across files. Use the options above to refine your search.")).
				Style(s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-1), s.TextAlign(s.Center), s.MaxWidth(300))
		})
		return
	}
	if len(a.code.searchResults) == 0 {
		listSearchEmpty("No matches found")
		return
	}
	ui.Row().Style(s.Align(s.Center), s.Gap(4)).Children(func() {
		matches, files := len(a.code.searchResults), codeSearchResultFileCount(a.code.searchResults)
		label := trf("%d matches in %d files", matches, files)
		if a.code.searchLoadingMore {
			// Counts are only a lower bound while the single completing scan
			// collects matches beyond the initial page.
			label = trf("%d+ matches in %d+ files", matches, files)
		}
		ui.Text(label).Style(s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-1), s.Grow(1))
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if a.code.searchLoadingMore {
			ui.Spinner().Label(tr("Completing search"))
		}
	})
	// TODO(mygo 1.0): .Rows is not in 1.0: see docs/ui/migration.md
	list := a.keyboardList(&a.code.searchList, len(a.code.searchRows)).Style(s.Grow(1)).Rows(func(row ui.ListRow) {
		if row.Index < 0 || row.Index >= len(a.code.searchRows) {
			return
		}
		item := a.code.searchRows[row.Index]
		if item.isFile() {
			a.codeSearchFileRow(row, item)
			return
		}
		if item.match < 0 || item.match >= len(a.code.searchResults) {
			return
		}
		a.codeSearchMatchRow(row, a.code.searchResults[item.match])
	})
	// Selection alone does not open results while navigating. Enter opens the
	// chosen match through keyboardEnter; a pointer click opens it directly.
	if a.keyboardListChanged(&a.code.searchList, list) {
		a.selectCodeSearchRow(a.code.searchSelectedRow)
	}
}

func (a *app) codeSearchOptionButton(text, label string, active *bool) {
	a.codeSearchToggleButton(text, label, active, true)
}

func (a *app) codeSearchToggleButton(text, label string, active *bool, rerun bool) {
	c := ui.Current()
	theme := c.Theme()
	button := compactIconButton(navButtonBase()).Style(s.Width(24), s.Height(24)).Label(tr(label)).Tooltip(tr(label)).Checked(*active)
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if *active {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		button.Background(s.Palette.Accent.Alpha(0.16))
	} else if button.Hovered() {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		button.Background(s.Palette.SurfaceHover)
	}
	button.Children(func() {
		color := s.Palette.TextMuted
		if *active {
			color = s.Palette.Accent
		}
		ui.Text(text).Style(s.FontSize(theme.FontSize-1), s.FontWeight(s.Bold), s.TextColor(color))
	})
	// TODO(mygo 1.0): this handler changes *active, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
	button.OnClick(func() {
		*active = !*active
		if rerun && a.code.searchSubmitted != "" {
			a.beginCodeSearch()
		}
	})
}

func codeSearchResultFileCount(matches []workspaceSearchMatch) int {
	files := make(map[string]struct{})
	for _, match := range matches {
		files[match.Path] = struct{}{}
	}
	return len(files)
}

func (a *app) codeSearchFileRow(row ui.ListRow, item codeSearchRow) {
	theme := row.Context.Theme()
	collapsed := a.code.searchCollapsed[item.path]
	arrow, action := "▾", "Collapse file results"
	if collapsed {
		arrow, action = "▸", "Expand file results"
	}
	button := ui.ButtonBase(row.Context).Style(s.Grow(1), s.Gap(5), s.Padding(5, 7)).
		Label(tr(action) + " " + item.path).Tooltip(item.path)
	button.Children(func() {
		color := secondaryRowColor(theme, row)
		// TODO(mygo 1.0): .TextColor(color) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(row.Context, arrow).Style(s.TextColor(color), s.Width(12))
		fileTypeMark(row.Context, item.path, 12, row.Selected())
		ui.Text(row.Context, filepath.Base(item.path)).Style(s.FontWeight(s.Bold), s.Grow(1), s.SingleLine(true)).Tooltip(item.path)
		// TODO(mygo 1.0): .TextColor(color) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .FontSize(theme.FontSize - 1) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Textf(row.Context, "%d", item.matches).Style(s.TextColor(color), s.FontSize(theme.FontSize-1))
	})
	// TODO(mygo 1.0): this handler changes a.code.searchSelectedRow, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
	button.OnClick(func() {
		a.code.searchSelectedRow = row.Index
		a.toggleCodeSearchFile(item.path)
	})
}

func (a *app) codeSearchMatchRow(row ui.ListRow, match workspaceSearchMatch) {
	theme := row.Context.Theme()
	text := strings.TrimSpace(match.Text)
	matchColumn := match.Column - 1
	matchColumn -= len(match.Text) - len(strings.TrimLeft(match.Text, " \t\r\n"))
	label := fmt.Sprintf("%s:%d:%d: %s", match.Path, match.Line, match.Column, text)
	button := ui.ButtonBase(row.Context).Style(s.Grow(1), s.Gap(8), s.Padding(4, 7, 4, 26)).
		Label(tr("Open") + " " + label)
	button.Children(func() {
		// TODO(mygo 1.0): .TextColor(secondaryRowColor(theme, row)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .FontSize(theme.FontSize - 1) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Textf(row.Context, "%d", match.Line).Style(s.Width(30), s.TextAlign(s.End), s.TextColor(secondaryRowColor(theme, row)), s.FontSize(theme.FontSize-1))
		// TODO(mygo 1.0): ui.RichText(func() { … }) is made of the elements inside it in 1.0: give runs as data with ui.Spans(spans)
		ui.RichText(row.Context, codeSearchMatchHighlightSpansAt(text, a.code.searchSubmittedOptions, theme, matchColumn)...).
			Style(s.Grow(1), s.SingleLine(true), s.Ellipsis("…"))
	})
	// TODO(mygo 1.0): DoubleClicked() is gone: use .OnPointer and the event's click count
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
	if button.DoubleClicked() {
		a.selectCodeSearchRow(row.Index)
		a.openCodeSearchMatchMode(match, true)
	} else if button.Clicked() {
		a.selectCodeSearchRow(row.Index)
		a.openCodeSearchMatch(match)
	}
}

func codeSearchHighlightSpans(text, query string, caseSensitive bool, theme *ui.Theme) []ui.Span {
	return codeSearchMatchHighlightSpans(text, workspaceSearchOptions{Query: query, CaseSensitive: caseSensitive}, theme)
}

func codeSearchMatchHighlightSpans(text string, options workspaceSearchOptions, theme *ui.Theme) []ui.Span {
	return codeSearchMatchHighlightSpansAt(text, options, theme, -1)
}

// codeSearchMatchHighlightSpansAt distinguishes repeated matches on one line.
// The fallback retains highlighting for synthetic rows and truncated snippets
// whose original source column cannot be mapped directly into the display text.
func codeSearchMatchHighlightSpansAt(text string, options workspaceSearchOptions, theme *ui.Theme, column int) []ui.Span {
	start, end := -1, -1
	if column >= 0 && column <= len(text) {
		start, end = workspaceSearchRangeWithOptions(text[column:], options)
		if start >= 0 {
			start += column
			end += column
		}
	}
	if start < 0 {
		start, end = workspaceSearchRangeWithOptions(text, options)
	}
	if start < 0 {
		return []ui.Span{{Text: text}}
	}
	spans := make([]ui.Span, 0, 3)
	if start > 0 {
		spans = append(spans, ui.Span{Text: text[:start]})
	}
	spans = append(spans, ui.Span{Text: text[start:end], Style: s.Background(theme.Warning.Alpha(0.38))})
	if end < len(text) {
		spans = append(spans, ui.Span{Text: text[end:]})
	}
	return spans
}

type codeLanguageServerStatus struct {
	id         string
	name       string
	custom     bool
	running    bool
	starting   bool
	analyzing  bool
	missing    bool
	installing bool
	failed     bool
	stopped    bool
	detail     string
}

// codeLanguageServerStatuses includes every live workspace server, not just
// the one associated with the active extension. Profile order keeps the hover
// panel stable as documents open and close.
func (a *app) codeLanguageServerStatuses() []codeLanguageServerStatus {
	statuses := make([]codeLanguageServerStatus, 0, len(a.lsp.additional)+1)
	for _, profile := range languageServerProfilesWithSettings(a.settings.LanguageServers) {
		status := codeLanguageServerStatus{id: profile.ID, name: profile.Name, custom: profile.Custom,
			installing: a.lsp.installing[profile.ID]}
		if profile.ID == goLanguageServerID {
			status.running = a.lsp.goServer != nil
			status.starting = a.lsp.goStarting
			status.missing = a.lsp.goMissing
			status.failed = a.lsp.goError != ""
			status.detail = a.lsp.goError
		} else if server := a.lsp.additional[profile.ID]; server != nil {
			status.running = server.connection != nil
			status.starting = server.starting
			status.analyzing = server.analyzing
			status.missing = server.missing
			status.failed = server.error != ""
			status.detail = server.error
			if status.detail == "" {
				status.detail = server.statusDetail
			}
		} else {
			continue
		}
		status.stopped = a.lsp.stopped[profile.ID] && !status.running
		if status.running || status.starting || status.installing || status.missing || status.failed || status.stopped {
			statuses = append(statuses, status)
		}
	}
	return statuses
}

// codeLanguageServerPresentationChanged compares the status data used by the
// Code toolbar and its popover. Internal progress details that leave that
// presentation unchanged do not need a whole-window frame.
func (a *app) codeLanguageServerPresentationChanged(before []codeLanguageServerStatus) bool {
	return a.workspaceTab == sectionCode && !slices.Equal(before, a.codeLanguageServerStatuses())
}

// codeLanguageServersButton keeps the document path readable. The persistent
// control is just an online-style status icon; names and errors belong to its
// hover panel rather than consuming the editor toolbar on every frame.
func (a *app) codeLanguageServersButton() {
	c := ui.Current()
	statuses := a.codeLanguageServerStatuses()
	if len(statuses) == 0 {
		a.code.languageServersOpen = false
		return
	}
	theme := c.Theme()
	color := s.Palette.Success
	running := false
	starting := false
	analyzing := false
	missing := false
	for _, status := range statuses {
		running = running || status.running
		starting = starting || status.starting
		analyzing = analyzing || (status.analyzing && !status.failed)
		missing = missing || status.missing || status.installing
		if status.failed {
			color = s.Palette.Danger
		}
	}
	allStopped := true
	for _, status := range statuses {
		allStopped = allStopped && status.stopped
	}
	if allStopped {
		// Nothing is running: the icon says so instead of showing the online green.
		color = s.Palette.TextMuted
	}
	if color != s.Palette.Danger && !running && starting {
		color = s.Palette.Warning
	}
	if color != s.Palette.Danger && analyzing {
		color = s.Palette.Warning
	}
	if color != s.Palette.Danger && missing {
		color = s.Palette.Warning
	}
	var button ui.Element
	if analyzing {
		button = compactTextButton(navButtonBase())
	} else {
		button = compactIconButton(navButtonBase())
	}
	button.Label(tr("Language servers")).Tooltip(tr("Show language servers"))
	button.Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(5)).Children(func() {
			ui.Icon(languageServerOnlineIcon).Style(s.FontSize(16), s.TextColor(color))
			if analyzing {
				ui.Text(tr("Analyzing…")).Style(s.FontSize(theme.FontSize-1), s.TextColor(s.Palette.Warning))
			}
		})
	})
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	hovered := button.Hovered()
	if !hovered {
		a.code.languageServersHoverBlocked = false
	} else if !a.code.languageServersHoverBlocked {
		a.code.languageServersOpen = true
	}
	// TODO(mygo 1.0): this handler changes a.code.languageServersHoverBlocked, a.code.languageServersOpen, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
	button.OnClick(func() {
		a.code.languageServersHoverBlocked = false
		a.code.languageServersOpen = !a.code.languageServersOpen
	})
	// TODO(mygo 1.0): ui.Popover takes a signal in 1.0, not a pointer: keep a.code.languageServersOpen in a *ui.Signal and pass it
	popover := ui.Popover(button, &a.code.languageServersOpen, func() {
		ui.Column().Style(s.Gap(5), s.Padding(4)).Children(func() {
			ui.Text(tr("Language servers")).Style(s.FontWeight(s.Bold), s.Padding(3, 5))
			// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			for _, status := range statuses {
				label, stateColor := tr("Running"), s.Palette.Success
				switch {
				case status.stopped:
					label, stateColor = tr("Stopped"), s.Palette.TextMuted
				case status.failed:
					label, stateColor = tr("Error"), s.Palette.Danger
				case status.installing:
					label, stateColor = tr("Installing…"), s.Palette.Warning
				case status.missing:
					label, stateColor = tr("Download required"), s.Palette.Warning
				case status.analyzing:
					label, stateColor = tr("Analyzing…"), s.Palette.Warning
				case status.starting:
					label, stateColor = tr("Starting"), s.Palette.Warning
				}
				row := ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Padding(4, 5)).
					Label(tr("Language servers") + ": " + status.name).Tooltip(status.detail)
				row.Children(func() {
					ui.Text("●").Style(s.TextColor(stateColor), s.FontSize(theme.FontSize-2))
					ui.Text(status.name).Style(s.Grow(1), s.SingleLine(true))
					ui.Text(label).Style(s.TextColor(stateColor), s.FontSize(theme.FontSize-1))
					if status.stopped {
						start := compactTextButton(navButton(tr("Start"))).Label(tr("Start") + " " + status.name)
						start.OnClick(func() {
							a.startLanguageServerByUser(status.id)
						})
					} else if status.running || status.starting || status.analyzing {
						stop := compactTextButton(navButton(tr("Stop"))).Label(tr("Stop") + " " + status.name)
						stop.OnClick(func() {
							a.stopLanguageServerByUser(status.id)
						})
					}
					if !status.stopped && !status.custom && !status.installing && (status.missing || status.failed) {
						action := tr("Install managed")
						if status.missing {
							action = tr("Download")
						}
						install := compactTextButton(navButton(action)).Label(action + " " + status.name)
						install.OnClick(func() {
							a.installLanguageServer(status.id)
						})
					}
				})
			}
		})
	})
	// Escape takes precedence over a pointer that is still over the icon. The
	// next genuine hover can open the panel again.
	if popover.Dismissed() {
		a.code.languageServersHoverBlocked = true
	}
}

func (a *app) codeEditorPane() {
	c := ui.Current()
	theme := c.Theme()
	pane := islandCard(ui.Column().Style(s.Grow(1))).Style(s.Overflow(s.Clip))
	pane.OnShortcut(ui.Cmd, ui.KeyS, func() { a.saveCodeDocument(a.activeCodeDocument()) })
	if ui.Cmd != ui.Ctrl {
		pane.OnShortcut(ui.Ctrl, ui.KeyS, func() { a.saveCodeDocument(a.activeCodeDocument()) })
	}
	pane.OnShortcut(ui.Cmd|ui.Shift, ui.KeyS, a.saveCodeEdits)
	pane.OnShortcut(ui.Alt, ui.KeyLeft, func() { a.navigateCodeHistory(true) })
	pane.OnShortcut(ui.Alt, ui.KeyRight, func() { a.navigateCodeHistory(false) })
	a.codeEditorOutlineShortcuts(pane)
	pane.Children(func() {
		if len(a.code.tabs) == 0 {
			a.codeEmptyEditor()
			return
		}
		if a.code.activeTab < 0 || a.code.activeTab >= len(a.code.tabs) {
			a.code.activeTab = max(0, min(len(a.code.tabs)-1, a.code.activeTab))
		}
		if a.code.tabs[a.code.activeTab] != a.code.active {
			a.code.active = a.code.tabs[a.code.activeTab]
		}
		a.codeTabs()
		document := a.activeCodeDocument()
		if document == nil {
			a.codeEmptyEditor()
			return
		}
		ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Padding(7, 14)).Children(func() {
			breadcrumb := ""
			if document.state != nil && document.state.Buffer != nil {
				if offset, ok := codeLanguageOffset(document); ok {
					breadcrumb = document.breadcrumbMemo.cachedSymbolBreadcrumb(document.state.Buffer, document.symbols, offset)
				}
			}
			location := currentCodeBlamePath(document)
			if document.blameRevision != "" {
				location += " @ " + shortBlameHash(document.blameRevision)
			}
			if breadcrumb != "" {
				location += "  ›  " + breadcrumb
			}
			ui.Text(location).Style(s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-1), s.Grow(1), s.SingleLine(true)).Tooltip(location)
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if len(a.code.back) > 0 || len(a.code.forward) > 0 {
				back := compactIconButton(navButton("")).Label(tr("Navigate back")).
					Disabled(len(a.code.back) == 0)
				back.Children(func() { ui.Text("←").Style(s.FontSize(theme.FontSize + 1)) })
				richTooltip(back, richTip{Title: tr("Navigate back"), Shortcut: "Alt+Left"})
				back.OnClick(func() {
					a.navigateCodeHistory(true)
				})
				forward := compactIconButton(navButton("")).Label(tr("Navigate forward")).
					Disabled(len(a.code.forward) == 0)
				forward.Children(func() { ui.Text("→").Style(s.FontSize(theme.FontSize + 1)) })
				richTooltip(forward, richTip{Title: tr("Navigate forward"), Shortcut: "Alt+Right"})
				forward.OnClick(func() {
					a.navigateCodeHistory(false)
				})
			}
			a.codeBlameNavigation(document)
			flatIconButton("Outline", "Symbols in the current document", fileBracesIcon, 14, 4, false, func() {
				a.openLanguageSymbols(document)
			})
			a.codeBlameButton(document)
			a.codeLanguageServersButton()
			if isMarkdownDocument(document.path) {
				tooltip := "Show Markdown preview"
				if a.settings.MarkdownPreview {
					tooltip = "Hide Markdown preview"
				}
				// One switch for every Markdown file, so it stays on as files change.
				flatToggleIconButton("Toggle Markdown preview", tooltip, splitIcon, 15, 4,
					a.settings.MarkdownPreview, func() {
						a.settings.MarkdownPreview = !a.settings.MarkdownPreview
						a.saveSettings()
					})
			}
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if document.saveError != "" {
				ui.Text(tr("Could not save")+": "+document.saveError).Style(s.TextColor(s.Palette.Danger), s.FontSize(theme.FontSize-1))
			} else if document.blameNavigationError != "" {
				ui.Text(document.blameNavigationError).Style(s.TextColor(s.Palette.Warning), s.FontSize(theme.FontSize-1), s.SingleLine(true), s.Ellipsis("…")).Tooltip(document.blameNavigationError)
			} else if document.blameNavigationLoading {
				ui.Text(tr("Loading earlier Git blame…")).Style(s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-1))
			} else if document.branchNotice != "" {
				ui.Text(document.branchNotice).Style(s.TextColor(s.Palette.Warning), s.FontSize(theme.FontSize-1), s.SingleLine(true), s.Ellipsis("…")).Tooltip(document.branchNotice)
			} else if document.readOnly {
				ui.Text(tr("Read only")).Style(s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-1))
			}
		})
		ui.Box().Style(s.Height(1), s.Background(s.Palette.Border))
		a.codeDocumentView(document)
	})
}

// codeBlameButton switches between the selected-line annotation and a full
// file blame gutter. The selected-line annotation stays visible in both modes.
func (a *app) codeBlameButton(document *codeDocument) {
	if !codeBlameAvailable(document) {
		return
	}
	tooltip := tr("Show full-file Git blame; keep the selected-line annotation")
	switch {
	case document.state.Buffer.Modified():
		tooltip = tr("Save changes to refresh Git blame")
	case document.blameError != "":
		tooltip = trf("Git blame failed: %s. Click to retry.", document.blameError)
	case document.blameLoading:
		tooltip = tr("Loading Git blame…")
	case document.blameFull:
		tooltip = tr("Hide full-file Git blame; keep the selected-line annotation")
	}
	flatToggleIconButton(tr("Git Blame"), tooltip, blameIcon, 15, 4,
		document.blameFull, func() { a.toggleCodeBlame(document) })
}

func (a *app) codeTabs() {
	c := ui.Current()
	theme := c.Theme()
	ui.ScrollView().Style(s.Direction(s.Horizontal), s.Overflow(s.ScrollX), s.Width(s.Fill)).Children(func() {
		// TODO(mygo 1.0): ui.TabsBase takes a signal in 1.0, not a pointer: keep a.code.activeTab in a *ui.Signal and pass it
		tabs := ui.TabsBase(&a.code.activeTab)
		barTab(tabs.List)
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Gap is an attribute now: put s.Gap(…) in the element's Style, given a signal or a function of the state
		tabs.List.Gap(2).Padding(4).Background(s.Palette.Background).Children(func() {
			closePath := ""
			// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			for index, path := range a.code.tabs {
				document := a.code.documents[path]
				// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
				c.Key("code-tab:" + path)
				// TODO(mygo 1.0): .Tab() takes no index in 1.0: the first call makes tab 0, the next tab 1, so call it in their order (it was index)
				// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
				// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
				// TODO(mygo 1.0): .Gap is an attribute now: put s.Gap(…) in the element's Style, given a signal or a function of the state
				tab := tabs.Tab().Gap(6).Padding(5, 8).Radius(theme.Radius).
					Label(tr("Editor tab") + " " + path)
				if index == a.code.activeTab {
					tab.Background(s.Palette.Surface)
				} else if tab.Hovered() {
					tab.Background(s.Palette.SurfaceHover)
				}
				tab.PopoverMenu(func(m *ui.Menu) {
					// TODO(mygo 1.0): c.Services is gone: take c := ui.Current() before a goroutine starts and change signals in c.Post
					a.codeTabMenu(m, path, index, c.Services())
				})
				if tab.DoubleClicked() && a.code.preview == path {
					a.code.preview = ""
				}
				tab.Children(func() {
					fileTypeMark(path, 12, false)
					title := ui.Text(filepath.Base(path)).Style(s.SingleLine(true), s.MaxWidth(180)).Tooltip(path)
					if a.code.preview == path {
						// TODO(mygo 1.0): .Italic is an attribute now: put s.Italic(true) in the element's Style, given a signal or a function of the state
						title.Italic()
					}
					if document != nil && document.saveError != "" {
						ui.Icon(conflictIcon).Style(s.FontSize(12), s.TextColor(s.Palette.Danger))
					}
					close := compactIconButton(navButtonBase()).Label(tr("Close") + " " + path).
						Tooltip(tr("Close tab")).Disabled(a.code.fileOperationBusy)
					close.Children(func() {
						// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
						if codeDocumentModified(document) && !close.Hovered() {
							ui.Text("●").Style(s.FontSize(10), s.TextColor(s.Palette.Text)).Label(tr("Unsaved changes"))
						} else {
							ui.Icon(closeIcon).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
						}
					})
					// TODO(mygo 1.0): this handler changes closePath, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
					close.OnClick(func() {
						closePath = path
					})
				})
			}
			if closePath != "" {
				a.closeCodeFile(closePath)
			}
		})
	})
	ui.Box().Style(s.Height(1), s.Background(s.Palette.Border))
}

func (a *app) codeEmptyEditor() {
	ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(10), s.Padding(24)).Children(func() {
		ui.Icon(fileCodeIcon).Style(s.FontSize(30), s.TextColor(s.Palette.TextMuted))
		ui.Text(tr("Open a file from the explorer")).Style(s.FontWeight(s.Bold))
		ui.Text(tr("Use Quick open to filter paths, then press Enter")).Style(s.TextColor(s.Palette.TextMuted), s.TextAlign(s.Center))
	})
}

func (a *app) codeDocumentView(document *codeDocument) {
	c := ui.Current()
	if document.binary {
		binaryFileView(document.path, document.imagePreview, nil)
		return
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if document.loadError != "" {
		ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(8)).Children(func() {
			ui.Text(tr("The file could not be read.")).Style(s.FontWeight(s.Bold))
			ui.Text(document.loadError).Style(s.TextColor(s.Palette.Danger))
			navButton(tr("Try again")).OnClick(func() {
				a.requestCodeDocument(document)
			})
		})
		return
	}
	if document.state == nil {
		if document.loading {
			loadingPane("Loading file", "Loading file…")
		}
		return
	}
	a.applyCodeEditorPreferences(document.state)
	// TODO(mygo 1.0): c.Services is gone: take c := ui.Current() before a goroutine starts and change signals in c.Post
	document.blameAvatarInvalidate = c.Services().Invalidate
	a.syncLanguageDocumentFeatures(document)
	a.syncCodeBlame(document)
	settings := effectiveBuiltInEditorPreferences(a.settings)
	source := func() {
		if !settings.EditorMinimap {
			editorView := editor.View(document.state).Grow(1).FillWidth().ReadOnly(document.readOnly || document.loading || document.blameRevision != "")
			a.keyboardPane("code-editor", editorView).Label(tr("Code editor")).Style(s.MinWidth(0))
			a.closeCodeBlameCardIfDismissed(document)
			return
		}
		ui.Row().Style(s.Grow(1), s.Width(s.Fill), s.MinWidth(0)).Children(func() {
			editorView := editor.View(document.state).Grow(1).FillWidth().FillHeight().ReadOnly(document.readOnly || document.loading || document.blameRevision != "")
			a.keyboardPane("code-editor", editorView).Label(tr("Code editor")).Style(s.MinWidth(0))
			a.closeCodeBlameCardIfDismissed(document)
			a.codeMinimap(document)
		})
	}
	content := source
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if settings.EditorStickyScroll {
		content = func() {
			ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.Height(s.Fill), s.MinWidth(0)).Children(func() {
				a.codeStickySymbolHeader(document)
				source()
			})
		}
	}
	// While the file's blame shows, the source is all there is: neither the
	// side-by-side preview nor the full-width editor, which have no blame, so
	// the Markdown reads as text beside who wrote each line. They return when
	// the blame is turned off.
	if !a.settings.MarkdownPreview || !isMarkdownDocument(document.path) || codeBlameShown(document) {
		content()
		return
	}
	// Editing in the preview slides the source away and lets the preview take
	// the whole width. open eases from 0 (side by side) to 1 (preview only).
	canEdit := !document.readOnly && !document.loading && document.blameRevision == ""
	host := ui.Box().Style(s.Grow(1), s.Width(s.Fill), s.MinWidth(0), s.MinHeight(0))
	// Only the button animates. A new key starts at its target, so every
	// document gets one, and the setting never slides in from the last file's
	// state. Loading is left out of the target for the same reason.
	if a.code.markdownEditPath != document.path {
		a.code.markdownEditPath = document.path
		a.code.markdownEditEpoch++
	}
	open := b2f(a.settings.MarkdownEditing && !document.readOnly && document.blameRevision == "")
	if paneCollapseDuration > 0 {
		// TODO(mygo 1.0): animations keyed on an element are gone: make an animated value once (ui.AnimateTo, ui.Spring) or animate the element's style with ui.Animate(…)
		open = host.Animate(fmt.Sprintf("markdown-edit:%d", a.code.markdownEditEpoch), open, paneCollapseDuration)
	}
	if !canEdit {
		open = 0
	}
	host.Children(func() {
		if open <= 0 {
			paneSplitPercent(&a.code.markdownPreviewPercent, content, func() {
				a.codeMarkdownPreview(document)
			}).Style(s.Width(s.Fill), s.Height(s.Fill))
			return
		}
		ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.MinWidth(0)).Children(func() {
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if open < 1 {
				// The source keeps its side-by-side width while it narrows to nothing.
				width := host.Bounds().W * a.code.markdownPreviewPercent / 100 * (1 - open)
				// TODO(mygo 1.0): .Width(width) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Style(s.Width(width), s.Height(s.Fill), s.NoShrink(true), s.MinWidth(0), s.Overflow(s.ClipX)).Children(content)
			}
			ui.Column().Style(s.Grow(1), s.Height(s.Fill), s.MinWidth(0)).Children(func() {
				a.codeMarkdownPreview(document)
			})
		})
	})
}

func (a *app) codeStickySymbolHeader(document *codeDocument) {
	c := ui.Current()
	if document == nil || document.state == nil || document.state.Buffer == nil {
		return
	}
	first, _ := document.state.VisibleLines()
	if first <= 0 {
		return
	}
	buffer := document.state.Buffer
	if buffer.LineCount() == 0 {
		return
	}
	offset := buffer.Offset(editor.Pos{Line: min(first, buffer.LineCount()-1)})
	crumb := document.stickyMemo.cachedSymbolBreadcrumb(buffer, document.symbols, offset)
	if crumb == "" {
		return
	}
	// TODO(mygo 1.0): .Background(s.Palette.Surface.Alpha(0.92)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Style(s.Width(s.Fill), s.Padding(4, 12), s.Background(s.Palette.Surface.Alpha(0.92))).Children(func() {
		// TODO(mygo 1.0): .FontSize(c.Theme().FontSize - 1) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(crumb).Style(s.FontSize(c.Theme().FontSize-1), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
	})
	ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(s.Palette.Border))
}

func (a *app) codeMinimap(document *codeDocument) {
	if document == nil || document.state == nil {
		return
	}

	editor.Minimap(document.state).Width(86).FillHeight().Background(s.Palette.Surface.Alpha(0.55)).Label(tr("Minimap"))
}

func isMDXDocument(name string) bool {
	return strings.EqualFold(filepath.Ext(name), ".mdx")
}

func isMarkdownDocument(name string) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".md", ".markdown", ".mdx":
		return true
	default:
		return false
	}
}

func (a *app) focusCodeQuickOpen() {
	a.code.sidebar = codeSidebarFiles
	a.workspacePaneCollapsed[sectionCode] = false
	a.sectionSearch[sectionCode].Focus()
}

func (a *app) focusCodeSearch() {
	a.code.sidebar = codeSidebarSearch
	a.workspacePaneCollapsed[sectionCode] = false
	a.code.searchFocus.Focus()
}

func (a *app) focusCodeReplace() {
	a.focusCodeSearch()
	a.code.searchReplaceOpen = true
	a.code.searchReplaceFocus.Focus()
}
