// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

// Building one Home deal row from the facts read for all of them.

import (
	"slices"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/margince/margince/backend/internal/compose/attention"
	"github.com/margince/margince/backend/internal/compose/dealstatus"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	dealsapi "github.com/margince/margince/backend/internal/contracts/deals"
	"github.com/margince/margince/backend/internal/modules/consent"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// homeStanding is the standing a deal shows. A deal whose standing has not been
// computed yet waits, with no source, until the writer reaches it. A held deal
// waits too, whatever its standing says.
func homeStanding(f homeFacts, d deals.HomeDeal, held bool) (dealstatus.Shown, dealstatus.StoredRead, bool) {
	read, ok := f.stored[d.ID]
	if !ok {
		return dealstatus.Shown{State: dealstatus.StateWaiting, Owner: dealstatus.OwnerBuyer, Source: dealstatus.Source{Kind: dealstatus.SourceNone}}, read, false
	}
	shown := dealstatus.StateAt(f.now, f.zones.For(d.OwnerID), read.Stored)
	if held {
		shown.State, shown.Owner = dealstatus.StateWaiting, dealstatus.OwnerBuyer
	}
	return shown, read, true
}

// citedActivities lists the activities the shown standings rest on.
func homeCited(f homeFacts) []ids.UUID {
	out := f.priorities.CheckSources()
	for _, d := range f.deals {
		if id, ok := f.priorities.Citation(d.ID); ok && !slices.Contains(out, id) {
			out = append(out, id)
		}
		shown, read, ok := homeStanding(f, d, false)
		if !ok {
			continue
		}
		if !shown.Source.ActivityID.IsZero() {
			out = append(out, shown.Source.ActivityID)
		}
		if read.Move != nil && read.Move.Action == dealstatus.ActionOpenTask {
			if task, found := dealstatus.NamedActivity(dealsapi.DealStatusCardMove{Arguments: read.Move.Arguments}); found && task != shown.Source.ActivityID {
				out = append(out, task)
			}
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
		shown, read, ok := homeStanding(f, d, false)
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

// buildHomeRows makes the rows in the order Home lists them, the reader's own
// deals first. It also sums the amounts the reader may see for the header.
func buildHomeRows(f homeFacts) (rows []commonapi.HomeDealRow, total int64, masked bool, unpriced int) {
	entries := make([]dealstatus.HomeEntry, 0, len(f.deals))
	for _, d := range f.deals {
		row, shown, read := homeRowFor(f, d)
		entries = append(entries, dealstatus.HomeEntry{
			Row: &row, Loc: f.zones.For(d.OwnerID), Shown: shown, Soft: homeSoftWeight(read),
			Colleague: d.OwnerID == nil || *d.OwnerID != f.reader,
		})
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
	rows = f.priorities.Order(entries, f.now, f.loc)
	return rows, total, masked, unpriced
}

func homeRowOf(f homeFacts, d deals.HomeDeal) commonapi.HomeDealRow {
	row, _, _ := homeRowFor(f, d)
	return row
}

// homeRowFor builds the row, and the standing and the evidence it shows. A row
// that gives advice the reader called not right is built again as a held row.
// That happens once the advice has its name, because the name covers the action.
func homeRowFor(f homeFacts, d deals.HomeDeal) (commonapi.HomeDealRow, dealstatus.Shown, dealstatus.StoredRead) {
	row, shown, read := homeRowBuilt(f, d, false)
	owner := d.OwnerID != nil && *d.OwnerID == f.reader
	if owner && dealstatus.GivesAdvice(row.State) {
		id := dealstatus.AdviceID(row, dealstatus.Evidence{SourceID: shown.Source.ActivityID, Readiness: read.ReadinessOf()})
		if mark, held := f.marks[d.ID]; held && mark.Reason != "" && mark.Fingerprint == id {
			row, shown, read = homeRowBuilt(f, d, true)
			row.NotRight = &commonapi.HomeDealNotRight{
				Reason: commonapi.HomeDealNotRightReason(mark.Reason), RecommendationId: id,
			}
		}
		row.RecommendationId = &id
	}
	if f.priorities.Describe(&row, f.sources[shown.Source.ActivityID].CreatedAt) {
		citeDealAdvice(f, &row)
	}
	if attention.MayCarryConversation(row) {
		source := f.sources[ids.UUID(*row.Action.TaskId)]
		if source.FollowUpMove != nil && source.FollowUpMove.Basis != nil {
			row.Action.FollowUpMove = source.FollowUpMove
			row.Action.TaskSubject = source.TaskTitle
		}
	}
	row.Source.Excerpt = homeExcerpt(f, row.Source)
	row.UnchangedSinceBrief = new(homeUnchanged(f, row))
	return row, shown, read
}

// homeExcerpt quotes the record a finished source cites, unless the source
// already carries its words.
func homeExcerpt(f homeFacts, source commonapi.HomeDealSource) *string {
	if source.Ref == nil || source.Kind == commonapi.HomeDealSourceKindNone || source.EmailExcerpt != nil || source.TaskTitle != nil {
		return nil
	}
	return f.sources[ids.UUID(source.Ref.Id)].Excerpt
}

func citeDealAdvice(f homeFacts, row *commonapi.HomeDealRow) {
	id, ok := f.priorities.Citation(ids.UUID(row.Id))
	// A live action already has a source, recipient and thread. A model citation cannot retarget it.
	if !ok || row.Action != nil {
		return
	}
	source, visible := f.sources[id]
	if !visible {
		row.Source = commonapi.HomeDealSource{Kind: commonapi.HomeDealSourceKindNone}
		return
	}
	if row.Source.Ref != nil && ids.UUID(row.Source.Ref.Id) == id {
		return
	}
	kind := dealstatus.SourceExchange
	switch source.Kind {
	case string(commonapi.ActivityKindTask):
		kind = dealstatus.SourceTask
	case string(commonapi.ActivityKindMeeting):
		kind = dealstatus.SourceMeeting
	}
	row.Source = homeSourceOf(f, dealstatus.Shown{Source: dealstatus.Source{Kind: kind, ActivityID: id}})
	row.Source.EmailExcerpt = source.EmailExcerpt
}

func homeRowBuilt(f homeFacts, d deals.HomeDeal, held bool) (commonapi.HomeDealRow, dealstatus.Shown, dealstatus.StoredRead) {
	shown, read, stored := homeStanding(f, d, held)
	owner := d.OwnerID != nil && *d.OwnerID == f.reader
	row := commonapi.HomeDealRow{
		Id: openapi_types.UUID(d.ID), Name: d.Name, State: commonapi.HomeDealRowState(shown.State),
		StageLabel: &d.StageLabel, ReaderRole: d.ReaderRole(f.reader),
		MoreRequests: read.MoreRequests, MoreRequestsAtLeast: read.MoreRequestsAtLeast,
		MailCoveragePartial: f.partial,
	}
	homeRowCompanyAndAmount(&row, d)
	madeAt := read.ComputedAt
	if !stored {
		madeAt = f.now
		row.AssessmentPending = new(true)
	}
	if d.PauseEndsAt != nil && d.PauseEndsAt.After(f.now) {
		row.PauseEndsAt = d.PauseEndsAt
	}
	_, hidden := f.withheld[d.ID]
	withheld := read.WithheldSource != nil && (hidden || f.withheld == nil)
	evidence := dealstatus.HomeEvidence{Withheld: withheld, Stored: stored, Newest: f.lastExchange[d.ID], PauseEndsAt: row.PauseEndsAt}
	ownerZone := f.zones.For(d.OwnerID)
	evidence.DescribeForecast(&row, d, f.now, ownerZone, held)
	row.Sentence = dealstatus.HomeContext(f.language, f.now, ownerZone, shown, len(read.Readiness), evidence).Sentence(madeAt)
	row.Source = homeSourceOf(f, shown)
	if !held && read.WithheldSource == nil {
		dealstatus.DescribeHomeMail(&row, f.sources[shown.Source.ActivityID], f.lastExchange[d.ID], f.language)
	}
	row.Due = homeRowDue(shown, f.now)
	row.NewSinceBrief = f.brief != nil && shown.EventAt != nil && shown.EventAt.After(*f.brief)
	row.SoftSignal = homeSoftSignal(shown, read)
	contact, action := homeRowAction(f, read, shown, &row)
	row.Contact = contact
	row.CountsForToday = owner && homeActionDoable(action, contact)
	// The deal owner gets the action. Other readers see the owner.
	if owner {
		row.Action = action
	} else if d.OwnerID != nil {
		row.Colleague = &commonapi.HomeDealColleague{Answering: homeOwnerParty(f, *d.OwnerID)}
	}
	row.Colleague = homeColleagueOf(f, d, row.Colleague)
	// A failed send turns a waiting row to Review, and Home sorts by the state it shows.
	shown.State = dealstatus.State(row.State)
	return row, shown, read
}

func homeRowDue(shown dealstatus.Shown, now time.Time) *commonapi.HomeDealDue {
	if shown.DueAt == nil {
		return nil
	}
	due := &commonapi.HomeDealDue{At: *shown.DueAt, HasTime: shown.DueHasTime, Owner: commonapi.HomeDealDueOwner(shown.Owner)}
	if dealstatus.WindowPassed(shown, now) {
		due.WindowPassed = new(true)
	}
	return due
}

// homeRowAction picks the row's action and the contact it is about. A row with
// a failed delivery has none, and a paused deal keeps only an open task.
func homeRowAction(f homeFacts, read dealstatus.StoredRead, shown dealstatus.Shown, row *commonapi.HomeDealRow) (*commonapi.HomeDealContact, *commonapi.HomeDealAction) {
	contact, action := homeActionOf(f, read, shown)
	if dealstatus.WindowPassed(shown, f.now) && contact != nil {
		// The buyer's time is gone, so the move is to offer another by mail.
		if offer := homeReachAction(contact, commonapi.HomeDealActionKindEmail); offer != nil {
			action = offer
		}
	}
	if row.Source.DeliveryIssue != nil || row.PauseEndsAt != nil && (action == nil || action.Kind != commonapi.HomeDealActionKindOpenTask) {
		action = nil
	}
	return contact, action
}

// homeActionDoable is whether an action can be done today: an open task, or a
// reach the contact permits.
func homeActionDoable(action *commonapi.HomeDealAction, contact *commonapi.HomeDealContact) bool {
	return action != nil && (action.Kind == commonapi.HomeDealActionKindOpenTask || contact == nil || contact.Call.Permitted || contact.Email.Permitted)
}

// homeRowCompanyAndAmount puts the company and the amount on a row, as far as the
// reader may see them.
func homeRowCompanyAndAmount(row *commonapi.HomeDealRow, d deals.HomeDeal) {
	if d.CompanyID != nil && d.CompanyName != nil {
		row.Company = &struct {
			Id   openapi_types.UUID `json:"id"` //nolint:staticcheck // the generated contract type spells it Id
			Name string             `json:"name"`
		}{Id: openapi_types.UUID(*d.CompanyID), Name: *d.CompanyName}
	}
	if d.AmountMasked {
		row.AmountMasked = new(true)
	} else if d.AmountMinor != nil {
		row.Amount = &commonapi.Money{AmountMinor: d.AmountMinor, Currency: d.Currency}
	}
}

func homeSourceOf(f homeFacts, shown dealstatus.Shown) commonapi.HomeDealSource {
	src := commonapi.HomeDealSource{Kind: commonapi.HomeDealSourceKind(shown.Source.Kind)}
	if shown.EventAt != nil {
		src.At = shown.EventAt
	}
	outline, ok := f.sources[shown.Source.ActivityID]
	if shown.Source.ActivityID == (ids.UUID{}) || !ok {
		return src
	}
	src.TaskTitle = outline.TaskTitle
	if who := homeParty(f, outline.TaskAssignee); who != nil && who.Name != "" {
		src.TaskAssignee = &who.Name
		if ids.UUID(who.Id) != f.reader {
			src.TaskAssigneeId = &who.Id
		}
	}
	src.At = &outline.OccurredAt
	if src.Kind == commonapi.HomeDealSourceKindTask {
		src.At = &outline.CreatedAt
	}
	src.ActivityKind = &outline.Kind
	src.IsReply = &outline.IsReply
	if outline.BookedByBuyer {
		src.BookedAt = &outline.CreatedAt
	}
	src.Ref = &commonapi.AttentionSubject{Type: commonapi.AttentionSubjectTypeActivity, Id: openapi_types.UUID(outline.ID)}
	if outline.AuthorID != nil && !outline.Inbound {
		src.Party = homeParty(f, outline.AuthorID)
	} else if outline.ContactID != nil {
		if c, found := f.contacts[*outline.ContactID]; found {
			src.Party = &commonapi.HomeDealParty{Id: openapi_types.UUID(c.ID), Name: c.Name}
		}
	}
	return src
}

// homeActionOf decides the one action and the contact it is about, from the
// channels the contact may be reached on. A contact who may be neither called
// nor mailed leaves the row with no action and a list of what is missing.
func homeActionOf(f homeFacts, read dealstatus.StoredRead, shown dealstatus.Shown) (*commonapi.HomeDealContact, *commonapi.HomeDealAction) {
	id := homeActionContact(f, read, shown.Source)
	var contact *commonapi.HomeDealContact
	if id != nil {
		if c, ok := f.contacts[*id]; ok {
			guard, answered := f.guards[c.ID]
			contact = homeContactOf(c, guard, f.guards != nil && answered, f.now)
		}
	}
	if shown.State == dealstatus.StateWaiting || shown.State == dealstatus.StateScheduled {
		return contact, nil
	}
	if f.reviewed && (shown.State == dealstatus.StateSuggested ||
		read.Move != nil && dealstatus.CommercialMove(read.Move.Action, read.Move.Arguments)) {
		return contact, nil
	}
	if shown.State == dealstatus.StateSuggested {
		if contact == nil {
			return nil, nil
		}
		return contact, homeReachAction(contact, commonapi.HomeDealActionKindCall, commonapi.HomeDealActionKindEmail)
	}
	if read.Move == nil {
		return contact, nil
	}
	return contact, homeMoveAction(contact, read)
}

// homeReachAction is the first of kinds the contact may be reached by, nil
// when none is permitted.
func homeReachAction(contact *commonapi.HomeDealContact, kinds ...commonapi.HomeDealActionKind) *commonapi.HomeDealAction {
	for _, kind := range kinds {
		channel := contact.Email
		if kind == commonapi.HomeDealActionKindCall {
			channel = contact.Call
		}
		if channel.Permitted {
			return homeActionAbout(contact, kind)
		}
	}
	return nil
}

// homeMoveAction is the action of the move a standing holds.
func homeMoveAction(contact *commonapi.HomeDealContact, read dealstatus.StoredRead) *commonapi.HomeDealAction {
	switch read.Move.Action {
	case dealstatus.ActionDraftEmail:
		if contact == nil {
			return homeActionAbout(nil, commonapi.HomeDealActionKindEmail)
		}
		return homeReachAction(contact, commonapi.HomeDealActionKindEmail, commonapi.HomeDealActionKindCall)
	case dealstatus.ActionOpenTask:
		a := homeActionAbout(contact, commonapi.HomeDealActionKindOpenTask)
		if task, ok := dealstatus.NamedActivity(dealsapi.DealStatusCardMove{Arguments: read.Move.Arguments}); ok {
			a.TaskId = new(openapi_types.UUID(task))
		}
		return a
	case dealstatus.ActionCreateTask:
		return homeActionAbout(contact, commonapi.HomeDealActionKindCreateTask)
	case dealstatus.ActionOpenMeetingBrief:
		return homeActionAbout(contact, commonapi.HomeDealActionKindOpenMeetingBrief)
	case dealstatus.ActionBringInManager:
		return homeActionAbout(contact, commonapi.HomeDealActionKindBringInManager)
	}
	return nil
}

// homeActionAbout names the contact on the button when the row has one.
func homeActionAbout(contact *commonapi.HomeDealContact, kind commonapi.HomeDealActionKind) *commonapi.HomeDealAction {
	a := &commonapi.HomeDealAction{Kind: kind}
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
func homeContactOf(c contacts.HomeContact, guard consent.ChannelGuards, guarded bool, now time.Time) *commonapi.HomeDealContact {
	out := &commonapi.HomeDealContact{
		Id: openapi_types.UUID(c.ID), Name: c.Name, HasPhone: c.HasPhone, HasEmail: c.HasEmail, Missing: []string{},
		TimeZone: homeContactZone(c.Country, now),
	}
	if c.Phone != "" {
		out.Phone = &c.Phone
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
func channelPermission(g consent.ChannelGuard, hasMeans bool, noObjection string) commonapi.HomeChannelPermission {
	verdict := commonapi.HomeChannelPermissionVerdict(g.Verdict)
	blocked := verdict == commonapi.HomeChannelPermissionVerdictBlocked && (noObjection == "" || g.ReasonCode != noObjection)
	out := commonapi.HomeChannelPermission{
		Verdict: verdict, Permitted: hasMeans && !blocked,
		ConsentRecorded: verdict != commonapi.HomeChannelPermissionVerdictUnknown,
	}
	if g.ReasonCode != "" {
		out.ReasonCode = &g.ReasonCode
	}
	return out
}

// unreadPermission is what a channel shows when no guard was read. Nothing is permitted.
func unreadPermission() commonapi.HomeChannelPermission {
	return commonapi.HomeChannelPermission{Verdict: commonapi.HomeChannelPermissionVerdictUnknown}
}
