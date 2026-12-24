package app

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// TestLivePublishAndClone takes a folder online and back through the app's own
// dialogs, on the throwaway Gitea or Forgejo servers LAZYGITGO_LIVE_FORGE lists.
func TestLivePublishAndClone(t *testing.T) {
	path := os.Getenv("LAZYGITGO_LIVE_FORGE")
	if path == "" {
		t.Skip("set LAZYGITGO_LIVE_FORGE to a list of throwaway projects")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var targets []struct {
		Name, Provider string
		Env            []string
	}
	if err := json.Unmarshal(data, &targets); err != nil {
		t.Fatal(err)
	}
	for _, target := range targets {
		if target.Provider != hostingProviderGitea {
			continue
		}
		t.Run(target.Name, func(t *testing.T) {
			var server, token string
			for _, entry := range target.Env {
				name, value, _ := strings.Cut(entry, "=")
				switch name {
				case "GITEA_URL":
					server = value
				case "GITEA_TOKEN":
					token = value
				}
			}
			livePublishAndClone(t, server, token)
		})
	}
}

func livePublishAndClone(t *testing.T, server, token string) {
	home := t.TempDir()
	// Git signs in with a credential helper, as on a user's machine.
	t.Setenv("LIVE_TOKEN", token)
	config := filepath.Join(home, "gitconfig")
	if err := os.WriteFile(config, []byte("[user]\n\tname = Live\n\temail = live@example.com\n[init]\n\tdefaultBranch = main\n[credential]\n\thelper = \"!f() { echo username=token; echo password=$LIVE_TOKEN; }; f\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_CONFIG_GLOBAL", config)
	name := fmt.Sprintf("made-%d", time.Now().UnixNano())
	source := filepath.Join(home, name)
	git := func(dir string, args ...string) string {
		t.Helper()
		command := exec.Command("git", args...)
		command.Dir = dir
		out, err := command.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	if err := os.Mkdir(source, 0o755); err != nil {
		t.Fatal(err)
	}
	git(source, "init", "-q")
	if err := os.WriteFile(filepath.Join(source, "a.txt"), []byte("one\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	git(source, "add", ".")
	git(source, "commit", "-qm", "First")

	account := hostingAccount{ID: "live", Provider: hostingProviderGitea, URL: server}
	keychain := &fakeSSHKeychain{}
	if err := keychain.Set(string(hostingSecretRef(account)), []byte(token)); err != nil {
		t.Fatal(err)
	}
	start := func() *harness {
		h := cloneTestApp(t, repository.Opener{})
		h.app.sshSecretBackend = keychain
		h.app.settings.HostingAccounts = []hostingAccount{account}
		h.app.settings.HostingSource = account.ID
		return h
	}

	h := start()
	h.app.path = source
	h.open(t)
	if h.app.state != stateReady {
		t.Fatalf("the folder did not open: %s", h.app.errMessage)
	}
	h.app.openPublishRepository()
	h.waitFor(t, "the owners", func() bool { return !h.app.publish.loading })
	if h.app.publish.err != "" || h.app.publish.name != name {
		t.Fatalf("name %q, problem %q", h.app.publish.name, h.app.publish.err)
	}
	owner := h.app.publish.owner
	defer func() {
		request, _ := http.NewRequest(http.MethodDelete, server+"/api/v1/repos/"+owner+"/"+name, nil)
		request.Header.Set("Authorization", "token "+token)
		if response, err := http.DefaultClient.Do(request); err != nil {
			t.Error(err)
		} else if response.Body.Close(); response.StatusCode != http.StatusNoContent {
			t.Errorf("%s/%s was not deleted: %s", owner, name, response.Status)
		}
	}()
	h.app.beginPublishRepository()
	h.waitFor(t, "the pushed branch", func() bool {
		if h.app.publish.err != "" || h.app.showRemoteForm || h.app.actionError != "" {
			t.Fatalf("publishing failed: %q %q", h.app.publish.err, h.app.actionError)
		}
		return !h.app.actionBusy && exec.Command("git", "-C", source, "rev-parse", "main@{upstream}").Run() == nil
	})
	if got := git(source, "rev-parse", "--abbrev-ref", "main@{upstream}"); got != "origin/main" {
		t.Errorf("the branch follows %q", got)
	}

	h = start()
	h.app.openCloneForm()
	h.app.cloneParent = filepath.Join(home, "clones")
	if err := os.Mkdir(h.app.cloneParent, 0o755); err != nil {
		t.Fatal(err)
	}
	h.app.openClonePicker()
	h.waitFor(t, "the repositories", func() bool { return !h.app.clonePicker.loading })
	h.app.clonePicker.query = name
	h.refresh()
	if err := h.tester.Click("Choose " + owner + "/" + name); err != nil {
		t.Fatalf("%v: %q %q", err, h.app.clonePicker.err, h.texts())
	}
	h.refresh()
	// The app clones over HTTPS and SSH only, and these servers speak plain
	// HTTP: what the picker chose is checked with Git itself.
	if want := server + "/" + owner + "/" + name + ".git"; h.app.cloneURL != want {
		t.Fatalf("the form has %q, want %q", h.app.cloneURL, want)
	}
	cloned := filepath.Join(h.app.cloneParent, name)
	git(home, "clone", "-q", h.app.cloneURL, cloned)
	if got, want := git(cloned, "rev-parse", "HEAD"), git(source, "rev-parse", "HEAD"); got != want {
		t.Errorf("the clone is at %s, want %s", got, want)
	}
}
