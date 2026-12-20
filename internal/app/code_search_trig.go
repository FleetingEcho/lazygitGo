//go:build linux || darwin || freebsd || netbsd || openbsd || illumos || windows

package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"

	"github.com/FleetingEcho/lazygitGo/internal/trigindex"
)

// Code search indexes are file-level trigram indexes (internal/trigindex). An
// index stores no positions, so it is a few percent of the size of the source,
// and it answers only which files may match. The shared matcher still finds
// every line and column, so jumping to a result behaves as it does without one.
const codeSearchTrigramFile = "trigram.idx"

func codeSearchIndexingSupported() bool { return true }

// errCodeSearchUnselective means the query names too little text to narrow the
// files down. The caller checks every indexed file instead.
var errCodeSearchUnselective = errors.New("query is not selective enough for the index")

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
	if !options.CaseSensitive && !options.RegularExpr && !workspaceSearchASCII(options.Query) {
		return nil, errCodeSearchUnselective
	}
	var (
		query trigindex.Query
		err   error
	)
	if options.RegularExpr {
		pattern := options.Query
		if !options.CaseSensitive {
			pattern = "(?i)" + pattern
		}
		query, err = trigindex.Regexp("(?m)" + pattern)
	} else {
		query = trigindex.Literal(options.Query)
	}
	if err != nil {
		return nil, err
	}
	if !query.Selective() {
		return nil, errCodeSearchUnselective
	}
	index, err := trigindex.Open(filepath.Join(directory, codeSearchTrigramFile))
	if err != nil {
		return nil, err
	}
	defer index.Close()
	ids, all, err := index.Candidates(ctx, query)
	if err != nil {
		return nil, err
	}
	if all {
		return nil, errCodeSearchUnselective
	}
	candidates := make(map[string]bool, len(ids))
	for _, id := range ids {
		candidates[index.Name(id)] = true
	}
	return candidates, nil
}
