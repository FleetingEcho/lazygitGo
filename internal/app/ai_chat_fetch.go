package app

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/aichat"
)

// A chat can offer to fetch a repository. As with the language servers, the model
// only proposes: nothing goes to a server until the user has pressed the button, and
// then it is the Fetch of the toolbar. There is no such button for a pull or a push.

const (
	aiFetchTool = "fetch_repository"
	// aiFetched is that the button of a fetch has done its work.
	aiFetched = "\x01"
)

func aiFetchAction() agentAction {
	return agentAction{
		name: aiFetchTool, limit: 15 * time.Minute, run: fetchRepositoryAction,
		help: "Offer to fetch a repository from all its remotes, as Fetch in the toolbar does. It puts a button into the chat, and nothing is fetched until the user presses it. Use it when the user asks for a fetch, or when an answer depends on what is new on the server. It does not pull, merge or push, and nothing else here does.",
		input: agentInput(nil, map[string]any{
			"repo": agentText("The full path of the repository, which has to be open."),
		}),
	}
}

func fetchRepositoryAction(c *agentCall) (any, error) {
	var args aiRepoArgs
	if err := c.read(&args); err != nil {
		return nil, err
	}
	// The button is pressed later, when another tab may be in front.
	if strings.TrimSpace(args.Repo) == "" {
		return nil, agentFail("invalid_params", "give the full path of the repository as repo; find_repositories has it")
	}
	target, err := c.openTarget(args.Repo)
	if err != nil {
		return nil, err
	}
	a := target.tab.app
	var run *fetchRun
	if err := c.onMain(func() error {
		switch {
		case !a.canFetchAndTag():
			return agentFail("unsupported", "%s", tr("This repository is read-only here."))
		case len(a.snapshot.Remotes) == 0 && !a.repositoryDetailsLoading:
			return agentFail("unsupported", "%s", tr("This repository has no remote to fetch from."))
		case !c.pressed:
			return nil
		case a.fetching != nil:
			return agentFail("busy", "%s", tr("A fetch is already running. Cancel it to start another."))
		case a.actionBusy:
			return agentFail("busy", "%s", tr("Wait for the current repository action to finish"))
		}
		a.beginFetch()
		if run = a.fetching; run == nil {
			return agentFail("failed", "%s", tr("Fetch failed."))
		}
		c.shell.invalidate()
		return nil
	}); err != nil {
		return nil, err
	}
	if !c.pressed {
		return aiOffered, nil
	}
	gone := a.repositoryWork.Context()
	return "Done.", c.until(func() (bool, error) {
		switch {
		case gone.Err() != nil:
			return false, context.Canceled // The repository was closed.
		case a.fetching == run || a.actionBusy:
			return false, nil
		case run.byUser.Load():
			return false, context.Canceled
		}
		if why := a.fetchFailure(); why != "" {
			return false, agentFail("failed", "%s", why)
		}
		return true, nil
	})
}

// aiFetchOffer is which repository the button fetches, and what it leaves alone.
func (sh *shell) aiFetchOffer(chat *aiChat, call aichat.Call) (name, scope string) {
	var args aiRepoArgs
	action, _ := aiActionByName(aiFetchTool)
	_ = readAgentArguments(aiArguments(action, chat, call.Arguments), &args)
	if name = aiShown(args.Repo); name != "" {
		name = repoName(name)
	}
	// A fetch of jj may move bookmarks that follow a remote.
	if tab := sh.tabForPath(namedPath(args.Repo), nil); tab != nil && tab.app.jjMode() {
		return name, ""
	}
	return name, tr("Your files and your own branches stay as they are")
}

// aiBranchesTool lists the branches, and says how old what it knows of the server
// may be: a fetch by the button is not in the chat otherwise.
func aiBranchesTool(c *agentCall) (any, error) {
	found, err := aiReadBranches(c)
	text, plain := found.(string)
	if err != nil || !plain {
		return found, err
	}
	var args aiRepoArgs
	if err := c.read(&args); err != nil {
		return nil, err
	}
	target, err := c.openTarget(args.Repo)
	if err != nil {
		return nil, err
	}
	fetched := time.Time{}
	if err := c.onMain(func() error { fetched = target.tab.app.lastFetched; return nil }); err != nil {
		return nil, err
	}
	if !fetched.IsZero() {
		text += "\n(lazygitGo last fetched all remotes at " + fetched.Format(time.RFC3339) + ".)"
	}
	return text, nil
}

// aiOfferEnded is what the button says after it was pressed.
func aiOfferEnded(name string, err error) string {
	switch {
	case err == nil && name == aiFetchTool:
		return aiFetched
	case err == nil || errors.Is(err, context.Canceled):
		return ""
	}
	return asAgentError(err).Message
}
