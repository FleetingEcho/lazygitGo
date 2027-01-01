package app

import (
	"cmp"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/aichat"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// A chat knows the language servers and can install, turn on and off, and remove
// them. The model only proposes: each time it is the user who presses the button,
// so no file or issue that it read can have a program downloaded or deleted.

const (
	aiServersTool      = "list_language_servers"
	aiServerChangeTool = "change_language_servers"

	aiServerInstall = "install"
	aiServerEnable  = "enable"
	aiServerDisable = "disable"
	aiServerRemove  = "remove"
)

func aiServerTools() []agentAction {
	return []agentAction{
		{
			name: aiServersTool, reads: true, limit: agentReadLimit, run: languageServersAction,
			help: "The language servers (LSP) of lazygitGo's Editor: which are on, installed, or can be installed, and for which files. Look here before you say what is there or is missing.",
			input: agentInput(nil, map[string]any{
				"repo":  agentText(agentRepoHelp),
				"words": agentText("Part of a name, or a file type such as .py. All if left out."),
			}),
		},
		{
			name: aiServerChangeTool, limit: 6 * time.Minute, run: changeLanguageServersAction,
			help: "Offer to install, enable, disable or remove language servers. It puts a button into the chat, and nothing happens until the user presses it. Use it when the user asks for that, in whatever words. What is enabled or disabled is so for all repositories, not one alone.",
			input: agentInput([]string{"action", "servers"}, map[string]any{
				"repo": agentText(agentRepoHelp),
				"action": map[string]any{"type": "string", "enum": []string{aiServerInstall, aiServerEnable, aiServerDisable, aiServerRemove},
					"description": "install downloads the server and turns it on, also to bring one that lazygitGo downloaded up to date. remove deletes the copy that lazygitGo downloaded, or takes out a server that the user added."},
				"servers": map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Their ids from " + aiServersTool + ", or their names."},
			}),
		},
	}
}

type aiServerState struct {
	ID        string   `json:"id"`
	Name      string   `json:"name"`
	Files     []string `json:"files"`
	On        bool     `json:"enabled"`
	Installed bool     `json:"installed"`
	// Ours says that lazygitGo downloaded it, and so can remove it.
	Ours       bool   `json:"downloaded_by_lazygitgo,omitempty"`
	Version    string `json:"version,omitempty"`
	CanInstall bool   `json:"can_be_installed"`
	Custom     bool   `json:"added_by_user,omitempty"`
	Busy       string `json:"busy,omitempty"`
}

type aiServerList struct {
	Where   string          `json:"where"`
	Servers []aiServerState `json:"servers"`
}

// serverPlace is the page whose language servers a call is about: that of the
// repository, or the one on screen. Those of this computer are the same on each.
func (c *agentCall) serverPlace(repo string) (a *app, err error) {
	if repo != "" {
		target, err := c.openTarget(repo)
		if err == nil {
			return target.tab.app, nil
		}
		if _, remote := canonicalRemoteReference(repo); remote {
			return nil, err
		}
	}
	err = c.onMain(func() error {
		if a = c.frontWindow().activeApp(); a == nil {
			return agentFail("unsupported", "no page is open")
		}
		if repo != "" && a.location.IsRemote() {
			return agentFail("repo_not_found", "this repository is not open in lazygitGo, and the page on screen is on another computer")
		}
		return nil
	})
	return a, err
}

// serversReady says why the language servers cannot be told yet.
func (a *app) serversReady() error {
	if a.location.IsRemote() && a.remoteLanguageHostReady() == nil {
		return agentFail("busy", "lazygitGo is still asking the remote host for its language servers; try again in a moment")
	}
	return nil
}

func serverFileTypes(profile languageServerProfile) []string {
	return append(slices.Sorted(maps.Keys(profile.Extensions)), slices.Sorted(maps.Keys(profile.Filenames))...)
}

func languageServersAction(c *agentCall) (any, error) {
	var args struct {
		Repo  string `json:"repo"`
		Words string `json:"words"`
	}
	if err := c.read(&args); err != nil {
		return nil, err
	}
	a, err := c.serverPlace(args.Repo)
	if err != nil {
		return nil, err
	}
	list := aiServerList{Where: "this computer", Servers: []aiServerState{}}
	return &list, c.onMain(func() error {
		if err := a.serversReady(); err != nil {
			return err
		}
		if a.location.IsRemote() {
			list.Where = "the remote host of the repository"
		}
		words := strings.Fields(strings.ToLower(args.Words))
		for _, profile := range languageServerProfilesWithSettings(a.settings.LanguageServers) {
			files := serverFileTypes(profile)
			about := strings.ToLower(profile.ID + " " + profile.Name + " " + profile.Description + " " + strings.Join(files, " "))
			if slices.ContainsFunc(words, func(word string) bool { return !strings.Contains(about, word) }) {
				continue
			}
			one := aiServerState{ID: profile.ID, Name: profile.Name, Files: files, Custom: profile.Custom,
				On: languageServerProfileEnabled(a.settings.LanguageServers, profile), Installed: a.languageServerExecutableAvailable(profile),
				Ours: a.ownedManagedLanguageServer(profile.ID), CanInstall: !profile.Custom && a.canInstallLanguageServer(profile.ID)}
			if managed := a.settings.LanguageServers[profile.ID].Managed; one.Ours && managed != nil && !a.location.IsRemote() {
				one.Version = managed.Version
			}
			switch {
			case a.lsp.installing[profile.ID]:
				one.Busy = "being installed"
			case a.lsp.uninstalling[profile.ID]:
				one.Busy = "being removed"
			}
			list.Servers = append(list.Servers, one)
		}
		return nil
	})
}

type serverChange struct {
	Repo    string   `json:"repo"`
	Action  string   `json:"action"`
	Servers []string `json:"servers"`
}

// serversToChange are those that the change is for and that are not so already.
func (a *app) serversToChange(change serverChange) ([]languageServerProfile, error) {
	if err := a.serversReady(); err != nil {
		return nil, err
	}
	if !slices.Contains([]string{aiServerInstall, aiServerEnable, aiServerDisable, aiServerRemove}, change.Action) {
		return nil, agentFail("invalid_params", "action is one of install, enable, disable and remove")
	}
	if len(change.Servers) == 0 {
		return nil, agentFail("invalid_params", "servers is empty")
	}
	all := languageServerProfilesWithSettings(a.settings.LanguageServers)
	var found []languageServerProfile
	already := ""
	for _, name := range change.Servers {
		profile, ok := serverNamed(all, name)
		if !ok {
			return nil, agentFail("target_not_found", "there is no language server %q; %s has their ids", shorten(name, 80), aiServersTool)
		}
		if slices.ContainsFunc(found, func(one languageServerProfile) bool { return one.ID == profile.ID }) {
			continue
		}
		if a.lsp.installing[profile.ID] || a.lsp.uninstalling[profile.ID] {
			return nil, agentFail("busy", "%s is being installed or removed now", profile.Name)
		}
		on := languageServerProfileEnabled(a.settings.LanguageServers, profile)
		switch change.Action {
		case aiServerInstall:
			if profile.Custom || !a.canInstallLanguageServer(profile.ID) {
				return nil, agentFail("unsupported", "lazygitGo cannot download %s here; the user installs it, and it can be enabled then", profile.Name)
			}
		case aiServerEnable:
			if on {
				already = profile.Name + " is on already"
				continue
			}
			if !profile.Custom && !a.languageServerExecutableAvailable(profile) {
				return nil, agentFail("unsupported", "%s is not installed; install it, which turns it on as well", profile.Name)
			}
		case aiServerDisable:
			if !on {
				already = profile.Name + " is off already"
				continue
			}
		case aiServerRemove:
			if !profile.Custom && !a.ownedManagedLanguageServer(profile.ID) {
				return nil, agentFail("unsupported", "lazygitGo did not download %s, so it cannot remove it; it can be disabled", profile.Name)
			}
		}
		found = append(found, profile)
	}
	if len(found) == 0 {
		return nil, agentFail("unsupported", "%s; nothing is to be done", already)
	}
	return found, nil
}

// serverNamed is a language server by its id, its name or its program.
func serverNamed(all []languageServerProfile, name string) (languageServerProfile, bool) {
	want := squashed(name)
	for _, is := range []func(languageServerProfile) string{
		func(one languageServerProfile) string { return one.ID },
		func(one languageServerProfile) string { return one.Name },
		func(one languageServerProfile) string { return filepath.Base(one.Program) },
	} {
		for _, one := range all {
			if want != "" && squashed(is(one)) == want {
				return one, true
			}
		}
	}
	return languageServerProfile{}, false
}

func changeLanguageServersAction(c *agentCall) (any, error) {
	var change serverChange
	if err := c.read(&change); err != nil {
		return nil, err
	}
	a, err := c.serverPlace(change.Repo)
	if err != nil {
		return nil, err
	}
	var servers []languageServerProfile
	if err := c.onMain(func() (err error) {
		if servers, err = a.serversToChange(change); err != nil || !c.pressed {
			return err
		}
		if a.dialogOpen(true, false) {
			return agentFail("busy", "%s", tr("Close the open dialog first."))
		}
		switch change.Action {
		case aiServerInstall:
			if a.location.IsRemote() && len(servers) > 1 {
				a.installRemoteLanguageServers(a.remoteLanguageHostReady(), servers)
				break
			}
			for _, one := range servers {
				a.installLanguageServer(one.ID)
			}
		case aiServerEnable, aiServerDisable:
			a.loadGoLanguageServerDraft()
			for _, one := range servers {
				a.toggleLanguageServerProfile(one, change.Action == aiServerEnable)
			}
			a.syncGoLanguageServer()
		case aiServerRemove:
			a.confirmServerRemoval(servers)
		}
		c.shell.invalidate()
		return nil
	}); err != nil {
		return nil, err
	}
	if !c.pressed {
		return aiOffered, nil
	}
	if change.Action != aiServerInstall {
		return "Done.", nil
	}
	// The button is at work for as long as the downloads are.
	return "Done.", c.until(func() (bool, error) {
		for _, one := range servers {
			if a.lsp.installing[one.ID] {
				return false, nil
			}
		}
		for _, one := range servers {
			if !languageServerProfileEnabled(a.settings.LanguageServers, one) || !a.languageServerExecutableAvailable(one) && !a.location.IsRemote() {
				return false, agentFail("failed", "%s", trf("Could not install %s", one.Name))
			}
		}
		return true, nil
	})
}

// confirmServerRemoval asks once for all of them.
func (a *app) confirmServerRemoval(servers []languageServerProfile) {
	var names, details []string
	note := func(text string) {
		if !slices.Contains(details, text) {
			details = append(details, text)
		}
	}
	for _, one := range servers {
		names = append(names, one.Name)
		switch {
		case one.Custom:
			note(tr("A server you added yourself leaves the list. Its program stays."))
		case a.location.IsRemote():
			note(tr("This deletes the copy lazygitGo downloaded to the remote host."))
		default:
			note(tr("This deletes lazygitGo's managed copy and disables the language server."))
		}
	}
	host := a.remoteLanguageHostReady()
	roots := map[string]string{}
	for _, one := range servers {
		if managed := a.settings.LanguageServers[one.ID].Managed; managed != nil {
			roots[one.ID] = managed.Root
		}
	}
	a.askConfirm(confirmRequest{
		title: "Remove language servers", message: strings.Join(names, ", "), detail: strings.Join(details, " "), confirmLabel: "Remove", destructive: true,
		run: func() {
			for _, one := range servers {
				switch {
				case one.Custom:
					a.removeCustomLanguageServer(one.ID)
				case a.location.IsRemote():
					a.beginRemoteLanguageServerRemoval(host, one)
				default:
					a.beginManagedLanguageServerRemoval(one.ID, roots[one.ID])
				}
			}
		},
	})
}

// aiServerOffer is what the button of a change does, and for which servers.
func (sh *shell) aiServerOffer(call aichat.Call) (button, names string) {
	change, names := sh.aiServerChange(call)
	return map[string]string{aiServerInstall: "Install", aiServerEnable: "Enable", aiServerDisable: "Disable", aiServerRemove: "Remove"}[change.Action], names
}

func (sh *shell) aiServerChange(call aichat.Call) (change serverChange, names string) {
	_ = readAgentArguments(call.Arguments, &change)
	all := languageServerProfilesWithSettings(sh.currentSettings().LanguageServers)
	var list []string
	for _, name := range change.Servers {
		one, ok := serverNamed(all, name)
		if !ok {
			one.Name = repository.RedactSecrets(name)
		}
		if name = shorten(cmp.Or(one.Name, one.ID), 60); !slices.Contains(list, name) {
			list = append(list, name)
		}
	}
	return change, strings.Join(list, ", ")
}
