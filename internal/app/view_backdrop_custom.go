package app

import (
	"cmp"
	"context"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The dialog that adds a background effect or changes one: a prompt to give to an
// assistant, a place for the code it answers with, and the effect running beside
// it. Nothing is kept until the code has shown that it works.

// effectEditorState is the dialog.
type effectEditorState struct {
	open bool
	// setting names the effect that is changed, "" for a new one.
	setting string
	// promptOpen is the prompt on show over the dialog.
	promptOpen         bool
	wish, name, source string
	// checked is the code the state below is of.
	checked  string
	checking bool
	fault    string
	program  *effectProgram
	// accepted is code that flashes and that the user chose to see.
	accepted string
	cancel   context.CancelFunc
	turn     int
}

// effectTyping is how long the code rests before it is tried.
const effectTyping = 400 * time.Millisecond

func (a *app) openEffectEditor(setting string) {
	a.closeEffectEditor()
	state := &a.effectEditor
	*state = effectEditorState{open: true, turn: state.turn + 1}
	if effect, ok := customEffectNow(setting); ok {
		state.setting, state.name, state.source = setting, effect.name, effect.source
		if effect.flash == flashAccepted {
			state.accepted = cleanEffectSource(effect.source)
		}
	}
}

func (a *app) closeEffectEditor() {
	state := &a.effectEditor
	if state.cancel != nil {
		state.cancel()
	}
	*state = effectEditorState{turn: state.turn + 1}
}

// checkEffectSource tries the code away from the window's goroutine. Only the
// answer for the code last typed counts.
func (a *app) checkEffectSource() {
	state := &a.effectEditor
	source := cleanEffectSource(state.source)
	if !state.open || source == state.checked {
		return
	}
	if state.cancel != nil {
		state.cancel()
		state.cancel = nil
	}
	state.turn++
	state.checked, state.fault, state.program, state.checking = source, "", nil, source != ""
	if source == "" {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	state.cancel = cancel
	turn, update := state.turn, a.update
	go func() {
		defer recoverBackgroundLog()
		defer cancel()
		program, err := buildEffect(ctx, source, "")
		update(func() {
			if state.turn != turn {
				return
			}
			state.checking, state.program = false, program
			if err != nil {
				state.fault = err.Error()
			}
		})
	}()
}

// effectFlashes is what to tell of the code in the dialog before it plays, "" once
// the user agrees or when it does not flash.
func (a *app) effectFlashes() string {
	state := &a.effectEditor
	if state.program == nil || state.accepted == state.checked || !state.program.flash.asks() {
		return ""
	}
	return state.program.flash.reason()
}

// effectReady reports that the code in the dialog works and can be kept.
func (a *app) effectReady() bool {
	state := &a.effectEditor
	return state.program != nil && state.program.fault == "" && a.effectFlashes() == "" && cleanEffectSource(state.source) == state.checked
}

func (a *app) saveEffectEditor() {
	state := &a.effectEditor
	if !a.effectReady() {
		return
	}
	name := strings.TrimSpace(state.name)
	if name == "" {
		name = tr("My effect")
	}
	setting, err := saveCustomEffect(strings.TrimPrefix(state.setting, customBackdropPrefix), name, state.checked, state.program)
	if err != nil {
		a.notify("error", "Could not save the background effect", err.Error())
		return
	}
	a.closeEffectEditor()
	a.settings.BackdropEffect = setting
	a.settingsChanged()
}

func (a *app) confirmDeleteEffect() {
	state := &a.effectEditor
	setting := state.setting
	a.askConfirm(confirmRequest{
		title: "Delete this background effect?", message: "Its code is deleted from this computer.",
		badges:       []confirmBadge{{label: tr("Name"), value: state.name}},
		confirmLabel: "Delete", destructive: true,
		run: func() {
			if err := deleteCustomEffect(setting); err != nil {
				a.notify("error", "Could not delete the background effect", err.Error())
				return
			}
			a.closeEffectEditor()
			if a.settings.BackdropEffect == setting {
				a.settings.BackdropEffect = ""
			}
			a.settingsChanged()
		},
	})
}

// copyEffectText puts a prompt on the clipboard.
func (a *app) copyEffectText(text string) {
	currentServices().WriteClipboard(text)
	a.notifyTranslated("success", "Prompt copied", "Paste it into any AI assistant")
}

func (a *app) effectEditorModal() {
	state := &a.effectEditor
	modalOverlay(func() bool { return state.open }, func() {
		title := "Add a background effect"
		if state.setting != "" {
			title = "Edit background effect"
		}
		window := ui.Current()
		back := modalBackdrop()
		modalEnter(back)
		a.registerTerminalModalShortcuts(back)
		back.OverlayShortcut(0, ui.KeyEscape, handler(a.closeEffectEditor))
		source := bindFunc(func() string { return state.source }, func(v string) { state.source = v })
		wait := 0
		ui.Watch(source.Get, func(_, _ string) {
			wait++
			turn := wait
			window.After(effectTyping, safeEvent0(func() {
				if turn == wait {
					a.checkEffectSource()
					redraw()
				}
			}))
		})
		window.After(0, safeEvent0(func() { a.checkEffectSource(); redraw() }))
		back.Children(func() {
			panel := ui.Column().Role(ui.RoleDialog).Label(tr(title))
			panel.Style(s.Width(940), s.Height(680), s.MaxWidth(s.Percent(94)), s.MaxHeight(s.Percent(92)), s.Padding(22), s.Gap(14),
				s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Overflow(s.Clip),
				s.Shadow(s.BoxShadow{Y: 24, Blur: 64, Color: s.RGBA(0, 0, 0, 0.3)}),
				themed(func(t *ui.Theme) s.Attr { return s.Radius(chromeRadius(t.Radius + 10)) }))
			panel.Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(10), s.NoShrink(true)).Children(func() {
					ui.Icon(sparkIcon).Style(s.FontSize(18), s.TextColor(s.Palette.Accent))
					ui.Column().Style(s.Gap(2), s.Grow(1), s.MinWidth(0)).Children(func() {
						ui.Text(tr(title)).Style(s.FontSize(17), s.FontWeight(s.Bold))
						ui.Text(tr("Have an AI assistant write one, and watch it here before you keep it")).Style(s.TextColor(s.Palette.TextMuted), smallText(1))
					})
					iconButton("Close", "Escape", closeIcon, nil, a.closeEffectEditor)
				})
				ui.Row().Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill), s.Gap(18), s.Align(s.Stretch)).Children(func() {
					ui.Column().Style(s.Width(0), s.Grow(3), s.MinWidth(0), s.MinHeight(0), s.Gap(8)).Children(func() { a.effectEditorSteps(source) })
					ui.Column().Style(s.Width(0), s.Grow(2), s.MinWidth(0), s.MinHeight(0), s.Gap(8)).Children(a.effectEditorResult)
				})
				ui.Divider()
				ui.Row().Style(s.Align(s.Center), s.Gap(8), s.NoShrink(true)).Children(func() {
					if state.setting != "" {
						iconTextButton("Delete", "Delete this background effect", trashIcon, false, a.confirmDeleteEffect)
					}
					ui.Spacer()
					dialogSecondaryButton(tr("Cancel")).OnClick(handler(a.closeEffectEditor))
					iconTextButtonState("Save and use", "Keep the effect and show it behind the window", commitIcon, true,
						func() bool { return !a.effectReady() }, a.saveEffectEditor)
				})
			})
		})
	})
}

// effectStep heads one part of the dialog.
func effectStep(number, title string, action func()) {
	ui.Row().Style(s.Align(s.Center), s.Gap(8), s.NoShrink(true), s.MinHeight(28)).Children(func() {
		if number != "" {
			ui.Text(number).Style(s.FontWeight(s.Bold), s.TextColor(s.Palette.Accent))
		}
		ui.Text(tr(title)).Style(s.FontWeight(s.Bold), s.Grow(1), s.MinWidth(0))
		if action != nil {
			action()
		}
	})
}

// effectCodeFont is the font of code in the dialog.
func (a *app) effectCodeFont() s.Attr {
	return restyled(func(*ui.Theme) s.Attr {
		return s.Font(cmp.Or(selectedBufferFont(a.settings.BufferFont, 0, 0).Family, "monospace"))
	})
}

// effectPromptModal shows the prompt over the dialog, to read and to copy.
func (a *app) effectPromptModal() {
	state := &a.effectEditor
	closePrompt := func() { state.promptOpen = false }
	modalOverlay(func() bool { return state.open && state.promptOpen }, func() {
		prompt := effectPrompt(state.wish)
		back := modalBackdrop()
		modalEnter(back)
		a.registerTerminalModalShortcuts(back)
		back.OverlayShortcut(0, ui.KeyEscape, handler(closePrompt))
		back.Children(func() {
			panel := ui.Column().Role(ui.RoleDialog).Label(tr("AI prompt"))
			panel.Style(s.Width(700), s.Height(560), s.MaxWidth(s.Percent(90)), s.MaxHeight(s.Percent(86)), s.Padding(20), s.Gap(12),
				s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Overflow(s.Clip),
				s.Shadow(s.BoxShadow{Y: 24, Blur: 64, Color: s.RGBA(0, 0, 0, 0.3)}),
				themed(func(t *ui.Theme) s.Attr { return s.Radius(chromeRadius(t.Radius + 10)) }))
			panel.Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(10), s.NoShrink(true)).Children(func() {
					ui.Column().Style(s.Gap(2), s.Grow(1), s.MinWidth(0)).Children(func() {
						ui.Text(tr("AI prompt")).Style(s.FontSize(16), s.FontWeight(s.Bold))
						ui.Text(tr("Paste it into any AI assistant")).Style(s.TextColor(s.Palette.TextMuted), smallText(1))
					})
					iconButton("Close", "Escape", closeIcon, nil, closePrompt)
				})
				ui.ScrollView().Label(tr("Prompt")).Focusable().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.BorderWidth(1),
					s.BorderColor(s.Palette.Border), cornerRadius(6), s.Background(s.Palette.Surface)).Children(func() {
					ui.Text(prompt).Selectable().Style(s.Width(s.Fill), s.Padding(10, 12), a.effectCodeFont(), smallText(1))
				})
				ui.Row().Style(s.Align(s.Center), s.Gap(8), s.NoShrink(true)).Children(func() {
					ui.Spacer()
					iconTextButton("Copy prompt", "Paste it into any AI assistant", copyIcon, true, func() { a.copyEffectText(prompt) })
				})
			})
		})
	})
}

func (a *app) effectEditorSteps(source *ui.Signal[string]) {
	state := &a.effectEditor
	effectStep("1", "Describe the effect and copy the prompt", func() {
		iconTextButton("View AI prompt", "Read and copy the prompt for an AI assistant", eyeIcon, false, func() { state.promptOpen = true })
	})
	wish := textInput(bindFunc(func() string { return state.wish }, func(v string) { state.wish = v })).
		Placeholder(tr("Fish swimming slowly under water"))
	recordedInput(wish.Element).Label(tr("The effect you want")).Style(s.Width(s.Fill), s.NoShrink(true))
	effectStep("2", "Paste the answer", func() {
		ui.Show(live(func() bool { return strings.TrimSpace(state.source) == "" }), func() {
			iconTextButton("Try an example", "Start from a small effect that works", sparkIcon, false, func() { state.source = effectExample })
		})
	})
	recordedInput(textArea(source).Element).Label(tr("Code of the effect")).Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(80), a.effectCodeFont(), smallText(1))
	effectStep("3", "Give it a name", nil)
	name := textInput(bindFunc(func() string { return state.name }, func(v string) { state.name = v })).Placeholder(tr("My effect"))
	recordedInput(name.Element).Label(tr("Name of the effect")).Style(s.Width(s.Fill), s.NoShrink(true))
}

// effectEditorResult is the effect running, or why it does not.
func (a *app) effectEditorResult() {
	state := &a.effectEditor
	effectStep("", "Preview", nil)
	began := time.Time{}
	ui.DynamicOn(live(func() *effectProgram {
		if a.effectFlashes() != "" {
			return nil
		}
		return state.program
	}), func(program *effectProgram) {
		began = time.Time{}
		ui.Box().Label(tr("Preview")).Style(s.Width(s.Fill), s.Height(260), s.NoShrink(true), s.BorderWidth(1), s.BorderColor(s.Palette.Border), cornerRadius(8),
			s.Background(s.Palette.Background)).Draw(safeDraw(func(p *ui.Painter, r ui.Rect) {
			if program == nil || program.fault != "" {
				return
			}
			if began.IsZero() {
				began = p.Now()
			}
			seconds := 0.0
			if !p.ReduceMotion() {
				seconds = p.Now().Sub(began).Seconds()
				p.AnimationFrameRate(backdropRate)
			}
			clipPaint(p, r, chromeRadius(8), func() { program.paint(p, r, seconds, 1, 1) })
			if fault := program.fault; fault != "" && a.update != nil {
				go a.update(func() {
					if state.program == program {
						state.fault = fault
					}
				})
			}
		}))
	})
	type result struct {
		checking, ready bool
		fault, flashes  string
	}
	ui.DynamicOn(live(func() result { return result{state.checking, a.effectReady(), state.fault, a.effectFlashes()} }), func(now result) {
		switch {
		case now.checking:
			ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Spinner().Label(tr("Checking the code…"))
				ui.Text(tr("Checking the code…")).Style(s.TextColor(s.Palette.TextMuted))
			})
		case now.fault != "":
			ui.Column().Style(s.Width(s.Fill), s.Gap(8), s.Padding(10), cornerRadius(6), s.Background(s.Palette.Danger.Alpha(0.1)),
				s.BorderWidth(1), s.BorderColor(s.Palette.Danger.Alpha(0.4))).Children(func() {
				ui.Text(tr("This effect cannot be loaded")).Style(s.FontWeight(s.Bold), s.TextColor(s.Palette.Danger))
				ui.Text(now.fault).Selectable().Style(s.Width(s.Fill))
				iconTextButton("Copy a prompt to fix it", "Send the error back to the assistant", copyIcon, false,
					func() { a.copyEffectText(effectFixPrompt(state.fault, state.checked)) })
			})
		case now.flashes != "":
			ui.Column().Style(s.Width(s.Fill), s.Gap(8), s.Padding(10), cornerRadius(6), s.Background(s.Palette.Warning.Alpha(0.12)),
				s.BorderWidth(1), s.BorderColor(s.Palette.Warning.Alpha(0.5))).Children(func() {
				ui.Text(tr("Flashing lights")).Style(s.FontWeight(s.Bold), s.TextColor(s.Palette.Warning))
				ui.Text(now.flashes).Style(s.Width(s.Fill))
				iconTextButton("Copy a prompt to fix it", "Ask the assistant for a calmer effect", copyIcon, false,
					func() { a.copyEffectText(effectCalmPrompt(state.checked)) })
				iconTextButton("Play it anyway", "Show the flashing effect in the preview", eyeIcon, false, func() { state.accepted = state.checked })
			})
		case now.ready:
			ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Icon(commitIcon).Style(s.FontSize(15), s.TextColor(s.Palette.Success))
				ui.Text(tr("It works")).Style(s.TextColor(s.Palette.Success))
			})
			if state.program.flash == flashFast {
				ui.Text(state.program.flash.reason()).Style(s.Width(s.Fill), s.TextColor(s.Palette.Warning), smallText(1))
			}
		default:
			ui.Text(tr("The effect runs here once its code is in")).Style(s.TextColor(s.Palette.TextMuted))
		}
	})
	ui.Text(tr("An effect only draws: it cannot read files or use the network. One that fails is left out, and the app goes on.")).
		Style(s.Width(s.Fill), s.TextColor(s.Palette.TextMuted), smallText(1))
}

// backdropEffects are the effects of the app itself, with "" for none.
var backdropEffects = [...][2]string{{"", "None"}, {"stars", "Stars"}, {"rain", "Rain"}, {"snow", "Snow"}, {"petals", "Cherry blossom"},
	{"leaves", "Falling leaves"}, {"bubbles", "Bubbles"}, {"fireflies", "Fireflies"}, {"lanterns", "Sky lanterns"}, {"aurora", "Aurora"},
	{"ink", "Ink landscape"}, {"circuit", "Power lines"}, {"fireworks", "Fireworks"}}

// backdropNames are their names.
func backdropNames() []string {
	names := make([]string, 0, len(backdropEffects))
	for _, effect := range backdropEffects {
		names = append(names, tr(effect[1]))
	}
	return names
}

// backdropSelect chooses the animated background, or none, and leads to the
// user's own effects.
func (a *app) backdropSelect() {
	ui.DynamicOn(live(func() string {
		_, names := customEffectNames()
		return strings.Join(names, "\n")
	}), func(string) {
		names := backdropNames()
		var effects []string
		for _, effect := range backdropEffects {
			effects = append(effects, effect[0])
		}
		custom, customNames := customEffectNames()
		effects, names = append(effects, custom...), append(names, customNames...)
		chosen := bindFunc(func() string {
			for i, effect := range effects {
				if effect == a.settings.BackdropEffect {
					return names[i]
				}
			}
			return names[0]
		}, func(name string) {
			for i := range names {
				if names[i] == name {
					a.settings.BackdropEffect = effects[i]
					a.settingsChanged()
					return
				}
			}
		})
		recordedInput(selectField(chosen, names)).Label(tr("Background effect")).Style(s.Grow(1))
	})
	ui.Show(live(func() bool { return strings.HasPrefix(a.settings.BackdropEffect, customBackdropPrefix) }), func() {
		iconButton("Edit background effect", "Edit background effect", editIcon, nil, func() { a.openEffectEditor(a.settings.BackdropEffect) })
	})
	iconButton("Add a background effect", "Add your own effect, written by an AI assistant", plusIcon, nil, func() { a.openEffectEditor("") })
}

// customEffectNote says under the choice why the user's effect does not show, or
// not as fast as it is set to.
func (a *app) customEffectNote() {
	type note struct{ title, text, again string }
	ui.DynamicOn(live(func() note {
		effect, _ := customEffectNow(a.settings.BackdropEffect)
		switch {
		case effect.halted:
			return note{tr("This effect cannot be loaded"), tr("The app closed unexpectedly while this effect was showing, so it is off"), tr("Try again")}
		case effect.fault != "" && effect.flash.asks():
			return note{tr("Flashing lights"), effect.flash.reason(), tr("Show it anyway")}
		case effect.fault != "":
			return note{tr("This effect cannot be loaded"), effect.fault, tr("Try again")}
		case effect.flash == flashFast && a.settings.BackdropTunes[a.settings.BackdropEffect].speed() > 1:
			return note{text: effect.flash.reason()}
		}
		return note{}
	}), func(now note) {
		if now.text == "" {
			return
		}
		tint := s.Palette.Danger
		if now.title != tr("This effect cannot be loaded") {
			tint = s.Palette.Warning
		}
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10), s.Padding(8, 10), cornerRadius(6), s.Background(tint.Alpha(0.1))).Children(func() {
			ui.Icon(conflictIcon).Style(s.FontSize(15), s.TextColor(tint), s.NoShrink(true))
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
				if now.title != "" {
					ui.Text(now.title).Style(s.FontWeight(s.Bold))
				}
				ui.Text(now.text).Style(s.TextColor(s.Palette.TextMuted), smallText(1))
			})
			if now.again != "" {
				dialogSecondaryButton(now.again).OnClick(handler(func() {
					retryCustomEffect(a.settings.BackdropEffect)
					a.settingsChanged()
				}))
			}
		})
	})
}
