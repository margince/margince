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
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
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

// linkedName answers whether a link the caller may read still has the name.
// The chat is asked, because the stored name is not refreshed on a rename.
// A link the caller may not read counts as the team's own channel.
func (s *Store) linkedName(chat Chat, connection ids.UUID) nameHeld {
	return func(ctx context.Context, name string) (bool, error) {
		slugs, err := s.visibleLinkSlugs(ctx, connection, name)
		if err != nil {
			return false, err
		}
		for _, slug := range slugs {
			ch, err := chat.Channel(ctx, slug)
			if errors.Is(err, dispact.ErrChannelGone) {
				continue
			}
			if err != nil {
				return false, ChatFailure(err)
			}
			if strings.EqualFold(ch.Name, name) {
				return true, nil
			}
		}
		return false, nil
	}
}

// namedLinkLimit bounds how many matching channels are read back from the chat.
const namedLinkLimit = 5

// visibleLinkSlugs lists the channels of links with this stored name, without
// case, whose deal or project the caller may read.
func (s *Store) visibleLinkSlugs(ctx context.Context, connection ids.UUID, name string) ([]string, error) {
	args := []any{}
	arg := func(v any) int { args = append(args, v); return len(args) }
	conn, lowered := arg(connection), arg(name)
	var arms []string
	for _, kind := range []string{RecordDeal, RecordProject} {
		if !auth.ReadGranted(ctx, kind) {
			continue
		}
		scope, err := auth.ScopeClauseFor(ctx, kind, "r", arg)
		if err != nil {
			return nil, err
		}
		if scope == "" {
			scope = "TRUE"
		}
		arms = append(arms, storekit.SQLf(`EXISTS (SELECT 1 FROM %[1]s r WHERE r.id = cl.%[1]s_id AND %[2]s)`, kind, scope))
	}
	if len(arms) == 0 {
		return nil, nil
	}
	limit := arg(namedLinkLimit)
	query := storekit.SQLf(`SELECT cl.channel_slug FROM chat_link cl
		WHERE cl.connection_id = $%[1]d AND lower(cl.channel_name) = lower($%[2]d) AND (%[3]s)
		ORDER BY cl.created_at LIMIT $%[4]d`, conn, lowered, strings.Join(arms, " OR "), limit)
	var slugs []string
	err := s.db.Tx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, query, args...)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var slug string
			if err := rows.Scan(&slug); err != nil {
				return err
			}
			slugs = append(slugs, slug)
		}
		return rows.Err()
	})
	return slugs, err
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
