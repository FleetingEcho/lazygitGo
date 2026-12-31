package app

import (
	"cmp"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const templateExamplesLabel = "Template examples"

// templateExample is how a large project writes its commit messages, from its
// own published rules. The template and the message are English in every
// language, as the projects' are: they go to a repository's team, not to the
// reader of the interface.
type templateExample struct {
	name, detail, guide string
	template            string
	// message is one written with the template, made up for the example.
	message string
}

var templateExamples = []templateExample{
	{
		name:   "Linux kernel",
		detail: "Problem, cause and change in prose, then tags that tools read: what it fixes, who reported it and which stable trees need it.",
		guide:  "https://docs.kernel.org/process/submitting-patches.html",
		template: `
# subsystem: summary phrase
#   At most 70-75 characters, imperative: "make xyzzy do frotz".
#
# 1. The problem, and what users see of it: crash, lockup, latency, dmesg.
# 2. The cause in the code as it is.
# 3. What this change does about it, in technical detail.
#   Give numbers for a speed or memory claim, and name the costs too.
#   One problem per commit. Wrap at 75 columns, but never a tag.
#
# Tags that apply (Sign off adds Signed-off-by):
#   Fixes: <12+ characters of the hash> ("<that commit's summary>")
#   Reported-by: Name <email>
#   Closes: <URL of the report>
#   Link: <URL of the background>
#   Cc: stable@vger.kernel.org
`,
		message: `net: foo: fix use-after-free when the device is unplugged

Unplugging the adapter while traffic is running crashes the machine:

  BUG: KASAN: slab-use-after-free in foo_poll+0x1c4/0x2f0

foo_disconnect() frees the receive ring before it disables NAPI, so a poll
that is already running still reads the ring.

Disable NAPI and wait for the running poll first, then free the ring. The
order on the open path is already the reverse of this.

Fixes: 0123456789ab ("net: foo: allocate the receive ring per queue")
Reported-by: Jane Doe <jane@example.com>
Closes: https://example.com/reports/1234
Cc: stable@vger.kernel.org
Signed-off-by: John Doe <john@example.com>`,
	},
	{
		name:   "Git",
		detail: "Argues for the change: the problem in the present tense, why this solution, and what was considered and rejected.",
		guide:  "https://git-scm.com/docs/SubmittingPatches",
		template: `
# area: what changes
#   About 50 characters, no capital after the colon, no full stop.
#
# 1. What is wrong without this change, in the present tense:
#    "The code does X when it is given input Y."
# 2. Why the result is better with it. Imperative: "Teach", "Stop", "Split".
# 3. Other solutions considered, and why not those.
# 4. What it leaves out on purpose, and why.
#
# Name another commit as: abbreviated hash (subject, date)
`,
		message: `config: report the file a bad value came from

When a boolean setting has a value that is not a boolean, we die with
the name of the key alone. With includes and a file per worktree, the
user has to search several files for it.

The parser already knows the file and the line while it reads. Keep both
with the value and name them in the message.

An alternative is to run the parser again after an error to find the
place. That reads files that may have changed in between, so it can name
the wrong line.

Values given on the command line have no file. Say so instead of leaving
the place out.

Signed-off-by: Jane Doe <jane@example.com>`,
	},
	{
		name:   "Chromium",
		detail: "Old and new behavior, steps for testers, and a last paragraph of footers that the review server acts on.",
		guide:  "https://chromium.googlesource.com/chromium/src/+/main/docs/contributing.md",
		template: `
# Summary of the change (one line)
#
# Why the change is made, its place among related changes, the behavior
# before and the differences now. Wrap at 72 columns.
#
# Footers count only in the last paragraph, with no blank line between them:
#   Bug: 123456, other-project:789
#   Fixed: 123456        (as Bug, and closes it when this lands)
#   Test: steps to check it by hand

Bug: `,
		message: `Keep the scroll position when a tab is restored

Restoring a discarded tab applies the saved position before the first
layout. The page has no height yet, so the position is clamped to the
top and lost.

Hold the position until the first layout that is tall enough for it, or
until the user scrolls. Tabs that were never discarded are not affected.

This is the second of three changes. The first moved the saved state out
of the view, and the next removes the old path.

Test: Open a long page, scroll down, discard the tab and select it again.
Fixed: 123456`,
	},
	{
		name:   "Angular",
		detail: "The source of Conventional Commits. A fixed header that changelogs are made from, and breaking changes with migration steps.",
		guide:  "https://github.com/angular/angular/blob/main/contributing-docs/commit-message-guidelines.md",
		template: `
# <type>(<scope>): <short summary>
#   type:    build | ci | docs | feat | fix | perf | refactor | test
#   scope:   the package affected, as a reader of the changelog knows it
#   summary: imperative, present tense, no capital first, no full stop
#
# Body, at least 20 characters except for docs: why the change is made,
# and the behavior before compared with now.
#
# Footer, where it applies:
#   BREAKING CHANGE: <summary>
#   <blank line>
#   <what breaks, and how to migrate>
#
#   DEPRECATED: <what is deprecated>
#   <blank line>
#   <what to use instead>
#
#   Fixes #<issue>
# A revert starts with "revert: " and says "This reverts commit <SHA>".
`,
		message: `feat(router): cancel a navigation whose guard takes too long

A guard that never answers leaves the application on the old page with
no sign of why. Navigation now fails after a time limit and reports the
guard that caused it.

BREAKING CHANGE: a guard has to answer within 30 seconds

Before, a guard could wait for as long as it liked. One that waits for
the user has to set its own limit:

  provideRouter(routes, withGuardTimeout(Infinity))

Fixes #12345`,
	},
	{
		name:   "Go",
		detail: "The package comes first, and the line completes “This change modifies Go to …”. Plain sentences, no Markdown, benchmarks for speed.",
		guide:  "https://go.dev/doc/contribute#commit_messages",
		template: `
# package: what the change does
#   Completes "This change modifies Go to _____."
#   No capital first, no full stop.
#
# Context, and what the change does. Whole sentences with punctuation,
# no Markdown or HTML, wrapped at about 72 columns.
# For performance, paste the output of benchstat.
#
#   Fixes #12345      closes the issue
#   Updates #12345    a step towards it
#   Fixes golang/go#12345    from another repository
`,
		message: `strings: avoid allocating in Cut-based field parsing

Parsing a header splits every line into a slice that is dropped at once.
Walk over the line with Cut instead, which keeps no slice.

name           old time/op    new time/op    delta
ParseHeader-8    1.92µs ± 1%    1.31µs ± 2%  -31.77%  (p=0.000 n=10+10)

name           old allocs/op  new allocs/op  delta
ParseHeader-8      14.0 ± 0%       2.0 ± 0%  -85.71%  (p=0.000 n=10+10)

Updates #12345`,
	},
	{
		name:   "Node.js",
		detail: "The subsystem and an imperative verb in lowercase, full issue URLs, and what a semver-major change breaks.",
		guide:  "https://github.com/nodejs/node/blob/main/doc/contributing/pull-requests.md#commit-message-guidelines",
		template: `
# subsystem: explain the commit in one line
#   50 characters, 72 at most. Lowercase, except for names and code.
#   Starts with an imperative verb.
#
# What changed and why, wrapped at 72 columns except for long URLs.
#
# A breaking change (semver-major) also says:
#   - the reason for it
#   - which situation triggers it
#   - the exact change
#
#   Fixes: https://github.com/<owner>/<repository>/issues/<number>
#   Refs: <full URL>
# Signed-off-by is required: tick Sign off.
`,
		message: `stream: destroy the source when a pipeline is aborted

An aborted pipeline() destroyed only its last stream. The source kept
its file descriptor until it was garbage collected, so a server that
aborts many downloads ran out of them.

Destroy every stream of the pipeline with the abort reason.

This is semver-major: a source that is shared between pipelines is now
closed when one of them is aborted. Pass { end: false } to keep it open.

Fixes: https://github.com/example/project/issues/1234
Signed-off-by: Jane Doe <jane@example.com>`,
	},
	{
		name:   "PostgreSQL",
		detail: "A narrative first, then credit for everyone involved, a link to the discussion and the oldest version to backport to.",
		guide:  "https://wiki.postgresql.org/wiki/Commit_Message_Guidance",
		template: `
# Summary line, under 64 characters
#
# Narrative: one or more paragraphs with a blank line between them.
#
# Tags after it, one person on each line, the most significant first:
#   Reported-by:    found the bug
#   Suggested-by:   suggested the feature
#   Diagnosed-by:   found the cause
#   Author: / Co-authored-by:
#   Reviewed-by:    reviewed it in detail
#   Tested-by:
#   Bug: #<number>
#   Backpatch-through: <oldest version>    (leave out for master only)

Discussion: `,
		message: `Fix wrong results from a parallel scan with a stale snapshot

A worker started late could take a newer snapshot than the leader and
return rows that the leader does not see. The query then counted some
rows twice.

Pass the leader's snapshot to the workers instead of letting each take
its own. The function that did so is unused now, but stays in the back
branches for extensions that call it.

The bug goes back to where parallel scans were introduced, so
back-patch to all supported versions.

Reported-by: Jane Doe <jane@example.com>
Author: John Doe <john@example.com>
Reviewed-by: Richard Roe <richard@example.com>
Bug: #12345
Discussion: https://example.com/m/message-id
Backpatch-through: 14`,
	},
	{
		name:   "React Native",
		detail: "Three fields that must be filled in: the motivation, a changelog entry with its category, and proof that it was tested.",
		guide:  "https://github.com/facebook/react-native/blob/main/.github/PULL_REQUEST_TEMPLATE.md",
		template: `

# Summary: the motivation, and the problem this solves.
Summary:

# Changelog: one category and one type, then the entry.
#   [ANDROID|GENERAL|IOS|INTERNAL]
#   [BREAKING|ADDED|CHANGED|DEPRECATED|REMOVED|FIXED|SECURITY] - Message
Changelog:

# Test Plan: the exact commands and their output, and screenshots or
#   videos when the interface changes.
Test Plan:
`,
		message: `Fix the keyboard covering a focused input after rotation

Summary:
Rotating the device with the keyboard open keeps the old inset. The
focused input then ends up behind the keyboard, and scrolling does not
reach it.

Read the inset again once the rotation has finished.

Changelog:
[ANDROID] [FIXED] - Keep the focused input visible after rotation

Test Plan:
Ran the example app on API 30 and 35, focused the last input of the form
and rotated in both directions. The input stays above the keyboard.

  yarn test KeyboardInsets
  Tests: 12 passed, 12 total`,
	},
}

// useTemplateExample puts an example in the template being edited.
func (a *app) useTemplateExample(example templateExample) {
	form := &a.templateForm
	if !form.open || form.loading || form.saving || form.fill == nil {
		return
	}
	form.examples = false
	form.fill(example.template)
}

func (a *app) templateExamplesModal() {
	form := &a.templateForm
	a.repositoryFormModal(&form.examples, 760, templateExamplesLabel, "How large projects write theirs, from their own rules. Using one replaces the template you are editing; Undo brings that back.",
		questionIcon, func() {
			ui.ScrollView().Style(s.Width(s.Fill), s.MaxHeight(520), s.Shrink(1), s.MinHeight(0)).Children(func() {
				ui.Accordion(func() {
					for i, example := range templateExamples {
						open := bindFunc(func() bool { return form.example == i }, func(on bool) {
							// One at a time, so that the list stays short.
							if on {
								form.example = i
							} else if form.example == i {
								form.example = -1
							}
						})
						ui.AccordionItem(tr(example.name), open, func() { a.templateExampleView(example) })
					}
				})
			})
			ui.Text(tr("An empty first line leaves the summary for you to write.")).Style(s.TextColor(s.Palette.TextMuted), smallText(1))
		})
}

func (a *app) templateExampleView(example templateExample) {
	block := func(title, text string) {
		ui.Text(tr(title)).Style(s.FontWeight(s.Bold), smallText(1))
		ui.Text(strings.Trim(text, "\n")).Selectable().Style(restyled(func(*ui.Theme) s.Attr { return s.Font(cmp.Or(a.settings.BufferFont, "monospace")) }),
			smallText(1), s.Width(s.Fill), s.Padding(10), s.Background(s.Palette.Surface), s.BorderWidth(1),
			s.BorderColor(s.Palette.Border), cornerRadius(6))
	}
	ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
		ui.Text(tr(example.detail)).Style(s.TextColor(s.Palette.TextMuted), smallText(1))
		ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Link(tr("The project's own rules"), example.guide).Tooltip(example.guide).Style(smallText(1))
			ui.Spacer()
			navPrimaryButton(tr("Use this example")).OnClick(handler(func() { a.useTemplateExample(example) }))
		})
		block("Template", example.template)
		block("A message written with it", example.message)
	})
}
