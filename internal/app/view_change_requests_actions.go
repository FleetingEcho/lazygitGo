package app

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/forge"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// A server works out whether a request can merge after it changes; these many
// more reads are made while it says it is still checking.
const changeRequestCheckingReads = 3

var changeRequestCheckingPause = 2 * time.Second

// loadChangeRequestStanding reads what can be done to a request. It is never
// cached: whether it can merge changes with every push and check.
func (a *app) loadChangeRequestStanding(item forge.ChangeRequest, client forge.Client, keep bool) {
	cr := &a.changeRequests
	cr.standingPending = false
	// The answer for the request being read again replaces the one held.
	if !keep {
		cr.standing, cr.standingErr = nil, ""
	}
	if !forge.CanWrite(item.Provider) || cr.readOnly || !a.canMutateGitWorkspace() {
		return
	}
	cr.standingPending = true
	token, generation := cr.detailToken, a.generation
	ctx := a.changeRequestWorkContext()
	go func() {
		defer a.recoverBackground()
		for read := 0; ; read++ {
			standing, err := client.Standing(ctx, item)
			if ctx.Err() != nil {
				return
			}
			current := make(chan bool, 1)
			a.updateChanged(func() bool {
				ok := token == a.changeRequests.detailToken && generation == a.generation
				current <- ok
				if !ok {
					return false
				}
				a.changeRequests.standingPending = false
				if err != nil {
					a.changeRequests.standingErr = safeError(err)
				} else {
					a.changeRequests.standing, a.changeRequests.standingErr = &standing, ""
					if standing.Viewer != "" {
						a.changeRequests.viewer, a.changeRequests.viewerAvatar = standing.Viewer, standing.ViewerAvatar
					}
				}
				return true
			})
			merge, _ := standing.Offer(forge.ActionMerge)
			if err != nil || merge.Blocked != forge.BlockedChecking || read >= changeRequestCheckingReads {
				return
			}
			select {
			case ok := <-current:
				if !ok {
					return
				}
			case <-ctx.Done():
				return
			}
			select {
			case <-time.After(changeRequestCheckingPause):
			case <-ctx.Done():
				return
			}
		}
	}()
}

// requestOffer is what the selected request's standing says about an action.
func (a *app) requestOffer(kind forge.ActionKind) (forge.Offer, bool) {
	if a.changeRequests.standing == nil || a.requestReadOnly() {
		return forge.Offer{}, false
	}
	return a.changeRequests.standing.Offer(kind)
}

// changeRequestActions is the card's row of buttons that change the request.
func (a *app) changeRequestActions(item forge.ChangeRequest) {
	merge, canMerge := a.requestOffer(forge.ActionMerge)
	approve, canApprove := a.requestOffer(forge.ActionApprove)
	_, canReady := a.requestOffer(forge.ActionReady)
	_, canDraft := a.requestOffer(forge.ActionDraft)
	_, canClose := a.requestOffer(forge.ActionClose)
	_, canReopen := a.requestOffer(forge.ActionReopen)
	_, canAuto := a.requestOffer(forge.ActionAutoMerge)
	_, canCancelAuto := a.requestOffer(forge.ActionCancelAutoMerge)
	busy := liveBool(func() bool { return a.changeRequests.mutationBusy })
	// Where nobody approves their own request, the button would never work.
	canApprove = canApprove && approve.Blocked != forge.BlockedOwnRequest
	if canMerge {
		button := navPrimaryButton(tr("Merge…")).
			Disabled(liveBool(func() bool { return a.changeRequests.mutationBusy || merge.Blocked != "" })).
			OnClick(handler(func() { a.confirmMergeRequest(item) }))
		if merge.Blocked != "" {
			button.Tooltip(tr(merge.Blocked))
		}
	}
	if canAuto {
		navButton(tr("Auto-merge…")).Tooltip(tr("Have the server merge it once the required checks pass")).
			Disabled(busy).OnClick(handler(func() { a.confirmAutoMergeRequest(item) }))
	}
	if canCancelAuto {
		navButton(tr("Cancel auto-merge")).Tooltip(tr("Keep the server from merging the chosen request by itself")).
			Disabled(busy).OnClick(handler(func() { a.cancelAutoMergeRequest(item) }))
	}
	if canApprove {
		button := navButton(tr("Approve")).
			Disabled(liveBool(func() bool { return a.changeRequests.mutationBusy || approve.Blocked != "" })).
			OnClick(handler(a.approveRequest))
		if approve.Blocked != "" {
			button.Tooltip(tr(approve.Blocked))
		}
	}
	if canReopen {
		navButton(tr("Reopen request")).OnClick(handler(func() { a.confirmReopenRequest(item) }))
	}
	ui.Spacer()
	// A draft's way to ready is beside the check that says it is one.
	if canReady && !item.Draft {
		navButton(tr("Ready for review")).OnClick(handler(func() { a.confirmReadyRequest(item) }))
	}
	if canDraft {
		navButton(tr("Convert to draft")).OnClick(handler(func() { a.confirmDraftRequest(item) }))
	}
	if canClose {
		navButton(tr("Close request")).OnClick(handler(func() { a.confirmCloseRequest(item) }))
	}
}

// confirmRequestState asks before a change of the request's own state.
func (a *app) confirmRequestState(item forge.ChangeRequest, title, detail string, kind forge.ActionKind, done string) {
	a.askConfirm(confirmRequest{
		title:        title,
		message:      requestNumberText(item) + " " + item.Title,
		detail:       detail,
		confirmLabel: title,
		run:          func() { a.beginChangeRequestAction(item, forge.Action{Kind: kind}, done) },
	})
}

func (a *app) confirmReopenRequest(item forge.ChangeRequest) {
	a.confirmRequestState(item, "Reopen request", "It is open for review and merging again.", forge.ActionReopen, "Reopened the request")
}

func (a *app) confirmDraftRequest(item forge.ChangeRequest) {
	a.confirmRequestState(item, "Convert to draft", "It cannot be merged until it is marked as ready again.", forge.ActionDraft, "Converted to draft")
}

func (a *app) approveRequest() {
	a.beginChangeRequestMutation(forge.Mutation{Kind: forge.MutationApprove, HeadSHA: a.requestHead()})
}

// confirmApproveRequest asks first, for the palette: unlike the button, its row
// does not stand beside the request it approves.
func (a *app) confirmApproveRequest(item forge.ChangeRequest) {
	key, head := changeRequestKey(item), a.requestHead()
	a.askConfirm(confirmRequest{
		title:        "Approve pull request",
		message:      requestNumberText(item) + " " + item.Title,
		detail:       "Your approval is posted to the server.",
		confirmLabel: "Approve",
		run: func() {
			// Only what was on screen when it was asked is approved.
			if now, ok := a.selectedChangeRequest(); ok && changeRequestKey(now) == key && a.requestHead() == head {
				a.approveRequest()
			}
		},
	})
}

func (a *app) confirmReadyRequest(item forge.ChangeRequest) {
	a.confirmRequestState(item, "Mark as ready", "Reviewers can merge it from then on.", forge.ActionReady, "Marked as ready for review")
}

// requestHead is the commit the reader is looking at: the loaded detail's,
// which the diff shows, else the standing's.
func (a *app) requestHead() string {
	if detail := a.changeRequests.detail; detail != nil && detail.HeadSHA != "" {
		return detail.HeadSHA
	}
	if standing := a.changeRequests.standing; standing != nil {
		return standing.Head
	}
	return ""
}

func (a *app) confirmCloseRequest(item forge.ChangeRequest) {
	a.askConfirm(confirmRequest{
		title:        "Close request",
		message:      requestNumberText(item) + " " + item.Title,
		detail:       "It is closed without merging. You can reopen it later.",
		confirmLabel: "Close request",
		destructive:  true,
		run: func() {
			a.beginChangeRequestAction(item, forge.Action{Kind: forge.ActionClose}, "Closed the request")
		},
	})
}

func mergeMethodChoice(method forge.MergeMethod, fastForward bool) confirmChoice {
	switch method {
	case forge.MergeSquash:
		return confirmChoice{"Squash", "Join the branch's commits into one commit on the target"}
	case forge.MergeRebase:
		return confirmChoice{"Rebase", "Replay the branch's commits onto the target, with no merge commit"}
	}
	if fastForward {
		return confirmChoice{"Fast-forward", "Move the target branch to these commits"}
	}
	return confirmChoice{"Merge commit", "Keep the branch's commits and join them with a merge commit"}
}

func (a *app) confirmMergeRequest(item forge.ChangeRequest) {
	a.confirmMergeRequestAs(item, forge.ActionMerge)
}

// confirmAutoMergeRequest asks how the server is to merge the request, once
// what it waits for is done.
func (a *app) confirmAutoMergeRequest(item forge.ChangeRequest) {
	a.confirmMergeRequestAs(item, forge.ActionAutoMerge)
}

func (a *app) cancelAutoMergeRequest(item forge.ChangeRequest) {
	a.beginChangeRequestAction(item, forge.Action{Kind: forge.ActionCancelAutoMerge}, "The request will not merge by itself any more")
}

// requestAutoMerging says the server is waiting to merge the chosen request.
func (a *app) requestAutoMerging() bool {
	standing := a.changeRequests.standing
	return standing != nil && standing.AutoMerging
}

func (a *app) confirmMergeRequestAs(item forge.ChangeRequest, kind forge.ActionKind) {
	standing := a.changeRequests.standing
	head := a.requestHead()
	if standing == nil || len(standing.Methods) == 0 || head == "" {
		return
	}
	methods := slices.Clone(standing.Methods)
	choice, message, remove := 0, "", standing.DeleteBranch
	choices := make([]confirmChoice, len(methods))
	for i, method := range methods {
		choices[i] = mergeMethodChoice(method, standing.FastForward)
	}
	// GitHub's waiting merge leaves the branch to the repository's own setting.
	canDelete := standing.CanDeleteBranch
	done := "Merged the request"
	if kind == forge.ActionAutoMerge {
		done = "The server will merge the request by itself"
		canDelete = canDelete && item.Provider != forge.GitHub
	}
	remove = remove && canDelete
	request := confirmRequest{
		title:        trf("Merge %s", changeRequestKind(item.Provider)+" "+requestNumberText(item)),
		message:      item.Title,
		flow:         &confirmFlow{lead: tr("Merging"), source: item.SourceBranch, link: tr("into"), target: item.TargetBranch},
		confirmLabel: "Merge",
		icon:         pullRequestIcon,
		multiline:    true,
		choice:       &choice,
		choices:      choices,
		choiceChips:  true,
		run: func() {
			a.beginChangeRequestAction(item, forge.Action{
				Kind: kind, Method: methods[choice], Message: message,
				DeleteBranch: remove, ExpectedHead: head,
			}, done)
		},
	}
	request.options = func() {
		textArea(bind(&message)).Placeholder(tr("Commit message (optional)")).Label(tr("Commit message (optional)")).
			Style(s.Width(s.Fill), s.MinHeight(70), s.MaxHeight(180))
		if canDelete {
			recordedInput(ui.Checkbox(bind(&remove), trf("Delete branch %s after merging", item.SourceBranch)))
		}
	}
	if kind == forge.ActionAutoMerge {
		request.title = trf("Auto-merge %s", changeRequestKind(item.Provider)+" "+requestNumberText(item))
		request.detail = "The server merges it as soon as the required checks pass. You can cancel until then."
		request.confirmLabel = "Auto-merge"
	}
	if standing.ServerMerges {
		request.flow, request.choice, request.choices, request.options = nil, nil, nil, nil
		request.multiline = false
		request.detail = "The server merges it by the project's submit type."
	}
	a.askConfirm(request)
}

// beginChangeRequestAction changes a request's own state, then reads it again.
// A failure is never retried: after a lost answer the server may have acted.
func (a *app) beginChangeRequestAction(item forge.ChangeRequest, action forge.Action, done string) {
	cr := &a.changeRequests
	if a.session == nil || a.requestReadOnly() || cr.mutationBusy {
		return
	}
	runner, ok := a.session.(forgeCommandSession)
	if !ok {
		return
	}
	cr.mutationToken++
	token, generation := cr.mutationToken, a.generation
	cr.mutationBusy, cr.mutationErr, cr.quiet = true, "", false
	client := forge.NewCLIClient(runner)
	ctx := a.changeRequestWorkContext()
	go func() {
		defer a.recoverBackground()
		ctx, cancel := hostingWriteContext(ctx)
		defer cancel()
		err := client.Perform(ctx, item, action)
		a.updateChanged(func() bool {
			if token != a.changeRequests.mutationToken || generation != a.generation {
				return a.notifyLeftWrite("The request was not changed", requestNumberText(item)+" "+item.Title, err)
			}
			a.changeRequests.mutationBusy = false
			switch {
			case errors.Is(err, forge.ErrBranchNotDeleted):
				a.notify("error", "Merged, but the branch was not deleted", safeError(err))
			case err != nil:
				a.notify("error", "The request was not changed", safeError(err))
			default:
				a.notify("success", done, requestNumberText(item)+" "+item.Title)
			}
			changed := err == nil || errors.Is(err, forge.ErrBranchNotDeleted)
			if changed && action.Kind == forge.ActionMerge && a.canFetchAndTag() && len(a.snapshot.Remotes) > 0 {
				// The target has moved on the server; the graph should show it.
				a.fetchRemotes()
			}
			a.showChangedRequest(item, action.Kind, changed)
			return true
		})
	}()
}

// showChangedRequest updates the row in place, so the request stays on screen,
// and reads it again from the server.
func (a *app) showChangedRequest(item forge.ChangeRequest, kind forge.ActionKind, changed bool) {
	cr := &a.changeRequests
	key := changeRequestKey(item)
	row := slices.IndexFunc(cr.items, func(other forge.ChangeRequest) bool { return changeRequestKey(other) == key })
	a.forgetChangeRequests()
	if row >= 0 && changed {
		items := slices.Clone(cr.items)
		updated := &items[row]
		updated.UpdatedAt = time.Now()
		switch kind {
		case forge.ActionMerge:
			updated.State, updated.EndedAt = forge.StateMerged, updated.UpdatedAt
		case forge.ActionClose:
			updated.State, updated.EndedAt = forge.StateClosed, updated.UpdatedAt
		case forge.ActionReopen:
			updated.State, updated.EndedAt = forge.StateOpen, time.Time{}
		case forge.ActionReady, forge.ActionDraft:
			updated.Draft = kind == forge.ActionDraft
			// GitLab keeps the draft state in the title.
			updated.Title = strings.TrimPrefix(updated.Title, "Draft: ")
			if updated.Draft && updated.Provider == forge.GitLab {
				updated.Title = "Draft: " + updated.Title
			}
		}
		cr.items = items
		cr.countsKey = ""
		a.loadChangeRequestCounts(a.changeRequestQuery())
	}
	if selected, ok := a.selectedChangeRequest(); ok && changeRequestKey(selected) == key {
		a.loadChangeRequestDetail(selected, true)
	}
}

// withCreatedRequest puts a request just opened at the top of a listing that
// does not have it yet, and selects it.
func (a *app) withCreatedRequest(items []forge.ChangeRequest) []forge.ChangeRequest {
	cr := &a.changeRequests
	created := cr.created
	if created == nil || cr.filter != 0 || cr.search != "" || cr.filters.active() > 0 {
		return items
	}
	cr.created = nil
	key := changeRequestKey(*created)
	row := slices.IndexFunc(items, func(item forge.ChangeRequest) bool { return changeRequestKey(item) == key })
	if row < 0 {
		items, row = append([]forge.ChangeRequest{*created}, items...), 0
	}
	cr.selected = row
	return items
}

// newRequestTitle names a new request the way the provider does.
func (a *app) newRequestTitle() string {
	if a.changeRequests.provider == forge.GitLab {
		return "New merge request"
	}
	return "New pull request"
}

// requestCreateInApp says the New pull request button opens the app's own form.
func (a *app) requestCreateInApp() bool {
	cr := &a.changeRequests
	return !a.jjMode() && forge.CanCreate(cr.provider) && !cr.readOnly && a.canMutateGitWorkspace()
}

// newRequestDraft is the form of a request being opened.
type newRequestDraft struct {
	source, target string
	title, body    string
	draft          bool
}

// pushedHead is the current branch's name on its remote, or why a request
// cannot be opened from it yet.
func (a *app) pushedHead() (source, subject, problem string) {
	i := slices.IndexFunc(a.snapshot.Branches, func(b repository.Branch) bool { return b.Head })
	if i < 0 || a.snapshot.Branches[i].DetachedHead {
		return "", "", "Check out a branch to open a request from it."
	}
	branch := a.snapshot.Branches[i]
	switch {
	case branch.UpstreamRemote == "" || branch.UpstreamGone:
		return "", "", "Push this branch first; it is not on the server yet."
	case branch.Ahead != "0":
		return "", "", "Push this branch first; the server does not have all of its commits."
	case branch.UpstreamRemote != a.requestRemoteName():
		return "", "", "This branch is pushed to another remote. Open the request on the web instead."
	}
	return branch.UpstreamBranch, branch.Subject, ""
}

// openNewRequest asks the server for the default target, then shows the form.
func (a *app) openNewRequest() {
	cr := &a.changeRequests
	if a.session == nil || a.confirm != nil || cr.creating || !a.requestCreateInApp() {
		return
	}
	source, subject, problem := a.pushedHead()
	if problem != "" {
		a.askConfirm(confirmRequest{
			title: a.newRequestTitle(), message: problem, confirmLabel: "Push…",
			run: a.confirmPush,
		})
		return
	}
	runner, ok := a.session.(forgeCommandSession)
	if !ok {
		return
	}
	cr.creating = true
	generation := a.generation
	client := forge.NewCLIClient(runner)
	ctx := a.changeRequestWorkContext()
	go func() {
		defer a.recoverBackground()
		options, err := client.CreateOptions(ctx)
		a.updateChanged(func() bool {
			if generation != a.generation {
				return false
			}
			a.changeRequests.creating = false
			if err != nil {
				a.notify("error", "Could not open a new request", safeError(err))
				return true
			}
			a.askNewRequest(client, &newRequestDraft{source: source, target: options.DefaultTarget, title: subject})
			return true
		})
	}()
}

// requestTargets are the branches of the request remote a new request can go
// into, the chosen default first.
func (a *app) requestTargets(draft *newRequestDraft) []string {
	var targets []string
	remote := a.requestRemoteName()
	for _, r := range a.snapshot.Remotes {
		if r.Name != remote {
			continue
		}
		for _, branch := range r.Branches {
			if branch.Name != draft.source && branch.Name != "HEAD" && branch.Name != draft.target {
				targets = append(targets, branch.Name)
			}
		}
	}
	if draft.target != "" && draft.target != draft.source {
		targets = append([]string{draft.target}, targets...)
	}
	return targets
}

func (a *app) askNewRequest(client forge.Client, draft *newRequestDraft) {
	if a.confirm != nil {
		return
	}
	targets := a.requestTargets(draft)
	if !slices.Contains(targets, draft.target) {
		draft.target = ""
		if len(targets) > 0 {
			draft.target = targets[0]
		}
	}
	webURL, _ := a.changeRequestToolbarURLs()
	request := confirmRequest{
		title:        a.newRequestTitle(),
		message:      "Open a request for the commits you have pushed.",
		confirmLabel: "Create",
		settled:      true,
		icon:         pullRequestIcon,
		multiline:    true,
		run:          func() { a.createRequest(client, *draft) },
	}
	incomplete := func() bool { return strings.TrimSpace(draft.title) == "" || draft.target == "" }
	request.disabled = incomplete()
	if webURL != "" && a.openExternalURL != nil {
		request.alternativeLabel = "Open on the web"
		request.alternative = func() { a.openExternalURL(webURL) }
	}
	request.fields = func() {
		// The dialog's button follows what the fields hold.
		check := func() {
			if a.confirm != nil {
				a.confirm.disabled = incomplete()
			}
		}
		muted := s.TextColor(s.Palette.TextMuted)
		ui.Row().Style(s.Gap(6), s.Align(s.Center), s.Wrap(true)).Children(func() {
			ui.Text(tr("From")).Style(muted)
			pillBadge(draft.source).Style(s.SingleLine(true), s.MaxWidth(220), s.MinWidth(0)).Label(draft.source).Tooltip(draft.source)
			ui.Text(tr("into")).Style(muted)
			requestTargetSelect(func() string { return draft.target }, func(v string) { draft.target = v }, targets)
		})
		title := textInput(bindFunc(func() string { return draft.title }, func(v string) { draft.title = v; check() })).
			Placeholder(tr("Title"))
		recordedField(title.Element).Label(tr("Title")).Style(s.Width(s.Fill))
		a.writingBox("new-request", &draft.body, func() string { return "" }, 170, tr("Describe the change"), tr("Description"), false, func() *ui.TextAreaElement {
			field := textArea(bind(&draft.body)).Placeholder(tr("Describe the change using Markdown"))
			field.Label(tr("Description")).Style(s.Width(s.Fill), s.MinHeight(206), s.MaxHeight(206))
			return field
		})
		recordedInput(ui.Checkbox(bind(&draft.draft), tr("Create as draft")))
	}
	a.askConfirm(request)
}

func requestTargetSelect(get func() string, set func(string), targets []string) {
	selects := ui.SelectBase(bindFunc(get, set))
	selects.Trigger.Label(tr("Target branch")).Style(s.MinWidth(160), s.MaxWidth(260), s.Padding(6, 10), s.Gap(8),
		s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
		themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) }))
	recordedInput(selects.Trigger).Children(func() {
		ui.Text(live(get)).Style(s.Grow(1), s.SingleLine(true))
		ui.Icon(chevronDownIcon).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
	})
	window := ui.Current()
	selects.Popup(func(panel ui.Element) {
		panel.Style(s.Padding(4), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border))
		filterPopupList(ui.Untrack(window.Theme), func() {
			for _, target := range targets {
				selects.Item(target).Style(s.Padding(7, 10), s.Hover(s.Background(s.Palette.SurfaceHover))).Children(func() {
					ui.Text(target).Style(s.SingleLine(true))
				})
			}
		})
	})
}

func (a *app) createRequest(client forge.Client, draft newRequestDraft) {
	cr := &a.changeRequests
	if cr.creating || !a.requestCreateInApp() {
		return
	}
	cr.creating = true
	generation := a.generation
	ctx := context.WithoutCancel(a.changeRequestWorkContext())
	uploader := a.uploader()
	go func() {
		defer a.recoverBackground()
		// Its pictures go up first, which a slow line needs time for.
		ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
		defer cancel()
		var created forge.ChangeRequest
		ctx, body, err := a.draftImages.postedBody(ctx, uploader, draft.body)
		if err == nil {
			created, err = client.Create(ctx, forge.NewRequest{
				Source: draft.source, Target: draft.target, Title: draft.title, Body: body, Draft: draft.draft,
			})
		}
		a.updateChanged(func() bool {
			if generation != a.generation {
				return a.notifyLeftWrite("The request was not created", draft.title, err)
			}
			a.changeRequests.creating = false
			lost := errors.Is(err, forge.ErrPicturesNotAttached)
			if err != nil && !lost {
				a.notify("error", "The request was not created", safeError(err))
				// The text is kept: the form opens again with it.
				a.askNewRequest(client, &draft)
				return true
			}
			if lost {
				a.notify("error", "Created, but its pictures were not added", safeError(err))
			} else {
				a.notify("success", "Created the request", requestNumberText(created)+" "+created.Title)
			}
			a.changeRequests.filter = 0
			a.changeRequests.search, a.changeRequests.filters = "", changeRequestFilterValues{}
			a.changeRequests.selected = -1
			a.changeRequests.created = &created
			a.refreshChangeRequests()
			return true
		})
	}()
}
