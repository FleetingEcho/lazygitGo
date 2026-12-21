package app

import (
	"context"
	"testing"
	"time"
)

func TestOnlyOneCodeSearchIndexBuildsAtATime(t *testing.T) {
	release, ok := acquireCodeSearchIndexSlot(context.Background())
	if !ok {
		t.Fatal("the free slot was refused")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if _, ok := acquireCodeSearchIndexSlot(ctx); ok {
		t.Fatal("a second build started beside the first")
	}
	release()
	again, ok := acquireCodeSearchIndexSlot(context.Background())
	if !ok {
		t.Fatal("the released slot was refused")
	}
	again()
}
