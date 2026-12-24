// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package agents

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	companiesapi "github.com/margince/margince/backend/internal/contracts/companies"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/ports/baselanguage"
	"github.com/margince/margince/backend/internal/shared/ports/datasource"
	"github.com/margince/margince/backend/internal/shared/ports/mcp"
)

// PartnerSetUpFields are the terms a partner program starts with. There is no
// margin tier: a human sets it on the company's Partner tab.
type PartnerSetUpFields struct {
	Kinds         []string
	Stage         *string
	NextStep      *string
	NextStepDueAt *time.Time
}

// PartnerSetUp is the contacts store's partner set-up, as the agent tool needs it.
type PartnerSetUp interface {
	// Check answers what SetUp would refuse for the caller, this company and
	// this stage now.
	Check(ctx context.Context, companyID ids.UUID, stage *string) error
	// SetUp returns the written partner as JSON, already masked for the caller.
	SetUp(ctx context.Context, companyID ids.UUID, fields PartnerSetUpFields) (json.RawMessage, error)
}

var setUpPartnerCopy = toolCopy{
	Purpose: "Set up a partner program on a company that has none, with its kinds, a relationship " +
		"stage and a next step. The next step becomes a task on the company, held by the human " +
		"you act for.",
	Limits: "Waits for a human to approve. The margin tier is not an argument: it decides " +
		"commission on every later deal, so a human sets it on the company's Partner tab. " +
		"Refused when the company already has a partner program, and needs the company.update grant.",
	Instead: "Use update_record to change a company's other fields.",
	Retain: "A staged answer's approval id is what the retry carries. The answer is the " +
		"partner program as it now stands.",
}

type setUpPartnerArgs struct {
	CompanyID         ids.UUID `json:"company_id"`
	PartnerKinds      []string `json:"partner_kinds"`
	PartnerRole       *string  `json:"partner_role"`
	RelationshipStage *string  `json:"relationship_stage"`
	NextStep          *string  `json:"next_step"`
	NextStepDueAt     *string  `json:"next_step_due_at"`
}

type setUpPartner struct {
	p        datasource.SystemOfRecordProvider
	partners PartnerSetUp
	language baselanguage.Resolver
}

const setUpPartnerToolName = "set_up_partner"

func (t setUpPartner) Spec() mcp.ToolSpec {
	return mcp.ToolSpec{
		Name: setUpPartnerToolName, Title: "Set up a partner program", Version: toolVersionV1,
		Description: setUpPartnerCopy.render(),
		Instead:     setUpPartnerCopy.Instead,
		// Waits for a human even when a passport acts as its user. The web app
		// sets a program up directly. An assistant naming a company a partner is
		// a request for someone to look at.
		RequiredScope: principal.ScopeWrite, Tier: mcp.TierConfirmationRequired, WaitsEvenForItsUser: true,
		Unlisted:  true,
		OpenAPIOp: "setUpPartner",
		InputSchema: schema(`{"type":"object","required":["company_id"],"properties":{
			"company_id":{"type":"string","format":"uuid","description":"The company to make a partner"},
			"partner_kinds":{"type":"array","minItems":1,"items":{"type":"string","enum":["hosting","consulting","strategic","referral"]},"description":"Every kind the partner holds. Required unless partner_role is sent"},
			"partner_role":{"type":"string","enum":["hosting","consulting","strategic"],"description":"Deprecated: send partner_kinds"},
			"relationship_stage":{"type":"string","description":"An active key from the partner stage list (read_view listPartnerStages). Without one the program starts on the first candidate stage"},
			"next_step":{"type":"string","description":"The one next thing to do with the partner. Written as a task on the company, held by the human you act for"},
			"next_step_due_at":{"type":"string","format":"date","description":"The day the next step is due. Needs next_step"},
			"approval_id":{"type":"string","format":"uuid","description":"Set on approved retry"}},
			"additionalProperties":false}`),
		OutputSchema: schemaFor[commonapi.Partner](),
	}
}

// decodeSetUpPartner reads the arguments, refusing a margin tier before the
// closed schema can answer with a vaguer "unknown argument".
func decodeSetUpPartner(in json.RawMessage) (setUpPartnerArgs, error) {
	var named map[string]json.RawMessage
	if err := json.Unmarshal(in, &named); err == nil {
		if _, tier := named["margin_tier"]; tier {
			return setUpPartnerArgs{}, marginTierIsHumanOnly()
		}
	}
	var args setUpPartnerArgs
	if err := decodeArgs(in, &args); err != nil {
		return args, err
	}
	// The closed vocabularies are the contract's, and an unknown word is a
	// refusal here, not a database CHECK failure after the approval is spent.
	// The stage list is the installation's, so Check asks the store about it.
	if args.PartnerKinds == nil && args.PartnerRole != nil {
		if !companiesapi.SetUpPartnerRequestPartnerRole(*args.PartnerRole).Valid() {
			return args, &BadArgsError{Field: "partner_role", Cause: errors.New("partner_role must be hosting, consulting or strategic")}
		}
		args.PartnerKinds = []string{*args.PartnerRole}
	}
	if len(args.PartnerKinds) == 0 {
		return args, &BadArgsError{Field: "partner_kinds", Cause: errors.New("partner_kinds needs at least one of hosting, consulting, strategic or referral")}
	}
	for _, kind := range args.PartnerKinds {
		if !commonapi.PartnerKind(kind).Valid() {
			return args, &BadArgsError{Field: "partner_kinds", Cause: errors.New("partner_kinds holds only hosting, consulting, strategic or referral")}
		}
	}
	return args, refuseUnwritableNextStep(args)
}

// refuseUnwritableNextStep refuses before staging a next step its task could
// not carry: an empty one, or a due day with no step.
func refuseUnwritableNextStep(args setUpPartnerArgs) error {
	if args.NextStep != nil && strings.TrimSpace(*args.NextStep) == "" {
		return &BadArgsError{Field: "next_step", Cause: errors.New("next_step is empty; say what is to be done, or leave it out")}
	}
	if args.NextStep == nil && args.NextStepDueAt != nil {
		return &BadArgsError{Field: "next_step_due_at", Cause: errors.New("next_step_due_at needs next_step: say what is due")}
	}
	return nil
}

// marginTierIsHumanOnly is the refusal for a call that names a tier.
func marginTierIsHumanOnly() error {
	return &BadArgsError{
		Field: "margin_tier",
		Cause: errors.New("the margin tier decides commission on every later deal, so a human sets it on the company's Partner tab"),
	}
}

func (t setUpPartner) StageInfo(ctx context.Context, in json.RawMessage) (StageInfo, error) {
	args, err := decodeSetUpPartner(in)
	if err != nil {
		return StageInfo{}, err
	}
	// The step is written as a task, so the grant is asked before the card is
	// staged rather than after its approval is spent.
	if args.NextStep != nil {
		if err := auth.Require(ctx, "activity", principal.ActionCreate); err != nil {
			return StageInfo{}, err
		}
	}
	return StageSubject(ctx, NewSetUpPartnerCall(t.p, t.partners, t.language,
		SetUpPartnerCommand{CompanyID: args.CompanyID, Kinds: args.PartnerKinds, Stage: args.RelationshipStage}))
}

func (t setUpPartner) Handle(ctx context.Context, in json.RawMessage) (json.RawMessage, error) {
	args, err := decodeSetUpPartner(in)
	if err != nil {
		return nil, err
	}
	fields := PartnerSetUpFields{Kinds: args.PartnerKinds, Stage: args.RelationshipStage, NextStep: args.NextStep}
	if args.NextStepDueAt != nil {
		due, err := time.Parse(time.DateOnly, *args.NextStepDueAt)
		if err != nil {
			return nil, &BadArgsError{Field: "next_step_due_at", Cause: errors.New("next_step_due_at must be a date like 2026-11-30")}
		}
		fields.NextStepDueAt = &due
	}
	written, err := t.partners.SetUp(ctx, args.CompanyID, fields)
	if err != nil {
		return nil, err
	}
	// The write is committed. A caller holding the update grants but not the
	// read grants gets the store's own masked result and no evidence record.
	rec, err := t.p.Read(ctx, datasource.EntityRef{Type: datasource.EntityPartner, ID: args.CompanyID})
	if errors.Is(err, apperrors.ErrPermissionDenied) || errors.Is(err, apperrors.ErrNotFound) || errors.Is(err, apperrors.ErrArchived) {
		return written, nil
	}
	if err != nil {
		return nil, err
	}
	noteRecord(ctx, rec)
	return rec.Fields, nil
}
