// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package privacy

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/shared/kernel/fieldmask"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

func TestComposeRecordSummary(t *testing.T) {
	tests := []struct {
		name             string
		actorType        string
		actorDisplayName string
		onBehalfOfName   *string
		action           string
		passportBacked   bool
		agentClientName  *string
		want             string
	}{
		{
			name:             "human",
			actorType:        "human",
			actorDisplayName: "Alice",
			action:           "update",
			want:             "Alice updated the record",
		},
		{
			// PD-002: the granting human is the SUBJECT and the agent is a
			// qualifier on them. The old phrasing made the machine the subject
			// and the contact a prepositional phrase, which is the inversion
			// this decision exists to forbid: "an agent did it" names nobody
			// who can be asked about the change.
			name:             "agent acting with authority names the human first",
			actorType:        "agent",
			actorDisplayName: "Bot",
			onBehalfOfName:   new("Devin"),
			action:           "archive",
			want:             "Devin, via an agent, archived the record",
		},
		{
			// A PASSPORT was presented and no human resolved behind it. That is
			// a gap — passport.on_behalf_of is NOT NULL, so the authority
			// existed at grant time and the row failed to carry it. It is NOT
			// rendered as "System": system is reserved for a change that
			// genuinely has nobody behind it, and letting it absorb a missing
			// attribution would hide the gap instead of showing it.
			name:             "passport presented but no authority resolved is a gap, never 'System'",
			actorType:        "agent",
			actorDisplayName: "Bot",
			action:           "create",
			passportBacked:   true,
			want:             "A machine with no recorded human authority created the record",
		},
		{
			// The deciding input is whether a GRANT was presented, not which
			// machine word actor_type carries. A background pass nobody's
			// context ran has no human to name and no gap to report —
			// compose/extjobsrun.go writes one per extension job tick, and
			// calling that a missing authority would report a defect where
			// there is none.
			name:             "background agent with no passport is not a gap",
			actorType:        "agent",
			actorDisplayName: "Bot",
			action:           "create",
			want:             "Agent created the record",
		},
		{
			name:             "empty onBehalfOfName is treated as absent, not as authority",
			actorType:        "agent",
			actorDisplayName: "Bot",
			onBehalfOfName:   new(""),
			action:           "create",
			passportBacked:   true,
			want:             "A machine with no recorded human authority created the record",
		},
		{
			// A connector presenting a passport is the same gap as an agent
			// presenting one: the rule keys on the grant, not the word.
			name:             "passport-backed connector with no authority is the same gap",
			actorType:        "connector",
			actorDisplayName: "gmail",
			action:           "import",
			passportBacked:   true,
			want:             "A machine with no recorded human authority imported the record",
		},
		{
			// A connector's human authority resolves the same way an agent's
			// does: an inbound sync a contact authorized reads as that contact.
			name:             "connector acting with authority names the human first",
			actorType:        "connector",
			actorDisplayName: "gmail",
			onBehalfOfName:   new("Devin"),
			action:           "import",
			want:             "Devin, via a connector, imported the record",
		},
		{
			name:             "system",
			actorType:        "system",
			actorDisplayName: "system",
			action:           "export",
			want:             "System exported the record",
		},
		{
			// A bare connector keeps its own subject rather than reporting a
			// missing authority: some connectors have no connect flow and so no
			// granting human BY DESIGN (compose/jobs_finance.go writes one), and
			// naming a gap there would report a defect that does not exist. This
			// is the deliberate asymmetry with the agent case above.
			name:             "connector with no authority is not a gap, unlike an agent",
			actorType:        "connector",
			actorDisplayName: "legacy-crm-sync",
			action:           "import",
			want:             "Connector imported the record",
		},
		{
			name:             "unrecognized actor type falls back to the raw type as its own subject",
			actorType:        "robot",
			actorDisplayName: "Robot",
			action:           "update",
			want:             "robot updated the record",
		},
		{
			name:             "unknown action falls back to the raw action string, never an error",
			actorType:        "human",
			actorDisplayName: "Alice",
			action:           "frobnicate",
			want:             "Alice frobnicate the record",
		},
		{
			// The point of the whole join: a rep reading a company's history
			// learns WHICH tool made the change, not merely that one did.
			name:             "a delegated write names the client it came through",
			actorType:        "agent",
			actorDisplayName: "agent:01a0-…",
			onBehalfOfName:   new("Demo Admin"),
			action:           "create",
			passportBacked:   true,
			agentClientName:  new("Claude"),
			want:             "Demo Admin, via Claude, created the record",
		},
		{
			// A passport minted by hand in Settings has no OAuth grant behind
			// it, so there is no registered client to name. The generic
			// qualifier is the honest answer, not a defect.
			name:             "a hand-minted passport keeps the generic qualifier",
			actorType:        "agent",
			actorDisplayName: "agent:01a0-…",
			onBehalfOfName:   new("Demo Admin"),
			action:           "create",
			passportBacked:   true,
			want:             "Demo Admin, via an agent, created the record",
		},
		{
			// An empty client_name must not produce "via , created": the join
			// can only ever yield NULL or a NOT NULL column, but the renderer
			// is pure and reachable, and a blank name is a worse line than the
			// generic one.
			name:             "a blank client name falls back rather than rendering an empty phrase",
			actorType:        "agent",
			actorDisplayName: "agent:01a0-…",
			onBehalfOfName:   new("Demo Admin"),
			action:           "update",
			passportBacked:   true,
			agentClientName:  new(""),
			want:             "Demo Admin, via an agent, updated the record",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := composeRecordSummary(tt.actorType, tt.actorDisplayName, tt.onBehalfOfName,
				tt.action, tt.passportBacked, tt.agentClientName)
			if got != tt.want {
				t.Errorf("composeRecordSummary(%q, %q, %v, %q, passport=%v) = %q, want %q",
					tt.actorType, tt.actorDisplayName, tt.onBehalfOfName, tt.action,
					tt.passportBacked, got, tt.want)
			}
		})
	}
}

// coreMigrationsDir is relative to this package directory
// (backend/internal/modules/privacy), the same "walk up to the repo tree"
// style as backend/gates/license_test.go and backend/gates/arch_test.go use from the
// backend root.
const coreMigrationsDir = "../../../migrations/core"

// auditActionConstraint is the CHECK this gate derives its vocabulary from —
// anchored on the constraint NAME so a sibling *_action vocabulary restated in
// a later migration cannot win the last-wins scan.
const auditActionConstraint = "audit_log_action_check"

// auditActionCheckClause matches the single-quoted literal list inside the
// audit_log_action_check CHECK constraint, across its multi-line layout.
var auditActionCheckLiteral = regexp.MustCompile(`'([a-z_]+)'`)

// verbsFromCheckConstraint returns every verb the effective
// audit_log_action_check admits. The vocabulary grows additively (drop
// CHECK + re-add wider), so the effective set is the LAST migration that
// restates it — reading one pinned file instead is how a later widening
// (0133 added advance_phase) sailed past this gate while the new verb
// rendered no phrase at all. core versions compare as strings, and its
// closed sequence is zero-padded so it sorts below the later unix-second
// stamps, which makes lexical order migration order and the last match win.
func verbsFromCheckConstraint(t *testing.T) []string {
	t.Helper()
	entries, err := os.ReadDir(coreMigrationsDir)
	if err != nil {
		t.Fatalf("reading %s: %v", coreMigrationsDir, err)
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".up.sql") {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)

	var verbs []string
	var source string
	for _, name := range names {
		path := filepath.Join(coreMigrationsDir, name)
		raw, err := os.ReadFile(path) // #nosec G304 -- a *.up.sql name from the trusted migrations tree, test-only
		if err != nil {
			t.Fatalf("reading %s: %v", path, err)
		}
		text := string(raw)
		named := strings.Index(text, auditActionConstraint)
		if named == -1 {
			continue
		}
		rest := text[named:]
		off := strings.Index(rest, "action IN (")
		if off == -1 {
			continue
		}
		clause := rest[off:]
		end := strings.Index(clause, ")")
		if end == -1 {
			t.Fatalf("%s: unterminated \"action IN (\" clause", path)
		}
		matches := auditActionCheckLiteral.FindAllStringSubmatch(clause[:end], -1)
		if len(matches) == 0 {
			t.Fatalf("%s: matched the IN clause but found no quoted verbs inside it", path)
		}
		verbs = verbs[:0]
		for _, m := range matches {
			verbs = append(verbs, m[1])
		}
		source = path
	}
	if source == "" {
		t.Fatalf("%s: no migration states an \"action IN (\" clause — has the constraint been renamed?", coreMigrationsDir)
	}
	return verbs
}

func TestRecordHistoryEntryMasksBothPayloadSidesByOmission(t *testing.T) {
	row := recordAuditRow{
		actorType: "human", actorID: "human:x", action: "update",
		before: map[string]any{"email": "old@x.com", "iban": "DE01"},
		after:  map[string]any{"email": "new@x.com", "iban": "DE02"},
	}

	entry := recordHistoryEntry(row, entityFieldMask{"iban": {}}, nil)
	for side, payload := range map[string]map[string]any{"before": entry.Before, "after": entry.After} {
		if _, leaked := payload["iban"]; leaked {
			t.Errorf("masked field leaked through %s: %v", side, payload)
		}
		if payload["email"] == nil {
			t.Errorf("unmasked field withheld from %s: %v", side, payload)
		}
	}

	// A reader whose role withholds nothing: the payload passes through whole.
	entry = recordHistoryEntry(row, nil, nil)
	if entry.Before["iban"] != "DE01" || entry.After["iban"] != "DE02" {
		t.Errorf("an empty mask must pass the payload through: before %v after %v", entry.Before, entry.After)
	}
}

// A LINK's own columns are not the RECORD's before/after. The edge query selects
// both images because the SUMMARY is phrased from them, and a consumer handed
// them on a contact's entry reads `role` and `started_at` as changes to the
// contact. Both halves are asserted: the line still names the other end, and the
// entry carries no field diff for a record that never held those fields.
func TestAnEdgeEntryCarriesNoRecordFieldImages(t *testing.T) {
	row := recordAuditRow{
		actorType: actorTypeHuman, actorID: "human:x", action: actionCreate,
		after: map[string]any{"role": "cto", "is_current_primary": true},
		edge: &edgeSubject{
			kind: "employment", otherType: "company",
			otherID: ids.NewV7(), otherLabel: new("Employer GmbH"),
		},
	}

	entry := recordHistoryEntry(row, nil, nil)
	if entry.Before != nil || entry.After != nil {
		t.Errorf("an edge entry carries before=%v after=%v; those are the LINK's columns, and on the "+
			"record's own entry they read as fields the record never had", entry.Before, entry.After)
	}
	if !strings.Contains(entry.Summary, "Employer GmbH") {
		t.Errorf("the edge line is %q; the images are what phrases it, so withholding them from the "+
			"entry must not withhold them from the summary", entry.Summary)
	}
}

func TestRecordHistoryEntryActorDisplayFallsBackToRawActorID(t *testing.T) {
	row := recordAuditRow{actorType: "human", actorID: "human:1a2b", action: "update"}
	if got := recordHistoryEntry(row, nil, nil).Summary; got != "human:1a2b updated the record" {
		t.Errorf("unresolved actor summary = %q, want the raw actor_id, never an invented name", got)
	}
	row.actorDisplayName = new("Uma Underwriter")
	if got := recordHistoryEntry(row, nil, nil).Summary; got != "Uma Underwriter updated the record" {
		t.Errorf("resolved actor summary = %q", got)
	}
}

// An invitation lets a participant in, so the sentence never reads as though
// the record itself had been invited.
func TestADealRoomInvitationReadsAsASentence(t *testing.T) {
	want := "Rosa invited a participant to the record"
	if got := composeRecordSummary("human", "Rosa", nil, "invite", false, nil); got != want {
		t.Errorf("invite reads %q, want %q", got, want)
	}
}

func TestRecordHistoryVerbsCoverTheAuditCheckVocabulary(t *testing.T) {
	verbs := verbsFromCheckConstraint(t)
	if len(verbs) < 25 {
		// A parse regression (e.g. the clause moved or the regex stopped
		// matching) would silently pass an empty/short list otherwise —
		// the known 0053 count is a floor, not a ceiling, so a widening
		// migration after this one still passes.
		t.Fatalf("parsed only %d verb(s) from %s, want at least 25 — parser likely broken: %v",
			len(verbs), coreMigrationsDir, verbs)
	}
	var missing []string
	for _, verb := range verbs {
		if _, ok := recordHistoryVerbs[verb]; !ok {
			missing = append(missing, verb)
		}
	}
	if len(missing) > 0 {
		t.Errorf("recordHistoryVerbs is missing a rendering phrase for: %s (every verb the audit_log_action_check CHECK admits must have one)",
			strings.Join(missing, ", "))
	}
}

// A masked value is withheld from its own history, on BOTH images.
//
// Hiding the live value and hiding its history is one motion: an amount the
// deal read withholds is otherwise recoverable from the audit diff of any edit
// that touched it, which leaves the mask one read away from meaning nothing.
// The before image matters as much as the after — a withheld figure is just as
// readable from what it used to be.
//
// The group travels: a mask on the amount takes the currency and the ARR with
// it, because the fields it drags belong to the field and not to whichever
// reader noticed.
func TestAMaskedFieldIsWithheldFromItsHistory(t *testing.T) {
	ctx := principal.WithActor(context.Background(), principal.Principal{
		Type: principal.PrincipalHuman, ID: "human:x",
		Permissions: principal.Permissions{
			RowScope:   principal.RowScopeOwn,
			FieldMasks: []principal.FieldMask{{Object: fieldmask.Deal, Field: "amount_minor"}},
		},
	})
	mask, err := withheldHistoryOf(ctx, fieldmask.Deal)
	if err != nil {
		t.Fatal(err)
	}

	row := recordAuditRow{
		actorType: actorTypeHuman, actorID: "human:x", action: "update",
		before: map[string]any{
			"amount_minor": 100, "expected_arr_minor": 1200, "currency": "EUR", "title": "Old",
		},
		after: map[string]any{
			"amount_minor": 900, "expected_arr_minor": 9600, "currency": "USD", "title": "New",
		},
	}
	entry := recordHistoryEntry(row, mask, nil)

	for _, side := range []struct {
		name  string
		image map[string]any
	}{{"before", entry.Before}, {"after", entry.After}} {
		// The three are SPELLED OUT rather than read back from
		// fieldmask.Withheld: derived, a group that stopped including the
		// currency would shrink the mask and this loop together, and the test
		// would pass over an image still carrying it. Held against the group by
		// TestMaskingEitherMoneyFigureWithholdsThePair, one package over.
		for _, field := range []string{"amount_minor", "expected_arr_minor", "currency"} {
			if _, present := side.image[field]; present {
				t.Errorf("the %s image still carries %q: %v — a masked figure is readable from its "+
					"own history", side.name, field, side.image)
			}
		}
		if side.image["title"] == nil {
			t.Errorf("the %s image dropped an unmasked field: %v", side.name, side.image)
		}
	}
}

// The product split adds up to the deal's amount, so the amount's mask takes
// it out of both the record history and the field history.
func TestAMaskedAmountWithholdsTheProductSplitFromHistory(t *testing.T) {
	ctx := principal.WithActor(context.Background(), principal.Principal{
		Type: principal.PrincipalHuman, ID: "human:x",
		Permissions: principal.Permissions{
			RowScope:   principal.RowScopeOwn,
			FieldMasks: []principal.FieldMask{{Object: fieldmask.Deal, Field: "currency"}, {Object: fieldmask.Deal, Field: "expected_arr_minor"}},
		},
	})
	mask, err := withheldHistoryOf(ctx, fieldmask.Deal)
	if err != nil {
		t.Fatal(err)
	}
	split := []any{map[string]any{"product_id": "p-1", "amount_minor": 20000, "currency": "EUR"}}
	row := recordAuditRow{
		actorType: actorTypeHuman, actorID: "human:x", action: "update",
		before: map[string]any{"products": []any{}, "commercial_revision": 1},
		after:  map[string]any{"products": split, "commercial_revision": 2},
	}
	entry := recordHistoryEntry(row, mask, nil)
	if _, present := entry.After["products"]; present {
		t.Fatalf("the record history still carries the product split: %v", entry.After)
	}
	if entry.After["commercial_revision"] == nil {
		t.Fatalf("the record history dropped an unmasked field: %v", entry.After)
	}
	fields := diffAuditRowFields(auditDiffRow{
		action: "update", entityType: fieldmask.Deal, actorType: "agent", before: row.before, after: row.after,
		evidence: map[string]any{"line_after": map[string]any{"unit_price_minor": 200}, "line_change": "added"},
	}, mask, nil)
	if len(fields) == 0 {
		t.Fatal("the field history lost the unmasked revision")
	}
	for _, field := range fields {
		if field.Field == "products" {
			t.Fatalf("the field history still carries the product split: %+v", field)
		}
		if _, present := field.Evidence["line_after"]; present {
			t.Fatalf("an agent's evidence still carries the line's price: %+v", field.Evidence)
		}
	}
}

// With nobody bound to the context, the history mask ERRORS rather than
// answering "nothing is withheld".
//
// An empty mask is what a reader who withholds nothing gets, so returning one
// for a caller nobody identified would hand a record's full before-and-after
// images to a request that never proved who made it. The live value fails
// closed here; its history has to agree.
func TestTheHistoryMaskRefusesWhenNobodyIsAsking(t *testing.T) {
	t.Parallel()

	if _, err := withheldHistoryOf(context.Background(), fieldmask.Deal); err == nil {
		t.Error("the history mask answered a context with no actor — an empty mask reads as " +
			"\"withhold nothing\" and both audit images go out whole")
	}
}

// The edge object carries what the sentence is phrased from. A client words the
// link line in its own language from it.
func TestAnEdgeEntryCarriesTheRoleAndTheChangedFields(t *testing.T) {
	subject := &edgeSubject{
		kind: "employment", otherType: "company",
		otherID: ids.NewV7(), otherLabel: new("Employer GmbH"),
	}

	created := recordHistoryEntry(recordAuditRow{
		actorType: actorTypeHuman, actorID: "human:x", action: actionCreate,
		after: map[string]any{"kind": "employment", "role": "cto"}, edge: subject,
	}, nil, nil)
	if created.Edge.Role == nil || *created.Edge.Role != "cto" || len(created.Edge.ChangedFields) != 0 {
		t.Errorf("a link create reports role=%v fields=%v, want cto and none", created.Edge.Role, created.Edge.ChangedFields)
	}

	updated := recordHistoryEntry(recordAuditRow{
		actorType: actorTypeHuman, actorID: "human:x", action: actionUpdate,
		before: map[string]any{"role": "cto", "ended_at": nil},
		after:  map[string]any{"kind": "employment", "role": "ceo", "ended_at": "2026-01-01"}, edge: subject,
	}, nil, nil)
	if updated.Edge.Role == nil || *updated.Edge.Role != "ceo" ||
		updated.Edge.PreviousRole == nil || *updated.Edge.PreviousRole != "cto" {
		t.Errorf("a role change reports role=%v previous=%v, want ceo from cto", updated.Edge.Role, updated.Edge.PreviousRole)
	}
	if got := strings.Join(updated.Edge.ChangedFields, ","); got != "ended_at,role" {
		t.Errorf("changed fields = %q, want the sorted names without kind", got)
	}

	unlinked := recordHistoryEntry(recordAuditRow{
		actorType: actorTypeHuman, actorID: "human:x", action: actionArchive, edge: subject,
	}, nil, nil)
	if unlinked.Edge.Role != nil || len(unlinked.Edge.ChangedFields) != 0 {
		t.Errorf("an unlink reports role=%v fields=%v, want neither", unlinked.Edge.Role, unlinked.Edge.ChangedFields)
	}
}

// A link row's images are masked by the relationship object's mask, never by
// the page record's. The real resolution is held by the integration test
// TestEdgeHistoryWithholdsAMaskedLinkRoleFromTheEdgeObject.
func TestAnEdgeEntryIsMaskedByTheRelationshipMaskNotThePageRecords(t *testing.T) {
	row := func() recordAuditRow {
		return recordAuditRow{
			actorType: actorTypeHuman, actorID: "human:x", action: actionUpdate,
			before: map[string]any{"role": "cto"}, after: map[string]any{"role": "ceo", "ended_at": "2026-01-01"},
			edge: &edgeSubject{kind: "employment", otherType: "company", otherID: ids.NewV7()},
		}
	}
	pageOnly := recordHistoryEntry(row(), entityFieldMask{"role": {}}, nil)
	if pageOnly.Edge.Role == nil {
		t.Error("the page record's mask hid the link's role; it is the relationship's mask that applies")
	}
	entry := recordHistoryEntry(row(), nil, entityFieldMask{"role": {}})
	if entry.Edge.Role != nil || entry.Edge.PreviousRole != nil {
		t.Errorf("masked role leaked: role=%v previous=%v", entry.Edge.Role, entry.Edge.PreviousRole)
	}
	if got := strings.Join(entry.Edge.ChangedFields, ","); got != "ended_at" {
		t.Errorf("changed fields = %q, want the masked field left out", got)
	}
}

// Clearing a role still says which role went away.
func TestAnEdgeEntryReportsTheRoleAnUpdateCleared(t *testing.T) {
	entry := recordHistoryEntry(recordAuditRow{
		actorType: actorTypeHuman, actorID: "human:x", action: actionUpdate,
		before: map[string]any{"role": "cto"}, after: map[string]any{"role": ""},
		edge: &edgeSubject{kind: "employment", otherType: "company", otherID: ids.NewV7()},
	}, nil, nil)
	if entry.Edge.Role != nil || entry.Edge.PreviousRole == nil || *entry.Edge.PreviousRole != "cto" {
		t.Errorf("a cleared role reports role=%v previous=%v, want none and cto", entry.Edge.Role, entry.Edge.PreviousRole)
	}
}

func TestAReaderWithoutTheRelationshipGrantIsNotToldALinkStayedOff(t *testing.T) {
	for name, c := range map[string]struct {
		objects map[string]principal.ObjectGrant
		want    []string
	}{
		"with the grant":    {map[string]principal.ObjectGrant{EdgeEntityType: {Read: true}}, []string{"tag", EdgeEntityType, "list"}},
		"without the grant": {map[string]principal.ObjectGrant{"contact": {Read: true}}, []string{"tag", "list"}},
	} {
		ctx := principal.WithActor(context.Background(), principal.Principal{
			Type: principal.PrincipalHuman, ID: "human:x", UserID: ids.NewV7(), SeatType: principal.SeatFull,
			Permissions: principal.Permissions{Objects: c.objects},
		})
		row := recordAuditRow{actorType: "human", action: "restore", leftBehindKinds: []string{"tag", EdgeEntityType, "list"}}

		wire := recordHistoryEntryToWire(recordHistoryEntry(readableLinksOnly(ctx, row), nil, nil))

		var got []string
		if wire.LeftBehind != nil {
			for _, left := range *wire.LeftBehind {
				got = append(got, string(left.Kind))
			}
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: the entry names %v, want %v", name, got, c.want)
		}
	}
}

func TestAnEntryThatLeftNothingBehindSaysNothingOfIt(t *testing.T) {
	entry := recordHistoryEntry(recordAuditRow{actorType: "human", action: "restore"}, nil, nil)
	if wire := recordHistoryEntryToWire(entry); wire.LeftBehind != nil {
		t.Errorf("left_behind = %v, want it absent", *wire.LeftBehind)
	}
}
