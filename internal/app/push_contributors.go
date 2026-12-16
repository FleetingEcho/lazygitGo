package app

import (
	"fmt"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"

	s "github.com/egoist/mygo/style"
)

// contributor is one person in the commits a dialog reviews.
type contributor struct {
	name, email string
	authored    int
	coAuthored  int
}

// pushContributors are the people behind the commits the dialog lists: the
// ones that would be pushed, or the ones a pull brings in. Authors and
// Co-authored-by identities both count, most active first.
func (a *app) pushContributors() []contributor {
	p := &a.pushReview
	commits := p.review.Commits
	if p.pull {
		commits = p.review.Behind
	}
	index := map[string]int{}
	var people []contributor
	add := func(name, email string, author bool) {
		name, email = strings.TrimSpace(name), strings.TrimSpace(email)
		key := strings.ToLower(email)
		if key == "" {
			key = strings.ToLower(name)
		}
		if key == "" {
			return
		}
		i, ok := index[key]
		if !ok {
			i = len(people)
			index[key] = i
			people = append(people, contributor{name: name, email: email})
		}
		if people[i].name == "" {
			people[i].name = name
		}
		if author {
			people[i].authored++
		} else {
			people[i].coAuthored++
		}
	}
	for _, commit := range commits {
		add(commit.AuthorName, commit.AuthorEmail, true)
		for _, co := range commit.CoAuthors {
			name, email := co, ""
			if open := strings.LastIndex(co, "<"); open >= 0 {
				name = co[:open]
				email = strings.TrimSuffix(strings.TrimSpace(co[open+1:]), ">")
			}
			add(name, email, false)
		}
	}
	slices.SortStableFunc(people, func(x, y contributor) int {
		return (y.authored + y.coAuthored) - (x.authored + x.coAuthored)
	})
	return people
}

func (c contributor) label() string {
	if c.name != "" {
		return c.name
	}
	return c.email
}

// pushContributorsGroup is the header's "3 contributors" button. It opens a
// list of everyone with their email and how many commits they wrote or
// co-wrote.
func (a *app) pushContributorsGroup() {
	ui.DynamicOn(live(func() string {
		var key strings.Builder
		for _, person := range a.pushContributors() {
			fmt.Fprintf(&key, "%s|%s|%d|%d\n", person.name, person.email, person.authored, person.coAuthored)
		}
		return key.String()
	}), func(key string) {
		people := a.pushContributors()
		if len(people) == 0 {
			return
		}
		// One button, "3 contributors", that opens the whole list.
		label := trf("%d contributors", len(people))
		if len(people) == 1 {
			label = tr("1 contributor")
		}
		accent := s.Palette.Accent
		group := ui.Row().Style(s.Align(s.Center), s.Gap(5), s.NoShrink(true), s.Padding(1, 8), s.Radius(999),
			s.Background(accent.Alpha(0.16))).
			Role(ui.RoleButton).Label(label).Tooltip(tr("Everyone who wrote these commits"))
		group.Children(func() {
			ui.Text(label).Style(smallText(1), s.FontWeight(s.Bold), s.SingleLine(true), s.TextColor(accent))
			ui.Icon(chevronDownIcon).Style(s.FontSize(12), s.TextColor(accent))
		})
		group.OnClick(handler(func() { a.pushReview.peopleOpen = !a.pushReview.peopleOpen }))
		ui.Popover(group, bind(&a.pushReview.peopleOpen), func(panel ui.Element) {
			panel.Role(ui.RoleDialog).Label(tr("Contributors")).Style(s.Width(380), s.MaxHeight(360), s.Gap(8), s.Padding(12))
			ui.Text(trf("Contributors: %d", len(people))).Style(s.FontWeight(s.Bold), smallText(-1))
			ui.ScrollView().Style(s.MaxHeight(300)).Children(func() {
				ui.Column().Style(s.Gap(8), s.Width(s.Fill)).Children(func() {
					for _, person := range people {
						ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
							ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
								ui.Text(person.label()).Style(s.FontWeight(s.Bold), s.SingleLine(true))
								if person.email != "" && person.name != "" {
									ui.Text(person.email).Selectable().Style(smallText(1), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
								}
							})
							var parts []string
							if person.authored > 0 {
								parts = append(parts, trf("%d authored", person.authored))
							}
							if person.coAuthored > 0 {
								parts = append(parts, trf("%d co-authored", person.coAuthored))
							}
							ui.Text(strings.Join(parts, " · ")).Style(smallText(1), s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.NoShrink(true))
						})
					}
				})
			})
		})
	})
}
