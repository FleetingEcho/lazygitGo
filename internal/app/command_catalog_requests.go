package app

import (
	"slices"

	"github.com/FleetingEcho/lazygitGo/internal/forge"
	"github.com/egoist/mygo/ui"
)

// requestCommandSpecs put the Pull Request and Issues pages' buttons in the
// palette. What changes a request acts on the chosen one, so it needs the page
// that shows which one that is.
func requestCommandSpecs() []commandSpec {
	command := func(id commandID, label, detail string, keywords []string, glyph *ui.SVG, section int, need func(*app) string, run func(*app)) commandSpec {
		return commandSpec{
			ID: id, Label: label, Detail: detail, Keywords: keywords, Group: commandGroupRepository, Glyph: glyph,
			Resolve: func(ctx commandContext) commandState {
				state := repositoryState(ctx)
				if !state.Enabled {
					return state
				}
				if !ctx.App.sectionVisible(section) {
					return commandState{}
				}
				reason := need(ctx.App)
				switch reason {
				case "":
					return state
				case openRequestsFirst:
					state.FixID, state.FixLabel = "workspace/pull-requests", "Open Pull Request"
				case openIssuesFirst:
					state.FixID, state.FixLabel = "workspace/issues", "Open Issues"
				}
				state.Enabled, state.DisabledReason, state.ContextScore = false, reason, 0
				return state
			},
			Run: func(ctx commandContext) { run(ctx.App) },
		}
	}
	words := func(more ...string) []string {
		return append([]string{"pull request", "merge request", "pr", "mr", "github", "gitlab"}, more...)
	}
	// offered needs the server to allow the action on the chosen request.
	offered := func(kind forge.ActionKind) func(*app) string {
		return func(a *app) string {
			if reason := a.needsChosenRequest(); reason != "" {
				return reason
			}
			cr := &a.changeRequests
			offer, ok := a.requestOffer(kind)
			switch {
			case cr.standing == nil && cr.standingPending:
				return "Wait for the request to load"
			case !ok:
				return "This is not available for the chosen request"
			case cr.mutationBusy:
				return "Wait for the current repository action to finish"
			}
			return offer.Blocked
		}
	}
	chosen := func(run func(*app, forge.ChangeRequest)) func(*app) {
		return func(a *app) {
			if item, ok := a.selectedChangeRequest(); ok {
				run(a, item)
			}
		}
	}
	rerun := func(able func([]forge.Check) bool) func(*app) string {
		return func(a *app) string {
			if reason := a.needsRequestChecks(); reason != "" {
				return reason
			}
			item, _ := a.selectedChangeRequest()
			switch {
			case !a.canRerunChecks(item) || !able(a.changeRequests.detail.Checks):
				return "No check of the chosen request can be re-run"
			case a.changeRequests.rerunBusy:
				return "Wait for the current repository action to finish"
			}
			return ""
		}
	}
	return []commandSpec{
		command("requests/new", "New pull request", "Open a pull or merge request for the current branch",
			words("create", "open", "new"), pullRequestIcon, sectionPullRequests, (*app).newRequestProblem, (*app).startNewRequest),
		command("requests/push-for-review", "Push for review", "Push the new commits to Gerrit as changes",
			[]string{"gerrit", "review", "push", "change"}, pushIcon, sectionPullRequests, func(a *app) string {
				if !a.canPushForReview() {
					return "Only a Gerrit project takes changes this way"
				}
				return ""
			}, (*app).openReviewPush),
		command("requests/merge", "Merge pull request", "Merge the chosen request, after choosing how",
			words("merge", "squash", "rebase", "land"), mergeIcon, sectionPullRequests, offered(forge.ActionMerge), chosen((*app).confirmMergeRequest)),
		command("requests/auto-merge", "Merge pull request automatically", "Have the server merge the chosen request once its checks pass",
			words("merge", "auto", "automatic", "checks", "queue"), mergeIcon, sectionPullRequests, offered(forge.ActionAutoMerge), chosen((*app).confirmAutoMergeRequest)),
		command("requests/cancel-auto-merge", "Cancel automatic merge", "Keep the server from merging the chosen request by itself",
			words("merge", "auto", "automatic", "stop"), closeIcon, sectionPullRequests, offered(forge.ActionCancelAutoMerge), chosen((*app).cancelAutoMergeRequest)),
		command("requests/approve", "Approve pull request", "Approve the chosen request, after a confirmation",
			words("approve", "review", "accept", "lgtm"), menuCheckIcon, sectionPullRequests, offered(forge.ActionApprove), chosen((*app).confirmApproveRequest)),
		command("requests/ready", "Mark pull request as ready", "Take the chosen request out of draft",
			words("ready", "draft", "review"), pullRequestIcon, sectionPullRequests, offered(forge.ActionReady), chosen((*app).confirmReadyRequest)),
		command("requests/draft", "Convert pull request to draft", "Keep the chosen request from being merged for now",
			words("draft", "wip"), requestDraftIcon, sectionPullRequests, offered(forge.ActionDraft), chosen((*app).confirmDraftRequest)),
		command("requests/close", "Close pull request", "Close the chosen request without merging it",
			words("close", "decline", "abandon"), closeIcon, sectionPullRequests, offered(forge.ActionClose), chosen((*app).confirmCloseRequest)),
		command("requests/reopen", "Reopen pull request", "Open the chosen request again",
			words("reopen", "restore"), pullRequestIcon, sectionPullRequests, offered(forge.ActionReopen), chosen((*app).confirmReopenRequest)),
		command("requests/check-log", "View CI log", "Show the log of the chosen request's first failed check, or of its first one",
			words("ci", "check", "log", "pipeline", "actions", "build", "failed"), logIcon, sectionPullRequests, func(a *app) string {
				if reason := a.needsRequestChecks(); reason != "" {
					return reason
				}
				if _, ok := a.worstCheckWithLog(); !ok {
					return "No check of the chosen request has a log to read"
				}
				return ""
			}, func(a *app) {
				if check, ok := a.worstCheckWithLog(); ok {
					a.openCheckLog(check)
				}
			}),
		command("requests/rerun-failed", "Re-run failed checks", "Run only the checks that failed again",
			words("ci", "check", "retry", "pipeline", "actions", "rerun"), refreshIcon, sectionPullRequests, rerun(forge.CanRerunFailed),
			chosen(func(a *app, item forge.ChangeRequest) {
				a.confirmRerun(item, a.changeRequests.detail.Checks, forge.CheckRerunFailed)
			})),
		command("requests/rerun-all", "Re-run all checks", "Run every check again",
			words("ci", "check", "retry", "pipeline", "actions", "rerun"), refreshIcon, sectionPullRequests, rerun(forge.CanRerunAll),
			chosen(func(a *app, item forge.ChangeRequest) {
				a.confirmRerun(item, a.changeRequests.detail.Checks, forge.CheckRerunAll)
			})),
		command("repository/publish", "Create a repository online", "Create it on GitHub, GitLab or Gitea for this one, and push to it",
			[]string{"publish", "create", "new", "repository", "remote", "github", "gitlab", "gitea", "forgejo", "upload"}, pushIcon, sectionBranches, func(a *app) string {
				switch {
				case !a.canPublishRepository():
					return "This repository cannot be changed here"
				case a.actionBusy:
					return "Wait for the current repository action to finish"
				}
				return ""
			}, (*app).openPublishRepository),
		command("issues/new", "New issue", "Open a new issue in this project",
			[]string{"issue", "bug", "ticket", "create", "new", "github", "gitlab"}, issueIcon, sectionIssues, func(a *app) string {
				st := &a.issues
				switch {
				case !st.loaded && !st.loading:
					return openIssuesFirst
				case st.loading:
					return "Wait for the issues to load"
				case st.unsupported || st.err != "" || !a.canWriteIssues():
					return "Issues cannot be written here"
				}
				return ""
			}, func(a *app) {
				a.setWorkspaceTab(sectionIssues)
				a.openNewIssue()
			}),
	}
}

const (
	openRequestsFirst = "Open the Pull Request page first"
	openIssuesFirst   = "Open the Issues page first"
)

// needsChosenRequest says why there is no request on screen to act on, or "".
func (a *app) needsChosenRequest() string {
	if a.workspaceTab != sectionPullRequests {
		return openRequestsFirst
	}
	if _, ok := a.selectedChangeRequest(); !ok {
		return "Choose a request first"
	}
	return ""
}

func (a *app) needsRequestChecks() string {
	if reason := a.needsChosenRequest(); reason != "" {
		return reason
	}
	if a.changeRequests.detail == nil {
		return "Wait for the request to load"
	}
	return ""
}

// worstCheckWithLog is the check to read first: a failed one, then a running one.
func (a *app) worstCheckWithLog() (forge.Check, bool) {
	if a.changeRequests.detail == nil {
		return forge.Check{}, false
	}
	checks := slices.DeleteFunc(slices.Clone(a.changeRequests.detail.Checks), func(check forge.Check) bool { return !check.Can(forge.CheckLog) })
	if len(checks) == 0 {
		return forge.Check{}, false
	}
	return slices.MinFunc(checks, func(x, y forge.Check) int { return checkRank(x) - checkRank(y) }), true
}

// newRequestProblem says why no request can be started here, or "". Which
// server it is, and so how one is started, is known once the page was read.
func (a *app) newRequestProblem() string {
	if a.jjMode() {
		return ""
	}
	create, _ := a.changeRequestToolbarURLs()
	switch {
	case a.gerritProject():
		return "Use Push for review in a Gerrit project"
	case a.changeRequests.provider == "":
		return openRequestsFirst
	case a.requestCreateInApp():
		if a.changeRequests.creating {
			return "Wait for the current repository action to finish"
		}
	case create == "" || a.openExternalURL == nil || !a.canMutateGitWorkspace():
		return "This project has no page to create a request on"
	}
	return ""
}

// startNewRequest does what the page's New pull request button does here: the
// app's own form, jj's, or the server's page.
func (a *app) startNewRequest() {
	switch {
	case a.jjMode():
		a.openJJRequestForm()
	case a.requestCreateInApp():
		a.openNewRequest()
	default:
		if create, _ := a.changeRequestToolbarURLs(); create != "" && a.openExternalURL != nil {
			a.openExternalURL(create)
		}
	}
}

// openingCommandSpecs open a repository from anywhere, on the Home tab, whose
// buttons they are: the tab in front keeps its own.
func openingCommandSpecs() []commandSpec {
	onHome := func(run func(*app)) func(commandContext) {
		return func(ctx commandContext) {
			ctx.Shell.request(func() {
				ctx.Shell.showHome()
				if page := ctx.Shell.activeTab(); page.isHome() {
					run(page.app)
				}
			})
		}
	}
	return []commandSpec{
		{ID: "repository/open-folder", Label: "Open folder", Detail: "Choose a repository or folder on this computer",
			Keywords: []string{"open", "folder", "repository", "browse", "directory"}, Group: commandGroupApplication, Glyph: folderIcon,
			Resolve: shellState, Run: onHome((*app).browse)},
		{ID: "repository/clone", Label: "Clone repository", Detail: "From a remote Git URL",
			Keywords: []string{"clone", "download", "url", "github", "gitlab"}, Group: commandGroupApplication, Glyph: downloadIcon,
			Resolve: shellState, Run: onHome((*app).openCloneForm)},
		{ID: "repository/clone-from-account", Label: "Clone from your account", Detail: "Choose one of your GitHub, GitLab or Gitea repositories",
			Keywords: []string{"clone", "github", "gitlab", "gitea", "forgejo", "account", "my repositories", "list"}, Group: commandGroupApplication, Glyph: downloadIcon,
			Resolve: shellState, Run: onHome(func(a *app) {
				a.openCloneForm()
				a.openClonePicker()
			})},
		{ID: "requests/inbox", Label: "Pull request inbox", Detail: "Open requests from all your repositories",
			Keywords: []string{"inbox", "pull request", "merge request", "review", "assigned", "mine", "github", "gitlab", "gitea"}, Group: commandGroupApplication, Glyph: inboxIcon,
			Resolve: shellState, Run: func(ctx commandContext) {
				if ctx.App != nil {
					ctx.App.openRequestInbox()
				}
			}},
		{ID: "repository/open-remote", Label: "Open a repository over SSH or in a container", Detail: "Connect to a remote workspace",
			Keywords: []string{"ssh", "remote", "docker", "podman", "container", "server", "host"}, Group: commandGroupApplication, Glyph: remotesIcon,
			Resolve: shellState, Run: onHome((*app).openRemotePicker)},
	}
}
