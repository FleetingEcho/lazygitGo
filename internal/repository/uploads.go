package repository

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"mime"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// uploadLimit is the largest picture either service takes by default.
const uploadLimit = 10 << 20

// ErrNoUpload says pictures cannot be uploaded from this workspace.
var ErrNoUpload = errors.New("pictures can be uploaded to GitHub, GitLab, Gitea and Forgejo only, to the first two from a local or container workspace")

// HostingUploads says a comment's pictures can be uploaded from here, by
// HostingUpload or HostingAttach. The CLI reads the picture from a file, so it
// has to run on this machine; the app speaks to Gitea itself.
func (s *gitSession) HostingUploads(ctx context.Context) bool {
	if s.HostingAttaches(ctx) {
		return s.giteaTarget().token != ""
	}
	if s.sshClient != nil && !s.containerWorkspace() {
		return false
	}
	tool, err := s.PullRequestTool(ctx)
	return err == nil && (tool == "gh" || tool == "glab")
}

// HostingUpload stores a picture on the repository's server, as pasting one in
// the web page does, and returns the address Markdown names it by.
func (s *gitSession) HostingUpload(ctx context.Context, name string, data []byte) (string, error) {
	if !s.HostingUploads(ctx) || s.HostingAttaches(ctx) {
		return "", ErrNoUpload
	}
	if len(data) == 0 || len(data) > uploadLimit {
		return "", errors.New("the picture must be at most 10 MB")
	}
	tool, err := s.PullRequestTool(ctx)
	if err != nil {
		return "", err
	}
	contentType := uploadContentType(name)
	if contentType == "" {
		return "", errors.New("only PNG, JPEG, GIF, WebP and SVG pictures can be uploaded")
	}
	dir, err := os.MkdirTemp("", "lazygitgo-upload-*")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(dir)
	file := filepath.Join(dir, filepath.Base(name))
	if err := os.WriteFile(file, data, 0o600); err != nil {
		return "", err
	}
	if tool == "glab" {
		output, err := s.runHosting(ctx, tool, []string{"api", "--method", "POST", "projects/:fullpath/uploads", "--form", "file=@" + file})
		if err != nil {
			return "", err
		}
		return uploadedAddress(output)
	}
	output, err := s.runHosting(ctx, tool, []string{"api", "repos/{owner}/{repo}"})
	if err != nil {
		return "", err
	}
	var repository struct {
		ID      int64  `json:"id"`
		HTMLURL string `json:"html_url"`
	}
	if err := json.Unmarshal([]byte(output), &repository); err != nil || repository.ID <= 0 {
		return "", errors.New("could not tell which repository to upload to")
	}
	endpoint, err := githubUploadEndpoint(repository.HTMLURL)
	if err != nil {
		return "", err
	}
	query := url.Values{"name": {filepath.Base(name)}, "content_type": {contentType}, "repository_id": {strconv.FormatInt(repository.ID, 10)}}
	output, err = s.runHosting(ctx, tool, []string{"api", "--method", "POST", endpoint + "?" + query.Encode(),
		"--input", file, "-H", "Content-Type: application/octet-stream", "-H", "Accept: application/vnd.github+json"})
	if err != nil {
		// The endpoint answers 404 rather than 403 to access that cannot write.
		if strings.Contains(err.Error(), "404") {
			return "", fmt.Errorf("uploading a picture needs write access to the repository: %w", err)
		}
		return "", err
	}
	return uploadedAddress(output)
}

// githubUploadEndpoint is the upload address of the service a repository's page
// is on: github.com or a ghe.com tenant. Enterprise Server has none.
func githubUploadEndpoint(page string) (string, error) {
	parsed, err := url.Parse(page)
	if err != nil {
		return "", err
	}
	host := strings.ToLower(parsed.Hostname())
	if host != "github.com" && !strings.HasSuffix(host, ".ghe.com") {
		return "", errors.New("GitHub Enterprise Server does not take uploads from apps; add the picture on its web page")
	}
	return "https://uploads." + host + "/user-attachments/assets", nil
}

func uploadedAddress(output string) (string, error) {
	var answer struct {
		URL string `json:"url"`
	}
	if err := json.Unmarshal([]byte(output), &answer); err != nil || answer.URL == "" {
		return "", errors.New("the server did not say where it put the picture")
	}
	return answer.URL, nil
}

func uploadContentType(name string) string {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".png":
		return "image/png"
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".gif":
		return "image/gif"
	case ".webp":
		return "image/webp"
	case ".svg":
		return "image/svg+xml"
	}
	return ""
}

// HostingAttaches says pictures go through HostingAttach, onto what was posted.
func (s *gitSession) HostingAttaches(ctx context.Context) bool {
	tool, err := s.PullRequestTool(ctx)
	return err == nil && tool == GiteaTool
}

// HostingAttach adds a picture to the issue or comment of a Gitea or Forgejo
// server that endpoint is the assets of, and returns the attachment's id.
func (s *gitSession) HostingAttach(ctx context.Context, endpoint, name string, data []byte) (string, error) {
	if len(data) == 0 || len(data) > uploadLimit {
		return "", errors.New("the picture must be at most 10 MB")
	}
	contentType := uploadContentType(name)
	if contentType == "" {
		return "", errors.New("only PNG, JPEG, GIF, WebP and SVG pictures can be uploaded")
	}
	var form bytes.Buffer
	writer := multipart.NewWriter(&form)
	part, err := writer.CreatePart(textproto.MIMEHeader{
		"Content-Disposition": {mime.FormatMediaType("form-data", map[string]string{"name": "attachment", "filename": filepath.Base(name)})},
		"Content-Type":        {contentType},
	})
	if err != nil {
		return "", err
	}
	if _, err := part.Write(data); err != nil {
		return "", err
	}
	if err := writer.Close(); err != nil {
		return "", err
	}
	output, err := sendGitea(ctx, s.giteaTarget(), http.MethodPost, endpoint, writer.FormDataContentType(), form.Bytes())
	if err != nil {
		return "", err
	}
	var answer struct {
		UUID string `json:"uuid"`
	}
	if err := json.Unmarshal([]byte(output), &answer); err != nil || answer.UUID == "" {
		return "", errors.New("the server did not say where it put the picture")
	}
	return answer.UUID, nil
}
