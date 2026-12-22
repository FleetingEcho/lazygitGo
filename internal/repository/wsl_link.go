package repository

import (
	"io/fs"
	"os"
)

// Windows cannot follow a symbolic link on the WSL share, nor read a path that
// goes through one, so the distribution is asked.

// ResolveWSLLink is the file a path inside WSL leads to. Any other path, and one
// Windows can already open, comes back unchanged without asking.
func ResolveWSLLink(name string) string {
	distro, path, ok := WSLLocation(name)
	if !ok {
		return name
	}
	if _, err := os.Stat(name); err == nil {
		return name
	}
	target, err := wslFile(distro, "readlink", "-f", "--", path)
	if err != nil || target == "" || target == path {
		return name
	}
	return HostPath(name, target)
}

// wslReadlink is os.Readlink for a path inside WSL.
func wslReadlink(name string) (string, error) {
	distro, path, ok := WSLLocation(name)
	if !ok {
		return os.Readlink(name)
	}
	target, err := wslFile(distro, "readlink", "--", path)
	if err != nil {
		return "", &os.PathError{Op: "readlink", Path: name, Err: err}
	}
	return target, nil
}

// wslLstat marks a WSL link as one: Windows sees only an irregular file.
func wslLstat(name string) (os.FileInfo, error) {
	info, err := os.Lstat(name)
	if err != nil || info.Mode()&os.ModeIrregular == 0 || !isWSLDir(name) {
		return info, err
	}
	if _, err := wslReadlink(name); err != nil {
		return info, nil
	}
	return wslLinkInfo{info}, nil
}

type wslLinkInfo struct{ os.FileInfo }

func (i wslLinkInfo) Mode() fs.FileMode {
	return i.FileInfo.Mode()&^os.ModeIrregular | os.ModeSymlink
}
