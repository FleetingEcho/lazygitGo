package app

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/FleetingEcho/lazygitGo/internal/forge"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var (
	issueDoneIcon    = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><circle cx="8" cy="8" r="6"/><path d="m5.4 8.2 1.8 1.8 3.5-3.8"/></svg>`))
	issueOpenIcon    = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5"><circle cx="8" cy="8" r="6"/><circle cx="8" cy="8" r="1.6" fill="currentColor" stroke="none"/></svg>`))
	issueCommentIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linejoin="round"><path d="M2.5 3.5h11v7.5H7.5L4.5 13.5V11h-2z"/></svg>`))
)

// issueStateLook is how an issue's state reads: its word, color and glyph.
func issueStateLook(state forge.State) (label string, color s.Color, icon *ui.SVG) {
	if state == forge.StateClosed {
		return tr("Closed"), s.Palette.Accent, issueDoneIcon
	}
	return tr("Open"), s.Palette.Success, issueOpenIcon
}

func (a *app) issuesView() {
	a.collapsibleContentPaneSplit(&a.issues.listWidth, &a.workspacePaneCollapsed[sectionIssues],
		"Expand list pane", a.issueListPane, a.issueDetailPane)
}

func (a *app) issueListPane() {
	st := &a.issues
	muted := s.TextColor(s.Palette.TextMuted)
	islandCard(ui.Column().Style(s.Grow(1), s.Gap(8), s.Padding(12))).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(4)).Children(func() {
			ui.Icon(issueIcon).Style(s.FontSize(14), s.TextColor(s.Palette.Accent))
			ui.Text(tr("Issues")).Style(s.FontWeight(s.Bold))
			ui.Show(liveBool(func() bool { return len(st.items) > 0 }), func() {
				pillBadge(live(func() string {
					if st.more {
						return strconv.Itoa(len(st.items)) + "+"
					}
					return strconv.Itoa(len(st.items))
				}))
			})
			create := buttonAction("New issue", "Open a new issue in this project", plusIcon, 14, 3, 2,
				func() bool { return st.loading || st.unsupported || !a.canWriteIssues() }, a.openNewIssue)
			browse := a.requestPageAction("Open in browser", "Open this project's issues in your browser", externalLinkIcon, 3, a.issuesWebURL)
			headerActions([]headerAction{
				refreshAction(listRefresh{label: "Refresh issues", tooltip: "Reload the issues from the server",
					busy: func() bool { return st.loading }, run: a.refreshIssues}, 1),
				create,
				browse,
				buttonAction("Connect host", "Set the server address and access token", settingsIcon, 14, 3, 4, nil, a.openHostingAccess),
			}, nil, func() { paneCollapseButton(&a.workspacePaneCollapsed[sectionIssues], "Collapse list pane") })
		})
		a.issueStateTabRow()
		query := bindFunc(func() string { return st.search }, func(v string) {
			st.search = v
			// Emptying the box drops the search at once.
			if strings.TrimSpace(v) == "" && st.applied != "" {
				a.chooseIssueFilter()
			}
		})
		input := searchField(query).Placeholder(tr("Search issues, then press Enter")).OnSubmit(handler(a.chooseIssueFilter))
		recordedField(input.Element).Label(tr("Search issues")).Style(s.Width(s.Fill), s.NoShrink(true))
		type face struct {
			kind int
			err  string
		}
		ui.DynamicOn(live(func() face {
			switch {
			case st.err != "":
				return face{requestListFailed, st.err}
			case len(st.items) > 0:
				return face{kind: requestListShown}
			case st.loading || !st.loaded:
				return face{kind: requestListLoading}
			}
			return face{kind: requestListEmpty}
		}), func(now face) {
			switch now.kind {
			case requestListLoading:
				loadingPane("Fetching", "Fetching…")
			case requestListFailed:
				a.issueListProblem(now.err)
			case requestListEmpty:
				title, hint := "No open issues", "Nothing is waiting. New issues show up here."
				if st.applied != "" || issueStateTabs[st.filter].filter != forge.FilterOpen {
					title, hint = "No matching issues", "Try another state or search."
				}
				issueEmpty(checkCircleIcon, s.Palette.Success, tr(title), tr(hint), nil)
			default:
				st.list.NearEnd = 2
				st.list.EndReached = func(int) { a.loadMoreIssues() }
				st.list.Selected = &st.selected
				st.list.Chosen = func(int) { a.loadIssueDetail(false) }
				a.keyboardList(&st.list, func() []forge.Issue { return st.items },
					func(i forge.Issue) int { return i.Number }, a.issueRow).
					Style(s.Grow(1), s.MinHeight(0), s.Gap(6))
				ui.Show(liveBool(func() bool { return st.loading }), func() {
					ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
						ui.Spinner().Label(tr("Fetching"))
						ui.Text(tr("Fetching…")).Style(muted)
					})
				})
			}
		})
	})
}

// issueListProblem says why there is no list, with the way out of it.
func (a *app) issueListProblem(message string) {
	switch {
	case a.issues.unsupported:
		issueEmpty(issueIcon, s.Palette.TextMuted, tr("No issue tracker here"),
			tr("Issues are read from GitHub, GitLab and Gitea / Forgejo. Bitbucket and Gerrit have none."), nil)
	case a.hostingNotApplied():
		issueEmpty(settingsIcon, s.Palette.TextMuted, tr("Git hosting is turned off"),
			tr("Select a Git hosting configuration for this repository to see its issues."),
			func() { navPrimaryButton(tr("Set up configuration")).OnClick(handler(a.openHostingAccess)) })
	default:
		issueEmpty(warningIcon, s.Palette.Warning, tr("Could not load issues"), message, func() {
			navButton(tr("Git hosting settings")).OnClick(handler(a.openHostingAccess))
			navPrimaryButton(tr("Retry")).OnClick(handler(a.refreshIssues))
		})
	}
}

// issueEmpty is a page with nothing to list: a glyph in a disc, what that
// means, and what to do about it.
func issueEmpty(icon *ui.SVG, color s.Color, title, hint string, actions func()) {
	ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(10), s.Padding(24)).Children(func() {
		ui.Row().Style(s.Width(56), s.Height(56), cornerRadius(28), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true),
			themed(func(t *ui.Theme) s.Attr { return s.Background(t.Resolve(color).Alpha(0.13)) })).Children(func() {
			ui.Icon(icon).Style(s.FontSize(26), s.TextColor(color))
		})
		ui.Text(title).Style(s.FontWeight(s.Bold), s.TextAlign(s.Center), themed(func(t *ui.Theme) s.Attr { return s.FontSize(t.FontSize + 2) }))
		ui.Text(hint).Style(s.TextColor(s.Palette.TextMuted), s.TextAlign(s.Center), s.MaxWidth(360))
		if actions != nil {
			ui.Row().Style(s.Gap(8), s.Padding(6, 0, 0)).Children(actions)
		}
	})
}

func (a *app) issueStateTabRow() {
	selected := bindFunc(func() int { return a.issues.filter }, func(v int) {
		a.issues.filter = v
		a.chooseIssueFilter()
	})
	tabs := ui.TabsBase(selected)
	recordedInput(tabs.List).Label(tr("Issue state"))
	tabs.List.Style(s.Direction(s.Horizontal), s.Gap(4), s.NoShrink(true))
	tabs.List.Children(func() {
		for i, entry := range issueStateTabs {
			label := live(func() string { return a.issueTabLabel(entry.filter, tr(entry.label)) })
			tab := tabs.Tab().Label(label)
			tab.Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Padding(8, 12), cornerRadius(6), s.NoShrink(true),
				s.TextColor(s.Palette.TextMuted), s.Hover(s.TextColor(s.Palette.Text)),
				s.Checked(s.TextColor(s.Palette.Text), s.FontWeight(s.Semibold)))
			tab.Draw(func(p *ui.Painter, r ui.Rect) {
				if selected.Peek() == i {
					p.Fill(ui.Rect{X: r.X + 6, Y: r.Y + r.H - 2, W: r.W - 12, H: 2}, s.Palette.Accent, 1)
				}
			})
			tab.Children(func() { ui.Text(label).Style(s.SingleLine(true)) })
		}
	})
}

// issueRow is one listed issue: its state, title, number, labels, and who is
// on it.
func (a *app) issueRow(issue forge.Issue, row ui.ListRow) {
	services := currentServices()
	tone := func(own s.Color) func() s.Color {
		return func() s.Color {
			if row.Selected() {
				return s.Palette.AccentText
			}
			return own
		}
	}
	primary := s.Dynamic(func() s.Attr { return s.TextColor(tone(s.Palette.Text)()) })
	muted := s.Dynamic(func() s.Attr { return s.TextColor(tone(s.Palette.TextMuted)()) })
	label, color, icon := issueStateLook(issue.State)
	card := ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Align(s.Start), s.BorderWidth(1),
		themed(func(t *ui.Theme) s.Attr {
			return s.Of(s.Padding(10, 10+scrollbarGutter(t), 10, 10), s.Radius(chromeRadius(t.Radius+2)))
		}),
		s.Dynamic(func() s.Attr {
			if row.Selected() {
				return s.BorderColor(s.Palette.Accent)
			}
			return s.BorderColor(s.Palette.Border.Alpha(0.6))
		}))
	card.Children(func() {
		ui.Box().Style(s.NoShrink(true), s.Padding(1, 0, 0, 0)).Children(func() {
			ui.Icon(icon).Style(s.FontSize(16), restyled(func(*ui.Theme) s.Attr { return s.TextColor(tone(color)()) })).
				Label(label)
		})
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(5)).Children(func() {
			ui.Text(issue.Title).Style(s.FontWeight(s.Bold), s.MaxLines(2), primary).Tooltip(issue.Title)
			if len(issue.Labels) > 0 {
				ui.Row().Style(s.Gap(4), s.Wrap(true), s.Align(s.Center)).Children(func() {
					for _, name := range issue.Labels {
						styledLabel(name, issue.LabelStyles[name])
					}
				})
			}
			ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
				meta := func() string {
					parts := []string{fmt.Sprintf("#%d", issue.Number), issue.Author, relativeTime(issue.UpdatedAt)}
					kept := parts[:0]
					for _, part := range parts {
						if part != "" {
							kept = append(kept, part)
						}
					}
					return strings.Join(kept, " · ")
				}
				ui.Text(live(meta)).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true), muted, smallText(1))
				if issue.Comments > 0 {
					ui.Row().Style(s.Gap(3), s.Align(s.Center), s.NoShrink(true)).Children(func() {
						ui.Icon(issueCommentIcon).Style(s.FontSize(12), muted)
						ui.Text(strconv.Itoa(issue.Comments)).Style(muted, smallText(1))
					})
				}
				for i, person := range issue.Assignees {
					if i == 3 {
						break
					}
					ui.Row().Style(s.NoShrink(true)).Tooltip("@" + person.Username).Children(func() {
						a.personAvatar(person.Username, person.Avatar, 18)
					})
				}
			})
		})
	})
	choose := handler(func() { a.chooseIssueRow(row.Index()) })
	card.ObserveInput(a.rightClickChooses(choose))
	row.Element().PopoverMenu(func(m *ui.Menu) {
		canBrowse := issue.URL != "" && a.openExternalURL != nil
		m.Item(tr("Open in browser")).Disabled(!canBrowse).OnClick(handler(func() { a.openExternalURL(issue.URL) }))
		m.Separator()
		m.Item(tr("Copy link")).Disabled(issue.URL == "").OnClick(handler(func() { a.notifyCopied(services, "issue link", issue.URL) }))
		m.Item(tr("Copy title")).OnClick(handler(func() { a.notifyCopied(services, "issue title", issue.Title) }))
	})
}
