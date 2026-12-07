package app

import (
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"
)

// Rows of buttons are keyboard stops of their own. Every icon button a page
// draws through the shared button helpers is recorded as it is built; buttons
// that sit side by side form a row, and the row is one stop between the panes:
// Tab and Shift+Tab reach it in reading order, Up and Down step between rows and
// panes by where they sit, and Left and Right walk the row and, past its end, go
// on to the row beside it. No page has to say which of its buttons belong
// together.

// TODO(mygo 1.0): ui.Handle is gone: an ui.Element lasts as long as the element; keep it with .Ref(&el)
// buttonRec is one recorded button.
type buttonRec struct {
	handle *ui.Handle
	rect   ui.Rect // where the button sat on the last frame
	seq    int     // its place in the frame's build order, shared with the panes
	// kind separates what shares a row: tabs keep Left and Right for choosing a
	// tab, and an input keeps its own keys, so each is a row of its own and
	// buttons beside it are another.
	kind buttonKind
}

type buttonKind int

const (
	kindButton buttonKind = iota
	kindTab
	kindInput // a check box, switch or choice: keeps its own arrows
	kindField // a one-line text field: keeps Left and Right, gives up Up and Down
	// kindChoice is a row of choices, as a segmented control: Left and Right
	// pick among them, and Up and Down leave it as a field's do.
	kindChoice
)

// buttonRow is a run of recorded buttons side by side: buttons[first..last].
type buttonRow struct {
	first, last int
	rect        ui.Rect
	seq         int
}

// buttonSink is the app whose frame is being built; the UI is built on one
// goroutine, so a package value is enough.
var buttonSink *app

// barMember records a button of the page being built. It does nothing outside a
// page.
func barMember(button ui.Element) {
	if a := buttonSink; a != nil {
		a.recordButton(button)
	}
}

// keyboardBar draws a row of buttons. Rows are found from the buttons
// themselves, so this only builds the row.
func (a *app) keyboardBar(id string, row ui.Element, body func()) {
	row.Children(body)
}

// navButton, navPrimaryButton and navButtonBase are the page's button
// constructors: every button built through them is a keyboard stop, so no page
// has to remember to register its buttons.
func navButton(label string) ui.Element { return recordedButton(ui.Button(label)) }

func navPrimaryButton(label string) ui.Element {
	return recordedButton(ui.PrimaryButton(label))
}

func navButtonBase() ui.Element { return recordedButton(ui.ButtonBase()) }

func recordedButton(button ui.Element) ui.Element {
	barMember(button)
	return button
}

// insideListPane reports whether a button sits in the body of a list, where the
// per-row action buttons are reached through the row, not as stops of their own.
func (a *app) insideListPane(r ui.Rect) bool {
	cx, cy := r.X+r.W/2, r.Y+r.H/2
	for id := range a.listPaneIDs {
		p, ok := a.keyboardRectsPrev[id]
		if ok && cx >= p.X && cx <= p.X+p.W && cy >= p.Y && cy <= p.Y+p.H {
			return true
		}
	}
	return false
}

// barTab records a tab of a tab strip as a keyboard stop. The buttons inside the
// tab (its close button) belong to it and are not stops of their own.
func barTab(tab ui.Element) {
	if a := buttonSink; a != nil {
		a.recordButtonKind(tab, kindTab)
	}
}

func (a *app) recordButton(el ui.Element) { a.recordButtonKind(el, kindButton) }

func (a *app) insideTab(r ui.Rect) bool {
	cx, cy := r.X+r.W/2, r.Y+r.H/2
	for _, b := range a.buttons {
		if b.kind == kindTab && cx >= b.rect.X && cx <= b.rect.X+b.rect.W && cy >= b.rect.Y && cy <= b.rect.Y+b.rect.H {
			return true
		}
	}
	return false
}

func (a *app) recordButtonKind(el ui.Element, kind buttonKind) {
	a.lastRecorded = -1
	if a.buttonSuppress > 0 {
		return
	}
	// A dialog owns the keyboard; its buttons keep the toolkit's own Tab order.
	if a.modalOpenExceptDiffFullscreen() {
		return
	}
	// An element cannot be kept past its build pass, so a control drawn twice
	// is told apart by where it sits. A control with no size yet (its first
	// frame) has no place to tell it by and is not deduplicated.
	bounds := el.LayoutBounds()
	if bounds.W > 0 && bounds.H > 0 {
		if a.buttonSeen == nil {
			a.buttonSeen = map[ui.Rect]bool{}
		}
		if a.buttonSeen[bounds] {
			return
		}
		a.buttonSeen[bounds] = true
	}
	if a.insideListPane(el.LayoutBounds()) {
		return
	}
	if kind == kindButton && a.insideTab(el.LayoutBounds()) {
		return
	}
	i := len(a.buttons)
	for len(a.buttonHandles) <= i {
		// TODO(mygo 1.0): ui.Handle is gone: an ui.Element lasts as long as the element; keep it with .Ref(&el)
		a.buttonHandles = append(a.buttonHandles, &ui.Handle{})
	}
	handle := a.buttonHandles[i]
	// TODO(mygo 1.0): Bind is gone: keep the element with .Ref(&el)
	el.Bind(handle)
	a.keyboardSeq++
	a.buttons = append(a.buttons, buttonRec{handle: handle, rect: el.LayoutBounds(), seq: a.keyboardSeq, kind: kind})
	a.lastRecorded = i
	a.ringKeyboardFocus(el, kind)
	a.registerButtonKeys(el, i)
}

// ringKeyboardFocus draws the focus ring on a button the arrows or Tab moved
// the focus to. Those moves go through Handle.Focus, which does not turn on
// MyGo's focus-visible state after a click, so without this the button that
// has the focus looks no different from its neighbours. Panes ring
// themselves the same way (keyboardPane). Fields show their own caret.
func (a *app) ringKeyboardFocus(el ui.Element, kind buttonKind) {
	if kind == kindInput || kind == kindField || !a.keyboardFocusVisible || !el.Focused() || el.FocusVisible() {
		return
	}
	// Inside the edge: the theme's ring lies just outside it, which a tab
	// strip or a scroll area around the button would cut off.
	el.DrawOver(func(p *ui.Painter, r ui.Rect) {
		t := p.Theme()
		p.Border(r, t.Focus, 2, t.Radius)
	})
}

// rowIndexOf is the row, among those the last frame found, that holds button i.
func (a *app) rowIndexOf(i int) int {
	return slices.IndexFunc(a.buttonRows, func(r buttonRow) bool { return i >= r.first && i <= r.last })
}

func rowKey(row int) string { return "row:" + strconv.Itoa(row) }

func parseRowKey(key string) (int, bool) {
	rest, ok := strings.CutPrefix(key, "row:")
	if !ok {
		return 0, false
	}
	n, err := strconv.Atoi(rest)
	return n, err == nil
}

// rowRects are the rows' places, keyed for keyboardNeighbour, with the panes'.
func (a *app) rowRects(panes map[string]ui.Rect) map[string]ui.Rect {
	all := make(map[string]ui.Rect, len(panes)+len(a.buttonRows))
	for id, r := range panes {
		all[id] = r
	}
	for i, r := range a.buttonRows {
		all[rowKey(i)] = r.rect
	}
	return all
}

func (a *app) registerButtonKeys(el ui.Element, i int) {
	row := a.rowIndexOf(i)
	if row < 0 {
		return
	}
	switch a.buttons[i].kind {
	case kindInput, kindField, kindChoice:
		a.registerInputKeys(el, i, row)
		return
	}
	span := a.buttonRows[row]
	key := rowKey(row)
	arrow := func(k ui.Key, name string, run func()) {
		a.onElementShortcut(el, 0, k, shortcut("bar/"+strings.ToLower(name), name, tr("Move between buttons and panels")), run)
	}
	// Left and Right walk the row; past its ends, and Up and Down, go on to
	// the region that way (regionMove).
	if i > span.first || a.hasReturn(i) || a.canRegionMove(key, -1, 0) {
		arrow(ui.KeyLeft, "Left", func() { a.buttonMove(i, -1) })
	}
	if i < span.last || a.canRegionMove(key, 1, 0) {
		arrow(ui.KeyRight, "Right", func() { a.buttonMove(i, 1) })
	}
	if vertical := a.buttonVerticalHook; vertical != nil {
		// The row belongs to a list's chosen item: Up and Down choose
		// another item, as they do on the item itself.
		arrow(ui.KeyUp, "Up", func() { vertical(-1) })
		arrow(ui.KeyDown, "Down", func() { vertical(1) })
	} else {
		if a.canRegionMove(key, 0, -1) {
			arrow(ui.KeyUp, "Up", func() { a.buttonVertical(i, -1) })
		}
		if a.canRegionMove(key, 0, 1) {
			arrow(ui.KeyDown, "Down", func() { a.buttonVertical(i, 1) })
		}
	}
	if !a.settings.DisableShortcuts {
		// A row is one stop of Tab; the arrows walk its buttons.
		el.OnShortcut(0, ui.KeyTab, func() { a.cycleKeyboardStops(key, 1, false) })
		el.OnShortcut(ui.Shift, ui.KeyTab, func() { a.cycleKeyboardStops(key, -1, false) })
	}
}

// focusButton sends the focus to button i; dir is the way it was going, so a
// button that cannot take the focus is stepped over.
func (a *app) focusButton(i, dir int) {
	a.keyboardFocusVisible = true
	a.keyboardFocus = "btn:" + strconv.Itoa(i)
	a.buttonVerify, a.buttonDir, a.buttonWait = i, dir, 1
	a.buttonStop, a.buttonVert = false, 0
}

// buttonMove walks a row, and past its end goes on to the row beside it.
// hasReturn reports whether button i is the first action of a row that Left
// goes back to (a recent repository's actions, back to the repository).
func (a *app) hasReturn(i int) bool {
	_, ok := a.buttonReturnPrev[i]
	return ok
}

func (a *app) buttonMove(i, dir int) {
	if dir < 0 {
		if r, ok := a.buttonReturn[i]; ok {
			a.focusButton(r, -1)
			return
		}
	}
	row := a.rowIndexOf(i)
	if row < 0 {
		return
	}
	span := a.buttonRows[row]
	if next := i + dir; next >= span.first && next <= span.last {
		a.focusButton(next, dir)
		return
	}
	a.regionMove(rowKey(row), float32(dir), 0, i)
}

// buttonVertical moves from a button to the region above or below its row.
func (a *app) buttonVertical(i int, dir float32) {
	if row := a.rowIndexOf(i); row >= 0 {
		a.regionMove(rowKey(row), 0, dir, i)
	}
}

// cycleKeyboardStops is Tab: the panes and the rows of buttons in reading order.
// With skipRows it leaves the rows out, as F6 does.
func (a *app) cycleKeyboardStops(current string, delta int, skipRows bool) {
	type stop struct {
		id  string
		seq int
	}
	var stops []stop
	for _, p := range a.visibleKeyboardPanes() {
		stops = append(stops, stop{p.id, p.seq})
	}
	curSeq := -1
	if n, ok := parseRowKey(current); ok && n < len(a.buttonRows) {
		curSeq = a.buttonRows[n].seq
	}
	if !skipRows {
		for i, r := range a.buttonRows {
			// Every row is a stop, a lone button included: nothing is left to
			// the arrows alone.
			stops = append(stops, stop{rowKey(i), r.seq})
		}
	}
	if len(stops) == 0 {
		return
	}
	sort.SliceStable(stops, func(i, j int) bool { return stops[i].seq < stops[j].seq })
	at := -1
	if curSeq >= 0 {
		// A row F6 started from sits between two panes: the stop before it, going
		// back, or after it, going on.
		for i, s := range stops {
			if s.seq <= curSeq {
				at = i
			}
		}
		if delta < 0 && (at < 0 || stops[at].seq != curSeq) {
			// The row is not a stop itself: going back lands on the stop before it.
			at++
		}
	} else {
		at = slices.IndexFunc(stops, func(s stop) bool { return s.id == current })
		if at < 0 {
			at = 0
			if delta > 0 {
				at = -1
			}
		}
	}
	next := (at + delta + len(stops)) % len(stops)
	target := stops[next].id
	if n, ok := parseRowKey(target); ok {
		a.focusButton(a.rowEntryButton(n, delta), delta)
		// A row of buttons that cannot take the focus (all disabled) is passed
		// over: settleButtonFocus goes on to the next stop.
		a.buttonStop = true
		return
	}
	a.keyboardFocusVisible = true
	a.keyboardFocus = target
}

// computeButtonRows groups the frame's buttons into rows: buttons that were
// built one after another with nothing between them, and sit on one line.
func (a *app) computeButtonRows() {
	a.buttonRows = a.buttonRows[:0]
	// The rows index the buttons of this frame. The next frame rebuilds the
	// buttons while key presses still go by these rows, so the rows keep the
	// places of their own buttons (rowButtonRect).
	a.rowButtonRects = a.rowButtonRects[:0]
	for _, b := range a.buttons {
		a.rowButtonRects = append(a.rowButtonRects, b.rect)
	}
	cur := -1
	for i, b := range a.buttons {
		if b.rect.W <= 0 || b.rect.H <= 0 {
			cur = -1
			continue
		}
		if cur >= 0 {
			row := &a.buttonRows[cur]
			prev := a.buttons[i-1]
			sameLine := min(b.rect.Y+b.rect.H, row.rect.Y+row.rect.H)-max(b.rect.Y, row.rect.Y) > min(b.rect.H, row.rect.H)/2
			if prev.rect.W > 0 && b.seq == prev.seq+1 && sameLine && b.kind == prev.kind && b.kind != kindInput && b.kind != kindField && b.kind != kindChoice {
				row.last = i
				row.rect = unionRect(row.rect, b.rect)
				continue
			}
		}
		a.buttonRows = append(a.buttonRows, buttonRow{first: i, last: i, rect: b.rect, seq: b.seq})
		cur = len(a.buttonRows) - 1
	}
	// A lone stop that stands for an area, as a list's chosen item for the
	// whole list, is a region that size.
	for n, r := range a.buttonRows {
		if area, ok := a.buttonArea[r.first]; ok && r.first == r.last && area.W > 0 {
			a.buttonRows[n].rect = area
		}
	}
}

// rowButtonRect is where button i of the rows (buttonRows) sat; zero for an
// index the rows do not hold.
func (a *app) rowButtonRect(i int) ui.Rect {
	if i < 0 || i >= len(a.rowButtonRects) {
		return ui.Rect{}
	}
	return a.rowButtonRects[i]
}

func unionRect(a, b ui.Rect) ui.Rect {
	x0, y0 := min(a.X, b.X), min(a.Y, b.Y)
	x1, y1 := max(a.X+a.W, b.X+b.W), max(a.Y+a.H, b.Y+b.H)
	return ui.Rect{X: x0, Y: y0, W: x1 - x0, H: y1 - y0}
}

// settleButtonFocus runs at the end of a frame: it puts the focus on the button
// a move asked for, and steps over one that could not take it.
func (a *app) settleButtonFocus() bool {
	if rest, ok := strings.CutPrefix(a.keyboardFocus, "btn:"); ok {
		a.keyboardFocus = ""
		if i, err := strconv.Atoi(rest); err == nil && i >= 0 && i < len(a.buttons) {
			a.buttons[i].handle.Focus()
			return true
		}
		return false
	}
	if a.buttonVerify < 0 || a.buttonVerify >= len(a.buttons) {
		a.buttonVerify, a.buttonSkips = -1, 0
		return false
	}
	if a.buttonWait > 0 {
		a.buttonWait--
		return false
	}
	i := a.buttonVerify
	if a.buttons[i].handle.FocusWithin() {
		a.buttonVerify = -1
		return false
	}
	if a.buttonDir == 0 {
		// Moving up or down: if nothing in the row took the focus, go on to the
		// row beyond it.
		a.buttonVerify = -1
		row, vert := a.rowIndexOf(i), a.buttonVert
		if row >= 0 && vert != 0 && a.buttonSkips < len(a.buttonRows) {
			a.buttonSkips++
			if next := a.regionTarget(rowKey(row), 0, float32(vert)); next != "" {
				a.regionEnter(next, ui.Rect{X: a.buttonX}, 0, float32(vert))
			}
		}
		return false
	}
	row := a.rowIndexOf(i)
	next := i + a.buttonDir
	if row < 0 || next < a.buttonRows[row].first || next > a.buttonRows[row].last {
		a.buttonVerify = -1
		if row >= 0 && a.buttonStop && a.buttonSkips < len(a.buttonRows) {
			a.buttonSkips++
			a.cycleKeyboardStops(rowKey(row), a.buttonDir, false)
		}
		return false
	}
	stop := a.buttonStop
	a.focusButton(next, a.buttonDir)
	a.buttonStop = stop
	return false
}

var _ = fmt.Sprint

// recordedInput makes a field, a check box, a switch or a choice a keyboard
// stop. It keeps the control's own keys; it only puts it in Tab's order.
func recordedInput(e ui.Element) ui.Element {
	if a := buttonSink; a != nil {
		a.recordButtonKind(e, kindInput)
	}
	return e
}

// recordedChoice is recordedInput for a side-by-side choice of n, as a
// segmented control whose chosen index is *selected: Left and Right pick the
// one before or after, and Up and Down leave it for the row or panel above or
// below, so the buttons above it can be reached. The arrows and Tab focus the
// control as a whole, where its own segments would not take Left and Right.
func recordedChoice(e ui.Element, selected *int, n int) ui.Element {
	if a := buttonSink; a != nil {
		a.recordButtonKind(e, kindChoice)
		if a.lastRecorded >= 0 && selected != nil && n > 1 {
			pick := func(delta int) func() {
				return func() { *selected = (*selected + delta + n) % n }
			}
			a.onElementShortcut(e, 0, ui.KeyLeft, shortcut("choice/previous", "Left", tr("Choose the previous option")), pick(-1))
			a.onElementShortcut(e, 0, ui.KeyRight, shortcut("choice/next", "Right", tr("Choose the next option")), pick(1))
		}
	}
	return e
}

// recordedField is recordedInput for a one-line text field, which also lets Up
// and Down leave it for the row or panel above or below.
func recordedField(e ui.Element) ui.Element {
	if a := buttonSink; a != nil {
		a.recordButtonKind(e, kindField)
	}
	return e
}

// registerInputKeys gives a field Tab and Shift+Tab in the page's order, and a
// one-line field Up and Down; everything else a field does with the arrows stays
// with it.
func (a *app) registerInputKeys(el ui.Element, i, row int) {
	if a.settings.DisableShortcuts && a.buttons[i].kind == kindInput {
		return
	}
	key := rowKey(row)
	if !a.settings.DisableShortcuts {
		el.OnShortcut(0, ui.KeyTab, func() { a.cycleKeyboardStops(key, 1, false) })
		el.OnShortcut(ui.Shift, ui.KeyTab, func() { a.cycleKeyboardStops(key, -1, false) })
	}
	if kind := a.buttons[i].kind; kind != kindField && kind != kindChoice {
		return
	}
	if a.canRegionMove(key, 0, -1) {
		a.onElementShortcut(el, 0, ui.KeyUp, shortcut("field/up", "Up", tr("Move up out of the field")), func() { a.buttonVertical(i, -1) })
	}
	if a.canRegionMove(key, 0, 1) {
		a.onElementShortcut(el, 0, ui.KeyDown, shortcut("field/down", "Down", tr("Move down out of the field")), func() { a.buttonVertical(i, 1) })
	}
}

// focusNearestToClick runs after a click that left no stop focused (a click on
// plain space): the stop nearest to the click takes the focus, so Tab and
// Shift+Tab go on from there rather than from the start of the page.
func (a *app) focusNearestToClick() {
	// A press on text the user can select leaves the focus on it: moved to a
	// stop nearby, Copy would no longer be the selection's. A press that opened
	// a menu or a popover leaves the focus in it, as it took it: moved to a
	// stop nearby, the menu's keys would go to that stop, and so would the
	// keys typed after Escape closed it.
	c := ui.Current()
	if c.FocusTakesText() || c.FocusSelectsText() || c.FocusInOverlay() || a.keyboardFocus != "" || a.modalOpen() {
		return
	}
	for _, p := range a.visibleKeyboardPanes() {
		if p.handle.FocusWithin() {
			return
		}
	}
	for _, b := range a.buttons {
		if b.handle.FocusWithin() {
			return
		}
	}
	best, bestScore := "", float32(0)
	for id, r := range a.regionRects() {
		dx := max(r.X-a.clickX, 0, a.clickX-(r.X+r.W))
		dy := max(r.Y-a.clickY, 0, a.clickY-(r.Y+r.H))
		score := dx*dx + dy*dy
		if dx == 0 && dy == 0 {
			// Inside: the smallest stop around the point is the nearest.
			score = -1 / (r.W*r.H + 1)
		}
		if best == "" || score < bestScore {
			best, bestScore = id, score
		}
	}
	if best != "" {
		a.regionEnter(best, ui.Rect{X: a.clickX, Y: a.clickY}, 0, 1)
		a.buttonVert = 0
	}
}

// observeClicks makes a page's root box note where the pointer goes down, so Tab
// can start from the place the user clicked. It changes nothing else about the box.
func (a *app) observeClicks(root ui.Element) ui.Element {
	if r := root.LayoutBounds(); r.W > 0 {
		a.rootX, a.rootY = r.X, r.Y
	}
	if a.regionOverlay {
		root = root.DrawOver(a.drawRegionOverlay)
	}
	return root.ObserveInput(func(ev ui.InputEvent) {
		switch ev.Kind {
		case ui.InputPointerDown:
			a.clickPending, a.clickX, a.clickY = true, ev.X+a.rootX, ev.Y+a.rootY
			// A click is not a keyboard move: the button it focuses shows
			// no ring until the keyboard moves the focus again.
			a.keyboardFocusVisible = false
		case ui.InputKeyDown:
			if ev.Key != ui.KeyTab {
				a.clickPending = false
			}
		}
	})
}
