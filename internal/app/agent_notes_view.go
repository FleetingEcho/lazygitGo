package app

import (
	"fmt"
	"runtime"
	"slices"
	"strings"
	"sync"
	"weak"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

// The notes in the diffs, under the lines they are about, the + that writes one,
// and the list of them all.

// diffNotes holds what the notes of a diff need to know about it.
var diffNotes sync.Map // weak.Pointer[editor.DiffState] to *diffNotePlaces

type diffNotePlaces struct {
	path string
	// moved are the viewer's own annotations, about moved lines.
	moved []editor.DiffAnnotation
	// The notes were placed for these.
	revision int
	shown    bool
	marks    bool
	notes    int
}

func keepDiffPath(state *editor.DiffState, path string) {
	key := weak.Make(state)
	diffNotes.Store(key, &diffNotePlaces{path: path, moved: state.Annotations, revision: -1})
	runtime.AddCleanup(state, func(key weak.Pointer[editor.DiffState]) { diffNotes.Delete(key) }, key)
}

type localNoteKey struct{ id string }

// fileLineOn is fileLineOf for a line of the old file too.
func fileLineOn(state *editor.DiffState, old bool, line int) int {
	if !old {
		return fileLineOf(state, line)
	}
	if held, ok := partialOldLines.Load(weak.Make(state)); ok {
		if lines := held.([]int); line >= 0 && line < len(lines) {
			return lines[line]
		}
	}
	return line
}

// fileLineOf is the line of the new file, from 0, that a line of the viewer is.
func fileLineOf(state *editor.DiffState, line int) int {
	if held, ok := partialDiffLines.Load(weak.Make(state)); ok {
		if lines := held.([]int); line >= 0 && line < len(lines) {
			return lines[line]
		}
	}
	return line
}

// placeNotes puts the notes on a diff's file under their lines. It says whether
// anything changed.
func (a *app) placeNotes(state *editor.DiffState) bool {
	held, ok := diffNotes.Load(weak.Make(state))
	if !ok || a.notes == nil || state == a.diffEdit.diff || !a.settings.AgentControl && held.(*diffNotePlaces).revision < 0 {
		return false
	}
	places := held.(*diffNotePlaces)
	on := a.settings.AgentControl
	marks := diffMovedLines.Load()
	a.notes.load()
	if places.revision == a.notes.revision && places.shown == on && places.marks == marks {
		return false
	}
	places.revision, places.shown, places.marks = a.notes.revision, on, marks
	state.OnGutterButton = nil
	var notes []editor.DiffAnnotation
	if on {
		state.OnGutterButton = safeEvent(func(pressed editor.DiffLineRange) { a.writeNote(state, places.path, pressed) })
		for _, note := range a.notes.of(noteHome(a)) {
			if note.Path != places.path || note.State == noteClosed {
				continue
			}
			side, buffer := editor.DiffNew, state.New
			if note.Old {
				side, buffer = editor.DiffOld, state.Old
			}
			want := note.Line - 1
			if held, partial := partialDiffLines.Load(weak.Make(state)); partial && !note.Old {
				if at := slices.Index(held.([]int), want); at >= 0 {
					want = at
				}
			}
			if at := note.find(buffer.LineCount(), buffer.Line, min(want, buffer.LineCount())); at >= 0 {
				notes = append(notes, editor.DiffAnnotation{Side: side, Line: at + len(note.Code) - 1, Height: a.noteHeight(note), Key: localNoteKey{note.ID}})
			}
		}
	}
	places.notes = len(notes)
	if marks {
		notes = append(notes, places.moved...)
	}
	if state.Annotations = notes; places.notes == 0 && !marks {
		// As the viewer was before there were notes.
		state.Annotations, state.RenderAnnotation = places.moved, nil
		return true
	}
	state.RenderAnnotation = func(annotation editor.DiffAnnotation) {
		if key, ok := annotation.Key.(localNoteKey); ok {
			a.noteUnderLine(key.id)
			return
		}
		renderMovedLine(annotation)
	}
	return true
}

// placeNotesAnew is placeNotes after something else set the diff's annotations.
func (a *app) placeNotesAnew(state *editor.DiffState) {
	if held, ok := diffNotes.Load(weak.Make(state)); ok && held.(*diffNotePlaces).revision >= 0 {
		held.(*diffNotePlaces).marks = !diffMovedLines.Load()
		a.placeNotes(state)
	}
}

// noteHeight is the room a note takes, as measured when it was last drawn.
func (a *app) noteHeight(note localNote) float32 {
	if height := a.noteHeights[note.ID]; height > 0 {
		return height
	}
	rows := 0
	for _, text := range []string{note.Text, note.Reply} {
		if text != "" {
			rows += 1 + strings.Count(text, "\n") + len(text)/80
		}
	}
	return min(float32(66+22*rows), 700)
}

func (a *app) noteByID(id string) (localNote, bool) {
	for _, note := range a.notes.of(noteHome(a)) {
		if note.ID == id {
			return note, true
		}
	}
	return localNote{}, false
}

func (a *app) noteUnderLine(id string) {
	window := ui.Current()
	content := ui.Column().Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Top(0), s.Padding(6, 14, 8, 10), s.MaxWidth(hostingColumnWidth))
	content.Draw(safeDraw(func(_ *ui.Painter, r ui.Rect) {
		if before := a.noteHeights[id]; r.H <= 0 || before-r.H < 0.75 && r.H-before < 0.75 {
			return
		}
		if a.noteHeights == nil {
			a.noteHeights = map[string]float32{}
		}
		a.noteHeights[id] = r.H
		window.After(0, safeEvent0(func() { a.notes.revision++; redraw() }))
	}))
	content.Children(func() {
		ui.DynamicOn(live(func() localNoteFace { note, _ := a.noteByID(id); return faceOf(note) }), func(face localNoteFace) {
			note, ok := a.noteByID(id)
			if !ok {
				return
			}
			border := s.Palette.Accent
			if note.State != noteOpen {
				border = s.Palette.Border
			}
			diffNoteCard(border, func() { a.noteHead(note) }, func() { noteBody(note) })
		})
	})
}

// localNoteFace is what of a note is drawn.
type localNoteFace struct{ id, text, state, reply string }

func faceOf(note localNote) localNoteFace {
	return localNoteFace{note.ID, note.Text, note.State, note.Reply}
}

func (a *app) noteHead(note localNote) {
	muted := s.TextColor(s.Palette.TextMuted)
	icon, by := personIcon, "Your note"
	if note.Agent {
		icon, by = sparkIcon, "Note by a coding agent"
	}
	ui.Icon(icon).Style(s.FontSize(13), s.TextColor(s.Palette.Accent), s.NoShrink(true))
	ui.Text(tr(by)).Style(s.FontWeight(s.Bold), s.SingleLine(true), s.NoShrink(true))
	ui.Text(relativeTime(note.At)).Style(muted, s.SingleLine(true), s.MinWidth(0))
	ui.Spacer()
	if note.State == noteAddressed {
		ui.Text(tr("Addressed")).Style(muted, smallText(1), s.NoShrink(true))
		navButton(tr("Reopen")).OnClick(handler(func() { a.setNoteState(note.ID, noteOpen) }))
	}
	if !note.Agent && note.State == noteOpen {
		iconButton("Delete note", "Delete note", trashIcon, nil, func() { a.keepNotes(a.notes.remove(note.ID)) })
		return
	}
	navButton(tr("Done")).Label(tr("Close note")).Tooltip(tr("Close note")).OnClick(handler(func() { a.setNoteState(note.ID, noteClosed) }))
}

func noteBody(note localNote) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(6), s.Padding(8, 11)).Children(func() {
		ui.Text(note.Text).Selectable()
		if note.Reply != "" {
			ui.Text(trf("The agent says: %s", note.Reply)).Selectable().Style(s.TextColor(s.Palette.TextMuted))
		}
	})
}

func (a *app) setNoteState(id, state string) {
	a.keepNotes(a.notes.edit(id, func(note *localNote) { note.State = state }))
}

func (a *app) keepNotes(err error) {
	if err != nil {
		a.notifyError(err)
	}
	a.changed()
}

// noteDraft is a note being written.
type noteDraft struct {
	open bool
	note localNote
	text string
}

// writeNote opens the form for a note on the line whose + was pressed, or on the
// lines chosen around it.
func (a *app) writeNote(state *editor.DiffState, path string, pressed editor.DiffLineRange) {
	chosen := editor.DiffLineRange{Side: pressed.Side, Start: pressed.Start, End: pressed.Start}
	if marked, ok := state.SelectedLines(); ok && marked.Side == pressed.Side && marked.Start <= pressed.Start && pressed.Start <= marked.End {
		chosen = marked
	}
	chosen.End = min(chosen.End, chosen.Start+noteLinesMost-1)
	buffer := state.New
	if chosen.Side == editor.DiffOld {
		buffer = state.Old
	}
	if chosen.Start < 0 || chosen.End >= buffer.LineCount() {
		return
	}
	note := localNote{Home: noteHome(a), Path: path, Old: chosen.Side == editor.DiffOld, Line: chosen.Start + 1, End: chosen.End + 1}
	if !note.Old {
		note.Line, note.End = fileLineOf(state, chosen.Start)+1, fileLineOf(state, chosen.End)+1
	}
	for i := chosen.Start; i <= chosen.End; i++ {
		note.Code = append(note.Code, strings.TrimRight(buffer.Line(i), "\r"))
	}
	a.noteDraft = noteDraft{open: true, note: note}
	a.changed()
}

func (a *app) saveNote() {
	draft := &a.noteDraft
	draft.note.Text = strings.TrimSpace(draft.text)
	if draft.note.Text == "" {
		return
	}
	_, err := a.notes.add(draft.note)
	a.noteDraft = noteDraft{}
	a.keepNotes(err)
}

func (a *app) noteModals() {
	closeForm := func() { a.noteDraft.open = false }
	a.actionDialog(func() bool { return a.noteDraft.open }, 520, "Note for a coding agent", closeForm, func(_, _ ui.Element) {
		note := a.noteDraft.note
		a.dialogHeader(editIcon, tr("Note for a coding agent"), func() string { return note.place() }, "Close", closeForm)
		field := textArea(bind(&a.noteDraft.text)).Placeholder(tr("What should be done here?"))
		field.Label(tr("Note")).Style(s.Height(120)).AutoFocus()
		ui.Row().Style(s.Align(s.Center), s.Gap(12)).Children(func() {
			mutedNote(tr("Only on this computer. Agents read it with list_annotations.")).Style(s.Grow(1), s.Shrink(1))
			dialogSecondaryButton(tr("Cancel")).OnClick(handler(closeForm))
			navPrimaryButton(tr("Save")).Disabled(liveBool(func() bool { return strings.TrimSpace(a.noteDraft.text) == "" })).OnClick(handler(a.saveNote))
		})
	})
	closeList := func() { a.noteListOpen = false }
	a.actionDialog(func() bool { return a.noteListOpen }, 680, "Notes on code", closeList, func(_, _ ui.Element) {
		a.dialogHeader(editIcon, tr("Notes on code"), func() string {
			return tr("Between you and coding agents. Press + beside a line of a diff to write one.")
		}, "Close", closeList)
		ui.ScrollView().Style(s.Shrink(1), s.MinHeight(0)).Children(func() {
			ui.DynamicOn(live(func() int { return a.notes.revision }), func(int) {
				ui.Column().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
					shown := 0
					for _, note := range slices.Backward(a.notes.of(noteHome(a))) {
						if note.State == noteClosed {
							continue
						}
						shown++
						button := navButton(note.place())
						button.Tooltip(tr("Open in the Editor")).Style(s.AlignSelf(s.Start)).OnClick(handler(func() {
							closeList()
							a.openNotePlace(note)
						}))
						diffNoteCard(s.Palette.Border, func() { a.noteHead(note) }, func() { noteBody(note) })
					}
					if shown == 0 {
						mutedNote(tr("There are no notes in this repository."))
					}
				})
			})
		})
	})
}

func (note localNote) place() string {
	if note.End > note.Line {
		return fmt.Sprintf("%s:%d-%d", note.Path, note.Line, note.End)
	}
	return fmt.Sprintf("%s:%d", note.Path, note.Line)
}

func (a *app) openNotePlace(note localNote) {
	a.setWorkspaceTab(sectionCode)
	a.openCodeFile(note.Path, note.Line)
}

func (a *app) openNotes() {
	if a.session != nil && a.notes != nil {
		a.noteListOpen = true
	}
}
