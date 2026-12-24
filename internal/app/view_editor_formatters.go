package app

import (
	"fmt"
	"runtime"
	"slices"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// editorFormatterForm is the formatter rule being written in Settings.
type editorFormatterForm struct {
	open  bool
	index int // of the one edited, or -1 for a new one
	value editorFormatter
	// preset is the well-known formatter the form was filled with.
	preset string
	err    string
	// found is where the program of foundFor is, looked for once.
	found, foundFor string
}

func (a *app) openEditorFormatterForm(index int) {
	form := editorFormatterForm{open: true, index: index}
	if index >= 0 && index < len(a.settings.EditorFormatters) {
		form.value = a.settings.EditorFormatters[index]
	} else {
		form.index = -1
	}
	a.settingsUI.formatterForm = form
}

func (a *app) closeEditorFormatterForm() { a.settingsUI.formatterForm = editorFormatterForm{} }

func (a *app) saveEditorFormatter() {
	form := &a.settingsUI.formatterForm
	formatter := form.value.normalized()
	if err := formatter.check(); err != nil {
		form.err = err.Error()
		return
	}
	formatters := slices.Clone(a.settings.EditorFormatters)
	if form.index >= 0 && form.index < len(formatters) {
		formatters[form.index] = formatter
	} else {
		formatters = append(formatters, formatter)
	}
	a.settings.EditorFormatters = formatters
	a.closeEditorFormatterForm()
	a.settingsChanged()
}

func (a *app) deleteEditorFormatter(index int) {
	if index < 0 || index >= len(a.settings.EditorFormatters) {
		return
	}
	a.settings.EditorFormatters = slices.Delete(slices.Clone(a.settings.EditorFormatters), index, index+1)
	a.closeEditorFormatterForm()
	a.settingsChanged()
}

// raiseEditorFormatter puts a rule before the one above it, to be tried first.
func (a *app) raiseEditorFormatter(index int) {
	if index < 1 || index >= len(a.settings.EditorFormatters) {
		return
	}
	formatters := slices.Clone(a.settings.EditorFormatters)
	formatters[index-1], formatters[index] = formatters[index], formatters[index-1]
	a.settings.EditorFormatters = formatters
	a.closeEditorFormatterForm()
	a.settingsChanged()
}

func (a *app) editorFormatterSettings() {
	settingsChoiceCard("Formatters", "Choose what formats which files, such as Prettier or Ruff. The first rule that matches a file is used; without one, its language server formats it.", func() {
		ui.DynamicOn(live(func() string { return fmt.Sprint(a.settings.EditorFormatters) }), func(string) {
			for index, formatter := range a.settings.EditorFormatters {
				a.editorFormatterRow(index, formatter)
			}
		})
		ui.DynamicOn(live(func() bool { return a.settingsUI.formatterForm.open }), func(open bool) {
			if open {
				a.editorFormatterEditor()
				return
			}
			ui.Row().Children(func() {
				compactTextButton(navButton(tr("Add formatter"))).OnClick(handler(func() { a.openEditorFormatterForm(-1) }))
			})
		})
	})
}

func (a *app) editorFormatterRow(index int, formatter editorFormatter) {
	muted := s.TextColor(s.Palette.TextMuted)
	name, detail := formatterProgramName(formatter.Command), formatter.Command
	switch formatter.Use {
	case editorFormatterServer:
		name, detail = tr("Language server"), ""
	case editorFormatterOff:
		name, detail = tr("Do not format"), ""
	}
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10)).Children(func() {
		ui.Text(formatter.Files).Style(s.FontWeight(s.Bold), s.SingleLine(true), s.Ellipsis("…"), s.Width(170), s.NoShrink(true)).Tooltip(formatter.Files)
		ui.Text(name).Style(s.SingleLine(true), s.NoShrink(true))
		ui.Text(detail).Style(muted, smallText(1), s.SingleLine(true), s.Ellipsis("…"), s.Grow(1), s.MinWidth(0)).Tooltip(detail)
		switch formatter.OnSave {
		case editorFormatterOnSaveAlways:
			ui.Text(tr("On save")).Style(muted, smallText(1), s.NoShrink(true))
		case editorFormatterOnSaveNever:
			ui.Text(tr("Not on save")).Style(muted, smallText(1), s.NoShrink(true))
		}
		if index > 0 {
			flatIconButton(trf("Try the formatter of %s earlier", formatter.Files), "Move up", chevronUpIcon, 13, 4, nil, func() { a.raiseEditorFormatter(index) })
		}
		flatIconButton(trf("Edit the formatter of %s", formatter.Files), "Edit", editIcon, 13, 4, nil, func() { a.openEditorFormatterForm(index) })
		flatIconButton(trf("Delete the formatter of %s", formatter.Files), "Delete", trashIcon, 13, 4, nil, func() { a.deleteEditorFormatter(index) })
	})
}

func (a *app) editorFormatterEditor() {
	form := &a.settingsUI.formatterForm
	field := func(value *string, label, hint, placeholder string) ui.Element {
		var element ui.Element
		settingRow(label, hint, func() {
			input := textInput(bind(value))
			input.Placeholder(placeholder)
			element = recordedField(input.Element).Label(tr(label)).Style(s.Grow(1))
		})
		return element
	}
	segmented := func(label, hint string, value *string, options []string, labels ...string) {
		settingRow(label, hint, func() {
			chosen := bindFunc(func() int { return max(0, slices.Index(options, *value)) }, func(index int) { *value = options[index] })
			recordedInput(ui.Segmented(chosen, labels...).Element).Label(tr(label))
		})
	}
	ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
		settingRow("Start from", "Fills in the files and the command of a known formatter, to change as you like. It must be installed on this computer or in the project.", func() {
			names := make([]string, len(editorFormatterPresets))
			for i, preset := range editorFormatterPresets {
				names[i] = preset.name
			}
			input := ui.Combobox(bindFunc(func() string { return form.preset }, func(name string) {
				form.preset = name
				for _, preset := range editorFormatterPresets {
					if preset.name == name {
						form.value.Files, form.value.Command, form.value.Use = preset.rule.Files, preset.rule.Command, editorFormatterCommand
					}
				}
				redraw()
			}), names)
			input.Label(tr("Start from")).Placeholder(tr("Choose a formatter"))
			recordedInput(sunken(input.Element)).Style(s.Width(220))
		})
		field(&form.value.Files, "Files to format", "The extensions or names of the files", ".ts, .tsx, Dockerfile").AutoFocus()
		segmented("Format with", "", &form.value.Use, []string{editorFormatterCommand, editorFormatterServer, editorFormatterOff},
			tr("Command"), tr("Language server"), tr("Do not format"))
		ui.Show(live(func() bool { return form.value.Use == editorFormatterCommand }), func() {
			field(&form.value.Command, "Formatter command", "Reads the file from its standard input and writes it formatted to its standard output. {{file}} is the file's path.", "prettier --stdin-filepath {{file}}")
			ui.Show(liveBool(func() bool { return a.formatterProgramStatus() != "" }), func() {
				ui.Text(live(a.formatterProgramStatus)).Style(smallText(1), s.TextColor(s.Palette.TextMuted))
			})
			settingsSwitch("Prefer the project's own copy", "Runs the program from the project's node_modules, .venv, venv or vendor folder when it has it. Turn it off for projects you do not trust.",
				bindFunc(func() bool { return !form.value.GlobalOnly }, func(on bool) { form.value.GlobalOnly = !on }))
		})
		ui.Show(live(func() bool { return form.value.Use != editorFormatterOff }), func() {
			segmented("When saving", "As set follows Format on save, which is for every file", &form.value.OnSave,
				[]string{editorFormatterOnSaveDefault, editorFormatterOnSaveAlways, editorFormatterOnSaveNever},
				tr("As set"), tr("Always format"), tr("Never format"))
		})
		field(&form.value.Requires, "Only in projects with", "The rule is for projects that have one of these files, such as the formatter's configuration; empty for every project", ".prettierrc, .prettierrc.json, prettier.config.js")
		fieldProblem(func() string { return a.settingsUI.formatterForm.err })
		ui.Row().Style(s.Justify(s.End), s.Gap(8)).Children(func() {
			dialogSecondaryButton(tr("Cancel")).OnClick(handler(a.closeEditorFormatterForm))
			navPrimaryButton(tr("Save")).Label(tr("Save formatter")).OnClick(handler(a.saveEditorFormatter))
		})
	})
}

// formatterProgramStatus says which program the command being written would run
// here. Over SSH only the host knows.
func (a *app) formatterProgramStatus() string {
	form := &a.settingsUI.formatterForm
	arguments, err := parseCodeFormatterCommand(form.value.Command, "file")
	if err != nil || a.location.IsRemote() {
		return ""
	}
	key := fmt.Sprint(arguments[0], form.value.GlobalOnly, a.snapshot.Root)
	if form.foundFor != key {
		form.foundFor, form.found = key, ""
		if !form.value.GlobalOnly {
			at := a.workingFilePath("file")
			if document := a.activeCodeDocument(); document != nil {
				at = a.workingFilePath(document.path)
			}
			form.found, _ = projectFormatterProgram(arguments[0], at, a.snapshot.Root, runtime.GOOS == "windows")
		}
		if form.found == "" {
			form.found, _ = languageServerLookPath(arguments[0])
		}
	}
	if form.found == "" {
		return tr("No executable found")
	}
	return trf("Using %s", form.found)
}

// openEditorFormatterSettings opens Settings at the formatter rules.
func (a *app) openEditorFormatterSettings() {
	a.openSettingsSection(settingsPageCodeEditor)
	soughtSetting = "Formatters"
}
