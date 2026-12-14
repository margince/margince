// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

// The core's half of extension.ChatThreadRepo. The listing is in extchatthreads.
// This adds what only the door knows. A tick has no caller, a unit has a rate,
// and a list is an export.

import (
	"context"
	"errors"

	"github.com/margince/margince/backend/internal/compose/extchatthreads"
	"github.com/margince/margince/backend/internal/modules/chatlinks"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/pkg/extension"
)

// BindChats records how a unit's ChatThreads reach the installation's chat
// bot. A role that never calls it answers a unit's list with a refusal.
func (x *Extensions) BindChats(open func(context.Context, string) (chatlinks.Session, error)) {
	x.mu.Lock()
	defer x.mu.Unlock()
	x.runtime.chats = open
}

//nolint:ireturn // returning the published repo IS the seam: a unit holds extension.ChatThreadRepo, never a core type.
func (c extensionCore) ChatThreads() extension.ChatThreadRepo { return extensionChatThreads{core: c} }

type extensionChatThreads struct{ core extensionCore }

func (d extensionChatThreads) List(ctx context.Context, q extension.ChatThreadQuery) (extension.Page[extension.ChatThread], error) {
	none := extension.Page[extension.ChatThread]{}
	ctx, err := d.core.beginRead(ctx)
	if err != nil {
		return none, err
	}
	limit, err := readLimit(q.Limit)
	if err != nil {
		return none, err
	}
	// The grant to file chat history: the door shows a chat's words to the caller.
	if err := auth.Require(ctx, "activity", principal.ActionRead); err != nil {
		return none, portRefusal(err)
	}
	want := extension.MaxReadPage / 2
	if limit != nil {
		want = *limit
	}
	// beginRead already spent the read that admits this call; it pays for the first page.
	paid := false
	spend := func() bool {
		if !paid {
			paid = true
			return true
		}
		return extensionReads.Allow(d.core.unit)
	}
	reads := extchatthreads.Reads{Tx: d.core.tx, Open: d.core.deps.chats, Spend: spend}
	page, err := extchatthreads.List(ctx, reads, q, want)
	if err != nil {
		return none, chatThreadRefusal(err)
	}
	filters := filterNames(nil, usedFilter{"channel", q.Channel})
	if !q.Since.IsZero() {
		filters = append(filters, "since")
	}
	if q.Unlinked {
		filters = append(filters, "unlinked")
	}
	if err := d.core.auditBulkRead("chat_thread", len(page.Items), filters); err != nil {
		return none, portRefusal(err)
	}
	return page, nil
}

// chatThreadRefusal keeps the published classes the listing already chose and
// maps any other fault like every core read does.
func chatThreadRefusal(err error) error {
	for _, kept := range []error{extension.ErrNotFound, extension.ErrInvalid, extension.ErrRateLimited} {
		if errors.Is(err, kept) {
			return err
		}
	}
	return portRefusal(err)
}
