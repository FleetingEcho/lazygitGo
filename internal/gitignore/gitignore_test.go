package gitignore

import (
	"strings"
	"testing"
)

func TestEveryTemplateHasRules(t *testing.T) {
	templates := Templates()
	if len(templates) < 25 {
		t.Fatalf("only %d templates", len(templates))
	}
	for _, template := range templates {
		if len(template.Rules()) == 0 {
			t.Errorf("%s has no rules", template.Name)
		}
		for _, line := range template.Lines {
			if line != strings.TrimSpace(line) || line == "" {
				t.Errorf("%s has the line %q", template.Name, line)
			}
		}
	}
}

func TestMissingAddsOnlyWhatTheFileLacks(t *testing.T) {
	one := Template{"One", []string{"# Output", "out/", "# Logs", "*.log"}}
	two := Template{"Two", []string{"out/", "*.tmp"}}
	for _, test := range []struct {
		name, content string
		templates     []Template
		want          string
	}{
		{"an empty file", "", []Template{one, two}, "### One\n# Output\nout/\n# Logs\n*.log\n\n### Two\n*.tmp\n"},
		{"a file with a rule", "out/\r\n", []Template{one}, "\n### One\n# Logs\n*.log\n"},
		{"no newline at the end", "mine", []Template{two}, "\n\n### Two\nout/\n*.tmp\n"},
		{"all there", "*.log\nout/\n", []Template{one}, ""},
	} {
		if got := Missing(test.content, test.templates); got != test.want {
			t.Errorf("%s: %q, want %q", test.name, got, test.want)
		}
	}
}

func TestMissingKeepsTheRulesThatTakeFilesBackLast(t *testing.T) {
	template := Template{"Env", []string{".env.*", "!.env.example"}}
	if got := Missing("!.env.example\n", []Template{template}); got != "\n### Env\n.env.*\n!.env.example\n" {
		t.Errorf("added %q", got)
	}
	if got := Missing(".env.*\n!.env.example\n", []Template{template}); got != "" {
		t.Errorf("added %q to a file that has it all", got)
	}
}
