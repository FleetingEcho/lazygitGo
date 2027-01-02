package app

import (
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/aichat"
	"github.com/FleetingEcho/lazygitGo/internal/forge"
)

// Windows drops an answer when the connection is closed with the end of the
// request unread, which was so where the request just filled the reader.
func TestWindowAnswersRequestsOfEveryLength(t *testing.T) {
	w := newAgentWindow(t)
	for _, size := range []int{64, 127, 128, 129, 256, 512, 1024, 1536, 2048, 4096, 8192} {
		// Another version is refused without the UI thread.
		head, tail := `{"agent":{"version":999,"action":"`, `"}}`
		request := head + strings.Repeat("x", size-len(head)-len(tail)) + tail + "\n"
		for range 3 {
			conn, err := net.DialTimeout("unix", noticeCommandSocket(w.bridge.data), time.Second)
			if err != nil {
				t.Fatal(err)
			}
			_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
			var answer agentAnswer
			if _, err = io.WriteString(conn, request); err == nil {
				err = json.NewDecoder(conn).Decode(&answer)
			}
			conn.Close()
			if err != nil || answer.Error == nil || answer.Error.Code != "version_mismatch" {
				t.Errorf("%d bytes: %+v, %v", size, answer, err)
			}
		}
	}
}

func TestAIChatTellsLengthFromOtherLimits(t *testing.T) {
	for _, one := range []struct {
		status  int
		message string
		want    bool
	}{
		{429, "Too many requests", false},
		{0, "Too many requests", false},
		{429, "Request too large: maximum 30000 tokens per min", false},
		{400, "This request would exceed the rate limit of 30,000 input tokens per minute", false},
		{400, "max_tokens: 32000 > 8192, which is the maximum allowed number of output tokens", false},
		{400, "max_tokens is too large: 32000", false},
		{503, "too many tokens in flight", false},
		{401, "the key is too long", false},
		{413, "", true},
		{400, "prompt is too long: 210000 tokens > 200000 maximum", true},
		{400, "This model's maximum context length is 8192 tokens", true},
		{400, "'max_tokens' is too large: 8192. This model's maximum context length is 4096 tokens", true},
		{400, "input length and `max_tokens` exceed context limit: 190000 + 20000 > 200000", true},
		{400, "the request has too many input tokens", true},
	} {
		if got := aiReadsLess(&aichat.APIError{Status: one.status, Message: one.message}); got != one.want {
			t.Errorf("%d %s: %v", one.status, one.message, got)
		}
	}
}

func TestAIChatKeepsItsContextWhenTheServerIsBusy(t *testing.T) {
	talk := newAITalk(t, func(w io.Writer, n int, body string) {
		if n == 3 {
			w.(http.ResponseWriter).WriteHeader(http.StatusTooManyRequests)
			fmt.Fprint(w, `{"error":{"message":"Too many requests"}}`)
			return
		}
		aiSays(w, "Yes.")
	})
	w, _ := newAIChatWindow(t, talk)
	w.put("The first question")
	w.put("The second question")
	chat := w.put("The third question")
	if !strings.Contains(chat.err, "Too many requests") || chat.Since != 0 || chat.Blank != 0 || talk.asked() != 3 {
		t.Fatalf("%q since %d blank %d, asked %d", chat.err, chat.Since, chat.Blank, talk.asked())
	}
	w.click("Try again")
	w.until("it is answered", func() bool { return !chat.busy() })
	if chat.err != "" || !strings.Contains(talk.body(4), "The first question") {
		t.Errorf("%q %s", chat.err, talk.body(4))
	}
}

func TestAIChatGoesToNoOtherServiceByItself(t *testing.T) {
	talk := newAITalk(t, func(w io.Writer, n int, body string) { aiSays(w, "Yes.") })
	other := newAITalk(t, func(w io.Writer, n int, body string) { aiSays(w, "Hm.") })
	w, _ := newAIChatWindow(t, talk)
	chat := w.put("What is in my code?")
	settings := w.s.currentSettings()
	settings.AIServices = []aiService{{ID: "servicetwo", Name: "Other", Format: aichat.OpenAI, Address: other.URL, Models: []aiModel{{ID: "big", Tested: aiWithTools}}}}
	settings.AIModel = aiModelRef("servicetwo", "big")
	w.frame()
	gone := tr(string(errAINoModel)) + " " + tr("This whole chat and the code in it go to the one you choose.")
	if w.s.sendAIChat(chat, "And now?") || len(chat.Entries) != 2 || !w.tt.HasText(gone) || !w.tt.HasText("Choose a model") {
		t.Fatalf("%+v %q", chat.Entries, w.tt.Texts())
	}
	w.s.goOnAIChat(chat)
	w.frame()
	if other.asked() != 0 {
		t.Fatal("the chat went to the other service")
	}
	// Once the user chose it, they are told where the chat goes.
	chat.Model = settings.AIModel
	w.frame()
	moved := trf("With your next question, this whole chat and the code in it go to %s (%s).", "Other", settings.AIServices[0].host())
	if w.tt.HasText(gone) || !w.tt.HasText(moved) {
		t.Errorf("%q", w.tt.Texts())
	}
	if w.put("And now?"); chat.err != "" || other.asked() != 1 || w.tt.HasText(moved) {
		t.Errorf("%q asked %d", chat.err, other.asked())
	}
	// A new chat takes the default model.
	w.s.newAIChat("")
	if w.put("Hello"); other.asked() != 2 {
		t.Errorf("asked %d", other.asked())
	}
}

func TestAIChatKeepsWhatCameBeforeAnError(t *testing.T) {
	talk := newAITalk(t, func(w io.Writer, n int, body string) {
		if n > 1 {
			aiSays(w, "the rest.")
			return
		}
		fmt.Fprint(w, `data: {"choices":[{"delta":{"content":"Half of "}}]}`+"\n\n")
		fmt.Fprint(w, `data: {"error":{"message":"overloaded"}}`+"\n\n")
	})
	w, _ := newAIChatWindow(t, talk)
	chat := w.put("Well?")
	if len(chat.Entries) != 2 || chat.Entries[1].Text != "Half of" || !chat.Entries[1].Stopped || !strings.Contains(chat.err, "overloaded") {
		t.Fatalf("%q %+v", chat.err, chat.Entries)
	}
	w.click("Try again")
	w.until("it goes on", func() bool { return !chat.busy() })
	if last := chat.Entries[len(chat.Entries)-1]; chat.err != "" || last.Text != "the rest." || !strings.Contains(talk.body(2), "Half of") {
		t.Errorf("%q %+v", chat.err, last)
	}
}

func TestAIChatGetsNoSecretsOfRequests(t *testing.T) {
	const secret = "ghp_abcdefghijklmnopqrstuvwxyz0123456789"
	w, hosted := agentHosted(t, "ann")
	pull := hosted.host.openPull("octo/app", "feature/words", "main", "Use "+secret, "password: hunter2\nIt is "+secret)
	hosted.host.talk[0]["body"] = "Try " + secret
	work := &aiWork{shell: w.s, chat: &aiChat{ID: "one", Repo: w.root}, ctx: t.Context()}
	done := make(chan aichat.Result, 1)
	arguments, _ := json.Marshal(map[string]string{"request": fmt.Sprint(pull["number"])})
	go func() {
		done <- work.use(aichat.Call{ID: "a", Name: "get_change_request", Arguments: arguments}, aiResultMost)
	}()
	var result aichat.Result
	w.until("the request is read", func() bool {
		select {
		case result = <-done:
			return true
		default:
			return false
		}
	})
	if result.Failed || !json.Valid([]byte(result.Text)) || strings.Contains(result.Text, "ghp_") || strings.Contains(result.Text, "hunter2") || strings.Count(result.Text, "[redacted]") < 4 {
		t.Errorf("%+v", result)
	}
	// A secret at the cut is seen whole.
	if text := tellThread(forge.Discussion{Body: strings.Repeat("x ", agentCommentText/2-5) + secret}).Text; strings.Contains(text, "ghp_") {
		t.Error(text[len(text)-40:])
	}
	if got := redactJSON(`{"a":"say \"hi\"","b":["token = \"x y\"\nnext",3]}`); got != `{"a":"say \"hi\"","b":["token = [redacted]\nnext",3]}` {
		t.Error(got)
	}
}

// A question with many results behind it was forgotten as a whole, so the model
// did not know what the next one was about.
func TestAIChatForgetsResultsBeforeQuestions(t *testing.T) {
	big := strings.Repeat("x", 1000)
	use := aiEntry{Model: "m", Message: aichat.Message{Assistant: true, Calls: []aichat.Call{{ID: "a", Name: "read_file", Arguments: json.RawMessage(`{}`)}}}}
	found := aiEntry{Message: aichat.Message{Results: []aichat.Result{{ID: "a", Text: big}}}}
	chat := &aiChat{Entries: []aiEntry{{Message: aichat.Message{Text: "first"}}, use, found, use, found, {Model: "m", Message: aichat.Message{Assistant: true, Text: "yes"}},
		{Message: aichat.Message{Text: "second"}}, use, found}}
	if !chat.fit("m", 2500) || chat.Since != 0 || chat.Blank != 5 {
		t.Fatalf("since %d blank %d", chat.Since, chat.Blank)
	}
	messages := chat.messages("m")
	if messages[0].Text != "first" || messages[2].Results[0].Text != aiLeftOut || messages[len(messages)-1].Results[0].Text != big {
		t.Errorf("%+v", messages)
	}
}

// Each result alone was short enough, but not all that one answer asked for, and
// the newest are never left out: the chat could not go on.
func TestAIChatSharesItsRoomAmongCallsAtOnce(t *testing.T) {
	const calls = 12
	talk := newAITalk(t, func(w io.Writer, n int, body string) {
		if n > 1 {
			aiSays(w, "Read.")
			return
		}
		var all []string
		for i := range calls {
			all = append(all, fmt.Sprintf(`{"index":%d,"id":"c%d","function":{"name":"read_file","arguments":"{\"file\":\"big.txt\"}"}}`, i, i))
		}
		fmt.Fprintf(w, `data: {"choices":[{"delta":{"tool_calls":[%s]},"finish_reason":"tool_calls"}]}`+"\n\n", strings.Join(all, ","))
	})
	w, _ := newAIChatWindow(t, talk)
	w.s.currentSettings().AIServices[0].Models[0].Context = 32768
	if err := os.WriteFile(filepath.Join(w.root, "big.txt"), []byte(strings.Repeat("some words in a line\n", 4000)), 0o600); err != nil {
		t.Fatal(err)
	}
	chat := w.put("Read it all")
	size := 0
	for _, result := range chat.Entries[2].Results {
		if size += len(result.Text); result.Failed || !strings.Contains(result.Text, "Cut here") {
			t.Errorf("%+v", result)
		}
	}
	if len(chat.Entries[2].Results) != calls || size > 32768 || size < 10_000 || chat.err != "" {
		t.Errorf("%d results of %d bytes, %q", len(chat.Entries[2].Results), size, chat.err)
	}
}

func TestAIChatToolsSayWhatTheyCannotDo(t *testing.T) {
	w := newAgentWindow(t)
	for name, text := range map[string]string{"line.json": "[" + strings.Repeat(`{"id":1},`, 20_000) + "{}]", "old.txt": "\xc4\xe3\xba\xc3\n"} {
		if err := os.WriteFile(filepath.Join(w.root, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	work := &aiWork{shell: w.s, chat: &aiChat{ID: "one", Repo: w.root}, ctx: t.Context()}
	use := func(name, arguments string) string {
		t.Helper()
		done := make(chan aichat.Result, 1)
		go func() {
			done <- work.use(aichat.Call{ID: "a", Name: name, Arguments: json.RawMessage(arguments)}, aiResultMost)
		}()
		var result aichat.Result
		w.until(name, func() bool {
			select {
			case result = <-done:
				return true
			default:
				return false
			}
		})
		if result.Failed {
			t.Errorf("%s %s: %s", name, arguments, result.Text)
		}
		return result.Text
	}
	if text := use("read_file", `{"file":"line.json"}`); len(text) > aiLineMost+200 || !strings.Contains(text, "This line has 180004 bytes") || strings.Contains(text, "Cut here") {
		t.Errorf("%d %s", len(text), text[len(text)-200:])
	}
	if text := use("read_file", `{"file":"old.txt"}`); !strings.Contains(text, "not in UTF-8") {
		t.Error(text)
	}
	if text := use("read_file", `{"file":"one.txt"}`); strings.Contains(text, "[") {
		t.Error(text)
	}
	if text := use("search_code", `{"text":"one|two"}`); !strings.Contains(text, "set regexp") {
		t.Error(text)
	}
	if text := use("search_code", `{"text":"one|two","regexp":true}`); !strings.Contains(text, "one.txt:1:one") {
		t.Error(text)
	}
	// The button of a chat from before is one still.
	for _, text := range []string{use("show_commit", `{"commit":"HEAD"}`), aiOfferedBefore} {
		if !aiIsOffer(aichat.Result{Text: text}) {
			t.Errorf("no button for %q", text)
		}
	}
}

func TestAgentAnswersTellWhatIsSo(t *testing.T) {
	w := newAgentWindow(t)
	if result := w.want(w.ask(w.bridge, "show_file", `{"file":"one.txt","line":99999}`), agentDone, ""); result["line"].(float64) > 3 {
		t.Errorf("it is at a line that is not there: %v", result)
	}
	if answer := w.ask(w.bridge, "resolve_annotation", `{"id":"nope","reply":"done"}`); answer.Result != nil || answer.Error == nil || answer.Error.Code != "target_not_found" {
		t.Errorf("%+v", answer)
	}
	for arguments, want := range map[string]string{`[1]`: "the arguments have to be an object, not array", `{"file":"one.txt","line":"6"}`: "line must not be given as string"} {
		if answer := w.ask(w.bridge, "show_file", arguments); answer.Error == nil || !strings.Contains(answer.Error.Message, want) {
			t.Errorf("%s: %+v", arguments, answer.Error)
		}
	}
}

// The model answered a later question from what it had read for an earlier one,
// though the files had changed since.
func TestAIChatIsToldThatWhatItReadMayBeOld(t *testing.T) {
	ask := func(text string) aiEntry { return aiEntry{Message: aichat.Message{Text: text}} }
	say := aiEntry{Model: "m", Message: aichat.Message{Assistant: true, Text: "45 days"}}
	use := aiEntry{Model: "m", Message: aichat.Message{Assistant: true, Calls: []aichat.Call{{ID: "a", Name: "read_diff", Arguments: json.RawMessage(`{}`)}}}}
	found := aiEntry{Message: aichat.Message{Results: []aichat.Result{{ID: "a", Text: "45"}}}}
	chat := &aiChat{Entries: []aiEntry{ask("hello"), say, ask("what is staged?"), use, found, say, ask("and now?")}}
	messages := chat.messages("m")
	for at, want := range map[int]bool{0: false, 2: false, 4: false, 6: true} {
		if got := strings.Contains(messages[at].Text, aiReadBefore); got != want {
			t.Errorf("message %d is told %v: %q", at, got, messages[at].Text)
		}
	}
	if !strings.HasSuffix(messages[6].Text, "and now?") || chat.Entries[6].Text != "and now?" {
		t.Errorf("the question is changed: %q", messages[6].Text)
	}
	// Also where what it read is no longer sent with the chat.
	chat.Since = 6
	if messages = chat.messages("m"); len(messages) != 1 || !strings.Contains(messages[0].Text, aiReadBefore) {
		t.Errorf("%+v", messages)
	}
}

// A server on this computer may send on what it gets.
func TestAIChatDoesNotPromiseThatALocalServerKeepsIt(t *testing.T) {
	talk := newAITalk(t, func(w io.Writer, n int, body string) { aiSays(w, "Yes.") })
	w, _ := newAIChatWindow(t, talk)
	w.frame()
	if !w.tt.HasText("on this computer. Whether it passes them on depends on how it is set up.") {
		t.Error("the chat does not say so")
	}
}

// A model that garbles a call is asked once more by itself: nothing of that answer
// ran, and what was read before is kept and not read again.
func TestAIChatAsksAgainAfterAGarbledCall(t *testing.T) {
	always := false
	talk := newAITalk(t, func(w io.Writer, n int, body string) {
		switch {
		case n == 1:
			aiUses(w, "a", "list_branches", `{}`)
		case n == 2 || always:
			aiUses(w, "b", "list_files", `{"folder": "sr`)
		default:
			aiSays(w, "Two branches.")
		}
	})
	w, _ := newAIChatWindow(t, talk)
	chat := w.put("Which branches are there?")
	if chat.err != "" || talk.asked() != 3 || len(chat.Entries) != 4 || chat.Entries[3].Text != "Two branches." || chat.partial != "" {
		t.Fatalf("%q, asked %d, %+v", chat.err, talk.asked(), chat.Entries)
	}
	if talk.body(2) != talk.body(3) || !strings.Contains(talk.body(3), "No remote is configured") {
		t.Errorf("it is asked something else: %s", talk.body(3))
	}
	// Once only: then the user decides.
	always = true
	w.put("And now?")
	if chat.err != tr(string(aichat.BadCall)) || talk.asked() != 5 || len(chat.Entries) != 5 {
		t.Fatalf("%q, asked %d, %d entries", chat.err, talk.asked(), len(chat.Entries))
	}
	always = false
	w.click("Try again")
	w.until("it is answered", func() bool { return !chat.busy() })
	if chat.err != "" || talk.asked() != 6 {
		t.Errorf("%q, asked %d", chat.err, talk.asked())
	}
}
