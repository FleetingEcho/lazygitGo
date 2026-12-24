package wsl

import "testing"

func TestParsePath(t *testing.T) {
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
		distribution, directory, ok := ParsePath(test.path)
		if distribution != test.distribution || directory != test.directory || ok != test.ok {
			t.Errorf("ParsePath(%q) = %q, %q, %v", test.path, distribution, directory, ok)
		}
	}
}
