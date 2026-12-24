package flitindex

import (
	"bytes"
	"fmt"
	"testing"
	"time"
)

// A fault while a document is read fails the build. The workers take turns, so
// one that only stopped would leave the others, and the caller, waiting.
func TestWorkerFaultFailsTheBuild(t *testing.T) {
	b := NewBuilder(Options{Workers: 4})
	b.freeze()
	b.shortSet = nil
	done := make(chan error, 1)
	go func() {
		for i := range 64 {
			_ = b.Add(fmt.Sprint(i), []byte("some words to index"))
		}
		_, err := b.WriteTo(&bytes.Buffer{})
		done <- err
	}()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("an index missing its documents was written")
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the build never ended")
	}
}
