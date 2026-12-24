package dirwatch

import (
	"errors"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"unsafe"

	"github.com/ebitengine/purego"

	"github.com/FleetingEcho/lazygitGo/internal/safego"
)

// Event is one change. CoreServices is called through purego, which keeps the
// build free of cgo.
type Event struct {
	// Path is the real path of what changed. It is only valid during the call;
	// clone it to keep it.
	Path string
	// Structural says an entry appeared, vanished or was renamed.
	Structural bool
	// Lost says events were dropped or a root moved, so everything has to be
	// looked at again.
	Lost bool
}

// Watch follows dirs, and everything below them, until stop is called. visit
// gets the events in batches, returns false to skip the rest of its batch, and
// must return promptly.
func Watch(dirs []string, visit func(Event) bool) (stop func(), err error) {
	api, err := loadFSEvents()
	if err != nil {
		return nil, err
	}
	return api.start(dirs, visit)
}

// Follow reports what changes under root until stop is called. changed gets a
// real path, and whether an entry appeared, vanished or was renamed. An empty
// path signals dropped events. The callback must return promptly.
func Follow(root string, changed func(path string, structural bool)) (stop func(), err error) {
	return Watch([]string{root}, func(e Event) bool {
		if e.Lost {
			changed("", true)
		} else {
			changed(strings.Clone(e.Path), e.Structural)
		}
		return true
	})
}

const (
	fsEventSinceNow = ^uint64(0)
	fsEventLatency  = 0.1 // seconds

	fsCreateNoDefer    = 0x02
	fsCreateWatchRoot  = 0x04
	fsCreateFileEvents = 0x10

	// Events that say paths were lost or a root moved: always refresh.
	fsEventRescan = 0x01 | 0x02 | 0x04 | 0x20 | 0x40 | 0x80
	// Created, removed or renamed.
	fsEventStructural = 0x100 | 0x200 | 0x800

	cfStringEncodingUTF8 = 0x08000100
)

type fsEventStreamContext struct {
	version         int
	info            uintptr
	retain          uintptr
	release         uintptr
	copyDescription uintptr
}

type fsEventsAPI struct {
	callback       uintptr
	arrayCallbacks uintptr

	stringCreate func(uintptr, string, uint32) uintptr
	arrayCreate  func(uintptr, *uintptr, int, uintptr) uintptr
	cfRelease    func(uintptr)

	queueCreate  func(string, uintptr) uintptr
	queueRelease func(uintptr)

	create     func(uintptr, uintptr, *fsEventStreamContext, uintptr, uint64, float64, uint32) uintptr
	setQueue   func(uintptr, uintptr)
	begin      func(uintptr) bool
	stop       func(uintptr)
	invalidate func(uintptr)
	release    func(uintptr)
}

// fsWatches finds a stream's watch from the number passed as its context. A
// purego callback is never freed, so all streams share one.
var (
	fsWatches  sync.Map // uintptr -> func(Event) bool
	fsWatchIDs atomic.Uintptr
)

var loadFSEvents = sync.OnceValues(func() (api *fsEventsAPI, err error) {
	services, err := purego.Dlopen("/System/Library/Frameworks/CoreServices.framework/CoreServices", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		return nil, err
	}
	api = &fsEventsAPI{}
	if api.arrayCallbacks, err = purego.Dlsym(services, "kCFTypeArrayCallBacks"); err != nil {
		return nil, err
	}
	// RegisterLibFunc panics on a missing symbol; CoreServices also resolves
	// the CoreFoundation and libdispatch ones.
	defer func() {
		if r := recover(); r != nil {
			api, err = nil, errors.New("FSEvents is not available")
		}
	}()
	for name, fn := range map[string]any{
		"CFStringCreateWithCString":     &api.stringCreate,
		"CFArrayCreate":                 &api.arrayCreate,
		"CFRelease":                     &api.cfRelease,
		"dispatch_queue_create":         &api.queueCreate,
		"dispatch_release":              &api.queueRelease,
		"FSEventStreamCreate":           &api.create,
		"FSEventStreamSetDispatchQueue": &api.setQueue,
		"FSEventStreamStart":            &api.begin,
		"FSEventStreamStop":             &api.stop,
		"FSEventStreamInvalidate":       &api.invalidate,
		"FSEventStreamRelease":          &api.release,
	} {
		purego.RegisterLibFunc(fn, services, name)
	}
	api.callback = purego.NewCallback(fsEventsCallback)
	return api, nil
})

// fsEventsCallback runs on a stream's dispatch queue. paths is a C array of
// C strings and flags an array of the same length.
func fsEventsCallback(_, info uintptr, count int, paths, flags unsafe.Pointer, _ uintptr) {
	defer func() {
		if recovered := recover(); recovered != nil {
			safego.Report(recovered)
		}
	}()
	value, ok := fsWatches.Load(info)
	if !ok || count <= 0 {
		return
	}
	visit := value.(func(Event) bool)
	names := unsafe.Slice((**byte)(paths), count)
	for i, flag := range unsafe.Slice((*uint32)(flags), count) {
		// cString aliases the stream's buffer, which expires on return.
		if !visit(Event{Path: cString(names[i]), Structural: flag&fsEventStructural != 0, Lost: flag&fsEventRescan != 0}) {
			return
		}
	}
}

func cString(p *byte) string {
	n := 0
	for *(*byte)(unsafe.Add(unsafe.Pointer(p), n)) != 0 {
		n++
	}
	return unsafe.String(p, n)
}

// start follows dirs until the returned function is called.
func (api *fsEventsAPI) start(dirs []string, visit func(Event) bool) (func(), error) {
	values := make([]uintptr, 0, len(dirs))
	defer func() {
		for _, value := range values {
			api.cfRelease(value)
		}
	}()
	for _, dir := range dirs {
		if _, err := os.Stat(dir); err != nil {
			return nil, err
		}
		value := api.stringCreate(0, dir, cfStringEncodingUTF8)
		if value == 0 {
			return nil, &os.PathError{Op: "watch", Path: dir, Err: errors.New("invalid path")}
		}
		values = append(values, value)
	}
	if len(values) == 0 {
		return nil, errors.New("no directory to watch")
	}
	array := api.arrayCreate(0, &values[0], len(values), api.arrayCallbacks)
	if array == 0 {
		return nil, errors.New("could not list the directories to watch")
	}
	defer api.cfRelease(array)

	id := fsWatchIDs.Add(1)
	fsWatches.Store(id, visit)
	stream := api.create(0, api.callback, &fsEventStreamContext{info: id}, array,
		fsEventSinceNow, fsEventLatency, fsCreateNoDefer|fsCreateWatchRoot|fsCreateFileEvents)
	if stream == 0 {
		fsWatches.Delete(id)
		return nil, errors.New("could not create the file system event stream")
	}
	queue := api.queueCreate("lazygitgo.directory-watch", 0)
	api.setQueue(stream, queue)
	release := func() {
		api.invalidate(stream)
		api.release(stream)
		api.queueRelease(queue)
		fsWatches.Delete(id)
	}
	if !api.begin(stream) {
		release()
		return nil, errors.New("could not start the file system event stream")
	}
	return func() {
		api.stop(stream)
		release()
	}, nil
}
