package app

import (
	"fmt"
)

// resourceUsageText is what the status bar says: the app's processor share of
// the whole machine and its memory, averaged over the last few seconds.
func resourceUsageText(s resourceSnapshot) string {
	memory := formatBytes(int64(s.RSSBytes))
	if !s.HaveCPU {
		return tr("RAM") + " " + memory
	}
	return fmt.Sprintf("%s %.0f%% · %s %s", tr("CPU"), s.CPUPercent, tr("RAM"), memory)
}

// resourceUsageView is the readout at the left of the status bar's buttons. A
// right click on it offers to hide it; the bar's own menu brings it back.
func (a *app) resourceUsageView() {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_resource_usage.go
}

// memoryDetailsPanel says where the memory is: the system's figure for the app
// against what the Go heap, the stacks and the rest account for, the biggest
// allocations still in use, and what this tab holds.
func (a *app) memoryDetailsPanel() {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_resource_usage.go
}
