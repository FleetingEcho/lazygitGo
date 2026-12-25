package app

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"image"
	"image/jpeg"
	"image/png"
	"io"
	"os"
	"runtime/debug"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// maxHomeBackgroundSize keeps a picked photograph bounded before its much
// larger decoded pixels reach the UI. Ten mebibytes allows ordinary photos
// while rejecting unbounded files without relying on a filename extension.
const maxHomeBackgroundSize int64 = 10 << 20

// A small compressed file can otherwise expand to an enormous pixel buffer.
// Forty million pixels bounds an RGBA decode to about 160 MiB while allowing
// photographs from current phone cameras.
const maxHomeBackgroundPixels int64 = 40_000_000

// chooseHomeBackgroundPath and decodeHomeBackground are seams for tests and
// for the one bitmap decoder shared by uploads and persisted-image loading.
var chooseHomeBackgroundPath = func(opts mygo.OpenDialogOptions) ([]string, error) {
	return mygo.Dialog.Open(opts)
}

// maxHomeBackgroundSide is the longest side the picture is kept at. It sits
// behind a window, so a photograph is shrunk to about a large screen's width: a
// 40-megapixel picture would otherwise hold 160 MB of pixels for the whole run.
const maxHomeBackgroundSide = 2560

var decodeHomeBackground = func(data []byte) (*ui.Bitmap, error) {
	return ui.DecodeBitmapScaled(data, maxHomeBackgroundSide)
}

// sharedHomeBackground is the one decoded picture every tab draws. Each tab
// used to decode its own copy, so the memory grew with the number of tabs.
var sharedHomeBackground struct {
	sync.Mutex
	digest [sha256.Size]byte
	bitmap *ui.Bitmap
	// packed is a small copy that bitmap's pixels are made of again, until the
	// bitmap has taken it.
	packed []byte
}

// readHomePicture is the shared picture with the file it came from, for the UI
// thread, which cannot wait for the lock while another tab decodes.
type readHomePicture struct {
	path   string
	bitmap *ui.Bitmap
	// released is set once the app's memory no longer has its pixels.
	released atomic.Bool
}

var lastHomePicture atomic.Pointer[readHomePicture]

// forgetHomePicture lets go of the shared picture and its memory.
func forgetHomePicture() {
	lastHomePicture.Store(nil)
	sharedHomeBackground.Lock()
	held := sharedHomeBackground.bitmap != nil
	sharedHomeBackground.bitmap, sharedHomeBackground.packed = nil, nil
	sharedHomeBackground.Unlock()
	if held {
		releaseMemory()
	}
}

// packPicture encodes img for its pixels to be made again: about a tenth of
// their size, or nil if that fails.
func packPicture(img image.Image) []byte {
	if img == nil {
		return nil
	}
	var data bytes.Buffer
	var err error
	if opaque, ok := img.(interface{ Opaque() bool }); ok && opaque.Opaque() {
		err = jpeg.Encode(&data, img, &jpeg.Options{Quality: 92})
	} else {
		err = (&png.Encoder{CompressionLevel: png.BestSpeed}).Encode(&data, img)
	}
	if err != nil {
		return nil
	}
	return data.Bytes()
}

// homePictureUploads is how long a new picture has to get to the graphics card,
// before its pixels in the app's own memory go.
var homePictureUploads = 2 * time.Second

// releaseHomePixels lets the pixels of the picture go from the app's memory: the
// graphics card has them, and they are made again of the small copy if it ever
// needs them another time. It runs on the UI thread.
func releaseHomePixels(bitmap *ui.Bitmap) {
	sharedHomeBackground.Lock()
	packed := sharedHomeBackground.packed
	if sharedHomeBackground.bitmap != bitmap {
		packed = nil
	}
	if packed != nil {
		sharedHomeBackground.packed = nil
	}
	sharedHomeBackground.Unlock()
	if packed == nil {
		return
	}
	bitmap.ReleasePixelsWith(func() (image.Image, error) {
		img, _, err := image.Decode(bytes.NewReader(packed))
		return img, err
	})
	if last := lastHomePicture.Load(); last != nil && last.bitmap == bitmap {
		last.released.Store(true)
	}
	releaseMemory()
}

// releaseHomePixelsSoon is releaseHomePixels once bitmap has shown.
func (a *app) releaseHomePixelsSoon(bitmap *ui.Bitmap) {
	if last := lastHomePicture.Load(); last == nil || last.bitmap != bitmap || last.released.Load() {
		return
	}
	safeAfterFunc(homePictureUploads, func() {
		defer a.recoverBackground()
		a.updateChanged(func() bool {
			releaseHomePixels(bitmap)
			return false
		})
	})
}

// readHomeBackground validates the file's bytes, not just its extension. The
// extra byte beyond the limit distinguishes an exactly-10-MiB image from an
// oversized one even if the file changes while it is being read.
func readHomeBackground(path string) (*ui.Bitmap, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, maxHomeBackgroundSize+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > maxHomeBackgroundSize {
		return nil, errors.New("Choose an image no larger than 10 MiB")
	}
	// Read the dimensions before the decoder allocates its pixels. Dividing
	// rather than multiplying also keeps hostile, extreme dimensions from
	// overflowing the limit check itself.
	config, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || config.Width <= 0 || config.Height <= 0 {
		return nil, errors.New("Choose a valid PNG, JPEG, GIF, WebP, or BMP image")
	}
	if int64(config.Width) > maxHomeBackgroundPixels/int64(config.Height) {
		return nil, errors.New("Choose an image with at most 40 million pixels")
	}
	// The picture is decoded once for every tab: a second reader of the same
	// bytes waits here, then takes the first one's bitmap.
	digest := sha256.Sum256(data)
	sharedHomeBackground.Lock()
	defer sharedHomeBackground.Unlock()
	if sharedHomeBackground.bitmap != nil && sharedHomeBackground.digest == digest {
		lastHomePicture.Store(&readHomePicture{path: path, bitmap: sharedHomeBackground.bitmap})
		return sharedHomeBackground.bitmap, nil
	}
	bitmap, err := decodeHomeBackground(data)
	var packed []byte
	if err == nil {
		packed = packPicture(bitmap.Image())
	}
	// Decoding a large photograph needs several times the picture's own size
	// for a moment; give that memory back now rather than keeping it as idle heap.
	data = nil
	debug.FreeOSMemory()
	if err != nil {
		return nil, errors.New("Choose a valid PNG, JPEG, GIF, WebP, or BMP image")
	}
	sharedHomeBackground.digest, sharedHomeBackground.bitmap, sharedHomeBackground.packed = digest, bitmap, packed
	lastHomePicture.Store(&readHomePicture{path: path, bitmap: bitmap})
	return bitmap, nil
}

// homeBackgroundErrorDescription translates only the fixed validation errors
// created by readHomeBackground. Dialog, filesystem, and decoder errors remain
// verbatim after redaction instead of becoming runtime translation keys.
func homeBackgroundErrorDescription(err error) string {
	message := safeError(err)
	switch message {
	case "Choose an image no larger than 10 MiB",
		"Choose a valid PNG, JPEG, GIF, WebP, or BMP image",
		"Choose an image with at most 40 million pixels":
		return tr(message)
	default:
		return message
	}
}

// browseHomeBackground asks for one image and decodes it away from the UI
// thread. A failed pick leaves both the old setting and its cached bitmap in
// place, and cancellation is deliberately quiet.
func (a *app) browseHomeBackground() {
	a.settingsUI.homeBackgroundSelectionSeq++
	selection := a.settingsUI.homeBackgroundSelectionSeq
	opts := mygo.OpenDialogOptions{
		Parent:      a.window,
		Title:       tr("Choose a Home background"),
		ButtonLabel: tr("Choose image"),
		Message:     tr("PNG, JPEG, GIF, WebP, or BMP, up to 10 MiB"),
		Filters: []mygo.FileFilter{{
			Name:       tr("Image files"),
			Extensions: []string{"png", "jpg", "jpeg", "gif", "webp", "bmp"},
		}},
	}
	go func() {
		defer a.recoverBackground()
		paths, err := chooseHomeBackgroundPath(opts)
		if err != nil {
			a.update(func() {
				if selection == a.settingsUI.homeBackgroundSelectionSeq {
					a.notify("error", "Could not set Home background", safeError(err))
				}
			})
			return
		}
		if len(paths) == 0 || paths[0] == "" {
			return
		}
		path := paths[0]
		bitmap, err := readHomeBackground(path)
		a.update(func() {
			if selection != a.settingsUI.homeBackgroundSelectionSeq {
				return
			}
			if err != nil {
				a.notify("error", "Could not set Home background", homeBackgroundErrorDescription(err))
				return
			}
			// Invalidate a persisted-image read that may still be in flight,
			// then install this decoded result for both Home and the preview.
			a.settingsUI.homeBackgroundGeneration++
			a.settingsUI.homeBackgroundPending = ""
			a.settingsUI.homeBackgroundFailed = ""
			a.settingsUI.homeBackgroundPath = path
			a.settingsUI.homeBackground = bitmap
			a.releaseHomePixelsSoon(bitmap)
			a.settings.HomeBackgroundPath = path
			a.saveSettings()
			a.notify("success", "Home background updated", path)
		})
	}()
}

// invalidateHomeBackgroundWork rejects every unfinished picker and decoder
// callback. Clearing the pending and failed markers lets a still-visible Home
// start a fresh load after a repository closes; an overdue callback cannot
// change that newer work because both generations have moved on.
func (a *app) invalidateHomeBackgroundWork() {
	a.settingsUI.invalidateHomeBackground()
}

// removeHomeBackground also invalidates unfinished selection and load work,
// so a slow result cannot bring back an image the user just removed.
func (a *app) removeHomeBackground() {
	a.settingsUI.clearHomeBackground()
	a.settings.HomeBackgroundPath = ""
	a.saveSettings()
}

// syncHomeBackground lazily loads a path restored by either app or shell
// preferences. Only the settings path and decoded-path pair may be drawn;
// after a path change an old bitmap never waits on screen for its replacement.
func (a *app) syncHomeBackground() {
	path := a.settings.HomeBackgroundPath
	if path == "" {
		if a.settingsUI.homeBackground != nil || a.settingsUI.homeBackgroundPath != "" ||
			a.settingsUI.homeBackgroundPending != "" || a.settingsUI.homeBackgroundFailed != "" {
			a.settingsUI.homeBackgroundGeneration++
			a.settingsUI.homeBackground = nil
			a.settingsUI.homeBackgroundPath = ""
			a.settingsUI.homeBackgroundPending = ""
			a.settingsUI.homeBackgroundFailed = ""
		}
		if lastHomePicture.Load() != nil {
			forgetHomePicture()
		}
		return
	}
	// A picture that is turned off is not held. Settings still reads it, for
	// its preview.
	if a.settings.HomeBackgroundDisabled && !a.settingsUI.open {
		a.releaseHomeBackground()
		return
	}
	if a.settingsUI.homeBackgroundPath == path && a.settingsUI.homeBackground != nil {
		return
	}
	if shared := a.homePicture(); shared != nil {
		// Another tab has read it.
		a.settingsUI.homeBackgroundGeneration++
		a.settingsUI.homeBackground, a.settingsUI.homeBackgroundPath = shared, path
		a.settingsUI.homeBackgroundPending, a.settingsUI.homeBackgroundFailed = "", ""
		// The one who read it may be gone.
		a.releaseHomePixelsSoon(shared)
		return
	}
	a.settingsUI.homeBackground = nil
	a.settingsUI.homeBackgroundPath = ""
	if a.settingsUI.homeBackgroundPending == path || a.settingsUI.homeBackgroundFailed == path {
		return
	}
	a.settingsUI.homeBackgroundGeneration++
	generation := a.settingsUI.homeBackgroundGeneration
	a.settingsUI.homeBackgroundPending = path
	a.settingsUI.homeBackgroundFailed = ""
	go func() {
		defer a.recoverBackground()
		bitmap, err := readHomeBackground(path)
		a.update(func() {
			if generation != a.settingsUI.homeBackgroundGeneration || a.settings.HomeBackgroundPath != path {
				return
			}
			a.settingsUI.homeBackgroundPending = ""
			if err != nil {
				a.settingsUI.homeBackgroundFailed = path
				a.notify("error", "Could not load Home background", homeBackgroundErrorDescription(err))
				return
			}
			a.settingsUI.homeBackgroundPath = path
			a.settingsUI.homeBackground = bitmap
			a.releaseHomePixelsSoon(bitmap)
		})
	}()
}

// leaveHomePicture has a tab that goes out of sight hold no picture of its own:
// it takes the shared one as it comes back, and would keep an old one until then.
func (a *app) leaveHomePicture() {
	a.settingsUI.homeBackgroundGeneration++
	a.settingsUI.homeBackground = nil
	a.settingsUI.homeBackgroundPath, a.settingsUI.homeBackgroundPending = "", ""
}

// releaseHomeBackground drops the decoded picture, and any read of it under
// way, keeping the setting.
func (a *app) releaseHomeBackground() {
	if a.settingsUI.homeBackground == nil && a.settingsUI.homeBackgroundPending == "" && lastHomePicture.Load() == nil {
		return
	}
	a.settingsUI.homeBackgroundGeneration++
	a.settingsUI.homeBackground = nil
	a.settingsUI.homeBackgroundPath = ""
	a.settingsUI.homeBackgroundPending = ""
	forgetHomePicture()
}

// homePicture is the image the settings name, once this tab or another has read
// it, and nil before: a new tab shows it at once.
func (a *app) homePicture() *ui.Bitmap {
	path := a.settings.HomeBackgroundPath
	if path == "" {
		return nil
	}
	if a.settingsUI.homeBackground != nil && a.settingsUI.homeBackgroundPath == path {
		return a.settingsUI.homeBackground
	}
	if last := lastHomePicture.Load(); last != nil && last.path == path {
		return last.bitmap
	}
	return nil
}

// homePictureShows reports whether there is a Home image on screen.
func (a *app) homePictureShows() bool {
	return !a.settings.HomeBackgroundDisabled && a.homePicture() != nil
}

// homePanelSolid is how solid the launcher's panels are. Over a Home image or a
// background effect the panel-opacity setting thins them, so that they show
// through; otherwise the theme's solid colors are kept.
func (a *app) homePanelSolid(t *ui.Theme) float32 {
	if !a.homePictureShows() && !backdropShows(t.Dark) {
		return 1
	}
	return float32(normalizeHomePanelOpacity(a.settings.HomePanelOpacity))
}

// homePanel is a launcher panel's fill.
func (a *app) homePanel(t *ui.Theme, fill s.Color) s.Color {
	return fill.Alpha(a.homePanelSolid(t))
}

// homeRowMark is the least solid a row's fill gets while the pointer is on it
// or it is the chosen one, so that it stands out where the panels are clear.
const homeRowMark = 0.4

// homeMarkedRow is homePanel for such a row.
func (a *app) homeMarkedRow(t *ui.Theme, fill s.Color) s.Color {
	return fill.Alpha(max(a.homePanelSolid(t), homeRowMark))
}

// homeBackgroundView is the picture behind Home and the loading page,
// with the background effect over it.
func (a *app) homeBackgroundView() {
	type picture struct {
		image   *ui.Bitmap
		opacity float64
	}
	// The sky changes the light on the picture, so it draws both.
	inSky := func() bool { return a.settings.BackdropEffect == skyEffect && a.homePictureShows() }
	// One box holds both, as they are painted in the order they are written.
	ui.Box().Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Right(0), s.Bottom(0), s.ZIndex(-1)).PassThrough(true).Children(func() {
		ui.DynamicOn(func() picture {
			trackUI()
			if !a.homePictureShows() || inSky() {
				return picture{}
			}
			return picture{a.homePicture(), float64(normalizeHomeBackgroundOpacity(a.settings.HomeBackgroundOpacity))}
		}, func(p picture) {
			if p.image == nil {
				return
			}
			ui.Image(p.image).Fit(ui.Cover).
				Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Right(0), s.Bottom(0), s.Opacity(float32(p.opacity))).
				PassThrough(true).Role(ui.RoleImage).Label(tr("Home background"))
		})
		withBackdrop(ui.Box().Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Right(0), s.Bottom(0)).PassThrough(true), func(p *ui.Painter, r ui.Rect) {
			if inSky() {
				skyPictured = true
				defer func() { skyPictured = false }()
				drawPicture(p, r, r, &windowPicture{image: a.homePicture()}, float32(normalizeHomeBackgroundOpacity(a.settings.HomeBackgroundOpacity)))
			}
			a.drawSpaceBackdrop(p, r)
		})
	})
}
