// Package dirwatch follows a whole directory tree with one watch, on macOS with
// FSEvents and on Windows with ReadDirectoryChangesW. Linux has nothing like it:
// there each folder needs a watch of its own.
package dirwatch
