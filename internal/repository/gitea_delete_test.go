package repository

import "testing"

// Of everything a DELETE could remove, the app may only remove a comment.
func TestGiteaDeletesCommentsOnly(t *testing.T) {
	for endpoint, allowed := range map[string]bool{
		"{repository}/issues/comments/3":            true,
		"{repository}/pulls/1/reviews/2/comments/3": true,
		"{repository}":                            false,
		"{repository}/branches/main":              false,
		"{repository}/issues/3":                   false,
		"{repository}/pulls/1/reviews/2":          false,
		"{repository}/issues/comments/3/../../..": false,
	} {
		_, err := parseGiteaArguments([]string{"api", "--method", "DELETE", endpoint})
		if (err == nil) != allowed {
			t.Errorf("DELETE %s: err = %v, want allowed %v", endpoint, err, allowed)
		}
	}
}
