//go:build !windows

package app

import (
	"os"
	"runtime"
	"syscall"
	"time"
)

// limitEffectCheck watches how much memory the process has come to use: a limit
// of the system would be on addresses, of which Go and the graphics drivers
// reserve far more than they use, and macOS does not keep to one.
func limitEffectCheck() error {
	go func() {
		for {
			var usage syscall.Rusage
			if syscall.Getrusage(syscall.RUSAGE_SELF, &usage) == nil {
				most := int64(usage.Maxrss)
				if runtime.GOOS != "darwin" {
					most <<= 10 // in KiB
				}
				if most > effectCheckMemory {
					os.Exit(1)
				}
			}
			time.Sleep(10 * time.Millisecond)
		}
	}()
	return nil
}

// holdEffectMarker makes the marker of an effect on screen, locked for as long as
// the file is open.
func holdEffectMarker(path string) (*os.File, error) {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		_ = file.Close()
		_ = os.Remove(path)
		return nil, err
	}
	return file, nil
}

// claimEffectMarker renames a marker that no running app holds.
func claimEffectMarker(path, to string) bool {
	file, err := os.OpenFile(path, os.O_WRONLY, 0)
	if err != nil {
		return false
	}
	defer file.Close()
	return syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) == nil && os.Rename(path, to) == nil
}
