package app

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/sshworkspace"
)

// A host or container that is new to the user has none of the language servers
// they use on this computer. Once for each, the app offers to install all that
// are missing there.

const (
	missingServersToastID = "missing-language-servers"
	// remoteToolID precedes the name of a tool that installing a server takes.
	remoteToolID = "tool/"
)

// remoteServerTool is what has to be on a host already for a server to be
// installed there, by its name for the user, and the programs it may be.
func remoteServerTool(id string) (name string, programs []string) {
	switch id {
	case goLanguageServerID:
		return "Go", []string{"go"}
	case "ty", "ruff":
		return "Python", []string{"python3", "python"}
	case "ruby":
		return "RubyGems", []string{"gem"}
	case "csharp":
		return ".NET SDK", []string{"dotnet"}
	case "java", "kotlin":
		return "Java", []string{"java"}
	case "zls":
		return "Zig", []string{"zig"}
	}
	if nodeLanguageServerPackages[id] != nil {
		return "Node.js", []string{"npm"}
	}
	return "", nil
}

// remoteServerToolItems has the probe look for those tools too.
func remoteServerToolItems() (items []string) {
	for _, id := range []string{goLanguageServerID, "typescript", "ty", "ruby", "csharp", "java", "zls"} {
		name, programs := remoteServerTool(id)
		for _, program := range programs {
			items = append(items, remoteToolID+name+":"+program)
		}
	}
	return items
}

// remoteHostName is the name the user knows the open workspace's host by.
func (a *app) remoteHostName() string {
	id := a.location.ProfileID
	if profile, ok := sshworkspace.ContainerProfileFromID(id); ok {
		return profile.Container
	}
	for _, profile := range a.settings.SSHProfiles {
		if profile.ID == id {
			return cmp.Or(profile.Name, profile.Host, id)
		}
	}
	return id
}

// remoteHostKey tells hosts apart. A container made anew under its old name has
// nothing installed, and by default another host name.
func (a *app) remoteHostKey(tools remoteLanguageTools) string {
	if _, container := sshworkspace.ContainerProfileFromID(a.location.ProfileID); container {
		return a.location.ProfileID + "@" + tools.host
	}
	return a.location.ProfileID
}

// mayOfferMissingServers says that the host is worth asking though no file is
// open. What a container is called is known only once it has answered.
func (a *app) mayOfferMissingServers() bool {
	if a.cardOnly || a.settings.LanguageServerOffersOff || !a.location.IsRemote() {
		return false
	}
	_, container := sshworkspace.ContainerProfileFromID(a.location.ProfileID)
	return container || !slices.Contains(a.settings.LanguageServerHosts, a.location.ProfileID)
}

// offerServersAfterOpen looks at the host of the workspace that just opened.
func (a *app) offerServersAfterOpen() {
	if a.mayOfferMissingServers() && !a.lsp.idle {
		a.followLanguageServerHost()
	}
}

// serverOnThisComputer reports a server that is installed here, whatever the
// open workspace is on.
func (a *app) serverOnThisComputer(profile languageServerProfile) bool {
	programs := languageServerExecutableCandidates(a.settings.LanguageServers[profile.ID].Path, profile.Program)
	return slices.ContainsFunc(programs, func(program string) bool {
		_, err := languageServerLookPath(program)
		return err == nil
	}) && a.managedLanguageServerDependenciesAvailable(profile)
}

// missingRemoteServers are the servers on and installed on this computer that
// the host has not and could get, and those that take a tool it lacks.
func (a *app) missingRemoteServers(host *remoteLanguageHost) (missing, blocked []languageServerProfile) {
	for _, profile := range languageServerProfiles {
		if host.tools.programs[profile.ID] != "" || a.lsp.installing[profile.ID] || a.lsp.uninstalling[profile.ID] ||
			!languageServerProfileEnabled(a.settings.LanguageServers, profile) || !a.canInstallLanguageServer(profile.ID) || !a.serverOnThisComputer(profile) {
			continue
		}
		if tool, _ := remoteServerTool(profile.ID); tool != "" && host.tools.programs[remoteToolID+tool] == "" {
			blocked = append(blocked, profile)
		} else {
			missing = append(missing, profile)
		}
	}
	return missing, blocked
}

func serverNames(profiles []languageServerProfile) string {
	var names []string
	for _, profile := range profiles {
		names = append(names, profile.Name)
	}
	if len(names) > 5 {
		return trf("%s and %d more", strings.Join(names[:4], ", "), len(names)-4)
	}
	return strings.Join(names, ", ")
}

// offerMissingServers asks once for each host, when it has just answered.
func (a *app) offerMissingServers(host *remoteLanguageHost) {
	if !a.mayOfferMissingServers() || a.remoteLanguageHostReady() != host {
		return
	}
	key := a.remoteHostKey(host.tools)
	if slices.Contains(a.settings.LanguageServerHosts, key) {
		return
	}
	missing, blocked := a.missingRemoteServers(host)
	if len(missing) == 0 {
		return
	}
	// The containers that had this name before are gone.
	a.settings.LanguageServerHosts = append(slices.DeleteFunc(slices.Clone(a.settings.LanguageServerHosts), func(one string) bool {
		return strings.HasPrefix(one, a.location.ProfileID+"@")
	}), key)
	a.saveSettings()
	if a.lsp.installPrompted == nil {
		a.lsp.installPrompted = make(map[string]bool)
	}
	for _, profile := range missing {
		// Not once more for the file that is open.
		a.lsp.installPrompted[a.languageServerPromptKey(profile.ID)] = true
	}
	description := trf("You use them on this computer, and %s does not have them: %s.", a.remoteHostName(), serverNames(missing))
	if len(blocked) > 0 {
		var tools []string
		for _, profile := range blocked {
			if tool, _ := remoteServerTool(profile.ID); !slices.Contains(tools, tool) {
				tools = append(tools, tool)
			}
		}
		description += " " + trf("Not included, as they need %s there first: %s.", strings.Join(tools, ", "), serverNames(blocked))
	}
	a.notifyToast(appToast{
		id: missingServersToastID, kind: "info", title: "Install your language servers here too?", description: description,
		action: "Install all", onAction: func() { a.installRemoteLanguageServers(host, missing) },
		moreActions: []appToastAction{{label: "Never show again", onAction: a.hideLanguageServerOffers}},
		timeout:     20 * time.Second, keepTimeout: true,
	})
}

// installRemoteLanguageServers installs them one after the other, as each takes
// sessions of the connection, and tells of them all in one notification.
func (a *app) installRemoteLanguageServers(host *remoteLanguageHost, profiles []languageServerProfile) {
	if host == nil || a.remoteLanguageHostReady() != host {
		a.notify("info", tr("Language servers"), tr("The connection has changed. Install them in Settings > LSP."))
		return
	}
	profiles = slices.DeleteFunc(slices.Clone(profiles), func(profile languageServerProfile) bool {
		return a.lsp.installing[profile.ID] || a.lsp.uninstalling[profile.ID] || !a.canInstallLanguageServer(profile.ID)
	})
	if len(profiles) == 0 {
		return
	}
	if a.lsp.installing == nil {
		a.lsp.installing = make(map[string]bool)
	}
	connections := make([]languageServerConnection, len(profiles))
	for i := range profiles {
		id := profiles[i].ID
		profiles[i].Version = a.settings.LanguageServers[id].Version
		a.lsp.installing[id] = true
		connections[i] = a.stopLanguageServerForLifecycle(id)
	}
	name := a.remoteHostName()
	progress := func(at int) {
		a.notifyToast(appToast{id: missingServersToastID, kind: toastWorking, title: trf("Installing language servers on %s", name),
			description: fmt.Sprintf("%d / %d · %s", at+1, len(profiles), profiles[at].Name), timeout: -1})
	}
	progress(0)
	client, tools := host.client, host.tools
	go func() {
		defer a.recoverBackground()
		var failed []languageServerProfile
		var reasons []string
		for i, profile := range profiles {
			waitForLanguageServerClose(connections[i])
			err := installLanguageServerOnHost(client, tools, profile)
			if err != nil {
				failed = append(failed, profile)
				reasons = append(reasons, profile.Name+": "+safeError(err))
			}
			a.update(func() {
				delete(a.lsp.installing, profile.ID)
				if err == nil {
					a.remoteLanguageServerInstalled(profile)
				}
				if i+1 < len(profiles) {
					progress(i + 1)
				}
			})
		}
		a.update(func() {
			if len(failed) == 0 {
				a.notifyToast(appToast{id: missingServersToastID, kind: "success", title: trf("Language servers installed on %s", name), description: serverNames(profiles)})
			} else {
				a.notifyToast(appToast{id: missingServersToastID, kind: "error",
					title:       trf("%d of %d language servers could not be installed", len(failed), len(profiles)),
					description: strings.Join(reasons, "\n"), action: "Try again",
					onAction: func() { a.installRemoteLanguageServers(a.remoteLanguageHostReady(), failed) }})
			}
			if a.lsp.remote == host {
				a.lookAtRemoteLanguageHost(host, true)
			}
			a.syncGoLanguageServer()
		})
	}()
}
