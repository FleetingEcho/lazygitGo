package agents

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

// Agents that can start lazygitGo's MCP server. One whose own command adds
// servers is told by that command, which knows the form its version reads. Of the
// others the file is changed, and only read of all: what is there says how they
// stand without starting them.

// MCPName is what the server is called in an agent's settings.
const MCPName = "lazygitgo"

type mcpClient struct {
	kind Kind
	// file has the agent's servers, at the path of keys below.
	file  func() string
	paths [][]string
	// add and remove are arguments for the agent's own program, before the
	// server's name and its command; without them the file is changed.
	add, remove []string
	// fresh says add refuses a name that is there.
	fresh bool
	// yaml is for DeepSeek Harness, whose file has a form of its own.
	yaml bool
}

var mcpServers = [][]string{{"mcpServers"}}

var mcpClients = []mcpClient{
	{kind: KindOf("claude"), file: func() string {
		if dir := os.Getenv("CLAUDE_CONFIG_DIR"); dir != "" {
			return filepath.Join(expandTilde(dir), ".claude.json")
		}
		return homeFolder("", ".claude.json")
	}, paths: mcpServers, add: []string{"mcp", "add", "--scope", "user"}, remove: []string{"mcp", "remove", "--scope", "user"}, fresh: true},
	{kind: KindOf("codex"), file: inFolder(below("CODEX_HOME", ".codex"), "config.toml"),
		add: []string{"mcp", "add"}, remove: []string{"mcp", "remove"}},
	// Its second version moved the servers.
	{kind: KindOf("opencode"), file: openCodeSettings, paths: [][]string{{"mcp", "servers"}, {"mcp"}}, add: []string{"mcp", "add", "--global"}},
	{kind: KindOf("pi"), file: inFolder(below("PI_CODING_AGENT_DIR", ".pi", "agent"), "mcp.json"), paths: mcpServers,
		add: []string{"mcp", "add"}, remove: []string{"mcp", "remove"}},
	{kind: KindOf("gemini"), file: func() string { return homeFolder("", ".gemini", "settings.json") }, paths: mcpServers,
		add: []string{"mcp", "add", "--scope", "user"}, remove: []string{"mcp", "remove", "--scope", "user"}},
	{kind: KindOf("copilot"), file: inFolder(below("COPILOT_HOME", ".copilot"), "mcp-config.json"), paths: mcpServers,
		add: []string{"mcp", "add"}, remove: []string{"mcp", "remove"}},
	{kind: KindOf("dsh"), file: inFolder(below("DSH_HOME", ".dsh"), "cordis.patch.yml"), yaml: true},
	{kind: Kind{"cursor", "Cursor"}, file: inFolder(below("CURSOR_CONFIG_DIR", ".cursor"), "mcp.json"), paths: mcpServers},
}

func inFolder(folder func() string, name string) func() string {
	return func() string {
		if dir := folder(); dir != "" {
			return filepath.Join(dir, name)
		}
		return ""
	}
}

// openCodeSettings is the file OpenCode has, or the one it makes.
func openCodeSettings() string {
	dir := os.Getenv("OPENCODE_CONFIG_DIR")
	if dir == "" {
		dir = configFolder("opencode")()
	}
	if dir == "" {
		return ""
	}
	for _, name := range []string{"opencode.json", "opencode.jsonc"} {
		if file := filepath.Join(dir, name); fileThere(file) {
			return file
		}
	}
	return filepath.Join(dir, "opencode.json")
}

func fileThere(file string) bool {
	info, err := os.Stat(file)
	return err == nil && !info.IsDir()
}

// MCPAgent is an agent and how it stands with lazygitGo's server.
type MCPAgent struct {
	Kind
	// Here says it is on this computer.
	Here bool
	File string
	// Command is what it starts, nil where it does not have the server.
	Command []string
	// ByFile says that its own command adds nothing, so its file is changed.
	ByFile bool
}

// MCPTools finds the agents' programs and runs them.
type MCPTools struct {
	Find func(program string) (path string, err error)
	Run  func(ctx context.Context, path string, arguments ...string) error
	// Ask runs one that only tells something, and gives what it said also where
	// it failed.
	Ask func(ctx context.Context, path string, arguments ...string) (string, error)
	// Backups is the folder for copies of the agents' settings.
	Backups string
}

// MCPAgents looks at every agent that can be connected in one step.
func (t MCPTools) MCPAgents() []MCPAgent {
	var found []MCPAgent
	for _, client := range mcpClients {
		file := client.file()
		here := false
		if client.add != nil || client.yaml {
			_, err := t.Find(client.kind.ID)
			here = err == nil
		} else if info, err := os.Stat(filepath.Dir(file)); file != "" && err == nil {
			here = info.IsDir()
		}
		if here {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			client = t.fitting(ctx, client)
			cancel()
		}
		found = append(found, MCPAgent{Kind: client.kind, Here: here, File: file, Command: client.command(file), ByFile: client.add == nil})
	}
	return found
}

// addsServers remembers, by the program and its time, whether an OpenCode adds
// servers by a command.
var addsServers sync.Map

// fitting is the client as its version on this computer needs it. The first
// OpenCode asks for the server in the terminal, and does not start at all with
// settings in the form of the second.
func (t MCPTools) fitting(ctx context.Context, client mcpClient) mcpClient {
	if client.kind.ID != "opencode" || t.Ask == nil {
		return client
	}
	path, err := t.Find(client.kind.ID)
	if err != nil {
		return client
	}
	key := path
	if info, err := os.Stat(path); err == nil {
		key += info.ModTime().String()
	}
	adds, ok := addsServers.Load(key)
	if !ok {
		help, _ := t.Ask(ctx, path, "mcp", "add", "--help")
		if !strings.Contains(help, "mcp add") {
			return client // it did not say
		}
		adds = strings.Contains(help, "--global")
		addsServers.Store(key, adds)
	}
	if adds == false {
		client.add, client.paths = nil, [][]string{{"mcp"}}
	}
	return client
}

// command is what the agent's settings start the server by.
func (c mcpClient) command(file string) []string {
	if file == "" {
		return nil
	}
	data, err := os.ReadFile(file)
	if err != nil {
		return nil
	}
	if c.yaml {
		return dshCommand(data)
	}
	if c.paths == nil {
		return tomlServer(string(data))
	}
	settings, err := readObject(withoutComments(data))
	if err != nil {
		return nil
	}
	for _, path := range c.paths {
		at := settings
		for _, key := range path {
			if at, _ = at.get(key).(*jsonObject); at == nil {
				break
			}
		}
		if at == nil {
			continue
		}
		server, _ := at.get(MCPName).(*jsonObject)
		if server == nil {
			continue
		}
		var command []string
		if program, ok := server.get("command").(string); ok {
			command = append(append(command, program), stringsOf(server.get("args"))...)
		} else {
			command = stringsOf(server.get("command"))
		}
		if len(command) > 0 {
			return command
		}
	}
	return nil
}

func stringsOf(value any) (words []string) {
	list, _ := value.([]any)
	for _, one := range list {
		if word, ok := one.(string); ok {
			words = append(words, word)
		}
	}
	return words
}

// tomlServer reads the server from Codex's settings, as Codex writes it: a table
// of its own with a string and an array of strings, each on one line or more.
func tomlServer(text string) []string {
	inside, program, arguments := false, "", []string(nil)
	lines := strings.Split(text, "\n")
	for i := 0; i < len(lines); i++ {
		line := strings.TrimSpace(lines[i])
		if strings.HasPrefix(line, "[") {
			inside = tomlTable(line) == "mcp_servers."+MCPName
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !inside || !ok {
			continue
		}
		switch value = strings.TrimSpace(value); strings.TrimSpace(key) {
		case "command":
			if words := tomlStrings(value); len(words) > 0 {
				program = words[0]
			}
		case "args":
			for !strings.Contains(value, "]") && i+1 < len(lines) {
				i++
				value += lines[i]
			}
			arguments = tomlStrings(value)
		}
	}
	if program == "" {
		return nil
	}
	return append([]string{program}, arguments...)
}

// tomlTable is the name in a table's heading.
func tomlTable(line string) string {
	name, _, _ := strings.Cut(line, "]")
	return strings.NewReplacer(`"`, "", " ", "", "'", "", "[", "").Replace(name)
}

// tomlStrings are the strings of a value, in either kind of quotes.
func tomlStrings(value string) (words []string) {
	for value != "" {
		at := strings.IndexAny(value, `"'#`)
		if at < 0 || value[at] == '#' {
			break
		}
		if value = value[at:]; value[0] == '\'' {
			word, rest, ok := strings.Cut(value[1:], "'")
			if !ok {
				break
			}
			words, value = append(words, word), rest
			continue
		}
		quoted, err := strconv.QuotedPrefix(value)
		if err != nil {
			break
		}
		word, _ := strconv.Unquote(quoted)
		words, value = append(words, word), value[len(quoted):]
	}
	return words
}

// withoutComments blanks the comments and the commas before a closing bracket,
// which some agents allow in their JSON.
func withoutComments(data []byte) []byte {
	out, _ := splitComments(data)
	return out
}

func jsonComments(data []byte) []string {
	_, comments := splitComments(data)
	return comments
}

func splitComments(data []byte) (out []byte, comments []string) {
	out = slices.Clone(data)
	comma := -1
	blank := func(from, to int) {
		comments = append(comments, strings.TrimSpace(string(data[from:to])))
		for i := from; i < to; i++ {
			if out[i] != '\n' {
				out[i] = ' '
			}
		}
	}
	for i := 0; i < len(out); i++ {
		switch c := out[i]; {
		case c == '"':
			for i++; i < len(out) && out[i] != '"'; i++ {
				if out[i] == '\\' {
					i++
				}
			}
			comma = -1
		case c == '/' && i+1 < len(out) && (out[i+1] == '/' || out[i+1] == '*'):
			end := len(out)
			if out[i+1] == '/' {
				if n := bytes.IndexByte(out[i:], '\n'); n >= 0 {
					end = i + n
				}
			} else if n := bytes.Index(out[i+2:], []byte("*/")); n >= 0 {
				end = i + 2 + n + 2
			}
			blank(i, end)
			i = end - 1
		case c == ',':
			comma = i
		case (c == '}' || c == ']') && comma >= 0:
			out[comma], comma = ' ', -1
		case c != ' ' && c != '\t' && c != '\r' && c != '\n':
			comma = -1
		}
	}
	return out, comments
}

func mcpClientOf(id string) (mcpClient, error) {
	if at := slices.IndexFunc(mcpClients, func(c mcpClient) bool { return c.kind.ID == id }); at >= 0 {
		return mcpClients[at], nil
	}
	return mcpClient{}, fmt.Errorf("lazygitGo cannot connect %s by itself", id)
}

// MCPFailure is why an agent was not connected or disconnected. Its settings are
// as they were unless Kept names the copy they have to be taken from. Replaced is
// a copy of what the file had before they were put back, "" for nothing: another
// program may have written to it meanwhile.
type MCPFailure struct {
	File, Kept, Replaced string
	Reason               error
}

func (f *MCPFailure) Error() string { return f.Reason.Error() }
func (f *MCPFailure) Unwrap() error { return f.Reason }

// ConnectMCP has an agent start the server by command, in place of what it had.
//
// The user's settings matter more than the connection. What cannot be read is
// not touched, a copy is kept, and what comes out is compared with what was
// there: if anything else is gone, or the server is not in it, the settings are
// put back and that is the end of it. Nothing is tried a second time.
func (t MCPTools) ConnectMCP(ctx context.Context, id string, command []string) error {
	return t.alter(ctx, id, command)
}

// DisconnectMCP takes the server out of an agent's settings, as carefully.
func (t MCPTools) DisconnectMCP(ctx context.Context, id string) error { return t.alter(ctx, id, nil) }

// altering keeps two changes from mixing.
var altering sync.Mutex

func (t MCPTools) alter(ctx context.Context, id string, command []string) error {
	client, err := mcpClientOf(id)
	if err != nil {
		return err
	}
	altering.Lock()
	defer altering.Unlock()
	client = t.fitting(ctx, client)
	file := client.file()
	fail := func(kept string, err error) error { return &MCPFailure{File: file, Kept: kept, Reason: err} }
	if file == "" {
		return fail("", errors.New("the agent's folder is not known"))
	}
	before, err := os.ReadFile(file)
	there := err == nil
	if err != nil && !os.IsNotExist(err) {
		return fail("", err)
	}
	if err := client.readable(before); err != nil {
		return fail("", fmt.Errorf("%s cannot be read as it is, so it is left alone: %w", file, err))
	}
	had := client.command(file)
	if command == nil && had == nil {
		return nil
	}
	kept := ""
	if there {
		if kept, err = t.keep(id, file, before); err != nil {
			return fail("", fmt.Errorf("no copy of the settings could be kept, so nothing was changed: %w", err))
		}
	}

	change := func() error {
		switch {
		case command == nil && client.remove == nil, client.add == nil:
			return client.change(file, before, command)
		case command == nil:
			return t.run(ctx, id, append(slices.Clone(client.remove), MCPName))
		}
		if had != nil && client.fresh {
			if err := t.run(ctx, id, append(slices.Clone(client.remove), MCPName)); err != nil {
				return err
			}
		}
		return t.run(ctx, id, append(append(slices.Clone(client.add), MCPName, "--"), command...))
	}
	err = change()

	// What the command says of itself is not enough.
	after, readErr := os.ReadFile(file)
	if os.IsNotExist(readErr) && !there {
		readErr = nil
	}
	lost := readErr
	if lost == nil {
		lost = client.keeps(before, after)
	}
	if lost == nil && err == nil && !slices.Equal(client.command(file), command) {
		err = fmt.Errorf("%s did not do it, though it said so", client.kind.Name)
	}
	if lost == nil && err == nil {
		return nil
	}
	if lost != nil {
		err = errors.Join(err, fmt.Errorf("something else in %s would have changed: %w", file, lost))
	}
	if !there || readErr == nil && bytes.Equal(before, after) {
		return fail("", err)
	}
	if lost == nil && slices.Equal(client.command(file), had) {
		return fail("", err) // the agent wrote something of its own meanwhile
	}
	// Not over what somebody else wrote since it was looked at.
	now, nowErr := os.ReadFile(file)
	gone := os.IsNotExist(nowErr)
	switch {
	case nowErr != nil && !gone:
		return fail(kept, errors.Join(err, nowErr))
	case !gone && bytes.Equal(now, before):
		return fail("", err)
	case !bytes.Equal(now, after) && client.keeps(before, now) == nil && slices.Equal(client.command(file), had):
		return fail("", err)
	case !bytes.Equal(now, after):
		return fail(kept, errors.Join(err, errors.New("another program is writing to the file, so it is left as it is")))
	}
	// Who wrote what is there cannot be told, so it is kept as well.
	replaced := ""
	if !gone {
		var copyErr error
		if replaced, copyErr = t.keep(id, file, now); copyErr != nil {
			return fail(kept, errors.Join(err, copyErr))
		}
		if last, lastErr := os.ReadFile(file); lastErr != nil || !bytes.Equal(last, now) {
			return fail(kept, errors.Join(err, errors.New("another program is writing to the file, so it is left as it is")))
		}
	}
	if backErr := replaceFile(file, before); backErr != nil {
		return &MCPFailure{File: file, Kept: kept, Replaced: replaced, Reason: errors.Join(err, backErr)}
	}
	return &MCPFailure{File: file, Replaced: replaced, Reason: err}
}

// backupsKept is how many copies are kept of one agent's settings.
const backupsKept = 5

// keep saves a copy that only the user can read, as the settings may have keys.
func (t MCPTools) keep(id, file string, data []byte) (string, error) {
	if t.Backups == "" {
		return "", errors.New("there is no place for it")
	}
	if err := os.MkdirAll(t.Backups, 0o700); err != nil {
		return "", err
	}
	made, err := os.CreateTemp(t.Backups, id+"-"+time.Now().Format("20060102-150405.000")+"-*-"+filepath.Base(file))
	if err != nil {
		return "", err
	}
	_, err = made.Write(data)
	if err = errors.Join(err, made.Sync(), made.Close()); err != nil {
		_ = os.Remove(made.Name())
		return "", err
	}
	if old, _ := filepath.Glob(filepath.Join(t.Backups, id+"-*")); len(old) > backupsKept {
		slices.Sort(old)
		for _, one := range old[:len(old)-backupsKept] {
			_ = os.Remove(one)
		}
	}
	return made.Name(), nil
}

// readable says whether the settings are understood. The agents' own commands
// may begin a broken file anew.
func (c mcpClient) readable(data []byte) error {
	if !utf8.Valid(data) {
		return errors.New("it is not text")
	}
	if c.yaml {
		_, err := dshPatches(data)
		return err
	}
	if c.paths == nil {
		return nil // Codex refuses one it cannot read
	}
	settings, err := readObject(withoutComments(data))
	if err != nil {
		return err
	}
	for _, path := range c.paths {
		at := settings
		for _, key := range path {
			next := at.get(key)
			if next == nil {
				break
			}
			var ok bool
			if at, ok = next.(*jsonObject); !ok {
				return fmt.Errorf("%s is not what was expected", key)
			}
		}
	}
	return nil
}

// keeps says what of the settings is gone but for the server.
func (c mcpClient) keeps(before, after []byte) error {
	if c.yaml {
		return dshKeeps(before, after)
	}
	if c.paths == nil {
		if tomlBeside(string(before)) != tomlBeside(string(after)) {
			return errors.New("other lines are not the same")
		}
		return nil
	}
	if len(bytes.TrimSpace(before)) == 0 {
		return c.readable(after)
	}
	for _, comment := range jsonComments(before) {
		if !bytes.Contains(after, []byte(comment)) {
			return errors.New("a comment is gone")
		}
	}
	old, err := c.beside(before)
	if err != nil {
		return err
	}
	now, err := c.beside(after)
	if err != nil {
		return err
	}
	if c.kind.ID == "claude" {
		// It keeps its state in the same file, and changes that as it runs. What
		// must stay is every server and every part.
		for key := range old {
			if _, ok := now[key]; !ok {
				return fmt.Errorf("%s is gone", key)
			}
		}
		return missingIn(old["mcpServers"], now["mcpServers"], "mcpServers")
	}
	return missingIn(old, now, "")
}

// beside are the settings without the server.
func (c mcpClient) beside(data []byte) (map[string]any, error) {
	settings := map[string]any{}
	decoder := json.NewDecoder(bytes.NewReader(withoutComments(bytes.TrimPrefix(data, []byte("\xef\xbb\xbf")))))
	decoder.UseNumber()
	if err := decoder.Decode(&settings); err != nil {
		return nil, err
	}
	for _, path := range c.paths {
		at := settings
		for _, key := range path {
			if at, _ = at[key].(map[string]any); at == nil {
				break
			}
		}
		delete(at, MCPName)
	}
	return settings, nil
}

// missingIn finds what was there and is not, or is something else.
func missingIn(before, after any, at string) error {
	old, ok := before.(map[string]any)
	if !ok {
		if before == nil || reflect.DeepEqual(before, after) {
			return nil
		}
		return fmt.Errorf("%s is not the same", at)
	}
	now, ok := after.(map[string]any)
	if !ok {
		if len(old) == 0 && after == nil {
			return nil
		}
		return fmt.Errorf("%s is gone", at)
	}
	for key, value := range old {
		if there, ok := now[key]; !ok && !emptyObject(value) {
			return fmt.Errorf("%s is gone", strings.TrimPrefix(at+"."+key, "."))
		} else if err := missingIn(value, there, strings.TrimPrefix(at+"."+key, ".")); err != nil {
			return err
		}
	}
	return nil
}

func emptyObject(value any) bool {
	object, ok := value.(map[string]any)
	return ok && len(object) == 0
}

// tomlBeside are the lines of Codex's settings outside the server's tables.
func tomlBeside(text string) string {
	var lines []string
	inside := false
	for line := range strings.Lines(text) {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "[") {
			name := tomlTable(line)
			inside = name == "mcp_servers."+MCPName || strings.HasPrefix(name, "mcp_servers."+MCPName+".")
		}
		if !inside && line != "" {
			lines = append(lines, line)
		}
	}
	return strings.Join(lines, "\n")
}

func (t MCPTools) run(ctx context.Context, id string, arguments []string) error {
	path, err := t.Find(id)
	if err != nil {
		return err
	}
	return t.Run(ctx, path, arguments...)
}

// change puts the server into the agent's file, or takes it out for no command.
// A file with comments is left alone: they would be lost. before is what the
// file had.
func (c mcpClient) change(file string, before []byte, command []string) error {
	if c.yaml {
		made, err := dshWithout(before)
		if command != nil {
			made, err = dshWith(before, command)
		}
		if err != nil {
			return err
		}
		return c.write(file, before, made)
	}
	settings, err := readObject(before)
	if err != nil {
		return fmt.Errorf("%s has comments, which would be lost, so change the entry %q in it yourself", file, MCPName)
	}
	if command == nil {
		for _, path := range c.paths {
			at := settings
			for _, key := range path {
				if at, _ = at.get(key).(*jsonObject); at == nil {
					break
				}
			}
			if at != nil {
				at.drop(MCPName)
			}
		}
	} else {
		at := settings
		for _, key := range c.paths[0] {
			next, ok := at.get(key).(*jsonObject)
			if !ok {
				next = &jsonObject{}
				at.set(key, next)
			}
			at = next
		}
		arguments := []any{}
		for _, word := range command[1:] {
			arguments = append(arguments, word)
		}
		if c.kind.ID == "opencode" {
			at.set(MCPName, object("type", "local", "command", append([]any{command[0]}, arguments...), "enabled", true))
		} else {
			at.set(MCPName, object("command", command[0], "args", arguments))
		}
	}
	made, err := writeObject(settings)
	if err != nil {
		return err
	}
	return c.write(file, before, made)
}

// write puts what was made of an agent's file in its place.
func (c mcpClient) write(file string, before, made []byte) error {
	// Looked at before it is written, not only after.
	if err := c.keeps(before, made); err != nil {
		return err
	}
	if now, err := os.ReadFile(file); err != nil && !os.IsNotExist(err) || err == nil && !bytes.Equal(now, before) {
		return errors.New("it was changed by another program just now")
	}
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		return err
	}
	return replaceFile(file, made)
}

// MCPEntry is the server as most agents have it in their settings, below key.
func MCPEntry(key string, command []string, more ...any) string {
	server := append(slices.Clone(more), "command", command[0], "args", command[1:])
	entry := map[string]any{key: map[string]any{MCPName: object(server...)}}
	text, _ := json.MarshalIndent(entry, "", "  ")
	return string(text)
}

// KindOfClient is the agent behind the name a client gives of itself over MCP.
func KindOfClient(name string) (Kind, bool) {
	lower := strings.ToLower(name)
	for _, client := range mcpClients {
		if id := client.kind.ID; lower == id || len(id) > 2 && strings.Contains(lower, id) || strings.HasPrefix(lower, id+"-") {
			return client.kind, true
		}
	}
	return known[lower], known[lower].ID != ""
}

// MCPAddCommand is what connects an agent in a terminal, nil for one without a
// command for it.
func MCPAddCommand(id string, command []string) []string {
	client, err := mcpClientOf(id)
	if err != nil || client.add == nil {
		return nil
	}
	return slices.Concat([]string{id}, client.add, []string{MCPName, "--"}, command)
}

// MCPManual is what goes into an agent's settings file, for a user who puts it
// there. byFile is as in MCPAgent.
func MCPManual(id string, command []string, byFile bool) string {
	switch id {
	case "dsh":
		return strings.TrimSpace(dshEntryText(command))
	case "codex":
		words := make([]string, len(command))
		for i, word := range command {
			words[i] = strconv.Quote(word)
		}
		return "[mcp_servers." + MCPName + "]\ncommand = " + words[0] + "\nargs = [" + strings.Join(words[1:], ", ") + "]"
	case "opencode":
		if byFile {
			text, _ := json.MarshalIndent(map[string]any{"mcp": map[string]any{MCPName: object("type", "local", "command", command, "enabled", true)}}, "", "  ")
			return string(text)
		}
		text, _ := json.MarshalIndent(map[string]any{"mcp": map[string]any{"servers": map[string]any{MCPName: object("type", "local", "command", command)}}}, "", "  ")
		return string(text)
	}
	return MCPEntry("mcpServers", command)
}
