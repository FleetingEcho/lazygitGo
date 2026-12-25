package app

import (
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
)

// The offsets, in 64-bit words, of the fields read from macOS's struct
// task_vm_info, and the struct's size in 32-bit words.
const (
	taskVMInfo                = 22
	taskVMInfoCount           = 93
	vmInfoFootprint           = 144 / 8
	vmInfoGraphics            = 272 / 8
	vmInfoGraphicsCompressed  = 280 / 8
	taskVMInfoCountToGraphics = (280 + 8) / 4
)

var taskVMInfoCall = sync.OnceValue(func() func(*[(taskVMInfoCount + 1) / 2]uint64, *uint32) bool {
	lib, err := purego.Dlopen("/usr/lib/libSystem.B.dylib", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		return nil
	}
	symbol, err := purego.Dlsym(lib, "task_info")
	if err != nil {
		return nil
	}
	self, err := purego.Dlsym(lib, "mach_task_self_")
	if err != nil {
		return nil
	}
	task := **(**uint32)(unsafe.Pointer(&self))
	var call func(uint32, uint32, unsafe.Pointer, *uint32) int32
	purego.RegisterFunc(&call, symbol)
	return func(info *[(taskVMInfoCount + 1) / 2]uint64, count *uint32) bool {
		return call(task, taskVMInfo, unsafe.Pointer(info), count) == 0
	}
})

// selfMemory reads this process's physical footprint and the part of it the
// graphics driver holds, in one measurement. Both are zero when the system does
// not answer.
func selfMemory() (footprint, graphics uint64) {
	read := taskVMInfoCall()
	if read == nil {
		return 0, 0
	}
	var info [(taskVMInfoCount + 1) / 2]uint64
	count := uint32(taskVMInfoCount)
	if !read(&info, &count) {
		return 0, 0
	}
	footprint = info[vmInfoFootprint]
	if count >= taskVMInfoCountToGraphics {
		graphics = info[vmInfoGraphics] + info[vmInfoGraphicsCompressed]
	}
	return footprint, min(graphics, footprint)
}

// privateMemoryOfSelf is this process's physical footprint without the graphics
// driver's part. Apple's driver holds about 100 MB for any window that is
// drawing, however little it draws, so that part is shown apart rather than
// counted as the app's. It is zero when the system does not answer.
func privateMemoryOfSelf() uint64 {
	footprint, graphics := selfMemory()
	return footprint - graphics
}

const separateVideoMemory = false

// graphicsDriverMemory is what privateMemoryOfSelf leaves out.
func graphicsDriverMemory() uint64 {
	_, graphics := selfMemory()
	return graphics
}
