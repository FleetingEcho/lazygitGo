package app

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"html"
	"image"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

// The pictures in descriptions and comments. A hosting page pastes them as HTML
// <img> tags, which the Markdown view shows as text, and a private project's
// are readable only with its access.

const (
	commentImageLimit   = 10 << 20
	commentImagePixels  = 40_000_000
	commentImageTimeout = 30 * time.Second
)

var (
	imgTag     = regexp.MustCompile(`(?is)<img\b[^>]*>`)
	imgSrc     = regexp.MustCompile(`(?is)\ssrc\s*=\s*(?:"([^"]*)"|'([^']*)')`)
	imgAlt     = regexp.MustCompile(`(?is)\salt\s*=\s*(?:"([^"]*)"|'([^']*)')`)
	imgWrapper = regexp.MustCompile(`(?i)</?(?:p|div|a|picture|source)\b[^>]*>`)
	codeSpans  = regexp.MustCompile("(?ms)^[ \t]*```.*?(?:^[ \t]*```[ \t]*$|\\z)|^[ \t]*~~~.*?(?:^[ \t]*~~~[ \t]*$|\\z)|`[^`\n]*`")
)

// htmlImagesToMarkdown turns <img> tags into Markdown images, outside code.
func htmlImagesToMarkdown(text string) string {
	if !strings.Contains(text, "<") {
		return text
	}
	convert := func(part string) string {
		lines := strings.Split(part, "\n")
		for i, line := range lines {
			if !imgTag.MatchString(line) {
				continue
			}
			// A wrapping paragraph or link would keep the line an HTML block.
			line = strings.TrimSpace(imgWrapper.ReplaceAllString(line, ""))
			lines[i] = imgTag.ReplaceAllStringFunc(line, func(tag string) string {
				src := imgSrc.FindStringSubmatch(tag)
				if src == nil {
					return tag
				}
				address := html.UnescapeString(src[1] + src[2])
				if address == "" || strings.ContainsAny(address, "<> \n") {
					return tag
				}
				alt := "image"
				if found := imgAlt.FindStringSubmatch(tag); found != nil && found[1]+found[2] != "" {
					alt = strings.NewReplacer("[", "(", "]", ")").Replace(html.UnescapeString(found[1] + found[2]))
				}
				return "![" + alt + "](<" + address + ">)"
			})
		}
		return strings.Join(lines, "\n")
	}
	var out strings.Builder
	at := 0
	for _, code := range codeSpans.FindAllStringIndex(text, -1) {
		out.WriteString(convert(text[at:code[0]]))
		out.WriteString(text[code[0]:code[1]])
		at = code[1]
	}
	out.WriteString(convert(text[at:]))
	return out.String()
}

// hostingAttachments is the session that can read a server's attached files.
type hostingAttachments interface {
	HostingAttachment(context.Context, string) ([]byte, error)
}

// commentImages loads the pictures of one conversation. It holds no app state:
// the Markdown view calls it from its own goroutines.
type commentImages struct {
	ctx     context.Context
	session hostingAttachments
	// page is the address of the issue or request, which places relative ones.
	page string
	// signed gives an address that needs no login in place of one that does.
	signed map[string]string
	client *http.Client
}

var commentImageClient = &http.Client{CheckRedirect: func(req *http.Request, via []*http.Request) error {
	if len(via) > 5 || req.URL.Scheme != "https" && req.URL.Host != via[0].URL.Host {
		return errors.New("redirect refused")
	}
	return nil
}}

func (c commentImages) load(address string) (ui.ImageSource, error) {
	ctx, cancel := context.WithTimeout(c.ctx, commentImageTimeout)
	defer cancel()
	data, err := c.read(ctx, address)
	if err != nil {
		return nil, err
	}
	config, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err == nil && int64(config.Width)*int64(config.Height) > commentImagePixels {
		return nil, errors.New("the image is too large")
	}
	return ui.DecodeBitmap(data)
}

func (c commentImages) read(ctx context.Context, address string) ([]byte, error) {
	if signed := c.signed[address]; signed != "" {
		return c.fetch(ctx, signed)
	}
	page, err := url.Parse(c.page)
	if err != nil {
		return nil, err
	}
	ref, err := url.Parse(address)
	if err != nil {
		return nil, err
	}
	// A file uploaded to this server is asked for with the server's access.
	// Forgejo writes its own idea of its host name, so Gitea's path decides.
	own := ref.Host == "" || strings.EqualFold(ref.Host, page.Host) || strings.HasPrefix(ref.Path, "/attachments/")
	if own && c.session != nil {
		if data, err := c.session.HostingAttachment(ctx, ref.EscapedPath()); err == nil {
			return data, nil
		}
	}
	// GitLab gives an upload relative to the project.
	if ref.Host == "" && strings.HasPrefix(ref.Path, "/uploads/") {
		if project, _, ok := strings.Cut(c.page, "/-/"); ok {
			return c.fetch(ctx, project+address)
		}
	}
	full := page.ResolveReference(ref)
	// Plain http only where the server itself is reached by it.
	if full.Scheme != "https" && !(full.Scheme == "http" && strings.EqualFold(full.Host, page.Host)) {
		return nil, errors.New("the image address is not secure")
	}
	return c.fetch(ctx, full.String())
}

// fetch reads a public address, sending no credentials.
func (c commentImages) fetch(ctx context.Context, address string) ([]byte, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	request.Header.Set("User-Agent", "lazygitGo")
	client := c.client
	if client == nil {
		client = commentImageClient
	}
	response, err := client.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d", response.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, commentImageLimit+1))
	if err != nil {
		return nil, err
	}
	if len(data) > commentImageLimit {
		return nil, errors.New("the image is too large")
	}
	return data, nil
}

func (a *app) commentImages(ctx context.Context, page string, signed map[string]string) commentImages {
	session, _ := a.session.(hostingAttachments)
	return commentImages{ctx: ctx, session: session, page: page, signed: signed}
}
