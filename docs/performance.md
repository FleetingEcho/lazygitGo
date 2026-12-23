# Large-repository performance evidence

## Scope and outcome

Baseline: `45cc31a3224f4de6020306f52c592eeadd01271e` (`main`). Benchmarks were committed separately as `1e3408a`, then only measured performance paths were changed:

- `69d9b89`: stream NUL-delimited numstat records and reject canceled cache waiters before another Git read;
- `20f5d27`: cancel obsolete worktree/commit reads, reject A-B-A publications with request tokens, and skip rebuilding an unchanged quiet textual patch.

There is deliberately **no** new Snapshot or Session caching layer, no general pagination/session rewrite, no sparse-view semantic rewrite, and no principal-list renderer replacement. A proposed combined `git diff --raw --numstat` CommitFiles read was benchmarked and reverted because it did not improve time and increased allocated bytes. It is not present in the final code.

The historical repository comparisons below are on this checkout's Linux/amd64 host (Intel Core Ultra 7 265), Go 1.27.3, Git 2.43.0. They are **local comparisons, not cross-machine speed claims**. Benchmarks have no hard latency or percentage-improvement CI assertions.

## Real fixture and stage boundaries

The opt-in benchmarks use an ordinary non-bare Git repository, not a fake filesystem or synthetic Session:

- 12,000 tracked files beneath `tree/`, plus `history.txt` and `long.go` (the root `CommitFiles` result has 12,002 entries);
- 512 ordinary subsequent history commits, then one long-hunk commit (514 commits including the root and long commit);
- an edit to every one of the 12,000 `tree/` files for `CoreSnapshot` status/numstat;
- 8,000 generated Go declarations per side in `long.go`, with a real **1,309,914-byte** patch and one large hunk.

`LAZYGITAPP_PERF_REPO` points at a reusable fixture. If it names a non-existent repository, the benchmark creates it; if unset, it uses a temporary repository. The measured loops reuse exactly the same stored fixture for old and new code. If supplying an existing path, it must have the fixture shape described above, since benchmarks select its root, latest commit, and dirty worktree by content.

Costs are intentionally separate:

| Stage | Final after median | What it includes |
| --- | ---: | --- |
| `LongHunk_GitReadOnly` | 6.44 ms | `Session.CommitFileDiff` and real Git output only |
| app `ParsePatchOnly` | 0.474 ms | `editor.ParsePatch` only |
| repository `MyGoSetPatchOnly` | 1.94 ms | MyGo buffers, ropes and `DiffState.SetPatch`, no `ParsePatch` |
| app `BuildDiffState_ParsePlusMyGo` | 3.34 ms | `ParsePatch`, `SetPatch`, moved-line annotations and app setup; do not add its stages again |
| repository `MyGoScrollingFrame` | 2.04 ms | headless MyGo rendering of an already-built state, 1,800 DIP viewport |
| `QuietRefreshSamePatch_GitExcluded` | 1.06 us | actual `requestQuietFileDiff`, immediate Session response, no Git wall time, unchanged state and no repaint |

The quiet benchmark reports `diff_bytes` as context but no MB/s, because the reuse path does not parse that byte stream. The Git-read benchmark remains separate: skipping a rebuild does not remove the required Git read.

## Benchmark order and statistical semantics

Baseline logs use `-benchtime=5x -count=3` for repository variants and `-benchtime=5x -count=3` for the initial app capture. Final app/quiet controls use `20x`, so raw allocations or timings across different warm-up counts are not treated as exact paired deltas.

Decision comparisons are:

1. **Parser component pair:** `split_original` then `streaming`, same real 300,031-byte / 12,002-numstat-file output, within the final benchmark. The original split implementation exists only in `_test.go` as a benchmark control.
2. **Saved old/new binaries:** A is a test binary built at `45cc31a` plus benchmark-only `1e3408a`; B contains the final production changes. `A1 B1 A2 B2 A3 B3` runs the same variants, each with `-test.count=3`.
3. **Core order control:** `A1 B1 B2 A2 A3 B3 B4 A4` (ABBA twice), three benchmark repetitions in each run, to balance predecessor/order effects.
4. **Quiet after-only product-path benchmark:** it is compared with the original complete builder cost control, not represented as a full old/new Git+UI end-to-end ratio. Git is excluded explicitly.
5. `same_position_control` precedes `scroll_distinct`; it demonstrates cache/no-op cost but is not a scroll-speed result.

Reported medians are sample medians, ranges include every sample; they are not confidence intervals. Repeated noisy captures with concurrent unrelated Go suites were rejected for decision-making. The checked-in final interleaved logs were captured without another active Go test process.

## What changed and what did not

### Numstat and Snapshot reads

Same real 12k-file numstat component, final three-run pair:

| Variant | Median ns/op | Range | B/op | allocs/op |
| --- | ---: | --- | ---: | ---: |
| original strings split | 1,244,358 | 1,193,795–1,405,565 | 2,082,163 | 12,086 |
| streaming NUL scanner | 844,093 | 718,937–874,864 | 1,308,328 | 81 |

This is direct evidence for the retained parser change. It reduces temporary record allocation without changing binary/rename/path handling, order, or values.

End-to-end Git wall time is not given an invented improvement percentage:

- Baseline `CoreSnapshot`: 648 ms median (599–742 ms); final capture: 587 ms (585–612 ms). Those runs had different surrounding load, so they are not a causal speedup claim.
- Balanced ABBA `CoreSnapshot`: A 557 ms median (546–586 ms), B 567 ms (528–582 ms), 12 samples each. Ranges overlap; the correct conclusion is **no clear wall-time advantage or regression**, while streaming reduces parser cost and allocation work.
- `DetailsSnapshot` cold numstat stayed approximately 71 ms.
- Interleaved root `CommitFiles`: A 30.45 ms median, B 30.82 ms, with overlapping ranges. Allocated bytes in the final interleave changed from about 6.68 MB to 5.91 MB and allocations from about 24.4k to 12.4k. The combined-read alternative is logged separately in `rejected-combined-read.txt` and was removed because its time did not improve and its bytes rose to about 8.2 MB.

### RecentCommits / requestMoreCommits

Warm-total reads (so numstat cache hits do not hide the log read) still use the existing `limit+skip` behavior. Final samples were approximately 12.6 ms at skip 0 and 17.8 ms at skip 480. Interleaved A/B ranges overlap. The measured allocation growth with skip is real, but the upstream `GetCommitsOptions` at the pinned Lazygit revision has no paging `Skip` field. Replacing the loader's all-ref filters, rebase handling, hash pools and ordering merely to chase that allocation would be a broad session rewrite, not a narrow evidence-backed change. **No RecentCommits production optimization was retained.** Existing page order, totals and `EndReached` behavior remain under their original tests.

### Principal commit list / lazy-visible statistics

The real app view is benchmarked with 20,000 commits and a 1,800 DIP-high viewport. `scroll_distinct` walks non-adjacent screens with stride 997; it is not a short-screen, same-frame cached benchmark. Both baseline and final report `lazy_visible_rows=29` and `total_commits=20000` on the final viewport. A same-position control costs roughly 0.77 ms and must not be substituted for scrolling.

Final interleaved `scroll_distinct` results: A 10.289 ms median (9.459–10.894 ms), B 10.219 ms (9.337–10.579 ms), nine samples each. This is parity, not a renderer speedup. Focused baseline pprof attributed most list time to text shaping/layout and normal visible row construction; there was no sufficient evidence for a special principal-list paint rewrite, so no such rewrite was retained.

### Cancellation, ABA and no repaints

The old behavior had publication guards but did not cancel obsolete CommitFiles/CommitFileDiff reads and could accept an old result after selection A-B-A because only hash/path identities were compared. Worktree diff publication already had generations, but replacement did not cancel the previous read.

The final code uses request-scoped contexts plus monotonic tokens. Selecting a new commit/file or resetting details cancels obsolete work. Even a Session that ignores cancellation cannot publish an old A result into a new A selection. Stale/canceled callbacks return `false` through `updateChanged`, so they do not request a full repaint. A directory selection also cancels its former diff read.

`test-first-red-app.txt` records the four original failures (missing cancellation, CommitFiles ABA and CommitDiff ABA) and the already-green same-patch/no-repaint guard. The final tests pass both normally and under `-race`. Commit activities and ordinary repository writes were not changed.

### Quiet unchanged patches / long hunks

Originally, quiet worktree refresh called `buildDiffState` before its UI publication callback compared the raw patch and discarded identical output. `RepeatedBuildSamePatch` remains as an explicit two-build cost control (about 6.81 ms for two final builds). The final `QuietRefreshSamePatch_GitExcluded` runs the actual request path and waits every publication, costing about 1.06 us, preserving the exact state pointer and all 1,309,914 patch bytes, with no repaint.

The shortcut is narrow: quiet mode, same key/generation and same kind/full patch bytes, with an existing textual `DiffState`. Binary/media and patchless paths keep their original behavior. Initial builds, moved-line annotations, scrolling geometry, hunk order, old/new buffers and patch export bytes were not changed.

There was no `SparseBuildDiffState` symbol at baseline. The measured initial builder and long-hunk scroll path did not justify introducing a new sparse public state model with lazy-geometry semantics. **No speculative `SparseBuildDiffState` rewrite or lazy-visible diff annotation change was added.**

## Implementation and regression-test entry points

The retained streaming readers are in
[`internal/repository/commit_stats.go`](../internal/repository/commit_stats.go)
and [`internal/repository/session.go`](../internal/repository/session.go);
cache/cancellation and parser regressions are checked in
[`internal/repository/commit_stats_test.go`](../internal/repository/commit_stats_test.go).
The request cancellation, monotonic A-B-A guards, and quiet unchanged-patch
reuse are in [`internal/app/actions.go`](../internal/app/actions.go) and
[`internal/app/view_history.go`](../internal/app/view_history.go), with
publication/state regressions in
[`internal/app/performance_regression_test.go`](../internal/app/performance_regression_test.go).
These links identify the measured code paths; they do not widen the benchmark
results above into a general application or `CoreSnapshot` speed claim. For
the ordinary History/Graph/Changes behavior, see
[Large repositories and refresh](guide.md#large-repositories-and-refresh).

## Opening a very large repository

The benchmarks above measure synthetic fixtures. This section measures the
loads a person waits for when opening a real, very large history.

**Subject.** The Linux kernel repository, cloned from
`https://github.com/torvalds/linux.git` at commit `15e8f9651c2027eaee7a0db01a8a219876f47287`:
1,509,958 commits, 97,399 tracked files, 957 tags, `.git` 6.6 GB.

**Build tested.** lazygitGo v1.39.1 plus commit `e9f4c7fd` ("read the History
list in Git's default order and use graph order only for the Graph"). Git
2.56.0, Go 1.27.3, macOS 27.2.1 on an Apple M3 Pro (12 cores, 18 GB of memory). Times are medians
of five runs in one process with the repository's files already in the
operating system's cache, so they are warm-cache figures. Cold-cache times
depend on the disk and are not given.

**Repeat it.**

```sh
git clone https://github.com/torvalds/linux.git
git -C linux commit-graph write --reachable   # what `git gc` does; a fresh clone has none
LAZYGITGO_BENCH_REPO=$PWD/linux go test ./internal/repository \
  -run TestLargeRepoTimings -v -count=1
```

The test, [`large_repo_bench_test.go`](../internal/repository/large_repo_bench_test.go),
only reads. It opens the repository through the same session the app uses,
with commit line counts deferred as the window does, and prints the first,
median and worst time of each step. Set `LAZYGITGO_BENCH_RUNS` to change the
five repetitions.

| Step | v1.39.1 | After `e9f4c7fd` |
| --- | ---: | ---: |
| Open the repository | 28 ms | 30 ms |
| Full snapshot (status, branches, tags, first commits) | 1.45 s | 0.81 s |
| First 300 commits | 735 ms | 79 ms |
| Next 300 commits (scroll) | 740 ms | 81 ms |
| 300 commits at depth 5,000 | 785 ms | 132 ms |
| Commits, files and first diff of the newest commit | 859 ms | 205 ms |
| First 300 commits in graph order (opening the Graph) | 730 ms | 753 ms |
| Search commit messages | 73 ms | 79 ms |
| Tip of every branch | 30 ms | 30 ms |
| File history of `Makefile`, first 300, without `--follow` | | 115 ms |
| File history of `Makefile`, first 300, with `--follow` | | 1.14 s |

The Go heap of the test process stayed at 13 to 26 MiB; Git runs as separate
processes whose memory is not counted. The "v1.39.1" column was measured with
the same test on the v1.39.1 code, with a commit-graph file present.

**What is timed.** The test calls the repository session the app uses, so each
step is the `git` process plus lazygitGo's parsing of its output. It does not
include drawing the window. Plain `git` on the equivalent command (median of five
runs, same machine): first 300 commits 60 ms, 300 at depth 5,000 44 ms,
`--topo-order` 758 ms, `git log -300 -- Makefile` 79 ms. The rows after
`e9f4c7fd` were measured at commit `4d0ba8f2`; the file history rows are new.

**File history.** The drawer no longer uses `--follow`, which loses older names
where branches cross and took 400 s for one renamed documentation file. It opens
with the exact-path log and, in the background, traces the file's earlier names
and logs all of them together. On a Linux kernel clone of 1.5 million commits
that second read took 4 to 12 s for the files tried (macOS, one run each).
The two `Makefile` rows above were measured before this change.

**What dominated.** Git has to walk the whole history to put every parent
after its children (`--topo-order`). That walk, not parsing or drawing, was
the cost: 730 ms with a commit-graph file, against 79 ms for the same
command in Git's default newest-first order (on a 20-core Linux machine it was
2.1 s against 30 ms, and 9.4 s without a commit-graph file). The lists and
snapshots now read in the default order. Opening the Graph switches the
session to graph order and re-reads the pages already loaded, so the Graph
still pays that cost, once per repository session.

**Limits.** In the default order, a commit dated earlier than its parent (a
skewed clock) is listed after that parent in the History list. The Graph always
uses graph order. One repository on one machine is not a claim about any
other; a repository with thousands of branches or very wide trees will spend
its time elsewhere.

## Flit code search

Measured on 2026-12-20 with Go 1.27.3 on an Apple M3 Pro running macOS 27.2.1. The tested working tree was based on `5f578822` and included the uncommitted Flit block-index changes. Times are medians of five measured runs after one warm-up per operation.

| Fixture | Indexed files | Build to ready | Cache | Peak process RSS |
| --- | ---: | ---: | ---: | ---: |
| Linux kernel | 97,246 | 13.64 s | 103.5 MB | 607.7 MiB |
| 14 logs of about 150 MiB each | 14 | 2.53 s | 34.9 MB | 149.7 MiB |
| Single-line JSON, about 150 MiB | 1 | 394 ms | 2.61 MB | 93.9 MiB |

### Linux kernel queries

| Query | Matches | Files | First 500 | All results |
| --- | ---: | ---: | ---: | ---: |
| `spin_lock_irqsave` | 15,911 | 3,441 | 14.5 ms | 122.4 ms |
| `dma_alloc_coherent` | 2,024 | 850 | 36.5 ms | 68.7 ms |
| `TODO` | 6,429 | 3,185 | 124.2 ms | 1,304.6 ms |
| `prompt` | 1,120 | 331 | 338.3 ms | 439.8 ms |

The kernel worktree at `93204efc930b` had 97,293 tracked regular paths. The benchmark read the working files as checked out. Git reported 13 modified paths on this Mac, and 13 pairs of tracked paths differed only in case. A case-sensitive checkout can yield different totals. The main index covered 97,235 files. Another 11 used block indexes. This run used the engine directly without the editor's optional folder exclusions.

A separate ripgrep 16.0.0 literal search confirmed all four match and file totals using the tracked regular paths, the same size and binary exclusions, and the same case settings. One `TODO` match came from `drivers/gpu/drm/amd/include/asic_reg/dpcs/dpcs_4_2_2_sh_mask.h` (10.87 MiB), beyond the previous 8 MiB benchmark cutoff. The old README measured a different file set and build boundary.

### Large-file queries and append refresh

| Fixture | Hits | Match case | Ignore case |
| --- | ---: | ---: | ---: |
| 2.05 GiB of logs | 14 | 25.2 ms | 110.3 ms |
| Single-line JSON | 1 | 0.26 ms | 2.92 ms |

Refreshing the first log after a 1 MiB append took **69.0 ms**. The index reuses unchanged filters but still reads the file to verify each block. Refresh time therefore depends on the existing log size as well as the append size.

### Reproducing the measurements

The opt-in [TestFlitPerformance](../internal/app/code_search_performance_test.go) runs in a separate test process per fixture. On macOS, run these commands at the repository root with the Linux checkout in `../linux`. Allow about 3 GiB of free space for generated data in addition to Go's build cache. The kernel checkout is only read.

```sh
export FLIT_ROOT="$(cd ../linux && pwd -P)"
export GIT_OPTIONAL_LOCKS=0
work=$(mktemp -d)
CGO_ENABLED=0 GOWORK=off go test -c ./internal/app -o "$work/flit.test"
for fixture in kernel logs json; do
  FLIT_PERF="$fixture" /usr/bin/time -l "$work/flit.test" \
    -test.run '^TestFlitPerformance$' -test.v -test.count=1 -test.timeout=5m
done
```

- **Build.** Start with an empty index directory for each build. Time the main build, opening and validating the live index, and waiting for all block indexes. File enumeration and fixture generation happen before timing. The OS file cache stays warm. Cache size sums file lengths in the index directory after the last build, including the manifest and all block indexes. MB means 1,000,000 bytes.
- **Query.** Use the live index with default relevance ranking and no editor boosts. Time to the first 500 includes verification, ranking and row construction. Total time starts at the same point and ends when all ranked rows are ready. Typing delay, rendering and count checks are outside the timer. The test checks per-file counts across runs. The kernel queries match case except for `prompt`. The synthetic queries use `ConnectionTimeoutException` with case matching and `connectiontimeoutexception` with case folding.
- **Large files.** Each synthetic file contains one `ConnectionTimeoutException` after 74 MiB of filler. The logs repeat a 32-byte line. The single-line JSON contains a string of repeated `x` characters. These sparse hits on repetitive input favor block filtering. A common term or a regex can require reading most or all of a file.
- **Append.** Append 1 MiB to the first log before each refresh, including warm-up. Time from marking the change through publication of the refreshed blocks. This includes reading and verifying the old prefix. File writing and watcher debounce are outside the timer.
- **Memory.** Peak RSS is the maximum resident set size from macOS `/usr/bin/time -l`, converted from bytes to MiB. It covers the entire test process, including fixture generation, all builds, queries and any refreshes. It cannot isolate the memory cost of a single query.

<details>
<summary>Measured samples in run order</summary>

```text
kernel
build median=13.64492775s samples=[13.570749208s 13.610085666s 13.64492775s 13.673898667s 13.669190125s]
fixture=kernel regular=97293 indexed=97246 blocks_files=11 cache_bytes=103540712
spin_lock_irqsave all median=122.4395ms samples=[122.458084ms 122.898959ms 122.300667ms 122.4395ms 121.566125ms]
spin_lock_irqsave matches=15911 files=3441 first500=14.486292ms samples=[14.486292ms 14.46625ms 15.0785ms 14.771917ms 14.156375ms]
dma_alloc_coherent all median=68.708625ms samples=[68.117458ms 68.792042ms 68.708625ms 69.248791ms 68.199708ms]
dma_alloc_coherent matches=2024 files=850 first500=36.453791ms samples=[36.063708ms 36.800292ms 36.233083ms 38.015041ms 36.453791ms]
TODO all median=1.304637708s samples=[1.306800792s 1.300279334s 1.30481075s 1.304637708s 1.302680167s]
TODO matches=6429 files=3185 first500=124.1555ms samples=[124.654333ms 124.1555ms 124.89975ms 123.509583ms 123.961459ms]
prompt all median=439.798916ms samples=[441.490458ms 435.817334ms 439.694917ms 439.798916ms 440.522917ms]
prompt matches=1120 files=331 first500=338.349208ms samples=[338.953625ms 334.158542ms 337.360709ms 338.349208ms 338.441ms]
637190144  maximum resident set size (bytes)

logs
build median=2.534095791s samples=[2.552640417s 2.534095791s 2.531369042s 2.545353333s 2.52999275s]
fixture=logs regular=14 indexed=14 blocks_files=14 cache_bytes=34871227
ConnectionTimeoutException all median=25.223792ms samples=[25.213417ms 25.319083ms 25.223792ms 25.4485ms 25.007583ms]
ConnectionTimeoutException matches=14 files=14
connectiontimeoutexception all median=110.286292ms samples=[110.286292ms 110.298709ms 110.01075ms 110.018584ms 110.51625ms]
connectiontimeoutexception matches=14 files=14
append refresh median=68.993333ms samples=[68.188542ms 68.554875ms 68.993333ms 70.273916ms 69.561ms]
156925952  maximum resident set size (bytes)

json
build median=393.948042ms samples=[393.948042ms 395.59725ms 391.377958ms 411.561583ms 389.091792ms]
fixture=json regular=1 indexed=1 blocks_files=1 cache_bytes=2612763
ConnectionTimeoutException all median=255.292µs samples=[246.291µs 796.833µs 255.292µs 217.125µs 306.541µs]
ConnectionTimeoutException matches=1 files=1
connectiontimeoutexception all median=2.918833ms samples=[2.900917ms 3.116542ms 2.918833ms 3.038542ms 2.824958ms]
connectiontimeoutexception matches=1 files=1
98418688  maximum resident set size (bytes)
```

</details>

## Verification

Final successful checks (logs retained under `docs/performance/`):

```sh
go test ./... -skip 'SSH|OpenSSH' -count=1 -timeout=300s
go test -race ./internal/app ./internal/repository -run '<targeted cancellation/ABA/cache/publication tests>' -count=1 -timeout=120s
go tool mygo vet .
```

The all-package non-SSH suite passed, including existing behavior suites for snapshot files, CommitFiles/numstat totals, commit ordering/pagination, commit activities, diff hunk/state behavior and UI publication. The targeted race suite passed. MyGo vet passed.

An earlier unfiltered repository run reached four credential-dependent failures in `TestOpenSSHWorkspaceVisualRebasePlanRealOpenSSH`, `TestOpenSSHWorkspaceRealOpenSSH`, `TestOpenSSHWorkspaceRecoveryRealOpenSSH`, and `TestSSHUnbornBranchHistoryIsEmpty`, all during local OpenSSH handshake authentication. They are not represented as passing; final all-package verification explicitly excludes SSH/OpenSSH integration. No production SSH code was changed.

## Raw evidence index

- [`baseline-repository.txt`](performance/baseline-repository.txt), [`baseline-app.txt`](performance/baseline-app.txt): saved baseline benchmark runs with commands and variant order.
- [`baseline-repository-pprof.txt`](performance/baseline-repository-pprof.txt), [`baseline-app-pprof.txt`](performance/baseline-app-pprof.txt), [`baseline-focused-pprof.txt`](performance/baseline-focused-pprof.txt): CPU/allocation and focused list/diff baseline profiles.
- [`after-repository.txt`](performance/after-repository.txt), [`after-app.txt`](performance/after-app.txt), corresponding [`after-repository-pprof.txt`](performance/after-repository-pprof.txt) and [`after-app-pprof.txt`](performance/after-app-pprof.txt): final complete benchmark/profile captures.
- [`ab-repository-interleaved.txt`](performance/ab-repository-interleaved.txt), [`ab-app-interleaved.txt`](performance/ab-app-interleaved.txt), [`ab-core-balanced.txt`](performance/ab-core-balanced.txt): final old/new comparisons with explicit order in each header.
- [`test-first-red-app.txt`](performance/test-first-red-app.txt), [`test-first-red-repository.txt`](performance/test-first-red-repository.txt): pre-implementation red results.
- [`rejected-combined-read.txt`](performance/rejected-combined-read.txt): rejected combined CommitFiles candidate; not the final implementation.
- [`go-test-nonssh.txt`](performance/go-test-nonssh.txt), [`race-target.txt`](performance/race-target.txt), [`mygo-vet.txt`](performance/mygo-vet.txt), [`verification-status.txt`](performance/verification-status.txt): final verification results for that captured performance revision, with the non-SSH scope stated above.
