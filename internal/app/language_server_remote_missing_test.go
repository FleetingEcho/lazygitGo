package app

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/FleetingEcho/lazygitGo/internal/workspace"
)

// A host new to the user is offered what they use on this computer, once, and a
// press on Install all installs each, with stand-ins for the package manager.
func TestNewHostIsOfferedTheLanguageServersOfThisComputer(t *testing.T) {
	client := connectTestSSH(t)
	home := t.TempDir()
	const npm = `#!/bin/sh
while [ "$1" != --prefix ]; do shift; done
to=$2/node_modules/.bin
mkdir -p "$to"
case "$*" in *basedpyright*) echo 'no network' >&2; exit 1 ;; esac
printf '#!/bin/sh\necho Version 7.1.0\n' >"$to/tsc"
chmod 755 "$to/tsc"
`
	writeTestFiles(t, home, map[string]string{"bin/node": "#!/bin/sh\n", "bin/npm": npm, "work/a.txt": "a\n"})
	for _, name := range []string{"node", "npm"} {
		if err := os.Chmod(filepath.Join(home, "bin", name), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	look := languageServerLookPath
	t.Cleanup(func() { languageServerLookPath = look })
	here := []string{"tsc-here", "basedpyright-langserver", "gopls"}
	languageServerLookPath = func(program string) (string, error) {
		if slices.Contains(here, program) {
			return program, nil
		}
		return "", exec.ErrNotFound
	}
	h := menuTestApp(t)
	a := h.app
	a.pathUserData = t.TempDir()
	root := filepath.Join(home, "work")
	a.location = workspace.Location{Kind: workspace.SSH, ProfileID: "server", Root: root}
	a.session, a.snapshot = nil, repository.Snapshot{Root: root}
	a.plainRemote = &plainRemoteFolder{client: client, ssh: client, root: root}
	a.settings.LanguageServers = map[string]languageServerSettings{
		"typescript": {Path: "tsc-here"}, "basedpyright": {}, "go": {}, "ruff": {Disabled: true}, "yaml": {},
	}
	t.Cleanup(a.lsp.resetRepository)
	// What the host would answer.
	a.followLanguageServerHost()
	host := a.lsp.remote
	h.waitFor(t, "the host's answer", func() bool { return host.ready && !host.looking })
	if host.tools.host == "" {
		t.Error("the host does not say its name")
	}
	tools := remoteLanguageTools{managed: filepath.Join(home, "servers"), system: "linux", machine: "amd64", programs: map[string]string{remoteToolID + "Node.js": "/npm"},
		environment: []string{"PATH=" + filepath.Join(home, "bin") + ":/usr/bin:/bin"}}
	host.tools = tools
	a.settings.LanguageServerHosts, a.pendingToasts = nil, nil
	a.offerMissingServers(host)
	if len(a.pendingToasts) != 1 {
		t.Fatalf("%#v", a.pendingToasts)
	}
	offer := a.pendingToasts[0]
	first, left, _ := strings.Cut(offer.description, "Not included")
	if !strings.Contains(first, "TypeScript") || !strings.Contains(first, "BasedPyright") || strings.Contains(first, "YAML") || strings.Contains(offer.description, "Ruff") ||
		!strings.Contains(left, "Go") || !strings.Contains(left, mustLanguageServerProfile(t, "go").Name) {
		t.Errorf("%q", offer.description)
	}
	h.refresh()
	(&agentWindow{t: t, tt: h.tester}).shot("lsp-new-host")
	if err := h.tester.Click("Install all"); err != nil {
		t.Fatal(err)
	}
	if !a.lsp.installing["typescript"] || !a.lsp.installing["basedpyright"] || a.lsp.installing["go"] {
		t.Errorf("installing %v", a.lsp.installing)
	}
	h.waitFor(t, "the installation", func() bool { return h.tester.HasText("1 of 2 language servers could not be installed") })
	(&agentWindow{t: t, tt: h.tester}).shot("lsp-new-host-done")
	if found, _ := filepath.Glob(filepath.Join(tools.managed, "typescript", "*", "bin", "tsc")); len(found) != 1 || len(a.lsp.installing) != 0 {
		t.Errorf("installed %q, still at %v", found, a.lsp.installing)
	}
	if !slices.ContainsFunc(h.tester.Texts(), func(text string) bool { return strings.Contains(text, "no network") }) {
		t.Errorf("it does not say why: %q", h.tester.Texts())
	}
	h.waitFor(t, "the second look", func() bool { return !host.looking })

	// Once only, also after a restart.
	host.tools, a.pendingToasts = tools, nil
	if a.offerMissingServers(host); len(a.pendingToasts) != 0 || a.mayOfferMissingServers() || !slices.Equal(loadAppSettings(a.pathUserData).LanguageServerHosts, []string{"server"}) {
		t.Errorf("offered again: %#v", a.pendingToasts)
	}
	// A container made anew under its old name is new.
	a.location.ProfileID = "container.docker.web"
	for i, name := range []string{"1a2b", "1a2b", "3c4d"} {
		host.tools.host, a.pendingToasts = name, nil
		if a.offerMissingServers(host); (len(a.pendingToasts) == 1) != (i != 1) {
			t.Errorf("%s, time %d: %d offers", name, i, len(a.pendingToasts))
		}
	}
	if want := []string{"server", "container.docker.web@3c4d"}; !slices.Equal(a.settings.LanguageServerHosts, want) {
		t.Errorf("%q", a.settings.LanguageServerHosts)
	}
	a.hideLanguageServerOffers()
	host.tools.host, a.pendingToasts = "5e6f", nil
	if a.offerMissingServers(host); len(a.pendingToasts) != 0 {
		t.Error("offered after Never show again")
	}
}
