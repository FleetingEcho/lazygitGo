//go:build !windows

package app

import (
	"errors"
	"os"
)

// publishCodeSearchIndex swaps a completed staging generation into place. A
// reader that still has the old index open keeps reading that generation.
func publishCodeSearchIndex(staging, directory string) error {
	backup := staging + "-previous"
	if err := os.Rename(directory, backup); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := os.Rename(staging, directory); err != nil {
		_ = os.Rename(backup, directory)
		return err
	}
	_ = os.RemoveAll(backup)
	return nil
}
