package repository

import (
	"reflect"
	"testing"
)

func TestParseStanding(t *testing.T) {
	got := parseStanding("# branch.oid abc\x00# branch.head main\x00# branch.upstream origin/main\x00# branch.ab +2 -1\x00" +
		"2 R. N... 100644 100644 100644 a b R100 new name\x00u old\x00u UU N... 100644 100644 100644 100644 a b c with space.txt\x00")
	want := Standing{Head: "abc", Branch: "main", Upstream: "origin/main", Ahead: 2, Conflicts: []string{"with space.txt"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%+v", got)
	}
	if got = parseStanding("# branch.oid (initial)\x00# branch.head (detached)\x00"); !reflect.DeepEqual(got, Standing{Ahead: -1}) {
		t.Errorf("%+v", got)
	}
}
