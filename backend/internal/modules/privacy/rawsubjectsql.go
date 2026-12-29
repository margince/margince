// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package privacy

import (
	"context"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/platform/originalstore"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/retentionscope"
	"github.com/margince/margince/backend/internal/shared/kernel/values"
)

const (
	sqlArgProviders = "providers"
	sqlArgAccounts  = "accounts"
	sqlArgSubject   = "subject"
	sqlArgEmail     = "email"
	sqlArgEmails    = "emails"
	// sqlArgEmailPatterns carries rawAddressPatterns of the subject's addresses.
	sqlArgEmailPatterns = "email_patterns"
	sqlArgLead          = "lead"
	sqlArgKey           = "key"
	sqlArgContact       = "contact"
	sqlArgKind          = "kind"
	// sqlArgSubjectKeys carries the raw subject keys of a contact's identities.
	sqlArgSubjectKeys = "subject_keys"
)

// namedSubjectSQL is true for a raw row whose recorded subjects or quoted authors
// name one of the contact's identities. The row says whose message it is when it is stored, so no
// network's payload is read to find it.
const namedSubjectSQL = `coalesce(channel_subjects && @subject_keys::text[], false)`

// subjectKeysOf spells the contact's identities as raw rows record them, for
// the rows that are theirs and those that quote them.
func subjectKeysOf(identities []channelIdentity) []string {
	keys := authorKeysOf(identities)
	for _, identity := range identities {
		keys = append(keys, storekit.ChannelRawSubjectKey(identity.Provider, identity.AccountScope, identity.ChannelUserID))
	}
	return keys
}

// authorKeysOf spells them as a row records an author it only quotes.
func authorKeysOf(identities []channelIdentity) []string {
	keys := make([]string, 0, 2*len(identities))
	for _, identity := range identities {
		keys = append(keys, storekit.ChannelRawAuthorKey(identity.Provider, identity.AccountScope, identity.ChannelUserID))
	}
	return keys
}

// rawAddressPatterns matches each whole address in payload text, never inside a longer one.
func rawAddressPatterns(emails []string) []string {
	patterns := make([]string, 0, len(emails))
	for _, email := range emails {
		if email != "" {
			patterns = append(patterns, values.JSONEmailTextPattern(strings.ToLower(email)))
		}
	}
	return patterns
}

// Both sides are lowered by the database, which folds more letters than a case-blind match does.
func rawEmailMatchSQL(payload, pattern string) string {
	return `lower((` + payload + `)::text) ~ lower(` + pattern + `)`
}

// unheldOriginalSQL is true when no activity under a legal hold was read from original r.
func unheldOriginalSQL() string {
	return `NOT EXISTS (SELECT 1 FROM activity a WHERE ` + storekit.StoredOriginalSQL("a", "r") +
		` AND ` + retentionscope.HeldThroughRecordLinks("a.id") + `)`
}

func rawChannelMatchSQL(payload, source, provider, account string) string {
	return `(` + source + ` = ` + provider + ` AND ((` + payload + `)->'message'->'from'->>'id' = ` + account + `
 OR (` + payload + `)->'my_chat_member'->'chat'->>'id' = ` + account + `))`
}

// rawAuthorMatchSQL is true for an update that quotes the account's words, in a
// row stored before rows recorded it. An erasure asks it and an export does not.
func rawAuthorMatchSQL(payload, source, provider, account string) string {
	return `(` + source + ` = ` + provider + ` AND EXISTS (
 SELECT 1 FROM unnest(ARRAY['message', 'edited_message', 'business_message', 'edited_business_message']) AS k(kind)
 WHERE ` + account + ` IN ((` + payload + `)->k.kind->'forward_origin'->'sender_user'->>'id',
  (` + payload + `)->k.kind->'reply_to_message'->'forward_origin'->'sender_user'->>'id',
  (` + payload + `)->k.kind->'external_reply'->'origin'->'sender_user'->>'id')))`
}

func rawSubjectMatchSQL(payload, source string) string {
	return `EXISTS (SELECT 1 FROM unnest(@email_patterns::text[]) AS e(pattern)
 WHERE ` + rawEmailMatchSQL(payload, "e.pattern") + `)
 OR EXISTS (SELECT 1 FROM unnest(@providers::text[], @accounts::text[]) AS i(provider, account)
 WHERE ` + rawChannelMatchSQL(payload, source, "i.provider", "i.account") + ` OR ` + rawAuthorMatchSQL(payload, source, "i.provider", "i.account") + `)`
}

type originalSubjectPattern struct {
	Version    int      `json:"version"`
	EmailBits  []int    `json:"email_bits,omitempty"`
	ChannelIDs []string `json:"channel_ids,omitempty"`
}

type originalHintQuery struct {
	Subjects        *originalSubjectPattern `json:"subjects,omitempty"`
	MatchedSubjects []string                `json:"matched_subjects,omitempty"`
}

func externalOriginalCandidateSQL(scope rawSubjectScope, args pgx.NamedArgs) string {
	bind := func(value originalHintQuery) string {
		name := fmt.Sprintf("original_hint_%d", len(args))
		args[name] = value
		return "@" + name + "::jsonb"
	}
	clauses := []string{
		`(payload_object->'subjects'->>'version') IS DISTINCT FROM '` + fmt.Sprint(originalstore.SubjectHintVersion) + `'`,
		`payload_object @> ` + bind(originalHintQuery{MatchedSubjects: []string{scope.contact.String()}}),
	}
	for _, channel := range scope.channels {
		if channel.AccountScope != "" {
			continue
		}
		name := fmt.Sprintf("original_provider_%d", len(args))
		args[name] = channel.Provider
		pattern := originalHintQuery{Subjects: &originalSubjectPattern{Version: originalstore.SubjectHintVersion, ChannelIDs: []string{channel.ChannelUserID}}}
		clauses = append(clauses, `(source_system = @`+name+` AND payload_object @> `+bind(pattern)+`)`)
	}
	if len(scope.emails) > 0 {
		clauses = append(clauses, `jsonb_typeof(payload_object->'subjects'->'email_bits') IS DISTINCT FROM 'array'`,
			`coalesce(payload_object->'subjects'->>'email_saturated','false') <> 'false'`)
		for _, query := range originalstore.EmailHintQueries(scope.emails) {
			if query == nil {
				return `payload_object IS NOT NULL`
			}
			clauses = append(clauses, `payload_object @> `+bind(originalHintQuery{Subjects: &originalSubjectPattern{Version: originalstore.SubjectHintVersion, EmailBits: query}}))
		}
	}
	return `payload_object IS NOT NULL AND (` + strings.Join(clauses, ` OR `) + `)`
}

// linkedOriginalsSQL selects the raw_capture ids of originals whose activity is
// filed on one record through activity_link. The column is contact_id or
// lead_id, and subject is the SQL for the record id, such as "$1".
//
// A member who chose the record for a message bound no identity to it. The
// original may name no address or account the hint arms could find. The link
// is then the only evidence of whom the message is about.
//
// Export and disclosure read every such original. Erasure reads the ones it may
// destroy. A legal hold on the activity keeps its original. So does another
// activity that names the original without being filed on this record alone.
// A message filed on a second live subject is one.
func linkedOriginalsSQL(column, subject string, erasing bool) string {
	query := `SELECT a.raw_capture_id FROM activity a JOIN activity_link l ON l.activity_id = a.id
	  WHERE l.` + column + ` = ` + subject + ` AND a.raw_capture_id IS NOT NULL`
	if !erasing {
		return query
	}
	return query + notTransitivelyHeld("a.id") + `
	    AND NOT EXISTS (SELECT 1 FROM activity o WHERE o.raw_capture_id = a.raw_capture_id
	      AND (NOT EXISTS (SELECT 1 FROM activity_link ol WHERE ol.activity_id = o.id AND ol.` + column + ` = ` + subject + `)
	        OR ` + otherLiveSubjectSQL("contact_id", column, subject) + `
	        OR ` + otherLiveSubjectSQL("lead_id", column, subject) + `))`
}

// otherLiveSubjectSQL is true when the activity o is also filed on a record of
// this kind that was not erased. An archived record still holds its link and
// its export, so only an erasure tombstone releases the original. For the kind
// being erased that means another record.
func otherLiveSubjectSQL(kind, column, subject string) string {
	differs := ""
	if kind == column {
		differs = ` AND xl.` + kind + ` <> ` + subject
	}
	table := strings.TrimSuffix(kind, "_id")
	return `EXISTS (SELECT 1 FROM activity_link xl JOIN ` + table + ` s ON s.id = xl.` + kind + `
	          WHERE xl.activity_id = o.id` + differs + ` AND NOT EXISTS (SELECT 1 FROM audit_log t
	            WHERE t.entity_type = '` + table + `' AND t.entity_id = s.id AND t.action = ANY(ARRAY['` + actionErase + `','anonymize` + `'])))`
}

// deleteLinkedOriginalsTx destroys the originals of messages filed on one record.
func deleteLinkedOriginalsTx(ctx context.Context, tx pgx.Tx, column string, record ids.UUID) (int64, error) {
	return deleteRawOriginalsTx(ctx, tx, `r.id IN (`+linkedOriginalsSQL(column, "@linked_subject::uuid", true)+`)`,
		pgx.NamedArgs{"linked_subject": record.String()})
}

// deleteSubjectOriginalsTx destroys the originals tied to a contact without an
// address: those tagged with the contact, and those of messages filed on it by
// choice.
func deleteSubjectOriginalsTx(ctx context.Context, tx pgx.Tx, contact ids.ContactID) (int64, error) {
	tagged, err := deleteRawOriginalsTx(ctx, tx,
		`r.payload_object @> jsonb_build_object('matched_subjects', jsonb_build_array(@subject::text))
		 AND `+unheldOriginalSQL(),
		pgx.NamedArgs{sqlArgSubject: contact.String()})
	if err != nil {
		return 0, err
	}
	linked, err := deleteLinkedOriginalsTx(ctx, tx, "contact_id", contact.UUID)
	return tagged + linked, err
}

// wipeTwinsAndOriginals anonymizes the subject's lead twins and
// destroys the originals of messages filed on them by choice.
func wipeTwinsAndOriginals(ctx context.Context, tx pgx.Tx, contact ids.ContactID, emails []string) ([]ids.UUID, error) {
	wiped, err := anonymizeLeadTwins(ctx, tx, contact, emails)
	for _, lead := range wiped {
		if err != nil {
			break
		}
		_, err = deleteLinkedOriginalsTx(ctx, tx, "lead_id", lead)
	}
	return wiped, err
}
