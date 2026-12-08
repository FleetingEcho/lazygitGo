package app

import (
	"slices"

	"github.com/egoist/mygo/ui"
)

// Every button, field and choice made through the helpers here is a keyboard
// stop. Elements last, so a stop is recorded as it is made and dropped with the
// component that made it; rows and reading order are worked out from where the
// stops sit when a key is pressed (keyboard_bars.go).

// keyStop is one recorded control.
type keyStop struct {
	el     ui.Element
	kind   buttonKind
	window *ui.Context
}

var keyStops []*keyStop

// recordStop records el as a stop of the given kind. Recording an element again
// changes its kind.
func recordStop(el ui.Element, kind buttonKind) ui.Element {
	window := ui.Current()
	for _, stop := range keyStops {
		if stop.window == window && stop.el == el {
			stop.kind = kind
			return el
		}
	}
	stop := &keyStop{el: el, kind: kind, window: window}
	keyStops = append(keyStops, stop)
	ui.OnCleanup(func() {
		keyStops = slices.DeleteFunc(keyStops, func(s *keyStop) bool { return s == stop })
	})
	return el
}

// barMember records a button of the page being made.
func barMember(button ui.Element) { recordStop(button, kindButton) }

// barTab records a tab of a tab strip.
func barTab(tab ui.Element) { recordStop(tab, kindTab) }

// navButton, navPrimaryButton and navButtonBase are the page's button
// constructors: every button made through them is a keyboard stop.
func navButton(label string) ui.Element { return recordedButton(ui.Button(label)) }

func navPrimaryButton(label string) ui.Element { return recordedButton(ui.PrimaryButton(label)) }

func navButtonBase() ui.Element { return recordedButton(ui.ButtonBase()) }

func recordedButton(button ui.Element) ui.Element { return recordStop(button, kindButton) }

// recordedInput makes a field, a check box, a switch or a choice a keyboard
// stop that keeps its own keys.
func recordedInput(e ui.Element) ui.Element { return recordStop(e, kindInput) }

// recordedField is recordedInput for a one-line text field. Call the input's own
// methods before it, as it returns a plain element.
func recordedField(e ui.Element) ui.Element { return recordStop(e, kindField) }

// recordedChoice is recordedInput for a side-by-side choice of n, as a
// segmented control whose chosen index is *selected: Left and Right pick the
// one before or after.
func recordedChoice(e ui.Element, selected *int, n int) ui.Element {
	recordStop(e, kindChoice)
	if selected != nil && n > 1 {
		e.OnKey(func(event ui.KeyEvent) bool {
			delta := 0
			switch {
			case event.Mods != 0:
			case event.Key == ui.KeyLeft:
				delta = -1
			case event.Key == ui.KeyRight:
				delta = 1
			}
			if delta == 0 {
				return false
			}
			*selected = (*selected + delta + n) % n
			redraw()
			return true
		})
	}
	return e
}
