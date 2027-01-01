package mcpserver

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"testing"
	"time"
)

func TestAnIDIsNotUsedTwiceAtOnce(t *testing.T) {
	say, hear, stopped := client(t)
	call := func(id int, arguments string) {
		say(fmt.Sprintf(`{"jsonrpc":"2.0","id":%d,"method":"tools/call","params":{"name":"echo","arguments":%s}}`, id, arguments))
	}
	code := func(told map[string]any) any {
		failed, _ := told["error"].(map[string]any)
		return failed["code"]
	}
	call(7, `{"wait":1}`)
	call(7, `{}`)
	if told := hear(); code(told) != float64(codeRequest) {
		t.Fatalf("%v", told)
	}
	// The first one can still be stopped.
	say(`{"jsonrpc":"2.0","method":"notifications/cancelled","params":{"requestId":7}}`)
	select {
	case <-stopped:
	case <-time.After(5 * time.Second):
		t.Fatal("the first call was lost")
	}
}

func TestCallsAtWorkAreBounded(t *testing.T) {
	server := &Server{Name: "test", Version: "1", Tools: []Tool{{Name: "wait", InputSchema: map[string]any{"type": "object"}}},
		Call: func(ctx context.Context, _ string, _ json.RawMessage) (string, bool) { <-ctx.Done(); return "", false }}
	in, toServer := io.Pipe()
	fromServer, out := io.Pipe()
	ended, lines := make(chan error, 1), make(chan string, callsMost+10)
	go func() { ended <- server.Serve(t.Context(), in, out); out.Close() }()
	go func() {
		for scan := bufio.NewScanner(fromServer); scan.Scan(); {
			lines <- scan.Text()
		}
	}()
	for i := range callsMost + 1 {
		fmt.Fprintf(toServer, `{"jsonrpc":"2.0","id":%d,"method":"tools/call","params":{"name":"wait","arguments":{}}}`+"\n", i+1)
	}
	select {
	case line := <-lines:
		if !strings.Contains(line, fmt.Sprintf(`"id":%d`, callsMost+1)) || !strings.Contains(line, fmt.Sprint(codeBusy)) {
			t.Error(line)
		}
	case <-time.After(5 * time.Second):
		t.Error("no call was refused")
	}
	toServer.Close()
	select {
	case err := <-ended:
		if err != nil {
			t.Error(err)
		}
	case <-time.After(5 * time.Second):
		t.Error("the server did not end with its input")
	}
}
