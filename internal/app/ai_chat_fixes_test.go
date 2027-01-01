package app

import (
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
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
