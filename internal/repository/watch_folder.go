package repository

import "context"

// FolderWatch watches a folder that is in no repository, as the Editor opens
// it. What Git and jj keep in folders below it is left out.
type FolderWatch struct{ Root string }

// Watch reports changes below the folder. It fails with errors.ErrUnsupported
// where nothing can watch it.
func (w FolderWatch) Watch(ctx context.Context) (<-chan struct{}, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return watchFolder(ctx, cleanWatchPath(w.Root))
}
