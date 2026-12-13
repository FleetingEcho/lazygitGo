package app

// The author card: clicking a commit's author shows their picture large, with
// what this repository's history says about them.

import (
	"context"
	"fmt"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

const authorCardPicture = 300

type authorCardState struct {
	open     bool
	coAuthor bool
	// listed marks a card opened from the contributor list, which covers the
	// Activity Center and counts the history that list was read from.
	listed bool
	author repository.Commit
	// seq tells a late read that the card has moved on.
	seq     uint64
	cancel  context.CancelFunc
	loading bool
	stats   authorStats
}

// authorStats is one author's part in the history of every branch.
type authorStats struct {
	// commits is 0 when the history holds none under this name or email.
	commits, total, rank, contributors int
	first, last                        int64
	// inPeriod counts the commits in period, an index of contributorRanges.
	period, inPeriod int
}

func authorStatsFor(summary repository.ContributorSummary, author repository.Commit, period int, now time.Time) authorStats {
	found := -1
	// The email says who; the name is the fallback for a mailmapped address.
	for i, contributor := range summary.Contributors {
		if author.AuthorEmail != "" && strings.EqualFold(contributor.Email, author.AuthorEmail) {
			found = i
			break
		}
		if found < 0 && author.AuthorName != "" && contributor.Name == author.AuthorName {
			found = i
		}
	}
	if found < 0 {
		return authorStats{}
	}
	contributor := summary.Contributors[found]
	stats := authorStats{
		commits: contributor.Commits, total: summary.TotalCommits,
		rank: found + 1, contributors: len(summary.Contributors),
		first: contributor.FirstCommit, last: contributor.LastCommit,
		period: period,
	}
	if within := contributorsInPeriod([]repository.Contributor{contributor}, period, now); len(within) > 0 {
		stats.inPeriod = within[0].Commits
	}
	return stats
}

func (a *app) openAuthorCard(author repository.Commit, coAuthor bool) {
	a.closeAuthorCard()
	card := &a.authorCard
	card.seq++
	card.open, card.coAuthor, card.author, card.listed = true, coAuthor, author, false
	card.stats, card.loading = authorStats{}, false
	session, ok := a.session.(contributorSummarySession)
	if !ok {
		return
	}
	ctx, cancel := context.WithCancel(a.repositoryWork.Context())
	card.cancel, card.loading = cancel, true
	seq := card.seq
	go func() {
		defer a.recoverBackground()
		defer cancel()
		summary, err := session.ContributorSummary(ctx, "")
		a.updateChanged(func() bool {
			if card.seq != seq {
				return false
			}
			card.loading = false
			// The card stands without the figures, so a failed read only
			// leaves them out.
			if err == nil {
				card.stats = authorStatsFor(summary, author, contributorRangeWeek, time.Now())
			}
			return card.open
		})
	}()
}

func (a *app) closeAuthorCard() {
	card := &a.authorCard
	if card.cancel != nil {
		card.cancel()
		card.cancel = nil
	}
	card.open = false
}

// openListedAuthorCard shows a card whose figures the caller already has.
func (a *app) openListedAuthorCard(author repository.Commit, stats authorStats) {
	a.closeAuthorCard()
	card := &a.authorCard
	card.seq++
	card.open, card.coAuthor, card.author, card.listed = true, false, author, true
	card.stats, card.loading = stats, false
}

// authorCardTrigger is the row naming an author, lit under the pointer and
// opening their card when pressed.
func (a *app) authorCardTrigger(author repository.Commit, coAuthor bool) ui.Element {
	row := ui.Row().Focusable().Role(ui.RoleButton).
		Label(trf("Show details for %s", authorLabel(author.AuthorName, author.AuthorEmail))).FocusRing(true)
	row.Style(s.MinWidth(0), s.MaxWidth(s.Percent(100)), s.Align(s.Center), s.Gap(8), s.Padding(3, 8, 3, 4),
		s.Cursor(s.CursorPointer), s.Hover(s.Background(s.Palette.SurfaceHover)),
		themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) }))
	row.OnClick(handler(func() { a.openAuthorCard(author, coAuthor) }))
	return row
}

func (a *app) authorCardModal(listed bool) {
	card := &a.authorCard
	closeCard := a.closeAuthorCard
	a.actionDialog(func() bool { return card.open && card.listed == listed && a.confirm == nil }, 380, "Author details", closeCard,
		func(_, _ ui.Element) {
			a.dialogHeader(personIcon, tr("Author details"), func() string {
				if card.listed {
					return tr("Contributor")
				}
				if card.coAuthor {
					return tr("Co-author of this commit")
				}
				return tr("Author of this commit")
			}, "Close author details", closeCard)
			// A commit holds slices, so the card is remade by its number.
			ui.DynamicOn(live(func() uint64 { return card.seq }), func(uint64) {
				author := card.author
				ui.Column().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10)).Children(func() {
					a.authorCardPicture(author)
					ui.Text(authorLabel(author.AuthorName, author.AuthorEmail)).
						Style(s.FontSize(18), s.FontWeight(s.Bold), s.MaxWidth(s.Percent(100)))
					a.authorEmailRow(author.AuthorEmail)
				})
			})
			a.authorCardStats()
		})
}

// authorCardPicture is the photo at its largest, with the one the lists already
// hold until it arrives, and the initial where there is none.
func (a *app) authorCardPicture(author repository.Commit) {
	redrawn := a.avatarRedraw()
	ui.DynamicOn(live(func() *ui.Bitmap {
		if large := a.authorPicture(author, true, redrawn); large != nil {
			return large
		}
		return a.authorAvatarBitmap(author, redrawn)
	}), func(bitmap *ui.Bitmap) {
		round := s.Of(s.Width(authorCardPicture), s.Height(authorCardPicture), s.Radius(authorCardPicture/2),
			s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true), s.Overflow(s.Clip))
		row := ui.Row().Label(authorLabel(author.AuthorName, author.AuthorEmail))
		if bitmap != nil {
			row.Style(round).Children(func() {
				ui.Image(bitmap).Fit(ui.Cover).Style(s.Width(authorCardPicture), s.Height(authorCardPicture))
			})
			return
		}
		row.Style(round, s.Background(avatarColor(author.AuthorName, author.AuthorEmail))).Children(func() {
			ui.Text(authorInitial(author.AuthorName, author.AuthorEmail)).
				Style(s.FontSize(authorCardPicture*0.45), s.FontWeight(s.Bold), s.TextColor(avatarTextColor))
		})
	})
}

func (a *app) authorCardStats() {
	card := &a.authorCard
	type shown struct {
		loading bool
		stats   authorStats
	}
	ui.DynamicOn(live(func() shown { return shown{card.loading, card.stats} }), func(now shown) {
		if now.loading {
			ui.Row().Style(s.Width(s.Fill), s.Justify(s.Center), s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Spinner().Label(tr("Reading the history…"))
				ui.Text(tr("Reading the history…")).Style(s.TextColor(s.Palette.TextMuted), smallText(1))
			})
			return
		}
		if now.stats.commits == 0 {
			return
		}
		ui.Divider().Style(s.Width(s.Fill))
		if period := now.stats.period; period >= 0 && period < len(contributorRanges) && contributorRanges[period].days != 0 {
			ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
				ui.Text(tr(contributorRanges[period].label)).Style(s.FontWeight(s.Bold))
				ui.Row().Style(s.Width(s.Fill), s.Gap(12)).Children(func() {
					ui.Text(tr("Commits")).Style(s.TextColor(s.Palette.TextMuted), s.Grow(1))
					ui.Text(fmt.Sprintf("%d", now.stats.inPeriod)).Style(s.SingleLine(true))
				})
				ui.Divider().Style(s.Width(s.Fill))
				ui.Text(tr("All history")).Style(s.FontWeight(s.Bold))
			})
		}
		authorStatLines(now.stats)
	})
}

// authorStatLines lists what the history says about one author.
func authorStatLines(stats authorStats) {
	line := func(label, value string) {
		ui.Row().Style(s.Width(s.Fill), s.Gap(12)).Children(func() {
			ui.Text(label).Style(s.TextColor(s.Palette.TextMuted), s.Grow(1))
			ui.Text(value).Style(s.SingleLine(true))
		})
	}
	ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
		share := 100 * float64(stats.commits) / float64(max(stats.total, 1))
		line(tr("Commits"), fmt.Sprintf("%d (%.1f%%)", stats.commits, share))
		line(tr("Contributor rank"), trf("#%d of %d", stats.rank, stats.contributors))
		// The read stops at a limit, so in a longer history the oldest commit
		// found is not the author's first.
		cut := stats.total >= repository.ContributorCommitLimit
		if !cut {
			line(tr("First commit"), contributorDate(stats.first))
		}
		line(tr("Latest commit"), contributorDate(stats.last))
		if cut {
			mutedNote(trf("Counted over the latest %d commits.", repository.ContributorCommitLimit))
		}
	})
}

// authorEmailRow is an author's address and the button that copies it.
func (a *app) authorEmailRow(email string) {
	if email == "" {
		return
	}
	services := currentServices()
	ui.Row().Style(s.MaxWidth(s.Percent(100)), s.Align(s.Center), s.Gap(6)).Children(func() {
		ui.Text(email).Style(s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.Shrink(1), s.MinWidth(0)).
			Tooltip(email)
		flatIconButton("Copy author email", "Copy author email", copyIcon, 14, 4, nil,
			func() { a.notifyCopied(services, "author email", email) })
	})
}
