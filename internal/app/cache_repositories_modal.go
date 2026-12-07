package app

import (
	"fmt"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// repositoryCachesModal replaces the current Settings panel with its child
// manager, so only one primary modal owns input. Confirmation remains a
// separate child overlay in the established app-wide modal layer.
func (a *app) cacheRepositoriesModal() {
	c := ui.Current()
	a.ensureRepositoryCaches()
	theme := c.Theme()
	ui.Overlay(func() {
		back := ui.Row().Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Right(0), s.Bottom(0), s.Justify(s.Center), s.Align(s.Center), s.Background(s.RGBA(0, 0, 0, 0.35))).Modal()
		modalEnter(back)
		a.registerTerminalModalShortcuts(back)
		back.Children(func() {
			panel := ui.Column().Style(s.Width(760), s.Height(600), s.MaxWidth(s.Percent(94)), s.MaxHeight(s.Percent(92)), s.Padding(22), s.Gap(14), s.Background(s.Palette.
				Background), s.BorderWidth(1), s.BorderColor(s.Palette.
				Border), s.Radius(theme.Radius+10), s.Shadow(s.BoxShadow{X: 0, Y: 24, Blur: 64, Spread: 0, Color: s.RGBA(0, 0, 0, 0.3)}), s.Overflow(s.Clip)).
				Role(ui.RoleDialog).Label(tr("Repository caches")).
				Children(func() {
					ui.Row().Style(s.Align(s.Center), s.Gap(12)).Children(func() {
						// TODO(mygo 1.0): .Background(s.Palette.Accent.Alpha(0.12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Box().Style(s.Width(38), s.Height(38), s.Radius(theme.Radius+4), s.Align(s.Center), s.Justify(s.Center), s.Background(s.Palette.
							Accent.Alpha(0.12))).Children(func() {
							ui.Icon(searchIcon).Style(s.FontSize(19), s.TextColor(s.Palette.Accent))
						})
						ui.Column().Style(s.Gap(2), s.Grow(1), s.MinWidth(0)).Children(func() {
							ui.Text(tr("Manage repository caches")).Style(s.FontSize(21), s.FontWeight(s.Bold))
							ui.Text(tr("Free search-index space one project at a time")).
								Style(s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-1))
						})
						iconButton("Refresh repository caches", "Measure current published and unfinished index sizes", refreshIcon,
							a.confirm != nil || a.cacheCleanupBusy || a.cacheRepositories.loading, a.refreshRepositoryCaches)
						iconButton("Close repository cache manager", "Back to cache settings", closeIcon,
							a.confirm != nil, a.cacheRepositories.close)
					})
					ui.Text(tr("Clearing a search index keeps the repository and its recent entry. To forget a project too, use its separate Remove from recent action.")).
						Style(s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-1))
					// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					switch {
					case a.cacheCleanupBusy:
						ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Grow(1), s.Justify(s.Center)).Children(func() {
							ui.Spinner().Label(tr("Clearing cache…"))
							ui.Text(tr("Clearing cache…")).Style(s.TextColor(s.Palette.TextMuted))
						})
					case a.cacheRepositories.loading || !a.cacheRepositories.loaded:
						ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Grow(1), s.Justify(s.Center)).Children(func() {
							ui.Spinner().Label(tr("Measuring repository caches…"))
							ui.Text(tr("Measuring repository caches…")).Style(s.TextColor(s.Palette.TextMuted))
						})
					case len(a.cacheRepositories.rows) == 0:
						ui.Column().Style(s.Gap(6), s.Grow(1), s.Justify(s.Center), s.Align(s.Center)).Children(func() {
							ui.Icon(folderIcon).Style(s.FontSize(28), s.TextColor(s.Palette.TextMuted))
							ui.Text(tr("No recent repositories or folders")).Style(s.FontWeight(s.Bold))
							ui.Text(tr("Recent projects will appear here when you open them.")).Style(s.TextColor(s.Palette.TextMuted))
						})
					default:
						ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill)).Label(tr("Recent repository caches")).Children(func() {
							ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
								previousKind := cachePublishedRecent
								for i, row := range a.cacheRepositories.rows {
									if i == 0 || row.kind != previousKind {
										label := tr("Recent projects")
										switch row.kind {
										case cachePublishedUnlisted:
											label = tr("Other published search indexes")
										case cacheIndexBuildTemporary:
											label = tr("Unfinished index builds")
										}
										// TODO(mygo 1.0): .FontSize(c.Theme().FontSize - 1) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										ui.Text(label).Style(s.FontWeight(s.Bold), s.TextColor(s.Palette.TextMuted), s.FontSize(c.Theme().FontSize-1))
									}
									previousKind = row.kind
									a.cacheRepositoryRow(row)
								}
							})
						})
					}
					ui.Divider()
					ui.Row().Style(s.Align(s.Center), s.Gap(12)).Children(func() {
						ui.Column().Style(s.Gap(3), s.Grow(1), s.MinWidth(0)).Children(func() {
							ui.Text(tr("Shared author avatars")).Style(s.FontWeight(s.Bold))
							ui.Text(tr("Avatars are shared across projects and are not part of a repository's search index.")).
								Style(s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-1))
						})
						// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
						if a.cacheUsage.loaded {
							ui.Text(formatRemoteTransferBytes(a.cacheUsage.avatarBytes)).Style(s.TextColor(s.Palette.TextMuted))
						}
						iconTextButtonState("Clear avatars", "Clear author-image downloads shared by every repository",
							fileImageIcon, a.confirm != nil || !a.cacheUsage.loaded,
							a.cacheCleanupBusy, a.confirmAvatarCaches)
					})
				})
			// TODO(mygo 1.0): PressedOutside() is gone: run the code in .OnPressOutside(func() { … })
			if a.confirm == nil && (panel.PressedOutside() || a.onOverlayShortcut(back, 0, ui.KeyEscape,
				shortcut("settings/repository-caches-close", "Escape", tr("Back to Cache")), nil)) {
				a.cacheRepositories.close()
			}
		})
	})
}

func (a *app) cacheRepositoryRow(row cacheRepositoryRow) {
	c := ui.Current()
	theme := c.Theme()
	project := row.recent
	// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
	c.Key(fmt.Sprintf("repository-cache:%d/%t:%s", row.kind, project.EditorOnly, row.indexKey+cacheRepositoryRowPath(row)))
	size := formatRemoteTransferBytes(row.bytes)
	if row.bytes == 0 && row.kind == cachePublishedRecent {
		size = tr("No cached index")
	}
	ui.Column().Style(s.Width(s.Fill), s.Padding(12), s.Gap(7), s.Background(s.Palette.
		Surface), s.BorderWidth(1), s.BorderColor(s.Palette.
		Border), s.Radius(theme.Radius+2)).
		Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
				icon := worktreesIcon
				switch {
				case row.kind == cacheIndexBuildTemporary:
					icon = refreshIcon
				case row.kind == cachePublishedUnlisted:
					icon = searchIcon
				case project.EditorOnly:
					icon = folderIcon
				case project.Worktree:
					icon = worktreesIcon
				}
				ui.Icon(icon).Style(s.FontSize(16), s.TextColor(s.Palette.Accent))
				ui.Text(cacheRepositoryRowName(row)).Style(s.FontWeight(s.Bold), s.Grow(1), s.MinWidth(0), s.SingleLine(true)).Tooltip(cacheRepositoryRowPath(row))
				if row.protected {
					ui.Text(tr("Shared or in use")).Style(s.FontSize(theme.FontSize-1), s.TextColor(s.Palette.Warning))
				}
				ui.Text(size).Style(s.FontWeight(s.Bold), s.TextColor(s.Palette.Accent))
			})
			ui.Text(cacheRepositoryRowPath(row)).Style(s.SingleLine(true), s.Grow(1), s.MinWidth(0), s.FontSize(theme.FontSize-1), s.TextColor(s.Palette.
				TextMuted)).Tooltip(cacheRepositoryRowPath(row))
			ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if row.kind == cachePublishedRecent && project.Worktree {
					ui.Text(tr("Worktree")).Style(s.FontSize(theme.FontSize-1), s.TextColor(s.Palette.TextMuted))
				}
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if row.kind == cachePublishedRecent && project.EditorOnly {
					ui.Text(tr("Editor folder")).Style(s.FontSize(theme.FontSize-1), s.TextColor(s.Palette.TextMuted))
				}
				ui.Box().Style(s.Grow(1))
				label, action := tr("Clear cache"), tr("Delete this project's search index, keeping its recent entry")
				if row.kind == cachePublishedUnlisted {
					label, action = tr("Clear this index"), tr("Delete this unlisted search index without changing recent entries")
				} else if row.kind == cacheIndexBuildTemporary {
					label, action = tr("Clear unfinished indexes"), tr("Stop index builds and delete only unfinished temporary indexes")
				}
				clear := navButton(label).
					Disabled(a.cacheCleanupBusy || a.confirm != nil || row.bytes == 0 || row.protected).
					Tooltip(action).
					Label(trf("Clear cache for %s", cacheRepositoryRowName(row)))
				clear.OnClick(func() {
					a.confirmRepositoryCache(row, false)
				})
				if row.kind != cachePublishedRecent {
					return
				}
				remove := navButton(tr("Remove from recent")).
					Disabled(a.cacheCleanupBusy || a.confirm != nil).
					Tooltip(tr("Clear this project's available search cache and remove its recent entry")).
					Label(trf("Clear cache and remove %s from recent", project.displayName()))
				remove.OnClick(func() {
					a.confirmRepositoryCache(row, true)
				})
			})
		})
}
