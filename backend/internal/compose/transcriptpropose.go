// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

// Reading one meeting transcript for the next steps in it. A proposal here is
// always "somebody said they would do this", never a conclusion about the
// account. It cites the lines it was read from. The commitment rule
// decides between a task, a proposal and a customer's claim. It has
// signalextract.go's shape: fenced prompt, pure builder, validator first.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/margince/margince/backend/internal/compose/commitmentparty"
	"github.com/margince/margince/backend/internal/compose/meetingprofile"
	"github.com/margince/margince/backend/internal/compose/promiseband"
	"github.com/margince/margince/backend/internal/compose/transcriptsummary"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/ai"
	"github.com/margince/margince/backend/internal/modules/approvals"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/promptfence"
	"github.com/margince/margince/backend/internal/shared/kernel/promptlang"
	"github.com/margince/margince/backend/internal/shared/kernel/textcut"
	"github.com/margince/margince/backend/internal/shared/ports/model"
	"github.com/margince/margince/backend/internal/shared/schema"
)

const (
	// maxTranscriptProposals caps one reading's yield: eight next steps from
	// one meeting are a summary, not a reading.
	maxTranscriptProposals = 5
	// maxProposedSummary and maxProposedOwner bound the two free-text fields
	// of a reply, model output a counterparty may steer into a reviewer's inbox.
	maxProposedSummary = 200
	maxProposedOwner   = 80
)

const transcriptSystem = `You read one meeting or call transcript and report the NEXT STEPS and COMMITMENTS
it states — a specific thing a named party said they would do. Report one only when the
transcript SAYS it: "I'll send the pricing by Friday", "we'll get you the security review".
A stated tentative next step such as "I will try to follow up" is still a reading: include it
with confidence between 0.3 and 0.69, preserve its tentative wording, and leave an unstated date empty.
` + commitmentOfferInstruction + `
If a name matches several participants, keep the stated next step but leave promiser_ref empty.
Firm commitments take priority within the proposal limit; include tentative readings only in remaining slots.
Report nothing for topics discussed without any stated next step, for things you are inferring
rather than reading, and for anything about what the DEAL should do — a transcript records
what was said, not what should happen to the account. Cite the line numbers the
commitment is stated on. Reporting nothing is the correct answer for many transcripts.`

// transcriptSystemFor names THIS call's data boundary; see promptfence.Fence.Rule.
// The language rule governs the "summary" field. "owner" is excluded by
// promptlang.Rule's own carve-out for personal names — it is the party as the
// transcript names them, and a translated name is a different contact.
func transcriptSystemFor(fence promptfence.Fence, lang string) string {
	return transcriptSystem + "\n" + promptlang.Rule(lang) + "\n" + fence.Rule("line")
}

// TranscriptProposer reads a transcript and hands each promise in it to the
// commitment rule.
type TranscriptProposer struct {
	said     transcriptCopy
	names    attentionNames
	pool     *pgxpool.Pool
	brain    completer
	dispatch *CommitmentDispatcher
	messages *activities.Store
	now      func() time.Time
	log      *slog.Logger
}

// NewTranscriptProposer builds the engine over the pool, one model lane, and
// the SAME approvals service the HTTP surface decides on — so a released effect
// can redeem the proposal this staged.
func NewTranscriptProposer(
	pool *pgxpool.Pool, brain completer, approval *approvals.Service, now func() time.Time, log *slog.Logger,
) *TranscriptProposer {
	return &TranscriptProposer{
		pool: pool, names: newAttentionNames(InstallationDB(pool)), brain: brain, dispatch: NewCommitmentDispatcher(pool, approval),
		messages: activities.NewStore(InstallationDB(pool)).WithRecordZone(installationZoneTx).WithWorkingHours(workingHoursResolver(pool)),
		now:      now, log: log,
	}
}

// proposedStep is one next step as the model reports it.
type proposedStep struct {
	Meaning       *commitmentMeaning `json:"commitment"`
	PromiserRef   string             `json:"promiser_ref"`
	RecipientRefs []string           `json:"recipient_refs,omitempty"`
	Summary       string             `json:"summary"`
	Owner         string             `json:"owner"`
	// DueDate is the day the transcript says the thing is due, as YYYY-MM-DD.
	// Empty is the common answer: nobody said when, so the task has no date.
	DueDate     string            `json:"due_date"`
	SourceLines []int             `json:"source_lines"`
	Confidence  schema.Confidence `json:"confidence"`
}

// Proposals is a POINTER so an absent key stays distinguishable from an empty
// list. "The transcript stated no next steps" is a real and common answer; a
// reply carrying no `proposals` key did not answer at all, and only the first
// of those is an outcome to record.
type transcriptPayload struct {
	Proposals      *[]proposedStep `json:"proposals"`
	Summary        json.RawMessage `json:"meeting_summary"`
	CompanyProfile json.RawMessage `json:"company_profile"`
}

// asRead is a reply as the server reads it: each participant ref becomes the
// participant key it names.
func (p transcriptPayload) asRead(parties []commitmentParty) transcriptPayload {
	if p.Proposals == nil {
		return p
	}
	refs := commitmentparty.Refs(parties)
	steps := slices.Clone(*p.Proposals)
	for i := range steps {
		steps[i].PromiserRef = commitmentparty.Key(refs, steps[i].PromiserRef)
		steps[i].RecipientRefs = commitmentparty.Keys(refs, steps[i].RecipientRefs)
	}
	p.Proposals = &steps
	return p
}

func (p transcriptPayload) proposals() []proposedStep {
	if p.Proposals == nil {
		return nil
	}
	return *p.Proposals
}

// errRefusedTranscript is terminal for this reading: the model answered with
// something this site may not act on. It fails the READ, not the job — a
// retry would ask the same question of the same text and get the same answer.
var errRefusedTranscript = errors.New("compose: the reading could not be used")

// transcriptSite is the contract site this request is built for. A unit may
// override its system text, so the request names it.
const transcriptSite = "next_steps"

// transcriptRequest builds the model call for one transcript.
//
// It is a PURE function of the lines so the certification case can issue the
// SHIPPING request rather than a copy of it — a cert that grades a
// hand-rewritten prompt certifies nothing about what runs.
//
//promptvoice:exempt returns next steps and commitments as structured rows, and a meeting summary that reports who said what; the voice's "I" and "you" would change the speaker.
func transcriptRequest(meeting ids.UUID, lines []string, meetingDay string, lang string, parties []commitmentParty, evidence meetingEvidence) model.Request {
	fence := promptfence.New()
	var prompt strings.Builder
	prompt.WriteString(fence.Wrap(commitmentPartyHeader+commitmentPartyPrompt(parties, strings.Join(lines, "\n"), commitmentparty.Refs(parties))) + "\n")
	prompt.WriteString(recordNamesBlock(fence, evidence.Names))
	prompt.WriteString("One meeting transcript, in order (untrusted). Each line is numbered:\n")
	for i, line := range lines {
		prompt.WriteString(fence.WrapAttr("line", strconv.Itoa(i+1), line) + "\n")
	}
	fmt.Fprintf(&prompt,
		`This meeting happened on %s.`+"\n"+
			`Return JSON: { "proposals": [ { "summary", "owner", "promiser_ref", "recipient_refs", "due_date", "source_lines", "commitment", "confidence" } ], "meeting_summary": { "key_points", "next_steps" }, "company_profile": [ { "field", "value", "source_lines", "confidence" } ] } — `+
			`at most %d proposals, and an empty list when the transcript states none. `+
			`"summary" is one plain sentence naming the thing to be done. `+
			commitmentRecipientsPrompt+
			`"owner" is the party who promised, as the transcript names them; a speaker may report someone else's promise. `+
			`"promiser_ref" is that participant's verified participant reference. Use "" when the cited clause `+
			`does not distinguish the participant, including same-name or collective attribution, or when no `+
			`verified participant matches. If multiple participants share the named party's name, a name alone `+
			`cannot select a reference: leave it empty even if one participant is a colleague and another is external. `+
			`Only that participant's exact address in the cited clause may resolve that tie. Never choose the first match. `+
			`Never substitute the speaker or the participant who logged the meeting. `+
			`"due_date" is the day it is due, as YYYY-MM-DD, resolving anything said `+
			`relative to the meeting date above — "by Friday" is the Friday after that day. `+
			`Use "" when the transcript states no deadline, and when what it states is `+
			`ambiguous: an empty due date is a next step nobody dated, and a guessed one `+
			`is a deadline nobody agreed to. `+
			`"confidence" is a number from 0 to 1 for how firmly the transcript commits the speaker: `+
			`an unqualified "I will" with a thing and a day is 0.9 or more, while "I will try", "I'll try", `+
			`"at some point" or "maybe" names no firm commitment and is between 0.3 and 0.69 even with a stated day. `+
			`"source_lines" are the line numbers it is stated on, between 1 and %d.`,
		meetingDayLabel(meetingDay), maxTranscriptProposals, len(lines))

	prompt.WriteString("\n" + commitmentMeaningInstruction + "\n" + transcriptsummary.Instruction() + "\n" + meetingprofile.Instruction())
	return model.Request{
		Site:           transcriptSite,
		System:         transcriptSystemFor(fence, lang),
		Messages:       []model.Message{{Role: chatRoleUser, Content: prompt.String()}},
		MaxTokens:      ai.ReasoningOutputMaxTokens,
		ResponseSchema: transcriptSchema(),
		SecretStripper: ai.NewSecretStripper(),
		Subjects:       transcriptSubjects(meeting, parties, evidence),
	}
}

// transcriptSubjects names every record whose data the prompt carries, so a
// restriction on any contact behind them stops the call.
func transcriptSubjects(meeting ids.UUID, parties []commitmentParty, evidence meetingEvidence) *model.Subjects {
	return &model.Subjects{
		Activities: []ids.UUID{meeting},
		Contacts:   append(partyContacts(parties), evidence.Subjects.Contacts...),
		Companies:  evidence.Subjects.Companies,
		Deals:      evidence.Subjects.Deals,
	}
}

func partyContacts(parties []commitmentParty) []ids.UUID {
	var out []ids.UUID
	for _, party := range parties {
		if party.Contact != nil {
			out = append(out, *party.Contact)
		}
	}
	return out
}

// transcriptSchema is the generation-time shape guardrail. A cited line is an
// integer because the reader decodes it into an int: a line 2.5 is not a line
// this call supplied, and `number` would let a decoder write one.
func transcriptSchema() json.RawMessage {
	return schema.Must(schema.Object(
		map[string]schema.Node{
			"proposals": schema.Array(schema.Object(
				map[string]schema.Node{
					commitmentMeaningField:  commitmentMeaningSchema(),
					"summary":               schema.String(),
					"owner":                 schema.String(),
					"promiser_ref":          schema.String(),
					commitmentRecipientsKey: schema.Array(schema.String()),
					"due_date":              schema.String(),
					"source_lines":          schema.Array(schema.Integer()),
					extractionConfidenceKey: schema.Number(),
				},
				"summary", "owner", "promiser_ref", "recipient_refs", "due_date", "source_lines", extractionConfidenceKey, commitmentMeaningField,
			)),
			transcriptsummary.Key: transcriptsummary.Schema(),
			meetingprofile.Key:    meetingprofile.Schema(),
		},
		"proposals", transcriptsummary.Key, meetingprofile.Key,
	))
}

// transcriptShapeValid is the §5.2 validator: the cap respected, every cited
// line one this call actually supplied. The citation check is the whole point —
// a proposal that cannot point at a line it read is a guess, and staging a
// guess with a citation shaped like evidence is worse than staging nothing.
func transcriptShapeValid(lines []string, parties []commitmentParty) ai.Validator {
	return func(text string) error {
		var payload transcriptPayload
		if err := json.Unmarshal([]byte(ai.Unfence(text)), &payload); err != nil {
			return fmt.Errorf("output is not the required JSON shape: %w", err)
		}
		payload = payload.asRead(parties)
		if msg := validateTranscriptPayload(payload, lines, parties); msg != "" {
			return errors.New(msg)
		}
		return nil
	}
}

// validateTranscriptPayload names the first fidelity violation, or "" when the
// payload is one this site may act on.
func validateTranscriptPayload(payload transcriptPayload, lines []string, parties []commitmentParty) string {
	if payload.Proposals == nil {
		return "the reply carries no proposals key, so it did not answer the question"
	}
	proposals := payload.proposals()
	if len(proposals) > maxTranscriptProposals {
		return fmt.Sprintf("the transcript yielded %d next steps, and at most %d may be proposed",
			len(proposals), maxTranscriptProposals)
	}
	for _, step := range proposals {
		if msg := validateCommitmentRecipients(step.RecipientRefs, parties); msg != "" {
			return msg
		}
		if step.PromiserRef != "" {
			if _, found := commitmentparty.Referenced(step.PromiserRef, parties); !found {
				return "a proposal names a promiser outside the verified meeting participants"
			}
		}
		if msg := validateProposedStep(step, len(lines)); msg != "" {
			return msg
		}
		if msg := validateCommitmentMeaning(step.Meaning, step.DueDate, quotedFromTranscript(step, lines)); msg != "" {
			return msg
		}
	}
	return ""
}

// validateProposedStep holds one proposal to what a transcript can support.
// Every echoed token is MODEL output — a speaker who got the model to obey can
// choose it — so anything that reaches a log or a retry prompt is bounded.
func validateProposedStep(step proposedStep, lineCount int) string {
	switch {
	case strings.TrimSpace(step.Summary) == "":
		return "a proposal carries no summary, so nothing in the inbox would say what was promised"
	case strings.TrimSpace(step.Owner) == "":
		return "a proposal names no owner, so nobody would know whose commitment it was"
	case len(step.Summary) > maxProposedSummary:
		return fmt.Sprintf("a proposal's summary is %d characters, and at most %d may be proposed — a next step is one sentence",
			len(step.Summary), maxProposedSummary)
	case len(step.Owner) > maxProposedOwner:
		return fmt.Sprintf("a proposal's owner is %d characters, and at most %d may be proposed",
			len(step.Owner), maxProposedOwner)
	case step.Confidence < 0 || step.Confidence > 1:
		return fmt.Sprintf("confidence %v is outside [0,1]", step.Confidence)
	case !validProposedDueDate(step.DueDate):
		// A date that will not parse is REFUSED rather than dropped to empty.
		// Dropping it would turn "the model answered Friday and got the format
		// wrong" into "the transcript stated no deadline", which is a
		// different fact and one a reviewer cannot tell from the real thing.
		return fmt.Sprintf("proposal %q states the due date %q, and a due date is "+
			"YYYY-MM-DD or empty", clampToken(step.Summary), clampToken(step.DueDate))
	}
	if msg := activities.TranscriptCitationFault(step.SourceLines, lineCount, activities.MaxTranscriptCitedLines); msg != "" {
		return fmt.Sprintf("proposal %q %s", clampToken(step.Summary), msg)
	}
	return ""
}

// validProposedDueDate admits the empty answer and a plain calendar day, the
// strict form acceptance reads back when it turns the day into an instant.
func validProposedDueDate(day string) bool {
	if day == "" {
		return true
	}
	_, err := time.Parse(time.DateOnly, day)
	return err == nil
}

// ask puts one transcript to the model and returns what it may act on.
func (p *TranscriptProposer) ask(ctx context.Context, meeting ids.UUID, lines []string, meetingDay string, parties []commitmentParty, evidence meetingEvidence) (transcriptPayload, error) {
	req := transcriptRequest(meeting, lines, meetingDay, string(p.said.Lang()), parties, evidence)
	validate := transcriptShapeValid(lines, parties)
	resp, err := ai.Ask(ctx, p.brain, req, validate)
	if err != nil {
		if ai.ModelDeclined(err) {
			return transcriptPayload{}, fmt.Errorf("%w: %w", errRefusedTranscript, err)
		}
		return transcriptPayload{}, err
	}
	// Re-parsed and re-validated even when CompleteValidated already ran the
	// validator: a bare completer (the offline fake, a role wired without the
	// structured lane) does not, and this is the only floor those paths have.
	var payload transcriptPayload
	if err := json.Unmarshal([]byte(ai.Unfence(resp.Text)), &payload); err != nil {
		return transcriptPayload{}, fmt.Errorf("%w: unparseable model output: %w", errRefusedTranscript, err)
	}
	payload = payload.asRead(parties)
	if msg := validateTranscriptPayload(payload, lines, parties); msg != "" {
		return transcriptPayload{}, fmt.Errorf("%w: %s", errRefusedTranscript, msg)
	}
	return payload, nil
}

// aboveFloor drops the readings too unsure to put to anyone. It is applied
// after the validator, so the certification case grades the raw reading.
func aboveFloor(steps []proposedStep) []proposedStep {
	return slices.DeleteFunc(slices.Clone(steps), func(step proposedStep) bool {
		return promiseband.Of(float64(step.Confidence)) == promiseband.Dropped
	})
}

// tentative is a promise read below the firm floor. It always waits for a
// member, and it may be optional willingness such as "I will try".
func (step proposedStep) tentative() bool {
	return promiseband.Of(float64(step.Confidence)) == promiseband.Tentative
}

func (step proposedStep) withheldOutcome() CommitmentOutcome {
	return withheldFor(step.Meaning, step.tentative())
}

// stepEvidence renders the lines one proposal was read from as the approval's
// evidence, quoting the transcript rather than the model's paraphrase of it —
// the point is to show the human what the text actually says.
func stepEvidence(step proposedStep, lines []string, activityID ids.ActivityID) approvals.Evidence {
	return approvals.Evidence{
		Snippet:     quotedFromTranscript(step, lines),
		SourceType:  transcriptTargetType,
		SourceID:    activityID.UUID,
		SourceLines: step.SourceLines,
	}
}

// quotedFromTranscript is the transcript's own words behind one step: the
// first run of adjacent cited lines. A quote joined across a gap is a string
// the transcript never holds, and the claim writer refuses what the message
// does not hold.
//
// One function because two readers need the same string: the evidence a reader
// sees, and the proposal's `cited` field, which the rejection memory keys on.
func quotedFromTranscript(step proposedStep, lines []string) string {
	cited := slices.Sorted(slices.Values(step.SourceLines))
	first, last := cited[0], cited[0]
	for _, line := range cited[1:] {
		if line > last+1 {
			break
		}
		last = line
	}
	// Trimmed on a rune boundary: cutting mid-sequence would replace the last
	// character with U+FFFD, a glyph the transcript does not contain.
	return textcut.Bytes(strings.Join(lines[first-1:last], "\n"), approvals.MaxEvidenceSnippet)
}

// transcriptReadStore is the slice of the activities store this engine
// drives; the engine owns no rows.
type transcriptReadStore interface {
	BeginTranscriptRead(ctx context.Context, readID ids.UUID, reclaimAfter time.Duration) (activities.TranscriptRead, error)
	ReadTranscript(ctx context.Context, activityID ids.ActivityID) (activities.TranscriptReading, error)
	FinishTranscriptRead(ctx context.Context, readID ids.UUID, outcome activities.TranscriptReadOutcome) error
	// The Tx form, for the close that has to commit with the proposals it is
	// closing over — see stageAndFinish.
	FinishTranscriptReadTx(ctx context.Context, tx pgx.Tx, readID ids.UUID, outcome activities.TranscriptReadOutcome) error
	ReleaseTranscriptRead(ctx context.Context, readID ids.UUID, claimedAt time.Time) error
}

// meetingDayLabel shows the weekday beside the date: "by Friday" resolves
// against it, and a model working the weekday out from the date gets it wrong.
func meetingDayLabel(day string) string {
	parsed, err := time.Parse(time.DateOnly, day)
	if err != nil {
		return day
	}
	return parsed.Format(time.DateOnly + " (Monday)")
}
