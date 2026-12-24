// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// The decision-authority predicate: who may see and decide a staged
// approval. One predicate (decidable) backs List, Get and Decide alike
// (C3/ADR-0036) — what you cannot see you cannot decide. Its target half —
// whether the record a staged row points at is one this human may see — is
// targetvisibility.go.

package approvals

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/approvalsubject"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

const objectUserAdmin = "user_admin"

// kindArchiveRecord is the staged archive of one record.
const kindArchiveRecord = "archive_record"

// objectActivity is the RBAC object every timeline write is governed by, spelled
// once: three staged kinds and the target-visibility switch below all name it,
// and a typo in any of them would silently ask for a grant nobody holds.
const objectActivity = "activity"

// targetImportRun is the staged target a migrate-in commit names, and the RBAC
// object the migration module admits on (migration.ImportRunObject). One word
// for both, spelled here rather than imported: approvals may not import a
// module it governs.
const targetImportRun = "import_run"

// KindImportCommit is the approval a migrate-in commit stages. The kind IS the
// tool verb, which is how every other confirm-first verb is keyed here.
const KindImportCommit = "commit_import"

// DecisionGrant is one RBAC pair approving a staged kind requires. Named
// rather than anonymous because the derivation below appends to the set and the
// composition layer's satisfiability gate reads the objects back out of it.
type DecisionGrant struct {
	Object string
	Action principal.Action
}

// kindLinkedInMatch is the staged kind for "this imported connection is this
// contact". This module makes two separate statements about it — the grants
// deciding it needs, and that it declines the version pin — and a typo across
// them would leave the kind half-governed with nothing saying so. Compose owns
// the registration spelling; the compose-side waiver fitness tests bind the two
// together.
//
// It is NOT narrowed to one seat. The proposal's subject is a contact the
// decider can already read, so who may decide it is the inbox's ordinary rule:
// the grant below, and visibility of that contact.
const kindLinkedInMatch = "linkedin_match"

// kindHeldDraft is an automation-composed reply held for the rep it was written
// for. Named rather than spelled: this module makes three separate statements
// about it — the grants deciding it needs, that approving it SENDS, and what
// the release files the message under — and a typo across them would leave the
// kind half-governed with nothing saying so.
const kindHeldDraft = "held_draft"

// kindDealFollowUp is the nightly reconciliation's "this conversation left no
// next step" card, and kindCommitmentTask a promise one of our users made in a
// captured conversation. Named rather than spelled: this module makes
// three separate statements about each — the grants deciding it needs, that the
// rep it was staged for decides it alone, and what filing it means — and a typo
// across them would leave the kind half-governed with nothing saying so.
const (
	kindDealFollowUp      = "deal_follow_up"
	kindDealProposalStage = "deal_proposal_stage"
	kindDealChange        = "deal_change_proposal"
	kindCommitmentTask    = approvalsubject.KindCommitmentTask
	// kindTranscriptProposal is retired: nothing stages it and no effect
	// applies it. It stays governed so the cards already decided under it stay
	// readable to whoever decided them.
	kindTranscriptProposal = "transcript_proposal"
)

// retiredKinds are governed for reading and refused for approving: see
// kindTranscriptProposal.
var retiredKinds = map[string]bool{
	kindTranscriptProposal: true, kindCommunicationReview: true, retiredStageCardKind: true,
}

// KindScheduledSendHeld is the card a stopped scheduled message raises for the
// rep who scheduled it (ADR-0104 §5). Exported because compose stages it and
// registers both its effects: the message lives in activities and the inbox
// lives here, so the edge is injected there and both halves name one kind.
const KindScheduledSendHeld = "scheduled_send_held"

// kindCommunicationReview is retired: it asked a colleague to decide a refused
// send, and nothing stages or applies it now. It stays governed so the cards
// already decided under it stay readable.
const kindCommunicationReview = "communication_review"

// objectCommunicationException is the RBAC object directing a send answers to,
// spelled here as identity's policy spells it.
const objectCommunicationException = "communication_exception"

// decisionGrants maps each stageable kind onto the RBAC its effect needs given
// the KIND ALONE; approving requires every one of them. A kind whose grant also
// depends on what the staging points at carries that half in
// targetResolvedGrants, and approving then requires the UNION — no kind needs
// both today, and decisionGrantsFor combines them so one that grows a second half
// gains authority rather than silently losing the first.
var decisionGrants = map[string][]DecisionGrant{
	"merge_members": {{objectUserAdmin, principal.ActionDelete}},
	// A held message asks its rep to try again or give up. Both answers move the
	// message's own state — reschedule and cancel — which the store gates on
	// activity.UPDATE, so that is what deciding requires. It is the effects'
	// grant rather than the send's, because a gate that admitted a decision its
	// effect then refuses would commit the decision and fail the work: the card
	// gone, the message still held. selfOnlyKinds narrows it from "anyone
	// holding that grant" to the one contact whose message it is.
	KindScheduledSendHeld: {{objectActivity, principal.ActionUpdate}},
	// Committing an import writes the estate in bulk, so deciding one requires
	// the same grant creating a run does. It is the CREATE grant rather than an
	// update: an import creates records, and the contact releasing it is
	// authorising those creations, not editing a run.
	KindImportCommit: {{targetImportRun, principal.ActionCreate}},
	// A step-up requires NO object grant, and the empty slice is the decision
	// rather than an omission. Releasing a volume window touches no record: it
	// does not widen what the agent may read, only how much of what it may
	// already read it may be handed. There is no object to name, and naming one
	// would be a fiction that decided the wrong question — a human holding
	// deal.update is not thereby the contact who lent this passport.
	//
	// What bounds it instead is selfOnlyKinds below: the lender, and nobody
	// else. Without that entry this empty set would make a step-up decidable by
	// everyone, which is the failure decisionGrantsFor's own comment names — so
	// the two entries are one decision and TestAStepUpIsDecidedByTheLenderAlone
	// holds them together.
	KindVolumeRelease: {},
	// Retired; read only, see kindCommunicationReview. Reading one takes the
	// grant directing a send takes, as deciding one did.
	kindCommunicationReview: {{objectCommunicationException, principal.ActionCreate}},

	"advance_deal": {{tableDeal, principal.ActionUpdate}},
	// progress_deal is advance_deal plus a timeline note; the gated effect
	// is the deal move, so deciding it needs the same grant.
	"progress_deal": {{tableDeal, principal.ActionUpdate}},
	"promote_lead":  {{tableLead, principal.ActionUpdate}, {tableContact, principal.ActionCreate}},
	// Disqualifying retires the lead in place, and the store gates it on
	// `lead:delete` (contacts/lead.go DisqualifyLead) as the REST twin's DELETE
	// implies. Deciding takes the grant PERFORMING it takes: anything less and
	// the confirm-first control point sits with someone who could not do the
	// thing they are releasing.
	"disqualify_lead": {{tableLead, principal.ActionDelete}},
	// Reversal spends the writer's lead and contact update grants, including when
	// it archives a contact created by the promotion.
	"demote_lead": {{tableLead, principal.ActionUpdate}, {tableContact, principal.ActionUpdate}},
	// A tag merge releases the source's NAME and no later act restores it, which
	// is why it confirms where a record merge does not: mergeContact archives the
	// source with `merged_into_id` and audit walks it back, and a tag keeps no
	// such pointer. The store gates it on `tag.update` (collections/tagvocab.go
	// MergeTags), so deciding takes that grant, for disqualify_lead's reason.
	"merge_tags": {{targetTag, principal.ActionUpdate}},
	// A set-up writes the partner row and adds `partner` to the company's
	// relationship types (contacts/partner.go UpsertPartner). It carries no
	// margin tier, so it takes the company grant alone, and so does deciding it.
	"set_up_partner": {{tableCompany, principal.ActionUpdate}},
	// Retiring a word is gated on `tag.delete` (collections/tags.go ArchiveTag),
	// so a floored archive is decided on that grant.
	"archive_tag": {{targetTag, principal.ActionDelete}},
	// A phase transition writes the project row and one phase-history row in
	// one transaction (deals/project_advance.go); the gated effect is the
	// project move, so the approver needs the project's update grant.
	"advance_project_phase": {{tableProject, principal.ActionUpdate}},
	// A send is an activity write plus consent enforcement at redemption
	// time; the approver needs the write grant, the consent gate runs in
	// the handler regardless of who approved.
	"send_email": sendShapedGrants,
	// send_company_email is the same send from the other origin (ADR-0087 §6):
	// it starts a conversation instead of continuing one, and the effect it
	// stages is the identical activity write. The records the message is filed
	// under are named rather than inherited, and those are row-scope probed at
	// staging and again at insert — they are a question about the STAGER's
	// reach, not about the approver's, so they add nothing here. Governed
	// identically to the reply means exactly this grant and no other.
	"send_company_email": sendShapedGrants,
	// send_message is the same effect on a messaging channel: an activity
	// write, with the consent gate running in the handler whoever approved it.
	"send_message":   sendShapedGrants,
	"book_meeting":   {{objectActivity, principal.ActionCreate}},
	"invite_meeting": {{objectActivity, principal.ActionCreate}},
	// A relink moves an activity onto another record, which the store gates on
	// activity.UPDATE — an association change, not a re-capture. It reaches a
	// human at all only for one destination: filing under a PROJECT classifies
	// the correspondence as a Handelsbrief, and only the undo of a project
	// filing lifts that classification — relinking away does not. A card for a
	// single relink is therefore the six-year decision rather than an ordinary
	// move.
	//
	// The grant is the one PERFORMING it takes, for the reason disqualify_lead
	// states: anything less puts the control point with somebody who could not
	// do the thing they are releasing.
	"relink_activity": {{objectActivity, principal.ActionUpdate}},
	// The thread and named-set forms are the same decision at scale — every
	// row they move is gated on activity.UPDATE in the store — so deciding
	// them takes the same grant.
	"relink_thread":     {{objectActivity, principal.ActionUpdate}},
	"relink_activities": {{objectActivity, principal.ActionUpdate}},
	// Accepting a cold-start read-back writes enrichment fields onto an
	// company; "enrich" is the same effect staged through the
	// transport gate by an agent caller.
	"coldstart": {{tableCompany, principal.ActionUpdate}},
	"enrich":    {{tableCompany, principal.ActionUpdate}},
	// A rate refresh proposes an effective-dated row on a workspace-shared price
	// sheet, and deciding it requires BOTH write verbs on that sheet.
	//
	// The release is an upsert and which half it will be is not knowable when the
	// decision is made. The apply runs as the system principal, so the store's
	// in-transaction check never fires here; this is the only grant standing
	// between an approver and the row the release replaces.
	//
	// Either verb alone would authorize the operation it does not name — a
	// create-only approver releasing an overwrite. Requiring both is the
	// conservative reading: approve an upsert only if you could have performed
	// either half. Every seeded role holding one holds the other, so this
	// constrains edited roles only.
	"fx_rate_proposal": {
		{targetFxRate, principal.ActionCreate},
		{targetFxRate, principal.ActionUpdate},
	},
	// A deep site read writes profile fields and facts onto the target company.
	"deepread": {{tableCompany, principal.ActionUpdate}},
	// Accepting a site_lead proposal (a published contact from a deep read's
	// team page) captures them as a LEAD through the capture sink — the
	// effect is a lead create, so deciding it needs that grant.
	"site_lead": {{tableLead, principal.ActionCreate}},
	// Approving a LinkedIn match links an imported connection to a contact and
	// writes that contact's LinkedIn address — a contact write, so deciding it
	// needs the grant the write itself takes.
	kindLinkedInMatch: {{tableContact, principal.ActionUpdate}},
	// Accepting a capture_counterparty proposal (ADR-0072/A118: a first-time
	// sender the verdict engine could not judge) creates the contact and, unless
	// the domain is free-mail, the company behind them — so deciding it
	// needs both create grants, exactly as if the approver had typed them in.
	approvalsubject.KindCounterparty: {{tableContact, principal.ActionCreate}, {tableCompany, principal.ActionCreate}},
	// A contact_share request takes the grant the Share button itself requires.
	approvalsubject.KindContactShare: {{tableContact, principal.ActionUpdate}},
	// Answering a due-date question writes the date onto the captured task.
	approvalsubject.KindTaskDueDate: {{objectActivity, principal.ActionUpdate}},
	// Accepting an employer change starts the new employment and ends the old one.
	approvalsubject.KindEmployerChange: {{tableContact, principal.ActionUpdate}, {targetRelationship, principal.ActionCreate}, {targetRelationship, principal.ActionUpdate}},
	// The card decides nothing; a seat needs the grants the review's own answer takes.
	approvalsubject.KindLegalReviewRequest: legalReviewGrants(),
	// Accepting a vcard_create proposal (an imported card the dedupe pass
	// refused to create beside its near-match) creates the contact; when the
	// card names an employer, also the employment edge (relationship create
	// plus the contact-anchor update that edge takes), and when nobody holds
	// that employer yet, the company behind them. Deciding needs every
	// grant the release can spend, exactly as if the approver had typed the
	// card in — a shorter list would show the card to an approver whose
	// approval then fails partway.
	KindVCardCreate: {
		{tableContact, principal.ActionCreate},
		{tableContact, principal.ActionUpdate},
		{tableCompany, principal.ActionCreate},
		{targetRelationship, principal.ActionCreate},
	},
	// Accepting a company_name_promotion proposal (PO-F-2a: one employee's
	// signature naming their company, with nothing corroborating it) renames
	// the company — the same update authority the name editor needs.
	kindCompanyNamePromotion: {{tableCompany, principal.ActionUpdate}},
	// Accepting a lifecycle_change proposal (the account-intelligence arc: the
	// correspondence says the contract ended while the record still reads as
	// live) moves the account's stage — the same update authority the header's
	// own stage picker needs.
	//
	// It also carries the signal's own summary in its payload and settles that
	// signal on accept, so it needs the signal grant too. Without it an
	// company editor could read model-derived correspondence and close a
	// signal they have no standing to see — the ordinary triage path takes
	// signal:update and EnsureSignalVisible for exactly that reason.
	kindLifecycleChange: {{tableCompany, principal.ActionUpdate}, {targetSignal, principal.ActionUpdate}},
	// Confirming a nightly close-date correction (formulas §11 🟡 tier)
	// releases an expected_close_date write onto the deal.
	closeDateCorrectionKind: {{tableDeal, principal.ActionUpdate}},
	// Accepting writes the deal's amount or moves its stage, the writes the deal
	// editor and advance_deal take.
	kindDealChange: {{tableDeal, principal.ActionUpdate}},
	// Accepting moves the deal forward, the write advance_deal takes.
	kindDealProposalStage: {{tableDeal, principal.ActionUpdate}},
	// Confirming an overnight follow-up proposal (features/07 §8a) creates
	// the drafted task activity; the target deal's visibility gates who
	// may see and decide it (targetVisible), the create grant gates the
	// write the confirm performs.
	kindDealFollowUp: {{objectActivity, principal.ActionCreate}},
	// Confirming a promise read out of a conversation creates the task it
	// proposed, and points the claim on the customer's record at that task —
	// so the decider must be able to do both by hand.
	kindCommitmentTask: {{objectActivity, principal.ActionCreate}, {tableContact, principal.ActionUpdate}},
	// Retired; read only, see kindTranscriptProposal.
	kindTranscriptProposal: {{objectActivity, principal.ActionCreate}},
	// Retired; read only, and a waiting card can still be rejected. Reading one
	// takes the grant moving the deal took.
	retiredStageCardKind: {{tableDeal, principal.ActionUpdate}},
	// A proposed stage move is decided by whoever may MOVE the deal. Approving
	// it performs the advance, so read is not enough: somebody who can see a
	// deal but not steer it must not be able to release a move they could not
	// have made by hand.
	// An automation's request_approval stages under emit_flow_event, and that
	// action IS the confirm-first act: approving it performs no downstream
	// write, it finishes the asking. The grant is the one the action catalog
	// already pins for request_approval (PermissionPinned activity:create,
	// automation/catalog_actions.go) — the same "create something for a human
	// to act on" shape send_email, book_meeting and deal_follow_up carry, which
	// is the precedent that catalog entry cites by name.
	//
	// Not an empty set, which would make it decidable by everyone: the
	// automation's owner needed activity:create to raise the card, and somebody
	// who could not have raised it must not be the one who answers it.
	"emit_flow_event": {{objectActivity, principal.ActionCreate}},
	// Releasing a held draft SENDS it, so the approver needs exactly what
	// sending takes — the same grant send_email carries, for the same reason.
	// The consent gate runs inside the release whoever approved it, and the
	// seat check runs on the decision, so this grant is the object half only.
	// Deliberately identical to send_email rather than lighter: a draft an
	// automation composed is still a message this human is putting their name
	// on, and "an automation wrote it" is not a reason to release it on
	// weaker authority than typing it would have taken.
	kindHeldDraft: sendShapedGrants,
}

// targetResolvedGrants are the kinds whose decision grant is not fixed by the
// kind but read off the staged target's own entity type, mapped to the action
// the release performs on it:
//
//   - archive_record deletes the target.
//   - merge_records rewrites where records point, and the store maps the merge
//     verb to update.
//   - update_record releases a field patch (human-edit precedence,
//     interfaces.md §2.1) — the grant the patch itself would need.
//   - create_record releases a new record of the type (a 🟡 create staged at the
//     transport gate, e.g. createCustomField).
//
// ONE table, because two readers derive from it: requireDecisionGrants enforces
// the pair against a principal, and DecisionGrantObjects reports the objects to
// the composition layer's satisfiability gate. A second copy would let that gate
// certify a route whose real decision demands a different object.
var targetResolvedGrants = map[string]principal.Action{
	// A reassignment at scale (AUTO-T07's 🟡 branch) writes owner_id onto
	// whatever the firing named, so the grant is resolved from the target the
	// way the action catalog resolves it: PermissionTargetScoped with verb
	// update (automation/catalog_actions.go). Pinning it to one object would
	// gate the wrong entity every time the trigger fired on another.
	//
	// It releases the same write the 🟢 branch performs, against the same record
	// through the same provider, so deciding it takes exactly the authority
	// performing it takes — the rule disqualify_lead states above. (What the
	// release adds beyond that write — its own provenance and the redeemed
	// version pin — is enumerated in compose/assignownerrelease.go and changes
	// nothing about the grant.)
	"assign_owner":    principal.ActionUpdate,
	kindArchiveRecord: principal.ActionDelete,
	"merge_records":   principal.ActionUpdate,
	"update_record":   principal.ActionUpdate,
	"create_record":   principal.ActionCreate,
	// A part is written on the record it hangs off (an offer, a company, a
	// project). Its store gates the write on that record's update grant.
	"change_record_parts": principal.ActionUpdate,
	// Accepting a transfer changes the record's owner. Approving edit access
	// shares the record, which takes its update grant as Share does.
	approvalsubject.KindOwnershipTransfer: principal.ActionUpdate, approvalsubject.KindEditAccess: principal.ActionUpdate, approvalsubject.KindMailShare: principal.ActionUpdate,
}

// PendingDecidableBy rechecks current state and authority because a notification event may be stale.
// Missing and inaccessible decisions both return false, so fan-out reveals neither.
func (s *Service) PendingDecidableBy(ctx context.Context, id ids.ApprovalID) (bool, error) {
	var could bool
	err := s.db.Tx(ctx, func(tx pgx.Tx) error {
		var err error
		could, err = s.pendingDecidable(ctx, tx, id)
		return err
	})
	return could, err
}

func (s *Service) pendingDecidable(ctx context.Context, tx pgx.Tx, id ids.ApprovalID) (bool, error) {
	return s.pendingDecidableInScope(ctx, tx, id, ListInput{})
}

func (s *Service) pendingDecidableInScope(ctx context.Context, tx pgx.Tx, id ids.ApprovalID, scope ListInput) (bool, error) {
	return pendingDecidableInScopeAt(ctx, tx, id, scope, s.now())
}

func pendingDecidableInScopeAt(ctx context.Context, tx pgx.Tx, id ids.ApprovalID, scope ListInput, now time.Time) (bool, error) {
	if err := actingForAHuman(ctx); err != nil {
		return false, err
	}
	p, _ := principal.Actor(ctx)
	a, err := get(ctx, tx, id)
	if errors.Is(err, apperrors.ErrNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	eligible, err := pendingEligible(ctx, tx, p, scope, now)([]row{a})
	if err != nil {
		return false, err
	}
	return eligible[0], nil
}

func requireDecisionGrants(p principal.Principal, a row) error {
	checks, err := decisionChecksFor(a)
	if err != nil {
		return err
	}
	for _, check := range checks {
		if !check.HeldBy(p) {
			return fmt.Errorf("approving %s needs %s: %w", a.Kind, check, apperrors.ErrPermissionDenied)
		}
	}
	return nil
}

// decisionChecksFor lists the grant checks approving a row needs. Each is
// admitted by the actions decisionActions names.
func decisionChecksFor(a row) ([]auth.Check, error) {
	grants, err := decisionGrantsFor(a.Kind, a.TargetType)
	if err != nil {
		return nil, err
	}
	checks := make([]auth.Check, 0, len(grants))
	for _, grant := range grants {
		checks = append(checks, auth.Check{Object: grant.Object, Actions: decisionActions(a.Kind, grant)})
	}
	return checks, nil
}

// decisionGrantsFor derives every grant approving this staging requires: the
// kind's own, plus — for the kinds whose authority is the target's entity type —
// that type's. An unmapped kind, and a target-resolved kind staged with no
// target type, both error: neither can be decided by anyone, and answering an
// empty grant set for either would make them decidable by everyone.
func decisionGrantsFor(kind string, targetType *string) ([]DecisionGrant, error) {
	fixed, hasFixed := decisionGrants[kind]
	action, resolvedFromTarget := targetResolvedGrants[kind]
	if !hasFixed && !resolvedFromTarget {
		// A verb a composed extension set registered at boot (extensionkinds.go).
		// Its grant is the one the operation itself gates on, which is the same
		// rule every entry above follows: deciding takes the grant performing
		// it takes. Consulted only AFTER the static maps, so a unit can never
		// answer for a core kind.
		if ext, registered := RegisteredExtensionKind(kind); registered {
			return []DecisionGrant{{ext.RbacObject, ext.RbacAction}}, nil
		}
		return nil, fmt.Errorf("crmapprovals: kind %q has no decision-grant mapping", kind)
	}
	if !resolvedFromTarget {
		return fixed, nil
	}
	if targetType == nil {
		return nil, fmt.Errorf("crmapprovals: %s staged without a target type", kind)
	}
	// Cloned, not appended in place: fixed is the map's own slice, and appending
	// into its spare capacity would rewrite what the next caller reads.
	return append(slices.Clone(fixed), DecisionGrant{*targetType, action}), nil
}

// DecisionGrants exposes the same requirements staging and decisions enforce.
func DecisionGrants(kind, targetType string) ([]DecisionGrant, error) {
	grants, err := decisionGrantsFor(kind, &targetType)
	return slices.Clone(grants), err
}

// DecisionGrantObjects reports the RBAC objects approving a staging of this kind
// against this target type requires.
//
// Exported for the composition layer's decidability gate, which has to prove
// more than that the staged target has a visibility rule: the derived grants must
// also be SATISFIABLE. An object outside the vocabulary a role document may name
// is allowed by no principal that can exist, so a staged row demanding it is
// permanently undecidable — the same dead row as a missing visibility rule,
// reached from the authority side. This package cannot ask identity for that
// vocabulary itself (a module never imports a sibling), so it answers what it
// demands and the composition layer, which imports both, checks it.
func DecisionGrantObjects(kind, targetType string) ([]string, error) {
	grants, err := decisionGrantsFor(kind, &targetType)
	if err != nil {
		return nil, err
	}
	objects := make([]string, 0, len(grants))
	for _, g := range grants {
		objects = append(objects, g.Object)
	}
	return objects, nil
}
