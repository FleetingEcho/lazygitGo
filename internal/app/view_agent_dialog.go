package app

import (
	"bytes"
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/mdeditor"

	"github.com/FleetingEcho/lazygitGo/internal/agents"
)

// The MCP dialog: the switch, the agents that are connected, what the tools do,
// the skill, and what agents did lately. It has the frame of the command line's.

func agentSwitchDot(on func() bool, size float32) {
	ui.Box().Style(s.Width(size), s.Height(size), s.NoShrink(true), cornerRadius(size/2), restyled(func(*ui.Theme) s.Attr {
		if on() {
			return s.Background(s.Palette.Success)
		}
		return s.Background(s.Palette.TextMuted.Alpha(0.6))
	}))
}

// agentChip is the way to the dialog from the foot of the home page.
func (a *app) agentChip(quiet s.Attr) {
	on := live(func() bool { return a.settings.AgentControl })
	button := navButtonBase().Label(tr("MCP")).Tooltip(live(func() string {
		if on() {
			return tr("MCP is running: coding agents can use lazygitGo")
		}
		return tr("MCP is stopped: coding agents cannot use lazygitGo")
	}))
	button.Style(quiet, s.Padding(0, 7), s.Gap(6)).Children(func() {
		agentSwitchDot(on, 7)
		ui.Text(tr("MCP")).Style(s.FontSize(11), s.SingleLine(true))
	})
	button.OnClick(handler(a.openAgentDialog))
}

func (a *app) agentDialogModal() {
	d := &a.agentDialog
	modalOverlay(func() bool { return d.open }, func() {
		back := modalBackdrop()
		modalEnter(back)
		a.registerTerminalModalShortcuts(back)
		a.onOverlayShortcut(back, 0, ui.KeyEscape, shortcut("agents/close", "Escape", tr("Close a dialog or cancel the current step")), a.agentDialogBack)
		back.Children(func() {
			panel := ui.Column().Role(ui.RoleDialog).Label(tr("MCP")).Style(s.Width(920), s.Height(660),
				s.MaxWidth(s.Percent(94)), s.MaxHeight(s.Percent(92)), s.Background(s.Palette.Background),
				s.BorderWidth(1), s.BorderColor(s.Palette.Border), cockpitRadius(4))
			onPressOutside(panel, handler(a.closeAgentDialog))
			panel.Children(func() {
				a.agentDialogHead()
				ui.Divider()
				ui.Row().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
					a.agentDialogNavigation()
					ui.DynamicOn(live(func() string { return a.agentDialogKey() }), func(string) { a.agentDialogPage() })
				})
			})
		})
	})
}

// agentDialogBack leaves what is open inside the dialog first.
func (a *app) agentDialogBack() {
	d := &a.agentDialog
	switch {
	case d.guide != "":
		d.guide, d.failed = "", nil
	case d.group != 0:
		d.group = 0
	case d.preview:
		d.preview = false
	default:
		a.closeAgentDialog()
	}
}

// agentDialogKey changes with what the page shows but for what is live by itself.
func (a *app) agentDialogKey() string {
	d := &a.agentDialog
	key := fmt.Sprint(d.page, d.guide, d.group, d.preview, d.read, d.few, d.skill, d.failed, a.settings.AgentControl)
	switch d.page {
	case agentPageConnect:
		key += fmt.Sprint(d.list, d.busy, d.added, d.trouble)
	case agentPageUses:
		key += fmt.Sprint(a.agentUsesLately())
	}
	return key
}

func (a *app) agentUsesLately() []agentUse {
	if a.shell() == nil {
		return nil
	}
	return a.shell().agents.lately()
}

func (a *app) agentDialogHead() {
	on := live(func() bool { return a.settings.AgentControl })
	ui.Row().Style(s.Padding(18, 22), s.Gap(12), s.Align(s.Center), s.NoShrink(true)).Children(func() {
		ui.Icon(plugIcon).Style(s.FontSize(20), s.TextColor(s.Palette.Accent), s.NoShrink(true))
		ui.Column().Style(s.Gap(2), s.Grow(1), s.MinWidth(0)).Children(func() {
			ui.Text(tr("Let coding agents use lazygitGo")).Style(s.FontSize(19), s.FontWeight(s.Bold))
			agentMuted(tr("They open pages for you and read pull requests and CI. Commits and pushes stay yours."))
		})
		ui.Row().Style(s.Align(s.Center), s.Gap(9), s.Padding(6, 12), s.NoShrink(true), cornerRadius(999), restyled(func(t *ui.Theme) s.Attr {
			color := t.TextMuted
			if on() {
				color = t.Success
			}
			return s.Of(s.Background(color.Alpha(0.10)), s.BorderWidth(1), s.BorderColor(color.Alpha(0.35)))
		})).Children(func() {
			agentSwitchDot(on, 8)
			ui.Text(live(func() string {
				if on() {
					return tr("Running")
				}
				return tr("Stopped")
			})).Style(smallText(1), s.FontWeight(s.Bold), s.SingleLine(true))
			recordedInput(ui.Switch(bindFunc(on, a.setAgentControl), "")).Label(tr("Let coding agents use lazygitGo")).
				Tooltip(tr("Start or stop MCP. When it is stopped, every call of an agent is refused."))
		})
		iconButton("Close the MCP dialog", "Escape", closeIcon, nil, a.closeAgentDialog)
	})
}

func (a *app) agentDialogNavigation() {
	d := &a.agentDialog
	ui.Column().Style(s.Width(188), s.NoShrink(true), s.Height(s.Fill), s.Padding(14, 12), s.Gap(3), s.Background(s.Palette.Surface.Alpha(0.45))).Children(func() {
		for i, page := range []struct {
			icon  *ui.SVG
			title string
			count func() string
		}{
			{plugIcon, "Connect", func() string { return countOrNothing(d.connected) }},
			{layersIcon, "Tools", func() string { return strconv.Itoa(len(a.agentToolsOpen())) }},
			{sparkIcon, "Skill", func() string { return "" }},
			{historyIcon, "Recent calls", func() string { return countOrNothing(len(a.agentUsesLately())) }},
		} {
			chosen := live(func() bool { return d.page == i })
			button := navButtonBase().Label(tr(page.title)).Style(s.Width(s.Fill), s.Padding(8, 10), s.Gap(9), s.Align(s.Center),
				s.Justify(s.Start), s.NoShrink(true), cockpitRadius(0), restyled(func(*ui.Theme) s.Attr {
					if chosen() {
						return s.Of(s.Background(s.Palette.Accent.Alpha(0.18)), s.TextColor(s.Palette.Text))
					}
					return s.Of(s.Background(s.Transparent), s.TextColor(s.Palette.TextMuted), s.Hover(s.Background(s.Palette.SurfaceHover)))
				}))
			button.OnClick(handler(func() { d.page, d.guide, d.group, d.filter, d.preview, d.failed = i, "", 0, "", false, nil }))
			button.Children(func() {
				ui.Icon(page.icon).Style(s.FontSize(14), s.NoShrink(true))
				ui.Text(tr(page.title)).Style(s.Grow(1), s.MinWidth(0), s.MaxLines(1))
				ui.Text(live(page.count)).Style(smallText(1), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
			})
		}
	})
}

func countOrNothing(n int) string {
	if n == 0 {
		return ""
	}
	return strconv.Itoa(n)
}

func (a *app) agentDialogPage() {
	d := &a.agentDialog
	ui.ScrollView().Style(s.Grow(1), s.MinWidth(0), s.Height(s.Fill)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.NoShrink(true), s.Padding(18, 22), s.Gap(12)).Children(func() {
			switch {
			case d.page == agentPageTools:
				a.agentToolsPage()
			case d.page == agentPageSkill:
				a.agentSkillPage()
			case d.page == agentPageUses:
				a.agentUsesPage()
			case d.guide != "":
				a.agentGuidePage()
			default:
				a.agentConnectPage()
			}
		})
	})
}

func agentMuted(text string) ui.Element {
	return ui.Text(text).Style(smallText(1), s.TextColor(s.Palette.TextMuted))
}

func agentCardStyle() s.Attr {
	return s.Of(s.Padding(12, 14), s.Gap(8), s.BorderWidth(1), s.BorderColor(s.Palette.Border), cockpitRadius(2), s.Background(s.Palette.Surface.Alpha(0.35)))
}

// agentRows lays things out in rows of so many equal parts.
func agentRows[T any](list []T, across int, draw func(T)) {
	for row := range slices.Chunk(list, across) {
		ui.Row().Style(s.Gap(12), s.Width(s.Fill), s.NoShrink(true), s.Align(s.Stretch)).Children(func() {
			for i := range across {
				ui.Column().Style(s.Grow(1), s.Basis(0), s.MinWidth(0)).Children(func() {
					if i < len(row) {
						draw(row[i])
					}
				})
			}
		})
	}
}

// agentBackRow leads back from what was opened on a page.
func (a *app) agentBackRow(title string, more func()) {
	ui.Row().Style(s.Align(s.Center), s.Gap(10), s.NoShrink(true)).Children(func() {
		iconButton("Back", "Escape", backIcon, nil, a.agentDialogBack)
		if more != nil {
			more()
		}
		ui.Text(title).Style(s.FontWeight(s.Bold), s.Grow(1))
	})
}

func (a *app) agentConnectPage() {
	d := &a.agentDialog
	if !a.settings.AgentControl {
		ui.Row().Style(s.Align(s.Center), s.Gap(10), s.Padding(10, 14), cockpitRadius(2), tintedChip(s.Palette.Warning, 0.08, 0.3)).Children(func() {
			ui.Text(tr("MCP is stopped. You can add agents now, but their calls are refused until you start it.")).Style(smallText(1), s.Grow(1), s.MinWidth(0))
			navButton(tr("Start")).Label(tr("Start MCP")).OnClick(handler(func() { a.setAgentControl(true) }))
		})
	}
	ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
			ui.Text(tr("Agents on this computer")).Style(s.FontWeight(s.Bold))
			agentMuted(tr("Start an agent again after you add it."))
		})
		iconButton("Look for agents again", "Look for agents again, after you installed one or changed its settings", refreshIcon, func() bool { return d.reading }, a.refreshAgentDialog)
		navButton(tr("Choose their tools")).Tooltip(tr("What is ticked there counts for all agents")).OnClick(handler(func() { d.page = agentPageTools }))
	})
	if !d.read {
		ui.Row().Style(s.Align(s.Center), s.Justify(s.Center), s.Padding(24)).Children(func() { ui.Spinner() })
		return
	}
	var here []agents.MCPAgent
	for _, agent := range d.list {
		if agent.Here || agent.Command != nil {
			here = append(here, agent)
		}
	}
	if len(here) == 0 {
		agentMuted(tr("None of the agents lazygitGo knows was found. Choose yours below for the steps."))
	}
	for _, agent := range here {
		if trouble, ok := d.trouble[agent.ID]; ok {
			a.agentTroubleView(agent, trouble)
		}
	}
	agentRows(here, 2, a.agentCard)
	ui.Row().Style(s.Align(s.Center), s.Padding(8, 0, 0, 0)).Children(func() {
		ui.Text(tr("Other agents")).Style(s.FontWeight(s.Bold), s.Grow(1))
		agentMuted(tr("Choose one for the steps"))
	})
	others := slices.DeleteFunc(agentGuides(d.list, d.few, ""), func(guide agentSteps) bool {
		return slices.ContainsFunc(here, func(agent agents.MCPAgent) bool { return agent.ID == guide.kind.ID })
	})
	agentRows(others, 3, func(guide agentSteps) {
		button := navButtonBase().Label(guide.kind.Name).Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.Start), s.Gap(9), s.Padding(9, 12),
			s.BorderWidth(1), s.BorderColor(s.Palette.Border), cockpitRadius(1), s.Background(s.Transparent), s.Hover(s.Background(s.Palette.SurfaceHover)))
		button.OnClick(handler(func() { d.guide = guide.kind.ID }))
		button.Children(func() {
			agentIcon(guide.kind, 17)
			ui.Text(guide.kind.Name).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true))
			ui.Icon(chevronRightIcon).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
		})
	})
	ui.Row().Style(s.Align(s.Center), s.Gap(10), s.Padding(10, 14), cockpitRadius(1), s.Background(s.Palette.Surface.Alpha(0.6))).Children(func() {
		agentMuted(tr("Yours is not here? Most agents take this entry in their MCP settings.")).Style(s.Grow(1), s.MinWidth(0))
		navButton(tr("Copy as JSON")).OnClick(handler(func() {
			a.notifyCopied(currentServices(), "command", agents.MCPEntry("mcpServers", agentServerCommand(d.few)))
		}))
	})
}

// agentTroubleView says why a test failed, and has the button that mends it.
func (a *app) agentTroubleView(agent agents.MCPAgent, trouble agentTrouble) {
	ui.Column().Role(ui.RoleAlert).Style(s.Width(s.Fill), s.NoShrink(true), s.Gap(6), s.Padding(10, 14), cockpitRadius(2), tintedChip(s.Palette.Danger, 0.07, 0.3)).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
			ui.Text(agent.Name+": "+trouble.what).Style(s.FontWeight(s.Bold), s.Grow(1), s.MinWidth(0))
			if trouble.start {
				navButton(tr("Start")).Label(tr("Start MCP")).OnClick(handler(func() {
					delete(a.agentDialog.trouble, agent.ID)
					a.setAgentControl(true)
				}))
			}
			if trouble.repair {
				navButton(tr("Repair")).Label(tr("Repair") + ": " + agent.Name).OnClick(handler(func() { a.repairAgent(agent) }))
			}
			iconButton("Dismiss", "", closeIcon, nil, func() { delete(a.agentDialog.trouble, agent.ID) })
		})
		ui.Text(trouble.do).Style(smallText(1))
		if trouble.said != "" && trouble.said != trouble.what {
			ui.Text(trouble.said).Selectable().Style(smallText(1), s.Font(a.settings.BufferFont), s.TextColor(s.Palette.TextMuted), s.MaxLines(6))
		}
	})
}

func (a *app) agentCard(agent agents.MCPAgent) {
	d := &a.agentDialog
	standing := agentStanding(agent.Command)
	text, color, action := tr("Not added yet"), s.Palette.TextMuted, "Add"
	switch standing {
	case agentMoved:
		text, color, action = tr("Cannot find lazygitGo"), s.Palette.Warning, "Repair"
	case agentOtherCopy:
		text, color, action = tr("Starts another copy of lazygitGo"), s.Palette.Warning, "Use this one"
	case agentConnected:
		text, color, action = a.agentLastUse(agent), s.Palette.Success, ""
	}
	ui.Row().Role(ui.RoleGroup).Label(agent.Name).Style(agentCardStyle(), s.Width(s.Fill), s.Align(s.Center), s.Gap(12), s.MinHeight(66), s.Grow(1)).Children(func() {
		ui.Row().Style(s.Width(38), s.Height(38), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center), cornerRadius(9),
			s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(s.Palette.Border)).Children(func() { agentIcon(agent.Kind, 22) })
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
			ui.Text(agent.Name).Style(s.FontWeight(s.Bold), s.SingleLine(true))
			ui.Text(text).Style(smallText(1), s.TextColor(color), s.MaxLines(2)).Tooltip(strings.Join(append([]string{text}, agent.Command...), " "))
		})
		if d.busy[agent.ID] {
			ui.Spinner().Style(s.NoShrink(true))
			return
		}
		if action != "" {
			tooltip := trf("Changes the settings of %s", agent.Name) + "\n" + agent.File
			navButton(tr(action)).Label(tr(action) + ": " + agent.Name).Tooltip(tooltip).Style(s.NoShrink(true)).OnClick(handler(func() {
				if standing == agentMoved || standing == agentOtherCopy {
					a.repairAgent(agent)
				} else {
					a.connectAgent(agent, agentServerCommand(d.few))
				}
			}))
		}
		if standing == agentMissing {
			return
		}
		ui.Row().Style(s.Gap(4), s.NoShrink(true)).Children(func() {
			if standing == agentConnected {
				rowIconButton(tr("Test the connection")+": "+agent.Name, "Test the connection", checkCircleIcon, func() { a.tryAgent(agent) })
			}
			rowIconButton(tr("Remove")+": "+agent.Name, "Remove", trashIcon, func() { a.disconnectAgent(agent) })
		})
	})
}

// agentLastUse says that an agent is connected, and when it last called.
func (a *app) agentLastUse(agent agents.MCPAgent) string {
	text := tr("Connected")
	for _, use := range a.agentUsesLately() {
		if use.agent.ID == agent.ID {
			return text + " · " + relativeTime(use.at)
		}
	}
	if a.agentDialog.added[agent.ID] {
		return tr("Added. Start it again.")
	}
	return text
}

func (a *app) agentGuidePage() {
	d := &a.agentDialog
	failed := ""
	if d.failed != nil {
		failed = d.guide
	}
	guides := agentGuides(d.list, d.few, failed)
	at := slices.IndexFunc(guides, func(guide agentSteps) bool { return guide.kind.ID == d.guide })
	if at < 0 {
		return
	}
	guide := guides[at]
	a.agentBackRow(trf("Add lazygitGo to %s", guide.kind.Name), func() { agentIcon(guide.kind, 20) })
	if d.failed != nil {
		ui.Column().Role(ui.RoleAlert).Style(s.Width(s.Fill), s.NoShrink(true), s.Gap(4), s.Padding(10, 14), cockpitRadius(2), tintedChip(s.Palette.Danger, 0.07, 0.3)).Children(func() {
			ui.Text(tr("lazygitGo stopped. Please add it yourself with these steps.")).Style(s.FontWeight(s.Bold))
			ui.Text(agentFailureText(d.failed)).Style(smallText(1))
		})
	}
	for i, step := range guide.steps {
		ui.Row().Style(s.Gap(10), s.Align(s.Start), s.Width(s.Fill)).Children(func() {
			ui.Row().Style(s.Width(20), s.Height(20), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center), cornerRadius(10), s.Background(s.Palette.Accent.Alpha(0.16))).Children(func() {
				ui.Text(strconv.Itoa(i+1)).Style(smallText(2), s.FontWeight(s.Bold))
			})
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(8)).Children(func() {
				ui.Text(step)
				if i != 1 {
					return
				}
				language := "json"
				switch {
				case guide.shell:
					language = "sh"
				case guide.kind.ID == "codex":
					language = "toml"
				case guide.kind.ID == "dsh":
					language = "yaml"
				}
				readingDocument(mdeditor.NewDocument("```"+language+"\n"+guide.text+"\n```\n"), tr("What to add"), a.settings.BufferFont)
			})
		})
	}
}

func (a *app) agentToolsPage() {
	d := &a.agentDialog
	if d.group != 0 {
		group := agentToolGroups[d.group-1]
		a.agentBackRow(tr(group.title), func() { ui.Icon(group.icon).Style(s.FontSize(15), s.TextColor(s.Palette.Accent)) })
		agentMuted(tr(group.note))
		a.agentPartBox(group, tr("Agents may use these"))
		a.agentLeaveNote(group)
		a.agentSaying(group.say)
		agentToolList(agentToolsOf(group.group, ""))
		return
	}
	a.agentToolsHead()
	input := searchField(bind(&d.filter)).Placeholder(trf("Search %d tools", len(agentToolWords)))
	recordedField(input.Element).Label(tr("Search the tools")).Style(s.Width(s.Fill), s.NoShrink(true))
	ui.DynamicOn(live(func() string { return strings.TrimSpace(d.filter) }), func(filter string) {
		ui.Column().Style(s.Width(s.Fill), s.Gap(12), s.NoShrink(true)).Children(func() {
			if filter != "" {
				if names := agentToolsOf("", filter); len(names) > 0 {
					agentToolList(names)
				} else {
					agentMuted(trf("No tool matches %s", filter))
				}
				return
			}
			agentRows(agentToolGroups, 2, func(group agentToolGroup) {
				ui.Column().Style(agentCardStyle(), s.Width(s.Fill), s.Grow(1)).Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(9)).Children(func() {
						a.agentPartBox(group, "")
						open := navButtonBase().Label(tr(group.title)).Style(s.Grow(1), s.MinWidth(0), s.Padding(0), s.Align(s.Center), s.Gap(9), s.Background(s.Transparent))
						open.OnClick(handler(func() {
							d.group = 1 + slices.IndexFunc(agentToolGroups, func(one agentToolGroup) bool { return one.group == group.group })
						}))
						open.Children(func() {
							ui.Icon(group.icon).Style(s.FontSize(15), s.TextColor(s.Palette.Accent), s.NoShrink(true))
							ui.Text(tr(group.title)).Style(s.FontWeight(s.Bold), s.Grow(1), s.MinWidth(0), s.SingleLine(true))
							agentMuted(strconv.Itoa(len(agentToolsOf(group.group, ""))))
							ui.Icon(chevronRightIcon).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
						})
					})
					agentMuted(tr(group.note)).Style(s.Grow(1))
					a.agentLeaveNote(group)
					a.agentSaying(group.say)
				})
			})
		})
	})
}

// agentSaying is something to tell an agent, which a click copies.
func (a *app) agentSaying(say string) {
	text := tr(say)
	button := navButtonBase().Label(tr("Copy")+": "+text).Tooltip(tr("Copy, and tell your agent")).Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.Start), s.Gap(8), s.Padding(7, 10),
		cockpitRadius(0), s.Background(s.Palette.Surface), s.Hover(s.Background(s.Palette.SurfaceHover)))
	button.OnClick(handler(func() { a.notifyCopied(currentServices(), "command", text) }))
	button.Children(func() {
		ui.Text(trf("“%s”", text)).Style(smallText(1), s.Grow(1), s.MinWidth(0), s.MaxLines(1))
		ui.Icon(copyIcon).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
	})
}

func agentToolList(names []string) {
	ui.Column().Style(s.Width(s.Fill), s.NoShrink(true), s.BorderWidth(1), s.BorderColor(s.Palette.Border), cockpitRadius(2)).Children(func() {
		for i, name := range names {
			if i > 0 {
				ui.Divider()
			}
			ui.Column().Style(s.Width(s.Fill), s.Padding(9, 14), s.Gap(2)).Children(func() {
				ui.Text(tr(agentToolWords[name]))
				agentMuted(name)
			})
		}
	})
}

func (a *app) agentSkillPage() {
	d := &a.agentDialog
	if d.preview {
		a.agentBackRow(tr("lazygitGo skill"), nil)
		text := agents.MCPGuide.Text()
		if _, rest, ok := bytes.Cut(bytes.TrimPrefix(text, []byte("---\n")), []byte("\n---\n")); ok {
			text = rest
		}
		readingDocument(mdeditor.NewDocument(string(text)), tr("lazygitGo skill"), a.settings.BufferFont)
		return
	}
	ui.Row().Style(s.Align(s.Center), s.Gap(12)).Children(func() {
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
			ui.Text(tr("lazygitGo skill")).Style(s.FontWeight(s.Bold))
			agentMuted(tr("Teaches agents when to use which tool. They work without it, but think of the tools less often."))
		})
		iconButton("Download the skill", "Download SKILL.md, to put it where you like. Agents look for it in a folder named lazygitgo-mcp.", downloadIcon, nil, func() {
			a.downloadCodeMarkdown("SKILL.md", string(agents.MCPGuide.Text()))
		})
		navButton(tr("Preview")).Style(s.NoShrink(true)).OnClick(handler(func() { d.preview = true }))
	})
	if len(d.skill) > 0 {
		all := d.skill[0]
		a.agentSkillCard(all, false)
		if len(d.skill) > 1 {
			ui.Text(tr("Or for one agent only")).Style(s.FontWeight(s.Bold), s.Padding(8, 0, 0, 0))
			agentRows(d.skill[1:], 2, func(place agents.SkillPlace) { a.agentSkillCard(place, all.State != agents.ReporterAbsent) })
		}
	}
	ui.Text(tr("With it, an agent works like this")).Style(s.FontWeight(s.Bold), s.Padding(8, 0, 0, 0))
	for _, flow := range agentFlows {
		ui.Column().Style(agentCardStyle(), s.Width(s.Fill), s.NoShrink(true)).Children(func() {
			ui.Text(tr(flow.when)).Style(s.FontWeight(s.Bold))
			ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Wrap(true)).Children(func() {
				for i, step := range flow.steps {
					if i > 0 {
						ui.Icon(chevronRightIcon).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
					}
					ui.Text(tr(step)).Style(smallText(1), s.Padding(4, 10), cornerRadius(999), s.Background(s.Palette.Accent.Alpha(0.14)))
				}
			})
		})
	}
}

// agentSkillCard installs the skill for one agent, or for all of them. shared says
// that all have it already.
func (a *app) agentSkillCard(place agents.SkillPlace, shared bool) {
	name, about := place.Name, tr("Not installed")
	if place.ID == "" {
		name, about = tr("All agents"), tr("One install that Codex, OpenCode, Pi and others read, and Claude Code too")
	}
	covered := shared && (place.Shares || place.ID == "claude")
	switch {
	case covered:
		about = tr("Has it, as all agents do")
	case place.State == agents.ReporterPresent:
		about = tr("Installed")
	case place.State == agents.ReporterOutdated:
		about = tr("Another version is installed")
	}
	where := strings.Join(place.Files, "\n")
	set := func(on bool) func() { return handler(func() { a.setAgentSkill(place, on) }) }
	ui.Row().Role(ui.RoleGroup).Label(name).Style(agentCardStyle(), s.Width(s.Fill), s.NoShrink(true), s.Align(s.Center), s.Gap(12)).Tooltip(where).Children(func() {
		if place.ID == "" {
			ui.Icon(sparkIcon).Style(s.FontSize(20), s.TextColor(s.Palette.Accent), s.NoShrink(true))
		} else {
			agentIcon(place.Kind, 20)
		}
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
			ui.Text(name).Style(s.FontWeight(s.Bold), s.SingleLine(true))
			agentMuted(about)
		})
		label := func(action string) string { return tr(action) + ": " + name }
		// What all have is removed where all have it from.
		own := place.State != agents.ReporterAbsent && !(shared && place.ID == "claude")
		switch {
		case place.State == agents.ReporterOutdated && !covered:
			navButton(tr("Update")).Label(label("Update")).Tooltip(where + "\n" + tr("The version there is kept beside it as SKILL.md.old")).Style(s.NoShrink(true)).OnClick(set(true))
		case place.State == agents.ReporterAbsent && place.ID == "":
			navPrimaryButton(tr("Install")).Label(label("Install")).Tooltip(where).Style(s.NoShrink(true)).OnClick(set(true))
		case place.State == agents.ReporterAbsent && !covered:
			navButton(tr("Install")).Label(label("Install")).Tooltip(where).Style(s.NoShrink(true)).OnClick(set(true))
		}
		if own {
			rowIconButton(label("Remove"), "Remove", trashIcon, func() { a.setAgentSkill(place, false) }).Style(s.NoShrink(true))
		}
	})
}

// agentUseState is how a call ended, for the user.
func agentUseState(use agentUse) (string, s.Color) {
	switch use.status {
	case agentDone:
		return "Done", s.Palette.Success
	case agentRunning, agentOpened:
		return "Running", s.Palette.Accent
	case agentQueued, agentAsking:
		return "Waits for you", s.Palette.Warning
	case agentCanceled:
		return "Canceled", s.Palette.TextMuted
	case agentReplaced:
		return "Skipped", s.Palette.TextMuted
	case agentTimedOut:
		return "Timed out", s.Palette.TextMuted
	}
	if use.code == "repo_not_allowed" {
		return "Refused", s.Palette.Danger
	}
	return "Failed", s.Palette.Danger
}

func (a *app) agentUsesPage() {
	uses := a.agentUsesLately()
	ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
		ui.Text(tr("What agents did here")).Style(s.FontWeight(s.Bold), s.Grow(1))
		agentMuted(tr("Kept until you close lazygitGo"))
	})
	if len(uses) == 0 {
		ui.Column().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.Padding(60, 0)).Children(func() {
			ui.Icon(historyIcon).Style(s.FontSize(24), s.TextColor(s.Palette.TextMuted))
			agentMuted(tr("No agent has used lazygitGo since it was opened."))
		})
		return
	}
	ui.Column().Style(s.Width(s.Fill), s.NoShrink(true), s.BorderWidth(1), s.BorderColor(s.Palette.Border), cockpitRadius(2)).Children(func() {
		for i, use := range uses {
			if i > 0 {
				ui.Divider()
			}
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(12), s.Padding(10, 14)).Children(func() {
				name := cmp.Or(use.agent.Name, tr("A coding agent"))
				agentIcon(agents.Kind{ID: use.agent.ID, Name: name}, 20)
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
					ui.Text(cmp.Or(tr(agentToolWords[use.action]), use.action)).Style(s.MaxLines(1)).Tooltip(use.action)
					parts := slices.DeleteFunc([]string{use.at.Format("15:04"), name, use.repo, use.about}, func(part string) bool { return part == "" || part == "." })
					agentMuted(strings.Join(parts, " · ")).Style(s.MaxLines(1)).Tooltip(use.about)
				})
				state, color := agentUseState(use)
				cockpitChip(tr(state), color, nil)
			})
		}
	})
}
