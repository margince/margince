// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package agents

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"time"

	commissionsapi "github.com/margince/margince/backend/internal/contracts/commissions"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	reportsapi "github.com/margince/margince/backend/internal/contracts/reports"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/ports/mcp"
)

// ReportingRead selects a read operation over the same reporting engine as HTTP.
type ReportingRead struct {
	Scheduled         bool                           `json:"scheduled,omitempty"`
	Archived          bool                           `json:"archived,omitempty"`
	Mode              string                         `json:"mode" enum:"catalog,evaluate,reports,report,report_evaluation,editions,edition,evidence,compare,commission_summary"`
	Selection         commonapi.ReportingSelection   `json:"selection,omitempty"`
	ID                ids.UUID                       `json:"id,omitempty"`
	RightID           ids.UUID                       `json:"right_id,omitempty"`
	Reference         commonapi.ReportingEvidenceRef `json:"reference,omitempty"`
	EvaluationKey     string                         `json:"evaluation_key,omitempty"`
	EvaluatedAt       time.Time                      `json:"evaluated_at,omitempty"`
	FrameworkRevision int64                          `json:"framework_revision,omitempty"`
	Revision          *int64                         `json:"revision,omitempty" minimum:"1"`
	Cursor            *string                        `json:"cursor,omitempty"`
	Limit             int                            `json:"limit,omitempty" minimum:"1" maximum:"100"`
}

// ReportingAnswer preserves typed results across the MCP boundary.
type ReportingAnswer struct {
	Catalog    *commonapi.ReportingCatalog      `json:"catalog,omitempty"`
	Evaluation *commonapi.ReportingEvaluation   `json:"evaluation,omitempty"`
	Reports    *reportsapi.ReportingReportList  `json:"reports,omitempty"`
	Report     *reportsapi.ReportingReport      `json:"report,omitempty"`
	Editions   *reportsapi.ReportingEditionList `json:"editions,omitempty"`
	Edition    *reportsapi.ReportingEdition     `json:"edition,omitempty"`
	Evidence   *reportsapi.ReportingEvidence    `json:"evidence,omitempty"`
	Comparison *reportsapi.ReportingComparison  `json:"comparison,omitempty"`
	// CommissionSummary is the open partner commission liability, answered by
	// the ledger's own summary as GET /commissions/summary answers it.
	CommissionSummary *commissionsapi.CommissionSummaryResponse `json:"commission_summary,omitempty"`
}

// ReportingReader injects the reporting service without a sibling-module dependency.
type ReportingReader func(context.Context, ReportingRead) (ReportingAnswer, error)

// RegisterReportingTool exposes the bounded reporting read surface to agents.
func RegisterReportingTool(registry *Registry, read ReportingReader) {
	registry.Register(readReporting{read: read})
}

type readReporting struct{ read ReportingReader }

var reportingReadCopy = toolCopy{
	Purpose: "Discover standard sales metrics, evaluate the same graphs as Analytics, or reopen saved report definitions and frozen editions.",
	Limits:  "commission_summary answers the open partner commission liability. Catalog returns permitted metric IDs and blocks. Evaluate requires a selection. Report, report_evaluation (a saved report evaluated now, optionally at a revision) and editions require a report id; edition requires an edition id. Evidence requires the evaluation receipt and selection, or an edition id, plus its exact reference. Compare requires two edition IDs. Always retain coverage and capture times when quoting numbers.",
	Instead: "Use run_analytics_query for custom groupings and compose_analytics_report for a document. Configure targets, report sharing and schedules in Analytics.",
}

func (t readReporting) Spec() mcp.ToolSpec {
	return mcp.ToolSpec{Name: "read_reporting", Title: "Read sales reporting", Version: toolVersionV1, Description: reportingReadCopy.render(), Instead: reportingReadCopy.Instead, RequiredScope: principal.ScopeRead, Tier: mcp.TierAutoExecute, Unlisted: true, ProductMadeAnswer: true, OpenAPIOp: "evaluateReporting", InputSchema: reportingReadInput, OutputSchema: schema(`{"type":"object","properties":{"catalog":{"type":"object"},"evaluation":{"type":"object"},"reports":{"type":"object"},"report":{"type":"object"},"editions":{"type":"object"},"edition":{"type":"object"},"evidence":{"type":"object"},"comparison":{"type":"object"},"commission_summary":{"type":"object"}},"additionalProperties":false}`)}
}

func (t readReporting) Handle(ctx context.Context, in json.RawMessage) (json.RawMessage, error) {
	var request ReportingRead
	if err := decodeArgs(in, &request); err != nil {
		return nil, err
	}
	if err := requireReportingIDs(request); err != nil {
		return nil, err
	}
	noteDerivedContent(ctx)
	answer, err := t.read(ctx, request)
	if err != nil {
		return nil, err
	}
	return json.Marshal(answer)
}

var (
	reportingReadInput   = describedSchema[ReportingRead](pipelineIDProvenance, windowRule)
	reportingMetricInput = metricReferenceSchema()
)

// metricReferenceSchema is the metric reference's shape without the
// selection's layout. A metric reference names one figure over a population.
// The layout places charts, which no figure reads, and reciting its sections,
// cards and questions would cost every caller's window on every step.
func metricReferenceSchema() json.RawMessage {
	shape, err := describeType(reflect.TypeFor[reportsapi.ReportMetricReference]())
	if err != nil {
		//craft:ignore panic-in-domain Tool schemas are constructed at composition time; an unsupported static type must fail boot.
		panic(fmt.Sprintf("describe metric reference: %v", err))
	}
	delete(shape.Properties["selection"].Properties, "layout")
	shape.Description = pipelineIDProvenance
	noteTimestamps(shape, windowRule)
	if err := noteContractEnums(reflect.TypeFor[reportsapi.ReportMetricReference](), shape); err != nil {
		//craft:ignore panic-in-domain Tool schemas are constructed at composition time; an enum the contract table lacks must fail boot.
		panic(fmt.Sprintf("note metric reference enums: %v", err))
	}
	raw, err := json.Marshal(shape)
	if err != nil {
		//craft:ignore panic-in-domain Tool schemas are constructed at composition time; a shape that cannot marshal must fail boot.
		panic(fmt.Sprintf("render metric reference: %v", err))
	}
	recordReflectedInput(reflect.TypeFor[reportsapi.ReportMetricReference](), raw)
	return raw
}

func describedSchema[T any](description, rule string) json.RawMessage {
	shape, err := describeType(reflect.TypeFor[T]())
	if err != nil {
		//craft:ignore panic-in-domain Tool schemas are constructed at composition time; an unsupported static type must fail boot.
		panic(fmt.Sprintf("describe tool input: %v", err))
	}
	shape.Description = description
	noteTimestamps(shape, rule)
	if err := noteContractEnums(reflect.TypeFor[T](), shape); err != nil {
		//craft:ignore panic-in-domain Tool schemas are constructed at composition time; an enum the contract table lacks must fail boot.
		panic(fmt.Sprintf("note tool input enums: %v", err))
	}
	raw, err := json.Marshal(shape)
	if err != nil {
		//craft:ignore panic-in-domain A schema encoding failure is a composition defect, before any request is admitted.
		panic(fmt.Sprintf("encode tool input: %v", err))
	}
	recordReflectedInput(reflect.TypeFor[T](), raw)
	return raw
}
