package flit

import (
	"strings"
	"unicode/utf8"
)

// ReadLargePreview returns the text around a match in a large file.
//
// Preview from disk even for minified JSON. Never register a partial view as
// a document, an autosave candidate, or a replacement target.
func ReadLargePreview(root string, m Match) (before, hit, after string, err error) {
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
