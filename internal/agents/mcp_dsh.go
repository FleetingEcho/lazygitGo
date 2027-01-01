package agents

import (
	"bytes"
	"errors"
	"fmt"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"
)

// DeepSeek Harness has no command that adds a server. Its home folder has a file
// of patches for all of its profiles, a YAML list, and a server is an entry of an
// "insert" in it. The lines are put there and taken out as text: what else is in
// the file stays as it was written, with its comments.

const (
	dshEntry   = "mcp-" + MCPName
	dshComment = "# lazygitGo's MCP server, added by lazygitGo."
)

// dshPatches are the patches of the file, and the list they are in, nil for an
// empty file.
func dshPatches(data []byte) (*yaml.Node, error) {
	var document yaml.Node
	if err := yaml.Unmarshal(data, &document); err != nil {
		return nil, err
	}
	if document.Kind == 0 || len(document.Content) == 0 {
		return nil, nil
	}
	list := document.Content[0]
	if list.Kind == yaml.ScalarNode && list.Tag == "!!null" {
		return nil, nil
	}
	if list.Kind != yaml.SequenceNode {
		return nil, errors.New("it is not a list of patches")
	}
	return list, nil
}

func yamlValue(node *yaml.Node, key string) *yaml.Node {
	if node == nil || node.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i+1 < len(node.Content); i += 2 {
		if node.Content[i].Value == key {
			return node.Content[i+1]
		}
	}
	return nil
}

// dshServer is the patch with the server, its place in the list, and how many
// entries it inserts.
func dshServer(list *yaml.Node) (at, among int, server *yaml.Node) {
	if list == nil {
		return -1, 0, nil
	}
	for i, patch := range list.Content {
		insert := yamlValue(patch, "insert")
		if insert == nil {
			continue
		}
		for _, entry := range insert.Content {
			if id := yamlValue(entry, "id"); id != nil && id.Value == dshEntry {
				return i, len(insert.Content), yamlValue(entry, "config")
			}
		}
	}
	return -1, 0, nil
}

func dshCommand(data []byte) []string {
	list, err := dshPatches(data)
	if err != nil {
		return nil
	}
	_, _, server := dshServer(list)
	program := yamlValue(server, "command")
	if program == nil || program.Value == "" {
		return nil
	}
	command := []string{program.Value}
	if arguments := yamlValue(server, "args"); arguments != nil {
		for _, word := range arguments.Content {
			command = append(command, word.Value)
		}
	}
	return command
}

func yamlEnd(node *yaml.Node) int {
	line := node.Line
	for _, child := range node.Content {
		line = max(line, yamlEnd(child))
	}
	return line
}

// dshWithout is the file without the server.
func dshWithout(data []byte) ([]byte, error) {
	list, err := dshPatches(data)
	if err != nil {
		return nil, err
	}
	at, among, _ := dshServer(list)
	if at < 0 {
		return data, nil
	}
	if among != 1 || list.Style&yaml.FlowStyle != 0 {
		return nil, fmt.Errorf("the entry %q is among others, so take it out yourself", dshEntry)
	}
	patch := list.Content[at]
	lines := bytes.SplitAfter(data, []byte("\n"))
	from, to := patch.Line-1, yamlEnd(patch)
	if from > 0 && string(bytes.TrimSpace(lines[from-1])) == dshComment {
		from--
	}
	return bytes.Join(slices.Concat(lines[:from], lines[min(to, len(lines)):]), nil), nil
}

// dshEntryText is the patch that adds the server.
func dshEntryText(command []string) string {
	quoted := make([]string, len(command))
	for i, word := range command {
		quoted[i] = "'" + strings.ReplaceAll(word, "'", "''") + "'"
	}
	return "- insert:\n    - id: " + dshEntry + "\n      name: '@deepseek-ai/dsh-mcp-client'\n      config:\n" +
		"        serverName: " + MCPName + "\n        transport: stdio\n        command: " + quoted[0] + "\n        args: [" + strings.Join(quoted[1:], ", ") + "]\n"
}

// dshWith is the file with the server in place of the one it had.
func dshWith(data []byte, command []string) ([]byte, error) {
	data, err := dshWithout(data)
	if err != nil {
		return nil, err
	}
	list, err := dshPatches(data)
	if err != nil {
		return nil, err
	}
	end := "\n"
	if bytes.Contains(data, []byte("\r\n")) {
		end = "\r\n"
	}
	entry, indent := dshComment+"\n"+dshEntryText(command), 0
	if list != nil {
		switch {
		case len(list.Content) == 0:
			// An empty list is written as [], after which nothing can follow.
			lines := bytes.SplitAfter(data, []byte("\n"))
			line := lines[list.Line-1]
			if string(bytes.TrimSpace(line)) != "[]" {
				return nil, errors.New("its empty list is not written as expected")
			}
			data = bytes.Join(slices.Concat(lines[:list.Line-1], lines[list.Line:]), nil)
		case list.Style&yaml.FlowStyle != 0:
			return nil, errors.New("its list is written in brackets")
		default:
			indent = list.Column - 1
		}
	}
	if indent > 0 {
		margin := strings.Repeat(" ", indent)
		entry = margin + strings.ReplaceAll(strings.TrimSuffix(entry, "\n"), "\n", "\n"+margin) + "\n"
	}
	if len(data) > 0 && !bytes.HasSuffix(data, []byte("\n")) {
		data = append(slices.Clone(data), end...)
	}
	return append(slices.Clone(data), strings.ReplaceAll(entry, "\n", end)...), nil
}

// dshKeeps says what of the file is gone but for the server.
func dshKeeps(before, after []byte) error {
	old, err := dshWithout(before)
	if err != nil {
		return err
	}
	now, err := dshWithout(after)
	if err != nil {
		return err
	}
	text := func(data []byte) string {
		var lines []string
		for line := range strings.Lines(string(data)) {
			if line = strings.TrimRight(line, " \t\r\n"); line != "" && line != "[]" {
				lines = append(lines, line)
			}
		}
		return strings.Join(lines, "\n")
	}
	if text(old) != text(now) {
		return errors.New("other lines are not the same")
	}
	return nil
}
