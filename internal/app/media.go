package app

import (
	"bytes"
	"context"
	"crypto/sha256"
	"image"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

const maxMediaReviewPixels int64 = 40_000_000

// A before/after view does not need forty million retained pixels per side.
// This bounds an RGBA preview to 25 MiB before renderer mipmaps while keeping
// enough detail for a large screen. Decoding the source is still bounded above
// by maxMediaReviewPixels.
const maxMediaPreviewSide = 2560

type mediaPreview struct {
	present     bool
	unavailable string
	problem     string
	bitmap      *ui.Bitmap
	width       int
	height      int
	// digest lets quiet reloads compare pictures without retaining their
	// encoded bytes for the life of the preview.
	digest [sha256.Size]byte
}

type mediaReview struct {
	old mediaPreview
	new mediaPreview
}

func sameMediaReview(a, b *mediaReview) bool {
	if a == nil || b == nil {
		return a == b
	}
	return sameMediaPreview(a.old, b.old) && sameMediaPreview(a.new, b.new)
}

func sameMediaPreview(a, b mediaPreview) bool {
	return a.present == b.present && a.unavailable == b.unavailable && a.problem == b.problem &&
		a.width == b.width && a.height == b.height && a.digest == b.digest
}

func isMediaPath(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".png", ".jpg", ".jpeg", ".gif", ".webp", ".bmp":
		return true
	default:
		return false
	}
}

// loadMediaReview is called from the same worker as its textual diff, so the
// caller's existing hash/token checks reject both stale text and stale images.
func loadMediaReview(ctx context.Context, session repository.Session, request repository.MediaRequest) (*mediaReview, error) {
	pair, err := requireChangesSession(session).Media(ctx, request)
	if err != nil {
		return nil, err
	}
	return &mediaReview{old: decodeMediaPreview(pair.Old), new: decodeMediaPreview(pair.New)}, nil
}

func decodeMediaPreview(blob repository.MediaBlob) mediaPreview {
	preview := mediaPreview{present: blob.Present, unavailable: blob.Unavailable}
	if !blob.Present || blob.Unavailable != "" {
		return preview
	}
	return decodeMediaData(blob.Data)
}

// decodeMediaData validates and decodes image bytes already read by an editor.
func decodeMediaData(data []byte) mediaPreview {
	preview := mediaPreview{present: true, digest: sha256.Sum256(data)}
	config, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || config.Width <= 0 || config.Height <= 0 {
		preview.problem = "This side is not a supported image"
		return preview
	}
	if int64(config.Width) > maxMediaReviewPixels/int64(config.Height) {
		preview.problem = "Image has more than 40 million pixels"
		return preview
	}
	preview.bitmap, err = ui.DecodeBitmapScaled(data, maxMediaPreviewSide)
	if err != nil {
		preview.problem = "This side is not a supported image"
		return preview
	}
	preview.width, preview.height = config.Width, config.Height
	return preview
}

// mediaReviewView draws corresponding old/new versions at the same size. A
// missing side is meaningful review state, not an error or an empty bitmap.
func mediaReviewView(media *mediaReview, path string) {
	// uiport: stub. Original: git show a64f6cf:internal/app/media.go
}

func mediaSideView(theme *ui.Theme, label, path string, preview mediaPreview) {
	// uiport: stub. Original: git show a64f6cf:internal/app/media.go
}

func mediaMessage(theme *ui.Theme, title, detail string) {
	// uiport: stub. Original: git show a64f6cf:internal/app/media.go
}

// binaryFileView shows a decodable image without offering an editor that
// could corrupt its bytes. Other binary formats keep the compact explanation.
func binaryFileView(path string, preview *mediaPreview, controls func()) {
	// uiport: stub. Original: git show a64f6cf:internal/app/media.go
}

// noTextualDiffOrMedia keeps the established fallback for unsupported binary
// files while allowing every image pane and fullscreen view to share previews.
func noTextualDiffOrMedia(media *mediaReview, path string) {
	// uiport: stub. Original: git show a64f6cf:internal/app/media.go
}
