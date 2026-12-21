//go:build linux || darwin || freebsd || netbsd || openbsd || illumos || windows

package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestFlitWorkspaceSearchMatchesNativeSemantics(t *testing.T) {
	root := t.TempDir()
	writeWorkspaceSearchTestFile(t, root, "second.txt", "short NEEDLE\r\nlast needle\nκόσμε cafe\n")
	writeWorkspaceSearchTestFile(t, root, "profiles/web/first.go", "Alpha needle needle\nécat cat\né Kelvin\nKelvinValue ſystemCall paſſword\nfinal ς\nra_playbook(\"one\")\n")
	writeWorkspaceSearchTestFile(t, root, "tiny.go", "ab")
	writeWorkspaceSearchTestFile(t, root, "profiles/other/skip.go", "needle\n")
	writeWorkspaceSearchTestFile(t, root, "binary.dat", "needle before\n\x00needle after")
	paths := []string{"second.txt", "./profiles/web/first.go", "tiny.go", "profiles/other/skip.go", "binary.dat", "missing.txt"}
	directory := buildFlitSearchTestIndex(t, root, paths, nil)
	if _, err := os.Stat(filepath.Join(directory, codeSearchFlitFile)); err != nil {
		t.Fatalf("the index file is missing: %v", err)
	}

	for _, test := range []struct {
		name     string
		options  workspaceSearchOptions
		limit    int
		indexed  bool
		selector string
	}{
		{name: "Kelvin", options: workspaceSearchOptions{Query: "kelvinValue"}, limit: 20},
		{name: "long s", options: workspaceSearchOptions{Query: "systemCall"}, limit: 20},
		{name: "mixed case regexp", options: workspaceSearchOptions{Query: "(?i)password", RegularExpr: true, CaseSensitive: true}, limit: 20},
		{name: "literal and CRLF", options: workspaceSearchOptions{Query: "needle", CaseSensitive: true}, limit: 20, indexed: true},
		{name: "ASCII case folding", options: workspaceSearchOptions{Query: "NEEDLE"}, limit: 20, indexed: true},
		{name: "case sensitive miss", options: workspaceSearchOptions{Query: "NEEDLE", CaseSensitive: true}, limit: 20, indexed: true},
		{name: "short file complement", options: workspaceSearchOptions{Query: "ab", CaseSensitive: true}, limit: 20},
		{name: "Unicode whole word", options: workspaceSearchOptions{Query: "cat", CaseSensitive: true, WholeWord: true}, limit: 20, indexed: true},
		{name: "Unicode regex classes", options: workspaceSearchOptions{Query: `\w+`, RegularExpr: true, CaseSensitive: true}, limit: 100},
		{name: "regex and case", options: workspaceSearchOptions{Query: `RA_[A-Z]+\("ONE"\)`, RegularExpr: true}, limit: 20, indexed: true},
		{name: "regex alternation", options: workspaceSearchOptions{Query: `needle|playbook`, RegularExpr: true, CaseSensitive: true}, limit: 20, indexed: true},
		{name: "zero-width word anchor", options: workspaceSearchOptions{Query: `\bneedle\b`, RegularExpr: true, CaseSensitive: true}, limit: 20, indexed: true},
		{name: "zero-width line start", options: workspaceSearchOptions{Query: `^`, RegularExpr: true, CaseSensitive: true}, limit: 100},
		{name: "zero-width repetition", options: workspaceSearchOptions{Query: `x*`, RegularExpr: true, CaseSensitive: true}, limit: 100},
		{name: "Unicode fold through ASCII query", options: workspaceSearchOptions{Query: "k"}, limit: 20},
		{name: "scope and globs", options: workspaceSearchOptions{Query: "needle", Folder: "profiles", Include: "**/*.go", Exclude: "**/other/**"}, limit: 20, indexed: true},
		{name: "page limit and path order", options: workspaceSearchOptions{Query: "needle", CaseSensitive: true}, limit: 1, indexed: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			want, err := searchWorkspaceFilesGoWithOptions(context.Background(), root, paths, test.options, test.limit)
			if err != nil {
				t.Fatal(err)
			}
			test.options.IndexDirectory = directory
			got, backend, err := searchWorkspaceFilesWithOptions(context.Background(), root, paths, test.options, test.limit)
			if err != nil {
				t.Fatal(err)
			}
			// Queries too general to narrow the candidates still run through
			// the ready index, over every indexed file.
			if backend != workspaceSearchBackendFlit {
				t.Fatalf("backend = %v, want the index; matches %+v", backend, got)
			}
			if !slices.Equal(got, want) {
				t.Fatalf("matches = %+v, want native %+v", got, want)
			}
		})
	}
}

func TestFlitIndexIsSmallAndSelective(t *testing.T) {
	root := t.TempDir()
	var paths []string
	for i := range 200 {
		name := fmt.Sprintf("pkg%d/file%03d.go", i%5, i)
		body := strings.Repeat(fmt.Sprintf("func handler%d(request *Request) error { return nil }\n", i), 20)
		if i == 123 {
			body += "// unique_trigram_marker_symbol\n"
		}
		writeWorkspaceSearchTestFile(t, root, name, body)
		paths = append(paths, name)
	}
	directory := buildFlitSearchTestIndex(t, root, paths, nil)
	candidates, err := codeSearchIndexCandidates(context.Background(), directory,
		workspaceSearchOptions{Query: "unique_trigram_marker_symbol", CaseSensitive: true})
	if err != nil || len(candidates) != 1 || !candidates["pkg3/file123.go"] {
		t.Fatalf("candidates = %v, %v; want exactly pkg3/file123.go", candidates, err)
	}
	manifest, err := loadCodeSearchIndexManifest(directory)
	if err != nil {
		t.Fatal(err)
	}
	if manifest.IndexBytes <= 0 || manifest.IndexBytes > manifest.SourceBytes {
		t.Fatalf("manifest = %+v; the index should be smaller than %d source bytes", manifest, manifest.SourceBytes)
	}
	if _, err = codeSearchIndexCandidates(context.Background(), directory, workspaceSearchOptions{Query: "ab"}); err == nil {
		t.Fatal("a two-byte query must not claim to be selective")
	}
}

func TestFlitIndexCorruptionRequiresRebuild(t *testing.T) {
	root := t.TempDir()
	writeWorkspaceSearchTestFile(t, root, "a.txt", "some needle here\n")
	paths := []string{"a.txt"}
	directory := buildFlitSearchTestIndex(t, root, paths, nil)
	file := filepath.Join(directory, codeSearchFlitFile)
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	data[len(data)/2%200000+30] ^= 0xff
	if err = os.WriteFile(file, data[:len(data)-1], 0o600); err != nil {
		t.Fatal(err)
	}
	options := workspaceSearchOptions{Query: "needle", CaseSensitive: true, IndexDirectory: directory}
	got, backend, err := searchWorkspaceFilesWithOptions(context.Background(), root, paths, options, 20)
	if !errors.Is(err, errCodeSearchIndexRequired) || len(got) != 0 {
		t.Fatalf("corrupt trigram index = %+v backend %v err %v; want the index requirement", got, backend, err)
	}
}
