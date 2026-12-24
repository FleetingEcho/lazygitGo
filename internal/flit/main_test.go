package flit

import (
	"os"
	"path/filepath"
	"testing"
)

// TestMain gives the tests temporary folders under their real path. On macOS
// the temporary folder is reached through a link (/var is /private/var), and
// an index remembers a repository by its real path.
func TestMain(m *testing.M) {
	if real, err := filepath.EvalSymlinks(os.TempDir()); err == nil {
		_ = os.Setenv("TMPDIR", real)
	}
	os.Exit(m.Run())
}
