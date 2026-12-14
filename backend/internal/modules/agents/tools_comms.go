// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package agents

// The communication verbs on the MCP surface (crm.yaml x-mcp-tool):
// draft_email / check_availability are 🟢 (propose, never commit);
// send_email / send_message are 🟢 with scope send. A passport
// without send is refused, and a tier floor stages them for approval instead. The
// module never touches activities' internals: compose injects the
// Comms seam, which delegates to the SAME store methods the HTTP
// transport uses.

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/platform/draftreason"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/ports/baselanguage"
	"github.com/margince/margince/backend/internal/shared/ports/datasource"
	"github.com/margince/margince/backend/internal/shared/ports/mcp"
)

// Comms is the seam onto the activities module's email + scheduling
// paths; compose implements it over the one store both transports use.
type Comms interface {
	DraftEmail(ctx context.Context, anchor ids.UUID, intent string) (subject, body string, err error)
	// DraftCompanyEmail composes the FIRST message to a record, where
	// DraftEmail can only continue a thread that already exists. It takes the
	// records the conversation would be filed under instead of an anchor —
	// the same shape SendCompanyEmail takes, for the same reason: there is no
	// prior message, and the product refuses to fabricate a placeholder
	// activity to obtain one (ADR-0087).
	//
	// It drafts through the engine the web composer uses for the same record,
	// and leaves the draft for the human the agent acts for to review.
	DraftCompanyEmail(ctx context.Context, links []RecordLink, intent string) (FirstDraft, error)
	SendEmail(ctx context.Context, anchor ids.UUID, in SendEmailArgs) (SendEmailResult, error)
	// SendCompanyEmail starts a NEW conversation instead of continuing one
	// (ADR-0087). It takes no anchor — there is no prior message, and the
	// product refuses to fabricate a placeholder activity to obtain one — so
	// the records the message is filed under are named instead of inherited.
	SendCompanyEmail(ctx context.Context, links []RecordLink, in SendEmailArgs) (SendEmailResult, error)
	// SendMessage replies on a captured channel conversation. It takes no
	// addressee: the recipient is the contact the anchor conversation is with,
	// resolved server-side, so a reply can only reach the human who opened it.
	SendMessage(ctx context.Context, anchor ids.UUID, in SendMessageArgs) (SendMessageResult, error)
	// ChannelKinds reports whether an activity kind is a messaging-channel
	// conversation send_message may reply on. The send_message resolver needs
	// the exact answer activities.IsChannelKind gives — the same test the
	// store's own SendMessage refuses on — but this module may not import
	// activities directly (modules never import a sibling), so the seam
	// carries it. Embedded rather than declared inline because the REST door
	// reaches that resolver holding the question alone (commandcomms.go).
	ChannelKinds
	Availability(ctx context.Context, host *ids.UUID, from, to time.Time, durationMinutes int) (AvailabilityResult, error)
}

type SendEmailArgs struct {
	To             []string `json:"to"`
	Cc             []string `json:"cc"`
	Subject        string   `json:"subject"`
	Body           string   `json:"body"`
	ConsentPurpose string   `json:"consent_purpose"`
	// ScheduledAt defers the send to an instant instead of now (ADR-0104).
	// Empty sends immediately, which is what every caller meant before this
	// field existed.
	//
	// The approval a scheduled send needs is the one it already needs: this is
	// still 🟡, still staged, and the token is redeemed when the message is
	// SCHEDULED — inside the minutes-scale window ADR-0036 pins, rather than
	// stretched across the deferral. What protects the fire is that every live
	// gate runs again there.
	ScheduledAt string `json:"scheduled_at,omitempty"`
	// ScheduledTZ is the IANA zone the moment was chosen in, required with it.
	ScheduledTZ     string                   `json:"scheduled_tz,omitempty"`
	ScheduledIntent *crmcontracts.IntentTime `json:"scheduled_intent,omitempty"`
	SendContextArgs
}

// SendContextArgs is what a caller says about WHY it is writing, shared by the
// three send tools so the surface asks one question one way.
//
// An agent may PROPOSE a category; it cannot set a basis, an exception, or one
// of the five categories reserved for the installation's own notices — the send
// door refuses those from any caller, agent or human. Nothing here authorizes:
// the claim is recorded beside the category the engine resolved, so a claim the
// engine disagrees with is visible rather than honoured.
type SendContextArgs struct {
	CommunicationContext string `json:"communication_context,omitempty"`
	MarketingPurpose     string `json:"marketing_purpose,omitempty"`
	OperatorReason       string `json:"operator_reason,omitempty"`
	// Evidence names the record that bears the category out. A claim without
	// it is not refused — the engine decides that — but three of the categories
	// this surface admits cannot be allowed without one.
	Evidence SendEvidenceArgs `json:"evidence,omitempty"`
}

// SendEvidenceArgs is the record a category is borne out by, in the tool
// surface's own shape. It mirrors the HTTP contract's CommunicationEvidence
// field for field: an agent proposing a send and a human posting one name the
// same records, or the two doors would answer differently about one message.
// THE THREE THE ENGINE READS, and no more. commsauthz.Evidence also carries an
// ActivityID, a ConsentEventID and a BasisID; no validator reads any of them,
// and the thread a reply answers reaches the engine as Request.AnchorActivityID
// — derived from the send's own origin, never named by a caller. Offering them
// here would spend the catalog budget on fields that do nothing and teach a
// model that naming one buys something.
type SendEvidenceArgs struct {
	InvoiceID  string `json:"invoice_id,omitempty"`
	ContractID string `json:"contract_id,omitempty"`
	DealID     string `json:"deal_id,omitempty"`
}

// SendMessageArgs is one channel reply. It carries no subject and no
// addressee, and that absence is the transport's shape rather than an
// omission: a messaging channel has neither.
type SendMessageArgs struct {
	Body           string `json:"body"`
	ConsentPurpose string `json:"consent_purpose"`
	SendContextArgs
}

// RegisterCommsTools wires the six verbs over the injected seam. The provider
// is the record reader the four send verbs stage against; draft_email and
// check_availability propose nothing durable and never read it.
//
// A nil comms seam is a legal composition and registers nothing — the verbs
// simply are not offered. A nil provider is not. The four send verbs would
// register and show on tools/list, then dereference it on the first staged call.
// So this asserts at wiring time instead of offering four sends that panic.
// Dropping them would leave a comms surface without its outbound verbs, which
// confuses more than a boot that does not start.
func RegisterCommsTools(r *Registry, comms Comms, p datasource.SystemOfRecordProvider) {
	if comms == nil {
		return
	}
	if p == nil {
		//craft:ignore panic-in-domain composition-time wiring assertion — fires only while cmd wiring runs, never on a request path
		panic("crmagents: RegisterCommsTools needs a record provider — send_email, send_message and the account-started send all read the records they stage against")
	}
	r.Register(draftEmailTool{comms: comms, p: p})
	r.Register(sendEmailTool{comms: comms, p: p, language: r.language})
	r.Register(sendCompanyEmailTool{comms: comms, p: p, language: r.language})
	r.Register(sendMessageTool{comms: comms, p: p, language: r.language})
	r.Register(sendOutbound{})
	r.Register(checkAvailability{comms: comms})
}

// --- draft_email (🟢: proposes, never sends) ---

type draftEmailTool struct {
	comms Comms
	p     datasource.SystemOfRecordProvider
}

func (t draftEmailTool) Spec() mcp.ToolSpec {
	return mcp.ToolSpec{
		Name: "draft_email", Title: "Draft an email", Version: toolVersionV1,
		Description:   draftEmailCopy.render(),
		Instead:       draftEmailCopy.Instead,
		RequiredScope: principal.ScopeDraft, Tier: mcp.TierAutoExecute, Unlisted: true,
		OpenAPIOp: "draftEmail",
		InputSchema: schema(`{"type":"object","properties":{
			"activity_id":{"type":"string","format":"uuid","description":"The thread replied to; omit and give links for a first message"},
			"links":{"type":"array","minItems":1,"maxItems":25,"items":{"type":"object","required":["entity_type","entity_id"],"properties":{
				"entity_type":{"type":"string","enum":` + activityLinkEntityTypeEnum + `},
				"entity_id":{"type":"string","format":"uuid"}},"additionalProperties":false}},
			"intent":{"type":"string"}},
			"additionalProperties":false}`),
		OutputSchema: schemaFor[DraftEmailResult](),
	}
}

func (t draftEmailTool) Handle(ctx context.Context, in json.RawMessage) (json.RawMessage, error) {
	var args struct {
		// A POINTER, so an omitted activity_id is distinguishable from an
		// explicit all-zero one. Comparing against ids.UUID{} could not tell
		// them apart, and the schema no longer requires the field, so a caller
		// naming both an all-zero anchor and links would have slipped past the
		// "not both" refusal below.
		ActivityID *ids.UUID    `json:"activity_id"`
		Links      []RecordLink `json:"links"`
		Intent     string       `json:"intent"`
	}
	if err := decodeArgs(in, &args); err != nil {
		return nil, err
	}
	// Two shapes, one verb: continue a thread, or open one. A first message
	// used to be impossible here — the anchor was required, and after a first
	// meeting with no inbound mail there was no thread to name, so the
	// follow-up the web app offers a button for could not be drafted at all.
	//
	// Kept on this tool rather than split into a second: the caller's question
	// is the same ("draft an email"), and the tool listing rides in every
	// prompt — a near-duplicate schema is paid for on every call by every
	// caller, including the ones that never draft anything.
	if args.ActivityID == nil {
		if len(args.Links) == 0 {
			return nil, &BadArgsError{Cause: errors.New(
				"give activity_id to reply to a thread, or links to open a new conversation")}
		}
		// The same cap and de-duplication send_company_email applies, so a
		// draft cannot succeed with a link set the advertised follow-on send
		// would refuse.
		links, err := UniqueRecordLinks(args.Links)
		if err != nil {
			return nil, err
		}
		// EVERY link is read before anything else happens, exactly as the send
		// path's guard does (commandlinked.go). The engine reads only the
		// recipient's record, so without this a passport holding only `draft`
		// could name any other id and learn from the answer whether it is
		// readable. A draft scope must not be a record-visibility oracle.
		if _, err := readStageableLinks(ctx, t.p, links); err != nil {
			return nil, err
		}
		draft, err := t.comms.DraftCompanyEmail(ctx, links, args.Intent)
		if err != nil {
			return nil, err
		}
		// The engine writes from the recipient's record, correspondence
		// included, so the text carries that content's tier.
		noteDerivedContent(ctx)
		noteFirstDraftEvidence(ctx, links, draft.Grounding)
		return json.Marshal(DraftEmailResult{
			Subject: draft.Subject, Body: draft.Body, Links: links, To: draft.To,
			CommunicationContext: string(draftreason.ForInstruction(args.Intent)),
			AIGenerated:          draft.AIGenerated, AIDisclosure: draft.AIDisclosure,
			SavedDraftID: draft.SavedDraftID, NotSaved: draft.NotSaved,
		})
	}
	if len(args.Links) > 0 {
		return nil, &BadArgsError{Cause: errors.New(
			"give activity_id or links, not both: a reply is filed where its thread already is")}
	}
	subject, body, err := t.comms.DraftEmail(ctx, *args.ActivityID, args.Intent)
	if err != nil {
		return nil, err
	}
	// The draft is composed from a captured thread, so its text carries that
	// thread's content and its tier.
	noteDerivedContent(ctx)
	noteEvidence(ctx, datasource.EntityActivity, *args.ActivityID)
	return json.Marshal(DraftEmailResult{
		Subject: subject, Body: body, InReplyToActivityID: args.ActivityID,
		CommunicationContext: string(draftreason.ForInstruction(args.Intent)),
	})
}

// noteFirstDraftEvidence names every record a first message rests on: the
// links the caller gave and the records the engine folded in beside them. A
// replay re-reads each, so revoking any one of them withholds the text.
func noteFirstDraftEvidence(ctx context.Context, links []RecordLink, grounding []EvidenceRef) {
	refs := make([]EvidenceRef, 0, len(links)+len(grounding))
	for _, l := range links {
		refs = append(refs, EvidenceRef{RecordType: datasource.EntityType(l.EntityType), RecordID: l.EntityID})
	}
	noted := make(map[EvidenceRef]bool, cap(refs))
	for _, ref := range append(refs, grounding...) {
		if !noted[ref] {
			noted[ref] = true
			noteEvidence(ctx, ref.RecordType, ref.RecordID)
		}
	}
}

// --- send_email (🟢: the `send` scope a human granted IS the approval) ---

// sendEmailTool carries a record reader that BOTH paths need, and the executing
// one needs it more. On the default auto-execute path Handle calls
// anchoredRecord.refuse before the mail leaves, because a send anchored to a row
// whose authority lives in another system must be refused rather than reconciled
// afterwards. On the floored path — an installation may declare the verb
// confirm-first per record type — StageInfo additionally pins the row's version.
// Neither is optional: removing the reader would let an agent holding `send`
// transmit against a foreign system of record, unattended.
type sendEmailTool struct {
	comms    Comms
	p        datasource.SystemOfRecordProvider
	language baselanguage.Resolver
}

// sendContextProperties is the context arguments, spelled once for the three
// send tools. One question asked one way, and one place to change it.
//
// `evidence` IS here, and the reason it was once absent is worth keeping: this
// text is written into the system prompt of every step of every run, so
// advertising a check the system does not perform teaches a model something
// false. That was the honest answer while nothing read the field.
//
// It is no longer. validateInvoice and validateContract resolve a category from
// the named record (authorizevalidators.go). Two categories this tool may claim
// (invoice_or_payment, contract_notice) cannot be borne out without one. A quote
// can: a recorded request bears it out before any deal exists. An agent that
// claimed one with no evidence was parked for review. A rep reads that as a
// broken tool, when the model named a category it could not support.
//
// NOT active_deal_followup, though a deal id is offered. That category has no
// validator: it is supported by arm 2 of resolveCategory, which reads a live
// deal from the message's own LINKS, and evidence never reaches Links. The deal
// id here is read only by validateQuote. Saying otherwise in the description
// below would teach a model that naming one buys something it does not.
//
// Held by: TestTheToolSurfaceSpellsTheSendContextOnce
// (backend/gates/sendcontextvalidation_test.go)
//
// Deliberately terse: every byte here is written into the system prompt of
// every step of every run that carries one of these tools, so the catalog
// budget (docs/reference/agent-tool-budget.md) is spent on it whether or not a
// caller ever sets the field. The refusals it names are enforced by the send
// door, not by this text.
const sendContextProperties = `,
	"communication_context":{"type":"string","enum":["reply_to_inbound","requested_followup",` +
	`"precontract_quote","active_deal_followup","customer_service","account_notice",` +
	`"contract_notice","invoice_or_payment","marketing"],` +
	`"description":"What kind of message this is. Omit to let the server resolve it from the thread; the claim is recorded and grants nothing."},
	"marketing_purpose":{"type":"string","description":"For marketing, the purpose key naming the topic"},
	"operator_reason":{"type":"string","maxLength":500,"description":"Why this first message is being sent. Recorded; grants nothing."},
	"evidence":{"type":"object","description":"The record that bears out the category: required for invoice_or_payment and contract_notice, which cannot be allowed without one","properties":{
		"invoice_id":{"type":"string","format":"uuid"},
		"contract_id":{"type":"string","format":"uuid"},
		"deal_id":{"type":"string","format":"uuid"}},"additionalProperties":false}`

func (t sendEmailTool) Spec() mcp.ToolSpec {
	return mcp.ToolSpec{
		Name: "send_email", Title: "Send an email", Version: toolVersionV1,
		AskUserFirst: true,
		Description:  sendEmailCopy.render(),
		Instead:      sendEmailCopy.Instead,
		// Dynamic: a reply on a project conversation waits even for its user.
		RequiredScope: principal.ScopeSend, Tier: mcp.TierDynamic, WaitsEvenForItsUser: true,
		TierResolver: sendReplyTier, Egress: true, Unlisted: true,
		OpenAPIOp: "sendEmail",
		InputSchema: schema(`{"type":"object","required":["activity_id","to","subject","body"],"properties":{
			"activity_id":{"type":"string","format":"uuid"},
			"to":{"type":"array","items":{"type":"string","format":"email"},"minItems":1},
			"cc":{"type":"array","items":{"type":"string","format":"email"}},
			"subject":{"type":"string"},
			"body":{"type":"string","minLength":1},
			"consent_purpose":{"type":"string","description":"Legacy purpose key, optional. communication_context is what the engine decides on; this is read only where the context leaves the question open. Naming neither is allowed and the server resolves what it can from the thread, but a message it cannot place is refused rather than guessed at"},
			"scheduled_at":{"type":"string","format":"date-time"` + timestampNote + `},
			"scheduled_tz":{"type":"string","description":"IANA zone name the moment was chosen in (for example Europe/Berlin), required with scheduled_at. The send is deferred to that instant: no activity exists until it fires, and every gate re-runs then."},
			"approval_id":{"type":"string","format":"uuid","description":"Set on approved retry"}` + sendContextProperties + `},
			"additionalProperties":false}`),
		OutputSchema: schemaFor[SendEmailResult](),
	}
}

type sendEmailToolArgs struct {
	ActivityID ids.UUID `json:"activity_id"`
	SendEmailArgs
}

// StageInfo decodes this door's arguments into the mail-reply command and
// delegates: the refusals and the staged subject live in the resolver
// (commandcomms.go), where the REST door reaches the same ones for the same
// operation.
//
// The recipients are NOT resolved, and that is the difference from
// send_message rather than an omission. A mail send names its own addressees
// in `to`/`cc`, so they travel inside the staged arguments and are covered by
// the diff_hash — the approved retry can only reach the addresses the human
// read. A channel reply names none, which is why its recipient has to be
// resolved server-side, and why binding an approval to a recipient is an open
// question there and a settled one here.
func (t sendEmailTool) StageInfo(ctx context.Context, in json.RawMessage) (StageInfo, error) {
	var args sendEmailToolArgs
	if err := decodeArgs(in, &args); err != nil {
		return StageInfo{}, err
	}
	return StageSubject(ctx, NewSendEmailCall(t.p, t.language, SendEmailCommand{
		ActivityID:  args.ActivityID,
		To:          args.To,
		Cc:          args.Cc,
		Subject:     args.Subject,
		ScheduledAt: args.ScheduledAt, ScheduledIntent: args.ScheduledIntent,
	}))
}

func (t sendEmailTool) Handle(ctx context.Context, in json.RawMessage) (json.RawMessage, error) {
	var args sendEmailToolArgs
	if err := decodeArgs(in, &args); err != nil {
		return nil, err
	}
	// The resolver's own guards (commandcomms.go), on the door that now
	// executes directly. They used to run only at staging, which was enough
	// while nothing reached here without an approval; a verb that executes has
	// no such shelter, and a send with no addressee — or anchored to a record
	// whose authority lives in another system — must be refused before the
	// mail leaves rather than after.
	if err := requireAddressee(args.To); err != nil {
		return nil, err
	}
	if err := requireParsableEvidence(args.Evidence); err != nil {
		return nil, err
	}
	anchor := &anchoredRecord{records: t.p, entityType: datasource.EntityActivity}
	if err := anchor.refuse(ctx, args.ActivityID); err != nil {
		return nil, err
	}
	pin, err := pinForWrite(ctx, nil)
	if err != nil {
		return nil, err
	}
	if err := requireAnchorAt(ctx, anchor, args.ActivityID, pin); err != nil {
		return nil, err
	}
	noteEvidence(ctx, datasource.EntityActivity, args.ActivityID)
	return marshalResult(t.comms.SendEmail(ctx, args.ActivityID, args.SendEmailArgs))
}

// --- send_message (🟢: the channel twin of send_email, same reasoning) ---

// sendMessageTool carries a record reader on the same terms as its mail twin:
// Handle refuses a foreign-system-of-record anchor before the message leaves,
// and StageInfo pins the target row's version when the verb is floored to
// confirm-first. The executing path is the one that cannot do without it.
type sendMessageTool struct {
	comms    Comms
	p        datasource.SystemOfRecordProvider
	language baselanguage.Resolver
}

func (t sendMessageTool) Spec() mcp.ToolSpec {
	return mcp.ToolSpec{
		Name: "send_message", Title: "Reply on a channel conversation", Version: toolVersionV1,
		AskUserFirst:  true,
		Description:   sendMessageCopy.render(),
		Instead:       sendMessageCopy.Instead,
		RequiredScope: principal.ScopeSend, Tier: mcp.TierDynamic, WaitsEvenForItsUser: true,
		TierResolver: sendReplyTier, Egress: true, Unlisted: true,
		OpenAPIOp: "sendMessage",
		InputSchema: schema(`{"type":"object","required":["activity_id","body"],"properties":{
			"activity_id":{"type":"string","format":"uuid","description":"The captured conversation being replied to"},
			"body":{"type":"string","minLength":1},
			"consent_purpose":{"type":"string","description":"Legacy purpose key, optional. communication_context is what the engine decides on; this is read only where the context leaves the question open. Naming neither is allowed and the server resolves what it can from the thread, but a message it cannot place is refused rather than guessed at"},
			"approval_id":{"type":"string","format":"uuid","description":"Set on approved retry"}` + sendContextProperties + `},
			"additionalProperties":false}`),
		OutputSchema: schemaFor[SendMessageResult](),
	}
}

type sendMessageToolArgs struct {
	ActivityID ids.UUID `json:"activity_id"`
	SendMessageArgs
}

// StageInfo decodes this door's arguments into the channel-reply command and
// delegates. The kind test travels with the call rather than being asked here:
// the resolver refuses a non-channel anchor for BOTH doors, and this tool's
// own seam is what supplies the answer either way.
func (t sendMessageTool) StageInfo(ctx context.Context, in json.RawMessage) (StageInfo, error) {
	var args sendMessageToolArgs
	if err := decodeArgs(in, &args); err != nil {
		return StageInfo{}, err
	}
	return StageSubject(ctx, NewSendMessageCall(t.p, t.comms, t.language, SendMessageCommand{
		ActivityID: args.ActivityID,
		Body:       args.Body,
	}))
}

func (t sendMessageTool) Handle(ctx context.Context, in json.RawMessage) (json.RawMessage, error) {
	var args sendMessageToolArgs
	if err := decodeArgs(in, &args); err != nil {
		return nil, err
	}
	// Same reason as its mail twin above: the anchor's authority is checked on
	// the door that sends, not only on the one that staged.
	anchor := &anchoredRecord{records: t.p, entityType: datasource.EntityActivity}
	if err := anchor.refuse(ctx, args.ActivityID); err != nil {
		return nil, err
	}
	pin, err := pinForWrite(ctx, nil)
	if err != nil {
		return nil, err
	}
	if err := requireAnchorAt(ctx, anchor, args.ActivityID, pin); err != nil {
		return nil, err
	}
	if err := requireParsableEvidence(args.Evidence); err != nil {
		return nil, err
	}
	// NOT carried over from the resolver's Guards: CanSendOnProvider, which
	// refused a transport this installation composed no sender for. It was
	// there because staging spends a human's one-shot approval and a message
	// on an uncomposed transport would have been approved and then failed.
	// With no approval to spend, the executor's own refusal arrives at the same
	// moment and names the same thing — ChannelNotSendCapableError, by provider
	// (activities/channelsend.go). Repeating it here would need ChannelKinds
	// threaded through the comms registrar for an answer the send already gives.
	noteEvidence(ctx, datasource.EntityActivity, args.ActivityID)
	return marshalResult(t.comms.SendMessage(ctx, args.ActivityID, args.SendMessageArgs))
}
