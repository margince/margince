// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package draftcore

// The writer both grounded drafting surfaces run: build the request, ask the
// lane, parse what came back, correct it once, apply the voice floor, and
// degrade to the surface's own deterministic floor when any of that fails.
//
// This used to be two copies. `Write`, `writeChecked`, `writeWithModel`,
// `buildRequest` and `ParseDraft` existed in full in both accountdraft and
// contactdraft, and they differed in error-message wording and one word of one
// comment — nothing else. The `Draft` and `Reason` types were byte-identical.
// Two implementations of one capability are two answers to one question, and
// these two were already deciding independently what the fence looks like, how
// a fenced answer is unwrapped, what a starved MAX_TOKENS reply does, and which
// drafts carry the AI provenance notice.
//
// What stays PER SURFACE is what a draft is grounded in, and that is real: the
// prompt, the response schema, the deterministic floor, and which uncited
// reason kinds are honest. Those arrive through Surface below. A package that
// owned them would be a third surface pretending to be a library — the same
// line this package's doc comment already draws for the retry loop.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/margince/margince/backend/internal/compose/claims"
	"github.com/margince/margince/backend/internal/compose/draftcheck"
	"github.com/margince/margince/backend/internal/compose/draftvoice"
	"github.com/margince/margince/backend/internal/compose/promptlang"
	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/ai"
	"github.com/margince/margince/backend/internal/shared/kernel/draftfloor"
	"github.com/margince/margince/backend/internal/shared/kernel/promptfence"
	"github.com/margince/margince/backend/internal/shared/ports/model"
	"github.com/margince/margince/backend/internal/shared/schema"
)

// Completer is the model seam: the draft lane, or nil.
type Completer interface {
	Complete(ctx context.Context, req model.Request) (model.Response, error)
}

// Draft is what a drafting surface serves.
//
// One type rather than one per surface. The two were declared separately and
// were identical field for field, so they were already one type written twice —
// and a field added to one would silently have been missing from the other's
// contract mapping.
type Draft struct {
	Subject   string
	Body      string
	To        []string
	Reasoning []Reason
}

// Reason is one input the draft actually used, as the composer's "Based on"
// chip renders it.
type Reason struct {
	Kind  crmcontracts.AccountDraftReasonKind
	Label string
	// EntityType and EntityID are both set or both empty: a citation is a pair,
	// and half of one points at nothing.
	EntityType string
	EntityID   string
}

// Input is what a surface's folded record must be able to answer.
//
// An interface rather than a struct, because the two surfaces fold genuinely
// different records — a Company360 and a Contact360 — and a shared struct
// would be one shape with half its fields empty on either side. What the writer
// needs is only this: something to serialize, the envelope it is written into,
// the names a greeting repair recognises, and where it goes.
type Input interface {
	// Fenced is the payload the model sees. The surface returns itself with the
	// caller's intent removed: the intent rides the user turn OUTSIDE the fence,
	// because it is the one input the caller typed rather than untrusted text.
	//craft:ignore naked-any the writer marshals it to JSON and reads nothing off it; each surface returns its own folded record, so a concrete type would name one surface's shape and exclude the other's.
	Fenced() any
	// WrittenInto is the language, the conversation band, the time and the
	// sender. Named for what it answers rather than for the field it usually
	// comes from: both surfaces carry that field as `Envelope`, and a method of
	// the same name cannot sit beside it.
	WrittenInto() draftfloor.Envelope
	// Steering is the caller's own words, empty when they said nothing.
	Steering() string
	// GreetingNames are the first and last name a greeting-line repair looks
	// for. Both, because the register decides which one opens the message.
	GreetingNames() (first, last string)
	// CoRecipientNames are the further readers a greeting may also name.
	// Any at all makes the floor greet the group.
	CoRecipientNames() []string
	// Addresses is where the draft is sent, empty when the record holds none.
	Addresses() []string
	RequestedSubject() string
	// Revises is true when the call changes a draft on screen. The model then
	// owns the subject, because a changed purpose needs a new one.
	Revises() bool
	// Subjects are the contacts and activities the payload carries, for a
	// restriction of processing.
	Subjects() *model.Subjects
	// SuppliedLinks are the links this draft may carry. Build them with
	// SuppliedLinks, from what our side wrote and never from incoming text.
	SuppliedLinks() []string
	// Booked says whether the record carries a meeting with this recipient.
	//
	// False is the common answer and the one that binds: with nothing booked, a
	// draft naming a day is naming a day nobody agreed to. A prompt asking for
	// two product examples came back proposing "unsere geplante Demonstration
	// der Übersetzungsregeln für morgen" — grounded in nothing, and the kind of
	// sentence a customer reads as a commitment.
	Booked() bool
}

// Surface is what one drafting site decides for itself.
type Surface struct {
	// Name is what an error calls this site: "contact draft", "account draft".
	// Only ever in an error, so it is not a routing key.
	Name string
	// System is the prompt, assembled for THIS call — the fence's rule and the
	// voice block are both call-dependent, so it is a function rather than text.
	System func(fence promptfence.Fence, voiced bool) string
	// Kinds are the reason kinds this surface can serve. The response
	// schema's enum and the parse's allowlist are both read from it, so a
	// kind the model may write is exactly a kind the parse keeps. The two
	// surfaces' lists genuinely differ: only an account draft has a dossier
	// to cite.
	Kinds []crmcontracts.AccountDraftReasonKind
	// KeepUncited decides whether a reason that cited NO record is still
	// honest. A contact draft admits only the caller's own intent; an account
	// draft also admits a dossier line, which is a fact about the company with
	// no record of ours behind it.
	KeepUncited func(kind crmcontracts.AccountDraftReasonKind, label string) bool
	// Known is each record a citation may name, by id, with the kind the
	// caller can see it as. That lets a citation be checked against the type
	// the model claimed. The payload shows each by a ref of that kind. An id it
	// does not hold is shown by a ref no citation can name.
	Known map[string]string
}

// shown is the payload as the model reads it, every record id written as a
// ref, and the refs a reply's citations read back through. BuildRequest and
// ParseDraft both call it, so a ref names one record in both.
func (s Surface) shown(in Input) (string, claims.Refs, error) {
	payload, err := json.Marshal(in.Fenced())
	if err != nil {
		return "", nil, fmt.Errorf("marshal %s input: %w", s.Name, err)
	}
	refs := claims.MintKinds(string(payload), s.Known)
	return refs.Show(string(payload)), refs, nil
}

// schema is the answer's shape: closed at every level, subject then body then
// the reasons, and each reason's kind closed to this surface's own Kinds.
//
// A citation is optional, and spelled as a nullable pair rather than two
// unrequired keys: the strict profile refuses an object with an unrequired
// property. A null entity_id decodes to the empty string, which is "no
// citation" to keepGroundedReasons; a null entity_type beside a real id is a
// pair that resolves to nothing, and the reason is dropped.
func (s Surface) schema() json.RawMessage {
	return schema.Must(schema.Record(
		schema.Field("subject", schema.String()),
		schema.Field("body", schema.String()),
		schema.Field("reasoning", schema.Array(schema.Record(
			schema.Field("kind", schema.Enum(schema.Names(s.Kinds...)...)),
			schema.Field("label", schema.String()),
			schema.Field("entity_type", schema.Optional(schema.String())),
			schema.Field("entity_id", schema.Optional(schema.String())),
		))),
	))
}

// kind admits a reason kind this surface serves, or refuses one outside its
// list. An unknown kind is dropped rather than passed through: the composer
// groups reasons by kind, and one it does not know would render as an
// unlabelled chip.
func (s Surface) kind(raw string) (crmcontracts.AccountDraftReasonKind, bool) {
	kind := crmcontracts.AccountDraftReasonKind(strings.TrimSpace(raw))
	return kind, slices.Contains(s.Kinds, kind)
}

// modelDraft is the answer's wire shape.
type modelDraft struct {
	Subject   string        `json:"subject"`
	Body      string        `json:"body"`
	Reasoning []modelReason `json:"reasoning"`
}

type modelReason struct {
	Kind       string `json:"kind"`
	Label      string `json:"label"`
	EntityType string `json:"entity_type"`
	EntityID   string `json:"entity_id"`
}

// Write produces one draft, degrading to the surface's floor rather than
// failing.
//
// `floor` is the surface's deterministic answer, computed by the caller: a
// model that is down, over budget or answering nonsense must not cost the rep
// their draft, and `generated_by` tells the reader which writer produced it.
func Write(
	ctx context.Context,
	lane Completer,
	surface Surface,
	in Input,
	voice draftvoice.Context,
	floor Draft,
) (Draft, crmcontracts.WrittenBy) {
	if lane == nil {
		return floor, crmcontracts.WrittenByDeterministic
	}
	written, err := writeChecked(ai.WithFloor(ctx), lane, surface, in, voice)
	if err != nil {
		// The error is deliberately swallowed rather than returned — it is a
		// fact about the lane, not about the record, and there is nothing the
		// caller could do with it. The floor is a real message they can edit.
		return floor, crmcontracts.WrittenByDeterministic
	}
	return written, crmcontracts.WrittenByModel
}

func writeChecked(
	ctx context.Context, lane Completer, surface Surface, in Input, voice draftvoice.Context,
) (Draft, error) {
	envelope := in.WrittenInto()
	draft, err := CorrectOnce(ctx, envelope.Lang(), envelope.Band(), groundsOf(in),
		func(ctx context.Context, correction string) (Draft, error) {
			return writeWithModel(ctx, lane, surface, in, voice, correction)
		},
		DraftText, DraftSubject,
		// No observer: these packages hold no logger, and a retry that does not
		// help still returns a real draft. The reply surface, which has one,
		// reports it.
		nil,
	)
	if err != nil {
		return Draft{}, err
	}
	served, err := applyVoiceFloor(ctx, lane, surface, in, voice, draft)
	if err != nil {
		return Draft{}, err
	}
	served.Body = draftcheck.EnsureGreeting(served.Body, envelope, groundsOf(in))
	if draftcheck.ClaimsAttachment(served.Body) {
		return Draft{}, errors.New("draft claims an outgoing attachment that was not supplied")
	}
	if draftcheck.InventsLink(served.Body, in.SuppliedLinks()) {
		return Draft{}, errors.New("draft carries a link that was not supplied")
	}
	if subject := in.RequestedSubject(); subject != "" && !in.Revises() {
		served.Subject = subject
	}
	return served, nil
}

func writeWithModel(
	ctx context.Context, lane Completer, surface Surface,
	in Input, voice draftvoice.Context, correction string,
) (Draft, error) {
	req, err := BuildRequest(surface, in, voice)
	if err != nil {
		return Draft{}, err
	}
	if correction != "" {
		// The correction rides the user turn, beside the fenced input, so a
		// retry changes what the model is told about its LAST attempt and
		// nothing about the request's shape.
		req.Messages[len(req.Messages)-1].Content += correction
	}
	// ai.Ask re-asks through the SAME parse the answer path runs, so a reply
	// this site would refuse goes back to the model with the reason rather than
	// degrading silently to the floor.
	res, err := ai.Ask(ctx, lane, req, func(text string) error {
		_, parseErr := ParseDraft(surface, text, in)
		return parseErr
	})
	if err != nil {
		return Draft{}, err
	}
	return ParseDraft(surface, res.Text, in)
}

// BuildRequest assembles the model call: the fenced record, the team rules and voice blocks,
// the caller's steering, and this surface's prompt and schema.
func BuildRequest(surface Surface, in Input, voice draftvoice.Context) (model.Request, error) {
	fence := promptfence.New()
	shown, _, err := surface.shown(in)
	if err != nil {
		return model.Request{}, err
	}
	content := fence.Wrap(shown)
	if preamble := voice.Preamble(fence); preamble != "" {
		content += "\n\n" + preamble
	}
	if steering := in.Steering(); steering != "" {
		content += "\n\nThe salesperson asks for: " + steering
	}
	system := surface.System(fence, voice.OK)
	// The shared rules, checked HERE rather than trusted.
	//
	// Each surface composes its own prompt — that part is per-surface by design
	// — and until this writer existed, a gate could read the file that built the
	// request and see draftrules.Shared in it. It cannot any more: the request
	// is built here and the prompt arrives as a closure whose text no scan can
	// follow. So the seam asserts what the scan used to: a system turn reaching
	// a model through this writer carries the language rule and the voice rule,
	// or it does not go.
	//
	// A refusal rather than a silent repair: composing the missing rule here
	// would leave the surface's prompt permanently wrong and this writer quietly
	// patching it, which is the drift the whole change exists to end.
	//
	// The LANGUAGE rule only. The voice block is conditional on purpose — a
	// system turn telling the model to obey a profile that never arrives in the
	// user turn is an instruction pointing at nothing — so an unvoiced call
	// legitimately carries no VOICE heading, and asserting one here refused
	// every draft by a rep who has not built a profile.
	if !strings.Contains(system, promptlang.Heading) {
		return model.Request{}, fmt.Errorf(
			"%s prompt carries no %s rule: its output language would be whatever the input happened to be in",
			surface.Name, strings.TrimSpace(promptlang.Heading))
	}
	//promptvoice:exempt this is an email the salesperson sends under their OWN name, so it carries THEIR voice (draftvoice) rather than Margince's personality — Margince's voice inside a customer-facing draft would be Margince signing somebody else's mail.
	return model.Request{
		System:   system,
		Messages: []model.Message{{Role: "user", Content: content}},
		// Thinking headroom. A reasoning model spends output tokens on internal
		// thinking BEFORE its answer, and that thinking counts against the cap —
		// so a request with no cap takes the provider's default, and on a
		// premium rung the answer is starved into a MAX_TOKENS stop with zero
		// visible text. The reply site has always set this; these two never did,
		// which is why raising the tier failed here and not there.
		MaxTokens:      ai.ReasoningOutputMaxTokens,
		ResponseSchema: surface.schema(),
		SecretStripper: ai.NewSecretStripper(),
		Subjects:       in.Subjects(),
	}, nil
}

// ParseDraft reads what the model answered, or refuses it.
func ParseDraft(surface Surface, raw string, in Input) (Draft, error) {
	var out modelDraft
	// ai.Unfence, not the raw text: a model that wraps its JSON in a ```json
	// fence answers correctly and would fail this parse. The reply surface
	// already strips the fence, so without this the SAME model succeeds when it
	// answers a reply and fails when it writes a draft — and ai.Unfence's own
	// doc says callers must not each invent their own trim.
	if err := json.Unmarshal([]byte(ai.Unfence(raw)), &out); err != nil {
		return Draft{}, fmt.Errorf("%s response: %w", surface.Name, err)
	}
	subject := strings.TrimSpace(out.Subject)
	// Plain text, as the contract says a body is. A model asked for prose
	// answers with `<br>` between paragraphs often enough that it is the shape
	// of the answer; the reply surface reads it the same way, so the same model
	// cannot format correctly on one surface and not the other.
	//
	// The greeting break is restored here rather than trusted to the prompt: the
	// same request returns the run-on and the two-line form about equally often,
	// and the composer renders exactly the breaks it is handed. Both names,
	// because the register decides which one opens the message.
	first, last := in.GreetingNames()
	body := strings.TrimSpace(draftfloor.SplitGreetingLine(ai.PlainText(out.Body), first, last))
	if subject == "" || body == "" {
		return Draft{}, fmt.Errorf("%s response: empty subject or body", surface.Name)
	}
	_, refs, err := surface.shown(in)
	if err != nil {
		return Draft{}, err
	}
	return Draft{
		Subject:   subject,
		Body:      body,
		To:        in.Addresses(),
		Reasoning: keepGroundedReasons(surface, refs, out.Reasoning),
	}, nil
}

// keepGroundedReasons drops every reason that cannot be checked.
//
// A chip the reader can press has to open the record it names. A citation the
// caller cannot see, or one labelled as the wrong kind, opens the WRONG record's
// page rather than nothing at all — which is the worse of the two failures,
// because it looks like it worked.
func keepGroundedReasons(surface Surface, refs claims.Refs, reasons []modelReason) []Reason {
	out := make([]Reason, 0, len(reasons))
	for _, reason := range reasons {
		kind, ok := surface.kind(reason.Kind)
		label := strings.TrimSpace(reason.Label)
		if !ok || label == "" {
			continue
		}
		keep := Reason{Kind: kind, Label: label}
		if reason.EntityID != "" {
			// The PAIR, not the id alone: an id checked without its type lets a
			// deal id come back labelled as a contact, and the chip then opens
			// the wrong record's page rather than nothing at all — the worse of
			// the two failures, because it looks like it worked.
			//
			// A ref this payload never showed, or showed as another kind, reads
			// back to nothing, and so does a null type.
			id, ok := refs.ID(reason.EntityType, reason.EntityID)
			if !ok || reason.EntityType == "" || surface.Known[id] != reason.EntityType {
				continue
			}
			keep.EntityType = reason.EntityType
			keep.EntityID = id
		} else if !surface.KeepUncited(kind, label) {
			// A reason with no citation is only honest where nothing was there
			// to cite. An uncited "deal" is a claim about a record with no
			// record behind it — exactly what this filter exists to drop.
			continue
		}
		out = append(out, keep)
	}
	return out
}

// groundsOf is what the caller's record and intent let a draft claim.
func groundsOf(in Input) draftcheck.Grounds {
	first, last := in.GreetingNames()
	return draftcheck.Grounds{
		Booked: in.Booked(), Met: draftcheck.IntentNamesMeeting(in.Steering()),
		FirstName: first, LastName: last, CoRecipients: in.CoRecipientNames(),
		Links: in.SuppliedLinks(),
	}
}

// SuppliedLinks lists the links a draft may carry: the sender's own booking
// link, and the links in what our side wrote. That means the instruction, the
// draft being rewritten and earlier messages we sent. Text from the other side
// or pasted record text never goes in. Otherwise a stranger's mail could place
// a link in our message.
func SuppliedLinks(envelope draftfloor.Envelope, ourText ...string) []string {
	links := draftcheck.LinksIn(ourText...)
	if envelope.BookingLink != "" {
		links = append(links, envelope.BookingLink)
	}
	return links
}

// DraftText is the prose a phrasing check judges: the body, and the reason
// labels beside it.
func DraftText(d Draft) (string, []string) { return d.Body, ReasonLabels(d.Reasoning) }

// DraftSubject checks subjects on the new-message surfaces.
func DraftSubject(d Draft) (string, bool) { return d.Subject, false }

// ReasonLabels is the reasoning as plain strings, for the phrasing checks.
func ReasonLabels(reasons []Reason) []string {
	out := make([]string, 0, len(reasons))
	for _, reason := range reasons {
		out = append(out, reason.Label)
	}
	return out
}
