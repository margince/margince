// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package contractwrites

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/compose/integration/testworkspace"
	contractsapi "github.com/margince/margince/backend/internal/contracts/contracts"
	eventsapi "github.com/margince/margince/backend/internal/contracts/events"
	"github.com/margince/margince/backend/internal/modules/contracts"
	"github.com/margince/margince/backend/internal/shared/kernel/events"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// A patch is one change. Its row, the audit row that says what changed and the
// event that tells consumers are written by one transaction.
func TestAContractPatchCommitsItsRowItsAuditAndItsEventTogether(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	company := e.SeedCompany(t, "Acme", nil)
	created, err := e.Contracts.CreateContract(e.Admin(), contracts.CreateContractInput{
		CompanyID: ids.From[ids.CompanyKind](company), Title: "MSA 2026",
		ValueBasis: contracts.BasisTotal, Source: "manual",
	})
	if err != nil {
		t.Fatal(err)
	}
	id := ids.UUID(created.Id)
	ctx := e.Admin()
	correlation, _ := principal.CorrelationID(ctx)
	retitled := "MSA 2026, amended"
	if _, err := e.Contracts.UpdateContract(ctx, ids.From[ids.ContractKind](id),
		contractsapi.UpdateContractRequest{Title: &retitled}, nil, nil); err != nil {
		t.Fatalf("patching the title: %v", err)
	}

	var title, rowXact, auditXact, eventXact, before, after string
	var envelope []byte
	if err := testworkspace.OwnerConn(t).QueryRow(context.Background(), `
		SELECT c.title, c.xmin::text, a.xmin::text, a.before->>'title', a.after->>'title',
		       o.xmin::text, o.envelope
		  FROM contract c
		  JOIN audit_log a ON a.entity_type = 'contract' AND a.entity_id = c.id AND a.action = 'update'
		  JOIN event_outbox o ON o.envelope #>> '{trace,audit_log_id}' = a.id::text
		 WHERE c.id = $1`, id).Scan(
		&title, &rowXact, &auditXact, &before, &after, &eventXact, &envelope); err != nil {
		t.Fatalf("reading the patched row with its audit row and its event: %v", err)
	}
	if title != retitled {
		t.Errorf("the row holds %q, want %q", title, retitled)
	}
	if auditXact != rowXact || eventXact != rowXact {
		t.Errorf("the row, audit and event were written by transactions %s, %s and %s; they must be one",
			rowXact, auditXact, eventXact)
	}
	if before != "MSA 2026" || after != retitled {
		t.Errorf("the audit row says %q → %q, want %q → %q", before, after, "MSA 2026", retitled)
	}

	var env events.Envelope
	if err := json.Unmarshal(envelope, &env); err != nil {
		t.Fatalf("decoding the event: %v", err)
	}
	var payload eventsapi.PublicEventContractUpdated
	if err := json.Unmarshal(env.Payload, &payload); err != nil {
		t.Fatalf("decoding the event's payload: %v", err)
	}
	if env.Type != "contract.updated" || env.Entity.ID != id || env.Trace.CorrelationID != correlation {
		t.Errorf("the event is %s on %s in request %s, want contract.updated on %s in request %s",
			env.Type, env.Entity.ID, env.Trace.CorrelationID, id, correlation)
	}
	if payload.ChangedFields["title"] != retitled || len(payload.ChangedFields) != 1 {
		t.Errorf("the event says %v changed, want only the title %q", payload.ChangedFields, retitled)
	}
}

// Creating, activating and archiving a contract each commit the contract row,
// the audit row that records the act and the event that announces it together.
func TestEachContractLifecycleWriteCommitsItsAuditAndItsEventTogether(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	company := e.SeedCompany(t, "Acme", nil)
	created, err := e.Contracts.CreateContract(e.Admin(), contracts.CreateContractInput{
		CompanyID: ids.From[ids.CompanyKind](company), Title: "MSA 2027",
		ValueBasis: contracts.BasisTotal, Source: "manual",
	})
	if err != nil {
		t.Fatal(err)
	}
	id := ids.From[ids.ContractKind](ids.UUID(created.Id))
	assertContractWriteShape(t, id.UUID, "contract.created", "create")

	if _, err := e.Contracts.ChangeStatus(e.Admin(), id, contracts.StatusActive, nil); err != nil {
		t.Fatalf("activating: %v", err)
	}
	assertContractWriteShape(t, id.UUID, "contract.status_changed", "update")

	if err := e.Contracts.ArchiveContract(e.Admin(), id); err != nil {
		t.Fatalf("archiving: %v", err)
	}
	assertContractWriteShape(t, id.UUID, "contract.archived", "archive")
}

// assertContractWriteShape reads the contract's newest event of one type, the
// audit row its trace names and the contract row. One transaction wrote all
// three, and the audit row records the act on the contract.
func assertContractWriteShape(t *testing.T, contract ids.UUID, eventType, action string) {
	t.Helper()
	var rowXact, auditXact, eventXact, auditAction string
	if err := testworkspace.OwnerConn(t).QueryRow(context.Background(), `
		SELECT c.xmin::text, a.xmin::text, a.action, o.xmin::text
		  FROM event_outbox o
		  JOIN audit_log a ON a.id::text = o.envelope #>> '{trace,audit_log_id}'
		  JOIN contract c ON c.id = a.entity_id AND a.entity_type = 'contract'
			 AND a.entity_id::text = o.envelope #>> '{entity,id}'
		 WHERE o.envelope->>'type' = $1 AND o.envelope #>> '{entity,id}' = $2::text
		 ORDER BY o.seq DESC LIMIT 1`, eventType, contract).Scan(
		&rowXact, &auditXact, &auditAction, &eventXact); err != nil {
		t.Fatalf("reading the %s event with its audit row and the contract: %v", eventType, err)
	}
	if auditAction != action {
		t.Errorf("the audit row beside %s records %q, want %q", eventType, auditAction, action)
	}
	if auditXact != rowXact || eventXact != rowXact {
		t.Errorf("%s: the contract, audit and event were written by transactions %s, %s and %s; they must be one",
			eventType, rowXact, auditXact, eventXact)
	}
}
