package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"regexp"
	"strings"
	"sync"

	"github.com/egoist/mygo/ui/mdeditor"

	"github.com/FleetingEcho/lazygitGo/internal/forge"
)

// The pictures pasted into a draft are held here and named in its Markdown by
// a stand-in address. They are uploaded when the draft is posted, so a draft
// given up leaves nothing on the server.

const (
	draftImagePrefix = "lazygit-upload/"
	draftImageLimit  = 10 << 20
)

var draftImageAddress = regexp.MustCompile(draftImagePrefix + `[0-9a-f]{16}\.[a-z]+`)

type draftImageStore struct {
	mu   sync.Mutex
	data map[string][]byte
}

// add keeps a picture and returns its stand-in address, the same for the same
// picture.
func (d *draftImageStore) add(data []byte) (string, error) {
	if len(data) > draftImageLimit {
		return "", errors.New("the picture must be at most 10 MB")
	}
	var ext string
	switch kind := http.DetectContentType(data); {
	case kind == "image/png":
		ext = ".png"
	case kind == "image/jpeg":
		ext = ".jpg"
	case kind == "image/gif":
		ext = ".gif"
	case kind == "image/webp":
		ext = ".webp"
	case strings.Contains(string(data[:min(len(data), 512)]), "<svg"):
		ext = ".svg"
	default:
		return "", errors.New("only PNG, JPEG, GIF, WebP and SVG pictures can be uploaded")
	}
	sum := sha256.Sum256(data)
	address := draftImagePrefix + hex.EncodeToString(sum[:8]) + ext
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.data == nil {
		d.data = map[string][]byte{}
	}
	d.data[address] = data
	return address, nil
}

func (d *draftImageStore) get(address string) ([]byte, bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	data, ok := d.data[address]
	return data, ok
}

// picture keeps data and describes it as the editor inserts it.
func (d *draftImageStore) picture(data []byte) (mdeditor.Image, error) {
	decoded, err := decodeMarkdownPicture(data)
	if err != nil {
		return mdeditor.Image{}, errors.New("this is not a picture the editor can open")
	}
	address, err := d.add(data)
	if err != nil {
		return mdeditor.Image{}, err
	}
	w, h := decoded.width, decoded.height
	if w > 480 {
		h, w = h*480/w, 480
	}
	return mdeditor.Image{Name: "image", URL: address, Source: decoded.source, Width: w, Height: h}, nil
}

// file reads a chosen or dropped picture.
func (d *draftImageStore) file(path string) (mdeditor.Image, error) {
	file, err := os.Open(path)
	if err != nil {
		return mdeditor.Image{}, err
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, draftImageLimit+1))
	if err != nil {
		return mdeditor.Image{}, err
	}
	return d.picture(data)
}

// store takes what is pasted into or dropped on the editor.
func (d *draftImageStore) store(ctx context.Context, files []mdeditor.ImageFile, _ string) ([]mdeditor.Image, error) {
	var images []mdeditor.Image
	for _, file := range files {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		var image mdeditor.Image
		var err error
		if file.Data != nil {
			image, err = d.picture(file.Data)
		} else {
			image, err = d.file(file.Path)
		}
		if err != nil {
			return nil, err
		}
		images = append(images, image)
	}
	return images, nil
}

// hostingUploader is the session that can upload a draft's pictures.
type hostingUploader interface {
	HostingUploads(context.Context) bool
	HostingUpload(context.Context, string, []byte) (string, error)
	// HostingAttaches says the server takes a picture only onto what is
	// already posted, so the client adds it.
	HostingAttaches(context.Context) bool
}

// uploader is the open repository's, or nil where pictures cannot be uploaded.
func (a *app) uploader() hostingUploader {
	session, ok := a.session.(hostingUploader)
	if !ok || !session.HostingUploads(context.Background()) {
		return nil
	}
	return session
}

// postedBody uploads the pictures body names and puts their addresses in place
// of the stand-ins. It runs off the UI thread. Without all of them nothing is
// to be posted. The context returned is the one to post with: it holds the
// pictures where the client is to add them.
func (d *draftImageStore) postedBody(ctx context.Context, session hostingUploader, body string) (context.Context, string, error) {
	attached := map[string][]byte{}
	attaches := session != nil && session.HostingAttaches(ctx)
	uploaded := map[string]string{}
	for _, address := range draftImageAddress.FindAllString(body, -1) {
		if uploaded[address] != "" {
			continue
		}
		data, ok := d.get(address)
		if !ok {
			return ctx, "", errors.New("a pasted picture is no longer available; paste it again")
		}
		if session == nil {
			return ctx, "", errors.New("pictures cannot be uploaded from this repository")
		}
		if attaches {
			attached[address] = data
			uploaded[address] = address
			continue
		}
		stored, err := session.HostingUpload(ctx, strings.TrimPrefix(address, draftImagePrefix), data)
		if err != nil {
			return ctx, "", fmt.Errorf("the picture was not uploaded, so nothing was posted: %w", err)
		}
		uploaded[address] = stored
	}
	if len(attached) > 0 {
		ctx = forge.WithPictures(ctx, attached)
	}
	return ctx, draftImageAddress.ReplaceAllStringFunc(body, func(address string) string { return uploaded[address] }), nil
}
