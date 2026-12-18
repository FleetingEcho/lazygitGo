package repository

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"strings"
)

// persistentCacheDirName is the folder under the Git directory that keeps the
// results of reads that scan a whole history, for the Overview. The file watch
// ignores it, so saving a result never starts a refresh.
const persistentCacheDirName = "lazygitgo/cache"

// persistentCacheVersion is bumped when a cached value's shape changes.
const persistentCacheVersion = 1

type persistentCacheFile struct {
	Version int             `json:"version"`
	Key     string          `json:"key"`
	Value   json.RawMessage `json:"value"`
}

// persistentCacheUsable reports whether results can be kept beside the
// repository. A remote repository is read through its own session.
func (s *gitSession) persistentCacheUsable() bool {
	return s.sshClient == nil && s.remote == nil && !s.jj.enabled()
}

func (s *gitSession) persistentCachePath(name string) string {
	digest := sha256.Sum256([]byte(name))
	return s.joinPath(s.git.RepoPaths.WorktreeGitDirPath(), persistentCacheDirName, hex.EncodeToString(digest[:12])+".json")
}

// loadPersistentCache fills value from the saved result of name when it was
// saved under the same key. A missing, stale or unreadable file reads as a miss.
func (s *gitSession) loadPersistentCache(name, key string, value any) bool {
	if !s.persistentCacheUsable() || key == "" {
		return false
	}
	data, err := os.ReadFile(s.persistentCachePath(name))
	if err != nil {
		return false
	}
	var file persistentCacheFile
	if json.Unmarshal(data, &file) != nil || file.Version != persistentCacheVersion || file.Key != key {
		return false
	}
	return json.Unmarshal(file.Value, value) == nil
}

// savePersistentCache keeps value as the result of name under key. A failure
// only costs the next read its saving.
func (s *gitSession) savePersistentCache(name, key string, value any) {
	if !s.persistentCacheUsable() || key == "" {
		return
	}
	encoded, err := json.Marshal(value)
	if err != nil {
		return
	}
	data, err := json.Marshal(persistentCacheFile{Version: persistentCacheVersion, Key: key, Value: encoded})
	if err != nil {
		return
	}
	path := s.persistentCachePath(name)
	if err := s.fileService().MkdirAll(s.joinPath(s.git.RepoPaths.WorktreeGitDirPath(), persistentCacheDirName), 0o700); err != nil {
		return
	}
	_ = s.fileService().WriteFileAtomic(path, data, 0o600)
}

// historyCacheKey names the commits a history read depends on: where HEAD and
// every local and remote branch point. branch limits it to one branch.
func (s *gitSession) historyCacheKey(branch string) string {
	var text string
	var err error
	if branch == "" {
		text, err = s.cmd.New([]string{"git", "for-each-ref", "--format=%(objectname) %(refname)", "refs/heads", "refs/remotes"}).DontLog().RunWithOutput()
		if err != nil {
			return ""
		}
		head, err := s.cmd.New([]string{"git", "rev-parse", "--verify", "--quiet", "HEAD"}).DontLog().RunWithOutput()
		if err != nil {
			return ""
		}
		text += "HEAD " + strings.TrimSpace(head)
	} else {
		text, err = s.cmd.New([]string{"git", "rev-parse", "--verify", "--quiet", s.qualifyCommitFilterBranch(branch) + "^{commit}"}).DontLog().RunWithOutput()
		if err != nil {
			return ""
		}
	}
	digest := sha256.Sum256([]byte(text))
	return hex.EncodeToString(digest[:])
}
