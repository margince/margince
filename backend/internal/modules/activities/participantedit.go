// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

// Changing who took part in a call or meeting after it was logged by hand.
//
// A contact is two facts, the activity_link row and the activity_participant
// row. Both are written here, so History and the relationship fold agree.
// A colleague is a participant row alone.

import (
	"bytes"
	"context"
	"fmt"
	"slices"

	"github.com/jackc/pgx/v5"
	openapi_types "github.com/oapi-codegen/runtime/types"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

const fieldAttendeeContactIDs = "attendee_contact_ids"

// participantEdit is the difference between the stored attendees of an entry and
// the lists a patch named. A nil edit means the patch changed nobody.
type participantEdit struct {
	direction                      *string
	addContacts, dropContacts      []ids.UUID
	addColleagues, dropColleagues  []ids.UUID
	contactsBefore, contactsAfter  []ids.UUID
	colleagueBefore, colleagueNext []ids.UUID
}

// changedMarker is the event's participants_changed flag: set when the edit wrote anybody.
func (e *participantEdit) changedMarker() *bool {
	if e == nil {
		return nil
	}
	return new(true)
}

func (in UpdateActivityInput) editsParticipants() bool {
	return in.AttendeeContactIDs != nil || in.AttendeeUserIDs != nil
}

// lockParticipantEdit takes the locks that a link and participant write needs.
// It takes them in relinkActivityRow's order. First the records whose
// last-activity clocks move, then the attendee writes, and last the activity row.
func (in UpdateActivityInput) lockParticipantEdit(ctx context.Context, tx pgx.Tx, id ids.ActivityID) error {
	if !in.editsParticipants() {
		return nil
	}
	links, err := storedLinks(ctx, tx, id)
	if err != nil {
		return err
	}
	if in.AttendeeContactIDs != nil {
		for _, contact := range *in.AttendeeContactIDs {
			links = append(links, ActivityLinkInput{EntityType: linkEntityContact, EntityID: contact})
		}
	}
	if err := storekit.LockLastActivityTargets(ctx, tx, lastActivityTargets(links)); err != nil {
		return err
	}
	return storekit.LockMeetingAttendeeWrites(ctx, tx, id.UUID)
}

// storedLinks reads each link row of the activity, whether or not the caller sees its target.
func storedLinks(ctx context.Context, tx pgx.Tx, id ids.ActivityID) ([]ActivityLinkInput, error) {
	rows, err := tx.Query(ctx, `SELECT entity_type, `+linkIDCoalesce+` FROM activity_link WHERE activity_id = $1`, id)
	if err != nil {
		return nil, fmt.Errorf("activities: reading where the activity is filed: %w", err)
	}
	links, err := pgx.CollectRows(rows, pgx.RowToStructByPos[ActivityLinkInput])
	if err != nil {
		return nil, fmt.Errorf("activities: reading where the activity is filed: %w", err)
	}
	return links, nil
}

// planParticipantEdit checks a patch's attendee lists against the stored row
// and answers what has to change. It writes nothing, so an unchanged list costs
// no version, audit row or event. A held row is left to the update trigger.
func (in UpdateActivityInput) planParticipantEdit(
	ctx context.Context, tx pgx.Tx, id ids.ActivityID, current crmcontracts.Activity, held bool,
) (*participantEdit, error) {
	if !in.editsParticipants() || held {
		return nil, nil //nolint:nilnil // a nil edit is "nothing to write"; every participantEdit method answers it
	}
	if err := admitParticipantEntry(ctx, tx, id, current, in); err != nil {
		return nil, err
	}
	edit := &participantEdit{}
	if current.Direction != nil {
		edit.direction = new(string(*current.Direction))
	}
	if in.AttendeeContactIDs != nil {
		if err := edit.planContacts(ctx, tx, id, string(current.Kind), *in.AttendeeContactIDs); err != nil {
			return nil, err
		}
	}
	if in.AttendeeUserIDs != nil {
		if err := edit.planColleagues(ctx, tx, id, *in.AttendeeUserIDs); err != nil {
			return nil, err
		}
	}
	if len(edit.addContacts)+len(edit.dropContacts)+len(edit.addColleagues)+len(edit.dropColleagues) == 0 {
		return nil, nil //nolint:nilnil // a nil edit is "nothing to write"; every participantEdit method answers it
	}
	return edit, nil
}

// onlyMeetingOrCall names the kinds that carry attendees in a refusal.
const onlyMeetingOrCall = "a meeting or call"

// admitParticipantEntry refuses an entry whose attendees are not ours to edit.
// A kind with no attendees is refused. So is a meeting or call that a
// calendar captured or manages, because its guest list follows the calendar.
func admitParticipantEntry(ctx context.Context, tx pgx.Tx, id ids.ActivityID, current crmcontracts.Activity, in UpdateActivityInput) error {
	if current.Kind != crmcontracts.ActivityKindMeeting && current.Kind != crmcontracts.ActivityKindCall {
		field := fieldAttendeeUserIDs
		if in.AttendeeContactIDs != nil {
			field = fieldAttendeeContactIDs
		}
		return &KindFieldError{Field: field, Only: onlyMeetingOrCall}
	}
	var calendarBound bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM activity_identity
		WHERE activity_id = $1 AND identity_kind = $2)`, id, IdentityKindMeeting).Scan(&calendarBound); err != nil {
		return fmt.Errorf("activities: reading whether a calendar holds the meeting: %w", err)
	}
	if calendarBound || current.Source != "manual" || calendarManaged(current) {
		return &SchedulingArgumentError{
			Field:   KindMeeting,
			Code:    "calendar_managed",
			Message: "The guests of a calendar meeting follow its calendar invitation",
		}
	}
	return nil
}

func (e *participantEdit) planContacts(ctx context.Context, tx pgx.Tx, id ids.ActivityID, kind string, requested []ids.UUID) error {
	if len(requested) > maxActivityLinks {
		return &AttendeeListError{Field: fieldAttendeeContactIDs, Code: "too_many_attendees", Message: fmt.Sprintf(
			"a logged activity may name at most %d contacts who took part; this one names %d", maxActivityLinks, len(requested))}
	}
	want := sortedUnique(requested)
	visible, err := visibleRelinkTargets(ctx, tx, id, linkEntityContact, linkColumn(linkEntityContact))
	if err != nil {
		return err
	}
	visible = sortedUnique(visible)
	e.contactsBefore = visible
	e.addContacts = difference(want, visible)
	e.dropContacts = difference(visible, want)
	if len(e.addContacts)+len(e.dropContacts) == 0 {
		return nil
	}
	filed, err := visibleLinkTotal(ctx, tx, id)
	if err != nil {
		return err
	}
	links, err := storedLinks(ctx, tx, id)
	if err != nil {
		return err
	}
	change := len(e.addContacts) - len(e.dropContacts)
	switch {
	case filed+change < 1:
		return &AttendeeListError{Field: fieldAttendeeContactIDs, Code: "would_leave_unfiled", Message: "removing these contacts " +
			"would leave the entry filed under no record; file it under a deal or keep a contact"}
	case len(links)+change > maxActivityLinks:
		return &AttendeeListError{Field: fieldAttendeeContactIDs, Code: "too_many_links", Message: fmt.Sprintf(
			"an activity may be filed under at most %d records", maxActivityLinks)}
	}
	e.contactsAfter = sortedUnique(slices.Concat(difference(visible, e.dropContacts), e.addContacts))
	return e.probeAddedContacts(ctx, tx, kind, links)
}

// visibleLinkTotal counts the links of the entry whose targets the caller sees.
// A link outside their row scope never moves an answer or an error they get.
func visibleLinkTotal(ctx context.Context, tx pgx.Tx, id ids.ActivityID) (int, error) {
	total := 0
	for _, entityType := range []string{linkEntityContact, linkEntityCompany, linkEntityDeal, linkEntityLead, linkEntityProject} {
		targets, err := visibleRelinkTargets(ctx, tx, id, entityType, linkColumn(entityType))
		if err != nil {
			return 0, fmt.Errorf("activities: counting where the activity is filed: %w", err)
		}
		total += len(targets)
	}
	return total, nil
}

// probeAddedContacts asks each added contact what logging the entry asked of it.
// A contact the caller may not see is refused as not found, and never named.
func (e *participantEdit) probeAddedContacts(ctx context.Context, tx pgx.Tx, kind string, links []ActivityLinkInput) error {
	attendees, err := attendeesNeedOnlySight(ctx, tx, kind, links)
	if err != nil {
		return err
	}
	for _, contact := range e.addContacts {
		link := ActivityLinkInput{EntityType: linkEntityContact, EntityID: contact}
		if err := gateFor(nil, attendees, link)(ctx, tx, link); err != nil {
			return auth.NameMissingReference(fieldAttendeeContactIDs, err)
		}
		if err := CheckActivityLinkKind(kind, link); err != nil {
			return err
		}
	}
	return nil
}

func (e *participantEdit) planColleagues(ctx context.Context, tx pgx.Tx, id ids.ActivityID, requested []ids.UserID) error {
	want, err := distinctColleagues(requested)
	if err != nil {
		return err
	}
	rows, err := tx.Query(ctx, `SELECT ap.user_id, ap.role FROM activity_participant ap
		JOIN activity act ON act.id = ap.activity_id AND act.restricted_at IS NULL
		WHERE ap.activity_id = $1 AND ap.user_id IS NOT NULL AND `+auth.ParticipantStandsSQL("ap", "act"), id)
	if err != nil {
		return fmt.Errorf("activities: reading the colleagues on an activity: %w", err)
	}
	seats, err := pgx.CollectRows(rows, pgx.RowToStructByPos[struct {
		User ids.UUID
		Role string
	}])
	if err != nil {
		return fmt.Errorf("activities: reading the colleagues on an activity: %w", err)
	}
	var present, attending []ids.UUID
	for _, seat := range seats {
		present = append(present, seat.User)
		if seat.Role == roleAttendee {
			attending = append(attending, seat.User)
		}
	}
	e.addColleagues = difference(sortedUnique(want), present)
	e.dropColleagues = difference(sortedUnique(attending), want)
	if len(e.addColleagues) > 0 {
		if err := requireActiveColleagues(ctx, tx, e.addColleagues); err != nil {
			return err
		}
	}
	e.colleagueBefore = sortedUnique(present)
	e.colleagueNext = sortedUnique(slices.Concat(difference(e.colleagueBefore, e.dropColleagues), e.addColleagues))
	return nil
}

// sortedUnique is the list in id order without repeats, so a comparison and an audit image are stable.
func sortedUnique(list []ids.UUID) []ids.UUID {
	out := slices.Clone(list)
	slices.SortFunc(out, func(a, b ids.UUID) int { return bytes.Compare(a[:], b[:]) })
	return slices.Compact(out)
}

// difference is the members of a that b lacks, in a's order.
func difference(a, b []ids.UUID) []ids.UUID {
	var out []ids.UUID
	for _, member := range a {
		if !slices.Contains(b, member) {
			out = append(out, member)
		}
	}
	return out
}

// write applies the planned change inside the patch's transaction.
func (e *participantEdit) write(ctx context.Context, tx pgx.Tx, id ids.ActivityID) error {
	if e == nil {
		return nil
	}
	if err := e.dropContactLinks(ctx, tx, id); err != nil {
		return err
	}
	if err := e.deleteParticipants(ctx, tx, id); err != nil {
		return err
	}
	if err := e.addContactLinks(ctx, tx, id); err != nil {
		return err
	}
	if len(e.addContacts)+len(e.dropContacts) > 0 {
		if err := e.restampContactRoles(ctx, tx, id); err != nil {
			return err
		}
	}
	for _, colleague := range e.addColleagues {
		if err := insertLoggedParticipant(ctx, tx, id, roleAttendee, &colleague, nil); err != nil {
			return err
		}
	}
	return nil
}

func (e *participantEdit) dropContactLinks(ctx context.Context, tx pgx.Tx, id ids.ActivityID) error {
	if len(e.dropContacts) == 0 {
		return nil
	}
	column := linkColumn(linkEntityContact)
	predicate, args, err := visibleRelinkPredicate(ctx, id, linkEntityContact, column)
	if err != nil {
		return err
	}
	args = append(args, e.dropContacts)
	if _, err := tx.Exec(ctx, storekit.SQLf("DELETE FROM activity_link WHERE %s AND %s = ANY($%d::uuid[])",
		predicate, column, len(args)), args...); err != nil {
		return fmt.Errorf("activities: unlinking contacts from an activity: %w", err)
	}
	return nil
}

// deleteParticipants removes the participant rows of the contacts and colleagues taken off.
func (e *participantEdit) deleteParticipants(ctx context.Context, tx pgx.Tx, id ids.ActivityID) error {
	if len(e.dropContacts)+len(e.dropColleagues) == 0 {
		return nil
	}
	if err := storekit.LockMeetingAttendeeWrites(ctx, tx, id.UUID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM activity_participant
		WHERE activity_id = $1 AND (contact_id = ANY($2::uuid[]) OR (user_id = ANY($3::uuid[]) AND role = $4))`,
		id, e.dropContacts, e.dropColleagues, roleAttendee); err != nil {
		return fmt.Errorf("activities: removing attendees from an activity: %w", err)
	}
	return nil
}

func (e *participantEdit) addContactLinks(ctx context.Context, tx pgx.Tx, id ids.ActivityID) error {
	for _, contact := range e.addContacts {
		if _, err := tx.Exec(ctx,
			storekit.SQLf(`INSERT INTO activity_link (activity_id, entity_type, %s) VALUES ($1, $2, $3)`, linkColumn(linkEntityContact)),
			id, linkEntityContact, contact); err != nil {
			return fmt.Errorf("activities: linking a contact to an activity: %w", err)
		}
	}
	return nil
}

// restampContactRoles gives every contact the entry is filed under, seen or
// not, the role logging would give it, so an edit and logging never disagree.
func (e *participantEdit) restampContactRoles(ctx context.Context, tx pgx.Tx, id ids.ActivityID) error {
	if err := storekit.LockMeetingAttendeeWrites(ctx, tx, id.UUID); err != nil {
		return err
	}
	links, err := storedLinks(ctx, tx, id)
	if err != nil {
		return err
	}
	seats, err := stampedContactRoles(ctx, tx, loggedStamp{direction: e.direction, links: links})
	if err != nil {
		return err
	}
	for _, seat := range seats {
		moved, err := tx.Exec(ctx, `UPDATE activity_participant SET role = $3
			WHERE activity_id = $1 AND contact_id = $2 AND role <> $3
			  AND NOT EXISTS (SELECT 1 FROM activity_participant twin
			                   WHERE twin.activity_id = $1 AND twin.contact_id = $2 AND twin.role = $3)`,
			id, seat.contact, seat.role)
		if err != nil {
			return fmt.Errorf("activities: restating a contact's role on an activity: %w", err)
		}
		if moved.RowsAffected() > 0 {
			continue
		}
		if err := insertLoggedParticipant(ctx, tx, id, seat.role, nil, &seat.contact); err != nil {
			return err
		}
	}
	return nil
}

// audit adds the lists before and after to the update's audit row, for the lists that changed.
func (e *participantEdit) audit(before, after map[string]any) {
	if e == nil {
		return
	}
	if len(e.addContacts)+len(e.dropContacts) > 0 {
		before[fieldAttendeeContactIDs], after[fieldAttendeeContactIDs] = e.contactsBefore, e.contactsAfter
	}
	if len(e.addColleagues)+len(e.dropColleagues) > 0 {
		before[fieldAttendeeUserIDs], after[fieldAttendeeUserIDs] = e.colleagueBefore, e.colleagueNext
	}
}

// attendeeContactsArg keeps the difference between a list not sent and an empty one.
func attendeeContactsArg(list *[]openapi_types.UUID) *[]ids.UUID {
	if list == nil {
		return nil
	}
	out := make([]ids.UUID, len(*list))
	for i, contact := range *list {
		out[i] = ids.UUID(contact)
	}
	return &out
}

// attendeeUsersArg is attendeeContactsArg for colleagues.
func attendeeUsersArg(list *[]openapi_types.UUID) *[]ids.UserID {
	if list == nil {
		return nil
	}
	out := make([]ids.UserID, len(*list))
	for i, colleague := range *list {
		out[i] = ids.From[ids.UserKind](ids.UUID(colleague))
	}
	return &out
}
