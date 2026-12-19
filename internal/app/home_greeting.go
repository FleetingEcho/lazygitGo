package app

import (
	"context"
	"os/exec"
	"os/user"
	"strings"
	"sync"
	"time"
)

// homeGreeting is the greeting for the time of day.
func homeGreeting(now time.Time) string {
	switch hour := now.Hour(); {
	case hour >= 5 && hour < 12:
		return tr("Good morning")
	case hour >= 12 && hour < 18:
		return tr("Good afternoon")
	case hour >= 18 && hour < 23:
		return tr("Good evening")
	}
	return tr("Working late")
}

var (
	homeNameOnce  sync.Once
	homeNameValue string
	homeNameMu    sync.Mutex
)

// homeUserName is the first name to greet, read once and off the UI thread: the
// name Git is configured with, else the account's full name. Until it is read
// it is empty, and loaded runs when it is there.
func homeUserName(loaded func()) string {
	homeNameOnce.Do(func() {
		go func() {
			name := firstWord(gitConfiguredName())
			if name == "" {
				if u, err := user.Current(); err == nil {
					name = firstWord(u.Name)
				}
			}
			homeNameMu.Lock()
			homeNameValue = name
			homeNameMu.Unlock()
			if name != "" && loaded != nil {
				loaded()
			}
		}()
	})
	homeNameMu.Lock()
	defer homeNameMu.Unlock()
	return homeNameValue
}

func gitConfiguredName() string {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "git", "config", "--global", "user.name").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}
