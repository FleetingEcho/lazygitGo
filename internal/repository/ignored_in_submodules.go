package repository

import (
	"fmt"
	"path"
	"strings"
)

// ignoredInSubmodules is for git submodule update, which checks another commit
// out in each submodule and writes over the ignored files there. options are
// those after "update".
func (s *gitSession) ignoredInSubmodules(dir string, options []string) error {
	recursive, remote := false, false
	var paths []string
	for i, option := range options {
		switch option {
		case "--recursive":
			recursive = true
		case "--remote":
			remote = true
		case "--":
			paths = options[i+1:]
		}
		if paths != nil {
			break
		}
	}
	names, err := s.ignoredBelow(dir, "", "", paths, recursive, remote)
	if err != nil {
		return err
	}
	return overwritten(names, "checkout")
}

// ignoredBelow looks at the submodules that tree records, "" for the index, in
// the working tree dir. prefix is where that is in the one it began with.
func (s *gitSession) ignoredBelow(dir, tree, prefix string, paths []string, recursive, remote bool) ([]string, error) {
	list := []string{"ls-files", "--stage", "-z"}
	if tree != "" {
		list = []string{"ls-tree", "-r", "--full-tree", "-z", tree}
	}
	entries, err := s.gitNames(dir, list...)
	if err != nil {
		return nil, nil // not a repository yet; the update says so
	}
	root := dir
	if root == "" {
		root = s.git.RepoPaths.WorktreePath()
	}
	var found []string
	for _, entry := range entries {
		meta, name, ok := strings.Cut(entry, "\t")
		fields := strings.Fields(meta)
		if !ok || len(fields) != 3 || fields[0] != "160000" || !amongPaths(name, paths) {
			continue
		}
		target := fields[1]
		if tree != "" {
			target = fields[2]
		}
		sub := s.joinPath(root, name)
		if _, err := s.fileService().Lstat(s.joinPath(sub, ".git")); err != nil {
			continue // it is made new, in a folder that has to be empty
		}
		if remote {
			if target, err = s.submoduleTip(root, sub, name); err != nil {
				return nil, fmt.Errorf("look at the remote of submodule %s: %w", name, err)
			}
		} else if err := s.bringCommit(sub, target); err != nil {
			return nil, fmt.Errorf("fetch submodule %s: %w", name, err)
		}
		added, err := s.missingFromIndex(sub, target)
		if err != nil {
			return nil, fmt.Errorf("compare submodule %s: %w", name, err)
		}
		here, err := s.ignoredAmong(sub, added)
		if err != nil {
			return nil, err
		}
		for _, file := range here {
			found = append(found, path.Join(prefix, name, file))
		}
		if recursive {
			below, err := s.ignoredBelow(sub, target, path.Join(prefix, name), nil, true, remote)
			if err != nil {
				return nil, err
			}
			found = append(found, below...)
		}
	}
	return found, nil
}

func amongPaths(name string, paths []string) bool {
	if len(paths) == 0 {
		return true
	}
	for _, wanted := range paths {
		wanted = path.Clean(strings.ReplaceAll(wanted, `\`, "/"))
		if wanted == "." || name == wanted || strings.HasPrefix(name, wanted+"/") || strings.HasPrefix(wanted, name+"/") {
			return true
		}
	}
	return false
}

// bringCommit fetches a commit that a repository does not have, as an update of
// the submodule would.
func (s *gitSession) bringCommit(dir, commit string) error {
	has := func() bool {
		_, err := s.gitNames(dir, "cat-file", "-e", commit+"^{commit}")
		return err == nil
	}
	if has() {
		return nil
	}
	fetch := func(args ...string) error {
		return s.cmd.New(append([]string{"git", "-C", dir, "fetch", "--quiet"}, args...)).PromptOnCredentialRequest(nil).Run()
	}
	if err := fetch(); err != nil {
		return safeNetworkError(err, false)
	}
	if has() {
		return nil
	}
	if err := fetch(s.submoduleRemote(dir), commit); err != nil {
		return safeNetworkError(err, false)
	}
	return nil
}

func (s *gitSession) submoduleRemote(dir string) string {
	if branch, err := s.gitText("-C", dir, "symbolic-ref", "--quiet", "--short", "HEAD"); err == nil {
		if remote, err := s.gitText("-C", dir, "config", "--get", "branch."+branch+".remote"); err == nil && remote != "" {
			return remote
		}
	}
	if remotes, err := s.gitText("-C", dir, "remote"); err == nil {
		if names := strings.Fields(remotes); len(names) == 1 {
			return names[0]
		}
	}
	return "origin"
}

// submoduleTip is the commit that git submodule update --remote checks out.
func (s *gitSession) submoduleTip(root, sub, name string) (string, error) {
	remote := s.submoduleRemote(sub)
	branch := "HEAD"
	if output, err := s.gitText("-C", root, "config", "--file", ".gitmodules", "--get-regexp", `^submodule\..*\.path$`); err == nil {
		for line := range strings.SplitSeq(output, "\n") {
			key, value, ok := strings.Cut(line, " ")
			if !ok || value != name {
				continue
			}
			key = strings.TrimSuffix(key, ".path") + ".branch"
			if set, err := s.gitText("-C", root, "config", "--get", key); err == nil && set != "" {
				branch = set
			} else if set, err := s.gitText("-C", root, "config", "--file", ".gitmodules", "--get", key); err == nil && set != "" {
				branch = set
			}
		}
	}
	if branch == "." {
		current, err := s.gitText("-C", root, "symbolic-ref", "--short", "HEAD")
		if err != nil {
			return "", err
		}
		branch = current
	}
	if err := s.cmd.New([]string{"git", "-C", sub, "fetch", "--quiet", remote}).PromptOnCredentialRequest(nil).Run(); err != nil {
		return "", safeNetworkError(err, false)
	}
	tip, err := s.gitText("-C", sub, "rev-parse", "--verify", "refs/remotes/"+remote+"/"+branch+"^{commit}")
	if err != nil && branch == "HEAD" {
		// Not every clone notes the remote's default branch.
		var output string
		if output, err = s.gitText("-C", sub, "ls-remote", remote, "HEAD"); err == nil {
			tip, _, _ = strings.Cut(output, "\t")
		}
	}
	return tip, err
}
