// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contactdraft

// The service: one gated composite read, one grounded write, no transaction.
//
// There is no pool here and no store with a write method, which is the
// zero-write guarantee stated as a dependency rather than as a rule. A
// contributor who wanted this endpoint to persist something would have to add a
// field to this struct first.

import (
	"context"
	"fmt"
	"log/slog"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/margince/margince/backend/internal/compose/briefevidence"
	"github.com/margince/margince/backend/internal/compose/contact360"
	"github.com/margince/margince/backend/internal/compose/draftcore"
	"github.com/margince/margince/backend/internal/compose/draftvoice"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	contactsapi "github.com/margince/margince/backend/internal/contracts/contacts"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/draftreason"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/draftfloor"
	"github.com/margince/margince/backend/internal/shared/kernel/greetingregister"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/textlang"
	"github.com/margince/margince/backend/internal/shared/ports/datasource"
)

// Assembler is the caller's own composite read of the contact — the same seam
// the relationship brief uses, for the same reason: a draft may only mention
// records this caller could open, and one gated read already answers that.
// The scoped form is what a draft about one project reads: correspondence
// filed under another project is not in the view to be drawn on.
type Assembler interface {
	AssembleScoped(ctx context.Context, contactID ids.ContactID, opts contact360.AssembleOptions) (contactsapi.Contact360, error)
}

// Request is the transport's body, narrowed to what the writer needs.
type Request struct {
	Subject string
	Intent  string
	// RewriteOf is the draft the composer is showing; empty is a first draft.
	RewriteOf string
	// Language is the language the caller chose, Unknown to read it from the record.
	Language textlang.Lang
	// ProjectID names the body of work the message is about. When set, the
	// draft is grounded in the 360 scoped to that project and the project's
	// own facts are folded in; nil is the contact in general.
	ProjectID *ids.ProjectID
	// DealID names the deal the message is about. Nil leaves the choice to the
	// record, which leads with the open deal closing soonest.
	DealID *ids.DealID
	// AlsoTo are further contacts the same message goes to, after this one.
	AlsoTo []ids.ContactID
	// AboutActivityID names the activity the message follows up.
	AboutActivityID *ids.ActivityID
	// Envelope is the correspondence this draft is written into: the language
	// it must be in, where the conversation stands, the current time, and who
	// is writing it. Resolved by the caller, never by the model.
	//
	// The sender identity in it is what the model needs to know who "I" is —
	// it is NOT a sign-off. The draft still carries none, because the composer
	// knows who is signed in and a server that guessed would sometimes sign
	// with the wrong contact's name.
	//
	// The recipient is not here: the contact in the path IS the recipient, which
	// is what separates this from the account drafter.
	Envelope draftfloor.Envelope
}

// Service writes one draft per call.
type Service struct {
	view     Assembler
	lane     Completer
	envelope *draftfloor.Resolver
	// voice reads the sender's own Voice DNA. It is the READ seam, not the
	// voice store: this package promises to write nothing, and a store handed
	// in whole would carry the learning-signal writes with it.
	voice draftvoice.Reader
	log   *slog.Logger
	// emailRows opens the messages the draft's reasons cite. This service holds
	// no pool and no transaction of its own, so the reader is injected rather
	// than built here.
	emailRows briefevidence.Reader
	// others resolves AlsoTo under the caller's row scope.
	others CoRecipients
	// aboutReader resolves AboutActivityID under the caller's content gate.
	aboutReader AboutActivities
	// loggedTouches reads the newest note or past meeting past the timeline page.
	loggedTouches draftcore.LoggedTouchReader
}

// WithLoggedTouches binds the read of the newest logged touch on the contact.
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

// NewService binds the draft to the composite read it is grounded in and the
// model lane that writes it. lane may be nil: that is a deployment running no
// model, and the deterministic floor is the answer.
func NewService(view Assembler, lane Completer) *Service {
	return &Service{view: view, lane: lane, envelope: draftfloor.NewResolver()}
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

// WithVoice binds the sender's voice profile read, so a rep who has built one
// gets their own writing here and not only when they answer a mail. Without it
// the draft is written under the shared rules alone, which is what a
// deployment with no voice lane has.
func (s *Service) WithVoice(reader draftvoice.Reader, log *slog.Logger) *Service {
	s.voice = reader
	s.log = log
	return s
}

// groupRegister is the one register the message takes: the path contact's and
// every further recipient's, decided together.
func groupRegister(contact commonapi.Contact, alsoTo []CoRecipientIn) greetingregister.Register {
	each := []greetingregister.Register{greetingregister.Of(contact.GreetingRegister)}
	for _, other := range alsoTo {
		each = append(each, other.Register)
	}
	return greetingregister.Shared(each...)
}

// Draft writes one email, and names the records it was written from so a
// caller that keeps it can re-prove them. It performs no write of any kind.
func (s *Service) Draft(
	ctx context.Context, contactID ids.ContactID, req Request,
) (commonapi.CompanyEmailDraft, []datasource.EntityRef, error) {
	// A human, or an agent holding draft: draft_email reaches this engine too
	// (agentdraftseam.go), so one contact gets one draft whoever asks.
	if err := auth.RequireHumanOrAgentScope(ctx, principal.ScopeDraft); err != nil {
		return commonapi.CompanyEmailDraft{}, nil, err
	}
	// The gates that matter run HERE, in the caller's own composite read: a
	// contact they cannot read refuses before a word is written, a deal or
	// claim they cannot see is not in the view to be found, and a project they
	// cannot see refuses the scoped read itself (activities.RequireProjectScope).
	view, err := s.view.AssembleScoped(ctx, contactID, contact360.AssembleOptions{
		ProjectID: req.ProjectID, DealID: req.DealID, WrittenByHumanOnly: true, PartyOnly: true,
	})
	if err != nil {
		return commonapi.CompanyEmailDraft{}, nil, err
	}
	zone := s.envelope.Zone(ctx)
	logged, err := draftcore.WithNewestLogged(ctx, s.loggedTouches,
		draftcore.LoggedOn{RecordType: "contact", ID: contactID.UUID, ProjectID: req.ProjectID}, s.envelope.Now(), nil)
	if err != nil {
		return commonapi.CompanyEmailDraft{}, nil, err
	}
	alsoTo, err := s.coRecipients(ctx, contactID, req.AlsoTo)
	if err != nil {
		return commonapi.CompanyEmailDraft{}, nil, err
	}
	salutation := draftfloor.SalutationValue(view.Contact.Salutation)
	if len(alsoTo) > 0 {
		salutation = ""
	}
	_, first, last := recipientNames(view.Contact)
	req.Envelope = s.envelope.Resolve(ctx,
		draftfloor.Written{
			CoRecipients: len(alsoTo),
			Recipient:    draftfloor.GreetingRecipient{RecordType: "contact", ID: contactID.UUID, Name: view.Contact.FullName, FirstName: first, LastName: last},
			Chosen:       req.Language, Greeting: groupRegister(view.Contact, alsoTo),
			Salutation: salutation,
			Thread:     languageEvidence(view, s.envelope.Now(), zone),
			Rewrite:    req.RewriteOf, Purpose: req.Intent, DraftSubject: req.Subject,
		},
		ConversationState(view, s.envelope.Now(), zone, logged...)).InZone(zone)
	in := FromView(view, req)
	in.AlsoTo = alsoTo
	if req.AboutActivityID != nil {
		if in.About, err = s.aboutActivity(ctx, *req.AboutActivityID, req.Envelope); err != nil {
			return commonapi.CompanyEmailDraft{}, nil, err
		}
		in.Recent = withoutActivity(in.Recent, in.About.ID)
	}
	// A project the caller can see but this contact is not part of is not a
	// body of work a message to them can be about.
	if req.ProjectID != nil && in.Project == nil {
		return commonapi.CompanyEmailDraft{}, nil, httperr.Validation("project_id", "not_found",
			"that project is not one this contact is part of, or you cannot see it")
	}
	// The pinned read finds the deal only where it is open, this contact holds
	// a seat and the caller may read it. Every miss is one 404, so a deal the
	// caller cannot see reads the same as one that does not exist.
	if req.DealID != nil && (in.Deal == nil || in.Deal.ID != req.DealID.String()) {
		return commonapi.CompanyEmailDraft{}, nil, fmt.Errorf(
			"that deal is not an open deal this contact sits on, or you cannot see it: %w", apperrors.ErrNotFound)
	}
	// A contact with a meeting booked is not offered the booking page again.
	if in.Meeting != nil {
		in.Envelope.BookingLink = ""
	}
	grounding, err := in.Grounding()
	if err != nil {
		return commonapi.CompanyEmailDraft{}, nil, err
	}
	// Loaded after the 360 read, so a caller who may not read this contact is
	// refused before their voice profile is touched at all.
	voice, err := draftvoice.Load(ctx, s.voice, s.log)
	if err != nil {
		return commonapi.CompanyEmailDraft{}, nil, err
	}
	draft, by, err := Write(ctx, s.lane, in, voice)
	if err != nil {
		return commonapi.CompanyEmailDraft{}, nil, err
	}
	out := Wire(draft, by, voice.Degraded, req.Envelope.Language, req.Intent)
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

// Wire maps the written draft onto the contract.
//
// draft_ref is deliberately absent. The reply drafter returns one so the voice
// model can learn from what the rep changed — and recording a served draft is a
// WRITE, which this operation does not perform.
//
// Exported because the LEAD drafter answers the same contract type from the
// same writer, and a second mapping of one Draft onto one CompanyEmailDraft is
// two answers to one question — including which of them stamps the AI
// provenance notice, which is the half a reader would notice missing.
//
// lang is the DRAFT's language, from the envelope its caller resolved. The two
// callers resolve their own, so a wire mapper that looked for one would be a
// second resolver. intent is the drafting instruction, which may name the
// message's reason (draftreason).
func Wire(draft Draft, by commonapi.WrittenBy, voiceDegraded bool, lang, intent string) commonapi.CompanyEmailDraft {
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
	if reason := draftreason.ForInstruction(intent); reason != "" {
		wire := commonapi.CommunicationContext(reason)
		out.CommunicationContext = &wire
	}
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
