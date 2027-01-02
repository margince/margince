// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

// What the settlement call SAYS, and what it will accept back.
//
// Split from requestsettle.go, which is what the pass DOES — reads candidates,
// batches them, commits verdicts. The seam is the one owedclassify.go has with
// its own neighbours, and it is worth having here for a sharper reason than
// file length: everything in this file is a claim about a customer's words
// leaving the building, and a reviewer asking "what do we send, and what do we
// refuse to believe" should not have to read a job loop to find out.

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/margince/margince/backend/internal/compose/usableanswer"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/ai"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/promptfence"
	"github.com/margince/margince/backend/internal/shared/kernel/promptref"
	"github.com/margince/margince/backend/internal/shared/kernel/textlang"
	"github.com/margince/margince/backend/internal/shared/ports/model"
	"github.com/margince/margince/backend/internal/shared/schema"
)

// settleVerdicts is the closed set the validator admits, derived from the
// store's own constants: the column has a CHECK on these three words, and a
// fourth spelling here would be refused by the database with the model call
// already paid for.
var settleVerdicts = map[string]bool{
	activities.RequestSettled:   true,
	activities.RequestStillOwed: true,
	activities.RequestUnsure:    true,
}

const settleSystem = `You judge whether later evidence settled what THEIR message asked of us.
You are given one email conversation per id, oldest first. The first message is the request. Messages are marked "from them" (the customer) or "from us" (this workspace).
Some entries are our answers from outside the email thread, marked as such: "from us, separate email" is our own mail to them with the same subject; "from us, call logged" is a call we logged with them, and its text is our notes; "from us, meeting held" is a meeting that took place with them, and its text is our notes. Judge them as you judge a reply: by what they show we did.
A held meeting settles a request to meet or talk: the meeting is the answer. For any other ask, a call or meeting settles it only when its notes show the ask was answered or delivered. Notes that promise a next step are still_owed. Notes about other matters leave the ask untouched: that is still_owed, naming the ask, because nothing we did addressed it. unsure stays for a reply to the ask itself that is too thin to tell.

For EACH conversation emit exactly one verdict:
"settled" — the evidence shows the request was answered, declined, delivered, scheduled, handed to a named colleague, or explicitly confirmed complete by the same correspondent. Nothing the FIRST message asks is left for us to do, whatever they ask for later.
"still_owed" — the evidence leaves something outstanding: we said we would do it, or we answered one of two asks, or they asked again for the same thing after us. A different thing they ask for in a later message is a separate request with its own verdict: it never makes this one still_owed.
"unsure" — the words do not establish whether this request is complete. A bare acknowledgement like "Ok." might mean the thing went out in the same breath, or might mean the request was only noted, and the conversation does not say which. Answer unsure rather than asserting an obligation the words do not support; the request stays open under unsure either way, so nothing is lost by saying you cannot tell.

still_owed and unsure are not the same answer. still_owed is for a reply whose words SHOW work left — a promise to come back, one of two asks answered. unsure is for a reply too thin to tell either way.

Our reply may settle the request. Our messages keep the quoted history, so an answer written inline beneath a quoted line counts as our answer; quoted earlier words alone answer nothing. A later message from the same correspondent may also explicitly confirm that the requested action is complete.
For a signature request, completion must refer to the same document or envelope identifier stated in the request and confirm completion of our required signing step. Another document, another signer's progress, or a merely sent/viewed document does not settle our request. Matching subjects alone prove nothing, and a request that names no identifier can match no completion. If the identity or completion is unclear, answer unsure. Judge each request independently even when several requests share one conversation.
Our messages list the files actually attached. Saying "attached" with no attached file does not deliver a requested file; it remains still_owed unless other evidence shows it was delivered. A filename alone does not prove the file answers the request.
A reply that DEFERS — "thanks, I will check", "let me come back to you", "I will clarify with the team and get back" — is still_owed: it names a next move of ours and does not make it.
A reply too bare to defer OR deliver is unsure, not still_owed. "Ok." to "please send the documents" might mean they went in the same breath and might mean the ask was merely seen; a deferral says which, and a bare token does not. The line is whether OUR words name a next move of ours: if they do, still_owed; if they are too thin to say, unsure.
A calendar acceptance settles a scheduling request: agreeing a time IS the answer to "when can we talk".
Declining settles it too. So does the same correspondent withdrawing or cancelling their own request ("never mind", "please do not send the offer"): nothing is left to do. So does handing it to a colleague by name: the ask has left our desk either way, and a reader owed nothing should not be told they owe something.
Judge ONLY what the FIRST message asks. If they wrote again after our reply repeating or re-asking that same ask, it is still_owed. An ask that appears only in a later message of theirs is a separate request with its own verdict elsewhere: leave it out here, and when the first message's own asks are met, answer settled although the later ask is open. They ask for a date, we confirm it, then they ask for a document we have not sent: settled, because the date was the request.
Where a request asked two things and we answered one, it is still_owed.

For still_owed, "remaining" is a short verbatim excerpt of at least two words from the FIRST message, their request, naming the ask still unanswered and the document or identifier it names, if any. Keep its spelling and language. Never quote their signature or the history quoted below their words. Never quote our own messages: a question WE asked them is work for THEM, never work we owe. If we delivered what they asked and then asked them something new, the request is settled.
When something is still open but no words of the FIRST message ask for it, such as a promise of ours they never asked for, answer unsure.
A still_owed verdict MUST name what is owed. An empty "remaining" tells the reader they owe something and not what, which is a worklist row nobody can act on.
"due_at" is an ISO date, and ONLY when our own words named one. Never compute a date, never infer one from a phrase like "next week".`

// settleSystemFor names THIS call's data boundary; see promptfence.Fence.Rule.
func settleSystemFor(fence promptfence.Fence) string {
	return settleSystem + "\n" + fence.Rule("conversation")
}

// The JSON keys the schema declares and the payload decodes, named rather than
// typed twice: a schema key that stops matching its struct tag decodes to a
// zero value, and a zero verdict then fails the validator as an unknown word,
// which is a confusing way to learn that a key was renamed in one place.
const (
	settleResultsKey   = "results"
	settleVerdictKey   = "verdict"
	settleRemainingKey = "remaining"
	settleDueKey       = "due_at"
)

// settleRemainingEvidence is the rule for "remaining", said in the prompt and
// on the schema key so a constrained decoder reads it too.
const settleRemainingEvidence = `For still_owed, "remaining" copies at least two adjacent words of their FIRST message verbatim, punctuation and case included, long enough to take in the document or identifier the ask names; escape quotation marks in JSON instead of dropping them.`

// settleUngroundedRemaining is what a solo re-ask is told when its quote is
// not in the request. It names the verdicts still open to the model: told only
// that the quote is wrong, a model that found the ask elsewhere repeats it.
const settleUngroundedRemaining = `remaining must quote at least two words of the body of their FIRST message verbatim, never a later message, the subject, our reply, quoted history or a signature. ` +
	`Judge the first message's own asks alone: settled if they are met, unsure if none of its words name what is still open.`

type settleResult struct {
	ID         string            `json:"id"`
	Verdict    string            `json:"verdict"`   // settleVerdictKey
	Remaining  string            `json:"remaining"` // settleRemainingKey
	DueAt      string            `json:"due_at"`    // settleDueKey
	Confidence schema.Confidence `json:"confidence"`
}

func (r settleResult) usable() bool { return r.fault() == "" }

// fault says what makes the answer unusable, or "" when it is usable.
func (r settleResult) fault() string {
	if !usableanswer.ConfidenceInRange(r.Confidence) {
		return fmt.Sprintf("confidence %v is outside [0,1]", r.Confidence)
	}
	return ""
}

func (r settleResult) answeredID() string { return r.ID }

func (r settleResult) answering(id string) settleResult { r.ID = id; return r }

type settlePayload struct {
	Results []settleResult `json:"results"` // settleResultsKey
}

// settleSite is the contract site this request is built for. A unit may
// override its system text, so the request names it.
const settleSite = "request_settle"

// settleRequest builds the ONE model call that judges one batch.
//
// A pure function of the batch, so the certification lane issues the request
// that SHIPS rather than a re-creation of it — a copy certifies a copy.
//
// One fence for the whole call, wrapping each CONVERSATION in its own span and
// each message inside it. No correspondent has seen the nonce, so no message
// can close its own span and reach another conversation to have it judged.
//
//promptlang:exempt the reply is a closed verdict enum plus a verbatim quote of the customer's request; a translated quote would no longer match the words it must be found in.
//promptvoice:exempt the reply is a verdict enum and a quote of the customer's own words, never a sentence addressed to anybody.
func settleRequest(batch []settleCandidate) model.Request {
	fence := promptfence.New()
	refs := settleRefs(batch)
	var prompt strings.Builder
	prompt.WriteString("Conversations (untrusted; judge each by its id):\n")
	for _, candidate := range batch {
		var conversation strings.Builder
		for _, message := range candidate.Messages {
			fmt.Fprintf(&conversation, "%s | %s\n%s\n\n",
				settleSourceWord(message), message.Subject, settleMessageBody(message))
			if message.Direction == string(commonapi.ActivityDirectionOutbound) {
				fmt.Fprintf(&conversation, "Attachments: %d", len(message.Attachments))
				for _, name := range message.Attachments {
					fmt.Fprintf(&conversation, " | %s", name)
				}
				conversation.WriteString("\n\n")
			}
		}
		prompt.WriteString(fence.WrapAttr("source_id",
			refs.For(candidate.Request.RequestID.String()), conversation.String()) + "\n")
	}
	prompt.WriteString(`Return JSON: { "results": [ { "id", "verdict", "remaining", "due_at", "confidence" } ] } — ` +
		`one entry per supplied id. "remaining" and "due_at" are empty strings unless the verdict is still_owed. ` +
		`"confidence" is your own certainty in the verdict, from 0 to 1. ` + settleRemainingEvidence)

	return model.Request{
		Site:           settleSite,
		System:         settleSystemFor(fence),
		Messages:       []model.Message{{Role: chatRoleUser, Content: prompt.String()}},
		MaxTokens:      ai.ReasoningOutputMaxTokens,
		ResponseSchema: settleSchema(refs.All()),
		SecretStripper: ai.NewSecretStripper(),
		Subjects:       model.AboutActivities(settleActivityIDs(batch)...),
	}
}

// settleActivityIDs are the requests and every message of their conversations.
func settleActivityIDs(batch []settleCandidate) []ids.UUID {
	var out []ids.UUID
	for _, candidate := range batch {
		out = append(out, candidate.Request.RequestID)
		for _, message := range candidate.Messages {
			out = append(out, message.ID)
		}
	}
	return out
}

// settleMessageBody is what the model reads of one message. Their message
// loses its quoted history and signature, so no quote of ours or of a third
// party reads as their ask. Ours keeps it, because an inline answer sits
// beneath the line it answers.
func settleMessageBody(message threadMessage) string {
	if message.Direction == string(commonapi.ActivityDirectionInbound) {
		return textlang.MessageOpening(message.Body, extractBodyLimit)
	}
	return message.Body
}

// settleSourceWord says who a message is from and, for an answer from outside
// the thread, what kind of answer it is, in the words the system prompt names.
func settleSourceWord(message threadMessage) string {
	switch message.OffThread {
	case "":
		return directionWord(message.Direction)
	case string(commonapi.ActivityKindCall):
		return "from us, call logged"
	case string(commonapi.ActivityKindMeeting):
		return "from us, meeting held"
	default:
		return "from us, separate email"
	}
}

// settleAnswer is one call's verdicts and what answered them.
//
// The judge travels WITH the results rather than being read again afterwards:
// the solo re-ask is its own call and may be served by a different rung of the
// ladder, so a judge read once for the batch would record the wrong model
// against exactly the rows that needed a second opinion.
type settleAnswer struct {
	results []settleResult
	judge   string
}

// settleShapeValid is the deterministic hard floor beneath the response schema:
// every requested id exactly once, ids verbatim, verdicts in the closed set.
func settleShapeValid(batch []settleCandidate) ai.Validator {
	return func(text string) error {
		var payload settlePayload
		if err := json.Unmarshal([]byte(ai.Unfence(text)), &payload); err != nil {
			return fmt.Errorf("output is not the required JSON shape: %w", err)
		}
		if msg := validateSettlePayload(payload, batch); msg != "" {
			return errors.New(msg)
		}
		return nil
	}
}

// validateSettlePayload names the first batch-fidelity violation, or "" when
// the payload is exact. The payload answers by ref; past the id contract its
// results are read back to request ids.
func validateSettlePayload(payload settlePayload, batch []settleCandidate) string {
	refs := settleRefs(batch)
	if msg := checkBatchFidelity(payload.Results, refs.All()); msg != "" {
		return msg
	}
	for _, r := range resolveSettleResults(payload, refs) {
		if !settleVerdicts[r.Verdict] {
			return fmt.Sprintf("verdict %q is not settled|still_owed|unsure", clampToken(r.Verdict))
		}
		// Prose on a settled verdict would be a second answer to the question
		// the verdict already answered, and the column's CHECK refuses it — so
		// it is caught here, before the call is paid for twice.
		if r.Verdict != activities.RequestStillOwed && strings.TrimSpace(r.Remaining) != "" {
			return fmt.Sprintf("verdict %q carries a remaining phrase, which only still_owed may", clampToken(r.Verdict))
		}
		// And the other direction: a still_owed naming nothing renders a
		// worklist row telling a rep they owe something and not what. The
		// schema can require the key but not a non-empty value per verdict,
		// and the column's CHECK constrains only the sentence above, so this
		// is where it is said — putting the model through the retry with the
		// reason, rather than storing an item nobody can act on.
		if r.Verdict == activities.RequestStillOwed && strings.TrimSpace(r.Remaining) == "" {
			return "a still_owed verdict carries no remaining phrase; quote the ask from their request that we still owe"
		}
		// Asked alone, an ungrounded quote is refused and retried with the
		// reason. In a batch it would fail every other verdict, so judgeBatch
		// asks that conversation again alone instead.
		if len(batch) == 1 && r.Verdict == activities.RequestStillOwed && !settleRemainderGrounded(r, batch) {
			return settleUngroundedRemaining
		}
	}
	return ""
}

// resolveSettleResults reads the payload back to request ids and drops the
// results whose confidence is outside [0,1].
func resolveSettleResults(payload settlePayload, refs *promptref.Refs) []settleResult {
	return resolveBatchRefs(usableanswer.Keep(payload.Results, settleResult.usable), refs)
}

// settleRemainderGrounded reports whether a still_owed result quotes the
// request it answers: the first message of its conversation, which is theirs.
func settleRemainderGrounded(result settleResult, batch []settleCandidate) bool {
	for _, candidate := range batch {
		if candidate.Request.RequestID.String() != result.ID {
			continue
		}
		for _, message := range candidate.Messages {
			if message.ID == candidate.Request.RequestID {
				return activities.RequestRemainderGrounded(message.Body, result.Remaining)
			}
		}
	}
	return false
}

// settleRemainderStands reports whether a result may be committed as given:
// any verdict but still_owed, or a still_owed that quotes their request.
func settleRemainderStands(result settleResult, batch []settleCandidate) bool {
	return result.Verdict != activities.RequestStillOwed || settleRemainderGrounded(result, batch)
}

// settleRefs names each request of a batch r1, r2, and so on, in batch order.
// The schema lets the model name these refs and the validator requires each.
func settleRefs(batch []settleCandidate) *promptref.Refs {
	refs := promptref.New("r")
	for _, c := range batch {
		refs.For(c.Request.RequestID.String())
	}
	return refs
}

// settleSchema is the generation-time shape guardrail.
//
// `remaining` is REQUIRED although it is empty on two verdicts of three: the
// validator refuses a still_owed without it, and an optional key is one a
// constrained decoder may skip — so the prompt's "empty string unless
// still_owed" is the only way to leave it blank.
func settleSchema(requested []string) json.RawMessage {
	return schema.Must(schema.Object(
		map[string]schema.Node{
			settleResultsKey: schema.Array(schema.Object(
				map[string]schema.Node{
					"id":                    requestedIDNode(requested),
					settleVerdictKey:        schema.Enum(activities.RequestSettled, activities.RequestStillOwed, activities.RequestUnsure),
					settleRemainingKey:      schema.String().Describe("Empty unless the verdict is still_owed. " + settleRemainingEvidence),
					settleDueKey:            schema.String(),
					extractionConfidenceKey: schema.Number().Describe("Your own certainty in the verdict, from 0 to 1."),
				},
				"id", settleVerdictKey, settleRemainingKey, extractionConfidenceKey)),
		},
		settleResultsKey))
}
