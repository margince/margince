// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package agents

// The confirm-first queue read from the side of whoever is waiting on it.
//
// The 🟡 loop had a hole where its other half should be: a staged call told the
// agent to wait for a contact, and neither party could reach the queue from the
// conversation they were both already in. The agent could not see that a send
// was already staged — so it composed a second, worse copy of it — and the
// contact who wanted to release it had to leave for the web app.
//
// The decision itself is unchanged and is not this file's: it demands the RBAC
// the staged effect needs, row-scope visibility of its target, the granting
// human's seat and a still-pending row, all in the approvals engine. What a
// passport adds is a bound on what it may RELEASE, which lives there too. Here
// there are four doors onto it.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/agents/apps"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/ports/baselanguage"
	"github.com/margince/margince/backend/internal/shared/ports/mcp"
)

// StagedApproval is one item of the queue in the shape a model reads: what was
// proposed, what it points at, and how long it stands.
//
// ProposedChange and Evidence are carried by read_approval and left empty by the
// listing. A queue is scanned to choose; the staged payload is a whole email or
// a whole field patch, and repeating every one of them in a listing spends a
// run's transcript on documents the caller has not asked to see yet.
type StagedApproval struct {
	StagedActionID ids.UUID `json:"staged_action_id"`
	// Kind is the staged action, and it is what says what approving DOES:
	// send_email releases a message, advance_deal moves a deal.
	Kind   string `json:"kind"`
	Status string `json:"status"`
	// Summary is the one line the inbox shows a human. Absent on a staging that
	// never wrote one, rather than filled with a restatement of the kind.
	Summary string `json:"summary,omitempty"`
	// SummaryParts is Summary taken apart: the sentence and each field value.
	// Absent where Summary is absent or withheld, or is a sentence alone.
	SummaryParts *crmcontracts.ApprovalSummaryParts `json:"summary_parts,omitempty"`
	ProposedBy   string                             `json:"proposed_by"`
	// TargetType and TargetID are the record the staged change acts on, absent
	// together for a proposal that names none.
	//
	// The optional ids on this shape are POINTERS, which is what makes absent
	// absent: `omitempty` cannot drop a struct, so a value id would put
	// 00000000-0000-… on the wire for every proposal carrying none — and a
	// caller reading decided_by would be told that a nobody had answered it.
	TargetType string    `json:"target_type,omitempty"`
	TargetID   *ids.UUID `json:"target_id,omitempty"`
	// BundleID groups the proposals ONE act staged together. Present here so a
	// caller can decide them in one call instead of walking the group by hand.
	BundleID  *ids.UUID `json:"bundle_id,omitempty"`
	CreatedAt time.Time `json:"created_at"`
	// ExpiresAt is when the proposal lapses. A lapsed item is not decidable and
	// reads as expired here before any sweep has run.
	ExpiresAt *time.Time `json:"expires_at,omitempty"`
	DecidedAt *time.Time `json:"decided_at,omitempty"`
	// AwaitingAgent is true on an approved proposal the staging agent has not
	// yet run. Approving only lets that agent repeat its call, so nothing has
	// changed until it does.
	AwaitingAgent bool `json:"awaiting_agent,omitempty"`
	// EffectFailure is the sentence for an approved decision whose work did not
	// run. Absent when the work ran or has not been tried.
	EffectFailure  string           `json:"effect_failure,omitempty"`
	DecidedBy      *ids.UUID        `json:"decided_by,omitempty"`
	DiffHash       string           `json:"diff_hash,omitempty"`
	Evidence       []StagedEvidence `json:"evidence,omitempty"`
	ProposedChange json.RawMessage  `json:"proposed_change,omitempty"`
	// TargetLabel is what the target was called when the change was staged,
	// the name the decision is taken against.
	TargetLabel string `json:"target_label,omitempty"`
	// OnBehalfOf is the seat the proposer acted for. read_approval names them.
	OnBehalfOf *RecordOwner `json:"on_behalf_of,omitempty"`
	// Changes, Details and Effects are what the inbox card shows approving
	// does. read_approval carries them while the change is pending and its
	// preview is ready.
	Changes    []FieldChange                          `json:"changes,omitempty"`
	Details    []PreviewDetail                        `json:"details,omitempty"`
	Effects    []PreviewEffect                        `json:"effects,omitempty"`
	Conflicts  []crmcontracts.ApprovalPreviewConflict `json:"conflicts,omitempty"`
	Files      []crmcontracts.ApprovalPreviewFile     `json:"files,omitempty"`
	ImportRows []PreviewImportRow                     `json:"import_rows,omitempty"`
	// PreviewState is the card preview's state, and PreviewNote the card's
	// sentence for one that is not ready, such as who must decide it instead.
	PreviewState string `json:"preview_state,omitempty"`
	PreviewNote  string `json:"preview_note,omitempty"`
	// MergeAlternative is set on a waiting vcard_create card whose import saw
	// a contact it resembles that this caller may read. It is a fact for the
	// reader: only the colleague can choose the merge, an agent cannot.
	MergeAlternative *MergeAlternative `json:"merge_alternative,omitempty"`
	// Preview is the card's preview as the engine answered it, which
	// read_approval puts in words.
	Preview *crmcontracts.ApprovalPreview `json:"-"`
}

// StagedEvidence is one thing a proposal was read out of. It travels with the
// staged change rather than as prose about it: a claim a caller cannot check is
// what evidence exists to prevent.
type StagedEvidence struct {
	Snippet    string    `json:"evidence_snippet"`
	SourceType string    `json:"source_type,omitempty"`
	SourceID   *ids.UUID `json:"source_id,omitempty"`
}

// DecidedMember is one member of a bundle after a decision, with what that
// decision did to it. A member already decided, or lapsed, is REPORTED rather
// than silently skipped — a caller told only about the ones that moved would
// read the rest as having moved too.
type DecidedMember struct {
	StagedApproval
	Outcome string `json:"outcome"`
}

// ApprovalQuery is the listing's filter. Status defaults to pending at the
// seam, not here, so both doors onto the inbox default alike.
type ApprovalQuery struct {
	IncludeMuted     bool
	Status           string
	Kind             string
	TargetEntityType string
	TargetEntityID   ids.UUID
	Targets          []ApprovalTarget
	BundleID         ids.UUID
	Limit            int
	Cursor           string
}

// ApprovalTarget is one record a listing asks about.
type ApprovalTarget struct {
	Type string   `json:"type"`
	ID   ids.UUID `json:"id"`
}

// ApprovalPage is one page of the queue.
type ApprovalPage struct {
	Approvals  []StagedApproval `json:"approvals"`
	NextCursor string           `json:"next_cursor,omitempty"`
}

// ApprovalInbox is the confirm-first queue as this surface needs it. Compose
// implements it over the approvals engine, which is where every authority
// question is answered — this package depends on seams, never on a sibling
// module.
type ApprovalInbox interface {
	ListApprovals(ctx context.Context, q ApprovalQuery) (ApprovalPage, error)
	ReadApproval(ctx context.Context, stagedActionID ids.UUID) (StagedApproval, error)
	DecideApproval(ctx context.Context, stagedActionID ids.UUID, approve bool, reason string) (StagedApproval, error)
	DecideApprovalBundle(ctx context.Context, bundleID ids.UUID, approve bool, reason string) ([]DecidedMember, error)
}

// RegisterApprovalTools wires the queue onto the tool surface. A nil seam
// registers nothing: a role with no approvals engine does not advertise a queue
// it cannot read.
func RegisterApprovalTools(r *Registry, inbox ApprovalInbox) {
	if inbox == nil {
		return
	}
	r.Register(listApprovalsTool{inbox: inbox})
	r.Register(readApprovalTool{inbox: inbox, seats: r.seats, language: r.language})
	r.Register(decideApprovalTool{inbox: inbox})
	r.Register(decideBundleTool{inbox: inbox})
	r.Register(decideApprovals{})
}

// --- list_approvals (🟢 read) ---

// listApprovalsToolName is the queue read's name, spelled here and read by the
// handshake: the surface tells a model to call it, and must not say so where
// this registration did not happen.
const listApprovalsToolName = "list_approvals"

type listApprovalsTool struct{ inbox ApprovalInbox }

type listApprovalsArgs struct {
	IncludeMuted     bool             `json:"include_muted"`
	Status           string           `json:"status"`
	Kind             string           `json:"kind"`
	TargetEntityType string           `json:"target_entity_type"`
	TargetEntityID   ids.UUID         `json:"target_entity_id"`
	Targets          []ApprovalTarget `json:"targets"`
	BundleID         ids.UUID         `json:"bundle_id"`
	Limit            int              `json:"limit"`
	Cursor           string           `json:"cursor"`
}

func (t listApprovalsTool) Spec() mcp.ToolSpec {
	return mcp.ToolSpec{
		Name: listApprovalsToolName, Title: "List what is waiting for a decision", Version: toolVersionV1,
		Description:   listApprovalsCopy.render(),
		Instead:       listApprovalsCopy.Instead,
		RequiredScope: principal.ScopeRead, Tier: mcp.TierAutoExecute,
		OpenAPIOp: "listApprovals",
		InputSchema: schema(`{"type":"object","properties":{
			"include_muted":{"type":"boolean","description":"Include your muted proposals for explicit review; visibility rules still apply."},
			"status":{"type":"string","enum":["pending","approved","rejected"],"description":"Defaults to pending: what is still waiting."},
			"kind":{"type":"string","description":"One staged action's kind, for example advance_deal."},
			"target_entity_type":{"type":"string","description":"With target_entity_id, the approvals staged against one record."},
			"target_entity_id":{"type":"string","format":"uuid"},
			"targets":{"type":"array","maxItems":25,"description":"The approvals staged against any of these records.",
				"items":{"type":"object","required":["type","id"],"properties":{
					"type":{"type":"string"},"id":{"type":"string","format":"uuid"}},"additionalProperties":false}},
			"bundle_id":{"type":"string","format":"uuid","description":"The approvals staged together as one bundle."},
			"limit":{"type":"integer","minimum":1,"maximum":50},
			"cursor":{"type":"string","description":"next_cursor from a previous page."}},
			"additionalProperties":false}`),
		OutputSchema: schemaFor[ApprovalPage](),
		// The queue's card answers each row through decide_approvals, as the
		// one-proposal card does.
		UI: &mcp.ToolUI{ResourceURI: apps.ApprovalQueueURI, Visibility: []string{mcp.VisibilityModel}},
	}
}

func (t listApprovalsTool) Handle(ctx context.Context, in json.RawMessage) (json.RawMessage, error) {
	var args listApprovalsArgs
	if err := decodeArgs(in, &args); err != nil {
		return nil, err
	}
	if err := knownStatus(args.Status); err != nil {
		return nil, err
	}
	if (args.TargetEntityType == "") != args.TargetEntityID.IsZero() {
		return nil, &BadArgsError{Field: "target_entity_id", Cause: errors.New(
			"target_entity_type and target_entity_id name one record together; pass both or neither")}
	}
	if err := checkTargets(args); err != nil {
		return nil, err
	}
	// Converted, not copied field by field, so a member added to both is never
	// dropped on the way.
	page, err := t.inbox.ListApprovals(ctx, ApprovalQuery(args))
	if err != nil {
		return nil, err
	}
	if page.Approvals == nil {
		// An empty LIST, not a null. "Nothing is waiting" is the answer a caller
		// most often needs to state plainly, and a model handed null reads it as
		// "I could not find out" and hedges.
		page.Approvals = []StagedApproval{}
	}
	return json.Marshal(page)
}

// maxApprovalTargets is the contract's bound on one listing's records.
const maxApprovalTargets = 25

// checkTargets refuses a target list a REST client would be refused, so both
// doors answer one question alike.
func checkTargets(args listApprovalsArgs) error {
	if len(args.Targets) == 0 {
		return nil
	}
	if args.TargetEntityType != "" || !args.TargetEntityID.IsZero() {
		return &BadArgsError{Field: "targets", Cause: errors.New(
			"targets names records on its own; drop target_entity_type and target_entity_id, or drop targets")}
	}
	if len(args.Targets) > maxApprovalTargets {
		return &BadArgsError{Field: "targets", Cause: fmt.Errorf("name at most %d records", maxApprovalTargets)}
	}
	for i, target := range args.Targets {
		if target.Type == "" || target.ID.IsZero() {
			return &BadArgsError{Field: fmt.Sprintf("targets[%d]", i), Cause: errors.New(
				"each target needs both type and id, for example {\"type\":\"contact\",\"id\":\"<uuid>\"}")}
		}
	}
	return nil
}

// --- read_approval (🟢 read) ---

type readApprovalTool struct {
	inbox    ApprovalInbox
	seats    SeatNamer
	language baselanguage.Resolver
}

type readApprovalArgs struct {
	StagedActionID ids.UUID `json:"staged_action_id"`
}

func (t readApprovalTool) Spec() mcp.ToolSpec {
	return mcp.ToolSpec{
		Name: "read_approval", Title: "Read one staged action in full", Version: toolVersionV1,
		Description:   readApprovalCopy.render(),
		Instead:       readApprovalCopy.Instead,
		RequiredScope: principal.ScopeRead, Tier: mcp.TierAutoExecute,
		OpenAPIOp: "getApproval",
		InputSchema: schema(`{"type":"object","required":["staged_action_id"],"properties":{
			"staged_action_id":{"type":"string","format":"uuid","description":"From list_approvals."}},
			"additionalProperties":false}`),
		OutputSchema: schemaFor[StagedApproval](),
		// The card is the second renderer of a queue answer the text already
		// gives; model-only, because the tools it acts through are named in
		// apps/actions.json and reading the queue is not one of them.
		UI: &mcp.ToolUI{ResourceURI: apps.ApprovalURI, Visibility: []string{mcp.VisibilityModel}},
	}
}

func (t readApprovalTool) Handle(ctx context.Context, in json.RawMessage) (json.RawMessage, error) {
	var args readApprovalArgs
	if err := decodeArgs(in, &args); err != nil {
		return nil, err
	}
	staged, err := t.inbox.ReadApproval(ctx, args.StagedActionID)
	if err != nil {
		return nil, err
	}
	reading := ReadPreview(summaryIn(ctx, t.language).lang, staged.Preview)
	staged.Changes, staged.Details, staged.Effects = reading.Changes, reading.Details, reading.Effects
	staged.PreviewState, staged.PreviewNote = reading.State, reading.Note
	staged.Conflicts, staged.Files, staged.ImportRows = reading.Conflicts, reading.Files, reading.ImportRows
	if staged.MergeAlternative != nil {
		staged.MergeAlternative.Note = mergeAlternativeNote
	}
	if staged.OnBehalfOf != nil {
		staged.OnBehalfOf = t.nameSeat(ctx, staged.OnBehalfOf.ID)
	}
	return json.Marshal(staged)
}

// nameSeat names the seat an approval was proposed for. A failed lookup
// leaves the id and says so, as an unnamed record owner does.
func (t readApprovalTool) nameSeat(ctx context.Context, seat ids.UUID) *RecordOwner {
	me, haveSeat := callerSeat(ctx)
	behalf := &RecordOwner{ID: seat, IsYou: haveSeat && seat == me}
	if t.seats == nil {
		return behalf
	}
	names, err := t.seats(ctx, []ids.UUID{seat})
	if err != nil {
		noteWarning(ctx, CodeOwnerNamesUnavailable, ownerNamesUnavailableDetail)
		return behalf
	}
	behalf.Name = names[seat]
	return behalf
}

// --- decide_approval (🟢 write) ---

// The decision is 🟢 and that is not an oversight. A confirm-first decide tool
// would stage an approval in order to approve an approval, and the regress has
// no fixed point — there is no human the second card could reach that the first
// one could not. What stands in place of a tier here is the credential: a
// passport decides on the authority of the colleague who minted it, spends the
// caps the release spends, and reaches nothing that colleague could not decide
// themselves in the app.
type decideApprovalTool struct{ inbox ApprovalInbox }

type decideApprovalArgs struct {
	StagedActionID ids.UUID `json:"staged_action_id"`
	Decision       string   `json:"decision"`
	Reason         string   `json:"reason"`
}

func (t decideApprovalTool) Spec() mcp.ToolSpec {
	return mcp.ToolSpec{
		Name: "decide_approval", Title: "Approve or reject one staged action", Version: toolVersionV1,
		AskUserFirst:  true,
		Description:   decideApprovalCopy.render(),
		Instead:       decideApprovalCopy.Instead,
		RequiredScope: principal.ScopeWrite, Tier: mcp.TierAutoExecute, Unlisted: true,
		OpenAPIOp: "approveApproval/rejectApproval",
		InputSchema: schema(`{"type":"object","required":["staged_action_id","decision"],"properties":{
			"staged_action_id":{"type":"string","format":"uuid","description":"From list_approvals."},
			"decision":{"type":"string","enum":["approve","reject"]},
			"reason":{"type":"string","description":"Why, in the decider's own words. Recorded with the decision."}},
			"additionalProperties":false}`),
		OutputSchema: schemaFor[StagedApproval](),
	}
}

func (t decideApprovalTool) Handle(ctx context.Context, in json.RawMessage) (json.RawMessage, error) {
	var args decideApprovalArgs
	if err := decodeArgs(in, &args); err != nil {
		return nil, err
	}
	approve, err := verdict(args.Decision)
	if err != nil {
		return nil, err
	}
	decided, err := t.inbox.DecideApproval(ctx, args.StagedActionID, approve, args.Reason)
	if err != nil {
		return nil, err
	}
	return json.Marshal(decided)
}

// --- decide_approval_bundle (🟢 write) ---

type decideBundleTool struct{ inbox ApprovalInbox }

type decideBundleArgs struct {
	BundleID ids.UUID `json:"bundle_id"`
	Decision string   `json:"decision"`
	Reason   string   `json:"reason"`
}

type decideBundleAnswer struct {
	Members []DecidedMember `json:"members"`
}

func (t decideBundleTool) Spec() mcp.ToolSpec {
	return mcp.ToolSpec{
		Name: "decide_approval_bundle", Title: "Approve or reject one act's proposals together", Version: toolVersionV1,
		AskUserFirst:  true,
		Description:   decideBundleCopy.render(),
		Instead:       decideBundleCopy.Instead,
		RequiredScope: principal.ScopeWrite, Tier: mcp.TierAutoExecute, Unlisted: true,
		OpenAPIOp: "approveApprovalBundle/rejectApprovalBundle",
		InputSchema: schema(`{"type":"object","required":["bundle_id","decision"],"properties":{
			"bundle_id":{"type":"string","format":"uuid"},
			"decision":{"type":"string","enum":["approve","reject"]},
			"reason":{"type":"string","description":"Why, in the decider's own words. Recorded against every member."}},
			"additionalProperties":false}`),
		OutputSchema: schemaFor[decideBundleAnswer](),
	}
}

func (t decideBundleTool) Handle(ctx context.Context, in json.RawMessage) (json.RawMessage, error) {
	var args decideBundleArgs
	if err := decodeArgs(in, &args); err != nil {
		return nil, err
	}
	approve, err := verdict(args.Decision)
	if err != nil {
		return nil, err
	}
	members, err := t.inbox.DecideApprovalBundle(ctx, args.BundleID, approve, args.Reason)
	if err != nil {
		return nil, err
	}
	if members == nil {
		members = []DecidedMember{}
	}
	return json.Marshal(decideBundleAnswer{Members: members})
}

// knownStatus refuses a filter this queue has no such thing as.
//
// An unknown status is not an empty queue, and that is the whole reason it
// cannot be passed through: the answer to a filter nobody serves is
// `{"approvals":[]}`, which this tool's own handler tells a caller to read as
// "nothing is waiting". A model asking for `expired` — a word the surface hands
// back on a lapsed item — would be told the queue is clear.
//
// Checked here rather than trusted to the schema's enum: that enum is what a
// CLIENT validates against, and this surface is reachable by callers that never
// read it.
func knownStatus(status string) error {
	switch status {
	case "", "pending", "approved", "rejected":
		return nil
	default:
		return &BadArgsError{Cause: fmt.Errorf(
			"`status` is %q; it is pending, approved or rejected. A proposal that lapsed reads as "+
				"expired among the pending ones; it is not a filter of its own", status)}
	}
}

// verdict reads the one argument that decides which way this call goes.
//
// Checked here rather than left to the schema's enum: the enum is what a client
// enforces before the call, and this surface is reachable by callers that never
// read it. A verdict defaulting to either answer would decide somebody's queue
// on a typo.
func verdict(decision string) (bool, error) {
	switch decision {
	case "approve":
		return true, nil
	case "reject":
		return false, nil
	default:
		// Same split as tools_enrich: the caller's word in Cause, the two words
		// that would have worked in Guidance, so a long one cannot erase them.
		return false, &BadArgsError{
			Cause:    fmt.Errorf("`decision` is %q", decision),
			Field:    "decision",
			Guidance: "it is `approve` or `reject`",
		}
	}
}
