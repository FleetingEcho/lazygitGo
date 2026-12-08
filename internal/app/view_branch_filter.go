package app

import (
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// The Branches filter narrows the list the way the commit filter narrows
// commits: by name, scope (local or remote), remote, author, the last commit's
// message and date, upstream and state. Author, message and date are those of
// each branch's tip, read for all branches in one command when the filter needs
// them.

// branchListFilter is what the filter narrows the list to; the zero value
// shows every branch.
type branchListFilter struct {
	Name     string
	Scope    string // "", "local" or "remote"
	Remote   string // a remote's name; it implies remote branches
	Author   string
	Message  string
	Upstream string
	Status   string // "", "unpushed", "behind", "gone" or "none"
	Since    time.Time
	Until    time.Time
}

func (f branchListFilter) active() bool { return f != branchListFilter{} }

// usesTips says the filter needs the tips' authors, messages or dates.
func (f branchListFilter) usesTips() bool {
	return f.Author != "" || f.Message != "" || !f.Since.IsZero() || !f.Until.IsZero()
}

func containsFold(text, part string) bool {
	return strings.Contains(strings.ToLower(text), strings.ToLower(strings.TrimSpace(part)))
}

// tipMatches applies the filter's fields about the branch's last commit. While
// the tips are still being read they cannot exclude anything.
func (f branchListFilter) tipMatches(tips map[string]repository.BranchTip, name string) bool {
	if !f.usesTips() || tips == nil {
		return true
	}
	tip, ok := tips[name]
	if !ok {
		return false
	}
	if f.Author != "" && !containsFold(tip.Author, f.Author) && !containsFold(tip.Email, f.Author) {
		return false
	}
	if f.Message != "" && !containsFold(tip.Subject, f.Message) {
		return false
	}
	when := time.Unix(tip.Unix, 0)
	if !f.Since.IsZero() && when.Before(f.Since.Truncate(time.Minute)) {
		return false
	}
	if !f.Until.IsZero() && when.After(f.Until.Truncate(time.Minute).Add(time.Minute-time.Second)) {
		return false
	}
	return true
}

func (f branchListFilter) matchesLocal(branch repository.Branch, tips map[string]repository.BranchTip) bool {
	if f.Scope == "remote" || f.Remote != "" {
		return false
	}
	if f.Name != "" && !containsFold(branch.Name+" "+branch.DisplayName, f.Name) {
		return false
	}
	upstream := ""
	if branch.UpstreamRemote != "" {
		upstream = branch.UpstreamRemote + "/" + branch.UpstreamBranch
	}
	if f.Upstream != "" && !containsFold(upstream, f.Upstream) {
		return false
	}
	ahead, _ := strconv.Atoi(branch.Ahead)
	behind, _ := strconv.Atoi(branch.Behind)
	switch f.Status {
	case "unpushed":
		if ahead == 0 {
			return false
		}
	case "behind":
		if behind == 0 {
			return false
		}
	case "gone":
		if !branch.UpstreamGone {
			return false
		}
	case "none":
		if upstream != "" {
			return false
		}
	}
	return f.tipMatches(tips, branch.Name)
}

func (f branchListFilter) matchesRemote(entry remoteBranchEntry, tips map[string]repository.BranchTip) bool {
	if f.Scope == "local" || f.Status != "" || f.Upstream != "" {
		return false
	}
	if f.Remote != "" && entry.remote.Name != f.Remote {
		return false
	}
	if f.Name != "" && !containsFold(entry.ref(), f.Name) {
		return false
	}
	return f.tipMatches(tips, entry.ref())
}

// summary says what the filter narrows to, for the chip under the title.
func (f branchListFilter) summary() string {
	var parts []string
	add := func(text string) {
		if text != "" {
			parts = append(parts, text)
		}
	}
	add(f.Name)
	switch f.Scope {
	case "local":
		add(tr("Local"))
	case "remote":
		add(tr("Remote"))
	}
	add(f.Remote)
	add(f.Author)
	add(f.Message)
	add(f.Upstream)
	add(branchStatusLabel(f.Status))
	add(commitFilterTimeSummary(repository.CommitFilter{Since: f.Since, Until: f.Until}))
	summary := strings.Join(parts, " · ")
	if runes := []rune(summary); len(runes) > 44 {
		return string(runes[:43]) + "…"
	}
	return summary
}

func branchStatusLabel(status string) string {
	switch status {
	case "unpushed":
		return tr("Unpushed commits")
	case "behind":
		return tr("Behind upstream")
	case "gone":
		return tr("Upstream gone")
	case "none":
		return tr("No upstream")
	}
	return ""
}

// openBranchListFilter shows the modal on the filter that is applied.
func (a *app) openBranchListFilter() {
	a.branchListDraft = a.branchListFilterApplied
	a.branchListFilterOpen = true
	a.loadCommitAuthors()
	a.requestBranchTips(false)
}

func (a *app) closeBranchListFilter() { a.branchListFilterOpen = false }

// applyBranchListFilter narrows the list to the draft and closes the modal.
func (a *app) applyBranchListFilter() {
	a.setBranchListFilter(a.branchListDraft)
	a.branchListFilterOpen = false
}

func (a *app) clearBranchListFilter() {
	a.branchListDraft = branchListFilter{}
	a.setBranchListFilter(branchListFilter{})
}

func (a *app) setBranchListFilter(filter branchListFilter) {
	a.branchListFilterApplied = filter
	a.branchRowsVersion++
	if filter.usesTips() {
		a.requestBranchTips(false)
	}
	a.syncBranchRow()
	a.resetBranchCommits()
}

// requestBranchTips reads the branches' tips in the background, once for the
// snapshot on screen unless force asks again. The list rows are made again
// when they arrive.
func (a *app) requestBranchTips(force bool) {
	if a.session == nil || a.branchTipsLoading {
		return
	}
	if !force && a.branchTips != nil && a.branchTipsSeq == a.snapshotSeq {
		return
	}
	reader, ok := a.session.(repository.BranchTipsSession)
	if !ok {
		a.branchTipsError = tr("This repository cannot list its branch tips.")
		return
	}
	a.branchTipsLoading, a.branchTipsError = true, ""
	a.branchTipsToken++
	token, seq, generation := a.branchTipsToken, a.snapshotSeq, a.generation
	ctx := a.repositoryWork.Context()
	go func() {
		defer a.recoverBackground()
		tips, err := reader.BranchTips(ctx)
		a.updateChanged(func() bool {
			if generation != a.generation || token != a.branchTipsToken {
				return false
			}
			a.branchTipsLoading = false
			if err != nil {
				a.branchTipsError = safeError(err)
				return true
			}
			a.branchTips, a.branchTipsSeq = tips, seq
			a.branchRowsVersion++
			return true
		})
	}()
}

// ensureBranchTips reads the tips the applied filter depends on, when they are
// missing or belong to an older snapshot.
func (a *app) ensureBranchTips() {
	if a.branchListFilterApplied.usesTips() || a.branchSortKey() == branchSortRecent {
		a.requestBranchTips(false)
	}
}

// branchListFilterModal is the filter's dialog, in the commit filter's form.
func (a *app) branchListFilterModal() {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_branch_filter.go
}

// filterField is one captioned field of the dialog.
func filterField(theme *ui.Theme, icon *ui.SVG, caption string, content func()) {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_branch_filter.go
}

// filterChoice builds a select over fixed choices, value/label pairs, the first
// of which is the empty value.
func filterChoice(theme *ui.Theme, value *string, label string, choices [][2]string) {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_branch_filter.go
}

func (a *app) branchListFilterBody(theme *ui.Theme, draft *branchListFilter) {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_branch_filter.go
}

// branchListFilterFooter says how many branches match, and offers the actions.
func (a *app) branchListFilterFooter(theme *ui.Theme) {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_branch_filter.go
}
