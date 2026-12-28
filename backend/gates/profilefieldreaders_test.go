// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//gate:kind census H2

package gates

// contact_profile_field holds what a machine asserted about a contact, and
// ai_feedback holds what a human then decided about that assertion. A surface
// that shows the value without consulting the ledger shows the reader the exact
// claim they already overrode — so consulting it cannot be one caller's job.
//
// contact360's readProfileFields overlays the verdict and its comment says it is
// every read that renders the table. That was a claim with nothing holding it,
// which is the shape this repo's own rulebook forbids: "a comment may not claim
// to be the only implementation unless a test holds it", and every such claim
// audited in this tree had turned out false. This is the test.
//
// It judges READS that serve values, so an existence probe and a merge relink
// are not subjects: neither hands a stored value to anybody, and asking them to
// consult a verdict ledger would be asking the wrong question.

import (
	"go/ast"
	"go/parser"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/shared/gatekit"
)

var profileFieldRead = gatekit.TableReadPattern("contact_profile_field")

// evidenceRead and contactEvidence read a contact's rows in field_provenance,
// which a writer reads directly where the view cannot be locked.
var (
	evidenceRead    = gatekit.TableReadPattern("field_provenance")
	contactEvidence = regexp.MustCompile(`'contact'`)
)

// readsProfileFields reports whether a statement reads a contact's evidence,
// through the view or in field_provenance.
func readsProfileFields(sql string) bool {
	return profileFieldRead.MatchString(sql) || (evidenceRead.MatchString(sql) && contactEvidence.MatchString(sql))
}

// selectsValues distinguishes a read that serves the assertion from one that
// only asks whether a row exists or moves it. `SELECT 1 … EXISTS` and a
// `DELETE`/`UPDATE … SET contact_id` touch the table without ever putting a
// machine's claim in front of a reader.
//
// The value column may sit ANYWHERE in the projection, so the match spans from
// SELECT to FROM rather than anchoring on the first column. Anchoring on the
// first is how it was written and it was wrong in the direction that matters:
// `SELECT ppf.contact_id, ppf.value FROM contact_profile_field` serves the value
// and would have escaped the census entirely, leaving this gate green over the
// defect it exists to name. It only passed at all because sar.go happens to
// list `field` first.
//
// `field` is deliberately NOT one of the value words. It is the column that
// says WHICH assertion a row is about, so it appears in the WHERE of every
// existence probe on this table — including one nested inside an unrelated
// query, which is how the candidate sweep in enrichsignature.go came to look
// like a value reader. The words below are the assertion ITSELF and its
// evidence, which is what a verdict can overturn.
//
// A STAR projection is a value serve too, and it names none of those words.
// `SELECT *` and `SELECT ppf.*` are matched separately for that reason: a
// census that misses them misses them SILENTLY, which is the one direction
// this gate must not fail in.
//
// The residue, and it fails the safe way: the words are matched between a
// SELECT and a later FROM within a statement that names this table, so a
// `value` column belonging to a DIFFERENT table in the same statement matches
// too. That is a false POSITIVE — it surfaces as a reader that must be
// overlaid or ratified, never as silence — and a wrong waiver is visible in
// review where a missed reader is not.
// valueColumns are the columns that carry the assertion itself or the evidence
// for it — the things a human verdict can overturn.
//
// A list rather than words spelled inside the pattern, so the defect test can
// COMPARE it against a set of words that test writes out for itself. The test
// deliberately does not iterate this list to build its cases: a case derived
// from the same list the pattern is built from disappears when a word does, and
// proves nothing about that word. The comparison is what holds both directions
// — a word dropped here fails, and a word added here fails until the test names
// it too.
var valueColumns = []string{"value", "evidence_snippet", "source_ref", "evidence_ref", "confidence"}

var selectsValues = regexp.MustCompile(
	`(?is)SELECT\s.*?(?:\b(?:` + strings.Join(valueColumns, "|") + `)\b|(?:[a-z_]+\.)?\*).*?\sFROM\s`)

// profileFieldValueReaders ratifies each statement that serves values from the
// table WITHOUT the verdict overlay, and says what each one costs.
// Keyed by FILE AND READER. Keyed by file, an entry written for one reader
// silently covered every reader added to that file afterwards, and the gate
// that exists to find unoverlaid readers could not see them.
var profileFieldValueReaders = gatekit.Waive(map[string]string{
	"internal/modules/contacts/signaturetrunk.go:correctSignatureNumbers":             "The system repair selects a snippet to verify the trunk prefix, never to serve it. correctedProfileFieldNames excludes any correction before this read.",
	"internal/modules/contacts/contactprofilefieldwrite.go:dropProfileFieldSupportTx": "the narrowing serves the value to NOBODY: it drops one mail's support and hands the stored address line to the employer-street take-back, which compares it against what the company carries. Overlaying a verdict would compare what a human said rather than what the record holds. The cost is that this file must be re-examined if it ever grows a read that reaches a reader",
	"internal/modules/contacts/mergerelink.go:relinkContactReferences":                "the merge copies each surviving evidence row from the merged-away contact to the survivor, value and provenance together, and deletes the source rows. It serves nobody: the values move between two records and are read back through contact360 afterwards like any other, verdict and all. Overlaying here would write the OVERLAID value into the survivor's row and destroy the distinction between what the machine asserted and what a human decided about it — the copy must be faithful precisely because the ledger is consulted later. The separate moveKindIDOwned path carries the verdict ledger with target-wins collision handling; this raw copy must not apply the ledger before that collision is resolved",
	"internal/modules/contacts/profilefieldrestore.go:readUndo":                       "the restore serves the value to NOBODY: it reads the row under FOR UPDATE to decide whether the undo may proceed — is the value still the one that was written, and is there a superseded value to put back — and the only thing it returns to a caller is 204. Overlaying a verdict here would make that test WRONG rather than safer: the overlaid value is what a human said, the stored value is what the record carries, and the CAS has to compare against what the record carries or it would refuse an undo of a value a human corrected in the ledger without touching. The reader who then re-reads the field goes through readProfileFields and sees the overlay as always. The cost is that this file must be re-examined if it ever grows a read that reaches a reader",
	"internal/modules/contacts/contactprofilefieldwrite.go:writeProfileFieldRow":      "the writer serves the value to NOBODY: when a phone number replaces the older number of its country, the statement deletes the older number's row and carries its stored value, author and date into the new row's undo buffer, row to row, inside one INSERT. Overlaying a verdict would write what a human SAID into superseded_value, and the undo would then put back a value the record never carried. The reader who re-reads the field goes through readProfileFields and sees the overlay as always. The cost is that this file must be re-examined if it ever grows a read that reaches a reader",
	"internal/modules/contacts/fillretraction.go:fillStands":                          "the undo of a machine fill serves the value to NOBODY: it reads the rows one pass wrote to decide whether they still stand — present, uncorrected, and still what the title column and the phone list carry — and answers only undoable or refused. The ledger IS consulted, in the same statement: a field carrying a live `corrected` verdict reads as changed since, so the undo refuses rather than clearing what a human ruled on. Overlaying the verdict instead would compare what a human SAID against what the record carries, which is the comparison readUndo explains is wrong. The cost is that this file must be re-examined if it ever grows a read that reaches a reader",
	"internal/modules/contacts/observedcontact.go:seedFromColumn":                     "seedFromColumn serves the value to NOBODY. It reads one field's sidecar row and compares it to the contact COLUMN beside it, answering a question about provenance rather than about content: does the column hold something this table never wrote — a title somebody typed by hand — which is therefore about to be replaced with no record of what it was. The answer decides only what goes into the undo buffer. Overlaying a verdict would make the comparison WRONG rather than safer: the overlaid value is what a human said, the column is what the record carries, and a match between them would then read as 'the sidecar accounts for this column' in exactly the case where the two disagree and the typed value is the one about to be lost. The cost is that this file must be re-examined if it ever grows a read that reaches a reader",
	"internal/modules/contacts/observedcontact.go:heldFieldValue":                     "heldFieldValue serves the value to NOBODY: it reads the stored value before a dated statement lands, and the writer compares it to the statement only to report whether the statement replaced a different value. Overlaying a verdict would compare what a human SAID against the statement, and the report would then call a replacement of the stored value an import. The card import reads the ledger itself and writes no corrected field. The cost is that this file must be re-examined if it ever grows a read that reaches a reader",
	"internal/modules/contacts/signatureretraction.go:takeBackSignatureFieldsTx":      "the retraction serves the value to NOBODY: it reads f.value to compare against the contact COLUMN, which is the compare-and-swap that decides whether the column may be restored. Overlaying a verdict would make that test WRONG rather than safer, for the reason RestoreProfileField gives above — the overlaid value is what a human SAID and the column is what the record carries, so a match between them would read as 'this pass wrote the column' in exactly the case where a human has since typed something else, and their answer would be overwritten. The ledger IS consulted, on the other side of the same statement: a field carrying a live `corrected` verdict is excluded from the sweep entirely. The cost is that this file must be re-examined if it ever grows a read that reaches a reader",
	"internal/modules/contacts/signaturerepair.go:SignatureFieldSourcesTx":            "the signature repair serves the value to NOBODY: it pages the rows the pass wrote, with the mail each was read from, so the data task can ask whether the evidence lies in the sender's own text. What leaves the batch is which field ids RetractSignatureFieldsByIDTx takes back, and that core excludes a corrected field itself. Overlaying a verdict would judge what a human SAID against a mail they never wrote it in",
	"internal/modules/contacts/signaturerepair.go:CountSignatureFieldSources":         "the estimate of the same repair counts the rows SignatureFieldSourcesTx pages and returns only the count",
	"internal/modules/privacy/erasure_companyevidence.go:purgeSubjectCompanyEvidence": "the erasure serves the value to NOBODY: it reads the subject's stored addresses and numbers to find the company facts that repeat them, and deletes those. A verdict overlay would match on what a human SAID rather than on what the record carries, and a fact repeating the stored value would survive the erasure. The cost is that this file must be re-examined if it ever grows a read that reaches a reader",
	"internal/modules/privacy/sarsections.go:sarProvenanceSections":                   "the Article 15 export owes the subject what this installation HOLDS, and it holds two facts: the value the machine asserted and the verdict the human recorded against it. It exports the stored columns here and ai_feedback as its own section beside them, so the subject sees both. Overlaying the verdict instead would hand them one merged value and conceal that an override exists — the opposite of what an export is for. It also cannot share contact360's reader: privacy is a module and may not import compose (ADR-0054 §3). The cost is that the two statements must be corrected together when the column set changes, which is why they name each other at both sites",
})

// The overlay itself, matched in the FUNCTION that does the reading — not
// file-wide, which is how the sibling activity census matches and is wrong
// here. A file-wide match is satisfied by applyFieldVerdicts merely being
// DECLARED in the file, so deleting the call from readProfileFields leaves it
// green: a marker the defect cannot remove is not a marker.
//
// Per-function is right for this obligation because the overlay is a direct
// call from the reader (readProfileFields → applyFieldVerdicts → VerdictsForTx)
// rather than a WHERE fragment assembled elsewhere. A future reader that wraps
// the pair in a third function still passes: it reads through the wrapper, so
// the read and the call are in the same declaration again.
var verdictOverlayMarkers = []string{"applyFieldVerdicts", "VerdictsForTx", "VerdictsForManyTx"}

// ruledAtASeam names the readers whose values are ruled ONE LAYER UP, each
// pointing at the declaration that does the ruling.
//
// It exists because a module cannot import the feedback store — the DAG forbids
// a module importing a sibling — so a reader inside one can never call the
// overlay itself. Its values are ruled where the edge is allowed to exist, in
// `compose`, before anything counts them.
//
// Not a waiver: a waiver states a cost and goes on being true. Each entry here
// is a CLAIM, and the named declaration is parsed and must itself consult the
// ledger — delete the consultation from the seam and this gate goes red.
//
// gatekit:fixture each reader's ruling seam, "<file>:<declaration>", parsed and
// checked rather than trusted
var ruledAtASeam = map[string]string{
	"internal/modules/contacts/mergeprofilepreview.go:readMergeProfileValues":     "internal/compose/profileverdicts/merge.go:MergeReader",
	"internal/modules/contacts/companynamepromotion.go:loadSignatureCompanyNames": "internal/compose/companynamepromotion.go:rule",
	"internal/modules/contacts/enrichcorrections.go:heldProfileValues":            "internal/compose/profileverdicts/merge.go:MergeReader",
}

// The files named as seams above, so the scope below parses those and no others.
var seamFiles = func() map[string]bool {
	files := map[string]bool{}
	for _, seam := range ruledAtASeam {
		path, _, _ := strings.Cut(seam, ":")
		files[path] = true
	}
	return files
}()

var verdictSeamScope = gatekit.Scope{
	Roots:   []string{"internal"},
	Subject: func(path string, _ *ast.File) bool { return seamFiles[path] },
	Exempt:  gatekit.Waive(map[string]string{}),
}

// rulingSeams names every declaration in a seam file that consults the ledger.
func rulingSeams(t *testing.T) map[string]bool {
	t.Helper()
	found := map[string]bool{}
	for _, src := range verdictSeamScope.Files(t) {
		for _, decl := range src.File.Decls {
			fn, isFunc := decl.(*ast.FuncDecl)
			if !isFunc || !gatekit.CallsAny(decl, verdictOverlayMarkers) {
				continue
			}
			found[src.Path+":"+fn.Name.Name] = true
		}
	}
	return found
}

// unoverlaidValueReaders names each declaration in the file that serves values
// from the table and consults no verdict of its own.
func unoverlaidValueReaders(file *ast.File, constants map[string]string) []string {
	var offenders []string
	for _, decl := range file.Decls {
		reads := gatekit.SQLStatementsWithConstants(decl, constants)
		serves := false
		for _, read := range reads {
			if readsProfileFields(read) && selectsValues.MatchString(read) {
				serves = true
			}
		}
		if !serves || gatekit.CallsAny(decl, verdictOverlayMarkers) {
			continue
		}
		name := "a package-level SQL fragment"
		if fn, isFunc := decl.(*ast.FuncDecl); isFunc {
			name = fn.Name.Name
		}
		offenders = append(offenders, name)
	}
	return offenders
}

func TestEveryReaderServingProfileFieldValuesConsultsTheVerdictLedger(t *testing.T) {
	t.Parallel()
	defer profileFieldValueReaders.AssertAllMatched(t)
	seams := rulingSeams(t)
	matchedSeams := map[string]bool{}
	// A claim about a reader that no longer exists is a claim nobody is
	// checking: the same failure an unmatched waiver has, so it fails the same
	// way.
	defer func() {
		for reader := range ruledAtASeam {
			if !matchedSeams[reader] {
				t.Errorf("ruledAtASeam names %s, which this census no longer reports as an unoverlaid reader — delete the entry or find out why the reader stopped being seen", reader)
			}
		}
	}()
	constants := map[string]map[string]string{}
	profileFieldReaderScope := gatekit.Scope{
		Roots:  []string{"internal"},
		Exempt: gatekit.Waive(map[string]string{}),
		Subject: func(path string, file *ast.File) bool {
			if ast.IsGenerated(file) {
				return false
			}
			dir := filepath.Dir(path)
			if constants[dir] == nil {
				constants[dir] = gatekit.PackageStringConstants(t, dir)
			}
			for _, sql := range gatekit.SQLStatementsWithConstants(file, constants[dir]) {
				if readsProfileFields(sql) && selectsValues.MatchString(sql) {
					return true
				}
			}
			return false
		},
	}
	files := profileFieldReaderScope.Files(t)
	if len(files) == 0 {
		t.Fatal("no reader of contact_profile_field found — the matcher has stopped seeing this tree's SQL, and a gate that judges nothing reads exactly like a clean one")
	}
	for _, src := range files {
		dir := filepath.Dir(src.Path)
		if constants[dir] == nil {
			constants[dir] = gatekit.PackageStringConstants(t, dir)
		}
		for _, offender := range unoverlaidValueReaders(src.File, constants[dir]) {
			// Asked about the READER, not the file it sits in. Keyed by file,
			// the guard skipped the loop below entirely, so a value reader
			// added to a waived file afterwards was never looked at — the
			// waiver covered a category where its reason names an instance.
			reader := src.Path + ":" + strings.SplitN(offender, " ", 2)[0]
			if seam, claimed := ruledAtASeam[reader]; claimed {
				if seams[seam] {
					matchedSeams[reader] = true
					continue
				}
				t.Errorf("%s: %s says its values are ruled at %s, and that declaration consults no verdict ledger — the claim has stopped being true, and the reader is serving values a human may already have struck", src.Path, offender, seam)
				matchedSeams[reader] = true
				continue
			}
			if profileFieldValueReaders.Waived(t, reader) {
				continue
			}
			t.Errorf("%s: %s serves contact_profile_field values without consulting ai_feedback — it would show the machine's claim as fact to somebody who already overrode it. Route it through contact360's readProfileFields, or ratify it in profileFieldValueReaders with the reason and the cost", src.Path, offender)
		}
	}
}

// The census's own defect test.
//
// Every shape it must catch, and every lookalike it must not, parsed from
// source here rather than planted in the tree — the two shell gates on this
// branch point at a throwaway directory for the same reason, and a Go parser
// needs no directory at all.
//
// It exists because this census has been wrong twice, in the direction that
// does not announce itself. It first matched the overlay marker file-wide, so
// deleting the overlay call from readProfileFields left it GREEN because
// applyFieldVerdicts was still declared below. Then it anchored on the first
// column of a projection, so `SELECT ppf.contact_id, ppf.value` escaped it —
// and a star projection escaped it too, naming none of the value words at all.
// Each was found by a contact or a bot, not by the gate, which is the argument
// for this test.
func TestTheProfileFieldCensusSeesWhatItClaimsTo(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		source string
		want   []string
	}{
		"shared projection from another source file": {
			source: `func read() string { return "SELECT id, " + columns + " FROM contact_profile_field" }`,
			want:   []string{"read"},
		},
		"a value column first in the projection": {
			source: `func read() string { return "SELECT value, field FROM contact_profile_field" }`,
			want:   []string{"read"},
		},
		// The shape that escaped the first widening.
		"a value column later in the projection": {
			source: `func read() string { return "SELECT ppf.contact_id, ppf.value FROM contact_profile_field ppf" }`,
			want:   []string{"read"},
		},
		// And the shape that named none of the words.
		"a qualified star": {
			source: `func read() string { return "SELECT ppf.* FROM contact_profile_field ppf" }`,
			want:   []string{"read"},
		},
		"a bare star": {
			source: `func read() string { return "SELECT * FROM contact_profile_field" }`,
			want:   []string{"read"},
		},
		// An existence probe serves nobody: `field` says WHICH assertion a row
		// is about and appears in the WHERE of every one of them, which is why
		// it is not a value word.
		"an existence probe is not a serve": {
			source: `func probe() string { return "SELECT 1 FROM contact_profile_field f WHERE f.field = 'company_name'" }`,
			want:   nil,
		},
		"a delete is not a serve": {
			source: `func retire() string { return "DELETE FROM contact_profile_field WHERE contact_id = $1" }`,
			want:   nil,
		},
		// The overlay must be reached by the DECLARATION that reads, not merely
		// declared somewhere in the file. This is the file-wide hole, pinned.
		"a reader that consults the ledger passes": {
			source: `func read() string {
				applyFieldVerdicts()
				return "SELECT value FROM contact_profile_field"
			}`,
			want: nil,
		},
		"an overlay declared elsewhere does not answer for the reader": {
			source: `func read() string { return "SELECT value FROM contact_profile_field" }
func applyFieldVerdicts() {}`,
			want: []string{"read"},
		},
		"another table's value column is not this table's": {
			source: `func read() string { return "SELECT value FROM ai_feedback" }`,
			want:   nil,
		},
	} {
		t.Run(name, func(t *testing.T) {
			got := unoverlaidValueReaders(parseProbe(t, tc.source), map[string]string{"columns": "value, source_ref"})
			if len(got) != len(tc.want) {
				t.Fatalf("offenders = %v, want %v", got, tc.want)
			}
			for i := range got {
				if got[i] != tc.want[i] {
					t.Errorf("offender %d = %q, want %q", i, got[i], tc.want[i])
				}
			}
		})
	}

	// EVERY value word gets a must-catch case, and the list is written out HERE
	// rather than taken from valueColumns. A test and the thing it tests cannot
	// share a source: cases derived from the pattern's own list vanish when a
	// word does, so they say nothing about that word.
	//
	// The equality check below is what makes this hold in both directions: a
	// word removed from the pattern fails it, and a word ADDED to the pattern
	// fails it until somebody writes the case that proves the pattern sees it.
	expectedValueColumns := []string{"value", "evidence_snippet", "source_ref", "evidence_ref", "confidence"}
	if strings.Join(valueColumns, ",") != strings.Join(expectedValueColumns, ",") {
		t.Fatalf("valueColumns = %v, and this test names %v — every value word owes a must-catch case below, so add or remove one here to match",
			valueColumns, expectedValueColumns)
	}
	for _, column := range expectedValueColumns {
		t.Run("serving "+column+" is a serve", func(t *testing.T) {
			source := `func read() string { return "SELECT ` + column + ` FROM contact_profile_field" }`
			if got := unoverlaidValueReaders(parseProbe(t, source), nil); len(got) != 1 {
				t.Errorf("a read of %s was not seen as serving a value: offenders = %v", column, got)
			}
		})
	}
}

// parseProbe compiles one probe declaration into the AST the census reads, so a
// case states the SQL it means and nothing else.
func parseProbe(t *testing.T, source string) *ast.File {
	t.Helper()
	file, err := parser.ParseFile(gatekit.SourceFileSet(), "probe.go", "package probe\n\n"+source, 0)
	if err != nil {
		t.Fatalf("parsing the probe: %v", err)
	}
	return file
}
