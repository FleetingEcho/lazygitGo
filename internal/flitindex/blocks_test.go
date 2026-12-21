package flitindex

import (
	"bytes"
	"context"
	"errors"
	"math/rand"
	"testing"
)

func TestBlockFilterRoundTripAndEdits(t *testing.T) {
	rng := rand.New(rand.NewSource(782))
	data := bytes.Repeat([]byte("entry 6789\n"), 300000)
	copy(data[BlockSize-2:], "Keywordſuffix")
	var previous *Blocks
	for pass := range 3 {
		if pass == 1 {
			data = append(data, []byte("appendMarker")...)
		}
		if pass == 2 {
			copy(data[BlockSize+1024:], "\nrewrittenMarker")
			data = append(data, []byte("anotherAppend")...)
		}
		stamp := BlockStamp{Size: int64(len(data)), Modified: int64(pass)}
		idx, err := BuildBlocks(t.Context(), bytes.NewReader(data), stamp, previous)
		if err != nil {
			t.Fatal(err)
		}
		if !idx.MayContain(0, "keywordsuffix", false) {
			t.Fatal("missed case-folded crossing")
		}
		if idx.MayContain(1, "this_string_is_not_in_the_file", true) {
			t.Error("filter did not narrow candidates")
		}
		if pass == 2 && !idx.MayContain(1, "rewrittenMarker", true) {
			t.Fatal("reused a modified block")
		}
		for range 500 {
			pos := rng.Intn(len(data) - 70)
			if !idx.MayContain(pos/BlockSize, string(data[pos:pos+70]), true) {
				t.Fatal(pos)
			}
		}
		for i := range idx.Len() {
			prefix := data[:i*BlockSize]
			line, col := idx.Location(i)
			if line != bytes.Count(prefix, []byte{'\n'})+1 || col != len(prefix)-bytes.LastIndexByte(prefix, '\n') {
				t.Fatal(i, line, col)
			}
		}
		var buf bytes.Buffer
		if err = idx.Save(&buf); err != nil {
			t.Fatal(err)
		}
		previous, err = LoadBlocks(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
		if err != nil || previous.Stamp != stamp || !bytes.Equal(previous.data, idx.data) {
			t.Fatal("roundtrip", err)
		}
		buf.Bytes()[45] ^= 1
		if _, err = LoadBlocks(&buf, int64(buf.Len())); !errors.Is(err, ErrCorrupt) {
			t.Fatal("corrupt index accepted")
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := BuildBlocks(ctx, bytes.NewReader(data), previous.Stamp, nil); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}
