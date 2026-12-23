package app

import (
	"path"
	"strings"

	"github.com/FleetingEcho/lazygitGo/internal/container"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/FleetingEcho/lazygitGo/internal/sshworkspace"
	"github.com/FleetingEcho/lazygitGo/internal/workspace"
)

// launchAddress turns the short addresses of the command line into the ones
// the app opens: docker://name/path and podman://name/path for a folder in a
// container, and wsl://distribution/path for one inside WSL.
func launchAddress(arg string) (string, bool) {
	scheme, rest, ok := strings.Cut(arg, "://")
	if !ok {
		return "", false
	}
	name, dir, _ := strings.Cut(rest, "/")
	dir = path.Clean("/" + dir)
	switch scheme {
	case "docker", "podman":
		if !container.ValidEngine(scheme) || !container.ValidName(name) {
			return "", false
		}
		location := workspace.Location{Kind: workspace.SSH, ProfileID: sshworkspace.ContainerProfile(scheme, name).ID, Root: dir}
		address := location.String()
		return address, address != ""
	case "wsl":
		if name == "" {
			return "", false
		}
		host := `\\wsl.localhost\` + name + strings.ReplaceAll(dir, "/", `\`)
		if _, _, ok := repository.WSLLocation(host); !ok {
			return "", false // WSL is only on Windows
		}
		return host, true
	}
	return "", false
}

// wslArgument is a Linux path typed in a WSL terminal, as the Windows app
// reaches it: the terminal's folder says which distribution it is in.
func wslArgument(workingDir, arg string) (string, bool) {
	if !strings.HasPrefix(arg, "/") || strings.HasPrefix(arg, "//") {
		return "", false
	}
	distribution, _, ok := repository.WSLLocation(workingDir)
	if !ok {
		return "", false
	}
	return `\\wsl.localhost\` + distribution + strings.ReplaceAll(path.Clean(arg), "/", `\`), true
}
