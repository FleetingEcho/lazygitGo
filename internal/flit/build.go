//go:build linux || darwin || freebsd || netbsd || openbsd || illumos || windows

package flit

import (
	"context"
	"os"
	"path/filepath"

	"github.com/FleetingEcho/lazygitGo/internal/flitindex"
)

func Supported() bool { return true }

type diskBuilder struct {
	directory string
	builder   *flitindex.Builder
	finished  bool
}

func newIndexBuilder(directory string) (indexBuilder, error) {
	return &diskBuilder{directory: directory, builder: flitindex.NewBuilder(flitindex.Options{TempDir: directory})}, nil
}

func (b *diskBuilder) Train(content []byte) { b.builder.Train(content) }

func (b *diskBuilder) Add(name string, content []byte) error {
	return b.builder.Add(name, content)
}

func (b *diskBuilder) Abort() { b.builder.Abort() }

func (b *diskBuilder) Finish() error {
	if b.finished {
		return nil
	}
	b.finished = true
	file, err := os.OpenFile(filepath.Join(b.directory, indexFile), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		b.builder.Abort()
		return err
	}
	if _, err = b.builder.WriteTo(file); err != nil {
		_ = file.Close()
		return err
	}
	if err = file.Sync(); err != nil {
		_ = file.Close()
		return err
	}
	return file.Close()
}

// diskCandidates returns the indexed files that may contain a match.
// The result is a superset, so callers verify it with the shared matcher.
func diskCandidates(ctx context.Context, directory string, options Options) (map[string]bool, error) {
	index, err := flitindex.Open(filepath.Join(directory, indexFile))
	if err != nil {
		return nil, err
	}
	defer index.Close()
	return Candidates(ctx, index, options)
}
