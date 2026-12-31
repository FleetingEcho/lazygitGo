package app

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestImageZoomKeepsThePointUnderThePointer(t *testing.T) {
	box := ui.Rect{W: 400, H: 300}
	near := func(a, b float32) bool { return math.Abs(float64(a-b)) < 0.05 }
	at := func(z imageZoom, x, y float32) (float32, float32) {
		r := z.place(box, 900, 1550)
		return (x - r.X) / r.W, (y - r.Y) / r.H
	}
	z := imageZoom{}.scaled(box, 900, 1550, 200, 100, 1)
	x, y := at(z, 210, 120)
	z = z.scaled(box, 900, 1550, 210, 120, 2)
	if gotX, gotY := at(z, 210, 120); math.Abs(float64(gotX-x)) > 0.001 || math.Abs(float64(gotY-y)) > 0.001 {
		t.Errorf("the point moved from %v, %v to %v, %v", x, y, gotX, gotY)
	}
	far := z.moved(box, 900, 1550, -1e6, -1e6).place(box, 900, 1550)
	if !near(far.X+far.W, box.W) || !near(far.Y+far.H, box.H) {
		t.Errorf("the picture left its pane: %+v", far)
	}
	if got := z.scaled(box, 900, 1550, 0, 0, 0.001); got != (imageZoom{}) {
		t.Errorf("zoomed out past the whole picture: %+v", got)
	}
	if got := z.scaled(box, 900, 1550, 0, 0, 1e6); got.scale != maxImageScale {
		t.Errorf("scale = %v", got.scale)
	}
	// A picture smaller than its pane goes down to its own size.
	if got := (imageZoom{}).scaled(box, 10, 10, 0, 0, 0.1); got.scale != 1 {
		t.Errorf("a small picture's scale = %v", got.scale)
	}
}

func TestImageZoomsWithTheWheelAndMovesWithADrag(t *testing.T) {
	// Stripes, to see in a screenshot which part shows.
	stripes := image.NewRGBA(image.Rect(0, 0, 900, 1550))
	for y := range 1550 {
		for x := range 900 {
			stripes.SetRGBA(x, y, color.RGBA{R: uint8(x / 50 * 14), G: uint8(y / 50 * 8), B: 120, A: 255})
		}
	}
	var data bytes.Buffer
	if err := png.Encode(&data, stripes); err != nil {
		t.Fatal(err)
	}
	stubCodeWorkspace(t, map[string]string{"picture.png": data.String()})
	h := menuTestApp(t)
	openCodePageForTest(t, h, 1)
	h.app.openCodeFile("picture.png", 0)
	h.waitFor(t, "the image preview", func() bool {
		document := h.app.code.documents["picture.png"]
		return document != nil && !document.loading && document.imagePreview != nil
	})
	h.refresh()
	zoom := &h.app.code.documents["picture.png"].imagePreview.zoom
	info, ok := h.tester.AccessByRole(ui.RoleImage, "picture.png")
	if !ok {
		t.Fatal("no picture")
	}
	middle := ui.Point{X: info.Bounds.X + info.Bounds.W/2, Y: info.Bounds.Y + info.Bounds.H/2}
	h.tester.Wheel(middle, 0, 40, false, 0)
	if zoom.scale != 0 {
		t.Error("the wheel alone zooms")
	}
	const up = float32(-40)
	for range 4 {
		h.tester.Wheel(middle, 0, up, false, ui.Ctrl)
	}
	h.refresh()
	larger := *zoom
	if larger.scale == 0 || !h.tester.HasText("Fit image") {
		t.Fatalf("Ctrl and the wheel do not zoom: %+v, %q", larger, h.texts())
	}
	if after, _ := h.tester.AccessByRole(ui.RoleImage, "picture.png"); after.Bounds != info.Bounds {
		t.Errorf("the pane moved from %v to %v", info.Bounds, after.Bounds)
	}
	if dir := os.Getenv("MYGO_SHOTS"); dir != "" {
		saveScreenshot(t, dir, "image-zoom", h.tester)
	}
	h.tester.Drag(middle, ui.Point{X: middle.X, Y: middle.Y - 60})
	dragged := *zoom
	if dragged.y <= larger.y {
		t.Errorf("a drag up does not show what is below: %+v, then %+v", larger, dragged)
	}
	h.tester.Wheel(middle, 0, up/4, false, 0)
	if zoom.y >= dragged.y {
		t.Errorf("the wheel does not move a zoomed picture: %+v, then %+v", dragged, *zoom)
	}
	h.tester.Wheel(middle, 0, -up, false, ui.Ctrl)
	if zoom.scale >= larger.scale {
		t.Error("the wheel does not zoom out")
	}
	if err := h.tester.Click("Fit image"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	if zoom.scale != 0 || h.tester.HasText("Fit image") {
		t.Errorf("not the whole picture: %+v", *zoom)
	}
	h.tester.ClickAt(middle)
	h.tester.PressButton(middle, 0, 2)
	if zoom.scale != 1 {
		t.Errorf("a double click shows it at %v", zoom.scale)
	}
}

func TestComparedImagesZoomTogether(t *testing.T) {
	media := &mediaReview{old: decodeMediaData(testPNG(t, 400, 300, color.RGBA{R: 255, A: 255})), new: decodeMediaData(testPNG(t, 800, 600, color.RGBA{B: 255, A: 255}))}
	tester := ui.NewTester(func() { mediaReviewView(media, "picture.png") }, 900, 500)
	t.Cleanup(tester.Close)
	tester.Frame()
	tester.PressButton(ui.Point{X: 200, Y: 250}, 0, 2)
	tester.Frame()
	count := 0
	for _, text := range tester.Texts() {
		if text == "Fit image" {
			count++
		}
	}
	if media.zoom.scale == 0 || count != 2 {
		t.Errorf("zoom = %+v, shown on %d sides", media.zoom, count)
	}
}
