package app

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/aichat"
)

func TestAIFilesAreToldFromOtherText(t *testing.T) {
	for text, want := range map[string]string{
		"main.go:12": "main.go 12", "src/app/main.go:12-20": "src/app/main.go 12", "a/b.ts:3:14": "a/b.ts 3", "Makefile:7": "Makefile 7",
		"/home/me/x/main.go:5": "/home/me/x/main.go 5", `C:\x\main.go:5`: `C:\x\main.go 5`, "app/[id]/page.tsx:8": "app/[id]/page.tsx 8", ".gitignore:2": ".gitignore 2", "文档/说明.md:4": "文档/说明.md 4",
		"main.go": "", "main.go:0": "", "localhost:8080": "", "example.com:443": "", "127.0.0.1:80": "", "nginx:1": "", "docker.io/library/nginx:18": "",
		"https://example.com/a.go:12": "", "12:30": "", "HEAD:12": "", "fmt.Println(x):3\n": "", "": "",
	} {
		got := ""
		if file, line, ok := aiFileLine(text); ok {
			got = fmt.Sprint(file, " ", line)
		}
		if got != want {
			t.Errorf("%q is %q, want %q", text, got, want)
		}
	}
	for link, want := range map[string]string{
		"main.go": "main.go 0", "src/main.go#L12": "src/main.go 12", "src/main.go#L12-L20": "src/main.go 12", "my%20file.go:3": "my file.go 3", "src/main.go:12": "src/main.go 12",
		"https://example.com/main.go": "", "https://example.com/main.go#L3": "", "//example.com/main.go": "", "mailto:a@example.com": "", "javascript:x.go": "", "file:///etc/hosts.go": "", "ssh://host/main.go:12": "", "example.com": "",
	} {
		got := ""
		if file, line, ok := aiLinkedFile(link); ok {
			got = fmt.Sprint(file, " ", line)
		}
		if got != want {
			t.Errorf("the link %q is %q, want %q", link, got, want)
		}
	}
}

func TestAIChatShowsItsAnswerAsItComes(t *testing.T) {
	hold := make(chan struct{})
	talk := newAITalk(t, func(w io.Writer, n int, body string) {
		if n > 1 {
			aiSays(w, "Again.")
			return
		}
		fmt.Fprint(w, `data: {"choices":[{"delta":{"content":"## Found\n\nIt has **two li"}}]}`+"\n\n")
		w.(http.Flusher).Flush()
		<-hold
		aiSays(w, "nes** in `one.txt:2`.\n\n![a picture](https://example.com/p.png)")
	})
	w, _ := newAIChatWindow(t, talk)
	chat := w.s.ai.current
	w.s.sendAIChat(chat, "What is in it?")
	// What is half written already shows as what it becomes.
	w.until("it writes", func() bool { return w.tt.HasText("It has two li") && !w.tt.HasText("**") && !w.tt.HasText("##") })
	if w.sees("Copy the answer") {
		t.Error("half an answer can be copied")
	}
	w.screenshot("chat-writing")
	during := chat.rows(nil)
	close(hold)
	w.until("it ends", func() bool { return !chat.busy() })
	if after := chat.rows(nil); !slices.Equal(during, after) {
		t.Errorf("the row is made anew: %v, %v", during, after)
	}
	w.until("all of it", func() bool { return w.tt.HasText("It has two lines in one.txt:2.") && w.sees("Copy the answer") })
	w.screenshot("chat-written")

	// Links of the model still ask, pictures are links.
	a := w.s.activeApp()
	var opened []string
	a.openExternalURL = func(link string) { opened = append(opened, link) }
	picture, ok := w.tt.Find("a picture")
	if !ok {
		t.Fatalf("%q", w.tt.Texts())
	}
	w.tt.ClickAt(ui.Point{X: picture.X + 15, Y: picture.Y + picture.H/2})
	w.frame()
	if a.confirm == nil || a.confirm.message != "https://example.com/p.png" || len(opened) != 0 {
		t.Fatalf("%+v opened %v", a.confirm, opened)
	}
	a.confirm.run()
	if len(opened) != 1 {
		t.Errorf("opened %v", opened)
	}
	a.confirm = nil
	for _, link := range []string{"javascript:alert(1)", "file:///etc/passwd", "ssh://host/x.go:1"} {
		if !w.s.openAILink(chat, 1, link) || a.confirm != nil || len(opened) != 1 {
			t.Errorf("%s: %+v, opened %v", link, a.confirm, opened)
		}
	}
}

// What the user reads or selects stays where it is while the answer goes on.
func TestAIChatLeavesTheReaderAlone(t *testing.T) {
	more := make(chan string, 64)
	end := sync.OnceFunc(func() { close(more) })
	talk := newAITalk(t, func(w io.Writer, n int, body string) {
		for text := range more {
			piece, _ := json.Marshal(text)
			fmt.Fprintf(w, `data: {"choices":[{"delta":{"content":%s}}]}`+"\n\n", piece)
			w.(http.Flusher).Flush()
		}
		aiSays(w, "The end.")
	})
	defer end() // or the server waits
	w, _ := newAIChatWindow(t, talk)
	chat := w.s.ai.current
	w.s.sendAIChat(chat, "Tell me all")
	part := func(n int) string {
		return fmt.Sprintf("## Part %d\n\nIt is **about** `one.txt:%d`.\n\n- first\n- second\n\n| File | Lines |\n|---|---|\n| `one.txt` | %d rows |\n\n> [!NOTE]\n> Note number %d.\n\n", n, n, n, n)
	}
	n := 0
	write := func() {
		n++
		time.Sleep(aiTell + 10*time.Millisecond) // sooner it is told with what follows
		more <- part(n)
		w.until("it came", func() bool { return strings.Contains(chat.partial, strings.TrimSpace(part(n))) })
	}
	inView := func(text string) bool {
		r, ok := w.tt.Find(text)
		box, _ := w.tt.Find("Your question")
		return ok && r.Y+r.H < box.Y
	}
	for range 8 {
		write()
	}
	w.until("it follows", func() bool { return inView("Note number 8.") })
	place := func() ui.Point {
		r, _ := w.tt.Find("Note number 8.")
		return ui.Point{X: r.X + 20, Y: r.Y - 60}
	}
	// A little at a time, as with a touchpad, and while it grows.
	at := place()
	for range 12 {
		write()
		w.tt.Wheel(at, 0, -12, true, 0)
		w.frame()
	}
	r, _ := w.tt.Find("Note number 8.")
	from, _ := w.tt.Find("8 rows") // in the table above it
	w.tt.Drag(ui.Point{X: from.X + 1, Y: from.Y + from.H/2}, ui.Point{X: r.X + r.W - 1, Y: r.Y + r.H/2})
	copied := func() string {
		w.tt.SetClipboard("")
		w.tt.Key(ui.Cmd, ui.KeyC)
		return w.tt.Clipboard()
	}
	chosen := copied()
	if !strings.HasPrefix(chosen, "8 rows") || !strings.HasSuffix(chosen, "Note number 8.") {
		t.Fatalf("selected %q", chosen)
	}
	first, _ := w.tt.Find("Note number 8.")
	for range 4 {
		write()
	}
	if got := copied(); got != chosen {
		t.Errorf("as it goes on %q is selected", got)
	}
	end()
	w.until("it ends", func() bool { return !chat.busy() && w.sees("Copy the answer") })
	if got := copied(); got != chosen {
		t.Errorf("at its end %q is selected", got)
	}
	if now, _ := w.tt.Find("Note number 8."); now.Y != first.Y {
		t.Errorf("it moved from %v to %v", first, now)
	}
}

func TestAIChatOpensTheFilesItNames(t *testing.T) {
	answer := "See `one.txt:2`."
	talk := newAITalk(t, func(w io.Writer, n int, body string) { aiSays(w, answer) })
	w, _ := newAIChatWindow(t, talk)
	a := w.s.activeApp()
	for _, name := range []string{"deep/down/only.go", "x/same.go", "y/same.go"} {
		if err := os.MkdirAll(filepath.Join(w.root, filepath.Dir(name)), 0o700); err != nil {
			t.Fatal(err)
		}
		w.write(name, "one\ntwo\nthree\n")
	}
	chat := w.put("Where?")
	w.until("it shows", func() bool { return w.tt.HasText("one.txt:2") })
	w.click("one.txt:2")
	at := func(file string, line int) func() bool {
		return func() bool {
			document, now := a.code.documents[file], a.currentCodeNavigationLocation()
			return a.workspaceTab == sectionCode && document != nil && !document.loading && now.path == file && now.line == line && chat.opened[aiFileKey] == ""
		}
	}
	w.until("the file is open", at("one.txt", 2))
	if a.confirm != nil {
		t.Error("it asked")
	}

	for _, one := range []struct {
		link, file string
		line       int
		says       string
	}{
		{"only.go:3", "deep/down/only.go", 3, ""},
		{repoName(w.root) + "/x/same.go:2", "x/same.go", 2, ""},
		{filepath.Join(w.root, "y/same.go") + ":3", "y/same.go", 3, ""},
		{"same.go:1", "", 0, "Several files are called same.go: x/same.go, y/same.go"},
		{"gone.go:1", "", 0, "gone.go is not in this repository, or Git ignores it."},
		{"../outside.go:1", "", 0, "../outside.go is not in this repository, or Git ignores it."},
	} {
		before := a.code.active
		if !w.s.openAILink(chat, 1, one.link) {
			t.Errorf("%s is left to the view", one.link)
		}
		if one.says == "" {
			w.until(one.link, at(one.file, one.line))
			continue
		}
		w.until(one.link+" is told of", func() bool { return chat.opened[aiFileKey] == "" && w.tt.HasText(one.says) })
		if a.code.active != before {
			t.Errorf("%s: at %s", one.link, a.code.active)
		}
	}
}

func TestAIChatKnowsWhichRepositoryAnAnswerIsAbout(t *testing.T) {
	call := func(repo string) aichat.Call {
		args, _ := json.Marshal(map[string]string{"repo": repo})
		return aichat.Call{ID: repo, Name: "read_file", Arguments: args}
	}
	asks := func(text string) aiEntry { return aiEntry{Message: aichat.Message{Text: text}} }
	looks := func(repos ...string) aiEntry {
		entry := aiEntry{Message: aichat.Message{Assistant: true}}
		for _, repo := range repos {
			entry.Calls = append(entry.Calls, call(repo))
		}
		return entry
	}
	says := aiEntry{Message: aichat.Message{Assistant: true, Text: "So."}}
	chat := &aiChat{Entries: []aiEntry{asks("a?"), looks("/r/a", "/r/a"), says, asks("and?"), says, asks("both?"), looks("/r/b"), looks("/r/a"), says}}
	for entry, want := range map[int][]string{0: nil, 2: {"/r/a"}, 4: {"/r/a"}, 8: {"/r/a", "/r/b"}, 9: {"/r/a", "/r/b"}} {
		if got := chat.reposAt(entry); !slices.Equal(got, want) {
			t.Errorf("entry %d is about %v, want %v", entry, got, want)
		}
	}
	chat.Repo = "/r/c"
	if got := chat.reposAt(8); !slices.Equal(got, []string{"/r/c"}) {
		t.Errorf("the chat's own is %v", got)
	}
}
