package flit

import (
	"os/exec"
	"strings"
	"testing"
)

// The engine has to stay usable without the app: neither its Git layer nor its
// interface library may come in, even through another package.
func TestEngineNeedsNothingOfTheApp(t *testing.T) {
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("needs the go command")
	}
	allowed := []string{"dirwatch", "executil", "flit", "flitindex", "safego", "textencoding", "wsl"}
	for _, system := range []string{"darwin", "linux", "windows"} {
		cmd := exec.Command("go", "list", "-deps", "-f", "{{if not .Standard}}{{.ImportPath}}{{end}}", ".")
		cmd.Env = append(cmd.Environ(), "GOOS="+system, "CGO_ENABLED=0")
		out, err := cmd.Output()
		if err != nil {
			t.Fatal(err)
		}
	next:
		for _, path := range strings.Fields(string(out)) {
			if name, ours := strings.CutPrefix(path, "github.com/FleetingEcho/lazygitGo/internal/"); ours {
				for _, ok := range allowed {
					if name == ok {
						continue next
					}
				}
				t.Errorf("on %s the engine depends on %s", system, path)
			} else if strings.Contains(path, "/mygo") || strings.Contains(path, "lazygit") {
				t.Errorf("on %s the engine depends on %s", system, path)
			}
		}
	}
}
