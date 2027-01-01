package aichat

import (
	"cmp"
	"encoding/json"
	"strings"
)

type object = map[string]any

// anthropicBody is a request. cached has the server keep what it read, which
// makes the next turn much cheaper; not every compatible one knows the field.
func anthropicBody(request Request, cached bool) object {
	var messages []object
	for _, message := range request.Messages {
		role, content := "user", []any{}
		if message.Assistant {
			role = "assistant"
			for _, block := range message.Blocks {
				content = append(content, block)
			}
		}
		if len(content) == 0 {
			// The results come first, as the API wants them.
			for _, result := range message.Results {
				content = append(content, object{"type": "tool_result", "tool_use_id": result.ID, "content": result.Text, "is_error": result.Failed})
			}
			if message.Text != "" {
				content = append(content, object{"type": "text", "text": message.Text})
			}
			for _, call := range message.Calls {
				content = append(content, object{"type": "tool_use", "id": call.ID, "name": call.Name, "input": call.Arguments})
			}
		}
		messages = append(messages, object{"role": role, "content": content})
	}
	body := object{"model": request.Model, "max_tokens": cmp.Or(request.Output, defaultOutput), "messages": messages, "stream": true}
	if request.System != "" {
		body["system"] = request.System
	}
	if cached {
		keep := object{"type": "ephemeral"}
		if request.System != "" {
			body["system"] = []any{object{"type": "text", "text": request.System, "cache_control": keep}}
		}
		if len(messages) > 1 {
			content := messages[len(messages)-1]["content"].([]any)
			if last, ok := content[len(content)-1].(object); ok {
				last["cache_control"] = keep
			}
		}
	}
	if len(request.Tools) > 0 {
		var tools []object
		for _, tool := range request.Tools {
			tools = append(tools, object{"name": tool.Name, "description": tool.Help, "input_schema": tool.Schema})
		}
		body["tools"] = tools
	}
	return body
}

type anthropicBlock struct {
	fields                       object
	text, thinking, input, proof strings.Builder
}

type anthropicAnswer struct {
	blocks                []*anthropicBlock
	stop                  string
	input, output, cached int
	whole                 bool
}

func (a *anthropicAnswer) read(data []byte, tell func(Piece)) (bool, error) {
	var event struct {
		Type    string `json:"type"`
		Index   int    `json:"index"`
		Message struct {
			Usage anthropicUsage `json:"usage"`
		} `json:"message"`
		Block object `json:"content_block"`
		Delta struct {
			Type      string `json:"type"`
			Text      string `json:"text"`
			Thinking  string `json:"thinking"`
			Signature string `json:"signature"`
			JSON      string `json:"partial_json"`
			Stop      string `json:"stop_reason"`
		} `json:"delta"`
		Usage anthropicUsage `json:"usage"`
		Error struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(data, &event); err != nil {
		return false, BadAnswer
	}
	switch event.Type {
	case "message_start":
		a.count(event.Message.Usage)
	case "content_block_start":
		if event.Index != len(a.blocks) || event.Block == nil {
			return false, BadAnswer
		}
		block := &anthropicBlock{fields: event.Block}
		a.blocks = append(a.blocks, block)
		text, _ := event.Block["text"].(string)
		thinking, _ := event.Block["thinking"].(string)
		block.text.WriteString(text)
		block.thinking.WriteString(thinking)
		if text != "" || thinking != "" {
			tell(Piece{text, thinking})
		}
	case "content_block_delta":
		if event.Index < 0 || event.Index >= len(a.blocks) {
			return false, BadAnswer
		}
		block := a.blocks[event.Index]
		block.text.WriteString(event.Delta.Text)
		block.thinking.WriteString(event.Delta.Thinking)
		block.proof.WriteString(event.Delta.Signature)
		block.input.WriteString(event.Delta.JSON)
		if event.Delta.Text != "" || event.Delta.Thinking != "" {
			tell(Piece{event.Delta.Text, event.Delta.Thinking})
		}
	case "message_delta":
		a.stop = cmp.Or(event.Delta.Stop, a.stop)
		a.count(event.Usage)
	case "message_stop":
		a.whole = true
		return true, nil
	case "error":
		return false, &APIError{Message: cmp.Or(event.Error.Message, string(StoppedInside))}
	}
	return false, nil
}

type anthropicUsage struct {
	Input   int `json:"input_tokens"`
	Output  int `json:"output_tokens"`
	Cached  int `json:"cache_read_input_tokens"`
	Caching int `json:"cache_creation_input_tokens"`
}

func (a *anthropicAnswer) count(usage anthropicUsage) {
	a.input = max(a.input, usage.Input+usage.Cached+usage.Caching)
	a.output = max(a.output, usage.Output)
	a.cached = max(a.cached, usage.Cached)
}

func (a *anthropicAnswer) ended() bool { return a.whole }

func (a *anthropicAnswer) reply() (Reply, error) {
	reply := Reply{Message: Message{Assistant: true}, Stop: "end", Input: a.input, Output: a.output, Cached: a.cached}
	switch a.stop {
	case "tool_use":
		reply.Stop = "tools"
	case "max_tokens", "model_context_window_exceeded":
		reply.Stop = "length"
	case "refusal":
		reply.Stop = "refusal"
	}
	for _, block := range a.blocks {
		switch block.fields["type"] {
		case "text":
			block.fields["text"] = block.text.String()
			reply.Text += block.text.String()
		case "thinking":
			block.fields["thinking"] = block.thinking.String()
			if block.proof.Len() > 0 {
				block.fields["signature"] = block.proof.String()
			}
			reply.Thinking += block.thinking.String()
		case "tool_use":
			if reply.Stop != "tools" {
				// Cut short, or refused: it is not to be run, and a call that no
				// result follows cannot go back either.
				continue
			}
			text := block.input.String()
			if given, ok := block.fields["input"].(object); ok && text == "" && len(given) > 0 {
				whole, _ := json.Marshal(given)
				text = string(whole)
			}
			input, err := arguments(text)
			if err != nil {
				return Reply{}, err
			}
			id, _ := block.fields["id"].(string)
			name, _ := block.fields["name"].(string)
			block.fields["input"] = input
			reply.Calls = append(reply.Calls, Call{id, name, input})
		}
		raw, err := json.Marshal(block.fields)
		if err != nil {
			return Reply{}, err
		}
		reply.Blocks = append(reply.Blocks, raw)
	}
	return reply, nil
}
