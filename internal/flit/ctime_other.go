//go:build !linux && !darwin

package flit

import "os"

// Platforms without a stat change time rely on the watcher, size and mtime.
func ChangeTime(info os.FileInfo) int64 {
	return 0
}
