package repository

import (
	"context"
	"path"
	"strings"
)

// IgnoredLostError stops an action that would delete ignored files with a
// folder, which Git does without a word. LoseIgnored lets it go ahead.
type IgnoredLostError struct {
	// Files are relative to the folder; one that is ignored as a whole stands
	// for what is in it and ends in a slash.
	Files []string
	// Again repeats the action once the user agreed.
	Again func()
}

func (e *IgnoredLostError) Error() string {
	return "these ignored files would be deleted:\n\t" + strings.Join(e.Files, "\n\t")
}

type loseIgnoredKey struct{}

// LoseIgnored is a context for an action whose user knows which ignored files
// it deletes.
func LoseIgnored(ctx context.Context) context.Context {
	return context.WithValue(ctx, loseIgnoredKey{}, true)
}

// LosesIgnored says that ctx is one of LoseIgnored.
func LosesIgnored(ctx context.Context) bool { return ctx.Value(loseIgnoredKey{}) != nil }

// IgnoredFiles are the ignored files of a working tree, but for those the system
// writes by itself. git runs a Git command there.
func IgnoredFiles(git func(args ...string) (string, error)) ([]string, error) {
	output, err := git("ls-files", "--others", "--ignored", "--exclude-standard", "--directory", "-z")
	if err != nil {
		return nil, err
	}
	var files []string
	for name := range strings.SplitSeq(output, "\x00") {
		switch path.Base(name) {
		case ".", ".DS_Store", "Thumbs.db", "desktop.ini":
		default:
			files = append(files, name)
		}
	}
	return files, nil
}

// ignoredOutside are the ignored files a sparse checkout of the folders kept
// deletes: Git removes a tracked folder it no longer needs whole when all else
// in it is ignored. It keeps the files right in the folders above those kept.
func (s *gitSession) ignoredOutside(worktree string, kept []string) ([]string, error) {
	ignored, err := IgnoredFiles(func(args ...string) (string, error) {
		output, _, err := s.cmd.New(append([]string{"git", "-C", worktree}, args...)).DontLog().RunWithOutputs()
		return output, err
	})
	if err != nil || len(ignored) == 0 {
		return nil, err
	}
	inside, above := map[string]bool{}, map[string]bool{".": true}
	for _, folder := range kept {
		folder = path.Clean(strings.Trim(folder, "/"))
		inside[folder] = true
		for folder = path.Dir(folder); !above[folder]; folder = path.Dir(folder) {
			above[folder] = true
		}
	}
	tracked := map[string]bool{}
	names, err := s.gitNames(worktree, "ls-files", "--full-name", "-z")
	if err != nil {
		return nil, err
	}
	for _, name := range names {
		for folder := path.Dir(name); folder != "." && !tracked[folder]; folder = path.Dir(folder) {
			tracked[folder] = true
		}
	}
	var lost []string
	for _, name := range ignored {
		// The topmost folder of it that is not needed decides.
		for at := 0; ; {
			cut := strings.IndexByte(name[at:], '/')
			if cut < 0 {
				break
			}
			folder := name[:at+cut]
			at += cut + 1
			if inside[folder] {
				break
			}
			if !above[folder] {
				if tracked[folder] {
					lost = append(lost, name)
				}
				break
			}
		}
	}
	return lost, nil
}
