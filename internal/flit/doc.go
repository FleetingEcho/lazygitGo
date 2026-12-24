// Package flit is the code search engine. It finds every match of a literal or
// a regular expression in a repository, using a trigram index to read only the
// files that can hold one.
//
// The package needs no window. A caller:
//
//   - opens the index with Open, which builds it when there is none;
//   - runs Live.Run on a goroutine, so the index follows the files;
//   - reports what it knows changed with Live.Changed and Live.SetPaths;
//   - searches with Search, and asks for a check afterwards with Live.Verify;
//   - ends with Live.Stop, or Live.Close when Run was never started.
//
// The index file itself is package flitindex, and the encodings a text can have
// are package textencoding.
package flit
