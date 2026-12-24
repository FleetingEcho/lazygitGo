package forge

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
)

// ActionKind names something a user can do to a change request.
type ActionKind string

const (
	ActionMerge       ActionKind = "merge"
	ActionClose       ActionKind = "close"
	ActionReopen      ActionKind = "reopen"
	ActionReady       ActionKind = "ready"
	ActionDraft       ActionKind = "draft"
	ActionApprove     ActionKind = "approve"
	ActionComment     ActionKind = "comment"
	ActionReply       ActionKind = "reply"
	ActionLineComment ActionKind = "line-comment"
	ActionResolve     ActionKind = "resolve"
	// ActionAutoMerge has the server merge once what it waits for is done, and
	// ActionCancelAutoMerge takes that back.
	ActionAutoMerge       ActionKind = "auto-merge"
	ActionCancelAutoMerge ActionKind = "cancel-auto-merge"
)

type MergeMethod string

const (
	// MergeCommit keeps the branch's commits. How they land (a merge commit or
	// a fast-forward) is the project's setting on GitLab.
	MergeCommit MergeMethod = "merge"
	MergeSquash MergeMethod = "squash"
	MergeRebase MergeMethod = "rebase"
)

// Why an action cannot run now. The values are English UI text, so the app
// translates them like any other string.
const (
	BlockedDraft       = "Mark it as ready before merging"
	BlockedConflicts   = "Resolve the conflicts with the target branch first"
	BlockedChecking    = "The server is still checking whether this can merge. Refresh in a moment"
	BlockedBehind      = "Update the branch from its target first"
	BlockedRules       = "The target branch's rules do not allow this merge yet"
	BlockedPipeline    = "The pipeline has to succeed first"
	BlockedDiscussions = "Resolve all discussions first"
	BlockedApprovals   = "More approvals are required"
	BlockedChanges     = "A reviewer has requested changes"
	BlockedOwnRequest  = "You cannot approve your own request"
	BlockedApproved    = "You have already approved this"
	BlockedNoApproval  = "You are not allowed to approve this"
)

// Offer is an action the signed-in account may take on a request. Blocked is
// empty when it can run now, else why it cannot.
type Offer struct {
	Kind    ActionKind
	Blocked string
}

// Standing is what can be done to one request right now. A provider this app
// cannot write to has no offers.
type Standing struct {
	Offers []Offer
	// Methods are the ways of merging the project allows, the default first.
	Methods []MergeMethod
	// FastForward says MergeCommit moves the target without a merge commit.
	FastForward bool
	// CanDeleteBranch says a merge may also delete the source branch;
	// DeleteBranch is the project's default for it.
	CanDeleteBranch bool
	DeleteBranch    bool
	// Head is the source commit this standing was read at. A merge or an
	// approval names it, so the server refuses if the branch has moved.
	Head string
	// Viewer is the account the token belongs to, as comments name their
	// authors; empty when unknown.
	Viewer string
	// ViewerAvatar is their picture; empty when the host gives none.
	ViewerAvatar string
	// ServerMerges says the server decides how a merge lands and writes its
	// own commit, so there is no method or message to choose.
	ServerMerges bool
	// CanRerun says the account may run the request's checks again.
	CanRerun bool
	// AutoMerging says the server merges the request by itself later.
	AutoMerging bool
}

// Offer returns the offer of the given kind.
func (s Standing) Offer(kind ActionKind) (Offer, bool) {
	i := slices.IndexFunc(s.Offers, func(o Offer) bool { return o.Kind == kind })
	if i < 0 {
		return Offer{}, false
	}
	return s.Offers[i], true
}

// Action is a change to a request's own state. Review actions (comments,
// approvals) are Mutations.
type Action struct {
	// Kind is ActionMerge, ActionAutoMerge, ActionCancelAutoMerge, ActionClose,
	// ActionReopen, ActionReady or ActionDraft.
	Kind   ActionKind
	Method MergeMethod
	// Message is the commit message of a merge; empty keeps the server's.
	Message      string
	DeleteBranch bool
	ExpectedHead string
}

// NewRequest describes a request to open. Source must already be on the server.
type NewRequest struct {
	Source, Target string
	Title, Body    string
	Draft          bool
}

// CreateOptions is what a new request starts from.
type CreateOptions struct {
	DefaultTarget string
}

// ErrBranchNotDeleted wraps a failure that came after a successful merge.
var ErrBranchNotDeleted = errors.New("merged, but the source branch was not deleted")

// ErrNothingToWaitFor is a request to merge later that would merge now: the
// checks ended between the question and the answer.
var ErrNothingToWaitFor = errors.New("The checks have finished meanwhile. Look at the result, then merge")

// adapter is one provider's way of writing. Everything provider specific about
// changing a request lives behind it.
type adapter interface {
	standing(context.Context, ChangeRequest) (Standing, error)
	perform(context.Context, ChangeRequest, Action) error
	createOptions(context.Context) (CreateOptions, error)
	create(context.Context, NewRequest) (ChangeRequest, error)
}

// writable lists the providers this app can change requests on.
func writable(provider Provider) bool {
	return provider == GitHub || provider == GitLab || provider == Gitea || provider == Gerrit
}

// CanWrite says the app has the write side of a provider.
func CanWrite(provider Provider) bool { return writable(provider) }

// CanCreate says the app can also open a request there. A Gerrit change is
// opened by pushing, not through its API.
func CanCreate(provider Provider) bool { return writable(provider) && provider != Gerrit }

var errNoWrite = errors.New("this hosting service is read-only in this app")

func (c *cliClient) adapter(ctx context.Context) (adapter, string, error) {
	if c == nil || c.runner == nil {
		return nil, "", errors.New("forge command runner is unavailable")
	}
	tool, err := c.runner.PullRequestTool(ctx)
	if err != nil {
		return nil, "", err
	}
	switch tool {
	case "gh":
		return githubAdapter{c}, tool, nil
	case "glab":
		return gitlabAdapter{c}, tool, nil
	case giteaTool:
		return giteaAdapter{c}, tool, nil
	case gerritTool:
		return gerritAdapter{c}, tool, nil
	}
	return nil, tool, errNoWrite
}

func (c *cliClient) requestAdapter(ctx context.Context, request ChangeRequest) (adapter, error) {
	if request.Number <= 0 {
		return nil, errors.New("change request number is required")
	}
	a, tool, err := c.adapter(ctx)
	if err != nil {
		return nil, err
	}
	if !providerMatchesTool(request.Provider, tool) {
		return nil, errors.New("change request provider does not match repository")
	}
	return a, nil
}

func (c *cliClient) Standing(ctx context.Context, request ChangeRequest) (Standing, error) {
	a, err := c.requestAdapter(ctx, request)
	if errors.Is(err, errNoWrite) {
		return Standing{}, nil
	}
	if err != nil {
		return Standing{}, err
	}
	return a.standing(ctx, request)
}

func (c *cliClient) Perform(ctx context.Context, request ChangeRequest, action Action) error {
	switch action.Kind {
	case ActionMerge, ActionAutoMerge:
		if action.ExpectedHead == "" {
			return errors.New("the commit being merged is unknown; refresh the request")
		}
		if !slices.Contains([]MergeMethod{MergeCommit, MergeSquash, MergeRebase}, action.Method) {
			return fmt.Errorf("unsupported merge method %q", action.Method)
		}
		action.Message = strings.TrimSpace(action.Message)
	case ActionClose, ActionReopen, ActionReady, ActionDraft, ActionCancelAutoMerge:
	default:
		return fmt.Errorf("unsupported action %q", action.Kind)
	}
	a, err := c.requestAdapter(ctx, request)
	if err != nil {
		return err
	}
	return explainAccess(request.Provider, a.perform(ctx, request, action))
}

func (c *cliClient) CreateOptions(ctx context.Context) (CreateOptions, error) {
	a, _, err := c.adapter(ctx)
	if err != nil {
		return CreateOptions{}, err
	}
	return a.createOptions(ctx)
}

func (c *cliClient) Create(ctx context.Context, request NewRequest) (ChangeRequest, error) {
	request.Title = strings.TrimSpace(request.Title)
	request.Body = strings.TrimSpace(request.Body)
	switch {
	case request.Title == "":
		return ChangeRequest{}, errors.New("a title is required")
	case request.Source == "" || request.Target == "":
		return ChangeRequest{}, errors.New("source and target branches are required")
	case request.Source == request.Target:
		return ChangeRequest{}, errors.New("source and target must be different branches")
	}
	a, _, err := c.adapter(ctx)
	if err != nil {
		return ChangeRequest{}, err
	}
	created, err := a.create(ctx, request)
	tool, _ := c.runner.PullRequestTool(ctx)
	providers := map[string]Provider{"gh": GitHub, "glab": GitLab, giteaTool: Gitea}
	return created, explainAccess(providers[tool], err)
}

// run sends one call and decodes its JSON answer into out, when out is not nil.
func (c *cliClient) run(ctx context.Context, tool string, args []string, out any) error {
	output, err := c.runner.RunHostingCommand(ctx, tool, args)
	if err != nil {
		return err
	}
	if out == nil {
		return nil
	}
	if err := json.Unmarshal([]byte(output), out); err != nil {
		return fmt.Errorf("decode the hosting server's answer: %w", err)
	}
	return nil
}
