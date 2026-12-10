package app

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// binaryFileExtensions are formats that are never text, so a file with one is
// not opened as text, not even read.
var binaryFileExtensions = map[string]bool{
	".zip": true, ".gz": true, ".tgz": true, ".bz2": true, ".xz": true, ".zst": true, ".7z": true, ".rar": true,
	".tar": true, ".jar": true, ".war": true, ".apk": true, ".iso": true, ".img": true, ".bin": true,
	".exe": true, ".dll": true, ".so": true, ".dylib": true, ".o": true, ".a": true, ".lib": true, ".class": true,
	".pyc": true, ".wasm": true, ".deb": true, ".rpm": true, ".dmg": true, ".pdf": true,
	".mp3": true, ".mp4": true, ".mov": true, ".avi": true, ".mkv": true, ".wav": true, ".flac": true,
	".ttf": true, ".otf": true, ".woff": true, ".woff2": true, ".sqlite": true,
}

// sniffBinaryFile reports that the file at path is binary, going by its
// extension and then by the first bytes alone. It says false when it cannot
// tell, and the file is then read as before.
func sniffBinaryFile(path string) bool {
	if binaryFileExtensions[strings.ToLower(filepath.Ext(path))] {
		if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() {
			return true
		}
		return false
	}
	file, err := os.Open(path)
	if err != nil {
		return false
	}
	defer file.Close()
	if info, err := file.Stat(); err != nil || !info.Mode().IsRegular() {
		return false
	}
	head := make([]byte, 8192)
	n, err := io.ReadFull(file, head)
	if err != nil && err != io.ErrUnexpectedEOF && err != io.EOF {
		return false
	}
	return bytes.IndexByte(head[:n], 0) >= 0
}
