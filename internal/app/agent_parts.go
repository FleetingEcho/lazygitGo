package app

import (
	"context"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/mcpserver"
)

// The user ticks which parts of the tools agents have. A part is a group of
// tools, but for the selection, which the user allows by itself. What is not
// ticked an agent neither sees nor can call, and a change reaches the agents that
// are at work.

// agentPartSelection is the part with the one tool that has its name.
const agentPartSelection = "get_selection"

// agentParts are those the user chooses among. Tasks belong to them all.
var agentParts = append(slices.Clone(agentGroups), agentPartSelection)

func agentPart(action agentAction) string {
	if action.name == agentPartSelection {
		return agentPartSelection
	}
	return action.group
}

func agentPartTitle(part string) string {
	for _, group := range agentToolGroups {
		if group.group == part {
			return group.title
		}
	}
	return part
}

// agentPartOpen says whether an action is in one of the parts.
func agentPartOpen(parts []string, action agentAction) bool {
	part := agentPart(action)
	return part == agentGroupTasks || slices.Contains(parts, part)
}

// agentPartLeave is the leave that a part needs besides, nil for none. The AI
// chats go by those of the command log and the Workbench too.
func (s *appSettings) agentPartLeave(part string) *bool {
	switch part {
	case agentGroupLogs:
		return &s.AgentLogs
	case agentGroupWorkbench:
		return &s.AgentWorkbench
	case agentPartSelection:
		return &s.AgentSelection
	}
	return nil
}

// agentPartsChosen are the parts agents have. Before the user has chosen, they are
// those the connected agents were added with.
func (a *app) agentPartsChosen() []string {
	if a.settings.AgentTools != nil {
		return a.settings.AgentTools
	}
	for _, agent := range a.agentDialog.list {
		if agentStanding(agent.Command) == agentConnected && !fewAgentTools(agent.Command) {
			return agentParts
		}
	}
	return agentGroupsCommon
}

// agentPartTicked says whether agents can use a part: it is chosen, and they have
// the leave it needs.
func (a *app) agentPartTicked(part string) bool {
	leave := a.settings.agentPartLeave(part)
	return part == agentGroupTasks || slices.Contains(a.agentPartsChosen(), part) && (leave == nil || *leave)
}

// tickAgentPart opens a part to all agents, or closes it. What they have under way
// in one that closes ends.
func (a *app) tickAgentPart(part string, on bool) {
	chosen := slices.DeleteFunc(append([]string{}, a.agentPartsChosen()...), func(one string) bool { return one == part })
	if on {
		chosen = append(chosen, part)
	}
	a.settings.AgentTools = chosen
	if leave := a.settings.agentPartLeave(part); leave != nil && (on || part == agentPartSelection) {
		*leave = on
	}
	a.settingsChanged()
	a.stopAgentPart(part, on)
}

// setAgentPermission is a switch of Settings, which opens the part as well.
func (a *app) setAgentPermission(leave *bool, part string, on bool) {
	*leave = on
	if on && a.settings.AgentTools != nil && !slices.Contains(a.settings.AgentTools, part) {
		a.settings.AgentTools = append(slices.Clone(a.settings.AgentTools), part)
	}
	a.settingsChanged()
	a.stopAgentPart(part, on)
}

func (a *app) stopAgentPart(part string, on bool) {
	if sh := a.shell(); sh != nil && !on {
		sh.agents.stopThose(func(t *agentTask) bool {
			action, known := agentActionByName(t.action)
			return known && agentPart(action) == part
		})
	}
}

// agentToolsOpen are the tools agents have now.
func (a *app) agentToolsOpen() []agentAction {
	return slices.DeleteFunc(agentActions(), func(action agentAction) bool { return !a.agentPartTicked(agentPart(action)) })
}

// agentToolsRoom is about how many tokens the tools take in a model's context all
// the time, at four bytes each.
func agentToolsRoom(actions []agentAction) int {
	size := 0
	for _, action := range actions {
		text, _ := json.Marshal(mcpserver.Tool{Name: action.name, Description: action.help, InputSchema: action.input})
		size += len(text)
	}
	return int(math.Round(float64(size)/400)) * 100
}

// --- the server ---

// agentToolsKept is what the settings file says of the tools. The server of an
// agent is a program of its own, and reads it there.
type agentToolsKept struct {
	AIOff          bool     `json:"aiOff"`
	AgentTools     []string `json:"agentTools"`
	AgentLogs      bool     `json:"agentLogs"`
	AgentSelection bool     `json:"agentSelection"`
	AgentWorkbench bool     `json:"agentWorkbench"`
}

// offers says whether an agent has a tool. usual are the parts of one that the user
// has not chosen for.
func (kept agentToolsKept) offers(action agentAction, usual []string) bool {
	if kept.AIOff {
		return false
	}
	if kept.AgentTools == nil {
		return agentPartOpen(usual, action) || slices.Contains(usual, action.group)
	}
	settings := appSettings{AgentLogs: kept.AgentLogs, AgentSelection: kept.AgentSelection, AgentWorkbench: kept.AgentWorkbench}
	leave := settings.agentPartLeave(agentPart(action))
	return agentPartOpen(kept.AgentTools, action) && (leave == nil || *leave)
}

// agentToolsLook is how often a server looks whether the settings have changed.
var agentToolsLook = 2 * time.Second

// followAgentTools has a server offer what the user has ticked, now and later.
func followAgentTools(server *mcpserver.Server, data string, usual []string) {
	file := filepath.Join(data, settingsFile)
	read := func() (kept agentToolsKept, ok bool) {
		content, err := os.ReadFile(file)
		return kept, err == nil && json.Unmarshal(content, &kept) == nil
	}
	actions := map[string]agentAction{}
	for _, action := range agentActions() {
		actions[action.name] = action
	}
	server.Offered = func(tool string) bool {
		kept, _ := read()
		return kept.offers(actions[tool], usual)
	}
	offered := func(kept agentToolsKept) string {
		var names strings.Builder
		for _, tool := range server.Tools {
			if kept.offers(actions[tool.Name], usual) {
				names.WriteString(tool.Name + " ")
			}
		}
		return names.String()
	}
	stamp := func() (at time.Time, size int64) {
		if info, err := os.Stat(file); err == nil {
			return info.ModTime(), info.Size()
		}
		return at, 0
	}
	// Taken before the client asks for the tools, so that no change is missed.
	at, size := stamp()
	first, _ := read()
	now := offered(first)
	server.Watch = func(ctx context.Context, changed func()) {
		tick := time.NewTicker(agentToolsLook)
		defer tick.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
			}
			newAt, newSize := stamp()
			if newAt.Equal(at) && newSize == size {
				continue
			}
			kept, ok := read()
			if !ok {
				continue
			}
			at, size = newAt, newSize
			if next := offered(kept); next != now {
				now = next
				changed()
			}
		}
	}
}

// --- the dialog ---

// agentToolsHead says what ticking does, and what the ticked tools cost.
func (a *app) agentToolsHead() {
	ui.Column().Style(s.Width(s.Fill), s.Gap(3), s.NoShrink(true)).Children(func() {
		ui.Text(tr("Tick what agents may use")).Style(s.FontWeight(s.Bold))
		agentMuted(tr("What is not ticked they neither see nor can call. It counts at once; an agent that does not notice needs a restart."))
		ui.DynamicOn(live(func() string {
			open := a.agentToolsOpen()
			return trf("%d of %d tools, about %s tokens of the model's room", len(open), len(agentToolWords), aiCount(agentToolsRoom(open)))
		}), func(text string) { agentMuted(text) })
	})
}

// agentPartBox is the tick of a part, with a label on screen or only for who cannot
// see its card.
func (a *app) agentPartBox(group agentToolGroup, label string) {
	if group.group == agentGroupTasks {
		return // without it no agent learns what came of its calls
	}
	box := recordedInput(ui.Checkbox(bindFunc(func() bool { return a.agentPartTicked(group.group) }, func(on bool) { a.tickAgentPart(group.group, on) }), label)).
		Label(trf("Agents may use: %s", tr(group.title))).Style(s.NoShrink(true))
	switch group.group {
	case agentGroupLogs:
		box.Tooltip(tr("The Git commands lazygitGo ran and their output, without passwords and keys"))
	case agentGroupWorkbench:
		box.Tooltip(tr("Names, folders and branches of all repositories there, how many files are uncommitted, and the subjects and authors of commits, but no code. The model they use gets this."))
	case agentPartSelection:
		box.Tooltip(tr("The page, commit, file and lines you have chosen, with the code"))
	}
}
