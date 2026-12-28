// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

import (
	"context"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

const suggestionBusinessArg = "business"

type suggestionPolicy struct {
	ID         ids.UUID   `json:"id"`
	Owner      ids.UUID   `json:"owner_id"`
	Sender     string     `json:"sender"`
	Meeting    bool       `json:"meeting"`
	Addresses  []string   `json:"addresses"`
	Domains    []string   `json:"domains"`
	Containers []string   `json:"containers"`
	Mailboxes  []ids.UUID `json:"mailboxes"`
}

func filterSuggestionSources(ctx context.Context, tx pgx.Tx, activities []suggestionActivity, grouped map[ids.ActivityID][]ConversationSuggestion) error {
	if len(grouped) == 0 {
		return nil
	}
	var keys, owners []ids.UUID
	var providers []string
	for _, a := range activities {
		if len(grouped[a.ID]) == 0 {
			continue
		}
		keys = append(keys, a.ID.UUID)
		owners = append(owners, a.User)
		providers = append(providers, a.Provider)
	}
	rows, err := tx.Query(ctx, `SELECT a.id,ps.user_id,ps.containers,ps.policy_addresses,
 ARRAY(SELECT DISTINCT address FROM activity_participant WHERE activity_id=a.id AND address IS NOT NULL),
 coalesce(a.counterparty_email,''),a.counterparty_outbound_attested,coalesce(a.inbound_sender_authenticated,false),
 coalesce(v.kind,''),coalesce(v.status,''),v.seen_addresses
 FROM unnest(@keys::uuid[],@owners::uuid[],@providers::text[]) requested(id,seat,provider)
 JOIN activity a ON a.id=requested.id AND a.archived_at IS NULL
 JOIN capture_party_source ps ON ps.activity_id=a.id AND ps.user_id=requested.seat AND ps.provider=requested.provider
 LEFT JOIN capture_thread_verdict v ON v.thread_key=nullif(a.thread_key,'') AND v.user_id=ps.user_id
 WHERE NOT ps.admission_blocked AND (ps.containers_known OR NOT EXISTS (
 SELECT 1 FROM capture_exclusion e WHERE e.kind='container' AND (e.scope='workspace' OR e.user_id=ps.user_id)
 AND split_part(e.value,':',1)=ps.provider))`, pgx.StrictNamedArgs{"keys": keys, "owners": owners, "providers": providers})
	if err != nil {
		return err
	}
	policies, err := pgx.CollectRows(rows, readSuggestionPolicy)
	if err != nil {
		return err
	}
	if err := suggestionMailboxes(ctx, tx, owners, policies); err != nil {
		return err
	}
	allowed, err := allowedSuggestionMail(ctx, tx, policies)
	if err != nil {
		return err
	}
	for id := range grouped {
		if !allowed[id.UUID] {
			delete(grouped, id)
		}
	}
	return nil
}

func readSuggestionPolicy(row pgx.CollectableRow) (suggestionPolicy, error) {
	var m suggestionPolicy
	var policy, participants, seen []string
	var sender, kind, status string
	var attested, authenticated bool
	err := row.Scan(&m.ID, &m.Owner, &m.Containers, &policy, &participants, &sender, &attested, &authenticated, &kind, &status, &seen)
	if err != nil {
		return m, err
	}
	if privateThreadForSender(status, kind, sender, seen) {
		return suggestionPolicy{}, nil
	}
	if !attested {
		m.Sender = normalizeEmail(sender)
		m.Meeting = IsGoogleMeetingMail(sender, authenticated)
	}
	m.Addresses, m.Domains = exclusionAddresses(append(participants, policy...))
	return m, nil
}

type suggestionMailbox struct {
	owner    ids.UUID
	provider string
}

func suggestionMailboxes(ctx context.Context, tx pgx.Tx, owners []ids.UUID, policies []suggestionPolicy) error {
	reader := actorUserID(ctx)
	rows, err := tx.Query(ctx, `SELECT user_id,provider,array_agg(id),array_agg(id) FILTER(WHERE status<>'disconnected')
 FROM capture_connection WHERE user_id=ANY(@owners::uuid[]) GROUP BY user_id,provider`, pgx.StrictNamedArgs{"owners": append(owners, reader)})
	if err != nil {
		return err
	}
	known := map[suggestionMailbox]ids.UUID{}
	var k suggestionMailbox
	var all, live []ids.UUID
	_, err = pgx.ForEachRow(rows, []any{&k.owner, &k.provider, &all, &live}, func() error {
		id, err := chooseMailbox(all, live)
		if err == ErrMailboxAmbiguous {
			return nil
		}
		if err == nil {
			known[k] = id
		}
		return err
	})
	if err != nil {
		return err
	}
	for i := range policies {
		m := &policies[i]
		for _, container := range m.Containers {
			provider, _, _ := strings.Cut(container, ":")
			for _, owner := range []ids.UUID{reader, m.Owner} {
				if id, ok := known[suggestionMailbox{owner, provider}]; ok {
					m.Mailboxes = append(m.Mailboxes, id)
				}
			}
		}
	}
	return nil
}

func allowedSuggestionMail(ctx context.Context, tx pgx.Tx, policies []suggestionPolicy) (map[ids.UUID]bool, error) {
	rows, err := tx.Query(ctx, `SELECT m.id FROM jsonb_to_recordset(@batch::jsonb)
 AS m(id uuid,owner_id uuid,sender text,meeting boolean,addresses text[],domains text[],containers text[],mailboxes uuid[])
 WHERE NOT EXISTS (SELECT 1 FROM capture_exclusion e
 WHERE (e.scope='workspace' OR e.user_id=m.owner_id OR e.user_id=@viewing_user) AND `+exclusionMatchSQL()+`)
 AND (m.sender='' OR EXISTS(SELECT 1 FROM capture_sender_override o
 WHERE o.user_id=m.owner_id AND o.address=m.sender AND o.decision=@business)
 OR NOT `+personalSenderSQL()+`)`, pgx.StrictNamedArgs{"batch": policies, "viewing_user": nilToNull(actorUserID(ctx)), suggestionBusinessArg: OverrideBusiness, "noise": PendingStatusNoise, "personal": KindPersonal})
	if err != nil {
		return nil, err
	}
	allowed := map[ids.UUID]bool{}
	var id ids.UUID
	_, err = pgx.ForEachRow(rows, []any{&id}, func() error { allowed[id] = true; return nil })
	return allowed, err
}
