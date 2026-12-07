// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package deals

// Winning a deal means pointing at what was agreed, or saying why you cannot
// (ADR-0109 §6, A160).
//
// A won deal used to be a stage transition and nothing else: no signature, no
// paper, no commercial record. The number in the forecast was whatever somebody
// typed, and there was no way to ask which won deals had an agreement behind
// them.
//
// WHAT THIS REFUSES IS SILENCE, not a missing contract. Deals genuinely close
// on a purchase order, a phone call, or an import, and the product does not
// pretend otherwise — it asks which of those it was. Recording that makes the
// gap countable, and a rule with no exit would be answered by invented
// contracts, leaving data that reads as complete and is worthless.
//
// The check reads the contract table directly rather than through a port. A
// read is not a write, so it crosses no ownership boundary, and a port would
// need its own transaction — which is exactly what would let the evidence
// disappear between the check and the commit.

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/values"
)

// WonWithoutContractReasons is the closed vocabulary a human picks from when a
// won deal has no agreement behind it. Closed on purpose: a free-text answer
// cannot be counted, and counting them is the entire justification for
// allowing the exit at all.
var WonWithoutContractReasons = []string{
	"imported", "purchase_order", "verbal", "renewal_by_email", "other",
}

// reasonRequiringDetail is the one member that explains nothing on its own.
const reasonRequiringDetail = "other"

// WinEvidenceGap names the first thing a deal's signed agreement still lacks.
// The values are the `missing` codes the refusal and the evidence read carry;
// a client words each in the reader's language.
type WinEvidenceGap string

// The gaps, in the order the check reads them: the first that fails is named.
const (
	GapNoContract       WinEvidenceGap = "no_contract"
	GapContractDraft    WinEvidenceGap = "contract_draft"
	GapContractUnsigned WinEvidenceGap = "contract_unsigned"
	GapNoPaper          WinEvidenceGap = "no_paper"
	GapPaperNotContract WinEvidenceGap = "paper_not_contract"
)

const (
	winEvidenceGapParam   = "missing"
	winEvidenceRequiredID = "win_evidence_required"
)

// WinEvidenceMissingError reports a win with neither a signed agreement nor a
// stated reason. It names both ways forward, because a refusal that says only
// "no" leaves the caller guessing which of them the product wanted. It also
// carries the first thing the agreement lacks.
type WinEvidenceMissingError struct{ Missing WinEvidenceGap }

func (e *WinEvidenceMissingError) Error() string {
	return gapSentences[e.Missing] + "a won deal needs a signed contract with its paper attached, " +
		"or a reason why there is none (" + strings.Join(WonWithoutContractReasons, ", ") + ")"
}

// gapSentences says what is missing in the refusal's own message. An agent
// reads a refusal's field, code and message, not its params. Each sentence ends
// in a space and leads the message, where a length bound will not cut it.
var gapSentences = map[WinEvidenceGap]string{
	GapNoContract:       "The deal has no contract. ",
	GapContractDraft:    "The deal's contract is still a draft. ",
	GapContractUnsigned: "The deal's contract has no signing date. ",
	GapNoPaper:          "The deal's contract has no file attached. ",
	GapPaperNotContract: "The file on the deal's contract is not filed as contract or legal paper, or is replaced. ",
}

// FieldFault answers 422 naming the field the caller can act on. Without it the
// refusal reaches a client as an opaque 500 — a rule the product enforces and
// cannot explain, which teaches a caller to retry rather than to answer.
func (e *WinEvidenceMissingError) FieldFault() (field, code, message string) {
	return wonWithoutContractReasonField, winEvidenceRequiredID, e.Error()
}

// FieldParams carries the gap beside the code.
func (e *WinEvidenceMissingError) FieldParams() map[string]string {
	if e.Missing == "" {
		return nil
	}
	return map[string]string{winEvidenceGapParam: string(e.Missing)}
}

// InvalidWonReasonError reports a reason outside the closed vocabulary.
type InvalidWonReasonError struct{ Reason string }

func (e *InvalidWonReasonError) Error() string {
	return "won_without_contract_reason must be one of " + strings.Join(WonWithoutContractReasons, ", ")
}

func (e *InvalidWonReasonError) FieldFault() (field, code, message string) {
	return wonWithoutContractReasonField, "invalid_enum", e.Error()
}

// WonReasonDetailRequiredError reports "other" with nothing after it.
type WonReasonDetailRequiredError struct{}

func (e *WonReasonDetailRequiredError) Error() string {
	return "won_without_contract_reason \"other\" needs a detail saying what it was"
}

func (e *WonReasonDetailRequiredError) FieldFault() (field, code, message string) {
	return "won_without_contract_detail", "required", e.Error()
}

// WonReasonDetailTooLongError reports a detail past what the contract admits.
type WonReasonDetailTooLongError struct{ Length int }

func (e *WonReasonDetailTooLongError) Error() string {
	return fmt.Sprintf(
		"won_without_contract_detail is %d characters and may be at most %d — say what it was in a sentence",
		e.Length, maxWonReasonDetail)
}

// FieldFault names the field the caller must shorten.
func (e *WonReasonDetailTooLongError) FieldFault() (field, code, message string) {
	return "won_without_contract_detail", "too_long", e.Error()
}

// FieldMax is the detail's limit.
func (e *WonReasonDetailTooLongError) FieldMax() int { return maxWonReasonDetail }

// maxWonReasonDetail is the contract's `maxLength` on this field, applied here
// because nothing else does.
//
// The generated server does not enforce a string length, so the bound was a
// promise the schema made and the product did not keep: the column is plain
// `text`, and its only CHECK is the "other needs a detail" rule. A field with a
// documented bound nobody applies is worse than an undocumented one — a client
// trusts it, stops truncating, and the value lands anyway.
//
// COUNTED IN RUNES, because the contract's maxLength is: a caller who wrote 200
// characters of German must not be refused for the bytes their umlauts cost.
const maxWonReasonDetail = 500

// saysSomething reports whether a detail carries any visible character. A
// zero-width space is not white space to Go or to Postgres, so the column's
// CHECK alone would accept a detail that explains nothing.
func saysSomething(detail *string) bool {
	return detail != nil && values.HasVisibleText(*detail)
}

// ensureWinEvidence admits a transition to a won stage, or refuses it.
//
// The order matters. A stated reason is checked FIRST and, when present and
// valid, is accepted without looking for a contract: a contact who has told the
// product there is no paper should not then be told there is none. Only a win
// that claims nothing goes looking for evidence.
func ensureWinEvidence(ctx context.Context, tx pgx.Tx, dealID ids.DealID, in AdvanceDealInput) error {
	// Before the branch, because the bound belongs to the COLUMN and not to
	// the reason arm. A win writes the detail whichever branch it takes
	// (deal_advance.go sets both fields on every won landing), so a length
	// asked only inside the reason arm would leave a signed-contract win free
	// to store whatever it sent — the schema advertising a bound the product
	// applies to some callers is the state this whole check exists to end.
	if err := ensureDetailWithinBound(in.WonWithoutContractDetail); err != nil {
		return err
	}
	if in.WonWithoutContractReason != nil {
		return validateWonReason(*in.WonWithoutContractReason, in.WonWithoutContractDetail)
	}
	signed, gap, err := signedAgreementGap(ctx, tx, dealID, evidenceQuery)
	if err != nil {
		return err
	}
	if !signed {
		return &WinEvidenceMissingError{Missing: gap}
	}
	return nil
}

// ValidateWonReason is the paperless-win rule, exported so a proposal can be
// checked BEFORE its approval commits rather than only when the advance runs.
//
// The same function the advance calls, not a copy: a card whose precheck and
// whose effect disagreed would be one a rep could approve and then watch fail.
func ValidateWonReason(reason string, detail *string) error {
	return validateWonReason(reason, detail)
}

func validateWonReason(reason string, detail *string) error {
	if !slices.Contains(WonWithoutContractReasons, reason) {
		return &InvalidWonReasonError{Reason: reason}
	}
	if reason == reasonRequiringDetail && !saysSomething(detail) {
		return &WonReasonDetailRequiredError{}
	}
	// Checked for EVERY reason, not only the one that requires a detail: a
	// caller may send one alongside any reason, and the column takes whatever
	// arrives.
	return ensureDetailWithinBound(detail)
}

// ensureDetailWithinBound is the length rule, in the one place both callers
// reach it: the advance, which asks before it branches on the reason, and the
// exported precheck, which asks for a proposal that has not run yet. A second
// copy would be a bound one path applies and the other does not, which is the
// defect this replaced rather than a new spelling of it.
func ensureDetailWithinBound(detail *string) error {
	if detail == nil {
		return nil
	}
	if n := utf8.RuneCountInString(*detail); n > maxWonReasonDetail {
		return &WonReasonDetailTooLongError{Length: n}
	}
	return nil
}

// The conditions of the gate's question. The question and the diagnosis of a
// refusal (winEvidenceQuery) both embed these constants, so a refusal names
// a condition the gate applies.
const (
	contractLeftDraftSQL = `c.status <> 'draft'`
	contractSignedSQL    = `c.signed_on IS NOT NULL`
	paperLiveSQL         = `a.archived_at IS NULL`
	paperCountsSQL       = `a.category IN ('contract', 'legal') AND a.doc_state IN ('current', 'final')`
)

// dealContractsFrom is the live contracts of one deal that agree with its
// company, the set every condition is asked of.
var dealContractsFrom = `
			FROM contract c
            JOIN deal d ON d.id = c.deal_id AND ` + auth.ContractDealMatchesSQL("c", "d") + `
			WHERE c.deal_id = $1
			  AND c.archived_at IS NULL`

// signedAgreementFrom is the gate's one question, named so a test can read it.
// The advance asks it under a lock (evidenceQuery) and the client's read asks
// it without one (readEvidenceQuery). Both embed this text.
var signedAgreementFrom = `
			FROM contract c
			JOIN attachment a ON a.contract_id = c.id
            JOIN deal d ON d.id = c.deal_id AND ` + auth.ContractDealMatchesSQL("c", "d") + `
			WHERE c.deal_id = $1
			  AND c.archived_at IS NULL
			  AND ` + contractLeftDraftSQL + `
			  AND ` + contractSignedSQL + `
			  AND ` + paperLiveSQL + `
			  AND ` + paperCountsSQL

// winEvidenceQuery is the gate's question and the diagnosis of a "no" in a
// single statement, so both read one snapshot. Each count covers the deal's
// live contracts that cleared every condition up to its own, in the gate's
// order. The first count at zero is the gap. `qualified` uses the constants
// the question embeds.
func winEvidenceQuery(lock string) string {
	return `
		SELECT found.ok, g.contracts, g.left_draft, g.signed, g.with_paper, g.qualified
		  FROM (SELECT EXISTS (
			SELECT 1` + signedAgreementFrom + lock + `
		  )) AS found(ok),
		  LATERAL (
		    SELECT count(*) AS contracts,
		       count(*) FILTER (WHERE ` + contractLeftDraftSQL + `) AS left_draft,
		       count(*) FILTER (WHERE ` + contractLeftDraftSQL + ` AND ` + contractSignedSQL + `) AS signed,
		       count(*) FILTER (WHERE ` + contractLeftDraftSQL + ` AND ` + contractSignedSQL + ` AND EXISTS (
		           SELECT 1 FROM attachment a WHERE a.contract_id = c.id AND ` + paperLiveSQL + `)) AS with_paper,
		       count(*) FILTER (WHERE ` + contractLeftDraftSQL + ` AND ` + contractSignedSQL + ` AND EXISTS (
		           SELECT 1 FROM attachment a WHERE a.contract_id = c.id AND ` + paperLiveSQL + ` AND ` + paperCountsSQL + `)) AS qualified
		    ` + dealContractsFrom + `
		  ) AS g`
}

// evidenceQuery is the advance's question: it locks what it finds, because the
// check and the write share a transaction.
var evidenceQuery = winEvidenceQuery(`
			FOR SHARE OF c, a`)

// readEvidenceQuery is the same question for a reader that writes nothing.
// It takes no lock, because showing a form must not hold up an archive.
var readEvidenceQuery = winEvidenceQuery("")

// signedAgreementGap asks whether this deal has an agreement a human called
// signed, with paper a human called current.
//
// THREE DELIBERATE CHOICES, each of which the obvious query gets wrong.
//
// The contract must have LEFT DRAFT. A draft is the state an agreement is born
// in and has asserted nothing yet, so a draft with a file stapled to it is the
// unsigned template this rule exists to refuse. `superseded` still counts —
// a renewed agreement was real when the deal closed — and so does `expired` or
// `cancelled`, because a deal won in March is not un-won when the agreement
// later ends.
//
// `signed_on` is required, not merely a contract in `contract` category: the
// category says what KIND of document a file is, and only the date says a human
// asserted it was signed.
//
// WHAT THIS CANNOT DO, stated plainly rather than implied: every field it reads
// is written by the same principal who wins the deal, minutes earlier, in the
// same session. It is a record-keeping gate, not a proof of signature — it
// makes the honest case easy and the dishonest case deliberate, and the audit
// trail is what distinguishes them afterwards. Treating a passing gate as proof
// that somebody countersigned is the one reading of it that is wrong.
//
// The attachment must be live and in `current` or `final` state. Archive leaves
// the row in place, so an archived cancellation letter would pass an existence
// check, and a `draft` document is by its own definition not the agreement.
//
// FOR SHARE locks what it finds. The check and the write share a transaction on
// READ COMMITTED, so without the lock a concurrent archive could remove the
// evidence between the two and the deal would commit as won against nothing.
//
// When the answer is no it also says which condition fails first, so a refusal
// names the one thing still missing. The same statement answers both.
func signedAgreementGap(ctx context.Context, tx pgx.Tx, dealID ids.DealID, question string) (bool, WinEvidenceGap, error) {
	var found bool
	var contracts, leftDraft, signed, withPaper, qualified int
	if err := tx.QueryRow(ctx, question, dealID).Scan(&found, &contracts, &leftDraft, &signed, &withPaper, &qualified); err != nil {
		return false, "", fmt.Errorf("check the deal's signed agreement: %w", err)
	}
	if found {
		return true, "", nil
	}
	switch {
	case contracts == 0:
		return false, GapNoContract, nil
	case leftDraft == 0:
		return false, GapContractDraft, nil
	case signed == 0:
		return false, GapContractUnsigned, nil
	case withPaper == 0:
		return false, GapNoPaper, nil
	case qualified == 0:
		return false, GapPaperNotContract, nil
	}
	// A contract qualifies yet the locked question found none: a row changed
	// while it waited for its lock. Naming a gap would be false, so the
	// refusal names none and a retry asks again.
	return false, "", nil
}

// DealWinEvidence answers whether the deal has the signed agreement a win rests
// on, and when it has not, the first thing it lacks. A client reads it to ask
// how a win happened before a refusal.
//
// Not a gate. The advance asks again under a lock when it runs, so an agreement
// archived after this answered still ends in a refusal.
//
// Deal read is enough. The answer names no contract, and a deal writer learns
// the same from the advance's refusal.
func (s *Store) DealWinEvidence(ctx context.Context, dealID ids.DealID) (bool, WinEvidenceGap, error) {
	if err := auth.Require(ctx, "deal", principal.ActionRead); err != nil {
		return false, "", err
	}
	var signed bool
	var gap WinEvidenceGap
	err := s.Tx(ctx, func(tx pgx.Tx) error {
		if err := auth.EnsureVisibleLive(ctx, tx, dealTable, dealID.UUID); err != nil {
			return err
		}
		var err error
		signed, gap, err = signedAgreementGap(ctx, tx, dealID, readEvidenceQuery)
		return err
	})
	return signed, gap, err
}
