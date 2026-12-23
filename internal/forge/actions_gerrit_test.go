package forge

import "testing"

func TestGerritThreadsSurviveTiedTimes(t *testing.T) {
	at := "2026-12-23 05:16:32.000000000"
	threads := gerritDiscussions(map[string][]gerritComment{"a.go": {
		{ID: "root", Message: "note", Updated: at, Line: 3, Unresolved: true},
		{ID: "done", InReplyTo: "reply", Message: "Done", Updated: at},
		{ID: "reply", InReplyTo: "root", Message: "reply", Updated: at, Unresolved: true},
	}}, 1, "", "")
	if len(threads) != 1 || len(threads[0].Replies) != 2 || !threads[0].Resolved {
		t.Fatalf("threads = %+v", threads)
	}
	review, err := gerritReview(Mutation{Kind: MutationResolve, Discussion: threads[0]})
	if err != nil {
		t.Fatal(err)
	}
	sent := review["comments"].(map[string]any)["a.go"].([]any)[0].(map[string]any)
	if sent["in_reply_to"] != "done" {
		t.Fatalf("answers %v, want the thread's last comment", sent["in_reply_to"])
	}
}
