// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package tasktaken_test

import (
	"context"
	"errors"
	"maps"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/company360"
	"github.com/margince/margince/backend/internal/compose/integration/testworkspace"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/approvals"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// newPrivateWorld is workWorld with the contact kept private to its owner Rep1.
// Rep3 still holds a write share on it, and Rep2 sees it through a read share
// only.
func newPrivateWorld(t *testing.T) workWorld {
	t.Helper()
	w := newWorkWorld(t)
	w.e.WsExec(t, `UPDATE contact SET visibility = 'owner' WHERE id = $1`, w.contact)
	w.shareRead(t, w.e.Rep2)
	return w
}

func (w workWorld) shareRead(t *testing.T, to ids.UUID) {
	t.Helper()
	w.e.WsExec(t, `INSERT INTO record_grant (record_type, record_id, subject_type, subject_id, access, granted_by)
		VALUES ('contact', $1, 'user', $2, 'read', $3)`, w.contact, to, w.e.Rep1)
}

// attachFlag is the per-row flag the contact page reads before it offers a note.
func (w workWorld) attachFlag(ctx context.Context, t *testing.T) bool {
	t.Helper()
	var attachable map[ids.UUID]bool
	err := w.e.DB().Tx(ctx, func(tx pgx.Tx) error {
		var err error
		attachable, err = auth.AttachableSubset(ctx, tx, "contact", []ids.UUID{w.contact})
		return err
	})
	if err != nil {
		t.Fatalf("asking whether the contact takes a note: %v", err)
	}
	return attachable[w.contact]
}

func TestAnAssigneeWithAReadShareAddsThroughATaskFromAWriter(t *testing.T) {
	t.Parallel()
	w := newPrivateWorld(t)
	e := w.e
	assignee := asSeat(e, e.Rep2)
	if err := w.writeNote(assignee, w.contact); !errors.Is(err, apperrors.ErrPermissionDenied) {
		t.Fatalf("a note through a read share and no task: %v, want a permission refusal", err)
	}
	if w.attachFlag(assignee, t) {
		t.Error("the contact offers a note to a read share with no task")
	}

	w.fileTask(t, e.Rep3, e.Rep2, w.contact)

	if err := w.writeNote(assignee, w.contact); err != nil {
		t.Errorf("the assignee's note through a task from a write share: %v", err)
	}
	if !w.attachFlag(assignee, t) {
		t.Error("the contact offers no note to the assignee, which the server accepts")
	}
	if err := w.writeNote(asSeat(e, e.Rep3), w.contact); err != nil {
		t.Errorf("the giver's own note through their write share: %v", err)
	}
}

// An all-scope member changes every row, but sees the private contact only
// through a read share. So they cannot add to it, and cannot pass that on.
func TestAGiverWhoSeesAPrivateContactThroughAReadShareGrantsNothing(t *testing.T) {
	t.Parallel()
	w := newPrivateWorld(t)
	e := w.e
	w.shareRead(t, e.AdminUser)
	admin := testworkspace.OnSeat(e.As(e.AdminUser, nil, testworkspace.AdminPerms), principal.SeatFull)
	task := w.fileTask(t, e.Rep1, e.Rep1, w.contact)
	if err := w.writeNote(admin, w.contact); !errors.Is(err, apperrors.ErrPermissionDenied) {
		t.Fatalf("the giver's own note through a read share: %v, want a permission refusal", err)
	}

	if _, err := e.Activities.UpdateActivity(admin, task, activities.UpdateActivityInput{AssigneeID: new(ids.From[ids.UserKind](e.Rep2))}); err != nil {
		t.Fatalf("handing the task over: %v", err)
	}

	if got := e.WsCount(t, `SELECT count(*) FROM activity_link WHERE contact_id = $1 AND work_given_by IS NOT NULL`, w.contact); got != 0 {
		t.Errorf("%d links carry a giver who may not add to the contact, want 0", got)
	}
	assignee := asSeat(e, e.Rep2)
	if err := w.writeNote(assignee, w.contact); !errors.Is(err, apperrors.ErrPermissionDenied) {
		t.Errorf("the assignee's note through a task from a reader: %v, want a permission refusal", err)
	}
	if w.attachFlag(assignee, t) {
		t.Error("the contact offers a note the server refuses")
	}
}

func TestATaskNeverShowsTheAssigneeAContactTheyCannotSee(t *testing.T) {
	t.Parallel()
	w := newPrivateWorld(t)
	e := w.e
	e.WsExec(t, `DELETE FROM record_grant WHERE record_id = $1 AND subject_id = $2`, w.contact, e.Rep2)
	w.fileTask(t, e.Rep3, e.Rep2, w.contact)

	assignee := asSeat(e, e.Rep2)
	if err := w.writeNote(assignee, w.contact); !errors.Is(err, apperrors.ErrNotFound) {
		t.Errorf("a note on a private contact the assignee cannot see: %v, want not found", err)
	}
	if w.attachFlag(assignee, t) {
		t.Error("the contact offers a note to a member who cannot see it")
	}
}

// heldMeetingWith writes a meeting host held with contact three days ago, with
// contact working at a customer, so the follow-up lane owes it.
func (w workWorld) heldMeetingWith(t *testing.T, host ids.UUID, asOf time.Time) ids.UUID {
	t.Helper()
	meeting, company := ids.NewV7(), ids.NewV7()
	w.e.WsExec(t, `INSERT INTO company (id, display_name, status, source, captured_by)
		VALUES ($1, 'Example Ltd', 'customer', 'seed', 'system')`, company)
	w.e.WsExec(t, `INSERT INTO relationship (kind, contact_id, company_id, source, captured_by)
		VALUES ('employment', $1, $2, 'seed', 'system')`, w.contact, company)
	w.e.WsExec(t, `INSERT INTO activity (id, kind, subject, occurred_at, duration_seconds, meeting_status, host_user_id, source, captured_by)
		VALUES ($1, 'meeting', 'Discovery workshop', $3, 3600, 'held', $2, 'seed', 'system')`, meeting, host, asOf.Add(-72*time.Hour))
	w.e.WsExec(t, `INSERT INTO activity_link (activity_id, entity_type, contact_id) VALUES ($1, 'contact', $2)`, meeting, w.contact)
	return meeting
}

// followUpRecipients is who the meeting's follow-up is offered to, as the
// Worklist reads it for the caller. It fails when the meeting is not owed.
func (w workWorld) followUpRecipients(ctx context.Context, t *testing.T, meeting ids.UUID, asOf time.Time) []ids.UUID {
	t.Helper()
	owed, err := w.e.Activities.MeetingsAwaitingFollowUp(ctx, asOf)
	if err != nil {
		t.Fatalf("reading the meetings owed a follow-up: %v", err)
	}
	for _, row := range owed {
		if row.ActivityID == meeting {
			return row.Recipients
		}
	}
	t.Fatalf("the meeting is not owed a follow-up; %d other meeting(s) are", len(owed))
	return nil
}

// The follow-up read loads the task givers only when a handed-over task exists.
// It must still offer the contact that the assignee's task lets them write to.
func TestAMeetingFollowUpOffersAContactThroughAHandedOverTask(t *testing.T) {
	t.Parallel()
	w := newPrivateWorld(t)
	e := w.e
	asOf := clocktest.Now(t)
	meeting := w.heldMeetingWith(t, e.Rep2, asOf)
	// The lane names a customer by the contact's employer, so the reader reads
	// companies and relationships too.
	perms := workPerms
	perms.Objects = maps.Clone(workPerms.Objects)
	perms.Objects["company"] = principal.ObjectGrant{Read: true}
	perms.Objects["relationship"] = principal.ObjectGrant{Read: true}
	assignee := testworkspace.OnSeat(e.As(e.Rep2, nil, perms), principal.SeatFull)
	if got := w.followUpRecipients(assignee, t, meeting, asOf); slices.Contains(got, w.contact) {
		t.Fatalf("the follow-up offers a contact the reader sees only through a read share: %v", got)
	}

	w.fileTask(t, e.Rep3, e.Rep2, w.contact)

	if got := w.followUpRecipients(assignee, t, meeting, asOf); !slices.Contains(got, w.contact) {
		t.Errorf("the follow-up recipients %v leave out the contact the assignee's task lets them write to", got)
	}
}

// rosterAttachFlag is the flag the company page's contact roster gives the
// contact, which the mail started from that page reads.
func (w workWorld) rosterAttachFlag(ctx context.Context, t *testing.T, company ids.UUID) bool {
	t.Helper()
	e := w.e
	page := company360.NewService(e.Pool, e.Contacts, e.Deals, e.Projects, approvals.NewService(e.DB()), func() time.Time { return clocktest.Now(t) })
	view, err := page.Assemble(ctx, ids.From[ids.CompanyKind](company))
	if err != nil {
		t.Fatalf("reading the company page: %v", err)
	}
	if view.Contacts == nil {
		t.Fatalf("the company page left out its contacts band; omitted %v", view.SectionsOmitted)
	}
	for _, card := range view.Contacts.Data {
		if ids.UUID(card.ContactId) == w.contact {
			return card.Attachable
		}
	}
	t.Fatalf("the roster leaves out the contact; it lists %d other(s)", len(view.Contacts.Data))
	return false
}

// The roster loads the task givers only when a handed-over task exists. It
// must still mark the contact that the assignee's task lets them write to.
func TestTheCompanyRosterOffersAContactThroughAHandedOverTask(t *testing.T) {
	t.Parallel()
	w := newPrivateWorld(t)
	e := w.e
	company := e.SeedCompany(t, "Example Ltd", &e.Rep1)
	e.WsExec(t, `INSERT INTO relationship (kind, contact_id, company_id, source, captured_by)
		VALUES ('employment', $1, $2, 'seed', 'system')`, w.contact, company)
	perms := assigneePerms
	perms.Objects = maps.Clone(assigneePerms.Objects)
	perms.Objects["relationship"] = principal.ObjectGrant{Read: true}
	assignee := testworkspace.OnSeat(e.As(e.Rep2, nil, perms), principal.SeatFull)
	if w.rosterAttachFlag(assignee, t, company) {
		t.Fatal("the roster offers a note on a contact the reader sees only through a read share")
	}

	w.fileTask(t, e.Rep3, e.Rep2, w.contact)

	if !w.rosterAttachFlag(assignee, t, company) {
		t.Error("the roster offers no note on the contact the assignee's task lets them write to")
	}
}

// adminEdits changes the contact's title as an all-scope member, and reads back
// the writable flag the contact page shows them.
func (w workWorld) adminEdits(t *testing.T, contact ids.UUID) (edit error, flag bool) {
	t.Helper()
	e := w.e
	admin := testworkspace.OnSeat(e.As(e.AdminUser, nil, testworkspace.AdminPerms), principal.SeatFull)
	id := ids.From[ids.ContactKind](contact)
	_, edit = e.Contacts.UpdateContact(admin, id, contacts.UpdateContactInput{Title: new("Head of Sales")})
	read, err := e.Contacts.GetContact(admin, id, storekit.LiveOnly)
	if errors.Is(err, apperrors.ErrNotFound) {
		return edit, false
	}
	if err != nil {
		t.Fatalf("reading the contact back: %v", err)
	}
	return edit, read.Writable != nil && *read.Writable
}

// Field edits follow the same share narrowing as adding to a record. An
// all-scope member who sees a private contact only through a read share may
// read it. They change it only through a task from a member who may.
func TestAnAllScopeMemberWithAReadShareEditsAPrivateContactOnlyThroughATask(t *testing.T) {
	t.Parallel()
	w := newPrivateWorld(t)
	e := w.e
	w.shareRead(t, e.AdminUser)
	edit, flag := w.adminEdits(t, w.contact)
	if !errors.Is(edit, apperrors.ErrPermissionDenied) {
		t.Errorf("a field edit through a read share: %v, want a permission refusal", edit)
	}
	if flag {
		t.Error("the contact says it is writable to a read share")
	}

	w.fileTask(t, e.Rep3, e.AdminUser, w.contact)

	if edit, flag = w.adminEdits(t, w.contact); edit != nil {
		t.Errorf("a field edit through a task from a write share: %v", edit)
	}
	if !flag {
		t.Error("the contact says it is not writable, which the server accepts")
	}
}

func TestAnAllScopeMemberEditsAnOwnerlessContact(t *testing.T) {
	t.Parallel()
	w := newWorkWorld(t)
	ownerless := w.e.SeedContact(t, "Grace Example", nil)
	edit, flag := w.adminEdits(t, ownerless)
	if edit != nil || !flag {
		t.Errorf("an all-scope edit of an ownerless contact: %v, flag %v; want accepted and writable", edit, flag)
	}
}

func TestAnAllScopeMemberCannotFindAPrivateContactTheyCannotSee(t *testing.T) {
	t.Parallel()
	w := newPrivateWorld(t)
	if edit, _ := w.adminEdits(t, w.contact); !errors.Is(edit, apperrors.ErrNotFound) {
		t.Errorf("a field edit of a private contact with no share: %v, want not found", edit)
	}
}
