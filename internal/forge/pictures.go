package forge

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"path"
	"slices"
	"strconv"
	"strings"
)

// Gitea and Forgejo take a picture only onto a comment, issue or request that
// is already there. So the text is posted with stand-in addresses, the
// pictures are attached to it, and it is written again with their own.

// ErrPicturesNotAttached wraps a failure that came after an issue or a request
// was created: it is there, without all of its pictures.
var ErrPicturesNotAttached = errors.New("created, but its pictures were not added")

type picturesKey struct{}

// WithPictures gives what is posted under ctx its pictures, by the stand-in
// address the text names each with.
func WithPictures(ctx context.Context, pictures map[string][]byte) context.Context {
	return context.WithValue(ctx, picturesKey{}, pictures)
}

// pictureRunner is the transport that can attach a file to what an address
// names, and returns the attachment's id.
type pictureRunner interface {
	HostingAttach(ctx context.Context, endpoint, name string, data []byte) (string, error)
}

// attachGitea puts the pictures body names onto at, an issue, a request or a
// comment, and writes the body with their addresses.
func (c *cliClient) attachGitea(ctx context.Context, at, body string) error {
	pictures, _ := ctx.Value(picturesKey{}).(map[string][]byte)
	var named []string
	for address := range pictures {
		if strings.Contains(body, address) {
			named = append(named, address)
		}
	}
	if len(named) == 0 {
		return nil
	}
	runner, ok := c.runner.(pictureRunner)
	if !ok {
		return errors.New("pictures cannot be uploaded from this repository")
	}
	slices.Sort(named)
	for _, address := range named {
		id, err := runner.HostingAttach(ctx, "{repository}/"+at+"/assets", path.Base(address), pictures[address])
		if err != nil {
			return err
		}
		body = strings.ReplaceAll(body, address, "/attachments/"+id)
	}
	_, err := c.send(ctx, giteaTool, http.MethodPatch, "{repository}/"+at, [][2]string{{"body", body}})
	return err
}

// attachGiteaComment gives the comment a write answered with its pictures. One
// that cannot have them is taken back, so that nothing is posted by half.
func (c *cliClient) attachGiteaComment(ctx context.Context, request ChangeRequest, kind DiscussionKind, answer, body string) error {
	pictures, _ := ctx.Value(picturesKey{}).(map[string][]byte)
	if len(pictures) == 0 {
		return nil
	}
	var posted struct {
		ID int64 `json:"id"`
	}
	if err := json.Unmarshal([]byte(answer), &posted); err != nil || posted.ID <= 0 {
		return errors.New("the server did not say which comment it posted")
	}
	comment := Discussion{Kind: kind}
	if kind == DiscussionCode {
		// A comment on the diff is posted in a review of its own.
		comment.ReviewID = strconv.FormatInt(posted.ID, 10)
		var comments []giteaReviewComment
		endpoint := fmt.Sprintf("{repository}/pulls/%d/reviews/%d/comments", request.Number, posted.ID)
		if err := c.run(ctx, giteaTool, []string{"api", endpoint}, &comments); err != nil {
			return err
		}
		if len(comments) != 1 {
			return errors.New("the server did not say which comment it posted")
		}
		posted.ID = comments[0].ID
	}
	comment.CommentID = strconv.FormatInt(posted.ID, 10)
	err := c.attachGitea(ctx, "issues/comments/"+comment.CommentID, body)
	if err == nil {
		return nil
	}
	if undo := c.deleteGiteaComment(context.WithoutCancel(ctx), request, comment); undo != nil {
		return fmt.Errorf("the comment was posted without its pictures: %w", err)
	}
	return fmt.Errorf("the picture was not uploaded, so nothing was posted: %w", err)
}
