package app

import (
	"cmp"
	"math"
	"slices"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/agents"
	"github.com/FleetingEcho/lazygitGo/internal/aichat"
)

// aiSettings is the page of the AI chat.
func (a *app) aiSettings() {
	ui.Column().Style(s.Width(s.Fill), s.Gap(24)).Children(a.aiSettingsList)
}

// aiServiceModal is the dialog that adds or edits a service.
func (a *app) aiServiceModal() {
	draft := func(show func(*aiDraft)) func() {
		return func() {
			ui.DynamicOn(live(func() *aiDraft { return a.settingsUI.ai }), func(d *aiDraft) {
				if d != nil {
					ui.Column().Style(s.Width(s.Fill), s.Gap(14)).Children(func() { show(d) })
				}
			})
		}
	}
	a.settingsFormModal(func() bool { return a.settingsUI.ai != nil }, func() string {
		if d := a.settingsUI.ai; d != nil && d.saved.ID != "" {
			return trf("Edit AI service %s", d.saved.Name)
		}
		return "Add service"
	}, a.leaveAIService, draft(a.aiServiceForm), draft(a.aiServiceFoot))
}

func (a *app) aiSettingsList() {
	settingsSection(func() {
		settingsGroup(plugIcon, "AI chat and MCP", "Turn off what you do not use, and it is hidden everywhere. What you set up is kept.")
		settingsSwitch(aiSwitchLabel, aiSwitchHint, bindFunc(func() bool { return !a.settings.AIOff }, func(on bool) { a.setAIOff(!on) }))
		settingsSwitch(mcpSwitchLabel, mcpSwitchHint, bindFunc(func() bool { return !a.settings.MCPOff }, func(on bool) { a.setMCPOff(!on) }))
	})
	ui.Show(liveBool(func() bool { return !a.settings.AIOff }), func() {
		ui.Column().Style(s.Width(s.Fill), s.Gap(24)).Children(a.aiServiceSettings)
	})
}

const (
	aiSwitchLabel = "Use the AI chat"
	aiSwitchHint  = "When off, its buttons, commands and shortcut are gone, and answers being written stop. Your chats and services are kept."

	mcpSwitchLabel = "Use MCP"
	mcpSwitchHint  = "When off, its buttons and commands are gone, and every call of a coding agent over MCP is refused. Connected agents are kept, and those in your terminals work as before."
)

func (a *app) aiServiceSettings() {
	settingsSection(func() {
		settingsGroup(sparkIcon, "AI services", "The chat uses your own API key or a local model. Your code goes only to the service you choose.", func() {
			navPrimaryButton(tr("Add service")).OnClick(handler(func() { a.openAIService("") }))
		})
		a.aiServiceList()
	})
	settingsSection(a.aiChatSettings)
}

func (a *app) aiServiceList() {
	ui.Show(liveBool(func() bool { return len(a.settings.AIServices) == 0 }), func() {
		ui.Column().Style(s.Width(s.Fill), s.Gap(7), s.Padding(24), s.Align(s.Center), settingsCard(0.55, 5)).Children(func() {
			ui.Icon(sparkIcon).Style(s.FontSize(24), s.TextColor(s.Palette.Accent))
			ui.Text(tr("No AI service yet")).Style(s.FontWeight(s.Bold))
			settingsNote(tr("Add Anthropic, OpenAI, a server of your own, or Ollama on this computer."), 1).Style(s.TextAlign(s.Center))
		})
	})
	ui.Show(liveBool(func() bool { return len(a.settings.AIServices) > 0 }), func() {
		ui.Column().Style(s.Width(s.Fill), s.BorderWidth(1), s.BorderColor(s.Palette.Border), cornerRadius(6)).Children(func() {
			services := func() []aiService { trackUI(); return slices.Clone(a.settings.AIServices) }
			first := func(id string) func() bool {
				return func() bool { return len(a.settings.AIServices) > 0 && a.settings.AIServices[0].ID != id }
			}
			ui.For(services, aiServiceKey, func(service aiService) {
				ui.Column().Style(s.Width(s.Fill), s.NoShrink(true)).Children(func() {
					ui.Show(liveBool(first(service.ID)), func() { ui.Divider() })
					a.aiServiceRow(service)
				})
			})
		})
	})
}

// aiServiceKey remakes a service's row when what it shows changes.
func aiServiceKey(service aiService) string {
	_, chip, _ := service.standing()
	return strings.Join([]string{service.ID, service.Name, service.Address, strconv.Itoa(len(service.Models)), chip}, "\x00")
}

// standing says how the tested models of a service did.
func (service aiService) standing() (color s.Color, chip, tip string) {
	tested := func(what string) bool {
		return slices.ContainsFunc(service.Models, func(model aiModel) bool { return model.Tested == what })
	}
	switch {
	case tested(aiWithTools):
		return s.Palette.Success, "Works", "A test of this service went well."
	case tested(aiChatOnly):
		return s.Palette.Warning, "Chat only", "Its tested models cannot call tools, so they cannot look anything up in your repositories."
	}
	return s.Palette.TextMuted, "Not tested", "Choose Edit, then Test."
}

func (a *app) aiServiceRow(service aiService) {
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(12), s.Padding(10, 12)).Children(func() {
		agentIcon(agents.Kind{Name: service.Name}, 22)
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
			ui.Text(service.Name).Style(s.FontWeight(s.Bold), s.SingleLine(true))
			parts := []string{service.host(), trf("Models: %d", len(service.Models))}
			if aichat.Exposed(service.Address) {
				parts = append(parts, tr("Not encrypted"))
			}
			settingsNote(strings.Join(parts, " · "), 1).Style(s.SingleLine(true))
		})
		color, chip, tip := service.standing()
		cockpitChipTip(tr(chip), tr(tip), color, nil)
		navButton(tr("Edit")).Label(trf("Edit AI service %s", service.Name)).Style(s.Height(settingsControlHeight)).
			OnClick(handler(func() { a.openAIService(service.ID) }))
		rowIconButton(trf("Delete AI service %s", service.Name), tr("Delete"), trashIcon, func() { a.askDeleteAIService(service) })
	})
}

func (a *app) aiChatSettings() {
	settingsGroup(discussionIcon, "Chats", "")
	settingRow("Default model", "The model a new chat begins with. Each chat can use another.", func() {
		// The choices are made again when the services change.
		models := func() string {
			trackUI()
			key := ""
			for _, service := range a.settings.AIServices {
				key += service.ID + "\x00" + service.Name
				for _, model := range service.Models {
					key += "\x00" + model.ID + "\x00" + model.Name
				}
			}
			return key
		}
		ui.DynamicOn(models, func(string) {
			var refs, names []string
			for _, service := range a.settings.AIServices {
				for _, model := range service.Models {
					name := service.Name + " · " + model.title()
					if slices.Contains(names, name) {
						name = service.Name + " · " + model.ID + " (" + service.host() + ")"
					}
					refs, names = append(refs, aiModelRef(service.ID, model.ID)), append(names, name)
				}
			}
			if len(refs) == 0 {
				settingsNote(tr("Add a service first."), 1)
				return
			}
			chosen := bindFunc(func() string { return names[max(slices.Index(refs, a.settings.AIModel), 0)] }, func(name string) {
				if at := slices.Index(names, name); at >= 0 {
					a.settings.AIModel = refs[at]
					a.settingsChanged()
				}
			})
			recordedInput(selectField(chosen, names)).Label(tr("Default model")).Style(s.Width(320), s.MaxWidth(s.Percent(100)))
		})
	})
	number := func(label, hint string, now func(appSettings) int, value *int, least, most, step float64) {
		settingRow(label, hint, func() {
			ui.Text(live(func() string { return strconv.Itoa(now(a.settings)) })).Style(s.TextColor(s.Palette.TextMuted), s.Width(42))
			recordedInput(ui.Slider(bindFunc(func() float64 { return float64(now(a.settings)) }, func(v float64) {
				*value = int(math.Round(v))
				a.settingsChanged()
			}), least, most)).Step(step).Label(tr(label)).Style(s.Width(180))
		})
	}
	number("Chats at most", "At the limit you are asked to delete an old one. None is deleted by itself.", aiChatLimit, &a.settings.AIChats, leastAIChats, mostAIChats, 5)
	number("Answers at once", "How many chats can answer at the same time. The others wait.", aiAnswerLimit, &a.settings.AIAtOnce, leastAIAtOnce, mostAIAtOnce, 1)
}

func (a *app) aiServiceForm(d *aiDraft) {
	settingsSection(func() {
		settingRowInfo("Service", "Fills in the address and the API of a known service", func() { a.aiPresetSelect(d) })
		settingRowInfo("Service name", "", func() {
			recordedField(textInput(bind(&d.name)).Placeholder(tr("As it is shown in the chat")).Element).Label(tr("Service name")).Style(s.Grow(1))
		})
		settingRowInfo("API format", "Which API the server speaks. Most services and local programs offer the one of OpenAI.", func() {
			segmentedChoice("API format", []string{"Anthropic Messages", "OpenAI compatible"}, func() int { return max(slices.Index(aiFormats, d.format), 0) }, func(i int) {
				if d.format != aiFormats[i] {
					d.format = aiFormats[i]
					d.touched()
				}
			})
		})
		settingRowInfo("Base URL", "", func() {
			address := bindFunc(func() string { return d.address }, func(text string) { d.address = text; d.touched() })
			recordedField(textInput(address).Placeholder("https://llm.example.com").Element).Label(tr("Base URL")).Style(s.Grow(1))
		})
		// Nothing is wrong before anything is written.
		ui.Show(liveBool(func() bool { return strings.TrimSpace(d.address) != "" }), func() {
			ui.Column().Style(s.Padding(0, 0, 0, 170), s.Gap(4)).Children(func() {
				settingsNoteLive(func() string {
					address, err := aichat.Client{Format: d.format, Base: d.address}.ChatURL()
					if err != nil {
						return a.aiError(err)
					}
					return trf("Requests go to %s", address)
				})
				ui.Show(liveBool(func() bool { return aichat.Exposed(d.address) }), func() {
					aiRemark(warningIcon, s.Palette.Warning, func() string {
						return tr("The connection is not encrypted. Others on the way can read your key and code.")
					})
				})
			})
		})
		settingRowInfo("API key", "Kept in the system keychain and never shown again. Leave it empty for a local model that needs none.", func() { a.aiKeyField(d) })
	})
	a.aiModelsCard(d)
	a.aiTestCard(d)
}

func (a *app) aiServiceFoot(d *aiDraft) {
	ui.Show(liveBool(func() bool { return d.err != "" }), func() {
		aiRemark(errorIcon, s.Palette.Danger, func() string { return d.err })
	})
	ui.Row().Style(s.Width(s.Fill), s.Justify(s.End), s.Gap(8)).Children(func() {
		saving := liveBool(func() bool { return d.saving })
		navButton(tr("Cancel")).Label(tr("Cancel the AI service")).Disabled(saving).OnClick(handler(a.leaveAIService))
		navPrimaryButton(tr("Save")).Label(tr("Save the AI service")).Disabled(saving).OnClick(handler(func() { a.saveAIService(d) }))
	})
}

// settingsNoteLive is settingsNote of a text that changes.
func settingsNoteLive(text func() string) {
	ui.Text(live(text)).Style(s.TextColor(s.Palette.TextMuted), smallText(1))
}

// aiRunButton is a button whose words say whether its work runs.
func aiRunButton(label string, words func() string, busy func() bool, run func()) {
	ui.DynamicOn(live(words), func(text string) {
		navButton(tr(text)).Label(tr(label)).Disabled(liveBool(busy)).Style(s.Height(settingsControlHeight)).OnClick(handler(run))
	})
}

// aiRemark is a line with an icon in its color.
func aiRemark(icon *ui.SVG, color s.Color, text func() string) {
	ui.Row().Role(ui.RoleStatus).Style(s.Width(s.Fill), s.Align(s.Start), s.Gap(6)).Children(func() {
		ui.Icon(icon).Style(s.FontSize(13), s.Margin(2, 0, 0), s.NoShrink(true), s.TextColor(color))
		ui.Text(live(text)).Selectable().Style(smallText(1), s.TextColor(color), s.Shrink(1), s.MinWidth(0))
	})
}

func (a *app) aiPresetSelect(d *aiDraft) {
	custom := tr("Custom")
	names := []string{}
	for _, preset := range aiPresets {
		names = append(names, preset.name)
	}
	names = append(names, custom)
	chosen := bindFunc(func() string {
		if at := d.preset(); at >= 0 {
			return names[at]
		}
		return custom
	}, func(name string) {
		if at := slices.Index(names, name); at >= 0 && at < len(aiPresets) {
			d.usePreset(aiPresets[at])
			return
		}
		if d.preset() >= 0 {
			d.address = ""
			d.models = nil
			if slices.Contains(names, d.name) {
				d.name = ""
			}
			d.touched()
		}
	})
	recordedInput(selectField(chosen, names)).Label(tr("Service")).Style(s.Width(200))
}

// aiKeyField shows that there is a key, or takes one. A kept key is never read
// for the form.
func (a *app) aiKeyField(d *aiDraft) {
	const (
		typing = iota
		stored
		inMemory
	)
	state := func() int {
		trackUI()
		switch {
		case d.saved.ID == "" || d.replacing || d.dropKey || d.serverChanged():
			return typing
		case a.aiKeyInMemory(d.saved.ID):
			return inMemory
		case d.saved.Key:
			return stored
		}
		return typing
	}
	ui.DynamicOn(state, func(now int) {
		if now != typing {
			icon, color, text := checkCircleIcon, s.Palette.Success, tr("Kept in the system keychain")
			if now == inMemory {
				icon, color, text = warningIcon, s.Palette.Warning, tr("Kept until you quit: the system keychain is unavailable")
			}
			ui.Icon(icon).Style(s.FontSize(14), s.TextColor(color))
			ui.Text(text).Style(s.Grow(1), s.MinWidth(0))
			navButton(tr("Replace")).Label(tr("Replace the API key")).Style(s.Height(settingsControlHeight)).
				OnClick(handler(func() { d.replacing = true }))
			navButton(tr("Remove")).Label(tr("Remove the API key")).Style(s.Height(settingsControlHeight)).
				OnClick(handler(func() { d.dropKey = true; d.touched() }))
			return
		}
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(4)).Children(func() {
			key := bindFunc(func() string { return d.key }, func(text string) { d.key = text; d.touched() })
			input := textInput(key).Placeholder(tr("Paste it here")).Password(true)
			recordedField(input.Element).Label(tr("API key")).Style(s.Width(s.Fill))
			ui.Show(liveBool(func() bool {
				return d.key == "" && d.serverChanged() && (d.saved.Key || a.aiKeyInMemory(d.saved.ID))
			}), func() {
				settingsNote(tr("This is another server, which does not get the old key. Enter the key again."), 1)
			})
		})
	})
}

func (a *app) aiModelsCard(d *aiDraft) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(10), s.Padding(14), s.NoShrink(true), settingsCard(0.55, 4)).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Text(tr("Models")).Style(s.FontWeight(s.Bold))
			settingsNoteLive(func() string {
				if n := len(d.chosen()); n > 0 {
					return trf("%d chosen", n)
				}
				return tr("Tick those to offer in the chat")
			})
			ui.Spacer()
			aiRunButton("Get the list of models", func() string {
				if d.listing {
					return "Reading…"
				}
				return "Get the list"
			}, func() bool { return d.listing }, func() { a.listAIModels(d) })
			navButton(tr("Add by hand")).Label(tr("Add a model by hand")).Style(s.Height(settingsControlHeight)).
				OnClick(handler(func() { d.adding = !d.adding }))
		})
		ui.Show(liveBool(func() bool { return d.adding }), func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
				input := textInput(bind(&d.added)).Placeholder(tr("The model's name, as the service writes it"))
				input.OnSubmit(handler(d.addAIModel))
				input.Element.AutoFocus()
				recordedField(input.Element).Label(tr("Name of the model")).Style(s.Grow(1))
				navButton(tr("Add")).Label(tr("Add the model")).OnClick(handler(d.addAIModel))
			})
		})
		ui.Show(liveBool(func() bool { return d.listErr != "" }), func() {
			aiRemark(warningIcon, s.Palette.Warning, func() string { return d.listErr })
		})
		ui.Show(liveBool(func() bool { return len(d.models) > 10 }), func() {
			recordedField(searchField(bind(&d.filter)).Placeholder(tr("Find a model")).Element).Label(tr("Find a model")).Style(s.Width(s.Fill))
		})
		ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
			shown := func() []*aiDraftModel { trackUI(); models, _ := d.shown(); return models }
			ui.For(shown, func(model *aiDraftModel) string { return model.ID + "\x00" + model.Name }, func(model *aiDraftModel) { a.aiModelRow(d, model) })
		})
		ui.Show(liveBool(func() bool { _, more := d.shown(); return more > 0 }), func() {
			settingsNoteLive(func() string { _, more := d.shown(); return trf("%d more. Search to find them.", more) })
		})
	})
}

func (a *app) aiModelRow(d *aiDraft, model *aiDraftModel) {
	ui.Row().Style(s.Width(s.Fill), s.MinHeight(28), s.Align(s.Center), s.Gap(8), s.NoShrink(true)).Children(func() {
		on := bindFunc(func() bool { return model.on }, func(on bool) { model.on = on; d.err = "" })
		recordedInput(ui.Checkbox(on, "")).Label(model.ID)
		ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
			ui.Text(model.ID).Tooltip(cmp.Or(model.Name, model.ID)).Style(s.SingleLine(true))
		})
		ui.Show(liveBool(func() bool { return model.on && model.Tested == aiChatOnly }), func() {
			cockpitChip(tr("Chat only"), s.Palette.Warning, nil)
		})
		ui.Show(liveBool(func() bool {
			return model.on && d.saved.ID != "" && a.settings.AIModel == aiModelRef(d.saved.ID, model.ID)
		}), func() { cockpitChip(tr("Default"), s.Palette.Accent, nil) })
		ui.Show(liveBool(func() bool { return model.on }), func() {
			settingsNote(tr("Context"), 1)
			recordedField(textInput(bind(&model.room)).Placeholder("128K").Element).Label(trf("Context length of %s", model.ID)).
				Tooltip(tr("How many tokens the model can read, such as 128K. Empty when you do not know.")).Style(s.Width(84), s.Height(settingsControlHeight))
		})
	})
}

func (a *app) aiTestCard(d *aiDraft) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(9), s.Padding(14), s.NoShrink(true), settingsCard(0.55, 4)).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Text(tr("Test")).Style(s.FontWeight(s.Bold))
			settingsNote(tr("Uses a few tokens"), 1).Style(s.Grow(1), s.MinWidth(0))
			chosen := func() string {
				trackUI()
				ids := []string{}
				for _, model := range d.chosen() {
					ids = append(ids, model.ID)
				}
				return strings.Join(ids, "\n")
			}
			ui.DynamicOn(chosen, func(list string) {
				ids := strings.Split(list, "\n")
				if len(ids) < 2 {
					return
				}
				target := bindFunc(func() string {
					if model := d.target(); model != nil {
						return model.ID
					}
					return ""
				}, func(id string) {
					d.stopTrying()
					d.tried, d.report, d.tryErr = id, nil, ""
				})
				recordedInput(selectField(target, ids)).Label(tr("Model to test")).Style(s.Width(200), s.Height(settingsControlHeight))
			})
			aiRunButton("Test the AI service", func() string {
				switch {
				case d.trying:
					return "Testing…"
				case d.report != nil:
					return "Test again"
				}
				return "Test"
			}, func() bool { return d.trying }, func() { a.tryAIModel(d) })
		})
		ui.DynamicOn(live(func() *aichat.Report { return d.report }), func(report *aichat.Report) {
			if report == nil {
				return
			}
			ui.Row().Style(s.Gap(22), s.Wrap(true)).Children(func() {
				key := "Key accepted"
				if d.noKey {
					key = "No key needed"
				}
				aiCheck("Server reached", report.Reached)
				if d.noKey && report.Key == aichat.Bad {
					key = "Key accepted"
				}
				aiCheck(key, report.Key)
				aiCheck("Answers piece by piece", report.Streams)
				aiCheck("Can call tools", report.Tools)
			})
		})
		ui.Show(liveBool(func() bool { return d.tryErr != "" }), func() {
			aiRemark(warningIcon, s.Palette.Warning, func() string { return d.tryErr })
		})
	})
}

func aiCheck(text string, state aichat.State) {
	icon, color, said := checkCircleIcon, s.Palette.Success, "Yes"
	switch state {
	case aichat.Bad:
		icon, color, said = errorIcon, s.Palette.Danger, "No"
	case aichat.Unknown:
		icon, color, said = infoIcon, s.Palette.TextMuted, "Not known"
	}
	ui.Row().Label(tr(text)+": "+tr(said)).Style(s.Align(s.Center), s.Gap(8)).Children(func() {
		ui.Icon(icon).Style(s.FontSize(14), s.TextColor(color))
		ui.Text(tr(text)).Style(smallText(1))
	})
}
