// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package chatlinks

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/modules/chatlinks/chatwire"
	"github.com/margince/margince/backend/internal/modules/chatlinks/dispact"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/textcut"
)

// nameHeld says whether Margince itself linked a channel of this name on the
// chat connection.
type nameHeld func(ctx context.Context, name string) (bool, error)

// createChannel makes the record's channel under the record's name. Deals
// often share a name, so a name another Margince link holds is asked once more
// in a form derived from the record. A name only a channel the team made holds
// is refused, because that channel is the one to link. A blank name starts in
// the derived form.
func createChannel(ctx context.Context, chat Chat, held nameHeld, kind string, id ids.UUID, name string) (chatwire.Channel, error) {
	name = channelNameOf(name)
	if name == "" {
		name = kind + "-" + idSuffix(id)
	}
	ch, err := chat.CreateChannel(ctx, externalKey(kind, id), name)
	if !errors.Is(err, dispact.ErrNameRefused) {
		return ch, ChatFailure(err)
	}
	if takenName(err) {
		ours, heldErr := held(ctx, name)
		if heldErr != nil {
			return chatwire.Channel{}, heldErr
		}
		if !ours {
			return chatwire.Channel{}, fmt.Errorf("%w: %w", ErrChannelNameTaken, err)
		}
	}
	ch, err = chat.CreateChannel(ctx, externalKey(kind, id), fallbackName(kind, id, name, err))
	return ch, ChatFailure(err)
}

// takenName is true when the chat refused the name because a channel holds it.
func takenName(refusal error) bool {
	var coded *dispact.CodeError
	return errors.As(refusal, &coded) && coded.Code == dispact.CodeNameTaken
}

// linkedName reads whether a link on the connection, live or archived, carries
// the name. The chat compares names without case, so this does too. It answers
// yes or no and returns no row, so it needs no row scope beyond the record
// check Link already made.
func (s *Store) linkedName(connection ids.UUID) nameHeld {
	return func(ctx context.Context, name string) (bool, error) {
		var held bool
		err := s.db.Tx(ctx, func(tx pgx.Tx) error {
			return tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM chat_link WHERE connection_id = $1 AND lower(channel_name) = lower($2))`,
				connection, name).Scan(&held)
		})
		return held, err
	}
}

// fallbackName tells a taken name apart by the end of the record's id. A name
// the chat's rules refuse is replaced by the record's kind and that id.
func fallbackName(kind string, id ids.UUID, name string, refusal error) string {
	suffix := idSuffix(id)
	if takenName(refusal) {
		if kept := strings.TrimSpace(textcut.Runes(name, channelNameLimit-len(suffix)-1)); kept != "" {
			return kept + " " + suffix
		}
	}
	return kind + "-" + suffix
}

// idSuffix is the end of a record's id, its random part.
func idSuffix(id ids.UUID) string {
	full := id.String()
	return full[len(full)-6:]
}

// externalKey names the channel Margince made for a record, so a retried
// create finds it instead of making a second one.
func externalKey(kind string, id ids.UUID) string {
	return "margince:" + kind + ":" + id.String()
}

// channelNameLimit is the longest channel name the chat takes, in characters.
const channelNameLimit = 80

// channelNameOf keeps a record's name within the chat's limit.
func channelNameOf(name string) string {
	return textcut.Runes(strings.TrimSpace(name), channelNameLimit)
}
