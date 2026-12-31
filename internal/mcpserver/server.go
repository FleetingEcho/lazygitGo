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
)

type connection struct {
	*Server
	mu    sync.Mutex // of out and calls
	out   *json.Encoder
	calls map[string]context.CancelFunc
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

func (c *connection) send(answer response) {
	answer.Version = "2.0"
	if len(answer.ID) == 0 {
		answer.ID = json.RawMessage("null")
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	_ = c.out.Encode(answer)
}

func (c *connection) fail(id json.RawMessage, code int, text string) {
	c.send(response{ID: id, Error: &rpcError{code, text}})
}

func (c *connection) take(ctx context.Context, line []byte, running *sync.WaitGroup) {
	if !json.Valid(line) {
		c.fail(nil, codeParse, "this is not JSON")
		return
	}
	var ask message
	if json.Unmarshal(line, &ask) != nil || ask.Version != "2.0" {
		c.fail(nil, codeRequest, "this is not a JSON-RPC 2.0 message")
		return
	}
	if ask.Method == "" {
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
		c.send(response{ID: ask.ID, Result: map[string]any{
			"protocolVersion": version,
			"capabilities":    map[string]any{"tools": map[string]any{}},
			"serverInfo":      map[string]any{"name": c.Name, "version": c.Version},
			"instructions":    c.Instructions,
		}})
	case "ping":
		c.send(response{ID: ask.ID, Result: map[string]any{}})
	case "tools/list":
		c.send(response{ID: ask.ID, Result: map[string]any{"tools": c.Tools}})
	case "tools/call":
		var call struct {
			Name      string          `json:"name"`
			Arguments json.RawMessage `json:"arguments"`
		}
		if json.Unmarshal(ask.Params, &call) != nil ||
			!slices.ContainsFunc(c.Tools, func(tool Tool) bool { return tool.Name == call.Name }) {
			c.fail(ask.ID, codeParams, "there is no tool "+call.Name)
			return
		}
		c.call(ctx, ask.ID, call.Name, call.Arguments, running)
	default:
		c.fail(ask.ID, codeMethod, "there is no "+ask.Method)
	}
}

// call uses a tool while other messages go on being read.
func (c *connection) call(ctx context.Context, id json.RawMessage, tool string, arguments json.RawMessage, running *sync.WaitGroup) {
	ctx, cancel := context.WithCancel(ctx)
	key := string(id)
	c.mu.Lock()
	c.calls[key] = cancel
	c.mu.Unlock()
	running.Go(func() {
		defer cancel()
		text, failed := c.Call(ctx, tool, arguments)
		c.mu.Lock()
		delete(c.calls, key)
		c.mu.Unlock()
		if ctx.Err() != nil {
			return // the client does not wait for it any more
		}
		c.send(response{ID: id, Result: map[string]any{
			"content": []any{map[string]any{"type": "text", "text": text}},
			"isError": failed,
		}})
	})
}
