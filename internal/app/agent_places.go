package app

import (
	"bytes"
	"cmp"
	"context"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"
	"unicode/utf16"

	"github.com/FleetingEcho/lazygitGo/internal/container"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/FleetingEcho/lazygitGo/internal/safego"
	"github.com/FleetingEcho/lazygitGo/internal/sshworkspace"
	"github.com/FleetingEcho/lazygitGo/internal/workspace"
)

// The repositories an agent may use, and the places others can be opened from.

const agentPlacesWait = 7 * time.Second

type listedRepository struct {
	// Repo is what the other tools take as repo.
	Repo   string `json:"repo"`
	Name   string `json:"name"`
	Where  string `json:"where"`
	Branch string `json:"branch,omitempty"`
	Shown  bool   `json:"shown,omitempty"`
	Ready  bool   `json:"ready"`
}

type listedRepositories struct {
	Repositories []listedRepository `json:"repositories"`
	NotAllowed   int                `json:"open_but_not_allowed,omitempty"`
	Started      string             `json:"started_in,omitempty"`
}

// permitted says that a caller may use a repository without a question.
func (c *agentCall) permitted(path, owner string) bool {
	if c.who.bound != "" {
		return cleanRepoPath(path) == cleanRepoPath(c.who.bound)
	}
	home := cmp.Or(gitHome(path), owner)
	if c.who.own || c.who.Folder != "" && gitHome(enclosingCheckout(cleanRepoPath(c.who.Folder))) == home || insideFolder(c.who.Folder, path) {
		return true
	}
	desk := &c.shell.agents
	desk.mu.Lock()
	defer desk.mu.Unlock()
	if !desk.allowed[c.who.Session+"\x00"+home] {
		return false
	}
	c.task.usesLeave(home)
	return true
}

// placeKind is where a repository is, in a word.
func placeKind(address string) string {
	if location, err := workspace.Parse(address); err == nil && location.IsRemote() {
		if profile, ok := sshworkspace.ContainerProfileFromID(location.ProfileID); ok {
			return profile.Engine
		}
		return "ssh"
	}
	if _, _, ok := repository.WSLLocation(address); ok {
		return "wsl"
	}
	return "local"
}

func listRepositoriesAction(c *agentCall) (any, error) {
	if err := c.read(&struct{}{}); err != nil {
		return nil, err
	}
	type open struct {
		listed listedRepository
		owner  string
	}
	var all []open
	err := c.onMain(func() error {
		for _, t := range c.shell.allTabs() {
			if !t.repository() || t.isTerminals() || t.app.editorOnlyWorkspace() {
				continue
			}
			address := t.path()
			all = append(all, open{listedRepository{Repo: address, Name: repoName(address), Where: placeKind(address), Branch: t.app.snapshot.Branch,
				Shown: c.shell.shows(t.app), Ready: t.app.state == stateReady && !t.app.connectionHeld() && !t.app.connectionEnded()}, cmp.Or(t.app.openedMainWorktreePath(), address)})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	result := listedRepositories{Repositories: []listedRepository{}, Started: enclosingCheckout(cleanRepoPath(c.who.Folder))}
	for _, one := range all {
		if !c.permitted(one.listed.Repo, one.owner) {
			result.NotAllowed++
			continue
		}
		result.Repositories = append(result.Repositories, one.listed)
	}
	return result, nil
}

type listedContainer struct {
	Kind    string `json:"kind"`
	Name    string `json:"name"`
	Context string `json:"context,omitempty"`
	Image   string `json:"image,omitempty"`
	Folder  string `json:"start_folder,omitempty"`
	Paused  bool   `json:"paused,omitempty"`
}

type listedPlaces struct {
	Containers []listedContainer `json:"containers"`
	WSL        []string          `json:"wsl"`
	SSH        []string          `json:"ssh"`
	Problems   []string          `json:"problems,omitempty"`
}

// agentContainers are the running containers of every engine and context, and
// what could not be asked.
var agentContainers = func(ctx context.Context) ([]container.Container, []string) {
	places := container.Places(ctx)
	results := make([][]container.Container, len(places)+1)
	problems := make([]string, len(places)+1)
	var asking safego.Group
	asking.Go(func() {
		found, err := container.List(ctx)
		if results[0] = found; err != nil && !strings.Contains(err.Error(), container.ErrNoEngine.Error()) {
			problems[0] = "containers: " + shorten(redactDiagnostics(err.Error()), 200)
		}
	})
	for i, place := range places {
		if place.Current {
			continue
		}
		asking.Go(func() {
			found, err := container.ListAt(ctx, place)
			if results[i+1] = found; err != nil {
				problems[i+1] = place.Engine + " " + place.Context + ": " + shorten(redactDiagnostics(err.Error()), 200)
			}
		})
	}
	if err := asking.Wait(); err != nil {
		problems = append(problems, "containers: "+err.Error())
	}
	return mergeContainers(results), slices.DeleteFunc(problems, func(text string) bool { return text == "" })
}

// wslDistributions are the names of the distributions there are.
func wslDistributions(ctx context.Context) ([]string, error) {
	if runtime.GOOS != "windows" {
		return nil, nil
	}
	command := exec.CommandContext(ctx, "wsl.exe", "--list", "--quiet")
	repository.ConfigureBackgroundCommand(command)
	out, err := command.Output()
	if err != nil {
		return nil, err
	}
	return readWSLList(out), nil
}

// readWSLList reads what wsl.exe lists, which it writes in UTF-16 unless told
// otherwise.
func readWSLList(out []byte) []string {
	if bytes.IndexByte(out, 0) >= 0 {
		units := make([]uint16, 0, len(out)/2)
		for i := 0; i+1 < len(out); i += 2 {
			units = append(units, uint16(out[i])|uint16(out[i+1])<<8)
		}
		out = []byte(string(utf16.Decode(units)))
	}
	var names []string
	for line := range strings.Lines(string(out)) {
		if name := strings.TrimSpace(strings.TrimPrefix(line, "\ufeff")); name != "" && !strings.HasPrefix(name, "docker-desktop") {
			names = append(names, name)
		}
	}
	return names
}

func listPlacesAction(c *agentCall) (any, error) {
	if err := c.read(&struct{}{}); err != nil {
		return nil, err
	}
	result := listedPlaces{Containers: []listedContainer{}, WSL: []string{}, SSH: []string{}}
	if err := c.onMain(func() error {
		for _, profile := range c.shell.currentSettings().SSHProfiles {
			result.SSH = append(result.SSH, profile.Name)
		}
		return nil
	}); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(c.ctx, agentPlacesWait)
	defer cancel()
	found, problems := agentContainers(ctx)
	result.Problems = problems
	for _, one := range found {
		result.Containers = append(result.Containers, listedContainer{one.Engine, one.Name, cmp.Or(one.Context, one.Pinned), shorten(one.Image, 120), one.Workdir, one.Paused})
	}
	names, err := wslDistributions(ctx)
	if err != nil {
		result.Problems = append(result.Problems, "wsl: "+shorten(redactDiagnostics(err.Error()), 200))
	}
	result.WSL = append(result.WSL, names...)
	return result, nil
}

type openArguments struct {
	agentWhere
	Address string `json:"address"`
	Kind    string `json:"kind"`
	Name    string `json:"name"`
	Context string `json:"context"`
	Host    string `json:"host"`
	User    string `json:"user"`
	Port    int    `json:"port"`
	Path    string `json:"path"`
	Note    string `json:"note"`
}

var agentPlaceKinds = []string{"local", "wsl", "ssh", container.Docker, container.Podman}

// repositoryAddress is what the app opens for the arguments. It asks the engine
// about a container, so that one which cannot be opened is refused with why.
func (c *agentCall) repositoryAddress(args openArguments) (string, error) {
	invalid := func(format string, a ...any) (string, error) { return "", agentFail("invalid_params", format, a...) }
	if args.Note, args.Where = "", ""; args == (openArguments{}) {
		return "", nil // the one it was started in
	}
	for _, local := range []*string{&args.Address, &args.Path} {
		// An agent says . for where it is, which is not where the app is.
		if name := strings.TrimSpace(*local); (name == "." || name == ".." || strings.HasPrefix(name, "./") || strings.HasPrefix(name, "../")) && c.who.Folder != "" {
			*local = filepath.Join(c.who.Folder, name)
		}
	}
	if args.Address != "" {
		args.Address = drivePath(args.Address)
	} else if args.Kind == "" || args.Kind == "local" {
		args.Path = drivePath(args.Path)
	}
	var profiles []sshworkspace.Profile
	if err := c.onMain(func() error { profiles = slices.Clone(c.shell.currentSettings().SSHProfiles); return nil }); err != nil {
		return "", err
	}
	if args.Address != "" {
		if args.Kind+args.Name+args.Path+args.Host != "" {
			return invalid("give either address, or kind with its parts")
		}
		scheme, rest, named := strings.Cut(strings.TrimSpace(args.Address), "://")
		if name, folder, _ := strings.Cut(rest, "/"); named && container.ValidEngine(strings.ToLower(scheme)) {
			args.Kind, args.Name = strings.ToLower(scheme), name
			if folder != "" {
				args.Path = "/" + folder
			}
		} else {
			address := resolveAddress(args.Address, profiles)
			switch {
			case address.problem != "":
				return invalid("%s", address.problem)
			case address.ssh != nil:
				return "", unsavedSSH()
			}
			return address.path, nil
		}
	}
	args.Path, args.Name = strings.TrimSpace(args.Path), strings.TrimSpace(args.Name)
	rooted := strings.HasPrefix(args.Path, "/")
	switch args.Kind {
	case "", "local":
		if args.Path == "" {
			return invalid("path is required")
		}
		return expandHome(args.Path), nil
	case "wsl":
		if runtime.GOOS != "windows" {
			return "", agentFail("unsupported", "WSL is only on Windows")
		}
		address, ok := launchAddress("wsl://" + args.Name + args.Path)
		if !ok || !rooted || args.Name == "" {
			return invalid("wsl needs the name of a distribution and a full path in it")
		}
		return address, nil
	case "ssh":
		if !rooted {
			return invalid("ssh needs a full path on that machine")
		}
		at := slices.IndexFunc(profiles, func(p sshworkspace.Profile) bool {
			return args.Name != "" && (p.Name == args.Name || p.ID == args.Name)
		})
		if at < 0 && args.Host != "" {
			port := cmp.Or(args.Port, sshworkspace.DefaultPort)
			if profile, ok := (sshAddress{user: args.User, host: args.Host, port: port}).profile(profiles); ok {
				at = slices.IndexFunc(profiles, func(p sshworkspace.Profile) bool { return p.ID == profile.ID })
			}
		}
		if at < 0 {
			return "", unsavedSSH()
		}
		return (workspace.Location{Kind: workspace.SSH, ProfileID: profiles[at].ID, Root: path.Clean(args.Path)}).String(), nil
	case container.Docker, container.Podman:
		if !container.ValidName(args.Name) || args.Context != "" && !container.ValidContext(args.Context) || args.Path != "" && !rooted {
			return invalid("%s needs the name of a container, and path must be a full one", args.Kind)
		}
		ctx, cancel := context.WithTimeout(c.ctx, containerListTimeout)
		defer cancel()
		found, problems := agentContainers(ctx)
		matches := slices.DeleteFunc(found, func(one container.Container) bool {
			return one.Engine != args.Kind || one.Name != args.Name || args.Context != "" && args.Context != one.Context && args.Context != one.Pinned
		})
		switch {
		case len(matches) == 0 && len(problems) > 0:
			return "", agentFail("repo_not_found", "no running container is named %q; %s", args.Name, strings.Join(problems, "; "))
		case len(matches) == 0:
			return "", agentFail("repo_not_found", "no running container is named %q; list_places gives those there are", args.Name)
		case len(matches) > 1:
			return "", agentFail("ambiguous", "several containers are named %q; give context", args.Name)
		case matches[0].Paused:
			return "", agentFail("unsupported", "container %q is paused; the user has to unpause it", args.Name)
		}
		if args.Path == "" {
			if args.Path = matches[0].Workdir; !validSSHRoot(args.Path) || args.Path == "/" {
				return invalid("give the path of the repository in the container")
			}
		}
		profile := sshworkspace.ContainerProfileAt(args.Kind, cmp.Or(matches[0].Context, matches[0].Pinned), args.Name)
		return (workspace.Location{Kind: workspace.SSH, ProfileID: profile.ID, Root: path.Clean(args.Path)}).String(), nil
	}
	return invalid("kind must be one of %s", strings.Join(agentPlaceKinds, ", "))
}

func unsavedSSH() error {
	return agentFail("target_not_found", "lazygitGo has no saved SSH connection for this; the user has to add one in its settings first (show_page with settings_ssh). list_places gives the saved names")
}

func openRepositoryAction(c *agentCall) (any, error) {
	var args openArguments
	if err := c.read(&args); err != nil {
		return nil, err
	}
	address, err := c.repositoryAddress(args)
	if err != nil {
		return nil, err
	}
	a, root, err := c.show(address, agentPage{name: "Repository", note: args.Note, section: -1, whole: true, open: func(*app) error { return nil }})
	if err != nil {
		return nil, err
	}
	result := listedRepository{Repo: root, Name: repoName(root), Where: placeKind(root), Shown: true, Ready: true}
	return result, c.onMain(func() error { result.Branch = a.snapshot.Branch; return nil })
}
