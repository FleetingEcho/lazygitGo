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
func (a *app) keyboardBar(c *ui.Context, id string, row ui.Element, body func()) {
	row.Children(body)
}

// navButton, navPrimaryButton and navButtonBase are the page's button
// constructors: every button built through them is a keyboard stop, so no page
// has to remember to register its buttons.
func navButton(c *ui.Context, label string) ui.Element { return recordedButton(ui.Button(c, label)) }

func navPrimaryButton(c *ui.Context, label string) ui.Element {
	return recordedButton(ui.PrimaryButton(c, label))
}

func navButtonBase(c *ui.Context) ui.Element { return recordedButton(ui.ButtonBase(c)) }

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
		a.buttonHandles = append(a.buttonHandles, &ui.Handle{})
	}
	handle := a.buttonHandles[i]
	el.Bind(handle)
	a.keyboardSeq++
	a.buttons = append(a.buttons, buttonRec{handle: handle, rect: el.LayoutBounds(), seq: a.keyboardSeq, kind: kind})
	a.lastRecorded = i
	a.registerButtonKeys(el, i)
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
	case kindInput, kindField:
		a.registerInputKeys(el, i, row)
		return
	}
	span := a.buttonRows[row]
	rects := a.rowRects(a.keyboardRectsPrev)
	key := rowKey(row)
	arrow := func(k ui.Key, name string, run func()) {
		a.onElementShortcut(el, 0, k, shortcut("bar/"+strings.ToLower(name), name, tr("Move between buttons and panels")), run)
	}
	if i > span.first || a.keyboardNeighbourRow(key, -1, rects) != "" || a.hasReturn(i) || a.keyboardNeighbour(key, -1, 0, false, rects) != "" {
		arrow(ui.KeyLeft, "Left", func() { a.buttonMove(i, -1) })
	}
	if i < span.last || a.keyboardNeighbourRow(key, 1, rects) != "" || a.keyboardNeighbour(key, 1, 0, false, rects) != "" {
		arrow(ui.KeyRight, "Right", func() { a.buttonMove(i, 1) })
	}
	if a.keyboardNeighbour(key, 0, -1, true, rects) != "" {
		arrow(ui.KeyUp, "Up", func() { a.buttonVertical(i, -1) })
	}
	if a.keyboardNeighbour(key, 0, 1, true, rects) != "" {
		arrow(ui.KeyDown, "Down", func() { a.buttonVertical(i, 1) })
	}
	if !a.settings.DisableShortcuts {
		// A row is one stop of Tab; the arrows walk its buttons.
		el.OnShortcut(0, ui.KeyTab, func() { a.cycleKeyboardStops(key, 1, false) })
		el.OnShortcut(ui.Shift, ui.KeyTab, func() { a.cycleKeyboardStops(key, -1, false) })
	}
}

// keyboardNeighbourRow is the row beside a row, "" when none.
func (a *app) keyboardNeighbourRow(key string, dx float32, rects map[string]ui.Rect) string {
	if next := a.keyboardNeighbour(key, dx, 0, true, rects); strings.HasPrefix(next, "row:") {
		return next
	}
	return ""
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
	beside := a.keyboardNeighbourRow(rowKey(row), float32(dir), a.rowRects(a.keyboardRects))
	if n, ok := parseRowKey(beside); ok && n < len(a.buttonRows) {
		if dir > 0 {
			a.focusButton(a.buttonRows[n].first, dir)
		} else {
			a.focusButton(a.buttonRows[n].last, dir)
		}
		return
	}
	// Nothing on the same line: go to whatever lies that way, nearest first, so
	// the arrows carry the focus to the next block of the page.
	far := a.keyboardNeighbour(rowKey(row), float32(dir), 0, false, a.rowRects(a.keyboardRects))
	a.enterTarget(far, a.buttons[i].rect.X+a.buttons[i].rect.W/2)
}

// buttonVertical moves from a button to the row or pane above or below it.
func (a *app) buttonVertical(i int, dir float32) {
	row := a.rowIndexOf(i)
	if row < 0 {
		return
	}
	target := a.keyboardNeighbour(rowKey(row), 0, dir, true, a.rowRects(a.keyboardRects))
	x := a.buttons[i].rect.X + a.buttons[i].rect.W/2
	a.enterTarget(target, x)
	if _, isRow := parseRowKey(target); isRow {
		// A row whose buttons cannot take the focus is passed over, the same way.
		a.buttonVert, a.buttonX = int(dir), x
	}
}

// enterTarget puts the focus on a pane, or on the button of a row nearest to x.
func (a *app) enterTarget(target string, x float32) {
	if n, ok := parseRowKey(target); ok && n < len(a.buttonRows) {
		span := a.buttonRows[n]
		best, bestDist := span.first, float32(1e9)
		for j := span.first; j <= span.last; j++ {
			r := a.buttons[j].rect
			d := r.X + r.W/2 - x
			if d < 0 {
				d = -d
			}
			if d < bestDist {
				best, bestDist = j, d
			}
		}
		a.focusButton(best, 0)
		return
	}
	if target != "" {
		a.keyboardFocusVisible = true
		a.keyboardFocus = target
	}
}

// keyboardBarAbove is the row of buttons directly above a pane, "" when none.
func (a *app) keyboardBarAbove(id string) string {
	above := a.keyboardNeighbour(id, 0, -1, true, a.rowRects(a.keyboardRectsPrev))
	if strings.HasPrefix(above, "row:") {
		return above
	}
	return ""
}

// enterRowFromPane moves up from a pane into the row above, onto the button
// beneath the pane's left part, where the pane's own controls are.
func (a *app) enterRowFromPane(pane, row string) {
	n, ok := parseRowKey(row)
	if !ok || n >= len(a.buttonRows) {
		return
	}
	x := a.keyboardRects[pane].X
	span := a.buttonRows[n]
	pick := -1
	for j := span.first; j <= span.last; j++ {
		r := a.buttons[j].rect
		if r.X+r.W/2 >= x {
			pick = j
			break
		}
	}
	if pick < 0 {
		pick = span.last
	}
	a.focusButton(pick, 0)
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
		if delta < 0 {
			a.focusButton(a.buttonRows[n].last, delta)
		} else {
			a.focusButton(a.buttonRows[n].first, delta)
		}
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
			if prev.rect.W > 0 && b.seq == prev.seq+1 && sameLine && b.kind == prev.kind && b.kind != kindInput && b.kind != kindField {
				row.last = i
				row.rect = unionRect(row.rect, b.rect)
				continue
			}
		}
		a.buttonRows = append(a.buttonRows, buttonRow{first: i, last: i, rect: b.rect, seq: b.seq})
		cur = len(a.buttonRows) - 1
	}
}

func unionRect(a, b ui.Rect) ui.Rect {
	x0, y0 := min(a.X, b.X), min(a.Y, b.Y)
	x1, y1 := max(a.X+a.W, b.X+b.W), max(a.Y+a.H, b.Y+b.H)
	return ui.Rect{X: x0, Y: y0, W: x1 - x0, H: y1 - y0}
}

// settleButtonFocus runs at the end of a frame: it puts the focus on the button
// a move asked for, and steps over one that could not take it.
func (a *app) settleButtonFocus(c *ui.Context) bool {
	if rest, ok := strings.CutPrefix(a.keyboardFocus, "btn:"); ok {
		a.keyboardFocus = ""
		if i, err := strconv.Atoi(rest); err == nil && i >= 0 && i < len(a.buttons) {
			a.buttons[i].handle.Focus(c)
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
	if a.buttons[i].handle.FocusWithin(c) {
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
			next := a.keyboardNeighbour(rowKey(row), 0, float32(vert), true, a.rowRects(a.keyboardRects))
			a.enterTarget(next, a.buttonX)
			if _, isRow := parseRowKey(next); isRow {
				a.buttonVert = vert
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

// keyboardNeighbour is the pane or row nearest to from in the direction (dx, dy),
// by where they sat in rects; "" when none lies that way. With sameLane set, a
// candidate must overlap from across the movement, so Left and Right stay on a
// line and Up and Down in a column.
func (a *app) keyboardNeighbour(from string, dx, dy float32, sameLane bool, rects map[string]ui.Rect) string {
	cur, ok := rects[from]
	if !ok || cur.W <= 0 {
		return ""
	}
	cx, cy := cur.X+cur.W/2, cur.Y+cur.H/2
	best, bestScore := "", float32(0)
	for id, r := range rects {
		if id == from || r.W <= 0 || r.H <= 0 {
			continue
		}
		// gap is the room between the two edges that face each other; the
		// nearest wins, and the one more in line with from breaks a tie.
		var gap float32
		switch {
		case dx > 0:
			gap = r.X - (cur.X + cur.W)
		case dx < 0:
			gap = cur.X - (r.X + r.W)
		case dy > 0:
			gap = r.Y - (cur.Y + cur.H)
		default:
			gap = cur.Y - (r.Y + r.H)
		}
		if gap < -1 {
			continue
		}
		overlap := r.Y < cur.Y+cur.H && cur.Y < r.Y+r.H
		across := (r.Y + r.H/2) - cy
		if dy != 0 {
			overlap = r.X < cur.X+cur.W && cur.X < r.X+r.W
			across = (r.X + r.W/2) - cx
		}
		if sameLane && !overlap {
			continue
		}
		if across < 0 {
			across = -across
		}
		score := max(gap, 0)*1000 + across
		if !overlap {
			score += 1e9
		}
		if best == "" || score < bestScore {
			best, bestScore = id, score
		}
	}
	return best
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
	if a.buttons[i].kind != kindField {
		return
	}
	rects := a.rowRects(a.keyboardRectsPrev)
	if a.keyboardNeighbour(key, 0, -1, true, rects) != "" {
		a.onElementShortcut(el, 0, ui.KeyUp, shortcut("field/up", "Up", tr("Move up out of the field")), func() { a.buttonVertical(i, -1) })
	}
	if a.keyboardNeighbour(key, 0, 1, true, rects) != "" {
		a.onElementShortcut(el, 0, ui.KeyDown, shortcut("field/down", "Down", tr("Move down out of the field")), func() { a.buttonVertical(i, 1) })
	}
}

// focusNearestToClick runs after a click that left no stop focused (a click on
// plain space): the stop nearest to the click takes the focus, so Tab and
// Shift+Tab go on from there rather than from the start of the page.
func (a *app) focusNearestToClick(c *ui.Context) {
	if c.FocusTakesText() || a.keyboardFocus != "" || a.modalOpen() {
		return
	}
	for _, p := range a.visibleKeyboardPanes() {
		if p.handle.FocusWithin(c) {
			return
		}
	}
	for _, b := range a.buttons {
		if b.handle.FocusWithin(c) {
			return
		}
	}
	rects := a.rowRects(a.keyboardRects)
	best, bestScore := "", float32(0)
	for id, r := range rects {
		if r.W <= 0 || r.H <= 0 || id == "toolbar" || id == "status" {
			continue
		}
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
		a.enterTarget(best, a.clickX)
	}
}

// observeClicks makes a page's root box note where the pointer goes down, so Tab
// can start from the place the user clicked. It changes nothing else about the box.
func (a *app) observeClicks(root ui.Element) ui.Element {
	if r := root.LayoutBounds(); r.W > 0 {
		a.rootX, a.rootY = r.X, r.Y
	}
	return root.ObserveInput(func(ev ui.InputEvent) {
		switch ev.Kind {
		case ui.InputPointerDown:
			a.clickPending, a.clickX, a.clickY = true, ev.X+a.rootX, ev.Y+a.rootY
		case ui.InputKeyDown:
			if ev.Key != ui.KeyTab {
				a.clickPending = false
			}
		}
	})
}
