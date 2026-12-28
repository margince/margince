// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

import (
	"context"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/platform/owndomain"
	"github.com/margince/margince/backend/internal/shared/kernel/correspondence"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/pipelinetrace"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

// reasonExcluded is the breadcrumb and trace reason for a message an
// exclusion rule kept out. It names the KIND of rule and nothing else: the
// address or domain that matched is exactly what the rule exists to keep out
// of the CRM, and a trace that repeated it would store it after all.
const (
	reasonExcludedAddress   = "excluded_address"
	reasonExcludedDomain    = "excluded_domain"
	reasonExcludedContainer = "excluded_container"
	actionCaptureExcluded   = "capture_excluded"
)

// dropBeforeStoreTx runs the gates that keep a message out of the CRM
// entirely — the colleagues-only gate and the exclusion lists — and answers
// the sentence the connector's skip carries, or "" when the message may be
// stored. Each drop leaves its breadcrumb (the operator's record) and its
// trace (the member's answer to "why did this never appear"), and neither
// names an address.
func (s *Sink) dropBeforeStoreTx(ctx context.Context, tx pgx.Tx, rec connector.NormalizedRecord) (context.Context, string, error) {
	if removed, err := removedBeforeFilingTx(ctx, tx, rec); err != nil || removed != "" {
		return ctx, removed, err
	}
	// Only an enrolled source can authorize storing colleague mail.
	internal, err := internalOnlyTx(ctx, tx, rec)
	if err != nil {
		return ctx, "", err
	}
	if internal {
		admission, err := s.internalMailAdmissionTx(ctx, tx, rec)
		if err != nil {
			return ctx, "", err
		}
		if admission != nil {
			ctx = context.WithValue(ctx, internalMailAdmissionKey{}, admission)
		}
	}
	if internal && !internalMailAdmitted(ctx) {
		skip, err := s.dropInternalTx(ctx, tx, rec)
		return ctx, skip, err
	}
	// A message the workspace or this mailbox's owner ruled out is not the
	// CRM's to hold either.
	excluded, err := excludedTx(ctx, tx, rec)
	if err != nil {
		return ctx, "", err
	}
	if excluded == "" {
		return ctx, "", nil
	}
	if excluded == reasonExcludedContainer {
		if err := s.revokePartySourceTx(ctx, tx, rec); err != nil {
			return ctx, "", err
		}
	}
	if err := s.logBreadcrumbTx(ctx, tx, actionCaptureExcluded, rec, excluded); err != nil {
		return ctx, "", err
	}
	// The trace is written from a record with its counterparty and content
	// stripped: with payload tracing enabled the trace writer would otherwise
	// store the very address or subject the rule exists to keep out.
	if err := s.traceTx(ctx, tx, withoutParties(rec), pipelinetrace.StageInternalDrop, TraceSuppressed, excluded); err != nil {
		return ctx, "", err
	}
	return ctx, "a capture exclusion rule keeps this message out (" + excluded + ")", nil
}

// dropInternalTx leaves the breadcrumb and trace of a message dropped as
// internal, and answers the sentence its skip carries. Mail between the seat's
// own addresses says so, because "your company's domains" would be a wrong why.
func (s *Sink) dropInternalTx(ctx context.Context, tx pgx.Tx, rec connector.NormalizedRecord) (string, error) {
	if err := s.logBreadcrumbTx(ctx, tx, actionCaptureInternalDropped, rec, reasonInternalOnly); err != nil {
		return "", err
	}
	own, err := ownAddressesOnlyTx(ctx, tx, rec)
	if err != nil {
		return "", err
	}
	reason, skip := reasonInternalOnly, "all participants are on the workspace's own domains"
	if own {
		reason, skip = reasonOwnAddressesOnly, skipOwnAddressesOnly
	}
	if err := s.traceTx(ctx, tx, rec, pipelinetrace.StageInternalDrop, TraceInternal, reason); err != nil {
		return "", err
	}
	return skip, nil
}

var _ connector.PreStoreJudge = (*Sink)(nil)

// DropBeforeStore runs the gates Upsert runs first — the colleagues-only gate
// and the exclusion lists — on a record built from a message's headers, and
// answers true when the message is kept out. A connector asks before it
// downloads the full message, so mail that would be dropped anyway costs one
// small read instead of a full download.
//
// The verdict is Upsert's own: the same dropBeforeStoreTx, on the same
// addresses and containers, leaving the same breadcrumb and trace. A record
// Upsert would refuse to admit is not judged here (false, nil); the full path
// then answers for it exactly as it always did.
func (s *Sink) DropBeforeStore(ctx context.Context, rec connector.NormalizedRecord) (bool, error) {
	rec = maskCapturedCredentials(rec)
	if _, err := admitRecord(ctx, rec); err != nil {
		return false, nil //nolint:nilerr // not judged here; the full capture path answers for an unadmitted record
	}
	var dropped bool
	err := s.db.Tx(ctx, func(tx pgx.Tx) error {
		if err := s.refuseErasedChannelAccount(ctx, tx, rec.Counterparty); err != nil {
			return err
		}
		// Headers cannot show a forward to self, which only its body carries.
		// Only current mail is downloaded to look: history is not worth every
		// note a seat ever sent themselves.
		if s.currentMail(rec) && rec.Counterparty.FiledAsSent() {
			if own, err := ownAddressesOnlyTx(ctx, tx, rec); err != nil || own {
				return err
			}
		}
		_, reason, err := s.dropBeforeStoreTx(ctx, tx, rec)
		dropped = reason != ""
		return err
	})
	if err != nil {
		return false, err
	}
	return dropped, nil
}

// currentMail reports mail that arrived inside the waiting horizon, as the
// provider dates it or, failing that, as the message does.
func (s *Sink) currentMail(rec connector.NormalizedRecord) bool {
	arrived := rec.ProviderReceivedAt
	if fields, ok := rec.Fields.(ActivityFields); ok && arrived.IsZero() {
		arrived = fields.OccurredAt
	}
	return arrived.After(s.clock().AddDate(0, 0, -storekit.DefaultWaitingHorizonDays))
}

// excludedTx reports whether any address this message names — sender,
// recipients, copies — is kept out by a workspace exclusion, or by one the
// mailbox owner behind this connection set for themselves. Runs on the
// capture transaction before the raw store, like the internal gate: a message
// that reaches the raw store has been kept whatever happens next. The answer
// is the reason to trace, or "" when nothing matched.
func excludedTx(ctx context.Context, tx pgx.Tx, rec connector.NormalizedRecord) (string, error) {
	return excludedForTx(ctx, tx, rec, actorUserID(ctx))
}

func excludedForTx(ctx context.Context, tx pgx.Tx, rec connector.NormalizedRecord, owner ids.UUID) (string, error) {
	// A message with no addresses may still have been FILED somewhere the
	// owner keeps out, so the container arm is asked on its own. The address
	// arms need the lists below and answer nothing without them.
	if len(rec.Addresses) == 0 && len(rec.Containers) == 0 {
		return "", nil
	}
	addresses, domains := exclusionAddresses(rec.Addresses)
	// A domain rule covers its subdomains: an exclusion of acme.com keeps out
	// mail.acme.com, the way the own-domain matcher reads a domain.
	//
	// The container arm compares the token as stored, where the address arms fold. A
	// container value is the provider's own token; folding would merge two
	// Graph folders whose ids differ only in case. A member's rule matches only
	// in the mailbox it was picked from.
	mailboxes, err := containerMailboxesTx(ctx, tx, owner, rec.Containers)
	if err != nil {
		return "", err
	}
	var kind string
	err = tx.QueryRow(ctx, `SELECT kind FROM capture_exclusion e CROSS JOIN
 (SELECT @addresses::text[] addresses,@domains::text[] domains,@owner::uuid owner_id,@containers::text[] containers,@mailboxes::uuid[] mailboxes) m
 WHERE (e.scope='workspace' OR e.user_id=m.owner_id) AND `+exclusionMatchSQL()+` ORDER BY e.kind LIMIT 1`,
		pgx.StrictNamedArgs{"addresses": addresses, "domains": domains, notesOwnerArg: nilToNull(owner), "containers": rec.Containers, "mailboxes": mailboxes}).Scan(&kind)
	if err != nil {
		if err == pgx.ErrNoRows {
			return "", nil
		}
		return "", err
	}
	switch kind {
	case ExclusionKindAddress:
		return reasonExcludedAddress, nil
	case ExclusionKindContainer:
		return reasonExcludedContainer, nil
	}
	return reasonExcludedDomain, nil
}

// containerMailboxesTx answers the mailboxes rec's containers were filed in.
// It names them as seatMailboxTx names the capturing mailbox: the run's own,
// else the owner's only mailbox of each provider a container names. So a check
// made outside a mailbox run still meets the member's container rule.
func containerMailboxesTx(ctx context.Context, tx pgx.Tx, owner ids.UUID, containers []string) ([]ids.UUID, error) {
	var mailboxes []ids.UUID
	asked := map[string]bool{}
	for _, container := range containers {
		provider, _, _ := strings.Cut(container, ":")
		if asked[provider] {
			continue
		}
		asked[provider] = true
		id, found, err := seatMailboxTx(ctx, tx, owner, provider)
		if err != nil {
			return nil, err
		}
		if found && !slices.Contains(mailboxes, id) {
			mailboxes = append(mailboxes, id)
		}
	}
	return mailboxes, nil
}

// nilToNull hands a zero user id to SQL as NULL, so a connection with no
// human behind it matches no personal rule rather than a rule keyed on the
// zero uuid.
func nilToNull(id ids.UUID) *ids.UUID {
	if id == ids.Nil {
		return nil
	}
	return &id
}

// withoutParties is the record with everything that names a contact or says
// what was written removed — what an exclusion drop may leave a trace of.
func withoutParties(rec connector.NormalizedRecord) connector.NormalizedRecord {
	rec.Counterparty = connector.Counterparty{}
	rec.Participants = nil
	rec.Addresses = nil
	rec.Fields = nil
	// A label's NAME is what a container rule keeps out — "Family", "Private" —
	// so it goes with the addresses rather than travelling into a trace as the
	// evidence for its own suppression.
	rec.Containers = nil
	return rec
}

func exclusionAddresses(raw []string) ([]string, []string) {
	addresses := make([]string, 0, len(raw))
	domains := make([]string, 0, len(raw))
	for _, a := range raw {
		addresses = append(addresses, correspondence.Fold(a))
		if d := owndomain.OfAddress(a); d != "" {
			domains = append(domains, d)
		}
	}
	return addresses, domains
}

func exclusionMatchSQL() string {
	return `((e.kind = 'address' AND e.value = ANY(m.addresses::text[]))
		     OR (e.kind = 'domain' AND EXISTS (
		           SELECT 1 FROM unnest(m.domains::text[]) d
		            WHERE d = e.value OR d LIKE '%.' || ` + storekit.EscapeLikeSQL("e.value") + `))
		     OR (e.kind = 'container' AND e.value = ANY(m.containers::text[])
		         AND (e.connection_id IS NULL OR e.connection_id = ANY(m.mailboxes::uuid[]))))
		`
}
