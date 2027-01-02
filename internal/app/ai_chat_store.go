package app

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/aichat"
	"github.com/FleetingEcho/lazygitGo/internal/safego"
)

// The AI chats on disk: a file each in the app's data folder, which only the
// user can read, as they hold code. A file that cannot be read is left as it is.

// aiEntry is a turn of a chat.
type aiEntry struct {
	aichat.Message
	At time.Time `json:"at"`
	// Model is the reference of the model that wrote it.
	Model string `json:"model,omitempty"`
	// Server is where that model was, as aichat.Origin writes it. Older entries
	// have none.
	Server string `json:"server,omitempty"`
	// Seen is what the user was looking at, as told to the model, and SeenName
	// how the chat shows it.
	Seen     string `json:"seen,omitempty"`
	SeenName string `json:"seen_name,omitempty"`
	// Stopped says that the user stopped the answer here.
	Stopped bool `json:"stopped,omitempty"`
}

// aiChat is a conversation. Only the UI thread uses it.
type aiChat struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// Repo is the one repository it is about, "" for a general one.
	Repo    string    `json:"repo,omitempty"`
	Model   string    `json:"model,omitempty"`
	Began   time.Time `json:"began"`
	Changed time.Time `json:"changed"`
	Entries []aiEntry `json:"entries"`
	// Input and Output are the tokens used so far. Of those read, the server had
	// kept Cached from before, which most services charge little for.
	Input  int `json:"input_tokens,omitempty"`
	Output int `json:"output_tokens,omitempty"`
	Cached int `json:"cached_tokens,omitempty"`
	// Of the entries before Since nothing goes to the model any more, of those
	// before Blank not what tools answered, and of those before Unsigned not the
	// model's thoughts.
	Since    int `json:"since,omitempty"`
	Blank    int `json:"blank,omitempty"`
	Unsigned int `json:"unsigned,omitempty"`
	// Blind leaves out what the user is looking at, also what earlier questions
	// had of it.
	Blind bool `json:"blind,omitempty"`

	aiChatNow
}

// aiFound is whether the search of the list last found the chat.
type aiFound struct {
	query, name string
	entries     int
	yes         bool
}

// aiChatNow is what of a chat ends with the app.
type aiChatNow struct {
	draft string
	// chosen says that the user picked what it is about.
	chosen bool
	found  aiFound
	state  int
	queued uint64
	// run changes with each start and stop, so that what comes late is known.
	run     int
	cancel  func()
	partial string
	// server is where the answer on its way comes from.
	server string
	// thinks says that the model is thinking, and at which tool is at work.
	thinks  bool
	at      string
	results []aichat.Result
	err     string
	// unread says that an answer ended while the chat was not on screen.
	unread bool
	// opened tells how the buttons of a chat did, by the ID of their call.
	opened map[string]string
}

// The states of a chat.
const (
	aiIdle = iota
	aiQueued
	aiAnswering
)

func (c *aiChat) busy() bool { return c.state != aiIdle }

var aiChatFile = regexp.MustCompile(`^[A-Z0-9]{16,40}\.json$`)

// readAIChats reads the chats in a folder, the last used first, and counts the
// files that it could not make out.
func readAIChats(dir string) (chats []*aiChat, unread int) {
	files, err := os.ReadDir(dir)
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			unread++
		}
		return nil, unread
	}
	for _, file := range files {
		if !aiChatFile.MatchString(file.Name()) {
			continue
		}
		content, err := os.ReadFile(filepath.Join(dir, file.Name()))
		chat := &aiChat{}
		if err != nil || json.Unmarshal(content, chat) != nil || chat.ID+".json" != file.Name() || len(chat.Entries) == 0 {
			unread++
			continue
		}
		chat.mend()
		chats = append(chats, chat)
	}
	sortAIChats(chats)
	return chats, unread
}

func sortAIChats(chats []*aiChat) {
	slices.SortStableFunc(chats, func(a, b *aiChat) int { return b.Changed.Compare(a.Changed) })
}

// mend puts a chat right that the app ended in the middle of: a call that has no
// result is refused by the server.
func (c *aiChat) mend() {
	for _, bound := range []*int{&c.Since, &c.Blank, &c.Unsigned} {
		*bound = min(max(*bound, 0), len(c.Entries))
	}
	for i := 0; i < len(c.Entries); i++ {
		calls := c.Entries[i].Calls
		if len(calls) == 0 {
			continue
		}
		if i+1 == len(c.Entries) || len(c.Entries[i+1].Results) == 0 {
			c.Entries = slices.Insert(c.Entries, i+1, aiEntry{At: c.Entries[i].At})
		}
		c.Entries[i+1].Results = answerAll(calls, c.Entries[i+1].Results)
	}
}

// setBlind says whether the model is told what the user looks at.
func (c *aiChat) setBlind(blind bool) {
	if c.Blind == blind {
		return
	}
	c.Blind = blind
	if slices.ContainsFunc(c.Entries, func(entry aiEntry) bool { return entry.Seen != "" }) {
		// What the model thought was about messages that are others now.
		c.Unsigned = len(c.Entries)
	}
}

// answerAll gives each call its result, in order, and those without one the
// word that it was stopped.
func answerAll(calls []aichat.Call, results []aichat.Result) []aichat.Result {
	all := make([]aichat.Result, 0, len(calls))
	for _, call := range calls {
		at := slices.IndexFunc(results, func(result aichat.Result) bool { return result.ID == call.ID })
		if at < 0 {
			all = append(all, aichat.Result{ID: call.ID, Text: "The user stopped this before it was done.", Failed: true})
			continue
		}
		all = append(all, results[at])
	}
	return all
}

// aiSaver writes the chats away from the UI thread, the last state of each.
type aiSaver struct {
	dir string
	// failed is told of a chat that could not be kept, or not be deleted.
	failed func(id string, deleting bool, err error)

	mu sync.Mutex
	// waiting has what to write, nil for a file to delete.
	waiting map[string][]byte
	writing sync.Mutex
}

func (w *aiSaver) put(id string, content []byte) {
	w.mu.Lock()
	if w.waiting == nil {
		w.waiting = map[string][]byte{}
	}
	w.waiting[id] = content
	w.mu.Unlock()
	safego.Go(w.flush)
}

// quiet has it tell of no failure any more.
func (w *aiSaver) quiet() {
	w.writing.Lock()
	w.failed = nil
	w.writing.Unlock()
}

// flush returns once all that waited is written.
func (w *aiSaver) flush() {
	w.writing.Lock()
	defer w.writing.Unlock()
	for {
		w.mu.Lock()
		var id string
		var content []byte
		for id, content = range w.waiting {
			break
		}
		delete(w.waiting, id)
		w.mu.Unlock()
		if id == "" {
			return
		}
		if err := w.write(id, content); err != nil && w.failed != nil {
			w.failed(id, content == nil, err)
		}
	}
}

func (w *aiSaver) write(id string, content []byte) error {
	path := filepath.Join(w.dir, id+".json")
	if content == nil {
		if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		return nil
	}
	if err := os.MkdirAll(w.dir, 0o700); err != nil {
		return err
	}
	return writePrivateFile(path, content)
}

// aiName makes a chat's name of its first question.
func aiName(question string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(question), "\n")
	return shorten(strings.Join(strings.Fields(line), " "), 48)
}

// --- what goes to the model ---

const aiLeftOut = "(Left out: this was long ago in the chat. Ask for it again if you need it.)"

// aiReadBefore goes with a question that follows looked up things. Nothing else
// tells the model that the user, or an agent, went on working in between.
const aiReadBefore = "[From lazygitGo: what your tools returned above was read before this message, and the repository may have changed since. " +
	"If the answer depends on uncommitted or staged changes, files, branches, commits or conflicts, read them again now, also where you have answered this before.]"

// messages is the chat as the model gets it. ref is the model's.
func (c *aiChat) messages(ref string) []aichat.Message {
	var messages []aichat.Message
	looked := false
	for i, entry := range c.Entries {
		looked = looked || len(entry.Results) > 0
		if i < c.Since {
			continue
		}
		message := entry.Message
		if message.Assistant {
			if entry.Model != ref || i < c.Unsigned || entry.Stopped {
				message = message.Bare()
			}
			if message.Text == "" && len(message.Calls) == 0 {
				continue
			}
			messages = append(messages, message)
			continue
		}
		if i < c.Blank && len(message.Results) > 0 {
			message.Results = slices.Clone(message.Results)
			for at := range message.Results {
				if len(message.Results[at].Text) > len(aiLeftOut) {
					message.Results[at].Text = aiLeftOut
				}
			}
		}
		if entry.Seen != "" && !c.Blind {
			message.Text = "<looking_at>" + entry.Seen + "</looking_at>\n\n" + message.Text
		}
		if looked && len(entry.Results) == 0 {
			message.Text = aiReadBefore + "\n\n" + message.Text
		}
		// Two turns of the user's in a row, after an answer that failed or was
		// stopped, are one: some servers take no other order.
		if last := len(messages) - 1; last >= 0 && !messages[last].Assistant {
			messages[last].Results = append(slices.Clone(messages[last].Results), message.Results...)
			messages[last].Text = strings.TrimSpace(messages[last].Text + "\n\n" + message.Text)
			continue
		}
		messages = append(messages, message)
	}
	return messages
}

func aiSize(messages []aichat.Message) int {
	size := 0
	for _, message := range messages {
		size += len(message.Text)
		for _, block := range message.Blocks {
			size += len(block)
		}
		for _, call := range message.Calls {
			size += len(call.Name) + len(call.Arguments)
		}
		for _, result := range message.Results {
			size += len(result.Text)
		}
	}
	return size
}

// fit leaves out the oldest of a chat until the rest is below most bytes: first
// what tools answered to earlier questions, which is most of it and can be asked
// for again, then whole questions, then what tools answered to the last one. So
// the model knows what was talked about for as long as it can. It goes well below,
// so that it is seldom needed: the server has to read everything anew then. It
// is false when nothing could be left out.
func (c *aiChat) fit(ref string, most int) bool {
	if aiSize(c.messages(ref)) <= most {
		return true
	}
	goal, did := most*3/5, false
	question := len(c.Entries) - 1
	for question > 0 && (c.Entries[question].Assistant || len(c.Entries[question].Results) > 0) {
		question--
	}
	for aiSize(c.messages(ref)) > goal {
		if c.blankNext(question) {
			did = true
			continue
		}
		next := -1
		for i := c.Since + 1; i < len(c.Entries); i++ {
			if !c.Entries[i].Assistant && len(c.Entries[i].Results) == 0 {
				next = i
				break
			}
		}
		if next >= 0 {
			c.Since = next
			did = true
			continue
		}
		// The last answers stay, as the model has not seen them yet.
		if !c.blankNext(len(c.Entries) - 1) {
			break
		}
		did = true
	}
	if did {
		c.Unsigned = len(c.Entries)
	}
	return did
}

// blankNext leaves out the oldest results that still go to the model, of those
// before end.
func (c *aiChat) blankNext(end int) bool {
	for i := max(c.Blank, c.Since); i < end; i++ {
		if len(c.Entries[i].Results) > 0 {
			c.Blank = i + 1
			return true
		}
	}
	return false
}
