package forge

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"
)

// giteaAdapter writes to Gitea and Forgejo through the app's own client.
type giteaAdapter struct{ c *cliClient }

type giteaRepoSettings struct {
	FullName      string `json:"full_name"`
	DefaultBranch string `json:"default_branch"`
	AllowMerge    bool   `json:"allow_merge_commits"`
	AllowSquash   bool   `json:"allow_squash_merge"`
	AllowRebase   bool   `json:"allow_rebase"`
	DefaultStyle  string `json:"default_merge_style"`
	// DeleteAfterMerge is the project's default for deleting the branch.
	DeleteAfterMerge bool `json:"default_delete_branch_after_merge"`
	Permissions      struct {
		Push bool `json:"push"`
	} `json:"permissions"`
}

func giteaPullPath(number int) string {
	return fmt.Sprintf("{repository}/pulls/%d", number)
}

func (a giteaAdapter) get(ctx context.Context, endpoint string, out any) error {
	return a.c.run(ctx, giteaTool, []string{"api", endpoint}, out)
}

func (a giteaAdapter) send(ctx context.Context, method, endpoint string, body map[string]any, out any) error {
	data, err := json.Marshal(body)
	if err != nil {
		return err
	}
	return a.c.run(ctx, giteaTool, []string{"api", "--method", method, endpoint, "--body", string(data)}, out)
}

func (a giteaAdapter) standing(ctx context.Context, request ChangeRequest) (Standing, error) {
	var repo giteaRepoSettings
	var pull giteaPull
	var viewer giteaUser
	if err := a.get(ctx, "{repository}", &repo); err != nil {
		return Standing{}, err
	}
	if err := a.get(ctx, giteaPullPath(request.Number), &pull); err != nil {
		return Standing{}, err
	}
	// A token may be allowed to work on repositories and not to read its account.
	if err := a.get(ctx, "user", &viewer); err != nil && !accessForbidden(err) {
		return Standing{}, err
	}
	standing := giteaStanding(repo, pull, viewer.Login)
	if merge, ok := standing.Offer(ActionMerge); ok {
		// Without these two reads there is only no merging later.
		waiting, err := a.autoMerging(ctx, request.Number)
		switch {
		case err != nil:
		case waiting:
			standing.AutoMerging = true
			standing.Offers = append(standing.Offers, Offer{Kind: ActionCancelAutoMerge})
		case merge.Blocked == "" && a.waitsForChecks(ctx, pull.Base.Ref, pull.Head.SHA):
			standing.Offers = append(standing.Offers, Offer{Kind: ActionAutoMerge})
		}
	}
	standing.Viewer, standing.ViewerAvatar = viewer.Login, safeWebURL(viewer.AvatarURL)
	return standing, nil
}

func giteaStanding(repo giteaRepoSettings, pull giteaPull, viewer string) Standing {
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
	draft := giteaDraft(pull.Draft, pull.Title)
	if edit {
		offer(ActionClose, "")
		if draft {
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
	if i := slices.Index(s.Methods, MergeMethod(repo.DefaultStyle)); i > 0 {
		preferred := s.Methods[i]
		s.Methods = slices.Insert(slices.Delete(s.Methods, i, i+1), 0, preferred)
	}
	sameRepo := pull.Head.Repo != nil && strings.EqualFold(pull.Head.Repo.FullName, repo.FullName)
	s.CanDeleteBranch = sameRepo && pull.Head.Ref != repo.DefaultBranch
	s.DeleteBranch = s.CanDeleteBranch && repo.DeleteAfterMerge
	blocked := ""
	switch {
	case draft:
		blocked = BlockedDraft
	case !pull.Mergeable:
		blocked = BlockedConflicts
	}
	offer(ActionMerge, blocked)
	return s
}

// giteaDraftPrefix matches the title markers Gitea reads as a draft.
var giteaDraftPrefix = regexp.MustCompile(`(?i)^\s*(wip:|\[wip\])\s*`)

// giteaDraftTitle is a title with the draft marker added or removed.
func giteaDraftTitle(title string, draft bool) string {
	for giteaDraftPrefix.MatchString(title) {
		title = giteaDraftPrefix.ReplaceAllString(title, "")
	}
	if draft {
		return "WIP: " + title
	}
	return title
}

func (a giteaAdapter) perform(ctx context.Context, request ChangeRequest, action Action) error {
	path := giteaPullPath(request.Number)
	switch action.Kind {
	case ActionClose, ActionReopen:
		state := "closed"
		if action.Kind == ActionReopen {
			state = "open"
		}
		return a.send(ctx, http.MethodPatch, path, map[string]any{"state": state}, nil)
	case ActionReady, ActionDraft:
		var pull giteaPull
		if err := a.get(ctx, path, &pull); err != nil {
			return err
		}
		title := giteaDraftTitle(pull.Title, action.Kind == ActionDraft)
		return a.send(ctx, http.MethodPatch, path, map[string]any{"title": title}, nil)
	case ActionCancelAutoMerge:
		return a.c.run(ctx, giteaTool, []string{"api", "--method", http.MethodDelete, path + "/merge"}, nil)
	case ActionMerge, ActionAutoMerge:
		body := map[string]any{"Do": string(action.Method), "head_commit_id": action.ExpectedHead,
			"delete_branch_after_merge": action.DeleteBranch}
		if action.Message != "" && action.Method != MergeRebase {
			title, message, _ := strings.Cut(action.Message, "\n")
			body["MergeTitleField"] = strings.TrimSpace(title)
			body["MergeMessageField"] = strings.TrimSpace(message)
		}
		if action.Kind == ActionAutoMerge {
			// Asked to wait with nothing to wait for, the server merges at once.
			var pull giteaPull
			if err := a.get(ctx, path, &pull); err != nil {
				return err
			}
			if !a.waitsForChecks(ctx, pull.Base.Ref, action.ExpectedHead) {
				return ErrNothingToWaitFor
			}
			body["merge_when_checks_succeed"] = true
		}
		return a.send(ctx, http.MethodPost, path+"/merge", body, nil)
	}
	return errors.New("unsupported action")
}

// waitsForChecks says a merge told to wait would: a check has yet to end, and
// the target's protection requires checks. Without that rule Gitea and Forgejo
// merge at the next chance, with the checks still running.
func (a giteaAdapter) waitsForChecks(ctx context.Context, target, sha string) bool {
	if target == "" || sha == "" {
		return false
	}
	var branch struct {
		RequiresChecks bool `json:"enable_status_check"`
	}
	if err := a.get(ctx, "{repository}/branches/"+escapeRefPath(target), &branch); err != nil || !branch.RequiresChecks {
		return false
	}
	var status struct {
		State string `json:"state"`
		Total int    `json:"total_count"`
	}
	err := a.get(ctx, "{repository}/commits/"+sha+"/status", &status)
	return err == nil && status.Total > 0 && status.State == "pending"
}

// giteaTimelinePages bounds the reading of a request's history.
const giteaTimelinePages = 40

// autoMerging says the server waits to merge a request. Its API tells of it
// only in the request's timeline, where the last word counts.
func (a giteaAdapter) autoMerging(ctx context.Context, number int) (bool, error) {
	waiting := false
	for page := 1; page <= giteaTimelinePages; page++ {
		var events []struct {
			Type string `json:"type"`
		}
		if err := a.get(ctx, fmt.Sprintf("{repository}/issues/%d/timeline?limit=50&page=%d", number, page), &events); err != nil {
			return false, err
		}
		for _, event := range events {
			switch event.Type {
			case "pull_scheduled_merge":
				waiting = true
			case "pull_cancel_scheduled_merge":
				waiting = false
			}
		}
		if len(events) == 0 {
			break
		}
	}
	return waiting, nil
}

func (a giteaAdapter) createOptions(ctx context.Context) (CreateOptions, error) {
	var repo giteaRepoSettings
	err := a.get(ctx, "{repository}", &repo)
	return CreateOptions{DefaultTarget: repo.DefaultBranch}, err
}

func (a giteaAdapter) create(ctx context.Context, request NewRequest) (ChangeRequest, error) {
	title := request.Title
	if request.Draft {
		title = giteaDraftTitle(title, true)
	}
	var created giteaPull
	body := map[string]any{"title": title, "head": request.Source, "base": request.Target, "body": request.Body}
	if err := a.send(ctx, http.MethodPost, "{repository}/pulls", body, &created); err != nil {
		return ChangeRequest{}, err
	}
	result := created.changeRequest()
	if result.UpdatedAt.IsZero() {
		result.UpdatedAt = time.Now()
	}
	if err := a.c.attachGitea(ctx, fmt.Sprintf("issues/%d", created.Number), request.Body); err != nil {
		return result, fmt.Errorf("%w: %w", ErrPicturesNotAttached, err)
	}
	return result, nil
}
