package flit

import (
	"os"
	"syscall"
)

// Detect same-size rewrites even when a tool restores the original mtime.
func ChangeTime(info os.FileInfo) int64 {
	if stat, ok := info.Sys().(*syscall.Stat_t); ok {
		return stat.Ctimespec.Nano()
	}
	return 0
}
