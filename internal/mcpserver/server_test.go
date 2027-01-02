package mcpserver

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// client talks to a server of one tool, which waits when it is told to.
func client(t *testing.T) (say func(string), hear func() map[string]any, stopped chan struct{}) {
	t.Helper()
	stopped = make(chan struct{}, 1)
	server := &Server{Name: "test", Version: "1", Tools: []Tool{{Name: "echo", InputSchema: map[string]any{"type": "object"}}},
		Call: func(ctx context.Context, _ string, arguments json.RawMessage) (string, bool) {
			if strings.Contains(string(arguments), "wait") {
				<-ctx.Done()
				stopped <- struct{}{}
			}
			return string(arguments), strings.Contains(string(arguments), "bad")
		}}
	in, toServer := io.Pipe()
	fromServer, out := io.Pipe()
	ended := make(chan error, 1)
	go func() { ended <- server.Serve(context.Background(), in, out) }()
	lines := bufio.NewReader(fromServer)
	t.Cleanup(func() {
		toServer.Close()
		select {
		case err := <-ended:
			if err != nil {
				t.Error(err)
			}
		case <-time.After(5 * time.Second):
			t.Error("the server did not end with its input")
		}
	})
	say = func(line string) { _, _ = io.WriteString(toServer, line+"\n") }
	hear = func() map[string]any {
		t.Helper()
		line, err := lines.ReadBytes('\n')
		var told map[string]any
		if err != nil || json.Unmarshal(line, &told) != nil {
			t.Fatalf("no answer: %q, %v", line, err)
		}
		return told
	}
	return say, hear, stopped
}

func TestHandshakeAndTools(t *testing.T) {
	say, hear, _ := client(t)
	for asked, want := range map[string]string{"2025-03-26": "2025-03-26", "1999-01-01": "2025-11-25"} {
		say(`{"jsonrpc":"2.0","id":0,"method":"initialize","params":{"protocolVersion":"` + asked + `"}}`)
		if got := hear()["result"].(map[string]any)["protocolVersion"]; got != want {
			t.Errorf("version %s was answered with %v", asked, got)
		}
	}
	say(`{"jsonrpc":"2.0","method":"notifications/initialized"}`)
	say(`{"jsonrpc":"2.0","id":"a","method":"tools/list"}`)
	if told := hear(); told["id"] != "a" || len(told["result"].(map[string]any)["tools"].([]any)) != 1 {
		t.Errorf("tools: %v", told)
	}
	for arguments, failed := range map[string]bool{`{"x":"<b>"}`: false, `{"x":"bad"}`: true} {
		say(`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"echo","arguments":` + arguments + `}}`)
		result := hear()["result"].(map[string]any)
		if text := result["content"].([]any)[0].(map[string]any)["text"]; text != arguments || result["isError"] != failed {
			t.Errorf("%s: %v", arguments, result)
		}
	}
}

func TestWrongMessagesAreAnsweredAndSurvived(t *testing.T) {
	say, hear, _ := client(t)
	for line, code := range map[string]float64{
		"{":                                  codeParse,
		`[]`:                                 codeRequest,
		`{"id":1,"method":"ping"}`:           codeRequest,
		strings.Repeat("x", messageLimit+10): codeRequest,
		`{"jsonrpc":"2.0","id":1,"method":"resources/list"}`:                         codeMethod,
		`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"unknown"}}`: codeParams,
	} {
		say(line)
		told, _ := hear()["error"].(map[string]any)
		if told["code"] != code {
			t.Errorf("%.60s: %v", line, told)
		}
	}
	say(`{"jsonrpc":"2.0","id":1,"method":"ping"}`)
	if told := hear(); told["result"] == nil {
		t.Errorf("ping: %v", told)
	}
}

func TestCallsRunBesideEachOtherAndCanBeCancelled(t *testing.T) {
	say, hear, stopped := client(t)
	say(`{"jsonrpc":"2.0","id":7,"method":"tools/call","params":{"name":"echo","arguments":{"x":"wait"}}}`)
	say(`{"jsonrpc":"2.0","id":8,"method":"ping"}`)
	if told := hear(); told["id"] != 8.0 {
		t.Fatalf("a call held up the rest: %v", told)
	}
	say(`{"jsonrpc":"2.0","method":"notifications/cancelled","params":{"requestId":7}}`)
	select {
	case <-stopped:
	case <-time.After(5 * time.Second):
		t.Fatal("the call went on")
	}
	say(`{"jsonrpc":"2.0","id":9,"method":"ping"}`)
	if told := hear(); told["id"] != 9.0 {
		t.Fatalf("a cancelled call was answered: %v", told)
	}
}

func TestABatchHasOneAnswer(t *testing.T) {
	in, toServer := io.Pipe()
	fromServer, out := io.Pipe()
	server := &Server{Tools: []Tool{{Name: "echo"}}, Call: func(_ context.Context, _ string, arguments json.RawMessage) (string, bool) {
		time.Sleep(20 * time.Millisecond) // later than the rest of its batch
		return string(arguments), false
	}}
	go func() { _ = server.Serve(t.Context(), in, out) }()
	defer toServer.Close()
	lines := bufio.NewReader(fromServer)
	for _, line := range []string{
		`[{"jsonrpc":"2.0","method":"notifications/initialized"}]`, // to which nothing is said
		`[{"jsonrpc":"2.0","id":1,"method":"ping"},{"jsonrpc":"2.0","method":"notifications/initialized"},5,` +
			`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"echo","arguments":{"x":1}}}]`,
	} {
		_, _ = io.WriteString(toServer, line+"\n")
	}
	line, err := lines.ReadBytes('\n')
	var told []map[string]any
	if err != nil || json.Unmarshal(line, &told) != nil {
		t.Fatalf("%s %v", line, err)
	}
	ids := map[any]bool{}
	for _, one := range told {
		ids[one["id"]] = one["error"] == nil
	}
	if len(told) != 3 || !ids[1.0] || !ids[2.0] || ids[nil] {
		t.Errorf("%s", line)
	}
}

// The tools on offer change while the client is connected, and it is told once it
// has begun.
func TestToolsComeAndGo(t *testing.T) {
	var open atomic.Bool
	change := make(chan struct{})
	server := &Server{Tools: []Tool{{Name: "always"}, {Name: "sometimes"}},
		Offered: func(tool string) bool { return tool == "always" || open.Load() },
		Watch: func(ctx context.Context, changed func()) {
			for {
				select {
				case <-ctx.Done():
					return
				case <-change:
					changed()
				}
			}
		},
		Call: func(context.Context, string, json.RawMessage) (string, bool) { return "done", false }}
	in, to := io.Pipe()
	from, out := io.Pipe()
	ended := make(chan error, 1)
	go func() { ended <- server.Serve(context.Background(), in, out) }()
	lines := bufio.NewReader(from)
	ask := func(line string) string {
		_, _ = io.WriteString(to, line+"\n")
		answer, _ := lines.ReadString('\n')
		return answer
	}
	change <- struct{}{} // nobody is there to be told
	if told := ask(`{"jsonrpc":"2.0","id":1,"method":"initialize"}`); !strings.Contains(told, `"listChanged":true`) {
		t.Error(told)
	}
	if told := ask(`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"sometimes"}}`); !strings.Contains(told, "turned off the tool sometimes") {
		t.Error(told)
	}
	if told := ask(`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"never"}}`); !strings.Contains(told, "there is no tool never") {
		t.Error(told)
	}
	_, _ = io.WriteString(to, `{"jsonrpc":"2.0","method":"notifications/initialized"}`+"\n")
	if told := ask(`{"jsonrpc":"2.0","id":3,"method":"tools/list"}`); strings.Contains(told, "sometimes") || !strings.Contains(told, "always") {
		t.Error(told)
	}
	open.Store(true)
	change <- struct{}{}
	if told, _ := lines.ReadString('\n'); !strings.Contains(told, "notifications/tools/list_changed") || strings.Contains(told, `"id"`) {
		t.Error(told)
	}
	if told := ask(`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"sometimes"}}`); !strings.Contains(told, "done") {
		t.Error(told)
	}
	to.Close()
	if err := <-ended; err != nil {
		t.Error(err)
	}
}
