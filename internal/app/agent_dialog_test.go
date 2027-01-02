package app

import (
	"context"
	"encoding/json"
	"errors"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/agents"
	"github.com/FleetingEcho/lazygitGo/internal/app/i18n"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// withAgentPrograms gives the test a home of its own and the programs named in
// it, which run does the work of. The user's own agents are never touched.
func withAgentPrograms(t *testing.T, programs []string, run func(path string, arguments []string) error) string {
	t.Helper()
	home := t.TempDir()
	for _, name := range []string{"CLAUDE_CONFIG_DIR", "CODEX_HOME", "OPENCODE_CONFIG_DIR", "PI_CODING_AGENT_DIR", "COPILOT_HOME", "CURSOR_CONFIG_DIR", "XDG_CONFIG_HOME", "DSH_HOME"} {
		t.Setenv(name, "")
	}
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	tools, try, motion := agentTools, tryAgentServer, modalMotionEnabled
	t.Cleanup(func() { agentTools, tryAgentServer, modalMotionEnabled = tools, try, motion })
	modalMotionEnabled = false
	agentTools = agents.MCPTools{
		Find: func(name string) (string, error) {
			if slices.Contains(programs, name) {
				return name, nil
			}
			return "", errors.New("not found")
		},
		Run: func(_ context.Context, path string, arguments ...string) error { return run(path, arguments) },
	}
	return home
}

func putAgentFile(t *testing.T, file, text string) {
	t.Helper()
	if err := errors.Join(os.MkdirAll(filepath.Dir(file), 0o755), os.WriteFile(file, []byte(text), 0o600)); err != nil {
		t.Fatal(err)
	}
}

// screenshot keeps what is on screen where AGENT_SHOTS says, to look at.
func (w *agentWindow) screenshot(name string) {
	folder := os.Getenv("AGENT_SHOTS")
	if folder == "" {
		return
	}
	for range 4 {
		w.frame()
	}
	w.shot(name)
}

// shot is a picture of this very moment, as of something on its way.
func (w *agentWindow) shot(name string) {
	folder := os.Getenv("AGENT_SHOTS")
	if folder == "" {
		return
	}
	f, err := os.Create(filepath.Join(folder, name+".png"))
	if err == nil {
		err = errors.Join(png.Encode(f, w.tt.Image()), f.Close())
	}
	if err != nil {
		w.t.Error(err)
	}
}

func (w *agentWindow) click(label string) {
	w.t.Helper()
	w.frame()
	if err := w.tt.Click(label); err != nil {
		w.t.Fatalf("%v; %q", err, w.tt.Texts())
	}
	w.frame()
}

func TestAgentDialogConnectsAndLeavesAFailureToTheUser(t *testing.T) {
	const kept = `{"theme":"dark","mcpServers":{"mine":{"command":"x"}}}`
	var home string
	broken := false
	home = withAgentPrograms(t, []string{"pi", "claude"}, func(_ string, arguments []string) error {
		file := filepath.Join(home, ".pi", "agent", "mcp.json")
		switch {
		case broken:
			putAgentFile(t, file, "{")
			return errors.New("it broke")
		case arguments[1] == "remove":
			putAgentFile(t, file, kept)
		default:
			putAgentFile(t, file, strings.Replace(kept, `"mine"`, `"lazygitgo":`+entryOf(arguments[slices.Index(arguments, "--")+1:])+`,"mine"`, 1))
		}
		return nil
	})
	file := filepath.Join(home, ".pi", "agent", "mcp.json")
	putAgentFile(t, file, kept)
	w := newAgentWindow(t)
	a := w.s.activeApp()
	tried := 0
	tryAgentServer = func(context.Context, []string) error { tried++; return nil }

	a.openAgentDialog()
	w.until("the agents are listed", func() bool { return a.agentDialog.read && w.tt.HasText("Pi") })
	if len(a.agentDialog.list) == 0 || w.tt.HasText("MCP is stopped. You can add agents now, but their calls are refused until you start it.") {
		t.Fatalf("%q", w.tt.Texts())
	}
	w.click("Add: Pi")
	w.until("it is added", func() bool { return w.tt.HasText("Added. Start it again.") })
	w.click("Test the connection: Pi")
	w.until("it was tried", func() bool { return tried == 1 && len(a.agentDialog.busy) == 0 })
	w.screenshot("connected")
	w.click("Remove: Pi")
	w.until("it is gone", func() bool { return a.agentDialog.list != nil && w.sees("Add: Pi") })

	// What the program breaks is put back, and the steps are shown.
	broken = true
	w.click("Add: Pi")
	w.until("the steps", func() bool { return w.tt.HasText("lazygitGo stopped. Please add it yourself with these steps.") })
	if now, _ := os.ReadFile(file); string(now) != kept {
		t.Errorf("the settings are now %s", now)
	}
	if !slices.ContainsFunc(w.tt.Texts(), func(text string) bool { return strings.Contains(text, "Your settings are as they were.") }) ||
		!w.tt.HasText("Open the file "+file+", or make it.") {
		t.Errorf("%q", w.tt.Texts())
	}
	w.screenshot("failed")
	a.agentDialogBack()
	if !a.agentDialog.open || a.agentDialog.failed != nil {
		t.Error("back did not lead to the list")
	}
	if copies, _ := os.ReadDir(filepath.Join(a.pathUserData, "agent-backups")); len(copies) == 0 {
		t.Error("no copy was kept")
	}
}

// entryOf is an agent's entry for a command.
func entryOf(command []string) string {
	words, _ := json.Marshal(map[string]any{"command": command[0], "args": command[1:]})
	return string(words)
}

func (w *agentWindow) sees(label string) bool {
	_, ok := w.tt.Find(label)
	return ok
}

func TestAgentDialogStopsAndStartsAndShowsCalls(t *testing.T) {
	withAgentPrograms(t, nil, nil)
	w := newAgentWindow(t)
	a := w.s.activeApp()
	w.want(w.ask(w.bridge, "show_graph", `{"branch":"main"}`), agentDone, "")
	w.want(w.ask(w.bridge, "ask_user", `{"question":"Go on?"}`), agentAsking, "")
	a.openAgentDialog()
	a.agentDialog.page = agentPageUses
	w.until("the calls", func() bool {
		return w.tt.HasText("Ask you a question") && w.tt.HasText("Waits for you") && w.tt.HasText("Open the commit graph")
	})
	w.screenshot("calls")

	a.setAgentControl(false)
	w.until("the question ends", func() bool { return w.tt.HasText("Canceled") && w.tt.HasText("Stopped") })
	if answer := w.ask(w.bridge, "list_tasks", `{}`); answer.Error == nil {
		t.Error("a call was answered while it is off")
	}
	a.agentDialog.page = agentPageConnect
	w.until("the way to start it", func() bool { return w.sees("Start MCP") })
	w.click("Start MCP")
	if !a.settings.AgentControl || w.ask(w.bridge, "list_tasks", `{}`).Error != nil {
		t.Error("it did not start")
	}
}

func TestAgentDialogInstallsTheSkillForAllOrOne(t *testing.T) {
	home := withAgentPrograms(t, nil, nil)
	for _, name := range []string{".claude", ".codex"} {
		if err := os.Mkdir(filepath.Join(home, name), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	there := func(folder string) bool {
		_, err := os.Stat(filepath.Join(home, folder, "skills", "lazygitgo-mcp", "SKILL.md"))
		return err == nil
	}
	w := newAgentWindow(t)
	a := w.s.activeApp()
	a.openAgentDialog()
	a.agentDialog.page = agentPageSkill
	w.until("the places", func() bool { return w.sees("Install: Codex") })
	w.click("Install: Codex")
	if !there(".codex") || there(".claude") || there(".agents") {
		t.Error("it did not go to Codex alone")
	}
	w.click("Remove: Codex")
	w.click("Install: All agents")
	if there(".codex") || !there(".claude") || !there(".agents") {
		t.Error("it did not go to all")
	}
	if w.sees("Install: Codex") {
		t.Error("it is offered to one that has it")
	}
	w.screenshot("skill")
	w.click("Remove: All agents")
	if there(".claude") || there(".agents") {
		t.Error("it is still there")
	}
}

// An agent installed while the dialog is open is found by its refresh button, which
// also forgets what was said of the others before.
func TestAgentDialogLooksForAgentsAgain(t *testing.T) {
	home := withAgentPrograms(t, nil, nil)
	w := newAgentWindow(t)
	a := w.s.activeApp()
	a.openAgentDialog()
	d := &a.agentDialog
	w.until("the agents", func() bool { return d.read && !d.reading })
	here := func(name string) bool {
		return slices.ContainsFunc(d.list, func(agent agents.MCPAgent) bool { return agent.Name == name && agent.Here })
	}
	if here("Cursor") {
		t.Fatal("Cursor is there before it is installed")
	}
	if err := os.Mkdir(filepath.Join(home, ".cursor"), 0o755); err != nil {
		t.Fatal(err)
	}
	d.added["pi"], d.trouble["codex"] = true, agentTrouble{}
	w.click("Look for agents again")
	w.until("the agent that was installed", func() bool { return here("Cursor") && !d.reading })
	if len(d.added) != 0 || len(d.trouble) != 0 || !a.agentDialog.open {
		t.Errorf("what was said before stays: %v %v", d.added, d.trouble)
	}
	w.frame()
	w.screenshot("connect-refresh")
}

func TestAgentDialogDownloadsTheSkill(t *testing.T) {
	withAgentPrograms(t, nil, nil)
	w := newAgentWindow(t)
	a := w.s.activeApp()
	a.openAgentDialog()
	a.agentDialog.page = agentPageSkill
	w.until("the button", func() bool { return w.sees("Download the skill") })
	w.screenshot("skill-download")
	dialog := &saveDialog{path: filepath.Join(t.TempDir(), "SKILL.md"), done: make(chan struct{})}
	stubSaveDialog(t, dialog)
	w.click("Download the skill")
	w.until("the file", func() bool { return w.tt.HasText("Saved Markdown") })
	if text, err := os.ReadFile(dialog.path); err != nil || string(text) != string(agents.MCPGuide.Text()) || dialog.opts.DefaultPath != "SKILL.md" {
		t.Errorf("%v, offered as %q: %.80q", err, dialog.opts.DefaultPath, text)
	}
	w.screenshot("skill-downloaded")
	// Canceled, nothing is written or said.
	w.click("Dismiss notification")
	w.until("the notification to go", func() bool { return !w.tt.HasText("Saved Markdown") })
	canceled := &saveDialog{done: make(chan struct{})}
	stubSaveDialog(t, canceled)
	w.click("Download the skill")
	<-canceled.done
	w.frame()
	if !a.agentDialog.open || w.tt.HasText("Could not save") {
		t.Error("canceling is taken for a failure")
	}
	// The notification was no press outside the dialog, as one beside it is.
	w.tt.ClickAt(ui.Point{X: 60, Y: 500})
	w.until("the dialog to close", func() bool { return !a.agentDialog.open })
}

func TestAgentToolsAreAllExplained(t *testing.T) {
	groups := map[string]bool{}
	for _, group := range agentToolGroups {
		groups[group.group] = true
	}
	for _, action := range agentActions() {
		if agentToolWords[action.name] == "" || !groups[agentPart(action)] {
			t.Errorf("%s is not explained", action.name)
		}
	}
	if len(agentToolWords) != len(agentActions()) {
		t.Errorf("%d explained of %d", len(agentToolWords), len(agentActions()))
	}
	texts := []string{}
	for _, group := range agentToolGroups {
		texts = append(texts, group.title, group.note, group.say)
	}
	for _, words := range agentToolWords {
		texts = append(texts, words)
	}
	for _, flow := range agentFlows {
		texts = append(append(texts, flow.when), flow.steps...)
	}
	for _, choice := range i18n.Choices[1:] {
		words := i18n.Catalog(choice.Code)
		for _, text := range texts {
			if words[text] == "" {
				t.Errorf("%s has no %q", choice.Code, text)
			}
		}
	}
	if got := agentToolsOf("", "ci failed"); !slices.Equal(got, []string{"get_check_log"}) {
		t.Errorf("found %q", got)
	}
}

func TestAgentStandingAndTheLineToPaste(t *testing.T) {
	withAgentPrograms(t, nil, nil)
	other := filepath.Join(t.TempDir(), "other")
	putAgentFile(t, other, "")
	for want, command := range map[int][]string{
		agentMissing:   nil,
		agentMoved:     {filepath.Join(t.TempDir(), "gone")},
		agentOtherCopy: {other},
		agentConnected: agentServerCommand(false),
	} {
		if got := agentStanding(command); got != want {
			t.Errorf("%q stands at %d, want %d", command, got, want)
		}
	}
	if os.PathSeparator == '/' {
		if got := shellLine([]string{"/a b/it's", "mcp", "$HOME"}); got != `'/a b/it'\''s' mcp '$HOME'` {
			t.Error(got)
		}
	}
}

func TestAgentChipOnTheHomePageOpensTheDialog(t *testing.T) {
	withAgentPrograms(t, nil, nil)
	sh, tt, updated := newShellTester(t, repository.Snapshot{Root: "/work/project"})
	w := &agentWindow{t: t, s: sh, tt: tt, updated: updated}
	a := sh.activeApp()
	if a.settings.AgentControl {
		t.Error("it runs before the user starts it")
	}
	w.until("the home page", func() bool { return w.sees("MCP") })
	w.screenshot("home-off")
	a.setAgentControl(true)
	w.screenshot("home-on")
	w.click("MCP")
	w.until("the dialog", func() bool { return a.agentDialog.open && a.agentDialog.read && w.tt.HasText("Running") })
}

// TestAgentDialogPages draws every page, for the pictures to be looked at.
func TestAgentDialogPages(t *testing.T) {
	home := withAgentPrograms(t, []string{"claude", "codex", "opencode", "pi"}, nil)
	for _, name := range []string{".claude", ".codex", ".pi/agent", ".config/opencode"} {
		_ = os.MkdirAll(filepath.Join(home, name), 0o755)
	}
	putAgentFile(t, filepath.Join(home, ".claude.json"), `{"mcpServers":{"lazygitgo":`+entryOf(agentServerCommand(false))+`}}`)
	putAgentFile(t, filepath.Join(home, ".codex", "config.toml"), "[mcp_servers.lazygitgo]\ncommand = \"/gone/lazygitgo\"\nargs = [\"mcp\", \"serve\"]\n")
	w := newAgentWindow(t)
	a := w.s.activeApp()
	if os.Getenv("AGENT_SHOTS") != "" {
		w.tt.Close()
		theme := themeChoices["Typewriter"].build()
		a.settings.Theme, w.s.settings.Theme = "Typewriter", "Typewriter"
		a.settings.Language, w.s.settings.Language = "zh-Hans", "zh-Hans"
		currentLanguage = "zh-Hans"
		t.Cleanup(func() { currentLanguage = defaultLanguage })
		w.tt = ui.NewTester(func() { ui.Current().SetTheme(theme); w.s.view() }, 1200, 800)
		t.Cleanup(w.tt.Close)
	}
	a.openAgentDialog()
	w.until("the agents", func() bool { return a.agentDialog.read })
	w.screenshot("zh-connect")
	for name, set := range map[string]func(d *agentDialog){
		"zh-guide":   func(d *agentDialog) { d.guide = "vscode" },
		"zh-tools":   func(d *agentDialog) { d.page = agentPageTools },
		"zh-group":   func(d *agentDialog) { d.page, d.group = agentPageTools, 2 },
		"zh-search":  func(d *agentDialog) { d.page, d.filter = agentPageTools, "CI" },
		"zh-skill":   func(d *agentDialog) { d.page = agentPageSkill },
		"zh-preview": func(d *agentDialog) { d.page, d.preview = agentPageSkill, true },
		"zh-calls":   func(d *agentDialog) { d.page = agentPageUses },
	} {
		list, skill := a.agentDialog.list, a.agentDialog.skill
		a.agentDialog = agentDialog{open: true, read: true, list: list, skill: skill, busy: map[string]bool{}, added: map[string]bool{}}
		set(&a.agentDialog)
		w.frame()
		w.screenshot(name)
	}
	for range 4 {
		if a.agentDialog.open {
			a.agentDialogBack()
		}
	}
	if a.agentDialog.open {
		t.Error("Escape does not lead out")
	}
}
