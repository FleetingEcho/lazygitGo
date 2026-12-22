package repository

import (
	"context"
	"errors"
	"os"
	"slices"
	"testing"

	"github.com/jesseduffield/lazygit/pkg/commands/oscommands"
)

func TestParseWSLPath(t *testing.T) {
	for _, test := range []struct {
		path, distribution, directory string
		ok                            bool
	}{
		{`\\wsl.localhost\Ubuntu\home\me\my repo`, "Ubuntu", "/home/me/my repo", true},
		{`//WSL$/Debian/srv/repo/`, "Debian", "/srv/repo", true},
		{`\\wsl.localhost\Ubuntu`, "Ubuntu", "/", true},
		{`\\wsl.localhost\`, "", "", false},
		{`\\server\share\repo`, "", "", false},
		{`C:\work\repo`, "", "", false},
		{`/home/me/repo`, "", "", false},
	} {
		distribution, directory, ok := parseWSLPath(test.path)
		if distribution != test.distribution || directory != test.directory || ok != test.ok {
			t.Errorf("parseWSLPath(%q) = %q, %q, %v", test.path, distribution, directory, ok)
		}
	}
}

func TestWSLIdentityReachesGitCommands(t *testing.T) {
	output, failure := "user.name\nGlobal\x00user.email\nme@wsl.test\x00user.name\nLocal Name\x00", error(nil)
	original := runWSLGitConfig
	t.Cleanup(func() { runWSLGitConfig = original })
	runWSLGitConfig = func(context.Context, string, string) (string, error) { return output, failure }
	t.Setenv("GIT_CONFIG_COUNT", "1")

	identity := &wslIdentity{distribution: "Ubuntu", directory: "/repo"}
	identity.refresh(t.Context())
	want := []string{
		"GIT_CONFIG_KEY_1=user.name", "GIT_CONFIG_VALUE_1=Local Name",
		"GIT_CONFIG_KEY_2=user.email", "GIT_CONFIG_VALUE_2=me@wsl.test",
		"GIT_CONFIG_COUNT=3",
	}
	if got := identity.env(); !slices.Equal(got, want) {
		t.Fatalf("env = %q, want %q", got, want)
	}

	// The variables override the repository's own settings in a real Git.
	os.Unsetenv("GIT_CONFIG_COUNT")
	root := newDiffOptionsRepository(t)
	session, err := (Opener{}).Open(t.Context(), root)
	if err != nil {
		t.Fatal(err)
	}
	git := session.(*gitSession)
	runner := &registeredCommandRunner{wsl: identity}
	command := git.cmd.New([]string{"git", "config", "user.email"})
	runner.start(command)()
	if !slices.Contains(command.GetEnvVars(), "GIT_CONFIG_VALUE_1=me@wsl.test") {
		t.Fatal("the runner did not add the identity")
	}
	if got, err := command.RunWithOutput(); err != nil || got != "me@wsl.test\n" {
		t.Fatalf("user.email = %q, %v", got, err)
	}
	other := oscommands.NewDummyCmdObjBuilder(oscommands.NewFakeRunner(t)).New([]string{"jj", "log"})
	before := len(other.GetEnvVars())
	runner.start(other)()
	if len(other.GetEnvVars()) != before {
		t.Fatal("a command other than git got the identity")
	}

	failure = errors.New("WSL is not running")
	identity.refresh(t.Context())
	if len(identity.env()) == 0 {
		t.Fatal("a failed read dropped the identity")
	}
	output, failure = "", nil
	identity.refresh(t.Context())
	if got := identity.env(); got != nil {
		t.Fatalf("env without settings = %q", got)
	}
}
