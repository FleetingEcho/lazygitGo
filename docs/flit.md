# How Flit works

Flit is lazygitGo's built-in code search engine. It is written in Go, runs on Windows, macOS and Linux, and has no dependency on another search tool. Search in the Editor (`Ctrl+Shift+F`) always goes through it. This page explains what it does, why the index is small, and what happens between typing a query and seeing a result.

[中文版](flit-CN.md) · [Back to the README](../README.md#flit-code-search)

## The idea in one paragraph

Flit does not search the repository. It keeps a small index that answers one question: **which files could contain this text?** The answer is always a superset of the true matches. lazygitGo then reads only those candidate files and runs an exact matcher over them, which finds every line and column. Because the index never stores positions, it stays a few percent of the size of the source it covers.

```
 query ──► analyse ──► index lookup ──► candidate files ──► exact matcher ──► results
            (literals)   (trigram lists)   (a superset)       (line, column)    (ranked)
```

## 1. Trigrams

A trigram is any three consecutive bytes. The text `spin_lock` contains `spi`, `pin`, `in_`, `n_l`, `_lo`, `loc` and `ock`. If a file contains `spin_lock`, it must contain all seven of those trigrams, so any file missing one of them can be ruled out without being read.

All trigrams are stored case-folded (ASCII `A–Z` become `a–z`). One index therefore serves both case-sensitive and case-insensitive searches. The case-sensitive search checks the exact case later, in the matcher.

## 2. Keeping the index small

A classic trigram index stores a list of files for every trigram in the repository. That is large. Flit stores far less, in two tiers.

**Main tier: the rarest trigram per window.** For every window of seven bytes in a file, Flit looks at the five trigrams inside it and keeps only the one that is least common in the repository. A query is split into the same windows and picks the same trigram, so a long literal is found through a few very selective lists instead of dozens of common ones. The frequency table is built from a sample of the repository's own files when the index is created and is stored in the index, so a query always chooses the same trigram a file did.

**Short tier: complete lists for common trigrams.** Literals of three to six bytes are too short to form a seven-byte window. For these, Flit keeps complete lists for the 1,024 most common trigrams in the repository, which are the ones identifiers are made of.

**Compact lists.** Each list of file numbers is stored in whichever of four forms is smallest: varint gaps, a bitmap, bit-packed blocks of 128 gaps, or a marker that says the trigram appears in nearly every file and so says nothing. The index file carries a checksum, and a query reads only the lists it needs.

On a Linux kernel worktree (97,035 files) the index takes about 97.6 MB, including the file manifest, and builds in about 13 seconds. See the [README](../README.md#flit-code-search) for the measured query times.

## 3. Turning a query into a lookup

- **Plain text** becomes a single literal: the file must contain it.
- **Regular expressions** are analysed with Go's regular expression parser. Flit extracts the literal text that every match must contain and combines it with AND (concatenation) and OR (alternation). For example `foo(bar|baz)qux` needs `foobarqux` or `foobazqux`. Anything it cannot reason about, such as `.*` or a character class, contributes no condition.
- **Whole word** and **match case** do not change the lookup. They are enforced by the matcher.

If a query cannot narrow anything down because it is shorter than three bytes, is too general, or is case-insensitive over non-ASCII text, Flit says so and the matcher checks every indexed file instead. This still works. It only takes longer.

## 4. Verifying and positioning

The index only names candidates. For each one the matcher reads the file, applies your options (case, whole word, regular expression, include and exclude globs, folder scope) and finds every line and column. Files are read in parallel. A file past its size limit (see below), or containing a NUL byte, is skipped.

Since the matcher reads the file at that moment, a result is never based on an old copy. A match that no longer exists on disk is dropped. Jumping to a result opens the file at the matched line and selects the text, with some code left above it so sticky scroll headers do not cover it.

## 5. What is and is not indexed

Indexing is on by default for each local repository and starts in the background when you open it.

Not indexed and not searched:

- **Binary files**, recognised by extension: images, audio and video, archives, executables and libraries, fonts, PDFs, office documents, databases, model weights and the like. They hold no text to find, and a file that turns out to contain NUL bytes is treated as binary too.
- **Files that are too big.** A data file (`.json`, `.jsonl`, `.svg`, `.xml`, `.csv`, `.yaml`, `.sql`, `.log`, `.md`, `.html`, `.js`, `.lock` and similar) is searched up to **128 MiB**. Any other file is searched up to **8 MiB**. A file past its limit is skipped whatever it holds, and the index button's tooltip lists it as "Not searched". To look inside one, open it and search in the editor.
- Folders that hold other people's code or generated output, found by well-known names (`third_party`, `Pods`, `generated`, caches and virtual environments) and by what they contain. The list appears in the index button's tooltip as "Skipping N folders".
- Anything you list in your own search exclusions, and files Git ignores.

Everything else is indexed, including minified files, lock files and very large JSON. Only a couple of files bigger than 8 MiB are read into memory at the same time.

**Size limit.** A repository may put at most a set amount of source into its index (default 10 GiB, adjustable from 1 to 50 GiB in **Settings → Cache**). Over the limit, search is unavailable until you raise it, or you can click the index button and choose to index that repository anyway.

SSH workspaces do not use Flit. Their searches run on the remote host.

## 6. Keeping it current

The index does not need to be rebuilt every time a file changes.

- **Live updates.** After the first build, Flit watches the working tree (FSEvents on macOS, file system notifications elsewhere). A changed file is re-read and its trigrams are held in a small in-memory overlay on top of the index file: new contents are added, deleted files are removed. Queries consult the base index and the overlay together, so a saved edit is searchable almost at once. The overlay is saved to disk so a restart does not lose it.
- **Compaction.** When the overlay grows past 64 MiB, Flit rebuilds the index in the background and replaces it atomically. Searches keep working on the old one meanwhile.
- **Freshness checks.** Every ten minutes while you are in the Editor, and whenever you return to a repository, Flit compares each file's size and modification time with what it recorded. Anything that changed behind its back is picked up.
- **Atomic builds.** A build happens in a staging folder and is renamed into place only when complete, under a per-repository lock. A crash, a cancelled build or a full disk never leaves a half-written index.

Replacing text in many files (Replace All) re-reads only the files that matched, then lets the live update catch up.

## 7. Unsaved text

Flit indexes what is on disk. Text you have typed but not saved lives in the Editor's buffers, so the buffers are searched separately, from memory, and merged with the disk results:

- A file with unsaved changes is searched by its buffer, and its old disk copy is left out, so you never see stale matches for text you already changed.
- New `Untitled` tabs can be searched, even in a folder with no repository or while the index is still building. The panel then says only unsaved tabs are being searched.
- Replace All edits those buffers in place and leaves them unsaved, so Undo works. It never saves a file you had not saved.

## 8. Ordering results

The first 500 matches appear while Flit is still searching. Files are ranked, not just listed by path:

1. Files whose name contains the query and are not tests.
2. Other source files.
3. Documentation, tests, vendored and generated files.

Within a tier, a fuzzy score on the path decides, then shallower paths, then alphabetical order. Unsaved buffers get a boost, because they are usually what you are working on.

## 9. Files on disk

Each repository has its own folder under the application cache, named by a hash of its real path:

| File | Contents |
| --- | --- |
| `trigram.idx` | The index (format `TRG1`): the frequency table, the file names, the two tiers of lists, and a checksum. |
| manifest | The repository path, exclusions, size and modification time of every indexed file, counts, and how long the build took. |
| `delta.idx` | The saved live-update overlay. |

**Settings → Cache** shows their size and can clear them. They are recreated when needed. The index button in the repository header shows the state (building, ready, stopped, too large), and the dialog behind it has **Reindex**, which deletes the index and builds a new one.

## 10. Compared with Zoekt

lazygitGo used [Zoekt](https://github.com/sourcegraph/zoekt) for search before Flit. Zoekt is a good engine, built to serve many repositories from a server. Flit is built for a different job: one developer, one working tree on their own machine, files changing under them all day. The differences below are about design. This page does not include a side-by-side benchmark of the two, so it makes no claim about relative speed beyond what the design implies.

| | Zoekt | Flit |
| --- | --- | --- |
| What the index stores | Trigrams with the position of every occurrence, and a compressed copy of the file contents | Which files contain a trigram, and only the rarest trigram per seven-byte window. No positions and no copy of the contents |
| Index size | Of the same order as the source, because it holds positions and contents | A few percent of the source (97.6 MB for the 97,035-file Linux kernel tree) |
| Reading a result | From the index's copy of the file | From the file on disk at that moment, so it is never stale and the index holds no duplicate of your code |
| Process model | Separate indexing and web server programs | A package inside the app. No extra process, port or install |
| Keeping current | Re-index a repository or shard when it changes | Watch the working tree and apply each saved file to an in-memory overlay, so an edit is searchable at once without a rebuild |
| Unsaved text | Not part of the index | Unsaved tabs and `Untitled` tabs are searched from memory and shadow the disk copy |
| Where it works | A tool you set up and run | Windows, macOS and Linux, on by default, with no setup |
| Building the index | Built as indexing shards | One streaming pass that is atomic and cancellable, using a frequency sample of your own repository to choose trigrams |

**Where Flit is more efficient:**

- **Disk and memory.** Dropping positions and file contents is what makes the index small, so there is less to write on a build and less to map when searching. It is also why an index for a very large repository is practical to keep for every repository you open.
- **Staying current.** A Zoekt-style flow re-indexes when a repository changes. Flit applies a single saved file in milliseconds and compacts later, so editing and searching do not fight each other.
- **What you are editing.** Searching reads your unsaved buffers, and Replace All can change them without saving, which a server index cannot offer.
- **Nothing to run.** No daemon, port, configuration or separate update step.

**Where Zoekt is stronger, and what Flit gives up:**

- **Reading results without touching files.** Zoekt can build results from the index's own copy of the contents. Flit reads each candidate file from disk, so a query with a huge number of candidate files costs more I/O. Unselective queries (very short or very general ones) make Flit check every indexed file, which is slower than a positional index.
- **Many repositories and branches.** Zoekt is made to serve thousands of repositories and indexes branches. Flit indexes the checked-out working tree of one repository at a time.
- **Symbol-aware ranking.** Zoekt can rank using symbols from a code parser. Flit ranks by file name, path, and source versus tests, not by symbol definitions.

The measured numbers for Flit are in the [README](../README.md#flit-code-search).

## Source

The index is the small, dependency-free package [`internal/trigindex`](../internal/trigindex): trigram selection, builder, query analysis, and the compact list encodings. How the app drives it (candidate selection, live updates, freshness checks, budget, ranking) is in [`internal/app`](../internal/app) in the files starting with `code_search`.
