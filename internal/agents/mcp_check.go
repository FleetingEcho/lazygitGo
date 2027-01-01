package agents

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"slices"
	"strings"
)

// Some agents can say how their servers are. That is asked where the server
// answers by itself: what is left is between it and the agent.

// ErrNoMCPCheck is for an agent that cannot say it.
var ErrNoMCPCheck = errors.New("this agent cannot check its MCP servers")

var mcpChecks = map[string]struct {
	arguments []string
	// read finds what it says of the server. said is false where it does not
	// name it, or not in a way that is known.
	read func(out string) (fine, said bool, why string)
}{
	"claude":   {[]string{"mcp", "get", MCPName}, readClaudeCheck},
	"opencode": {[]string{"mcp", "list"}, readOpenCodeCheck},
	"pi":       {[]string{"mcp", "list", "--json"}, readPiCheck},
}

// CheckMCP has the agent itself reach the server.
func (t MCPTools) CheckMCP(ctx context.Context, id string) error {
	check, ok := mcpChecks[id]
	if !ok || t.Ask == nil {
		return ErrNoMCPCheck
	}
	path, err := t.Find(id)
	if err != nil {
		return err
	}
	out, err := t.Ask(ctx, path, check.arguments...)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	// The exit code may tell of another server.
	fine, said, why := check.read(terminalCodes.ReplaceAllString(out, ""))
	switch {
	case !said:
		return ErrNoMCPCheck
	case fine:
		return nil
	case why == "":
		return errors.New("it gives no reason")
	}
	return errors.New(why)
}

var terminalCodes = regexp.MustCompile(`\x1b\[[0-9;?]*[A-Za-z]`)

func readPiCheck(out string) (fine, said bool, why string) {
	var told struct {
		Servers []struct {
			Name, State, Error string
			Enabled            *bool
		}
	}
	if at := strings.IndexByte(out, '{'); at < 0 || json.NewDecoder(strings.NewReader(out[at:])).Decode(&told) != nil {
		return false, false, ""
	}
	for _, server := range told.Servers {
		if server.Name != MCPName {
			continue
		}
		if server.Enabled != nil && !*server.Enabled {
			return false, true, "the server is turned off in its settings"
		}
		return server.State != "failed" && server.Error == "", true, server.Error
	}
	return false, false, ""
}

// readOpenCodeCheck reads a list with a line for each server, such as
// "●  ✗ lazygitgo failed", and the reason on the next.
func readOpenCodeCheck(out string) (fine, said bool, why string) {
	lines := strings.Split(strings.ReplaceAll(out, "\r", ""), "\n")
	for i, line := range lines {
		words := strings.Fields(strings.Trim(line, "●│ "))
		at := slices.Index(words, MCPName)
		if at < 0 || at > 1 || at+1 >= len(words) {
			continue
		}
		switch state := strings.Join(words[at+1:], " "); {
		case strings.HasPrefix(state, "connected"):
			return true, true, ""
		case strings.HasPrefix(state, "disabled"):
			return false, true, "the server is turned off in its settings"
		case strings.HasPrefix(state, "failed"):
			if i+1 < len(lines) {
				why = strings.Trim(lines[i+1], "●│ ")
			}
			return false, true, why
		}
	}
	return false, false, ""
}

func readClaudeCheck(out string) (fine, said bool, why string) {
	for line := range strings.Lines(out) {
		if state, ok := strings.CutPrefix(strings.TrimSpace(line), "Status:"); ok {
			state = strings.TrimSpace(strings.TrimLeft(state, " ✓✔✗✘!⏸"))
			return strings.HasPrefix(state, "Connected"), true, state
		}
	}
	return false, false, ""
}
