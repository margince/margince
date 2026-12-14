// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/owndomain"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// RecipientSuggestionLimit bounds recipient decisions returned to the worklist.
const RecipientSuggestionLimit = 25

// RecipientSuggestion pairs an eligible email with its unfiled recipients.
type RecipientSuggestion struct {
	Activity   suggestionActivity
	Subject    string
	OccurredAt time.Time
	Recipients []ConversationSuggestion
}

// RecipientSuggestions reports decisions and whether the scan was bounded.
type RecipientSuggestions struct {
	Data        []RecipientSuggestion
	ScanLimited bool
}

// SuggestionOmissions identifies decisions already dismissed by the reader.
type SuggestionOmissions func(context.Context, pgx.Tx, []ids.ActivityID) (map[ids.ActivityID]bool, error)

// WorklistRecipientSuggestions reads eligible unfiled recipients for the current reader.
func (s *Sink) WorklistRecipientSuggestions(ctx context.Context, omit SuggestionOmissions) (RecipientSuggestions, error) {
	out := RecipientSuggestions{Data: []RecipientSuggestion{}}
	actor, ok := principal.Actor(ctx)
	if !ok || !actor.HumanOrItsAgent() || actor.UserID.IsZero() {
		return out, apperrors.ErrPermissionDenied
	}
	if err := auth.Require(ctx, "activity", principal.ActionRead); err != nil {
		return out, err
	}
	err := s.db.Bounded(database.CallerPredicateBudget).Tx(ctx, func(tx pgx.Tx) error {
		return s.recipientSuggestionsTx(ctx, tx, actor.UserID.String(), omit, &out)
	})
	return out, err
}

func recipientSuggestionMail(ctx context.Context, tx pgx.Tx, seat string) ([]RecipientSuggestion, error) {
	var args []any
	arg := func(value any) int { args = append(args, value); return len(args) }
	content, err := auth.ActivityContentClause(ctx, "a", arg)
	if err != nil {
		return nil, err
	}
	query := fmt.Sprintf(`SELECT a.id,a.created_at,ps.user_id,ps.provider,coalesce(a.subject,''),a.occurred_at
 FROM activity a JOIN capture_party_source ps ON ps.activity_id=a.id
 AND ps.user_id::text=%s AND ps.provider=split_part(a.captured_by,':',2)
 WHERE a.kind='email' AND a.direction='inbound' AND a.archived_at IS NULL AND NOT ps.admission_blocked
 AND %s AND EXISTS(SELECT 1 FROM activity_participant p WHERE p.activity_id=a.id AND p.role IN ('to','cc')
 AND p.user_id IS NULL AND p.contact_id IS NULL AND NOT p.past_party_cap AND `+auth.ParticipantStandsSQL("p", "a")+`)
 ORDER BY a.created_at DESC,a.id DESC LIMIT %s`, fmt.Sprintf("$%d", arg(seat)), content, fmt.Sprintf("$%d", arg(conversationSuggestionScanLimit+1)))
	rows, err := tx.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (RecipientSuggestion, error) {
		var out RecipientSuggestion
		err := row.Scan(&out.Activity.ID, &out.Activity.CreatedAt, &out.Activity.User, &out.Activity.Provider, &out.Subject, &out.OccurredAt)
		return out, err
	})
}

func knownCompanyRecipients(recipients []ConversationSuggestion, companies map[string]DomainClass) []ConversationSuggestion {
	out := []ConversationSuggestion{}
	for _, recipient := range recipients {
		if companies[owndomain.Fold(owndomain.OfAddress(recipient.Address))].Role == DomainRoleCompany {
			out = append(out, recipient)
		}
	}
	return out
}

func (s *Sink) recipientSuggestionsTx(ctx context.Context, tx pgx.Tx, seat string, omit SuggestionOmissions, out *RecipientSuggestions) error {
	mail, err := recipientSuggestionMail(ctx, tx, seat)
	if err != nil {
		return err
	}
	if len(mail) == 0 {
		return nil
	}
	out.ScanLimited = len(mail) > conversationSuggestionScanLimit
	if out.ScanLimited {
		mail = mail[:conversationSuggestionScanLimit]
	}
	keys := make([]ids.ActivityID, 0, len(mail))
	for _, row := range mail {
		keys = append(keys, row.Activity.ID)
	}
	omitted, err := omit(ctx, tx, keys)
	if err != nil {
		return err
	}
	recipientsByActivity, err := s.suggestionCandidatesTx(ctx, tx, recipientSuggestionActivities(mail, omitted))
	if err != nil {
		return err
	}
	companies, err := companyDomainsTx(ctx, tx, recipientSuggestionDomains(recipientsByActivity))
	if err != nil {
		return err
	}
	for index, row := range mail {
		if omitted[row.Activity.ID] {
			continue
		}
		recipients := recipientsByActivity[row.Activity.ID]
		row.Recipients = knownCompanyRecipients(recipients, companies)
		if len(row.Recipients) == 0 {
			continue
		}
		allowed, err := s.maySuggestActivityTx(ctx, tx, row.Activity)
		if err != nil {
			return err
		}
		if !allowed {
			continue
		}
		out.Data = append(out.Data, row)
		if len(out.Data) == RecipientSuggestionLimit {
			out.ScanLimited = out.ScanLimited || index < len(mail)-1
			break
		}
	}
	return nil
}

func recipientSuggestionDomains(recipientsByActivity map[ids.ActivityID][]ConversationSuggestion) []string {
	domains := []string{}
	for _, recipients := range recipientsByActivity {
		for _, recipient := range recipients {
			domains = append(domains, owndomain.OfAddress(recipient.Address))
		}
	}
	return domains
}

func recipientSuggestionActivities(mail []RecipientSuggestion, omitted map[ids.ActivityID]bool) []suggestionActivity {
	candidates := make([]suggestionActivity, 0, len(mail))
	for _, row := range mail {
		if !omitted[row.Activity.ID] {
			candidates = append(candidates, row.Activity)
		}
	}
	return candidates
}
