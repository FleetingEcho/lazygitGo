package app

import (
	"testing"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

func TestAuthorStatsFindTheAuthorByEmailBeforeName(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	old, recent := now.AddDate(-3, 0, 0).Unix(), now.AddDate(0, -1, 0).Unix()
	summary := repository.ContributorSummary{TotalCommits: 4, Contributors: []repository.Contributor{
		{Name: "Sam", Email: "other@example.invalid", Commits: 3},
		{Name: "Sam", Email: "sam@example.invalid", Commits: 2, FirstCommit: old, LastCommit: recent, CommitTimes: []int64{old, recent}},
	}}
	got := authorStatsFor(summary, repository.Commit{AuthorName: "Sam", AuthorEmail: "SAM@example.invalid"}, contributorRangeYear, now)
	want := authorStats{commits: 2, total: 4, rank: 2, contributors: 2, first: old, last: recent,
		period: contributorRangeYear, inPeriod: 1}
	if got != want {
		t.Fatalf("stats = %+v, want %+v", got, want)
	}
	if got := authorStatsFor(summary, repository.Commit{AuthorName: "Nobody"}, contributorRangeWeek, now); got != (authorStats{}) {
		t.Fatalf("an author not in the history got %+v", got)
	}
}

func TestClickingTheAuthorOpensTheirDetails(t *testing.T) {
	h, _ := historyHarness(t)
	h.waitFor(t, "the commit files", func() bool { return len(h.app.commitFiles) > 0 })
	commit := h.app.snapshot.Commits[0]
	label := "Show details for " + authorLabel(commit.AuthorName, commit.AuthorEmail)
	if err := h.tester.Click(label); err != nil {
		t.Fatalf("%v: %q", err, h.texts())
	}
	h.settle(t)
	if !h.app.authorCard.open || !h.tester.HasText("Author of this commit") {
		t.Fatalf("the author details did not open: %q", h.texts())
	}
	if err := h.tester.Click("Close author details"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	if h.app.authorCard.open || h.tester.HasText("Author of this commit") {
		t.Fatal("the author details did not close")
	}
}
