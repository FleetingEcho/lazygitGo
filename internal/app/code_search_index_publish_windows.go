//go:build windows

package app

import (
	"errors"
	"os"
	"path/filepath"
)

// publishCodeSearchIndex swaps a completed staging generation into place.
// Windows refuses to rename a directory that contains an index file still open
// by the previous live reader. Moving its entries aside, including the index
// opened with delete sharing, lets that reader continue until it is retired.
func publishCodeSearchIndex(staging, directory string) error {
	if _, err := os.Stat(directory); errors.Is(err, os.ErrNotExist) {
		return os.Rename(staging, directory)
	} else if err != nil {
		return err
	}
	backup := staging + "-previous"
	if err := os.MkdirAll(backup, 0o700); err != nil {
		return err
	}
	entries, err := os.ReadDir(directory)
	if err != nil {
		_ = os.RemoveAll(backup)
		return err
	}
	moved := make([]string, 0, len(entries))
	restore := func() {
		_ = os.MkdirAll(directory, 0o700)
		for i := len(moved) - 1; i >= 0; i-- {
			_ = os.Rename(filepath.Join(backup, moved[i]), filepath.Join(directory, moved[i]))
		}
		_ = os.Remove(backup)
	}
	for _, entry := range entries {
		name := entry.Name()
		if err := os.Rename(filepath.Join(directory, name), filepath.Join(backup, name)); err != nil {
			restore()
			return err
		}
		moved = append(moved, name)
	}
	if err := os.Remove(directory); err != nil {
		restore()
		return err
	}
	if err := os.Rename(staging, directory); err != nil {
		restore()
		return err
	}
	_ = os.RemoveAll(backup)
	return nil
}
