package repository

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"
)

// HeadWorkSession tells which commits are only here, and which ones the branch
// checked out added.
type HeadWorkSession interface {
	// HeadWork reads them for head, the commit checked out. known is the State
	// of the last answer for that head: with no branch moved since, changed is
	// false and no history is walked. others are commits checked out elsewhere
	// without a branch.
	HeadWork(ctx context.Context, head, known string, others ...string) (work HeadWork, changed bool, err error)
	// BranchWork is Unpushed and Own of another branch, a full ref name or a
	// commit, as of the answer head holds for the one checked out.
	BranchWork(ctx context.Context, branch string, head HeadWork) (HeadWork, error)
}

// HeadWork is what has not left this repository, and what a branch added. The
// answer goes by the remote branches as last fetched or pushed.
type HeadWork struct {
	// State stands for where every branch was when this was read.
	State string
	// HasRemote says that there is a remote branch at all. Without one nothing
	// is called unpushed: it would be every commit.
	HasRemote bool
	// Local are the commits of every local branch, of HEAD and of the others
	// asked for that no remote branch has. Unpushed are those of HEAD.
	Local, Unpushed []string
	// Own are HEAD's commits that Bases, the default branches, do not have.
	Own   []string
	Bases []string
	// BaseRefs are the full names of Bases.
	BaseRefs []string
	// Fork is the commit of the default branch that HEAD's own line left from.
	Fork string
	// LocalMore and OwnMore say that a list was cut at headWorkLimit.
	LocalMore, OwnMore bool
}

// headWorkLimit bounds each list. A list cut there is still right in all it has.
const headWorkLimit = 50000

func (s *gitSession) HeadWork(ctx context.Context, head, known string, others ...string) (HeadWork, bool, error) {
	if s.jj.enabled() || head == "" {
		return HeadWork{}, false, fmt.Errorf("read unpushed commits: not possible here")
	}
	var refs bytes.Buffer
	if err := s.streamGitOutput(ctx, "read branches", nil, "", &refs, "for-each-ref",
		"--format=%(refname)%00%(objectname)%00%(symref)%00%(HEAD)", "refs/heads", "refs/remotes"); err != nil {
		return HeadWork{}, false, err
	}
	sum := sha256.New()
	sum.Write([]byte(head + "\x00" + strings.Join(others, "\x00") + "\x00"))
	sum.Write(refs.Bytes())
	work := HeadWork{State: hex.EncodeToString(sum.Sum(nil))}
	if work.State == known {
		return work, false, nil
	}
	var bases []string
	bases, work.HasRemote = headWorkBases(refs.String())
	work.BaseRefs = bases
	for _, base := range bases {
		work.Bases = append(work.Bases, strings.TrimPrefix(strings.TrimPrefix(base, "refs/remotes/"), "refs/heads/"))
	}

	var local, own commitWalk
	var localErr, ownErr error
	var reads sync.WaitGroup
	if work.HasRemote {
		// The commit of a worktree that is long gone may be gone too.
		revs := append([]string{"--ignore-missing", head}, others...)
		reads.Go(func() { local, localErr = s.walkCommits(ctx, append(revs, "--branches", "--not", "--remotes")...) })
	}
	if len(bases) > 0 {
		reads.Go(func() { own, ownErr = s.walkCommits(ctx, append([]string{head, "--not"}, bases...)...) })
	}
	reads.Wait()
	if localErr != nil {
		return HeadWork{}, false, localErr
	}
	if ownErr != nil {
		return HeadWork{}, false, ownErr
	}
	work.Local, work.LocalMore = local.hashes, local.more
	work.Unpushed = local.reached(head)
	work.Own, work.OwnMore = own.hashes, own.more
	work.Fork = own.leftFrom(head)
	return work, true, nil
}

func (s *gitSession) BranchWork(ctx context.Context, branch string, head HeadWork) (HeadWork, error) {
	if s.jj.enabled() || !strings.HasPrefix(branch, "refs/") && !isCommitHash(branch) {
		return HeadWork{}, fmt.Errorf("read what %q has: not possible here", branch)
	}
	work := HeadWork{State: head.State, HasRemote: head.HasRemote, Bases: head.Bases, BaseRefs: head.BaseRefs}
	var unpushed, own commitWalk
	var unpushedErr, ownErr error
	var reads sync.WaitGroup
	if work.HasRemote {
		reads.Go(func() { unpushed, unpushedErr = s.walkCommits(ctx, branch, "--not", "--remotes") })
	}
	if len(work.BaseRefs) > 0 {
		reads.Go(func() { own, ownErr = s.walkCommits(ctx, append([]string{branch, "--not"}, work.BaseRefs...)...) })
	}
	reads.Wait()
	if unpushedErr != nil {
		return HeadWork{}, unpushedErr
	}
	if ownErr != nil {
		return HeadWork{}, ownErr
	}
	work.Unpushed, work.LocalMore = unpushed.hashes, unpushed.more
	work.Own, work.OwnMore = own.hashes, own.more
	return work, nil
}

// headWorkBases picks the default branches a branch is measured against: that
// of every remote, so that a fork that lags behind does not make others' work
// look like the branch's. Without a remote it is the local one, unless that is
// checked out.
func headWorkBases(refs string) (bases []string, hasRemote bool) {
	usual := []string{"main", "master", "trunk", "develop"}
	exists, current := map[string]bool{}, ""
	heads := map[string]string{} // a remote's HEAD
	var remotes []string
	for line := range strings.SplitSeq(refs, "\n") {
		fields := strings.Split(line, "\x00")
		if len(fields) != 4 {
			continue
		}
		name, target := fields[0], fields[2]
		exists[name] = true
		if fields[3] == "*" {
			current = name
		}
		rest, remote := strings.CutPrefix(name, "refs/remotes/")
		if !remote {
			continue
		}
		hasRemote = true
		if target != "" && strings.HasSuffix(name, "/HEAD") {
			heads[strings.TrimSuffix(rest, "/HEAD")] = target
		}
		// A remote's name may hold a slash; one of these branches ends it.
		if owner, branch, ok := cutLast(rest, "/"); ok && (branch == "HEAD" || slices.Contains(usual, branch)) && !slices.Contains(remotes, owner) {
			remotes = append(remotes, owner)
		}
	}
	for _, remote := range remotes {
		if target := heads[remote]; target != "" {
			// A HEAD can outlive the branch it names.
			if exists[target] {
				bases = append(bases, target)
				continue
			}
		}
		if strings.Contains(remote, "/") {
			// Most likely a branch such as origin/feature/main.
			continue
		}
		for _, name := range usual {
			if ref := "refs/remotes/" + remote + "/" + name; exists[ref] {
				bases = append(bases, ref)
				break
			}
		}
	}
	if len(bases) > 0 {
		return bases, hasRemote
	}
	for _, name := range usual {
		if ref := "refs/heads/" + name; exists[ref] && ref != current {
			return []string{ref}, hasRemote
		}
	}
	return nil, hasRemote
}

func cutLast(text, sep string) (before, after string, found bool) {
	if i := strings.LastIndex(text, sep); i >= 0 {
		return text[:i], text[i+len(sep):], true
	}
	return text, "", false
}

// commitWalk is a list of commits, newest first, with their parents.
type commitWalk struct {
	hashes  []string
	parents map[string][]string
	more    bool
}

func (s *gitSession) walkCommits(ctx context.Context, revs ...string) (commitWalk, error) {
	var out bytes.Buffer
	args := append([]string{"rev-list", "--parents", "--max-count=" + strconv.Itoa(headWorkLimit+1)}, revs...)
	if err := s.streamGitOutput(ctx, "read unpushed commits", nil, "", &out, append(args, "--")...); err != nil {
		return commitWalk{}, err
	}
	walk := commitWalk{parents: map[string][]string{}}
	for line := range strings.Lines(out.String()) {
		hashes := strings.Fields(line)
		if len(hashes) == 0 {
			continue
		}
		if len(walk.hashes) == headWorkLimit {
			walk.more = true
			break
		}
		walk.hashes = append(walk.hashes, hashes[0])
		walk.parents[hashes[0]] = hashes[1:]
	}
	return walk, nil
}

// reached are the commits of the walk that head has. Whatever lies between
// head and a commit no remote has is on no remote either, so that the walk has
// the whole way there.
func (w commitWalk) reached(head string) []string {
	seen := map[string]bool{}
	next := []string{head}
	for len(next) > 0 {
		hash := next[len(next)-1]
		next = next[:len(next)-1]
		if _, listed := w.parents[hash]; !listed || seen[hash] {
			continue
		}
		seen[hash] = true
		next = append(next, w.parents[hash]...)
	}
	var hashes []string
	for _, hash := range w.hashes {
		if seen[hash] {
			hashes = append(hashes, hash)
		}
	}
	return hashes
}

// leftFrom follows head's first parents to the first commit the walk does not
// have. Merging the default branch in later does not move it.
func (w commitWalk) leftFrom(head string) string {
	hash := head
	for range w.hashes {
		parents, listed := w.parents[hash]
		if !listed {
			break
		}
		if len(parents) == 0 {
			return "" // a history of its own
		}
		hash = parents[0]
	}
	if _, listed := w.parents[hash]; listed || w.more || hash == head {
		return ""
	}
	return hash
}
