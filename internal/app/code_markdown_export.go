package app

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui/mdeditor"
	"github.com/egoist/mygo/ui/richtext"
)

// maxMarkdownExportImages bounds the pictures put into one exported page.
const maxMarkdownExportImages = 64 << 20

// markdownPrintTime bounds how long the system's web view may take to print.
const markdownPrintTime = 2 * time.Minute

// printMarkdownPage makes a PDF of a page of HTML. Tests replace it, as they
// have no web view.
var printMarkdownPage = mygo.HTMLToPDF

// markdownWebImagesTime is how long pictures of the web are downloaded for.
const markdownWebImagesTime = time.Minute

// fetchWebImage downloads a picture of the web. Tests replace it.
var fetchWebImage = func(address string) ([]byte, error) { return fetchMarkdownImage("", address) }

// markdownExport is a kind of file a document is exported as.
type markdownExport struct {
	title, done string // in English
	filter      string
	extensions  []string
	pdf         bool
}

var (
	markdownAsHTML = markdownExport{title: "Export as HTML", done: "Exported as HTML", filter: "HTML", extensions: []string{"html", "htm"}}
	markdownAsPDF  = markdownExport{title: "Export as PDF", done: "Exported as PDF", filter: "PDF", extensions: []string{"pdf"}, pdf: true}
)

// exportCodeMarkdown has the user save the document as a page of HTML or a PDF
// with its pictures in it, unsaved edits included.
func (a *app) exportCodeMarkdown(document *codeDocument, state *codeMarkdownEditor, format markdownExport) {
	if state.buffer.Version() != state.version {
		if err := state.read(); err != nil {
			a.notify("error", "Could not export the document", safeError(err))
			return
		}
	}
	text := state.doc.Rich().Text()
	name := filepath.Base(codePathLabel(document.path))
	name = strings.TrimSuffix(name, filepath.Ext(name))
	base, root := state.base, a.snapshot.Root
	options := mdeditor.ExportOptions{Name: name, Messages: markdownEditorMessages(), Print: format.pdf}
	dialog := mygo.SaveDialogOptions{
		Parent:      a.window,
		Title:       tr(format.title),
		DefaultPath: name + "." + format.extensions[0],
		ButtonLabel: tr("Save"),
		Filters:     []mygo.FileFilter{{Name: format.filter, Extensions: format.extensions}},
	}
	go func() {
		defer a.recoverBackground()
		target, err := chooseSavePath(dialog)
		if err == nil && target == "" {
			return
		}
		if err == nil {
			var closeImages func()
			options.Image, closeImages = markdownExportImages(base, root)
			if format.pdf {
				// The printed page loads nothing itself.
				options.WebImage = markdownWebImages(text, options)
			}
			data := []byte(mdeditor.ExportHTML(text, options))
			closeImages()
			if format.pdf {
				ctx, cancel := context.WithTimeout(context.Background(), markdownPrintTime)
				data, err = printMarkdownPage(ctx, string(data), markdownPaper(mygo.App.Region().Locale))
				cancel()
			}
			if err == nil {
				err = mygo.WriteFileSafely(target, func(w io.Writer) error {
					_, err := w.Write(data)
					return err
				})
			}
		}
		a.update(func() {
			if err != nil {
				a.notify("error", "Could not export the document", safeError(err))
				return
			}
			a.notifySaved(format.done, target)
		})
	}()
}

// markdownWebImages downloads the pictures text has on the web, for its printed
// page. Those that fail, or come after the time or the room for them is over,
// show as their names there.
func markdownWebImages(text richtext.Text, options mdeditor.ExportOptions) func(address string) ([]byte, bool) {
	var addresses []string
	options.Image = nil
	options.WebImage = func(address string) ([]byte, bool) {
		if !slices.Contains(addresses, address) {
			addresses = append(addresses, address)
		}
		return nil, false
	}
	mdeditor.ExportHTML(text, options)
	var (
		mu     sync.Mutex
		group  sync.WaitGroup
		images = map[string][]byte{}
		left   = maxMarkdownExportImages
		until  = time.Now().Add(markdownWebImagesTime)
		next   = make(chan string)
	)
	for range min(len(addresses), 8) {
		group.Go(func() {
			for address := range next {
				if time.Now().After(until) {
					continue
				}
				data, err := fetchWebImage(address)
				mu.Lock()
				if err == nil && len(data) <= left {
					left -= len(data)
					images[address] = data
				}
				mu.Unlock()
			}
		})
	}
	for _, address := range addresses {
		next <- address
	}
	close(next)
	group.Wait()
	return func(address string) ([]byte, bool) {
		data, ok := images[address]
		return data, ok
	}
}

// markdownPaper is how a document prints for the region of locale: on Letter in
// most of the Americas, and on A4 elsewhere.
func markdownPaper(locale string) mygo.PDFOptions {
	size := mygo.PageA4
	locale, _, _ = strings.Cut(strings.ReplaceAll(locale, "_", "-"), "-u-")
	for _, part := range strings.Split(locale, "-")[1:] {
		if slices.Contains([]string{"BZ", "CA", "CL", "CO", "CR", "GT", "MX", "NI", "PA", "PH", "PR", "SV", "US", "VE"}, strings.ToUpper(part)) {
			size = mygo.PageLetter
		}
	}
	return mygo.PDFOptions{PageSize: size, Background: true, Margins: &mygo.Margins{Top: 0.75, Right: 0.75, Bottom: 0.75, Left: 0.75}}
}

// markdownExportImages reads the pictures of a document in the folder base for
// its exported page: files of the repository at root, or for a document
// outside it, of its folder. A document cannot have a file from elsewhere on
// the machine put into a page that is sent to others.
func markdownExportImages(base, root string) (read func(name string) ([]byte, bool), done func()) {
	if base == "" {
		return nil, func() {}
	}
	bound := base
	if root != "" && markdownWithin(root, base) == nil {
		bound = root
	}
	// Links followed, as markdownWithin does, so that one is under the other.
	bound, err := filepath.EvalSymlinks(bound)
	if err != nil {
		return nil, func() {}
	}
	if base, err = filepath.EvalSymlinks(base); err != nil {
		return nil, func() {}
	}
	folder, err := filepath.Rel(bound, base)
	if err != nil {
		return nil, func() {}
	}
	files, err := os.OpenRoot(bound)
	if err != nil {
		return nil, func() {}
	}
	left := int64(maxMarkdownExportImages)
	return func(name string) ([]byte, bool) {
		// A link out of the repository is to another of its branches, as the
		// editor and GitHub have it.
		if up := filepath.Join(folder, filepath.FromSlash(name)); !filepath.IsLocal(up) {
			data, ok := markdownBranchImage(base, name)
			if !ok || int64(len(data)) > left {
				return nil, false
			}
			left -= int64(len(data))
			return data, true
		}
		name = filepath.Join(folder, filepath.FromSlash(name))
		// Not opened first: opening a pipe would wait for its writer.
		if info, err := files.Stat(name); err != nil || !info.Mode().IsRegular() {
			return nil, false
		}
		file, err := files.Open(name)
		if err != nil {
			return nil, false
		}
		defer file.Close()
		limit := min(left, maxMarkdownImage)
		data, err := io.ReadAll(io.LimitReader(file, limit+1))
		if err != nil || int64(len(data)) > limit {
			return nil, false
		}
		left -= int64(len(data))
		return data, true
	}, func() { files.Close() }
}
