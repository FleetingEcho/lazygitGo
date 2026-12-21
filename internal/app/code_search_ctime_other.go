//go:build !linux && !darwin

package app

import "os"

// Platforms without a stat change time rely on the watcher, size and mtime.
func searchChangeTime(info os.FileInfo) int64 {
	return 0
}
