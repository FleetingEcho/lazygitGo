package forge

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
)

type MutationKind string

const (
	MutationComment     MutationKind = "comment"
	MutationReply       MutationKind = "reply"
	MutationLineComment MutationKind = "line-comment"
	MutationResolve     MutationKind = "resolve"
	MutationApprove     MutationKind = "approve"
	// MutationDelete removes the one comment Discussion.CommentID names.
	MutationDelete MutationKind = "delete"
)

// Mutation describes one review-side effect without exposing provider command
// syntax. Discussion is required for replies and thread resolution.
type Mutation struct {
	Kind       MutationKind
	Body       string
	Discussion Discussion
	Resolved   bool
	Line       LineTarget
	HeadSHA    string
}

type LineTarget struct {
	Path         string
	PreviousPath string
	OldLine      int
	NewLine      int
	BaseSHA      string
	StartSHA     string
	HeadSHA      string
}

func (c *cliClient) Mutate(ctx context.Context, request ChangeRequest, mutation Mutation) error {
	if c == nil || c.runner == nil {
		return errors.New("forge command runner is unavailable")
	}
	if request.Number <= 0 {
		return errors.New("change request number is required")
	}
	if mutation.Kind == MutationComment || mutation.Kind == MutationReply || mutation.Kind == MutationLineComment {
		mutation.Body = strings.TrimSpace(mutation.Body)
		if mutation.Body == "" {
			return errors.New("comment body is required")
		}
	}
	tool, err := c.runner.PullRequestTool(ctx)
	if err != nil {
		return err
	}
	if !providerMatchesTool(request.Provider, tool) {
		return errors.New("change request provider does not match repository")
	}
	if isBitbucketTool(tool) {
		return errors.New("Bitbucket pull requests are read-only in this app")
	}
	if mutation.Kind == MutationDelete {
		if id, err := strconv.ParseInt(mutation.Discussion.CommentID, 10, 64); err != nil || id <= 0 || tool == gerritTool {
			return errors.New("this comment cannot be deleted")
		}
		if tool == giteaTool {
			return explainAccess(Gitea, c.deleteGiteaComment(ctx, request, mutation.Discussion))
		}
	}
	if tool == gerritTool {
		return explainAccess(Gerrit, c.mutateGerrit(ctx, request, mutation))
	}
	var args []string
	switch tool {
	case "gh":
		args, err = githubMutationArgs(request, mutation)
	case "glab":
		args, err = gitlabMutationArgs(request, mutation)
	case giteaTool:
		args, err = giteaMutationArgs(request, mutation)
	default:
		err = fmt.Errorf("unsupported hosting tool %q", tool)
	}
	if err != nil {
		return err
	}
	output, err := c.runner.RunHostingCommand(ctx, tool, args)
	if err == nil && tool == giteaTool && (mutation.Kind == MutationComment || mutation.Kind == MutationReply || mutation.Kind == MutationLineComment) {
		kind := DiscussionGeneral
		if mutation.Kind == MutationLineComment || mutation.Kind == MutationReply && mutation.Discussion.Kind == DiscussionCode {
			kind = DiscussionCode
		}
		err = c.attachGiteaComment(ctx, request, kind, output, mutation.Body)
	}
	return explainAccess(request.Provider, err)
}

func githubMutationArgs(request ChangeRequest, mutation Mutation) ([]string, error) {
	base := fmt.Sprintf("repos/{owner}/{repo}/pulls/%d", request.Number)
	switch mutation.Kind {
	case MutationDelete:
		// Comments on the diff and on the conversation are different objects.
		kind := "issues"
		if mutation.Discussion.Kind == DiscussionCode {
			kind = "pulls"
		}
		return []string{"api", "--method", "DELETE", "repos/{owner}/{repo}/" + kind + "/comments/" + mutation.Discussion.CommentID}, nil
	case MutationComment:
		return writeAPIArgs(fmt.Sprintf("repos/{owner}/{repo}/issues/%d/comments", request.Number), "body", mutation.Body), nil
	case MutationReply:
		if mutation.Discussion.Kind != DiscussionCode {
			return writeAPIArgs(fmt.Sprintf("repos/{owner}/{repo}/issues/%d/comments", request.Number), "body", mutation.Body), nil
		}
		replyID := mutation.Discussion.ReplyID
		if replyID == "" {
			replyID = mutation.Discussion.ID
		}
		commentID, err := strconv.ParseInt(replyID, 10, 64)
		if err != nil || commentID <= 0 {
			return nil, errors.New("GitHub review comment ID is invalid")
		}
		return writeAPIArgs(fmt.Sprintf("%s/comments/%d/replies", base, commentID), "body", mutation.Body), nil
	case MutationApprove:
		fields := [][2]string{{"event", "APPROVE"}}
		if mutation.HeadSHA != "" {
			fields = append(fields, [2]string{"commit_id", mutation.HeadSHA})
		}
		return writeAPIFields("POST", base+"/reviews", fields), nil
	case MutationLineComment:
		if mutation.Line.Path == "" || mutation.Line.HeadSHA == "" || (mutation.Line.OldLine <= 0 && mutation.Line.NewLine <= 0) {
			return nil, errors.New("GitHub line comment position is incomplete")
		}
		line, side := mutation.Line.NewLine, "RIGHT"
		if line <= 0 {
			line, side = mutation.Line.OldLine, "LEFT"
		}
		args := writeAPIFields("POST", base+"/comments", [][2]string{
			{"body", mutation.Body}, {"commit_id", mutation.Line.HeadSHA}, {"path", mutation.Line.Path},
			{"side", side},
		})
		// --field sends a number; GitHub refuses the line as a string.
		return append(args, "--field", "line="+strconv.Itoa(line)), nil
	case MutationResolve:
		if mutation.Discussion.Kind != DiscussionCode || mutation.Discussion.ID == "" || !mutation.Discussion.Resolvable {
			return nil, errors.New("GitHub discussion is not resolvable")
		}
		operation := "resolveReviewThread"
		if !mutation.Resolved {
			operation = "unresolveReviewThread"
		}
		query := fmt.Sprintf("mutation($threadId:ID!){%s(input:{threadId:$threadId}){thread{id isResolved}}}", operation)
		return []string{"api", "graphql", "--raw-field", "query=" + query, "--raw-field", "threadId=" + mutation.Discussion.ID}, nil
	default:
		return nil, fmt.Errorf("unsupported mutation %q", mutation.Kind)
	}
}

func gitlabMutationArgs(request ChangeRequest, mutation Mutation) ([]string, error) {
	base := fmt.Sprintf("projects/:fullpath/merge_requests/%d", request.Number)
	switch mutation.Kind {
	case MutationDelete:
		return []string{"api", "--method", "DELETE", base + "/notes/" + mutation.Discussion.CommentID}, nil
	case MutationComment:
		return writeAPIArgs(base+"/notes", "body", mutation.Body), nil
	case MutationReply:
		if mutation.Discussion.ID == "" {
			return nil, errors.New("GitLab discussion ID is required")
		}
		return writeAPIArgs(base+"/discussions/"+url.PathEscape(mutation.Discussion.ID)+"/notes", "body", mutation.Body), nil
	case MutationResolve:
		if mutation.Discussion.ID == "" || !mutation.Discussion.Resolvable {
			return nil, errors.New("GitLab discussion is not resolvable")
		}
		return writeAPIArgsMethod("PUT", base+"/discussions/"+url.PathEscape(mutation.Discussion.ID), "resolved", strconv.FormatBool(mutation.Resolved)), nil
	case MutationApprove:
		if mutation.HeadSHA != "" {
			return writeAPIArgs(base+"/approve", "sha", mutation.HeadSHA), nil
		}
		return []string{"api", "--method", "POST", base + "/approve"}, nil
	case MutationLineComment:
		line := mutation.Line
		if line.Path == "" || line.BaseSHA == "" || line.StartSHA == "" || line.HeadSHA == "" || (line.OldLine <= 0 && line.NewLine <= 0) {
			return nil, errors.New("GitLab line comment position is incomplete")
		}
		oldPath := line.PreviousPath
		if oldPath == "" {
			oldPath = line.Path
		}
		// glab sends a JSON body, so the position goes as one object.
		position := map[string]any{
			"position_type": "text",
			"base_sha":      line.BaseSHA, "start_sha": line.StartSHA, "head_sha": line.HeadSHA,
			"old_path": oldPath, "new_path": line.Path,
		}
		if line.OldLine > 0 {
			position["old_line"] = line.OldLine
		}
		if line.NewLine > 0 {
			position["new_line"] = line.NewLine
		}
		encoded, err := json.Marshal(position)
		if err != nil {
			return nil, err
		}
		args := writeAPIArgs(base+"/discussions", "body", mutation.Body)
		return append(args, "--field", "position="+string(encoded)), nil
	default:
		return nil, fmt.Errorf("unsupported mutation %q", mutation.Kind)
	}
}

// providerMatchesTool keeps an action on a request from one provider from
// being sent to another provider's API.
func providerMatchesTool(provider Provider, tool string) bool {
	switch tool {
	case "gh":
		return provider == GitHub
	case "glab":
		return provider == GitLab
	case bitbucketCloudTool, bitbucketServerTool:
		return provider == Bitbucket
	case giteaTool:
		return provider == Gitea
	case gerritTool:
		return provider == Gerrit
	}
	return true
}

func writeAPIArgs(endpoint, field, value string) []string {
	return writeAPIArgsMethod("POST", endpoint, field, value)
}

func writeAPIArgsMethod(method, endpoint, field, value string) []string {
	return []string{"api", "--method", method, endpoint, "--raw-field", field + "=" + value}
}

func writeAPIFields(method, endpoint string, fields [][2]string) []string {
	args := []string{"api", "--method", method, endpoint}
	for _, field := range fields {
		args = append(args, "--raw-field", field[0]+"="+field[1])
	}
	return args
}
