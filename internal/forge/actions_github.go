package forge

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"
)

type githubAdapter struct{ c *cliClient }

type githubRepoSettings struct {
	FullName      string `json:"full_name"`
	DefaultBranch string `json:"default_branch"`
	AllowMerge    bool   `json:"allow_merge_commit"`
	AllowSquash   bool   `json:"allow_squash_merge"`
	AllowRebase   bool   `json:"allow_rebase_merge"`
	AllowAuto     bool   `json:"allow_auto_merge"`
	// DeleteOnMerge means GitHub deletes merged branches by itself.
	DeleteOnMerge bool `json:"delete_branch_on_merge"`
	Permissions   struct {
		Push bool `json:"push"`
	} `json:"permissions"`
}

type githubPullState struct {
	NodeID         string `json:"node_id"`
	State          string `json:"state"`
	Draft          bool   `json:"draft"`
	Merged         bool   `json:"merged"`
	Mergeable      *bool  `json:"mergeable"`
	MergeableState string `json:"mergeable_state"`
	// AutoMerge is set while GitHub waits to merge it.
	AutoMerge *struct{} `json:"auto_merge"`
	User      struct {
		Login string `json:"login"`
	} `json:"user"`
	Head struct {
		SHA  string `json:"sha"`
		Ref  string `json:"ref"`
		Repo *struct {
			FullName string `json:"full_name"`
		} `json:"repo"`
	} `json:"head"`
}

func (a githubAdapter) get(ctx context.Context, endpoint string, out any) error {
	return a.c.run(ctx, "gh", []string{"api", endpoint}, out)
}

func githubPullPath(number int) string {
	return fmt.Sprintf("repos/{owner}/{repo}/pulls/%d", number)
}

func (a githubAdapter) standing(ctx context.Context, request ChangeRequest) (Standing, error) {
	var repo githubRepoSettings
	var pull githubPullState
	var viewer struct {
		Login     string `json:"login"`
		AvatarURL string `json:"avatar_url"`
	}
	if err := a.get(ctx, "repos/{owner}/{repo}", &repo); err != nil {
		return Standing{}, err
	}
	if err := a.get(ctx, githubPullPath(request.Number), &pull); err != nil {
		return Standing{}, err
	}
	if err := a.get(ctx, "user", &viewer); err != nil {
		return Standing{}, err
	}
	standing := githubStanding(repo, pull, viewer.Login)
	standing.Viewer, standing.ViewerAvatar = viewer.Login, safeWebURL(viewer.AvatarURL)
	return standing, nil
}

func githubStanding(repo githubRepoSettings, pull githubPullState, viewer string) Standing {
	s := Standing{Head: pull.Head.SHA, CanRerun: repo.Permissions.Push}
	own := viewer != "" && strings.EqualFold(viewer, pull.User.Login)
	push := repo.Permissions.Push
	edit := push || own
	offer := func(kind ActionKind, blocked string) { s.Offers = append(s.Offers, Offer{kind, blocked}) }

	offer(ActionComment, "")
	offer(ActionReply, "")
	if edit {
		offer(ActionResolve, "")
	}
	if pull.Merged {
		return s
	}
	offer(ActionLineComment, "")
	if pull.State != "open" {
		if edit {
			offer(ActionReopen, "")
		}
		return s
	}
	if own {
		offer(ActionApprove, BlockedOwnRequest)
	} else {
		offer(ActionApprove, "")
	}
	if edit {
		offer(ActionClose, "")
		if pull.Draft {
			offer(ActionReady, "")
		} else {
			offer(ActionDraft, "")
		}
	}
	if !push {
		return s
	}
	for _, method := range []struct {
		allowed bool
		method  MergeMethod
	}{{repo.AllowMerge, MergeCommit}, {repo.AllowSquash, MergeSquash}, {repo.AllowRebase, MergeRebase}} {
		if method.allowed {
			s.Methods = append(s.Methods, method.method)
		}
	}
	if len(s.Methods) == 0 {
		return s
	}
	sameRepo := pull.Head.Repo != nil && strings.EqualFold(pull.Head.Repo.FullName, repo.FullName)
	s.CanDeleteBranch = sameRepo && !repo.DeleteOnMerge && pull.Head.Ref != repo.DefaultBranch
	blocked := ""
	switch {
	case pull.Draft:
		blocked = BlockedDraft
	case pull.Mergeable == nil:
		blocked = BlockedChecking
	case !*pull.Mergeable || pull.MergeableState == "dirty":
		blocked = BlockedConflicts
	case pull.MergeableState == "behind":
		blocked = BlockedBehind
	case pull.MergeableState == "blocked":
		blocked = BlockedRules
	}
	offer(ActionMerge, blocked)
	s.AutoMerging = pull.AutoMerge != nil
	switch {
	case s.AutoMerging:
		offer(ActionCancelAutoMerge, "")
	case repo.AllowAuto && blocked == BlockedRules:
		// GitHub refuses to wait where nothing required is missing.
		offer(ActionAutoMerge, "")
	}
	return s
}

// githubAutoMerge turns waiting to merge on or off, which only GraphQL can.
func (a githubAdapter) githubAutoMerge(ctx context.Context, request ChangeRequest, action Action) error {
	var pull githubPullState
	if err := a.get(ctx, githubPullPath(request.Number), &pull); err != nil {
		return err
	}
	args := []string{"api", "graphql", "--raw-field", "id=" + pull.NodeID}
	if action.Kind == ActionCancelAutoMerge {
		return a.c.run(ctx, "gh", append(args, "--raw-field",
			"query=mutation($id:ID!){disablePullRequestAutoMerge(input:{pullRequestId:$id}){pullRequest{number}}}"), nil)
	}
	declared, input := "$id:ID!,$method:PullRequestMergeMethod!,$head:GitObjectID!", "pullRequestId:$id,mergeMethod:$method,expectedHeadOid:$head"
	args = append(args, "--raw-field", "method="+strings.ToUpper(string(action.Method)), "--raw-field", "head="+action.ExpectedHead)
	if action.Message != "" && action.Method != MergeRebase {
		title, body, _ := strings.Cut(action.Message, "\n")
		declared += ",$title:String!,$body:String!"
		input += ",commitHeadline:$title,commitBody:$body"
		args = append(args, "--raw-field", "title="+strings.TrimSpace(title), "--raw-field", "body="+strings.TrimSpace(body))
	}
	query := fmt.Sprintf("query=mutation(%s){enablePullRequestAutoMerge(input:{%s}){pullRequest{number}}}", declared, input)
	return a.c.run(ctx, "gh", append(args, "--raw-field", query), nil)
}

func (a githubAdapter) perform(ctx context.Context, request ChangeRequest, action Action) error {
	path := githubPullPath(request.Number)
	switch action.Kind {
	case ActionAutoMerge, ActionCancelAutoMerge:
		return a.githubAutoMerge(ctx, request, action)
	case ActionClose, ActionReopen:
		state := "closed"
		if action.Kind == ActionReopen {
			state = "open"
		}
		return a.c.run(ctx, "gh", writeAPIArgsMethod("PATCH", path, "state", state), nil)
	case ActionReady, ActionDraft:
		var pull githubPullState
		if err := a.get(ctx, path, &pull); err != nil {
			return err
		}
		mutation := "markPullRequestReadyForReview"
		if action.Kind == ActionDraft {
			mutation = "convertPullRequestToDraft"
		}
		query := fmt.Sprintf("mutation($id:ID!){%s(input:{pullRequestId:$id}){pullRequest{isDraft}}}", mutation)
		return a.c.run(ctx, "gh", []string{"api", "graphql", "--raw-field", "query=" + query, "--raw-field", "id=" + pull.NodeID}, nil)
	case ActionMerge:
		// The branch is read before the merge: afterwards it is only cleanup.
		var pull githubPullState
		if action.DeleteBranch {
			if err := a.get(ctx, path, &pull); err != nil {
				return err
			}
		}
		fields := [][2]string{{"merge_method", string(action.Method)}, {"sha", action.ExpectedHead}}
		if action.Message != "" && action.Method != MergeRebase {
			title, body, _ := strings.Cut(action.Message, "\n")
			fields = append(fields, [2]string{"commit_title", strings.TrimSpace(title)},
				[2]string{"commit_message", strings.TrimSpace(body)})
		}
		if err := a.c.run(ctx, "gh", writeAPIFields("PUT", path+"/merge", fields), nil); err != nil {
			return err
		}
		if !action.DeleteBranch || pull.Head.Ref == "" {
			return nil
		}
		ref := "repos/{owner}/{repo}/git/refs/heads/" + escapeRefPath(pull.Head.Ref)
		if err := a.c.run(ctx, "gh", []string{"api", "--method", "DELETE", ref}, nil); err != nil {
			return fmt.Errorf("%w: %w", ErrBranchNotDeleted, err)
		}
		return nil
	}
	return errors.New("unsupported action")
}

// escapeRefPath escapes each part of a branch name, keeping its slashes.
func escapeRefPath(name string) string {
	parts := strings.Split(name, "/")
	for i := range parts {
		parts[i] = url.PathEscape(parts[i])
	}
	return strings.Join(parts, "/")
}

func (a githubAdapter) createOptions(ctx context.Context) (CreateOptions, error) {
	var repo githubRepoSettings
	err := a.get(ctx, "repos/{owner}/{repo}", &repo)
	return CreateOptions{DefaultTarget: repo.DefaultBranch}, err
}

func (a githubAdapter) create(ctx context.Context, request NewRequest) (ChangeRequest, error) {
	args := writeAPIFields("POST", "repos/{owner}/{repo}/pulls", [][2]string{
		{"title", request.Title}, {"head", request.Source}, {"base", request.Target}, {"body", request.Body},
	})
	// --field sends a boolean; --raw-field would send the word.
	args = append(args, "--field", "draft="+strconv.FormatBool(request.Draft))
	var created struct {
		Number int        `json:"number"`
		URL    string     `json:"html_url"`
		User   githubUser `json:"user"`
	}
	if err := a.c.run(ctx, "gh", args, &created); err != nil {
		return ChangeRequest{}, err
	}
	return ChangeRequest{Provider: GitHub, Number: created.Number, URL: safeWebURL(created.URL), Title: request.Title,
		Author: created.User.Login, AuthorAvatar: safeWebURL(created.User.AvatarURL), UpdatedAt: time.Now(),
		State: StateOpen, Draft: request.Draft, SourceBranch: request.Source, TargetBranch: request.Target}, nil
}
