package aichat

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
)

// State is how one part of a test went.
type State int

const (
	Unknown State = iota
	Good
	Bad
)

// Report is how a service does with one of its models.
type Report struct {
	// Reached is the server, Key whether it took the key, Streams whether the
	// answer came piece by piece, and Tools whether the model can call them.
	Reached, Key, Streams, Tools State
	// Err is what stopped the test, or why the model cannot use tools.
	Err error
}

// Usable says that the model can be talked to, with tools or without.
func (r Report) Usable() bool { return r.Streams == Good }

const tryWord = "lazygitgo"

var tryTool = Tool{Name: "echo", Help: "Gives the word back. Use it when asked to.",
	Schema: json.RawMessage(`{"type":"object","properties":{"word":{"type":"string"}},"required":["word"]}`)}

// Try talks to a model: once, or twice where it cannot use tools.
func (c Client) Try(ctx context.Context, model string) Report {
	ask := func(text string, tools ...Tool) (Reply, error) {
		// Models that think need room for it.
		return c.Stream(ctx, Request{Model: model, Messages: []Message{{Text: text}}, Tools: tools, Output: 2048}, nil)
	}
	reply, err := ask("This is a test of the connection. Call the tool echo with the word "+tryWord+".", tryTool)
	if err == nil {
		report := Report{Reached: Good, Key: Good, Streams: Good, Tools: Bad}
		for _, call := range reply.Calls {
			var given struct {
				Word string `json:"word"`
			}
			if call.Name == tryTool.Name && json.Unmarshal(call.Arguments, &given) == nil && strings.EqualFold(strings.TrimSpace(given.Word), tryWord) {
				report.Tools = Good
			}
		}
		return report
	}
	var said *APIError
	refused := errors.As(err, &said)
	switch {
	case ctx.Err() != nil:
		return Report{Err: ctx.Err()}
	case errors.Is(err, NoStream):
		return Report{Reached: Good, Streams: Bad, Err: err}
	case !refused:
		// The connection failed, unless an answer had begun.
		return Report{Reached: Bad, Err: err}
	case said.Status == http.StatusUnauthorized || said.Status == http.StatusForbidden:
		return Report{Reached: Good, Key: Bad, Err: err}
	case said.Status == http.StatusTooManyRequests || said.Status == http.StatusPaymentRequired:
		return Report{Reached: Good, Key: Good, Streams: Bad, Err: err}
	case said.Status == http.StatusNotFound || said.Status == http.StatusMethodNotAllowed || said.Status >= 300 && said.Status < 400:
		return Report{Reached: Good, Streams: Bad, Err: err}
	}
	// It may be the tools that the server does not take.
	if _, plain := ask("Answer with OK."); plain != nil {
		return Report{Reached: Good, Streams: Bad, Err: plain}
	}
	return Report{Reached: Good, Key: Good, Streams: Good, Tools: Bad, Err: err}
}
