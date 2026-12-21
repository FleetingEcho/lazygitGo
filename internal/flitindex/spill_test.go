package flitindex

import (
	"bytes"
	"fmt"
	"math/rand/v2"
	"os"
	"testing"
)

func TestSpilledBuildWritesTheSameIndex(t *testing.T) {
	random := rand.New(rand.NewPCG(1, 2))
	documents := make([][]byte, 3000)
	for i := range documents {
		text := []byte("common words in every file ")
		for range 60 {
			text = fmt.Appendf(text, "name%d Value_%d ", random.IntN(400), random.IntN(20))
		}
		documents[i] = text
	}
	temp := t.TempDir()
	build := func(spill int) ([]byte, bool) {
		b := NewBuilder(Options{SpillBytes: spill, TempDir: temp})
		for _, d := range documents[:200] {
			b.Train(d)
		}
		for i, d := range documents {
			if err := b.Add(fmt.Sprintf("f%d", i), d); err != nil {
				t.Fatal(err)
			}
		}
		var out bytes.Buffer
		n, err := b.WriteTo(&out)
		if err != nil || n != int64(out.Len()) {
			t.Fatalf("WriteTo = %d of %d, %v", n, out.Len(), err)
		}
		return out.Bytes(), b.spill != nil
	}
	whole, spilled := build(1 << 30)
	if spilled {
		t.Fatal("the reference build spilled")
	}
	pieces, spilled := build(16 << 10)
	if !spilled {
		t.Fatal("the small budget never spilled")
	}
	if !bytes.Equal(whole, pieces) {
		t.Fatalf("spilling changed the index: %d and %d bytes", len(whole), len(pieces))
	}
	if left, err := os.ReadDir(temp); err != nil || len(left) != 0 {
		t.Fatalf("temporary files left behind: %v %v", left, err)
	}
}
