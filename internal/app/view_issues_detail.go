package app

import (
	"fmt"
	"strings"

	"github.com/FleetingEcho/lazygitGo/internal/forge"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

func (a *app) issueDetailPane() {
	st := &a.issues
	islandCard(ui.Column().Style(s.Grow(1), s.Gap(12), s.Padding(16))).Children(func() {
		type face struct {
			number int
			detail *forge.IssueDetail
			err    string
			write  bool
		}
		ui.DynamicOn(live(func() face {
			issue, ok := a.selectedIssue()
			if !ok {
				return face{}
			}
			now := face{number: issue.Number, err: st.detailErr, write: a.canWriteIssues()}
			if st.detail != nil && st.detail.Issue.Number == issue.Number {
				now.detail = st.detail
			}
			return now
		}), func(now face) {
			issue, ok := a.selectedIssue()
			switch {
			case !ok:
				issueEmpty(issueIcon, s.Palette.TextMuted, tr("Select an issue"), tr("Its description and comments show here."), nil)
			case now.detail != nil:
				a.issueHeader(now.detail.Issue)
				ui.Divider()
				a.issueConversation(*now.detail)
			case now.err != "":
				a.issueHeader(issue)
				issueEmpty(warningIcon, s.Palette.Warning, tr("Could not load the issue"), now.err, func() {
					navPrimaryButton(tr("Retry")).OnClick(handler(func() { a.loadIssueDetail(true) }))
				})
			default:
				a.issueHeader(issue)
				loadingPane("Fetching", "Fetching…")
			}
		})
	})
}

// issueHeader is the number and title, then where the issue stands.
func (a *app) issueHeader(issue forge.Issue) {
	st := &a.issues
	muted := s.TextColor(s.Palette.TextMuted)
	ui.Row().Style(s.Align(s.Start), s.Gap(4), s.NoShrink(true)).Children(func() {
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(3)).Children(func() {
			a.underlinedLink(fmt.Sprintf("%s #%d", tr("Issue"), issue.Number), tr("Open this issue in your browser"), issue.URL)
			ui.Text(issue.Title).Selectable().Style(s.FontSize(21), s.FontWeight(s.Bold))
		})
		flatIconButton("Open in browser", "Open this issue in your browser", externalLinkIcon, 15, 4,
			func() bool { return issue.URL == "" || a.openExternalURL == nil }, func() { a.openExternalURL(issue.URL) })
		flatIconButton("Refresh issue", "Reload the issue and its comments", refreshIcon, 15, 4,
			func() bool { return st.reading }, func() { a.loadIssueDetail(true) })
		flatIconButton("Show Markdown source", "Show the Markdown source", fileCodeIcon, 15, 4,
			nil, func() { a.changeRequests.rawMarkdown = !a.changeRequests.rawMarkdown })
	})
	ui.Row().Style(s.Gap(8), s.Wrap(true), s.Align(s.Center), s.NoShrink(true)).Children(func() {
		// While a change is being made the old state is not shown.
		ui.DynamicOn(live(func() string { return st.busy }), func(busy string) {
			if busy != "" {
				ui.Row().Style(s.Gap(6), s.Align(s.Center), s.Padding(3, 10), cornerRadius(12), s.BorderWidth(1),
					s.BorderColor(s.Palette.Border)).Children(func() {
					ui.Spinner().Style(s.TextColor(s.Palette.Accent)).Label(tr("Working"))
					ui.Text(tr(busy)).Style(s.FontWeight(s.Bold))
				})
				return
			}
			label, color, icon := issueStateLook(issue.State)
			ui.Row().Style(s.Gap(5), s.Align(s.Center), s.Padding(3, 11), cornerRadius(12), s.Background(color), s.NoShrink(true)).Children(func() {
				ui.Icon(icon).Style(s.FontSize(14), s.TextColor(s.Palette.AccentText))
				ui.Text(label).Style(s.FontWeight(s.Bold), s.TextColor(s.Palette.AccentText))
			})
		})
		if issue.Author != "" {
			a.personAvatar(issue.Author, issue.AuthorAvatar, 20)
			ui.Text(issue.Author).Style(s.FontWeight(s.Bold))
		}
		if age := relativeTime(issue.CreatedAt); age != "" {
			ui.Text(trf("opened this issue %s", age)).Style(muted).Tooltip(requestTime(issue.CreatedAt))
		}
		if issue.State == forge.StateClosed {
			if age := relativeTime(issue.ClosedAt); age != "" {
				ui.Text("· " + trf("closed %s", age)).Style(muted).Tooltip(requestTime(issue.ClosedAt))
			}
		}
	})
}

// issueConversation is the description and comments on one line down the page,
// with what the issue carries beside them.
func (a *app) issueConversation(detail forge.IssueDetail) {
	issue := detail.Issue
	ui.ScrollView().Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Gap(20), s.Wrap(true), s.Align(s.Start), s.Justify(s.Center), s.NoShrink(true)).Children(func() {
			ui.Column().Style(s.Grow(1), s.Basis(360), s.MinWidth(0), s.MaxWidth(880)).Children(func() {
				people := 0
				for _, comment := range detail.Comments {
					if !comment.System {
						people++
					}
				}
				writable := a.canWriteIssues()
				last := len(detail.Comments) == 0 && !writable
				a.issueComment(issue, detail.Viewer, forge.Discussion{
					Author: issue.Author, AuthorAvatar: issue.AuthorAvatar, Body: issue.Body, CreatedAt: issue.CreatedAt,
				}, true, last)
				for i, comment := range detail.Comments {
					last := i == len(detail.Comments)-1 && !writable
					if comment.System {
						issueEvent(comment, last)
						continue
					}
					a.issueComment(issue, detail.Viewer, comment, false, last)
				}
				if writable {
					a.issueComposer(issue, detail.Viewer, detail.ViewerAvatar)
					return
				}
				if a.issues.readOnly {
					ui.Text(tr("Read only. To comment or close issues, give Git hosting settings a token that may write.")).
						Style(s.TextColor(s.Palette.TextMuted), smallText(1))
				}
			})
			a.issueSidebar(detail)
		})
	})
}

// issueAvatar is the timeline column's own width: any wider and the left edge
// is cut off.
const issueAvatar = 28

// issueComment is one comment as a card under its author's name.
func (a *app) issueComment(issue forge.Issue, viewer string, comment forge.Discussion, description, last bool) {
	muted := s.TextColor(s.Palette.TextMuted)
	mine := viewer != "" && strings.EqualFold(viewer, comment.Author)
	timelineRow(issueAvatar, description, last, func() {
		a.timelineAvatar(comment.Author, comment.AuthorAvatar)
	}, func() {
		ui.Column().Style(s.Width(s.Fill), s.BorderWidth(1), s.Overflow(s.Clip),
			themed(func(t *ui.Theme) s.Attr {
				border := s.Palette.Border
				if mine {
					border = s.Palette.Accent.Alpha(0.45)
				}
				return s.Of(s.BorderColor(border), s.Radius(chromeRadius(t.Radius+4)))
			})).Children(func() {
			head := s.Palette.Surface
			if mine {
				head = s.Palette.Accent.Alpha(0.10)
			}
			ui.Row().Style(s.Width(s.Fill), s.Gap(7), s.Align(s.Center), s.Padding(7, 8, 7, 14), s.Background(head), s.MinHeight(36)).Children(func() {
				ui.Text(comment.Author).Style(s.FontWeight(s.Bold), s.SingleLine(true))
				if age := relativeTime(comment.CreatedAt); age != "" {
					verb := "commented %s"
					if description {
						verb = "opened %s"
					}
					ui.Text(trf(verb, age)).Style(muted, s.SingleLine(true)).Tooltip(requestTime(comment.CreatedAt))
				}
				ui.Spacer()
				if strings.EqualFold(comment.Author, issue.Author) {
					pill(tr("Author"), s.Palette.TextMuted, nil)
				}
				if mine && !description && comment.CommentID != "" && a.canWriteIssues() {
					iconButton("Delete comment", "Delete comment", trashIcon,
						liveBool(func() bool { return a.issues.busy != "" }),
						func() { a.confirmDeleteIssueComment(comment) })
				}
			})
			ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(s.Palette.Border))
			ui.Column().Style(s.Width(s.Fill), s.Gap(6), s.Padding(12, 14)).Children(func() {
				if strings.TrimSpace(comment.Body) == "" {
					ui.Text(tr("No description provided")).Style(muted)
					return
				}
				a.issueMarkdown(comment.Body)
			})
		})
	})
}

// timelineAvatar is a person on the timeline. A picture with see-through parts
// gets a disc behind it, or the line would cross it and it would not look round.
func (a *app) timelineAvatar(name, avatar string) {
	ui.Column().Style(s.Width(issueAvatar), s.Height(issueAvatar), s.Radius(issueAvatar/2), s.Overflow(s.Clip),
		s.Background(s.Palette.Surface)).Children(func() {
		a.personAvatar(name, avatar, issueAvatar)
	})
}

// issueEvent is one line of what happened, as GitLab records it.
func issueEvent(note forge.Discussion, last bool) {
	muted := s.TextColor(s.Palette.TextMuted)
	first, _, _ := strings.Cut(strings.TrimSpace(htmlNoteToMarkdown(note.Body)), "\n")
	timelineRow(9, false, last, func() {
		ui.Box().Style(s.Width(9), s.Height(9), cornerRadius(5), s.Margin(5, 0, 0, 0), s.Background(s.Palette.TextMuted),
			s.BorderWidth(2), s.BorderColor(s.Palette.Background))
	}, func() {
		ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Wrap(true), s.Align(s.Center)).Children(func() {
			ui.Text(note.Author).Style(s.FontWeight(s.Bold), smallText(1))
			ui.Text(strings.ReplaceAll(first, "**", "")).Selectable().Style(muted, s.MinWidth(0), smallText(1))
			if age := relativeTime(note.CreatedAt); age != "" {
				ui.Text(age).Style(muted, smallText(1)).Tooltip(requestTime(note.CreatedAt))
			}
		})
	})
}

func (a *app) issueMarkdown(text string) {
	ui.DynamicOn(live(func() bool { return a.changeRequests.rawMarkdown }), func(raw bool) {
		if raw {
			ui.Text(text).Selectable().Style(restyled(func(*ui.Theme) s.Attr {
				return s.Of(s.Font(a.settings.BufferFont), s.FontSize(float32(a.settings.BufferFontSize)))
			}))
			return
		}
		if a.issues.md == nil {
			return
		}
		markdown.View(linkIssueNumbers(htmlImagesToMarkdown(text), a.requestIssueLink()), a.issues.md)
	})
}

// issueComposer writes the next comment, and closes or reopens the issue.
func (a *app) issueComposer(issue forge.Issue, viewer, avatar string) {
	st := &a.issues
	muted := s.TextColor(s.Palette.TextMuted)
	timelineRow(issueAvatar, false, true, func() {
		if viewer != "" {
			a.timelineAvatar(viewer, avatar)
			return
		}
		ui.Box().Style(s.Width(issueAvatar), s.Height(issueAvatar), cornerRadius(issueAvatar/2), s.Background(s.Palette.Surface))
	}, func() {
		ui.Column().Style(s.Width(s.Fill), s.Gap(9), s.Padding(12), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
			themed(func(t *ui.Theme) s.Attr { return s.Radius(chromeRadius(t.Radius + 4)) })).Children(func() {
			a.writingBox("issue", &st.comment, func() string { return issue.URL }, 140, tr("Write a comment, / for blocks"), tr("Add comment"), false, func() {
				textArea(bind(&st.comment)).Placeholder(tr("Write a comment using Markdown")).Label(tr("Add comment")).Style(s.Height(176), s.Width(s.Fill))
			})
			ui.Show(liveBool(func() bool { return st.writeErr != "" }), func() {
				ui.Text(live(func() string { return st.writeErr })).Style(s.TextColor(s.Palette.Danger))
			})
			busy := func() bool { return st.busy != "" }
			ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
				ui.Text(tr("Markdown is supported")).Style(muted, smallText(1), s.Grow(1), s.MinWidth(0), s.SingleLine(true))
				label := "Close issue"
				if issue.State == forge.StateClosed {
					label = "Reopen issue"
				}
				navButton(tr(label)).Disabled(liveBool(busy)).OnClick(handler(func() { a.confirmIssueState(issue) }))
				navPrimaryButton(tr("Post comment")).Label(tr("Post comment")).
					Disabled(liveBool(func() bool { return busy() || strings.TrimSpace(st.comment) == "" })).
					OnClick(handler(a.postIssueComment))
			})
		})
	})
}

// issueSidebar is who is on the issue, its labels and milestone, and who has
// spoken.
func (a *app) issueSidebar(detail forge.IssueDetail) {
	muted := s.TextColor(s.Palette.TextMuted)
	issue := detail.Issue
	section := func(title string, body func()) {
		ui.Column().Style(s.Width(s.Fill), s.Gap(8), s.Padding(11, 12)).Children(func() {
			ui.Text(title).Style(muted, s.FontWeight(s.Bold), smallText(1))
			body()
		})
		ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(s.Palette.Border.Alpha(0.6)))
	}
	none := func() { ui.Text(tr("None")).Style(muted) }
	ui.Column().Style(s.Width(236), s.NoShrink(true), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Overflow(s.Clip),
		themed(func(t *ui.Theme) s.Attr { return s.Radius(chromeRadius(t.Radius + 4)) })).Children(func() {
		section(tr("Assignee"), func() {
			if len(issue.Assignees) == 0 {
				none()
			}
			for _, p := range issue.Assignees {
				name := p.Name
				if name == "" {
					name = p.Username
				}
				ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
					a.personAvatar(p.Username, p.Avatar, 22)
					ui.Text(name).Style(s.SingleLine(true), s.Grow(1), s.MinWidth(0)).Tooltip("@" + p.Username)
				})
			}
		})
		section(tr("Labels"), func() {
			if len(issue.Labels) == 0 {
				none()
				return
			}
			ui.Row().Style(s.Width(s.Fill), s.Gap(5), s.Wrap(true)).Children(func() {
				for _, name := range issue.Labels {
					styledLabel(name, issue.LabelStyles[name])
				}
			})
		})
		section(tr("Milestone"), func() {
			if issue.Milestone == "" {
				none()
				return
			}
			ui.Text(issue.Milestone)
		})
		type person struct{ name, avatar string }
		var people []person
		seen := map[string]bool{}
		add := func(name, avatar string) {
			if name != "" && !seen[name] {
				seen[name] = true
				people = append(people, person{name, avatar})
			}
		}
		add(issue.Author, issue.AuthorAvatar)
		for _, comment := range detail.Comments {
			if !comment.System {
				add(comment.Author, comment.AuthorAvatar)
			}
		}
		ui.Column().Style(s.Width(s.Fill), s.Gap(8), s.Padding(11, 12)).Children(func() {
			ui.Text(fmt.Sprintf("%d %s", len(people), tr("Participants"))).Style(muted, s.FontWeight(s.Bold), smallText(1))
			ui.Row().Style(s.Width(s.Fill), s.Gap(4), s.Wrap(true)).Children(func() {
				for _, p := range people {
					ui.Row().Tooltip(p.name).Children(func() { a.personAvatar(p.name, p.avatar, 24) })
				}
			})
		})
	})
}

// newIssueModal writes a new issue: a title and a description.
func (a *app) newIssueModal() {
	st := &a.issues
	closeModal := func() {
		if !st.submitting {
			st.creating = false
		}
	}
	modalOverlay(func() bool { return st.creating }, func() {
		back := modalBackdrop()
		modalEnter(back)
		a.registerTerminalModalShortcuts(back)
		back.OverlayShortcut(0, ui.KeyEscape, handler(closeModal))
		back.Children(func() {
			panel := ui.Column().Role(ui.RoleDialog).Label(tr("New issue")).
				Style(s.Width(620), s.MaxWidth(s.Percent(94)), s.MaxHeight(s.Percent(92)), s.Padding(22), s.Gap(12),
					s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
					themed(func(t *ui.Theme) s.Attr { return s.Radius(chromeRadius(t.Radius + 8)) }))
			panel.Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
					ui.Icon(issueIcon).Style(s.FontSize(18), s.TextColor(s.Palette.Accent))
					ui.Text(tr("New issue")).Style(s.FontSize(18), s.FontWeight(s.Bold), s.Grow(1))
					iconButton("Close", "Escape", closeIcon, nil, closeModal)
				})
				ui.Text(tr("Title")).Style(s.FontWeight(s.Bold))
				title := textInput(bind(&st.newTitle)).Placeholder(tr("What is the problem or idea?")).OnSubmit(handler(a.submitNewIssue))
				title.AutoFocus()
				recordedField(title.Element).Label(tr("Title")).Style(s.Width(s.Fill))
				ui.Text(tr("Description")).Style(s.FontWeight(s.Bold))
				a.writingBox("new-issue", &st.newBody, a.issuesWebURL, 220, tr("Describe it, / for blocks"), tr("Description"), false, func() {
					textArea(bind(&st.newBody)).Placeholder(tr("Describe it using Markdown")).Label(tr("Description")).Style(s.Width(s.Fill), s.Height(256))
				})
				ui.Show(liveBool(func() bool { return st.createErr != "" }), func() {
					ui.Text(live(func() string { return st.createErr })).Style(s.TextColor(s.Palette.Danger))
				})
				ui.Row().Style(s.Gap(8), s.Justify(s.End), s.Align(s.Center)).Children(func() {
					ui.Show(liveBool(func() bool { return st.submitting }), func() {
						ui.Spinner().Label(tr("Working"))
					})
					navButton(tr("Cancel")).OnClick(handler(closeModal))
					navPrimaryButton(tr("Create issue")).
						Disabled(liveBool(func() bool { return st.submitting || strings.TrimSpace(st.newTitle) == "" })).
						OnClick(handler(a.submitNewIssue))
				})
			})
		})
	})
}
