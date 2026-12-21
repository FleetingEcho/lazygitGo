//go:build windows

package flitindex

import (
	"os"

	"golang.org/x/sys/windows"
)

// openIndexFile allows the generation directory to be renamed or removed while
// an older read-only generation is still open. Windows otherwise rejects the
// cache swap and temporary-directory cleanup with a sharing violation.
func openIndexFile(path string) (*os.File, error) {
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	handle, err := windows.CreateFile(
		name,
		windows.GENERIC_READ,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
		nil,
		windows.OPEN_EXISTING,
		windows.FILE_ATTRIBUTE_NORMAL,
		0,
	)
	if err != nil {
		return nil, &os.PathError{Op: "open", Path: path, Err: err}
	}
	return os.NewFile(uintptr(handle), path), nil
}
