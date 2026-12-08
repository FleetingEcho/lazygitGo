package app

import (
	"fmt"
	"github.com/FleetingEcho/lazygitGo/internal/app/i18n"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/egoist/mygo/ui/markdown"
	"strings"
	"time"
)

// codeBlameFilesHeight shows about three changed files at once; the rest scroll.
const codeBlameFilesHeight = float32(104)

func codeBlameCardWidth() float32 {
	width := ui.Untrack(ui.Current().Size().Get).Width
	return min(float32(540), max(float32(180), width-48))
}

// A blame card must not inherit the language server's smaller scrolling
// container. The editor still owns anchoring, pointer capture and Escape.
func (a *app) renderCodeBlameHover(panel ui.Element, hover *editor.HoverCard) {
	defer a.guardCodeBlame(a.codeBlameHover.source)
	state := &a.codeBlameHover
	height := ui.Untrack(ui.Current().Size().Get).Height
	// A card that changes height moves, because the editor keeps it inside the
	// window: so it never gets shorter than it has been.
	panel.Style(s.Padding(12), s.Width(codeBlameCardWidth()+26),
		s.MinHeight(min(state.minHeight, max(float32(100), height-64)))).Selectable()
	size := panel.Size()
	ui.Watch(func() float32 { return size.Get().Height }, func(h, _ float32) {
		if h > state.minHeight {
			state.minHeight = h
		}
	})
	panel.Children(hover.Content)
	// The editor drops its hover once the pointer has left it, and tells
	// nobody: the card going is how it is known, and what it was still reading
	// stops with it.
	token, services := state.token, currentServices()
	ui.OnCleanup(func() {
		services.Post(func() {
			if state.open && state.token == token {
				a.closeCodeBlameDetails()
				redraw()
			}
		})
	})
}

// Prefer the path recorded by blame at this commit, including renames. If
// that path is unavailable, use the currently open working-tree path.
func codeBlameCurrentFileIndex(hover *codeBlameHoverState) int {
	paths := []string{hover.blame.CommitPath, hover.path}
	for _, previous := range []bool{false, true} {
		for _, path := range paths {
			if path == "" {
				continue
			}
			for index, file := range hover.files {
				candidate := file.Path
				if previous {
					candidate = file.PreviousPath
				}
				if candidate == path {
					return index
				}
			}
		}
	}
	return -1
}

// codeBlameDetailsCard stays inside the editor-owned interactive hover, so
// moving into the card keeps it open and Escape returns to the editor.
func (a *app) codeBlameDetailsCard() {
	defer a.guardCodeBlame(a.codeBlameHover.source)
	hover := &a.codeBlameHover
	cardWidth := codeBlameCardWidth()
	window := ui.Untrack(ui.Current().Size().Get)
	// What the card shows arrives a piece at a time; it is made again as each
	// does, inside the scroll view so the reader keeps their place.
	type shown struct {
		open, loading, statsLoading, filesLoading, filesLoaded, filesCollapsed, filesLarge bool
		counting, countUnknown, linesCounted, infoExpanded, raw, loadable, history         bool
		token                                                                              uint64
		files, tags, parents, count                                                        int
		subject, description, failed, head                                                 string
	}
	content := func() {
		ui.DynamicOn(live(func() shown {
			return shown{
				open: hover.open, loading: hover.loading, statsLoading: hover.statsLoading,
				filesLoading: hover.filesLoading, filesLoaded: hover.filesLoaded, filesCollapsed: hover.filesCollapsed,
				filesLarge: hover.filesLarge, counting: hover.filesCounting, countUnknown: hover.fileCountUnknown,
				linesCounted: hover.linesCounted, infoExpanded: hover.infoExpanded, raw: hover.descriptionRaw,
				loadable: hover.loadFiles != nil, history: a.sectionVisible(sectionHistory), token: hover.token,
				files: len(hover.files), tags: len(hover.commit.Tags), parents: len(hover.commit.Parents),
				count: hover.fileCount, subject: hover.commit.Subject, description: hover.description,
				failed: hover.loadError, head: a.snapshot.HeadHash + a.snapshot.Branch,
			}
		}), func(state shown) {
			if !state.open {
				return
			}
			ui.Column().Style(s.Width(cardWidth), s.MinWidth(0), s.Gap(12), s.Padding(4)).Children(func() {
				a.codeBlameCardBody(cardWidth, window)
			})
		})
	}
	// Another line's card starts at its top.
	ui.DynamicOn(live(func() uint64 { return hover.token }), func(uint64) {
		ui.ScrollView().Label(tr("Commit details")).Style(s.Width(cardWidth),
			s.MaxHeight(max(float32(100), window.Height-64))).Children(content)
	})
}

func (a *app) codeBlameCardBody(cardWidth float32, window ui.Size) {
	defer a.guardCodeBlame(a.codeBlameHover.source)
	hover := &a.codeBlameHover
	muted := s.TextColor(s.Palette.TextMuted)
	location := fmt.Sprintf("%s:%d", hover.path, hover.line)
	if uncommittedBlameHash(hover.blame.Hash) {
		ui.Text(tr("Uncommitted changes")).Style(s.FontWeight(s.Bold))
		ui.Text(tr("This line has not been committed yet.")).Style(muted)
		ui.Text(location).Style(muted, s.SingleLine(true), s.Ellipsis("…"))
		return
	}
	author, email := hover.commit.AuthorName, hover.commit.AuthorEmail
	if author == "" {
		author = hover.blame.Author
	}
	if email == "" {
		email = hover.blame.AuthorEmail
	}
	if author == "" {
		author = email
	}
	timestamp := hover.commit.UnixTimestamp
	if timestamp <= 0 {
		timestamp = hover.blame.UnixTimestamp
	}
	date := hover.blame.Date
	if timestamp > 0 {
		date = i18n.FullDateTimeLabel(time.Unix(timestamp, 0), currentLanguage)
	}
	historyDisabled := !a.sectionVisible(sectionHistory)
	historyTooltip := "Open this commit in History"
	if historyDisabled {
		historyTooltip = "History is hidden in Workspace settings"
	}

	ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Align(s.Center)).Children(func() {
		a.authorAvatar(repository.Commit{Hash: hover.blame.Hash, AuthorName: author, AuthorEmail: email}, 36)
		ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(3)).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
				ui.Text(author).Style(s.FontWeight(s.Bold), s.SingleLine(true), s.Ellipsis("…"), s.Shrink(1), s.MinWidth(0)).Tooltip(email)
				if hover.blame.Current {
					ui.Badge(tr("You"))
				}
			})
			metadata := shortBlameHash(hover.blame.Hash)
			if relative := codeBlameRelativeTime(timestamp); relative != "" {
				metadata += " · " + relative
			}
			ui.Text(metadata).Style(muted, smallText(1), s.SingleLine(true), s.Ellipsis("…")).Tooltip(date)
		})
		services := currentServices()
		hash := hover.blame.Hash
		flatIconButton("Copy commit hash", "Copy the full commit hash", copyIcon, 16, 5, nil,
			func() { a.notifyCopied(services, "commit hash", hash) })
		flatIconButton("Open in History", historyTooltip, historyIcon, 16, 5,
			func() bool { return historyDisabled }, a.openCodeBlameCommitInHistory)
	})
	codeBlameDivider()
	subject := hover.commit.Subject
	if subject == "" {
		subject = hover.blame.Subject
	}
	if subject == "" {
		subject = shortBlameHash(hover.blame.Hash)
	}
	ui.Text(subject).Style(s.Width(s.Fill), s.MinWidth(0), s.FontWeight(s.Bold), smallText(-2))
	if hover.description != "" {
		a.codeBlameDescription(window)
	}
	if a.snapshot.HeadHash == hover.blame.Hash || len(hover.commit.Tags) > 0 {
		ui.Row().Style(s.Gap(6), s.Wrap(true), s.Align(s.Center)).Children(func() {
			badge := func(icon *ui.SVG, name string) {
				ui.Row().Style(s.Gap(5), s.Align(s.Center)).Children(func() {
					ui.Icon(icon).Style(s.FontSize(13), muted)
					ui.Badge(name)
				})
			}
			if a.snapshot.HeadHash == hover.blame.Hash && a.snapshot.Branch != "" {
				badge(branchIcon, a.snapshot.Branch)
			}
			for _, tag := range hover.commit.Tags {
				badge(tagsIcon, tag)
			}
		})
	}
	if hover.loading {
		ui.Row().Style(s.Width(s.Fill), s.Justify(s.Center), s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.Spinner().Label(tr("Loading commit details"))
			ui.Text(tr("Loading commit details…")).Style(muted)
		})
	}
	if hover.loadError != "" {
		ui.Text(hover.loadError).Style(s.TextColor(s.Palette.Warning))
	}
	if hover.filesLoaded || hover.filesLoading || !hover.loading && hover.loadFiles != nil {
		a.codeBlameFiles(cardWidth)
	}
	codeBlameDivider()
	codeBlameDisclosure(tr("More info"), hover.infoExpanded, func() { hover.infoExpanded = !hover.infoExpanded })
	if hover.infoExpanded {
		identity := author
		if email != "" {
			identity += " <" + email + ">"
		}
		metadata := func() {
			codeBlameInfoRow(tr("Author"), strings.TrimSpace(identity), identity)
			codeBlameInfoRow(tr("Date"), date, date)
			for _, parent := range hover.commit.Parents {
				codeBlameInfoRow(tr("Parent"), shortBlameHash(parent), parent)
			}
		}
		if window.Width >= 600 && (hover.filesLoaded || hover.filesLoading || hover.loadFiles != nil) {
			ui.Row().Style(s.Width(s.Fill), s.Gap(16), s.Align(s.Start)).Children(func() {
				ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(8)).Children(metadata)
				ui.Box().Style(s.Width(1), s.AlignSelf(s.Stretch), s.Background(s.Palette.Border))
				ui.Column().Style(s.Width(170), s.NoShrink(true), s.Gap(8)).Children(a.codeBlameStatistics)
			})
		} else {
			metadata()
			a.codeBlameStatistics()
		}
	}
	ui.Text(location).Style(muted, smallText(2), s.SingleLine(true), s.Ellipsis("…")).Tooltip(location)
}

// codeBlameDescription is the commit's body: Markdown with its text
// selectable, or its source.
func (a *app) codeBlameDescription(window ui.Size) {
	hover := &a.codeBlameHover
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
		ui.Text(tr("Description")).Style(s.FontWeight(s.Bold), s.TextColor(s.Palette.TextMuted), s.Grow(1))
		label, icon := "Show raw commit message", fileCodeIcon
		if hover.descriptionRaw {
			label, icon = "Show rendered commit message", fileDocIcon
		}
		flatIconButton(label, label, icon, 14, 3, nil, func() { hover.descriptionRaw = !hover.descriptionRaw })
	})
	// A long body scrolls inside its own bounded region instead of pushing the
	// changed files out of the card.
	height := min(float32(140), max(float32(64), window.Height*0.25))
	ui.ScrollView().Label(tr("Commit description")).Style(s.Width(s.Fill), s.MaxHeight(height)).Children(func() {
		if hover.descriptionRaw {
			ui.Text(hover.description).Selectable().Style(s.Width(s.Fill), s.MinWidth(0))
			return
		}
		if hover.markdown == nil {
			hover.markdown = &markdown.Options{WrapCode: true}
		}
		markdown.View(hover.description, hover.markdown)
	})
}

// codeBlameFiles is the commit's changed files, collapsed to its header until
// they are asked for.
func (a *app) codeBlameFiles(cardWidth float32) {
	hover := &a.codeBlameHover
	muted := s.TextColor(s.Palette.TextMuted)
	codeBlameDivider()
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.MinHeight(32)).Children(func() {
		if hover.filesLoaded {
			ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
				codeBlameDisclosure(trf("Changes in this commit (%d)", len(hover.files)), !hover.filesCollapsed,
					func() { hover.filesCollapsed = !hover.filesCollapsed })
			})
		} else {
			ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Text(tr("Changed files")).Style(s.FontWeight(s.Bold))
				switch {
				case hover.fileCount >= 0:
					ui.Badge(fmt.Sprintf("%d", hover.fileCount)).Tooltip(trf("This commit changes %d files.", hover.fileCount))
				case hover.filesCounting:
					ui.Spinner().Label(tr("Counting files"))
					ui.Text(tr("Counting files…")).Style(muted, smallText(1))
				case hover.fileCountUnknown:
					ui.Badge(tr("Too many to count"))
				}
			})
		}
		if hover.statsLoading {
			ui.Spinner().Label(tr("Counting changed lines")).Tooltip(tr("Counting changed lines…"))
		}
		if !hover.filesLoaded {
			navButton(tr("Show changed files")).Disabled(hover.filesLoading || hover.loadFiles == nil).
				OnClick(handler(func() {
					if hover.loadFiles != nil {
						hover.loadFiles()
					}
				}))
		}
	})
	if hover.fileCount > repository.LargeCommitFileLimit || hover.fileCountUnknown {
		// The same sentence before and after the click: the card does not
		// change height when the files arrive.
		note := trf("Only the first %d of %d files are listed, and their lines are not counted.",
			repository.LargeCommitFileLimit, hover.fileCount)
		if hover.fileCountUnknown {
			note = trf("Only the first %d files are listed, and their lines are not counted.", repository.LargeCommitFileLimit)
		}
		ui.Text(note).Style(muted, smallText(1), s.Width(s.Fill), s.MinWidth(0))
	}
	if !hover.filesLoaded {
		// Until asked for, the section is only its header.
		if hover.filesLoading {
			ui.Row().Style(s.Width(s.Fill), s.Justify(s.Center), s.Gap(8), s.Align(s.Center), s.Padding(6, 0)).Children(func() {
				ui.Spinner().Label(tr("Loading changed files"))
				ui.Text(tr("Loading changed files…")).Style(muted)
			})
		}
		return
	}
	if hover.filesCollapsed {
		return
	}
	theme := ui.Untrack(ui.Current().Theme)
	ui.ScrollView().Label(tr("Changed files")).Style(s.Width(s.Fill), s.Height(codeBlameFilesHeight), s.NoShrink(true)).Children(func() {
		ui.Column().Style(s.Width(cardWidth-8), s.Padding(0, scrollbarGutter(theme), 0, 0), s.Gap(4)).Children(func() {
			currentIndex := codeBlameCurrentFileIndex(hover)
			if currentIndex >= 0 {
				a.codeBlameFileRow(hover.files[currentIndex], true)
			}
			for index, file := range hover.files {
				if index != currentIndex {
					a.codeBlameFileRow(file, false)
				}
			}
		})
	})
}

func (a *app) codeBlameFileRow(file repository.CommitFile, current bool) {
	hover := &a.codeBlameHover
	row := ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Align(s.Center), s.Gap(8), s.NoShrink(true),
		s.Padding(3, 5), s.BorderWidth(1), s.BorderColor(s.Transparent),
		themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) })).
		Role(ui.RoleListItem).Label(file.Path)
	if current {
		row.Label(trf("Current file: %s", file.Path)).Style(s.Background(s.Palette.Accent.Alpha(0.16)),
			s.BorderColor(s.Palette.Accent.Alpha(0.4)))
	}
	row.Children(func() {
		ui.Icon(fileIcon).Style(s.FontSize(15), s.TextColor(s.Palette.Accent), s.NoShrink(true))
		path := file.Path
		if file.PreviousPath != "" {
			path = file.PreviousPath + " → " + path
		}
		ui.Text(path).Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.SingleLine(true), s.Ellipsis("…")).Tooltip(path)
		if hover.statsLoading {
			// The list is here before its counts are.
			ui.Spinner().Label(tr("Counting changed lines"))
		} else if hover.linesCounted || file.LinesSkipped {
			// Lines that were not counted are never shown as +0 −0.
			commitFileDiffStat(file, current)
		}
	})
}

func (a *app) codeBlameStatistics() {
	hover := &a.codeBlameHover
	if !hover.filesLoaded && !hover.filesLoading && hover.loadFiles == nil {
		return
	}
	theme := ui.Untrack(ui.Current().Theme)
	count := hover.fileCount
	if hover.filesLoaded && !hover.filesLarge {
		count = len(hover.files)
	}
	value := func(known bool, text string, color s.Color) (string, s.Color) {
		switch {
		case known:
			return text, color
		case hover.statsLoading:
			return "…", theme.TextMuted
		}
		return "—", theme.TextMuted
	}
	added, deleted := 0, 0
	for _, file := range hover.files {
		added += file.LinesAdded
		deleted += file.LinesDeleted
	}
	counted := hover.filesLoaded && !hover.filesLarge && !hover.statsLoading
	files, filesColor := value(count >= 0, fmt.Sprint(count), theme.Text)
	codeBlameStatRow(tr("Files changed"), files, filesColor)
	insertions, insertionsColor := value(counted, fmt.Sprintf("+%d", added), theme.Success)
	codeBlameStatRow(tr("Insertions"), insertions, insertionsColor)
	deletions, deletionsColor := value(counted, fmt.Sprintf("−%d", deleted), theme.Danger)
	codeBlameStatRow(tr("Deletions"), deletions, deletionsColor)
}

func codeBlameDivider() {
	ui.Box().Style(s.Width(s.Fill), s.Height(1), s.NoShrink(true), s.Background(s.Palette.Border))
}

func codeBlameDisclosure(label string, expanded bool, toggle func()) {
	button := navButtonBase().Style(s.Width(s.Fill), s.Justify(s.Start), s.Align(s.Center), s.Gap(7), s.Padding(0, 0, 2, 0)).Label(label)
	button.Children(func() {
		icon := chevronDownIcon
		if !expanded {
			icon = chevronRightIcon
		}
		ui.Icon(icon).Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted))
		ui.Text(label).Style(s.FontWeight(s.Bold))
	})
	button.OnClick(handler(toggle))
}

func codeBlameInfoRow(label, value, tooltip string) {
	ui.Row().Style(s.Width(s.Fill), s.Gap(12)).Children(func() {
		ui.Text(label).Style(s.Width(64), s.TextColor(s.Palette.TextMuted))
		ui.Text(value).Style(s.Shrink(1), s.MinWidth(0)).Tooltip(tooltip).Selectable()
	})
}

func codeBlameStatRow(label, value string, color s.Color) {
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
		ui.Text(label).Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.TextColor(s.Palette.TextMuted))
		ui.Text(value).Style(s.SingleLine(true), s.NoShrink(true), s.TextColor(color))
	})
}
