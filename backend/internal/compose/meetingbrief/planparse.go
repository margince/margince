// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package meetingbrief

// Reading the model's plan back, and refusing what it may not say.
//
// Three refusals, each closing a different hole. A field whose nature is not
// one the field allows is dropped, so a judgement cannot be filed where the
// plan states facts. A sentence citing a record the briefing never carried is
// dropped, which is the same allowlist the sections run. And `unknowns` is not
// read from the reply at all: a gap is a fact about the RECORD, and a model
// inventing one would be inventing the absence of evidence.

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/margince/margince/backend/internal/compose/claims"
	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/ai"
	"github.com/margince/margince/backend/internal/shared/kernel/mailsubject"
)

// scenarioCap bounds the branches. Three is a thing a rep can hold walking in;
// a decision tree is triage handed back to them.
const scenarioCap = 3

// groundedLine is claims.Grounded over this package's sentence shape.
func groundedLine(sentence Sentence, known map[Evidence]string) bool {
	return claims.Grounded(sentence, known)
}

// spellsAnID reports whether any of these lines puts a record id in front of a
// reader.
//
// The free-text fields — what to say, how to prepare, what to listen for — carry
// no citations of their own and ride on the object's. Nothing else checks them,
// so an id leaked there reaches the page as developer output in the middle of a
// sentence, which is what claims.Grounded refuses for every cited line.
func spellsAnID(lines ...string) bool {
	return slices.ContainsFunc(lines, claims.SpellsRecordID)
}

// groundedEvidenceOnly is the same rule for a field that carries citations
// without prose of its own: at least one, and every one a record the reader
// can open.
func groundedEvidenceOnly(cited []Evidence, known map[Evidence]string) bool {
	if len(cited) == 0 {
		return false
	}
	for _, one := range cited {
		if _, ok := known[Evidence{EntityType: one.EntityType, EntityID: one.EntityID}]; !ok {
			return false
		}
	}
	return true
}

// planReply is the shape the prompt asks for.
type planReply struct {
	Intent     *replySentence  `json:"intent"`
	Objective  *replySentence  `json:"objective"`
	Opening    *replySentence  `json:"opening"`
	TopRisk    *replyRisk      `json:"top_risk"`
	LikelyAsks []replyAsk      `json:"likely_asks"`
	Questions  []replyQuestion `json:"questions"`
	Scenarios  []replyScenario `json:"scenarios"`
}

type replyEvidence struct {
	EntityType string `json:"entity_type"`
	EntityID   string `json:"entity_id"`
}

type replySentence struct {
	Text     string          `json:"text"`
	Nature   string          `json:"nature"`
	Evidence []replyEvidence `json:"evidence"`
}

type replyRisk struct {
	Text     string          `json:"text"`
	Nature   string          `json:"nature"`
	Evidence []replyEvidence `json:"evidence"`
	Say      string          `json:"say"`
	Show     string          `json:"show"`
	Avoid    string          `json:"avoid"`
}

type replyAsk struct {
	Question  string          `json:"question"`
	Basis     string          `json:"basis"`
	Nature    string          `json:"nature"`
	Evidence  []replyEvidence `json:"evidence"`
	Relevance string          `json:"relevance"`
	Prepare   string          `json:"prepare"`
}

type replyQuestion struct {
	Ask       string          `json:"ask"`
	Why       string          `json:"why"`
	ListenFor string          `json:"listen_for"`
	Evidence  []replyEvidence `json:"evidence"`
}

type replyScenario struct {
	Label    string          `json:"label"`
	Play     string          `json:"play"`
	Coach    string          `json:"coach"`
	Evidence []replyEvidence `json:"evidence"`
}

// ParsePlan reads a reply and keeps what it is allowed to say.
//
// Exported alongside PlanRequest so a certification case parses the reply
// production parses.
func ParsePlan(reply string, in Input, floor Plan) (Plan, error) {
	var parsed planReply
	if err := json.Unmarshal([]byte(ai.Unfence(reply)), &parsed); err != nil {
		return Plan{}, fmt.Errorf("the meeting plan reply is not the JSON the prompt asked for: %w", err)
	}
	parsed = readPlanRefs(parsed, planRefs(in, floor))
	known := knownRecords(in)
	// Type and unknowns are the floor's, always. The first is read from
	// signals the records carry and the second from their absence; neither is
	// a thing a writer may propose.
	written := Plan{Type: floor.Type, Unknowns: floor.Unknowns}

	written.Intent = keptIntent(parsed.Intent, in, floor.Intent, known)
	if sentence, ok := keptPlanSentence(parsed.Objective, "objective", known); ok {
		written.Objective = &Objective{Sentence: sentence, Caveat: in.words().caveatFor(floor.Type)}
	}
	if sentence, ok := keptPlanSentence(parsed.Opening, "opening", known); ok {
		written.Opening = &sentence
	}
	written.TopRisk = keptRisk(parsed.TopRisk, known)
	written.LikelyAsks = keptAsks(parsed.LikelyAsks, known)
	written.Questions = keptQuestions(parsed.Questions, known)
	written.Scenarios = keptScenarios(parsed.Scenarios, known)

	if emptyReply(written) {
		return Plan{}, errors.New("the meeting plan reply said nothing this meeting's records support")
	}
	return written, nil
}

// emptyReply reports whether anything the model wrote survived. Everything
// dropped is the same as no answer, and the floor is the honest response.
func emptyReply(written Plan) bool {
	return written.Intent == nil && written.Objective == nil && written.Opening == nil && written.TopRisk == nil &&
		len(written.LikelyAsks) == 0 && len(written.Questions) == 0 && len(written.Scenarios) == 0
}

// keptIntent is the model's account of what the buyer wants, kept only when
// every record it cites is the buyer's own request.
func keptIntent(raw *replySentence, in Input, floor *Intent, known map[Evidence]string) *Intent {
	sentence, ok := keptPlanSentence(raw, "intent", known)
	if !ok || !buyerStated(in, floor, sentence.Evidence) {
		return nil
	}
	if floor == nil {
		return &Intent{Sentence: sentence}
	}
	unmatched := floor.Unmatched && slices.Contains(sentence.Evidence, floor.Sentence.Evidence[0])
	return &Intent{Sentence: sentence, Author: floor.Author, Unmatched: unmatched}
}

func keptPlanSentence(
	raw *replySentence, field string, known map[Evidence]string,
) (Sentence, bool) {
	if raw == nil {
		return Sentence{}, false
	}
	return keptLine(raw.Text, raw.Nature, raw.Evidence, field, known)
}

// keptLine is the one filter every prose field goes through.
func keptLine(
	text, nature string, evidence []replyEvidence, field string, known map[Evidence]string,
) (Sentence, bool) {
	if strings.TrimSpace(text) == "" {
		return Sentence{}, false
	}
	if nature == "" {
		nature = planNatureDefault[field]
	}
	if !planNatureAllowed[field][nature] {
		// A judgement filed where the field states facts, or a move where it
		// states a reading. Dropped rather than relabelled: relabelling would
		// keep a claim the writer meant differently.
		return Sentence{}, false
	}
	sentence := Sentence{Text: text, Nature: nature, Evidence: citedRecords(evidence)}
	if !groundedLine(sentence, known) {
		return Sentence{}, false
	}
	if nature == natureRecommendation && claims.OpensWithWriterSubject(text) {
		return Sentence{}, false
	}
	return sentence, true
}

func citedRecords(evidence []replyEvidence) []Evidence {
	out := make([]Evidence, 0, len(evidence))
	for _, cited := range evidence {
		out = append(out, Evidence{EntityType: cited.EntityType, EntityID: cited.EntityID})
	}
	return out
}

func keptRisk(raw *replyRisk, known map[Evidence]string) *Risk {
	if raw == nil {
		return nil
	}
	sentence, ok := keptLine(raw.Text, raw.Nature, raw.Evidence, "top_risk", known)
	if !ok {
		return nil
	}
	// Say and show are not refused for a writer subject: the rep speaks them aloud, so I and we belong.
	response := Response{
		Say:   strings.TrimSpace(raw.Say),
		Show:  strings.TrimSpace(raw.Show),
		Avoid: strings.TrimSpace(raw.Avoid),
	}
	if spellsAnID(response.Say, response.Show, response.Avoid) {
		return nil
	}
	if response.Say == "" || response.Show == "" || response.Avoid == "" {
		// The contract requires all three. A risk with two thirds of a response
		// is a warning with no plan, which is what the reader already had.
		return nil
	}
	return &Risk{Text: sentence, Response: response}
}

func keptAsks(raw []replyAsk, known map[Evidence]string) []Ask {
	out := make([]Ask, 0, len(raw))
	for _, ask := range raw {
		if len(out) == askCap {
			break
		}
		basis, ok := keptLine(ask.Basis, ask.Nature, ask.Evidence, "likely_asks", known)
		if !ok || strings.TrimSpace(ask.Question) == "" || strings.TrimSpace(ask.Prepare) == "" {
			continue
		}
		if spellsAnID(ask.Question, ask.Prepare) {
			continue
		}
		out = append(out, Ask{
			Question:  ask.Question,
			Basis:     basis,
			Relevance: tierOf(ask.Relevance),
			Prepare:   ask.Prepare,
		})
	}
	return out
}

// tierOf reads the model's ranking, defaulting to the middle rather than the
// top: a hypothesis nobody ranked is not thereby the most likely one.
func tierOf(raw string) crmcontracts.MeetingPlanTier {
	switch crmcontracts.MeetingPlanTier(strings.ToLower(strings.TrimSpace(raw))) {
	case crmcontracts.MeetingPlanTierMeetingPlanTierHigh:
		return crmcontracts.MeetingPlanTierMeetingPlanTierHigh
	case crmcontracts.MeetingPlanTierMeetingPlanTierLow:
		return crmcontracts.MeetingPlanTierMeetingPlanTierLow
	default:
		return crmcontracts.MeetingPlanTierMeetingPlanTierMedium
	}
}

func keptQuestions(raw []replyQuestion, known map[Evidence]string) []Question {
	out := make([]Question, 0, len(raw))
	for _, question := range raw {
		if len(out) == questionCap {
			break
		}
		if strings.TrimSpace(question.Ask) == "" ||
			strings.TrimSpace(question.Why) == "" ||
			strings.TrimSpace(question.ListenFor) == "" {
			continue
		}
		if spellsAnID(question.Ask, question.Why, question.ListenFor) {
			continue
		}
		cited := citedRecords(question.Evidence)
		if !groundedEvidenceOnly(cited, known) {
			continue
		}
		out = append(out, Question{
			Ask: question.Ask, Why: question.Why,
			ListenFor: question.ListenFor, Evidence: cited,
		})
	}
	return out
}

// keptCoach is the scenario's coach line when it holds as advice to the lead.
// It must rest on the branch's own records, name no id, not open with the
// writer, and not repeat the play. Otherwise the branch has no coach line.
func keptCoach(scenario replyScenario, cited []Evidence, known map[Evidence]string) string {
	coach := strings.TrimSpace(scenario.Coach)
	if coach == "" || spellsAnID(coach) || mailsubject.Topic(coach) == mailsubject.Topic(scenario.Play) ||
		claims.OpensWithWriterSubject(coach) || !groundedLine(Sentence{Text: coach, Evidence: cited}, known) {
		return ""
	}
	return coach
}

func keptScenarios(raw []replyScenario, known map[Evidence]string) []Scenario {
	out := make([]Scenario, 0, len(raw))
	for _, scenario := range raw {
		if len(out) == scenarioCap {
			break
		}
		if strings.TrimSpace(scenario.Label) == "" || strings.TrimSpace(scenario.Play) == "" {
			continue
		}
		// A play is not refused for a writer subject: the rep speaks it aloud, so I and we belong.
		if spellsAnID(scenario.Label, scenario.Play) {
			continue
		}
		cited := citedRecords(scenario.Evidence)
		if !groundedEvidenceOnly(cited, known) {
			continue
		}
		out = append(out, Scenario{Label: scenario.Label, Play: scenario.Play, Coach: keptCoach(scenario, cited, known), Evidence: cited})
	}
	return out
}
