// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

// The two preview transports, one per send door.
//
// Two handlers rather than one with a nullable anchor, because the two send
// doors are two operations in the contract and a preview that did not mirror
// them would answer about a message shape no endpoint accepts.

import (
	"net/http"

	openapi_types "github.com/oapi-codegen/runtime/types"

	activitiesapi "github.com/margince/margince/backend/internal/contracts/activities"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/platform/commsauthzwire"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/kernel/correspondence"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/optional"
	"github.com/margince/margince/backend/internal/shared/ports/commsauthz"
)

// PreviewSendAuthorization implements POST /activities/{id}/send-email:preview.
func (h Handlers) PreviewSendAuthorization(w http.ResponseWriter, r *http.Request, id commonapi.Id) {
	var req activitiesapi.PreviewSendRequest
	if !httperr.Decode(w, r, &req) {
		return
	}
	in, err := previewInputFrom(req.To, (*string)(req.CommunicationContext), req.MarketingPurpose, req.ConsentPurpose, req.Evidence, req.RecipientCountries)
	if err != nil {
		writeStoreErr(w, r, err)
		return
	}
	in.Subject, in.Body, in.HTMLBody = optional.OrEmpty(req.Subject), optional.OrEmpty(req.Body), optional.OrEmpty(req.HtmlBody)
	in.AttachmentIDs = attachmentIDsFrom(req.AttachmentIds)
	h.answerPreview(w, r, FromActivity(pathID[ids.ActivityKind](id)), in)
}

// PreviewAccountSendAuthorization implements POST /emails:preview.
func (h Handlers) PreviewAccountSendAuthorization(w http.ResponseWriter, r *http.Request) {
	var req activitiesapi.PreviewAccountSendRequest
	if !httperr.Decode(w, r, &req) {
		return
	}
	links := linkInputsOf(&req.Links)
	if len(links) == 0 {
		// The same refusal the account send gives, for the same reason: nothing
		// in this stack validates a request against the schema's minItems, and
		// an origin with no links resolves to NoSendOriginError — which reads
		// as a composition defect rather than the caller's missing field.
		writeStoreErr(w, r, &RequiredFieldError{Field: fieldLinks})
		return
	}
	in, err := previewInputFrom(req.To, (*string)(req.CommunicationContext), req.MarketingPurpose, req.ConsentPurpose, req.Evidence, req.RecipientCountries)
	if err != nil {
		writeStoreErr(w, r, err)
		return
	}
	in.Subject, in.Body, in.HTMLBody = optional.OrEmpty(req.Subject), optional.OrEmpty(req.Body), optional.OrEmpty(req.HtmlBody)
	in.AttachmentIDs = attachmentIDsFrom(req.AttachmentIds)
	h.answerPreview(w, r, FromAccount(links), in)
}

// answerPreview is the half both doors share.
func (h Handlers) answerPreview(w http.ResponseWriter, r *http.Request, origin SendOrigin, in PreviewSendInput) {
	set, err := h.store.PreviewSend(r.Context(), origin, in, h.preview)
	if err != nil {
		writeStoreErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, previewResponse(set))
}

// previewInputFrom decodes the claim through sendContextFrom, the same decoder
// the real send uses, so a category this preview accepts is one the send
// accepts and a controller-only category is refused identically.
func previewInputFrom(to []openapi_types.Email, category, marketing, purpose *string, evidence *commonapi.CommunicationEvidence, countries *[]commonapi.RecipientCountry) (PreviewSendInput, error) {
	claimed, err := sendContextFrom(category, marketing, nil, evidence)
	if err != nil {
		return PreviewSendInput{}, err
	}
	if claimed.evidence.RecipientCountries, err = countryOverridesFrom(countries); err != nil {
		return PreviewSendInput{}, err
	}
	recipients := make([]string, 0, len(to))
	for _, addr := range to {
		recipients = append(recipients, string(addr))
	}
	return PreviewSendInput{
		Recipients:       recipients,
		Context:          claimed.category,
		LegacyPurposeKey: optional.OrEmpty(purpose),
		MarketingPurpose: claimed.marketing,
		Evidence:         claimed.evidence,
	}, nil
}

// previewResponse renders the decision set onto the wire.
//
// The mode travels with each recipient because it changes what the answer
// MEANS: under observe a deny still sends, and a composer that drew it as a
// refusal would be showing a rollout position as a rule.
//
// So does the authority level, for the same kind of reason: it says whether the
// refusal is anybody's to lift. Both are answers this engine already holds, and
// a surface that re-derived either would be a second implementation of a rule
// that decides whether mail reaches a contact.
func previewResponse(preview SendPreview) activitiesapi.SendAuthorizationPreview {
	// In the order the review and the 409 rank refusals, so the first refused
	// recipient is the one every surface explains.
	set := preview.Decisions.RankedForSender()
	out := activitiesapi.SendAuthorizationPreview{
		Allowed:         set.Allowed(),
		Recipients:      make([]activitiesapi.SendAuthorizationPreviewRecipient, 0, len(set.Decisions)),
		ContentFindings: wireContentFindings(preview.ContentFindings),
	}
	for _, d := range set.Decisions {
		entry := activitiesapi.SendAuthorizationPreviewRecipient{
			Address:    openapi_types.Email(d.Recipient.Email),
			Verdict:    activitiesapi.SendAuthorizationPreviewRecipientVerdict(d.Verdict),
			ReasonCode: d.ReasonCode,
			Provision:  commsauthzwire.Provision(d.ProvisionFor(d.ReasonCode)),
			Provisions: commsauthzwire.Provisions(d.ProvisionsFor(d.ReasonCode)),
		}
		if len(d.Evidence.FooterFindings) > 0 {
			entry.FooterFindings = commsauthzwire.FooterFindings(d.Evidence.FooterFindings)
		}
		if preview.readableSubjects[previewSubject{kind: d.SubjectKind, id: d.SubjectID}] {
			entry.EvidenceSubject = &commonapi.CommunicationEvidenceSubject{
				EntityId:   openapi_types.UUID(d.SubjectID),
				EntityType: commonapi.CommunicationEvidenceSubjectEntityType(d.SubjectKind),
			}
		}
		if d.Resolved != "" {
			resolved := commonapi.CommunicationContext(d.Resolved)
			entry.ResolvedCategory = &resolved
		}
		// The sender's own pick, beside the engine's reading. An unproven claim
		// never reaches Resolved, so the composer reads this one to name the
		// gap the sender can close, such as the deal a follow-up needs.
		if d.Requested != "" {
			requested := commonapi.CommunicationContext(d.Requested)
			entry.RequestedCategory = &requested
		}
		if len(d.SupportedAlternatives) > 0 {
			alternatives := make([]commonapi.CommunicationContext, 0, len(d.SupportedAlternatives))
			for _, c := range d.SupportedAlternatives {
				alternatives = append(alternatives, commonapi.CommunicationContext(c))
			}
			entry.SupportedAlternatives = &alternatives
		}
		if d.LawfulBasisMissing {
			missing := true
			entry.LawfulBasisMissing = &missing
		}
		if d.AsksCountry && preview.writableSubjects[previewSubject{kind: d.SubjectKind, id: d.SubjectID}] {
			ask := true
			entry.AskCountry = &ask
		}
		if !d.ConsentPurpose.IsZero() {
			purpose := openapi_types.UUID(d.ConsentPurpose)
			entry.ConsentPurposeId = &purpose
		}
		if preview.NewContacts[correspondence.Fold(d.Recipient.Email)] {
			newContact := true
			entry.NewContact = &newContact
		}
		if d.Basis != "" {
			basis := string(d.Basis)
			entry.Basis = &basis
		}
		if d.Mode != "" {
			mode := activitiesapi.SendAuthorizationPreviewRecipientMode(d.Mode)
			entry.Mode = &mode
		}
		// Whose decision this is, resolved HERE from the reason code rather than
		// by the surface reading it. A composer that mapped reason codes to
		// liftability would hold a second copy of commsauthz.LevelForReason, and
		// the copy that stopped matching would offer a rep a button that cannot
		// lawfully be pressed — or hide one they are entitled to.
		decidedBy := activitiesapi.SendAuthorizationPreviewRecipientDecidedBy(
			commsauthz.LevelForReason(d.ReasonCode))
		entry.DecidedBy = &decidedBy

		// The two answers a surface actually draws with, each folding inputs the
		// engine already weighs together. Sent rather than derived for the same
		// reason as decidedBy: recombining verdict, mode and absoluteness in a
		// browser is a second implementation of the rule that decides whether
		// mail reaches a contact.
		refuses := d.WouldRefuse(d.Mode)
		entry.WouldRefuse = &refuses
		overrulable := d.OverrulableForOneMessage()
		entry.CanBeOverruled = &overrulable
		out.Recipients = append(out.Recipients, entry)
	}
	return out
}

// wireContentFindings renders the draft findings, empty rather than null.
func wireContentFindings(findings []DraftContentFinding) *[]activitiesapi.DraftContentFinding {
	out := make([]activitiesapi.DraftContentFinding, 0, len(findings))
	for _, f := range findings {
		wire := activitiesapi.DraftContentFinding{
			Requirement: activitiesapi.DraftContentFindingRequirement(f.Requirement),
			Detail:      f.Detail,
		}
		if len(f.Words) > 0 {
			words := f.Words
			wire.Words = &words
		}
		if f.Language != "" {
			language := f.Language
			wire.Language = &language
		}
		if f.Country != "" {
			country := f.Country
			wire.Country = &country
		}
		wire.Provision = commsauthzwire.Provision(f.Provision)
		out = append(out, wire)
	}
	return &out
}
