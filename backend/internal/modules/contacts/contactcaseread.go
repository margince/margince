// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contacts

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	openapi_types "github.com/oapi-codegen/runtime/types"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/config"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// GetContactCase reads the case holding a contact. A contact merged away
// answers the case resolved, naming where it went.
func (s *Store) GetContactCase(ctx context.Context, contactID ids.UUID) (crmcontracts.ContactCase, error) {
	if err := auth.Require(ctx, contactEntity, principal.ActionRead); err != nil {
		return crmcontracts.ContactCase{}, err
	}
	var out crmcontracts.ContactCase
	err := s.txSnapshot(ctx, func(tx pgx.Tx) error {
		c, err := readContactCase(ctx, tx, contactID)
		if err != nil {
			return err
		}
		if len(c.Members) == 0 {
			out, err = resolvedContactCase(ctx, tx, contactID)
			return err
		}
		out, err = s.contactCaseView(ctx, tx, c)
		return err
	})
	return out, err
}

// contactCaseView renders a case for its reader: the policy and what this
// reader may do with the case under it.
func (s *Store) contactCaseView(ctx context.Context, tx pgx.Tx, c contactCase) (crmcontracts.ContactCase, error) {
	policy, err := config.StoredApplyTx(ctx, tx, s.bootConfig(ctx), SharedMergeReviews)
	if err != nil {
		return crmcontracts.ContactCase{}, err
	}
	authority, err := readCaseAuthority(ctx, tx, c, policy)
	if err != nil {
		return crmcontracts.ContactCase{}, err
	}
	return renderContactCase(c, policy, authority)
}

func renderContactCase(c contactCase, policy bool, authority caseAuthority) (crmcontracts.ContactCase, error) {
	mode := authority.mergeMode()
	out := crmcontracts.ContactCase{
		AnchorId: openapi_types.UUID(c.Anchor), Revision: c.revision(policy),
		Status: crmcontracts.ContactCaseStatusOpen, Confidence: float32(c.Confidence),
		TooLarge: c.TooLarge, PolicyEnabled: policy, MergeMode: mode,
		Members: make([]crmcontracts.ContactCaseMember, 0, len(c.Members)),
		Edges:   make([]crmcontracts.ContactCaseEdge, 0, len(c.Edges)),
		Owners:  caseOwners(c),
	}
	for _, m := range c.Members {
		out.Members = append(out.Members, crmcontracts.ContactCaseMember{
			Id: openapi_types.UUID(m.ID), Name: m.Name, Email: m.Email, Title: m.Title, CompanyName: m.Company,
			OwnerId: (*openapi_types.UUID)(m.OwnerID), OwnerName: m.OwnerName, Version: m.Version, CreatedAt: m.CreatedAt,
		})
	}
	for _, e := range c.Edges {
		edge := crmcontracts.ContactCaseEdge{
			PairId: openapi_types.UUID(e.ID), LeftId: openapi_types.UUID(e.Left), RightId: openapi_types.UUID(e.Right),
			Confidence: float32(e.Confidence), Status: crmcontracts.ContactCaseEdgeStatus(e.Disposition),
			Evidence: []crmcontracts.DedupeEvidence{}, CanDismiss: authority.mayDismiss(e), CanMerge: authority.mergeOffer(e).May, KeepId: (*openapi_types.UUID)(authority.mergeOffer(e).Keep),
		}
		if len(e.Evidence) > 0 {
			if err := json.Unmarshal(e.Evidence, &edge.Evidence); err != nil {
				return crmcontracts.ContactCase{}, fmt.Errorf("contacts: reading a pair's evidence: %w", err)
			}
		}
		out.Edges = append(out.Edges, edge)
	}
	var reason crmcontracts.ContactCaseReason
	switch {
	case c.TooLarge:
		reason = crmcontracts.ContactCaseReasonTooLarge
	case mode == crmcontracts.ContactCaseMergeModeNone:
		reason = crmcontracts.ContactCaseReasonNoWriteAuthority
	}
	out.CanMerge = reason == ""
	if reason != "" {
		out.Reason = &reason
	}
	return out, nil
}

// caseAuthority is what this reader could decide in a case. It names the
// members they may change and whether the policy lets them act as an owner.
// The decision asks again under its locks.
type caseAuthority struct {
	c        contactCase
	mayAct   bool
	writable map[ids.UUID]bool
	// delegator is the actor when the policy is on; the zero principal owns
	// no member.
	delegator principal.Principal
}

func readCaseAuthority(ctx context.Context, tx pgx.Tx, c contactCase, policy bool) (caseAuthority, error) {
	writable, err := auth.WritableSubset(ctx, tx, contactEntity, memberIDsOf(c))
	if err != nil {
		return caseAuthority{}, err
	}
	return caseAuthorityFor(ctx, c, policy, writable), nil
}

func caseAuthorityFor(ctx context.Context, c contactCase, policy bool, writable map[ids.UUID]bool) caseAuthority {
	a := caseAuthority{c: c, mayAct: !readSeat(ctx) && auth.Allows(ctx, contactEntity, principal.ActionUpdate), writable: writable}
	if actor, ok := principal.Actor(ctx); ok && policy {
		a.delegator = actor
	}
	return a
}

func (a caseAuthority) delegate(memberIDs []ids.UUID) bool {
	return !a.delegator.UserID.IsZero() && a.c.actorOwnsAMember(a.delegator, memberIDs)
}

// mergeMode answers how this reader could merge in this case. Ordinary and
// delegated merge the whole case. Pair merges one open pair whose either end
// the reader may change.
func (a caseAuthority) mergeMode() crmcontracts.ContactCaseMergeMode {
	members := memberIDsOf(a.c)
	switch {
	case !a.mayAct:
		return crmcontracts.ContactCaseMergeModeNone
	case !slices.ContainsFunc(members, func(id ids.UUID) bool { return !a.writable[id] }):
		return crmcontracts.ContactCaseMergeModeOrdinary
	case a.delegate(members):
		return crmcontracts.ContactCaseMergeModeDelegated
	case slices.ContainsFunc(a.c.Edges, a.caseMergeable):
		return crmcontracts.ContactCaseMergeModePair
	}
	return crmcontracts.ContactCaseMergeModeNone
}

// mayDismiss mirrors admitPairDecision for one pair of the case.
func (a caseAuthority) mayDismiss(e caseEdge) bool {
	return a.mayAct && MayDecidePair(PairWriters{Left: a.writable[e.Left], Right: a.writable[e.Right]})
}

// mergeOffer mirrors the pair route's merge of one open, filed pair. The
// policy does not widen it.
func (a caseAuthority) mergeOffer(e caseEdge) MergeOffer {
	if !a.mayAct || e.Disposition != dispositionOpen {
		return MergeOffer{}
	}
	return OfferMerge(e.Left, e.Right, PairWriters{Left: a.writable[e.Left], Right: a.writable[e.Right]}, true)
}

// caseMergeable is mergeOffer for the case route, which also names an owner
// for the result. That is the kept end's live owner, or any live owner of the
// two. admitCasePair and decideContactCaseTx refuse every other owner.
func (a caseAuthority) caseMergeable(e caseEdge) bool {
	offer := a.mergeOffer(e)
	owning := []ids.UUID{e.Left, e.Right}
	if offer.Keep != nil {
		owning = []ids.UUID{*offer.Keep}
	}
	return offer.May && len(a.c.liveOwners(owning)) > 0
}

func memberIDsOf(c contactCase) []ids.UUID {
	out := make([]ids.UUID, 0, len(c.Members))
	for _, m := range c.Members {
		out = append(out, m.ID)
	}
	return out
}

// caseOwners groups the members by their live owners. Each of them sees the
// case in their own Worklist.
func caseOwners(c contactCase) []crmcontracts.ContactCaseOwner {
	out := []crmcontracts.ContactCaseOwner{}
	for _, owner := range c.liveOwners(memberIDsOf(c)) {
		entry := crmcontracts.ContactCaseOwner{UserId: openapi_types.UUID(owner), MemberIds: []openapi_types.UUID{}}
		for _, m := range c.Members {
			if m.OwnerLive && *m.OwnerID == owner {
				entry.MemberIds = append(entry.MemberIds, openapi_types.UUID(m.ID))
				entry.Seat = crmcontracts.ContactCaseOwnerSeat(m.OwnerSeat)
				entry.Status = crmcontracts.ContactCaseOwnerStatus(m.OwnerStatus)
				if m.OwnerName != nil {
					entry.Name = *m.OwnerName
				}
			}
		}
		out = append(out, entry)
	}
	return out
}

// resolvedContactCase answers for a contact in no open case. It is resolved
// when a merge took it into another contact, and nothing yet otherwise.
func resolvedContactCase(ctx context.Context, tx pgx.Tx, contactID ids.UUID) (crmcontracts.ContactCase, error) {
	if err := auth.Require(ctx, contactEntity, principal.ActionRead); err != nil {
		return crmcontracts.ContactCase{}, err
	}
	if err := auth.EnsureVisible(ctx, tx, contactEntity, contactID); err != nil {
		return crmcontracts.ContactCase{}, err
	}
	var survivor *ids.UUID
	var archivedAt *time.Time
	err := tx.QueryRow(ctx, `SELECT merged_into_id, archived_at FROM contact WHERE id = @id`,
		pgx.NamedArgs{"id": contactID}).Scan(&survivor, &archivedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return crmcontracts.ContactCase{}, apperrors.ErrNotFound
	}
	if err == nil && (survivor == nil || archivedAt == nil) {
		return crmcontracts.ContactCase{}, apperrors.ErrNothingYet
	}
	if err != nil {
		return crmcontracts.ContactCase{}, fmt.Errorf("contacts: reading where the contact went: %w", err)
	}
	reason := crmcontracts.ContactCaseReasonResolved
	out := crmcontracts.ContactCase{
		AnchorId: openapi_types.UUID(contactID), Status: crmcontracts.ContactCaseStatusResolved,
		Members: []crmcontracts.ContactCaseMember{}, Edges: []crmcontracts.ContactCaseEdge{},
		Owners: []crmcontracts.ContactCaseOwner{}, MergeMode: crmcontracts.ContactCaseMergeModeNone,
		Reason: &reason,
	}
	// Where it went is the survivor's to tell: a reader who cannot see it
	// learns only that the case is settled.
	if err := auth.EnsureVisible(ctx, tx, contactEntity, *survivor); errors.Is(err, apperrors.ErrNotFound) {
		return out, nil
	} else if err != nil {
		return crmcontracts.ContactCase{}, err
	}
	resolution := crmcontracts.ContactCaseResolution{SurvivorId: openapi_types.UUID(*survivor), ResolvedAt: *archivedAt}
	var by *ids.UUID
	var byName *string
	var at *time.Time
	err = tx.QueryRow(ctx, `
		SELECT p.disposed_by, u.display_name, p.disposed_at
		  FROM dedupe_candidate p LEFT JOIN app_user u ON u.id = p.disposed_by
		 WHERE p.entity_type = 'contact' AND p.disposition = 'merged'
		   AND @id IN (p.left_contact_id, p.right_contact_id)
		 ORDER BY p.disposed_at DESC NULLS LAST LIMIT 1`, pgx.NamedArgs{"id": contactID}).Scan(&by, &byName, &at)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
	case err != nil:
		return crmcontracts.ContactCase{}, fmt.Errorf("contacts: reading who settled the case: %w", err)
	default:
		resolution.ResolvedBy, resolution.ResolvedByName = (*openapi_types.UUID)(by), byName
		if at != nil {
			resolution.ResolvedAt = *at
		}
	}
	out.Resolution = &resolution
	return out, nil
}

// contactCaseCursor is the list's keyset: strongest first, anchor as the tie.
type contactCaseCursor struct {
	Confidence float64  `json:"c"`
	Anchor     ids.UUID `json:"a"`
}

// ContactCaseListInput filters one page of cases.
type ContactCaseListInput struct {
	Scope string // mine (default) | unassigned | all
	// Recipient is whose cases mine means; zero is the caller. Visibility
	// stays the caller's either way.
	Recipient ids.UUID
	Cursor    string
	Limit     int
}

const (
	contactCaseListDefault = 25
	contactCaseListMax     = 50
)

// caseSummary is one component as the list ranks it, before it is rendered,
// and the member its reader is shown it from.
type caseSummary struct {
	component contactComponent
	address   ids.UUID
}

// ListContactCases pages the cases the reader can see in one scope,
// strongest first. The page is rendered from the components it ranked.
func (s *Store) ListContactCases(ctx context.Context, in ContactCaseListInput) ([]crmcontracts.ContactCase, string, error) {
	page, next, _, err := s.readContactCases(ctx, in, contactCaseListMax)
	return page, next, err
}

// RankedContactCases reads a bounded ranking census without re-ranking pages,
// and how many cases the scope holds, which CountContactCases would answer.
func (s *Store) RankedContactCases(ctx context.Context, in ContactCaseListInput) ([]crmcontracts.ContactCase, int, error) {
	page, _, total, err := s.readContactCases(ctx, in, max(in.Limit, contactCaseListDefault))
	return page, total, err
}

// readContactCases answers one page, its next cursor, and how many cases the
// scope holds before the cursor and the limit.
func (s *Store) readContactCases(ctx context.Context, in ContactCaseListInput, limit int) ([]crmcontracts.ContactCase, string, int, error) {
	if err := auth.Require(ctx, contactEntity, principal.ActionRead); err != nil {
		return nil, "", 0, err
	}
	in.Limit = min(max(in.Limit, 0), limit)
	if in.Limit == 0 {
		in.Limit = contactCaseListDefault
	}
	var after *contactCaseCursor
	if in.Cursor != "" {
		cur, err := storekit.DecodeOpaque[contactCaseCursor](in.Cursor)
		if err != nil {
			return nil, "", 0, err
		}
		if cur.Anchor.IsZero() {
			return nil, "", 0, &storekit.MalformedCursorError{}
		}
		after = &cur
	}
	var page []crmcontracts.ContactCase
	var next string
	var total int
	err := s.txSnapshot(ctx, func(tx pgx.Tx) error {
		ranked, err := rankedContactCases(ctx, tx, in.Scope, in.Recipient)
		if err != nil {
			return err
		}
		total = len(ranked)
		if after != nil {
			ranked = slices.DeleteFunc(ranked, func(c caseSummary) bool { return !rankedAfter(c, *after) })
		}
		if len(ranked) > in.Limit {
			ranked = ranked[:in.Limit]
			last := ranked[in.Limit-1]
			if next, err = storekit.EncodeOpaque(contactCaseCursor{Confidence: last.component.confidence, Anchor: last.component.anchor}); err != nil {
				return err
			}
		}
		page, err = s.contactCaseViews(ctx, tx, ranked)
		return err
	})
	return page, next, total, err
}

// CountContactCases is how many cases ListContactCases would page through in
// the same scope, so a badge and the list under it agree.
func (s *Store) CountContactCases(ctx context.Context, in ContactCaseListInput) (int, error) {
	if err := auth.Require(ctx, contactEntity, principal.ActionRead); err != nil {
		return 0, err
	}
	var count int
	err := s.txSnapshot(ctx, func(tx pgx.Tx) error {
		ranked, err := rankedContactCases(ctx, tx, in.Scope, in.Recipient)
		count = len(ranked)
		return err
	})
	return count, err
}

func rankedAfter(c caseSummary, cur contactCaseCursor) bool {
	k := c.component
	return k.confidence < cur.Confidence || (k.confidence == cur.Confidence && compareUUID(k.anchor, cur.Anchor) > 0)
}
