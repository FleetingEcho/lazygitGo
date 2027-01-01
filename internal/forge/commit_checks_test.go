package forge

import (
	"errors"
	"testing"
)

func TestCommitChecksOfEveryService(t *testing.T) {
	const github, gitlab = "repos/{owner}/{repo}/commits/abc", "projects/:fullpath/"
	for name, test := range map[string]struct {
		server *checkServer
		want   []string // name and how it ended
		fails  error
	}{
		"GitHub": {&checkServer{tool: "gh", answers: map[string]string{
			github + "/check-runs": `{"check_runs":[{"name":"build","status":"completed","conclusion":"failure","html_url":"https://github.com/o/r/actions/runs/7/job/70","app":{"slug":"github-actions"}}]}`,
			github + "/status":     `{"statuses":[{"context":"deploy","state":"success","target_url":"https://example.com/1"}]}`,
		}}, []string{"build failure", "deploy success"}, nil},
		"GitHub, not pushed": {&checkServer{tool: "gh", errs: map[string]error{github + "/check-runs": errors.New("gh: No commit found for SHA: abc (HTTP 422)")}}, nil, ErrCommitNotThere},
		// The second pipeline is the same kind, from before.
		"GitLab": {&checkServer{tool: "glab", answers: map[string]string{
			gitlab + "pipelines":             `[{"id":2,"project_id":9,"source":"push","ref":"main"},{"id":1,"project_id":9,"source":"push","ref":"main"}]`,
			"projects/9/pipelines/2/jobs":    `[{"id":5,"name":"test","status":"success"}]`,
			"projects/9/pipelines/1/jobs":    `[{"id":4,"name":"test","status":"failed"}]`,
			"projects/9/pipelines/2/bridges": `[]`,
		}}, []string{"test success"}, nil},
		"GitLab, without CI": {&checkServer{tool: "glab", answers: map[string]string{gitlab + "pipelines": `[]`, gitlab + "repository/commits/abc": `{}`}}, nil, nil},
		"GitLab, not pushed": {&checkServer{tool: "glab", answers: map[string]string{gitlab + "pipelines": `[]`}}, nil, ErrCommitNotThere},
		"Gitea": {&checkServer{tool: giteaTool, answers: map[string]string{
			"{repository}/commits/abc/status": `{"url":"https://git.example.com/api/v1/repos/o/r/statuses/abc","statuses":[{"context":"ci","status":"failure","target_url":"/o/r/x"}]}`,
		}}, []string{"ci failure"}, nil},
		"Bitbucket": {&checkServer{tool: bitbucketCloudTool, answers: map[string]string{
			"{repository}/commit/abc/statuses": `{"values":[{"state":"SUCCESSFUL","key":"k","name":"pipe"}]}`,
		}}, []string{"pipe success"}, nil},
		"Bitbucket Server": {&checkServer{tool: bitbucketServerTool, answers: map[string]string{
			"rest/build-status/1.0/commits/abc": `{"values":[{"state":"FAILED","key":"k","name":"jenkins"}]}`,
		}}, []string{"jenkins failure"}, nil},
		"Gerrit": {&checkServer{tool: "gerrit"}, nil, ErrNoCommitChecks},
	} {
		t.Run(name, func(t *testing.T) {
			checks, err := CommitChecks(t.Context(), test.server, "abc")
			if !errors.Is(err, test.fails) {
				t.Fatalf("%v", err)
			}
			if len(checks) != len(test.want) {
				t.Fatalf("%+v", checks)
			}
			for i, check := range checks {
				if check.Name+" "+check.Conclusion != test.want[i] {
					t.Errorf("%+v, not %s", check, test.want[i])
				}
			}
			if name == "Gitea" && checks[0].URL != "https://git.example.com/o/r/x" {
				t.Error(checks[0].URL)
			}
			if name == "GitHub" && (!checks[0].Can(CheckLog) || checks[0].Job != "70") {
				t.Errorf("%+v", checks[0])
			}
		})
	}
	// What cannot be read is not the same as no checks.
	server := &checkServer{tool: "gh", errs: map[string]error{github + "/check-runs": errors.New("gh: Bad Gateway (HTTP 502)")}}
	if _, err := CommitChecks(t.Context(), server, "abc"); err == nil || errors.Is(err, ErrCommitNotThere) {
		t.Error(err)
	}
}
