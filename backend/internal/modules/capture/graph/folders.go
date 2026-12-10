// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package graph

// The mailbox's folder tree, which the capture-exclusion picker offers so
// nobody has to look up a Graph folder id by hand.

import (
	"context"
	"net/url"

	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

// folderListMaxPages bounds the folder walk. Generous against any real mailbox
// — a hundred folders a page — so reaching it means the provider is not ending
// the list rather than that somebody has that many folders. The budget is
// spent across the WHOLE walk, children included, so a deep tree cannot turn
// one listing into an unbounded crawl.
const folderListMaxPages = 20

// folderDepthLimit bounds how far the walk descends. Outlook nests a few
// levels in practice. Past this the names are longer than a picker can show.
// The bound also keeps a pathological tree from spending the page budget on
// depth. A walk from the mailbox root lists Archive and five levels below it.
// The preview and import start at Archive's own id, so its direct children sit
// at depth 0 and the walk reads six levels of subfolders. Anything deeper is
// not listed, and the walk reports it as truncated.
const folderDepthLimit = 5

// foldersPage is one /me/mailFolders response.
type foldersPage struct {
	Value []struct {
		ID          string `json:"id"`
		DisplayName string `json:"displayName"` //nolint:tagliatelle // Microsoft's wire format; must match to decode
		// ChildFolderCount saves a request per leaf: a folder that says it has
		// no children is not asked for them.
		ChildFolderCount int `json:"childFolderCount"` //nolint:tagliatelle // Microsoft's wire format; must match to decode
		TotalItemCount   int `json:"totalItemCount"`   //nolint:tagliatelle // Microsoft's wire format; must match to decode
	} `json:"value"`
	NextLink string `json:"@odata.nextLink"` //nolint:tagliatelle // Microsoft's wire format; must match to decode
}

// FolderNode is one folder of the walk, exported because API returns it. Parent is "" for a top-level folder.
type FolderNode struct {
	ID, Parent, Path string
	Messages         int
}

// ListFolders returns the mailbox's folders, nested ones included (see walkFolders).
func (a *httpAPI) ListFolders(ctx context.Context, accessToken string) ([]connector.NamedContainer, bool, error) {
	nodes, partial, err := a.walkFolders(ctx, accessToken, a.root()+"/mailFolders?"+folderQuery.Encode())
	if err != nil {
		return nil, false, err
	}
	return namedContainers(nodes), partial, nil
}

// ListChildFolders returns the folders below parentID, named by their path
// under it. It walks from that folder's own id, so a look-alike name elsewhere
// in the mailbox is never taken for one of its children.
func (a *httpAPI) ListChildFolders(ctx context.Context, accessToken, parentID string) ([]connector.NamedContainer, bool, error) {
	nodes, partial, err := a.walkFolders(ctx, accessToken, a.childFoldersURL(parentID))
	if err != nil {
		return nil, false, err
	}
	return namedContainers(nodes), partial, nil
}

// ListHistoryFolders returns the folder tree with each folder's parent and
// size, which the history picker filters and shows. A walk cut short by its
// budget is a shorter offer, not a wrong one, so the flag is not passed on.
func (a *httpAPI) ListHistoryFolders(ctx context.Context, accessToken string) ([]FolderNode, error) {
	nodes, _, err := a.walkFolders(ctx, accessToken, a.root()+"/mailFolders?"+folderQuery.Encode())
	return nodes, err
}

func namedContainers(nodes []FolderNode) []connector.NamedContainer {
	out := make([]connector.NamedContainer, len(nodes))
	for i, n := range nodes {
		out[i] = connector.NamedContainer{ID: n.ID, Name: n.Path}
	}
	return out
}

// folderQuery is what each page of the folder walk asks for.
var folderQuery = url.Values{paramSelect: {"id,displayName,childFolderCount,totalItemCount"}, "$top": {"100"}}

func (a *httpAPI) childFoldersURL(parentID string) string {
	return a.root() + "/mailFolders/" + url.PathEscape(parentID) + "/childFolders?" + folderQuery.Encode()
}

// walkFolders lists the folders from start down, within the walk's two bounds.
// Its bool says a bound left folders unlisted. The root listing misses folders
// made under Inbox, so it descends. A child's name is qualified with its
// parents ("Inbox/Private"). A stored rule names the provider's id.
func (a *httpAPI) walkFolders(ctx context.Context, accessToken, start string) ([]FolderNode, bool, error) {
	type pending struct {
		url    string
		prefix string
		parent string
		depth  int
	}
	queue := []pending{{url: start}}

	var out []FolderNode
	// Set where the walk gives up on a branch rather than finishes it: a child
	// folder past the depth limit, or a page the budget could not buy. Both
	// leave folders unlisted, and a picker that did not say so would tell
	// somebody their folder does not exist.
	truncated := false
	budget := folderListMaxPages
	for len(queue) > 0 && budget > 0 {
		cur := queue[0]
		queue = queue[1:]
		budget--

		var page foldersPage
		if _, err := a.get(ctx, accessToken, cur.url, nil, &page); err != nil {
			return nil, false, err
		}
		for _, f := range page.Value {
			if f.ID == "" {
				continue
			}
			name := f.DisplayName
			if name == "" {
				name = f.ID
			}
			qualified := cur.prefix + name
			out = append(out, FolderNode{ID: f.ID, Parent: cur.parent, Path: qualified, Messages: f.TotalItemCount})
			if f.ChildFolderCount > 0 && cur.depth >= folderDepthLimit {
				truncated = true
			}
			if f.ChildFolderCount > 0 && cur.depth < folderDepthLimit {
				queue = append(queue, pending{
					url:    a.childFoldersURL(f.ID),
					prefix: qualified + "/",
					parent: f.ID,
					depth:  cur.depth + 1,
				})
			}
		}
		if page.NextLink == "" {
			continue
		}
		// The same origin check every stored Graph link gets: a nextLink is a
		// URL the provider chose, and following one off-origin would send this
		// mailbox's token somewhere Microsoft did not.
		if err := a.sameMailbox(page.NextLink); err != nil {
			return nil, false, err
		}
		// The next page of the SAME level, so it keeps this level's prefix and
		// depth, and goes to the front: finishing a folder's own pages before
		// descending keeps the budget on breadth, where the recognisable
		// names are.
		queue = append([]pending{{url: page.NextLink, prefix: cur.prefix, parent: cur.parent, depth: cur.depth}}, queue...)
	}
	// A queue with work left means the budget ran out, not that the mailbox
	// ended.
	return out, truncated || len(queue) > 0, nil
}
