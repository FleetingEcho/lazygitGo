// Package hooks is the app's own pre-push checks: what a hook is, the facts a
// push is judged by, and the evaluation of each built-in kind. It reads no
// repository and draws nothing, so a check costs only the loop over the
// commits it was handed. The facts are read once, by the caller, and only as
// far as the enabled hooks ask (see Needs).
package hooks

import (
	"context"
	"regexp"
	"sort"
	"strings"
)

// Event is the moment a hook runs. Only a push has hooks so far.
type Event string

const EventPrePush Event = "pre-push"

// Severity is what a finding does: tell, ask first, or stop.
type Severity string

const (
	// Info shows a notice and lets the push go.
	Info Severity = "info"
	// Warn holds the push for a confirmation.
	Warn Severity = "warn"
	// Block stops the push until the hook is turned off or the cause is gone.
	Block Severity = "block"
)

func (s Severity) rank() int {
	switch s {
	case Block:
		return 3
	case Warn:
		return 2
	case Info:
		return 1
	}
	return 0
}

// Valid reports whether s names a severity.
func (s Severity) Valid() bool { return s.rank() > 0 }

// Kind is what a hook checks.
type Kind string

const (
	// KindAuthors lists who wrote and who co-wrote the commits being pushed.
	KindAuthors Kind = "authors"
	// KindIdentity flags commits written or committed under another address.
	KindIdentity Kind = "identity"
	// KindProtected flags a push to a branch that should not be pushed to.
	KindProtected Kind = "protected-branch"
	// KindWIP flags commits left as work in progress, fixups and the like.
	KindWIP Kind = "wip"
	// KindMessage flags commit subjects that break a format.
	KindMessage Kind = "message"
	// KindCount flags a push of more commits than expected.
	KindCount Kind = "commit-count"
	// KindBehind flags a push to a branch the remote has moved on.
	KindBehind Kind = "behind"
	// KindSecrets flags lines that look like keys and tokens.
	KindSecrets Kind = "secrets"
	// KindCommand runs the user's own command.
	KindCommand Kind = "command"
)

// Kinds are every kind, in the order the gallery lists them.
var Kinds = []Kind{KindAuthors, KindIdentity, KindProtected, KindWIP, KindMessage, KindCount, KindBehind, KindSecrets, KindCommand}

// Valid reports whether k is a kind the app knows.
func (k Kind) Valid() bool {
	for _, known := range Kinds {
		if k == known {
			return true
		}
	}
	return false
}

// Hook is one check the user keeps. Its parameters are text, so a settings
// file written by hand or by a later version survives the loading.
type Hook struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Kind     Kind     `json:"kind"`
	Event    Event    `json:"event,omitempty"`
	Enabled  bool     `json:"enabled"`
	Severity Severity `json:"severity"`
	// Branches and Remotes narrow where the hook runs, as glob patterns. A
	// push is matched by its local branch and the branch it goes to.
	Branches []string          `json:"branches,omitempty"`
	Remotes  []string          `json:"remotes,omitempty"`
	Params   map[string]string `json:"params,omitempty"`
	// Command and Timeout belong to KindCommand: a line for the user's shell
	// and the seconds it may take.
	Command string `json:"command,omitempty"`
	Timeout int    `json:"timeout,omitempty"`
}

// Parameter names.
const (
	// ParamAllow lists emails (globs) that are not flagged.
	ParamAllow = "allow"
	// ParamForeignOnly shows the authors only when someone else is among them.
	ParamForeignOnly = "foreignOnly"
	// ParamPatterns lists the branches that are protected.
	ParamPatterns = "patterns"
	// ParamForceOnly flags only a force push.
	ParamForceOnly = "forceOnly"
	// ParamWords lists the subject prefixes that mark unfinished work.
	ParamWords = "words"
	// ParamRegex is the pattern a subject must match.
	ParamRegex = "regex"
	// ParamMaxSubject is the longest subject, 0 for any.
	ParamMaxSubject = "maxSubject"
	// ParamMax is the most commits a push should carry.
	ParamMax = "max"
)

// Default values of the parameters.
const (
	DefaultProtected   = "main, master, release/*"
	DefaultWords       = "wip, fixup!, squash!, amend!, nopush, do not push"
	DefaultRegex       = `^(feat|fix|docs|style|refactor|perf|test|build|ci|chore|revert)(\([^)]+\))?!?: .+`
	DefaultMaxCommits  = 50
	DefaultCommandTime = 30
	MaxCommandTime     = 600
)

// Person is a name and an email address.
type Person struct{ Name, Email string }

func (p Person) String() string {
	switch {
	case p.Name == "":
		return p.Email
	case p.Email == "":
		return p.Name
	}
	return p.Name + " <" + p.Email + ">"
}

// Commit is one outgoing commit.
type Commit struct {
	Hash, Subject     string
	Author, Committer Person
	CoAuthors         []Person
	Parents           int
}

// Facts is what a push is judged by.
type Facts struct {
	Root                   string
	Branch, Remote, Target string
	Head, RemoteHead       string
	NewBranch              bool
	Force, FollowTags      bool
	// User is the identity Git would commit as.
	User Person
	// Commits are the outgoing ones, newest first. Total counts them all,
	// including those past the read's limit.
	Commits []Commit
	Total   int
	// Behind counts the remote's commits this branch lacks. It is read only
	// when a hook asked (Needs.Behind).
	Behind int
	// Added are the added lines of the push, as "+++ b/path" headers and "+"
	// lines, read only when a hook asked (Needs.Diff) and cut at a size limit.
	Added          string
	AddedTruncated bool
}

// Needs says what a read of the facts must carry for the hooks at hand.
type Needs struct {
	Behind, Diff bool
}

// NeedsOf is what the enabled hooks that run for this push need.
func NeedsOf(list []Hook) Needs {
	var n Needs
	for _, h := range list {
		switch h.Kind {
		case KindBehind:
			n.Behind = true
		case KindSecrets:
			n.Diff = true
		}
	}
	return n
}

// Item is one line under a finding. Which fields matter depends on the kind.
type Item struct {
	// Primary is the thing named: a person, a commit, a path.
	Primary string
	// Extra says more of it: the rule a line broke, the output of a command.
	Extra string
	// Authored and CoAuthored count a person's commits.
	Authored, CoAuthored int
}

// Finding is what a hook found. Its words are the caller's to write.
type Finding struct {
	HookID, HookName string
	Kind             Kind
	Severity         Severity
	// Count is how many there are of what the finding is about; Limit is the
	// number it is measured against, where one applies.
	Count, Limit int
	// Subject is the branch or pattern the finding names.
	Subject string
	// Force marks the finding of a force push.
	Force bool
	Items []Item
	// More counts the items left out of Items.
	More int
}

// Failure is a hook that could not be judged: it timed out, or its command
// would not start. It asks for a look, never stops the push.
type Failure struct {
	HookID, HookName, Reason string
}

// Result is what the hooks said about one push.
type Result struct {
	Findings []Finding
	Failures []Failure
	// Ran counts the hooks that were run.
	Ran int
}

// Worst is the strongest severity among the findings, "" when there are none.
func (r Result) Worst() Severity {
	var worst Severity
	for _, f := range r.Findings {
		if f.Severity.rank() > worst.rank() {
			worst = f.Severity
		}
	}
	return worst
}

// Runner runs a KindCommand hook and says what it printed and how it ended.
// A code of 0 passes; 1 is a warning and anything more the hook's severity.
type Runner func(ctx context.Context, hook Hook, facts Facts) (output string, code int, err error)

// ItemLimit is how many items a finding lists.
const ItemLimit = 40

// Applies reports whether the hook runs for this push: it is enabled, is for
// the push, and its scope names the branch and the remote.
func (h Hook) Applies(branch, target, remote string) bool {
	if !h.Enabled || (h.Event != "" && h.Event != EventPrePush) {
		return false
	}
	if len(h.Branches) > 0 && !MatchAny(h.Branches, branch) && !MatchAny(h.Branches, target) {
		return false
	}
	return len(h.Remotes) == 0 || remote == "" || MatchAny(h.Remotes, remote)
}

// Active lists the hooks that run for a push of branch.
func Active(list []Hook, branch string) []Hook {
	var active []Hook
	for _, h := range list {
		if h.Enabled && (h.Event == "" || h.Event == EventPrePush) &&
			(len(h.Branches) == 0 || MatchAny(h.Branches, branch)) {
			active = append(active, h)
		}
	}
	return active
}

// Evaluate runs the hooks over the facts. It stops early only when ctx ends.
// A hook that cannot be judged is a Failure, not a finding.
func Evaluate(ctx context.Context, list []Hook, facts Facts, run Runner) Result {
	var result Result
	for _, h := range list {
		if ctx.Err() != nil {
			break
		}
		if !h.Applies(facts.Branch, facts.Target, facts.Remote) {
			continue
		}
		result.Ran++
		var found *Finding
		switch h.Kind {
		case KindAuthors:
			found = checkAuthors(h, facts)
		case KindIdentity:
			found = checkIdentity(h, facts)
		case KindProtected:
			found = checkProtected(h, facts)
		case KindWIP:
			found = checkWIP(h, facts)
		case KindMessage:
			found = checkMessage(h, facts)
		case KindCount:
			found = checkCount(h, facts)
		case KindBehind:
			found = checkBehind(h, facts)
		case KindSecrets:
			found = checkSecrets(h, facts)
		case KindCommand:
			finding, failure := checkCommand(ctx, h, facts, run)
			if failure != nil {
				result.Failures = append(result.Failures, *failure)
			}
			found = finding
		}
		if found != nil {
			found.HookID, found.HookName, found.Kind = h.ID, h.Name, h.Kind
			if found.Severity == "" {
				found.Severity = h.Severity
			}
			result.Findings = append(result.Findings, *found)
		}
	}
	return result
}

func short(hash string) string {
	if len(hash) > 7 {
		return hash[:7]
	}
	return hash
}

func line(c Commit) string { return short(c.Hash) + "  " + c.Subject }

// fill sets a finding's items from lines, keeping the first ItemLimit.
func fill(f *Finding, items []Item) {
	f.Count = len(items)
	if len(items) > ItemLimit {
		f.More = len(items) - ItemLimit
		items = items[:ItemLimit]
	}
	f.Items = items
}

func checkAuthors(h Hook, f Facts) *Finding {
	if len(f.Commits) == 0 {
		return nil
	}
	type tally struct {
		who                  Person
		authored, coAuthored int
	}
	people := map[string]*tally{}
	var order []string
	add := func(p Person, co bool) {
		key := strings.ToLower(p.Email)
		if key == "" {
			key = "name:" + strings.ToLower(p.Name)
		}
		t := people[key]
		if t == nil {
			t = &tally{who: p}
			people[key] = t
			order = append(order, key)
		}
		if co {
			t.coAuthored++
		} else {
			t.authored++
		}
	}
	foreign, coAuthors := false, false
	for _, c := range f.Commits {
		add(c.Author, false)
		if f.User.Email != "" && !strings.EqualFold(c.Author.Email, f.User.Email) {
			foreign = true
		}
		for _, co := range c.CoAuthors {
			add(co, true)
			coAuthors = true
		}
	}
	if strings.EqualFold(h.Params[ParamForeignOnly], "true") && !foreign && !coAuthors {
		return nil
	}
	// The most prolific first; ties keep the order they were met in.
	sort.SliceStable(order, func(i, j int) bool {
		a, b := people[order[i]], people[order[j]]
		return a.authored+a.coAuthored > b.authored+b.coAuthored
	})
	finding := &Finding{Count: len(f.Commits), Limit: len(order)}
	for _, key := range order {
		t := people[key]
		finding.Items = append(finding.Items, Item{Primary: t.who.String(), Authored: t.authored, CoAuthored: t.coAuthored})
	}
	if len(finding.Items) > ItemLimit {
		finding.More = len(finding.Items) - ItemLimit
		finding.Items = finding.Items[:ItemLimit]
	}
	return finding
}

func checkIdentity(h Hook, f Facts) *Finding {
	if f.User.Email == "" {
		return nil
	}
	allow := List(h.Params[ParamAllow])
	mine := func(email string) bool {
		return email == "" || strings.EqualFold(email, f.User.Email) || MatchAnyFold(allow, email)
	}
	var items []Item
	for _, c := range f.Commits {
		switch {
		case !mine(c.Author.Email):
			items = append(items, Item{Primary: line(c), Extra: c.Author.String()})
		case !mine(c.Committer.Email):
			items = append(items, Item{Primary: line(c), Extra: c.Committer.String()})
		}
	}
	if len(items) == 0 {
		return nil
	}
	finding := &Finding{Subject: f.User.Email}
	fill(finding, items)
	return finding
}

func checkProtected(h Hook, f Facts) *Finding {
	patterns := List(h.Params[ParamPatterns])
	if len(patterns) == 0 {
		patterns = List(DefaultProtected)
	}
	if strings.EqualFold(h.Params[ParamForceOnly], "true") && !f.Force {
		return nil
	}
	name := f.Target
	if name == "" {
		name = f.Branch
	}
	if !MatchAny(patterns, name) && !(f.Target != "" && MatchAny(patterns, f.Branch)) {
		return nil
	}
	return &Finding{Subject: name, Force: f.Force, Count: 1}
}

func checkWIP(h Hook, f Facts) *Finding {
	words := List(strings.ToLower(h.Params[ParamWords]))
	if len(words) == 0 {
		words = List(DefaultWords)
	}
	var items []Item
	for _, c := range f.Commits {
		subject := strings.ToLower(strings.TrimSpace(c.Subject))
		for _, w := range words {
			if subject == w || strings.HasPrefix(subject, w+" ") || strings.HasPrefix(subject, w+":") ||
				strings.HasPrefix(subject, "["+w) || strings.HasPrefix(subject, "("+w) ||
				strings.HasSuffix(w, "!") && strings.HasPrefix(subject, w) ||
				strings.Contains(w, " ") && strings.Contains(subject, w) {
				items = append(items, Item{Primary: line(c)})
				break
			}
		}
	}
	if len(items) == 0 {
		return nil
	}
	finding := &Finding{}
	fill(finding, items)
	return finding
}

func checkMessage(h Hook, f Facts) *Finding {
	pattern := strings.TrimSpace(h.Params[ParamRegex])
	var re *regexp.Regexp
	if pattern == "" && h.Params[ParamMaxSubject] == "" {
		pattern = DefaultRegex
	}
	if pattern != "" {
		var err error
		if re, err = regexp.Compile(pattern); err != nil {
			return nil
		}
	}
	longest := Int(h.Params[ParamMaxSubject], 0)
	var items []Item
	for _, c := range f.Commits {
		if c.Parents > 1 || strings.HasPrefix(c.Subject, "fixup!") || strings.HasPrefix(c.Subject, "squash!") {
			continue
		}
		switch {
		case re != nil && !re.MatchString(c.Subject):
			items = append(items, Item{Primary: line(c)})
		case longest > 0 && len([]rune(c.Subject)) > longest:
			items = append(items, Item{Primary: line(c), Extra: "long"})
		}
	}
	if len(items) == 0 {
		return nil
	}
	finding := &Finding{Limit: longest, Subject: pattern}
	fill(finding, items)
	return finding
}

func checkCount(h Hook, f Facts) *Finding {
	most := Int(h.Params[ParamMax], DefaultMaxCommits)
	if most <= 0 || f.Total <= most {
		return nil
	}
	return &Finding{Count: f.Total, Limit: most}
}

func checkBehind(_ Hook, f Facts) *Finding {
	if f.Force || f.NewBranch || f.Behind <= 0 {
		return nil
	}
	return &Finding{Count: f.Behind, Subject: f.Remote + "/" + f.Target}
}

func checkCommand(ctx context.Context, h Hook, f Facts, run Runner) (*Finding, *Failure) {
	if strings.TrimSpace(h.Command) == "" || run == nil {
		return nil, nil
	}
	output, code, err := run(ctx, h, f)
	if err != nil {
		return nil, &Failure{HookID: h.ID, HookName: h.Name, Reason: err.Error()}
	}
	if code == 0 {
		return nil, nil
	}
	severity := h.Severity
	if code == 1 && severity == Block {
		severity = Warn
	}
	finding := &Finding{Severity: severity, Count: code}
	var items []Item
	for _, text := range strings.Split(strings.TrimSpace(output), "\n") {
		if text = strings.TrimRight(text, "\r \t"); text != "" {
			items = append(items, Item{Primary: text})
		}
	}
	more := 0
	if len(items) > ItemLimit {
		more, items = len(items)-ItemLimit, items[:ItemLimit]
	}
	finding.Items, finding.More = items, more
	return finding, nil
}
