package app

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"math"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/executil"
	"github.com/egoist/mygo/ui/shader"
)

// A background effect a user brings is a shader: a function that gives the color
// of a point at a time. It can read no file and call nothing of the app, so what
// is left to guard against is that it does not compile, that it takes the GPU
// longer than a frame has, and that a platform's own shader compiler falls over
// it. The first two are found by reading it here, and the last by compiling it in
// a process of its own before this one does.

const (
	// maxEffectSource is how long an effect's code may be, in bytes.
	maxEffectSource = 64 << 10
	// maxEffectCost is how many steps an effect may take for one point.
	maxEffectCost = 60_000
	// maxEffectArray is how many elements its arrays may have.
	maxEffectArray = 256
	// effectCheckTime is how long its compilation may take.
	effectCheckTime = 20 * time.Second
)

// effectInputs are the variables the app sets for an effect, with their types.
// One the code leaves out is declared for it.
var effectInputs = [...][2]string{{"Time", "float"}, {"Size", "vec2"}, {"Dark", "float"}, {"Amount", "float"}, {"Accent", "vec3"}}

// effectEntry makes the shader of an effect's function. What it returns is kept
// within the range of a color.
const effectEntry = `
func Fragment(dst vec4, pos vec2) vec4 {
	c := Effect(pos * Size / rectSize())
	a := clamp(c.a, 0, 1)
	return vec4(clamp(c.r, 0, 1)*a, clamp(c.g, 0, 1)*a, clamp(c.b, 0, 1)*a, a)
}
`

// effectError is what is wrong with an effect's code, at a line unless 0. The
// text is translated already.
type effectError struct {
	line int
	text string
}

func (e *effectError) Error() string {
	if e.line == 0 {
		return e.text
	}
	return trf("Line %d: %s", e.line, e.text)
}

// cleanEffectSource takes an assistant's answer down to its code.
func cleanEffectSource(answer string) string {
	text := strings.ReplaceAll(strings.TrimPrefix(answer, "\ufeff"), "\r\n", "\n")
	if _, rest, fenced := strings.Cut(text, "```"); fenced {
		if _, body, ok := strings.Cut(rest, "\n"); ok {
			body, _, _ = strings.Cut(body, "```")
			text = body
		}
	}
	return strings.TrimSpace(text)
}

// readEffect checks what an effect's code says and returns the source of its
// shader, whose lines are those of the code, and how many steps a point takes.
func readEffect(source string) (full string, cost int, err error) {
	switch {
	case strings.TrimSpace(source) == "":
		return "", 0, &effectError{text: tr("There is no code yet")}
	case len(source) > maxEffectSource:
		return "", 0, &effectError{text: tr("The code is too long")}
	}
	files := token.NewFileSet()
	file, err := parser.ParseFile(files, "", source, parser.SkipObjectResolution)
	if err != nil && !strings.Contains(source, "package ") {
		// Without the line that starts a file, but otherwise whole.
		source = "package main; " + source
		files = token.NewFileSet()
		file, err = parser.ParseFile(files, "", source, parser.SkipObjectResolution)
	}
	if err != nil {
		return "", 0, plainEffectError(err)
	}
	meter := &effectMeter{files: files, consts: map[string]ast.Expr{}, hidden: map[string]bool{},
		funcs: map[string]*ast.FuncDecl{}, costs: map[string]int{}, busy: map[string]bool{}}
	declared := meter.collect(file)
	if meter.funcs["Effect"] == nil {
		meter.fail(token.NoPos, tr("It needs a function func Effect(pos vec2) vec4"))
	}
	cost = meter.function("Effect")
	if meter.err != nil {
		return "", 0, meter.err
	}
	if cost > maxEffectCost {
		return "", cost, &effectError{text: trf("It takes %d steps for each point, and at most %d leave the app smooth: use fewer or shorter loops", cost, maxEffectCost)}
	}
	full = source + "\n"
	for _, input := range effectInputs {
		if !declared[input[0]] {
			full += "\nvar " + input[0] + " " + input[1]
		}
	}
	return full + "\n" + effectEntry, cost, nil
}

// plainEffectError shortens a parser's or a compiler's errors to the first one.
func plainEffectError(err error) error {
	text, _, _ := strings.Cut(strings.TrimSpace(err.Error()), "\n")
	text = strings.TrimPrefix(text, "shader: ")
	// They start with the line and the column.
	if at, rest, ok := strings.Cut(text, ":"); ok {
		if line, err := strconv.Atoi(at); err == nil {
			if column, message, ok := strings.Cut(rest, ":"); ok {
				if _, err := strconv.Atoi(column); err == nil {
					rest = message
				}
			}
			return &effectError{line: line, text: strings.TrimSpace(rest)}
		}
	}
	return &effectError{text: text}
}

// effectMeter counts the steps of an effect's functions.
type effectMeter struct {
	files *token.FileSet
	// consts are the constants, and hidden the names that also stand for
	// something else somewhere, whose values are not relied on.
	consts map[string]ast.Expr
	hidden map[string]bool
	funcs  map[string]*ast.FuncDecl
	costs  map[string]int
	busy   map[string]bool
	err    *effectError
}

func (m *effectMeter) fail(at token.Pos, text string) {
	if m.err == nil {
		m.err = &effectError{text: text}
		if at.IsValid() {
			m.err.line = m.files.Position(at).Line
		}
	}
}

// effectForeign are the names of what the shaders of the app itself use.
var effectForeign = []string{"Fragment", "ColorEffect", "DistortionEffect", "LayerEffect", "layerAt", "layerSample",
	"backdropAt", "backdropSample", "instanceData", "instanceIndex"}

// collect notes the constants and functions of file, and returns the inputs it
// declares.
func (m *effectMeter) collect(file *ast.File) (inputs map[string]bool) {
	inputs = map[string]bool{}
	hide := func(names ...*ast.Ident) {
		for _, name := range names {
			if name != nil {
				m.hidden[name.Name] = true
			}
		}
	}
	for _, decl := range file.Decls {
		switch decl := decl.(type) {
		case *ast.FuncDecl:
			if m.funcs[decl.Name.Name] != nil {
				m.fail(decl.Pos(), trf("%s is there twice", decl.Name.Name))
			}
			m.funcs[decl.Name.Name] = decl
		case *ast.GenDecl:
			if decl.Tok != token.VAR {
				continue
			}
			for _, spec := range decl.Specs {
				spec := spec.(*ast.ValueSpec)
				for _, name := range spec.Names {
					at := slices.IndexFunc(effectInputs[:], func(input [2]string) bool { return input[0] == name.Name })
					if at < 0 {
						m.fail(name.Pos(), trf("The app has no input %s, only Time, Size, Dark, Amount and Accent", name.Name))
						continue
					}
					if kind, ok := spec.Type.(*ast.Ident); !ok || kind.Name != effectInputs[at][1] {
						m.fail(name.Pos(), trf("%s must be a %s", name.Name, effectInputs[at][1]))
					}
					inputs[name.Name] = true
				}
			}
		}
	}
	ast.Inspect(file, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.GenDecl:
			for _, spec := range n.Specs {
				value, ok := spec.(*ast.ValueSpec)
				if !ok {
					continue
				}
				if n.Tok != token.CONST {
					hide(value.Names...)
					continue
				}
				for i, name := range value.Names {
					if m.consts[name.Name] != nil || i >= len(value.Values) {
						hide(name)
						continue
					}
					m.consts[name.Name] = value.Values[i]
				}
			}
		case *ast.AssignStmt:
			if n.Tok == token.DEFINE {
				for _, left := range n.Lhs {
					if name, ok := left.(*ast.Ident); ok {
						hide(name)
					}
				}
			}
		case *ast.RangeStmt:
			for _, left := range []ast.Expr{n.Key, n.Value} {
				if name, ok := left.(*ast.Ident); ok {
					hide(name)
				}
			}
		case *ast.Field:
			hide(n.Names...)
		case *ast.ArrayType:
			if _, nested := n.Elt.(*ast.ArrayType); nested {
				m.fail(n.Pos(), tr("An array cannot hold arrays"))
			}
			if _, counted := n.Len.(*ast.Ellipsis); !counted && n.Len != nil {
				if size, ok := m.value(n.Len, 0); !ok || size > maxEffectArray {
					m.fail(n.Pos(), trf("An array holds a fixed number of elements, at most %d", maxEffectArray))
				}
			}
		case *ast.Ident:
			name := n.Name
			image := strings.HasPrefix(name, "image") && len(name) > 6 && (strings.HasSuffix(name, "At") || strings.HasSuffix(name, "Sample") || strings.HasSuffix(name, "Size"))
			if image || strings.HasPrefix(name, "__") || slices.Contains(effectForeign, name) {
				m.fail(n.Pos(), trf("An effect cannot use %s", name))
			}
		}
		return true
	})
	return inputs
}

// value works out a constant expression.
func (m *effectMeter) value(e ast.Expr, depth int) (float64, bool) {
	if depth > 40 {
		return 0, false
	}
	switch e := e.(type) {
	case *ast.ParenExpr:
		return m.value(e.X, depth+1)
	case *ast.BasicLit:
		v, err := strconv.ParseFloat(e.Value, 64)
		if err != nil {
			whole, wrong := strconv.ParseInt(e.Value, 0, 64)
			return float64(whole), wrong == nil
		}
		return v, e.Kind == token.INT || e.Kind == token.FLOAT
	case *ast.Ident:
		if known := m.consts[e.Name]; known != nil && !m.hidden[e.Name] {
			return m.value(known, depth+1)
		}
	case *ast.CallExpr:
		if kind, ok := e.Fun.(*ast.Ident); ok && len(e.Args) == 1 && (kind.Name == "int" || kind.Name == "float") && m.funcs[kind.Name] == nil {
			v, ok := m.value(e.Args[0], depth+1)
			if kind.Name == "int" {
				v = math.Trunc(v)
			}
			return v, ok
		}
	case *ast.UnaryExpr:
		if v, ok := m.value(e.X, depth+1); ok && e.Op == token.SUB {
			return -v, true
		}
	case *ast.BinaryExpr:
		x, first := m.value(e.X, depth+1)
		y, second := m.value(e.Y, depth+1)
		if !first || !second {
			return 0, false
		}
		switch e.Op {
		case token.ADD:
			return x + y, true
		case token.SUB:
			return x - y, true
		case token.MUL:
			return x * y, true
		}
	}
	return 0, false
}

// endlessSteps stands for more steps than any effect may take.
const endlessSteps = 1 << 30

func addSteps(a, b int) int { return min(a+b, endlessSteps) }

// function counts the steps of a call of one of the effect's own functions.
func (m *effectMeter) function(name string) int {
	if cost, known := m.costs[name]; known {
		return cost
	}
	decl := m.funcs[name]
	if decl == nil || decl.Body == nil {
		return 0
	}
	if m.busy[name] {
		m.fail(decl.Pos(), trf("%s calls itself", name))
		return 0
	}
	m.busy[name] = true
	cost := m.steps(decl.Body)
	m.busy[name] = false
	m.costs[name] = cost
	return cost
}

// steps counts the operations of n, those of a loop as often as it runs.
func (m *effectMeter) steps(n ast.Node) (total int) {
	loop := func(times float64, parts ...ast.Node) {
		once := 2
		for _, part := range parts {
			once = addSteps(once, m.steps(part))
		}
		total = addSteps(total, int(min(math.Max(times, 0)*float64(once), endlessSteps)))
	}
	ast.Inspect(n, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.ForStmt:
			times, ok := m.rounds(n)
			if !ok {
				m.fail(n.Pos(), tr("A loop must count from one fixed number to another, as in for i := 0; i < 8; i++"))
				return false
			}
			loop(times, n.Body)
			return false
		case *ast.RangeStmt:
			times, ok := m.value(n.X, 0)
			if !ok {
				m.fail(n.Pos(), tr("A loop must count from one fixed number to another, as in for i := 0; i < 8; i++"))
				return false
			}
			loop(times, n.Body)
			return false
		case *ast.CallExpr:
			total = addSteps(total, 2)
			if name, ok := n.Fun.(*ast.Ident); ok {
				total = addSteps(total, m.function(name.Name))
			}
		case *ast.BinaryExpr, *ast.UnaryExpr, *ast.AssignStmt, *ast.IndexExpr, *ast.IfStmt:
			total = addSteps(total, 1)
		}
		return true
	})
	return total
}

// rounds is how often a loop runs, unless that depends on more than fixed numbers.
func (m *effectMeter) rounds(loop *ast.ForStmt) (float64, bool) {
	start, ok := loop.Init.(*ast.AssignStmt)
	if !ok || len(start.Lhs) != 1 || len(start.Rhs) != 1 {
		return 0, false
	}
	counter, ok := start.Lhs[0].(*ast.Ident)
	if !ok {
		return 0, false
	}
	counts := func(e ast.Expr) bool {
		name, ok := e.(*ast.Ident)
		return ok && name.Name == counter.Name
	}
	from, ok := m.value(start.Rhs[0], 0)
	if !ok {
		return 0, false
	}
	until, ok := loop.Cond.(*ast.BinaryExpr)
	if !ok || !counts(until.X) {
		return 0, false
	}
	to, ok := m.value(until.Y, 0)
	if !ok {
		return 0, false
	}
	var step float64
	switch post := loop.Post.(type) {
	case *ast.IncDecStmt:
		step = 1
		if post.Tok == token.DEC {
			step = -1
		}
		ok = counts(post.X)
	case *ast.AssignStmt:
		if len(post.Lhs) != 1 || len(post.Rhs) != 1 || !counts(post.Lhs[0]) {
			return 0, false
		}
		if step, ok = m.value(post.Rhs[0], 0); post.Tok == token.SUB_ASSIGN {
			step = -step
		} else if post.Tok != token.ADD_ASSIGN {
			return 0, false
		}
	default:
		return 0, false
	}
	if !ok || step == 0 {
		return 0, false
	}
	// The body leaves the counter alone.
	ast.Inspect(loop.Body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.AssignStmt:
			for _, left := range n.Lhs {
				ok = ok && !counts(left)
			}
		case *ast.IncDecStmt:
			ok = ok && !counts(n.X)
		}
		return ok
	})
	if !ok {
		return 0, false
	}
	switch until.Op {
	case token.LSS, token.LEQ:
		ok = step > 0
	case token.GTR, token.GEQ:
		ok = step < 0
	default:
		return 0, false
	}
	if !ok {
		return 0, false
	}
	// One more than needed for a bound that is met exactly.
	return math.Max(math.Floor((to-from)/step)+1, 0), true
}

// compileEffect compiles the shader of an effect here, down to the code of the
// GPU. An effect is compiled apart first (checkEffectApart).
func compileEffect(full string) (sh *shader.Shader, err error) {
	defer func() {
		if fault := recover(); fault != nil {
			sh, err = nil, &effectError{text: fmt.Sprint(fault)}
		}
	}()
	if sh, err = shader.Compile(full); err == nil {
		err = sh.Wait()
	}
	if err != nil {
		return nil, plainEffectError(err)
	}
	return sh, nil
}

// effectCheckArgument has the app compile an effect and end.
const effectCheckArgument = "--check-background-effect"

// effectRefused is what it ends with for code that does not compile. Any other
// failure is a crash.
const effectRefused = 3

// runEffectCheck is the app as that check: the code comes in, and what is wrong
// with it goes out.
func runEffectCheck(args []string, in io.Reader, out io.Writer) (code int, handled bool) {
	if len(args) != 1 || args[0] != effectCheckArgument {
		return 0, false
	}
	source, err := io.ReadAll(io.LimitReader(in, 2*maxEffectSource))
	if err != nil {
		return 1, true
	}
	if _, err := compileEffect(string(source)); err != nil {
		var known *effectError
		if errors.As(err, &known) {
			fmt.Fprintf(out, "%d\n%s", known.line, known.text)
		}
		return effectRefused, true
	}
	return 0, true
}

// effectChecker is the command that checks an effect. Tests name their own.
var effectChecker = func() ([]string, error) {
	path, err := os.Executable()
	return []string{path, effectCheckArgument}, err
}

// checkEffectApart compiles the shader in another process, which a compiler that
// crashes or never ends takes down instead of this one.
func checkEffectApart(ctx context.Context, full string) error {
	command, err := effectChecker()
	if err != nil {
		return err
	}
	timed, cancel := context.WithTimeout(ctx, effectCheckTime)
	defer cancel()
	check := executil.CommandContext(timed, command[0], command[1:]...)
	check.Stdin = strings.NewReader(full)
	var out bytes.Buffer
	check.Stdout = &out
	err = check.Run()
	switch {
	case err == nil:
		return nil
	case ctx.Err() != nil:
		return ctx.Err()
	case timed.Err() != nil:
		return &effectError{text: tr("The graphics driver takes too long to compile it")}
	case check.ProcessState != nil && check.ProcessState.ExitCode() == effectRefused:
		at, text, _ := strings.Cut(out.String(), "\n")
		line, _ := strconv.Atoi(at)
		return &effectError{line: line, text: text}
	case check.ProcessState == nil:
		return err
	}
	return &effectError{text: tr("It crashed the shader compiler")}
}

// buildEffect makes a program of an effect's code. It takes a moment, and runs
// away from the window's goroutine.
func buildEffect(ctx context.Context, source string) (*effectProgram, error) {
	full, cost, err := readEffect(source)
	if err != nil {
		return nil, err
	}
	if err := checkEffectApart(ctx, full); err != nil {
		return nil, err
	}
	sh, err := compileEffect(full)
	if err != nil {
		return nil, err
	}
	return &effectProgram{shader: sh, cost: max(cost, 1)}, nil
}
