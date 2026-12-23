//go:build windows

package repository

import (
	"context"
	"encoding/binary"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"unsafe"

	"fmt"

	"github.com/FleetingEcho/lazygitGo/internal/safego"
	"golang.org/x/sys/windows"
)

// Windows can watch a whole subtree with a single buffer. Register the worktree
// and its Git directories independently: linked worktrees can keep their refs
// outside the working tree, and a Git directory can be a junction.
func (s *gitSession) watchLocalRepository(ctx context.Context) (<-chan struct{}, error) {
	paths := s.git.RepoPaths
	if distro, dir, ok := WSLLocation(paths.WorktreePath()); ok {
		return watchWSLRepository(ctx, distro, dir)
	}
	worktree := cleanWatchPath(paths.WorktreePath())
	gitDir := cleanWatchPath(paths.WorktreeGitDirPath())
	commonDir := cleanWatchPath(paths.RepoGitDirPath())
	changes := make(chan struct{}, 1)
	ctx, cancel := context.WithCancel(ctx)
	var readers sync.WaitGroup
	add := func(root string, relevant func(string) bool) error {
		if root == "" {
			return nil
		}
		ready := make(chan error, 1)
		readers.Go(func() {
			defer func() {
				if recovered := recover(); recovered != nil {
					safego.Report(recovered)
					select {
					case ready <- fmt.Errorf("directory watch panic: %v", recovered):
					default:
					}
				}
			}()
			readDirectoryTree(ctx, root, relevant, changes, ready)
		})
		return <-ready // the first read must be armed before Watch returns
	}

	var metadata, excluded []string
	for _, dir := range []string{gitDir, commonDir} {
		if dir != "" {
			metadata = append(metadata, strings.ToLower(dir))
			excluded = append(excluded, strings.ToLower(filepath.Join(dir, "objects")),
				strings.ToLower(filepath.Join(dir, fsmonitorDaemonDir)))
		}
	}
	outside := func(path string, dirs []string) bool {
		for _, dir := range dirs {
			if path == dir || strings.HasPrefix(path, dir+`\`) {
				return false
			}
		}
		return true
	}
	workingChange := func(name string) bool {
		// jj takes locks under .jj on every read; its real changes also reach .git.
		return !strings.Contains(`\`+strings.ToLower(name), `\.git\`) &&
			!strings.Contains(`\`+strings.ToLower(name), `\.jj\`) &&
			outside(strings.ToLower(filepath.Join(worktree, name)), metadata)
	}
	metadataChange := func(dir string) func(string) bool {
		return func(name string) bool { return outside(strings.ToLower(filepath.Join(dir, name)), excluded) }
	}

	err := add(worktree, workingChange)
	if err == nil {
		err = add(gitDir, metadataChange(gitDir))
	}
	if err == nil && !strings.EqualFold(commonDir, gitDir) {
		err = add(commonDir, metadataChange(commonDir))
	}
	if err != nil {
		cancel()
		readers.Wait()
		return nil, err
	}
	go func() {
		defer safego.Recover()
		readers.Wait()
		cancel()
		close(changes)
	}()
	return debounceRepositoryEvents(changes), nil
}

func readDirectoryTree(ctx context.Context, root string, relevant func(string) bool, changes chan<- struct{}, ready chan<- error) {
	_ = readDirectory(ctx, root, ready, func(batch []byte) {
		// An empty batch lost its names, so it warrants a quiet refresh.
		if len(batch) == 0 || hasRepositoryChange(batch, relevant) {
			select {
			case changes <- struct{}{}:
			default:
			}
		}
	})
}

// FollowDirectoryTree reports what changes under root until ctx ends, with one
// buffer for the whole tree. changed gets a name relative to root, and whether
// an entry appeared, vanished or was renamed. lost says that names were dropped,
// so the tree has to be compared again. ready gets the result of arming the
// watch. The error says why a watch that armed stopped before ctx ended.
func FollowDirectoryTree(ctx context.Context, root string, ready chan<- error, changed func(name string, structural bool), lost func()) error {
	return readDirectory(ctx, root, ready, func(batch []byte) {
		complete := len(batch) > 0 && eachDirectoryChange(batch, func(action uint32, name string) bool {
			changed(name, action != windows.FILE_ACTION_MODIFIED)
			return true
		})
		if !complete {
			lost()
		}
	})
}

// readDirectory passes each batch of notifications to deliver, and an empty one
// when Windows dropped them.
func readDirectory(ctx context.Context, root string, ready chan<- error, deliver func([]byte)) error {
	// Windows can abort a pending directory read if its issuing thread exits.
	// Keep the reader on that thread until its last read completes.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	path, err := windows.UTF16PtrFromString(root)
	if err != nil {
		ready <- err
		return err
	}
	dir, err := windows.CreateFile(path, windows.FILE_LIST_DIRECTORY,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, nil, windows.OPEN_EXISTING,
		windows.FILE_FLAG_BACKUP_SEMANTICS|windows.FILE_FLAG_OVERLAPPED, 0)
	if err != nil {
		err = &os.PathError{Op: "watch", Path: root, Err: err}
		ready <- err
		return err
	}
	defer windows.CloseHandle(dir)
	event, err := windows.CreateEvent(nil, 1, 0, nil)
	if err != nil {
		ready <- err
		return err
	}
	defer windows.CloseHandle(event)

	// Both addresses stay with the kernel until GetOverlappedResult returns,
	// including on cancellation. 64 KiB also works on network shares.
	var buf [64 << 10]byte
	var op windows.Overlapped
	var pinned runtime.Pinner
	pinned.Pin(&buf[0])
	pinned.Pin(&op)
	defer pinned.Unpin()
	// A writer can change the size while preserving the last-write time.
	// Omit attribute-only noise such as archive-bit updates.
	const mask = windows.FILE_NOTIFY_CHANGE_FILE_NAME | windows.FILE_NOTIFY_CHANGE_DIR_NAME |
		windows.FILE_NOTIFY_CHANGE_LAST_WRITE | windows.FILE_NOTIFY_CHANGE_SIZE
	// Serialize queuing a read with cancellation, so a cancel between the
	// context check and the syscall cannot leave a fresh read waiting forever.
	var queue sync.Mutex
	cancelled := make(chan struct{})
	stop := context.AfterFunc(ctx, func() {
		queue.Lock()
		windows.CancelIoEx(dir, nil)
		queue.Unlock()
		close(cancelled)
	})
	defer func() {
		if !stop() {
			<-cancelled // the callback must finish before the handle closes
		}
	}()
	for {
		op = windows.Overlapped{HEvent: event}
		queue.Lock()
		err = ctx.Err()
		if err == nil {
			err = windows.ReadDirectoryChanges(dir, &buf[0], uint32(len(buf)), true, mask, nil, &op, 0)
		}
		queue.Unlock()
		if ready != nil {
			ready <- err
			ready = nil
		}
		if err != nil {
			return err
		}
		var n uint32
		err = windows.GetOverlappedResult(dir, &op, &n, true)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		// An overflow loses the names. A terminal error can mean the
		// directory was removed.
		if err != nil {
			n = 0
		}
		deliver(buf[:n])
		if err != nil && err != windows.ERROR_NOTIFY_ENUM_DIR && err != windows.ERROR_MORE_DATA {
			return err
		}
	}
}

// A record that is incomplete is handled like an overflow.
func hasRepositoryChange(batch []byte, relevant func(string) bool) bool {
	found := false
	complete := eachDirectoryChange(batch, func(_ uint32, name string) bool {
		found = relevant(name)
		return !found
	})
	return found || !complete
}

// FILE_NOTIFY_INFORMATION records have a 12-byte header and a UTF-16 name.
// eachDirectoryChange stops when visit returns false, and reports false for a
// batch it cannot read to its end.
func eachDirectoryChange(batch []byte, visit func(action uint32, name string) bool) bool {
	for len(batch) >= 12 {
		next := binary.LittleEndian.Uint32(batch)
		action := binary.LittleEndian.Uint32(batch[4:])
		size := binary.LittleEndian.Uint32(batch[8:])
		if size == 0 || size%2 != 0 || uint64(size) > uint64(len(batch)-12) {
			return false
		}
		name := unsafe.Slice((*uint16)(unsafe.Pointer(&batch[12])), size/2)
		if !visit(action, windows.UTF16ToString(name)) || next == 0 {
			return true
		}
		if next%4 != 0 || uint64(next) < uint64(size)+12 || uint64(next) > uint64(len(batch)) {
			return false
		}
		batch = batch[next:]
	}
	return false
}
