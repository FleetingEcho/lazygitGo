package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// TestEffectCheckProcess is no test: checksEffectsApart runs it as the process
// that compiles an effect.
func TestEffectCheckProcess(t *testing.T) {
	switch os.Getenv("LAZYGITGO_TEST_EFFECT") {
	case "":
		t.Skip("only as a process of its own")
	case "crash":
		os.Exit(2)
	}
	code, _ := runEffectCheck([]string{effectCheckArgument}, os.Stdin, os.Stdout)
	os.Exit(code)
}

// checksEffectsApart has effects checked by the test's own program, in a data
// directory of the test.
func checksEffectsApart(t *testing.T) (dir string) {
	t.Helper()
	kept := effectChecker
	effectChecker = func() ([]string, error) {
		return []string{os.Args[0], "-test.run=^TestEffectCheckProcess$"}, nil
	}
	t.Setenv("LAZYGITGO_TEST_EFFECT", "check")
	dir = t.TempDir()
	useCustomEffects(dir)
	t.Cleanup(func() {
		effectChecker = kept
		customEffects.Lock()
		customEffects.dir, customEffects.read, customEffects.list, customEffects.update, customEffects.tell = "", false, nil, nil, nil
		customEffects.Unlock()
		setBackdrop(appSettings{})
	})
	return dir
}

func TestReadEffect(t *testing.T) {
	body := func(code string) string {
		return "package main\n\nvar Time float\n\nfunc Effect(pos vec2) vec4 {\n" + code + "\n}\n"
	}
	for _, c := range []struct{ name, source, want string }{
		{"nothing", " ", "no code"},
		{"no function", "package main\n", "func Effect"},
		{"not code", "Sure! Here is your effect.", ""},
		{"uniform bound", body("x := 0.0\nfor i := 0; i < int(Time); i++ { x += 1 }\nreturn vec4(x)"), "Line 7: A loop must count"},
		{"bound hidden by a variable", "package main\nconst n = 4\nvar Time float\nfunc Effect(pos vec2) vec4 {\nn := int(Time)\nx := 0.0\nfor i := 0; i < n; i++ { x += 1 }\nreturn vec4(x)\n}", "A loop must count"},
		{"no step", body("x := 0.0\nfor i := 0; i < 4; i += 0 { x += 1 }\nreturn vec4(x)"), "A loop must count"},
		{"wrong way", body("x := 0.0\nfor i := 0; i < 4; i-- { x += 1 }\nreturn vec4(x)"), "A loop must count"},
		{"counter set back", body("x := 0.0\nfor i := 0; i < 4; i++ { i = 0 }\nreturn vec4(x)"), "A loop must count"},
		{"endless", body("x := 0.0\nfor i := 0; i < 100000; i++ { for j := 0; j < 100000; j++ { x += 1 } }\nreturn vec4(x)"), "steps for each point"},
		{"recursion", "package main\nfunc a(x float) float { return b(x) }\nfunc b(x float) float { return a(x) }\nfunc Effect(pos vec2) vec4 { return vec4(a(pos.x)) }", "calls itself"},
		{"own input", "package main\nvar Speed float\nfunc Effect(pos vec2) vec4 { return vec4(Speed) }", "no input Speed"},
		{"input of another type", "package main\nvar Size vec3\nfunc Effect(pos vec2) vec4 { return vec4(Size, 1) }", "Size must be a vec2"},
		{"own entry", "package main\nfunc Fragment(dst vec4, pos vec2) vec4 { return dst }\nfunc Effect(pos vec2) vec4 { return vec4(0) }", "cannot use Fragment"},
		{"what is behind", body("return backdropAt(pos)"), "cannot use backdropAt"},
		{"images", body("return image0At(pos)"), "cannot use image0At"},
		{"huge array", body("var a [100000]float\nreturn vec4(a[0])"), "at most 256"},
	} {
		_, _, err := readEffect(c.source)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v, want %q", c.name, err, c.want)
		}
	}
	for name, source := range map[string]string{
		"example":                effectExample,
		"without its first line": strings.TrimPrefix(effectExample, "package main\n"),
		"loops":                  body("const n = 3\nx := 0.0\nfor i := 0; i < 2*n; i++ { for j := 8; j > 0; j -= 2 { if j == 4 { continue }\nx += float(i) } }\nfor k := range 4 { x += float(k) }\nreturn vec4(x)"),
	} {
		full, cost, err := readEffect(source)
		if err != nil || cost < 1 || cost > 5000 {
			t.Errorf("%s: cost %d, %v", name, cost, err)
			continue
		}
		if _, err := compileEffect(full); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestCleanEffectSource(t *testing.T) {
	want := strings.TrimSpace(effectExample)
	for _, answer := range []string{effectExample, "Here it is:\r\n\r\n```go\r\n" + strings.ReplaceAll(effectExample, "\n", "\r\n") + "```\r\nEnjoy!", "```\n" + effectExample + "\n```"} {
		if got := cleanEffectSource(answer); got != want {
			t.Errorf("cleaned %q", got)
		}
	}
	if !strings.Contains(effectPrompt("red fish"), "red fish") || !strings.Contains(effectPrompt(""), effectExample) {
		t.Error("the prompt lacks the wish or the example")
	}
}

func TestEffectIsCompiledInAnotherProcess(t *testing.T) {
	checksEffectsApart(t)
	if _, err := buildEffect(context.Background(), effectExample); err != nil {
		t.Fatal(err)
	}
	_, err := buildEffect(context.Background(), "package main\nfunc Effect(pos vec2) vec4 {\n\treturn vec4(missing)\n}\n")
	var known *effectError
	if !errors.As(err, &known) || known.line != 3 || !strings.Contains(known.text, "missing") {
		t.Fatalf("an error of the compiler: %v", err)
	}
	t.Setenv("LAZYGITGO_TEST_EFFECT", "crash")
	if _, err := buildEffect(context.Background(), effectExample); err == nil || !strings.Contains(err.Error(), "crashed") {
		t.Fatalf("a crash of the compiler: %v", err)
	}
}

func TestEffectCanvasFollowsItsCost(t *testing.T) {
	for _, c := range []struct {
		cost int
		gpu  bool
		w, h int
	}{{cost: 100, gpu: true, w: 1920, h: 1080}, {cost: maxEffectCost, gpu: true, w: 211, h: 119}, {cost: maxEffectCost}} {
		e := effectProgram{cost: c.cost}
		if w, h := e.canvasSize(1920, 1080, 1, c.gpu); w != c.w || h != c.h {
			t.Errorf("cost %d: %d×%d, want %d×%d", c.cost, w, h, c.w, c.h)
		}
	}
}

// An effect is added in the dialog, shows behind the window, and is there again
// the next time.
func TestAddingABackgroundEffect(t *testing.T) {
	h := menuTestApp(t)
	dir := checksEffectsApart(t)
	a := h.app
	customEffects.update = a.update
	var told []string
	customEffects.tell = func(name, reason string) { told = append(told, name+": "+reason) }
	a.openEffectEditor("")
	h.refresh()
	settle := func(what string, done func() bool) {
		t.Helper()
		// The code is tried once it rests.
		h.tester.Advance(effectTyping + time.Millisecond)
		h.refresh()
		h.waitFor(t, what, done)
	}
	a.effectEditor.source = "package main\nfunc Effect(pos vec2) vec4 { return vec4(oops) }"
	h.refresh()
	settle("error", func() bool { return a.effectEditor.fault != "" })
	if a.effectReady() || !h.tester.HasText("This effect cannot be loaded") {
		t.Fatalf("broken code counts as ready: %q", h.texts())
	}
	a.effectEditor.source, a.effectEditor.name = "```go\n"+effectExample+"```", "Lights"
	h.refresh()
	settle("effect", a.effectReady)
	if shots := os.Getenv("MYGO_SHOTS"); shots != "" {
		h.tester.Advance(time.Second)
		saveScreenshot(t, shots, "effect-editor", h.tester)
	}
	a.saveEffectEditor()
	h.refresh()
	setting := a.settings.BackdropEffect
	if a.effectEditor.open || !strings.HasPrefix(setting, customBackdropPrefix) || currentScene.Load() == nil {
		t.Fatalf("not in use: %q", setting)
	}
	files, _ := filepath.Glob(filepath.Join(dir, customEffectDir, "*"+customEffectFile))
	if len(files) != 1 {
		t.Fatalf("files: %v", files)
	}
	h.tester.Advance(time.Second)
	if a.crash != "" {
		t.Fatal(a.crash)
	}
	trial := filepath.Join(dir, customEffectDir, strings.TrimPrefix(setting, customBackdropPrefix)+customTrialFile)
	if _, err := os.Stat(trial); err != nil {
		t.Errorf("nothing tells that it is new on screen: %v", err)
	}
	again := func() {
		customEffects.Lock()
		customEffects.read, customEffects.list = false, nil
		customEffects.Unlock()
		setBackdrop(a.settings)
	}
	// The app ended while it was showing: it waits for the user.
	again()
	if effect, _ := customEffectNow(setting); effect.fault == "" || effect.name != "Lights" || currentScene.Load() != nil {
		t.Fatalf("it shows after a crash: %+v", effect)
	}
	endEffectTrials()
	if _, err := os.Stat(trial); err != nil {
		t.Error("an orderly end forgets the crash")
	}
	retryCustomEffect(setting)
	setBackdrop(a.settings)
	settle("effect again", func() bool { return currentScene.Load() != nil })
	h.tester.Advance(time.Second)
	endEffectTrials()
	if _, err := os.Stat(trial); err == nil {
		t.Error("an orderly end counts as a crash")
	}
	// One that no longer compiles is told of, and the app goes on without it.
	if err := os.WriteFile(files[0], []byte("// Name: Lights\npackage main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	again()
	settle("word of the failure", func() bool { return len(told) > 0 })
	if !strings.HasPrefix(told[0], "Lights: ") || currentScene.Load() != nil || a.crash != "" {
		t.Fatalf("told %q, crash %q", told, a.crash)
	}
	if err := deleteCustomEffect(setting); err != nil {
		t.Fatal(err)
	}
	if _, names := customEffectNames(); len(names) != 0 {
		t.Errorf("still there: %q", names)
	}
}

// An effect that fails as it is drawn goes, and the window stays.
func TestFailingEffectLeavesTheWindow(t *testing.T) {
	h := menuTestApp(t)
	checksEffectsApart(t)
	var told []string
	customEffects.update = h.app.update
	customEffects.tell = func(name, reason string) { told = append(told, name) }
	setting, err := saveCustomEffect("", "Broken", effectExample, &effectProgram{cost: 1})
	if err != nil {
		t.Fatal(err)
	}
	h.app.settings.BackdropEffect = setting
	h.app.settingsChanged()
	h.refresh()
	h.tester.Advance(100 * time.Millisecond)
	h.waitFor(t, "word of the failure", func() bool { return len(told) > 0 })
	if currentScene.Load() != nil || h.app.crash != "" {
		t.Fatalf("it is still drawn, crash %q", h.app.crash)
	}
	h.app.settings.BackdropEffect = "snow"
	h.app.settingsChanged()
	at := backdropClock.seconds
	h.refresh()
	for range 10 {
		h.tester.Advance(100 * time.Millisecond)
	}
	if backdropClock.seconds == at {
		t.Error("no other effect shows after it")
	}
}

func TestClearingHomeLeavesTheBackground(t *testing.T) {
	t.Cleanup(func() { setBackdrop(appSettings{}) })
	a, tt := newBackgroundPickerShot(t)
	a.settings.HomeBackgroundDisabled = true
	tt.SetDark(true)
	// What a page puts on the keyboard follows it by a frame.
	frames := func() {
		for range 3 {
			redraw()
			tt.Frame()
		}
	}
	show := func(effect string) {
		a.settings.BackdropEffect = effect
		a.settingsChanged()
		redraw()
		tt.Frame()
	}
	show("")
	if _, ok := tt.Find("Show only the background"); ok {
		t.Fatal("there is nothing to look at")
	}
	show("snow")
	at, ok := tt.Find("Show only the background")
	if !ok {
		t.Fatal("no button")
	}
	if err := tt.Click("Show only the background"); err != nil {
		t.Fatal(err)
	}
	frames()
	if _, ok := tt.Find("Settings"); ok || !a.homeCleared {
		t.Fatal("Home is still there")
	}
	back, ok := tt.Find("Bring Home back")
	if !ok {
		t.Fatal("no way back")
	}
	if off := back.X - at.X; off > 1 || off < -1 {
		t.Errorf("the way back moved from %v to %v", at, back)
	}
	if shots := os.Getenv("MYGO_SHOTS"); shots != "" {
		for range 20 * 30 {
			tt.Advance(time.Second / 30)
		}
		saveScreenshot(t, shots, "home-cleared", tt)
	}
	tt.Key(0, ui.KeyEscape)
	frames()
	if _, ok := tt.Find("Settings"); !ok || a.homeCleared {
		t.Fatal("Escape does not bring Home back")
	}
}

func TestEffectShots(t *testing.T) {
	shots := os.Getenv("MYGO_SHOTS")
	if shots == "" {
		t.Skip("set MYGO_SHOTS to a directory to write screenshots")
	}
	h := menuTestApp(t)
	checksEffectsApart(t)
	a := h.app
	a.settings.Language = "zh-Hans"
	h.refresh()
	t.Cleanup(func() { currentLanguage = defaultLanguage })
	a.openEffectEditor("")
	a.effectEditor.wish, a.effectEditor.name, a.effectEditor.source = "慢慢上升的小光点", "光点", effectExample
	h.refresh()
	h.tester.Advance(effectTyping + time.Millisecond)
	h.refresh()
	h.waitFor(t, "effect", a.effectReady)
	h.tester.Advance(time.Second)
	saveScreenshot(t, shots, "effect-editor-zh", h.tester)
	a.effectEditor.source = "package main\nfunc Effect(pos vec2) vec4 {\n\treturn vec4(oops)\n}"
	h.refresh()
	h.tester.Advance(effectTyping + time.Millisecond)
	h.refresh()
	h.waitFor(t, "error", func() bool { return a.effectEditor.fault != "" })
	h.tester.Advance(time.Second)
	saveScreenshot(t, shots, "effect-error-zh", h.tester)
	a.effectEditor.source = effectExample
	h.refresh()
	h.tester.Advance(effectTyping + time.Millisecond)
	h.refresh()
	h.waitFor(t, "effect", a.effectReady)
	a.saveEffectEditor()
	a.trySetting(settingsPageAppearance, "Background effect")
	h.refresh()
	h.tester.Advance(time.Second)
	h.refresh()
	saveScreenshot(t, shots, "effect-setting-zh", h.tester)
}
