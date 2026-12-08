package app

import (
	"fmt"
	"strings"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/app/i18n"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/egoist/mygo/ui/markdown"
)

// codeBlameFilesHeight shows about three changed files at once; the rest scroll.
const codeBlameFilesHeight = float32(104)

func codeBlameCardWidth() float32 {
	c := ui.Current()
	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	width, _ := c.Size()
	return min(float32(540), max(float32(180), width-48))
}

// A blame card must not inherit the language server's smaller scrolling
// container. The editor still owns anchoring, pointer capture and Escape.
func (a *app) renderCodeBlameHover(panel ui.Element, hover *editor.HoverCard) {
	c := ui.Current()
	defer a.guardCodeBlame(a.codeBlameHover.source)
	theme := c.Theme()
	// Anchor at the range's midpoint instead of requiring all of a large
	// card to fit strictly above or below it. AttachTo can then shift the
	// card within the window when neither side has enough room.
	// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .Width is an attribute now: put s.Width(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .Shadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
	// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .AttachTo is not in 1.0: see docs/ui/migration.md
	panel.AttachTo(hover.Anchor(), s.AnchorLeft, s.AnchorTopLeft).
		Background(s.Palette.Surface).Border(1, s.Palette.Border).Radius(theme.Radius).
		Shadow(0, 4, 16, 0, s.RGBA(0, 0, 0, 0.2)).Padding(12).
		Width(codeBlameCardWidth()+26).Margin(0, 0, 4, 0).Selectable()
	// A card that changes height moves, because the editor keeps it inside the
	// window: so it never gets shorter than it has been, and starts at about the
	// height of the loaded card.
	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	_, windowHeight := c.Size()
	state := &a.codeBlameHover
	// TODO(mygo 1.0): .MinHeight is an attribute now: put s.MinHeight(…) in the element's Style, given a signal or a function of the state
	panel.MinHeight(min(state.minHeight, max(float32(100), windowHeight-64)))
	panel.Children(hover.Content)
	if height := panel.Bounds().H; height > state.minHeight {
		state.minHeight = height
	}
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
	c := ui.Current()
	defer a.guardCodeBlame(a.codeBlameHover.source)
	hover := &a.codeBlameHover
	if !hover.open {
		return
	}
	theme := c.Theme()
	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	width, height := c.Size()
	cardWidth := codeBlameCardWidth()
	// TODO(mygo 1.0): .Width(cardWidth) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .MaxHeight(max(float32(100), height-64)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MaxHeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.ScrollView().Key(fmt.Sprintf("blame-card-scroll-%d", hover.token)).Label(tr("Commit details")).Style(s.Width(cardWidth), s.MaxHeight(max(float32(100), height-64))).Children(func() {
		// TODO(mygo 1.0): .Width(cardWidth) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(s.Width(cardWidth), s.MinWidth(0), s.Gap(12), s.Padding(4)).Children(func() {
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if uncommittedBlameHash(hover.blame.Hash) {
				ui.Text(tr("Uncommitted changes")).Style(s.FontWeight(s.Bold))
				ui.Text(tr("This line has not been committed yet.")).Style(s.TextColor(s.Palette.TextMuted))
				ui.Textf("%s:%d", hover.path, hover.line).Style(s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.Ellipsis("…"))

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
						// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
						if hover.blame.Current {
							ui.Badge(tr("You"))
						}
					})
					metadata := shortBlameHash(hover.blame.Hash)
					if relative := codeBlameRelativeTime(timestamp); relative != "" {
						metadata += " · " + relative
					}
					ui.Text(metadata).Style(s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-1), s.SingleLine(true), s.Ellipsis("…")).Tooltip(date)
				})
				// TODO(mygo 1.0): c.Services is gone: take c := ui.Current() before a goroutine starts and change signals in c.Post
				services := c.Services()
				hash := hover.blame.Hash
				flatIconButton("Copy commit hash", "Copy the full commit hash", copyIcon, 16, 5, false,
					func() { a.notifyCopied(services, "commit hash", hash) })
				flatIconButton("Open in History", historyTooltip, historyIcon, 16, 5, historyDisabled, a.openCodeBlameCommitInHistory)
			})
			codeBlameDivider()
			subject := hover.commit.Subject
			if subject == "" {
				subject = hover.blame.Subject
			}
			if subject == "" {
				subject = shortBlameHash(hover.blame.Hash)
			}
			ui.Text(subject).Style(s.Width(s.Fill), s.MinWidth(0), s.FontWeight(s.Bold), s.FontSize(theme.FontSize+2))
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if hover.description != "" {
				// The description is Markdown, drawn by the toolkit's renderer
				// with its text selectable, so it can be copied. The icon beside
				// it swaps to the raw source and back.
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
					ui.Text(tr("Description")).Style(s.FontWeight(s.Bold), s.TextColor(s.Palette.TextMuted), s.Grow(1))
					label, icon := tr("Show raw commit message"), fileCodeIcon
					if hover.descriptionRaw {
						label, icon = tr("Show rendered commit message"), fileDocIcon
					}
					flatIconButton(label, label, icon, 14, 3, false, func() {
						hover.descriptionRaw = !hover.descriptionRaw
					})
				})
				// A long body scrolls inside its own bounded region instead of
				// pushing the changed files out of the card.
				descriptionHeight := min(float32(140), max(float32(64), height*0.25))
				mode := "markdown"
				if hover.descriptionRaw {
					mode = "raw"
				}
				// TODO(mygo 1.0): .MaxHeight(descriptionHeight) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MaxHeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.ScrollView().Key(fmt.Sprintf("blame-card-description-%d-%s", hover.token, mode)).Label(tr("Commit description")).
					Style(s.Width(s.Fill), s.MaxHeight(descriptionHeight)).Children(func() {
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
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if a.snapshot.HeadHash == hover.blame.Hash || len(hover.commit.Tags) > 0 {
				ui.Row().Style(s.Gap(6), s.Wrap(true), s.Align(s.Center)).Children(func() {
					if a.snapshot.HeadHash == hover.blame.Hash && a.snapshot.Branch != "" {
						ui.Row().Style(s.Gap(5), s.Align(s.Center)).Children(func() {
							ui.Icon(branchIcon).Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted))
							ui.Badge(a.snapshot.Branch)
						})
					}
					for _, tag := range hover.commit.Tags {
						ui.Row().Style(s.Gap(5), s.Align(s.Center)).Children(func() {
							ui.Icon(tagsIcon).Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted))
							ui.Badge(tag)
						})
					}
				})
			}
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if hover.loading {
				ui.Row().Style(s.Width(s.Fill), s.Justify(s.Center), s.Gap(8), s.Align(s.Center)).Children(func() {
					ui.Spinner().Label(tr("Loading commit details"))
					ui.Text(tr("Loading commit details…")).Style(s.TextColor(s.Palette.TextMuted))
				})
			}
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if hover.loadError != "" {
				ui.Text(hover.loadError).Style(s.TextColor(s.Palette.Warning))
			}
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if hover.filesLoaded || hover.filesLoading || !hover.loading && hover.loadFiles != nil {
				// The files section is collapsed to its header until the files are
				// asked for (a small commit's are asked for on its behalf).
				codeBlameDivider()
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.MinHeight(32)).Children(func() {
					if hover.filesLoaded {
						ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
							label := trf("Changes in this commit (%d)", len(hover.files))
							codeBlameDisclosure(label, !hover.filesCollapsed, func() { hover.filesCollapsed = !hover.filesCollapsed })
						})
					} else {
						ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Align(s.Center), s.Gap(8)).Children(func() {
							ui.Text(tr("Changed files")).Style(s.FontWeight(s.Bold))
							switch {
							case hover.fileCount >= 0:
								ui.Badge(fmt.Sprintf("%d", hover.fileCount)).Tooltip(trf("This commit changes %d files.", hover.fileCount))
							case hover.filesCounting:
								ui.Spinner().Label(tr("Counting files"))
								ui.Text(tr("Counting files…")).Style(s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-1))
							case hover.fileCountUnknown:
								ui.Badge(tr("Too many to count"))
							}
						})
					}
					if hover.statsLoading {
						ui.Spinner().Label(tr("Counting changed lines")).Tooltip(tr("Counting changed lines…"))
					}
					if !hover.filesLoaded {
						button := navButton(tr("Show changed files")).Disabled(hover.filesLoading || hover.loadFiles == nil)
						// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
						if button.Clicked() && hover.loadFiles != nil {
							hover.loadFiles()
						}
					}
				})
				if hover.fileCount > repository.LargeCommitFileLimit || hover.fileCountUnknown {
					// The same sentence before and after the click: the card does
					// not change height when the files arrive.
					note := trf("Only the first %d of %d files are listed, and their lines are not counted.",
						repository.LargeCommitFileLimit, hover.fileCount)
					if hover.fileCountUnknown {
						note = trf("Only the first %d files are listed, and their lines are not counted.", repository.LargeCommitFileLimit)
					}
					ui.Text(note).
						Style(s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-1), s.Width(s.Fill), s.MinWidth(0))
				}
				if !hover.filesLoaded {
					// Until asked for, the section is only its header: nothing
					// is reserved below it, and a read in progress shows one line.
					if hover.filesLoading {
						ui.Row().Style(s.Width(s.Fill), s.Justify(s.Center), s.Gap(8), s.Align(s.Center), s.Padding(6, 0)).Children(func() {
							ui.Spinner().Label(tr("Loading changed files"))
							ui.Text(tr("Loading changed files…")).Style(s.TextColor(s.Palette.TextMuted))
						})
					}
				} else if !hover.filesCollapsed {
					ui.ScrollView().Key("blame-files").Label(tr("Changed files")).Style(s.Width(s.Fill), s.Height(codeBlameFilesHeight), s.NoShrink(true)).Children(func() {
						// TODO(mygo 1.0): .Width(cardWidth - 8) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Column().Style(s.Width(cardWidth-8), s.Padding(0, scrollbarGutter(theme), 0, 0), s.Gap(4)).Children(func() {
							currentIndex := codeBlameCurrentFileIndex(hover)
							renderFile := func(file repository.CommitFile, current bool) {
								// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
								c.Key(file.Path)
								row := ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Align(s.Center), s.Gap(8), s.Padding(3, 5), s.BorderWidth(1), s.BorderColor(s.Transparent), s.Radius(theme.Radius)).
									Role(ui.RoleListItem).Label(file.Path)
								if current {
									// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
									// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
									row.Label(trf("Current file: %s", file.Path)).Background(s.Palette.Accent.Alpha(0.16)).Border(1, s.Palette.Accent.Alpha(0.4))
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
							if currentIndex >= 0 {
								renderFile(hover.files[currentIndex], true)
							}
							for index, file := range hover.files {
								if index != currentIndex {
									renderFile(file, false)
								}
							}
						})
					})
				}
			}
			codeBlameDivider()
			codeBlameDisclosure(tr("More info"), hover.infoExpanded, func() { hover.infoExpanded = !hover.infoExpanded })
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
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
				statistics := func() {
					if !hover.filesLoaded && !hover.filesLoading && hover.loadFiles == nil {
						return
					}
					count := hover.fileCount
					if hover.filesLoaded && !hover.filesLarge {
						count = len(hover.files)
					}
					value := func(known bool, text string, color s.Color) (string, s.Color) {
						switch {
						case known:
							return text, color
						case hover.statsLoading:
							return "…", s.Palette.TextMuted
						}
						return "—", s.Palette.TextMuted
					}
					added, deleted := 0, 0
					for _, file := range hover.files {
						added += file.LinesAdded
						deleted += file.LinesDeleted
					}
					counted := hover.filesLoaded && !hover.filesLarge && !hover.statsLoading
					files, filesColor := value(count >= 0, fmt.Sprint(count), s.Palette.Text)
					codeBlameStatRow(tr("Files changed"), files, filesColor)
					insertions, insertionsColor := value(counted, fmt.Sprintf("+%d", added), s.Palette.Success)
					codeBlameStatRow(tr("Insertions"), insertions, insertionsColor)
					deletions, deletionsColor := value(counted, fmt.Sprintf("−%d", deleted), s.Palette.Danger)
					codeBlameStatRow(tr("Deletions"), deletions, deletionsColor)
				}
				if width >= 600 && (hover.filesLoaded || hover.filesLoading || hover.loadFiles != nil) {
					ui.Row().Style(s.Width(s.Fill), s.Gap(16), s.Align(s.Start)).Children(func() {
						ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(8)).Children(metadata)
						ui.Box().Style(s.Width(1), s.AlignSelf(s.Stretch), s.Background(s.Palette.Border))
						ui.Column().Style(s.Width(170), s.NoShrink(true), s.Gap(8)).Children(statistics)
					})
				} else {
					metadata()
					statistics()
				}
			}
			ui.Textf("%s:%d", hover.path, hover.line).Style(s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-2), s.SingleLine(true), s.Ellipsis("…")).Tooltip(fmt.Sprintf("%s:%d", hover.path, hover.line))
		})
	})
}

func codeBlameDivider() {
	ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(s.Palette.Border))
}

func codeBlameDisclosure(label string, expanded bool, toggle func()) {
	c := ui.Current()
	// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
	c.Key(label)
	button := navButtonBase().Style(s.Width(s.Fill), s.Justify(s.Start), s.Gap(7), s.Padding(0, 0, 2, 0)).Label(label)
	button.Children(func() {
		icon := chevronDownIcon
		if !expanded {
			icon = chevronRightIcon
		}
		ui.Icon(icon).Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted))
		ui.Text(label).Style(s.FontWeight(s.Bold))
	})
	button.OnClick(func() {
		toggle()
	})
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
