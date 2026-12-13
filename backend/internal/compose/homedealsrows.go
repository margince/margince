// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

// Building one Home deal row from the facts read for all of them.

import (
	"slices"
	"strings"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/margince/margince/backend/internal/compose/dealstatus"
	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/consent"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// homeShown is the standing a deal shows now. A deal whose standing has not been
// computed yet waits, with no source, until the writer reaches it. A deal whose
// advice the reader marked "Not right" waits too, while the advice is the same.
func homeShown(f homeFacts, id ids.UUID) (dealstatus.Shown, dealstatus.StoredRead, bool) {
	shown, read, ok := homeStanding(f, id)
	if _, held := homeNotRight(f, id, shown, read); held {
		shown.State, shown.Owner = dealstatus.StateWaiting, dealstatus.OwnerBuyer
	}
	return shown, read, ok
}

// homeStanding is the standing as the rules left it, before any mark.
func homeStanding(f homeFacts, id ids.UUID) (dealstatus.Shown, dealstatus.StoredRead, bool) {
	read, ok := f.stored[id]
	if !ok {
		return dealstatus.Shown{State: dealstatus.StateWaiting, Owner: dealstatus.OwnerBuyer, Source: dealstatus.Source{Kind: dealstatus.SourceNone}}, read, false
	}
	return dealstatus.StateAt(f.now, f.loc, read.Stored), read, true
}

// homeRecommendation names the advice a deal's row gives, as the rules left it.
func homeRecommendation(shown dealstatus.Shown, read dealstatus.StoredRead) string {
	pieces := make([]ids.UUID, 0, len(read.Readiness))
	for _, piece := range read.Readiness {
		pieces = append(pieces, piece.ActivityID)
	}
	return dealstatus.RecommendationID(shown, pieces)
}

// homeNotRight is the reader's "Not right" mark on a deal and whether it still
// holds. It holds while the advice is the one the reader refused. New evidence
// changes the advice, and the mark then no longer matches.
func homeNotRight(f homeFacts, id ids.UUID, shown dealstatus.Shown, read dealstatus.StoredRead) (dealstatus.SetAsideMark, bool) {
	mark, ok := f.marks[id]
	if !ok || mark.Reason == "" {
		return mark, false
	}
	rec := homeRecommendation(shown, read)
	return mark, rec != "" && rec == mark.Fingerprint
}

// citedActivities lists the activities the shown standings rest on.
func homeCited(f homeFacts) []ids.UUID {
	var out []ids.UUID
	for _, d := range f.deals {
		if shown, _, ok := homeShown(f, d.ID); ok && shown.Source.ActivityID != (ids.UUID{}) {
			out = append(out, shown.Source.ActivityID)
		}
	}
	return out
}

// homeWithheld is the source each standing rests on, by deal, when the reader may not open it.
func homeWithheld(f homeFacts) map[ids.UUID]ids.UUID {
	out := map[ids.UUID]ids.UUID{}
	for deal, read := range f.stored {
		if read.WithheldSource != nil {
			out[deal] = *read.WithheldSource
		}
	}
	return out
}

// homeActionContact is the contact a deal's action is about. It is the one
// the move names, else the one the cited passage concerns, else the first the
// standing names.
func homeActionContact(f homeFacts, read dealstatus.StoredRead, source dealstatus.Source) *ids.UUID {
	if read.Move != nil && len(read.Move.Contacts) > 0 {
		return &read.Move.Contacts[0]
	}
	if s, ok := f.sources[source.ActivityID]; ok && s.ContactID != nil {
		return s.ContactID
	}
	if len(read.Contacts) > 0 {
		return &read.Contacts[0]
	}
	return nil
}

func homeContactsNamed(f homeFacts) []ids.UUID {
	var out []ids.UUID
	for _, d := range f.deals {
		shown, read, ok := homeShown(f, d.ID)
		if !ok {
			continue
		}
		if c := homeActionContact(f, read, shown.Source); c != nil {
			out = append(out, *c)
		}
	}
	for _, s := range f.sources {
		if s.ContactID != nil {
			out = append(out, *s.ContactID)
		}
	}
	slices.SortFunc(out, func(a, b ids.UUID) int { return slices.Compare(a[:], b[:]) })
	return slices.Compact(out)
}

func homeKeysOf[V any](m map[ids.UUID]V) []ids.UUID {
	out := make([]ids.UUID, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}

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

// buildHomeRows makes the rows in the order Home lists them, and the header's
// sum of the amounts the reader may see.
func buildHomeRows(f homeFacts) (rows []crmcontracts.HomeDealRow, total int64, masked bool, unpriced int) {
	entries := make([]dealstatus.HomeEntry, 0, len(f.deals))
	byID := make(map[ids.UUID]crmcontracts.HomeDealRow, len(f.deals))
	for _, d := range f.deals {
		shown, read, _ := homeShown(f, d.ID)
		entries = append(entries, dealstatus.HomeEntry{DealID: d.ID, Shown: shown, Soft: homeSoftWeight(read)})
		byID[d.ID] = homeRowOf(f, d)
		masked = masked || d.AmountMasked
		switch {
		case d.BaseMinor != nil:
			total += *d.BaseMinor
		case d.AmountMinor != nil:
			// A visible amount the estate cannot price is left out of the sum and
			// counted, as the Worklist's readings do. It is never added as zero.
			unpriced++
		}
	}
	dealstatus.OrderHome(entries, f.now, f.loc)
	rows = make([]crmcontracts.HomeDealRow, 0, len(entries))
	for i, e := range entries {
		row := byID[e.DealID]
		row.Rank = i
		rows = append(rows, row)
	}
	return rows, total, masked, unpriced
}

func homeRowOf(f homeFacts, d deals.HomeDeal) crmcontracts.HomeDealRow {
	shown, read, stored := homeShown(f, d.ID)
	owner := d.OwnerID != nil && *d.OwnerID == f.reader
	row := crmcontracts.HomeDealRow{
		Id: openapi_types.UUID(d.ID), Name: d.Name, State: crmcontracts.HomeDealRowState(shown.State),
		StageLabel: &d.StageLabel, ReaderRole: homeReaderRole(d, f.reader),
		MoreRequests: read.MoreRequests, MoreRequestsAtLeast: read.MoreRequestsAtLeast,
		MailCoveragePartial: f.partial, CountsForToday: true,
	}
	homeRowCompanyAndAmount(&row, d)
	madeAt := read.ComputedAt
	if !stored {
		madeAt = f.now
	}
	_, held := f.withheld[d.ID]
	withheld := read.WithheldSource != nil && (held || f.withheld == nil)
	row.Sentence = crmcontracts.HomeDealSentence{
		Text:   dealstatus.HomeSentence(f.language, f.now, f.loc, shown, len(read.Readiness), withheld),
		MadeBy: crmcontracts.HomeDealSentenceMadeByRule, MadeAt: madeAt,
	}
	row.Source = homeSourceOf(f, shown)
	if shown.DueAt != nil {
		row.Due = &crmcontracts.HomeDealDue{At: *shown.DueAt, HasTime: shown.DueHasTime, Owner: crmcontracts.HomeDealDueOwner(shown.Owner)}
	}
	row.NewSinceBrief = f.brief != nil && shown.EventAt != nil && shown.EventAt.After(*f.brief)
	row.UnchangedSinceBrief = new(homeUnchanged(f, shown, row.NewSinceBrief))
	homeAdvice(f, d, &row, owner)
	row.SoftSignal = homeSoftSignal(shown, read)
	contact, action := homeActionOf(f, read, shown)
	row.Contact = contact
	if contact != nil && !contact.Call.Permitted && !contact.Email.Permitted {
		row.CountsForToday = false
	}
	// The deal owner answers. A reader who is only the account owner sees who does.
	if owner {
		row.Action = action
	} else if d.OwnerID != nil {
		row.Colleague = &crmcontracts.HomeDealColleague{Answering: homeParty(f, d.OwnerID)}
	}
	row.Colleague = homeColleagueOf(f, d, row.Colleague)
	return row
}

func homeReaderRole(d deals.HomeDeal, reader ids.UUID) crmcontracts.HomeDealRowReaderRole {
	owner := d.OwnerID != nil && *d.OwnerID == reader
	accountOwner := d.CompanyOwnerID != nil && *d.CompanyOwnerID == reader
	switch {
	case owner && accountOwner:
		return crmcontracts.HomeDealRowReaderRoleBoth
	case owner:
		return crmcontracts.HomeDealRowReaderRoleDealOwner
	case accountOwner:
		return crmcontracts.HomeDealRowReaderRoleAccountOwner
	}
	return crmcontracts.HomeDealRowReaderRoleViewer
}

// homeRowCompanyAndAmount puts the company and the amount on a row, as far as the
// reader may see them.
func homeRowCompanyAndAmount(row *crmcontracts.HomeDealRow, d deals.HomeDeal) {
	if d.CompanyID != nil && d.CompanyName != nil {
		row.Company = &struct {
			Id   openapi_types.UUID `json:"id"` //nolint:staticcheck // the generated contract type spells it Id
			Name string             `json:"name"`
		}{Id: openapi_types.UUID(*d.CompanyID), Name: *d.CompanyName}
	}
	if d.AmountMasked {
		row.AmountMasked = new(true)
	} else if d.AmountMinor != nil {
		row.Amount = &crmcontracts.Money{AmountMinor: d.AmountMinor, Currency: d.Currency}
	}
}

func homeSourceOf(f homeFacts, shown dealstatus.Shown) crmcontracts.HomeDealSource {
	src := crmcontracts.HomeDealSource{Kind: crmcontracts.HomeDealSourceKind(shown.Source.Kind)}
	if shown.EventAt != nil {
		src.At = shown.EventAt
	}
	outline, ok := f.sources[shown.Source.ActivityID]
	if shown.Source.ActivityID == (ids.UUID{}) || !ok {
		return src
	}
	src.At = &outline.OccurredAt
	src.Ref = &crmcontracts.AttentionSubject{Type: crmcontracts.AttentionSubjectTypeActivity, Id: openapi_types.UUID(outline.ID)}
	if outline.AuthorID != nil && !outline.Inbound {
		src.Party = homeParty(f, outline.AuthorID)
	} else if outline.ContactID != nil {
		if c, found := f.contacts[*outline.ContactID]; found {
			src.Party = &crmcontracts.HomeDealParty{Id: openapi_types.UUID(c.ID), Name: c.Name}
		}
	}
	return src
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

// homeActionOf decides the one action and the contact it is about, from the
// channels the contact may be reached on. A contact who may be neither called
// nor mailed leaves the row with no action and a list of what is missing.
func homeActionOf(f homeFacts, read dealstatus.StoredRead, shown dealstatus.Shown) (*crmcontracts.HomeDealContact, *crmcontracts.HomeDealAction) {
	id := homeActionContact(f, read, shown.Source)
	var contact *crmcontracts.HomeDealContact
	if id != nil {
		if c, ok := f.contacts[*id]; ok {
			guard, answered := f.guards[c.ID]
			contact = homeContactOf(c, guard, f.guards != nil && answered)
		}
	}
	if shown.State == dealstatus.StateWaiting || shown.State == dealstatus.StateScheduled {
		return contact, nil
	}
	if shown.State == dealstatus.StateSuggested {
		if contact == nil {
			return nil, nil
		}
		return contact, homeReachAction(contact, crmcontracts.HomeDealActionKindCall, crmcontracts.HomeDealActionKindEmail)
	}
	if read.Move == nil {
		return contact, nil
	}
	return contact, homeMoveAction(contact, read)
}

// homeReachAction is the first of kinds the contact may be reached by, nil
// when none is permitted.
func homeReachAction(contact *crmcontracts.HomeDealContact, kinds ...crmcontracts.HomeDealActionKind) *crmcontracts.HomeDealAction {
	for _, kind := range kinds {
		channel := contact.Email
		if kind == crmcontracts.HomeDealActionKindCall {
			channel = contact.Call
		}
		if channel.Permitted {
			return homeActionAbout(contact, kind)
		}
	}
	return nil
}

// homeMoveAction is the action of the move a standing holds.
func homeMoveAction(contact *crmcontracts.HomeDealContact, read dealstatus.StoredRead) *crmcontracts.HomeDealAction {
	switch read.Move.Action {
	case dealstatus.ActionDraftEmail:
		if contact == nil {
			return homeActionAbout(nil, crmcontracts.HomeDealActionKindEmail)
		}
		return homeReachAction(contact, crmcontracts.HomeDealActionKindEmail, crmcontracts.HomeDealActionKindCall)
	case dealstatus.ActionOpenTask:
		a := homeActionAbout(contact, crmcontracts.HomeDealActionKindOpenTask)
		if task, ok := dealstatus.NamedActivity(crmcontracts.DealStatusCardMove{Arguments: read.Move.Arguments}); ok {
			a.TaskId = new(openapi_types.UUID(task))
		}
		return a
	case dealstatus.ActionCreateTask:
		return homeActionAbout(contact, crmcontracts.HomeDealActionKindCreateTask)
	case dealstatus.ActionOpenMeetingBrief:
		return homeActionAbout(contact, crmcontracts.HomeDealActionKindOpenMeetingBrief)
	case dealstatus.ActionBringInManager:
		return homeActionAbout(contact, crmcontracts.HomeDealActionKindBringInManager)
	}
	return nil
}

// homeActionAbout names the contact on the button when the row has one.
func homeActionAbout(contact *crmcontracts.HomeDealContact, kind crmcontracts.HomeDealActionKind) *crmcontracts.HomeDealAction {
	a := &crmcontracts.HomeDealAction{Kind: kind}
	a.Label.Verb = string(kind)
	if contact != nil && contact.Name != "" {
		named := contact.Name
		a.Label.Object = &named
	}
	return a
}

// homeContactOf states how a contact may be reached. A guard that answered
// `unknown` leaves each channel as the means allow, with no consent recorded.
// A guard that was not read, or has no answer for this contact, fails closed:
// no channel is permitted.
func homeContactOf(c contacts.HomeContact, guard consent.ChannelGuards, guarded bool) *crmcontracts.HomeDealContact {
	out := &crmcontracts.HomeDealContact{
		Id: openapi_types.UUID(c.ID), Name: c.Name, HasPhone: c.HasPhone, HasEmail: c.HasEmail, Missing: []string{},
		TimeZone: homeContactZone(c.Country),
	}
	out.Email = channelPermission(guard.Email, c.HasEmail, "")
	out.Call = channelPermission(guard.Phone, c.HasPhone, consent.ReasonNoCallPath)
	if !guarded {
		out.Email, out.Call = unreadPermission(), unreadPermission()
		out.Missing = append(out.Missing, "consent_unread")
	}
	if !c.HasPhone {
		out.Missing = append(out.Missing, "no_phone")
	} else if guarded && guard.Phone.Verdict == consent.VerdictBlocked && guard.Phone.ReasonCode != consent.ReasonNoCallPath {
		out.Missing = append(out.Missing, "phone_blocked")
	}
	if !c.HasEmail {
		out.Missing = append(out.Missing, "no_email")
	} else if guarded && guard.Email.Verdict == consent.VerdictBlocked {
		out.Missing = append(out.Missing, "email_blocked")
	}
	return out
}

// channelPermission turns a verdict and the means into what a row shows. The
// phone purpose is dormant and always answers `no_call_path`. That is no
// objection of the contact, so the phone passes it as noObjection and a number
// still allows a call.
func channelPermission(g consent.ChannelGuard, hasMeans bool, noObjection string) crmcontracts.HomeChannelPermission {
	verdict := crmcontracts.HomeChannelPermissionVerdict(g.Verdict)
	blocked := verdict == crmcontracts.HomeChannelPermissionVerdictBlocked && (noObjection == "" || g.ReasonCode != noObjection)
	out := crmcontracts.HomeChannelPermission{
		Verdict: verdict, Permitted: hasMeans && !blocked,
		ConsentRecorded: verdict != crmcontracts.HomeChannelPermissionVerdictUnknown,
	}
	if g.ReasonCode != "" {
		out.ReasonCode = &g.ReasonCode
	}
	return out
}

// unreadPermission is what a channel shows when no guard was read. Nothing is permitted.
func unreadPermission() crmcontracts.HomeChannelPermission {
	return crmcontracts.HomeChannelPermission{Verdict: crmcontracts.HomeChannelPermissionVerdictUnknown}
}
