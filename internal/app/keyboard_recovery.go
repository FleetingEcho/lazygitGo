package app

// registerPaneRecoveryKeys lets Right and Left work when the focus sits on
// nothing that uses them: after a click on blank space, or on the toolbar or
// status bar. Right enters the page and Left returns to the sidebar. A pane that
// has its own use for the arrows takes the key first, so this only answers for
// the rest.
func (a *app) registerPaneRecoveryKeys() {
	// uiport: stub. Original: git show a64f6cf:internal/app/keyboard_recovery.go
}
