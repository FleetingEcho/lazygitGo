package trigindex

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// TestKernel measures a real tree. It is skipped unless TRIG_ROOT names a
// checked-out Git worktree, for example TRIG_ROOT=$PWD/../linux.
func TestKernel(t *testing.T) {
	root := os.Getenv("TRIG_ROOT")
	if root == "" {
		t.Skip("TRIG_ROOT is not set")
	}
	out, err := exec.Command("git", "-C", root, "ls-files", "-z").Output()
	if err != nil {
		t.Fatal(err)
	}
	var paths []string
	for _, p := range strings.Split(string(out), "\x00") {
		if info, err := os.Lstat(filepath.Join(root, p)); p != "" && err == nil && info.Mode().IsRegular() {
			paths = append(paths, p)
		}
	}
	var source int64
	started := time.Now()
	b := NewBuilder(Options{ShortKeys: shortKeysFromEnv()})
	stride := max(1, min(len(paths)/1000, 100))
	for i := 0; i < len(paths); i += stride {
		if data, err := os.ReadFile(filepath.Join(root, paths[i])); err == nil && bytes.IndexByte(data, 0) < 0 {
			b.Train(data)
		}
	}
	var names []string
	for _, p := range paths {
		data, err := os.ReadFile(filepath.Join(root, p))
		if err != nil || bytes.IndexByte(data, 0) >= 0 {
			continue
		}
		source += int64(len(data))
		names = append(names, p)
		if err = b.Add(p, data); err != nil {
			t.Fatal(err)
		}
	}
	file := filepath.Join(t.TempDir(), "kernel.idx")
	f, _ := os.Create(file)
	if _, err = b.WriteTo(f); err != nil {
		t.Fatal(err)
	}
	f.Close()
	built := time.Since(started)
	info, _ := os.Stat(file)
	var mem runtime.MemStats
	runtime.ReadMemStats(&mem)
	fmt.Printf("files=%d source=%.0fMB index=%.1fMB (%.2f%%) build=%v heap-sys=%.0fMB\n",
		len(names), float64(source)/1e6, float64(info.Size())/1e6, 100*float64(info.Size())/float64(source), built.Round(time.Millisecond), float64(mem.HeapSys)/1e6)

	opened := time.Now()
	x, err := Open(file)
	if err != nil {
		t.Fatal(err)
	}
	defer x.Close()
	fmt.Printf("open=%v\n", time.Since(opened).Round(time.Microsecond))
	var payload [4]int64
	var lists [4]int
	for _, tier := range [][]list{x.sampled, x.short} {
		for _, l := range tier {
			payload[l.enc()] += int64(l.size())
			lists[l.enc()]++
		}
	}
	fmt.Printf("sampled-lists=%d short-lists=%d varint=%.1fMB(%d) bitmap=%.1fMB(%d) unselective=%d packed=%.1fMB(%d) dictionary=%.1fMB names=%.1fMB ranks=%.1fMB\n",
		len(x.sampled), len(x.short), float64(payload[0])/1e6, lists[0], float64(payload[1])/1e6, lists[1], lists[2], float64(payload[3])/1e6, lists[3],
		8*float64(len(x.sampled)+len(x.short))/1e6, float64(len(x.blob)+4*len(x.offsets))/1e6, float64(len(x.ranks))/1e6)

	type testCase struct {
		label, pattern string
		regex          bool
	}
	cases := []testCase{
		{"hello world", "hello world", false}, {"xa_(load|store)\\(", `xa_(load|store)\(`, true},
		{"dma_alloc_coherent", "dma_alloc_coherent", false}, {"spin_lock_irqsave", "spin_lock_irqsave", false},
		{"mutex_lock", "mutex_lock", false}, {"irq", "irq", false}, {"TODO", "TODO", false},
		{"main", "main", false}, {"init", "init", false}, {"lock", "lock", false},
		{"__attribute__.*section", `__attribute__.*section`, true},
	}
	contents := func(visit func(i int, folded []byte)) {
		var wg sync.WaitGroup
		work := make(chan int)
		for range runtime.GOMAXPROCS(0) {
			wg.Go(func() {
				for i := range work {
					data, _ := os.ReadFile(filepath.Join(root, names[i]))
					visit(i, bytes.ToLower(data))
				}
			})
		}
		for i := range names {
			work <- i
		}
		close(work)
		wg.Wait()
	}
	for _, c := range cases {
		var q Query
		if c.regex {
			q, err = Regexp("(?m)(?i)" + c.pattern)
			if err != nil {
				t.Fatal(err)
			}
		} else {
			q = Literal(c.pattern)
		}
		var ids []uint32
		var all bool
		runs := make([]time.Duration, 5)
		for i := range runs {
			start := time.Now()
			ids, all, err = x.Candidates(context.Background(), q)
			runs[i] = time.Since(start)
			if err != nil {
				t.Fatal(err)
			}
		}
		slices.Sort(runs)
		var mu sync.Mutex
		var truth []int
		re := regexp.MustCompile("(?m)(?i)" + c.pattern)
		needle := []byte(strings.ToLower(c.pattern))
		contents(func(i int, folded []byte) {
			var hit bool
			if c.regex {
				hit = re.Match(folded)
			} else {
				hit = bytes.Contains(folded, needle)
			}
			if hit {
				mu.Lock()
				truth = append(truth, i)
				mu.Unlock()
			}
		})
		missed := 0
		for _, i := range truth {
			if !all {
				if _, ok := slices.BinarySearch(ids, uint32(i)); !ok {
					missed++
				}
			}
		}
		candidates := len(ids)
		if all {
			candidates = len(names)
		}
		fmt.Printf("%-24s candidates=%-6d files-with-match=%-6d missed=%d all=%v median=%v\n",
			c.label, candidates, len(truth), missed, all, runs[len(runs)/2].Round(10*time.Microsecond))
		if all && os.Getenv("TRIG_DEBUG") != "" && c.pattern != "TODO" {
			for _, lit := range []string{"xa_load(", "xa_store("} {
				forEachSelected([]byte(lit), &x.ranks, func(k uint32) {
					l, ok := find(x.sampled, k)
					fmt.Printf("  %q key=%q rank=%d present=%v enc=%d size=%d\n", lit, []byte{byte(k >> 16), byte(k >> 8), byte(k)}, x.ranks[bucket(k)], ok, l.enc(), l.size())
				})
			}
		}
		if missed != 0 {
			t.Errorf("%s missed %d matching files", c.label, missed)
		}
	}
}

func shortKeysFromEnv() int {
	var n int
	if _, err := fmt.Sscan(os.Getenv("TRIG_SHORT_KEYS"), &n); err != nil {
		return 0
	}
	return n
}
