package app

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/FleetingEcho/lazygitGo/internal/safego"
)

// What the model writes, shown as it comes, and the files it names.

// aiText shows an answer of the chat, also while it is written: entry is then the
// one it will be. Its pictures are links, and a link opens once the user has seen
// where it leads: the model may have written what a file told it to.
func (sh *shell) aiText(chat *aiChat, entry int) *markdown.ViewElement {
	options := &markdown.Options{
		Theme: &markdown.Theme{
			Code:           s.LightDark(s.Hex("#a3123f"), s.Hex("#ff8c82")),
			CodeBackground: s.Palette.Text.Alpha(0.09),
		},
		PreserveLineBreaks: true,
		CodeLink: func(code string) (string, bool) {
			_, _, ok := aiFileLine(code)
			return code, ok
		},
		OnLink: func(link string) bool { return sh.openAILink(chat, entry, link) },
	}
	if entry < len(chat.Entries) {
		return markdown.View(commitTextMarkdown(chat.Entries[entry].Text), options)
	}
	var raw, shown string
	return markdown.Stream(live(func() string {
		now := chat.partial
		if entry < len(chat.Entries) {
			now = chat.Entries[entry].Text
		}
		if now != raw {
			raw, shown = now, commitTextMarkdown(now)
		}
		return shown
	}), liveBool(func() bool { return entry < len(chat.Entries) }), options)
}

// openAILink follows a link of an answer: to a file of the repository at once, and
// elsewhere when the user agrees. It reports whether that was all to do.
func (sh *shell) openAILink(chat *aiChat, entry int, link string) bool {
	link = strings.TrimSpace(link)
	if strings.HasPrefix(link, "#") {
		return false // a heading of the answer
	}
	if file, line, ok := aiLinkedFile(link); ok {
		sh.openAIFile(chat, entry, file, line)
		return true
	}
	now := sh.activeApp()
	if now == nil || now.openExternalURL == nil || !ui.SafeToOpen(link) {
		return true
	}
	now.askConfirm(confirmRequest{title: "Open this link?", message: link, detail: tr("The model wrote it."), confirmLabel: "Open", run: func() { now.openExternalURL(link) }})
	redraw()
	return true
}

var (
	aiFilePlace = regexp.MustCompile(`^(.+?):(\d{1,7})(?:[-–]\d{1,7}|:\d{1,7})?$`)
	aiFileMark  = regexp.MustCompile(`^(.+?)#L(\d{1,7})(?:C\d+)?(?:-L?\d{1,7}(?:C\d+)?)?$`)
	aiFileEnd   = regexp.MustCompile(`\.([A-Za-z][A-Za-z0-9_+-]{0,14})$`)
	aiScheme    = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9+.-]+:`)
	// aiFilesBare are files without an ending.
	aiFilesBare = []string{"makefile", "dockerfile", "containerfile", "justfile", "gemfile", "rakefile", "procfile", "jenkinsfile", "vagrantfile", "license", "readme", "codeowners", "build", "workspace", "gnumakefile"}
	// aiHostEnds are what hosts end in, whose port looks like a line.
	aiHostEnds = []string{"com", "org", "net", "io", "dev", "app", "cn", "local", "lan", "internal", "localhost", "test", "example"}
)

// aiFileLine reads a file and its line, as in src/main.go:12 or main.go:12-20.
func aiFileLine(text string) (file string, line int, ok bool) {
	place := aiFilePlace.FindStringSubmatch(text)
	if place == nil || !aiNamesFile(place[1]) {
		return "", 0, false
	}
	line, _ = strconv.Atoi(place[2])
	return place[1], line, line > 0
}

// aiNamesFile says whether a text looks like a file, and not like a host, an image
// of a container or a time.
func aiNamesFile(text string) bool {
	if text != strings.TrimSpace(text) || strings.Contains(text, "://") || strings.ContainsAny(text, "\n\t\"*?<>|`") {
		return false
	}
	base := text[strings.LastIndexAny(text, `/\`)+1:]
	if slices.Contains(aiFilesBare, strings.ToLower(base)) {
		return true
	}
	end := aiFileEnd.FindStringSubmatch(base)
	return end != nil && (base != text || !slices.Contains(aiHostEnds, strings.ToLower(end[1])))
}

// aiLinkedFile reads the file that a link leads to, with its line or without.
func aiLinkedFile(link string) (file string, line int, ok bool) {
	if clean, err := url.PathUnescape(link); err == nil {
		link = clean
	}
	if file, line, ok = aiFileLine(link); ok {
		return file, line, true
	}
	if place := aiFileMark.FindStringSubmatch(link); place != nil {
		link = place[1]
		line, _ = strconv.Atoi(place[2])
	}
	if aiScheme.MatchString(link) && !filepath.IsAbs(link) || strings.HasPrefix(link, "//") || !aiNamesFile(link) {
		return "", 0, false
	}
	return link, line, true
}

// reposAt are the repositories that an answer is about: that of the chat, or those
// the model looked into for the question, or for the last one before.
func (c *aiChat) reposAt(entry int) (repos []string) {
	if c.Repo != "" {
		return []string{c.Repo}
	}
	for i := min(entry, len(c.Entries)-1); i >= 0; i-- {
		one := c.Entries[i]
		for _, call := range one.Calls {
			var args struct{ Repo string }
			if json.Unmarshal(call.Arguments, &args) == nil && strings.TrimSpace(args.Repo) != "" {
				if repo := cleanRepoPath(strings.TrimSpace(args.Repo)); !slices.Contains(repos, repo) {
					repos = append(repos, repo)
				}
			}
		}
		if !one.Assistant && one.Text != "" && len(repos) > 0 {
			break
		}
	}
	return repos
}

// Why a file that the model named does not open.
type (
	aiNoFile    struct{ file string }
	aiManyFiles struct {
		file  string
		found []string
	}
)

func (e aiNoFile) Error() string    { return e.file + " is no file of this repository, or Git ignores it" }
func (e aiManyFiles) Error() string { return "several files are called " + e.file }

const aiFileKey = "\x00file"

// openAIFile opens a file that an answer names, in its repository.
func (sh *shell) openAIFile(chat *aiChat, entry int, file string, line int) {
	if chat.opened == nil {
		chat.opened = map[string]string{}
	}
	action, known := agentActionByName("show_file")
	if !known || chat.opened[aiFileKey] == aiOpening {
		return
	}
	repos := chat.reposAt(entry)
	if filepath.IsAbs(file) && chat.Repo == "" {
		// The path itself says which one it is.
		if at := slices.IndexFunc(repos, func(repo string) bool { return aiInside(repo, file) }); at >= 0 {
			repos = repos[at : at+1]
		} else {
			repos = nil
			for _, t := range sh.allTabs() {
				if t.repository() && aiInside(t.path(), file) {
					repos = []string{t.path()}
				}
			}
		}
	}
	if len(repos) > 1 {
		sh.aiFileFailed(tr("This answer is about several repositories. Ask the AI to open the file for you."))
		return
	}
	repo := ""
	if len(repos) == 1 {
		repo = repos[0]
	}
	open := action.run
	action.run = func(c *agentCall) (any, error) {
		found, err := c.aiFile(repo, file)
		if err != nil {
			return nil, err
		}
		given := map[string]any{"repo": repo, "file": found}
		if line > 0 {
			given["line"] = line
		}
		if c.args, err = json.Marshal(given); err != nil {
			return nil, err
		}
		return open(c)
	}
	chat.opened[aiFileKey] = aiOpening
	safego.Go(func() {
		err := errors.New("lazygitGo could not finish this")
		defer func() {
			sh.postMain(func() {
				delete(chat.opened, aiFileKey)
				var none aiNoFile
				var many aiManyFiles
				switch {
				case err == nil || errors.Is(err, context.Canceled):
				case errors.As(err, &none):
					sh.aiFileFailed(trf("%s is not in this repository, or Git ignores it.", none.file))
				case errors.As(err, &many):
					sh.aiFileFailed(trf("Several files are called %s: %s", many.file, strings.Join(many.found, ", ")))
				default:
					sh.aiFileFailed(asAgentError(err).Message)
				}
				sh.invalidate()
			})
		}()
		defer safego.Recover()
		_, err = sh.aiCall(context.Background(), action, chat, json.RawMessage(`{}`), true)
	})
}

func aiInside(root, file string) bool {
	inside, err := filepath.Rel(root, file)
	return err == nil && filepath.IsLocal(inside)
}

func (sh *shell) aiFileFailed(why string) {
	if a := sh.activeApp(); a != nil {
		a.notify("error", "The file was not opened", why)
	}
}

// aiFile finds the file that the model means. It often writes the name alone, or
// the folder of the repository before it. In a repository that is closed the file
// is not looked for: it opens as it is written.
func (c *agentCall) aiFile(repo, file string) (string, error) {
	target, err := c.openTarget(repo)
	if err != nil {
		var failure *agentError
		if errors.As(err, &failure) && failure.Code == "repo_not_found" && repo != "" {
			return file, nil
		}
		return "", err
	}
	name, err := agentPath(target.path, file)
	if err != nil {
		return "", aiNoFile{shorten(file, 200)}
	}
	var session repository.Session
	if err := c.onMain(func() error { session = target.tab.app.session; return nil }); err != nil {
		return "", err
	}
	reader, ok := session.(repository.ChatReader)
	if !ok {
		return name, nil
	}
	if files, err := reader.ChatFiles(c.ctx, name); err == nil && slices.Contains(files, name) {
		return name, nil
	}
	files, err := reader.ChatFiles(c.ctx, "")
	if err != nil {
		return "", err
	}
	if inside, ok := strings.CutPrefix(name, repoName(target.path)+"/"); ok && slices.Contains(files, inside) {
		return inside, nil
	}
	found := slices.DeleteFunc(files, func(one string) bool { return !strings.HasSuffix(one, "/"+name) })
	switch len(found) {
	case 0:
		return "", aiNoFile{shorten(name, 200)}
	case 1:
		return found[0], nil
	}
	if len(found) > 4 {
		found = append(found[:4:4], "…")
	}
	return "", aiManyFiles{shorten(name, 200), found}
}

// aiFollow is how long after its end an answer still comes in on screen.
const aiFollow = 2 * time.Second

// aiNearEnd is how near its end a chat follows its answer again.
const aiNearEnd = 24
