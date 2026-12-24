package forge_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/forge"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// giteaCall sends a call the app itself never makes, to set a scene or to
// clear up. It is for a Gitea or Forgejo target.
func (l *live) giteaCall(method, path string, body any, out any) {
	l.Helper()
	values := map[string]string{}
	for _, entry := range l.target.Env {
		name, value, _ := strings.Cut(entry, "=")
		values[name] = value
	}
	data, _ := json.Marshal(body)
	request, err := http.NewRequestWithContext(l.ctx, method, values["GITEA_URL"]+"/api/v1/"+path, bytes.NewReader(data))
	if err != nil {
		l.Fatal(err)
	}
	request.Header.Set("Authorization", "token "+values["GITEA_TOKEN"])
	request.Header.Set("Content-Type", "application/json")
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		l.Fatal(err)
	}
	defer response.Body.Close()
	answer, _ := io.ReadAll(response.Body)
	if response.StatusCode >= 300 {
		l.Fatalf("%s %s: %s: %s", method, path, response.Status, answer)
	}
	if out != nil {
		if err := json.Unmarshal(answer, out); err != nil {
			l.Fatal(err)
		}
	}
}

// TestLiveRepositories lists what each account reaches, and on Gitea and
// Forgejo creates a repository, pushes to it and deletes it again.
func TestLiveRepositories(t *testing.T) {
	for _, target := range liveTargets(t) {
		if !forge.CanHostRepositories(forge.Provider(target.Provider)) {
			continue
		}
		t.Run(target.Name, func(t *testing.T) {
			l := openLive(t, target)
			host := forge.NewRepositoryHost(repository.NewHostingAccountRunner(target.Provider, target.Env))
			list := func() map[string]forge.HostedRepository {
				t.Helper()
				found := map[string]forge.HostedRepository{}
				if _, err := host.List(l.ctx, func(page []forge.HostedRepository) {
					for _, item := range page {
						found[item.FullName] = item
					}
				}); err != nil {
					t.Fatal(err)
				}
				return found
			}
			for name, item := range list() {
				if item.HTTPS == "" || item.SSH == "" || item.UpdatedAt.IsZero() {
					t.Errorf("%s is incomplete: %+v", name, item)
				}
			}
			owners, err := host.Owners(l.ctx)
			if err != nil || len(owners) == 0 || !owners[0].Self {
				t.Fatalf("owners = %+v, %v", owners, err)
			}
			if target.Provider != repository.PullRequestGitea {
				return
			}
			name := "made-" + strings.ReplaceAll(l.stamp, "-", "")
			created, err := host.Create(l.ctx, forge.NewRepository{Owner: owners[0], Name: name, Description: "A live test", Visibility: forge.VisibilityPrivate})
			if err != nil {
				t.Fatal(err)
			}
			defer l.giteaCall(http.MethodDelete, "repos/"+created.FullName, nil, nil)
			if !created.Private || !strings.HasSuffix(created.HTTPS, "/"+name+".git") {
				t.Errorf("created = %+v", created)
			}
			if _, ok := list()[created.FullName]; !ok {
				t.Error("the new repository is not listed")
			}
			if _, err := host.Create(l.ctx, forge.NewRepository{Owner: owners[0], Name: name}); err == nil {
				t.Error("a second one of the same name was created")
			} else {
				t.Logf("the same name again: %v", err)
			}
		})
	}
}

// TestLiveAutoMerge has the server merge a request once a check it holds open
// succeeds. Only on Gitea and Forgejo can the test set a check itself.
func TestLiveAutoMerge(t *testing.T) {
	for _, target := range liveTargets(t) {
		if target.Provider != repository.PullRequestGitea {
			continue
		}
		t.Run(target.Name, func(t *testing.T) {
			l := openLive(t, target)
			branch := "auto/" + l.stamp
			l.git("checkout", "-q", "-b", branch)
			l.write("auto-"+l.stamp+".txt", "auto\n")
			sha := l.commit("feat: merge by itself")
			l.git("push", "-q", "origin", branch)
			request, err := l.client.Create(l.ctx, forge.NewRequest{Source: branch, Target: l.main, Title: "Merge by itself " + l.stamp})
			if err != nil {
				t.Fatal(err)
			}
			project := strings.TrimPrefix(strings.SplitN(request.URL, "/pulls/", 2)[0], "http://")
			_, project, _ = strings.Cut(project, "/")
			check := func(state string) {
				l.giteaCall(http.MethodPost, fmt.Sprintf("repos/%s/statuses/%s", project, sha), map[string]string{"state": state, "context": "live"}, nil)
			}
			until := func(what string, done func(forge.Standing) bool) forge.Standing {
				t.Helper()
				for deadline := time.Now().Add(20 * time.Second); ; time.Sleep(300 * time.Millisecond) {
					standing, err := l.client.Standing(l.ctx, request)
					if err == nil && done(standing) {
						return standing
					}
					if time.Now().After(deadline) {
						t.Fatalf("%s never came: %+v, %v", what, standing, err)
					}
				}
			}
			has := func(kind forge.ActionKind) func(forge.Standing) bool {
				return func(s forge.Standing) bool { _, ok := s.Offer(kind); return ok }
			}
			// Only a target that requires checks makes the server wait for them.
			check("pending")
			if standing, err := l.client.Standing(l.ctx, request); err != nil || has(forge.ActionAutoMerge)(standing) {
				t.Fatalf("offered without required checks: %+v, %v", standing, err)
			}
			l.giteaCall(http.MethodPost, "repos/"+project+"/branch_protections", map[string]any{"rule_name": l.main, "branch_name": l.main,
				"enable_push": true, "enable_status_check": true, "status_check_contexts": []string{"live"}}, nil)
			defer l.giteaCall(http.MethodDelete, "repos/"+project+"/branch_protections/"+l.main, nil, nil)
			until("the offer", has(forge.ActionAutoMerge))
			auto := forge.Action{Kind: forge.ActionAutoMerge, Method: forge.MergeSquash, Message: "By itself " + l.stamp, ExpectedHead: sha, DeleteBranch: true}
			if err := l.client.Perform(l.ctx, request, auto); err != nil {
				t.Fatal(err)
			}
			until("the wait", func(s forge.Standing) bool { return s.AutoMerging })
			if err := l.client.Perform(l.ctx, request, forge.Action{Kind: forge.ActionCancelAutoMerge}); err != nil {
				t.Fatal(err)
			}
			until("the offer after taking it back", has(forge.ActionAutoMerge))
			if err := l.client.Perform(l.ctx, request, auto); err != nil {
				t.Fatal(err)
			}
			check("success")
			until("the merge", func(s forge.Standing) bool { return !has(forge.ActionClose)(s) })
			l.git("fetch", "-q", "--prune", "origin")
			if subject := l.git("log", "-1", "--format=%s", "origin/"+l.main); !strings.HasPrefix(subject, "By itself "+l.stamp) {
				t.Errorf("merged as %q", subject)
			}
			if left := l.git("branch", "-r", "--list", "origin/"+branch); left != "" {
				t.Errorf("the branch was left: %s", left)
			}
			if err := l.client.Perform(l.ctx, request, auto); err == nil {
				t.Error("a merged request was told to merge later")
			}
		})
	}
}
