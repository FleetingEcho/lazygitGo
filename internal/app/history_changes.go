package app

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

const historyChangesLabel = "Search code changes"

// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
type historyChangesState struct {
	open         bool
	focusPending bool
	focus        ui.Element
	draft        repository.HistoryChangeQuery
	applied      repository.HistoryChangeQuery
	page         repository.HistoryChangePage
	previous     []repository.HistoryChangeCursor
	started      bool
	loading      bool
	stopped      string
	err          string
	cancel       context.CancelFunc
	token        uint64
	showFilters  bool
	filterDraft  repository.HistoryChangeQuery
	scroll       *ui.ScrollState
}

func historyChangesCommandState(ctx commandContext) commandState {
	state := repositoryStateAllowBusy(ctx)
	if state.Enabled && !ctx.App.historyChangesAvailable() {
		state.Enabled = false
		state.DisabledReason = "Code change search requires the History view"
	}
	return state
}

func parseHistoryChangesPalette(text string) (repository.HistoryChangeQuery, bool) {
	words := splitSearchWords(text)
	if len(words) == 0 || !strings.HasPrefix(strings.ToLower(words[0]), "changed:") {
		return repository.HistoryChangeQuery{}, false
	}
	query := repository.HistoryChangeQuery{}
	var textWords []string
	if word := words[0][len("changed:"):]; word != "" {
		textWords = append(textWords, word)
	}
	for _, word := range words[1:] {
		switch lower := strings.ToLower(word); {
		case strings.HasPrefix(lower, "branch:"):
			query.Ref = word[len("branch:"):]
		case strings.HasPrefix(lower, "path:"):
			query.Path = word[len("path:"):]
		default:
			textWords = append(textWords, word)
		}
	}
	query.Text = strings.Join(textWords, " ")
	return query, true
}

func (a *app) historyChangesAvailable() bool {
	_, ok := a.session.(repository.HistoryChangeSession)
	return ok && a.sectionVisible(sectionHistory)
}

func (a *app) openHistoryChanges(query *repository.HistoryChangeQuery) {
	if !a.historyChangesAvailable() {
		return
	}
	a.closeCommitFilter()
	if query != nil && !a.historyChangesHolds(*query) {
		a.resetHistoryChanges()
		a.historyChanges.draft = *query
	}
	a.historyChanges.open = true
	a.historyChanges.focusPending = true
}

// historyChangesHolds reports whether the search already has results for this
// query, so reopening it brings them back instead of searching again.
func (a *app) historyChangesHolds(query repository.HistoryChangeQuery) bool {
	search := &a.historyChanges
	return search.started && search.applied == query
}

func (a *app) closeHistoryChanges() {
	a.historyChanges.open = false
	a.historyChanges.showFilters = false
	if a.historyChanges.cancel != nil {
		a.historyChanges.cancel()
	}
}

func (a *app) resetHistoryChanges() {
	a.closeHistoryChanges()
	a.historyChanges = historyChangesState{token: a.historyChanges.token + 1}
}

// clearHistoryChanges empties the text and the results and leaves the dialog
// open, with the scope (path, branch, dates) as it was.
func (a *app) clearHistoryChanges() {
	search := &a.historyChanges
	if search.cancel != nil {
		search.cancel()
		search.cancel = nil
	}
	search.token++
	search.draft.Text = ""
	search.applied = repository.HistoryChangeQuery{}
	search.page = repository.HistoryChangePage{}
	search.previous = nil
	search.started, search.loading = false, false
	search.err, search.stopped = "", ""
	search.focusPending = true
}

func (a *app) startHistoryChanges() {
	search := &a.historyChanges
	if search.loading || search.draft.Text == "" {
		return
	}
	search.applied = search.draft
	if a.recordHistorySearch != nil {
		a.recordHistorySearch(search.applied)
	}
	search.showFilters = false
	search.previous = nil
	a.readHistoryChanges(repository.HistoryChangeCursor{})
}

func (a *app) readHistoryChanges(cursor repository.HistoryChangeCursor) {
	session, ok := a.session.(repository.HistoryChangeSession)
	if !ok {
		return
	}
	search := &a.historyChanges
	search.token++
	token := search.token
	query := search.applied
	query.Ref = strings.TrimSpace(query.Ref)
	if !query.Until.IsZero() {
		query.Until = query.Until.Truncate(time.Minute).Add(time.Minute - time.Second)
	}
	search.page = repository.HistoryChangePage{}
	search.started, search.loading = true, true
	search.err, search.stopped = "", ""
	scrollToTop(search.scroll)
	ctx, cancel := context.WithTimeout(a.repositoryWork.Context(), 15*time.Second)
	search.cancel = cancel

	publish := func(page repository.HistoryChangePage, finished bool, err error) {
		a.updateChanged(func() bool {
			if search.token != token {
				return false
			}
			search.page = page
			if finished {
				search.loading = false
				search.cancel = nil
				switch {
				case errors.Is(err, context.Canceled):
					search.stopped = "Search stopped. Results are partial."
				case errors.Is(err, context.DeadlineExceeded):
					search.stopped = "Search timed out. Results are partial."
				case err != nil:
					search.err = safeError(err)
				}
			}
			return search.open
		})
	}
	go func() {
		defer a.recoverBackground()
		defer cancel()
		page, err := session.SearchHistoryChanges(ctx, query, cursor, func(progress repository.HistoryChangePage) {
			publish(progress, false, nil)
		})
		publish(page, true, err)
	}()
}

func (a *app) historyChangesModal() {
	// uiport: stub. Original: git show 6290ff7:internal/app/history_changes.go
}

func (a *app) historyChangesInput() {
	// uiport: stub. Original: git show 6290ff7:internal/app/history_changes.go
}

func (a *app) historyChangesScope() {
	// uiport: stub. Original: git show 6290ff7:internal/app/history_changes.go
}

func (a *app) historyChangesFilterModal() {
	// uiport: stub. Original: git show 6290ff7:internal/app/history_changes.go
}

func (a *app) historyChangesResults() {
	// uiport: stub. Original: git show 6290ff7:internal/app/history_changes.go
}

func (a *app) historyChangesFooter() {
	// uiport: stub. Original: git show 6290ff7:internal/app/history_changes.go
}

func (a *app) openHistoryChangeHit(hit repository.HistoryChangeHit) {
	query := a.historyChanges.applied
	// Leaving for the commit keeps the results, and a search still running
	// keeps filling them, so reopening the search shows them again.
	a.historyChanges.open = false
	a.historyChanges.showFilters = false
	a.showCommitInHistory(hit.Commit.Hash)
	a.resetCommitDetails()
	a.historyDiffTarget = &historyDiffTarget{hash: hit.Commit.Hash, path: hit.Path, change: &query}
}

// A multiline literal can span changed and context lines. Use its first
// changed line when available and still reveal the file for binary matches.
func scrollToHistoryChange(state *editor.DiffState, query repository.HistoryChangeQuery) {
	match := func(line string) bool {
		return strings.Contains(line, query.Text)
	}
	if query.Regex {
		pattern, err := regexp.CompilePOSIX(query.Text)
		if err != nil {
			return
		}
		match = pattern.MatchString
	} else if parts := strings.Split(query.Text, "\n"); len(parts) > 1 {
		match = func(line string) bool {
			for _, part := range parts {
				if part != "" && strings.Contains(line, part) {
					return true
				}
			}
			return false
		}
	}
	for _, hunk := range state.Hunks() {
		for line := hunk.OldStart; line < hunk.OldEnd; line++ {
			if match(state.Old.Line(line)) {
				state.SetScrollY(state.LineTop(editor.DiffOld, line))
				return
			}
		}
		for line := hunk.NewStart; line < hunk.NewEnd; line++ {
			if match(state.New.Line(line)) {
				state.SetScrollY(state.LineTop(editor.DiffNew, line))
				return
			}
		}
	}
}
