// Package mcpserver speaks the Model Context Protocol over a pair of streams, as
// much of it as a server that only has tools needs.
package mcpserver

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"slices"
	"sync"
	"sync/atomic"
)

// The versions of the protocol that agree on all that is used here, the latest
// last.
var versions = []string{"2024-11-05", "2025-03-26", "2025-06-18", "2025-11-25"}

// messageLimit bounds one message, in bytes.
const messageLimit = 4 << 20

// Tool is something the client may call.
type Tool struct {
	Name        string       `json:"name"`
	Description string       `json:"description"`
	InputSchema any          `json:"inputSchema"`
	Annotations *Annotations `json:"annotations,omitempty"`
}

// Annotations are hints about a tool.
type Annotations struct {
	ReadOnly    bool `json:"readOnlyHint"`
	Destructive bool `json:"destructiveHint"`
	OpenWorld   bool `json:"openWorldHint"`
}

// Server is a server of tools.
type Server struct {
	Name, Version string
	// Instructions tell the model when to use the tools.
	Instructions string
	Tools        []Tool
	// Call uses a tool and returns the text for the model, and whether it failed.
	// Its context ends when the client no longer wants the answer.
	Call func(ctx context.Context, tool string, arguments json.RawMessage) (text string, failed bool)
	// Offered says whether a tool is there now, nil for always. Watch runs as long
	// as the server and calls changed when another set of them is; it may be nil.
	Offered func(tool string) bool
	Watch   func(ctx context.Context, changed func())
	// Greet is told what the client calls itself, before any call. It may be nil.
	Greet func(client string)
}

type message struct {
	Version string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type response struct {
	Version string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

const (
	codeParse   = -32700
	codeRequest = -32600
	codeMethod  = -32601
	codeParams  = -32602
	codeBusy    = -32000
)

type connection struct {
	*Server
	mu    sync.Mutex // of out and calls
	out   *json.Encoder
	calls map[string]context.CancelFunc
	// greeted says that the client has begun, before which it is told nothing.
	greeted atomic.Bool
}

// tools are those on offer.
func (s *Server) tools() []Tool {
	list := []Tool{}
	for _, tool := range s.Tools {
		if s.Offered == nil || s.Offered(tool.Name) {
			list = append(list, tool)
		}
	}
	return list
}

// Serve answers what comes in until it ends, which is how a client says that it
// is done.
func (s *Server) Serve(ctx context.Context, in io.Reader, out io.Writer) error {
	ctx, cancel := context.WithCancel(ctx)
	c := &connection{Server: s, out: json.NewEncoder(out), calls: map[string]context.CancelFunc{}}
	c.out.SetEscapeHTML(false)
	var running sync.WaitGroup
	defer running.Wait()
	defer cancel()
	if s.Watch != nil {
		running.Go(func() {
			s.Watch(ctx, func() {
				if c.greeted.Load() {
					c.wire(map[string]any{"jsonrpc": "2.0", "method": "notifications/tools/list_changed"})
				}
			})
		})
	}
	lines := bufio.NewReader(in)
	for {
		line, tooLong, err := readLine(lines)
		if line = bytes.TrimSpace(line); tooLong {
			c.fail(nil, codeRequest, "the message is too long")
		} else if len(line) > 0 {
			c.take(ctx, line, &running)
		}
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
	}
}

// readLine reads a line, and only skips one that is too long.
func readLine(lines *bufio.Reader) (line []byte, tooLong bool, err error) {
	for {
		part, err := lines.ReadSlice('\n')
		if tooLong = tooLong || len(line)+len(part) > messageLimit; tooLong {
			line = nil
		} else {
			line = append(line, part...)
		}
		if !errors.Is(err, bufio.ErrBufferFull) {
			return line, tooLong, err
		}
	}
}

// wire puts an answer, or a list of them, into a line of its own.
func (c *connection) wire(answer any) {
	c.mu.Lock()
	defer c.mu.Unlock()
	_ = c.out.Encode(answer)
}

func whole(answer response) response {
	answer.Version = "2.0"
	if len(answer.ID) == 0 {
		answer.ID = json.RawMessage("null")
	}
	return answer
}

func (c *connection) fail(id json.RawMessage, code int, text string) {
	c.wire(whole(response{ID: id, Error: &rpcError{code, text}}))
}

// batchLimit bounds how many messages come in one, and callsMost how many calls
// of one client are at work at once.
const (
	batchLimit = 100
	callsMost  = 100
)

// take answers a message, or a list of them with one list of answers, as the
// versions of the protocol before 2025-06-18 allow.
func (c *connection) take(ctx context.Context, line []byte, running *sync.WaitGroup) {
	if !json.Valid(line) {
		c.fail(nil, codeParse, "this is not JSON")
		return
	}
	if line[0] != '[' {
		c.answer(ctx, line, running, func(answer *response) {
			if answer != nil {
				c.wire(whole(*answer))
			}
		})
		return
	}
	var batch []json.RawMessage
	if _ = json.Unmarshal(line, &batch); len(batch) == 0 || len(batch) > batchLimit {
		c.fail(nil, codeRequest, "a batch has 1 to 100 messages")
		return
	}
	var mu sync.Mutex
	answers, left := []response{}, len(batch)
	for _, one := range batch {
		c.answer(ctx, one, running, func(answer *response) {
			mu.Lock()
			defer mu.Unlock()
			if answer != nil {
				answers = append(answers, whole(*answer))
			}
			if left--; left == 0 && len(answers) > 0 {
				c.wire(answers)
			}
		})
	}
}

// answer handles one message, and calls reply once: with nil where nothing is to
// be answered.
func (c *connection) answer(ctx context.Context, line []byte, running *sync.WaitGroup, reply func(*response)) {
	send := func(answer response) { reply(&answer) }
	fail := func(id json.RawMessage, code int, text string) {
		send(response{ID: id, Error: &rpcError{code, text}})
	}
	var ask message
	if json.Unmarshal(line, &ask) != nil || ask.Version != "2.0" {
		fail(nil, codeRequest, "this is not a JSON-RPC 2.0 message")
		return
	}
	if ask.Method == "" {
		reply(nil)
		return // an answer, and nothing was asked
	}
	if len(ask.ID) == 0 {
		if ask.Method == "notifications/cancelled" {
			var about struct {
				Request json.RawMessage `json:"requestId"`
			}
			_ = json.Unmarshal(ask.Params, &about)
			c.mu.Lock()
			if stop := c.calls[string(about.Request)]; stop != nil {
				stop()
			}
			c.mu.Unlock()
		}
		if ask.Method == "notifications/initialized" {
			c.greeted.Store(true)
		}
		reply(nil)
		return
	}
	switch ask.Method {
	case "initialize":
		var about struct {
			Version string `json:"protocolVersion"`
			Client  struct {
				Name string `json:"name"`
			} `json:"clientInfo"`
		}
		_ = json.Unmarshal(ask.Params, &about)
		if c.Greet != nil {
			c.Greet(about.Client.Name)
		}
		version := about.Version
		if !slices.Contains(versions, version) {
			version = versions[len(versions)-1]
		}
		send(response{ID: ask.ID, Result: map[string]any{
			"protocolVersion": version,
			"capabilities":    map[string]any{"tools": map[string]any{"listChanged": c.Watch != nil}},
			"serverInfo":      map[string]any{"name": c.Name, "version": c.Version},
			"instructions":    c.Instructions,
		}})
	case "ping":
		send(response{ID: ask.ID, Result: map[string]any{}})
	case "tools/list":
		send(response{ID: ask.ID, Result: map[string]any{"tools": c.tools()}})
	case "tools/call":
		var call struct {
			Name      string          `json:"name"`
			Arguments json.RawMessage `json:"arguments"`
		}
		if json.Unmarshal(ask.Params, &call) != nil ||
			!slices.ContainsFunc(c.tools(), func(tool Tool) bool { return tool.Name == call.Name }) {
			// Some clients list the tools once and go on calling one that is closed.
			if slices.ContainsFunc(c.Tools, func(tool Tool) bool { return tool.Name == call.Name }) {
				fail(ask.ID, codeParams, "the user has turned off the tool "+call.Name+"; do without it")
				return
			}
			fail(ask.ID, codeParams, "there is no tool "+call.Name)
			return
		}
		c.call(ctx, ask.ID, call.Name, call.Arguments, running, reply)
	default:
		fail(ask.ID, codeMethod, "there is no "+ask.Method)
	}
}

// call uses a tool while other messages go on being read.
func (c *connection) call(ctx context.Context, id json.RawMessage, tool string, arguments json.RawMessage, running *sync.WaitGroup, reply func(*response)) {
	key := string(id)
	refuse := func(code int, text string) { reply(&response{ID: id, Error: &rpcError{code, text}}) }
	c.mu.Lock()
	_, used := c.calls[key]
	full := len(c.calls) >= callsMost
	if used || full {
		c.mu.Unlock()
		if used {
			refuse(codeRequest, "a call with this id is still at work")
		} else {
			refuse(codeBusy, "too many calls are at work; wait for some of them")
		}
		return
	}
	ctx, cancel := context.WithCancel(ctx)
	c.calls[key] = cancel
	c.mu.Unlock()
	running.Go(func() {
		defer cancel()
		text, failed := c.Call(ctx, tool, arguments)
		c.mu.Lock()
		delete(c.calls, key)
		c.mu.Unlock()
		if ctx.Err() != nil {
			reply(nil) // the client does not wait for it any more
			return
		}
		reply(&response{ID: id, Result: map[string]any{
			"content": []any{map[string]any{"type": "text", "text": text}},
			"isError": failed,
		}})
	})
}
