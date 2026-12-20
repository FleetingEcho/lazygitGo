package app

import "testing"

func TestReflogPartsSplitOperationFromWhatItSays(t *testing.T) {
	const a, b = "01501348095533e86c6628a6f6fbe4e2f5a6b7c8", "93204efc930bd7e1d6c4ac4dd2f2d5d9d6f8a111"
	for _, c := range []struct{ in, op, detail string }{
		{"pull --no-edit origin refs/heads/master: Fast-forward", "pull", "origin master · Fast-forward"},
		{"checkout: moving from " + a + " to master", "checkout", "01501348 → master"},
		{"checkout: moving from master to " + b, "checkout", "master → 93204efc"},
		{"reset: moving to HEAD", "reset", "moving to HEAD"},
		{"branch: Reset to origin/master", "branch", "Reset to origin/master"},
		{"rebase (finish): refs/heads/x onto " + a, "rebase", "refs/heads/x onto 01501348"},
		{"commit (amend): fix: the thing", "commit", "fix: the thing"},
		{"an operation with no prefix", "other", "an operation with no prefix"},
		// Git writes no message for the first entry of a new worktree's log.
		{"", "created", "Reference created"},
	} {
		if op, detail := reflogParts(c.in); op != c.op || detail != c.detail {
			t.Errorf("%q: got (%q, %q), want (%q, %q)", c.in, op, detail, c.op, c.detail)
		}
	}
}
