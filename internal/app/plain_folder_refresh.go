package app

import (
	"context"
	"encoding/binary"
	"hash/maphash"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// A folder without a repository has no snapshot to say what changed, so its
// files are listed again and compared. The watch says when. Without one, as
// over SSH, the refresh timer does.
const (
	// plainFolderRest is how many times as long as the last read took the next
	// one waits, so that a big folder is not read over and over.
	plainFolderRest = 10
	// plainFolderRecheck is how often a watched folder is read all the same: a
	// network drive may take a watch and never tell of anything.
	plainFolderRecheck = time.Minute
)

type plainFolderState struct {
	// stale says something changed since the last read began.
	stale bool
	busy  bool
	// waiting is set while a read is due once the rest is over.
	waiting bool
	readAt  time.Time
	took    time.Duration
	// seen is the signature of the list shown, and documents that of the open
	// files as they were on disk.
	seen, documents uint64
	documentsKnown  bool
	// run tells the reads of one folder from those of the one open before it.
	run uint64
}

// leavePlainFolder forgets the folder as another one opens.
func (a *app) leavePlainFolder() { a.plainFolder = plainFolderState{run: a.plainFolder.run + 1} }

var plainFolderSeed = maphash.MakeSeed()

// plainFolderWatcher is what watches the folder: nil over SSH, and for one so
// big that only its open folders are listed. It takes a window, as that has the
// main thread on which the page is told.
func (a *app) plainFolderWatcher() repository.WatchingSession {
	if a.repositoryWatchActive == nil || a.location.IsRemote() || !a.code.filesLoaded || a.code.lazy || a.snapshot.Root == "" {
		return nil
	}
	return repository.FolderWatch{Root: a.snapshot.Root}
}

// followPlainFolder starts the watch once the first list says how big the
// folder is. What changes until the watch is set up is found by the next look.
func (a *app) followPlainFolder() {
	if a.cancelRepositoryWatch == nil {
		a.syncRepositoryWatch()
		a.plainFolder.stale = a.plainFolder.stale || a.cancelRepositoryWatch != nil
	} else if a.plainFolderWatcher() == nil {
		a.stopRepositoryWatch()
	}
}

// readPlainFolder lists a folder that is in no repository. opened are the
// folders unfolded in a tree that has only those.
func readPlainFolder(ctx context.Context, root string, remote remoteWorkspaceClient, lazy bool, opened []string) (read codeFilesRead, err error) {
	if lazy {
		read.lazy = true
		read.paths, read.ignoredDirs, err = listFolderTop(root)
		read.topFiles = read.paths
	} else {
		var found plainFileList
		if remote != nil {
			found, err = listPlainRemoteFiles(ctx, remote, root, plainFileLimit)
		} else {
			found, err = listPlainCodeFiles(root)
		}
		read.paths, read.extraDirectories = found.Paths, found.ExtraDirectories
		read.skipped, read.truncated = found.Skipped, found.Truncated
		if read.truncated && remote == nil && err == nil {
			if top, folders, topErr := listFolderTop(root); topErr == nil {
				read.lazy, read.topFiles, read.ignoredDirs, read.extraDirectories = true, top, folders, nil
			}
		}
	}
	if err != nil {
		return read, err
	}
	var hash maphash.Hash
	hash.SetSeed(plainFolderSeed)
	add := func(names []string) {
		for _, name := range names {
			hash.WriteString(name)
			hash.WriteByte(0)
		}
		hash.WriteByte(1)
	}
	if read.lazy {
		add(read.topFiles)
		add(read.ignoredDirs)
		for _, directory := range opened {
			files, folders, err := listFolderTop(filepath.Join(root, filepath.FromSlash(directory)))
			if err != nil {
				continue // gone, or not to be read
			}
			add([]string{directory})
			add(files)
			add(folders)
		}
	} else {
		add(read.paths)
		add(read.extraDirectories)
	}
	read.signature = hash.Sum64()
	return read, nil
}

// refreshPlainFolder lists the folder again if that is due, and shows what
// changed. A read that finds the same draws nothing.
func (a *app) refreshPlainFolder() {
	p := &a.plainFolder
	if !a.editorOnlyWorkspace() || !a.code.filesLoaded || a.code.filesLoading || a.code.fileOperationBusy ||
		p.busy || p.waiting || a.connectionHeld() || a.menuShowing || a.modalOpenExceptDiffFullscreen() {
		return
	}
	since := time.Since(p.readAt)
	if !p.stale && a.cancelRepositoryWatch != nil && since < plainFolderRecheck {
		return
	}
	if rest := plainFolderRest*p.took - since; rest > 0 {
		p.waiting = true
		run := p.run
		safeAfterFunc(rest, func() {
			a.updateChanged(func() bool {
				if run != p.run {
					return false
				}
				p.waiting = false
				if a.repositoryWatchActive == nil || a.repositoryWatchActive() {
					a.refreshPlainFolder()
				}
				return false
			})
		})
		return
	}
	root, lazy, truncated := a.snapshot.Root, a.code.lazy, a.code.filesTruncated
	var client remoteWorkspaceClient
	if a.location.IsRemote() {
		var err error
		if client, err = a.remoteWorkspaceClient(); err != nil {
			return
		}
	}
	var opened []string
	if lazy {
		for directory, loaded := range a.code.ignoredDirs {
			if loaded {
				opened = append(opened, directory)
			}
		}
		slices.Sort(opened)
	}
	documents := a.openDocumentsOnDisk()
	files, token, run := a.code.files, a.code.filesToken, p.run
	ctx := a.repositoryWork.Context()
	p.busy, p.stale = true, false
	go func() {
		defer a.recoverBackground()
		began := time.Now()
		read, err := readPlainFolder(ctx, root, client, lazy, opened)
		if truncated {
			// The list of a folder cut short stays: only the tree is looked at.
			read.truncated = true
			if lazy {
				read.paths = files
			}
		}
		onDisk := documentsSignature(documents)
		took := time.Since(began)
		a.updateChanged(func() bool {
			if run != p.run {
				return false
			}
			p.busy, p.readAt, p.took = false, time.Now(), took
			if token != a.code.filesToken || a.code.filesLoading || !a.code.filesLoaded || a.code.fileOperationBusy || a.menuShowing {
				p.stale = true
				return false
			}
			edited := p.documentsKnown && onDisk != p.documents
			if edited || !p.documentsKnown && len(documents) > 0 {
				a.refreshCleanCodeDocuments()
			}
			p.documents, p.documentsKnown = onDisk, true
			if err != nil || read.signature == p.seen {
				if edited {
					a.checkLanguageServerFiles()
				}
				return false
			}
			p.seen = read.signature
			if read.truncated && !a.code.filesTruncated {
				a.resetCodeSearchIndex()
			}
			a.code.filesTruncated, a.code.lazy, a.code.topFiles = read.truncated, read.lazy, read.topFiles
			a.showCodeFilesRead(read, true)
			a.followPlainFolder()
			return a.workspaceTab == sectionCode
		})
	}()
}

// openDocumentsOnDisk is where the open files are, in the same order each time.
func (a *app) openDocumentsOnDisk() []string {
	var paths []string
	for _, name := range slices.Sorted(maps.Keys(a.code.documents)) {
		document := a.code.documents[name]
		switch {
		case document == nil || !document.localStampKnown:
		case document.diskPath != "":
			paths = append(paths, document.diskPath)
		case !a.location.IsRemote():
			paths = append(paths, filepath.Join(a.snapshot.Root, filepath.FromSlash(name)))
		}
	}
	return paths
}

// documentsSignature changes when one of the files is written.
func documentsSignature(paths []string) uint64 {
	var hash maphash.Hash
	hash.SetSeed(plainFolderSeed)
	for _, path := range paths {
		hash.WriteString(path)
		hash.WriteByte(0)
		if info, err := os.Stat(path); err == nil {
			var numbers [16]byte
			binary.LittleEndian.PutUint64(numbers[:8], uint64(info.Size()))
			binary.LittleEndian.PutUint64(numbers[8:], uint64(info.ModTime().UnixNano()))
			hash.Write(numbers[:])
		}
		hash.WriteByte(1)
	}
	return hash.Sum64()
}
