// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package graph

// The discovery step before a history import: which folders the owner may pick.
// Graph folder ids are opaque and differ per mailbox, so they are read from it.

import (
	"context"
	"errors"

	"github.com/margince/margince/backend/internal/modules/capture/graphconn"
	"github.com/margince/margince/backend/internal/modules/capture/oauthflow"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

// neverOffered are folders whose mail an import must not read, and so are
// their subfolders.
var neverOffered = [...]string{"junkemail", "deleteditems", "drafts"}

// ListBackfillFolders offers the mailbox's folders for a history import, or
// none unless the installation allows picking (FolderPickable). Inbox and Sent
// Items are read anyway and are not listed.
func (c *Connector) ListBackfillFolders(ctx context.Context, auth connector.Auth) ([]connector.BackfillFolder, error) {
	if !c.pickable {
		return nil, nil
	}
	st, err := graphconn.Read(connectorName, auth)
	if err != nil {
		return nil, err
	}
	return authorized(ctx, c, st, func(refreshed oauthflow.TokenRefresh) ([]connector.BackfillFolder, error) {
		return c.offeredFolders(ctx, refreshed.AccessToken)
	})
}

func (c *Connector) offeredFolders(ctx context.Context, access string) ([]connector.BackfillFolder, error) {
	nodes, err := c.api.ListHistoryFolders(ctx, access)
	if err != nil {
		return nil, err
	}
	standing, err := c.folderIDsOf(ctx, access, syncedFolders[:])
	if err != nil {
		return nil, err
	}
	dropped, err := c.folderIDsOf(ctx, access, neverOffered[:])
	if err != nil {
		return nil, err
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
