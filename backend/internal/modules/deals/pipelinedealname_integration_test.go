// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package deals

import (
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func TestAPipelineKeepsItsDealNameTemplateAndRefusesAnUnknownPlaceholder(t *testing.T) {
	t.Parallel()
	e := setupConfigEnv(t)
	ctx := e.as()
	template := " Partner {company} "
	created, err := e.store.CreatePipeline(ctx, CreatePipelineInput{Name: "Partners", DealNameTemplate: &template})
	if err != nil {
		t.Fatalf("creating with a template: %v", err)
	}
	if created.DealNameTemplate == nil || *created.DealNameTemplate != "Partner {company}" {
		t.Fatalf("created template = %v", created.DealNameTemplate)
	}
	id := ids.From[ids.PipelineKind](ids.UUID(created.Id))
	var audited, announced *string
	if err := e.owner.QueryRow(ctx, `SELECT after->>'deal_name_template' FROM audit_log
		WHERE entity_type = 'pipeline' AND entity_id = $1 AND action = 'create'`, id.UUID).Scan(&audited); err != nil {
		t.Fatalf("reading the create audit row: %v", err)
	}
	if err := e.owner.QueryRow(ctx, `SELECT envelope::text FROM event_outbox
		WHERE envelope->>'type' = 'pipeline.created' AND envelope->'entity'->>'id' = $1`, id.String()).Scan(&announced); err != nil {
		t.Fatalf("reading the pipeline.created event: %v", err)
	}
	if audited == nil || *audited != "Partner {company}" || announced == nil || !strings.Contains(*announced, `"deal_name_template": "Partner {company}"`) {
		t.Fatalf("audit template = %v, event = %v; want both to carry Partner {company}", audited, *announced)
	}

	bad := "{topic} deal"
	if _, err := e.store.UpdatePipeline(ctx, id, UpdatePipelineInput{DealNameTemplate: &bad, DealNameTemplateSet: true}); err == nil {
		t.Fatal("an unknown placeholder was saved")
	}
	if _, err := e.store.CreatePipeline(ctx, CreatePipelineInput{Name: "Other", DealNameTemplate: &bad}); err == nil {
		t.Fatal("a pipeline was created with an unknown placeholder")
	}
	got, err := e.store.GetPipeline(ctx, id)
	if err != nil || got.DealNameTemplate == nil || *got.DealNameTemplate != "Partner {company}" {
		t.Fatalf("after a refused save the template = %v (%v)", got.DealNameTemplate, err)
	}

	renamed := "{company} - {pipeline}"
	if _, err := e.store.UpdatePipeline(ctx, id, UpdatePipelineInput{DealNameTemplate: &renamed, DealNameTemplateSet: true}); err != nil {
		t.Fatal(err)
	}
	if got, _ = e.store.GetPipeline(ctx, id); got.DealNameTemplate == nil || *got.DealNameTemplate != renamed {
		t.Fatalf("updated template = %v", got.DealNameTemplate)
	}
	if _, after := e.auditImages(t, "pipeline", id.UUID); after["deal_name_template"] != renamed {
		t.Fatalf("update audit after-image = %v, want the new template", after)
	}
	if _, err := e.store.UpdatePipeline(ctx, id, UpdatePipelineInput{DealNameTemplateSet: true}); err != nil {
		t.Fatal(err)
	}
	if got, _ = e.store.GetPipeline(ctx, id); got.DealNameTemplate != nil {
		t.Fatalf("cleared template = %q, want none", *got.DealNameTemplate)
	}
}
