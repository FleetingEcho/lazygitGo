// Package gitignore has ready rules for .gitignore files, by language, tool and
// system. They come with the app: none is read from the network.
package gitignore

import (
	"embed"
	"slices"
	"strings"
	"sync"
)

//go:embed templates
var files embed.FS

const extension = ".gitignore"

// Template is the rules for one language, tool or system.
type Template struct {
	Name string
	// Lines are its rules, and the comments over them.
	Lines []string
}

// Templates are all there are, by name.
var Templates = sync.OnceValue(func() []Template {
	entries, _ := files.ReadDir("templates")
	templates := make([]Template, 0, len(entries))
	for _, entry := range entries {
		content, err := files.ReadFile("templates/" + entry.Name())
		if err != nil {
			continue
		}
		// A checkout on Windows may have given the files its line ends.
		text := strings.ReplaceAll(string(content), "\r\n", "\n")
		templates = append(templates, Template{
			Name:  strings.TrimSuffix(entry.Name(), extension),
			Lines: strings.Split(strings.TrimSpace(text), "\n"),
		})
	}
	slices.SortFunc(templates, func(a, b Template) int {
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
	return templates
})

// Rules are the template's lines without its comments.
func (t Template) Rules() []string {
	return slices.DeleteFunc(slices.Clone(t.Lines), isComment)
}

func isComment(line string) bool { return line == "" || strings.HasPrefix(line, "#") }

// Missing is what has to be added to the end of a .gitignore file with this
// content for the templates to hold, "" when nothing has to. Rules the file has
// are not repeated.
func Missing(content string, templates []Template) string {
	has := map[string]bool{}
	for line := range strings.Lines(content) {
		has[strings.TrimSpace(line)] = true
	}
	var added strings.Builder
	for _, template := range templates {
		var lines, comments []string
		excludes := false
		for _, line := range template.Lines {
			if isComment(line) {
				// A comment comes only with a rule under it.
				comments = []string{line}
				continue
			}
			// The last rule that fits a file decides. One that takes files back
			// is repeated when a rule before it was added below the old one.
			if has[line] && !(excludes && strings.HasPrefix(line, "!")) {
				continue
			}
			excludes = excludes || !strings.HasPrefix(line, "!")
			lines = append(append(lines, comments...), line)
			comments, has[line] = nil, true
		}
		if len(lines) == 0 {
			continue
		}
		if content != "" || added.Len() > 0 {
			added.WriteString("\n")
		}
		added.WriteString("### " + template.Name + "\n" + strings.Join(lines, "\n") + "\n")
	}
	if added.Len() > 0 && content != "" && !strings.HasSuffix(content, "\n") {
		return "\n" + added.String()
	}
	return added.String()
}
