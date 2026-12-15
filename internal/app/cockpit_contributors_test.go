package app

import (
	"testing"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// A commit dated at the Unix epoch, as the Linux history has, does not stretch
// the bars of the whole history over the years before the project began.
func TestContributorRangeSkipsCommitsDatedLongBeforeTheHistory(t *testing.T) {
	const day = int64(86400)
	began := time.Date(2005, 4, 16, 0, 0, 0, 0, time.UTC).Unix()
	times := []int64{1}
	for i := range 20000 {
		times = append(times, began+int64(i)*day/20)
	}
	summary := repository.ContributorSummary{
		FirstCommit: 1, TotalCommits: len(times),
		Contributors: []repository.Contributor{{Name: "A", Email: "a@x", CommitTimes: times, FirstCommit: 1}},
	}
	stats := computeContributorRange(summary, 0, time.Unix(began+2000*day, 0))
	for i, spec := range contributorRanges {
		if spec.days == 0 {
			stats = computeContributorRange(summary, i, time.Unix(began+2000*day, 0))
		}
	}
	if stats.BucketStart < began-31*day {
		t.Fatalf("the bars start at %v, long before the project's first real commit at %v", time.Unix(stats.BucketStart, 0).UTC(), time.Unix(began, 0).UTC())
	}
	total := 0
	for _, n := range stats.Buckets {
		total += n
	}
	if total != len(times) {
		t.Fatalf("the bars hold %d commits of %d", total, len(times))
	}
}
