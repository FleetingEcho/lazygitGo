package hooks

import (
	"strconv"
	"strings"
)

// Template is a new hook of a kind, ready to save: its name, a severity that
// suits it, and the parameters it comes with.
func Template(kind Kind) Hook {
	h := Hook{Kind: kind, Event: EventPrePush, Enabled: true, Severity: Warn}
	switch kind {
	case KindAuthors:
		h.Name = "Show authors and co-authors"
		h.Params = map[string]string{ParamForeignOnly: "false"}
	case KindIdentity:
		h.Name = "Commits under another email"
		h.Params = map[string]string{ParamAllow: ""}
	case KindProtected:
		h.Name = "Protected branches"
		h.Severity = Block
		h.Params = map[string]string{ParamPatterns: DefaultProtected, ParamForceOnly: "false"}
	case KindWIP:
		h.Name = "Unfinished commits"
		h.Params = map[string]string{ParamWords: DefaultWords}
	case KindMessage:
		h.Name = "Commit message format"
		h.Params = map[string]string{ParamRegex: DefaultRegex, ParamMaxSubject: "0"}
	case KindCount:
		h.Name = "Large pushes"
		h.Params = map[string]string{ParamMax: strconv.Itoa(DefaultMaxCommits)}
	case KindBehind:
		h.Name = "Remote has newer commits"
	case KindSecrets:
		h.Name = "Keys and tokens in the changes"
		h.Severity = Block
	case KindCommand:
		h.Name = "My command"
		h.Timeout = DefaultCommandTime
	}
	return h
}

// Defaults are the hooks a new installation has: the author check is on, and
// every other built-in is there to be turned on.
func Defaults() []Hook {
	var list []Hook
	for _, kind := range Kinds {
		if kind == KindCommand {
			continue
		}
		h := Template(kind)
		h.ID = "builtin-" + string(kind)
		h.Enabled = kind == KindAuthors
		list = append(list, h)
	}
	return list
}

// Normalize makes a stored list safe to run: unknown kinds and events are
// dropped, every hook has a unique id, a severity, and sane limits. A nil list
// stays nil, which is how the defaults are told from a list the user emptied.
func Normalize(list []Hook) []Hook {
	if list == nil {
		return nil
	}
	out := make([]Hook, 0, len(list))
	seen := map[string]bool{}
	for _, h := range list {
		if !h.Kind.Valid() || (h.Event != "" && h.Event != EventPrePush) {
			continue
		}
		h.Event = EventPrePush
		h.Name = strings.TrimSpace(h.Name)
		if h.Name == "" {
			h.Name = Template(h.Kind).Name
		}
		if !h.Severity.Valid() {
			h.Severity = Warn
		}
		h.Branches, h.Remotes = trimmed(h.Branches), trimmed(h.Remotes)
		if h.Kind == KindCommand {
			h.Command = strings.TrimSpace(h.Command)
			if h.Timeout <= 0 {
				h.Timeout = DefaultCommandTime
			}
			h.Timeout = min(h.Timeout, MaxCommandTime)
		} else {
			h.Command, h.Timeout = "", 0
		}
		if len(h.Params) == 0 {
			h.Params = nil
		}
		if h.ID == "" || seen[h.ID] {
			h.ID = NewID(seen)
		}
		seen[h.ID] = true
		out = append(out, h)
	}
	return out
}

func trimmed(list []string) []string {
	var out []string
	for _, item := range list {
		if item = strings.TrimSpace(item); item != "" {
			out = append(out, item)
		}
	}
	return out
}

// NewID is an id no hook in taken has.
func NewID(taken map[string]bool) string {
	for n := len(taken) + 1; ; n++ {
		id := "hook-" + strconv.Itoa(n)
		if !taken[id] {
			return id
		}
	}
}

// UniqueName is name, or name with a number after it when another hook has it.
func UniqueName(list []Hook, name string, skip int) string {
	taken := func(candidate string) bool {
		for i, h := range list {
			if i != skip && strings.EqualFold(h.Name, candidate) {
				return true
			}
		}
		return false
	}
	if !taken(name) {
		return name
	}
	for n := 2; ; n++ {
		if candidate := name + " " + strconv.Itoa(n); !taken(candidate) {
			return candidate
		}
	}
}
