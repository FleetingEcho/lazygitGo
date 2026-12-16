package app

// TEMPORARY DEBUG TRACE: remove this file and the repository.Trace calls with
// it once the slowness they were added for is found.

import (
	"fmt"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// traceAction logs an action's start and, while it runs and for a few seconds
// after, checks every 100ms that the UI thread still answers, so a frozen
// window shows up as a late beat. The returned function ends the action.
func (a *app) traceAction(message string, files int) func() {
	end := repository.TraceStep(fmt.Sprintf("ACTION %q with %d changed files listed", message, files))
	done := make(chan struct{})
	go func() {
		ticker := time.NewTicker(100 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-done:
				return
			case <-ticker.C:
				sent := time.Now()
				beat := make(chan struct{})
				a.update(func() { close(beat) })
				select {
				case <-beat:
					if late := time.Since(sent); late > 150*time.Millisecond {
						repository.Trace("app: UI thread late by %s", late.Round(time.Millisecond))
					}
				case <-done:
					return
				}
			}
		}
	}()
	return func() {
		end()
		time.AfterFunc(3*time.Second, func() { close(done) })
	}
}
