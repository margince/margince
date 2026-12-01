// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package meetingbrief

// The plan's own model call.
//
// A SECOND request rather than more fields on the sections one, for three
// reasons that all point the same way. The sections prompt marshals the whole
// Input and asks for up to nine sections inside one output budget; adding ten
// plan fields to that reply roughly doubles the output and one malformed brace
// then takes both halves down. The plan needs facts the Input does not carry —
// the arc, the classified type, the unknowns — so it wants a different
// projection, not a bigger one. And two calls degrade independently: a failed
// plan leaves the sections model-written and each reports its own writer.
//
// WHAT THIS PROJECTION CARRIES is the whole difference between a plan that
// names what an account asked for and one that says "there was a long thread
// about requirements". The excerpts are here, tagged with the ids the model
// must cite. A projection of subject lines would produce exactly the generic
// brief this change exists to replace.

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/margince/margince/backend/internal/compose/contactbrief"
	"github.com/margince/margince/backend/internal/compose/promptlang"
	"github.com/margince/margince/backend/internal/compose/promptvoice"
	"github.com/margince/margince/backend/internal/modules/ai"
	"github.com/margince/margince/backend/internal/shared/kernel/occurredday"
	"github.com/margince/margince/backend/internal/shared/kernel/promptfence"
	"github.com/margince/margince/backend/internal/shared/ports/model"
)

// planSystem is this site's prompt.
const planSystem = `You prepare a salesperson for one meeting, from a JSON briefing about it.
Return ONLY a JSON object: {"intent":{"text":"...","evidence":[...]},"objective":{"text":"...","evidence":[{"entity_type":"activity|deal|contact","entity_id":"<the record's ref, such as a1>"}]},"opening":{...},"top_risk":{"text":"...","evidence":[...],"say":"...","show":"...","avoid":"..."},"likely_asks":[{"question":"...","basis":"...","evidence":[...],"relevance":"high|medium|low","prepare":"..."}],"questions":[{"ask":"...","why":"...","listen_for":"...","evidence":[...]}],"scenarios":[{"label":"...","play":"...","coach":"...","evidence":[...]}]}.
Write every word from the briefing and from nothing else. Never invent a fact, a name, a date or a number. If the briefing does not say it, do not write it.
Each message says whether it is on this meeting's deal ("on_this_deal"), or names the other deal it is filed under and that deal's state. The objective and the opening serve this meeting's deal. A conversation about another deal is background only. Name a deal whose state is "lost" as lost and a "won" one as won, never as a live opportunity.
` + speakerRule + `
"looks_kept" lists promises that an accepted invitation shows are probably kept. They are not open: never make one the objective, a risk or a question, and say once that it looks kept where it matters.
"earlier_at_company" is what the company's other contacts already received from us. Never contradict it, and say plainly when the meeting would.
"intent" says in one or two sentences what the other side wants and what this meeting is about, from "stated_intent" and the messages their side wrote, and cites those messages. Our own messages, a colleague's note, a booking confirmation and an invitation or its reply never say what they want. When "stated_intent" names no sender, say the sender is not matched to anyone in the room. Omit "intent" when nothing their side wrote says what they want.
"objective", "questions" and "scenarios" serve that intent: the first piece of work, who owns it, when it starts, and a concrete next step. Do not call the meeting's purpose unknown when "stated_intent" is present.
Quote what contacts actually asked for. A question that would read the same about any other company is worthless — name the thing this account said, in their words where the briefing has them.
Cite the refs the briefing gave you, in evidence only. A ref must never appear in the text a reader sees.
"opening" has the same shape as "objective", and every "evidence" list in every field holds objects shaped exactly as in "objective" — {"entity_type":...,"entity_id":...} — never a bare ref string.
The briefing's what_the_record_does_not_say list is already shown to the reader beside your plan: never copy its questions into yours, and add nothing to it.
Each scenario's "coach" is for the rep's sales lead, not the rep: what the lead should watch for on that branch, and one question to ask the rep before the meeting, both from this account's own record: its messages, open claims and deal. A meeting with no deal still has that record. It must say something the play does not. Omit it when the record gives the lead nothing to watch.
At most five likely asks, three questions and three scenarios. A short plan with real questions beats a long one with generic questions.
Never open with "Absolutely", "Great question", "I'd be happy to", "Based on the provided context", or any greeting. No exclamation marks. No praise.
Say plainly when something is uncertain rather than filling the gap. Omit a field you have nothing real for.
`

// planSystemFor names THIS call's data boundary; see promptfence.Fence.Rule.
func planSystemFor(fence promptfence.Fence, lang string) string {
	return planSystem + "\n" + promptvoice.Rule + "\n" + promptvoice.Move + "\n" + promptlang.Rule(lang) + "\n" +
		fence.Rule("meeting briefing")
}

// PlanPrompt is what the model is shown: enough to be specific, bounded enough
// to be affordable.
type PlanPrompt struct {
	Subject     string         `json:"subject"`
	StartsAt    string         `json:"starts_at"`
	Company     string         `json:"company,omitempty"`
	MeetingType string         `json:"meeting_type"`
	TypeSignals []string       `json:"meeting_type_signals,omitempty"`
	Deal        *DealIn        `json:"deal,omitempty"`
	Project     *ProjectIn     `json:"project,omitempty"`
	Attendees   []AttendeeIn   `json:"attendees,omitempty"`
	Claims      []ClaimIn      `json:"captured_claims,omitempty"`
	Moments     []PromptMoment `json:"account_moments,omitempty"`
	// EarlierAtCompany is what the company's other contacts already received.
	EarlierAtCompany []PromptCompanyTopic `json:"earlier_at_company,omitempty"`
	// LooksKept are promises an accepted invitation shows are probably kept.
	LooksKept []LooksKeptIn   `json:"looks_kept,omitempty"`
	Unknowns  []PromptUnknown `json:"what_the_record_does_not_say,omitempty"`
	// StatedIntent is the buyer's request the deterministic pass found.
	StatedIntent *PromptIntent `json:"stated_intent,omitempty"`
	// MeetingID is the activity every recommendation may cite when it rests on
	// the meeting itself rather than on a conversation.
	MeetingID string `json:"meeting_id"`
}

// PromptMoment is one stretch of the account, with what was actually said in
// it. The excerpts are the point: without them the model has dates and
// subjects, and writes a plan that fits any account with dates and subjects.
type PromptMoment struct {
	From     string          `json:"from"`
	To       string          `json:"to"`
	Title    string          `json:"title,omitempty"`
	Messages []PromptMessage `json:"messages,omitempty"`
}

// PromptMessage is one message, with the id a citation must name and the deal
// it is filed under. Without the deal, a thread on a lost deal reads as the
// reason for this meeting.
type PromptMessage struct {
	ActivityID string                `json:"activity_id"`
	At         string                `json:"at"`
	Direction  string                `json:"direction,omitempty"`
	Speaker    *contactbrief.Speaker `json:"speaker,omitempty"`
	Subject    string                `json:"subject,omitempty"`
	Text       string                `json:"text,omitempty"`
	OnThisDeal bool                  `json:"on_this_deal"`
	OtherDeal  *PromptDeal           `json:"other_deal,omitempty"`
}

// PromptCompanyTopic is one earlier conversation of a colleague's contact at
// the room's company, with the id a citation must name.
type PromptCompanyTopic struct {
	ActivityID string `json:"activity_id"`
	Contact    string `json:"contact"`
	At         string `json:"at"`
	Subject    string `json:"subject"`
	Direction  string `json:"direction,omitempty"`
}

// PromptDeal is another deal a message is filed under.
type PromptDeal struct {
	Name  string `json:"name"`
	State string `json:"state"`
}

// PromptIntent is the buyer's request with the message it was read from.
type PromptIntent struct {
	ActivityID string `json:"activity_id"`
	Text       string `json:"text"`
	Unmatched  bool   `json:"sender_not_matched,omitempty"`
}

// PromptUnknown is a gap, shown so the model can aim a question at it without
// being able to invent one.
type PromptUnknown struct {
	Kind     string `json:"kind"`
	Question string `json:"question"`
}

// planPromptOf projects the input and the deterministic floor into what the
// model reads.
func planPromptOf(in Input, floor Plan) PlanPrompt {
	prompt := PlanPrompt{
		Subject:     in.Subject,
		StartsAt:    in.startsText(),
		Company:     in.Company,
		MeetingType: string(floor.Type.Value),
		TypeSignals: floor.Type.Signals,
		Deal:        in.Deal.inLanguage(in.Language),
		Project:     in.Project,
		Attendees:   in.Attendees,
		Claims:      in.Commitments,
		MeetingID:   in.ActivityID,
		LooksKept:   in.LooksKept,
	}
	byActivity := map[string]ExcerptIn{}
	for _, excerpt := range in.Excerpts {
		byActivity[excerpt.ActivityID] = excerpt
	}
	filed := map[string]HistoryIn{}
	for _, row := range in.History {
		filed[row.ID] = row
	}
	for _, moment := range floor.Arc {
		shown := PromptMoment{
			From:  moment.Moment.From.At.UTC().Format(time.DateOnly),
			To:    moment.Moment.To.At.UTC().Format(time.DateOnly),
			Title: moment.Moment.Title,
		}
		for _, current := range moment.Moment.Threads {
			for _, id := range current.IDs {
				excerpt, ok := byActivity[id]
				if !ok {
					continue
				}
				shown.Messages = append(shown.Messages, promptMessageOf(excerpt, filed[id]))
			}
		}
		prompt.Moments = append(prompt.Moments, shown)
	}
	for _, topic := range in.CompanyHistory {
		prompt.EarlierAtCompany = append(prompt.EarlierAtCompany, PromptCompanyTopic{
			ActivityID: topic.ID, Contact: topic.Contact, Subject: topic.Subject, Direction: topic.Direction,
			At: occurredday.When(occurredday.Moment{At: topic.At.At, DateOnly: topic.At.DateOnly}),
		})
	}
	if floor.Intent != nil {
		prompt.StatedIntent = &PromptIntent{
			ActivityID: floor.Intent.Sentence.Evidence[0].EntityID,
			Text:       floor.Intent.Sentence.Text,
			Unmatched:  floor.Intent.Unmatched,
		}
	}
	for _, unknown := range floor.Unknowns {
		prompt.Unknowns = append(prompt.Unknowns, PromptUnknown{
			Kind: string(unknown.Kind), Question: unknown.Question,
		})
	}
	return prompt
}

// promptMessageOf tags an excerpt with the deal its history row is filed under.
// An excerpt with no history row is on no deal the brief knows of.
func promptMessageOf(excerpt ExcerptIn, row HistoryIn) PromptMessage {
	message := PromptMessage{
		ActivityID: excerpt.ActivityID,
		At:         excerpt.At.UTC().Format(time.DateOnly),
		Direction:  excerpt.Direction,
		Speaker:    excerpt.Speaker,
		Subject:    excerpt.Subject,
		Text:       excerpt.Text,
		OnThisDeal: row.OnDeal,
	}
	if row.OtherDeal != nil {
		message.OtherDeal = &PromptDeal{Name: row.OtherDeal.Name, State: row.OtherDeal.State}
	}
	return message
}

// PlanRequest builds the one request this site sends. Exported for the same
// reason BriefRequest is: a certification case must issue the request
// production issues, or it measures a copy that stays green through the change
// that breaks the original.
func PlanRequest(in Input, floor Plan, lang string) model.Request {
	fence := promptfence.New()
	prompt := encodePlanPrompt(planPromptOf(in, floor))
	return model.Request{
		System:         planSystemFor(fence, lang),
		Messages:       []model.Message{{Role: "user", Content: fence.Wrap(planRefs(in, floor).Show(prompt))}},
		MaxTokens:      ai.ReasoningOutputMaxTokens,
		SecretStripper: ai.NewSecretStripper(),
		ResponseSchema: planSchema(),
		Subjects:       in.subjects(),
	}
}

func encodePlanPrompt(prompt PlanPrompt) string {
	encoded, err := json.Marshal(prompt)
	if err != nil {
		return fmt.Sprintf("{%q:%q}", "encoding_error", err.Error())
	}
	return string(encoded)
}

// planNatureAllowed says what KIND of claim each plan field may carry.
//
// The plan is advice, so most of it is recommendation; the two fields that
// READ the account rather than propose a move are the risk and an ask's basis,
// and those are assessments. An arc summary states what happened, so it is a
// fact — a judgement there would be a reading dressed as a record.
var planNatureAllowed = map[string]map[string]bool{
	"intent":      {natureAssessment: true, natureFact: true},
	"objective":   {natureRecommendation: true},
	"opening":     {natureRecommendation: true},
	"top_risk":    {natureAssessment: true, natureFact: true},
	"likely_asks": {natureAssessment: true, natureFact: true},
	"advance":     {natureRecommendation: true},
	"company_arc": {natureFact: true},
}

// planNatureDefault is what a field's sentence is labelled when the model does
// not say. Spelled rather than taken from the allowed set, which is a map and
// would hand back a different answer per run for the fields that allow two.
var planNatureDefault = map[string]string{
	"intent":      natureAssessment,
	"objective":   natureRecommendation,
	"opening":     natureRecommendation,
	"top_risk":    natureAssessment,
	"likely_asks": natureAssessment,
	"advance":     natureRecommendation,
	"company_arc": natureFact,
}
