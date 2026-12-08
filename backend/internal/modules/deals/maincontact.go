// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package deals

import (
	"context"
	"fmt"
	"slices"

	"github.com/jackc/pgx/v5"
	openapi_types "github.com/oapi-codegen/runtime/types"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/kernel/dealrole"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// mainContactRoleOrder ranks the buying roles by who a rep reaches first: the
// day-to-day ally, then the one who signs. A seat with no role, or one this
// list does not know, ranks after every named role.
var mainContactRoleOrder = []string{
	dealrole.Champion, dealrole.EconomicBuyer, dealrole.LegacyDecisionMaker,
	dealrole.Influencer, dealrole.User, dealrole.Blocker,
}

func mainContactRank(role string) int {
	if rank := slices.Index(mainContactRoleOrder, role); rank >= 0 {
		return rank
	}
	return len(mainContactRoleOrder)
}

// pickMainContact chooses one seat of a deal's committee: the best-ranked
// role first. A tie goes to the lowest contact id, so a board drawn twice
// names the same contact.
func pickMainContact(seats []DealStakeholder) DealStakeholder {
	return slices.MinFunc(seats, func(a, b DealStakeholder) int {
		if byRole := mainContactRank(a.Role) - mainContactRank(b.Role); byRole != 0 {
			return byRole
		}
		return slices.Compare(a.ContactID[:], b.ContactID[:])
	})
}

// attachMainContact names, on each deal of a page, the one stakeholder a card
// shows and how many more the reader may see. It reads the committee through
// StakeholderSeats, so a contact the reader may not see is neither named nor
// counted. A reader without the contact or relationship grant gets no field.
func attachMainContact(ctx context.Context, tx pgx.Tx, deals []crmcontracts.Deal) error {
	if len(deals) == 0 {
		return nil
	}
	// The committee is relationship rows naming contacts, so both grants are
	// asked; a reader missing either gets no field rather than a refused read.
	if !auth.ReadGranted(ctx, "contact") || !auth.ReadGranted(ctx, "relationship") {
		return nil
	}
	dealIDs := make([]ids.UUID, len(deals))
	for i := range deals {
		dealIDs[i] = ids.UUID(deals[i].Id)
	}
	seats, err := StakeholderSeats(ctx, tx, dealIDs)
	if err != nil {
		return err
	}
	chosen := make(map[ids.UUID]DealStakeholder, len(seats))
	contactIDs := make([]ids.UUID, 0, len(seats))
	for deal, committee := range seats {
		if len(committee) == 0 {
			continue
		}
		main := pickMainContact(committee)
		chosen[deal] = main
		contactIDs = append(contactIDs, main.ContactID)
	}
	names, err := contactNames(ctx, tx, contactIDs)
	if err != nil {
		return fmt.Errorf("deals: reading the names of a page's main contacts: %w", err)
	}
	for i := range deals {
		deal := ids.UUID(deals[i].Id)
		main, found := chosen[deal]
		if !found {
			continue
		}
		deals[i].MainContact = &crmcontracts.DealMainContact{
			ContactId: openapi_types.UUID(main.ContactID),
			Name:      names[main.ContactID],
			Role:      wireSeatRole(main.Role),
			Others:    distinctContacts(seats[deal]) - 1,
		}
	}
	return nil
}

// distinctContacts counts contacts, not seats: one contact may hold two
// roles on a committee and is still one contact to call.
func distinctContacts(committee []DealStakeholder) int {
	seen := make(map[ids.UUID]struct{}, len(committee))
	for _, seat := range committee {
		seen[seat.ContactID] = struct{}{}
	}
	return len(seen)
}

func wireSeatRole(role string) *string {
	if role == "" {
		return nil
	}
	return &role
}

// contactNames reads the names of contacts StakeholderSeats already admitted
// by row; the grant check here keeps the read safe for any later caller.
func contactNames(ctx context.Context, tx pgx.Tx, contactIDs []ids.UUID) (map[ids.UUID]string, error) {
	if err := auth.Require(ctx, "contact", principal.ActionRead); err != nil {
		return nil, err
	}
	out := make(map[ids.UUID]string, len(contactIDs))
	if len(contactIDs) == 0 {
		return out, nil
	}
	rows, err := tx.Query(ctx, `SELECT id, coalesce(full_name, '') FROM contact WHERE id = ANY($1)`, contactIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id ids.UUID
		var name string
		if err := rows.Scan(&id, &name); err != nil {
			return nil, err
		}
		out[id] = name
	}
	return out, rows.Err()
}
