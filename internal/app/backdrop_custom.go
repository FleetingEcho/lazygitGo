package app

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"
)

// The background effects a user has added. Each is a file of code in the data
// directory, and shows as one of the backdropScenes once it is compiled.

// customBackdropPrefix starts the name of such an effect in the settings.
const customBackdropPrefix = "custom:"

const (
	customEffectDir  = "background-effects"
	customEffectFile = ".kage"
	// customTrialFile stands beside an effect from when it is first drawn until
	// it has been for effectTrial. One that is still there as the app starts is
	// of an effect the app ended under, which then waits for the user.
	customTrialFile = ".trial"
	effectTrial     = 10 * time.Second
	customNameLine  = "// Name: "
)

// customEffect is one of them.
type customEffect struct {
	id, name, source string
	// scene draws it, nil until it is compiled.
	scene *backdropScene
	// fault is why it does not show, building that it is being compiled, and
	// halted that the app ended while it was new on screen.
	fault    string
	building bool
	halted   bool
	// version counts the times its code changed.
	version int
}

// customEffects are the effects there are. Their fields are read and set with the
// lock held, as they are compiled on goroutines of their own.
var customEffects struct {
	sync.Mutex
	dir  string
	read bool
	list []*customEffect
	// update runs a function on the window's goroutine and shows what changed, and
	// tell reports an effect that does not load.
	update func(fn func())
	tell   func(name, reason string)
}

// useCustomEffects names the data directory that holds the effects.
func useCustomEffects(dataDir string) {
	c := &customEffects
	c.Lock()
	defer c.Unlock()
	if dir := filepath.Join(dataDir, customEffectDir); dataDir != "" && c.dir != dir {
		c.dir, c.read, c.list = dir, false, nil
	}
}

// readCustomEffects lists the files once. The lock is held.
func readCustomEffects() []*customEffect {
	c := &customEffects
	if c.read || c.dir == "" {
		return c.list
	}
	c.read = true
	files, _ := os.ReadDir(c.dir)
	for _, file := range files {
		id, ours := strings.CutSuffix(file.Name(), customEffectFile)
		if !ours || !file.Type().IsRegular() {
			continue
		}
		path := filepath.Join(c.dir, file.Name())
		if info, err := file.Info(); err != nil || info.Size() > 2*maxEffectSource {
			continue
		}
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		effect := &customEffect{id: id, name: id, source: strings.ReplaceAll(string(data), "\r\n", "\n")}
		if first, rest, ok := strings.Cut(effect.source, "\n"); ok && strings.HasPrefix(first, customNameLine) {
			if name := strings.TrimSpace(strings.TrimPrefix(first, customNameLine)); name != "" {
				effect.name, effect.source = name, rest
			}
		}
		if _, err := os.Stat(filepath.Join(c.dir, id+customTrialFile)); err == nil {
			effect.halted = true
			effect.fault = "halted"
		}
		c.list = append(c.list, effect)
	}
	slices.SortFunc(c.list, func(a, b *customEffect) int { return strings.Compare(a.name, b.name) })
	return c.list
}

// findCustomEffect returns the effect a setting names, or nil. The lock is held.
func findCustomEffect(setting string) *customEffect {
	id, custom := strings.CutPrefix(setting, customBackdropPrefix)
	if !custom {
		return nil
	}
	for _, effect := range readCustomEffects() {
		if effect.id == id {
			return effect
		}
	}
	return nil
}

// customEffectNow is a copy of the effect a setting names.
func customEffectNow(setting string) (customEffect, bool) {
	customEffects.Lock()
	defer customEffects.Unlock()
	if effect := findCustomEffect(setting); effect != nil {
		return *effect, true
	}
	return customEffect{}, false
}

// customEffectNames are the settings and names of the effects.
func customEffectNames() (settings, names []string) {
	customEffects.Lock()
	defer customEffects.Unlock()
	for _, effect := range readCustomEffects() {
		settings, names = append(settings, customBackdropPrefix+effect.id), append(names, effect.name)
	}
	return settings, names
}

// sceneFor is the scene of an effect, or nil: a custom one is compiled when it is
// first asked for, and the background stays plain until then.
func sceneFor(effect string) *backdropScene {
	if scene := backdropScenes[effect]; scene != nil {
		return scene
	}
	customEffects.Lock()
	defer customEffects.Unlock()
	custom := findCustomEffect(effect)
	if custom == nil {
		return nil
	}
	if custom.scene == nil && custom.fault == "" && !custom.building {
		custom.building = true
		go loadCustomEffect(custom, custom.version, custom.source)
	}
	return custom.scene
}

// loadCustomEffect compiles an effect that was added before.
func loadCustomEffect(effect *customEffect, version int, source string) {
	defer recoverBackgroundLog()
	program, err := buildEffect(context.Background(), source)
	c := &customEffects
	c.Lock()
	if effect.version != version {
		c.Unlock()
		return
	}
	effect.building = false
	if err != nil {
		effect.fault = err.Error()
	} else {
		effect.scene = customScene(effect.id, program)
	}
	name, update, tell := effect.name, c.update, c.tell
	c.Unlock()
	if update == nil {
		return
	}
	update(func() {
		if err != nil && tell != nil {
			tell(name, err.Error())
		}
		refreshCustomScene()
	})
}

// refreshCustomScene has the effect in use show, or not, after a change of it.
func refreshCustomScene() {
	if settings := backdropSettings; strings.HasPrefix(settings.BackdropEffect, customBackdropPrefix) {
		setBackdrop(settings)
	}
}

// customScene is the scene an effect's program paints.
func customScene(id string, program *effectProgram) *backdropScene {
	tried := false
	return &backdropScene{faint: true, paint: func(p *ui.Painter, r ui.Rect, now sceneMoment, _ [4]s.Color, strength float32) {
		if program.fault != "" {
			return
		}
		if !tried {
			tried = true
			tryCustomEffect(id)
		}
		clipPaint(p, r, panelRadius(p, r, now.sheet), func() {
			program.paint(p, now.sheet, now.seconds*now.choice.speed, float32(now.choice.amount), strength)
		})
		if program.fault != "" {
			faultCustomEffect(id, program.fault)
		}
	}}
}

// faultCustomEffect takes an effect that failed as it was drawn off the screen.
func faultCustomEffect(id, reason string) {
	c := &customEffects
	c.Lock()
	effect := findCustomEffect(customBackdropPrefix + id)
	if effect == nil {
		c.Unlock()
		return
	}
	effect.scene, effect.fault = nil, reason
	name, update, tell := effect.name, c.update, c.tell
	c.Unlock()
	endEffectTrial(id)
	if update != nil {
		go update(func() {
			if tell != nil {
				tell(name, reason)
			}
			refreshCustomScene()
		})
	}
}

func effectTrialPath(id string) string {
	customEffects.Lock()
	defer customEffects.Unlock()
	if customEffects.dir == "" {
		return ""
	}
	return filepath.Join(customEffects.dir, id+customTrialFile)
}

// tryCustomEffect notes that an effect comes on screen, until it has been there
// for a while.
func tryCustomEffect(id string) {
	path := effectTrialPath(id)
	if path == "" {
		return
	}
	_ = os.WriteFile(path, nil, 0o644)
	time.AfterFunc(effectTrial, func() { _ = os.Remove(path) })
}

func endEffectTrial(id string) {
	if path := effectTrialPath(id); path != "" {
		_ = os.Remove(path)
	}
}

// endEffectTrials is for an app that ends as it should. One that waited for the
// user since the start goes on waiting.
func endEffectTrials() {
	customEffects.Lock()
	var done []string
	for _, effect := range customEffects.list {
		if !effect.halted {
			done = append(done, effect.id)
		}
	}
	customEffects.Unlock()
	for _, id := range done {
		endEffectTrial(id)
	}
}

// retryCustomEffect has an effect that failed tried again.
func retryCustomEffect(setting string) {
	customEffects.Lock()
	effect := findCustomEffect(setting)
	if effect != nil {
		effect.fault, effect.scene, effect.halted = "", nil, false
	}
	customEffects.Unlock()
	if effect != nil {
		endEffectTrial(effect.id)
	}
}

// saveCustomEffect keeps an effect's code, as a new one for an empty id, and
// returns the setting that names it.
func saveCustomEffect(id, name, source string, program *effectProgram) (string, error) {
	name = strings.Join(strings.Fields(name), " ")
	c := &customEffects
	c.Lock()
	defer c.Unlock()
	if c.dir == "" {
		return "", os.ErrNotExist
	}
	list := readCustomEffects()
	if id == "" {
		var random [6]byte
		if _, err := rand.Read(random[:]); err != nil {
			return "", err
		}
		id = hex.EncodeToString(random[:])
	}
	// The names tell the effects apart in the list.
	taken := func(name string) bool {
		return slices.Contains(backdropNames(), name) ||
			slices.ContainsFunc(list, func(other *customEffect) bool { return other.id != id && other.name == name })
	}
	for base, n := name, 2; taken(name); n++ {
		name = fmt.Sprintf("%s %d", base, n)
	}
	if err := os.MkdirAll(c.dir, 0o755); err != nil {
		return "", err
	}
	path := filepath.Join(c.dir, id+customEffectFile)
	if err := os.WriteFile(path+".tmp", []byte(customNameLine+name+"\n"+source), 0o644); err != nil {
		return "", err
	}
	if err := os.Rename(path+".tmp", path); err != nil {
		return "", err
	}
	_ = os.Remove(filepath.Join(c.dir, id+customTrialFile))
	effect := findCustomEffect(customBackdropPrefix + id)
	if effect == nil {
		effect = &customEffect{id: id}
		c.list = append(c.list, effect)
	}
	effect.name, effect.source, effect.fault, effect.building, effect.halted = name, source, "", false, false
	effect.version++
	effect.scene = customScene(id, program)
	return customBackdropPrefix + id, nil
}

// deleteCustomEffect removes an effect and its file.
func deleteCustomEffect(setting string) error {
	c := &customEffects
	c.Lock()
	defer c.Unlock()
	effect := findCustomEffect(setting)
	if effect == nil {
		return nil
	}
	if err := os.Remove(filepath.Join(c.dir, effect.id+customEffectFile)); err != nil && !os.IsNotExist(err) {
		return err
	}
	_ = os.Remove(filepath.Join(c.dir, effect.id+customTrialFile))
	effect.version++
	c.list = slices.DeleteFunc(c.list, func(other *customEffect) bool { return other == effect })
	return nil
}

// effectProgram is a compiled effect with the canvas it is worked out on. The
// window and its panels show parts of that one canvas, and its size follows from
// how much work the effect is, so that a costly one gets softer and not slow.
type effectProgram struct {
	shader *shader.Shader
	cost   int
	canvas *ui.Canvas
	shown  effectMoment
	// fault is what went wrong as it was drawn, after which it is not again.
	fault string
}

// effectMoment is what a canvas shows.
type effectMoment struct {
	seconds, amount float32
	size            ui.Rect
	dark            bool
	accent          s.Color
}

const (
	// effectWork is how many steps a picture may take on the GPU, and
	// effectWorkCPU without one.
	effectWork, effectWorkCPU = 1.5e9, 4e6
	// effectLeastPixels is the smallest canvas that still shows anything.
	effectLeastPixels = 300
	// effectStart is how far an effect is as it begins, for one that comes up
	// slowly to show at once, and at rest.
	effectStart = 20
	// effectAround is after how many seconds it starts over: a number that grows
	// for days gets too coarse to move by.
	effectAround = 7200
)

// canvasSize is the size of the canvas for a sheet at the painter's scale, 0 for
// none.
func (e *effectProgram) canvasSize(w, h, scale float32, gpu bool) (int, int) {
	work := effectWork
	if !gpu {
		work = effectWorkCPU
	}
	full := float64(w*scale) * float64(h*scale)
	if full < 1 {
		return 0, 0
	}
	pixels := min(full, work/float64(e.cost))
	if pixels < effectLeastPixels && pixels < full {
		return 0, 0
	}
	share := math.Sqrt(pixels / full)
	return max(int(math.Ceil(float64(w*scale)*share)), 1), max(int(math.Ceil(float64(h*scale)*share)), 1)
}

// paint draws the effect over sheet.
func (e *effectProgram) paint(p *ui.Painter, sheet ui.Rect, seconds float64, amount, strength float32) {
	if e.fault != "" {
		return
	}
	defer func() {
		if fault := recover(); fault != nil {
			e.fault = fmt.Sprint(fault)
		}
	}()
	w, h := e.canvasSize(sheet.W, sheet.H, p.Scale(), p.Accelerated())
	if w == 0 {
		return
	}
	if e.canvas != nil {
		if had, tall := e.canvas.Size(); had != w || tall != h {
			e.canvas = nil
		}
	}
	theme := p.Theme()
	now := effectMoment{seconds: float32(math.Mod(seconds+effectStart, effectAround)), amount: amount,
		size: ui.Rect{W: sheet.W, H: sheet.H}, dark: theme.Dark, accent: theme.Accent}
	if e.canvas == nil || e.shown != now {
		if e.canvas == nil {
			e.canvas = ui.NewCanvas(w, h)
		}
		e.shown = now
		dark := float32(0)
		if now.dark {
			dark = 1
		}
		e.canvas.Draw(p, func(cp *ui.Painter) {
			defer func() {
				if fault := recover(); fault != nil {
					e.fault = fmt.Sprint(fault)
				}
			}()
			e.shader.Draw(cp, ui.Rect{W: float32(w), H: float32(h)}, shader.Options{Uniforms: map[string]any{
				"Time": now.seconds, "Size": []float32{sheet.W, sheet.H}, "Dark": dark, "Amount": now.amount,
				"Accent": []float32{float32(now.accent.R) / 255, float32(now.accent.G) / 255, float32(now.accent.B) / 255}}})
		})
	}
	bitmap := e.canvas.Bitmap()
	if p.Accelerated() {
		auroraShow().Draw(p, sheet, shader.Options{Images: [4]*ui.Bitmap{bitmap, bitmap}, Uniforms: map[string]any{"Strength": strength, "On": float32(0)}})
		return
	}
	p.ImageRegion(bitmap, ui.Rect{W: float32(w), H: float32(h)}, sheet, ui.ImageOptions{Tint: s.RGBA(255, 255, 255, strength)})
}
