package app

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// A chat fills in the Workbench's scan of a folder and starts it. What is found is
// for the user to choose from and to add: no tool here adds a thing.

const (
	aiScanTool = "scan_folder_for_workbench"
	// aiScanWait is how long an answer waits for the scan, which goes on.
	aiScanWait = 25 * time.Second
)

func aiScanAction() agentAction {
	return agentAction{
		name: aiScanTool, limit: agentShowLimit, run: scanForWorkbenchAction,
		help: "Look for all Git repositories in a folder and its subfolders, to add them to the Workbench. It opens the Workbench with the scan filled in and running; the user chooses there and presses Add. Use it when the user asks to add the repositories of a folder to the Workbench, in whatever words. It adds nothing by itself: never say that they were added.",
		input: agentInput([]string{"folder"}, map[string]any{
			"folder": agentText("Its full path, or one that begins with ~. The name alone if the user gave no more. For \"the folder of my-app\", look up the path of my-app and give the folder that holds it."),
		}),
	}
}

type folderScan struct {
	Folder string `json:"folder"`
	Done   bool   `json:"finished"`
	New    int    `json:"new_repositories"`
	There  int    `json:"already_in_workbench"`
	Note   string `json:"note"`
}

func scanForWorkbenchAction(c *agentCall) (any, error) {
	var args struct {
		Folder string `json:"folder"`
	}
	if err := c.read(&args); err != nil {
		return nil, err
	}
	folder, err := c.folderNamed(args.Folder)
	if err != nil {
		return nil, err
	}
	var w *workbenchState
	var scan *workbenchScan
	var window *shell
	if err := c.onMain(func() error {
		window = c.frontWindow()
		if a := window.activeApp(); a != nil && (a.workbench == nil || a.workbench.scan == nil) && a.dialogOpen(true, false) {
			return agentFail("busy", "a dialog is open in lazygitGo; nothing was shown")
		}
		for _, t := range window.allTabs() {
			if t.isWorkbench() {
				if t.app.workbench.scan == nil && t.app.dialogOpen(true, false) {
					return agentFail("busy", "a dialog is open in the Workbench; nothing was shown")
				}
				if in := window.windowOf(t); in != window {
					window = in
					in.comeForward()
				}
				break
			}
		}
		window.showWorkbench()
		a := window.activeApp()
		if w = a.workbench; w == nil || w.store == nil {
			return agentFail("internal_error", "the Workbench did not open")
		}
		w.closeScan()
		scan = &workbenchScan{root: folder}
		w.scan = scan
		a.startWorkbenchScan(w, scan, false)
		window.invalidate()
		return nil
	}); err != nil {
		return nil, err
	}
	result := folderScan{Folder: folder}
	began := time.Now()
	return &result, c.until(func() (bool, error) {
		if w.scan != scan {
			return false, agentFail(agentReplaced, "the user closed the scan; nothing was added")
		}
		if scan.problem != "" {
			return false, agentFail("failed", "%s", shorten(redactDiagnostics(scan.problem), 400))
		}
		result.Done, result.New, result.There = scan.done, len(scan.choices), scan.existing
		switch {
		case !scan.done && time.Since(began) < aiScanWait:
			return false, nil
		case !scan.done:
			result.Note = "It is still looking; the counts are of now. Nothing was added: the user chooses in that window, and presses Add."
		case len(scan.choices) == 0:
			result.Note = "There is nothing new to add."
		default:
			result.Note = "They are listed in the window that is open now, ticked except those the user once took out of the Workbench. Nothing was added yet: the user presses Add there."
		}
		return true, nil
	})
}

// folderNamed is a folder of this computer by its path, or by its name where it
// holds, or is beside, repositories that the app knows, or is in the home folder.
func (c *agentCall) folderNamed(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", agentFail("invalid_params", "folder is required")
	}
	if _, remote := canonicalRemoteReference(name); remote {
		return "", agentFail("unsupported", "only folders of this computer can be searched")
	}
	isFolder := func(path string) bool { info, err := os.Stat(path); return err == nil && info.IsDir() }
	if path := namedPath(name); filepath.IsAbs(path) {
		if path = filepath.Clean(path); !isFolder(path) {
			return "", agentFail("target_not_found", "there is no folder %q", shorten(name, 200))
		}
		return path, nil
	}
	all, err := c.knownRepositories()
	if err != nil {
		return "", err
	}
	want, short := filepath.ToSlash(filepath.Clean(name)), squashed(filepath.Base(name))
	var found []string
	looked := map[string]bool{}
	take := func(path string) {
		fits := squashed(filepath.Base(path)) == short
		if strings.Contains(want, "/") {
			fits = strings.HasSuffix(strings.ToLower(filepath.ToSlash(path)), "/"+strings.ToLower(want))
		}
		if fits && short != "" && !slices.Contains(found, path) && isFolder(path) {
			found = append(found, path)
		}
	}
	look := func(dir string) {
		if looked[dir] || len(looked) >= aiFoundMost {
			return
		}
		looked[dir] = true
		if strings.Contains(want, "/") {
			take(filepath.Join(dir, filepath.FromSlash(want)))
		}
		entries, _, _ := readDirUpTo(dir, ignoredFolderEntryLimit)
		for _, entry := range entries {
			take(filepath.Join(dir, entry.Name()))
		}
	}
	if home, err := os.UserHomeDir(); err == nil {
		look(home)
	}
	for _, one := range all {
		if one.Where != "" || !filepath.IsAbs(one.Path) {
			continue
		}
		parent := filepath.Dir(filepath.Clean(one.Path))
		look(parent)
		for dir := parent; filepath.Dir(dir) != dir; dir = filepath.Dir(dir) {
			take(dir)
		}
	}
	switch len(found) {
	case 0:
		return "", agentFail("target_not_found", "no folder %q is known; ask the user for its full path", shorten(name, 200))
	case 1:
		return found[0], c.ctx.Err()
	}
	return "", agentFail("ambiguous", "%d folders are named so; ask the user which one, and give its path: %s", len(found), strings.Join(found[:min(len(found), 10)], ", "))
}
