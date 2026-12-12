// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Package datasource defines the System-of-Record Provider seam: the one
// interface that binds the AI layers, the MCP tool surface, and the UI to
// whichever provider answers for the records — this product's own modules, or
// a fork's adapter over another system. Nothing above this seam imports the
// modules or a vendor SDK directly, and the signatures are identical whoever
// answers.
package datasource

import (
	"context"
	"encoding/json"
	"time"

	"github.com/margince/margince/backend/internal/shared/kernel/auditverb"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// EntityType names the domain entities the provider serves.
type EntityType string

// The record types a provider can be asked about. One word per thing: the
// engine, the wire and the database all use these.
const (
	EntityContact  EntityType = "contact"
	EntityCompany  EntityType = "company"
	EntityDeal     EntityType = "deal"
	EntityLead     EntityType = "lead"
	EntityActivity EntityType = "activity"
	EntityProject  EntityType = "project"
	// EntityRelationship is an EDGE between two records — employment, a deal
	// or project stakeholder seat, a company↔company partner tie. It belongs in THIS
	// vocabulary and deliberately not in RecordType below: the seam's record
	// verbs serve it, but nothing points AT an edge. You cannot tag one, add
	// one to a list, link an activity to it, or grant access to it — so adding
	// a RecordRelationship would widen five polymorphic columns to hold a
	// target that has no meaning.
	//
	// Declaring this constant is what obliges all four EntityType-bound
	// schema CHECKs (attachment, embedding, field_provenance, custom_field) to
	// carry 'relationship' too: TestEveryDomainEnumMatchesItsSchemaCheck
	// derives the Go set from every constant of this type declared in the
	// package, so there is no way to add one and widen only some of them.
	// migrations/core/0171 is that reconciliation, and says what each widening
	// does and does not open.
	EntityRelationship EntityType = "relationship"
	// EntityPartner is the partner EXTENSION on a company, not a second
	// kind of company: the row is 1:1 with `company` and is addressed by
	// that company's id, which is why the seam's read verb takes the company
	// id here and no partner id exists to take its place.
	//
	// It is deliberately absent from RecordType. Nothing points AT a partner —
	// you tag, list, link and grant against the COMPANY, and the partner
	// row travels with it. Adding a RecordPartner would widen five polymorphic
	// columns to hold a target every one of them already reaches by another
	// name, and give two spellings for one company.
	//
	// Declaring it here obliges the four EntityType-bound schema CHECKs
	// (attachment, embedding, field_provenance, custom_field) to carry
	// 'partner' too — TestEveryDomainEnumMatchesItsSchemaCheck derives the Go
	// set from this package's constants, so a half-widening fails the gate.
	// Migration 1787444866 is that reconciliation.
	EntityPartner EntityType = "partner"
	// EntityProduct and EntityOfferTemplate are the workspace's catalog: one
	// price list and one set of offer layouts every rep shares. Neither has an
	// owner or a row scope. A passport keeps the catalog on MCP as on REST.
	EntityProduct       EntityType = "product"
	EntityOfferTemplate EntityType = "offer_template"
	// EntityOffer is a priced proposal on a deal, and EntityCommission a row of
	// the partner commission ledger. Both take their deal's row scope.
	EntityOffer      EntityType = "offer"
	EntityCommission EntityType = "commission"
	// The deal room and what it holds: its threads, a reply in one, the
	// documents it shows its buyer and the buyers it admits. Each takes the
	// room's deal's row scope.
	EntityDealRoom            EntityType = "deal_room"
	EntityDealRoomThread      EntityType = "deal_room_thread"
	EntityDealRoomComment     EntityType = "deal_room_comment"
	EntityDealRoomDocument    EntityType = "deal_room_document"
	EntityDealRoomParticipant EntityType = "deal_room_participant"
)

// EntityTypes returns the vocabulary in a stable order, as a fresh slice so
// no caller can widen it for the others.
//
// It is not the custom-field target set: customfields.FieldObjects is. A
// type belongs there only if its store reads cf_* columns and its contract
// shapes carry them, which this vocabulary does not say.
func EntityTypes() []EntityType {
	return []EntityType{
		EntityContact, EntityCompany, EntityDeal, EntityLead,
		EntityActivity, EntityProject, EntityRelationship, EntityPartner,
		EntityProduct, EntityOfferTemplate, EntityOffer, EntityCommission,
		EntityDealRoom, EntityDealRoomThread, EntityDealRoomComment,
		EntityDealRoomDocument, EntityDealRoomParticipant,
	}
}

// RecordType names the entity types that are records — EntityType minus
// activity (a timeline event) and relationship (an edge: nothing points AT one),
// neither of which is ever itself a grouping target. It is the one vocabulary
// behind every polymorphic reference TO a record: activity links, list
// membership, tags, saved views and record grants all spell their target with
// this set, and each of those columns' CHECK constraints is pinned to it by
// TestEveryDomainEnumMatchesItsSchemaCheck.
type RecordType string

// The record vocabulary. Each value is mirrored by a schema CHECK, pinned
// together by TestEveryDomainEnumMatchesItsSchemaCheck.
const (
	RecordContact RecordType = "contact"
	RecordCompany RecordType = "company"
	RecordDeal    RecordType = "deal"
	RecordLead    RecordType = "lead"
	RecordProject RecordType = "project"
)

// RecordTypes returns the vocabulary in a stable order, for the callers
// that must enumerate it — admission allowlists, catalog surfaces, the
// polymorphic column maps — rather than branch on a single value. It hands
// back a fresh slice so no caller can widen the vocabulary for the others.
func RecordTypes() []RecordType {
	return []RecordType{RecordContact, RecordCompany, RecordDeal, RecordLead, RecordProject}
}

// EntityRef points at one record.
type EntityRef struct {
	Type EntityType
	ID   ids.UUID
}

// SystemOfRecordProvider abstracts the record store. Verbs mirror the MCP
// tool verbs; writes are split (Create/Update/AdvanceDeal) so AdvanceDeal
// can emit the first-class deal.stage_changed event and apply the
// won/lost 🟡 gate without a verb-sniffing generic write.
//
// THE V1 METHOD SET IS FROZEN (interfaces.md §3, ADR-0017 §1): a fork may
// ship its own implementation (a bespoke incumbent adapter), so growing
// this interface in place is a breaking change to every such adapter. A
// post-v1 verb is added as a NEW SystemOfRecordProviderV2 interface plus
// a runtime capability probe (`if v2, ok := p.(...V2)`), never here; an
// adapter that cannot serve a v2 verb returns ErrUnsupportedBySoR. The
// freeze is pinned by TestSystemOfRecordProviderV1MethodSetIsFrozen.
type SystemOfRecordProvider interface {
	Read(ctx context.Context, ref EntityRef) (Record, error)
	Search(ctx context.Context, q SearchQuery) (SearchResult, error)
	ListObjects(ctx context.Context) ([]ObjectDef, error)
	ListFields(ctx context.Context, objectType EntityType) ([]FieldDef, error)
	RunReport(ctx context.Context, plan ReportPlan) (ReportResult, error)

	// StageSemantic resolves a stage id to its canonical semantic
	// (open|won|lost) plus owning pipeline — the lookup the advance_deal
	// tier resolver trusts instead of labels or request args.
	StageSemantic(ctx context.Context, stageID ids.UUID) (semantic string, pipelineID ids.UUID, err error)

	// Every write carries provenance and the acting Principal from ctx.
	Create(ctx context.Context, in CreateInput) (EntityRef, error)
	Update(ctx context.Context, in UpdateInput) (EntityRef, error)
	AdvanceDeal(ctx context.Context, in AdvanceDealInput) (AdvanceDealResult, error)
	// Archive soft-deletes one contact/company/deal/project, or one
	// relationship edge (🟡 on the tool surface: a visibility change is hard to
	// undo for whoever needed the row). Leads leave through their own lifecycle
	// verbs. Archiving an edge is how a contact's employment ENDS on this seam —
	// an edge's endpoints are what it is, so they are never patched.
	Archive(ctx context.Context, ref EntityRef) (EntityRef, error)
	// Merge folds source into target (contact/company only), non-lossy,
	// and returns the survivor's ref (features/01 §1.3). 🟡 on the tool
	// surface: collapsing two records into one is destructive and hard to
	// reverse, so an agent stages it for human confirmation. It is a
	// cross-module orchestration owned by the composition root's
	// composite, never one module writing a sibling's tables (ADR-0054 §9).
	Merge(ctx context.Context, in MergeInput) (EntityRef, error)
	// PromoteLead graduates a lead into a contact (dedupe-aware: merged
	// reports true when an existing contact absorbed the lead). 🟡 — a
	// lifecycle transition that materializes records; cross-module
	// orchestration like Merge.
	//
	// ifVersion refuses the promotion unless the lead is still at that
	// version. It is on the seam rather than left to a caller's own guard
	// because promotion is STAGED for approval: the version the human was
	// shown is released with the approval, and a pin staged and never applied
	// is a guarantee the approvals surface advertises and the write does not
	// keep. Nil attaches no precondition.
	PromoteLead(ctx context.Context, id ids.UUID, trigger string, evidenceNote *string, ifVersion *int64, choice PromotionDealChoice) (ref EntityRef, merged bool, err error)

	// Freshness lets a 🟡 high-value action force a synchronous live
	// read-through to the incumbent before acting (03e §2.3), bypassing
	// the mirror exactly where correctness matters.
	Freshness(ctx context.Context, ref EntityRef) (FreshnessInfo, error)
}

// Record is one provider-served record plus the trust metadata that rides
// with it (overlay reads are T2-labelled end-to-end, AC-OV-5).
type Record struct {
	Ref       EntityRef
	Fields    json.RawMessage
	Version   int64
	Freshness FreshnessInfo
}

// CreateInput — Fields is the typed domain struct for EntityType
// (*crmcore.Contact, …); the provenance stamps are required, not optional.
type CreateInput struct {
	EntityType EntityType
	Fields     any
	Source     string
	CapturedBy string
}

// UpdateInput — IfVersion carries the caller's If-Match value; on skew the
// provider returns apperrors.ErrVersionSkew and changes nothing.
type UpdateInput struct {
	Ref        EntityRef
	Patch      any
	Source     string
	CapturedBy string
	IfVersion  *int64
	// Trail names what the audit trail calls this write and what it records
	// about it. The zero value is an ordinary update carrying no evidence, so
	// a caller that does not care never names one. Only the reversal path sets
	// it: a restore is an ordinary update in every respect except what the
	// trail calls it, which is why it travels on this input rather than
	// through a second write engine.
	Trail auditverb.Trail
	// Clear names the wire fields to set to NULL. A JSON null cannot say so.
	// It decodes to nil, which a module reads as "not supplied", so the write
	// succeeds and the field keeps its value.
	//
	// The reversal path and the update_record tool set it, the tool from the
	// nulls in its patch. The record's update path clears what it can and
	// refuses the rest by name.
	Clear []string
}

// AdvanceDealInput moves a deal to a stage; the provider appends
// deal_stage_history and emits deal.stage_changed.
type AdvanceDealInput struct {
	WorkStartsOn               *time.Time
	BillingMonths              *int
	BillingModel               *string
	ConfirmedBillingTotalMinor *int64

	DealID    ids.UUID
	ToStageID ids.UUID
	// LostReason is the note on a loss. A move to a lost stage needs it or
	// LostReasonCode (deal_lost_reason); a move elsewhere ignores it.
	LostReason *string
	// LostReasonCode is a loss reason key, validated by the deal store's loss
	// check. Without one a loss is recorded with its note alone, as unmapped.
	LostReasonCode *string
	// WonWithoutContractReason says why a win has no agreement behind it
	// (ADR-0109 §6). Without it on this seam an assistant could not answer the
	// win gate at all — the rule would refuse every agent-driven close of a
	// deal that legitimately has no paper.
	WonWithoutContractReason *string
	WonWithoutContractDetail *string
	Source                   string
	CapturedBy               string
	IfVersion                *int64
}

// AdvanceDealResult is the moved deal and the probability the move set:
// ProbabilityNote is one sentence, empty when the move changed no stage.
type AdvanceDealResult struct {
	Ref             EntityRef
	ProbabilityNote string
}

// MergeInput folds SourceID into TargetID (the survivor). Type is contact
// or company only — deals and leads have no merge verb. The audit
// provenance comes from the acting Principal on ctx, like every write.
type MergeInput struct {
	Type     EntityType
	SourceID ids.UUID
	TargetID ids.UUID
}

// FreshnessInfo travels in tool responses so an agent knows how stale the
// record it is answering from may be. Authoritative is true for a provider
// that holds the record itself, and an adapter serving a copy of somebody
// else's system answers false while that copy is behind.
type FreshnessInfo struct {
	LastSyncedAt  time.Time
	Authoritative bool
}

// The per-record provenance labels, spelled here so the REST and tool surfaces
// answer with one vocabulary. They mirror the contract's SearchResultTrustTier,
// which a test holds.
const (
	TrustTierAuthoritative = "authoritative"
	TrustTierExternal      = "external"
)

// TrustTier is what this record's provenance lets a surface claim.
//
// It answers whether this installation holds the record. That is a narrower
// question than who wrote the content. A connector-captured row stored here is
// authoritative, and still carries an automated writer's tier on the envelope.
// The two labels are not rival answers.
//
// Absent is a third state and it means unknown, so a surface that knows says
// so. Omitting the label on a native read reports the weaker of two claims.
func (f FreshnessInfo) TrustTier() string {
	if f.Authoritative {
		return TrustTierAuthoritative
	}
	return TrustTierExternal
}

// SearchQuery is the governed search shape: full-text plus structured
// filters, cursor-paginated per the contract's keyset convention or opened at
// an offset.
type SearchQuery struct {
	Text        string
	EntityTypes []EntityType
	Filters     map[string]string
	Cursor      string
	// Offset opens the page that many rows into the list's order; nil opens its top.
	Offset *int
	Limit  int
}

// OffsetUnsupportedError refuses an offset on a record type whose list pages by
// cursor alone.
type OffsetUnsupportedError struct{ Type EntityType }

func (e *OffsetUnsupportedError) Error() string {
	return "datasource: the " + string(e.Type) + " list takes no offset"
}

// FieldFault names the offset as the input to drop.
func (e *OffsetUnsupportedError) FieldFault() (field, code, message string) {
	return "offset", "offset_unsupported", "the " + string(e.Type) + " list takes no offset; page it with cursor"
}

type SearchResult struct {
	Records    []Record
	NextCursor string
	HasMore    bool
}

// ObjectDef / FieldDef expose schema introspection — whichever system the
// provider answers for.
type ObjectDef struct {
	Type   EntityType
	Label  string
	Fields []FieldDef
}

type FieldDef struct {
	Name     string
	Type     string
	Nullable bool
	Custom   bool // true for fork-owned x_ columns
}

// ReportPlan is a compiled, declarative query plan — never free SQL
// (ADR-0004; the crm gen report golden-file pins its serialization).
type ReportPlan struct {
	Entity  EntityType        `json:"entity"`
	Select  []string          `json:"select"`
	Filter  map[string]string `json:"filter,omitempty"`
	GroupBy []string          `json:"group_by,omitempty"`
}

type ReportResult struct {
	Columns []string
	Rows    [][]any
}
