package forge

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
)

// gerritAdapter writes to Gerrit. Gerrit itself says which actions the account
// may take, so the standing is mostly its "actions" maps. A change is opened by
// pushing to refs/for, so this app does not create one.
type gerritAdapter struct{ c *cliClient }

const gerritReviewLabel = "Code-Review"

type gerritAction struct {
	Enabled bool `json:"enabled"`
}

type gerritActionChange struct {
	gerritChange
	Actions         map[string]gerritAction `json:"actions"`
	PermittedLabels map[string][]string     `json:"permitted_labels"`
	Mergeable       *bool                   `json:"mergeable"`
	Unresolved      int                     `json:"unresolved_comment_count"`
}

func gerritChangePath(number int) string { return "changes/" + strconv.Itoa(number) }

func (a gerritAdapter) get(ctx context.Context, endpoint string, out any) error {
	return a.c.run(ctx, gerritTool, []string{"api", endpoint}, out)
}

func (a gerritAdapter) post(ctx context.Context, endpoint string, body map[string]any) error {
	data, err := json.Marshal(body)
	if err != nil {
		return err
	}
	return a.c.run(ctx, gerritTool, []string{"api", "--method", http.MethodPost, endpoint, "--body", string(data)}, nil)
}

func (a gerritAdapter) standing(ctx context.Context, request ChangeRequest) (Standing, error) {
	var viewer gerritAccount
	// Without credentials there is no account, and nothing can be written.
	if err := a.get(ctx, "accounts/self", &viewer); err != nil {
		if credentialsRejected(err) || accessForbidden(err) {
			return Standing{}, nil
		}
		return Standing{}, err
	}
	data, err := a.c.api(ctx, gerritTool, gerritChangePath(request.Number)+
		"?o=CURRENT_REVISION&o=CURRENT_ACTIONS&o=CHANGE_ACTIONS&o=DETAILED_LABELS&o=DETAILED_ACCOUNTS&o=SUBMITTABLE")
	if err != nil {
		return Standing{}, err
	}
	var change gerritActionChange
	var revisions struct {
		Revisions map[string]struct {
			Actions map[string]gerritAction `json:"actions"`
		} `json:"revisions"`
	}
	if err := json.Unmarshal(data, &change); err != nil {
		return Standing{}, fmt.Errorf("decode Gerrit change: %w", err)
	}
	if err := json.Unmarshal(data, &revisions); err != nil {
		return Standing{}, fmt.Errorf("decode Gerrit change: %w", err)
	}
	standing := gerritStanding(change, revisions.Revisions[change.CurrentRevision].Actions, viewer.AccountID)
	// The address only completes a picture's relative link.
	root, _, _ := a.c.gerritTarget(ctx)
	standing.Viewer, standing.ViewerAvatar = viewer.displayName(), viewer.avatar(root)
	return standing, nil
}

func gerritStanding(change gerritActionChange, revision map[string]gerritAction, viewer int) Standing {
	s := Standing{Head: change.CurrentRevision, ServerMerges: true}
	offer := func(kind ActionKind, blocked string) { s.Offers = append(s.Offers, Offer{kind, blocked}) }
	allowed := func(name string) bool { return change.Actions[name].Enabled }

	offer(ActionComment, "")
	offer(ActionReply, "")
	offer(ActionResolve, "")
	if gerritState(change.Status) == StateMerged {
		return s
	}
	offer(ActionLineComment, "")
	if gerritState(change.Status) == StateClosed {
		if allowed("restore") {
			offer(ActionReopen, "")
		}
		return s
	}
	// +2 is what approves; a lower vote is not offered as approval.
	if slices.Contains(change.PermittedLabels[gerritReviewLabel], "+2") {
		blocked := ""
		for _, vote := range change.Labels[gerritReviewLabel].All {
			if vote.AccountID == viewer && vote.Value == 2 {
				blocked = BlockedApproved
			}
		}
		offer(ActionApprove, blocked)
	}
	if allowed("abandon") {
		offer(ActionClose, "")
	}
	if change.WorkInProgress && allowed("ready") {
		offer(ActionReady, "")
	}
	if !change.WorkInProgress && allowed("wip") {
		offer(ActionDraft, "")
	}
	s.Methods = []MergeMethod{MergeCommit}
	submit, listed := revision["submit"]
	conflicts := change.Mergeable != nil && !*change.Mergeable
	switch {
	case change.WorkInProgress:
		offer(ActionMerge, BlockedDraft)
	case conflicts:
		offer(ActionMerge, BlockedConflicts)
	case listed && submit.Enabled:
		offer(ActionMerge, "")
	case listed:
		offer(ActionMerge, BlockedRules)
	case !change.Submittable && change.Unresolved > 0:
		offer(ActionMerge, BlockedDiscussions)
	case !change.Submittable:
		// Gerrit lists submit only once the change's requirements are met.
		offer(ActionMerge, BlockedApprovals)
	}
	return s
}

func (a gerritAdapter) perform(ctx context.Context, request ChangeRequest, action Action) error {
	path := gerritChangePath(request.Number)
	verbs := map[ActionKind]string{ActionClose: "abandon", ActionReopen: "restore", ActionReady: "ready", ActionDraft: "wip"}
	if verb, ok := verbs[action.Kind]; ok {
		return a.post(ctx, path+"/"+verb, map[string]any{})
	}
	if action.Kind == ActionMerge {
		// Submitting the revision seen refuses if a newer patch set exists.
		return a.post(ctx, path+"/revisions/"+action.ExpectedHead+"/submit", map[string]any{})
	}
	return errors.New("unsupported action")
}

func (a gerritAdapter) createOptions(context.Context) (CreateOptions, error) {
	return CreateOptions{}, errNoWrite
}

func (a gerritAdapter) create(context.Context, NewRequest) (ChangeRequest, error) {
	return ChangeRequest{}, errNoWrite
}

// gerritReview is one review input: every Gerrit comment, reply, resolution and
// vote is posted this way.
func gerritReview(mutation Mutation) (map[string]any, error) {
	d := mutation.Discussion
	comment := func(path string, fields map[string]any) map[string]any {
		return map[string]any{"comments": map[string]any{path: []any{fields}}}
	}
	// A thread is a comment on a file, or on the patch set as a whole.
	threadPath := d.Path
	if threadPath == "" {
		switch d.State {
		case "Commit message":
			threadPath = "/COMMIT_MSG"
		case "Merge list":
			threadPath = "/MERGE_LIST"
		default:
			threadPath = "/PATCHSET_LEVEL"
		}
	}
	// Gerrit judges a thread by its end, so an answer goes onto the last comment.
	last := d.ID
	if n := len(d.Replies); n > 0 {
		last = d.Replies[n-1].ID
	}
	reply := func(message string, unresolved bool) map[string]any {
		fields := map[string]any{"in_reply_to": last, "message": message, "unresolved": unresolved}
		if d.Line > 0 {
			fields["line"] = d.Line
		}
		if d.OldSide {
			fields["side"] = "PARENT"
		}
		return comment(threadPath, fields)
	}
	switch mutation.Kind {
	case MutationComment:
		return map[string]any{"message": mutation.Body}, nil
	case MutationApprove:
		return map[string]any{"labels": map[string]any{gerritReviewLabel: 2}}, nil
	case MutationReply:
		// A change message is not a thread; answer it with another message.
		if !d.Resolvable {
			return map[string]any{"message": mutation.Body}, nil
		}
		return reply(mutation.Body, !d.Resolved), nil
	case MutationResolve:
		if !d.Resolvable {
			return nil, errors.New("this is not a comment thread")
		}
		if mutation.Resolved {
			return reply("Done", false), nil
		}
		return reply("Reopened", true), nil
	case MutationLineComment:
		line := mutation.Line
		fields := map[string]any{"message": mutation.Body, "unresolved": true, "line": line.NewLine}
		if line.NewLine <= 0 {
			fields["line"], fields["side"] = line.OldLine, "PARENT"
		}
		if strings.TrimSpace(line.Path) == "" || fields["line"].(int) <= 0 {
			return nil, errors.New("a file and line are required")
		}
		return comment(line.Path, fields), nil
	}
	return nil, fmt.Errorf("unsupported change request action %q", mutation.Kind)
}

func (c *cliClient) mutateGerrit(ctx context.Context, request ChangeRequest, mutation Mutation) error {
	body, err := gerritReview(mutation)
	if err != nil {
		return err
	}
	// The revision seen is the one commented on or approved.
	revision := "current"
	if mutation.Kind == MutationApprove {
		if mutation.HeadSHA == "" {
			return errors.New("the commit being approved is unknown; refresh the request")
		}
		revision = mutation.HeadSHA
	}
	// An answer goes onto the patch set of what it answers, current or not.
	threaded := mutation.Discussion.Resolvable && (mutation.Kind == MutationReply || mutation.Kind == MutationResolve)
	if threaded && mutation.Discussion.PatchSet > 0 {
		revision = strconv.Itoa(mutation.Discussion.PatchSet)
	}
	if mutation.Kind == MutationLineComment && mutation.Line.HeadSHA != "" {
		revision = mutation.Line.HeadSHA
	}
	return gerritAdapter{c}.post(ctx, gerritChangePath(request.Number)+"/revisions/"+revision+"/review", body)
}
