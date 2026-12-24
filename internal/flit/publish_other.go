//go:build !windows

package flit

import (
	"errors"
	"os"
)

// publish swaps a completed staging generation into place. A
// reader that still has the old index open keeps reading that generation.
func publish(staging, directory string) error {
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
