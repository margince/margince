// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

// The timeline's polymorphic link rows: what an activity is filed under, and
// the rules every writer of one meets — the vocabulary it may name, the bound
// on how many, and the row-scope check on each. Split from activity.go because
// a link is its own concept: a send, a booking, a logged note and a captured
// message all reach this and share little else.

import (
	"cmp"
	"context"
	"fmt"
	"slices"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/corefeatures"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// ActivityLinkInput ties one activity to one record. Which record types are
// admitted is linkTargets' answer, not a list restated here.
type ActivityLinkInput struct {
	EntityType string // one of linkTargets (activity_link_entity_type_check)
	// note: the link target is polymorphic (activity_link is the canonical
	// (entity_type, entity_id) seam), so the id stays untyped (rule 6).
	EntityID ids.UUID
}

// fieldLinks is the request field every link refusal attributes itself to, so
// a caller reading a 422 is told which array to change. One spelling, because
// three different refusals name it and a fourth that spelled it differently
// would send the caller looking for a field the request does not have.
const fieldLinks = "links"

// maxActivityLinks bounds how many records one activity may be filed under.
//
// It is a REQUEST BOUND rather than a modelling opinion: every entry costs its
// own row-scoped probe and its own insert, and the array is chosen freely by
// the caller. Both request schemas that carry a link list declare the same 25,
// and the agent surface refuses the count earlier so no approval is minted for
// a call the store would reject — this is the bound that holds for every
// transport, a human's own send included. insertActivityLinks applies it at
// the write itself, which is where a booking meets it.
//
// Two sibling modules and the trigger that enforces it spell the same number.
// Held by: TestTheLinkCeilingHasOneValue (backend/gates/linkceilingparity_test.go)
const maxActivityLinks = 25

// TooManyLinksError refuses an activity filed under more records than the
// timeline will carry for one entry.
type TooManyLinksError struct{ Count int }

func (e *TooManyLinksError) Error() string {
	return fmt.Sprintf("an activity may be filed under at most %d records; this one names %d",
		maxActivityLinks, e.Count)
}

// FieldFault names the field the caller can shorten, so the refusal is a 422
// against `links` rather than an unattributed rejection.
func (e *TooManyLinksError) FieldFault() (field, code, message string) {
	return fieldLinks, "too_many_links", e.Error()
}

// insertActivityLinks writes the polymorphic link rows. The last_activity_at
// clocks on deal, contact and company move with them, but not from here:
// migration 1787032690 keeps them on the activity_link row itself (a trigger
// recomputing from the timeline), because this is one of several writers of
// that row — capture, ensure, relink and message identity insert links too —
// and the reach set also moves with no link written at all (an employment
// starts or ends, a deal moves account, an activity is archived or re-dated).
//
// The FK alone is not enough: it is
// checked as the table owner, bypassing RLS, so it would accept a
// guessed cross-tenant or out-of-scope UUID as a link target — every
// target passes the row-scope link check first.
//
// A repeated (type, id) is written ONCE. uq_activity_link already says a link
// is one row per record, so a caller that named the same company twice was
// answered with a unique violation — a 500 at the end of a send or a booking,
// and for an agent's approved retry a 500 that consumed the human's one-shot
// approval on a message that then never left. Deduplicating here rather than in
// each caller is what makes that true of every transport at once.
//
// The count is BOUNDED here for the same reason: the list is the caller's to
// choose, every entry costs its own row-scope probe and its own insert, and
// this is the one statement every writer passes through — the timeline's link
// vocabulary describes what a message or meeting is ABOUT, and a record set
// larger than this is about nothing.
//
// A PROJECT link additionally requires activity.UPDATE, which the create grant
// alone does not confer. Filing under a project classifies the correspondence
// as commercial (D5), and relinking away does not lift that classification —
// only the undo of a project filing does — so it is a heavier act than creating a row, and
// the capture ladder already refuses it on exactly these terms
// (capture/sinkproject.go: "a principal that may create captured mail but not
// change it attributes nothing"). Two doors onto one act must not disagree
// about who may perform it; before this the create door was the cheaper way in.
func insertActivityLinks(ctx context.Context, tx pgx.Tx, activityID ids.ActivityID, in LogActivityInput, inherited ids.UUID) error {
	links, kind, fromRequest := in.Links, in.Kind, in.LinksFromRequest
	if len(links) > maxActivityLinks {
		return &TooManyLinksError{Count: len(links)}
	}
	// The whole reach locked once, before the first probe: sorting the links
	// below orders the firings, but not what each firing reaches through a
	// contact or a deal, nor the probe's share the trigger then upgrades.
	if err := storekit.LockLastActivityTargets(ctx, tx, linkLockTargets(links, inherited)); err != nil {
		return err
	}
	// SORTED, and the order is the one the last-activity trigger locks in.
	//
	// Each link's insert fires refresh_last_activity_for_link, which takes a
	// FOR UPDATE on every record it reaches. Inserting in the caller's order
	// meant two writers naming the same records through different lists locked
	// them in different sequences — one logging [deal D, contact X] and another
	// [contact X, deal D] deadlock, and Postgres aborts one. The trigger orders
	// the records inside one firing; only the writer can order the firings.
	//
	// It changes which error a caller with two bad links is told about first,
	// and that is the honest cost: neither was ever promised.
	ordered := slices.Clone(links)
	slices.SortStableFunc(ordered, func(a, b ActivityLinkInput) int {
		if c := cmp.Compare(a.EntityType, b.EntityType); c != 0 {
			return c
		}
		return cmp.Compare(a.EntityID.String(), b.EntityID.String())
	})
	carried, err := carriedLinks(ctx, tx, in.continues)
	if err != nil {
		return err
	}
	seen := make(map[ActivityLinkInput]struct{}, len(links))
	for _, link := range ordered {
		if _, duplicate := seen[link]; duplicate {
			continue
		}
		seen[link] = struct{}{}
		if err := gateFor(carried, link)(ctx, tx, link); err != nil {
			return linkRefusal(fromRequest, err)
		}
		column := linkColumn(link.EntityType)
		// AFTER the target probe, not before it. A caller naming a company they
		// cannot see must get the answer their row scope gives — the same
		// not-found every other unreachable target gets — rather than a
		// modelling refusal that tells them the id was real enough to judge.
		if err := CheckActivityLinkKind(kind, link); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx,
			sprintf(`INSERT INTO activity_link (activity_id, entity_type, %s) VALUES ($1, $2, $3)`, column),
			activityID, link.EntityType, link.EntityID); err != nil {
			return err
		}
		if link.EntityType == linkEntityProject {
			if err := StampCorrespondenceForProject(ctx, tx, activityID, link.EntityID); err != nil {
				return err
			}
		}
	}
	return insertInheritedProject(ctx, tx, activityID, inherited)
}

// mayAttach asks everything the caller must be allowed before one link is
// inserted. It runs ahead of the insert it gates, so no refusal depends on the
// caller aborting its transaction.
func mayAttach(ctx context.Context, tx pgx.Tx, link ActivityLinkInput) error {
	// ATTACH: the named record gains an activity that every reader of it will
	// see, so the caller must be allowed to change the record.
	return mayLink(ctx, tx, link, auth.EnsureAttachTarget)
}

// gateFor picks the question one link is asked: mayCarry for a link the
// continued activity holds, mayAttach for every other.
func gateFor(carried map[ActivityLinkInput]bool, link ActivityLinkInput) func(context.Context, pgx.Tx, ActivityLinkInput) error {
	if carried[link] {
		return mayCarry
	}
	return mayAttach
}

// mayCarry is mayAttach for a link the continued activity already holds. That
// is a reply on its thread, a transcript on its meeting, a reminder on its
// message.
// The record already shows that conversation. So the caller must see it and
// need not be allowed to change it. Mail capture files a colleague's contact
// the same way. A reply that refused what capture then files anyway would only
// move the row.
func mayCarry(ctx context.Context, tx pgx.Tx, link ActivityLinkInput) error {
	return mayLink(ctx, tx, link, auth.EnsureLinkTarget)
}

func mayLink(ctx context.Context, tx pgx.Tx, link ActivityLinkInput,
	probe func(ctx context.Context, tx pgx.Tx, table string, id ids.UUID) error,
) error {
	if linkColumn(link.EntityType) == "" {
		return &InvalidLinkTypeError{EntityType: link.EntityType}
	}
	// The row-scope probe answers first, so a refusal about the record's kind
	// never tells a caller that a record they cannot see exists.
	if err := probe(ctx, tx, link.EntityType, link.EntityID); err != nil {
		return err
	}
	// A kind the installation switched off takes no new filing. A message
	// queued before the switch is held when it fires.
	if !corefeatures.FromContext(ctx).RecordEnabled(link.EntityType) {
		return fmt.Errorf("this installation has switched off %s records: %w", link.EntityType, apperrors.ErrPermissionDenied)
	}
	switch link.EntityType {
	case linkEntityProject:
		if err := refuseAnUnattendedFiling(ctx); err != nil {
			return err
		}
		return auth.Require(ctx, "activity", principal.ActionUpdate)
	case linkEntityDeal:
		return refuseAnotherMembersDeal(ctx, tx, link.EntityID)
	}
	return nil
}

// carriedLinks are the links the continued activity holds. Nil continues
// nothing, so it carries no link.
func carriedLinks(ctx context.Context, tx pgx.Tx, continued *ids.UUID) (map[ActivityLinkInput]bool, error) {
	if continued == nil {
		return map[ActivityLinkInput]bool{}, nil
	}
	rows, err := tx.Query(ctx, `SELECT entity_type, `+linkIDCoalesce+` FROM activity_link WHERE activity_id = $1`, *continued)
	if err != nil {
		return nil, fmt.Errorf("activities: reading where the continued activity is filed: %w", err)
	}
	links, err := pgx.CollectRows(rows, pgx.RowToStructByPos[ActivityLinkInput])
	if err != nil {
		return nil, fmt.Errorf("activities: reading where the continued activity is filed: %w", err)
	}
	carried := make(map[ActivityLinkInput]bool, len(links))
	for _, link := range links {
		carried[link] = true
	}
	return carried, nil
}

// linkRefusal names the body field when the caller typed the links. Links a
// system derived (a stored proposal, an anchor's own) keep the bare
// not-found, because the caller never sent that field.
func linkRefusal(fromRequest bool, err error) error {
	if fromRequest {
		return auth.NameMissingReference(fieldLinks, err)
	}
	return err
}

// ProbeLinkWrites asks every question a write's link inserts will ask of the
// caller. Asked ahead, a refusal arrives before work that cannot be undone.
func (s *Store) ProbeLinkWrites(ctx context.Context, links []ActivityLinkInput) error {
	if len(links) > maxActivityLinks {
		return &TooManyLinksError{Count: len(links)}
	}
	return s.tx(ctx, func(tx pgx.Tx) error {
		for _, link := range links {
			if err := mayAttach(ctx, tx, link); err != nil {
				return err
			}
		}
		return nil
	})
}

// lastActivityTargets groups the links by the record types a last-activity
// trigger moves. A type outside them reaches no clock, and an unknown one is
// refused by the insert loop.
func lastActivityTargets(links []ActivityLinkInput) storekit.LastActivityTargets {
	var targets storekit.LastActivityTargets
	for _, link := range links {
		switch link.EntityType {
		case linkEntityContact:
			targets.Contacts = append(targets.Contacts, link.EntityID)
		case linkEntityDeal:
			targets.Deals = append(targets.Deals, link.EntityID)
		case linkEntityCompany:
			targets.Companies = append(targets.Companies, link.EntityID)
		case linkEntityProject:
			targets.Projects = append(targets.Projects, link.EntityID)
		}
	}
	return targets
}

// CheckActivityLinkKind answers the company link on a meeting or a call the way
// a caller can act on.
//
// The estate refuses it either way — a trigger, because activity_link is
// written by the MCP tool, a REST caller and the web app alike (migration
// 1788000100). What that refusal alone gives a caller is a check violation with
// no field on it: the tool surface renders it as "a value in this request is
// outside what its field accepts", which names neither the link nor what to do
// instead, so a model retries the same call or abandons the write. Named here,
// the answer says which array to change and what the company is reached
// through.
//
// The KIND is passed in rather than read back: the creating caller has it in
// hand, and a read of `activity` here would be a reader of the restricted table
// that excludes no held row. The relink path takes the trigger's answer
// instead — it holds no kind and would need that read to name one.
func CheckActivityLinkKind(kind string, link ActivityLinkInput) error {
	if !personalActivityKinds[kind] || link.EntityType != linkEntityCompany {
		return nil
	}
	return &CompanyMeetingError{Kind: kind}
}

// personalActivityKinds are the kinds that are inherently WITH A HUMAN, and so
// cannot be filed against a company.
//
// Email is deliberately absent: a mail can legitimately be addressed to an
// account alias nobody owns personally. `note` and `task` are absent for a
// different reason — they are ABOUT a record rather than with a contact, and a
// note about a company is exactly what a company timeline is for.
var personalActivityKinds = map[string]bool{"meeting": true, "call": true}

// CompanyMeetingError refuses a meeting or a call filed against a company.
type CompanyMeetingError struct{ Kind string }

func (e *CompanyMeetingError) Error() string {
	return fmt.Sprintf("a %s is with a contact, not with a company: link the contact who was there, "+
		"and the company is reached through their employer", e.Kind)
}

// FieldFault names the array the caller can correct, so the refusal is a 422
// against `links` rather than an unattributed check violation.
func (e *CompanyMeetingError) FieldFault() (field, code, message string) {
	return fieldLinks, "company_meeting", e.Error()
}

// InvalidLinkTypeError maps to 422.
type InvalidLinkTypeError struct{ EntityType string }

func (e *InvalidLinkTypeError) Error() string {
	return "activity link entity_type " + e.EntityType + " is not " + linkVocabulary()
}

// FieldFault refuses a link to an entity type the timeline does not carry.
func (e *InvalidLinkTypeError) FieldFault() (field, code, message string) {
	return fieldLinks, "invalid_entity_type", e.Error()
}

// refuseAnUnattendedFiling keeps the retention mark off the agent's create
// path, at the branch that writes it: the stamp below this one is what files
// an activity as commercial correspondence, and relink — the verb that moves
// an EXISTING activity — reaches its own writer rather than this one.
//
// Filing under a project classifies an activity as commercial correspondence:
// removable only by a named member giving a written reason (UndoProjectFiling).
// relink_activity was raised to confirm-first for a project destination for
// exactly that reason. The create path reaches the same
// write and four tools ride it (log_activity, create_task,
// draft_email, send_company_email), every one of them auto-execute. A passport
// holding activity:update could call any of them in a loop and mint one mark
// per call with nobody watching (#2266).
//
// Refused HERE rather than in each of the five, because five refusals are five
// chances to add a sixth tool and forget: #2266 exists because the tier fix
// covered relink and missed the create door beside it. Refusing at the write
// means a tool added tomorrow inherits the answer.
//
// Not by tier, which is the fix that cannot be made: a scheduled agent may only
// call auto-execute tools, because a run that suspends on a staged approval is
// still reported as `running` by the AI-activity projection, and
// overnight_at_risk_sweep logs a note per at-risk deal. Raising these would tell
// an operator the AI is working while it waits for them.
//
// A human at a form, a REST caller, and the capture sink are untouched — none
// of them is an agent principal, and having a contact in the loop is the whole
// distinction being drawn.
func refuseAnUnattendedFiling(ctx context.Context) error {
	actor, ok := principal.Actor(ctx)
	if !ok || actor.Type != principal.PrincipalAgent {
		return nil
	}
	return &UnattendedProjectFilingError{}
}

// UnattendedProjectFilingError refuses an agent filing a NEW activity under a
// project on the create path.
type UnattendedProjectFilingError struct{}

func (e *UnattendedProjectFilingError) Error() string {
	return "filing an activity under a project marks it as commercial correspondence, which only a " +
		"named member can take back, with a written reason — not a mark this call may write unattended"
}

// FieldFault names the array to change and the verb that files under a project
// with a contact deciding it, because a refusal a caller cannot act on is one
// they retry unchanged.
func (e *UnattendedProjectFilingError) FieldFault() (field, code, message string) {
	return fieldLinks, "project_filing_needs_approval", e.Error() +
		". Create it with its other links, then call relink_activity for the project: a contact " +
		"approves that one before it takes effect"
}
