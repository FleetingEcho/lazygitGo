package app

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/legacy/ui/mdeditor"
)

// What a drop that cannot be taken says is about the file: a folder is not a
// file to link, and a file that is no picture is not one to show.
func TestMarkdownStoreSaysWhyAFileWasNotTaken(t *testing.T) {
	base := t.TempDir()
	folder := filepath.Join(base, "folder")
	os.Mkdir(folder, 0o755)
	broken := filepath.Join(base, "broken.png")
	os.WriteFile(broken, []byte("nope"), 0o644)

	_, err := markdownStoreFiles(base, nil)(context.Background(), []string{folder}, "assets")
	if err == nil || !strings.Contains(err.Error(), "folder can't be added") {
		t.Errorf("a folder: %v", err)
	}
	_, err = markdownStoreImages(base, nil)(context.Background(), []mdeditor.ImageFile{{Name: "broken.png", Path: broken}}, "assets")
	if err == nil || !strings.Contains(err.Error(), "broken.png: isn't a picture") {
		t.Errorf("a file that is no picture: %v", err)
	}
	if _, err := os.Stat(filepath.Join(base, "assets", "broken.png")); err == nil {
		t.Error("the broken file was copied in")
	}
}
