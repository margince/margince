// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package chatlinks

import (
	"context"
	"errors"
	"log/slog"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/modules/chatlinks/chatwire"
	"github.com/margince/margince/backend/internal/modules/chatlinks/messaging"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/correspondence"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// Invites says who a newly created channel was opened to, and whether the
// record's owner was made an owner of it.
type Invites struct {
	Owner                                       string
	Invited, NotInChat, NotInAudience, NotAdded int
}

// How the record's owner became an owner of a new channel.
const (
	OwnerAppointed = "appointed"
	OwnerRefused   = "refused"
	// OwnerSkipped is a record with no owner who may open it, or a chat with
	// no channel owners to appoint.
	OwnerSkipped = "skipped"
)

// invitation is who a new channel is opened to, by the addresses the chat
// knows them by. owner is "" for a record with no owner who may open it.
type invitation struct{ owner, linker string }

// invitees finds the record's owner and the member linking among the members
// who may open the record. It runs before the channel is made, so a member who
// may not open the record leaves no channel behind. The chat's own refusal comes
// later, in invite; that channel stays, and a retried create finds it by its key.
func (s *Store) invitees(ctx context.Context, kind string, id ids.UUID, facts recordFacts) (invitation, error) {
	members := []ids.UUID{facts.actor}
	if facts.owner != nil && *facts.owner != facts.actor {
		members = append(members, *facts.owner)
	}
	var viewers []Viewer
	err := s.db.Tx(ctx, func(tx pgx.Tx) error {
		var err error
		viewers, err = s.viewers(ctx, tx, kind, id, members)
		return err
	})
	if err != nil {
		return invitation{}, err
	}
	var guests invitation
	for _, v := range viewers {
		email := correspondence.Fold(v.Email)
		if facts.owner != nil && v.ID == *facts.owner {
			guests.owner = email
		}
		if v.ID == facts.actor {
			guests.linker = email
		}
	}
	if guests.linker == "" {
		// The member's own live grants may not open the record, even where the
		// request's principal could: a chat account would not help them.
		return invitation{}, apperrors.ErrPermissionDenied
	}
	return guests, nil
}

// invite opens a new channel to the record's owner and the member linking.
// The member linking must get in: a channel they cannot read is refused with
// the chat's reason. An owner the chat leaves out is counted, and is not made
// an owner of the channel.
func invite(ctx context.Context, chat Chat, provider, slug string, guests invitation) (*Invites, error) {
	emails := []string{guests.linker}
	if guests.owner != "" && guests.owner != guests.linker {
		emails = []string{guests.owner, guests.linker}
		// Slack invites one member at a time. Seat the linker before an optional owner lookup can fail.
		if provider == ProviderSlack {
			emails[0], emails[1] = emails[1], emails[0]
		}
	}
	result, err := chat.AddMembers(ctx, slug, emails)
	if err != nil {
		if provider != ProviderSlack || !errors.Is(err, messaging.ErrUnavailable) || result.Of(guests.linker) != chatwire.Admitted || guests.owner == "" || guests.owner == guests.linker {
			return nil, ChatFailure(err)
		}
		slog.WarnContext(ctx, "chat links: the record owner could not be resolved for the invitation", "error", err)
		result.NotAdded = append(result.NotAdded, guests.owner)
	}
	if err := linkerRefusal(result.Of(guests.linker)); err != nil {
		return nil, err
	}
	return &Invites{
		Owner:   appointOwner(ctx, chat, slug, guests.owner, result),
		Invited: len(result.Added) + len(result.AlreadyMember), NotInChat: len(result.NotInChat),
		NotInAudience: len(result.NotInAudience), NotAdded: len(result.NotAdded),
	}, nil
}

// linkerRefusal names why the member linking was left out of the channel.
func linkerRefusal(refusal chatwire.Refusal) error {
	switch refusal {
	case chatwire.Admitted:
		return nil
	case chatwire.RefusedNotInChat:
		return ErrLinkerNotInChat
	case chatwire.RefusedNotInAudience:
		return ErrLinkerNotInAudience
	}
	return ErrLinkerNotAdded
}

// appointOwner makes the record's owner an owner of the channel, next to the
// bot, where the chat has channel owners. A refusal leaves the channel linked,
// with the owner a member or left out, as the invite reported.
func appointOwner(ctx context.Context, chat Chat, slug, owner string, invited chatwire.MemberResult) string {
	appointer, ok := chat.(OwnerAppointer)
	if owner == "" || !ok {
		return OwnerSkipped
	}
	if invited.Of(owner) != chatwire.Admitted {
		return OwnerRefused
	}
	result, err := appointer.AppointOwners(ctx, slug, []string{owner})
	if errors.Is(err, messaging.ErrUnsupported) {
		return OwnerSkipped
	}
	if err != nil {
		slog.WarnContext(ctx, "chat links: making the record owner a channel owner failed", "error", err)
		return OwnerRefused
	}
	if result.Of(owner) != chatwire.Admitted {
		return OwnerRefused
	}
	return OwnerAppointed
}
