// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package approvals

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	openapi_types "github.com/oapi-codegen/runtime/types"

	eventsapi "github.com/margince/margince/backend/internal/contracts/events"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/diffhash"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/optional"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// Stage records a pending approval for the context's agent principal and
// emits approval.requested. It runs in the write shape every mutation
// uses: approval row + audit row + event in one transaction.
func (s *Service) Stage(ctx context.Context, in StageInput) (ids.ApprovalID, error) {
	in, err := withCanonicalIdentity(in)
	if err != nil {
		return ids.ApprovalID{}, err
	}
	if err := stagerIsAttributable(ctx, in); err != nil {
		return ids.ApprovalID{}, err
	}
	var id ids.ApprovalID
	err = s.db.Tx(ctx, func(tx pgx.Tx) error {
		var err error
		if in.JoinPending {
			id, err = s.stageOrJoinPendingInTx(ctx, tx, in)
		} else {
			id, err = s.insertProposalInTx(ctx, tx, in)
		}
		return err
	})
	return id, err
}

// StageOrJoinPendingInTx is Stage's joining path on the CALLER's transaction:
// it joins a live identical proposal and supersedes a stale one under the same
// logical identity, for a caller that stages inside a wider transaction of its
// own. StageInTx is the create-always counterpart.
func (s *Service) StageOrJoinPendingInTx(ctx context.Context, tx pgx.Tx, in StageInput) (ids.ApprovalID, error) {
	in, err := withCanonicalIdentity(in)
	if err != nil {
		return ids.ApprovalID{}, err
	}
	if err := stagerIsAttributable(ctx, in); err != nil {
		return ids.ApprovalID{}, err
	}
	return s.stageOrJoinPendingInTx(ctx, tx, in)
}

// withCanonicalIdentity validates and canonicalizes a staging's Identity,
// spelled once for both entry points that honor one.
func withCanonicalIdentity(in StageInput) (StageInput, error) {
	if len(in.Identity) == 0 {
		return in, nil
	}
	if !in.JoinPending {
		return in, errors.New("crmapprovals: Identity staging requires JoinPending")
	}
	canonical, err := canonicalIdentity(in.Identity, in.ProposedChange)
	if err != nil {
		return in, err
	}
	in.Identity = canonical
	return in, nil
}

// canonicalIdentity validates and canonicalizes a staging identity. It must
// be a non-empty JSON object whose values are all STRINGS — the logical key
// of a sheet row is always a string (currency code, provider/model id), and
// restricting to strings sidesteps JSON number ambiguity entirely: 1, 1.0,
// 1e0 and a 40-digit integer would each hash to a different advisory lock
// while PostgreSQL jsonb containment compares them as one numeric value, so a
// numeric identity could bypass the per-identity lock yet still supersede by
// value. Strings have no such gap — exact bytes both places. Every field must
// also equal (present, same string) the corresponding field of
// ProposedChange, since an identity the payload does not carry could never
// containment-match and would silently disable supersession. Re-marshaling
// canonicalizes key order and spacing so the lock and the containment agree
// on what "same identity" means across callers.
func canonicalIdentity(identity, proposedChange json.RawMessage) (json.RawMessage, error) {
	idFields, err := decodeJSONObject(identity)
	if err != nil || len(idFields) == 0 {
		return nil, errors.New("crmapprovals: Identity must be a non-empty JSON object")
	}
	payload, err := decodeJSONObject(proposedChange)
	if err != nil {
		return nil, errors.New("crmapprovals: Identity staging requires a JSON-object ProposedChange")
	}
	canonical := make(map[string]string, len(idFields))
	for field, want := range idFields {
		wantStr, ok := want.(string)
		if !ok {
			return nil, fmt.Errorf("crmapprovals: Identity field %q must be a string", field)
		}
		// Membership is checked separately from value: a missing key and an
		// explicit null both read back as a nil any, but jsonb containment
		// treats {"k":null} as present-and-null — an identity asserting a field
		// the payload omits would pass and then never containment-match.
		got, ok := payload[field]
		if !ok || got != want {
			return nil, fmt.Errorf("crmapprovals: Identity field %q is not carried by ProposedChange", field)
		}
		canonical[field] = wantStr
	}
	raw, err := json.Marshal(canonical)
	if err != nil {
		return nil, fmt.Errorf("crmapprovals: canonicalize Identity: %w", err)
	}
	return raw, nil
}

// decodeJSONObject is diffhash's decode, named here because this file's two
// callers read as a pair with the canonicalization below. The guarantees — object
// only, no trailing data, numbers kept as exact decimal text — belong to the
// package that owns the canonicalization, not to a second copy beside it: two
// decoders of one payload are two answers to "what did the caller propose".
//
// Held by: TestNoProposedChangeIsDecodedThroughFloat64 (backend/gates/proposedchangenumbers_test.go)
func decodeJSONObject(raw json.RawMessage) (map[string]any, error) {
	return diffhash.DecodeObject(raw)
}

func (s *Service) stageOrJoinPendingInTx(ctx context.Context, tx pgx.Tx, in StageInput) (ids.ApprovalID, error) {
	var id ids.ApprovalID
	wsID, err := storekit.Workspace(ctx, tx)
	if err != nil {
		return ids.ApprovalID{}, fmt.Errorf("crmapprovals: staging needs a live company: %w", err)
	}
	stager, ok := principal.Actor(ctx)
	if !ok {
		return ids.ApprovalID{}, errors.New("crmapprovals: no actor bound to context")
	}
	if err := lockProposalIdentity(ctx, tx, wsID, in); err != nil {
		return ids.ApprovalID{}, err
	}
	// IS NOT DISTINCT FROM, and nullUUID, because a kind may legitimately stage
	// with NO target — a question about a credential rather than about a record.
	// The insert writes NULL for one (insertProposalInTx), so an `=` comparison
	// against the zero uuid matches nothing at all: the join never joins, the
	// supersede never supersedes, and the declined memory never remembers. Every
	// one of those fails SILENTLY, as a control that quietly does nothing.
	// FOR UPDATE, so finding the row and re-pointing it below are one act. The
	// identity lock above serializes STAGERS, and a decision takes neither — so
	// without it a human can settle this proposal in the gap, and the join then
	// hands back a decided row while rebundleJoinedInTx moves that settled
	// history into the fresh act's bundle. Under the lock the predicate is
	// re-evaluated, so a settled row is simply not found and the re-proposal
	// creates the live member it meant to.
	//
	// Scoped to the staging member for a shape whose proposal is one member's
	// (stagingsubject.go): without it two colleagues staging a byte-identical
	// payload produce ONE row, owned by whoever staged first — so the second
	// member's proposal is invisible to them and undecidable by them, for a
	// kind whose own gate says a row belongs to one contact.
	joinArgs := []any{in.Kind, nullUUID(in.TargetID), in.DiffHash}
	err = tx.QueryRow(ctx, `SELECT id FROM approval
			WHERE kind = $1 AND target_entity_id IS NOT DISTINCT FROM $2 AND diff_hash = $3
			  AND status = 'pending' AND expires_at > now()`+
		subjectScope(in, stager, &joinArgs)+`
			ORDER BY created_at DESC LIMIT 1 FOR UPDATE`, joinArgs...).Scan(&id)
	switch {
	case err == nil:
		stale, err := s.withdrawStalePendingInTx(ctx, tx, id)
		if err != nil {
			return ids.ApprovalID{}, err
		}
		if stale {
			id, err = s.insertProposalInTx(ctx, tx, in)
			if err != nil {
				return ids.ApprovalID{}, err
			}
		}
		if err := s.rebundleJoinedInTx(ctx, tx, in, id); err != nil {
			return ids.ApprovalID{}, err
		}
	case errors.Is(err, pgx.ErrNoRows):
		if id, err = s.insertProposalInTx(ctx, tx, in); err != nil {
			return ids.ApprovalID{}, err
		}
	default:
		return ids.ApprovalID{}, fmt.Errorf("find pending approval identity: %w", err)
	}
	if len(in.Identity) > 0 {
		if err := s.supersedePendingInTx(ctx, tx, in, id); err != nil {
			return ids.ApprovalID{}, err
		}
	}
	return id, nil
}

// rebundleJoinedInTx moves a JOINED proposal onto the bundle of the act that
// just re-proposed it, so a bundle always holds exactly what its act proposed.
//
// Without this, re-proposing is where a bundle silently loses members. A site
// read stages five proposals under bundle B1; a second read of the same site
// re-proposes all five, four of which join B1's still-pending rows while one is
// new — so B2 holds ONE member, and a human (or the D3 agent that returned the
// bundle id) reviewing "what this read proposed" reviews a fifth of it, with
// nothing anywhere saying four are missing.
//
// Moving the row costs nothing it was carrying: the diff hash, the version pin,
// the expiry and the pending verdict are all untouched, and the emptied bundle
// was only ever a grouping over rows that are still in the inbox.
//
// Audited but deliberately event-free, for the reason supersedePendingInTx
// states below: the closed event catalog (contract-first, P3) defines no
// approval-rebundled type, and the inbox is pull-based — every surface reads
// bundle_id off the row itself, so there is no consumer holding a membership a
// missing event could leave stale. The audit row carries the move.
//
// A staging with NO bundle never clears one: an unbundled act joining a bundled
// proposal has no claim to orphan it from the act that did group it.
func (s *Service) rebundleJoinedInTx(ctx context.Context, tx pgx.Tx, in StageInput, joined ids.ApprovalID) error {
	if in.BundleID.IsZero() {
		return nil
	}
	// The bundle it is LEAVING comes back with the write, read in the same
	// statement's snapshot: a proposal that moves between two acts moves from a
	// real bundle, and an audit row that recorded the move as though it came
	// from nowhere would lose the one thing the move is about. No second read
	// and no second lock — a SELECT beside the UPDATE could observe a bundle
	// the UPDATE then did not move from.
	var was *ids.UUID
	err := tx.QueryRow(ctx, `
		WITH prior AS (SELECT bundle_id FROM approval WHERE id = $1)
		UPDATE approval SET bundle_id = $2
		  FROM prior
		 WHERE approval.id = $1 AND approval.bundle_id IS DISTINCT FROM $2
		RETURNING prior.bundle_id`,
		joined, in.BundleID).Scan(&was)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil // already this act's bundle — the re-proposal changed nothing
	}
	if err != nil {
		return fmt.Errorf("rebundle joined approval: %w", err)
	}
	if _, err := storekit.AuditWithEvidence(ctx, tx, "update", entityApproval, joined.UUID,
		map[string]any{approvalKeyBundle: was},
		map[string]any{approvalKeyBundle: in.BundleID},
		map[string]any{approvalKeyKind: in.Kind}); err != nil {
		return fmt.Errorf("audit rebundled approval: %w", err)
	}
	return nil
}

// supersedePendingInTx withdraws every OTHER live pending proposal of the same
// kind+target carrying the same logical identity. Withdrawal is forced expiry,
// audited but deliberately event-free: the closed event catalog (contract-first,
// P3) defines no approval-withdrawn type, and the pull-based inbox reads the row
// as expired on every surface (effectiveStatus, decide, redeem). The status
// CHECK and the public ApprovalStatus enum stay closed; the audit row carries
// the why and the survivor.
//
// The terminal status is WRITTEN, not derived, for the reason WithdrawInTx
// states: the expiry sweep publishes approval.decided/expired for the rows it
// finds, so a superseded row left 'pending' with a past window would be
// announced minutes later as a question nobody answered — when in fact a newer
// proposal replaced it.
func (s *Service) supersedePendingInTx(ctx context.Context, tx pgx.Tx, in StageInput, survivor ids.ApprovalID) error {
	p, ok := principal.Actor(ctx)
	if !ok {
		return errors.New("crmapprovals: no actor bound to context")
	}
	// Locked first, in the canonical order, and only then written by id. An
	// UPDATE takes its row locks in whatever order the scan hands rows over,
	// which is nobody's order in particular — and a bundle decision walking the
	// same rows in (created_at, id) is precisely the transaction on the other
	// side of that. See lockOrder.
	superseded, err := lockPendingUnderIdentity(ctx, tx, in, p, survivor)
	if err != nil {
		return err
	}
	if len(superseded) == 0 {
		return nil
	}
	// Backdating a full day (not a second) keeps the row expired under the
	// APP clock too: effectiveStatus judges expiry with the service clock,
	// which may trail the database by ordinary NTP skew — never by a day.
	// Terminal for the reason WithdrawInTx is: a superseded row that stays
	// 'pending' with a past window is still a sweep candidate, and the sweep
	// would record it as unactioned when in fact a newer proposal replaced it.
	if _, err := tx.Exec(ctx,
		`UPDATE approval SET expires_at = now() - interval '1 day', status = 'expired'
		  WHERE id = ANY($1)`,
		superseded); err != nil {
		return fmt.Errorf("supersede pending approvals: %w", err)
	}
	if err := clearExpiredCards(ctx, tx, superseded); err != nil {
		return err
	}
	for _, old := range superseded {
		if _, err := storekit.AuditWithEvidence(ctx, tx, "update", entityApproval, old,
			map[string]any{approvalKeyStatus: StatusPending},
			map[string]any{approvalKeyStatus: StatusExpired},
			map[string]any{approvalKeyKind: in.Kind, "superseded_by": survivor.UUID}); err != nil {
			return fmt.Errorf("audit superseded approval: %w", err)
		}
	}
	return nil
}

// lockPendingUnderIdentity locks, in the canonical order, every OTHER live
// pending proposal of this kind and target carrying this logical identity —
// the set supersession is about to withdraw.
//
// Split from the write because the order is the point: the predicate is the
// one that used to sit on the UPDATE itself, and reading it under lockOrder
// first is what stops this transaction taking those locks in scan order.
func lockPendingUnderIdentity(
	ctx context.Context, tx pgx.Tx, in StageInput, p principal.Principal, survivor ids.ApprovalID,
) ([]ids.UUID, error) {
	// Scoped to the staging member for a shape whose proposal is one member's
	// (stagingsubject.go): the identity is a logical key the CALLER built, and
	// two members' identities colliding would expire a colleague's pending row.
	args := []any{in.Kind, nullUUID(in.TargetID), survivor, in.Identity}
	rows, err := tx.Query(ctx, `
		SELECT id FROM approval
		 WHERE kind = $1 AND target_entity_id IS NOT DISTINCT FROM $2
		   AND status = 'pending' AND expires_at > now()
		   AND id <> $3 AND proposed_change @> $4`+
		subjectScope(in, p, &args)+`
		 `+lockOrder+`
		 FOR UPDATE`, args...)
	if err != nil {
		return nil, fmt.Errorf("lock the proposals this one supersedes: %w", err)
	}
	superseded, err := pgx.CollectRows(rows, pgx.RowTo[ids.UUID])
	if err != nil {
		return nil, fmt.Errorf("collect superseded approvals: %w", err)
	}
	return superseded, nil
}

// StageInTx records a proposal through a caller-owned transaction. Compose
// uses it when another module's state transition creates the target the
// proposal refers to, so the target and its separately governed follow-up
// proposals cannot commit only halfway.
//
// It always CREATES a row. A caller that means to join a live identical
// proposal or supersede a stale one under a logical identity wants
// StageOrJoinPendingInTx instead, and is refused here rather than quietly
// getting neither: an inert Identity looks exactly like a working one until
// duplicate questions pile up in somebody's inbox weeks later.
func (s *Service) StageInTx(ctx context.Context, tx pgx.Tx, in StageInput) (ids.ApprovalID, error) {
	if len(in.Identity) > 0 || in.JoinPending {
		return ids.ApprovalID{}, errors.New(
			"crmapprovals: StageInTx always creates a row — use StageOrJoinPendingInTx to join or supersede")
	}
	if err := stagerIsAttributable(ctx, in); err != nil {
		return ids.ApprovalID{}, err
	}
	return s.insertProposalInTx(ctx, tx, in)
}

// insertProposalInTx is the raw insert every staging path lands on, whether it
// arrived by joining, superseding, or straight creation.
func (s *Service) insertProposalInTx(ctx context.Context, tx pgx.Tx, in StageInput) (ids.ApprovalID, error) {
	p, ok := principal.Actor(ctx)
	if !ok {
		return ids.ApprovalID{}, errors.New("crmapprovals: no actor bound to context")
	}
	// The summary is prose, and several stagers build it out of record text
	// the agent or an inbound sender could have written. Sanitizing at the
	// one place every staging passes through means no stager can bypass it.
	in = prepareSystemSummary(ctx, in)
	if err := requireKnownTargetType("target type", in.TargetType); err != nil {
		return ids.ApprovalID{}, err
	}
	if err := requireKnownTargetType("co-target type", in.CoTargetType); err != nil {
		return ids.ApprovalID{}, err
	}

	summaryParts, err := marshalSystemSummary(ctx, in)
	if err != nil {
		return ids.ApprovalID{}, err
	}
	pins, err := s.resolveStagingPins(ctx, tx, in)
	if err != nil {
		return ids.ApprovalID{}, err
	}
	in.TargetVersion = pins.target
	decider, err := resolveDecider(ctx, tx, p, in)
	if err != nil {
		return ids.ApprovalID{}, err
	}
	id := ids.New[ids.ApprovalKind]()
	evidence, err := marshalEvidence(in.Evidence)
	if err != nil {
		return ids.ApprovalID{}, err
	}
	// The TTL is a DELAY the database applies to its own clock, and the stored
	// deadline comes back out. Every reader of this column — effectiveStatus,
	// the decide path, the expiry sweep — compares it against Postgres now(),
	// so a deadline bound from the app process is a cross-clock comparison, and
	// an approval that outlives or predeceases its stated window is an
	// authorization decision rather than a pacing one.
	//
	// RETURNING is what keeps the emitted payload honest, and it is the reason
	// one clock is now enough. The event carries expires_at and it has to be
	// the value the row actually holds; computing the same instant a second
	// time in Go is what let the two drift apart before.
	var expiresAt time.Time
	if err := tx.QueryRow(ctx,
		`INSERT INTO approval (id, kind, proposed_by, on_behalf_of, passport_id, staged_by_connection,
			                       target_entity_type, target_entity_id, target_version,
			                       co_target_entity_type, co_target_entity_id, co_target_version,
			                       target_label, summary, proposed_change, diff_hash, expires_at,
			                       bundle_id, evidence, requested_decider_id, requested_decider_source,
			                       staged_in_conversation_of, context_digest, summary_parts)
			 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16,
			         now() + $17::interval, $18, $19, $20, $21, $22, $23, $24)
			 RETURNING expires_at`,
		id, in.Kind, p.ID, nullUUID(p.OnBehalfOf), nullUUID(p.PassportID), nullUUID(p.ConnectionID),
		optional.NonEmpty(in.TargetType), nullUUID(in.TargetID), in.TargetVersion,
		optional.NonEmpty(in.CoTargetType), nullUUID(in.CoTargetID), pins.coTarget,
		stagedTargetLabel(ctx, tx, in),
		optional.NonEmpty(in.Summary), in.ProposedChange, in.DiffHash, ttlFor(in.Kind, in.TTL).String(),
		nullUUID(in.BundleID), evidence, decider.member, string(decider.source),
		nullUUID(principal.ConversationUser(ctx, p)), optional.NonEmpty(pins.context), summaryParts).Scan(&expiresAt); err != nil {
		return ids.ApprovalID{}, err
	}
	expiresAt = expiresAt.UTC()
	auditID, err := storekit.AuditWithEvidence(ctx, tx, "create", entityApproval, id.UUID,
		nil,
		map[string]any{approvalKeyStatus: StatusPending},
		createdEvidence(in))
	if err != nil {
		return ids.ApprovalID{}, err
	}
	requested := eventsapi.PublicEventApprovalRequested{
		Kind:             in.Kind,
		Summary:          requestedSummary(in),
		TargetEntityType: in.TargetType,
		TargetEntityId:   optionalTargetID(in.TargetID),
		ExpiresAt:        expiresAt,
	}
	if err := storekit.EmitEvent(ctx, tx, auditID, id.UUID, requested); err != nil {
		return ids.ApprovalID{}, err
	}
	for _, announce := range in.Announce {
		// An announced event is an approval-scoped echo, so its payload must
		// already be about an approval. A nil payload would panic on
		// EventType(), and one about anything else would be misrouted at
		// fan-out — so refuse both rather than emit an unroutable envelope.
		// The subject is the payload's own; nothing here overrides it, which is
		// why an announced event lands under the same entity type a subscriber
		// filtering on approvals already asks for.
		if announce.Payload == nil {
			return ids.ApprovalID{}, errors.New("crmapprovals: announced event has no payload")
		}
		if entityType := announce.Payload.EntityType(); entityType != entityApproval {
			return ids.ApprovalID{}, fmt.Errorf("crmapprovals: announced event payload has entity type %q, want approval", entityType)
		}
		if err := storekit.EmitEvent(ctx, tx, auditID, id.UUID, announce.Payload); err != nil {
			return ids.ApprovalID{}, err
		}
	}
	return id, nil
}

// optionalTargetID converts the staging's polymorphic target id to the
// public payload's optional wire type — nil for the zero id (a staging
// with no single target row), never the zero UUID rendered as a value.
func optionalTargetID(id ids.UUID) *openapi_types.UUID {
	if id.IsZero() {
		return nil
	}
	v := openapi_types.UUID(id)
	return &v
}
