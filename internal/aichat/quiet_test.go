package aichat

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"testing"
	"time"
)

func TestAQuietServerIsNotWaitedForForever(t *testing.T) {
	was, wasLocal := quietMost, quietMostLocal
	t.Cleanup(func() { quietMost, quietMostLocal = was, wasLocal })
	quietMost, quietMostLocal = time.Hour, 300*time.Millisecond
	done := make(chan struct{})
	mode := ""
	server := serve(t, func(w http.ResponseWriter, r *http.Request, _ map[string]any) {
		if mode == "before" {
			<-done
			return
		}
		events(w, `{"choices":[{"delta":{"content":"Hello"}}]}`)
		if mode == "midway" {
			<-done
			return
		}
		// Lines that only keep the connection count, for longer than the limit.
		for range 10 {
			fmt.Fprint(w, ": ping\n\n")
			w.(http.Flusher).Flush()
			time.Sleep(60 * time.Millisecond)
		}
		events(w, `{"choices":[{"delta":{},"finish_reason":"stop"}]}`)
	})
	t.Cleanup(func() { close(done) })
	client := Client{Format: OpenAI, Base: server.URL}
	ask := Request{Model: "m", Messages: []Message{{Text: "Hi"}}}
	for _, mode = range []string{"before", "midway"} {
		if _, err := client.Stream(t.Context(), ask, nil); !errors.Is(err, WentQuiet) {
			t.Errorf("%s: %v", mode, err)
		}
	}
	mode = "slow"
	if reply, err := client.Stream(t.Context(), ask, nil); err != nil || reply.Message.Text != "Hello" {
		t.Errorf("slow: %+v, %v", reply, err)
	}
	// Stop is still Stop.
	mode = "midway"
	ctx, cancel := context.WithCancel(t.Context())
	time.AfterFunc(100*time.Millisecond, cancel)
	if _, err := client.Stream(ctx, ask, nil); !errors.Is(err, context.Canceled) || errors.Is(err, WentQuiet) {
		t.Errorf("stopped: %v", err)
	}
	if (Client{Base: "http://llm.example.com"}).quiet() != quietMost || (Client{Base: "http://localhost:1"}).quiet() != quietMostLocal {
		t.Error("the wrong limit")
	}
}
