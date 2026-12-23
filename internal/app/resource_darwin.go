package app

import (
	"os"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
)

// rusageInfoV0 is the head of macOS's struct rusage_info_v0.
type rusageInfoV0 struct {
	uuid [16]byte
	// user and system time, two wakeup counts, pageins, wired and resident size
	before    [7]uint64
	footprint uint64
	after     [2]uint64
}

var procPIDRusage = sync.OnceValue(func() func(int32, int32, unsafe.Pointer) int32 {
	lib, err := purego.Dlopen("/usr/lib/libSystem.B.dylib", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		return nil
	}
	symbol, err := purego.Dlsym(lib, "proc_pid_rusage")
	if err != nil {
		return nil
	}
	var call func(int32, int32, unsafe.Pointer) int32
	purego.RegisterFunc(&call, symbol)
	return call
})

// privateMemoryOfSelf is this process's physical footprint, the figure Activity
// Monitor shows. It is zero when the system does not answer.
func privateMemoryOfSelf() uint64 {
	call := procPIDRusage()
	if call == nil {
		return 0
	}
	var info rusageInfoV0
	if call(int32(os.Getpid()), 0, unsafe.Pointer(&info)) != 0 {
		return 0
	}
	return info.footprint
}
