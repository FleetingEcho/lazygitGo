package app

import (
	"log"
	"runtime"

	"github.com/egoist/mygo"
)

// The menu of the app's icon in the Dock or the taskbar offers a new window. On
// Linux it is in the desktop entry (linux.actions in mygo.json), which the system
// reads without the app.

// iconMenuLabel is the label the menu has, to set it anew only as the language
// changes.
var iconMenuLabel string

func setIconMenu() {
	label := tr("New window")
	if appShell == nil || label == iconMenuLabel {
		return
	}
	switch runtime.GOOS {
	case "darwin":
		mygo.App.Dock.SetMenu(mygo.NewMenu([]*mygo.MenuItem{{Label: label, Click: safeEvent2(func(*mygo.MenuItem, *mygo.Window) {
			appShell.front.Load().openNewWindow()
		})}}))
	case "windows":
		if err := mygo.App.JumpList.SetTasks([]mygo.JumpListTask{{Title: label, Args: []string{newWindowArgument}}}); err != nil {
			log.Printf("Could not set the menu of the taskbar button: %v", err)
			return
		}
	}
	iconMenuLabel = label
}
