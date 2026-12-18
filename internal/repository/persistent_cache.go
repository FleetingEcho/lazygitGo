package repository

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
)

// persistentCacheDir is where the results of reads that scan a whole history
// are kept between runs, for the Overview; "" keeps none. It lies in the app's
// own cache folder, so nothing is written into the repository.
var persistentCacheDir atomic.Value

// SetPersistentCacheDirectory says where those results are cached.
func SetPersistentCacheDirectory(dir string) { persistentCacheDir.Store(dir) }

func persistentCacheDirectory() string {
	dir, _ := persistentCacheDir.Load().(string)
	return dir
}

// persistentCacheVersion is bumped when a cached value's shape changes.
const persistentCacheVersion = 1

type persistentCacheFile struct {
	Version int             `json:"version"`
	Key     string          `json:"key"`
	Value   json.RawMessage `json:"value"`
}

// persistentCacheUsable reports whether results can be kept for this
// repository. A remote repository is read through its own session.
func (s *gitSession) persistentCacheUsable() bool {
	return persistentCacheDirectory() != "" && s.sshClient == nil && s.remote == nil && !s.jj.enabled()
}

// PersistentCacheKey names the folder that holds a repository's saved results,
// from its working-tree path. The app uses it to remove them when the
// repository is forgotten, and to find the ones no repository owns any more.
func PersistentCacheKey(root string) string {
	digest := sha256.Sum256([]byte(filepath.Clean(root)))
	return hex.EncodeToString(digest[:16])
}

// persistentCacheFolder is where one repository's results are kept.
func (s *gitSession) persistentCacheFolder() string {
	return filepath.Join(persistentCacheDirectory(), PersistentCacheKey(s.git.RepoPaths.WorktreePath()))
}

// persistentCachePath names the file of one result of one repository.
func (s *gitSession) persistentCachePath(name string) string {
	digest := sha256.Sum256([]byte(name))
	return filepath.Join(s.persistentCacheFolder(), hex.EncodeToString(digest[:8])+".json")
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
	dir := s.persistentCacheFolder()
	if os.MkdirAll(dir, 0o700) != nil {
		return
	}
	temp, err := os.CreateTemp(dir, "overview-*.tmp")
	if err != nil {
		return
	}
	_, werr := temp.Write(data)
	cerr := temp.Close()
	if werr != nil || cerr != nil || os.Rename(temp.Name(), s.persistentCachePath(name)) != nil {
		_ = os.Remove(temp.Name())
	}
}

// historyCacheKey names the commits a history read depends on: where HEAD and
// every local and remote branch point. branch limits it to one branch.
func (s *gitSession) historyCacheKey(branch string) string {
	if !s.persistentCacheUsable() {
		return ""
	}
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
