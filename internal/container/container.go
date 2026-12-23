// Package container finds the running containers of Docker and Podman and opens
// a connection into one: it copies a small helper there and talks to it over
// "exec -i". Nothing is installed in the image and no port is opened.
//
// Everything goes through the engine's own command, so a remote host set up as
// a Docker context or in DOCKER_HOST works as it does in a terminal.
package container

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"sync"

	"github.com/FleetingEcho/lazygitGo/internal/executil"
)

// The engines that can be reached.
const (
	Docker = "docker"
	Podman = "podman"
)

// Container is one running container.
type Container struct {
	// ID tells one container from another: both engines may hold one of a name.
	ID string
	// Paused takes no command until it is unpaused.
	Paused bool
	// Context is the Docker context or Podman connection it was found through,
	// when it has to be remembered; empty follows the engine's current one.
	Context                     string
	Engine, Name, Image, Status string
	// Workdir is where the image says work starts; often the repository.
	Workdir string
}

// ErrNoEngine means neither engine's command is on this machine.
var ErrNoEngine = errors.New("neither Docker nor Podman is installed")

// ValidEngine reports whether engine is one of the two.
func ValidEngine(engine string) bool { return engine == Docker || engine == Podman }

var validName = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]*$`)

// ValidName reports whether name is a container name as both engines allow one,
// which also keeps it from being read as an option.
func ValidName(name string) bool { return validName.MatchString(name) }

// Find is the path of an engine's command: the one the user gave, if it works,
// or else the one found.
func Find(engine string) (string, bool) {
	if entry, ok := given.Load(engine); ok && entry != "" {
		if path, err := CheckPath(engine, entry.(string)); err == nil {
			return path, true
		}
	}
	return Detect(engine)
}

// Detect looks for an engine's command. An app started from the desktop has
// a short PATH, so the usual install folders are searched as well.
func Detect(engine string) (string, bool) {
	if !ValidEngine(engine) {
		return "", false
	}
	if path, err := exec.LookPath(engine); err == nil {
		return path, true
	}
	name := commandName(engine)
	var folders []string
	home, _ := os.UserHomeDir()
	switch runtime.GOOS {
	case "windows":
		for _, root := range []string{os.Getenv("ProgramFiles"), os.Getenv("LOCALAPPDATA")} {
			if root != "" {
				folders = append(folders, filepath.Join(root, "Docker", "Docker", "resources", "bin"),
					filepath.Join(root, "RedHat", "Podman"), filepath.Join(root, "Programs", "Podman"))
			}
		}
	default:
		folders = []string{"/usr/local/bin", "/opt/homebrew/bin", "/opt/podman/bin", "/usr/bin",
			filepath.Join(home, ".docker", "bin"), filepath.Join(home, ".orbstack", "bin"), filepath.Join(home, ".rd", "bin")}
	}
	for _, folder := range folders {
		path := filepath.Join(folder, name)
		if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() {
			return path, true
		}
	}
	return "", false
}

// List is the running containers of the engines that answer. One that is not
// installed or not running is not mentioned while another works: only when
// none answers does the error say why.
func List(ctx context.Context) ([]Container, error) {
	// Both are asked at once, so a slow one does not add to the other.
	engines := []string{Docker, Podman}
	lists := make([][]Container, len(engines))
	failures := make([]error, len(engines))
	installed := false
	var asking sync.WaitGroup
	for i, engine := range engines {
		path, ok := Find(engine)
		if !ok {
			continue
		}
		installed = true
		asking.Go(func() { lists[i], failures[i] = list(ctx, engine, path, remoteCurrent(ctx, engine, path)) })
	}
	asking.Wait()
	var all []Container
	var problems []error
	answered := false
	for i, engine := range engines {
		if _, ok := Find(engine); !ok {
			continue
		}
		if failures[i] != nil {
			problems = append(problems, failures[i])
		} else {
			answered = true
		}
		// "docker" may be Podman under another name: one list is enough.
		for _, one := range lists[i] {
			if !slices.ContainsFunc(all, func(c Container) bool { return c.ID == one.ID }) {
				all = append(all, one)
			}
		}
	}
	if !installed {
		return nil, ErrNoEngine
	}
	if answered {
		return all, nil
	}
	return all, errors.Join(problems...)
}

func list(ctx context.Context, engine, path, place string) ([]Container, error) {
	output, err := run(ctx, engine, path, nil, at(engine, place, "ps", "-a", "--filter", "status=running", "--filter", "status=paused",
		"--format", "{{.ID}}\t{{.Names}}\t{{.Image}}\t{{.Status}}")...)
	if err != nil {
		return nil, err
	}
	var found []Container
	var names []string
	for line := range strings.Lines(output) {
		fields := strings.Split(strings.TrimRight(line, "\r\n"), "\t")
		if len(fields) != 4 || !ValidName(fields[1]) {
			continue
		}
		found = append(found, Container{Engine: engine, Context: place, ID: fields[0], Name: fields[1], Image: fields[2], Status: fields[3],
			// Both engines list a paused one as running, and say so here.
			Paused: strings.Contains(strings.ToLower(fields[3]), "paused")})
		names = append(names, fields[1])
	}
	if len(names) == 0 {
		return found, nil
	}
	// The folder is a convenience: the list is good without it.
	output, err = run(ctx, engine, path, nil, at(engine, place, append([]string{"inspect", "--type", "container", "--format", "{{.Name}}\t{{.Config.WorkingDir}}"}, names...)...)...)
	if err != nil {
		return found, nil
	}
	for line := range strings.Lines(output) {
		name, folder, _ := strings.Cut(strings.TrimRight(line, "\r\n"), "\t")
		for i := range found {
			if found[i].Name == strings.TrimPrefix(name, "/") {
				found[i].Workdir = folder
			}
		}
	}
	return found, nil
}

// run is one command of an engine, its complaint being the error.
func run(ctx context.Context, engine, path string, stdin []byte, args ...string) (string, error) {
	command := executil.CommandContext(ctx, path, args...)
	var stdout, stderr strings.Builder
	command.Stdout, command.Stderr = &stdout, &stderr
	if stdin != nil {
		command.Stdin = strings.NewReader(string(stdin))
	}
	if err := command.Run(); err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return "", ctxErr
		}
		if message := strings.TrimSpace(stderr.String()); message != "" {
			return "", fmt.Errorf("%s: %s", engine, lastLines(message, 4))
		}
		return "", fmt.Errorf("%s: %w", engine, err)
	}
	return stdout.String(), nil
}

func lastLines(text string, n int) string {
	lines := strings.Split(text, "\n")
	return strings.Join(lines[max(0, len(lines)-n):], "\n")
}
