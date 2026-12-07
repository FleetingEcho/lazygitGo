package app

import (
	_ "embed"
	"sync"

	"github.com/egoist/mygo/ui"
)

// appLogoPNG is the full-color application icon, shown where the app names
// itself. The single-color appIcon stays for places that take the theme's color.
//
//go:embed assets/app-logo.png
var appLogoPNG []byte

var (
	appLogoOnce   sync.Once
	appLogoBitmap *ui.Bitmap
)

// appLogo draws the application icon at size DIPs, or the single-color mark if
// the image cannot be decoded.
func appLogo(size float32) {
	// uiport: stub. Original: git show a64f6cf:internal/app/app_logo.go
}
