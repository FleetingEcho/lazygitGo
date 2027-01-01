package aichat

import (
	"cmp"
	"encoding/json"
	"fmt"
	"strings"
)

func openAIBody(request Request) object {
	var messages []object
	if request.System != "" {
		messages = append(messages, object{"role": "system", "content": request.System})
	}
	for _, message := range request.Messages {
		if message.Assistant {
			turn := object{"role": "assistant", "content": message.Text}
			if message.Reasoned {
				turn["reasoning_content"] = message.Thinking
			}
			var calls []object
			for _, call := range message.Calls {
				calls = append(calls, object{"id": call.ID, "type": "function", "function": object{"name": call.Name, "arguments": string(call.Arguments)}})
			}
			if calls != nil {
				turn["tool_calls"] = calls
			}
			messages = append(messages, turn)
			continue
		}
		for _, result := range message.Results {
			text := result.Text
			if result.Failed {
				text = "Error: " + text
			}
			messages = append(messages, object{"role": "tool", "tool_call_id": result.ID, "content": text})
		}
		if message.Text != "" {
			messages = append(messages, object{"role": "user", "content": message.Text})
		}
	}
	// The limit of the answer is left out: its name differs between models, and
	// without it each has its own.
	body := object{"model": request.Model, "messages": messages, "stream": true, "stream_options": object{"include_usage": true}}
	if len(request.Tools) > 0 {
		var tools []object
		for _, tool := range request.Tools {
			tools = append(tools, object{"type": "function", "function": object{"name": tool.Name, "description": tool.Help, "parameters": tool.Schema}})
		}
		body["tools"] = tools
	}
	return body
}

type openAICall struct {
	id, name  string
	arguments strings.Builder
}

type openAIAnswer struct {
	text, thinking        strings.Builder
	calls                 []*openAICall
	byIndex               map[int]*openAICall
	reasoned              bool
	refused               bool
	stop                  string
	input, output, cached int
}

func (a *openAIAnswer) read(data []byte, tell func(Piece)) (bool, error) {
	if string(data) == "[DONE]" {
		if !a.ended() {
			return false, BrokeOff
		}
		return true, nil
	}
	var event struct {
		Choices []struct {
			Delta struct {
				Content          string `json:"content"`
				Refusal          string `json:"refusal"`
				ReasoningContent string `json:"reasoning_content"`
				Reasoning        string `json:"reasoning"`
				Calls            []struct {
					Index    *int   `json:"index"`
					ID       string `json:"id"`
					Function struct {
						Name      string `json:"name"`
						Arguments string `json:"arguments"`
					} `json:"function"`
				} `json:"tool_calls"`
			} `json:"delta"`
			Stop string `json:"finish_reason"`
		} `json:"choices"`
		Usage struct {
			Input  int `json:"prompt_tokens"`
			Output int `json:"completion_tokens"`
			Detail struct {
				Cached int `json:"cached_tokens"`
			} `json:"prompt_tokens_details"`
			// DeepSeek has its own word for it.
			Hit int `json:"prompt_cache_hit_tokens"`
		} `json:"usage"`
		Error json.RawMessage `json:"error"`
	}
	if err := json.Unmarshal(data, &event); err != nil {
		return false, BadAnswer
	}
	if len(event.Error) > 0 && string(event.Error) != "null" {
		return false, &APIError{Message: cmp.Or(errorText(data), string(StoppedInside))}
	}
	a.input, a.output = max(a.input, event.Usage.Input), max(a.output, event.Usage.Output)
	a.cached = max(a.cached, event.Usage.Detail.Cached, event.Usage.Hit)
	if len(event.Choices) == 0 {
		return false, nil
	}
	choice := event.Choices[0]
	a.stop = cmp.Or(choice.Stop, a.stop)
	a.reasoned = a.reasoned || choice.Delta.ReasoningContent != ""
	a.refused = a.refused || choice.Delta.Refusal != ""
	piece := Piece{choice.Delta.Content + choice.Delta.Refusal, cmp.Or(choice.Delta.ReasoningContent, choice.Delta.Reasoning)}
	a.text.WriteString(piece.Text)
	a.thinking.WriteString(piece.Thinking)
	if piece != (Piece{}) {
		tell(piece)
	}
	for _, part := range choice.Delta.Calls {
		var call *openAICall
		if part.Index != nil {
			call = a.byIndex[*part.Index]
		} else if part.ID == "" && len(a.calls) > 0 {
			call = a.calls[len(a.calls)-1]
		}
		if call == nil {
			call = &openAICall{}
			a.calls = append(a.calls, call)
			if part.Index != nil {
				if a.byIndex == nil {
					a.byIndex = map[int]*openAICall{}
				}
				a.byIndex[*part.Index] = call
			}
		}
		call.id, call.name = cmp.Or(call.id, part.ID), cmp.Or(call.name, part.Function.Name)
		call.arguments.WriteString(part.Function.Arguments)
	}
	return false, nil
}

func (a *openAIAnswer) ended() bool { return a.stop != "" }

func (a *openAIAnswer) reply() (Reply, error) {
	reply := Reply{Message: Message{Assistant: true, Text: a.text.String(), Thinking: a.thinking.String(), Reasoned: a.reasoned}, Stop: "end", Input: a.input, Output: a.output, Cached: a.cached}
	switch {
	case a.stop == "length":
		reply.Stop = "length"
		return reply, nil
	case a.stop == "content_filter" || a.refused:
		reply.Stop = "refusal"
		return reply, nil
	}
	// Some servers say "stop" though there are calls.
	for i, call := range a.calls {
		input, err := arguments(call.arguments.String())
		if err != nil {
			return Reply{}, err
		}
		if call.name == "" {
			return Reply{}, BadCall
		}
		reply.Calls = append(reply.Calls, Call{cmp.Or(call.id, fmt.Sprintf("call_%d", i)), call.name, input})
		reply.Stop = "tools"
	}
	return reply, nil
}
