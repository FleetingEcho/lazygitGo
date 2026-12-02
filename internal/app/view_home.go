package app

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

const (
	pickerHeaderHeight   float32 = 60
	pickerFooterHeight   float32 = 32
	pickerContentWidth   float32 = 1200
	pickerSplitMinWidth  float32 = 780
	recentSearchHeight   float32 = 42
	recentHeaderHeight   float32 = 39
	recentFooterHeight   float32 = 36
	recentRowHeight      float32 = 74
	recentSplitRowHeight float32 = 86
	recentRowGap         float32 = 8
	recentListPadding    float32 = 10
	recentScrollbarGap   float32 = 8
)

func (a *app) welcomeView(c *ui.Context, topInset float32) {
	switch a.state {
	case stateCloning:
		a.cloneProgressView(c)
		return
	case stateLoading:
		a.loadingView(c)
		return
	}

	width, height := c.Size()
	editorMode := a.pickerOpenMode == int(openAllowPlainEditor)
	all := filterRecentMode(a.recentRepositories, "", &editorMode)
	anyHistory := len(all) > 0
	hasHistory := anyHistory && !a.settings.HomeRecentHidden
	split := hasHistory && !a.pickerStacked && width >= pickerSplitMinWidth
	a.visibleRecent = filterRecentMode(a.recentRepositories, a.recentFilter, &editorMode)
	a.sortVisibleRecent()
	if !slices.Contains(a.visibleRecent, a.selectedRecent) {
		a.selectedRecent = -1
		if len(a.visibleRecent) > 0 {
			a.selectedRecent = a.visibleRecent[0]
		}
	}

	if hasHistory && len(a.visibleRecent) > 0 && (a.shellOverlayOpen == nil || !a.shellOverlayOpen()) {
		c.OnWindowShortcut(0, ui.KeyUp, func() { a.moveRecentSelection(-1) })
		c.OnWindowShortcut(0, ui.KeyDown, func() { a.moveRecentSelection(1) })
	}

	viewport := max(height-topInset-pickerHeaderHeight-pickerFooterHeight-2, 0)
	theme := c.Theme()
	a.observeClicks(ui.Box(c).Fill().Background(theme.Background)).Children(func() {
		a.homeBackgroundView(c)
		ui.Column(c).Fill().Children(func() {
			a.pickerHeaderView(c, anyHistory, hasHistory, width >= pickerSplitMinWidth, split)
			ui.Divider(c)
			ui.Scroll(c).Grow(1).FillWidth().MinHeight(0).Children(func() {
				switch {
				case !hasHistory:
					ui.Column(c).FillWidth().MinHeight(viewport).Padding(24, 20).
						Center().Children(func() {
						a.pickerLauncher(c, false, true)
					})
				case split:
					ui.Row(c).FillWidth().MaxWidth(pickerContentWidth).AlignSelf(ui.Center).
						MinHeight(viewport).AlignItems(ui.Stretch).Padding(48, 20, 28).Gap(40).Children(func() {
						a.pickerLauncher(c, true, false)
						a.recentSectionView(c, len(all), true)
					})
				default:
					ui.Column(c).FillWidth().MaxWidth(pickerContentWidth).AlignSelf(ui.Center).
						MinHeight(viewport).Padding(26, 30, 24).Gap(28).Children(func() {
						a.pickerLauncher(c, false, false)
						a.recentSectionView(c, len(all), false)
					})
				}
			})
			ui.Divider(c)
			a.pickerFooterView(c)
		})
	})
}

func (a *app) moveRecentSelection(delta int) { a.moveRecentSelectionFrom(delta, false) }

// moveRecentSelectionFrom chooses another repository. With fromRow, Up from the
// first one leaves the list for the filter and the sort buttons above it; from a
// field the keys only walk the list.
func (a *app) moveRecentSelectionFrom(delta int, fromRow bool) {
	current := slices.Index(a.visibleRecent, a.selectedRecent)
	if fromRow && current <= 0 && delta < 0 && a.homeRowStop >= 0 && a.homeRowStop < len(a.buttons) {
		// Up from the first repository goes on to the filter and the sort buttons.
		a.buttonVertical(a.homeRowStop, -1)
		return
	}
	next := min(max(current+delta, 0), len(a.visibleRecent)-1)
	a.selectedRecent = a.visibleRecent[next]
	a.revealRecent = true
}

func (a *app) pickerHeaderView(c *ui.Context, anyHistory, hasHistory, wide, split bool) {
	theme := c.Theme()
	header := ui.Row(c).FillWidth().Height(pickerHeaderHeight).Shrink(0).Padding(0, 20).
		AlignItems(ui.Center).Gap(10)
	// The header is the page's toolbar: Up with nothing above straight on
	// goes to its buttons, as on a repository's pages (toolbarAbove).
	if r := header.LayoutBounds(); r.W > 0 {
		if a.keyboardRects == nil {
			a.keyboardRects = map[string]ui.Rect{}
		}
		a.keyboardRects["toolbar"] = r
	}
	header.Children(func() {
		// The icon already sits at the left of the tab bar above, which is also
		// the Home button, so the header carries the name alone.
		ui.Column(c).Gap(2).Grow(1).MinWidth(0).Children(func() {
			ui.Text(c, appName).FontSize(18).Bold().SingleLine()
			ui.Text(c, tr("A native Git client, built on Lazygit")).
				FontSize(theme.FontSize - 2).TextColor(theme.TextMuted).SingleLine()
		})
		ui.Row(c).AlignItems(ui.Center).Gap(2).Padding(2).
			Background(a.homePanel(theme.Background)).Border(1, theme.Border).Radius(7).Children(func() {
			a.pickerLayoutButton(c, "Side-by-side layout", splitIcon, false, hasHistory && wide, split)
			a.pickerLayoutButton(c, "Stacked layout", splitBelowIcon, true, hasHistory, !split && hasHistory)
		})
		if anyHistory {
			a.recentToggleButton(c)
		}
		themeButton := navButtonBase(c).Size(32, 32).Radius(6).Center().TextColor(theme.TextMuted)
		if themeButton.Hovered() {
			themeButton.Background(theme.SurfaceHover)
		}
		a.themeMenuButton(c, themeButton)
		flatIconButton(c, "Keyboard shortcuts", "Keyboard shortcuts (F1)", keyboardIcon, 16, 8, false, a.openKeybindings)
		flatIconButton(c, "Settings", "Settings (Ctrl+,)", settingsIcon, 16, 8, false, a.openSettings)
	})
}

// recentToggleButton shows or hides the recent list, so a Home image can be
// seen whole. The choice is a saved setting, also offered in Appearance.
func (a *app) recentToggleButton(c *ui.Context) {
	label, icon := "Hide recent repositories", eyeOffIcon
	if a.settings.HomeRecentHidden {
		label, icon = "Show recent repositories", eyeIcon
	}
	flatIconButton(c, label, label, icon, 16, 8, false, func() {
		a.settings.HomeRecentHidden = !a.settings.HomeRecentHidden
		a.saveSettings()
	})
}

func (a *app) pickerLayoutButton(c *ui.Context, label string, icon *ui.SVG, stacked, enabled, selected bool) {
	theme := c.Theme()
	button := navButtonBase(c.Key(label)).Label(tr(label)).Tooltip(tr(label)).
		Disabled(!enabled).Selected(selected).Size(24, 22).Radius(5).Center()
	switch {
	case selected:
		button.Background(theme.Accent.Alpha(0.16)).TextColor(theme.Accent)
	case enabled && button.Hovered():
		button.Background(theme.SurfaceHover)
	}
	button.Children(func() { ui.Icon(c, icon).FontSize(14) })
	button.OnClick(func() { a.pickerStacked = stacked })
}

func (a *app) pickerFooterView(c *ui.Context) {
	theme := c.Theme()
	ui.Row(c).FillWidth().Height(pickerFooterHeight).Shrink(0).Padding(0, 20).
		AlignItems(ui.Center).Gap(10).Children(func() {
		ui.Row(c).Grow(1).MinWidth(0).Justify(ui.Start).Children(func() {
			navButtonBase(c).Label(tr("Git hosting settings")).Tooltip(tr("Create, edit and load named Git hosting settings")).
				Height(26).Padding(0, 7).AlignItems(ui.Center).TextColor(theme.TextMuted).
				Children(func() { ui.Icon(c, gitIcon).FontSize(15) }).OnClick(a.openHostingAccess)
		})
		navButtonBase(c).Label(tr("Keyboard shortcuts")).Height(26).Padding(0, 6).
			AlignItems(ui.Center).Gap(7).TextColor(theme.TextMuted).Children(func() {
			ui.Icon(c, keyboardIcon).FontSize(12)
			pickerKeyHint(c, "F1")
			ui.Text(c, tr("Keyboard shortcuts")).FontSize(11).SingleLine()
		}).OnClick(a.openKeybindings)
		ui.Row(c).Grow(1).MinWidth(0).Justify(ui.End).Children(func() {
			hint := ui.Text(c, "lazygitGo <path>").FontSize(11).SingleLine().TextColor(theme.TextMuted)
			a.terminalLaunchTooltip(c, hint)
		})
	})
}

// terminalCardGrace is how long the terminal card stays after the pointer
// leaves its hint and the card, for the way across between them.
const terminalCardGrace = 300 * time.Millisecond

// terminalLaunchTooltip explains opening a path from the terminal. The commands
// sit in monospace badges so they read as something to type, apart from the
// sentences around them. On macOS, where the app installs the command itself,
// its title row carries a button that installs it in one click, so the card
// is a hover popover the pointer can enter rather than a tooltip.
func (a *app) terminalLaunchTooltip(c *ui.Context, anchor ui.Element) {
	theme := c.Theme()
	switch {
	case anchor.Hovered() || a.terminalCardHover:
		a.terminalCardLeft = time.Time{}
		if !a.terminalCard {
			a.terminalCard, a.terminalCardChecked = true, false
		}
	case a.terminalCard && a.terminalCardLeft.IsZero():
		a.terminalCardLeft = time.Now()
		if update := a.update; update != nil {
			time.AfterFunc(terminalCardGrace, func() { update(func() {}) })
		}
	case a.terminalCard && time.Since(a.terminalCardLeft) >= terminalCardGrace:
		a.terminalCard, a.terminalCardHover = false, false
	}
	if !a.terminalCard {
		return
	}
	installable := cliCommandSupported() && a.installTerminalCommand != nil
	if installable && !a.terminalCardChecked {
		a.terminalCardHere, a.terminalCardChecked = cliCommandPointsHere(), true
	}
	panel := ui.PopoverBase(c, anchor, &a.terminalCard, func(tip ui.Element) {
		tip.Padding(10, 12).Radius(theme.Radius+2).Background(theme.Surface).Border(1, theme.Border).
			Shadow(0, 2, 10, 0, ui.RGBA(0, 0, 0, 0.25)).Margin(2, 0, 2, 0).
			Children(func() {
				ui.Column(c).Gap(8).Children(func() {
					ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
						ui.Icon(c, terminalIcon).FontSize(14).TextColor(theme.Accent)
						ui.Text(c, tr("Open a repository or folder from the terminal")).Bold().TextColor(theme.Text).Grow(1)
						if installable {
							a.terminalInstallButton(c)
						}
					})
					ui.Column(c).Gap(5).Children(func() {
						for _, command := range []string{"lazygitGo .", "lazygitGo ~/work/project", "lazygitGo ssh://user@host/path"} {
							ui.Box(c).Padding(3, 8).Radius(theme.Radius).
								Background(theme.Accent.Alpha(0.12)).Border(1, theme.Accent.Alpha(0.3)).Children(func() {
								ui.Text(c, command).Font(a.settings.BufferFont).FontSize(theme.FontSize - 1).
									TextColor(theme.Text).SingleLine()
							})
						}
					})
					ui.Text(c, tr("If the app is already running, the path opens in a new tab.")).
						TextColor(theme.TextMuted).FontSize(theme.FontSize - 1)
				})
			})
	})
	a.terminalCardHover = panel.Valid() && panel.Hovered()
}

// terminalInstallButton installs the terminal command in one click. Once it
// is installed for this app, it shows so with a check, and a click installs
// it again, as after the link was changed by hand.
func (a *app) terminalInstallButton(c *ui.Context) {
	theme := c.Theme()
	switch {
	case a.terminalInstalling:
		flatIconButton(c, "Installing the terminal command", "Installing the terminal command", downloadIcon, 14, 4, true, func() {})
	case a.terminalCardHere:
		button := navButtonBase(c).Padding(4).Radius(theme.Radius)
		button.Label(tr("Reinstall the lazygitGo terminal command")).
			Tooltip(tr("The terminal command is installed. Click to reinstall it."))
		if button.Hovered() {
			button.Background(theme.SurfaceHover)
		}
		button.Children(func() {
			ui.Icon(c, checkCircleIcon).FontSize(14).TextColor(theme.Success)
		})
		if button.Clicked() {
			a.installTerminalCommand()
		}
	default:
		// The arrow bobs into its tray to draw the eye to the one thing
		// left to do here.
		button := navButtonBase(c).Padding(4).Radius(theme.Radius)
		button.Label(tr("Install the lazygitGo terminal command")).
			Tooltip(tr("Link lazygitGo into /usr/local/bin so lazygitGo . opens a folder from a terminal"))
		if button.Hovered() {
			button.Background(theme.SurfaceHover)
		}
		button.Children(func() { bobbingDownloadIcon(c, 14, theme.Accent) })
		if button.Clicked() {
			a.installTerminalCommand()
		}
	}
}

// bobbingDownloadIcon draws downloadIcon's arrow moving gently up and down
// over its still tray, once every 1.2 seconds. Where the system asks for less
// motion, the arrow keeps still.
func bobbingDownloadIcon(c *ui.Context, size float32, color ui.Color) ui.Element {
	return ui.Box(c).Size(size, size).Shrink(0).Draw(func(p *ui.Painter, r ui.Rect) {
		// downloadIcon's 16-unit box, scaled to the icon's size.
		unit := r.W / 16
		at := func(x, y float32) (float32, float32) { return r.X + x*unit, r.Y + y*unit }
		var dy float32
		if !p.Preferences().ReduceMotion {
			const period = 1200
			phase := float64(p.Now().UnixMilli()%period) / period
			dy = float32(math.Sin(2*math.Pi*phase)) * 1.3
			// A slow wave: 30 frames a second is smooth enough and spares
			// the display's full rate.
			p.AnimationFrameRate(30)
		}
		width := 1.5 * unit
		var arrow ui.Path
		arrow.MoveTo(at(8, 2.6+dy)).LineTo(at(8, 9.8+dy))
		arrow.MoveTo(at(4.8, 6.7+dy)).LineTo(at(8, 9.8+dy)).LineTo(at(11.2, 6.7+dy))
		p.StrokePath(&arrow, width, color)
		// x and y scale downloadIcon's units for the four numbers QuadTo
		// takes.
		x := func(v float32) float32 { return r.X + v*unit }
		y := func(v float32) float32 { return r.Y + v*unit }
		var tray ui.Path
		tray.MoveTo(at(2.9, 11.4)).LineTo(at(2.9, 12.7)).QuadTo(x(2.9), y(13.8), x(4), y(13.8)).
			LineTo(at(12, 13.8)).QuadTo(x(13.1), y(13.8), x(13.1), y(12.7)).LineTo(at(13.1, 11.4))
		p.StrokePath(&tray, width, color)
	})
}

func pickerKeyHint(c *ui.Context, key string) {
	theme := c.Theme()
	ui.Box(c).Padding(1, 4).Center().Radius(4).Border(1, theme.Border).Children(func() {
		ui.Text(c, key).FontSize(11).TextColor(theme.TextMuted)
	})
}

func (a *app) pickerLauncher(c *ui.Context, split, empty bool) {
	theme := c.Theme()
	editorMode := a.pickerOpenMode == int(openAllowPlainEditor)
	launcher := ui.Column(c.Key("workspace-launcher")).Gap(22).FillWidth()
	align := ui.Center
	titleSize := float32(30)
	switch {
	case split:
		launcher.Width(310).Shrink(0).AlignSelf(ui.Start).Padding(6, 0, 0).Gap(25)
		align = ui.Start
	case empty:
		launcher.MaxWidth(650)
		titleSize = 36
	}
	launcher.Children(func() {
		ui.Column(c).AlignItems(align).Gap(8).Children(func() {
			ui.Text(c, strings.ToUpper(tr("Workspace"))).FontSize(10).LetterSpacing(1.5).
				Bold().TextColor(theme.TextMuted)
			ui.Text(c, tr("Open a workspace")).FontSize(titleSize).Bold()
			ui.Text(c, tr("Pick up where you left off, or start something new.")).
				FontSize(14).TextAlign(align).TextColor(theme.TextMuted)
		})
		a.pickerOpenModeControl(c, &a.pickerOpenMode, split).OnChange(func() {
			a.recentFilter = ""
			a.selectedRecent = -1
		})
		a.pickerPathView(c, editorMode, split)
		switch {
		case a.state == stateError:
			a.pickerErrorView(c)
		case a.offerInitPath != "":
			a.initPromptView(c)
		}
		if split {
			ui.Divider(c)
		}
		if !editorMode {
			a.pickerActionsView(c, split)
		}
	})
}

func (a *app) pickerOpenModeControl(c *ui.Context, selected *int, split bool) ui.Element {
	theme := c.Theme()
	labels := []string{"Git repository", "Editor"}
	icons := []*ui.SVG{branchIcon, fileCodeIcon}
	c.Key("workspace-mode")
	parts := ui.SegmentedBase(c, selected, len(labels))
	// Left and Right choose the mode; Up and Down leave it.
	recordedChoice(parts.Track, selected, len(labels))
	track := parts.Track.Width(290).MaxWidthPercent(100).AlignSelf(ui.Center).
		Height(48).AlignItems(ui.Stretch).Padding(4).Gap(4).Radius(9).Background(a.homePanel(theme.Background)).
		Border(1, theme.Border).Label(tr("Open mode"))
	if split {
		track.FillWidth()
	}
	track.Children(func() {
		for i, label := range labels {
			chosen := i == *selected
			segment := parts.Segment(i).Grow(1).Basis(0).MinWidth(0).Radius(6).Center().Gap(7)
			switch {
			case chosen:
				segment.Background(theme.Accent.Alpha(0.16)).TextColor(theme.Accent)
			case segment.Hovered():
				segment.Background(theme.SurfaceHover)
			default:
				segment.TextColor(theme.TextMuted)
			}
			segment.Children(func() {
				ui.Icon(c, icons[i]).FontSize(14)
				text := ui.Text(c, tr(label)).FontSize(12).SingleLine()
				if chosen {
					text.Bold()
				}
			})
		}
	})
	return track
}

func (a *app) pickerPathView(c *ui.Context, editorMode, split bool) {
	theme := c.Theme()
	label, placeholder := "Repository path", "/path/to/repository"
	if editorMode {
		label, placeholder = "Folder path", "/path/to/folder"
	}
	width, _ := c.Size()
	stack := split || width < 480
	ui.Column(c).FillWidth().Gap(6).Children(func() {
		ui.Text(c, tr(label)).AlignSelf(ui.Start).FontSize(12).Bold().
			OnClick(func() { a.pickerPathFocus.Focus(c) })
		fields := ui.Row
		if stack {
			fields = ui.Column
		}
		fields(c).FillWidth().Gap(10).Children(func() {
			bar := ui.Row(c.Key("workspace-path-field")).Height(44).Padding(0, 13).
				AlignItems(ui.Center).Gap(10).Background(a.homePanel(theme.Surface)).
				Border(1, theme.Border).Radius(8)
			if stack {
				bar.FillWidth()
			} else {
				bar.Grow(1).MinWidth(0)
			}
			bar.Children(func() {
				ui.Icon(c, folderIcon).FontSize(16).TextColor(theme.TextMuted)
				recordedInput(ui.TextInputBase(c.Key("workspace-path"), &a.path)).
					Label(tr(label)).Placeholder(tr(placeholder)).Bind(&a.pickerPathFocus).AutoFocus().
					Grow(1).MinWidth(0).Height(38).OnSubmit(a.openFromPicker)
			})
			// A solid accent fill is harsh (saturated orange on white, bright blue
			// on dark), so the button is a tint of the accent with a matching
			// outline. On dark the tint is stronger: a faint one sinks into the
			// panel, and this is the page's main action.
			fill, line, hover := float32(0.14), float32(0.5), float32(0.24)
			if theme.Dark {
				fill, line, hover = 0.30, 0.75, 0.42
			}
			browse := navButton(c.Key("workspace-browse"), "").
				Background(theme.Accent.Alpha(fill)).Border(1, theme.Accent.Alpha(line))
			browse.Label(tr("Browse folder")).Tooltip(tr("Choose a folder — it opens once you pick it")).
				Height(44).Padding(0, 18).Radius(8).Center().Gap(9)
			if browse.Hovered() {
				browse.Background(theme.Accent.Alpha(hover))
			}
			if stack {
				browse.FillWidth()
			} else {
				browse.MinWidth(162)
			}
			browse.Children(func() {
				icon := ui.Icon(c, folderIcon).FontSize(16)
				text := ui.Text(c, tr("Browse folder")).Bold().SingleLine()
				icon.TextColor(theme.Accent)
				text.TextColor(theme.Text)
			}).OnClick(a.browse)
		})
		ui.Row(c).AlignItems(ui.Center).Gap(4).Children(func() {
			pickerKeyHint(c, "↵")
			ui.Text(c, tr("Enter opens the path")).FontSize(11).TextColor(theme.TextMuted)
		})
	})
}

func (a *app) pickerActionsView(c *ui.Context, split bool) {
	layout := ui.Row
	if split {
		layout = ui.Column
	}
	actions := layout(c).Gap(8)
	if !split {
		actions.AlignSelf(ui.Center).Justify(ui.Center).Wrap()
	}
	actions.Children(func() {
		pickerAction(c, "Clone repository", "From a remote Git URL", downloadIcon, split, a.openCloneForm)
		pickerAction(c, "Open SSH", "Connect to a remote workspace", remotesIcon, split, a.openSSHWorkspacePicker)
		if a.openOverviewTab != nil {
			pickerAction(c, "Overview", "View your repositories together", workspaceOverviewIcon, split, a.openOverviewPicker)
		}
	})
}

func pickerAction(c *ui.Context, label, description string, icon *ui.SVG, split bool, run func()) {
	theme := c.Theme()
	button := navButtonBase(c.Key(label)).Label(tr(label)).Tooltip(tr(description)).
		AlignItems(ui.Center).Padding(0, 12).Gap(12).Radius(8)
	if split {
		button.FillWidth().Height(50)
	} else {
		button.Height(38).Border(1, theme.Border)
	}
	if button.Hovered() {
		button.Background(theme.SurfaceHover)
	}
	button.Children(func() {
		ui.Icon(c, icon).FontSize(16).TextColor(theme.Accent)
		if split {
			ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
				ui.Text(c, tr(label)).FontSize(14).SingleLine()
				ui.Text(c, tr(description)).FontSize(11).TextColor(theme.TextMuted).SingleLine()
			})
			ui.Icon(c, chevronRightIcon).FontSize(13).TextColor(theme.TextMuted)
		} else {
			ui.Text(c, tr(label)).FontSize(14).SingleLine()
		}
	}).OnClick(run)
}

func (a *app) recentSectionView(c *ui.Context, total int, split bool) {
	theme := c.Theme()
	services := c.Services()
	editorMode := a.pickerOpenMode == int(openAllowPlainEditor)
	title, searchLabel, noMatches := "Recent repositories", "Search recent repositories", "No repositories match your search"
	columnLabel, singular, plural := "Repository / branch", "%d repository", "%d repositories"
	actionWidth := float32(84)
	if editorMode {
		title, searchLabel, noMatches = "Recent folders", "Search recent folders", "No folders match your search"
		columnLabel, singular, plural = "Folder", "%d folder", "%d folders"
		actionWidth = 56
	}
	width, _ := c.Size()
	showTime := width >= 490
	rowHeight := recentRowHeight
	gap := float32(12)
	section := ui.Column(c.Key("workspace-recent")).Grow(1).MinWidth(0)
	if split {
		rowHeight = recentSplitRowHeight
		gap = 20
	} else {
		section.FillWidth()
	}
	section.Gap(gap).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Wrap().Children(func() {
			ui.Row(c).AlignItems(ui.Center).Gap(8).Grow(1).Children(func() {
				ui.Text(c, tr(title)).FontSize(20).Bold()
				ui.Text(c, strconv.Itoa(total)).FontSize(theme.FontSize - 1).TextColor(theme.TextMuted)
			})
			filter := recordedInput(ui.SearchField(c.Key("recent-filter"), &a.recentFilter))
			// Down chooses among the matching repositories, as it always
			// has; Up leaves the filter for the header's buttons.
			if stop := a.lastRecorded; stop >= 0 {
				a.onElementShortcut(filter, 0, ui.KeyUp, shortcut("home/filter-up", "Up", tr("Move up out of the filter")), func() {
					a.buttonVertical(stop, -1)
				})
			}
			filter.
				Label(tr(searchLabel)).Placeholder(tr("Filter by name or path")).
				Width(234).MaxWidthPercent(100).Height(recentSearchHeight).FontSize(theme.FontSize).Radius(8).
				Background(a.homePanel(theme.Surface)).
				OnSubmit(func() {
					if a.selectedRecent >= 0 {
						a.openRecent(a.recentRepositories[a.selectedRecent].Path)
					}
				})
		})

		ui.Column(c).FillWidth().Grow(1).Background(a.homePanel(theme.Surface)).Border(1, theme.Border).Radius(12).Clip().Children(func() {
			ui.Row(c).FillWidth().Height(recentHeaderHeight).Padding(0, 16+recentListPadding+recentScrollbarGap, 0, 16+recentListPadding).AlignItems(ui.Center).
				Background(a.homePanel(theme.SurfaceHover)).Gap(8).Children(func() {
				a.recentSortHeader(c, columnLabel, true, 0)
				if showTime {
					a.recentSortHeader(c, "Last opened", false, recentTimeWidth)
				}
				ui.Box(c).Width(actionWidth)
			})
			ui.Divider(c)
			minRowsHeight := 2*rowHeight + recentRowGap + 2*recentListPadding
			switch {
			case len(a.visibleRecent) == 0:
				ui.Column(c).FillWidth().Grow(1).MinHeight(minRowsHeight).
					Background(a.homePanel(theme.Background)).Center().Gap(7).Padding(26).Children(func() {
					ui.Icon(c, searchIcon).FontSize(20).TextColor(theme.TextMuted)
					ui.Text(c, tr(noMatches)).Bold()
					ui.Text(c, tr("Try a different name or path.")).TextColor(theme.TextMuted)
				})
			default:
				list := ui.Scroll(c).FillWidth().Grow(1).Basis(0).MinHeight(minRowsHeight).
					Background(a.homePanel(theme.Background)).KeepScrollbars(true).Label(tr(title))
				// The chosen row is the list's one stop; for the arrows it
				// stands for the whole list (recentRowView).
				a.homeListRect = list.LayoutBounds()
				list.Children(func() {
					ui.Column(c).FillWidth().Padding(recentListPadding, recentListPadding+recentScrollbarGap, recentListPadding, recentListPadding).Gap(recentRowGap).Children(func() {
						for _, i := range a.visibleRecent {
							a.recentRowView(c, i, rowHeight, showTime, services)
						}
					})
				})
			}
			ui.Divider(c)
			ui.Row(c).FillWidth().Height(recentFooterHeight).Padding(0, 16).AlignItems(ui.Center).Gap(8).Children(func() {
				count := len(a.visibleRecent)
				countLabel := plural
				if count == 1 {
					countLabel = singular
				}
				ui.Text(c, trf(countLabel, count)).Grow(1).MinWidth(0).
					SingleLine().FontSize(theme.FontSize - 1).TextColor(theme.TextMuted)
			})
		})
	})
}

func (a *app) recentRowView(c *ui.Context, i int, height float32, showTime bool, services ui.Services) {
	theme := c.Theme()
	repo := a.recentRepositories[i]
	selected := a.selectedRecent == i
	c.Key(fmt.Sprintf("recent:%t:%s", repo.EditorOnly, repo.Path))
	row := ui.Row(c).FillWidth().Height(height).AlignItems(ui.Stretch).
		Background(a.homePanel(theme.Surface)).Border(1, theme.Border).Radius(8).Clip().
		Focusable().Role(ui.RoleButton).Label(trf("Open %s", repo.Path)).FocusRing(true).AccessSelected(selected)
	stop := -1
	if selected {
		// The list is one stop: the chosen repository. Up and Down choose
		// another; Right goes on to its actions, Left back to the page's left side.
		recordedInput(row)
		stop = a.lastRecorded
		a.homeRowStop = stop
		if stop >= 0 && a.homeListRect.W > 0 {
			a.buttonArea[stop] = a.homeListRect
		}
		if stop >= 0 {
			a.onElementShortcut(row, 0, ui.KeyUp, shortcut("home/recent-up", "Up", tr("Choose the repository above")), func() { a.moveRecentSelectionFrom(-1, true) })
			a.onElementShortcut(row, 0, ui.KeyDown, shortcut("home/recent-down", "Down", tr("Choose the repository below")), func() { a.moveRecentSelection(1) })
			a.onElementShortcut(row, 0, ui.KeyRight, shortcut("home/recent-actions", "Right", tr("Move to the repository's actions")), func() {
				// The last frame's record, whole: this frame draws the
				// row's actions after the row asks for its keys.
				if to, ok := a.buttonEnterPrev[stop]; ok {
					a.focusButton(to, 1)
				} else if to, ok := a.buttonEnter[stop]; ok {
					a.focusButton(to, 1)
				}
			})
			a.onElementShortcut(row, 0, ui.KeyLeft, shortcut("home/recent-left", "Left", tr("Move to the left side of the page")), func() { a.buttonMove(stop, -1) })
		}
	}
	switch {
	case selected:
		row.Background(a.homePanel(theme.Accent.Alpha(0.12).Over(theme.Surface)))
		if a.revealRecent {
			row.ScrollIntoView()
			if !c.FocusTakesText() {
				row.Focus()
			}
			a.revealRecent = false
		}
	case row.Hovered():
		row.Background(a.homePanel(theme.SurfaceHover))
	}
	// Enter and Space open the repository only while the row itself has the
	// focus. On one of its action buttons they belong to that button: More
	// actions opens its menu, it does not open the repository. The row asks for
	// the keys only when no button inside it holds the focus.
	if a.recentRowHandles == nil {
		a.recentRowHandles = map[string]*ui.Handle{}
	}
	selfHandle := a.recentRowHandles[repo.Path]
	if selfHandle == nil {
		selfHandle = &ui.Handle{}
		a.recentRowHandles[repo.Path] = selfHandle
	}
	row.Bind(selfHandle)
	if !selfHandle.FocusWithin(c) || selfHandle.Focused(c) {
		row.OnShortcut(0, ui.KeyEnter, func() { a.openRecent(repo.Path) }).
			OnShortcut(0, ui.KeySpace, func() { a.openRecent(repo.Path) })
	}
	row.Children(func() {
		marker := ui.Box(c).Width(3)
		if selected {
			marker.Background(theme.Accent)
		}
		ui.Row(c).Grow(1).MinWidth(0).AlignItems(ui.Center).Padding(0, 16, 0, 13).Gap(8).Children(func() {
			ui.Box(c).Size(35, 35).Shrink(0).Radius(9).Center().
				Background(theme.Accent.Alpha(0.14)).Children(func() {
				ui.Icon(c, folderIcon).FontSize(16).TextColor(theme.Accent)
			})
			ui.Column(c).Grow(1).MinWidth(0).Gap(2).Padding(0, 0, 0, 4).Children(func() {
				ui.Row(c).AlignItems(ui.Center).Gap(6).MinWidth(0).Children(func() {
					title := ui.Text(c, repo.displayName()).FontSize(14).Bold().SingleLine()
					if repo.renamed() {
						title.Tooltip(repo.Path)
					}
					if repo.Pinned {
						ui.Icon(c, pinIcon).FontSize(12).TextColor(theme.Accent).Shrink(0).
							Label(tr("Pinned")).Tooltip(tr("Pinned to the top"))
					}
				})
				ui.Text(c, repo.Path).FontSize(theme.FontSize - 1).TextColor(theme.TextMuted).SingleLine().Tooltip(repo.Path)
				identity := strings.TrimSpace(repo.Branch)
				if identity == "(no branch)" {
					identity = ""
				}
				if repo.Worktree {
					if identity == "" {
						identity = strings.TrimSpace(repo.WorktreeName)
					}
					if identity == "" {
						identity = tr("Worktree")
					} else {
						identity = tr("Worktree") + " · " + identity
					}
				}
				if !repo.EditorOnly && identity != "" {
					ui.Row(c).AlignItems(ui.Center).Gap(5).Children(func() {
						a.branchBadge(c, identity, repo.Worktree)
						if ownerPath := strings.TrimSpace(repo.RepositoryPath); repo.Worktree && ownerPath != "" {
							ui.Text(c, tr("Main worktree")+" · "+repoName(ownerPath)).
								MinWidth(0).SingleLine().FontSize(theme.FontSize - 1).TextColor(theme.TextMuted).
								Tooltip(tr("Main worktree") + ": " + ownerPath)
						}
					})
				}
			})
			if showTime {
				ui.Text(c, relTime(repo.LastOpened)).Width(recentTimeWidth).Shrink(0).
					SingleLine().FontSize(theme.FontSize - 1).TextColor(theme.TextMuted)
			}
			if !selected {
				a.buttonSuppress++
			}
			before := len(a.buttons)
			if selected {
				// Up and Down on the chosen repository's actions choose the
				// repository above or below, as on the row.
				a.buttonVerticalHook = func(dir float32) {
					a.revealRecent = true
					a.moveRecentSelectionFrom(int(dir), true)
				}
			}
			a.recentRowActions(c, repo, services)
			a.buttonVerticalHook = nil
			if !selected {
				a.buttonSuppress--
			} else if stop >= 0 && len(a.buttons) > before {
				a.buttonEnter[stop], a.buttonReturn[before] = before, stop
			}
		})
	}).OnClick(func() {
		a.selectedRecent = i
		a.openRecent(repo.Path)
	}).PopoverMenu(func(m *ui.Menu) {
		a.recentRowMenu(m, repo, services)
	})
}

func (a *app) recentRowActions(c *ui.Context, repo recentRepository, services ui.Services) {
	theme := c.Theme()
	ui.Row(c).Shrink(0).AlignItems(ui.Center).Children(func() {
		if !repo.EditorOnly {
			// Existing checkouts are one click away from the row, without
			// opening the source repository first or replacing the whole row.
			worktrees := navButtonBase(c).Size(28, 30).Radius(theme.Radius).Center().
				Label(tr("Open worktree") + " " + repo.Path).
				Tooltip(tr("Choose a main or linked worktree to open"))
			if worktrees.Hovered() {
				worktrees.Background(theme.SurfacePressed)
			}
			worktrees.Children(func() {
				ui.Icon(c, worktreesIcon).FontSize(16).TextColor(theme.TextMuted)
			})
			// Only the card whose menu is active owns the shared open state.
			// Binding every row to it makes the next row steal and close the
			// menu during the same frame, when several rows are visible.
			menuOptions := ui.PopoverMenuButtonOptions{At: ui.AnchorBottomEnd, Self: ui.AnchorTopEnd}
			if a.homeWorktrees.source == repo.Path {
				menuOptions.Open = &a.homeWorktrees.menuOpen
			}
			worktrees.PopoverMenuButton(func(m *ui.Menu) {
				a.homeWorktreeMenu(m, repo.Path)
			}, menuOptions)
		}
		editorTooltip := "Open this repository in the editor"
		if repo.EditorOnly {
			editorTooltip = "Open this folder in the editor"
		}
		editor := navButtonBase(c).Size(28, 30).Radius(theme.Radius).Center().
			Label(trf("Open %s in editor", repo.Path)).
			Tooltip(tr(editorTooltip))
		if editor.Hovered() {
			editor.Background(theme.SurfacePressed)
		}
		editor.Children(func() {
			ui.Icon(c, fileCodeIcon).FontSize(16).TextColor(theme.TextMuted)
		})
		if editor.Clicked() {
			a.openRecentInEditor(repo.Path)
		}
		more := navButtonBase(c).Size(28, 30).Radius(theme.Radius).Center().
			Label(tr("More actions") + " " + repo.Path).Tooltip(tr("More actions"))
		if more.Hovered() {
			more.Background(theme.SurfacePressed)
		}
		more.Children(func() {
			ui.Icon(c, moreIcon).FontSize(16).TextColor(theme.TextMuted)
		})
		more.PopoverMenuButton(func(m *ui.Menu) {
			a.recentRowMenu(m, repo, services)
		}, ui.PopoverMenuButtonOptions{At: ui.AnchorBottomEnd, Self: ui.AnchorTopEnd})
	})
}

// recentRowMenu is shared by the More button and the row’s context menu.
func (a *app) recentRowMenu(m *ui.Menu, repo recentRepository, services ui.Services) {
	if m.Item(tr("Open")).Chosen() {
		a.openRecent(repo.Path)
	}
	if m.Item(tr("Open in editor")).Chosen() {
		a.openRecentInEditor(repo.Path)
	}
	if !repo.EditorOnly && a.openTab != nil && m.Item(tr("Open in new tab")).Chosen() {
		a.openTab(repo.Path, a.pickerOpenPolicy())
	}
	if !repo.EditorOnly && m.Item(tr("Open worktree")).Chosen() {
		a.openHomeWorktrees(repo.Path)
	}
	pinLabel := "Pin to top"
	if repo.Pinned {
		pinLabel = "Unpin from top"
	}
	if m.Item(tr(pinLabel)).Chosen() {
		a.setRecentPinned(repo.Path, repo.EditorOnly, !repo.Pinned)
	}
	if m.Item(tr("Copy path")).Chosen() {
		a.notifyCopied(services, "repository path", repo.Path)
	}
	if m.Item(tr("Rename")).Chosen() {
		a.openRecentRename(repo.Path)
	}
	if !repo.EditorOnly && m.Item(tr("Git hosting settings")).Chosen() {
		a.openHostingAccessForRepository(repo.Path)
	}
	if m.Item(tr("Remove from list")).Chosen() {
		// The menu must not rewrite the list this build is reading;
		// view() applies it next pass.
		a.pendingForget = repo.Path
		a.pendingForgetEditorOnly = repo.EditorOnly
	}
}

// sortVisibleRecent orders the filtered list by the clicked column. The default,
// last opened with the newest first, is the history's own order and is left
// alone; the sort is stable, so ties keep that order.
func (a *app) sortVisibleRecent() {
	repos := a.recentRepositories
	// Pinned cards stay on top in every order; the sort only orders each group.
	defer slices.SortStableFunc(a.visibleRecent, func(left, right int) int {
		switch {
		case repos[left].Pinned == repos[right].Pinned:
			return 0
		case repos[left].Pinned:
			return -1
		}
		return 1
	})
	if !a.recentSortByName && !a.recentSortReversed {
		return
	}
	slices.SortStableFunc(a.visibleRecent, func(left, right int) int {
		var order int
		if a.recentSortByName {
			order = strings.Compare(strings.ToLower(repos[left].displayName()), strings.ToLower(repos[right].displayName()))
		} else {
			// Newest first.
			order = cmp.Compare(repos[right].LastOpened, repos[left].LastOpened)
		}
		if a.recentSortReversed {
			order = -order
		}
		return order
	})
}

// recentSortHeader is one column title that sorts by itself when clicked: a
// first click picks the column, the next ones flip its direction. The active
// column shows its direction with a sort icon; the other shows one on hover.
// Each column starts in the direction people expect: names from A to Z, and
// times with the newest first.
func (a *app) recentSortHeader(c *ui.Context, label string, byName bool, width float32) {
	theme := c.Theme()
	active := a.recentSortByName == byName
	name := strings.ToLower(tr(label))
	button := navButtonBase(c).Padding(2, 0).AlignItems(ui.Center).Justify(ui.Start).Gap(5)
	button.Label(trf("Sort by %s", name)).Checked(active)
	tooltip := trf("Sort by %s", name)
	switch {
	case active && !a.recentSortReversed:
		tooltip = trf("Sorted by %s. Click to reverse.", name)
	case active:
		tooltip = trf("Sorted by %s, reversed. Click to restore.", name)
	}
	button.Tooltip(tooltip)
	if width > 0 {
		button.Width(width)
	} else {
		button.Grow(1).MinWidth(0)
	}
	hovered := button.Hovered()
	if button.Clicked() {
		if active {
			a.recentSortReversed = !a.recentSortReversed
		} else {
			a.recentSortByName, a.recentSortReversed = byName, false
		}
	}
	button.Children(func() {
		color, alpha := theme.TextMuted, float32(0.55)
		if active {
			color, alpha = theme.Text, 1
		}
		ui.Text(c, tr(label)).SingleLine().FontSize(theme.FontSize - 1).TextColor(color).Shrink(1).MinWidth(0)
		if active || hovered {
			// Names run A to Z and times newest first, so reversing flips each.
			glyph := sortDescendingIcon
			if byName != (active && a.recentSortReversed) {
				glyph = sortAscendingIcon
			}
			ui.Icon(c, glyph).FontSize(theme.FontSize - 1).TextColor(color.Alpha(alpha)).Shrink(0)
		}
	})
}

// openRecentInEditor opens the repository in a tab and lands on the Code page,
// where its files and the editor are, instead of on the page the settings pick.
func (a *app) openRecentInEditor(path string) {
	if !a.sectionVisible(sectionCode) {
		a.setSectionVisible(sectionCode, true)
		a.saveSettings()
	}
	a.startSectionOnce = sectionCode + 1
	a.openRecent(path)
}

// recentTimeWidth is the last-opened column's width, in the header and in every
// row, wide enough for its title and the sort icon beside it.
const recentTimeWidth = float32(112)
