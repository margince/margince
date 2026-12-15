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
	"errors"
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

// An FK proves existence, not row-scope visibility, so each link needs a probe.
// Clocks stay in database triggers because capture and relinking write links too.
//
// Project filing classifies correspondence as commercial, so it also needs
// activity update permission; create permission alone does not authorize it.
func insertActivityLinks(ctx context.Context, tx pgx.Tx, activityID ids.ActivityID, in LogActivityInput, inherited ids.UUID) error {
	links, kind, fromRequest := in.Links, in.Kind, in.LinksFromRequest
	if len(links) > maxActivityLinks {
		return &TooManyLinksError{Count: len(links)}
	}
	// Lock the complete reach before probes; their share locks would otherwise
	// need an upgrade after a trigger has locked a different target.
	if err := storekit.LockLastActivityTargets(ctx, tx, linkLockTargets(links, inherited)); err != nil {
		return err
	}
	attendees, err := attendeesNeedOnlySight(ctx, tx, kind, links)
	if err != nil {
		return err
	}
	// Stable target order makes probe failures deterministic when the caller
	// names several invalid links.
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
	released, err := releasedReplyProjects(ctx, tx, in.answers)
	if err != nil {
		return err
	}
	seen := make(map[ActivityLinkInput]struct{}, len(links))
	for _, link := range ordered {
		if _, duplicate := seen[link]; duplicate {
			continue
		}
		seen[link] = struct{}{}
		gate := gateFor(carried, attendees, link)
		if released[link] {
			gate = mayFileReleased
		}
		if err := gate(ctx, tx, link); err != nil {
			return linkRefusal(fromRequest, err)
		}
		column := linkColumn(link.EntityType)
		// Probe first so an invisible target gets the row-scope refusal rather
		// than a kind refusal that reveals the record exists.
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

// AttachableDealsTx keeps the deals a link insert would let the caller file an
// activity on. A caller that offers deals to choose from offers only these.
//
// The probes run in a savepoint that is always rolled back, so they keep no
// FOR SHARE lock. Two filings on one deal that kept it would deadlock when
// LockLastActivityTargets upgrades it. The insert asks mayAttach again under
// that lock.
func AttachableDealsTx(ctx context.Context, tx pgx.Tx, deals []ids.UUID) ([]ids.UUID, error) {
	probe, err := tx.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("open the deal probe's savepoint: %w", err)
	}
	kept, err := attachableDeals(ctx, probe, deals)
	if rollbackErr := probe.Rollback(ctx); rollbackErr != nil && err == nil {
		err = fmt.Errorf("roll the deal probe back: %w", rollbackErr)
	}
	return kept, err
}

func attachableDeals(ctx context.Context, tx pgx.Tx, deals []ids.UUID) ([]ids.UUID, error) {
	kept := make([]ids.UUID, 0, len(deals))
	for _, deal := range deals {
		err := mayAttach(ctx, tx, ActivityLinkInput{EntityType: linkEntityDeal, EntityID: deal})
		if errors.Is(err, apperrors.ErrNotFound) || errors.Is(err, apperrors.ErrPermissionDenied) || errors.Is(err, apperrors.ErrArchived) {
			continue
		}
		if err != nil {
			return nil, err
		}
		kept = append(kept, deal)
	}
	return kept, nil
}

// gateFor picks the question one link is asked. A link the continued activity
// holds, and an attendee (attendeesNeedOnlySight), are asked mayCarry. Every
// other link is asked mayAttach.
func gateFor(carried map[ActivityLinkInput]bool, attendees bool, link ActivityLinkInput) func(context.Context, pgx.Tx, ActivityLinkInput) error {
	if carried[link] || (attendees && link.EntityType == linkEntityContact) {
		return mayCarry
	}
	return mayAttach
}

// attendeesNeedOnlySight reports whether the contacts of this call or meeting
// are asked mayCarry instead of mayAttach. That holds when the same request
// files it on a deal the caller may attach to. The attendee is then named on
// the deal's own call, as capture names a contact on a mail. Every other kind,
// and a call with no such deal, keeps the strict question.
func attendeesNeedOnlySight(ctx context.Context, tx pgx.Tx, kind string, links []ActivityLinkInput) (bool, error) {
	if !personalActivityKinds[kind] {
		return false, nil
	}
	for _, link := range links {
		if link.EntityType != linkEntityDeal {
			continue
		}
		err := mayAttach(ctx, tx, link)
		if err == nil {
			return true, nil
		}
		if !errors.Is(err, apperrors.ErrNotFound) && !errors.Is(err, apperrors.ErrPermissionDenied) && !errors.Is(err, apperrors.ErrArchived) {
			return false, err
		}
	}
	return false, nil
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

// mayFileReleased is mayCarry for a project a member approved filing a reply
// under. The caller still sees the project and still holds activity:update;
// only the refusal of an unattended filing is lifted, for this one link.
func mayFileReleased(ctx context.Context, tx pgx.Tx, link ActivityLinkInput) error {
	return mayCarry(context.WithValue(ctx, filingReleasedKey{}, true), tx, link)
}

// filingReleasedKey marks a context handed to mayCarry by mayFileReleased alone.
type filingReleasedKey struct{}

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
func (s *Store) ProbeLinkWrites(ctx context.Context, kind string, links []ActivityLinkInput) error {
	if len(links) > maxActivityLinks {
		return &TooManyLinksError{Count: len(links)}
	}
	return s.tx(ctx, func(tx pgx.Tx) error {
		attendees, err := attendeesNeedOnlySight(ctx, tx, kind, links)
		if err != nil {
			return err
		}
		for _, link := range links {
			if err := gateFor(nil, attendees, link)(ctx, tx, link); err != nil {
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
// One path is approved: a reply on a project conversation, once a member
// released that send (releasedReplyProjects).
//
// A human at a form, a REST caller, and the capture sink are untouched — none
// of them is an agent principal, and having a contact in the loop is the whole
// distinction being drawn.
func refuseAnUnattendedFiling(ctx context.Context) error {
	if released, ok := ctx.Value(filingReleasedKey{}).(bool); ok && released {
		return nil
	}
	if !actsUnattended(ctx) {
		return nil
	}
	return &UnattendedProjectFilingError{}
}

// actsUnattended is the one test of who the project-filing refusal is for.
func actsUnattended(ctx context.Context) bool {
	actor, ok := principal.Actor(ctx)
	return ok && actor.Type == principal.PrincipalAgent
}

// WithoutUnattendedProjectFilings takes out the project links an agent may not
// file a new activity under. A human at the same call keeps every link.
func WithoutUnattendedProjectFilings(ctx context.Context, links []ActivityLinkInput) (kept, held []ActivityLinkInput) {
	if !actsUnattended(ctx) {
		return links, nil
	}
	for _, link := range links {
		if link.EntityType == linkEntityProject {
			held = append(held, link)
			continue
		}
		kept = append(kept, link)
	}
	return kept, held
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
