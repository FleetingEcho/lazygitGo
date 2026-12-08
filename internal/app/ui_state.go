package app

import "github.com/egoist/mygo/ui"

// lazyScroll is the scroll state kept in a field, made on its first use. Call
// it where the view is made: it makes signals.
func lazyScroll(p **ui.ScrollState) *ui.ScrollState {
	if *p == nil {
		*p = ui.NewScrollState()
	}
	return *p
}

// scrollToTop scrolls a state a view may not have made yet.
func scrollToTop(s *ui.ScrollState) {
	if s != nil {
		s.ScrollTo(0, 0)
	}
}

// uiState is the bridge between the app's plain mutable structs and the
// retained UI. The app and the shell embed it and share one revision signal:
// every binding reads it with track, and whatever changes what is shown calls
// changed. It is nil until a view attaches, so tests of the logic touch no
// signals. Signals belong to the UI thread: call changed only there.
type uiState struct{ rev *ui.Signal[int] }

// attachUI gives the state the window's revision signal, making one for the
// first view. Views call it before they bind anything.
func (u *uiState) attachUI(shared *ui.Signal[int]) *ui.Signal[int] {
	switch {
	case shared != nil:
		u.rev = shared
	case u.rev == nil:
		u.rev = ui.NewSignal(0)
	}
	return u.rev
}

// track makes the binding, memo or effect calling it run again after changed.
func (u *uiState) track() {
	if u != nil && u.rev != nil {
		u.rev.Get()
	}
}

// changed shows what the app's state now says.
func (u *uiState) changed() {
	if u != nil && u.rev != nil {
		u.rev.Set(u.rev.Peek() + 1)
	}
}

// on makes an event handler of fn that shows what it changed.
func (u *uiState) on(fn func()) func() {
	return func() {
		fn()
		u.changed()
	}
}

// view is fn as a property binding: it reads the app's plain state again after
// every change. Use it for text, colours and conditions:
//
//	ui.Text(view(&a.uiState, func() string { return a.title }))
func view[T any](u *uiState, fn func() T) func() T {
	return func() T {
		u.track()
		return fn()
	}
}

// bind is a signal over a plain field, for the widgets that take one. It
// follows the field after changed, and writes the user's edits back and calls
// changed. Call it in a view, not in a binding or a handler.
func bind[T comparable](u *uiState, p *T) *ui.Signal[T] {
	return bindFunc(u, func() T { return *p }, func(v T) { *p = v })
}

// bindFunc is bind over a getter and a setter, as for a field of a value that
// is replaced, or one whose change has work of its own.
func bindFunc[T comparable](u *uiState, get func() T, set func(T)) *ui.Signal[T] {
	signal := ui.NewSignal(ui.Untrack(get))
	ui.Watch(func() T { u.track(); return get() }, func(v, _ T) { signal.Set(v) })
	ui.Watch(signal.Get, func(v, _ T) {
		if get() != v {
			set(v)
			u.changed()
		}
	})
	return signal
}

// uiServices are the window's clipboard and browser, kept for keyboard actions
// and menus that run after the view that made them. The zero value does
// nothing, as in tests of the logic.
type uiServices struct{ context *ui.Context }

// currentServices are the services of the window whose view or handler is
// running.
func currentServices() uiServices { return uiServices{ui.Current()} }

func (s uiServices) WriteClipboard(text string) {
	if s.context != nil {
		s.context.WriteClipboard(text)
	}
}

// Post runs fn on the UI thread, from any goroutine.
func (s uiServices) Post(fn func()) {
	if s.context != nil && fn != nil {
		s.context.Post(fn)
	}
}

func (s uiServices) OpenURL(url string) {
	if s.context != nil {
		s.context.OpenURL(url)
	}
}
