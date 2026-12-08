package app

import (
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// performanceUIState is the Repository performance dialog. desired holds the
// checkboxes; report is the last read of the repository's real settings.
type performanceUIState struct {
	open     bool
	loading  bool
	applying bool
	report   *repository.RepositoryPerformance
	desired  repository.PerformanceSettings
	err      string
	token    uint64
	// suggested remembers the repositories already offered the settings in
	// this window, so reopening one does not repeat the notice.
	suggested map[string]bool
	// statusRead is how long the first snapshot, whose working-tree status is
	// the slow part in a big repository, took to read when this one was opened.
	statusRead time.Duration
}

// performanceSlowStatus is how long that first read must take before a repository
// is offered the settings: below it, the repository is not slow however many
// files it holds, and the notice would only be noise.
const performanceSlowStatus = 2 * time.Second

// performanceHintMuted says whether the user asked not to be reminded about
// this repository. Only its own recent entry is consulted.
func (a *app) performanceHintMuted(path string) bool {
	want := cleanRepoPath(path)
	for _, repo := range a.recentRepositories {
		if !repo.EditorOnly && cleanRecentPath(repo.Path) == want {
			return repo.PerformanceHintOff
		}
	}
	return false
}

// mutePerformanceHint stops the reminder for this repository alone and keeps
// the choice in its recent entry. A repository with no entry has nothing to keep.
func (a *app) mutePerformanceHint(path string) {
	want := cleanRepoPath(path)
	for i := range a.recentRepositories {
		if !a.recentRepositories[i].EditorOnly && cleanRecentPath(a.recentRepositories[i].Path) == want {
			a.recentRepositories[i].PerformanceHintOff = true
			a.historyRevision++
			_ = saveRecentRepositories(a.dataDir(), a.recentRepositories)
			return
		}
	}
}

func (s *performanceUIState) reset() {
	s.token++
	s.open = false
	s.loading = false
	s.applying = false
	s.report = nil
	s.err = ""
}

func (a *app) performanceSession() (repository.PerformanceSession, bool) {
	if a.session == nil {
		return nil, false
	}
	session, ok := a.session.(repository.PerformanceSession)
	return session, ok
}

func (a *app) openRepositoryPerformance() {
	if a.session == nil || a.performance.applying {
		return
	}
	a.performance.open = true
	a.performance.err = ""
	a.requestRepositoryPerformance(true)
}

func (a *app) closeRepositoryPerformance() {
	if a.performance.applying {
		return
	}
	a.performance.reset()
}

// requestRepositoryPerformance reads the settings in the background. With
// resetChoices the checkboxes start from the recommended state.
func (a *app) requestRepositoryPerformance(resetChoices bool) {
	session, ok := a.performanceSession()
	if !ok {
		a.performance.err = tr("This repository does not support performance settings.")
		return
	}
	generation := a.generation
	a.performance.token++
	token := a.performance.token
	a.performance.loading = true
	ctx := a.repositoryWork.Context()
	go func() {
		defer a.recoverBackground()
		report, err := session.Performance(ctx)
		a.updateChanged(func() bool {
			if generation != a.generation || token != a.performance.token {
				return false
			}
			a.performance.loading = false
			if err != nil {
				a.performance.err = safeError(err)
				return a.performance.open
			}
			a.performance.report = &report
			if resetChoices {
				a.performance.desired = report.Recommended()
			}
			return a.performance.open
		})
	}()
}

func (a *app) applyRepositoryPerformance() {
	report := a.performance.report
	if report == nil || a.performance.loading || a.performance.applying || a.performance.desired == report.Settings {
		return
	}
	session, ok := a.performanceSession()
	if !ok {
		return
	}
	desired := a.performance.desired
	generation := a.generation
	a.performance.token++
	token := a.performance.token
	a.performance.applying = true
	a.performance.err = ""
	ctx := a.repositoryWork.Context()
	go func() {
		defer a.recoverBackground()
		err := session.ApplyPerformance(ctx, desired)
		updated, readErr := session.Performance(ctx)
		a.updateChanged(func() bool {
			if generation != a.generation || token != a.performance.token {
				return false
			}
			a.performance.applying = false
			if readErr == nil {
				a.performance.report = &updated
				a.performance.desired = updated.Settings
			}
			if err != nil {
				a.performance.err = safeError(err)
				return true
			}
			if readErr != nil {
				a.performance.err = safeError(readErr)
				return true
			}
			a.notifyTranslated("success", "Repository performance", "Performance settings were updated.")
			a.performance.reset()
			return true
		})
	}()
}

// suggestRepositoryPerformance offers the settings once per repository and
// window, and only for a large repository that is missing some of them.
func (a *app) suggestRepositoryPerformance() {
	session, ok := a.performanceSession()
	if !ok || a.performance.suggested[a.path] {
		return
	}
	// Only a repository that really was slow to read is worth a notice, and only
	// while the user has not turned it off for this one.
	if a.performance.statusRead < performanceSlowStatus || a.performanceHintMuted(a.path) {
		return
	}
	if a.performance.suggested == nil {
		a.performance.suggested = map[string]bool{}
	}
	a.performance.suggested[a.path] = true
	generation := a.generation
	path := a.path
	ctx := a.repositoryWork.Context()
	go func() {
		defer a.recoverBackground()
		report, err := session.Performance(ctx)
		if err != nil || !report.Large() || report.Optimized() {
			return
		}
		a.updateChanged(func() bool {
			if generation != a.generation {
				return false
			}
			a.notifyToast(appToast{
				id:    "repository-performance",
				kind:  "info",
				title: "Large repository",
				description: trf("%d tracked files. Reading this repository's status was slow. Git's file system monitor, untracked cache and commit-graph can make status and history much faster.",
					report.TrackedFiles),
				action:   "Optimize",
				onAction: a.openRepositoryPerformance,
				moreActions: []appToastAction{{label: "Don't remind me for this repository", onAction: func() {
					a.mutePerformanceHint(path)
				}}},
				timeout: 12 * time.Second,
			})
			return true
		})
	}()
}

type performanceOption struct {
	label       string
	description string
	value       *bool
	current     bool
	available   bool
	unavailable string
}

func (a *app) repositoryPerformanceModal() {
	// uiport: stub. Original: git show a64f6cf:internal/app/repository_performance.go
}

func (a *app) repositoryPerformanceBody() {
	// uiport: stub. Original: git show a64f6cf:internal/app/repository_performance.go
}

func performanceOptionView(option performanceOption, busy bool) {
	// uiport: stub. Original: git show a64f6cf:internal/app/repository_performance.go
}
