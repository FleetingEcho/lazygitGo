package container

import (
	"context"
	"net/url"
	"regexp"
	"strings"
	"sync"
)

// Place is one machine an engine's command can speak to: a Docker context or a
// Podman connection.
type Place struct {
	Engine, Context string
	// Current is where the engine's command goes when nothing is said.
	Current bool
	// Remote is another machine. Podman's own virtual machine is not one.
	Remote bool
}

var validContext = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.+-]*$`)

// ValidContext reports whether name can name a context or connection, which
// also keeps it from being read as an option.
func ValidContext(name string) bool { return validContext.MatchString(name) }

// Places is where the installed engines can look for containers. An engine
// that cannot say has none.
func Places(ctx context.Context) []Place {
	engines := []string{Docker, Podman}
	found := make([][]Place, len(engines))
	var asking sync.WaitGroup
	for i, engine := range engines {
		if path, ok := Find(engine); ok {
			asking.Go(func() { found[i] = places(ctx, engine, path) })
		}
	}
	asking.Wait()
	return append(found[0], found[1]...)
}

func places(ctx context.Context, engine, path string) []Place {
	args := []string{"context", "ls", "--format", "{{.Name}}\t{{.Current}}\t{{.DockerEndpoint}}"}
	if engine == Podman {
		args = []string{"system", "connection", "list", "--format", "{{.Name}}\t{{.Default}}\t{{.URI}}"}
	}
	output, err := run(ctx, engine, path, nil, args...)
	if err != nil {
		return nil
	}
	var found []Place
	for line := range strings.Lines(output) {
		fields := strings.Split(strings.TrimRight(line, "\r\n"), "\t")
		if len(fields) != 3 || !ValidContext(fields[0]) {
			continue
		}
		found = append(found, Place{Engine: engine, Context: fields[0], Current: fields[1] == "true", Remote: remoteAddress(fields[2])})
	}
	return found
}

// remoteAddress reports whether an engine's address is on another machine.
func remoteAddress(address string) bool {
	parsed, err := url.Parse(address)
	if err != nil {
		return false
	}
	switch parsed.Scheme {
	case "ssh", "tcp", "http", "https":
		host := parsed.Hostname()
		return host != "localhost" && host != "127.0.0.1" && host != "::1"
	}
	return false
}

// remoteCurrent is the current place's name when it is another machine, to be
// remembered with what is found there, and empty otherwise.
func remoteCurrent(ctx context.Context, engine, path string) string {
	for _, place := range places(ctx, engine, path) {
		if place.Current && place.Remote {
			return place.Context
		}
	}
	return ""
}

// at puts the place before an engine's arguments.
func at(engine, place string, args ...string) []string {
	switch {
	case place == "":
		return args
	case engine == Podman:
		return append([]string{"--connection", place}, args...)
	}
	return append([]string{"--context", place}, args...)
}

// ListAt is the running containers of one place, each remembering it.
func ListAt(ctx context.Context, place Place) ([]Container, error) {
	path, ok := Find(place.Engine)
	if !ok || !ValidContext(place.Context) {
		return nil, ErrNoEngine
	}
	return list(ctx, place.Engine, path, place.Context)
}
