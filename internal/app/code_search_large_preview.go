package app

import (
	"fmt"
	"strings"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Preview from disk even for minified JSON. Never register a partial view as
// a document, an autosave candidate, or a replacement target.
func readLargePreview(root string, m workspaceSearchMatch) (before, hit, after string, err error) {
	loc := m.large
	f, err := openLargeSource(root, m.Path)
	if err != nil {
		return "", "", "", err
	}
	defer f.Close()
	stable := func() bool { info, err := f.Stat(); return err == nil && largeStamp(info) == loc.stamp }
	if !stable() {
		return "", "", "", errLargeChanged
	}
	const contextBytes = 1024
	start := max(int64(0), loc.offset-contextBytes)
	end := min(loc.stamp.Size, loc.offset+int64(min(loc.length, 512))+contextBytes)
	buf := make([]byte, end-start)
	if _, err = f.ReadAt(buf, start); err != nil || !stable() {
		return "", "", "", errLargeChanged
	}
	i := int(loc.offset - start)
	j := i + min(loc.length, 512)
	for j > i && j < len(buf) && !utf8.RuneStart(buf[j]) {
		j--
	}
	before, hit, after = string(buf[:i]), string(buf[i:j]), string(buf[j:])
	if j-i < loc.length {
		hit += "…"
		after = ""
	}
	if lines := strings.Split(before, "\n"); len(lines) > 4 {
		before = strings.Join(lines[len(lines)-4:], "\n")
	}
	if lines := strings.Split(after, "\n"); len(lines) > 4 {
		after = strings.Join(lines[:4], "\n")
	}
	if hit == "" {
		hit = "│"
	}
	return strings.ToValidUTF8(before, "�"), strings.ToValidUTF8(hit, "�"), strings.ToValidUTF8(after, "�"), nil
}

func (a *app) previewLargeSearchMatch(m workspaceSearchMatch) {
	root, token := a.snapshot.Root, a.code.searchToken
	seq := a.code.largePreviewToken
	go func() {
		defer a.recoverBackground()
		resolved, err := resolvedCodeSearchIndexRoot(root)
		var before, hit, after string
		if err == nil {
			before, hit, after, err = readLargePreview(resolved, m)
		}
		a.updateChanged(func() bool {
			if a.snapshot.Root != root || token != a.code.searchToken || seq != a.code.largePreviewToken {
				return false
			}
			if err != nil {
				a.notify("warning", tr("Large file changed. Search again."), safeError(err))
				return true
			}
			a.askConfirm(confirmRequest{title: "Large file preview (read-only)", message: fmt.Sprintf("%s · %d:%d", m.Path, m.Line, m.Column), informational: true, confirmLabel: "OK", icon: searchIcon, fields: func() {
				ui.ScrollView().Style(s.Width(s.Fill), s.MaxHeight(320), s.MinHeight(0)).Children(func() {
					ui.RichText(func() {
						ui.Text(before)
						ui.Text(hit).Style(s.FontWeight(s.Bold), s.TextColor(s.Palette.Accent))
						ui.Text(after)
					}).Style(s.Width(s.Fill))
				})
			}})
			return true
		})
	}()
}
