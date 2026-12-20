package app

import (
	"regexp"
	"strings"

	"github.com/egoist/mygo/style"
)

var reflogFullHash = regexp.MustCompile(`\b[0-9a-f]{40}\b`)

// reflogParts splits a reflog message such as "checkout: moving from main to
// 0150…" into the operation that wrote it ("checkout") and what it says, with
// full hashes cut to eight characters and a "from A to B" move shown as
// "A → B". A message with no operation in front gives an empty operation.
func reflogParts(subject string) (operation, detail string) {
	head, rest, ok := strings.Cut(subject, ": ")
	if !ok || strings.TrimSpace(head) == "" || len(head) > 60 {
		return "", shortenReflogHashes(subject)
	}
	// "pull --no-edit origin refs/heads/master", "rebase (finish)", "commit (amend)".
	words := strings.Fields(head)
	operation = words[0]
	var args []string
	for _, word := range words[1:] {
		if strings.HasPrefix(word, "-") || strings.HasPrefix(word, "(") {
			continue
		}
		args = append(args, strings.TrimPrefix(word, "refs/heads/"))
	}
	rest = strings.TrimSpace(rest)
	if from, to, ok := strings.Cut(strings.TrimPrefix(rest, "moving from "), " to "); ok && strings.HasPrefix(rest, "moving from ") {
		rest = from + " → " + to
	}
	detail = rest
	if len(args) > 0 {
		detail = strings.Join(args, " ") + " · " + rest
	}
	return operation, shortenReflogHashes(detail)
}

func shortenReflogHashes(text string) string {
	return reflogFullHash.ReplaceAllStringFunc(text, func(hash string) string { return hash[:8] })
}

// reflogTone is the colour a kind of operation is told apart by.
func reflogTone(operation string) style.Color {
	switch operation {
	case "checkout", "branch":
		return wbBranchInk
	case "commit", "amend", "cherry-pick", "merge", "rebase", "revert":
		return style.Palette.Success
	case "pull", "fetch", "push", "clone":
		return style.Palette.Accent
	case "reset", "restore", "stash":
		return style.Palette.Warning
	}
	return style.Palette.TextMuted
}
