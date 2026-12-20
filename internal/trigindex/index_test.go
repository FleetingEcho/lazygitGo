package trigindex

import (
	"bytes"
	"context"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

var vocabulary = strings.Fields(`spin_lock irq_save mutex_lock unlock xa_load xa_store dma_alloc_coherent
	struct file_operations EXPORT_SYMBOL_GPL static inline void return int char TODO FIXME init main lock
	hello world foo bar baz qux __attribute__ section ( ) { } ; = + * / 0x1f 42`)

func corpus(seed int64, files int) (names []string, docs [][]byte) {
	rng := rand.New(rand.NewSource(seed))
	for i := range files {
		var b bytes.Buffer
		for range 5 + rng.Intn(120) {
			b.WriteString(vocabulary[rng.Intn(len(vocabulary))])
			if rng.Intn(5) == 0 {
				b.WriteByte('\n')
			} else {
				b.WriteByte(' ')
			}
		}
		names = append(names, fmt.Sprintf("dir%d/file%03d.c", i%7, i))
		docs = append(docs, b.Bytes())
	}
	return
}

func build(t testing.TB, names []string, docs [][]byte, train int, opts Options) *Index {
	t.Helper()
	b := NewBuilder(opts)
	for i := 0; i < len(docs) && i < train; i += 3 {
		b.Train(docs[i])
	}
	for i, name := range names {
		if err := b.Add(name, docs[i]); err != nil {
			t.Fatal(err)
		}
	}
	var buf bytes.Buffer
	if _, err := b.WriteTo(&buf); err != nil {
		t.Fatal(err)
	}
	x, err := OpenReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	if err != nil {
		t.Fatal(err)
	}
	return x
}

func candidateSet(t testing.TB, x *Index, q Query) (map[string]bool, bool) {
	t.Helper()
	ids, all, err := x.Candidates(context.Background(), q)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]bool{}
	for _, id := range ids {
		out[x.Name(id)] = true
	}
	return out, all
}

// requireSuperset fails when a file the matcher accepts is not a candidate.
func requireSuperset(t *testing.T, x *Index, names []string, docs [][]byte, q Query, matches func([]byte) bool, label string) (candidates int) {
	t.Helper()
	got, all := candidateSet(t, x, q)
	for i, doc := range docs {
		if matches(doc) && !all && !got[names[i]] {
			t.Fatalf("%s: missed %s", label, names[i])
		}
	}
	if all {
		return len(docs)
	}
	return len(got)
}

func TestLiteralCandidatesAreSupersets(t *testing.T) {
	for _, tc := range []struct {
		name  string
		train int
		opts  Options
	}{
		{"trained", 1 << 30, Options{}},
		{"untrained", 0, Options{}},
		{"no short tier", 1 << 30, Options{ShortKeys: -1}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			names, docs := corpus(1, 300)
			x := build(t, names, docs, tc.train, tc.opts)
			rng := rand.New(rand.NewSource(2))
			for range 600 {
				doc := docs[rng.Intn(len(docs))]
				start := rng.Intn(len(doc))
				piece := string(doc[start:min(len(doc), start+1+rng.Intn(24))])
				if rng.Intn(2) == 0 {
					piece = strings.ToUpper(piece)
				}
				folded := strings.ToLower(piece)
				requireSuperset(t, x, names, docs, Literal(piece),
					func(d []byte) bool { return strings.Contains(strings.ToLower(string(d)), folded) }, fmt.Sprintf("%q", piece))
			}
		})
	}
}

func TestRegexpCandidatesAreSupersets(t *testing.T) {
	names, docs := corpus(3, 300)
	x := build(t, names, docs, 1<<30, Options{})
	for _, pattern := range []string{
		`xa_(load|store)\(`, `spin_lock(_irq)?`, `mutex_\w+`, `(?i)TODO|FIXME`, `hello +world`,
		`dma_alloc_coherent`, `^static inline`, `EXPORT_SYMBOL(_GPL)?`, `foo.*bar`, `[a-c]oo`, `(?:foo|bar)baz`,
		`irq`, `.*`, `x*`, `unlock\b`, `(spin|mutex)_lock`, `ab?c`, `lo+ck`, `\d+x`, `(?i)K`, `[^a]lock`,
	} {
		for _, prefix := range []string{"", "(?i)"} {
			re := regexp.MustCompile("(?m)" + prefix + pattern)
			q, err := Regexp("(?m)" + prefix + pattern)
			if err != nil {
				t.Fatal(err)
			}
			requireSuperset(t, x, names, docs, q, re.Match, prefix+pattern)
		}
	}
}

func TestQueriesAreSelective(t *testing.T) {
	names, docs := corpus(4, 600)
	docs[17] = append(docs[17], " unique_marker_symbol_xyz "...)
	x := build(t, names, docs, 1<<30, Options{})
	got, all := candidateSet(t, x, Literal("unique_marker_symbol_xyz"))
	if all || len(got) != 1 || !got[names[17]] {
		t.Fatalf("long literal candidates = %v all=%v", got, all)
	}
	if got, all := candidateSet(t, x, Literal("not_in_any_file_at_all")); all || len(got) != 0 {
		t.Fatalf("missing literal candidates = %v all=%v", got, all)
	}
	q, _ := Regexp(`xa_(load|store)\(`)
	if !q.Selective() {
		t.Fatal("alternation of literals should be selective")
	}
	if q, _ := Regexp(`.*`); q.Selective() {
		t.Fatal(".* cannot be selective")
	}
	if Literal("ab").Selective() {
		t.Fatal("two bytes cannot be selective")
	}
}

func TestFileRoundTripAndCorruption(t *testing.T) {
	names, docs := corpus(5, 80)
	b := NewBuilder(Options{})
	for _, d := range docs {
		b.Train(d)
	}
	for i, n := range names {
		b.Add(n, docs[i])
	}
	path := filepath.Join(t.TempDir(), "x.idx")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = b.WriteTo(f); err != nil {
		t.Fatal(err)
	}
	f.Close()
	x, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if x.Len() != len(names) || x.Name(3) != names[3] {
		t.Fatalf("names did not round trip: %d %q", x.Len(), x.Name(3))
	}
	x.Close()

	data, _ := os.ReadFile(path)
	for _, mutate := range []func([]byte) []byte{
		func(d []byte) []byte { return d[:len(d)-1] },
		func(d []byte) []byte { d[100000] ^= 0xff; return d },
		func(d []byte) []byte { return d[:10] },
		func(d []byte) []byte { d[0] = 'X'; return d },
	} {
		bad := mutate(slices.Clone(data))
		if _, err := OpenReader(bytes.NewReader(bad), int64(len(bad))); err == nil {
			t.Fatal("corrupt index was accepted")
		}
	}
}

func TestOverlayUpdatesAndRemovals(t *testing.T) {
	names, docs := corpus(6, 120)
	x := build(t, names, docs, 1<<30, Options{})
	q := Literal("brand_new_identifier_42")
	if got, _ := candidateSet(t, x, q); len(got) != 0 {
		t.Fatal("marker exists before the update")
	}
	x.Update(names[5], []byte("int brand_new_identifier_42;"))
	x.Update("added/new.c", []byte("void BRAND_new_identifier_42(void);"))
	got, all := candidateSet(t, x, q)
	if all || !got[names[5]] || !got["added/new.c"] || len(got) != 2 {
		t.Fatalf("after update: %v", got)
	}
	// The replaced file no longer offers its old content.
	old := Literal("dma_alloc_coherent")
	before, _ := candidateSet(t, build(t, names, docs, 1<<30, Options{}), old)
	after, _ := candidateSet(t, x, old)
	if before[names[5]] && after[names[5]] {
		t.Fatal("overlay kept the old trigrams of a replaced file")
	}
	x.Remove(names[5])
	x.Remove("added/new.c")
	if got, _ := candidateSet(t, x, q); len(got) != 0 {
		t.Fatalf("removed files still match: %v", got)
	}
	if x.Overlay() != 2 {
		t.Fatalf("overlay = %d", x.Overlay())
	}
}

func TestCancellation(t *testing.T) {
	names, docs := corpus(7, 50)
	x := build(t, names, docs, 1<<30, Options{})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, _, err := x.Candidates(ctx, Literal("spin_lock_irqsave")); err == nil {
		t.Fatal("canceled query succeeded")
	}
}

func TestEmptyBuilderAndTinyFiles(t *testing.T) {
	x := build(t, nil, nil, 0, Options{})
	if got, all := candidateSet(t, x, Literal("anything")); all || len(got) != 0 {
		t.Fatalf("empty index: %v %v", got, all)
	}
	x = build(t, []string{"a", "b"}, [][]byte{[]byte("x"), []byte("abc")}, 0, Options{})
	if got, _ := candidateSet(t, x, Literal("abc")); got["a"] {
		t.Fatalf("one-byte file offered for abc: %v", got)
	}
}

func TestPackedIDsRoundTrip(t *testing.T) {
	rng := rand.New(rand.NewSource(8))
	for _, n := range []int{0, 1, 2, 3, 127, 128, 129, 130, 255, 256, 257, 1000} {
		for _, spread := range []int{1, 2, 40, 5000, 1 << 20} {
			var ids []uint32
			id := uint32(rng.Intn(spread * 3))
			for range n {
				ids = append(ids, id)
				id += 1 + uint32(rng.Intn(spread))
			}
			got, ok := unpackIDs(packIDs(ids))
			if !ok || !slices.Equal(got, ids) && !(len(got) == 0 && len(ids) == 0) {
				t.Fatalf("n=%d spread=%d: round trip = %v %v", n, spread, ok, got)
			}
		}
	}
	for _, bad := range [][]byte{{}, {5}, {2, 7}, {3, 1, 40, 0}, {2, 1, 33}} {
		if _, ok := unpackIDs(bad); ok {
			t.Fatalf("accepted malformed %v", bad)
		}
	}
}
