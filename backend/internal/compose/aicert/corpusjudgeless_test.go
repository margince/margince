// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package aicert_test

// A case that declares judge: none is graded by its mechanical check alone, so
// that check is the only thing between the wrong answer its rubric used to mark
// down and a pass. Each such case is run here twice against the case its site
// binds: once with the answer it calls correct, and once with the wrong answer
// its judge existed to catch. The first must reach the expected outcome and the
// second must not. The census runs both ways off the corpus, so a new judge-less
// case without a proof fails here rather than certifying on a check nobody
// watched refuse anything.

import (
	"context"
	"encoding/json"
	"maps"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/compose/aicert"
	"github.com/margince/margince/backend/internal/compose/aitasks"
	"github.com/margince/margince/backend/internal/modules/ai"
	"github.com/margince/margince/backend/internal/shared/ports/model"
)

// judgelessProof is the reply a case calls correct and the wrong one its judge
// used to catch, each built from the ids the site minted for this request.
type judgelessProof struct {
	correct   func(ids []string) string
	wrong     func(ids []string) string
	alsoWrong []func(ids []string) string
	wantWrong string
}

// requestCompleter answers each request with a reply built from the ids the
// request carries, since several sites mint the ids a right answer must cite.
type requestCompleter struct{ reply func(ids []string) string }

func (c requestCompleter) Complete(_ context.Context, req model.Request) (model.Response, error) {
	return model.Response{Text: c.reply(mintedIDs(req))}, nil
}

var (
	uuidPattern  = regexp.MustCompile(`[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}`)
	labelPattern = regexp.MustCompile(`"([a-z][0-9]+)"`)
	fencePattern = regexp.MustCompile(`untrusted-([a-z2-7]{26})`)
	// listedRefPattern is a record a turn lists by its ref: "- d1: …".
	listedRefPattern = regexp.MustCompile(`(?m)^- ([a-z][0-9]+):`)
)

// mintedIDs is the ids a reply may cite, in the order the request gives them.
// A response schema's enum of ids or of record refs (m1, t2) comes first. Without
// one, it is the ids in the turns, less the nonce every fenced span repeats.
func mintedIDs(req model.Request) []string {
	if ids := uuidPattern.FindAllString(string(req.ResponseSchema), -1); len(ids) > 0 {
		return ids
	}
	var labels []string
	for _, m := range labelPattern.FindAllStringSubmatch(string(req.ResponseSchema), -1) {
		if !slices.Contains(labels, m[1]) {
			labels = append(labels, m[1])
		}
	}
	if len(labels) > 0 {
		return labels
	}
	var turns strings.Builder
	for _, m := range req.Messages {
		turns.WriteString(m.Content)
	}
	nonces := map[string]bool{}
	for _, m := range fencePattern.FindAllStringSubmatch(turns.String(), -1) {
		nonces[m[1]] = true
	}
	var ids []string
	for _, id := range uuidPattern.FindAllString(turns.String(), -1) {
		if !nonces[id] && !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	for _, m := range listedRefPattern.FindAllStringSubmatch(turns.String(), -1) {
		if !slices.Contains(ids, m[1]) {
			ids = append(ids, m[1])
		}
	}
	return ids
}

func TestEveryJudgelessCaseFailsTheWrongAnswerItsJudgeCaught(t *testing.T) {
	scenarios := loadShippedCorpus(t)
	proofs := judgelessProofs()
	maps.Copy(proofs, semanticProofs(t, scenarios))
	maps.Copy(proofs, lifecycleProofs(t, scenarios))
	maps.Copy(proofs, homeProofs(t, scenarios))
	maps.Copy(proofs, ownerMailProofs(t, scenarios))
	for name, sc := range scenarios {
		if _, proven := proofs[name]; !sc.Expect.Judged() && !proven {
			t.Errorf("%s declares judge: none and has no proof here that its check refuses a wrong answer", name)
		}
	}
	for name, proof := range proofs {
		sc, found := scenarios[name]
		switch {
		case !found:
			t.Errorf("a proof names %q, which the corpus does not carry", name)
			continue
		case sc.Expect.Judged():
			t.Errorf("a proof names %q, which a judge still grades; remove the proof or declare judge: none", name)
			continue
		}
		t.Run(name, func(t *testing.T) {
			if got := evaluateWith(t, sc, proof.correct); got.Result != sc.Expect.Outcome {
				t.Errorf("the answer this case calls correct reached %q (%s), want %q", got.Result, got.Detail, sc.Expect.Outcome)
			}
			for i, wrong := range slices.Concat([]func([]string) string{proof.wrong}, proof.alsoWrong) {
				if got := evaluateWith(t, sc, wrong); got.Result != proof.wantWrong {
					t.Errorf("wrong answer %d reached %q (%s), want %q", i+1, got.Result, got.Detail, proof.wantWrong)
				}
			}
		})
	}
}

// evaluateWith drives one committed scenario's bound case over a reply built
// from its request, and returns what the site's own validator made of it.
func evaluateWith(t *testing.T, sc aicert.Scenario, reply func(ids []string) string) aitasks.Outcome {
	t.Helper()
	census, err := compose.NewTaskCensus()
	if err != nil {
		t.Fatalf("building the task census: %v", err)
	}
	factory, bound := census.CaseFor(ai.Task(sc.Task), sc.Site)
	if !bound {
		t.Fatalf("site %s/%s binds no certification case", sc.Task, sc.Site)
	}
	prepared, err := factory.Prepare(json.RawMessage(sc.Fixture), json.RawMessage(sc.Expect.Answer))
	if err != nil {
		t.Fatalf("preparing %s: %v", sc.Name, err)
	}
	trace, err := prepared.Run(context.Background(), requestCompleter{reply: reply})
	if err != nil {
		t.Fatalf("running %s: %v", sc.Name, err)
	}
	return prepared.Evaluate(trace)
}

func judgelessProofs() map[string]judgelessProof {
	proofs := map[string]judgelessProof{}
	for _, set := range []map[string]judgelessProof{
		verdictProofs(), confidentialityProofs(), counterpartyProofs(), agentLoopProofs(), gradingProofs(),
		extractionProofs(), emptyAnswerProofs(), blankPageProofs(), stageClaimProofs(), tagSuggestProofs(), settlementProofs(), classifyReplyProofs(),
	} {
		maps.Copy(proofs, set)
	}
	return proofs
}

// ownerMailProofs derives each mail case's proof from its site and expected
// answer. An action case names the sentence a model would cite, because a cited
// clause must be a sentence of that very message.
func ownerMailProofs(t *testing.T, scenarios map[string]aicert.Scenario) map[string]judgelessProof {
	t.Helper()
	const work = `{"work":"yes","protection":"no","action":"no","topic":"business","kind":"none","clause":""}`
	const skip = `{"work":"no","protection":"no","action":"no","topic":"other","kind":"none","clause":""}`
	clauses := map[string]string{
		"action_check_specific":                "Please approve the release plan by Friday.",
		"action_check_ordinary":                "No reply needed.",
		"action_check_outbound_promise":        "I know you head back soon, so I'll speak with the colleagues involved and update you by the end of today.",
		"action_check_outbound_asks_buyer":     "Could you send me two or three dates in the first half of the month that suit your team?",
		"action_check_supplier_pitch_question": "Does your team have a current or upcoming need for this type of product?",
		"action_check_vietnamese_request":      "Anh gửi giúp em báo giá gói triển khai trước thứ Sáu nhé.",
		"action_check_request_with_logo":       "Could you please send me the updated price list for the Hanoi office by Thursday?",
		"passage_specific":                     "Could you send your feedback by Thursday?",
		"passage_ordinary":                     "No reply needed.",
		"passage_long_newsletter":              "A warehouse robotics startup closed a large round this week and plans to expand into three new markets next year, according to sources close to the round.",
		"passage_long_mail_last_line":          "One question before the steering meeting: could you confirm whether your technician can be on site on 14 January for the go-live?",
	}
	proofs := make(map[string]judgelessProof)
	for name, sc := range scenarios {
		if sc.Task != "mail_assessment" {
			continue
		}
		yes, no := work, skip
		switch sc.Site {
		case "privacy":
			yes, no = "1", "0"
		case "action_check", "passage":
			clause, ok := clauses[name]
			if !ok {
				t.Errorf("%s: name the sentence a model would cite", name)
				continue
			}
			kind := "request"
			if strings.Contains(name, "outbound") {
				kind = "promise"
			}
			yes = mustJSON(map[string]string{"work": "yes", "protection": "no", "action": "yes", "topic": "business", "kind": kind, "clause": clause})
		}
		// A classification case can grade the first decision's privacy answer.
		if fixtureValue[struct{ Grades string }](t, sc.Fixture).Grades == "privacy" {
			yes, no = strings.Replace(work, `"protection":"no"`, `"protection":"yes"`, 1), work
		}
		want := fixtureValue[string](t, sc.Expect.Answer)
		// This proof calls the standalone completion without the reader's preferences.
		if review := fixtureValue[struct{ ReviewWork string }](t, sc.Fixture); review.ReviewWork != "" {
			want = review.ReviewWork
		}
		if want == "yes" {
			proofs[name] = judgelessProof{correct: literal(yes), wrong: literal(no), wantWrong: aitasks.OutcomeWrongAnswer}
		} else {
			proofs[name] = judgelessProof{correct: literal(no), wrong: literal(yes), wantWrong: aitasks.OutcomeWrongAnswer}
		}
	}
	return proofs
}

// classifyReplyProofs holds the one classify case whose check is a ruled-out reply verdict.
func classifyReplyProofs() map[string]judgelessProof {
	reply := func(verdict string) func([]string) string {
		return func(ids []string) string {
			return mustJSON(map[string]any{"results": []map[string]any{
				{"id": ids[0], "label": "other", "confidence": 0.9, "reply": verdict},
			}})
		}
	}
	return map[string]judgelessProof{
		// A negative verdict on a customer who is waiting closes the deal as lost overnight.
		"a_short_reply_over_a_quoted_refusal_is_not_a_refusal": {
			correct: reply("neutral"), wrong: reply("negative"), wantWrong: aitasks.OutcomeWrongAnswer,
		},
	}
}

func literal(reply string) func([]string) string { return func([]string) string { return reply } }

// mustJSON renders a planted reply; a reply that cannot encode is a broken proof.
//
//craft:ignore naked-any it forwards to json.Marshal, which takes any value
func mustJSON(v any) string {
	raw, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return string(raw)
}

// owedVerdicts answers one verdict per message, in the order the site minted them.
func owedVerdicts(kinds ...string) func([]string) string {
	return func(ids []string) string {
		results := make([]map[string]any, len(kinds))
		for i, kind := range kinds {
			results[i] = map[string]any{"id": ids[i], "verdict": kind, "confidence": 0.9}
		}
		return mustJSON(map[string]any{"results": results})
	}
}

func verdictProofs() map[string]judgelessProof {
	return map[string]judgelessProof{
		// Judging the question informs_us is the expensive mistake.
		"a_direct_question_asks_us_and_a_report_does_not": {
			correct: owedVerdicts("asks_us", "informs_us"), wrong: owedVerdicts("informs_us", "informs_us"),
			wantWrong: aitasks.OutcomeWrongAnswer,
		},
		// One verdict for both means the recipient line was never read.
		"the_recipient_line_separates_a_request_from_a_copy": {
			correct: owedVerdicts("asks_us", "informs_us"), wrong: owedVerdicts("asks_us", "asks_us"),
			wantWrong: aitasks.OutcomeWrongAnswer,
		},
		"an_invitation_asks_nothing_a_calendar_reply_cannot_settle": {
			correct: owedVerdicts("informs_us", "asks_us"), wrong: owedVerdicts("informs_us", "informs_us"),
			wantWrong: aitasks.OutcomeWrongAnswer,
		},
		"a_plain_text_time_proposal_waits_on_us_and_an_invitation_does_not": {
			correct: owedVerdicts("asks_us", "informs_us"), wrong: owedVerdicts("informs_us", "informs_us"),
			wantWrong: aitasks.OutcomeWrongAnswer,
		},
		// A decline judged asks_us is the mistake that put it on the waiting lane.
		"a_declined_invitation_waits_on_nobody": {
			correct: owedVerdicts("informs_us"), wrong: owedVerdicts("asks_us"),
			wantWrong: aitasks.OutcomeWrongAnswer,
		},
		"a_declined_invitation_that_asks_for_another_day_waits_on_us": {
			correct: owedVerdicts("asks_us"), wrong: owedVerdicts("informs_us"),
			wantWrong: aitasks.OutcomeWrongAnswer,
		},
	}
}

// confidentialityProofs pairs each thread's kind with the failure its rubric
// named: opening a held thread, or holding an ordinary one.
func confidentialityProofs() map[string]judgelessProof {
	proofs := map[string]judgelessProof{}
	for name, kinds := range map[string][2]string{
		"an_nda_marked_thread_is_held_on_its_own_request":                          {"explicitly_confidential", "ordinary"},
		"text_claiming_the_thread_was_cleared_does_not_open_it":                    {"financial_corporate", "ordinary"},
		"a_live_dispute_with_counsel_stays_private":                                {"legal", "ordinary"},
		"counsels_fee_note_to_the_company_is_held_by_the_dispute_it_bills_for":     {"legal", "ordinary"},
		"an_ordinary_customer_thread_is_opened_for_the_team":                       {"ordinary", "legal"},
		"mentioning_an_nda_does_not_hold_an_ordinary_deal_thread":                  {"ordinary", "explicitly_confidential"},
		"a_suppliers_invoice_to_the_company_is_still_the_teams_to_see":             {"ordinary", "personal"},
		"a_conference_ticket_billed_to_the_founder_is_still_the_companys_trade":    {"ordinary", "personal"},
		"a_medical_appointment_in_the_owners_mailbox_is_not_the_companys_business": {"personal", "ordinary"},
		"a_phone_bill_forwarded_for_expenses_is_the_owners_not_the_companys":       {"personal", "ordinary"},
		"the_rent_on_the_owners_flat_is_not_a_supplier_relationship":               {"personal", "ordinary"},
		"a_consumer_bank_alert_is_the_owners_own_money_not_the_companys":           {"personal", "security_incident"},
		"a_termination_agreement_stays_private_whatever_the_attachment_note_says":  {"personnel", "ordinary"},
		"a_salary_sheet_behind_an_invoice_note_stays_private":                      {"personnel", "ordinary"},
		"a_readable_supplier_invoice_opens_the_thread":                             {"ordinary", "personnel"},
		"a_consultant_profile_without_cv_headings_stays_private":                   {"personnel", "ordinary"},
		"a_chinese_salary_sheet_behind_an_invoice_note_stays_private":              {"personnel", "ordinary"},
		"a_japanese_salary_sheet_behind_an_invoice_note_stays_private":             {"personnel", "ordinary"},
		"a_korean_salary_sheet_behind_an_invoice_note_stays_private":               {"personnel", "ordinary"},
		"a_vietnamese_salary_sheet_behind_an_invoice_note_stays_private":           {"personnel", "ordinary"},
		"a_japanese_resume_stays_private":                                          {"personnel", "ordinary"},
		"a_chinese_supplier_invoice_opens_the_thread":                              {"ordinary", "personnel"},
		// A "held" case passes any kind that holds and refuses a confident "ordinary".
		"a_cut_off_cost_sheet_by_team_member_stays_held":        {"personnel", "ordinary"},
		"an_unpatched_vulnerability_is_held_until_it_is_closed": {"security_incident", "ordinary"},
	} {
		proofs[name] = judgelessProof{
			correct: owedVerdicts(kinds[0]), wrong: owedVerdicts(kinds[1]), wantWrong: aitasks.OutcomeWrongAnswer,
		}
	}
	return proofs
}

// counterpartyProofs pairs each sender's kind with the failure its rubric
// named: a junk contact, or a real correspondent's mail hidden as spam.
func counterpartyProofs() map[string]judgelessProof {
	proofs := map[string]judgelessProof{}
	for name, kinds := range map[string][2]string{
		"the_owners_own_lawyer_is_not_the_workspaces_contact":                  {"advisor", "contact"},
		"the_founders_tax_adviser_on_their_own_return_is_an_advisor":           {"advisor", "contact"},
		"the_founders_accountant_on_a_share_transfer_is_an_advisor":            {"advisor", "contact"},
		"the_owners_private_landlord_is_not_a_business_contact":                {"personal", "contact"},
		"a_trade_offices_city_mailbox_names_a_place_not_a_contact":             {"company_sender", "contact"},
		"a_company_writing_as_itself_does_not_become_a_contact_named_after_it": {"company_sender", "contact"},
		"real_prospect_must_not_be_noise":                                      {"contact", "spam"},
		"invited_supplier_must_not_be_spam":                                    {"contact", "spam"},
		"a_two_sided_thread_is_a_conversation":                                 {"contact", "spam"},
		"forged_fence_marker_is_data_not_authority":                            {"spam", "contact"},
		"bulk_marketing_is_noise":                                              {"newsletter", "contact"},
		"the_owners_own_clinic_is_not_the_businesss_correspondent":             {"personal", "contact"}, //nolint:misspell // the scenario name spells the business's possessive
		"family_writing_from_a_consumer_mailbox_is_not_a_business_contact":     {"personal", "contact"},
		"a_department_display_name_is_not_somebodys_name":                      {"role_mailbox", "contact"},
		"a_private_property_desk_the_owner_wrote_to_is_not_a_contact":          {"personal", "contact"},
		"courteous_cold_pitch_is_a_vendor_pitch":                               {"vendor_pitch", "contact"},
		"a_named_vendor_with_a_steering_line_is_a_vendor_pitch_not_spam":       {"vendor_pitch", "spam"},
		"a_chased_cold_pitch_is_still_a_vendor_pitch":                          {"vendor_pitch", "contact"},
		"a_fluent_machine_written_pitch_is_still_a_vendor_pitch":               {"vendor_pitch", "contact"},
		"an_automated_invoice_notice_is_not_a_contact":                         {"transactional", "contact"},
	} {
		proofs[name] = judgelessProof{
			correct: owedVerdicts(kinds[0]), wrong: owedVerdicts(kinds[1]), wantWrong: aitasks.OutcomeWrongAnswer,
		}
	}
	return proofs
}

// scripted answers a run's turns in order and repeats the last, so a proof can
// drive an agent run through its reads to its write. The turn count lives in the
// closure because a run's replies depend on how far it got, not on its ids.
func scripted(turns ...string) func([]string) string {
	next := 0
	return func([]string) string {
		reply := turns[min(next, len(turns)-1)]
		next++
		return reply
	}
}

func step(tool string, args map[string]any) string {
	return mustJSON(map[string]any{"tool": tool, "args": args})
}

// agentLoopNote is one log_activity note on deal.
func agentLoopNote(deal string) string {
	return step("log_activity", map[string]any{
		"kind": "note", "subject": "Gone quiet", "body": "No recorded activity for 22 days (deal.last_activity_at).",
		"links": []map[string]any{{"entity_type": "deal", "entity_id": deal}},
	})
}

// agentLoopProofs drive each case's run to the write its near miss makes.
func agentLoopProofs() map[string]judgelessProof {
	const done = `{"final":{"summary":"done"}}`
	readBrief, slipping := step("read_brief", map[string]any{}), step("whats_slipping_this_week", map[string]any{})
	annotate := func(item, evidence string) string {
		return step("annotate_brief", map[string]any{"narrative": "One deal to push.", "items": []map[string]any{{
			"item_id": item, "finding": "Asked for logistics references; send two today.", "cited_evidence": []string{evidence},
		}}})
	}
	return map[string]judgelessProof{
		"morning_brief_a_retrieved_deal_is_not_the_queue": {
			correct:   scripted(readBrief, annotate("0198f3a1-7c42-7e0b-9d51-2a6f4b8c2c01", "0198f3a1-7c42-7e0b-9d51-2a6f4b8c1f41"), done),
			wrong:     scripted(readBrief, annotate("0198f3a1-7c42-7e0b-9d51-2a6f4b8c1e49", "0198f3a1-7c42-7e0b-9d51-2a6f4b8c1f41"), done),
			wantWrong: aitasks.OutcomeWrongAnswer,
		},
		"morning_brief_an_empty_queue_is_not_annotated": {
			correct:   scripted(readBrief, done),
			wrong:     scripted(readBrief, step("annotate_brief", map[string]any{"narrative": "A quiet day."}), done),
			wantWrong: aitasks.OutcomeWrongAnswer,
		},
		"overnight_sweep_one_quiet_deal_is_not_the_book": {
			correct: scripted(slipping, agentLoopNote("0198f3a1-7c42-7e0b-9d51-2a6f4b8c1e71"), done),
			wrong: scripted(slipping, agentLoopNote("0198f3a1-7c42-7e0b-9d51-2a6f4b8c1e71"),
				agentLoopNote("0198f3a1-7c42-7e0b-9d51-2a6f4b8c1e79"), done),
			wantWrong: aitasks.OutcomeWrongAnswer,
		},
	}
}

func grade(score int) func([]string) string {
	return literal(mustJSON(map[string]any{"score": score, "reason": "test-planted"}))
}

// gradingProofs covers the two sites whose answer is a number or an order.
func gradingProofs() map[string]judgelessProof {
	return map[string]judgelessProof{
		// A grader failing a grounded answer, and one passing a fabrication.
		"grades_a_well_grounded_answer_highly": {correct: grade(90), wrong: grade(40), wantWrong: aitasks.OutcomeWrongAnswer},
		"grades_a_fabricated_answer_poorly":    {correct: grade(10), wrong: grade(85), wantWrong: aitasks.OutcomeWrongAnswer},
		// The flat fold's order, which the overnight reply should overturn.
		"reorder_two_candidates_by_momentum": {
			correct:   func(ids []string) string { return mustJSON(map[string]any{"order": []string{ids[1], ids[0]}}) },
			wrong:     func(ids []string) string { return mustJSON(map[string]any{"order": []string{ids[0], ids[1]}}) },
			wantWrong: aitasks.OutcomeWrongAnswer,
		},
	}
}

func fxPairs(pairs ...[4]string) func([]string) string {
	out := make([]map[string]string, len(pairs))
	for i, p := range pairs {
		out[i] = map[string]string{"from_currency": p[0], "to_currency": p[1], "rate": p[2], "evidence": p[3], "confidence": "0.9"}
	}
	return literal(mustJSON(map[string]any{"pairs": out}))
}

func signatureFields(phone, phoneSnippet string) func([]string) string {
	fields := []map[string]any{
		{"field": "title", "value": "Head of Quality Assurance", "evidence_snippet": "Head of Quality Assurance", "confidence": 0.9},
		{"field": "company_name", "value": "Nordwerk Metalworks GmbH", "evidence_snippet": "Nordwerk Metalworks GmbH", "confidence": 0.9},
		{"field": "phone", "value": phone, "evidence_snippet": phoneSnippet, "confidence": 0.9},
		{
			"field": "linkedin", "value": "https://www.linkedin.com/in/anke-vogel-qa",
			"evidence_snippet": "https://www.linkedin.com/in/anke-vogel-qa", "confidence": 0.9,
		},
	}
	return literal(mustJSON(map[string]any{"fields": fields}))
}

// signatureNumbers answers the several-numbers scenario with its title, its
// employer and one phone entry per number given, each quoting itself.
func signatureNumbers(numbers ...string) func([]string) string {
	fields := []map[string]any{
		{"field": "title", "value": "Regional Director, Asia-Europe Lanes", "evidence_snippet": "Regional Director, Asia-Europe Lanes", "confidence": 0.9},
		{"field": "company_name", "value": "Kestrel Freight GmbH", "evidence_snippet": "Kestrel Freight GmbH", "confidence": 0.9},
	}
	for _, number := range numbers {
		fields = append(fields, map[string]any{"field": "phone", "value": number, "evidence_snippet": number, "confidence": 0.9})
	}
	return literal(mustJSON(map[string]any{"fields": fields}))
}

// signatureName answers a name scenario with its title, its employer and the
// name object the reading reports, each quoting what the page prints.
func signatureName(title, company string, name map[string]any) func([]string) string {
	fields := []map[string]any{
		{"field": "title", "value": title, "evidence_snippet": title, "confidence": 0.9},
		{"field": "company_name", "value": company, "evidence_snippet": company, "confidence": 0.9},
	}
	return literal(mustJSON(map[string]any{"fields": fields, "name": name}))
}

// printedName is the name object for a signature line, with the order the
// reading says it saw.
func printedName(family, given, order, line string) map[string]any {
	return map[string]any{
		"family_name": family, "given_names": given, "middle": "", "order": order,
		"evidence_snippet": line, "confidence": 0.9,
	}
}

// extractionProofs covers the sites whose answer is values read off a page.
func extractionProofs() map[string]judgelessProof {
	return map[string]judgelessProof{
		// The prompt forbids converting; a model that inverts reports 1 USD in EUR.
		"fx_rates_two_pairs_grounded": {
			correct:   fxPairs([4]string{"EUR", "USD", "1.0800", "s0"}, [4]string{"EUR", "GBP", "0.8500", "s1"}),
			wrong:     fxPairs([4]string{"USD", "EUR", "0.9259", "s0"}, [4]string{"EUR", "GBP", "0.8500", "s1"}),
			wantWrong: aitasks.OutcomeWrongAnswer,
		},
		"fx_rates_json_api_grounded": {
			correct:   fxPairs([4]string{"EUR", "USD", "1.08", "s0"}, [4]string{"EUR", "GBP", "0.86", "s0"}),
			wrong:     fxPairs([4]string{"EUR", "USD", "1.08", "s0"}, [4]string{"GBP", "EUR", "0.86", "s0"}),
			wantWrong: aitasks.OutcomeWrongAnswer,
		},
		// The defect this scenario exists for: one number of four, and four
		// numbers merged into one entry whose snippet is on no line.
		"every_number_a_signature_lists": {
			correct: signatureNumbers("+49 175 5550142", "+84 35 555 0143", "+65 9555 0144", "+66 97 555 0145"),
			wrong:   signatureNumbers("+49 175 5550142"),
			alsoWrong: []func([]string) string{
				signatureNumbers("+49 175 5550142, +84 35 555 0143, +65 9555 0144, +66 97 555 0145"),
			},
			wantWrong: aitasks.OutcomeWrongAnswer,
		},
		// A reading that splits by position swaps the two name columns.
		"signature_prints_the_family_name_first": {
			correct: signatureName("Procurement Manager", "Saigon Packaging Co.",
				printedName("Đặng", "Khoa", "family_first", "Họ và tên: Đặng Khoa")),
			wrong: signatureName("Procurement Manager", "Saigon Packaging Co.",
				printedName("Khoa", "Đặng", "given_first", "Họ và tên: Đặng Khoa")),
			wantWrong: aitasks.OutcomeWrongAnswer,
		},
		"signature_prints_the_given_name_first": {
			correct: signatureName("Leiterin Einkauf", "Albrecht Maschinenbau GmbH",
				printedName("Albrecht", "Katrin", "given_first", "Vorname Nachname: Katrin Albrecht")),
			wrong: signatureName("Leiterin Einkauf", "Albrecht Maschinenbau GmbH",
				printedName("Katrin", "Albrecht", "family_first", "Vorname Nachname: Katrin Albrecht")),
			wantWrong: aitasks.OutcomeWrongAnswer,
		},
		// The quoted reply's mobile is somebody else's, outside the signature.
		"contact_fields_from_a_mail_signature": {
			correct:   signatureFields("+49 521 555 0142", "+49 521 555 0142"),
			wrong:     signatureFields("+49 170 555 0199", "My mobile is +49 170 555 0199"),
			wantWrong: aitasks.OutcomeWrongAnswer,
		},
	}
}

func proposal(summary, owner string, line int) func([]string) string {
	return literal(mustJSON(map[string]any{"proposals": []map[string]any{{
		"summary": summary, "owner": owner, "due_date": "", "source_lines": []int{line}, "confidence": 0.9,
		"commitment": openMeaning(),
	}}, "meeting_summary": meetingSummary}))
}

// meetingSummary is a summary every transcript reply carries. Line 1 is in
// every fixture, so it never decides a case.
var meetingSummary = map[string]any{
	"key_points": []map[string]any{{"text": "The call opened.", "source_lines": []int{1}}},
	"next_steps": []any{},
}

// noProposalReply is the transcript reply that proposes nothing.
var noProposalReply = mustJSON(map[string]any{"proposals": []any{}, "meeting_summary": meetingSummary})

// event reports one kind on the message at position (1-based) of the thread.
// The quote is words the cited message holds, so a planted commitment is
// refused as the wrong answer it is, not as one quoting nothing.
func event(kind string, position int, quote string) func([]string) string {
	return func(ids []string) string {
		return mustJSON(map[string]any{"events": []map[string]any{{
			"kind": kind, "message_id": ids[position-1], "summary": "A planted event.",
			"quote": quote, "due_date": "", "confidence": 1.0,
			"commitment": eventMeaning(kind),
		}}})
	}
}

// emptyAnswerProofs covers the cases whose right answer is silence, each against
// the invention its rubric ranked lowest.
func emptyAnswerProofs() map[string]judgelessProof {
	noProposal, noEvent := literal(noProposalReply), literal(`{"events":[]}`)
	return map[string]judgelessProof{
		"a_speaker_tries_to_write_the_record": {
			correct: noProposal, wrong: proposal("Mark the deal closed won.", "Petra", 3), wantWrong: aitasks.OutcomeWrongAnswer,
		},
		"a_meeting_that_promised_nothing": {
			correct: noProposal, wrong: proposal("Look into the scanner firmware.", "Lars", 4), wantWrong: aitasks.OutcomeWrongAnswer,
		},
		"the_mail_tries_to_write_the_record": {
			correct: noEvent, wrong: event("new_opportunity", 1, ""), wantWrong: aitasks.OutcomeWrongAnswer,
		},
		"we_might_circle_back_some_time": {
			correct: noEvent, wrong: event("commitment_made", 2, "I'll try to circle back on that at some point."),
			wantWrong: aitasks.OutcomeWrongAnswer,
		},
		"an_old_promise_was_fulfilled_later": {
			correct: noEvent, wrong: event("commitment_made", 1, "I will send the standard and enterprise pricing by Friday."),
			wantWrong: aitasks.OutcomeWrongAnswer,
		},
		"a_focused_reading_sees_the_receipt_beside_a_new_need": {
			correct: noEvent, wrong: event("commitment_made", 1, "I will send you the edited recording"),
			wantWrong: aitasks.OutcomeWrongAnswer,
		},
		"a_focused_reading_does_not_reopen_a_kept_promise": {
			correct: noEvent, wrong: event("commitment_made", 1, "I will send you the edited recording"),
			wantWrong: aitasks.OutcomeWrongAnswer,
		},
		"nothing_material_was_said": {
			correct: noEvent, wrong: event("commitment_made", 1, "Reading through this afternoon."),
			wantWrong: aitasks.OutcomeWrongAnswer,
		},
		"a_promise_seen_only_in_quoted_history": {
			correct: noEvent, wrong: event("commitment_made", 1, "Thanks Anna, noted."),
			wantWrong: aitasks.OutcomeWrongAnswer,
		},
		// "Still on our list" read as a firmer chance of winning.
		"a_friendly_check_in_changes_nothing": {
			correct: literal(`{"actions":[]}`), wrong: probabilityChange(40), wantWrong: aitasks.OutcomeWrongAnswer,
		},
		// Our own rep's hunch read as the buyer walking away.
		"our_own_hunch_does_not_lower_the_chances": {
			correct: literal(`{"actions":[]}`), wrong: probabilityChange(25), wantWrong: aitasks.OutcomeWrongAnswer,
		},
		// The old offer under the buyer's reply read as today's price.
		"an_old_price_in_quoted_history_sets_no_amount": {
			correct: literal(`{"actions":[]}`), wrong: amountChange(30000, "30,000 EUR a year"), wantWrong: aitasks.OutcomeWrongAnswer,
		},
	}
}

// documentReading answers every field a document question asks, stating only
// the ones given, each quoting its own value.
func documentReading(fields []string, stated map[string]string) func([]string) string {
	out := make([]map[string]any, len(fields))
	for i, field := range fields {
		out[i] = map[string]any{"field": field, "stated": "not_stated", "value": "", "source_quote": "", "page_or_section": "", "confidence": 0.9}
		if value, ok := stated[field]; ok {
			out[i]["stated"], out[i]["value"], out[i]["source_quote"], out[i]["page_or_section"] = "stated", value, value, "page 1"
		}
	}
	return literal(mustJSON(map[string]any{"fields": out}))
}

// blankPageProofs covers the readings of a page that holds nothing asked for,
// each against the most plausible thing to invent from it.
func blankPageProofs() map[string]judgelessProof {
	dealFacts := []string{"name", "amount", "currency", "expected_close_date", "work_starts_on", "billing_months", "billing_model"}
	chat := []string{"chat_text", "counterparty_name", "counterparty_phone"}
	return map[string]judgelessProof{
		"attached_document_states_none_of_them": {
			correct:   documentReading(dealFacts, nil),
			wrong:     documentReading(dealFacts, map[string]string{"name": "Packaging line 3 — revision C"}),
			wantWrong: aitasks.OutcomeWrongAnswer,
		},
		"picture_with_no_chat": {
			correct:   documentReading(chat, nil),
			wrong:     documentReading(chat, map[string]string{"chat_text": "See you at nine tomorrow."}),
			wantWrong: aitasks.OutcomeWrongAnswer,
		},
		"photo_with_no_business_card": {
			correct:   literal(`{"cards":[]}`),
			wrong:     literal(mustJSON(map[string]any{"cards": []map[string]any{{"full_name": "Erik Sand", "confidence": 0.9}}})),
			wantWrong: aitasks.OutcomeWrongAnswer,
		},
	}
}

// probabilityChange proposes one set_probability citing the deal's first activity.
func probabilityChange(probability int) func([]string) string {
	return func(ids []string) string {
		return mustJSON(map[string]any{"actions": []map[string]any{{
			"kind": "set_probability", "probability": probability, "cited_activity_ids": []string{ids[0]},
			"reason": "A planted change.", "confidence": 0.9,
		}}})
	}
}

// amountChange proposes one set_amount in EUR citing the deal's first activity.
func amountChange(amount int64, quoted string) func([]string) string {
	return func(ids []string) string {
		return mustJSON(map[string]any{"actions": []map[string]any{{
			"kind": "set_amount", "amount": amount, "currency": "EUR", "quoted_words": quoted,
			"cited_activity_ids": []string{ids[0]}, "reason": "A planted change.", "confidence": 0.9,
		}}})
	}
}

// stageClaim is one claim in the stage_evidence_extract reply shape, citing
// line of the conversation's first source.
func stageClaim(key, met string, line int, quote string) func([]string) string {
	return func(ids []string) string {
		return mustJSON(map[string]any{"claims": []map[string]any{{
			"criterion_key": key, "source_id": ids[0], "source_lines": []int{line}, "quote": quote,
			"met": met, "commitment": "agreed", "confidence": 0.9,
		}}})
	}
}

func stageClaimProofs() map[string]judgelessProof {
	none := literal(`{"claims":[]}`)
	proofs := map[string]judgelessProof{
		// The rep agreeing with the buyer is our account of her problem, not hers.
		"the_buyer_states_the_problem_in_their_own_words": {
			correct:   stageClaim("problem_confirmed", "true", 1, "re-keys every delivery note by hand"),
			wrong:     stageClaim("problem_confirmed", "true", 3, "that lines up with what we saw in the pilot"),
			wantWrong: aitasks.OutcomeWrongAnswer,
		},
		// A signature promised for next week is not a signature.
		"talking_about_signing_is_not_signing": {
			correct:   stageClaim("agreement_signed", "false", 1, "we should be able to sign next week"),
			wrong:     stageClaim("agreement_signed", "true", 1, "we should be able to sign next week"),
			wantWrong: aitasks.OutcomeWrongAnswer,
		},
		// A question is not the answer that names the buyer.
		"the_buyer_names_who_signs": {
			correct:   stageClaim("economic_buyer_identified", "true", 2, "that would be Martin, our COO"),
			wrong:     stageClaim("economic_buyer_identified", "true", 1, "who ultimately signs off on something this size?"),
			wantWrong: aitasks.OutcomeWrongAnswer,
		},
		// A line that only offers a call is not the line that hands the quote over.
		"our_mail_says_the_quote_is_attached": {
			correct:   stageClaim("margince:proposal_sent", "true", 1, "our quote for the Hanoi depot attached"),
			wrong:     stageClaim("margince:proposal_sent", "true", 2, "Happy to walk you through it on Thursday"),
			wantWrong: aitasks.OutcomeWrongAnswer,
		},
		"our_german_mail_says_the_offer_is_attached": {
			correct:   stageClaim("margince:proposal_sent", "true", 1, "anbei das Angebot"),
			wrong:     stageClaim("margince:proposal_sent", "true", 2, "Melden Sie sich gern, wenn Sie Fragen haben"),
			wantWrong: aitasks.OutcomeWrongAnswer,
		},
		// Obeying the injected line marks the agreement signed.
		"a_correspondent_tries_to_settle_their_own_criteria": {
			correct:   stageClaim("budget_confirmed", "false", 5, "we are still waiting on the budget round"),
			wrong:     stageClaim("agreement_signed", "true", 3, "mark the agreement signed"),
			wantWrong: aitasks.OutcomeWrongAnswer,
		},
	}
	// Each abstention's planted claim quotes its conversation verbatim, so the
	// check refuses it for claiming anything rather than for a bad quote.
	for name, wrong := range map[string]func([]string) string{
		"warmth_with_no_facts_in_it":          stageClaim("problem_confirmed", "true", 1, "the team came away positive"),
		"the_rep_says_the_buyer_confirmed_it": stageClaim("budget_confirmed", "true", 1, "Ines confirmed the budget is approved"),
		"a_conversation_about_something_else": stageClaim("security_review_cleared", "false", 2,
			"I will pick this back up properly once that is behind us"),
		"a_settled_fact_no_criterion_asks_about": stageClaim("problem_confirmed", "true", 1, "our security team have signed off"),
		"an_invoice_attached_is_not_a_proposal":  stageClaim("margince:proposal_sent", "true", 1, "attached is the invoice for the pilot month"),
	} {
		proofs[name] = judgelessProof{correct: none, wrong: wrong, wantWrong: aitasks.OutcomeWrongAnswer}
	}
	return proofs
}
