//go:build linux || darwin || freebsd || netbsd || openbsd || illumos || windows

package app

import (
	"context"
	"os"
	"path/filepath"

	"github.com/FleetingEcho/lazygitGo/internal/trigindex"
)

func codeSearchIndexingSupported() bool { return true }

type trigramCodeSearchIndexBuilder struct {
	directory string
	builder   *trigindex.Builder
	finished  bool
}

func newCodeSearchIndexBuilder(directory string) (codeSearchIndexBuilder, error) {
	return &trigramCodeSearchIndexBuilder{directory: directory, builder: trigindex.NewBuilder(trigindex.Options{})}, nil
}

func (b *trigramCodeSearchIndexBuilder) Train(content []byte) { b.builder.Train(content) }

func (b *trigramCodeSearchIndexBuilder) Add(name string, content []byte) error {
	return b.builder.Add(name, content)
}

func (b *trigramCodeSearchIndexBuilder) Finish() error {
	if b.finished {
		return nil
	}
	b.finished = true
	file, err := os.OpenFile(filepath.Join(b.directory, codeSearchTrigramFile), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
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
	index, err := trigindex.Open(filepath.Join(directory, codeSearchTrigramFile))
	if err != nil {
		return nil, err
	}
	defer index.Close()
	return flitCandidates(ctx, index, options)
}
