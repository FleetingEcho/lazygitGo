package forge

import (
	"errors"
	"regexp"
	"strings"
)

// What to tell someone whose credentials were refused. The values are English
// UI text, so the app translates them.
const (
	HintSignInRejected  = "The sign-in was rejected. Update the token in Git hosting settings or sign in again."
	HintGitHubNoAccess  = "Your GitHub token is not allowed to do this. It needs write access to pull requests and contents."
	HintGitLabNoAccess  = "Your GitLab token is not allowed to do this. It needs the api scope and enough access to the project."
	HintGiteaNoAccess   = "Your access token is not allowed to do this. It needs the write:repository and write:issue scopes, and access to the repository."
	HintGerritNoAccess  = "Your Gerrit account is not allowed to do this here. Ask a project owner for the permission."
	HintRerunNoAccess   = "Your account or token is not allowed to run these checks again. It needs write access to the repository and its CI."
	HintNoRepositories  = "Your account or token is not allowed to list or create repositories here. The token needs repo access on GitHub, api on GitLab, or write:user and write:repository on Gitea."
	HintGitLabReadOnly  = "This token can only read. Give it the api scope to comment, approve or merge."
	HintAnonymousAccess = "Add an access token in Git hosting settings to comment, approve or merge."
)

// AccessError is a failure the user fixes by changing their credentials or
// permissions. Hint says how; Err keeps the server's own words.
type AccessError struct {
	Hint string
	Err  error
}

func (e *AccessError) Error() string { return e.Hint + " " + e.Err.Error() }
func (e *AccessError) Unwrap() error { return e.Err }

var (
	rejectedPattern  = regexp.MustCompile(`http 401|401 unauthorized|bad credentials`)
	forbiddenPattern = regexp.MustCompile(`http 403|403 forbidden|insufficient_scope|resource not accessible|required scope|not have the required scopes`)
)

func credentialsRejected(err error) bool {
	return err != nil && rejectedPattern.MatchString(strings.ToLower(err.Error()))
}

func accessForbidden(err error) bool {
	if err == nil {
		return false
	}
	// A rate limit also answers 403, and no permission would help it.
	text := strings.ToLower(err.Error())
	return forbiddenPattern.MatchString(text) && !strings.Contains(text, "rate limit")
}

// explainAccess adds what to do to a refused write.
func explainAccess(provider Provider, err error) error {
	var known *AccessError
	switch {
	case err == nil || errors.As(err, &known):
		return err
	case credentialsRejected(err):
		return &AccessError{HintSignInRejected, err}
	case !accessForbidden(err):
		return err
	}
	hints := map[Provider]string{GitHub: HintGitHubNoAccess, GitLab: HintGitLabNoAccess, Gitea: HintGiteaNoAccess, Gerrit: HintGerritNoAccess}
	if hint := hints[provider]; hint != "" {
		return &AccessError{hint, err}
	}
	return err
}
