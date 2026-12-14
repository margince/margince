// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

// The colleagues a Home row names: who owns the deal, who last talked to the
// buyer, and the newest exchange the waiting sentence reads.

import (
	"strings"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/margince/margince/backend/internal/compose/dealstatus"
	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// homePartiesNamed lists the colleagues a row may name.
func homePartiesNamed(f homeFacts) []ids.UUID {
	set := map[ids.UUID]bool{}
	add := func(id *ids.UUID) {
		if id != nil {
			set[*id] = true
		}
	}
	for _, d := range f.deals {
		add(d.OwnerID)
	}
	for _, h := range f.asked {
		add(h.HolderID)
	}
	for _, s := range f.sources {
		add(s.AuthorID)
	}
	for _, a := range f.touches {
		if by, ok := homeColleagueBy(a, ids.UUID{}); ok {
			set[by] = true
		}
	}
	return homeKeysOf(set)
}

// colleagueOf is the colleague who wrote an exchange. A mail counts only when it
// went out, because a buyer's mail has no colleague behind it.
func homeColleagueBy(a crmcontracts.Activity, _ ids.UUID) (ids.UUID, bool) {
	if ours, _ := activities.WroteItOurSide(a); a.Kind == crmcontracts.ActivityKindEmail && !ours {
		return ids.UUID{}, false
	}
	if a.Author != nil && a.Author.UserId != nil {
		return ids.UUID(*a.Author.UserId), true
	}
	if a.CreatedBy != nil && a.CreatedBy.ActorType == crmcontracts.PrincipalAttributionActorTypeHuman {
		if id, err := ids.Parse(strings.TrimPrefix(a.CreatedBy.ActorId, "human:")); err == nil {
			return id, true
		}
	}
	return ids.UUID{}, false
}

func homeParty(f homeFacts, id *ids.UUID) *crmcontracts.HomeDealParty {
	if id == nil {
		return nil
	}
	name, ok := f.users[*id]
	if !ok || name == "" {
		return nil
	}
	return &crmcontracts.HomeDealParty{Id: openapi_types.UUID(*id), Name: name}
}

// homeNewestExchange gives a waiting standing the newest call, mail or meeting
// the Home read found on the deal, by anyone and in either direction, when
// that is newer than the exchange the stored standing cites. Notes do not count.
// Only the sentence reads it, so the stored standing and the row's source stay.
func homeNewestExchange(f homeFacts, deal ids.UUID, shown dealstatus.Shown) dealstatus.Shown {
	newest, ok := f.lastExchange[deal]
	if !ok || shown.State != dealstatus.StateWaiting {
		return shown
	}
	if shown.Source.Kind != dealstatus.SourceExchange && shown.Source.Kind != dealstatus.SourceNone {
		return shown
	}
	if shown.EventAt != nil && !newest.After(*shown.EventAt) {
		return shown
	}
	shown.Source.Kind, shown.EventAt = dealstatus.SourceExchange, &newest
	return shown
}

// homeOwnerParty names the deal owner. An owner whose name the reader may not
// read still answers, but the party then carries no id and no name, so the
// row says "a colleague's deal" and leaks nothing.
func homeOwnerParty(f homeFacts, owner ids.UUID) *crmcontracts.HomeDealParty {
	if who := homeParty(f, &owner); who != nil {
		return who
	}
	return &crmcontracts.HomeDealParty{}
}

func homeColleagueOf(f homeFacts, d deals.HomeDeal, base *crmcontracts.HomeDealColleague) *crmcontracts.HomeDealColleague {
	out := base
	ensure := func() *crmcontracts.HomeDealColleague {
		if out == nil {
			out = &crmcontracts.HomeDealColleague{}
		}
		return out
	}
	if a, ok := f.touches[d.ID]; ok {
		if by, found := homeColleagueBy(a, f.reader); found && by != f.reader {
			if who := homeParty(f, &by); who != nil {
				ensure().LastContact = &crmcontracts.HomeColleagueContact{By: *who, Kind: string(a.Kind), At: a.OccurredAt}
			}
		}
	}
	holder, held := f.asked[d.ID]
	if at, withheld := f.withheld[d.ID]; !held && withheld && d.OwnerID != nil && *d.OwnerID != f.reader {
		// A standing is computed with the deal owner's access, so the owner can
		// open the source it rests on.
		holder, held = activities.HomeHolder{HolderID: d.OwnerID, At: at}, true
	}
	if held {
		if who := homeParty(f, holder.HolderID); who != nil {
			ensure().Holder = &crmcontracts.HomeColleagueHolder{By: *who, At: holder.At}
		}
	}
	return out
}
