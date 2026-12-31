package agents

import (
	"bytes"
	_ "embed"
	"os"
	"path/filepath"
)

// Skill is a text an agent reads when a task calls for it.
type Skill struct {
	name string
	text []byte
}

//go:embed guide/SKILL.md
var guideSkill []byte

//go:embed guide/mcp/SKILL.md
var mcpSkill []byte

var (
	// Guide teaches agents the commands for the terminals, and MCPGuide when to
	// use the tools of the MCP server.
	Guide    = Skill{"lazygitgo", guideSkill}
	MCPGuide = Skill{"lazygitgo-mcp", mcpSkill}
)

// SkillPlace is somewhere a skill can be: for one agent, or for all of them,
// which has no ID.
type SkillPlace struct {
	Kind
	State ReporterState
	Files []string
	// Shares says that the agent reads the place for all too.
	Shares bool
}

// skillHomes are the agents with a folder of their own for skills. All but
// Claude Code read the shared one as well.
var skillHomes = []struct {
	kind Kind
	home func() string
}{
	{KindOf("claude"), below("CLAUDE_CONFIG_DIR", ".claude")},
	{KindOf("codex"), below("CODEX_HOME", ".codex")},
	{KindOf("opencode"), configFolder("opencode")},
	{KindOf("pi"), below("PI_CODING_AGENT_DIR", ".pi", "agent")},
	{KindOf("gemini"), below("", ".gemini")},
	{KindOf("copilot"), below("COPILOT_HOME", ".copilot")},
	{Kind{"cursor", "Cursor"}, below("CURSOR_CONFIG_DIR", ".cursor")},
}

func (s Skill) in(folder string) string { return filepath.Join(folder, "skills", s.name, "SKILL.md") }

// Places are for all agents, and then for each that is on this computer.
func (s Skill) Places() []SkillPlace {
	state, files := s.State()
	places := []SkillPlace{{State: state, Files: files}}
	for _, one := range skillHomes {
		home := one.home()
		if info, err := os.Stat(home); home == "" || err != nil || !info.IsDir() {
			continue
		}
		own := []string{s.in(home)}
		places = append(places, SkillPlace{Kind: one.kind, State: s.stateOf(own), Files: own, Shares: one.kind.ID != "claude"})
	}
	return places
}

// files are the places all agents look for skills in: one that they share, and
// Claude Code's own.
func (s Skill) files() []string {
	var files []string
	if home, err := os.UserHomeDir(); err == nil {
		files = append(files, s.in(filepath.Join(home, ".agents")))
	}
	if claude := expandTilde(homeFolder("CLAUDE_CONFIG_DIR", ".claude")); claude != "" {
		if info, err := os.Stat(claude); err == nil && info.IsDir() {
			files = append(files, s.in(claude))
		}
	}
	return files
}

// Text is the whole file.
func (s Skill) Text() []byte { return bytes.ReplaceAll(s.text, []byte("\r\n"), []byte("\n")) }

// State says whether agents have the skill, and where.
func (s Skill) State() (ReporterState, []string) {
	files := s.files()
	return s.stateOf(files), files
}

func (s Skill) stateOf(files []string) ReporterState {
	state := ReporterPresent
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			return ReporterAbsent
		}
		if !bytes.Equal(data, s.Text()) {
			state = ReporterOutdated
		}
	}
	return state
}

func (s Skill) Install() error   { return s.Put(s.files()) }
func (s Skill) Uninstall() error { return s.Take(s.files()) }

// Put writes the skill to files. One that somebody changed is kept beside it.
func (s Skill) Put(files []string) error {
	for _, file := range files {
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			return err
		}
		if old, err := os.ReadFile(file); err == nil && !bytes.Equal(old, s.Text()) {
			if err := replaceFile(file+".old", old); err != nil {
				return err
			}
		}
		if err := replaceFile(file, s.Text()); err != nil {
			return err
		}
	}
	return nil
}

// Take removes the skill from files, and its folder if nothing else is in it.
func (s Skill) Take(files []string) error {
	for _, file := range files {
		if err := os.Remove(file); err != nil && !os.IsNotExist(err) {
			return err
		}
		_ = os.Remove(filepath.Dir(file))
	}
	return nil
}
