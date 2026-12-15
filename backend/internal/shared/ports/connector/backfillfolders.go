// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package connector

import "context"

// BackfillFolder is one mailbox folder a history import may read besides the
// standing ones. ID is the provider's own and valid for one mailbox only.
type BackfillFolder struct {
	ID   string `json:"id"`
	Path string `json:"path"`
	// Messages is the folder's whole size, whatever the window. Stored choices
	// leave it zero.
	Messages int `json:"messages,omitempty"`
}

// BackfillFolderLister is the optional discovery step before a history import:
// the folders this installation allows an owner to pick. Empty means none is
// offered and the import reads what it always did. Read-only, like
// ContainerLister. Like it, the bool says the walk stopped short of the whole
// mailbox, so a picker never shows a bounded list as complete.
type BackfillFolderLister interface {
	ListBackfillFolders(ctx context.Context, auth Auth) ([]BackfillFolder, bool, error)
}

type backfillFoldersKey struct{}

// WithBackfillFolders carries the owner's picked folders into the estimate and
// the page walk, so both read one scope without widening Backfiller.
func WithBackfillFolders(ctx context.Context, folders []BackfillFolder) context.Context {
	return context.WithValue(ctx, backfillFoldersKey{}, folders)
}

// BackfillFoldersFrom answers the picked folders, none when the owner picked none.
func BackfillFoldersFrom(ctx context.Context) []BackfillFolder {
	folders, ok := ctx.Value(backfillFoldersKey{}).([]BackfillFolder)
	if !ok {
		return nil
	}
	return folders
}
