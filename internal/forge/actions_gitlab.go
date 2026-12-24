package forge

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

type gitlabAdapter struct{ c *cliClient }

const gitlabProject = "projects/:fullpath"

// gitlabDeveloper is the lowest access level that may change merge requests.
const gitlabDeveloper = 30

type gitlabProjectSettings struct {
	Path          string `json:"path_with_namespace"`
	DefaultBranch string `json:"default_branch"`
	// MergeMethod is merge, rebase_merge or ff.
	MergeMethod string `json:"merge_method"`
	// SquashOption is never, always, default_on or default_off.
	SquashOption string `json:"squash_option"`
	Permissions  struct {
		Project *gitlabAccess `json:"project_access"`
		Group   *gitlabAccess `json:"group_access"`
	} `json:"permissions"`
}

type gitlabAccess struct {
	Level int `json:"access_level"`
}

type gitlabState struct {
	State         string `json:"state"`
	Draft         bool   `json:"draft"`
	Title         string `json:"title"`
	MergeStatus   string `json:"detailed_merge_status"`
	SHA           string `json:"sha"`
	RemoveBranch  bool   `json:"force_remove_source_branch"`
	SourceProject int    `json:"source_project_id"`
	TargetProject int    `json:"target_project_id"`
	SourceBranch  string `json:"source_branch"`
	Author        struct {
		Username string `json:"username"`
	} `json:"author"`
	User struct {
		CanMerge bool `json:"can_merge"`
	} `json:"user"`
	// AutoMerge is set while GitLab waits to merge it.
	AutoMerge bool `json:"merge_when_pipeline_succeeds"`
	Pipeline  *struct {
		Status string `json:"status"`
	} `json:"head_pipeline"`
}

type gitlabApprovalState struct {
	CanApprove  bool `json:"user_can_approve"`
	HasApproved bool `json:"user_has_approved"`
}

func (a gitlabAdapter) get(ctx context.Context, endpoint string, out any) error {
	return a.c.run(ctx, "glab", []string{"api", endpoint}, out)
}

func gitlabRequestPath(number int) string {
	return fmt.Sprintf("%s/merge_requests/%d", gitlabProject, number)
}

func (a gitlabAdapter) standing(ctx context.Context, request ChangeRequest) (Standing, error) {
	var project gitlabProjectSettings
	var merge gitlabState
	var viewer struct {
		Username  string `json:"username"`
		AvatarURL string `json:"avatar_url"`
	}
	if err := a.get(ctx, gitlabProject, &project); err != nil {
		return Standing{}, err
	}
	if err := a.get(ctx, gitlabRequestPath(request.Number), &merge); err != nil {
		return Standing{}, err
	}
	if err := a.get(ctx, "user", &viewer); err != nil {
		return Standing{}, err
	}
	// Some servers have no approvals; then approving is left to the server.
	var approvals *gitlabApprovalState
	var read gitlabApprovalState
	if a.get(ctx, gitlabRequestPath(request.Number)+"/approvals", &read) == nil {
		approvals = &read
		if !read.CanApprove && !read.HasApproved && merge.State == "opened" {
			approvals.CanApprove = a.mayApprove(ctx, project.Path, request.Number)
		}
	}
	standing := gitlabStanding(project, merge, approvals, viewer.Username)
	standing.Viewer, standing.ViewerAvatar = viewer.Username, safeWebURL(viewer.AvatarURL)
	return standing, nil
}

// mayApprove asks what GitLab's own page asks. The approvals say no for an
// author even where the project lets authors approve, and the server would accept.
func (a gitlabAdapter) mayApprove(ctx context.Context, project string, number int) bool {
	if project == "" {
		return false
	}
	var answer struct {
		Data struct {
			Project struct {
				MergeRequest struct {
					Permissions struct {
						CanApprove bool `json:"canApprove"`
					} `json:"userPermissions"`
				} `json:"mergeRequest"`
			} `json:"project"`
		} `json:"data"`
	}
	query := "query($project:ID!,$number:String!){project(fullPath:$project){mergeRequest(iid:$number){userPermissions{canApprove}}}}"
	err := a.c.run(ctx, "glab", []string{"api", "graphql", "--raw-field", "query=" + query,
		"--raw-field", "project=" + project, "--raw-field", "number=" + strconv.Itoa(number)}, &answer)
	return err == nil && answer.Data.Project.MergeRequest.Permissions.CanApprove
}

func gitlabStanding(project gitlabProjectSettings, merge gitlabState, approvals *gitlabApprovalState, viewer string) Standing {
	s := Standing{Head: merge.SHA, FastForward: project.MergeMethod == "ff"}
	level := 0
	for _, access := range []*gitlabAccess{project.Permissions.Project, project.Permissions.Group} {
		if access != nil {
			level = max(level, access.Level)
		}
	}
	own := viewer != "" && strings.EqualFold(viewer, merge.Author.Username)
	edit := level >= gitlabDeveloper || own
	s.CanRerun = level >= gitlabDeveloper
	offer := func(kind ActionKind, blocked string) { s.Offers = append(s.Offers, Offer{kind, blocked}) }

	offer(ActionComment, "")
	offer(ActionReply, "")
	if edit {
		offer(ActionResolve, "")
	}
	if merge.State == "merged" {
		return s
	}
	offer(ActionLineComment, "")
	if merge.State != "opened" {
		if edit {
			offer(ActionReopen, "")
		}
		return s
	}
	switch {
	case approvals == nil:
		offer(ActionApprove, "")
	case approvals.HasApproved:
		offer(ActionApprove, BlockedApproved)
	case approvals.CanApprove:
		offer(ActionApprove, "")
	case own:
		offer(ActionApprove, BlockedOwnRequest)
	default:
		offer(ActionApprove, BlockedNoApproval)
	}
	if edit {
		offer(ActionClose, "")
		if merge.Draft {
			offer(ActionReady, "")
		} else {
			offer(ActionDraft, "")
		}
	}
	if !merge.User.CanMerge {
		return s
	}
	switch project.SquashOption {
	case "never":
		s.Methods = []MergeMethod{MergeCommit}
	case "always":
		s.Methods = []MergeMethod{MergeSquash}
	case "default_on":
		s.Methods = []MergeMethod{MergeSquash, MergeCommit}
	default:
		s.Methods = []MergeMethod{MergeCommit, MergeSquash}
	}
	s.CanDeleteBranch = merge.SourceProject == merge.TargetProject && merge.SourceBranch != project.DefaultBranch
	s.DeleteBranch = s.CanDeleteBranch && merge.RemoveBranch
	offer(ActionMerge, gitlabBlocked(merge))
	s.AutoMerging = merge.AutoMerge
	switch {
	case s.AutoMerging:
		offer(ActionCancelAutoMerge, "")
	case merge.pipelineRunning() && !slices.Contains([]string{BlockedDraft, BlockedConflicts, BlockedBehind}, gitlabBlocked(merge)):
		offer(ActionAutoMerge, "")
	}
	return s
}

// pipelineRunning says the request's pipeline has yet to end.
func (m gitlabState) pipelineRunning() bool {
	return m.Pipeline != nil && slices.Contains([]string{"created", "waiting_for_resource", "preparing", "pending", "running", "scheduled"}, m.Pipeline.Status)
}

func gitlabBlocked(merge gitlabState) string {
	if merge.Draft {
		return BlockedDraft
	}
	switch merge.MergeStatus {
	case "mergeable", "":
		return ""
	case "unchecked", "checking", "preparing", "approvals_syncing":
		return BlockedChecking
	case "conflict", "broken_status", "commits_status":
		return BlockedConflicts
	case "need_rebase":
		return BlockedBehind
	case "ci_must_pass", "ci_still_running":
		return BlockedPipeline
	case "discussions_not_resolved":
		return BlockedDiscussions
	case "not_approved":
		return BlockedApprovals
	case "requested_changes":
		return BlockedChanges
	}
	return BlockedRules
}

var gitlabDraftPrefix = regexp.MustCompile(`(?i)^\s*(\[draft\]|\(draft\)|draft:)\s*`)

// gitlabDraftTitle is a title with GitLab's draft marker added or removed; the
// marker is how the API sets a merge request's draft state.
func gitlabDraftTitle(title string, draft bool) string {
	for gitlabDraftPrefix.MatchString(title) {
		title = gitlabDraftPrefix.ReplaceAllString(title, "")
	}
	if draft {
		return "Draft: " + title
	}
	return title
}

func (a gitlabAdapter) perform(ctx context.Context, request ChangeRequest, action Action) error {
	path := gitlabRequestPath(request.Number)
	put := func(endpoint string, fields [][2]string) error {
		return a.c.run(ctx, "glab", writeAPIFields("PUT", endpoint, fields), nil)
	}
	switch action.Kind {
	case ActionClose:
		return put(path, [][2]string{{"state_event", "close"}})
	case ActionReopen:
		return put(path, [][2]string{{"state_event", "reopen"}})
	case ActionReady, ActionDraft:
		// The title is read now, so an edit made meanwhile is kept.
		var merge gitlabState
		if err := a.get(ctx, path, &merge); err != nil {
			return err
		}
		return put(path, [][2]string{{"title", gitlabDraftTitle(merge.Title, action.Kind == ActionDraft)}})
	case ActionCancelAutoMerge:
		return a.c.run(ctx, "glab", []string{"api", "--method", "POST", path + "/cancel_merge_when_pipeline_succeeds"}, nil)
	case ActionMerge, ActionAutoMerge:
		if action.Method == MergeRebase {
			return errors.New("GitLab rebases as the project's merge method says")
		}
		squash := action.Method == MergeSquash
		fields := [][2]string{
			{"sha", action.ExpectedHead},
			{"squash", strconv.FormatBool(squash)},
			{"should_remove_source_branch", strconv.FormatBool(action.DeleteBranch)},
		}
		if action.Message != "" {
			key := "merge_commit_message"
			if squash {
				key = "squash_commit_message"
			}
			fields = append(fields, [2]string{key, action.Message})
		}
		if action.Kind == ActionAutoMerge {
			// Asked to wait for a pipeline that has ended, GitLab merges at once.
			var merge gitlabState
			if err := a.get(ctx, path, &merge); err != nil {
				return err
			}
			if !merge.pipelineRunning() {
				return ErrNothingToWaitFor
			}
			// The second is what servers before 17.11 call the first.
			fields = append(fields, [2]string{"auto_merge", "true"}, [2]string{"merge_when_pipeline_succeeds", "true"})
		}
		return put(path+"/merge", fields)
	}
	return errors.New("unsupported action")
}

func (a gitlabAdapter) createOptions(ctx context.Context) (CreateOptions, error) {
	var project gitlabProjectSettings
	err := a.get(ctx, gitlabProject, &project)
	return CreateOptions{DefaultTarget: project.DefaultBranch}, err
}

func (a gitlabAdapter) create(ctx context.Context, request NewRequest) (ChangeRequest, error) {
	title := request.Title
	if request.Draft {
		title = gitlabDraftTitle(title, true)
	}
	args := writeAPIFields("POST", gitlabProject+"/merge_requests", [][2]string{
		{"title", title}, {"source_branch", request.Source}, {"target_branch", request.Target}, {"description", request.Body},
	})
	var created struct {
		Number int        `json:"iid"`
		URL    string     `json:"web_url"`
		Author gitlabUser `json:"author"`
	}
	if err := a.c.run(ctx, "glab", args, &created); err != nil {
		return ChangeRequest{}, err
	}
	return ChangeRequest{Provider: GitLab, Number: created.Number, URL: safeWebURL(created.URL), Title: title,
		Author: created.Author.Username, AuthorAvatar: safeWebURL(created.Author.AvatarURL), UpdatedAt: time.Now(),
		State: StateOpen, Draft: request.Draft, SourceBranch: request.Source, TargetBranch: request.Target}, nil
}
