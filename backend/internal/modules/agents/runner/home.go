// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package runner

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/margince/margince/backend/internal/shared/homereview"
	"github.com/margince/margince/backend/internal/shared/ports/mcp"
	"github.com/margince/margince/backend/internal/shared/ports/model"
)

// ErrHomeCorrectionUnavailable leaves an earlier checked draft available to the scheduler.
var ErrHomeCorrectionUnavailable = errors.New("the provider could not correct the Home review")

// HomeInputLimit bounds each turn without silently dropping commitments.
const HomeInputLimit = 24576

// HomeInputBytes bounds the text the router reserves before a paid turn.
const HomeInputBytes = HomeInputLimit * estimatedBytesPerToken

// HomeBilledInput is the most input a review of steps calls can be billed:
// each call at HomeInputLimit's byte bound, counted at billedBytesPerToken.
func HomeBilledInput(steps int) int {
	return HomeInputBytes / billedBytesPerToken * steps
}

// HomeOutputFloor is the least output a review is admitted with. Every whole
// day measured on a frontier model was written within it, except on a model
// cheap enough to be given the spec's whole budget.
const HomeOutputFloor = 13000

// storedNameRule keeps every goal that writes about records on one spelling:
// a message may sign with a longer or shorter name than the record holds.
const storedNameRule = "Name a contact, lead or company only by the name in its fact, never by a spelling from a message."

// HomeReviewSpec leaves room to correct the answer after a record read. Its output
// budget holds the longest whole day measured on any model. Admission lowers it
// per installation to keep the worst case under the review's cost ceiling.
func HomeReviewSpec() AgentSpec {
	return AgentSpec{Name: "home_review", Budget: Budget{MaxSteps: 3, MaxOutputTokens: 49_152}, Goal: `Plan this seller's day in local time. Reconsider the entire order on updates. Partial means some records may be missing. Answer directly unless a record could change who acts, what is owed or when. In that case use one r label to read the decisive record, then answer.

Reconstruct each open decision before ranking. Connect mail, tasks, meeting recaps and deals by evidence. Read the endings as well as the latest message. Who asked whom for what? What was actually promised, delivered, declined or postponed? A reply settles only the item it answers. SENT to the right recipient with the deliverable, or confirmation of receipt, settles it. BOUNCED and NOT SENT do not. Keep fulfilled tasks routine. Never resend. Never use [already replied] to justify action. Cite the original promise for a separate deliverable.
Document labels (d) cannot be read or cited. A nonempty signed_on confirms that copy only. Never chase a verified signature or a superseded draft. Empty dates mean unknown. Filenames and replacement links prove neither completion nor a request. Keep explicit requests for other copies or addenda open until settled.
Use real senders and recipients. A forward, copy, NOTE, invitation, automatic reply, contact link or asks_nothing proves no buyer request. Never assume attendance, approval, signature, delivery or a win. A plan whose date passed needs its outcome checked before acting. Respect dismissals across records until new evidence changes the decision.

Rank each deliverable once. LinkedWork maps deals and leads to their visible tasks and messages. Compare them before deciding. Put the action on the task or direct message, keep the deal routine with a factual update. Never repeat the action in different words. Keep separate recipients, deliverables and dependencies separate. PriorOrder is context, never binding.
1. Buyer deadlines and personal promises due today, earliest first. A date without time means end of day. Age, forecast and task titles alone create no urgency.
2. Buyer acceptance, unanswered offers where agreement starts work, then active buyer requests. Check unresolved timing even after acceptance. A buyer's changed requirements outrank a partner's proposal. A partner's proposal that conflicts with the buyer needs its own check before committing, separate from the buyer reply.
3. Other explicit personal deliveries, including undated promises. Use act. A task or due date alone proves no promise. Keep internal chores and stale reminders routine unless an explicit commitment or current request supports them.
4. Teammates needing help, then overdue follow-ups on the reader's deals before undated decisions. Advice requested by teammates comes after the reader's buyer commitments and open offers. A colleague's deadline belongs to them. Never chase their buyer or close their task. For deal_owner or both, check an unresolved colleague follow-up. For account_owner or viewer require a personal commitment, direct request or concrete dependency.

Write in the reader's language throughout, including headings and questions. Omit personal details, including health and family. Quote only the business request or refusal verbatim for deal_quote. Use native spelling, including Vietnamese tone marks and German umlauts (Rückruf, not Rueckruf). Use du in German. In prose use local dates like 2 Dec 2026. The review field uses YYYY-MM-DD. ` + storedNameRule + ` No addresses, IDs, scoring labels or stock advice. For act/check, why starts with a verb, name and decision (72 characters), then a newline and one or two sentences. In 400 characters connect a specific fact to why it matters now. For check, say what the answer lets the seller decide. Give the actual question or deliverable, recipient and known deadline. Check authority before commitments. For an unanswered offer include sent date, no visible reply and the buyer's choice. For +1 name only the known recipient and start line two with reply to both on the original thread. Never print +1.
Internal check format in the reader's language: Ask [full name] about [decision]\n\"Did you [specific question]?\" [reason with task owner and due date]. Ask for the missing outcome before contacting a customer. When work is blocked, name the missing input and the decision its answer unlocks. If a planned step has no recorded outcome, establish whether to resume or pause.
Give every deal its own brief. Cite the single decisive source, the same one for the same work, never labels in prose. Cite the relevant entry's r label in evidence when available, the open task for an assignee check. For each deal the reader owns, recommend the next move or explain why waiting makes sense. If progress depended on a step whose date passed without a recorded outcome, use check: identify what to verify, with whom and which choice follows. For quiet work give one concrete sentence about buyer progress, blocker or agreed trigger (240 characters max). Avoid speculation, repetition, ownership labels and passive monitoring. Omit unused keys.
` + leadInstructions + `
` + HomeDecisionRules}
}

// HomeDecisionRules keeps both review paths aligned with the validator.
const HomeDecisionRules = `Return first and decisions. Never skip an obligation, even if administrative. Give each f label once in priority order. Set first to the leading act or check label, empty if nothing merits emphasis. Use act for direct work you owe or an offer ready for a buyer. Use check for any prerequisite you must verify with a colleague or outside partner, even when urgent. Use routine for ordinary work and all quiet or dismissed deals, skip for resolved non-deal items, unknown for gaps. Obligations require act, check or routine unless paused.
A future waiting_until requires wait with review equal to that date (YYYY-MM-DD), unless a personal deadline comes sooner. Then act or check the conflict. Never lead with wait. Omit review otherwise.`

const leadInstructions = `For each lead give lead_intent. Read who is offering what to whom. buyer_evidence is an inbound excerpt, including pitches, not proof of intent. buyer means they seek our product or services. vendor means they sell to us, including agencies offering capacity. recruitment covers applicants and hiring pitches. spam covers junk and link requests. prospect means our outreach without demonstrated buying intent. non_sales means a clear purpose outside selling, including invitations to participate or collaborate. Explain their role and purpose. Use routine without sales outreach unless we owe something. A booking alone proves no purchase intent. A separate explicit purchase request takes precedence regardless of profession. Use unclear for ambiguous, withheld or automatic messages. A job title, stage, our own proposal, a repeated pitch or a quoted message cannot establish buying intent.
Only set suggest_deal=true for a buyer with a specific live project, scope, pricing request or procurement step in buyer_evidence. Include deal_quote, a short exact passage of at least eight characters from that field in the original language showing their request. State the concrete need and next step in why. Otherwise omit suggest_deal. For commercial engagement include deal_quote with at least eight exact characters showing the need in this lead’s buyer_evidence or entries. Use opt_out or declined with skip only if buyer_evidence 1 consists entirely of a short refusal. Quote it in deal_quote (8+ characters). For an opt-out with additional text use routine and unclear, respect the refusal and do not suggest outreach. Keep separate requests visible. Never claim a deal was created. Omit these fields on non-leads.
For every lead, even skip, set lead_engagement: commercial for a stated need, networking for social contact, rejection for a refusal, colleague for another seller's relationship, irrelevant for unrelated history, uncertain for insufficient evidence. Give what_happened (who spoke and when), why (what the evidence means), and next_step (one concrete action or no action) in the reader's language, together under 360 characters. Attribute a colleague only when named in this lead's evidence. For history_only, give a short dated event and a business fact. For a requested later contact wait until its date, then follow up. After a refusal reopen only on a new buyer request. Never suggest outreach after an opt-out. No vague invitations to check in. For history_only use routine or skip, never suggest a deal or imply urgency from a title, old note or meeting. Use colleague only if another seller handles this request and the reader owes nothing. Name the seller and signal and leave it with them. A note author may be recording someone else's meeting. Classify by content, never authorship. Summarize the request once. Use the assigned task's specific question. Never manufacture an inquiry or suggest generic outreach. Translate foreign requests instead of quoting them in why. Keep deal_quote in the original language. Skip vendor pitches, spam, recruitment and automatic replies unless a personal obligation still needs attention. Check failed delivery addresses before resending. For a buyer already answered, respect any agreed wait. Do not invent a later date. When our last mail to a lead has no visible reply, we owe nothing: wait with a follow-up date in the first week, and after it use check at most, to read the thread before following up. Avoid relative dates. Always keep separate tasks and promises.
`

var leadFields = `"what_happened":{"type":"string"},"next_step":{"type":"string"},"lead_engagement":{"type":"string","enum":["` + strings.Join(homereview.LeadEngagements(), `","`) + `"]},"lead_intent":{"type":"string","enum":["` + strings.Join(homereview.LeadIntents(), `","`) + `"]},"suggest_deal":{"type":"boolean"},"deal_quote":{"type":"string"},`

var homeFinal = `{"type":"object","properties":{"first":{"type":"string"},"decisions":{"type":"array","items":{"type":"object","properties":{"id":{"type":"string"},"action":{"type":"string","enum":["act","routine","wait","check","skip","unknown"]},"why":{"type":"string"},"review":{"type":"string"},` + leadFields + `"evidence":{"type":"string"}},"required":["id","action","why"],"additionalProperties":false}}},"required":["first","decisions"],"additionalProperties":false}`

// HomeReviewActions is the action enum the Home final schema enforces.
func HomeReviewActions() ([]string, error) {
	var schema struct {
		Properties struct {
			Decisions struct {
				Items struct {
					Properties struct {
						Action struct {
							Enum []string `json:"enum"`
						} `json:"action"`
					} `json:"properties"`
				} `json:"items"`
			} `json:"decisions"`
		} `json:"properties"`
	}
	if err := json.Unmarshal([]byte(homeFinal), &schema); err != nil {
		return nil, fmt.Errorf("runner: read the Home final schema: %w", err)
	}
	return schema.Properties.Decisions.Items.Properties.Action.Enum, nil
}

func (w *window) homeProtocol(offered []mcp.ToolSpec, language, final string) {
	specs := append([]mcp.ToolSpec(nil), offered...)
	for i := range specs {
		specs[i].InputSchema = json.RawMessage(`{"type":"object","properties":{"record_type":{"type":"string","enum":["contact","activity","company","lead","deal"]},"id":{"type":"string","description":"r label from portfolio"}},"required":["record_type","id"],"additionalProperties":false}`)
	}
	w.system = protocolPrompt(specs, w.fence, language, "include first and decisions as specified by the goal")
	w.schema = schemaWithFinal(specs, final)
}

// A read consumes reasoning tokens too. Protect half the admitted budget for
// the answer, and skip optional reads when another useful turn cannot fit.
func (b Budget) homeTurn(step, remaining int) (int, int) {
	reserve := max(HomeOutputFloor, b.MaxOutputTokens/2)
	// A two-turn review can spend slightly less on its read or first draft.
	if step == 1 && b.MaxSteps == 2 && remaining-reserve >= HomeOutputFloor/2 {
		return step, remaining - reserve
	}
	if step >= b.MaxSteps || remaining-reserve < HomeOutputFloor {
		return b.MaxSteps, remaining
	}
	// The first answer can still be refused. Keep the remaining turn
	// and its tokens for a correction even when the read was cheap.
	if step > 1 {
		return b.MaxSteps, remaining - reserve
	}
	return step, remaining - reserve
}

func (job Job) request(ctx context.Context, w *window, maxTokens, limit, steps int) (model.Request, error) {
	if job.Home == nil {
		return w.asRequest(maxTokens, limit), nil
	}
	if err := job.Home.Check(ctx); err != nil {
		return model.Request{}, err
	}
	if steps == job.Budget.withDefaults().MaxSteps && (!w.finalOnly || job.correcting()) {
		w.finalOnly = true
		w.schema = schemaWithFinal(nil, job.homeSchema())
		instruction := "Return final now. No further tool calls."
		if job.correcting() {
			instruction = job.HomeDraft.Correction()
		}
		w.msgs = append(w.msgs, model.Message{Role: roleUser, Content: instruction})
	}
	if limit <= 0 {
		limit = MinimumPromptWindow
	}
	if requestTokens(w.system, w.schema, w.msgs) > min(limit, HomeInputLimit) {
		return model.Request{}, errors.New("the whole Home review no longer fits")
	}
	req := w.asRequest(maxTokens, limit)
	req.Subjects = job.Home.Subjects()
	return req, nil
}

// The review validator uses fixed instructions and verified fact labels.
// The JSON decoder can quote arbitrary private text from an unknown field.
type homeValidationError struct{ error }

func homeFailureCause(err error) error {
	if validation, ok := errors.AsType[homeValidationError](err); ok {
		return validation.error
	}
	return errors.New("expected a complete Home answer in the requested JSON format")
}

func (job Job) final(e stepEnvelope) (modelStep, error) {
	if job.Home == nil {
		return finalStep(e)
	}

	if e.Args != nil {
		return modelStep{}, errors.New("final cannot include arguments")
	}
	draft := job.HomeDraft
	if draft == nil {
		draft = new(homereview.Draft)
	}
	merged, err := draft.Submit(job.Home, e.Final)
	if err != nil {
		return modelStep{}, homeValidationError{err}
	}
	return modelStep{Final: merged}, nil
}

func (job Job) resolveRecord(step modelStep, steps int) (modelStep, error) {
	if steps >= job.Budget.MaxSteps || step.Tool != "read_record" {
		return modelStep{}, errors.New("return a final assessment")
	}
	var args map[string]string
	if json.Unmarshal(step.Args, &args) != nil || len(args) != 2 || args["record_type"] == "" {
		return modelStep{}, errors.New("expected a record reference")
	}
	id, ok := job.Home.Record(args["id"])
	if !ok {
		return modelStep{}, errors.New("unknown record label")
	}
	if err := job.Home.Include(args["record_type"], id); err != nil {
		return modelStep{}, err
	}
	args["id"] = id
	encoded, err := json.Marshal(args)
	step.Args = encoded
	return step, err
}

// VerifyHomeReads replays only the record reads, including links learned in an earlier turn.
func (r *Runner) VerifyHomeReads(ctx context.Context, job Job, reads []homereview.ReadProof) bool {
	if len(reads) == 0 || len(reads) > homereview.MaxReadProofs || len(reads) >= job.Budget.MaxSteps || job.Home == nil {
		return false
	}
	for i, read := range reads {
		if !job.Home.AdmitReplay(read.Ref) {
			return false
		}
		args, err := json.Marshal(map[string]string{"id": read.Ref, "record_type": read.Kind})
		if err != nil {
			return false
		}
		step, err := job.resolveRecord(modelStep{Tool: "read_record", Args: args}, i+1)
		if err != nil || job.Home.Check(ctx) != nil {
			return false
		}
		out, err := r.invokePermitted(ctx, job, step.Tool, step.Args)
		if err != nil || len(out) > 16000 {
			return false
		}
		job.Home.Observation(step.Args, out)
		if !slices.Equal(job.Home.Reads, reads[:i+1]) {
			return false
		}
	}
	return job.Home.Check(ctx) == nil
}

// HomeAnswerSchema keeps direct reviews and the agent's final step on the same wire format.
func HomeAnswerSchema(hasLeads bool) string {
	if hasLeads {
		return homeFinal
	}
	return strings.Replace(homeFinal, leadFields, "", 1)
}

func (job Job) homeSchema() string {
	schema := HomeAnswerSchema(job.Home.HasLeads())
	if !job.correcting() {
		return schema
	}
	// The same prompt prefix describes the whole day. Constrain the provider too
	// so it need not spend output on decisions the server will refuse to replace.
	labels := strings.Join(job.HomeDraft.Labels(), `","`)
	return strings.Replace(schema, `"id":{"type":"string"}`, `"id":{"type":"string","enum":["`+labels+`"]}`, 1)
}

func refuseHomeRead(acc Result, win *window, step modelStep, meta Meta, resp model.Response) Result {
	const missing = "Record unavailable. Treat it as unknown."
	acc.Steps = append(acc.Steps, observeRefusal(win, step, missing, errors.New("record unavailable"), meta, resp))
	return acc
}

func (job Job) correcting() bool {
	return job.Home != nil && job.HomeDraft != nil && job.HomeDraft.Pending()
}

func (job Job) homeBudget(b Budget, turn, remaining int) (int, int) {
	if !job.correcting() {
		return b.homeTurn(turn, remaining)
	}
	// A patch has no tools. Bound its output by the missing rows, reserving
	// reasoning room, without reducing the allowance for a wholly missing day.
	n := job.HomeDraft.Count()
	if job.HomeDraft.HasAccepted() {
		remaining = min(remaining, 2048+512*n)
	}
	return b.MaxSteps, remaining
}

type reviewTurn struct{ correction, allTokens bool }

// A readable draft gets one correction. A clipped or malformed first
// response has no decisions the server can safely isolate.
//
//nolint:cyclop // splitting it moves the certified morning_brief check hash
func (job Job) reviewReply(win *window, meta Meta, acc Result, resp model.Response, err error, turn reviewTurn) string {
	stop := ""
	if err != nil {
		if meta.Reject != nil {
			meta.Reject()
		}
		budget := job.Budget.withDefaults()
		// Reads have their own trace steps. Count only answer attempts here.
		last := turn.correction || acc.StepsUsed-len(acc.Steps) >= 2 ||
			acc.StepsUsed >= budget.MaxSteps || acc.OutputTokens >= budget.MaxOutputTokens
		switch {
		case resp.FinishReason == model.FinishReasonLength && (last || turn.allTokens):
			stop = reasonOutputTokenBudgetExhausted
		case last:
			stop = reasonInvalidHomeReview
		case job.correcting():
		// The next request carries the named corrections and a restricted schema.
		case resp.FinishReason == model.FinishReasonLength:
			win.observeThen(outputValidatorSource, "The answer was cut off.", "Return a shorter final assessment.")
		default:
			win.observeThen(outputValidatorSource, homeFailureCause(err).Error(), "Return ONLY the step JSON.")
		}
	}
	if job.HomeDraft != nil && meta.RecordValidation != nil {
		outcome := "requested"
		if stop != "" {
			outcome = "gave_up"
		}
		meta.RecordValidation(acc.StepsUsed, job.HomeDraft.Events(err, outcome))
	}
	return stop
}

func (job Job) reviewFailure(meta Meta, turn int, err error) error {
	if !job.correcting() {
		return fmt.Errorf("review provider: %w", err)
	}
	if meta.RecordValidation != nil {
		meta.RecordValidation(turn, job.HomeDraft.Unanswered(job.Home))
	}
	return fmt.Errorf("%w: %w", ErrHomeCorrectionUnavailable, err)
}
