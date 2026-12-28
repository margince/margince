// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package meetingprofile_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/commitmentparty"
	"github.com/margince/margince/backend/internal/compose/integration/contactenv"
	"github.com/margince/margince/backend/internal/compose/integration/testworkspace"
	"github.com/margince/margince/backend/internal/compose/meetingprofile"
	companiesapi "github.com/margince/margince/backend/internal/contracts/companies"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

const distributors = "They sell through regional distributors."

// meeting is one transcript and the outside contacts in it.
type meeting struct {
	e          *contactenv.Env
	transcript ids.ActivityID
}

// saidBy is one profile entry a reading reports, said by speaker.
type saidBy struct {
	speaker      ids.UUID
	field, value string
}

func newMeeting(t *testing.T, audience string) *meeting {
	t.Helper()
	e := contactenv.Setup(t)
	subject, body, sourceSystem := "Rollout call", "Dana: We sell through regional distributors.", "transcript"
	logged, _, err := e.Activities.LogActivity(e.Admin(), activities.LogActivityInput{
		Kind: "meeting", Subject: &subject, Body: &body, SourceSystem: &sourceSystem, Source: "manual",
		OccurredAt: new(clocktest.Now(t).Add(-time.Hour)),
	})
	if err != nil {
		t.Fatal(err)
	}
	m := &meeting{e: e, transcript: ids.From[ids.ActivityKind](ids.UUID(logged.Id))}
	if audience != "workspace" {
		if _, err := testworkspace.OwnerConn(t).Exec(context.Background(), `UPDATE activity SET audience = $2 WHERE id = $1`, m.transcript.UUID, audience); err != nil {
			t.Fatal(err)
		}
	}
	return m
}

// employee is a contact employed at company.
func (m *meeting) employee(t *testing.T, company ids.UUID, name string) ids.UUID {
	t.Helper()
	contact := m.e.SeedContact(t, name, &m.e.Rep1)
	contactID, companyID := ids.From[ids.ContactKind](contact), ids.From[ids.CompanyKind](company)
	if _, err := m.e.Contacts.CreateRelationship(m.e.Admin(), contacts.CreateRelationshipInput{
		Kind: "employment", ContactID: &contactID, CompanyID: &companyID,
	}); err != nil {
		t.Fatalf("employing %s: %v", name, err)
	}
	return contact
}

// read applies, as an admin, a reading that states entries, each said by an
// outside contact with confidence 0.8.
func (m *meeting) read(t *testing.T, entries ...saidBy) {
	t.Helper()
	sure := make([]float64, len(entries))
	for i := range sure {
		sure[i] = 0.8
	}
	m.readAs(m.e.Admin(), t, entries, sure)
}

// readAs applies a reading as reader; confidence[i] is entries[i]'s.
func (m *meeting) readAs(reader context.Context, t *testing.T, entries []saidBy, confidence []float64) {
	t.Helper()
	profile := []map[string]any{}
	var parties []commitmentparty.Party
	for i, entry := range entries {
		profile = append(profile, map[string]any{
			"speaker_ref": "contact:" + entry.speaker.String(),
			"field":       entry.field, "value": entry.value, "source_lines": []int{1}, "confidence": confidence[i],
		})
		parties = append(parties, commitmentparty.Party{Ref: "contact:" + entry.speaker.String(), Contact: &entry.speaker})
	}
	raw, err := json.Marshal(profile)
	if err != nil {
		t.Fatal(err)
	}
	// A speaker is a participant of the transcript, where the reading's parties come from.
	for _, entry := range entries {
		if _, err := testworkspace.OwnerConn(t).Exec(context.Background(), `INSERT INTO activity_participant (activity_id, contact_id, role)
			VALUES ($1, $2, 'attendee') ON CONFLICT DO NOTHING`, m.transcript.UUID, entry.speaker); err != nil {
			t.Fatal(err)
		}
	}
	quiet := slog.New(slog.NewTextHandler(io.Discard, nil))
	if err := database.WithTx(reader, m.e.Pool, func(tx pgx.Tx) error {
		return meetingprofile.Apply(reader, tx, quiet, raw, 1, m.transcript, parties)
	}); err != nil {
		t.Fatalf("applying the reading: %v", err)
	}
}

func (m *meeting) field(t *testing.T, company ids.UUID, field string) (companiesapi.CompanyProfileField, bool) {
	t.Helper()
	fields, err := m.e.Contacts.ListCompanyProfileFields(m.e.Admin(), ids.From[ids.CompanyKind](company))
	if err != nil {
		t.Fatal(err)
	}
	for _, got := range fields {
		if string(got.Field) == field {
			return got, true
		}
	}
	return companiesapi.CompanyProfileField{}, false
}

func TestAMeetingFillsHowItsCompanySellsAndCitesTheTranscript(t *testing.T) {
	t.Parallel()
	m := newMeeting(t, "workspace")
	company := m.e.SeedCompany(t, "Brandt IT", &m.e.Rep1)
	m.read(t, saidBy{m.employee(t, company, "Dana Brandt"), "sales_motion", distributors})

	got, ok := m.field(t, company, "sales_motion")
	if !ok || got.Value != distributors || got.Source != companiesapi.CompanyProfileFieldSourceMeeting {
		t.Fatalf("sales_motion reads %+v (present %v), want the meeting's value", got, ok)
	}
	if got.SourceActivityId == nil || ids.UUID(*got.SourceActivityId) != m.transcript.UUID || got.SourceOccurredAt == nil || got.SourceOccurredPrecision == nil {
		t.Errorf("the field cites %v on %v (%v), want the transcript and its date", got.SourceActivityId, got.SourceOccurredAt, got.SourceOccurredPrecision)
	}
	if got.EvidenceSnippet != nil && *got.EvidenceSnippet != "" {
		t.Errorf("the field stores the quote %q; a meeting value cites the meeting instead", *got.EvidenceSnippet)
	}
}

func TestEachSpeakersValueLandsOnTheirOwnCompany(t *testing.T) {
	t.Parallel()
	m := newMeeting(t, "workspace")
	brandt, nordkraft := m.e.SeedCompany(t, "Brandt IT", &m.e.Rep1), m.e.SeedCompany(t, "Nordkraft", &m.e.Rep1)
	dana := m.employee(t, brandt, "Dana Brandt")
	m.employee(t, nordkraft, "Sigrid Berg")
	m.read(t, saidBy{dana, "sales_motion", distributors})
	if got, _ := m.field(t, brandt, "sales_motion"); got.Value != distributors {
		t.Errorf("the speaker's company reads %q, want what they said", got.Value)
	}
	if got, ok := m.field(t, nordkraft, "sales_motion"); ok {
		t.Errorf("the other company got %q, which nobody of theirs said", got.Value)
	}
}

func TestAMeetingNeverWritesOntoOurOwnCompanyOrOverAUser(t *testing.T) {
	t.Parallel()
	m := newMeeting(t, "workspace")
	company := m.e.SeedCompany(t, "Brandt IT", &m.e.Rep1)
	dana := m.employee(t, company, "Dana Brandt")
	if _, err := m.e.Contacts.UpdateCompanyProfileField(m.e.Admin(), ids.From[ids.CompanyKind](company), "icp",
		contacts.ProfileFieldWriteInput{Value: new("Mid-sized banks")}); err != nil {
		t.Fatal(err)
	}
	m.read(t, saidBy{dana, "icp", "Insurers"})
	if got, _ := m.field(t, company, "icp"); got.Value != "Mid-sized banks" {
		t.Errorf("icp reads %q; a user's value stays", got.Value)
	}
	if _, err := testworkspace.OwnerConn(t).Exec(context.Background(), `UPDATE company SET is_anchor = true WHERE id = $1`, company); err != nil {
		t.Fatal(err)
	}
	m.read(t, saidBy{dana, "sales_motion", distributors})
	if got, ok := m.field(t, company, "sales_motion"); ok {
		t.Errorf("a meeting wrote %q onto our own company", got.Value)
	}
}

func TestAMeetingKeptToItsParticipantsFillsNoField(t *testing.T) {
	t.Parallel()
	m := newMeeting(t, "participants")
	company := m.e.SeedCompany(t, "Brandt IT", &m.e.Rep1)
	m.read(t, saidBy{m.employee(t, company, "Dana Brandt"), "sales_motion", distributors})
	if got, ok := m.field(t, company, "sales_motion"); ok {
		t.Errorf("a meeting only its participants may read wrote %q onto a field every reader sees", got.Value)
	}
}

func TestAMeetingValueGoesWhenTheMeetingNoLongerStatesItOrIsDeleted(t *testing.T) {
	t.Parallel()
	m := newMeeting(t, "workspace")
	company := m.e.SeedCompany(t, "Brandt IT", &m.e.Rep1)
	dana := m.employee(t, company, "Dana Brandt")
	m.read(t, saidBy{dana, "sales_motion", distributors}, saidBy{dana, "icp", "Banks"})
	m.read(t, saidBy{dana, "icp", "Banks"})
	if got, ok := m.field(t, company, "sales_motion"); ok {
		t.Errorf("a re-reading that no longer states sales_motion left %q", got.Value)
	}
	if _, err := testworkspace.OwnerConn(t).Exec(context.Background(), `DELETE FROM activity WHERE id = $1`, m.transcript.UUID); err != nil {
		t.Fatal(err)
	}
	if got, ok := m.field(t, company, "icp"); ok {
		t.Errorf("the transcript is gone and its value %q stayed", got.Value)
	}
}

func TestAUsersCorrectionStopsCitingTheMeeting(t *testing.T) {
	t.Parallel()
	m := newMeeting(t, "workspace")
	company := m.e.SeedCompany(t, "Brandt IT", &m.e.Rep1)
	m.read(t, saidBy{m.employee(t, company, "Dana Brandt"), "icp", "Banks"})
	got, err := m.e.Contacts.UpdateCompanyProfileField(m.e.Admin(), ids.From[ids.CompanyKind](company), "icp",
		contacts.ProfileFieldWriteInput{Value: new("Regional banks")})
	if err != nil {
		t.Fatal(err)
	}
	if got.Source != companiesapi.CompanyProfileFieldSourceHuman || got.SourceActivityId != nil || got.SourceOccurredAt != nil {
		t.Errorf("the corrected field reads source %q citing %v on %v, want a user's value citing no meeting",
			got.Source, got.SourceActivityId, got.SourceOccurredAt)
	}
}

func TestTwoSpeakersOfOneCompanyAgreeOnTheSurerValue(t *testing.T) {
	t.Parallel()
	m := newMeeting(t, "workspace")
	company := m.e.SeedCompany(t, "Brandt IT", &m.e.Rep1)
	dana, erik := m.employee(t, company, "Dana Brandt"), m.employee(t, company, "Erik Brandt")
	stated := []saidBy{{dana, "sales_motion", distributors}, {erik, "sales_motion", "They sell online."}}

	m.readAs(m.e.Admin(), t, stated, []float64{0.6, 0.9})
	if got, _ := m.field(t, company, "sales_motion"); got.Value != "They sell online." {
		t.Errorf("sales_motion reads %q, want the surer speaker's value", got.Value)
	}
	m.readAs(m.e.Admin(), t, stated, []float64{0.8, 0.8})
	if got, _ := m.field(t, company, "sales_motion"); got.Value != distributors {
		t.Errorf("sales_motion reads %q on a tie, want the earlier entry's value", got.Value)
	}
}

// companyEditor may update companies, but only those of their own team.
func companyEditor(m *meeting) context.Context {
	perms := testworkspace.AccountRepPerms
	perms.Objects = maps.Clone(testworkspace.AccountRepPerms.Objects)
	perms.Objects["company"] = principal.ObjectGrant{Read: true, Update: true}
	return m.e.As(m.e.Rep3, []ids.UUID{m.e.Team2}, perms)
}

func TestAReaderWhoMayNotChangeACompanyLeavesItsMeetingFields(t *testing.T) {
	t.Parallel()
	m := newMeeting(t, "workspace")
	company := m.e.SeedCompany(t, "Brandt IT", &m.e.Rep1)
	m.read(t, saidBy{m.employee(t, company, "Dana Brandt"), "sales_motion", distributors})

	m.readAs(companyEditor(m), t, nil, nil)
	if got, ok := m.field(t, company, "sales_motion"); !ok || got.Value != distributors {
		t.Errorf("sales_motion reads %q (present %v) after a reading by someone who may not change the company", got.Value, ok)
	}
}

func TestACompanyTheReaderMayNotWriteLeavesTheOthersAudited(t *testing.T) {
	t.Parallel()
	m := newMeeting(t, "workspace")
	ours, theirs := m.e.SeedCompany(t, "Brandt IT", &m.e.Rep3), m.e.SeedCompany(t, "Nordkraft", &m.e.Rep1)
	m.read(t, saidBy{m.employee(t, ours, "Dana Brandt"), "icp", "Banks"})
	sigrid := m.employee(t, theirs, "Sigrid Berg")
	audited := func() int {
		return m.e.WsCount(t, `SELECT count(*) FROM audit_log WHERE entity_id = $1`, ours)
	}
	before := audited()

	m.readAs(companyEditor(m), t, []saidBy{{sigrid, "sales_motion", distributors}}, []float64{0.8})
	if got, ok := m.field(t, ours, "icp"); ok {
		t.Errorf("icp still reads %q; the re-reading no longer states it", got.Value)
	}
	if after := audited(); after != before+1 {
		t.Errorf("Brandt IT has %d new audit rows, want 1 for the removed icp", after-before)
	}
	if got, ok := m.field(t, theirs, "sales_motion"); ok {
		t.Errorf("a reader who may not change Nordkraft wrote %q onto it", got.Value)
	}
}

func TestAMeetingValueGoesOnceItsTranscriptIsNarrowedOrRedacted(t *testing.T) {
	t.Parallel()
	for _, change := range []string{
		`UPDATE activity SET audience = 'participants' WHERE id = $1`,
		`UPDATE activity SET redacted_fields = ARRAY['body'] WHERE id = $1`,
	} {
		m := newMeeting(t, "workspace")
		company := m.e.SeedCompany(t, "Brandt IT", &m.e.Rep1)
		m.read(t, saidBy{m.employee(t, company, "Dana Brandt"), "sales_motion", distributors})
		if _, err := testworkspace.OwnerConn(t).Exec(context.Background(), change, m.transcript.UUID); err != nil {
			t.Fatal(err)
		}
		if err := (meetingprofile.Sweep{Pool: m.e.Pool}).Workspace(context.Background(), m.e.WS); err != nil {
			t.Fatalf("sweeping: %v", err)
		}
		if got, ok := m.field(t, company, "sales_motion"); ok {
			t.Errorf("after %q the field still says %q for a transcript its readers lost", change, got.Value)
		}
	}
}

// One sweep removes every value a narrowed transcript filled, even past what
// one transaction takes.
func TestOneSweepRemovesMoreMeetingValuesThanOneBatch(t *testing.T) {
	t.Parallel()
	m := newMeeting(t, "workspace")
	sweep := meetingprofile.Sweep{Pool: m.e.Pool, Batch: 3}
	entries := make([]saidBy, sweep.Batch+1)
	for i := range entries {
		company := m.e.SeedCompany(t, fmt.Sprintf("Brandt IT %d", i), &m.e.Rep1)
		entries[i] = saidBy{m.employee(t, company, fmt.Sprintf("Dana Brandt %d", i)), "sales_motion", distributors}
	}
	m.read(t, entries...)
	filled := `SELECT count(*) FROM company_profile_field WHERE source = 'meeting' AND source_activity_id = $1`
	if got := m.e.WsCount(t, filled, m.transcript); got != len(entries) {
		t.Fatalf("the reading filled %d values, want %d", got, len(entries))
	}
	if _, err := testworkspace.OwnerConn(t).Exec(context.Background(),
		`UPDATE activity SET audience = 'participants' WHERE id = $1`, m.transcript.UUID); err != nil {
		t.Fatal(err)
	}
	if err := sweep.Workspace(context.Background(), m.e.WS); err != nil {
		t.Fatalf("sweeping: %v", err)
	}
	if got := m.e.WsCount(t, filled, m.transcript); got != 0 {
		t.Fatalf("one sweep left %d values a narrowed transcript filled", got)
	}
}

// The sweep reaches every company in the workspace, so an administrator who
// may edit companies is still refused it.
func TestOnlyTheSystemRunsTheMeetingProfileSweep(t *testing.T) {
	t.Parallel()
	m := newMeeting(t, "workspace")
	err := database.WithTx(m.e.Admin(), m.e.Pool, func(tx pgx.Tx) error {
		_, err := contacts.RetractStaleMeetingProfilesTx(m.e.Admin(), tx, 10)
		return err
	})
	if !errors.Is(err, apperrors.ErrPermissionDenied) {
		t.Fatalf("an administrator ran the meeting-profile sweep: err = %v, want a permission refusal", err)
	}
}

// A value stands while someone from its company is on the meeting. Taking the
// speaker off the transcript, or the speaker leaving the company, removes it.
func TestAMeetingValueGoesOnceNobodyFromItsCompanyIsOnTheMeeting(t *testing.T) {
	t.Parallel()
	for name, change := range map[string]string{
		"speaker taken off": `DELETE FROM activity_participant WHERE activity_id = $1 AND contact_id = $2`,
		"speaker left":      `UPDATE relationship SET archived_at = now() WHERE contact_id = $2 AND kind = 'employment' AND $1::uuid IS NOT NULL`,
		"speaker only bcc":  `UPDATE activity_participant SET role = 'bcc' WHERE activity_id = $1 AND contact_id = $2`,
	} {
		m := newMeeting(t, "workspace")
		company := m.e.SeedCompany(t, "Brandt IT", &m.e.Rep1)
		speaker := m.employee(t, company, "Dana Brandt")
		m.read(t, saidBy{speaker, "sales_motion", distributors})
		sweep := func() {
			t.Helper()
			if err := (meetingprofile.Sweep{Pool: m.e.Pool}).Workspace(context.Background(), m.e.WS); err != nil {
				t.Fatalf("sweeping: %v", err)
			}
		}
		sweep()
		if _, ok := m.field(t, company, "sales_motion"); !ok {
			t.Fatalf("%s: the sweep removed a value whose speaker is still on the meeting", name)
		}
		if _, err := testworkspace.OwnerConn(t).Exec(context.Background(), change, m.transcript.UUID, speaker); err != nil {
			t.Fatal(err)
		}
		sweep()
		if got, ok := m.field(t, company, "sales_motion"); ok {
			t.Errorf("%s: the field still says %q with nobody from the company on the meeting", name, got.Value)
		}
	}
}
