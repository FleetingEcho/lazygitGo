package app

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// The card an agent talks to the user with: a question, a review to decide, or a
// tour through the code. It floats over a corner of the page, which stays usable
// beside it.

const (
	agentCardLimit = 2 * time.Hour
	agentStopsMost = 40
)

type cardOption struct {
	Label  string `json:"label"`
	Detail string `json:"detail"`
}

// agentCard is one of them. Only the UI thread uses it.
type agentCard struct {
	id          uint64
	head, title string
	text        string
	options     []cardOption
	// typed is what the user writes. writes says that they can.
	typed  string
	writes bool
	review *app // whose notes go with the decision

	stops  []tourStop
	at     int
	seen   int
	going  bool
	failed string
	// folded leaves only its head, to see what is behind.
	folded bool
	visit  func(int)

	// pick is what the user has chosen on the page now, in words, with a way to
	// take it, nil while it is not what was asked for. hint says where to choose.
	pick func() (words string, take func())
	hint string
	// waits is set for a card that only waits for something the user does on the
	// page. Questions go before it.
	waits bool
	// check ends the card with an error, such as for a repository that was closed.
	check func() error

	outcome, chosen string
	gone            bool
}

type cardAnswer struct {
	Outcome string `json:"outcome"`
	Choice  string `json:"choice,omitempty"`
	Text    string `json:"text,omitempty"`
	Seen    int    `json:"steps_seen,omitempty"`
	Steps   int    `json:"steps,omitempty"`
	Notes   any    `json:"annotations,omitempty"`
	// Reviewed is what an approval is of.
	Reviewed *repository.ReviewedVersion `json:"reviewed,omitempty"`
	Note     string                      `json:"note,omitempty"`
}

func (d *agentDesk) card() *agentCard {
	if len(d.cards) == 0 {
		return nil
	}
	return d.cards[0]
}

func (s *shell) endCard(card *agentCard, outcome, chosen string) {
	if card.gone {
		return
	}
	card.outcome, card.chosen, card.gone = outcome, chosen, true
	d := &s.agents
	d.cards = slices.DeleteFunc(d.cards, func(one *agentCard) bool { return one == card })
	s.invalidate()
}

// converse shows a card and waits for what the user says.
func (c *agentCall) converse(card *agentCard, hint string) (cardAnswer, error) {
	desk := &c.shell.agents
	withdraw := func() {}
	if err := c.onMain(func() error {
		if _, err := c.settingsApp(); err != nil {
			return err
		}
		desk.cardSerial++
		card.id = desk.cardSerial
		at := len(desk.cards)
		if first := slices.IndexFunc(desk.cards, func(one *agentCard) bool { return one.waits }); first >= 0 && !card.waits {
			at = first
		}
		desk.cards = slices.Insert(desk.cards, at, card)
		if c.shell.activityNow() != windowForeground {
			withdraw = c.shell.tellForAgent(appToast{id: fmt.Sprint("agent-card:", card.id), kind: "info",
				title: tr(card.head), description: shorten(card.title, 200), timeout: 20 * time.Second}, "")
		}
		c.shell.invalidate()
		return nil
	}); err != nil {
		return cardAnswer{}, err
	}
	defer withdraw()
	defer c.shell.postMain(func() { c.shell.endCard(card, "canceled", "") })
	c.waiting(hint, nil)
	var answer cardAnswer
	return answer, c.until(func() (bool, error) {
		answer = cardAnswer{Outcome: card.outcome, Choice: card.chosen, Text: strings.TrimSpace(card.typed), Seen: card.seen, Steps: len(card.stops)}
		if !card.gone && card.check != nil {
			return false, card.check()
		}
		return card.gone, nil
	})
}

func askUserAction(c *agentCall) (any, error) {
	var args struct {
		Question, Detail string
		Options          []cardOption
		Text             *bool `json:"allow_text"`
	}
	if err := c.read(&args); err != nil {
		return nil, err
	}
	question, err := agentProse(args.Question, agentTitleMost)
	if err != nil {
		return nil, err
	}
	detail, err := agentProse(args.Detail, 4000)
	if err != nil {
		return nil, err
	}
	if question == "" || len(args.Options) > 8 {
		return nil, agentFail("invalid_params", "question is required, with at most 8 options")
	}
	card := &agentCard{head: "A coding agent asks", title: question, text: detail, writes: args.Text == nil || *args.Text || len(args.Options) == 0}
	seen := map[string]bool{}
	for _, option := range args.Options {
		option = cardOption{agentWords(option.Label), agentWords(option.Detail)}
		if option.Label == "" || seen[option.Label] {
			return nil, agentFail("invalid_params", "each option needs a label of its own")
		}
		seen[option.Label] = true
		card.options = append(card.options, option)
	}
	answer, err := c.converse(card, "The question is on screen in lazygitGo. get_task waits for the answer.")
	if err != nil {
		return nil, err
	}
	return answer, nil
}

// beside is a call of another tool as a part of this one. What it reports goes
// nowhere: the user, who presses the buttons of the card, sees it.
func (c *agentCall) beside(ctx context.Context, arguments any) *agentCall {
	args, _ := json.Marshal(arguments)
	return &agentCall{shell: c.shell, ctx: ctx, who: c.who, args: args, asked: true, inTab: true,
		task: &agentTask{status: agentRunning, changed: make(chan struct{})}}
}

func askUserReviewAction(c *agentCall) (any, error) {
	var args struct{ Title, Detail, Base, Head, Repo string }
	if err := c.read(&args); err != nil {
		return nil, err
	}
	title, err := agentProse(args.Title, agentTitleMost)
	if err != nil {
		return nil, err
	}
	detail, err := agentProse(args.Detail, 4000)
	if err != nil {
		return nil, err
	}
	if title == "" || args.Head != "" && args.Base == "" {
		return nil, agentFail("invalid_params", "title is required, and head needs base")
	}
	target, err := c.openTarget(args.Repo)
	if err != nil {
		return nil, err
	}
	page, err := showChangesAction, error(nil)
	arguments := map[string]string{"repo": target.path, "note": title}
	if args.Base != "" {
		page = showCompareAction
		arguments["base"], arguments["head"] = args.Base, args.Head
	}
	part := *c
	part.inTab = true
	part.args, _ = json.Marshal(arguments)
	if _, err := page(&part); err != nil && asAgentError(err).Code != agentReplaced {
		return nil, err
	}
	version := func() (repository.ReviewedVersion, bool) {
		var session repository.AgentSession
		if c.onMain(func() error {
			if a := target.tab.app; !a.jjMode() {
				session, _ = a.session.(repository.AgentSession)
			}
			return nil
		}) != nil || session == nil {
			return repository.ReviewedVersion{}, false
		}
		head, working := strings.TrimSpace(args.Head), args.Base == ""
		if head == agentWorkingTree {
			head, working = "", true
		}
		found, err := session.ReviewedVersion(c.ctx, strings.TrimSpace(args.Base), head, working)
		return found, err == nil
	}
	asked, known := version()
	began := time.Now()
	card := &agentCard{head: "A coding agent asks for a review", title: title, text: detail, writes: true, review: target.tab.app}
	answer, err := c.converse(card, "The changes are on screen, and the user is asked to review them. get_task waits for the decision.")
	if err != nil {
		return nil, err
	}
	if answer.Outcome == "approved" {
		now, still := version()
		switch {
		case !known || !still:
			answer.Note = "lazygitGo could not tell whether the changes stayed the same during the review."
		case now != asked:
			answer.Outcome = "outdated"
			answer.Note = "The user approved, but the changes became others while they reviewed. This is no approval: ask again for what is there now."
		default:
			answer.Reviewed = &asked
			answer.Note = "The approval is of this version only. Ask again after any further change."
		}
	}
	err = c.onMain(func() error {
		notes := []localNote{}
		for _, note := range c.shell.notes.of(noteHome(target.tab.app)) {
			if !note.Agent && note.State == noteOpen && note.At.After(began.Add(-time.Second)) {
				notes = append(notes, note)
			}
		}
		if len(notes) > 0 {
			answer.Notes = tellNotes(notes)
		}
		return nil
	})
	return answer, err
}

// tourStop is a place on a tour, and what is said of it.
type tourStop struct {
	Title  string `json:"title"`
	Text   string `json:"text"`
	Commit string `json:"commit"`
	Base   string `json:"base"`
	Head   string `json:"head"`
	File   string `json:"file"`
	Line   int    `json:"line"`
}

func (stop tourStop) arguments(repo string) (action func(*agentCall) (any, error), arguments map[string]any) {
	arguments = map[string]any{"repo": repo}
	set := func(name, value string) {
		if value != "" {
			arguments[name] = value
		}
	}
	set("file", stop.File)
	if stop.Line > 0 && stop.Base == "" {
		arguments["line"] = stop.Line
	}
	switch {
	case stop.Base != "":
		set("base", stop.Base)
		set("head", stop.Head)
		return showCompareAction, arguments
	case stop.Commit != "":
		set("commit", stop.Commit)
		return showCommitAction, arguments
	case stop.File != "":
		return showFileAction, arguments
	}
	return nil, nil
}

func startTourAction(c *agentCall) (any, error) {
	var args struct {
		Title, Repo string
		Steps       []tourStop
	}
	if err := c.read(&args); err != nil {
		return nil, err
	}
	title, err := agentProse(args.Title, agentTitleMost)
	if err != nil {
		return nil, err
	}
	if title == "" || len(args.Steps) == 0 || len(args.Steps) > agentStopsMost {
		return nil, agentFail("invalid_params", "title and 1 to %d steps are required", agentStopsMost)
	}
	for i := range args.Steps {
		stop := &args.Steps[i]
		if stop.Text, err = agentProse(stop.Text, 4000); err != nil {
			return nil, err
		}
		stop.Title = agentWords(stop.Title)
		if stop.Text == "" && stop.Title == "" || stop.Line < 0 || stop.Line > 0 && stop.File == "" {
			return nil, agentFail("invalid_params", "step %d needs a text, and a file where it has a line", i+1)
		}
	}
	target, err := c.openTarget(args.Repo)
	if err != nil {
		return nil, err
	}
	card := &agentCard{head: "Tour by a coding agent", title: title, stops: args.Steps}
	// Going on stops what the step before still loads.
	stop := func() {}
	defer func() { c.shell.postMain(func() { stop() }) }()
	card.visit = func(at int) {
		if at < 0 || at >= len(card.stops) {
			return
		}
		stop()
		card.at, card.seen, card.failed = at, max(card.seen, at+1), ""
		action, arguments := card.stops[at].arguments(target.path)
		if action == nil {
			card.going = false
			return
		}
		ctx, cancel := context.WithCancel(c.ctx)
		stop, card.going = cancel, true
		go func() {
			defer target.tab.app.recoverBackground()
			_, err := action(c.beside(ctx, arguments))
			c.shell.postMain(func() {
				if card.at != at || ctx.Err() != nil {
					return
				}
				card.going = false
				if err != nil && asAgentError(err).Code != agentReplaced {
					card.failed = asAgentError(err).Message
				}
				c.shell.invalidate()
			})
		}()
	}
	answer, err := c.converse(card, "The tour is on screen. The user goes through it at their own pace; get_task tells when they are done.")
	if err != nil {
		return nil, err
	}
	return answer, nil
}

// agentCardView draws the first card, over the lower right corner of the page.
func (sh *shell) agentCardView() {
	ui.DynamicOn(func() *agentCard {
		trackUI()
		if !sh.isFront() {
			return nil
		}
		return sh.agents.card()
	}, func(card *agentCard) {
		if card == nil {
			return
		}
		muted := s.TextColor(s.Palette.TextMuted)
		panel := ui.Column().Role(ui.RoleGroup).Label(tr(card.head)).Style(s.Position(s.Absolute), s.Right(18), s.Bottom(44),
			s.Width(420), s.MaxWidth(s.Percent(92)), s.MaxHeight(s.Percent(70)), s.Padding(14), s.Gap(10),
			s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(s.Palette.Accent),
			s.Shadow(s.BoxShadow{Y: 8, Blur: 28, Color: s.RGBA(0, 0, 0, 0.3)}),
			themed(func(t *ui.Theme) s.Attr { return s.Radius(chromeRadius(t.Radius + 4)) }))
		panel.Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.NoShrink(true)).Children(func() {
				ui.Icon(sparkIcon).Style(s.FontSize(15), s.TextColor(s.Palette.Accent))
				ui.Text(tr(card.head)).Style(muted, smallText(1), s.Grow(1), s.MinWidth(0), s.SingleLine(true))
				ui.DynamicOn(live(func() int { return len(sh.agents.cards) }), func(count int) {
					if count > 1 {
						ui.Text(trf("%d more", count-1)).Style(muted, smallText(1))
					}
				})
				ui.DynamicOn(live(func() bool { return card.folded }), func(folded bool) {
					label, icon := "Collapse", chevronDownIcon
					if folded {
						label, icon = "Expand", chevronUpIcon
					}
					iconButton(label, label, icon, nil, func() { card.folded = !folded; redraw() })
				})
				iconButton("Close", "Close", closeIcon, nil, func() { sh.endCard(card, "dismissed", "") })
			})
			ui.Show(liveBool(func() bool { return !card.folded }), func() { sh.cardBody(card) })
		})
	})
}

func (sh *shell) cardBody(card *agentCard) {
	ui.ScrollView().Style(s.Shrink(1), s.MinHeight(0)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
			ui.Text(card.title).Selectable().Style(s.FontWeight(s.Bold))
			if card.text != "" {
				ui.Text(card.text).Selectable()
			}
			for _, option := range card.options {
				sh.cardChoice(card, option)
			}
			if len(card.stops) > 0 {
				sh.tourStopView(card)
			}
		})
	})
	if card.hint != "" {
		mutedNote(card.hint)
	}
	if card.pick != nil {
		ui.DynamicOn(live(func() string { words, _ := card.pick(); return words }), func(words string) {
			if words == "" {
				mutedNote(tr("Nothing that fits is chosen yet."))
				return
			}
			ui.Text(trf("Chosen: %s", words)).Style(s.TextColor(s.Palette.Accent), s.MaxLines(3)).Tooltip(words)
		})
	}
	if card.review != nil {
		mutedNote(tr("Press + beside a line of the diff to leave a note for the agent. Your notes go with your answer."))
	}
	if card.writes {
		field := textArea(bind(&card.typed)).Placeholder(tr("Write an answer"))
		field.Label(tr("Your answer")).Style(s.Height(74), s.NoShrink(true))
	}
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.End), s.Gap(8), s.NoShrink(true)).Children(func() { sh.cardButtons(card) })
}

func (sh *shell) cardChoice(card *agentCard, option cardOption) {
	button := navButtonBase().Label(option.Label).OnClick(handler(func() { sh.endCard(card, "answered", option.Label) }))
	button.Style(s.Width(s.Fill), s.Direction(s.Vertical), s.Align(s.Start), s.Gap(2), s.Padding(8, 11), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
		themed(func(t *ui.Theme) s.Attr {
			return s.Of(s.Radius(chromeRadius(t.Radius)), s.Hover(s.Background(t.SurfaceHover)))
		}))
	button.Children(func() {
		ui.Text(option.Label).Style(s.FontWeight(s.Bold))
		if option.Detail != "" {
			ui.Text(option.Detail).Style(s.TextColor(s.Palette.TextMuted), smallText(1))
		}
	})
}

func (sh *shell) cardButtons(card *agentCard) {
	switch {
	case card.pick != nil:
		navPrimaryButton(tr("Hand over")).Disabled(liveBool(func() bool { _, take := card.pick(); return take == nil })).OnClick(handler(func() {
			if _, take := card.pick(); take != nil {
				take()
				sh.endCard(card, "selected", "")
			}
		}))
	case card.waits:
		ui.Spinner().Label(tr("Waiting for you"))
		ui.Text(tr("Waiting for you")).Style(s.TextColor(s.Palette.TextMuted), smallText(1), s.Grow(1))
		dialogSecondaryButton(tr("I will not do this")).OnClick(handler(func() { sh.endCard(card, "dismissed", "") }))
	case card.review != nil:
		dialogSecondaryButton(tr("Request changes")).OnClick(handler(func() { sh.endCard(card, "changes_requested", "") }))
		navPrimaryButton(tr("Approve")).OnClick(handler(func() { sh.endCard(card, "approved", "") }))
	case len(card.stops) > 0:
		ui.Text(live(func() string { return trf("%d of %d", card.at+1, len(card.stops)) })).Style(s.TextColor(s.Palette.TextMuted), smallText(1), s.Grow(1))
		go1 := func(step int) func() { return func() { card.visit(card.at + step); redraw() } }
		dialogSecondaryButton(tr("Previous")).Disabled(liveBool(func() bool { return card.at == 0 || card.seen == 0 })).OnClick(handler(go1(-1)))
		ui.DynamicOn(live(func() string {
			switch {
			case card.seen == 0:
				return "Start"
			case card.at+1 < len(card.stops):
				return "Next"
			}
			return "Finish"
		}), func(label string) {
			step := map[string]func(){"Start": func() { card.visit(0); redraw() }, "Next": go1(1), "Finish": func() { sh.endCard(card, "finished", "") }}[label]
			navPrimaryButton(tr(label)).OnClick(handler(step))
		})
	default:
		navPrimaryButton(tr("Answer")).Disabled(liveBool(func() bool { return strings.TrimSpace(card.typed) == "" })).
			OnClick(handler(func() { sh.endCard(card, "answered", "") }))
	}
}

func (sh *shell) tourStopView(card *agentCard) {
	type face struct {
		at, seen int
		going    bool
		failed   string
	}
	ui.DynamicOn(live(func() face { return face{card.at, card.seen, card.going, card.failed} }), func(now face) {
		if now.seen == 0 {
			mutedNote(trf("%d steps", len(card.stops)))
			return
		}
		stop := card.stops[now.at]
		ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
			if stop.Title != "" {
				ui.Text(stop.Title).Style(s.FontWeight(s.Bold), s.TextColor(s.Palette.Accent))
			}
			if stop.File != "" {
				where := stop.File
				if stop.Line > 0 {
					where = fmt.Sprintf("%s:%d", where, stop.Line)
				}
				ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
					mutedNote(where)
					if now.going {
						ui.Spinner().Label(tr("Loading"))
					}
				})
			}
			ui.Text(stop.Text).Selectable()
			if now.failed != "" {
				ui.Text(trf("This place did not open: %s", now.failed)).Style(s.TextColor(s.Palette.Warning), smallText(1))
			}
		})
	})
}
