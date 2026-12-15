// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package commsauthz

import (
	"context"
	"time"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

// Basis is what makes a message lawful. It is EVIDENCE, not consent: seven of
// the eight are things that happened and were recorded, and only BasisConsent
// is somebody agreeing to something.
type Basis string

const (
	// BasisContract is a live contract or customer relationship.
	BasisContract Basis = "contract"
	// BasisPrecontractRequest is a request the subject made before contracting.
	BasisPrecontractRequest Basis = "precontract_request"
	// BasisSubjectInitiatedCorrespondence is the subject having written first.
	BasisSubjectInitiatedCorrespondence Basis = "subject_initiated_correspondence"
	// BasisLegitimateInterests carries an assessment, and never covers marketing.
	BasisLegitimateInterests Basis = "legitimate_interests"
	// BasisLegalObligation is a duty the controller must discharge.
	BasisLegalObligation Basis = "legal_obligation"
	// BasisVitalOrSecurityInterest covers a security or safety notice.
	BasisVitalOrSecurityInterest Basis = "vital_or_security_interest"
	// BasisConsent is the subject's own purpose-specific agreement.
	BasisConsent Basis = "consent"
	// BasisExistingCustomerException is the narrow own-similar-products lane.
	BasisExistingCustomerException Basis = "existing_customer_exception"
)

// Verdict is what the engine answered.
type Verdict string

const (
	// VerdictAllow sends.
	VerdictAllow Verdict = "allow"
	// VerdictDeny refuses, and the reason code says why.
	VerdictDeny Verdict = "deny"
	// VerdictReview means nobody has established this either way. It is not a
	// soft allow: it does not send, and it names the work that would settle it.
	VerdictReview Verdict = "review"
)

// Phase is when the question was asked. Preview is deliberately absent — a
// preview authorizes nothing and is never persisted, so it is not a phase a
// decision row can carry.
type Phase string

const (
	// PhaseStaging is the decision taken as the message is written down.
	PhaseStaging Phase = "staging"
	// PhaseTransmit is the decision taken immediately before provider I/O.
	PhaseTransmit Phase = "transmit"
)

// Mode is how much authority the engine's answer carries for one category.
type Mode string

const (
	// ModeObserve records the decision and lets the old gate rule.
	ModeObserve Mode = "observe"
	// ModeWarn explains the disagreement without changing the outcome.
	ModeWarn Mode = "warn"
	// ModeEnforce lets the decision control staging and transmission.
	ModeEnforce Mode = "enforce"
)

// Evidence names sources and rendered-footer findings. Only the footer digest
// and finding codes are persisted; FooterPreview is transient review text.
// Every field is optional: which ones a category needs is the validator's
// question, not this type's.
type Evidence struct {
	// FooterFindings are server-derived omissions in the rendered message.
	FooterFindings []FooterFinding
	FooterPreview  []string
	PolicyRevision string
	FooterDigest   string
	ActivityID     ids.UUID
	DealID         ids.UUID
	InvoiceID      ids.UUID
	ContractID     ids.UUID
	// ConsentEventID is the proof row a marketing allow stands on.
	ConsentEventID ids.UUID
	// BasisID is a durable communication_basis row.
	BasisID ids.UUID
	// LeadID is the lead a controller message is filed under. Only the
	// controller lane sets it; no send door maps it from a request. When set,
	// the engine decides about that lead alone, at staging and at transmit, and
	// refuses a recipient address the lead does not hold.
	LeadID ids.UUID
	// AuthoredOffer says the words the sender wrote make an offer. The engine
	// sets it at staging from the Authored* request fields; transmit reads
	// the staged value, because the delivery keeps no authored text.
	AuthoredOffer bool
	// QuotedSubjectOffer says only the subject reads as an offer, and it
	// carries the anchor's subject over. Staging settles it per recipient:
	// the subject is quoted for the one who wrote the anchor, authored for
	// everyone else. Never stored.
	QuotedSubjectOffer bool
	// QuotedAnchorID is the mail a quoted subject was carried over from, kept
	// on the staged row so transmit asks again whether the recipient wrote it.
	QuotedAnchorID ids.UUID
	// RecipientCountries are the countries the sender stated for this
	// message's recipients. On a decision it holds that recipient's entry
	// alone, which is what staging stores and transmit reads back.
	RecipientCountries []CountryOverride
}

// Request is one message put to the engine.
type Request struct {
	// Recipients carries To, Cc and Bcc merged. A blind copy is blind to the
	// other recipients and never to the engine.
	Recipients []connector.Recipient
	// Context is the category the caller CLAIMS. Empty is honest: a caller
	// that does not know says so, and resolution works it out from the origin.
	Context Category
	// LegacyPurposeKey is the deprecated consent_purpose. It never authorizes
	// by itself; resolution maps it conservatively and records that it did.
	LegacyPurposeKey string
	// MarketingPurpose names the topic a marketing send is for.
	MarketingPurpose string
	// OperatorReason is what a human typed when the first message was genuinely
	// ambiguous. It is recorded, and it grants nothing.
	OperatorReason string
	// Evidence is the typed record references the caller can name.
	Evidence Evidence
	// AnchorActivityID is the message being replied to, zero when there is none.
	AnchorActivityID ids.UUID
	// ThreadKey names the conversation when the anchor itself is gone.
	//
	// Staging has the anchor; transmit does not, because communication_decision
	// records none. The delivery row carries thread_key, so the transmit phase
	// names the thread directly and reaches the same evidence. Set one or the
	// other — the anchor is preferred, since it is what the caller actually
	// pointed at.
	ThreadKey string
	// Links are the records this message is filed under.
	Links []ids.UUID
	// Subject and Body are fingerprinted, never stored on the decision.
	Subject string
	Body    string
	// AuthoredSubject and AuthoredBody are what the sender wrote, without the
	// signature and footer a send adds. Empty for a notice no sender wrote.
	AuthoredSubject string
	AuthoredBody    string
	// AuthoredHTML is the markup the sender wrote beside the plain body. A
	// client shows it, so its visible text is read for an offer too.
	AuthoredHTML string
	// AuthoredFileNames are the names of the files the sender attached, which
	// say what a message offers as plainly as its body does.
	AuthoredFileNames []string
	// HTMLBody is the markup alternative, carried for the reason
	// TransmitRequest carries it: the fingerprint stamped here is what the
	// transmit phase compares against, so a field missing from one side is a
	// field neither side can notice changing.
	HTMLBody string
	// OmitsAdvertisingDuties says the caller composed this body without the
	// marketing-only disclosures and the unsubscribe surface. Staging refuses
	// it when a recipient resolves to marketing. False makes no claim, for a
	// caller that composes no such footer.
	OmitsAdvertisingDuties bool
	// CarriesAdvertisingDuties says the caller composed this body with them.
	// Staging records it, so transmit never re-derives what the body held.
	CarriesAdvertisingDuties bool
	// SendingEntity is the legal entity the message goes out for. Staging
	// resolves it from the sender; transmit reads the one staging stored, and
	// never the principal the dispatcher runs as. Zero means unknown, and then
	// nothing that is scoped to an entity can allow the message.
	SendingEntity ids.UUID
	// DeliveryID is the delivery being decided. The engine sets it from its own
	// argument at staging and from the transmit request; a caller's is replaced.
	DeliveryID ids.UUID
	// SendingMember is the member whose mailbox sends the message. The engine
	// sets it, from the signed-in sender at staging and from the delivery row at
	// transmit; a caller's value is replaced. Only that member's own standing
	// marks on a contact can count, so zero means none do.
	SendingMember ids.UUID
	// Addressees is how many recipients the whole message has, To, Cc and Bcc
	// together. The engine sets it from the recipient list it was given. A
	// member's mark counts only when it is one, so zero admits nothing on a mark.
	Addressees int
}

// ExistingCustomerGround is the sale and the collection-notice declaration a
// marketing message went out on without consent.
type ExistingCustomerGround struct {
	NoticeID ids.UUID
	OfferID  ids.UUID
	SoldAt   time.Time
}

// Decision is the engine's answer about ONE recipient at ONE phase.
type Decision struct {
	Recipient   connector.Recipient
	SubjectKind string
	SubjectID   ids.UUID
	Phase       Phase
	Requested   Category
	Resolved    Category
	Verdict     Verdict
	ReasonCode  string
	Basis       Basis
	Evidence    Evidence
	// Country is the recipient's country whose marketing rules judged this
	// decision, empty for the baseline. CountrySource says where it came from.
	Country       string
	CountrySource string
	Suppression   string
	Mode          Mode
	// LegacyVerdict is what the old purpose gate said, so a disagreement is
	// visible in the row rather than only in a metric.
	LegacyVerdict string
	// OverrideID names the communication_override that flipped a machine
	// refusal to allow, or the zero UUID when none did.
	//
	// IN-MEMORY ONLY, and no production reader consumes it today: the durable
	// trail is reason_code 'allowed_by_override' on communication_decision plus
	// the vouching seat and level in audit_log from the Allow write, which
	// survives erasure. What earns the field its place is that it is the only
	// observable of WHICH row answered, and a subject can hold several live
	// vouches for one category after a merge — so the tests pinning
	// liveOverride's strongest-by-authority ordering assert on this and nothing
	// else could. A recency-ordered read passed every other assertion.
	//
	// The day an operator needs that answer off a stored row rather than a
	// decision in flight, this becomes a communication_decision column; until
	// then it is deliberately not one, because a column nothing reads is a
	// column the next author takes for a specification.
	OverrideID ids.UUID

	// PurposeID is the purpose this send itself resolved to, when resolution
	// read one off a purpose key (legacyVerdictFor, decideLeadOnItsRecord) —
	// nil on the evidence arms, which never consult a purpose key at all. It
	// is the same value applySuppression already compares a narrow stop's own
	// purpose against; carrying it here is what lets a REVIEW opened from this
	// decision ask the identical question later, once the local it started as
	// would otherwise have been discarded (aStopThatBindsTheMessage,
	// consent/reviewcontext.go).
	PurposeID *ids.UUID

	// SendingEntity and PurposeKey are what this decision was taken for, and
	// are stored on its row so transmit asks about the same entity and purpose.
	SendingEntity ids.UUID
	PurposeKey    string
	// ExistingCustomer is set when the message is allowed on the
	// existing-customer route.
	ExistingCustomer *ExistingCustomerGround

	// SupportedAlternatives are the reasons the record would carry when the
	// claimed one fails. Only a preview fills them, and none is ever applied:
	// the sender switches the reason and the engine is asked again.
	SupportedAlternatives []Category

	// LawfulBasisMissing says the recipient's or the sender's pack has no
	// legitimate-interest basis and the record holds neither their consent nor an agreement with
	// them. Only a preview fills it, and it refuses nothing: the screen warns.
	LawfulBasisMissing bool
	// ConsentPurpose is the purpose a consent request to a LawfulBasisMissing
	// recipient would ask about, zero when none can be asked.
	ConsentPurpose ids.UUID

	// AsksCountry says the recipient's country could turn this refusal into an
	// allow. The record states none, the refusal is for want of marketing
	// consent, and an installed pack is opt-out. Only a preview fills it.
	AsksCountry bool

	// Citations are the provisions shown for each code, resolved when the
	// decision was taken: the recipient's pack's first, then the sending
	// entity's. A review stores what it shows, so a later pack never rewrites it.
	Citations map[string][]Provision
}

// DecisionSet holds the per-recipient answers for one delivery and phase.
type DecisionSet struct {
	Decisions []Decision
}

// Allowed reports whether the whole message may go.
//
// It is a conjunction, and that is a decision rather than an oversight: one
// denied recipient refuses the message rather than quietly sending a smaller
// version of it. A rep who wrote to four contacts and reached three, without
// being told which, has been lied to about what happened.
func (s DecisionSet) Allowed() bool {
	if len(s.Decisions) == 0 {
		return false
	}
	for _, d := range s.Decisions {
		if d.Verdict != VerdictAllow {
			return false
		}
	}
	return true
}

// OwesAdvertisingDuties reports whether the one body sent to every recipient
// must carry the advertising duties. It must when the engine reads the message
// as marketing to a recipient it identified. An address no record answers for
// is refused for want of a subject, never advertised to.
//
// A recipient whose refusal binds gets the message only through a send anyway.
// That send goes out as the claimed kind, so such a recipient counts only under
// a marketing claim or none. A refusal that does not bind may still send.
func (s DecisionSet) OwesAdvertisingDuties(claimed Category) bool {
	asClaimed := claimed != "" && claimed != CategoryMarketing
	for _, d := range s.Decisions {
		if d.SubjectKind == "" || d.Resolved != CategoryMarketing {
			continue
		}
		if asClaimed && d.WouldRefuse(d.Mode) {
			continue
		}
		return true
	}
	return false
}

// AllowedByOverride returns this decision flipped to allow, naming the override
// row that did it. The caller has already checked CanBeOverruled and that a
// qualifying override exists; this only records the outcome.
func (d Decision) AllowedByOverride(id ids.UUID) Decision {
	d.Verdict = VerdictAllow
	d.ReasonCode = ReasonAllowedByOverride
	d.OverrideID = id
	return d
}

// Denied returns the decisions that refused, for a message that names them.
func (s DecisionSet) Denied() []Decision {
	var out []Decision
	for _, d := range s.Decisions {
		if d.Verdict != VerdictAllow {
			out = append(out, d)
		}
	}
	return out
}

// TransmitRequest is one delivery, about to reach a provider.
type TransmitRequest struct {
	DeliveryID ids.UUID
	// Attempt is the dispatcher's own counter, already incremented for this
	// try. It is the freshness clock: a ticket is current only for the attempt
	// that wrote it, so a crash between the decision and the provider call
	// leaves a row that cannot be mistaken for the next attempt's.
	Attempt    int
	Recipients []connector.Recipient
	// PurposeKey is the legacy consent purpose the delivery was staged with.
	PurposeKey string
	Subject    string
	Body       string
	// HTMLBody is the markup alternative, empty for a plain-text send. It is
	// part of the request because it is part of the MESSAGE: a client rendering
	// markup shows this and not Body, so a fingerprint that ignored it would
	// leave the half most recipients read outside what was authorized.
	HTMLBody string
}

// TransmitTicket is what a dispatcher must hold before it calls a provider.
type TransmitTicket struct {
	DeliveryID    ids.UUID
	Attempt       int
	DecisionSetID ids.UUID
	Allowed       bool
	Reason        string
	// ConsentRefused says the engine refused this message ON CONSENT GROUNDS,
	// as distinct from every other reason a transmit can be refused.
	//
	// THE DISTINCTION IS LOAD-BEARING and exists for exactly one caller. A
	// named human's recorded decision authorizes a message the engine refused
	// about its RECIPIENTS — that is what they were shown and what they signed
	// for. It authorizes nothing else: a message edited after it was checked is
	// refused for a reason nobody has looked at, and a delivery that could
	// waive every refusal because it carries an instruction would send the
	// wrong message under somebody's name.
	//
	// False on an allowed ticket, on a refusal about anything but consent, and
	// on a refusal no exception answers (DecisionSet.ExceptionMayAnswer).
	ConsentRefused bool
	// Fingerprint digests everything the ticket was decided on: each
	// recipient's decision, country and rule pack, and the ticket's answer. A
	// recheck at the wire keeps the ticket only when its fingerprint is equal.
	Fingerprint string
}

// Current reports whether this ticket authorizes THIS attempt of THIS
// delivery. A zero set id means no decision was ever recorded; a stale attempt
// means the decision belongs to an earlier try. Both are refusals, and the
// dispatcher asks before it transmits.
func (t TransmitTicket) Current(deliveryID ids.UUID, attempt int) bool {
	return t.DecisionSetID != ids.UUID{} && t.DeliveryID == deliveryID && t.Attempt == attempt
}

// TransmitPermit keeps the stop ordering in force through provider handoff.
// The dispatcher closes it before recording a receipt or a new stop.
type TransmitPermit interface {
	Ticket() TransmitTicket
	Ready(context.Context) error
	Close(context.Context)
}
