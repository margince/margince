// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package contacts

// Manual creates meet the PO-F chokepoint under the per-lane policy
// creatededupe.go states: a claimed ADDRESS still refuses with the 409
// contract (existing id disclosed under visibility); a shared PHONE does
// not refuse but records the pair, because an exact hit routes past the
// fuzzy tier and would otherwise leave no trail at all; and a fuzzy
// near-match creates the record anyway and leaves both the queue row and
// one dedupe_near_match system_log line, committed in the same
// transaction as the create.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// nearMatchLines returns every dedupe_near_match ledger line for one
// created entity, so a test can assert both presence and count.
func nearMatchLines(ctx context.Context, t *testing.T, e *dedupeEnv, entityType string, createdID ids.UUID) []struct {
	MatchedID  string
	Confidence float64
} {
	t.Helper()
	var out []struct {
		MatchedID  string
		Confidence float64
	}
	err := e.store.tx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			SELECT detail->>'matched_id', (detail->>'confidence')::float8
			  FROM system_log
			 WHERE action = 'dedupe_near_match'
			   AND detail->>'entity_type' = $1
			   AND detail->>'created_id' = $2`,
			entityType, createdID.String())
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var line struct {
				MatchedID  string
				Confidence float64
			}
			if err := rows.Scan(&line.MatchedID, &line.Confidence); err != nil {
				return err
			}
			out = append(out, line)
		}
		return rows.Err()
	})
	if err != nil {
		t.Fatalf("read dedupe_near_match ledger: %v", err)
	}
	return out
}

// openCandidatePairs returns every OPEN review-queue row naming one created
// entity, with the other side and the score. It reads dedupe_candidate itself
// rather than the near-match ledger: the ledger records the fuzzy tier's own
// working, while the queue is what a human is actually shown, and a pair can
// reach the queue from an exact lane that writes no ledger line at all.
func openCandidatePairs(ctx context.Context, t *testing.T, e *dedupeEnv, entityType string, createdID ids.UUID) []struct {
	OtherID    string
	Confidence float64
} {
	t.Helper()
	var out []struct {
		OtherID    string
		Confidence float64
	}
	err := e.store.tx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			SELECT CASE WHEN left_contact_id = $2 THEN right_contact_id ELSE left_contact_id END,
			       confidence
			  FROM dedupe_candidate
			 WHERE entity_type = $1 AND disposition = 'open'
			   AND $2 IN (left_contact_id, right_contact_id)`,
			entityType, createdID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var pair struct {
				OtherID    string
				Confidence float64
			}
			if err := rows.Scan(&pair.OtherID, &pair.Confidence); err != nil {
				return err
			}
			out = append(out, pair)
		}
		return rows.Err()
	})
	if err != nil {
		t.Fatalf("read the dedupe review queue: %v", err)
	}
	return out
}

func TestCreateContactFuzzyNearMatchCreatesAndRecords(t *testing.T) {
	t.Parallel()
	e := setupDedupe(t)
	ctx := e.as()
	johnID, _ := e.seedEmployedContact(ctx, t, "John Doe", "john.doe@acme.test", "Acme GmbH", "acme.test")

	// Similar name + an address on the employer's domain: 0.55·0.9667 +
	// 0.45·0.8 = 0.8917 ≥ 0.72 → fuzzy review. The manual policy creates
	// anyway — a probability never blocks a human — and records the pair.
	created, err := e.store.CreateContact(ctx, CreateContactInput{
		FullName: "Jon Doe", Source: "manual",
		Emails: []ContactEmailInput{{Email: "jon@acme.test", EmailType: "work", IsPrimary: true}},
	})
	if err != nil {
		t.Fatalf("a fuzzy near-match must create, not block: %v", err)
	}

	lines := nearMatchLines(ctx, t, e, "contact", ids.UUID(created.Id))
	if len(lines) != 1 {
		t.Fatalf("got %d dedupe_near_match lines for the created contact, want exactly 1", len(lines))
	}
	if lines[0].MatchedID != johnID.String() {
		t.Fatalf("recorded matched_id = %s, want the incumbent %s", lines[0].MatchedID, johnID)
	}
	if lines[0].Confidence < dedupeReviewThreshold {
		t.Fatalf("recorded confidence %.4f below the review threshold %.2f", lines[0].Confidence, dedupeReviewThreshold)
	}

	// The incumbent himself was created through the same path with no
	// near neighbour — a clean create must not leave a ledger line.
	if clean := nearMatchLines(ctx, t, e, "contact", johnID.UUID); len(clean) != 0 {
		t.Fatalf("a no-match create left %d dedupe_near_match lines, want 0", len(clean))
	}
}

func TestCreateContactExactEmailStillRefusesWith409(t *testing.T) {
	t.Parallel()
	e := setupDedupe(t)
	ctx := e.as()
	johnID, _ := e.seedEmployedContact(ctx, t, "John Doe", "john.exact@acme.test", "Acme GmbH", "acme.test")

	_, err := e.store.CreateContact(ctx, CreateContactInput{
		FullName: "Johnny Doe", Source: "manual",
		Emails: []ContactEmailInput{{Email: "JOHN.EXACT@ACME.TEST", EmailType: "work", IsPrimary: true}},
	})
	var dup *DuplicateEmailError
	if !errors.As(err, &dup) {
		t.Fatalf("exact email collision must stay the typed 409, got %v", err)
	}
	if dup.ExistingID != johnID {
		t.Fatalf("409 discloses %s, want the incumbent %s", dup.ExistingID, johnID)
	}
}

// A shared phone number is the exact lane a manual create CAN hit, and the
// one whose policy is neither of the other two: a household line and a
// switchboard belong to several real contacts, so refusing would be wrong, and
// staying silent would be worse than the fuzzy tier — an exact hit returns
// before scoring, so nothing else would record this pair.
//
// The names here are deliberately unalike and the addresses unrelated, so the
// fuzzy tier cannot reach the review threshold. If this test passes, the phone
// lane is what put the pair on the queue.
func TestCreateContactSharingAPhoneCreatesAndRecordsThePair(t *testing.T) {
	t.Parallel()
	e := setupDedupe(t)
	ctx := e.as()
	const household = "+4915100000501"
	incumbent := e.seedContact(ctx, t, "Wilhelmina Braunschweiger", []string{"w@household.test"}, []string{household})

	// The second number arrives in a different notation of the same line; the
	// lane compares the stored E.164 form, so it still matches.
	created, err := e.store.CreateContact(ctx, CreateContactInput{
		FullName: "Tim Ho", Source: "manual",
		Emails: []ContactEmailInput{{Email: "tim@elsewhere.test", EmailType: "work", IsPrimary: true}},
		Phones: []ContactPhoneInput{{Phone: "0049 151 0000 0501", PhoneType: "home", IsPrimary: true}},
	})
	if err != nil {
		t.Fatalf("a shared phone must not refuse a manual create: %v", err)
	}
	createdID := ids.From[ids.ContactKind](ids.UUID(created.Id))

	rows := openCandidates(ctx, t, e, entityContact)
	if len(rows) != 1 {
		t.Fatalf("open queue holds %d candidates after a create on a shared number, want exactly 1", len(rows))
	}
	pair := map[ids.UUID]bool{rows[0].LeftID: true, rows[0].RightID: true}
	if !pair[incumbent.UUID] || !pair[createdID.UUID] {
		t.Fatalf("candidate pair = {%s, %s}, want it to name the incumbent %s and the create %s",
			rows[0].LeftID, rows[0].RightID, incumbent, createdID)
	}
	if rows[0].Confidence != identityConflictConfidence {
		t.Fatalf("confidence = %v, want the exact-key ceiling %v — an established key on both records outranks any similarity score",
			rows[0].Confidence, identityConflictConfidence)
	}

	// The evidence must name the number the lane matched on, in the stored
	// form, on BOTH sides: that equality is the whole finding.
	var evidence []evidenceEntry
	if err := json.Unmarshal(rows[0].Evidence, &evidence); err != nil {
		t.Fatalf("unmarshal evidence: %v", err)
	}
	found := false
	for _, ev := range evidence {
		if ev.Field != fieldPhone {
			continue
		}
		if ev.LeftValue == nil || ev.RightValue == nil {
			t.Fatalf("phone evidence entry %+v names only one side", ev)
		}
		if *ev.LeftValue != household || *ev.RightValue != household {
			t.Fatalf("phone evidence = %q / %q, want the shared number %q on both sides",
				*ev.LeftValue, *ev.RightValue, household)
		}
		found = true
	}
	if !found {
		t.Fatalf("evidence %+v does not name the shared phone that routed this decision", evidence)
	}

	// The ledger line belongs to the fuzzy arm — it records a SCORE that was
	// acted on. An exact key hit has no score to justify, and the queue row is
	// the trail; a line here would claim a near-match judgment nobody made.
	if lines := nearMatchLines(ctx, t, e, entityContact, ids.UUID(created.Id)); len(lines) != 0 {
		t.Fatalf("an exact phone collision left %d dedupe_near_match lines, want 0", len(lines))
	}
}

func TestCreateCompanyFuzzyNearMatchCreatesAndRecords(t *testing.T) {
	t.Parallel()
	e := setupDedupe(t)
	ctx := e.as()
	incumbent, err := e.store.CreateCompany(ctx, CreateCompanyInput{
		DisplayName: "Wayne Enterprises GmbH", Source: "manual",
		Domains: []CompanyDomainInput{{Domain: "wayne.test", IsPrimary: true}},
	})
	if err != nil {
		t.Fatal(err)
	}

	// Same stem, different legal suffix, no shared domain: suffix
	// normalization scores 1.0 → fuzzy review. Different legal entities
	// are a human's call, so the create proceeds and the pair records.
	created, err := e.store.CreateCompany(ctx, CreateCompanyInput{
		DisplayName: "Wayne Enterprises Inc", Source: "manual",
		Domains: []CompanyDomainInput{{Domain: "wayne-us.test", IsPrimary: true}},
	})
	if err != nil {
		t.Fatalf("a fuzzy near-match must create, not block: %v", err)
	}

	lines := nearMatchLines(ctx, t, e, "company", ids.UUID(created.Id))
	if len(lines) != 1 {
		t.Fatalf("got %d dedupe_near_match lines for the created company, want exactly 1", len(lines))
	}
	if lines[0].MatchedID != ids.UUID(incumbent.Id).String() {
		t.Fatalf("recorded matched_id = %s, want the incumbent %s", lines[0].MatchedID, incumbent.Id)
	}
	if lines[0].Confidence < dedupeReviewThreshold {
		t.Fatalf("recorded confidence %.4f below the review threshold %.2f", lines[0].Confidence, dedupeReviewThreshold)
	}

	if clean := nearMatchLines(ctx, t, e, "company", ids.UUID(incumbent.Id)); len(clean) != 0 {
		t.Fatalf("a no-match create left %d dedupe_near_match lines, want 0", len(clean))
	}
}

func TestCreateCompanyExactDomainStillRefusesWith409(t *testing.T) {
	t.Parallel()
	e := setupDedupe(t)
	ctx := e.as()
	incumbent, err := e.store.CreateCompany(ctx, CreateCompanyInput{
		DisplayName: "Stark Industries GmbH", Source: "manual",
		Domains: []CompanyDomainInput{{Domain: "stark.test", IsPrimary: true}},
	})
	if err != nil {
		t.Fatal(err)
	}

	_, err = e.store.CreateCompany(ctx, CreateCompanyInput{
		DisplayName: "Totally Unrelated Name", Source: "manual",
		Domains: []CompanyDomainInput{{Domain: "STARK.TEST", IsPrimary: true}},
	})
	var dup *DuplicateDomainError
	if !errors.As(err, &dup) {
		t.Fatalf("exact domain collision must stay the typed 409, got %v", err)
	}
	if dup.ExistingID.UUID != ids.UUID(incumbent.Id) {
		t.Fatalf("409 discloses %s, want the incumbent %s", dup.ExistingID, incumbent.Id)
	}
}

// LARS'S CASE, 2026-08-25: one contact, a second business card, a different
// address. Same name, same employer, and no key in common — the second card
// carries the new address and nothing else that has been seen before.
//
// This is the scenario a rep actually hits. A card is typed in with a personal
// address, or with a typo, and nothing on it matches what is stored except who
// the contact is and where they work. The email lane cannot fire, because the
// addresses differ by construction; the phone lane cannot fire, because a card
// hand-entered in a hurry often carries no number at all.
//
// It has to reach a human. Merging two contacts is not a decision an automatic
// rule should take — a father and son at one firm are a real pair of records
// that share everything this test shares — so the answer is the review queue,
// not a silent merge and not a refusal.
func TestCreateContactWithASecondAddressAtTheSameEmployerIsQueuedForAHuman(t *testing.T) {
	t.Parallel()
	e := setupDedupe(t)
	ctx := e.as()
	lucyID, companyID := e.seedEmployedContact(ctx, t,
		"Lucy Vo", "lucy.vo@terralogic.test", "Terralogic", "terralogic.test")

	// The second card: identical name, an address nobody has seen, no phone.
	// The employment edge is stated the way a rep filing a card would state it
	// — they know where she works, which is the whole reason the pair is worth
	// a human's glance.
	created, err := e.store.CreateContact(ctx, CreateContactInput{
		FullName: "Lucy Vo", Source: "manual",
		Emails: []ContactEmailInput{{Email: "lucy@personal.test", EmailType: "personal", IsPrimary: true}},
	})
	if err != nil {
		t.Fatalf("a second card must create, never block — a probability is not a conflict: %v", err)
	}
	createdID := ids.From[ids.ContactKind](ids.UUID(created.Id))
	primary := true
	if _, err := e.store.CreateRelationship(ctx, CreateRelationshipInput{
		Kind: "employment", ContactID: &createdID, CompanyID: &companyID,
		IsCurrentPrimary: &primary, Source: "manual",
	}); err != nil {
		t.Fatalf("attach the second card's employer: %v", err)
	}

	pairs := openCandidatePairs(ctx, t, e, "contact", ids.UUID(created.Id))
	if len(pairs) != 1 {
		t.Fatalf("got %d open dedupe candidates for the second card, want exactly 1 — "+
			"one contact with two addresses at one employer is the case a human has to settle", len(pairs))
	}
	if pairs[0].OtherID != lucyID.String() {
		t.Fatalf("the candidate names %s, want the incumbent %s", pairs[0].OtherID, lucyID)
	}
}

// The other half of the same rule, and the reason the lane flags instead of
// merging: two DIFFERENT contacts can be written exactly the same way. A father
// and son at one firm share a name and an employer and are two real records.
//
// So the create must succeed and both records must survive. The pair still
// reaches the queue — a human is the only one who can tell these two cases
// apart — but nothing about the second record is merged, moved or refused.
func TestAnIdenticalNameCreatesASecondRecordAndNeverMergesIt(t *testing.T) {
	t.Parallel()
	e := setupDedupe(t)
	ctx := e.as()
	seniorID, _ := e.seedEmployedContact(ctx, t,
		"Karl Fischer", "karl.fischer@fischerbau.test", "Fischer Bau", "fischerbau.test")

	// The junior's address is on a DIFFERENT domain, deliberately. A shared
	// employer domain scores 0.8 on the company term and carries the pair over the
	// fuzzy bar on its own — which would prove the old tier still works and say
	// nothing about the name lane. This pair has the name and nothing else.
	junior, err := e.store.CreateContact(ctx, CreateContactInput{
		FullName: "Karl Fischer", Source: "manual",
		Emails: []ContactEmailInput{{Email: "karl.junior@privat.test", EmailType: "personal", IsPrimary: true}},
	})
	if err != nil {
		t.Fatalf("two contacts may share a name: %v", err)
	}
	if ids.UUID(junior.Id) == seniorID.UUID {
		t.Fatal("the create returned the incumbent's id — the lane merged two records it was only allowed to question")
	}

	// Both rows are live. A lane that flags must leave the data exactly as a
	// lane that did nothing would.
	var live int
	if err := e.store.tx(ctx, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx,
			`SELECT count(*) FROM contact WHERE id IN ($1, $2) AND archived_at IS NULL AND merged_into_id IS NULL`,
			seniorID, ids.UUID(junior.Id)).Scan(&live)
	}); err != nil {
		t.Fatalf("count the two records: %v", err)
	}
	if live != 2 {
		t.Fatalf("got %d live unmerged records, want 2 — flagging a pair must not touch either row", live)
	}

	// And the question was asked, once.
	if pairs := openCandidatePairs(ctx, t, e, "contact", ids.UUID(junior.Id)); len(pairs) != 1 {
		t.Fatalf("got %d open candidates, want exactly 1 — a name collision is a question, and it has to be put", len(pairs))
	}
}

// A create that resembles nobody must still write nothing. The lane is narrow
// by construction — it fires on an exact normalized name and on nothing else —
// and this is what holds it there: a near-name below the fuzzy bar has no key
// in common and no exact name either, so it is simply a new contact.
func TestANameNobodySharesLeavesTheQueueEmpty(t *testing.T) {
	t.Parallel()
	e := setupDedupe(t)
	ctx := e.as()
	e.seedEmployedContact(ctx, t, "Karl Fischer", "karl.fischer@fischerbau.test", "Fischer Bau", "fischerbau.test")

	created, err := e.store.CreateContact(ctx, CreateContactInput{
		FullName: "Karla Fischerova", Source: "manual",
		Emails: []ContactEmailInput{{Email: "karla@elsewhere.test", EmailType: "work", IsPrimary: true}},
	})
	if err != nil {
		t.Fatalf("create an unrelated contact: %v", err)
	}
	if pairs := openCandidatePairs(ctx, t, e, "contact", ids.UUID(created.Id)); len(pairs) != 0 {
		t.Fatalf("got %d open candidates for a name nobody shares, want 0 — "+
			"a lane that queues everything is a queue nobody works", len(pairs))
	}
}

// The name lane rests on this: any pair namematch.Fold calls equal must reach
// the equality test. So the SQL candidate query has to admit it.
//
// Those are two different normalizations. SQL folds with lower + unaccent.
// namematch.Fold does Unicode full case folding, strips combining marks, and
// trims. They may differ while SQL only narrows a candidate set for a score.
// A lane that decides on equality cannot allow it. An approximate prefilter can
// hide a row that is equal, and the lane then misses the duplicate.
//
// The untrimmed pair below is a real divergence and not a hypothetical one: Go
// calls "  Ada Lindqvist  " and "Ada Lindqvist" equal, and a bare SQL comparison
// does not. The trigram arm happens to rescue it, which is exactly why this test
// exists — the lane must not depend on one approximate arm covering for another.
// goEqualNamePair is one pair the contact key calls equal, and the two tests
// below both read this list: one asks whether the lane SEES the pair, the other
// asks whether the arm that guarantees it does. Two lists would let the arm's
// guarantee be asserted over a smaller set than the lane's.
type goEqualNamePair struct {
	name      string
	incumbent string
	second    string
}

var goEqualNamePairs = []goEqualNamePair{
	{"identical", "Ada Lindqvist", "Ada Lindqvist"},
	{"case differs", "Ada Lindqvist", "ADA LINDQVIST"},
	{"untrimmed", "Ada Lindqvist", "  Ada Lindqvist  "},
	{"accents", "Renée Bär", "Renee Bar"},
	{"sharp s", "Anna Straße", "Anna Strasse"},
	// Reflowed internal whitespace, which is how a name copied off a crawled
	// page arrives.
	{"internal whitespace", "Ada Lindqvist", "Ada  Lindqvist"},
	{"internal whitespace and accents", "Éva Ő", "Eva  O"},
	// Greek final sigma: full folding maps ς onto σ, lower() does not, so this
	// pair is one contact in Go and — until the arm folded it too — two in SQL.
	{"greek final sigma", "Οδυσσεύς Παππάς", "ΟΔΥΣΣΕΥΣ ΠΑΠΠΑΣ"},
	// The apostrophe the SQL arm folds, which the key folds to agree with it.
	{"apostrophe", "Sean O'Brien", "Sean OBrien"},
	// A dash reads as a space, in the Go key and in the SQL arm alike.
	{"hyphen", "Karl-Heinz Fischer", "Karl Heinz Fischer"},
	{"en dash", "Karl–Heinz Fischer", "Karl Heinz Fischer"},
	{"unicode hyphen", "Karl‐Heinz Fischer", "Karl Heinz Fischer"},
	{"non-breaking hyphen", "Karl‑Heinz Fischer", "Karl Heinz Fischer"},
	{"figure dash", "Karl‒Heinz Fischer", "Karl Heinz Fischer"},
	{"em dash", "Karl—Heinz Fischer", "Karl Heinz Fischer"},
	{"two hyphens and accents", "Anna-Lena Müller-Lüdenscheidt", "Anna Lena Muller Ludenscheidt"},
	{"dash runs and ends", "-Karl--Heinz – Fischer-", "Karl Heinz Fischer"},
}

// The arm's own claim, asked of the arm. The reachability test below cannot ask
// it: the candidate query ORs three arms and the trigram one answers first, so a
// pair reaches the lane whether or not this arm admits it — every pair here does
// reach it with the arm reverted. What the arm exists for is that the lane not
// DEPEND on a similarity threshold, and only a direct question holds that.
func TestTheNameKeyArmAdmitsEveryGoEqualPair(t *testing.T) {
	t.Parallel()
	e := setupDedupe(t)
	ctx := e.as()
	for _, tc := range goEqualNamePairs {
		t.Run(tc.name, func(t *testing.T) {
			if NormalizeContactName(tc.incumbent) != NormalizeContactName(tc.second) {
				t.Fatalf("NormalizeContactName does not call %q and %q equal, so this row asserts nothing "+
					"about the arm — fix the key or drop the row", tc.incumbent, tc.second)
			}
			var admitted bool
			if err := e.store.tx(ctx, func(tx pgx.Tx) error {
				return tx.QueryRow(ctx,
					`SELECT `+exactNameKeySQL("$1")+` = `+exactNameKeySQL("$2"),
					tc.incumbent, tc.second).Scan(&admitted)
			}); err != nil {
				t.Fatalf("ask the arm about %q and %q: %v", tc.incumbent, tc.second, err)
			}
			if !admitted {
				t.Errorf("the name-key arm does not admit %q against %q, which the contact key calls "+
					"one name — the lane is left depending on the trigram arm's threshold for this pair",
					tc.second, tc.incumbent)
			}
		})
	}
}

func TestEveryNameGoCallsEqualReachesTheNameLane(t *testing.T) {
	t.Parallel()
	for _, tc := range goEqualNamePairs {
		t.Run(tc.name, func(t *testing.T) {
			// A FATAL guard, not a skip. The guard asks the key the lane
			// decides on, and a row the key does not call equal is a row this
			// table has no business carrying: it asserts nothing and says so
			// to nobody. One row sat here in exactly that state — an
			// apostrophe pair the fold never touched — and a skip is also how
			// the five real rows would go quiet if the key ever stopped
			// folding case or accents, which is the failure this file's own
			// comment warns about, aimed at the test instead of the lane.
			if NormalizeContactName(tc.incumbent) != NormalizeContactName(tc.second) {
				t.Fatalf("NormalizeContactName does not call %q and %q equal, so this row asserts nothing "+
					"about the lane — fix the key or drop the row", tc.incumbent, tc.second)
			}
			e := setupDedupe(t)
			ctx := e.as()
			first, err := e.store.CreateContact(ctx, CreateContactInput{
				FullName: tc.incumbent, Source: "manual",
				Emails: []ContactEmailInput{{Email: "first@lane.test", EmailType: "work", IsPrimary: true}},
			})
			if err != nil {
				t.Fatalf("seed the incumbent: %v", err)
			}
			second, err := e.store.CreateContact(ctx, CreateContactInput{
				FullName: tc.second, Source: "manual",
				Emails: []ContactEmailInput{{Email: "second@lane.test", EmailType: "work", IsPrimary: true}},
			})
			if err != nil {
				t.Fatalf("create the second record: %v", err)
			}
			pairs := openCandidatePairs(ctx, t, e, "contact", ids.UUID(second.Id))
			if len(pairs) != 1 {
				t.Fatalf("%q against %q left %d candidates, want 1 — NormalizeContactName calls these the same name, "+
					"so the candidate query has to admit the row", tc.second, tc.incumbent, len(pairs))
			}
			if pairs[0].OtherID != ids.UUID(first.Id).String() {
				t.Errorf("the candidate names %s, want the incumbent %s", pairs[0].OtherID, ids.UUID(first.Id))
			}
		})
	}
}

// Twenty contacts, ten given names each shared by two contacts at one employer's
// domain with different surnames and addresses: none is a possible duplicate.
func TestCreatingContactsThatOnlyShareAGivenNameFilesNoCandidate(t *testing.T) {
	t.Parallel()
	e := setupDedupe(t)
	ctx := e.as()
	givenNames := []string{"Maria", "Thomas", "Sofia", "Daniel", "Laura", "Martin", "Julia", "Peter", "Nina", "Lukas"}
	surnames := []string{"Vogel", "Brandt", "Keller", "Hartmann", "Lindner", "Schreiber", "Winter", "Albrecht", "Kaiser", "Neumann"}
	var created []ids.UUID
	for i, given := range givenNames {
		for j, surname := range []string{surnames[i], surnames[(i+3)%len(surnames)] + "berg"} {
			c, err := e.store.CreateContact(ctx, CreateContactInput{
				FullName: given + " " + surname, Source: "manual",
				Emails: []ContactEmailInput{{
					Email: fmt.Sprintf("c%d-%d@acme.test", i, j), EmailType: "work", IsPrimary: true,
				}},
			})
			if err != nil {
				t.Fatalf("create %s %s: %v", given, surname, err)
			}
			created = append(created, ids.UUID(c.Id))
		}
	}
	for _, id := range created {
		if pairs := openCandidatePairs(ctx, t, e, "contact", id); len(pairs) != 0 {
			t.Fatalf("contact %s filed %d candidates for a shared given name, want 0", id, len(pairs))
		}
	}
}
