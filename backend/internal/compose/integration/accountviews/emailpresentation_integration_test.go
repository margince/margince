// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package accountviews

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/compose/integration/testworkspace"
	activitiesapi "github.com/margince/margince/backend/internal/contracts/activities"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// The email viewer's read is the one place a reader meets a message whole, so
// it is the one place every arm of the audience model has to answer the same
// way the timeline does. These tests are the matrix: each audience against
// each kind of reader, and then the state machines that are not audiences at
// all — statutory retention, a non-email row, blind recipients — kept separate
// because folding them into the matrix would multiply cases that share no rule.

// The contract, from this package's directory: the wire-shape test below reads
// which properties it declares required rather than keeping its own list.
const contractPathForLists = "../../../../api/crm.yaml"

// logEmailActivity logs one email against a contact and answers its id.
func logEmailActivity(author context.Context, t *testing.T, e *integration.Env, contact ids.UUID, subject, body string) ids.ActivityID {
	t.Helper()
	logged, _, err := e.Activities.LogActivity(author, activities.LogActivityInput{
		Kind: "email", Subject: &subject, Body: &body, Direction: new("inbound"),
		Links: []activities.ActivityLinkInput{{EntityType: "contact", EntityID: contact}},
	})
	if err != nil {
		t.Fatalf("log: %v", err)
	}
	return ids.From[ids.ActivityKind](ids.UUID(logged.Id))
}

// onFullSeat puts ctx's actor on a full seat, the one a signed-in member holds:
// a read seat is offered no write whatever its role grants.
func onFullSeat(ctx context.Context) context.Context {
	return integration.OnSeat(ctx, principal.SeatFull)
}

// TestEmailPresentationAccessMatrix walks every audience against every reader.
//
// The rule it holds: an audience decides who reads CONTENT, and row scope
// decides who discovers the row at all. They are separate gates, so a reader
// can be admitted by one and refused by the other — and an unbounded admin is
// admitted by scope and still refused by the audience, because an admin
// reading a colleague's limited mail is the disclosure the limit exists to
// prevent.
func TestEmailPresentationAccessMatrix(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	author := onFullSeat(e.As(e.Rep1, []ids.UUID{e.Team1}, testworkspace.ActivityLifecyclePerms))
	participant := onFullSeat(e.As(e.Rep2, []ids.UUID{e.Team1}, testworkspace.ActivityLifecyclePerms))
	colleague := onFullSeat(e.As(e.Rep3, []ids.UUID{e.Team2}, testworkspace.ActivityLifecyclePerms))
	contact := e.SeedContact(t, "Dana Buyer", &e.Rep1)

	for _, tc := range []struct {
		audience string
		// readers that must read the content whole.
		available []struct {
			name   string
			ctx    context.Context
			writer bool
		}
		// readers that must see the row and none of its words.
		withheld []struct {
			name string
			ctx  context.Context
		}
	}{
		{
			audience: "workspace",
			available: []struct {
				name   string
				ctx    context.Context
				writer bool
			}{
				{"the author", author, true},
				{"a colleague in another team", colleague, false},
				{"an unbounded admin", onFullSeat(e.Admin()), true},
			},
		},
		{
			audience: "participants",
			available: []struct {
				name   string
				ctx    context.Context
				writer bool
			}{{"the author", author, true}},
			withheld: []struct {
				name string
				ctx  context.Context
			}{
				{"a colleague in another team", colleague},
				// The one that matters most: scope admits the admin, the
				// audience does not, and the audience wins.
				{"an unbounded admin", onFullSeat(e.Admin())},
				{"a colleague who is not a participant", participant},
			},
		},
	} {
		t.Run(tc.audience, func(t *testing.T) {
			id := logEmailActivity(author, t, e, contact, "Q3 renewal terms", "confidential pricing")
			if _, err := e.Activities.SetAudience(author, id,
				activities.SetAudienceInput{Audience: tc.audience}); err != nil {
				t.Fatalf("limiting to %s: %v", tc.audience, err)
			}
			for _, reader := range tc.available {
				got, err := e.Activities.GetEmailPresentation(reader.ctx, id, nil)
				if err != nil {
					t.Fatalf("%s reading a %s message: %v", reader.name, tc.audience, err)
				}
				if got.Access.ContentState != activitiesapi.EmailAccessContentStateAvailable {
					t.Errorf("%s: content_state=%v, want available", reader.name, got.Access.ContentState)
				}
				if got.Summary.Subject == nil || *got.Summary.Subject != "Q3 renewal terms" {
					t.Errorf("%s: subject %v, want the subject", reader.name, got.Summary.Subject)
				}
				if got.Body == nil {
					t.Errorf("%s: no body on a message they may read", reader.name)
				}
				// Every reader here holds activity.create, so a reply and a forward
				// are theirs; relinking is a write of this row, offered to its writers.
				if !got.CanReply || !got.CanForward {
					t.Errorf("%s: can_reply=%v can_forward=%v on a message they may read, want both", reader.name, got.CanReply, got.CanForward)
				}
				if got.CanRelink != reader.writer {
					t.Errorf("%s: can_relink=%v, want %v — relinking is a write", reader.name, got.CanRelink, reader.writer)
				}
			}
			for _, reader := range tc.withheld {
				got, err := e.Activities.GetEmailPresentation(reader.ctx, id, nil)
				if err != nil {
					t.Fatalf("%s reading a %s message: %v — a discoverable row is read, withheld", reader.name, tc.audience, err)
				}
				assertWithholdsEverything(t, reader.name, got)
			}
		})
	}
}

// TestEmailPresentationOffersReplyOnlyToASeatThatMaySend holds every offered
// control to the grant its write asks, under the seat ceiling. A role that may
// only read, or a read seat whatever its role grants, is offered no reply,
// forward, relink or audience change.
func TestEmailPresentationOffersReplyOnlyToASeatThatMaySend(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	author := onFullSeat(e.As(e.Rep1, []ids.UUID{e.Team1}, testworkspace.ActivityLifecyclePerms))
	readRole := principal.Permissions{
		RoleKeys: []string{"read_only"},
		Objects: map[string]principal.ObjectGrant{
			"contact":  {Read: true},
			"activity": {Read: true},
		},
		RowScope: principal.RowScopeTeam,
	}
	contact := e.SeedContact(t, "Dana Buyer", &e.Rep1)
	id := logEmailActivity(author, t, e, contact, "Pricing question", "what does it cost")
	if _, err := e.Activities.SetAudience(author, id, activities.SetAudienceInput{Audience: "workspace"}); err != nil {
		t.Fatalf("sharing with the workspace: %v", err)
	}

	for _, reader := range []struct {
		name string
		ctx  context.Context
	}{
		{"full seat, read-only role", integration.OnSeat(e.As(e.Rep2, []ids.UUID{e.Team1}, readRole), principal.SeatFull)},
		{"read seat, read-only role", integration.OnSeat(e.As(e.Rep2, []ids.UUID{e.Team1}, readRole), principal.SeatRead)},
		{"read seat, role that may create and update", integration.OnSeat(e.As(e.Rep2, []ids.UUID{e.Team1}, testworkspace.ActivityLifecyclePerms), principal.SeatRead)},
	} {
		got, err := e.Activities.GetEmailPresentation(reader.ctx, id, nil)
		if err != nil {
			t.Fatalf("%s reading a workspace message: %v", reader.name, err)
		}
		if got.Access.ContentState != activitiesapi.EmailAccessContentStateAvailable {
			t.Fatalf("%s: content_state=%v, want available: the seat reads the message whole", reader.name, got.Access.ContentState)
		}
		if got.CanReply || got.CanForward {
			t.Errorf("%s: can_reply=%v can_forward=%v, want both false — its send is refused", reader.name, got.CanReply, got.CanForward)
		}
		if got.CanRelink || got.Access.CanChange {
			t.Errorf("%s: can_relink=%v access.can_change=%v, want both false — both writes ask activity.update", reader.name, got.CanRelink, got.Access.CanChange)
		}
	}

	asAuthor, err := e.Activities.GetEmailPresentation(author, id, nil)
	if err != nil {
		t.Fatalf("author reading: %v", err)
	}
	if !asAuthor.CanReply || !asAuthor.CanForward {
		t.Errorf("author: can_reply=%v can_forward=%v, want both true", asAuthor.CanReply, asAuthor.CanForward)
	}
}

// TestAnImporterIsOfferedTheThreadDecisionOnlyWhereItMayDecide holds the
// captured arm of access.can_change to the grant the thread decision asks.
func TestAnImporterIsOfferedTheThreadDecisionOnlyWhereItMayDecide(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	author := onFullSeat(e.As(e.Rep1, []ids.UUID{e.Team1}, testworkspace.ActivityLifecyclePerms))
	sendOnly := principal.Permissions{
		RoleKeys: []string{"rep"},
		Objects: map[string]principal.ObjectGrant{
			"contact":  {Read: true},
			"activity": {Read: true, Create: true},
		},
		RowScope: principal.RowScopeTeam,
	}
	contact := e.SeedContact(t, "Dana Buyer", &e.Rep1)
	id := logEmailActivity(author, t, e, contact, "Pricing question", "what does it cost")
	if _, err := e.Activities.SetAudience(author, id, activities.SetAudienceInput{Audience: "workspace"}); err != nil {
		t.Fatalf("sharing with the workspace: %v", err)
	}
	e.WsExec(t, `INSERT INTO capture_import (activity_id, user_id) VALUES ($1, $2)`, id.UUID, e.Rep2)
	importerCtx := integration.OnSeat(e.As(e.Rep2, []ids.UUID{e.Team1}, testworkspace.ActivityLifecyclePerms), principal.SeatFull)
	unthreaded, err := e.Activities.GetEmailPresentation(importerCtx, id, nil)
	if err != nil {
		t.Fatalf("reading an unthreaded import: %v", err)
	}
	if unthreaded.Access.CanChange {
		t.Error("an importer is offered the thread decision on a message with no thread, where the write finds nothing")
	}
	e.WsExec(t, `UPDATE activity SET thread_key = 'drawer-thread' WHERE id = $1`, id.UUID)

	for _, importer := range []struct {
		name   string
		ctx    context.Context
		offers bool
	}{
		{"full seat that may update", integration.OnSeat(e.As(e.Rep2, []ids.UUID{e.Team1}, testworkspace.ActivityLifecyclePerms), principal.SeatFull), true},
		{"read seat that may update", integration.OnSeat(e.As(e.Rep2, []ids.UUID{e.Team1}, testworkspace.ActivityLifecyclePerms), principal.SeatRead), false},
		{"full seat without activity.update", integration.OnSeat(e.As(e.Rep2, []ids.UUID{e.Team1}, sendOnly), principal.SeatFull), false},
	} {
		got, err := e.Activities.GetEmailPresentation(importer.ctx, id, nil)
		if err != nil {
			t.Fatalf("%s reading its import: %v", importer.name, err)
		}
		if got.Access.CanChange != importer.offers {
			t.Errorf("%s: access.can_change=%v, want %v", importer.name, got.Access.CanChange, importer.offers)
		}
		wantMode := activitiesapi.EmailAccessChangeModeNone
		if importer.offers {
			wantMode = activitiesapi.EmailAccessChangeModeThreadContribution
		}
		if got.Access.ChangeMode != wantMode {
			t.Errorf("%s: access.change_mode=%v, want %v", importer.name, got.Access.ChangeMode, wantMode)
		}
	}
}

// TestSelectedAudienceReadsBackItsMembers is the admit case for the withheld
// matrix's member check, which would otherwise pass on a field nothing ever
// fills. It proves the positive arm: a caller who may change the set reads it,
// and one who may only read the message does not.
func TestSelectedAudienceReadsBackItsMembers(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	author := onFullSeat(e.As(e.Rep1, []ids.UUID{e.Team1}, testworkspace.ActivityLifecyclePerms))
	contact := e.SeedContact(t, "Dana Buyer", &e.Rep1)
	id := logEmailActivity(author, t, e, contact, "Q3 renewal terms", "confidential pricing")

	if _, err := e.Activities.SetAudience(author, id, activities.SetAudienceInput{
		Audience: "selected",
		Members:  []activities.AudienceMember{{SubjectType: "user", SubjectID: e.Rep3}},
	}); err != nil {
		t.Fatalf("limiting to selected: %v", err)
	}

	// The author may change the set, so the author may see it.
	got, err := e.Activities.GetEmailPresentation(author, id, nil)
	if err != nil {
		t.Fatalf("author reading: %v", err)
	}
	if got.Access.DisplayStatus != commonapi.EmailAccessStatusSelected {
		t.Errorf("display_status=%v, want selected", got.Access.DisplayStatus)
	}
	if got.Access.SelectedMembers == nil || len(*got.Access.SelectedMembers) != 1 {
		t.Fatalf("selected_members=%v, want the one named member — an editor cannot submit a set it was never shown", got.Access.SelectedMembers)
	}
	if member := (*got.Access.SelectedMembers)[0]; ids.UUID(member.SubjectId) != e.Rep3 {
		t.Errorf("selected_members named %v, want the member that was set", member.SubjectId)
	}

	// A named member from ANOTHER team reads the message and is offered no
	// editor: they were let in to read it, and the set stays the row writer's.
	// The team matters — a colleague sharing the contact's team holds write
	// authority through the linked record, which is a different question from
	// having been named on this message.
	named := onFullSeat(e.As(e.Rep3, []ids.UUID{e.Team2}, testworkspace.ActivityLifecyclePerms))
	asMember, err := e.Activities.GetEmailPresentation(named, id, nil)
	if err != nil {
		t.Fatalf("named member reading: %v", err)
	}
	if asMember.Access.ContentState != activitiesapi.EmailAccessContentStateAvailable {
		t.Errorf("a named member cannot read the message they were named on")
	}
	if asMember.Access.CanChange {
		t.Errorf("a named member is offered the editor; the set belongs to a writer of the row")
	}
	if asMember.Access.SelectedMembers != nil && len(*asMember.Access.SelectedMembers) != 0 {
		t.Errorf("a reader with no standing to change the set enumerated it: %v", asMember.Access.SelectedMembers)
	}
}

// assertWithholdsEverything is the leak check every withheld case runs, so
// each of them is held to the same list. A field added to the presentation
// that carries content is a field this has to learn about.
func assertWithholdsEverything(t *testing.T, who string, got activitiesapi.EmailPresentation) {
	t.Helper()
	if got.Access.ContentState != activitiesapi.EmailAccessContentStateWithheld {
		t.Errorf("%s: content_state=%v, want withheld", who, got.Access.ContentState)
	}
	if got.Summary.DisplayStatus != commonapi.EmailAccessStatusWithheld {
		t.Errorf("%s: display_status=%v, want withheld", who, got.Summary.DisplayStatus)
	}
	if got.Summary.Subject != nil {
		t.Errorf("%s: subject %q leaked", who, *got.Summary.Subject)
	}
	if got.Summary.Preview != nil {
		t.Errorf("%s: preview %q leaked", who, *got.Summary.Preview)
	}
	if got.Body != nil {
		t.Errorf("%s: body %q leaked", who, *got.Body)
	}
	if got.ThreadKey != nil {
		t.Errorf("%s: thread_key %q leaked", who, *got.ThreadKey)
	}
	if len(got.From) != 0 || len(got.To) != 0 || len(got.Cc) != 0 || len(got.Bcc) != 0 {
		t.Errorf("%s: participants leaked (from=%d to=%d cc=%d bcc=%d)",
			who, len(got.From), len(got.To), len(got.Cc), len(got.Bcc))
	}
	if len(got.Attachments) != 0 {
		t.Errorf("%s: %d attachment(s) leaked", who, len(got.Attachments))
	}
	if got.Thread != nil {
		t.Errorf("%s: the thread leaked", who)
	}
	if got.Access.Explanation != nil {
		// The reason describes what the message is about, so it is withheld
		// with the content.
		t.Errorf("%s: the reason %q leaked", who, *got.Access.Explanation)
	}
	if got.Access.SelectedMembers != nil && len(*got.Access.SelectedMembers) != 0 {
		t.Errorf("%s: selected-member identities leaked", who)
	}
	if got.Access.CanChange {
		t.Errorf("%s: offered a control over a message they may not read", who)
	}
	// The row itself survives: a withheld message is visibly withheld rather
	// than absent, or a reader cannot tell it from a conversation that never
	// happened.
	if got.Summary.OccurredAt.IsZero() {
		t.Errorf("%s: no occurred_at — a withheld row still says when", who)
	}
}

// TestEmailPresentationRefusesWhatIsNotAnEmail holds the kind boundary. An
// activity is not a synonym for an email: a call, a note and a task are
// activities too, and none of them has an email's shape.
func TestEmailPresentationRefusesWhatIsNotAnEmail(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	author := e.As(e.Rep1, []ids.UUID{e.Team1}, testworkspace.ActivityLifecyclePerms)
	contact := e.SeedContact(t, "Dana Buyer", &e.Rep1)

	for _, kind := range []string{"call", "note", "meeting", "task"} {
		t.Run(kind, func(t *testing.T) {
			subject := "not an email"
			logged, _, err := e.Activities.LogActivity(author, activities.LogActivityInput{
				Kind: kind, Subject: &subject,
				Links: []activities.ActivityLinkInput{{EntityType: "contact", EntityID: contact}},
			})
			if err != nil {
				t.Fatalf("log a %s: %v", kind, err)
			}
			id := ids.From[ids.ActivityKind](ids.UUID(logged.Id))
			// Not-found rather than a wrong-kind error: naming the kind would
			// answer a question about a row the caller may only discover.
			if _, err := e.Activities.GetEmailPresentation(author, id, nil); !errors.Is(err, apperrors.ErrNotFound) {
				t.Errorf("presentation of a %s → %v, want ErrNotFound", kind, err)
			}
		})
	}
}

// TestEmailSummaryRidesEveryActivityRow holds the field a canonical row reads.
// Present exactly when kind=email, so a reader branches on the field rather
// than on the kind word.
func TestEmailSummaryRidesEveryActivityRow(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	author := e.As(e.Rep1, []ids.UUID{e.Team1}, testworkspace.ActivityLifecyclePerms)
	contact := e.SeedContact(t, "Dana Buyer", &e.Rep1)

	id := logEmailActivity(author, t, e, contact, "Q3 renewal terms",
		"Können wir Dienstag sprechen?\n\nViele Grüße\nAna")
	got, err := e.Activities.GetActivity(author, id, storekit.LiveOnly)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if got.EmailSummary == nil {
		t.Fatal("an email row carries no email_summary; every canonical row reads it")
	}
	// The preview is the sender's own words: the sign-off is not the message.
	if got.EmailSummary.Preview == nil || *got.EmailSummary.Preview != "Können wir Dienstag sprechen?" {
		t.Errorf("preview = %v, want the sentence without the sign-off", got.EmailSummary.Preview)
	}
	// Unanswered inbound mail is owed until something answers it, judged or
	// not: the waiting lane shows it, so the badge says the same.
	if got.EmailSummary.Move != commonapi.EmailSummaryMoveNeedsReply {
		t.Errorf("move = %v on an unanswered inbound message the waiting lane would show", got.EmailSummary.Move)
	}

	subject := "a call"
	call, _, err := e.Activities.LogActivity(author, activities.LogActivityInput{
		Kind: "call", Subject: &subject,
		Links: []activities.ActivityLinkInput{{EntityType: "contact", EntityID: contact}},
	})
	if err != nil {
		t.Fatalf("log a call: %v", err)
	}
	if call.EmailSummary != nil {
		t.Error("a call carries an email_summary; only an email has an email's shape")
	}
}

// TestEveryRequiredListReachesTheWireAsAList holds the difference between an
// empty list and a missing one, ON THE WIRE.
//
// The contract makes `from`, `to`, `cc`, `bcc`, `attachments` and `links`
// required, so a viewer is entitled to treat each as a list and read its
// length without asking whether it is there. A nil Go slice marshals to `null`,
// which satisfies neither the contract nor that reader.
//
// It went wrong exactly where nothing was appended: a message with nobody in
// copy left `cc` nil, and the drawer crashed on `parties.length` the moment
// anybody opened one. Every unit test passed — they assert Go structs, where a
// nil slice and an empty one both have length zero and read identically. Only
// the encoded bytes tell them apart, so this test encodes.
func TestEveryRequiredListReachesTheWireAsAList(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	author := e.As(e.Rep1, []ids.UUID{e.Team1}, testworkspace.ActivityLifecyclePerms)
	contact := e.SeedContact(t, "Dana Buyer", &e.Rep1)

	// A message with no CC, no BCC and no attachments — the ordinary shape,
	// and the one whose empty lists are all built by appending nothing.
	id := logEmailActivity(author, t, e, contact, "Q3 renewal terms",
		"Können wir Dienstag sprechen?")
	got, err := e.Activities.GetEmailPresentation(author, id, nil)
	if err != nil {
		t.Fatalf("presentation: %v", err)
	}

	encoded, err := json.Marshal(got)
	if err != nil {
		t.Fatalf("encoding the presentation: %v", err)
	}
	var wire map[string]json.RawMessage
	if err := json.Unmarshal(encoded, &wire); err != nil {
		t.Fatalf("decoding the presentation: %v", err)
	}

	// Derived from the contract's own `required` rather than typed out here:
	// a seventh required list would otherwise be added with nothing checking
	// it, which is how the sixth arrived.
	for _, field := range requiredListFields(t, "EmailPresentation") {
		raw, ok := wire[field]
		if !ok {
			t.Errorf("%s is required and was not sent at all", field)
			continue
		}
		if string(raw) == "null" {
			t.Errorf("%s reached the wire as null; the contract requires a list, "+
				"and a viewer reading its length crashes on this", field)
		}
	}
}

// requiredListFields answers the ARRAY properties a schema marks required.
//
// Derived from the contract rather than listed here on purpose: a list typed
// out in a test only holds the fields somebody remembered, and the field that
// broke the drawer would have been exactly the one nobody added.
func requiredListFields(t *testing.T, schema string) []string {
	t.Helper()
	source, err := os.ReadFile(contractPathForLists)
	if err != nil {
		t.Fatalf("reading the contract: %v", err)
	}
	schemaLine := regexp.MustCompile(`^    ([A-Za-z][A-Za-z0-9]*):\s*$`)
	requiredLine := regexp.MustCompile(`^      required:\s*\[(.*)\]\s*$`)
	propertyLine := regexp.MustCompile(`^        ([a-z][a-z0-9_]*):\s*$`)
	var required []string
	arrays := map[string]bool{}
	inSchema := false
	current := ""
	for line := range strings.SplitSeq(string(source), "\n") {
		if match := schemaLine.FindStringSubmatch(line); match != nil {
			inSchema = match[1] == schema
			current = ""
			continue
		}
		if !inSchema {
			continue
		}
		if match := requiredLine.FindStringSubmatch(line); match != nil {
			for name := range strings.SplitSeq(match[1], ",") {
				required = append(required, strings.TrimSpace(name))
			}
			continue
		}
		if match := propertyLine.FindStringSubmatch(line); match != nil {
			current = match[1]
			continue
		}
		if current != "" && strings.TrimSpace(line) == "type: array" {
			arrays[current] = true
		}
	}
	if len(required) == 0 {
		t.Fatalf("%s declares no required properties — this test is judging nothing", schema)
	}
	var out []string
	for _, name := range required {
		if arrays[name] {
			out = append(out, name)
		}
	}
	// A census that can fail short has already failed: with the parse broken
	// this would walk an empty set and report PASS over every field at once.
	if len(out) == 0 {
		t.Fatalf("%s declares no required ARRAY property — either the contract "+
			"changed shape or this parse no longer reads it", schema)
	}
	return out
}

// A party the reader is entitled to see must be NAMED, whichever record knows
// the name.
//
// Three sources, and the query read only one. A colleague copied on a message
// is recorded as a SEAT — capture writes their user_id and, having resolved
// them rather than read them off a header, no address at all — so the party
// came back with an empty address and no name. The viewer rendered it as a bare
// comma in the middle of the To line, and the reader who saw that gap was
// usually the very contact it stood for: a rep could not tell why the message
// had reached them.
func TestAColleaguesSeatIsNamedOnTheHeader(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	author := e.As(e.Rep1, []ids.UUID{e.Team1}, testworkspace.ActivityLifecyclePerms)
	contact := e.SeedContact(t, "Dana Buyer", &e.Rep1)
	id := logEmailActivity(author, t, e, contact, "Outstanding invoices", "Hallo,\n\nanbei.")

	// The row capture writes when it resolves our own side: a user_id, and no
	// address, exactly as insertParticipant's NULLIF($4, '') leaves it.
	seatParticipant(t, e, id.UUID, e.Rep2)

	got, err := e.Activities.GetEmailPresentation(author, id, nil)
	if err != nil {
		t.Fatalf("presentation: %v", err)
	}
	seat := partyForUser(got.To, e.Rep2)
	if seat == nil {
		t.Fatal("the colleague's seat is not on the To line at all")
	}
	// A name, from app_user. Without it the viewer prints an empty string
	// between two commas and the reader learns nothing.
	if seat.DisplayName == nil || strings.TrimSpace(*seat.DisplayName) == "" {
		t.Error("a colleague's seat reaches the header with no name; app_user knows it")
	}
	// And an address, so a reader can see WHICH mailbox of theirs it went to —
	// which is the fact that answers "why did I get this?".
	if strings.TrimSpace(seat.Address) == "" {
		t.Error("a colleague's seat reaches the header with no address; app_user knows it")
	}
}

// A colleague who has since LEFT was still on the message. Who it went to in
// August is a fact about August, and dropping their name because they resigned
// leaves exactly the gap this join was added to close.
func TestADepartedColleagueStaysNamedOnAnOldMessage(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	author := e.As(e.Rep1, []ids.UUID{e.Team1}, testworkspace.ActivityLifecyclePerms)
	contact := e.SeedContact(t, "Dana Buyer", &e.Rep1)
	id := logEmailActivity(author, t, e, contact, "Outstanding invoices", "Hallo,\n\nanbei.")
	seatParticipant(t, e, id.UUID, e.Rep2)

	deactivateSeat(t, e, e.Rep2)

	got, err := e.Activities.GetEmailPresentation(author, id, nil)
	if err != nil {
		t.Fatalf("presentation: %v", err)
	}
	seat := partyForUser(got.To, e.Rep2)
	if seat == nil {
		t.Fatal("a departed colleague fell off the To line entirely")
	}
	if seat.DisplayName == nil || strings.TrimSpace(*seat.DisplayName) == "" {
		t.Error("a departed colleague lost their name on a message they were on")
	}
}

// deactivateSeat is what happens when somebody leaves: status changes and
// archived_at stays null, which is the pair livemember_test exists to keep
// callers honest about.
func deactivateSeat(t *testing.T, e *integration.Env, user ids.UUID) {
	t.Helper()
	if err := database.WithTx(e.Admin(), e.Pool, func(tx pgx.Tx) error {
		_, err := tx.Exec(context.Background(),
			`UPDATE app_user SET status = 'deactivated' WHERE id = $1`, user)
		return err
	}); err != nil {
		t.Fatalf("deactivating a seat: %v", err)
	}
}

// The weakest of the three sources, and the one nothing read: the name the
// SENDER typed into the header. Capture keeps it in activity_participant.
// display_name for a party that resolves to no record of ours, and printing a
// bare address at a reader when we were told a name is a worse answer.
func TestAnUnknownSenderIsNamedAsTheyWroteThemselves(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	author := e.As(e.Rep1, []ids.UUID{e.Team1}, testworkspace.ActivityLifecyclePerms)
	contact := e.SeedContact(t, "Dana Buyer", &e.Rep1)
	id := logEmailActivity(author, t, e, contact, "Outstanding invoices", "Hallo,\n\nanbei.")

	// Nobody we hold: no contact, no seat — only what the header said.
	headerParticipant(t, e, id.UUID, "cc", "aussen@stehend.example", "Andreas Eschbach")

	got, err := e.Activities.GetEmailPresentation(author, id, nil)
	if err != nil {
		t.Fatalf("presentation: %v", err)
	}
	var found *commonapi.EmailParty
	for i, party := range got.Cc {
		if party.Address == "aussen@stehend.example" {
			found = &got.Cc[i]
		}
	}
	if found == nil {
		t.Fatal("the copied address is not on the Cc line")
	}
	if found.DisplayName == nil || *found.DisplayName != "Andreas Eschbach" {
		t.Errorf("display name = %v, want the name the sender wrote", found.DisplayName)
	}
}

// partyForUser finds the party standing for one seat.
func partyForUser(parties []commonapi.EmailParty, user ids.UUID) *commonapi.EmailParty {
	for i, party := range parties {
		if party.UserId != nil && ids.UUID(*party.UserId) == user {
			return &parties[i]
		}
	}
	return nil
}

// seatParticipant records our own side the way capture does when the provider
// attests it: the seat's id, and NO address.
//
// The statement is capture.insertParticipant's, column for column, because the
// defect under test IS that shape — a row identified only by user_id. That
// writer is capture-internal and takes a connector message this test has no
// business assembling, so the shape is reproduced rather than the call; a
// fixture that wrote an address here would describe a row capture never
// produces and prove nothing about the one it does.
func seatParticipant(t *testing.T, e *integration.Env, activityID ids.UUID, user ids.UUID) {
	t.Helper()
	if err := database.WithTx(e.Admin(), e.Pool, func(tx pgx.Tx) error {
		_, err := tx.Exec(context.Background(), `
			INSERT INTO activity_participant (activity_id, user_id, contact_id, address, role)
			SELECT $1, $2, NULL, NULLIF('', ''), 'to'
			 WHERE EXISTS (SELECT 1 FROM app_user u WHERE u.id = $2)
			ON CONFLICT DO NOTHING`, activityID, user)
		return err
	}); err != nil {
		t.Fatalf("stamping our own side: %v", err)
	}
}

// headerParticipant records a party read off the header and resolved to nothing
// we hold — an address and the name the sender typed, which is what
// capture.StampFurtherParticipants leaves when no seat and no contact match.
func headerParticipant(t *testing.T, e *integration.Env, activityID ids.UUID, role, address, name string) {
	t.Helper()
	if err := database.WithTx(e.Admin(), e.Pool, func(tx pgx.Tx) error {
		_, err := tx.Exec(context.Background(), `
			INSERT INTO activity_participant (activity_id, user_id, contact_id, address, role, display_name)
			VALUES ($1, NULL, NULL, $2, $3, $4)
			ON CONFLICT DO NOTHING`, activityID, address, role, name)
		return err
	}); err != nil {
		t.Fatalf("stamping a header participant: %v", err)
	}
}

// The badge tells "everyone here" apart from "whoever this record admits", and
// says the same word on the row as in the editor.
//
// A workspace audience is not by itself the whole workspace: the record the
// message is filed against still decides who may discover it. The badge read
// `team` for both, beside a sentence saying everyone in the company could read
// it — a privacy label understating the real audience, on the one surface where
// the read boundary is real.
//
// Both halves are asserted on ONE message, because the defect is a
// disagreement: the word is derived twice, once by the page pass over a list
// and once by the single read behind the editor, and two derivations that can
// differ are how a reader gets one answer on the timeline and another when they
// open it.
func TestTheBadgeSaysEveryoneOnlyWhenAStrangerCanReachTheMessage(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	author := e.As(e.Rep1, []ids.UUID{e.Team1}, testworkspace.ActivityLifecyclePerms)
	contact := e.SeedContact(t, "Dana Buyer", &e.Rep1)
	id := logEmailActivity(author, t, e, contact, "Renewal terms", "the usual")

	assertBadge(author, t, e, id, contact, commonapi.EmailAccessStatusWorkspace,
		"a message filed against a shared contact is one every seat can find")

	// The same message, now filed against a contact its owner keeps to
	// themselves. Nothing about the message changed — the audience column still
	// says workspace — and it is no longer correspondence everyone reads.
	private := "owner"
	if _, err := e.Contacts.UpdateContact(author, ids.From[ids.ContactKind](contact),
		contacts.UpdateContactInput{Visibility: &private}); err != nil {
		t.Fatalf("making the contact owner-private: %v", err)
	}

	assertBadge(author, t, e, id, contact, commonapi.EmailAccessStatusTeam,
		"the record it is filed against admits nobody else, so the message does not either")
}

// assertBadge reads the word off both derivations — the editor's single read,
// and the page pass a LIST runs — and requires both to be the one given.
//
// Two reads and not one: the editor asks the gate directly, and a list cannot,
// so the page pass widens rows the projection could only call narrow. Those are
// two code paths to the same word, and a test that exercised one would let the
// other say something else on the timeline the reader was looking at.
func assertBadge(
	reader context.Context, t *testing.T, e *integration.Env, id ids.ActivityID, contact ids.UUID,
	want commonapi.EmailAccessStatus, because string,
) {
	t.Helper()
	presented, err := e.Activities.GetEmailPresentation(reader, id, nil)
	if err != nil {
		t.Fatalf("reading the message: %v", err)
	}
	if presented.Access.DisplayStatus != want {
		t.Errorf("the editor badge says %q, want %q — %s",
			presented.Access.DisplayStatus, want, because)
	}

	page, _, err := e.Activities.ListActivities(reader, activities.ListActivitiesInput{
		EntityType: new("contact"), EntityID: &contact,
	})
	if err != nil {
		t.Fatalf("listing the contact's timeline: %v", err)
	}
	var row *commonapi.EmailSummary
	for i := range page {
		if ids.UUID(page[i].Id) == id.UUID {
			row = page[i].EmailSummary
		}
	}
	if row == nil {
		t.Fatalf("the message carries no summary on a timeline of %d rows", len(page))
	}
	if row.DisplayStatus != want {
		t.Errorf("the timeline badge says %q, want %q — %s", row.DisplayStatus, want, because)
	}
}
