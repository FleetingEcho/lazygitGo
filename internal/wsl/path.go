// Package wsl works with files inside a WSL distribution from Windows. Reaching
// them one at a time through the \\wsl.localhost share is slow, and Windows
// cannot watch a folder there, so the work is done by commands inside the
// distribution.
package wsl

import (
	"runtime"
	"strings"
)

// ParsePath splits \\wsl.localhost\Ubuntu\home\me into the distribution and
// the folder as Linux names it. \\wsl$ is the older spelling of the same share.
func ParsePath(path string) (distribution, directory string, ok bool) {
	rest, ok := strings.CutPrefix(strings.ReplaceAll(path, `\`, "/"), "//")
	if !ok {
		return "", "", false
	}
	host, rest, _ := strings.Cut(rest, "/")
	if !strings.EqualFold(host, "wsl.localhost") && !strings.EqualFold(host, "wsl$") {
		return "", "", false
	}
	distribution, directory, _ = strings.Cut(rest, "/")
	if distribution == "" {
		return "", "", false
	}
	return distribution, "/" + strings.TrimRight(directory, "/"), true
}

// Location is ParsePath on Windows. Elsewhere there is no WSL, whatever the path.
func Location(root string) (distribution, directory string, ok bool) {
	if runtime.GOOS != "windows" {
		return "", "", false
	}
	return ParsePath(root)
}
