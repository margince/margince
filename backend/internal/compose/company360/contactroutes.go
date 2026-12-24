// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package company360

// Who on our side can actually reach each contact.
//
// The V2 company page has to answer this per CONTACT rather than as a
// contact × every-colleague matrix. A forty-contact sales team makes the matrix
// unreadable, and the reader's question is never "show me all the pairs" — it is
// "who should make this call". So each contact carries the few colleagues worth
// naming and a count of the rest.
//
// TWO STATES THAT LOOK ALIKE AND ARE NOT. A contact nobody has ever exchanged a
// message with is UNTRIED. A contact somebody wrote to repeatedly with no reply
// scores COLD. Rendering them the same tells a rep an account is unreachable
// when in fact nobody has tried, which is the opposite instruction.
//
// The colleagues named here are live members only, by the same pair the roster
// lists by (liveMemberWhere): recommending an intro from someone who left is
// advice that cannot be taken. Their historical messages still count on the
// timeline — the contact is gone, what happened is not.

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	openapi_types "github.com/oapi-codegen/runtime/types"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	companiesapi "github.com/margince/margince/backend/internal/contracts/companies"
	"github.com/margince/margince/backend/internal/modules/search"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/occurredday"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/relstrength"
)

// routeCap is how many colleagues a contact row names. Three is what fits a
// table row a reader scans rather than studies; the rest are a count, and the
// explorer is where somebody who wants all of them goes.
const routeCap = 3

// contactRoutes resolves the internal routes for every contact the card placed,
// keyed by contact.
//
// ONE query for the whole contact set, not one per contact: the section already
// has a fixed query budget, and a per-contact read is how a composite starts
// costing more on the accounts that matter most.
//
// The contacts passed in have already passed the contact row-scope gate — the
// card placed them — so the visibility question left here is about the COLLEAGUE
// being named, which liveMemberWhere and the roster's own readability settle.
// Reading a route means reading graph_interaction_edge, and an edge is derived
// from an activity — the same claim graphourside.go makes before it touches the
// same table, and it requires activity:read for exactly this reason. Without
// that grant a reader with contacts:read alone would learn who spoke to whom and
// when, through the contacts section, having been refused it everywhere else.
//
// A caller who may not ask gets NO routes rather than an empty set: an empty
// set is an answer ("nobody can reach them"), and answering that to someone who
// was not allowed to ask is the disclosure inverted. The wire field is optional
// precisely so it can be absent.
func mayReadRoutes(ctx context.Context) (bool, error) {
	err := auth.Require(ctx, "activity", principal.ActionRead)
	if err == nil {
		return true, nil
	}
	if errors.Is(err, apperrors.ErrPermissionDenied) {
		return false, nil
	}
	return false, err
}

func contactRoutes(
	ctx context.Context, tx pgx.Tx, contactIDs []ids.UUID, now time.Time,
) (map[ids.UUID]companiesapi.Company360ContactRoutes, error) {
	routes := map[ids.UUID]companiesapi.Company360ContactRoutes{}
	for _, id := range contactIDs {
		// Every contact gets an answer, including the ones no edge mentions.
		// Leaving them out of the map would make "untried" indistinguishable
		// from "this section did not run".
		routes[id] = companiesapi.Company360ContactRoutes{
			Top:       []companiesapi.Company360Route{},
			Remainder: 0,
			Untried:   true,
		}
	}
	if len(contactIDs) == 0 {
		return routes, nil
	}

	rows, err := tx.Query(ctx, `
		SELECT e.contact_id, u.id, u.display_name, e.last_at, e.last_precision IS NOT DISTINCT FROM 'day', e.last_inbound_at, e.last_met_at,
		       e.late_count_90d, e.late_out_count_90d,
		       e.count_90d, e.in_count_90d, e.out_count_90d
		  FROM graph_interaction_edge e
		  JOIN app_user u ON u.id = e.user_id AND `+liveMemberWhere+`
		 WHERE e.contact_id = ANY($1)`, contactIDs)
	if err != nil {
		return nil, fmt.Errorf("company360: reading the contacts' internal routes: %w", err)
	}
	type scored struct {
		route companiesapi.Company360Route
		score int
	}
	byContact := map[ids.UUID][]scored{}
	for rows.Next() {
		var (
			contactID, userID ids.UUID
			displayName       string
			stored            search.InteractionEdge
		)
		if err := rows.Scan(&contactID, &userID, &displayName, &stored.LastAt, &stored.LastAtDateOnly, &stored.LastInboundAt,
			&stored.LastMetAt, &stored.LateCount90d, &stored.LateOutCount90d, &stored.Count90d, &stored.InCount90d, &stored.OutCount90d); err != nil {
			return nil, fmt.Errorf("company360: scanning an internal route: %w", err)
		}
		// Scored in Go through the edge's own rule, like every other surface
		// that reads these edges, so two screens cannot rank the same colleague
		// differently.
		strength := stored.StrengthOf(now)
		at := stored.LastAt
		byContact[contactID] = append(byContact[contactID], scored{
			route: companiesapi.Company360Route{
				UserId:            openapi_types.UUID(userID),
				DisplayName:       displayName,
				StrengthBucket:    routeBucket(strength.Bucket),
				LastInteractionAt: &at,
				LastInteractionPrecision: occurredday.ClockPrecision[commonapi.OccurredPrecision](
					&at, stored.LastAtDateOnly),
			},
			score: strength.Strength,
		})
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("company360: iterating internal routes: %w", err)
	}

	for contactID, found := range byContact {
		// Strongest first, then most recent, then by name: the first two are
		// the ranking a reader expects and the third only exists so two equal
		// colleagues come back in a stable order rather than the scan's.
		slices.SortFunc(found, func(a, b scored) int {
			if a.score != b.score {
				return b.score - a.score
			}
			if !a.route.LastInteractionAt.Equal(*b.route.LastInteractionAt) {
				if a.route.LastInteractionAt.After(*b.route.LastInteractionAt) {
					return -1
				}
				return 1
			}
			return strings.Compare(a.route.DisplayName, b.route.DisplayName)
		})
		top := make([]companiesapi.Company360Route, 0, routeCap)
		for _, entry := range found[:min(len(found), routeCap)] {
			top = append(top, entry.route)
		}
		routes[contactID] = companiesapi.Company360ContactRoutes{
			Top:       top,
			Remainder: len(found) - len(top),
			// Somebody has exchanged messages with them, so the account is not
			// untried however weak the strongest route turns out to be.
			Untried: false,
		}
	}
	return routes, nil
}

// routeBucket translates the shared relationship-strength vocabulary into the
// three bands this contract actually declares.
//
// The two are NOT the same list. relstrength scores in none/weak/moderate/strong
// because that is the granularity the score itself supports; a route is shown as
// cold/developing/strong because that is what a reader deciding whom to ask can
// act on. Casting one to the other produced `weak` and `moderate` on the wire —
// values no client can render, because the enum has never admitted them.
//
// An unscored edge reads COLD rather than being dropped: the colleague has
// exchanged messages, so the route exists, and hiding it would misreport the
// account as having fewer ways in than it has.
func routeBucket(bucket string) companiesapi.Company360RouteStrengthBucket {
	switch bucket {
	case relstrength.BucketStrong:
		return companiesapi.Company360RouteStrengthBucketStrong
	case relstrength.BucketModerate:
		return companiesapi.Company360RouteStrengthBucketDeveloping
	}
	return companiesapi.Company360RouteStrengthBucketCold
}
