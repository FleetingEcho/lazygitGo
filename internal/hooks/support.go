package hooks

import (
	"regexp"
	"strconv"
	"strings"
)

// List splits a setting typed as a list: commas, semicolons and line breaks
// separate, blanks are dropped.
func List(text string) []string {
	var out []string
	for _, part := range strings.FieldsFunc(text, func(r rune) bool { return r == ',' || r == ';' || r == '\n' || r == '\r' }) {
		if part = strings.TrimSpace(part); part != "" {
			out = append(out, part)
		}
	}
	return out
}

// Int reads a number setting, fallback when it is not one.
func Int(text string, fallback int) int {
	n, err := strconv.Atoi(strings.TrimSpace(text))
	if err != nil || n < 0 {
		return fallback
	}
	return n
}

// Glob matches name against a pattern in which * stands for any run of
// characters, slashes included, and ? for one character.
func Glob(pattern, name string) bool {
	px, nx := 0, 0
	star, mark := -1, 0
	for nx < len(name) {
		switch {
		case px < len(pattern) && (pattern[px] == '?' || pattern[px] == name[nx]):
			px++
			nx++
		case px < len(pattern) && pattern[px] == '*':
			star, mark = px, nx
			px++
		case star >= 0:
			px = star + 1
			mark++
			nx = mark
		default:
			return false
		}
	}
	for px < len(pattern) && pattern[px] == '*' {
		px++
	}
	return px == len(pattern)
}

// MatchAny reports whether name matches one of the patterns.
func MatchAny(patterns []string, name string) bool {
	for _, p := range patterns {
		if Glob(p, name) {
			return true
		}
	}
	return false
}

// MatchAnyFold is MatchAny that ignores case, for addresses.
func MatchAnyFold(patterns []string, name string) bool {
	lower := strings.ToLower(name)
	for _, p := range patterns {
		if Glob(strings.ToLower(p), lower) {
			return true
		}
	}
	return false
}

// secretRule is a shape of text that is a credential.
type secretRule struct {
	name string
	re   *regexp.Regexp
}

var secretRules = []secretRule{
	{"AWS access key", regexp.MustCompile(`\b(AKIA|ASIA)[0-9A-Z]{16}\b`)},
	{"Private key", regexp.MustCompile(`-----BEGIN (RSA |EC |DSA |OPENSSH |PGP |ENCRYPTED )?PRIVATE KEY`)},
	{"GitHub token", regexp.MustCompile(`\bgh[pousr]_[A-Za-z0-9]{36,}\b`)},
	{"Slack token", regexp.MustCompile(`\bxox[abprs]-[A-Za-z0-9-]{10,}`)},
	{"Stripe live key", regexp.MustCompile(`\b[sr]k_live_[0-9a-zA-Z]{20,}`)},
	{"Google API key", regexp.MustCompile(`\bAIza[0-9A-Za-z_-]{35}\b`)},
	{"Hard-coded secret", regexp.MustCompile(`(?i)\b(api[_-]?key|secret|passwd|password|token)\b["']?\s*[:=]\s*["'][^"'\s]{16,}["']`)},
}

// secretHints are cheap tests a line must pass before the patterns are tried:
// nearly every line of code fails them, so the patterns run on few.
func secretHint(line string) bool {
	return strings.Contains(line, "AKIA") || strings.Contains(line, "ASIA") || strings.Contains(line, "PRIVATE KEY") ||
		strings.Contains(line, "gh") || strings.Contains(line, "xox") || strings.Contains(line, "_live_") ||
		strings.Contains(line, "AIza") || strings.Contains(line, "=") || strings.Contains(line, ":")
}

func checkSecrets(_ Hook, f Facts) *Finding {
	if f.Added == "" {
		return nil
	}
	var items []Item
	path := ""
	found := 0
	for _, text := range strings.Split(f.Added, "\n") {
		if strings.HasPrefix(text, "+++ ") {
			path = strings.TrimPrefix(strings.TrimPrefix(text, "+++ "), "b/")
			continue
		}
		if !strings.HasPrefix(text, "+") || len(text) > 2000 || !secretHint(text) {
			continue
		}
		for _, rule := range secretRules {
			if rule.re.MatchString(text) {
				found++
				if len(items) < ItemLimit {
					items = append(items, Item{Primary: path, Extra: rule.name})
				}
				break
			}
		}
	}
	if found == 0 {
		return nil
	}
	return &Finding{Count: found, Items: items, More: max(0, found-len(items))}
}
