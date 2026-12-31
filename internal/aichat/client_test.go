package aichat

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestAddresses(t *testing.T) {
	for _, one := range []struct {
		format     Format
		base, want string
	}{
		{Anthropic, "https://api.anthropic.com", "https://api.anthropic.com/v1/messages"},
		{Anthropic, " https://api.anthropic.com/v1/ ", "https://api.anthropic.com/v1/messages"},
		{Anthropic, "http://llm.example.com:4000/v1/messages", "http://llm.example.com:4000/v1/messages"},
		{Anthropic, "https://example.com/anthropic", "https://example.com/anthropic/v1/messages"},
		{OpenAI, "https://openrouter.ai/api/v1", "https://openrouter.ai/api/v1/chat/completions"},
		{OpenAI, "http://localhost:11434", "http://localhost:11434/v1/chat/completions"},
		{OpenAI, "https://example.com/v1beta/openai/", "https://example.com/v1beta/openai/chat/completions"},
	} {
		if got, err := (Client{Format: one.format, Base: one.base}).ChatURL(); err != nil || got != one.want {
			t.Errorf("%q leads to %q, %v", one.base, got, err)
		}
	}
	for base, want := range map[string]error{"example.com": NoScheme, "file:///etc/passwd": NoScheme, "https://": NoScheme, "": NoScheme,
		"https://me:secret@example.com": SecretInside, "https://example.com/?key=1": QueryInside, "https://a b": NotAddress} {
		if err := CheckBase(base); err != want {
			t.Errorf("%q: %v", base, err)
		}
	}
	for base, want := range map[string]bool{"http://llm.example.com": true, "http://10.0.0.1:4000": true, "http://localhost:1": false,
		"http://127.0.0.1:1": false, "http://[::1]:1": false, "https://example.com": false, "http://localhost.example.com": true} {
		if Exposed(base) != want {
			t.Errorf("%q", base)
		}
	}
	if Origin("https://Example.com/a") != Origin("https://example.com:443/b") || Origin("http://example.com") == Origin("https://example.com") {
		t.Error("the servers are told apart wrongly")
	}
}

// answering serves one answer and keeps the last request.
type answering struct {
	*httptest.Server
	header http.Header
	body   map[string]any
}

func serve(t *testing.T, answer func(w http.ResponseWriter, r *http.Request, body map[string]any)) *answering {
	t.Helper()
	a := &answering{}
	a.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		a.header, a.body = r.Header, nil
		_ = json.Unmarshal(data, &a.body)
		answer(w, r, a.body)
	}))
	t.Cleanup(a.Close)
	return a
}

func events(w http.ResponseWriter, lines ...string) {
	w.Header().Set("Content-Type", "text/event-stream")
	for _, line := range lines {
		fmt.Fprintf(w, "data: %s\n\n", line)
		w.(http.Flusher).Flush()
	}
}

var anthropicEvents = []string{
	`{"type":"message_start","message":{"usage":{"input_tokens":10,"cache_read_input_tokens":5,"output_tokens":1}}}`,
	`{"type":"content_block_start","index":0,"content_block":{"type":"thinking","thinking":"","signature":""}}`,
	`{"type":"content_block_delta","index":0,"delta":{"type":"thinking_delta","thinking":"hm"}}`,
	`{"type":"content_block_delta","index":0,"delta":{"type":"signature_delta","signature":"sig"}}`,
	`{"type":"content_block_stop","index":0}`,
	`{"type":"ping"}`,
	`{"type":"content_block_start","index":1,"content_block":{"type":"text","text":""}}`,
	`{"type":"content_block_delta","index":1,"delta":{"type":"text_delta","text":"Let me "}}`,
	`{"type":"content_block_delta","index":1,"delta":{"type":"text_delta","text":"look."}}`,
	`{"type":"content_block_start","index":2,"content_block":{"type":"tool_use","id":"t1","name":"look","input":{}}}`,
	`{"type":"content_block_delta","index":2,"delta":{"type":"input_json_delta","partial_json":"{\"at\":"}}`,
	`{"type":"content_block_delta","index":2,"delta":{"type":"input_json_delta","partial_json":"\"main\"}"}}`,
}

func TestAnthropicStreamAndGoingOn(t *testing.T) {
	server := serve(t, func(w http.ResponseWriter, r *http.Request, _ map[string]any) {
		if r.URL.Path != "/v1/messages" {
			w.WriteHeader(404)
			return
		}
		events(w, append(slices.Clone(anthropicEvents), `{"type":"message_delta","delta":{"stop_reason":"tool_use"},"usage":{"output_tokens":20}}`, `{"type":"message_stop"}`)...)
	})
	client := Client{Anthropic, server.URL, "key"}
	var told strings.Builder
	request := Request{Model: "m", System: "sys", Messages: []Message{{Text: "hi"}}, Tools: []Tool{{"look", "Looks", json.RawMessage(`{"type":"object"}`)}}}
	reply, err := client.Stream(context.Background(), request, func(piece Piece) { told.WriteString(piece.Thinking + piece.Text) })
	if err != nil {
		t.Fatal(err)
	}
	if told.String() != "hmLet me look." || reply.Text != "Let me look." || reply.Thinking != "hm" || reply.Stop != "tools" || reply.Input != 15 || reply.Output != 20 ||
		len(reply.Calls) != 1 || reply.Calls[0].ID != "t1" || string(reply.Calls[0].Arguments) != `{"at":"main"}` {
		t.Errorf("%q %+v", told.String(), reply)
	}
	if server.header.Get("x-api-key") != "key" || server.header.Get("anthropic-version") == "" || server.body["system"] != "sys" || server.body["stream"] != true {
		t.Errorf("%v %v", server.header, server.body)
	}
	request.Messages = append(request.Messages, reply.Message, Message{Results: []Result{{"t1", "seen", false}}, Text: "more"})
	if _, err := client.Stream(context.Background(), request, nil); err != nil {
		t.Fatal(err)
	}
	// The thoughts go back with their signature, and the result comes first.
	sent, _ := json.Marshal(server.body["messages"].([]any)[1:])
	for _, part := range []string{`"signature":"sig"`, `"input":{"at":"main"}`, `[{"content":"seen","is_error":false,"tool_use_id":"t1","type":"tool_result"},{"text":"more","type":"text"}]`} {
		if !strings.Contains(string(sent), part) {
			t.Errorf("no %s in %s", part, sent)
		}
	}
}

func TestAnthropicCutShortCallsNothing(t *testing.T) {
	stop := `{"type":"message_delta","delta":{"stop_reason":"max_tokens"}}`
	server := serve(t, func(w http.ResponseWriter, r *http.Request, _ map[string]any) {
		events(w, append(slices.Clone(anthropicEvents[:11]), stop, `{"type":"message_stop"}`)...)
	})
	reply, err := Client{Anthropic, server.URL, ""}.Stream(context.Background(), Request{Model: "m"}, nil)
	if err != nil || reply.Stop != "length" || len(reply.Calls) != 0 || len(reply.Blocks) != 2 {
		t.Errorf("%+v %v", reply, err)
	}
	broken := serve(t, func(w http.ResponseWriter, r *http.Request, _ map[string]any) { events(w, anthropicEvents...) })
	if _, err := (Client{Anthropic, broken.URL, ""}).Stream(context.Background(), Request{Model: "m"}, nil); err != BrokeOff {
		t.Error(err)
	}
}

func TestOpenAIStreamAndGoingOn(t *testing.T) {
	server := serve(t, func(w http.ResponseWriter, r *http.Request, _ map[string]any) {
		events(w,
			`{"choices":[{"delta":{"role":"assistant","reasoning_content":"hm"}}]}`,
			`{"choices":[{"delta":{"content":"Let me look."},"finish_reason":null}]}`,
			`{"choices":[{"delta":{"tool_calls":[{"index":0,"id":"a","function":{"name":"look","arguments":"{\"at\""}},{"index":1,"id":"b","function":{"name":"list","arguments":""}}]}}]}`,
			`{"choices":[{"delta":{"tool_calls":[{"index":0,"function":{"arguments":":1}"}}]}}]}`,
			`{"choices":[{"delta":{},"finish_reason":"tool_calls"}]}`,
			`{"choices":[],"usage":{"prompt_tokens":7,"completion_tokens":8}}`,
			`[DONE]`)
	})
	client := Client{OpenAI, server.URL, "key"}
	reply, err := client.Stream(context.Background(), Request{Model: "m", System: "sys", Messages: []Message{{Text: "hi"}}}, nil)
	if err != nil || reply.Stop != "tools" || reply.Input != 7 || reply.Output != 8 || len(reply.Calls) != 2 ||
		string(reply.Calls[0].Arguments) != `{"at":1}` || string(reply.Calls[1].Arguments) != `{}` || server.header.Get("Authorization") != "Bearer key" {
		t.Fatalf("%+v %v %v", reply, err, server.header)
	}
	if _, err := client.Stream(context.Background(), Request{Model: "m", Messages: []Message{{Text: "hi"}, reply.Message, {Results: []Result{{"a", "seen", false}, {"b", "no", true}}}}}, nil); err != nil {
		t.Fatal(err)
	}
	sent, _ := json.Marshal(server.body["messages"])
	for _, part := range []string{`"reasoning_content":"hm"`, `"arguments":"{\"at\":1}"`, `{"content":"seen","role":"tool","tool_call_id":"a"}`, `"content":"Error: no"`} {
		if !strings.Contains(string(sent), part) {
			t.Errorf("no %s in %s", part, sent)
		}
	}
}

func TestModels(t *testing.T) {
	server := serve(t, func(w http.ResponseWriter, r *http.Request, _ map[string]any) {
		switch {
		case r.URL.Path != "/v1/models":
			w.WriteHeader(404)
		case r.Header.Get("x-api-key") == "":
			fmt.Fprint(w, `{"data":[{"id":"b","context_length":128000},{"id":"a"},{"id":"b"}]}`)
		case r.URL.Query().Get("after_id") == "":
			fmt.Fprint(w, `{"data":[{"id":"z","display_name":"Zed","max_input_tokens":1000000,"max_tokens":64000}],"has_more":true,"last_id":"z"}`)
		default:
			fmt.Fprint(w, `{"data":[{"id":"y"}],"has_more":false}`)
		}
	})
	if got, err := (Client{OpenAI, server.URL, ""}).Models(context.Background()); err != nil || !slices.Equal(got, []Model{{ID: "a"}, {ID: "b", Context: 128000}}) {
		t.Errorf("%v %v", got, err)
	}
	if got, err := (Client{Anthropic, server.URL, "key"}).Models(context.Background()); err != nil || !slices.Equal(got, []Model{{ID: "y"}, {"z", "Zed", 1000000, 64000}}) {
		t.Errorf("%v %v", got, err)
	}
}

func TestTheKeyStaysWithItsServer(t *testing.T) {
	reached := false
	other := serve(t, func(w http.ResponseWriter, r *http.Request, _ map[string]any) { reached = true })
	server := serve(t, func(w http.ResponseWriter, r *http.Request, _ map[string]any) {
		if r.Method == http.MethodGet {
			http.Redirect(w, r, other.URL, http.StatusTemporaryRedirect)
			return
		}
		w.WriteHeader(400)
		fmt.Fprint(w, `{"error":{"message":"bad key sk-very-secret given"}}`)
	})
	client := Client{Anthropic, server.URL, "sk-very-secret"}
	var said *APIError
	if _, err := client.Models(context.Background()); !errors.As(err, &said) || reached {
		t.Errorf("%v, reached %v", err, reached)
	}
	if _, err := client.Stream(context.Background(), Request{}, nil); err == nil || strings.Contains(err.Error(), "secret") || !strings.Contains(err.Error(), "bad key") {
		t.Error(err)
	}
	if _, err := (Client{Anthropic, server.URL, "a\nb"}).Models(context.Background()); err != OddKey {
		t.Error(err)
	}
}

func TestTry(t *testing.T) {
	refuse := func(status int) func(http.ResponseWriter, *http.Request, map[string]any) {
		return func(w http.ResponseWriter, _ *http.Request, _ map[string]any) { w.WriteHeader(status) }
	}
	say := func(w http.ResponseWriter) {
		events(w, `{"choices":[{"delta":{"content":"OK"},"finish_reason":"stop"}]}`, `[DONE]`)
	}
	call := func(w http.ResponseWriter, _ *http.Request, _ map[string]any) {
		events(w, `{"choices":[{"delta":{"tool_calls":[{"index":0,"id":"a","function":{"name":"echo","arguments":"{\"word\":\"lazygitgo\"}"}}]},"finish_reason":"stop"}]}`)
	}
	for name, one := range map[string]struct {
		answer func(http.ResponseWriter, *http.Request, map[string]any)
		want   [4]State
	}{
		"all":      {call, [4]State{Good, Good, Good, Good}},
		"no call":  {func(w http.ResponseWriter, _ *http.Request, _ map[string]any) { say(w) }, [4]State{Good, Good, Good, Bad}},
		"key":      {refuse(401), [4]State{Good, Bad, Unknown, Unknown}},
		"no model": {refuse(404), [4]State{Good, Unknown, Bad, Unknown}},
		"busy":     {refuse(429), [4]State{Good, Good, Bad, Unknown}},
		"no tools": {func(w http.ResponseWriter, _ *http.Request, body map[string]any) {
			if body["tools"] != nil {
				w.WriteHeader(400)
				return
			}
			say(w)
		}, [4]State{Good, Good, Good, Bad}},
		"no stream": {func(w http.ResponseWriter, _ *http.Request, _ map[string]any) {
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprint(w, `{"choices":[]}`)
		}, [4]State{Good, Unknown, Bad, Unknown}},
	} {
		server := serve(t, one.answer)
		got := Client{OpenAI, server.URL, ""}.Try(context.Background(), "m")
		if [4]State{got.Reached, got.Key, got.Streams, got.Tools} != one.want {
			t.Errorf("%s: %+v", name, got)
		}
	}
	gone := httptest.NewServer(nil)
	gone.Close()
	if got := (Client{OpenAI, gone.URL, ""}).Try(context.Background(), "m"); got.Reached != Bad || got.Err == nil {
		t.Errorf("%+v", got)
	}
	slow := serve(t, func(_ http.ResponseWriter, r *http.Request, _ map[string]any) { <-r.Context().Done() })
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	if got := (Client{OpenAI, slow.URL, ""}).Try(ctx, "m"); !errors.Is(got.Err, context.DeadlineExceeded) {
		t.Errorf("%+v", got)
	}
}
