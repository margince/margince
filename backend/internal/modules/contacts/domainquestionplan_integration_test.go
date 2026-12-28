// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package contacts

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/testdb"
)

func TestDomainQuestionsDoNotDecideUnaddressedDomains(t *testing.T) {
	t.Parallel()
	e := setupDedupe(t)
	ctx := e.as()
	err := e.store.tx(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `WITH senders AS MATERIALIZED (
 SELECT gen_random_uuid() sender,gen_random_uuid() mail,'unrelated-'||i||'.test' domain FROM generate_series(1,1200) i
), known_contacts AS (
 INSERT INTO contact(id,full_name,source,captured_by) SELECT sender,domain,'manual','human:test' FROM senders
), addresses AS (
 INSERT INTO contact_email(contact_id,email,source,captured_by) SELECT sender,'sender@'||domain,'manual','human:test' FROM senders
), messages AS (
 INSERT INTO activity(id,kind,subject,direction,source_system,source_id,source,captured_by,occurred_at)
 SELECT mail,'email','hi','inbound','gmail',mail::text,'gmail:seed','connector:gmail',now() FROM senders
), parties AS (
 INSERT INTO activity_participant(activity_id,role,address,user_id,address_domain_folded)
 SELECT mail,'from','sender@'||domain,NULL::uuid,domain FROM senders
 UNION ALL SELECT mail,'to',lower(u.email),u.id,u.email_domain_folded FROM senders CROSS JOIN app_user u WHERE u.id=$1
)
INSERT INTO company_domain_disposition(domain,pending_reason)
 SELECT domain,'unevidenced' FROM senders`, e.otherRep); err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	analyzeAsOwner(t, "activity", "activity_participant", "company_domain_disposition", "contact_email")
	err = e.store.tx(ctx, func(tx pgx.Tx) error {
		other := database.WithHeldTx(e.asOther(), tx)
		questions, err := e.store.OpenDomainQuestionsForOwner(other)
		if err != nil {
			return err
		}
		if len(questions) != DomainQuestionLimit {
			return fmt.Errorf("other reader got %d questions, want full page", len(questions))
		}
		for _, mode := range []string{"force_generic_plan", "force_custom_plan"} {
			if err := (historyScale{}).plan(ctx, tx, mode); err != nil {
				return err
			}
			trace := &historyPlanTrace{needle: "wd.source = 'domain_question'"}
			held := database.WithHeldTx(ctx, historyPlanTx{Tx: tx, trace: trace})
			rows, err := e.store.OpenDomainQuestionsForOwner(held)
			if err != nil {
				return err
			}
			if len(rows) != 0 || trace.query == "" {
				return fmt.Errorf("got %d questions or missing plan", len(rows))
			}
			raw, err := testdb.ExplainCachedStatement(ctx, tx, trace.query, trace.args)
			if err != nil {
				return err
			}
			var plans []struct {
				Plan      mailboxPlanNode
				Execution float64 `json:"Execution Time"` //nolint:tagliatelle // PostgreSQL sets the field name.
			}
			if err := json.Unmarshal(raw, &plans); err != nil {
				return err
			}
			if len(plans) != 1 {
				return fmt.Errorf("expected one plan, got %d", len(plans))
			}
			plan := plans[0].Plan
			hits := plan.SharedHits + plan.SharedReads
			t.Logf("%s: %.3f ms, %d buffers", mode, plans[0].Execution, hits)
			if !plan.skipsDomainDecider() {
				return errors.New("ran the domain decider for unrelated mail")
			}
			if hits > 500 {
				return fmt.Errorf("empty reader visited %d buffers for unrelated questions", hits)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func (n mailboxPlanNode) skipsDomainDecider() bool {
	if (strings.HasPrefix(n.Alias, "vendor_mail") || strings.HasPrefix(n.Alias, "question_mail")) && n.ActualLoops > 0 {
		return false
	}
	for _, child := range n.Plans {
		if !child.skipsDomainDecider() {
			return false
		}
	}
	return true
}
