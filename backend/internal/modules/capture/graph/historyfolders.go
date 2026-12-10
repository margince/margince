// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package graph

// The discovery step before a history import: which folders the owner may pick.
// Graph folder ids are opaque and differ per mailbox, so they are read from it.

import (
	"context"
	"errors"
	"log/slog"
	"maps"
	"strings"

	"github.com/margince/margince/backend/internal/modules/capture/graphconn"
	"github.com/margince/margince/backend/internal/modules/capture/oauthflow"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

// neverOffered are folders whose mail an import must not read, and so are
// their subfolders.
var neverOffered = [...]string{"junkemail", "deleteditems", "drafts"}

var _ connector.BackfillFolderLister = (*Connector)(nil)

// ListBackfillFolders offers the mailbox's folders for a history import, or
// none unless the installation allows picking (FolderPickable). Inbox and Sent
// Items are read anyway and are not listed. The bool says the walk stopped at
// its budget, so folders it never reached are missing.
func (c *Connector) ListBackfillFolders(ctx context.Context, auth connector.Auth) ([]connector.BackfillFolder, bool, error) {
	if !c.pickable {
		return nil, false, nil
	}
	st, err := graphconn.Read(connectorName, auth)
	if err != nil {
		return nil, false, err
	}
	type offer struct {
		folders []connector.BackfillFolder
		partial bool
	}
	got, err := authorized(ctx, c, st, func(refreshed oauthflow.TokenRefresh) (offer, error) {
		folders, partial, err := c.offeredFolders(ctx, refreshed.AccessToken)
		return offer{folders, partial}, err
	})
	return got.folders, got.partial, err
}

func (c *Connector) offeredFolders(ctx context.Context, access string) ([]connector.BackfillFolder, bool, error) {
	nodes, partial, err := c.api.ListHistoryFolders(ctx, access)
	if err != nil {
		return nil, false, err
	}
	standing, err := c.folderIDsOf(ctx, access, syncedFolders[:])
	if err != nil {
		return nil, false, err
	}
	dropped, err := c.folderIDsOf(ctx, access, neverOffered[:])
	if err != nil {
		return nil, false, err
	}
	var out []connector.BackfillFolder
	// The walk lists a parent before its children, so one pass drops a whole subtree.
	for _, n := range nodes {
		if dropped[n.Parent] {
			dropped[n.ID] = true
		}
		if !dropped[n.ID] && !standing[n.ID] {
			out = append(out, connector.BackfillFolder{ID: n.ID, Path: n.Path, Messages: n.Messages})
		}
	}
	return out, partial, nil
}

// folderChainCap stops a climb that never reaches a root, such as a parent
// loop. A chain this deep is treated as excluded, so the check fails closed.
const folderChainCap = 64

// underExcluded says whether the folder, or an ancestor, is one an import never
// reads. The walk lists by id, which survives a move. Without this check, a
// picked folder moved under Deleted Items or Drafts would still be read. The
// climb runs to the root, because a move can nest a folder deeper than the
// walk lists; a chain past folderChainCap counts as excluded.
func (c *Connector) underExcluded(ctx context.Context, access, id string) (bool, error) {
	dropped, err := c.folderIDsOf(ctx, access, neverOffered[:])
	if err != nil {
		return false, err
	}
	for range folderChainCap {
		if dropped[id] {
			return true, nil
		}
		parent, err := c.api.FolderParent(ctx, access, id)
		if errors.Is(err, errFolderAbsent) || (err == nil && parent == "") {
			return false, nil
		}
		if err != nil {
			return false, err
		}
		id = parent
	}
	return true, nil
}

// withoutMovedPicks drops each picked folder that now sits under an excluded
// folder. The discovery cache outlives a move, so every page checks again.
func (c *Connector) withoutMovedPicks(ctx context.Context, access string, folders map[string]string) (map[string]string, error) {
	var out map[string]string
	for id, name := range folders {
		if !strings.HasPrefix(name, pickedLabel) {
			continue
		}
		moved, err := c.underExcluded(ctx, access, id)
		if err != nil {
			return nil, err
		}
		if !moved {
			continue
		}
		if out == nil {
			out = maps.Clone(folders)
		}
		delete(out, id)
		slog.WarnContext(ctx, "graph: a picked history folder now sits under an excluded folder", "folder", name)
	}
	if out == nil {
		return folders, nil
	}
	return out, nil
}

// folderIDsOf resolves well-known folder names to ids; a folder the mailbox
// lacks is left out.
func (c *Connector) folderIDsOf(ctx context.Context, access string, names []string) (map[string]bool, error) {
	out := make(map[string]bool, len(names))
	for _, name := range names {
		id, err := c.api.FolderID(ctx, access, name)
		if errors.Is(err, errFolderAbsent) {
			continue
		}
		if err != nil {
			return nil, err
		}
		out[id] = true
	}
	return out, nil
}
