package app

import (
	"path/filepath"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *app) codeView() {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_code.go
}

func (a *app) codeSidebar() {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_code.go
}

func (a *app) codeFileExplorer() {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_code.go
}

// codeRepositoryRootRow makes the opened workspace root a real creation and
// drop target. A nested workspace has no ancestor rows outside that root.
func (a *app) codeRepositoryRootRow(theme *ui.Theme) {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_code.go
}

// codeWorkspaceFolderButton keeps the current workspace in the compact header.
// Editing lives in a dialog so navigation cannot change the path accidentally.
func (a *app) codeWorkspaceFolderButton() {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_code.go
}

func (a *app) codeEditorActionsButton() {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_code.go
}

func (a *app) codeSearchSidebar() {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_code.go
}

func (a *app) codeSearchOptionButton(text, label string, active *bool) {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_code.go
}

func (a *app) codeSearchToggleButton(text, label string, active *bool, rerun bool) {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_code.go
}

func codeSearchResultFileCount(matches []workspaceSearchMatch) int {
	files := make(map[string]struct{})
	for _, match := range matches {
		files[match.Path] = struct{}{}
	}
	return len(files)
}

func (a *app) codeSearchFileRow(row ui.ListRow, item codeSearchRow) {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_code.go
}

func (a *app) codeSearchMatchRow(row ui.ListRow, match workspaceSearchMatch) {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_code.go
}

func codeSearchHighlightSpans(text, query string, caseSensitive bool, theme *ui.Theme) []ui.Span {
	return codeSearchMatchHighlightSpans(text, workspaceSearchOptions{Query: query, CaseSensitive: caseSensitive}, theme)
}

func codeSearchMatchHighlightSpans(text string, options workspaceSearchOptions, theme *ui.Theme) []ui.Span {
	return codeSearchMatchHighlightSpansAt(text, options, theme, -1)
}

// codeSearchMatchHighlightSpansAt distinguishes repeated matches on one line.
// The fallback retains highlighting for synthetic rows and truncated snippets
// whose original source column cannot be mapped directly into the display text.
func codeSearchMatchHighlightSpansAt(text string, options workspaceSearchOptions, theme *ui.Theme, column int) []ui.Span {
	start, end := -1, -1
	if column >= 0 && column <= len(text) {
		start, end = workspaceSearchRangeWithOptions(text[column:], options)
		if start >= 0 {
			start += column
			end += column
		}
	}
	if start < 0 {
		start, end = workspaceSearchRangeWithOptions(text, options)
	}
	if start < 0 {
		return []ui.Span{{Text: text}}
	}
	spans := make([]ui.Span, 0, 3)
	if start > 0 {
		spans = append(spans, ui.Span{Text: text[:start]})
	}
	spans = append(spans, ui.Span{Text: text[start:end], Style: s.Background(theme.Warning.Alpha(0.38))})
	if end < len(text) {
		spans = append(spans, ui.Span{Text: text[end:]})
	}
	return spans
}

type codeLanguageServerStatus struct {
	id         string
	name       string
	custom     bool
	running    bool
	starting   bool
	analyzing  bool
	missing    bool
	installing bool
	failed     bool
	stopped    bool
	detail     string
}

// codeLanguageServerStatuses includes every live workspace server, not just
// the one associated with the active extension. Profile order keeps the hover
// panel stable as documents open and close.
func (a *app) codeLanguageServerStatuses() []codeLanguageServerStatus {
	statuses := make([]codeLanguageServerStatus, 0, len(a.lsp.additional)+1)
	for _, profile := range languageServerProfilesWithSettings(a.settings.LanguageServers) {
		status := codeLanguageServerStatus{id: profile.ID, name: profile.Name, custom: profile.Custom,
			installing: a.lsp.installing[profile.ID]}
		if profile.ID == goLanguageServerID {
			status.running = a.lsp.goServer != nil
			status.starting = a.lsp.goStarting
			status.missing = a.lsp.goMissing
			status.failed = a.lsp.goError != ""
			status.detail = a.lsp.goError
		} else if server := a.lsp.additional[profile.ID]; server != nil {
			status.running = server.connection != nil
			status.starting = server.starting
			status.analyzing = server.analyzing
			status.missing = server.missing
			status.failed = server.error != ""
			status.detail = server.error
			if status.detail == "" {
				status.detail = server.statusDetail
			}
		} else {
			continue
		}
		status.stopped = a.lsp.stopped[profile.ID] && !status.running
		if status.running || status.starting || status.installing || status.missing || status.failed || status.stopped {
			statuses = append(statuses, status)
		}
	}
	return statuses
}

// codeLanguageServerPresentationChanged compares the status data used by the
// Code toolbar and its popover. Internal progress details that leave that
// presentation unchanged do not need a whole-window frame.
func (a *app) codeLanguageServerPresentationChanged(before []codeLanguageServerStatus) bool {
	return a.workspaceTab == sectionCode && !slices.Equal(before, a.codeLanguageServerStatuses())
}

// codeLanguageServersButton keeps the document path readable. The persistent
// control is just an online-style status icon; names and errors belong to its
// hover panel rather than consuming the editor toolbar on every frame.
func (a *app) codeLanguageServersButton() {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_code.go
}

func (a *app) codeEditorPane() {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_code.go
}

// codeBlameButton switches between the selected-line annotation and a full
// file blame gutter. The selected-line annotation stays visible in both modes.
func (a *app) codeBlameButton(document *codeDocument) {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_code.go
}

func (a *app) codeTabs() {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_code.go
}

func (a *app) codeEmptyEditor() {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_code.go
}

func (a *app) codeDocumentView(document *codeDocument) {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_code.go
}

func (a *app) codeStickySymbolHeader(document *codeDocument) {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_code.go
}

func (a *app) codeMinimap(document *codeDocument) {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_code.go
}

func isMDXDocument(name string) bool {
	return strings.EqualFold(filepath.Ext(name), ".mdx")
}

func isMarkdownDocument(name string) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".md", ".markdown", ".mdx":
		return true
	default:
		return false
	}
}

func (a *app) focusCodeQuickOpen() {
	a.code.sidebar = codeSidebarFiles
	a.workspacePaneCollapsed[sectionCode] = false
	a.sectionSearch[sectionCode].Focus()
}

func (a *app) focusCodeSearch() {
	a.code.sidebar = codeSidebarSearch
	a.workspacePaneCollapsed[sectionCode] = false
	a.code.searchFocus.Focus()
}

func (a *app) focusCodeReplace() {
	a.focusCodeSearch()
	a.code.searchReplaceOpen = true
	a.code.searchReplaceFocus.Focus()
}
