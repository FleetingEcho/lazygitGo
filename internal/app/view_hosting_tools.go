package app

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// The command-line tools of the Git hosting dialog. Each row says which program
// runs now and opens a dialog of its own to choose another. A path the user
// gave wins over the one found.

// toolSource says where a tool in use comes from.
type toolSource int

const (
	toolFound   toolSource = iota // found by the app
	toolChosen                    // the user's own path
	toolBroken                    // the user's path cannot be used
	toolMissing                   // nothing to run
)

type toolStatus struct {
	source toolSource
	lines  []string // what runs, one line for each program
}

func (a *app) hostingToolStatus() toolStatus {
	paths, parseErr := repository.ParseHostingToolPaths(a.settings.HostingToolPaths)
	status := toolStatus{source: toolMissing}
	for _, program := range []string{"gh", "glab"} {
		where, err := repository.ResolveHostingProgramWith(program, paths)
		if err != nil {
			status.lines = append(status.lines, program+": "+tr("not found"))
			continue
		}
		status.source = toolFound
		status.lines = append(status.lines, program+": "+where)
	}
	if a.settings.HostingToolPaths == "" {
		return status
	}
	status.source = toolChosen
	if parseErr != nil {
		status.source = toolBroken
	}
	for _, path := range paths {
		if _, err := repository.CheckHostingToolPath(path); err != nil {
			status.source = toolBroken
		}
	}
	return status
}

func (a *app) gitLFSToolStatus() toolStatus {
	text, ok := gitLFSPathStatus(a.settings.GitLFSPath)
	switch chosen := strings.TrimSpace(a.settings.GitLFSPath) != ""; {
	case chosen && ok:
		return toolStatus{toolChosen, []string{text}}
	case chosen:
		return toolStatus{toolBroken, []string{a.settings.GitLFSPath + " · " + text}}
	case ok:
		return toolStatus{toolFound, []string{text}}
	}
	return toolStatus{toolMissing, []string{tr("Not found")}}
}

func (a *app) jjToolStatus() toolStatus {
	entry := a.settings.JJPath
	if entry != "" {
		if path, err := repository.CheckJJPath(entry); err == nil {
			return toolStatus{toolChosen, []string{path}}
		}
		return toolStatus{toolBroken, []string{entry + " · " + tr("Cannot be used")}}
	}
	if path, ok := repository.DetectJJ(); ok {
		return toolStatus{toolFound, []string{path}}
	}
	return toolStatus{toolMissing, []string{tr("Not found")}}
}

// hostingToolRows is the framed list of tools below the configurations.
func (a *app) hostingToolRows() {
	ui.Column().Style(s.Gap(2)).Children(func() {
		ui.Text(tr("Command-line tools")).Style(s.FontWeight(s.Bold))
		ui.Text(tr("Your own path wins over the one the app finds.")).Style(s.TextColor(s.Palette.TextMuted), smallText(1))
	})
	type chosen struct{ hosting, lfs, jj string }
	ui.DynamicOn(live(func() chosen {
		return chosen{a.settings.HostingToolPaths, a.settings.GitLFSPath, a.settings.JJPath}
	}), func(chosen) {
		ui.Column().Style(s.Width(s.Fill), s.NoShrink(true), s.Padding(4), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
			themed(func(t *ui.Theme) s.Attr { return s.Radius(chromeRadius(t.Radius + 4)) })).Children(func() {
			hostingToolRow("Set gh/glab path", "gh · glab", remotesIcon, a.hostingToolStatus(), a.openHostingToolPaths)
			hostingToolRow("Set git-lfs path", "git-lfs", folderIcon, a.gitLFSToolStatus(), a.openGitLFSPath)
			hostingToolRow("Set jj path", "Jujutsu (jj)", branchIcon, a.jjToolStatus(), a.openJJPath)
		})
	})
}

func hostingToolRow(label, name string, icon *ui.SVG, status toolStatus, open func()) {
	badge, color := "Auto", s.Palette.TextMuted
	switch status.source {
	case toolChosen:
		badge, color = "Custom", s.Palette.Accent
	case toolBroken:
		badge, color = "Cannot be used", s.Palette.Danger
	case toolMissing:
		badge, color = "Not found", s.Palette.Warning
	}
	row := navButtonBase().Label(tr(label)).OnClick(handler(open))
	row.Style(s.Direction(s.Horizontal), s.Width(s.Fill), s.NoShrink(true), s.Align(s.Center), s.Gap(12), s.Padding(8, 10),
		cornerRadius(7), s.Hover(s.Background(s.Palette.SurfaceHover)))
	row.Children(func() {
		ui.Box().Style(s.Width(32), s.Height(32), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center),
			s.Background(s.Palette.Accent.Alpha(0.12)), cornerRadius(8)).Children(func() {
			ui.Icon(icon).Style(s.FontSize(16), s.TextColor(s.Palette.Accent))
		})
		ui.Column().Style(s.Gap(2), s.Grow(1), s.MinWidth(0)).Children(func() {
			ui.Text(name).Style(s.FontWeight(s.Semibold), s.SingleLine(true))
			for _, line := range status.lines {
				ui.Text(line).Tooltip(line).Style(s.TextColor(s.Palette.TextMuted), smallText(2), s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0))
			}
		})
		ui.Box().Style(s.NoShrink(true), s.Padding(2, 8), cornerRadius(9), s.Background(color.Alpha(0.14))).Children(func() {
			ui.Text(tr(badge)).Style(s.TextColor(color), smallText(2), s.SingleLine(true))
		})
		ui.Icon(chevronRightIcon).Style(s.FontSize(14), s.NoShrink(true), s.TextColor(s.Palette.TextMuted))
	})
}
