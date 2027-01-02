package app

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"
	"weak"

	"github.com/egoist/mygo/ui/editor"
)

// The line of a file that an agent has the user look at: where the page goes for
// it, and how a notification names it.

// agentDiffWait is how long the answer of a page waits for its diff.
const agentDiffWait = 30 * time.Second

// diffLineAt is the line of the viewer, from 0, for a line of the new file, from 1,
// or for the nearest one a patch without its file has. at is the line of the file
// it is, and 0 where the new file has none, as a deleted one.
func diffLineAt(state *editor.DiffState, line int) (index, at int) {
	if state == nil || state.New == nil || line < 1 {
		return 0, 0
	}
	if held, ok := partialDiffLines.Load(weak.Make(state)); ok {
		lines := held.([]int)
		if len(lines) == 0 {
			return 0, 0
		}
		index, _ = slices.BinarySearch(lines, line-1)
		if index == len(lines) || index > 0 && line-1-lines[index-1] < lines[index]-(line-1) {
			index--
		}
		return index, lines[index] + 1
	}
	count := state.New.LineCount()
	if count > 0 && state.New.Line(count-1) == "" {
		count-- // what follows the last line break is no line
	}
	at = min(line, count)
	return max(at-1, 0), at
}

// scrollToDiffLine puts a line of the new file, from 1, at the top of the view.
func scrollToDiffLine(state *editor.DiffState, line int) {
	if index, at := diffLineAt(state, line); at > 0 {
		state.SetScrollY(state.LineTop(editor.DiffNew, index))
	}
}

// unfoldDiffLine shows a line of the viewer that is folded away: among unchanged
// lines far from a change, or in a function. It says whether it may have been.
func unfoldDiffLine(state *editor.DiffState, index int) bool {
	unfolded := false
	if diffFoldFunctions.Load() {
		state.FoldSections(false)
		unfolded = true
	}
	if _, partial := partialDiffLines.Load(weak.Make(state)); partial || state.ExpandUnchanged {
		return unfolded
	}
	around := state.ContextLines
	switch {
	case around == 0:
		around = 3 // as the viewer takes it
	case around < 0:
		around = 0
	}
	hunks := state.Hunks()
	if len(hunks) == 0 || slices.ContainsFunc(hunks, func(h editor.DiffHunk) bool {
		return index >= h.NewStart-around && index < max(h.NewEnd, h.NewStart)+around
	}) {
		return unfolded
	}
	state.ExpandAll()
	return true
}

// diffLine waits for a diff that a page opened and has it show a line of the new
// file. It returns the line the page went to, 0 for none. shown is the diff, and
// whether it is read, and again has the page scroll to the line once more.
func (c *agentCall) diffLine(line int, shown func() (*editor.DiffState, bool, error), again func()) (at int, err error) {
	late := time.Now().Add(agentDiffWait)
	err = c.until(func() (bool, error) {
		state, read, err := shown()
		if err != nil || !read {
			return time.Now().After(late), err
		}
		var index int
		if index, at = diffLineAt(state, line); at > 0 && unfoldDiffLine(state, index) {
			again()
			c.shell.invalidate()
		}
		return true, nil
	})
	return at, err
}

// agentTitleLimit is how much of a notification's title the place may take.
const agentTitleLimit = 70

// title names the page and what on it an agent shows.
func (p agentPage) title() string {
	title := tr(p.name)
	if p.about != nil {
		if about := agentWords(p.about(p.root)); about != "" {
			title += " · " + about
		}
	}
	return title
}

// agentAbout joins what there is of the words.
func agentAbout(words ...string) string {
	return strings.Join(slices.DeleteFunc(words, func(word string) bool { return strings.TrimSpace(word) == "" }), " · ")
}

// agentFileAt names a file, and its lines if given. Of a long path the end stays.
func agentFileAt(root, name string, first, last int) string {
	if file, err := agentPath(root, name); err == nil {
		name = file
	}
	if name == "" {
		return ""
	}
	if runes := []rune(name); len(runes) > agentTitleLimit {
		name = "…" + string(runes[len(runes)-agentTitleLimit+1:])
	}
	switch {
	case first > 0 && last > first:
		return fmt.Sprintf("%s:%d–%d", name, first, last)
	case first > 0:
		return fmt.Sprintf("%s:%d", name, first)
	}
	return name
}

// agentRefName is a ref as given, and the start of a hash.
func agentRefName(ref string) string {
	if len(ref) >= 40 && strings.Trim(ref, "0123456789abcdef") == "" {
		return shortHash(ref)
	}
	return ref
}

// agentSameCall is what two calls of a tool have in common that ask for the same.
// A page is the same one whatever is said beside it.
func agentSameCall(action agentAction, args json.RawMessage) string {
	var given map[string]any
	if action.group != agentGroupShow || json.Unmarshal(args, &given) != nil {
		return string(args)
	}
	delete(given, "note")
	same, err := json.Marshal(given)
	if err != nil {
		return string(args)
	}
	return string(same)
}
