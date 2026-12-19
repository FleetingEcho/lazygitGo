package app

import (
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	s "github.com/egoist/mygo/style"
)

// codeProblem is one diagnostic of an open file, placed by line and column.
type codeProblem struct {
	severity editor.Severity
	message  string
	source   string
	line     int // from 1
	column   int // from 1
}

// codeProblemFile is a file's problems, worst first by position.
type codeProblemFile struct {
	path     string
	problems []codeProblem
}

// codeProblemFiles lists the problems of every open file the language servers
// have reported on, files in path order.
func (a *app) codeProblemFiles() []codeProblemFile {
	var files []codeProblemFile
	for path, document := range a.code.documents {
		if document == nil || document.state == nil || document.state.Buffer == nil || len(document.languageDiagnostics) == 0 {
			continue
		}
		snapshot := document.state.Buffer.Snapshot()
		file := codeProblemFile{path: path}
		for _, diagnostics := range document.languageDiagnostics {
			for _, d := range diagnostics {
				pos := snapshot.Pos(min(max(d.Start, 0), snapshot.Len()))
				file.problems = append(file.problems, codeProblem{
					severity: d.Severity, message: d.Message, source: d.Source, line: pos.Line + 1, column: pos.Col + 1,
				})
			}
		}
		if len(file.problems) == 0 {
			continue
		}
		sort.SliceStable(file.problems, func(i, j int) bool {
			if file.problems[i].severity != file.problems[j].severity {
				return file.problems[i].severity < file.problems[j].severity
			}
			return file.problems[i].line < file.problems[j].line
		})
		files = append(files, file)
	}
	sort.Slice(files, func(i, j int) bool { return files[i].path < files[j].path })
	return files
}

// filterCodeProblems keeps the problems that match text (in the message, the
// source or the file's path), whose severity is not hidden, and, when only is
// set, that are in that file. Files left with none are dropped.
func filterCodeProblems(files []codeProblemFile, query string, hidden map[editor.Severity]bool, only string) []codeProblemFile {
	query = strings.ToLower(strings.TrimSpace(query))
	var out []codeProblemFile
	for _, file := range files {
		if only != "" && file.path != only {
			continue
		}
		kept := codeProblemFile{path: file.path}
		for _, problem := range file.problems {
			if hidden[problem.severity] {
				continue
			}
			if query != "" && !strings.Contains(strings.ToLower(problem.message+"\n"+problem.source+"\n"+file.path), query) {
				continue
			}
			kept.problems = append(kept.problems, problem)
		}
		if len(kept.problems) > 0 {
			out = append(out, kept)
		}
	}
	return out
}

// problemLevelHidden is the severities a level of the list's menu leaves out:
// 0 is all of them, then errors, warnings, information and hints alone.
func problemLevelHidden(level int) map[editor.Severity]bool {
	if level <= 0 {
		return nil
	}
	only := [][]editor.Severity{nil, {editor.SeverityError}, {editor.SeverityWarning}, {editor.SeverityInfo}, {editor.SeverityHint}}
	if level >= len(only) {
		return nil
	}
	hidden := map[editor.Severity]bool{}
	for _, severity := range []editor.Severity{editor.SeverityError, editor.SeverityWarning, editor.SeverityInfo, editor.SeverityHint} {
		hidden[severity] = !slices.Contains(only[level], severity)
	}
	return hidden
}

// shownCodeProblems are the files the list shows now, filters applied.
func (a *app) shownCodeProblems() []codeProblemFile {
	only := ""
	if a.code.problemsCurrentOnly {
		only = a.code.active
	}
	return filterCodeProblems(a.codeProblemFiles(), a.code.problemsQuery, problemLevelHidden(a.code.problemsLevel), only)
}

// codeProblemTotals counts the problems of the open files by kind: errors,
// warnings, and everything else (information and hints).
func codeProblemTotals(files []codeProblemFile) (errors, warnings, other int) {
	for _, file := range files {
		for _, problem := range file.problems {
			switch problem.severity {
			case editor.SeverityError:
				errors++
			case editor.SeverityWarning:
				warnings++
			default:
				other++
			}
		}
	}
	return errors, warnings, other
}

func codeProblemIcon(severity editor.Severity) (*ui.SVG, s.Color) {
	switch severity {
	case editor.SeverityError:
		return errorIcon, s.Palette.Danger
	case editor.SeverityWarning:
		return warningIcon, s.Palette.Warning
	case editor.SeverityHint:
		return hintIcon, s.Palette.TextMuted
	}
	return infoIcon, s.Palette.Accent
}

// codeProblemsShown says whether the status bar has the problems summary: the
// Editor is showing and Error Lens is on.
func (a *app) codeProblemsShown() bool {
	return a.workspaceTab == sectionCode && a.settings.EditorErrorLens && a.settings.EditorErrorLensStatusBar && len(a.code.documents) > 0
}

// codeProblemsButton is the status bar's summary of the open files' problems,
// as VS Code has it: error, warning and information counts. Pressed, it lists
// them all, and a row opens its place.
func (a *app) codeProblemsButton() {
	totals := func() (int, int, int) { return codeProblemTotals(a.codeProblemFiles()) }
	button := compactTextButton(navButtonBase())
	button.Label(tr("Problems")).Tooltip(tr("Show problems in the open files"))
	button.Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
			count := func(icon *ui.SVG, color s.Color, pick func(e, w, o int) int) {
				ui.Row().Style(s.Align(s.Center), s.Gap(3)).Children(func() {
					ui.Icon(icon).Style(s.FontSize(13), s.TextColor(color))
					ui.Text(live(func() string {
						e, w, o := totals()
						return strconv.Itoa(pick(e, w, o))
					})).Style(smallText(1))
				})
			}
			count(errorIcon, s.Palette.Danger, func(e, _, _ int) int { return e })
			count(warningIcon, s.Palette.Warning, func(_, w, _ int) int { return w })
			count(infoIcon, s.Palette.Accent, func(_, _, o int) int { return o })
		})
	})
	open := bindFunc(func() bool { return a.code.problemsOpen }, func(v bool) { a.code.problemsOpen = v })
	button.OnClick(handler(func() { a.code.problemsOpen = !a.code.problemsOpen }))
	ui.Popover(button, open, func(ui.Element) {
		ui.Column().Style(s.Gap(4), s.Padding(4), s.Width(560), s.Height(460)).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Padding(3, 5)).Children(func() {
				ui.Text(tr("Problems")).Style(s.FontWeight(s.Bold))
				pillBadge(live(func() string {
					e, w, o := totals()
					return strconv.Itoa(e + w + o)
				}))
				ui.Box().Style(s.Grow(1))
				a.problemScanButton()
			})
			ui.Row().Style(s.Align(s.Center), s.Gap(6), s.Padding(0, 2)).Children(func() {
				field := recordedField(ui.SearchField(bind(&a.code.problemsQuery)).Placeholder(tr("Filter (e.g. text, source, file)")).Element).
					Label(tr("Filter problems"))
				field.Style(s.Grow(1), s.MinWidth(0))
				levels := []string{"All", "Errors", "Warnings", "Information", "Hints"}
				names := make([]string, len(levels))
				for i, level := range levels {
					names[i] = tr(level)
				}
				level := bindFunc(func() string { return names[min(max(a.code.problemsLevel, 0), len(names)-1)] }, func(name string) {
					if i := slices.Index(names, name); i >= 0 {
						a.code.problemsLevel = i
					}
				})
				recordedButton(ui.Select(level, names)).Label(tr("Severity")).Style(s.Width(130), s.NoShrink(true))
				flatToggleIconButton("Current file only", "Show only the problems of the file in front", fileIcon, 14, 5,
					func() bool { return a.code.problemsCurrentOnly }, func() { a.code.problemsCurrentOnly = !a.code.problemsCurrentOnly })
			})
			ui.Show(live(func() bool { return len(a.shownCodeProblems()) == 0 }), func() {
				// Nothing to list: the message sits in the middle of the room.
				ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
					ui.Text(live(func() string {
						if e, w, o := totals(); e+w+o == 0 {
							return tr("No problems have been detected in the open files.")
						}
						return tr("No problems match the filter.")
					})).Style(s.TextColor(s.Palette.TextMuted), s.TextAlign(s.Center))
				})
			}, func() {
				ui.Column().Style(s.Grow(1), s.MinHeight(0), s.Overflow(s.Scroll)).Children(func() {
					ui.For(live(a.shownCodeProblems), func(file codeProblemFile) string { return file.path }, a.codeProblemFileView)
				})
			})
		})
	})
}

func (a *app) codeProblemFileView(file codeProblemFile) {
	name := file.path
	dir := ""
	if i := strings.LastIndexByte(file.path, '/'); i >= 0 {
		name, dir = file.path[i+1:], file.path[:i]
	}
	ui.Column().Style(s.Gap(1)).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(7), s.Padding(3, 5)).Children(func() {
			ui.Text(name).Style(s.FontWeight(s.Bold), s.SingleLine(true), s.NoShrink(true))
			ui.Text(dir).Style(s.TextColor(s.Palette.TextMuted), smallText(1), s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0), s.Grow(1))
			pillBadge(strconv.Itoa(len(file.problems)))
		})
		for _, problem := range file.problems {
			icon, color := codeProblemIcon(problem.severity)
			row := navButtonBase().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.Start), s.Gap(7), s.Padding(3, 5, 3, 18),
				s.Hover(s.Background(s.Palette.SurfaceHover)))
			row.Label(tr("Go to problem") + ": " + errorLensMessage(problem.message)).Tooltip(problem.message)
			row.OnClick(handler(func() {
				a.code.problemsOpen = false
				a.openCodeLocation(file.path, problem.line, problem.column-1)
			}))
			row.Children(func() {
				ui.Icon(icon).Style(s.FontSize(13), s.TextColor(color), s.NoShrink(true))
				ui.Text(errorLensMessage(problem.message)).Style(s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0), s.Grow(1), s.Shrink(1), s.TextAlign(s.Start))
				if problem.source != "" {
					ui.Text(problem.source).Style(s.TextColor(s.Palette.TextMuted), smallText(1), s.SingleLine(true), s.NoShrink(true))
				}
				ui.Text("[Ln "+strconv.Itoa(problem.line)+", Col "+strconv.Itoa(problem.column)+"]").
					Style(s.TextColor(s.Palette.TextMuted), smallText(1), s.SingleLine(true), s.NoShrink(true))
			})
		}
	})
}
