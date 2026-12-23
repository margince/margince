// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

// The colleagues a Home row names: who owns the deal, who last talked to the
// buyer, and the newest exchange the waiting sentence reads.

import (
	"strings"

	openapi_types "github.com/oapi-codegen/runtime/types"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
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
		add(s.TaskAssignee)
	}
	for _, a := range f.touches {
		if by, ok := homeColleagueBy(a, ids.UUID{}); ok {
			set[by] = true
		}
	}
	return homeKeysOf(set)
}

// homeColleagueBy is the colleague who wrote an exchange. A mail or message counts
// only when it went out, even when a colleague logged the buyer's words.
func homeColleagueBy(a commonapi.Activity, _ ids.UUID) (ids.UUID, bool) {
	written := a.Kind == commonapi.ActivityKindEmail || a.Kind == commonapi.ActivityKindMessage
	if ours, _ := activities.WroteItOurSide(a); written && !ours {
		return ids.UUID{}, false
	}
	if a.Author != nil && a.Author.UserId != nil {
		return ids.UUID(*a.Author.UserId), true
	}
	if a.CreatedBy != nil && a.CreatedBy.ActorType == commonapi.PrincipalAttributionActorTypeHuman {
		if id, err := ids.Parse(strings.TrimPrefix(a.CreatedBy.ActorId, "human:")); err == nil {
			return id, true
		}
	}
	return ids.UUID{}, false
}

func homeParty(f homeFacts, id *ids.UUID) *commonapi.HomeDealParty {
	if id == nil {
		return nil
	}
	name, ok := f.users[*id]
	if !ok || name == "" {
		return nil
	}
	return &commonapi.HomeDealParty{Id: openapi_types.UUID(*id), Name: name}
}

// homeOwnerParty names the deal owner. An owner the reader may not name
// carries no id and no name. The row then says "a
// colleague's deal" and leaks nothing.
func homeOwnerParty(f homeFacts, owner ids.UUID) *commonapi.HomeDealParty {
	if who := homeParty(f, &owner); who != nil {
		return who
	}
	return &commonapi.HomeDealParty{}
}

func homeColleagueOf(f homeFacts, d deals.HomeDeal, base *commonapi.HomeDealColleague) *commonapi.HomeDealColleague {
	out := base
	ensure := func() *commonapi.HomeDealColleague {
		if out == nil {
			out = &commonapi.HomeDealColleague{}
		}
		return out
	}
	if a, ok := f.touches[d.ID]; ok {
		if by, found := homeColleagueBy(a, f.reader); found && by != f.reader {
			if who := homeParty(f, &by); who != nil {
				ensure().LastContact = &commonapi.HomeColleagueContact{By: *who, Kind: string(a.Kind), At: a.OccurredAt}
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
			ensure().Holder = &commonapi.HomeColleagueHolder{By: *who, At: holder.At}
		}
	}
	return out
}
