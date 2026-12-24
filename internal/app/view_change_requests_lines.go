package app

import (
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

func patchLineMap(file forge.ChangedFile) (sides [2][]diffLineNumbers) {
	patches, err := editor.ParsePatch(requestFullPatch(file))
	if err != nil || len(patches) == 0 {
		return sides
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
				sides[editor.DiffOld] = append(sides[editor.DiffOld], at)
			}
			if at.new > 0 {
				sides[editor.DiffNew] = append(sides[editor.DiffNew], at)
			}
		}
	}
	return sides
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
		lines := requestDiffLines{state: state, sides: patchLineMap(shown), commentable: map[diffLineNumbers]bool{}}
		for _, side := range patchLineMap(file) {
			for _, at := range side {
				lines.commentable[at] = true
			}
		}
		for _, note := range state.Annotations {
			switch note.Key.(type) {
			case requestCommentBox, requestThreadNote:
			default:
				lines.notes = append(lines.notes, note)
			}
		}
		cr.diffLines = lines
	}
	lines := &cr.diffLines
	lines.again = func() { a.attachLineComments(state, detail, file, shown) }

	state.OnGutterButton = nil
	if selected && a.requestCanCommentOnLines(item, detail) {
		state.OnGutterButton = safeEvent(func(r editor.DiffLineRange) {
			if r.Start < 0 || r.Start >= len(lines.sides[r.Side]) {
				return
			}
			at := lines.sides[r.Side][r.Start]
			if !lines.commentable[at] {
				a.notify("warning", tr("No comment on this line"), tr("Only lines of the request's diff can be commented on."))
				return
			}
			cr.openLine(&forge.LineTarget{
				Path: file.Path, PreviousPath: file.PreviousPath, OldLine: at.old, NewLine: at.new,
				BaseSHA: detail.BaseSHA, StartSHA: detail.StartSHA, HeadSHA: detail.HeadSHA,
			}, r.Side)
			a.placeLineCommentBox()
		})
	}

	annotations := a.threadNotes(lines, file)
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
		default:
			renderMovedLine(note)
		}
	}
}

// lineCommentBox is the editor of the comment on the line being commented on.
func (a *app) lineCommentBox() {
	busy := liveBool(func() bool { return a.changeRequests.mutationBusy })
	ui.Column().Style(s.Width(s.Fill), s.Height(requestCommentBoxHeight), s.Gap(6), s.Padding(6, 8)).Children(func() {
		a.writingBox("line", &a.changeRequests.lineDraft, a.chosenRequestURL, 96, tr("Write a comment, / for blocks"), tr("Comment on line"), true, func() *ui.TextAreaElement {
			field := textArea(bind(&a.changeRequests.lineDraft)).Placeholder(tr("Write a line comment using Markdown"))
			field.Label(tr("Comment on line")).Style(s.Height(132)).AutoFocus()
			return field
		})
		ui.Row().Style(s.Width(s.Fill), s.Justify(s.End), s.Gap(7)).Children(func() {
			navButton(tr("Cancel")).Disabled(busy).OnClick(handler(func() {
				a.changeRequests.lineTarget, a.changeRequests.lineDraft = nil, ""
				a.placeLineCommentBox()
			}))
			navPrimaryButton(tr("Post")).Label(tr("Post line comment")).
				Disabled(liveBool(func() bool {
					return a.changeRequests.mutationBusy || strings.TrimSpace(a.changeRequests.lineDraft) == ""
				})).
				OnClick(handler(func() {
					if target := a.changeRequests.lineTarget; target != nil {
						a.beginChangeRequestMutation(forge.Mutation{Kind: forge.MutationLineComment, Body: a.changeRequests.lineDraft, Line: *target})
					}
				}))
		})
	})
}
