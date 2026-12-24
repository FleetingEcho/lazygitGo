//go:build linux || darwin || freebsd || netbsd || openbsd || illumos || windows

package app

import (
	"context"
	"os"
	"path/filepath"

	"github.com/FleetingEcho/lazygitGo/internal/flitindex"
)

func codeSearchIndexingSupported() bool { return true }

type flitCodeSearchIndexBuilder struct {
	directory string
	builder   *flitindex.Builder
	finished  bool
}

func newCodeSearchIndexBuilder(directory string) (codeSearchIndexBuilder, error) {
	return &flitCodeSearchIndexBuilder{directory: directory, builder: flitindex.NewBuilder(flitindex.Options{TempDir: directory})}, nil
}

func (b *flitCodeSearchIndexBuilder) Train(content []byte) { b.builder.Train(content) }

func (b *flitCodeSearchIndexBuilder) Add(name string, content []byte) error {
	return b.builder.Add(name, content)
}

func (b *flitCodeSearchIndexBuilder) Abort() { b.builder.Abort() }

func (b *flitCodeSearchIndexBuilder) Finish() error {
	if b.finished {
		return nil
	}
	b.finished = true
	file, err := os.OpenFile(filepath.Join(b.directory, codeSearchFlitFile), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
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

// codeSearchIndexCandidates returns the indexed files that may contain a match.
// The result is a superset, so callers verify it with the shared matcher.
func codeSearchIndexCandidates(ctx context.Context, directory string, options workspaceSearchOptions) (map[string]bool, error) {
	index, err := flitindex.Open(filepath.Join(directory, codeSearchFlitFile))
	if err != nil {
		return nil, err
	}
	defer index.Close()
	return flitCandidates(ctx, index, options)
}
