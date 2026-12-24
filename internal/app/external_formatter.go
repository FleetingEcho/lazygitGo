package app

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"os/exec"
	"strings"
	"time"

	"github.com/junegunn/go-shellwords"
)

const codeFormatterTimeout = 10 * time.Second

var (
	errCodeFormatterTimedOut    = errors.New("formatter timed out")
	errCodeFormatterEmptyOutput = errors.New("formatter returned empty output")
)

type externalCodeFormatter struct {
	name    string
	command string
	run     func(commandLine, filePath, root, input string) (string, error)
}

// externalCodeFormatter deliberately ignores the language server's enabled
// state: a user-installed formatter is an independent language preference.
func (a *app) externalCodeFormatter(document *codeDocument) (externalCodeFormatter, bool) {
	if document == nil {
		return externalCodeFormatter{}, false
	}
	for _, profile := range languageServerProfilesWithSettings(a.settings.LanguageServers) {
		if _, matches := languageServerProfileForPath(profile, document.path); !matches {
			continue
		}
		if command := strings.TrimSpace(a.settings.LanguageServers[profile.ID].Formatter); command != "" {
			if a.location.IsRemote() && a.remoteLanguageServerProgram(remoteFormatterID+profile.ID) == "" {
				// The host does not have it; the language server may format.
				continue
			}
			formatter := externalCodeFormatter{name: profile.Name, command: command, run: runCodeFormatter}
			if a.location.IsRemote() {
				formatter.run = a.remoteCodeFormatter(profile.ID)
			}
			return formatter, true
		}
	}
	return externalCodeFormatter{}, false
}

// runCodeFormatter parses and executes a command directly, never through a
// shell. The variable is a test seam; production always uses the bounded
// stdin/stdout process below.
var runCodeFormatter = runCodeFormatterCommand

func runCodeFormatterCommand(commandLine, filePath, root, input string) (string, error) {
	return runCodeFormatterCommandWithinTimeout(commandLine, filePath, root, input, codeFormatterTimeout)
}

func runCodeFormatterCommandWithinTimeout(commandLine, filePath, root, input string, timeout time.Duration) (string, error) {
	arguments, err := parseCodeFormatterCommand(commandLine, filePath)
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	var command *exec.Cmd
	inWSL := false
	if _, linux, ok := repository.WSLLocation(filePath); ok {
		linuxArguments, err := parseCodeFormatterCommand(commandLine, linux)
		if err != nil {
			return "", err
		}
		command, inWSL = wslToolCommand(ctx, root, linuxArguments[0], linuxArguments[1:])
	}
	if !inWSL {
		program, err := languageServerLookPath(arguments[0])
		if err != nil {
			return "", err
		}
		command = exec.CommandContext(ctx, program, arguments[1:]...)
		repository.ConfigureBackgroundCommand(command)
		command.Dir = root
		command.Env = languageServerCommandEnvironment(command.Environ(), program, nil)
	}
	command.Stdin = strings.NewReader(input)
	var stdout, stderr bytes.Buffer
	command.Stdout = &stdout
	command.Stderr = &stderr
	err = command.Run()
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return "", fmt.Errorf("%w after %s", errCodeFormatterTimedOut, timeout)
	}
	if err != nil {
		if message := strings.TrimSpace(stderr.String()); message != "" {
			return "", fmt.Errorf("%s: %w", message, err)
		}
		return "", err
	}
	if input != "" && stdout.Len() == 0 {
		return "", errCodeFormatterEmptyOutput
	}
	return stdout.String(), nil
}

func parseCodeFormatterCommand(commandLine, filePath string) ([]string, error) {
	// Explicitly disable the parser's optional environment and command
	// expansion, even if another importer changes its package-level defaults.
	parser := &shellwords.Parser{ParseEnv: false, ParseBacktick: false, ParseComment: false}
	arguments, err := parser.Parse(commandLine)
	if err != nil {
		return nil, fmt.Errorf("parse formatter command: %w", err)
	}
	// shellwords stops at unquoted shell control operators. Reject the rest
	// instead of silently executing only the first part of the user's command.
	if parser.Position >= 0 {
		return nil, errors.New("parse formatter command: shell operators are not supported")
	}
	if len(arguments) == 0 {
		return nil, errors.New("parse formatter command: no executable configured")
	}
	for index := range arguments {
		arguments[index] = strings.ReplaceAll(arguments[index], "{{file}}", filePath)
	}
	return arguments, nil
}
