package forge

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"
)

// The checks of a commit that need not belong to a change request, such as the
// last one of the main branch.

var (
	// ErrCommitNotThere says the server does not have the commit.
	ErrCommitNotThere = errors.New("the server does not have this commit")
	// ErrNoCommitChecks says the service has no checks outside of its requests.
	ErrNoCommitChecks = errors.New("this service has no checks of a commit")
)

// commitCheckPages is how many pages of a hundred checks are read.
const commitCheckPages = 5

// GitHub answers a hash it does not know with 422.
var unknownCommitPattern = regexp.MustCompile(`no commit found for sha|http 422`)

func commitMissing(err error) bool {
	return serverLacks(err) || err != nil && unknownCommitPattern.MatchString(strings.ToLower(err.Error()))
}

// CommitChecks reads the checks of the commit with this whole hash. Checks that
// come with an error are not all there are.
func CommitChecks(ctx context.Context, runner CommandRunner, hash string) ([]Check, error) {
	if runner == nil {
		return nil, errors.New("forge command runner is unavailable")
	}
	tool, err := runner.PullRequestTool(ctx)
	if err != nil {
		return nil, err
	}
	c, hash := &cliClient{runner: runner}, url.PathEscape(hash)
	switch tool {
	case "gh":
		return c.githubCommitChecks(ctx, hash)
	case "glab":
		return c.gitlabCommitChecks(ctx, hash)
	case giteaTool:
		data, err := c.api(ctx, tool, "{repository}/commits/"+hash+"/status")
		if commitMissing(err) {
			return nil, ErrCommitNotThere
		} else if err != nil {
			return nil, err
		}
		// The address of a run has no host in it, but its commit's has.
		var about struct {
			URL string `json:"url"`
		}
		_ = json.Unmarshal(data, &about)
		checks, err := parseGiteaChecks(data, about.URL)
		c.giteaCheckActions(ctx, hash, checks)
		return checks, err
	case bitbucketCloudTool:
		checks, err := c.bitbucketCommitChecks(ctx, tool, "{repository}/commit/"+hash+"/statuses?pagelen=100")
		return c.bitbucketPipelineChecks(ctx, checks), err
	case bitbucketServerTool:
		return c.bitbucketCommitChecks(ctx, tool, "rest/build-status/1.0/commits/"+hash+"?limit=100")
	}
	return nil, ErrNoCommitChecks
}

func (c *cliClient) githubCommitChecks(ctx context.Context, hash string) ([]Check, error) {
	base := "repos/{owner}/{repo}/commits/" + hash
	var checks []Check
	for page := 1; page <= commitCheckPages; page++ {
		endpoint := base + "/check-runs?per_page=100"
		if page > 1 {
			endpoint += fmt.Sprintf("&page=%d", page)
		}
		data, err := c.api(ctx, "gh", endpoint)
		if page == 1 && commitMissing(err) {
			return nil, ErrCommitNotThere
		} else if err != nil {
			return checks, err
		}
		more, err := parseGitHubChecks(data)
		if checks = append(checks, more...); err != nil {
			return checks, err
		}
		if len(more) < 100 {
			break
		}
	}
	// Services from before the checks report a status instead.
	data, err := c.api(ctx, "gh", base+"/status?per_page=100")
	if serverLacks(err) {
		return checks, nil
	} else if err != nil {
		return checks, err
	}
	statuses, err := parseGiteaChecks(data, "")
	for i := range statuses {
		statuses[i].App = ""
	}
	return append(checks, statuses...), err
}

// gitlabCommitChecks reads the last pipeline of each kind: one for a push and
// one on a schedule say different things, and one that ran before says nothing.
func (c *cliClient) gitlabCommitChecks(ctx context.Context, hash string) ([]Check, error) {
	data, err := c.api(ctx, "glab", "projects/:fullpath/pipelines?per_page=100&sha="+hash)
	if err != nil {
		return nil, err
	}
	var pipelines []gitlabPipeline
	if err := json.Unmarshal(data, &pipelines); err != nil {
		return nil, fmt.Errorf("decode the pipelines: %w", err)
	}
	if len(pipelines) == 0 {
		// It lists none for a hash that it does not know, too.
		if _, err := c.api(ctx, "glab", "projects/:fullpath/repository/commits/"+hash); commitMissing(err) {
			return nil, ErrCommitNotThere
		} else if err != nil {
			return nil, err
		}
	}
	var checks []Check
	var failed error
	seen := map[string]bool{}
	for _, pipeline := range pipelines {
		kind := pipeline.Source + "\x00" + pipeline.Ref
		if seen[kind] || len(seen) == commitCheckPages {
			continue
		}
		seen[kind] = true
		more, err := c.gitlabChecks(ctx, &pipeline)
		checks, failed = append(checks, more...), cmp.Or(failed, err)
	}
	return checks, failed
}

func (c *cliClient) bitbucketCommitChecks(ctx context.Context, tool, endpoint string) ([]Check, error) {
	data, err := c.bitbucketAPI(ctx, tool, endpoint)
	if commitMissing(err) {
		return nil, ErrCommitNotThere
	} else if err != nil {
		return nil, err
	}
	var statuses struct {
		Values partialList[struct {
			State       string `json:"state"`
			Key         string `json:"key"`
			Name        string `json:"name"`
			URL         string `json:"url"`
			Description string `json:"description"`
		}] `json:"values"`
	}
	if err := json.Unmarshal(data, &statuses); err != nil {
		return nil, fmt.Errorf("decode the checks: %w", err)
	}
	var checks []Check
	for _, status := range statuses.Values.items {
		checks = append(checks, bitbucketCheck(status.State, status.Key, status.Name, status.URL, status.Description))
	}
	return checks, statuses.Values.missed()
}
