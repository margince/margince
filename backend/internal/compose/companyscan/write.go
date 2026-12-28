// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package companyscan

// Asking the model what the account needs, and holding its answer to the
// records it was given.
//
// The reply is a closed shape: a finding names a kind from four, cites ONE
// message by an id the model was handed, and quotes that message verbatim.
// Everything the reader sees is checked here — the id against the input, the
// quote against the message's own text — and a finding that fails is dropped
// whole. What survives is the same suggestion shape the 360's rules produce,
// so the page draws both with one component and a dismissal holds across
// both.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/margince/margince/backend/internal/compose/claims"
	"github.com/margince/margince/backend/internal/compose/company360"
	"github.com/margince/margince/backend/internal/compose/promptvoice"
	"github.com/margince/margince/backend/internal/compose/receiptcopy"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	companiesapi "github.com/margince/margince/backend/internal/contracts/companies"
	"github.com/margince/margince/backend/internal/modules/ai"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/langcopy"
	"github.com/margince/margince/backend/internal/shared/kernel/promptfence"
	"github.com/margince/margince/backend/internal/shared/kernel/promptlang"
	"github.com/margince/margince/backend/internal/shared/ports/model"
	"github.com/margince/margince/backend/internal/shared/schema"
)

// maxFindings bounds what one read may raise. Past four the list is an
// inventory of the inbox, and the card has three rule rows to seat as well.
const maxFindings = 4

// Contract values keep a renamed finding kind from reaching the model unchanged.
var readKinds = []companiesapi.Company360SuggestionKind{
	companiesapi.Company360SuggestionKindQuestionUnanswered,
	companiesapi.Company360SuggestionKindRiskRaised,
	companiesapi.Company360SuggestionKindNeedRaised,
}

const (
	actionDraftReply = "draft_reply"
	actionAddTask    = "add_task"
	actionNone       = "none"
)

const scanSystem = `You read one account's records for the rep who works it and say what needs a human.

The data is one JSON object. "account" is how the account stands: its contacts, open deals, open tasks and recent activity by subject. "messages" are the recent exchanges, oldest first, each with its own words; "direction" says who wrote it — "outbound" is us, "inbound" is them — "unread_chars" says how much of a body was cut, "thread" is the same for the messages of one conversation, and "settled": true means a later message or a recorded decision already met what that message asked or promised. "partner": true means the account works with us through a partner programme, and "no_deal_advice": true means deal advice is not wanted for it.

Raise a finding ONLY in these kinds:
- Promises belong to the recorded commitment decisions in each message and the account’s open commitments and tasks. Never raise commitment_unmet or prepare add_task for a promise. Never infer its owner from message direction or the reader of this account.
- question_unanswered — THEY asked something, in an inbound message, and no later outbound message answers it.
- risk_raised — they wrote something that puts the relationship or a deal at risk: a budget cut, a competitor, a decision-maker leaving, a delay on their side.
- need_raised — they wrote about a need, a plan or a purchase that no open deal or task you were given picks up. Judge it only from what you were given: an omitted section or withheld work never stops the finding, and a reason never says whether a deal or task exists.

Return ONLY a JSON object: {"findings":[{"kind":"question_unanswered|risk_raised|need_raised","title":"...","reason":"...","message_id":"...","quote":"...","action":"draft_reply|none"}]}.

Rules:
- At most four findings, the one that most needs attention first. Return {"findings":[]} when nothing does — that is a good answer, not a failure.
- When they chase something we promised, raise question_unanswered on their chasing message.
- "message_id" is the id of the ONE message the finding rests on, such as m2, and "quote" is the one or two sentences of that message's "text" that carry the finding, never the whole message: between 30 and 200 characters, copied exactly. Never paraphrase a quote and never quote a message you were not given; a finding whose quote is not in its message is dropped.
- "title" says what to do, in under eight words, starting with a verb. "reason" is one sentence saying what the message says and why it needs attention now. Plain words, addressed to the reader. Never put an id in a title or a reason.
- "action" is draft_reply when the move is writing back on that message, and none otherwise. Tasks and promises are handled by the existing recorded decisions. Never create a task from a scan finding.
- Never raise commitment_unmet or question_unanswered on a message marked "settled". Read every message of a thread before judging what it still owes.
- When the account says "no_deal_advice": true, never advise opening a deal and never raise need_raised. A partner's business is recorded in the partner programme.
- Never invent a fact. A finding rests on words in a message, never on what a message does not say. If the account names sections_omitted, say nothing about those subjects at all — the reader is not allowed to see them. ` + claims.NeverNameTheGap

// scanSystemFor is the whole system prompt: the task, the house voice, the
// output language, and the fence rule that makes every message body data.
func scanSystemFor(fence promptfence.Fence, lang string) string {
	return scanSystem + "\n" + promptvoice.Rule + "\n" + promptlang.Rule(lang) + "\n" +
		fence.Rule("account records")
}

// ScanRequest is the one request the scan sends. Exported so the
// certification case issues the request production sends rather than a copy.
//
// The reply schema is built per call. The citation enum is this input's
// message refs, so a fabricated one fails the provider's own validation before
// the reply reaches the parser. With no messages there is nothing to cite and
// the caller does not ask at all.
func ScanRequest(in Input, lang string) model.Request {
	fence := promptfence.New()
	return model.Request{
		System:                scanSystemFor(fence, lang),
		Messages:              []model.Message{{Role: "user", Content: fence.Wrap(refsOf(in).payload(in))}},
		IncludeCompanyContext: true,
		MaxTokens:             ai.ReasoningOutputMaxTokens,
		ResponseSchema:        findingsSchema(in),
		SecretStripper:        ai.NewSecretStripper(),
		Subjects:              scanSubjects(in),
	}
}

// scanSubjects are the account and every message the scan reads.
func scanSubjects(in Input) *model.Subjects {
	about := in.Account.Subjects()
	for _, message := range in.Messages {
		about.Activities = append(about.Activities, message.ID)
	}
	return about
}

func findingsSchema(in Input) json.RawMessage {
	messageIDs := refsOf(in).messages.All()
	kinds := make([]string, 0, len(readKinds))
	for _, kind := range readKinds {
		kinds = append(kinds, string(kind))
	}
	return schema.Must(schema.Object(map[string]schema.Node{
		"findings": schema.Array(schema.Object(map[string]schema.Node{
			"kind":       schema.Enum(kinds...),
			"title":      schema.String(),
			"reason":     schema.String(),
			"message_id": schema.Enum(messageIDs...),
			"quote":      schema.String(),
			"action":     schema.Enum(actionDraftReply, actionNone),
		}, "kind", "title", "reason", "message_id", "quote", "action")),
	}, "findings"))
}

// encodeInput is the input as the model reads it. Marshalling a struct of
// strings, slices and times cannot fail, and a wrapped error here would be
// caught by nothing a caller could act on.
func encodeInput(in Input) string {
	encoded, _ := json.Marshal(in) //nolint:errchkjson // plain fields, cannot fail
	return string(encoded)
}

// LaneError is the lane breaking on an answer: it did not reply, or replied in
// a form the records do not support. Distinct from "no lane wired", which is a
// deployment reading its floor by design, and from a budget deferral, which
// is neither. A caller must not cache a lane failure over a good answer, and
// Cause says what the lane did so the log can, without the finding becoming
// the reader's problem.
type LaneError struct {
	Cause error
}

func (e *LaneError) Error() string { return "account scan lane: " + e.Cause.Error() }

func (e *LaneError) Unwrap() error { return e.Cause }

// Read asks the model and returns the grounded findings. A lane that breaks
// is returned as *LaneError; a deferral (ai.IsDeferral: a budget stop or a
// provider outage) as the typed error the job carrier snoozes on; no lane or
// nothing to read as the deterministic floor.
func Read(
	ctx context.Context, lane Completer, companyID ids.CompanyID, in Input, lang string,
) ([]companiesapi.Company360Suggestion, commonapi.WrittenBy, error) {
	if lane == nil || len(in.Messages) == 0 {
		return nil, commonapi.WrittenByDeterministic, nil
	}
	resp, err := ai.Ask(ctx, lane, ScanRequest(in, lang), func(text string) error {
		_, refused, parseErr := ParseFindings(text, companyID, in, lang)
		if parseErr != nil {
			return parseErr
		}
		if len(refused) > 0 {
			return errors.New(strings.Join(refused, "; "))
		}
		return nil
	})
	if ai.IsDeferral(err) {
		return nil, commonapi.WrittenByDeterministic, err
	}
	// A restricted contact on the account: the floor, not a failed read.
	if errors.Is(err, ai.ErrSubjectRestricted) {
		return nil, commonapi.WrittenByDeterministic, nil
	}
	if err != nil {
		return nil, commonapi.WrittenByDeterministic, &LaneError{Cause: err}
	}
	kept, _, err := ParseFindings(resp.Text, companyID, in, lang)
	if err != nil {
		return nil, commonapi.WrittenByDeterministic, &LaneError{Cause: err}
	}
	return kept, commonapi.WrittenByModel, nil
}

// rawFinding is the reply's shape before anything is checked.
type rawFinding struct {
	Kind      string `json:"kind"`
	Title     string `json:"title"`
	Reason    string `json:"reason"`
	MessageID string `json:"message_id"`
	Quote     string `json:"quote"`
	Action    string `json:"action"`
}

// ParseFindings reads a reply and keeps what the records support.
//
// It returns the findings that ground, and — separately — one sentence per
// finding it refused, in the validator's words. The re-ask sends those back
// to the model; the final read keeps what grounded and drops the rest, so a
// reply that half-fabricated still yields its honest half. An unparseable
// reply, or one with no findings key, is an error: the model did not answer
// the question.
func ParseFindings(
	reply string, companyID ids.CompanyID, in Input, lang string,
) (kept []companiesapi.Company360Suggestion, refused []string, err error) {
	var parsed struct {
		Findings *[]rawFinding `json:"findings"`
	}
	if err := json.Unmarshal([]byte(ai.Unfence(reply)), &parsed); err != nil {
		return nil, nil, fmt.Errorf("parse the scan reply: %w", err)
	}
	if parsed.Findings == nil {
		return nil, nil, errors.New("the reply carries no findings key, so it did not answer the question")
	}
	seen, refs := map[string]bool{}, refsOf(in)
	for i, raw := range *parsed.Findings {
		if len(kept) == maxFindings {
			break
		}
		suggestion, why := ground(raw, companyID, in, refs, langcopy.For(lang))
		if why != "" {
			refused = append(refused, fmt.Sprintf("finding %d: %s", i+1, why))
			continue
		}
		if seen[suggestion.Fingerprint] {
			continue
		}
		seen[suggestion.Fingerprint] = true
		kept = append(kept, suggestion)
	}
	return kept, refused, nil
}

// ground turns one raw finding into a suggestion, or says why it cannot.
func ground(raw rawFinding, companyID ids.CompanyID, in Input, refs scanRefs, said langcopy.Spoken) (companiesapi.Company360Suggestion, string) {
	kind, ok := readKind(raw.Kind)
	if !ok {
		return companiesapi.Company360Suggestion{}, fmt.Sprintf("kind %q is not one the scan raises", clamp(raw.Kind))
	}
	messageID, shown := refs.messages.ID(raw.MessageID)
	message, ok := in.message(messageID)
	if !shown || !ok {
		return companiesapi.Company360Suggestion{}, fmt.Sprintf("message %q was not among the exchanges given", clamp(raw.MessageID))
	}
	if why := standingRefusal(kind, message, in.NoDealAdvice); why != "" {
		return companiesapi.Company360Suggestion{}, why
	}
	if !claims.Quoted(message.Text, raw.Quote) {
		return companiesapi.Company360Suggestion{}, "the quote is not in the message it cites, verbatim"
	}
	title, reason, why := readWording(raw, refs)
	if why != "" {
		return companiesapi.Company360Suggestion{}, why
	}
	quote := claims.CollapseSpace(raw.Quote)
	if why := quoteOutOfBounds(quote, claims.CollapseSpace(message.Text)); why != "" {
		return companiesapi.Company360Suggestion{}, why
	}
	evidence := []commonapi.CompanyBriefEvidence{{
		EntityType: commonapi.CompanyBriefEvidenceEntityTypeActivity,
		EntityId:   openapi_types.UUID(message.ID),
		Name:       nonEmpty(message.Subject),
		Quote:      &quote,
		At:         &message.At,
		Origin:     new(receiptcopy.Origin(said, message.Kind, message.Direction)),
	}}
	by := commonapi.WrittenByModel
	out := companiesapi.Company360Suggestion{
		Kind:        kind,
		Title:       &title,
		Reason:      reason,
		Evidence:    evidence,
		Fingerprint: company360.SuggestionFingerprint(string(kind), companyID.String(), evidence),
		WrittenBy:   &by,
		// The message's own date, like the no-reply rule's: when the words
		// were written, never a deadline the system chose.
		DueAt: &message.At,
	}
	switch raw.Action {
	case actionDraftReply:
		out.Action = company360.NewSuggestionAction(companiesapi.Company360SuggestionActionKindDraftReply)
		out.Action.ActivityId = &evidence[0].EntityId
	}
	return out, ""
}

// readWording returns the finding's title and reason, or why they cannot be shown.
func readWording(raw rawFinding, refs scanRefs) (title, reason, why string) {
	title, reason = strings.TrimSpace(raw.Title), strings.TrimSpace(raw.Reason)
	if title == "" || reason == "" {
		return "", "", "a finding needs both a title and a reason"
	}
	if claims.SpellsRecordID(title) || claims.SpellsRecordID(reason) || refs.namedIn(title) || refs.namedIn(reason) {
		return "", "", "an id appears in the title or the reason; ids belong in message_id only"
	}
	if raw.Action != actionDraftReply && raw.Action != actionAddTask && raw.Action != actionNone {
		return "", "", fmt.Sprintf("action %q is not one the page performs", clamp(raw.Action))
	}
	return title, reason, ""
}

func readKind(name string) (companiesapi.Company360SuggestionKind, bool) {
	for _, kind := range readKinds {
		if string(kind) == name {
			return kind, true
		}
	}
	return "", false
}

// The quote's bounds, as the prompt states them. A quote under the floor is
// too little to check a claim against — one word is in every message — and
// one past the cap is the message itself rather than the words the claim
// rests on. The floor bends for a message shorter than it: the whole of a
// short message is the most that can be quoted.
const (
	quoteFloor = 30
	quoteCap   = 200
)

func quoteOutOfBounds(quote, text string) string {
	length := utf8.RuneCountInString(quote)
	if length > quoteCap {
		return fmt.Sprintf("the quote runs to %d characters; the cap is %d", length, quoteCap)
	}
	if floor := min(quoteFloor, utf8.RuneCountInString(text)); length < floor {
		return fmt.Sprintf("the quote is %d characters; at least %d are needed to check a claim against", length, floor)
	}
	return ""
}

// clamp bounds a model-authored token before it is echoed into a refusal, so
// a reply cannot inflate the message it is refused with.
func clamp(token string) string {
	const at = 60
	if len(token) <= at {
		return token
	}
	return token[:at] + "…"
}

func nonEmpty(v string) *string {
	if v == "" {
		return nil
	}
	return &v
}
