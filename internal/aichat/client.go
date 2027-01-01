// Package aichat talks to the language models of the user's own services, over
// Anthropic's Messages API or the chat completions API that OpenAI began and
// many others offer.
//
// It uses plain HTTP rather than a vendor's library: one client serves both
// kinds and any server that is compatible with them, and no key is ever taken
// from the environment, which would then go to whatever address is set here.
package aichat

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"
)

// Format is the API that a service speaks.
type Format string

const (
	Anthropic Format = "anthropic"
	OpenAI    Format = "openai"
)

const (
	anthropicVersion = "2023-06-01"

	answerLimit = 32 << 20
	lineLimit   = 8 << 20
	errorLimit  = 64 << 10
	modelsMost  = 2000
	// defaultOutput is asked for where the model's own limit is not known. Every
	// model allows as much.
	defaultOutput = 8192
)

// Client is one service.
type Client struct {
	Format Format
	// Base is the address as the user wrote it.
	Base string
	// Key is "" for a service without one.
	Key string
}

// httpClient follows no redirect: the key would go along to the other place.
var httpClient = &http.Client{
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	Transport: func() http.RoundTripper {
		transport := http.DefaultTransport.(*http.Transport).Clone()
		transport.DialContext = (&net.Dialer{Timeout: 15 * time.Second, KeepAlive: 30 * time.Second}).DialContext
		return transport
	}(),
}

// How long a server may send nothing before its answer is given up. Any byte
// counts, also those that only keep the connection. A model on the user's own
// computer may have to be loaded first, and reads a long question slowly.
var (
	quietMost      = 5 * time.Minute
	quietMostLocal = 20 * time.Minute
)

func (c Client) quiet() time.Duration {
	if strings.HasPrefix(c.Base, "http://") && !Exposed(c.Base) {
		return quietMostLocal
	}
	return quietMost
}

// heard is a body that tells of each time something came.
type heard struct {
	io.Reader
	tell func()
}

func (h heard) Read(into []byte) (int, error) {
	n, err := h.Reader.Read(into)
	if n > 0 {
		h.tell()
	}
	return n, err
}

// APIError is what a server said is wrong.
type APIError struct {
	Status  int
	Message string
}

func (e *APIError) Error() string {
	text := strings.TrimSpace(fmt.Sprintf("%d %s", e.Status, http.StatusText(e.Status)))
	if e.Status == 0 {
		return e.Message
	}
	if e.Message != "" {
		text += ": " + e.Message
	}
	return text
}

var versionPart = regexp.MustCompile(`^v\d+[a-z0-9]*$`)

// CheckBase says what is wrong with an address, nil for nothing.
func CheckBase(base string) error {
	_, err := parseBase(base)
	return err
}

func parseBase(base string) (*url.URL, error) {
	address, err := url.Parse(strings.TrimSpace(base))
	switch {
	case err != nil:
		return nil, NotAddress
	case address.Scheme != "http" && address.Scheme != "https" || address.Hostname() == "":
		return nil, NoScheme
	case address.User != nil:
		return nil, SecretInside
	case address.RawQuery != "" || address.ForceQuery || address.Fragment != "":
		return nil, QueryInside
	}
	return address, nil
}

// Origin is the server of an address: what a key belongs to.
func Origin(base string) string {
	address, err := parseBase(base)
	if err != nil {
		return ""
	}
	port := address.Port()
	if port == "" {
		port = map[string]string{"http": "80", "https": "443"}[address.Scheme]
	}
	return address.Scheme + "://" + net.JoinHostPort(strings.ToLower(address.Hostname()), port)
}

// Exposed says that what is sent there can be read on the way.
func Exposed(base string) bool {
	address, err := parseBase(base)
	if err != nil || address.Scheme != "http" {
		return false
	}
	host := strings.ToLower(address.Hostname())
	ip := net.ParseIP(host)
	return host != "localhost" && !strings.HasSuffix(host, ".localhost") && (ip == nil || !ip.IsLoopback())
}

// ChatURL is where messages go.
func (c Client) ChatURL() (string, error) {
	if c.Format == Anthropic {
		return c.at("messages")
	}
	return c.at("chat/completions")
}

// at adds a path to the address. The version is added where there is none, and
// an address that already ends in the path of the chat is taken too.
func (c Client) at(path string) (string, error) {
	address, err := parseBase(c.Base)
	if err != nil {
		return "", err
	}
	base := strings.TrimRight(address.Path, "/")
	for _, end := range []string{"/chat/completions", "/messages"} {
		base = strings.TrimSuffix(base, end)
	}
	if !slices.ContainsFunc(strings.Split(base, "/"), versionPart.MatchString) {
		base += "/v1"
	}
	address.Path, address.RawPath = base+"/"+path, ""
	return address.String(), nil
}

// do sends a request, and turns an answer that is an error into one.
func (c Client) do(ctx context.Context, method, address string, body any) (*http.Response, error) {
	var content io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		content = bytes.NewReader(data)
	}
	request, err := http.NewRequestWithContext(ctx, method, address, content)
	if err != nil {
		return nil, err
	}
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	request.Header.Set("User-Agent", "lazygitGo")
	if c.Format == Anthropic {
		request.Header.Set("anthropic-version", anthropicVersion)
	}
	switch {
	case c.Key == "":
	case strings.ContainsFunc(c.Key, func(r rune) bool { return r <= ' ' || r > '~' }):
		return nil, OddKey
	case c.Format == Anthropic:
		request.Header.Set("x-api-key", c.Key)
		if request.URL.Hostname() != "api.anthropic.com" {
			// Gateways that speak this API look for the key in either place.
			request.Header.Set("Authorization", "Bearer "+c.Key)
		}
	default:
		request.Header.Set("Authorization", "Bearer "+c.Key)
	}
	answer, err := httpClient.Do(request)
	if err != nil {
		var wrapped *url.Error
		if errors.As(err, &wrapped) {
			err = wrapped.Err
		}
		return nil, err
	}
	if answer.StatusCode == http.StatusOK {
		return answer, nil
	}
	defer answer.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(answer.Body, errorLimit))
	if answer.StatusCode >= 300 && answer.StatusCode < 400 {
		return nil, &APIError{answer.StatusCode, string(SentElsewhere)}
	}
	return nil, &APIError{answer.StatusCode, c.clean(errorText(data))}
}

// clean takes the key out of what a server said, and makes it short.
func (c Client) clean(text string) string {
	if c.Key != "" {
		text = strings.ReplaceAll(text, c.Key, "•••")
	}
	text = strings.Join(strings.Fields(text), " ")
	if runes := []rune(text); len(runes) > 400 {
		text = string(runes[:400]) + "…"
	}
	return text
}

// errorText finds the message in the forms that servers have for errors.
func errorText(data []byte) string {
	var answer struct {
		Error   json.RawMessage `json:"error"`
		Message string          `json:"message"`
		Detail  json.RawMessage `json:"detail"`
	}
	if json.Unmarshal(data, &answer) != nil {
		if text := strings.TrimSpace(string(data)); !strings.HasPrefix(text, "<") {
			return text
		}
		return ""
	}
	for _, part := range []json.RawMessage{answer.Error, answer.Detail} {
		var text string
		var inner struct {
			Message string `json:"message"`
		}
		switch {
		case json.Unmarshal(part, &text) == nil && text != "":
			return text
		case json.Unmarshal(part, &inner) == nil && inner.Message != "":
			return inner.Message
		}
	}
	return answer.Message
}

// Model is one that a service has. The numbers are 0 where it does not tell.
type Model struct {
	ID, Name string
	// Context is how many tokens it reads, and Output how many it writes.
	Context, Output int
}

// Models asks a service for its models, sorted by name.
func (c Client) Models(ctx context.Context) ([]Model, error) {
	address, err := c.at("models")
	if err != nil {
		return nil, err
	}
	type listed struct {
		ID         string `json:"id"`
		Name       string `json:"display_name"`
		MaxInput   int    `json:"max_input_tokens"`
		MaxOutput  int    `json:"max_tokens"`
		Length     int    `json:"context_length"`
		Window     int    `json:"context_window"`
		ModelLimit int    `json:"max_model_len"`
	}
	var models []Model
	seen := map[string]bool{}
	for after := ""; ; {
		page := address
		if c.Format == Anthropic {
			page += "?limit=1000"
			if after != "" {
				page += "&after_id=" + url.QueryEscape(after)
			}
		}
		answer, err := c.do(ctx, http.MethodGet, page, nil)
		if err != nil {
			return nil, err
		}
		data, err := io.ReadAll(io.LimitReader(answer.Body, answerLimit))
		answer.Body.Close()
		if err != nil {
			return nil, err
		}
		var list struct {
			Data []listed `json:"data"`
			More bool     `json:"has_more"`
			Last string   `json:"last_id"`
		}
		if json.Unmarshal(data, &list) != nil && json.Unmarshal(data, &list.Data) != nil {
			return nil, BadList
		}
		fresh := 0
		for _, one := range list.Data {
			if one.ID == "" || seen[one.ID] || len(models) == modelsMost {
				continue
			}
			seen[one.ID] = true
			fresh++
			models = append(models, Model{one.ID, one.Name, max(one.MaxInput, one.Length, one.Window, one.ModelLimit, 0), max(one.MaxOutput, 0)})
		}
		if c.Format != Anthropic || !list.More || list.Last == "" || fresh == 0 {
			break
		}
		after = list.Last
	}
	slices.SortFunc(models, func(a, b Model) int { return strings.Compare(a.ID, b.ID) })
	return models, nil
}

// Tool is something the model may ask for. Schema is that of its arguments.
type Tool struct {
	Name, Help string
	Schema     json.RawMessage
}

// Call is what the model asks for.
type Call struct {
	ID        string          `json:"id"`
	Name      string          `json:"name"`
	Arguments json.RawMessage `json:"arguments"`
}

// Result answers a call.
type Result struct {
	ID     string `json:"id"`
	Text   string `json:"text"`
	Failed bool   `json:"failed,omitempty"`
}

// Message is a turn: the user's text or the results of calls, or, with
// Assistant, what the model said and asked for. It can be kept as JSON.
type Message struct {
	Assistant bool     `json:"assistant,omitempty"`
	Text      string   `json:"text,omitempty"`
	Calls     []Call   `json:"calls,omitempty"`
	Results   []Result `json:"results,omitempty"`
	// Thinking is what the model shows of its thoughts.
	Thinking string `json:"thinking,omitempty"`
	// Blocks are the parts of an answer as Anthropic's API gave them. They go
	// back as they are, or the model may refuse its own thoughts.
	Blocks []json.RawMessage `json:"blocks,omitempty"`
	// Reasoned says that the server has a field for thoughts, which it may want
	// back.
	Reasoned bool `json:"reasoned,omitempty"`
}

// Bare is the message without the model's thoughts, which only the model that
// had them takes back, and only while all that came before is as it was.
func (m Message) Bare() Message {
	m.Thinking, m.Blocks, m.Reasoned = "", nil, false
	return m
}

// Request is a conversation to go on with.
type Request struct {
	Model, System string
	Messages      []Message
	Tools         []Tool
	// Output is the most tokens to write, 0 for what suits the model.
	Output int
}

// Piece is a part of an answer as it arrives.
type Piece struct{ Text, Thinking string }

// Reply is a whole answer.
type Reply struct {
	Message
	// Stop is why it ended: "end", "tools", "length" or "refusal".
	Stop string
	// Input and Output are tokens, and Cached those of Input that the server had
	// kept from an earlier request.
	Input, Output, Cached int
}

// Stream sends a request and gives the answer piece by piece. Calls are only
// there when the model asked for them to be done: not in an answer cut short. A
// server that goes quiet is not waited for without end.
func (c Client) Stream(ctx context.Context, request Request, tell func(Piece)) (Reply, error) {
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	most := c.quiet()
	timer := time.AfterFunc(most, func() { cancel(WentQuiet) })
	defer timer.Stop()
	reply, err := c.stream(ctx, request, tell, func() { timer.Reset(most) })
	if err != nil && errors.Is(context.Cause(ctx), WentQuiet) {
		return Reply{}, WentQuiet
	}
	return reply, err
}

func (c Client) stream(ctx context.Context, request Request, tell func(Piece), came func()) (Reply, error) {
	address, err := c.ChatURL()
	if err != nil {
		return Reply{}, err
	}
	var body any
	var reader answerReader
	if c.Format == Anthropic {
		body, reader = anthropicBody(request, strings.HasPrefix(address, "https://api.anthropic.com/")), &anthropicAnswer{}
	} else {
		body, reader = openAIBody(request), &openAIAnswer{}
	}
	answer, err := c.do(ctx, http.MethodPost, address, body)
	if err != nil {
		return Reply{}, err
	}
	defer answer.Body.Close()
	came()
	from := heard{answer.Body, came}
	if kind, _, _ := mime.ParseMediaType(answer.Header.Get("Content-Type")); kind == "application/json" || kind == "text/html" {
		data, _ := io.ReadAll(io.LimitReader(from, errorLimit))
		var failed struct {
			Error json.RawMessage `json:"error"`
		}
		if json.Unmarshal(data, &failed) == nil && len(failed.Error) > 0 && string(failed.Error) != "null" {
			return Reply{}, &APIError{0, c.clean(errorText(data))}
		}
		return Reply{}, NoStream
	}
	if tell == nil {
		tell = func(Piece) {}
	}
	lines := bufio.NewScanner(io.LimitReader(from, answerLimit))
	lines.Buffer(nil, lineLimit)
	for lines.Scan() {
		data, ok := bytes.CutPrefix(lines.Bytes(), []byte("data:"))
		if data = bytes.TrimSpace(data); !ok || len(data) == 0 {
			continue
		}
		done, err := reader.read(data, tell)
		if err != nil {
			var said *APIError
			if errors.As(err, &said) {
				said.Message = c.clean(said.Message)
			}
			return Reply{}, err
		}
		if done {
			return reader.reply()
		}
	}
	if err := lines.Err(); err != nil {
		return Reply{}, err
	}
	if ctx.Err() != nil {
		return Reply{}, ctx.Err()
	}
	if reader.ended() {
		return reader.reply()
	}
	return Reply{}, BrokeOff
}

// answerReader puts an answer together from its events.
type answerReader interface {
	read(data []byte, tell func(Piece)) (done bool, err error)
	// ended says whether what was read is a whole answer.
	ended() bool
	reply() (Reply, error)
}

// arguments are those of a call, which has to be an object.
func arguments(text string) (json.RawMessage, error) {
	if strings.TrimSpace(text) == "" {
		text = "{}"
	}
	var object map[string]json.RawMessage
	if json.Unmarshal([]byte(text), &object) != nil || object == nil {
		return nil, BadCall
	}
	return json.RawMessage(text), nil
}
