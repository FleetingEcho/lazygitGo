package app

import (
	"encoding/json"
	"path/filepath"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

// A completion can come with edits elsewhere in the file: the import of the
// name it inserts. Some servers send them with the list; others, as TypeScript
// and rust-analyzer, only when asked about one completion
// (completionItem/resolve), which is done as it is chosen in the list.

// maxLanguageCompletionVersions is how many versions of the text a list of
// completions is followed for. It is long closed by then.
const maxLanguageCompletionVersions = 64

// languageCompletion is what the server said about one completion of a list.
type languageCompletion struct {
	raw    json.RawMessage
	insert string // the text it inserts, up to a snippet's first field
	// edits are the edits that go with it, as offsets of the text at version.
	edits    []editor.Edit
	version  uint64
	resolved bool
}

// languageCompletions is the list of completions a document was last given.
type languageCompletions struct {
	server  documentLanguageServer
	buffer  *editor.Buffer
	version uint64 // the text's when the server was asked
	start   int    // where the word completed starts in that text
	// items is the slice the editor was given and reads as a completion is
	// inserted, so edits put into it here go in with the completion.
	items      []editor.Completion
	entries    []languageCompletion
	incomplete bool   // the server has more for a longer word
	asked      uint64 // the version last asked about
	mapped     uint64 // the version the edits in items are for
	selected   int    // the index in items of the one chosen
	moved      bool   // the user chose another than the first
}

// mapLanguageServerEdits moves edits of the text at version to where they are
// in buffer now. ok is false when the text they touch was changed since.
func mapLanguageServerEdits(buffer *editor.Buffer, version uint64, edits []editor.Edit) ([]editor.Edit, bool) {
	changes, _, ok := buffer.ChangesSince(version)
	if !ok {
		return nil, false
	}
	return moveLanguageServerEdits(changes, edits)
}

func moveLanguageServerEdits(changes [][]editor.Change, edits []editor.Edit) ([]editor.Edit, bool) {
	moved := slices.Clone(edits)
	for _, group := range changes {
		for i := range moved {
			shift := 0
			for _, change := range group {
				if change.OldStart >= moved[i].End {
					continue
				}
				if change.OldEnd > moved[i].Start {
					return nil, false
				}
				shift += change.NewEnd - change.NewStart - (change.OldEnd - change.OldStart)
			}
			moved[i].Start += shift
			moved[i].End += shift
		}
	}
	return moved, true
}

func codeDocumentIsGo(document *codeDocument) bool {
	return strings.EqualFold(filepath.Ext(document.path), ".go")
}

// showLanguageCompletions shows the completions a server answered with, to a
// request made of text at the buffer's version.
func (a *app) showLanguageCompletions(document *codeDocument, connection languageServerConnection,
	request editor.CompletionRequest, raw json.RawMessage, text string) bool {
	if a.workspaceTab != sectionCode || !a.codeInColumn(document) {
		return false
	}
	previous := document.completions
	items, entries, incomplete := parseLanguageServerCompletionList(raw, text)
	if len(items) == 0 {
		return false
	}
	version := document.state.Buffer.Version()
	// The user is choosing in the list on screen: a longer one that came
	// meanwhile would take the choice away.
	if previous != nil && previous.moved && previous.asked == version && previous.version != version {
		return false
	}
	list := &languageCompletions{
		buffer: document.state.Buffer, version: version, asked: version, mapped: version,
		start: max(0, request.Offset-len(request.Prefix)), items: items, entries: entries, incomplete: incomplete, selected: -1,
	}
	for _, server := range a.documentLanguageServers(document) {
		if server.connection == connection {
			list.server = server
		}
	}
	for i := range entries {
		entries[i].version = version
	}
	document.completions = list
	document.state.ShowCompletions(list.start, items)
	document.completionRevision().Set(document.completionRevision().Peek() + 1)
	return true
}

func (d *codeDocument) completionRevision() *ui.Signal[int] {
	if d.completionRev == nil {
		d.completionRev = ui.NewSignal(0)
	}
	return d.completionRev
}

// parseLanguageServerCompletionList reads a completion reply to a request made
// of text.
func parseLanguageServerCompletionList(raw json.RawMessage, text string) ([]editor.Completion, []languageCompletion, bool) {
	items := parseLanguageServerCompletions(raw)
	if len(items) == 0 {
		return nil, nil, false
	}
	incomplete := false
	if raw[0] == '{' {
		var list struct {
			Incomplete bool            `json:"isIncomplete"`
			Items      json.RawMessage `json:"items"`
		}
		_ = json.Unmarshal(raw, &list)
		incomplete, raw = list.Incomplete, list.Items
	}
	var values []json.RawMessage
	if json.Unmarshal(raw, &values) != nil || len(values) != len(items) {
		return items, make([]languageCompletion, len(items)), incomplete
	}
	entries := make([]languageCompletion, len(items))
	lines := indexLanguageServerLines(text)
	for i, value := range values {
		entries[i].raw = value
		insert := items[i].Insert
		if insert == "" {
			insert = items[i].Label
		}
		if items[i].Snippet != nil {
			if at := strings.IndexAny(insert, `$\`); at >= 0 {
				insert = insert[:at]
			}
		}
		entries[i].insert = insert
		if edits := parseLanguageServerCompletionEdits(value, lines); len(edits) > 0 {
			entries[i].edits, entries[i].resolved = edits, true
			items[i].Additional = edits
		}
	}
	return items, entries, incomplete
}

// parseLanguageServerCompletionEdits returns the additionalTextEdits of a
// completion, none when one of them is not in the text.
func parseLanguageServerCompletionEdits(raw json.RawMessage, lines languageServerLineOffsets) []editor.Edit {
	var value struct {
		Edits []languageServerTextEdit `json:"additionalTextEdits"`
	}
	if json.Unmarshal(raw, &value) != nil {
		return nil
	}
	edits := make([]editor.Edit, 0, len(value.Edits))
	for _, edit := range value.Edits {
		start, startOK := lines.exactOffsetAt(edit.Range.Start)
		end, endOK := lines.exactOffsetAt(edit.Range.End)
		if !startOK || !endOK || end < start {
			return nil
		}
		edits = append(edits, editor.Edit{Start: start, End: end, Text: edit.NewText})
	}
	return edits
}

// followLanguageCompletions moves the edits of the list on screen along with
// the text typed since, before the editor inserts one.
func (a *app) followLanguageCompletions(document *codeDocument) {
	list := document.completions
	if list == nil || document.state == nil {
		return
	}
	if document.state.Buffer != list.buffer {
		document.completions = nil
		return
	}
	version := list.buffer.Version()
	if version == list.mapped {
		return
	}
	list.mapped = version
	changes, _, ok := list.buffer.ChangesSince(list.version)
	if !ok || len(changes) > maxLanguageCompletionVersions {
		document.completions = nil
		return
	}
	for i := range list.entries {
		if entry := &list.entries[i]; len(entry.edits) > 0 {
			// Edits that no longer fit are left out: the name goes in
			// without its import rather than breaking the text.
			list.items[i].Additional, _ = mapLanguageServerEdits(list.buffer, entry.version, entry.edits)
		}
	}
}

// renderLanguageCompletions is the editor's own list, which also asks the
// server about the completion chosen, and again for a longer word when the
// server did not send all it has.
func (a *app) renderLanguageCompletions(panel ui.Element, menu *editor.CompletionMenu, document *codeDocument) {
	ui.Dynamic(func() {
		// The editor builds the list anew as its length or the word changes;
		// another list of the same length is the app's to tell.
		document.completionRevision().Get()
		editor.DefaultCompletions(panel, menu)
	})
	selected := menu.Selected()
	ui.Watch(func() [2]int { return [2]int{selected.Get(), document.completionRevision().Get()} }, func(now, _ [2]int) {
		a.chooseLanguageCompletion(document, menu.Items(), now[0])
	})
	a.requestMoreLanguageCompletions(document, menu.Prefix())
}

// languageCompletionIndex finds which of items the one at index of shown is.
// shown keeps the order of those alike, as one name of two modules.
func languageCompletionIndex(items, shown []editor.Completion, index int) int {
	if index < 0 || index >= len(shown) {
		return -1
	}
	same := func(x, y editor.Completion) bool {
		return x.Label == y.Label && x.FilterText == y.FilterText
	}
	skip := 0
	for _, item := range shown[:index] {
		if same(item, shown[index]) {
			skip++
		}
	}
	for i, item := range items {
		if same(item, shown[index]) {
			if skip == 0 {
				return i
			}
			skip--
		}
	}
	return -1
}

func (a *app) chooseLanguageCompletion(document *codeDocument, shown []editor.Completion, index int) {
	list := document.completions
	if list == nil {
		return
	}
	a.followLanguageCompletions(document)
	list.moved = index > 0
	list.selected = languageCompletionIndex(list.items, shown, index)
	if list.selected >= 0 {
		a.resolveLanguageCompletion(document, list, list.selected)
	}
}

func (a *app) requestMoreLanguageCompletions(document *codeDocument, prefix string) {
	list := document.completions
	if list == nil || !list.incomplete || document.state == nil || document.state.Buffer != list.buffer {
		return
	}
	version := list.buffer.Version()
	offset, ok := codeLanguageOffset(document)
	if !ok || version == list.asked {
		return
	}
	list.asked = version
	a.requestLanguageCompletions(document, editor.CompletionRequest{Offset: offset, Prefix: prefix, Version: version})
}

func (a *app) requestLanguageCompletions(document *codeDocument, request editor.CompletionRequest) {
	if codeDocumentIsGo(document) {
		a.requestGoLanguageCompletions(document, request)
	} else {
		a.requestAdditionalLanguageCompletions(document, request)
	}
}

// resolveLanguageCompletion asks the server for the edits that go with a
// completion, once.
func (a *app) resolveLanguageCompletion(document *codeDocument, list *languageCompletions, index int) {
	entry := &list.entries[index]
	if entry.resolved || len(entry.raw) == 0 || list.server.connection == nil || !list.server.valid() {
		return
	}
	if !languageServerAbilitiesOf(list.server.connection).resolveCompletion {
		// Data is only for the server to know the completion again by, so one
		// that sends some resolves it: rust-analyzer does without saying so.
		var value struct {
			Data json.RawMessage `json:"data"`
		}
		if json.Unmarshal(entry.raw, &value) != nil || !languageServerJSONPresent(value.Data) {
			return
		}
	}
	entry.resolved = true
	// The server answers about the text as it has it now.
	list.server.sync()
	version, text := list.buffer.Version(), list.buffer.String()
	list.server.connection.Request("completionItem/resolve", entry.raw, func(raw json.RawMessage, err error) {
		if err != nil {
			return
		}
		edits := parseLanguageServerCompletionEdits(raw, indexLanguageServerLines(text))
		if len(edits) == 0 {
			return
		}
		a.updateChanged(func() bool {
			if document.completions != list || document.state == nil || document.state.Buffer != list.buffer ||
				a.code.documents[document.path] != document || document.readOnly {
				return false
			}
			entry.edits, entry.version = edits, version
			mapped, ok := mapLanguageServerEdits(list.buffer, version, edits)
			if !ok {
				return false
			}
			if list.selected == index && list.accepted(index) {
				// Chosen before the answer came: the import follows it.
				document.completions = nil
				document.state.Buffer.Edit(mapped...)
				return true
			}
			list.items[index].Additional = mapped
			return false
		})
	})
}

// accepted reports whether the completion at index was inserted since the list
// was made: one edit replaced the word, from its start, by the completion's
// text. Typing the same letters does not count.
func (l *languageCompletions) accepted(index int) bool {
	changes, now, ok := l.buffer.ChangesSince(l.version)
	insert := l.entries[index].insert
	if !ok || insert == "" {
		return false
	}
	start := l.start
	for i, group := range changes {
		for _, change := range group {
			if change.OldStart != start || change.OldEnd == change.OldStart && change.NewEnd-change.NewStart < 2 {
				continue
			}
			written, ok := moveLanguageServerEdits(changes[i+1:], []editor.Edit{{Start: change.NewStart, End: change.NewStart + len(insert)}})
			if ok && change.NewEnd-change.NewStart >= len(insert) && written[0].End <= now.Len() &&
				now.Slice(written[0].Start, written[0].End) == insert {
				return true
			}
		}
		moved, ok := moveLanguageServerEdits(changes[i:i+1], []editor.Edit{{Start: start, End: start}})
		if !ok {
			return false
		}
		start = moved[0].Start
	}
	return false
}
