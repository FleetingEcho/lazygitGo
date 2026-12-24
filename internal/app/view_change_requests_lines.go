package app

import (
	"slices"
	"strings"

	"github.com/FleetingEcho/lazygitGo/internal/forge"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

// Commenting on a line of a request's diff: the shared viewer shows a + beside
// the line under the pointer, and the comment box opens under that line.

// diffLineNumbers is where a line of the viewer is in the file, on the old
// side and the new, from 1; 0 on the side that does not have it.
type diffLineNumbers struct{ old, new int }

// requestDiffLines maps the viewer's lines to the file's, for each side. A
// viewer of a patch shows the patch's lines one hunk after another.
type requestDiffLines struct {
	state *editor.DiffState
	sides [2][]diffLineNumbers
	// texts is what each of those lines says.
	texts [2][]string
	// commentable holds the lines of the request's own diff: the whole file
	// shows more, and no provider takes a comment on those.
	commentable map[diffLineNumbers]bool
	// notes are the viewer's own marks on lines, as of moved lines.
	notes []editor.DiffAnnotation
	// again puts the comment box where it now belongs. The pane is built
	// only when what it shows changes, so opening the box has to say so.
	again func()
}

// placeLineCommentBox shows or takes away the comment box at once.
func (a *app) placeLineCommentBox() {
	if lines := a.changeRequests.diffLines; lines.again != nil {
		lines.again()
		lines.state.Refresh()
	}
	redraw()
}

// requestCommentBox is the key of the comment box among the diff's annotations.
type requestCommentBox struct{}

const requestCommentBoxHeight = 214

func patchLineMap(file forge.ChangedFile) (sides [2][]diffLineNumbers, texts [2][]string) {
	patches, err := editor.ParsePatch(requestFullPatch(file))
	if err != nil || len(patches) == 0 {
		return sides, texts
	}
	add := func(side editor.DiffSide, at diffLineNumbers, line string) {
		sides[side], texts[side] = append(sides[side], at), append(texts[side], strings.TrimSuffix(line[1:], "\r"))
	}
	for _, hunk := range patches[0].Hunks {
		old, next := hunk.OldStart, hunk.NewStart
		for _, line := range hunk.Lines {
			if line == "" || line[0] == '\\' {
				continue
			}
			var at diffLineNumbers
			if line[0] != '+' {
				at.old = old
				old++
			}
			if line[0] != '-' {
				at.new = next
				next++
			}
			if at.old > 0 {
				add(editor.DiffOld, at, line)
			}
			if at.new > 0 {
				add(editor.DiffNew, at, line)
			}
		}
	}
	return sides, texts
}

// textOf is what the lines of a comment say, on the side it is on.
func (lines *requestDiffLines) textOf(target forge.LineTarget, side editor.DiffSide) ([]string, bool) {
	last := slices.Index(lines.sides[side], diffLineNumbers{target.OldLine, target.NewLine})
	if last < 0 {
		return nil, false
	}
	first := last
	if target.StartOldLine > 0 || target.StartNewLine > 0 {
		first = slices.Index(lines.sides[side], diffLineNumbers{target.StartOldLine, target.StartNewLine})
	}
	if first < 0 || first > last {
		return nil, false
	}
	return lines.texts[side][first : last+1], true
}

func (a *app) requestCanCommentOnLines(item forge.ChangeRequest, detail forge.Detail) bool {
	if detail.HeadSHA == "" || a.requestReadOnly() {
		return false
	}
	return item.Provider != forge.GitLab || detail.BaseSHA != "" && detail.StartSHA != ""
}

// attachLineComments gives the viewer of file, which shows the patch of shown,
// its + button and the comment box of the line being commented on.
func (a *app) attachLineComments(state *editor.DiffState, detail forge.Detail, file, shown forge.ChangedFile) {
	cr := &a.changeRequests
	item, selected := a.selectedChangeRequest()
	if cr.diffLines.state != state {
		lines := requestDiffLines{state: state, commentable: map[diffLineNumbers]bool{}}
		lines.sides, lines.texts = patchLineMap(shown)
		changed, _ := patchLineMap(file)
		for _, side := range changed {
			for _, at := range side {
				lines.commentable[at] = true
			}
		}
		for _, note := range state.Annotations {
			switch note.Key.(type) {
			case requestCommentBox, requestThreadNote, requestReviewNote:
			default:
				lines.notes = append(lines.notes, note)
			}
		}
		cr.diffLines = lines
	}
	lines := &cr.diffLines
	lines.again = func() { a.attachLineComments(state, detail, file, shown) }

	state.OnGutterButton, state.LineSelection = nil, false
	if selected && a.requestCanCommentOnLines(item, detail) {
		// Lines are chosen by dragging over their numbers.
		state.LineSelection = true
		state.OnGutterButton = safeEvent(func(r editor.DiffLineRange) { a.openLineComment(detail, file, r) })
	}

	annotations := append(a.threadNotes(lines, file), a.reviewNotes(lines, file)...)
	threads := len(annotations) > 0
	moved := diffMovedLines.Load() && len(lines.notes) > 0
	if moved {
		annotations = append(annotations, lines.notes...)
	}
	box := false
	if target := cr.lineTarget; target != nil && target.Path == file.Path && state.OnGutterButton != nil {
		want := diffLineNumbers{target.OldLine, target.NewLine}
		for i, at := range lines.sides[cr.lineSide] {
			if at == want {
				annotations = append(annotations, editor.DiffAnnotation{
					Side: cr.lineSide, Line: i, Height: requestCommentBoxHeight, Key: requestCommentBox{},
				})
				box = true
				break
			}
		}
	}
	state.Annotations = annotations
	if !box && !moved && !threads {
		state.RenderAnnotation = nil
		return
	}
	state.RenderAnnotation = func(note editor.DiffAnnotation) {
		switch key := note.Key.(type) {
		case requestCommentBox:
			a.lineCommentBox()
		case requestThreadNote:
			a.lineThread(key.id)
		case requestReviewNote:
			a.lineReviewNote(key.id)
		default:
			renderMovedLine(note)
		}
	}
}

// openLineComment opens the comment box for the line whose + was pressed, or
// for the lines chosen around it.
func (a *app) openLineComment(detail forge.Detail, file forge.ChangedFile, pressed editor.DiffLineRange) {
	cr := &a.changeRequests
	lines := &cr.diffLines
	chosen := editor.DiffLineRange{Side: pressed.Side, Start: pressed.Start, End: pressed.Start}
	if marked, ok := lines.state.SelectedLines(); ok && marked.Side == pressed.Side && marked.Start <= pressed.Start && pressed.Start <= marked.End {
		chosen = marked
	}
	side := lines.sides[chosen.Side]
	if chosen.Start < 0 || chosen.End >= len(side) {
		return
	}
	for _, at := range side[chosen.Start : chosen.End+1] {
		if !lines.commentable[at] {
			a.notify("warning", tr("No comment on this line"), tr("Only lines of the request's diff can be commented on."))
			return
		}
	}
	first, last := side[chosen.Start], side[chosen.End]
	target := forge.LineTarget{
		Path: file.Path, PreviousPath: file.PreviousPath, OldLine: last.old, NewLine: last.new, Patch: file.Patch,
		BaseSHA: detail.BaseSHA, StartSHA: detail.StartSHA, HeadSHA: detail.HeadSHA,
	}
	if count := chosen.End - chosen.Start; count > 0 {
		apart := last.new - first.new
		if chosen.Side == editor.DiffOld {
			apart = last.old - first.old
		}
		standing := cr.standing
		switch {
		case apart != count:
			a.notify("warning", tr("No comment on these lines"), tr("Choose lines that follow each other in the file."))
			return
		case standing != nil && !standing.SeveralLines:
			a.notify("", tr("The comment goes to the last line"), tr("This server takes a comment on one line only."))
		default:
			target.StartOldLine, target.StartNewLine = first.old, first.new
		}
	}
	cr.openLine(&target, chosen.Side)
	a.placeLineCommentBox()
}

// lineCommentBox is the editor of the comment on the line being commented on.
func (a *app) lineCommentBox() {
	cr := &a.changeRequests
	busy := liveBool(func() bool { return cr.mutationBusy })
	empty := liveBool(func() bool { return cr.mutationBusy || strings.TrimSpace(cr.lineDraft) == "" })
	post := func() {
		if target := cr.lineTarget; target != nil && strings.TrimSpace(cr.lineDraft) != "" {
			// One that waited is posted by itself now.
			cr.review.drop(cr.review.editing)
			a.beginChangeRequestMutation(forge.Mutation{Kind: forge.MutationLineComment, Body: cr.lineDraft, Line: *target})
		}
	}
	ui.Column().Style(s.Width(s.Fill), s.Height(requestCommentBoxHeight), s.Gap(6), s.Padding(6, 8)).Children(func() {
		a.writingBox("line", &cr.lineDraft, a.chosenRequestURL, 96, tr("Write a comment, / for blocks"), tr("Comment on line"), true, func() *ui.TextAreaElement {
			field := textArea(bind(&cr.lineDraft)).Placeholder(tr("Write a line comment using Markdown"))
			field.Label(tr("Comment on line")).Style(s.Height(132)).AutoFocus()
			return field
		})
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(7)).Children(func() {
			ui.Show(liveBool(func() bool { return a.suggestableLines() != nil }), func() {
				iconTextButtonState("Suggest a change", "Put these lines into the comment, to write what should stand there instead", draftBlockIcon, false,
					func() bool { return cr.mutationBusy }, a.insertSuggestion)
			})
			ui.DynamicOn(live(func() string {
				if cr.lineTarget == nil {
					return ""
				}
				return lineSpan(*cr.lineTarget)
			}), linesLabel)
			ui.Spacer()
			navButton(tr("Cancel")).Disabled(busy).OnClick(handler(a.closeLineComment))
			// Once a review has begun, the next comment most likely belongs to it.
			ui.DynamicOn(live(func() bool { return len(cr.review.notes) > 0 }), func(begun bool) {
				later, now := navButton, navPrimaryButton
				if begun {
					later, now = navPrimaryButton, navButton
				}
				draw := func(button func(string) ui.Element, label, tooltip string, run func()) {
					button(tr(label)).Label(tr(tooltip)).Tooltip(tr(tooltip)).Disabled(empty).OnClick(handler(run))
				}
				if begun {
					draw(now, "Post", "Post line comment", post)
				}
				draw(later, "Add to review", "Keep it until you finish the review", a.addToReview)
				if !begun {
					draw(now, "Post", "Post line comment", post)
				}
			})
		})
	})
}
