//go:build !windows

package flitindex

import "os"

func openIndexFile(path string) (*os.File, error) {
	return os.Open(path)
}
