// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package accountdraft

// The service: one gated composite read, one grounded write, no transaction.
//
// There is no pool here and no store with a write method, which is the
// zero-write guarantee stated as a dependency rather than as a rule. A
// contributor who wanted this endpoint to persist something would have to add
// a field to this struct first.

import (
	"context"
	"log/slog"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/margince/margince/backend/internal/compose/briefevidence"
	"github.com/margince/margince/backend/internal/compose/company360"
	"github.com/margince/margince/backend/internal/compose/draftcore"
	"github.com/margince/margince/backend/internal/compose/draftvoice"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	companiesapi "github.com/margince/margince/backend/internal/contracts/companies"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/kernel/draftfloor"
	"github.com/margince/margince/backend/internal/shared/kernel/greetingregister"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/textlang"
	"github.com/margince/margince/backend/internal/shared/ports/datasource"
)

// Assembler is the caller's own composite read of the account — the same seam
// the brief uses, for the same reason: a draft may only mention records this
// caller could open, and one gated read already answers that. The scoped
// form is what a draft about one project reads: correspondence filed under
// another project is not in the view to be drawn on.
type Assembler interface {
	AssembleScoped(ctx context.Context, companyID ids.CompanyID, opts company360.AssembleOptions) (companiesapi.Company360, error)
}

// Request is the transport's body, narrowed to what the writer needs.
type Request struct {
	Subject   string
	ContactID string
	DealID    string
	// ProjectID names the body of work the message is about. When set, the
	// draft is grounded in the 360 scoped to that project and the project's
	// own facts are folded in; empty is the account in general.
	ProjectID *ids.ProjectID
	Intent    string
	// RewriteOf is the draft the composer is showing; empty is a first draft.
	RewriteOf string
	// Language is the language the caller chose, Unknown to read it from the account.
	Language textlang.Lang
	// Envelope is the correspondence this draft opens: the language it must be
	// written in, the current time, and who is writing it. Resolved by the
	// service, never by the model.
	//
	// The sender identity is what tells the model who "I" is. It is NOT a
	// sign-off: the draft still carries none, because the composer knows who is
	// signed in and a server that guessed would sometimes sign a message with
	// the wrong contact's name.
	Envelope draftfloor.Envelope
}

// Dossier answers what an account is KNOWN TO BE, from facts already
// assembled — as distinct from how it stands with us, which the 360 carries.
//
// It is a READ and must never generate: a rep pressing "Write email" has not
// asked for a dossier, and a drafting screen that stalls behind one has spent
// the workspace's model budget on something nobody requested. A cold cache
// answers nothing and the draft is written without these facts.
type Dossier interface {
	CachedSections(ctx context.Context, companyID ids.CompanyID) []string
}

// Service writes one draft per call.
type Service struct {
	view     Assembler
	lane     Completer
	envelope *draftfloor.Resolver
	dossier  Dossier
	// voice reads the sender's own Voice DNA. It is the READ seam, not the
	// voice store: this package promises to write nothing, and a store handed
	// in whole would carry the learning-signal writes with it.
	voice draftvoice.Reader
	log   *slog.Logger
	// emailRows opens the messages the draft's reasons cite. This service holds
	// no pool and no transaction of its own, so the reader is injected rather
	// than built here.
	emailRows briefevidence.Reader
	// loggedTouches reads the newest note or past meeting past the timeline page.
	loggedTouches draftcore.LoggedTouchReader
}

// WithLoggedTouches binds the read of the newest logged touch on the account.
func (s *Service) WithLoggedTouches(reader draftcore.LoggedTouchReader) *Service {
	s.loggedTouches = reader
	return s
}

// WithEmailSummaries binds the reader that opens a cited message, so a reason
// resting on a conversation opens that conversation.
func (s *Service) WithEmailSummaries(reader briefevidence.Reader) *Service {
	s.emailRows = reader
	return s
}

// WithVoice binds the sender's voice profile read, so a rep who has built one
// gets their own writing here and not only when they answer a mail. Without it
// the draft is written under the shared rules alone, which is what a
// deployment with no voice lane has.
func (s *Service) WithVoice(reader draftvoice.Reader, log *slog.Logger) *Service {
	s.voice = reader
	s.log = log
	return s
}

// WithDossier feeds the draft what the company IS, from a dossier already
// assembled for this reader. Without it the field stays empty, which is what it
// was before: declared on the input, advertised in the prompt, and never
// populated by anything.
func (s *Service) WithDossier(dossier Dossier) *Service {
	s.dossier = dossier
	return s
}

// facts is what this account is known to be, or nothing.
func (s *Service) facts(ctx context.Context, companyID ids.CompanyID) []string {
	if s.dossier == nil {
		return nil
	}
	return s.dossier.CachedSections(ctx, companyID)
}

// WithEnvelope replaces the resolver that answers what language to write in,
// what time it is and who is signing. Compose binds one carrying the real
// identity lookup; the default resolves a language and a time but no sender,
// so drafts are unsigned rather than failing (DRAFT-AC-E-6).
func (s *Service) WithEnvelope(resolver *draftfloor.Resolver) *Service {
	if resolver != nil {
		s.envelope = resolver
	}
	return s
}

// envelopeFor resolves the correspondence this draft opens.
//
// The band comes from the account's own history rather than being forced to
// BandNone. "Account-started" describes where the draft was requested from —
// a company page with no anchoring activity — not a claim that nobody at the
// company has ever been written to. Forcing the first-touch band would tell an
// account we have corresponded with for a year that we are writing for the
// first time, which is as false as the "just following up" this program set out
// to remove, only in the other direction.
func (s *Service) envelopeFor(ctx context.Context, view companiesapi.Company360, req Request) (draftfloor.Envelope, error) {
	// The account's own correspondence, already bounded and scoped by the view.
	// No stored language: an account history is many messages, and the language
	// of whichever one sorted first is not the language of the exchange.
	zone := s.envelope.Zone(ctx)
	// The recipient's own notes and meetings, as the view keeps the rows they are a party to.
	recipient, err := ids.ParseAs[ids.ContactKind](req.ContactID)
	if err != nil {
		return draftfloor.Envelope{}, err
	}
	logged, err := draftcore.WithNewestLogged(ctx, s.loggedTouches,
		draftcore.LoggedOn{RecordType: "contact", ID: recipient.UUID, ProjectID: req.ProjectID}, s.envelope.Now(), nil)
	if err != nil {
		return draftfloor.Envelope{}, err
	}
	// An unreadable roster leaves no register, and the draft reads the thread.
	var stored greetingregister.Register
	var salutation string
	var name string
	if addressee, err := findContact(view, req.ContactID); err == nil {
		name = addressee.FullName
		stored = greetingregister.Of(addressee.GreetingRegister)
		salutation = draftfloor.SalutationValue(addressee.Salutation)
	}
	_, first, last := draftfloor.SplitName(name)
	return s.envelope.Resolve(ctx,
		draftfloor.Written{
			Recipient: draftfloor.GreetingRecipient{RecordType: "contact", ID: recipient.UUID, Name: name, FirstName: first, LastName: last},
			Chosen:    req.Language, Greeting: stored, Salutation: salutation, Thread: languageEvidence(view, s.envelope.Now(), zone),
			Rewrite: req.RewriteOf, Purpose: req.Intent, DraftSubject: req.Subject,
		},
		ConversationState(view, s.envelope.Now(), zone, logged...)).InZone(zone), nil
}

// NewService binds the draft to the composite read it is grounded in and the
// model lane that writes it. lane may be nil: that is a deployment running no
// model, and the deterministic floor is the answer.
func NewService(view Assembler, lane Completer) *Service {
	return &Service{view: view, lane: lane, envelope: draftfloor.NewResolver()}
}

// ViewOptions is the 360 read one draft is folded from. The timeline and the
// last-touch dates keep only rows the recipient is a party to, and the open
// tasks only theirs. The timeline also keeps only rows a human wrote.
//
// The recipient narrowing is a privacy rule. A colleague's mail to us
// from the same company is not the recipient's conversation. A folded item does
// not say who wrote it, so the model cannot keep it out by itself.
func ViewOptions(req Request) (company360.AssembleOptions, error) {
	recipient, err := ids.ParseAs[ids.ContactKind](req.ContactID)
	if err != nil {
		return company360.AssembleOptions{}, fieldError("contact_id",
			"that contact is not a contact you can see at this company")
	}
	return company360.AssembleOptions{
		ProjectID: req.ProjectID, WrittenByHumanOnly: true, PartyContactID: &recipient,
	}, nil
}

// Draft writes one email, and names the records it was written from so a
// caller that keeps it can re-prove them. It performs no write of any kind.
func (s *Service) Draft(
	ctx context.Context, companyID ids.CompanyID, req Request,
) (commonapi.CompanyEmailDraft, []datasource.EntityRef, error) {
	// A human, or an agent holding draft: draft_email reaches this engine too
	// (agentdraftseam.go), so one contact gets one draft whoever asks.
	if err := auth.RequireHumanOrAgentScope(ctx, principal.ScopeDraft); err != nil {
		return commonapi.CompanyEmailDraft{}, nil, err
	}
	// The gates that matter run HERE, in the caller's own composite read: an
	// account they cannot read refuses before a word is written, a contact
	// or deal they cannot see is not in the view to be found, and a project
	// they cannot see refuses the scoped read itself (activities.RequireProjectScope).
	opts, err := ViewOptions(req)
	if err != nil {
		return commonapi.CompanyEmailDraft{}, nil, err
	}
	view, err := s.view.AssembleScoped(ctx, companyID, opts)
	if err != nil {
		return commonapi.CompanyEmailDraft{}, nil, err
	}
	if req.Envelope, err = s.envelopeFor(ctx, view, req); err != nil {
		return commonapi.CompanyEmailDraft{}, nil, err
	}
	in, err := FromView(view, req)
	if err != nil {
		return commonapi.CompanyEmailDraft{}, nil, err
	}
	in.Dossier = s.facts(ctx, companyID)
	grounding, err := in.Grounding()
	if err != nil {
		return commonapi.CompanyEmailDraft{}, nil, err
	}
	// Loaded after the 360 read, so a caller who may not read this account is
	// refused before their voice profile is touched at all.
	voice, err := draftvoice.Load(ctx, s.voice, s.log)
	if err != nil {
		return commonapi.CompanyEmailDraft{}, nil, err
	}
	draft, by, err := Write(ctx, s.lane, in, voice)
	if err != nil {
		return commonapi.CompanyEmailDraft{}, nil, err
	}
	out := wire(draft, by, voice.Degraded, req.Envelope.Language)
	// The scoped read's own report of what the narrowing kept, so the
	// composer's scope line counts what the draft was actually written from.
	out.Scope = view.Scope
	// Nothing here is stored, so there is no ordering to respect — only the
	// one read, over the reasons this draft actually cites.
	if err := briefevidence.Attach(ctx, s.emailRows, briefevidence.FromReasons(out.Reasoning)); err != nil {
		return commonapi.CompanyEmailDraft{}, nil, err
	}
	return out, grounding, nil
}

// wire maps the written draft onto the contract.
//
// draft_ref is deliberately absent. The reply drafter returns one so the voice
// model can learn from what the rep changed — and recording a served draft is
// a WRITE, which this operation does not perform.
func wire(draft Draft, by commonapi.WrittenBy, voiceDegraded bool, lang string) commonapi.CompanyEmailDraft {
	aiWritten := by == commonapi.WrittenByModel
	out := commonapi.CompanyEmailDraft{
		Subject:       draft.Subject,
		Body:          draft.Body,
		GeneratedBy:   by,
		AiGenerated:   &aiWritten,
		Reasoning:     wireReasons(draft.Reasoning),
		VoiceDegraded: &voiceDegraded,
	}
	if len(draft.To) > 0 {
		to := make([]openapi_types.Email, 0, len(draft.To))
		for _, address := range draft.To {
			to = append(to, openapi_types.Email(address))
		}
		out.To = &to
	}
	out.AiDisclosure = draftfloor.AIProvenanceNoticeFor(aiWritten, textlang.Lang(lang))
	out.Language = draftfloor.Reported[commonapi.CompanyEmailDraftLanguage](textlang.Lang(lang))
	return out
}

func wireReasons(reasons []Reason) []commonapi.AccountDraftReason {
	out := make([]commonapi.AccountDraftReason, 0, len(reasons))
	for _, reason := range reasons {
		wired := commonapi.AccountDraftReason{Kind: reason.Kind, Label: reason.Label}
		if reason.EntityID != "" {
			id, err := ids.Parse(reason.EntityID)
			if err != nil {
				// An id that will not parse cannot be opened, so the chip would
				// lead nowhere. The reason still stands without its citation.
				out = append(out, wired)
				continue
			}
			wired.EvidenceRef = &commonapi.CompanyBriefEvidence{
				EntityType: commonapi.CompanyBriefEvidenceEntityType(reason.EntityType),
				EntityId:   openapi_types.UUID(id),
			}
		}
		out = append(out, wired)
	}
	return out
}

// fieldError is the one refusal shape this package answers with, so a bad
// contact_id and a bad deal_id read the same way to a client.
func fieldError(field, message string) error {
	return httperr.Validation(field, "not_found", message)
}
