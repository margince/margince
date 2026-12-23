// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package company360

// The account scan end to end, over a real database: an open of the page
// queues a read, the worker settles what the model grounded, the reader can
// put a finding off exactly as a rule's row, the rail hears every transition
// — and a message outside the reader's audience is never quoted, however
// the model tries.

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	company360svc "github.com/margince/margince/backend/internal/compose/company360"
	"github.com/margince/margince/backend/internal/compose/companyscan"
	"github.com/margince/margince/backend/internal/compose/integration/recordfixture"
	"github.com/margince/margince/backend/internal/compose/integration/testworkspace"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	companiesapi "github.com/margince/margince/backend/internal/contracts/companies"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/ports/model"
)

const theirAsk = "Before we go further my team wants to see a sample of the driver reports the units produce."

// seedInboundAsk is one message they sent, linked to the account, whose
// words the model may quote — or may not, when its audience excludes the
// reader. It is dated from scanAt, the instant the scan reads, so it stays
// inside the scan's window whatever the calendar says.
func seedInboundAsk(t *testing.T, e *recordfixture.Env, company ids.UUID, audience string, scanAt time.Time) ids.UUID {
	t.Helper()
	owner := testworkspace.OwnerConn(t)
	at := scanAt.AddDate(0, 0, -12).UTC().Truncate(time.Second)
	sent := testworkspace.SeedIDRow(t, owner, `INSERT INTO activity (id, kind, direction, subject, body, occurred_at, created_at, source, captured_by, audience)
		VALUES ($1, 'email', 'inbound', 'Telematics — next steps', $2, $4, $4, 'manual', 'human:x', $3)`, theirAsk, audience, at)
	e.WsExec(t, `INSERT INTO activity_link (activity_id, entity_type, company_id)
		VALUES ($1, 'company', $2)`, sent, company)
	return sent
}

// quotingLane answers every request with one finding resting on the given
// message and quoting the given words — the reply a model would give, with
// the id it was handed or one it made up.
type quotingLane struct {
	messageID string
	quote     string
	calls     int
}

func (l *quotingLane) Complete(_ context.Context, req model.Request) (model.Response, error) {
	l.calls++
	reply, err := json.Marshal(map[string]any{"findings": []map[string]any{{
		"kind": "question_unanswered", "title": "Send the sample reports",
		"reason":     "Jonas asked for sample driver reports and nothing has gone out.",
		"message_id": quotedMessageRef(req, l.quote, l.messageID), "quote": l.quote, "action": "draft_reply",
	}}})
	if err != nil {
		return model.Response{}, err
	}
	return model.Response{Text: string(reply)}, nil
}

// quotedMessageRef is the ref the request shows for the message whose text
// holds quote, which a model quoting it would cite. It is fallback when the
// request shows no such message.
func quotedMessageRef(req model.Request, quote, fallback string) string {
	for _, message := range req.Messages {
		start := strings.Index(message.Content, "{")
		end := strings.LastIndex(message.Content, "}")
		if start < 0 || end < start {
			continue
		}
		var payload struct {
			Messages []struct {
				ID   string `json:"id"`
				Text string `json:"text"`
			} `json:"messages"`
		}
		if json.Unmarshal([]byte(message.Content[start:end+1]), &payload) != nil {
			continue
		}
		for _, shown := range payload.Messages {
			if strings.Contains(shown.Text, quote) {
				return shown.ID
			}
		}
	}
	return fallback
}

// scanFor builds the scan over the composite read, recording what it
// queues so the test can play the worker's part. The 360 it is built on is
// returned too: the dismissal endpoint lives there, and it recognises the
// scan's findings only through the seam this wires.
func scanFor(e *recordfixture.Env, lane companyscan.Completer, queued *[]companyscan.Queued) (*companyscan.Service, *company360svc.Service) {
	view := company360Service(e)
	svc := companyscan.NewService(e.Pool, view, view, lane,
		func(_ context.Context, _ pgx.Tx, scan companyscan.Queued) error {
			*queued = append(*queued, scan)
			return nil
		},
		func() string { return "routing-test" }, func() time.Time { return company360Clock }, nil)
	view.RecogniseScanFindings(svc)
	return svc, view
}

func TestTheScanReadsTheAccountForTheReaderAndTheReaderCanPutAFindingOff(t *testing.T) {
	t.Parallel()
	e := recordfixture.Setup(t)
	company := ids.From[ids.CompanyKind](e.SeedCompany(t, "Nordlicht", &e.Rep1))
	message := seedInboundAsk(t, e, company.UUID, "workspace", company360Clock)
	lane := &quotingLane{messageID: message.String(), quote: "wants to see a sample of the driver reports"}
	var queued []companyscan.Queued
	svc, view := scanFor(e, lane, &queued)
	rep := e.As(e.Rep1, []ids.UUID{e.Team1}, testworkspace.AccountRepPerms)

	// The open: nothing stored, so a read is queued and the page is told so.
	first, err := svc.Ensure(rep, company, false)
	if err != nil {
		t.Fatalf("ensure: %v", err)
	}
	if first.State != companiesapi.CompanyScanStateQueued || len(queued) != 1 {
		t.Fatalf("state %q with %d queued, want a queued read", first.State, len(queued))
	}
	if lane.calls != 0 {
		t.Fatal("the ensure asked the model in-request; the read belongs to the worker")
	}
	// A second open while the read is in flight starts nothing twice.
	if again, _ := svc.Ensure(rep, company, true); again.State != companiesapi.CompanyScanStateQueued || len(queued) != 1 {
		t.Fatalf("a read in flight was queued again: %q, %d", again.State, len(queued))
	}

	// The worker, under the reader's own principal with the row as the trace.
	worker := principal.WithCorrelationID(rep, queued[0].ScanID)
	if err := svc.Run(worker, queued[0].ScanID, company); err != nil {
		t.Fatalf("run: %v", err)
	}
	done, err := svc.Get(rep, company)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if done.State != companiesapi.CompanyScanStateDone || done.GeneratedBy == nil || *done.GeneratedBy != commonapi.WrittenByModel {
		t.Fatalf("state %q by %v, want done by the model", done.State, done.GeneratedBy)
	}
	if done.Stale != nil && *done.Stale {
		t.Error("a scan just read is reported stale")
	}
	if done.Read == nil || done.Read.Exchanges != 1 || done.Read.WindowDays != 180 {
		t.Errorf("read = %+v, want the one exchange counted over 180 days", done.Read)
	}
	if len(done.Findings) != 1 {
		t.Fatalf("findings = %v, want the one grounded finding", kindsOf(done.Findings))
	}
	found := done.Findings[0]
	cited := found.Evidence[0]
	if cited.Quote == nil || !strings.Contains(theirAsk, *cited.Quote) || cited.Origin == nil || *cited.Origin != "Email they sent" {
		t.Errorf("receipt = quote %v, origin %v; want the message's own words and where they came from", cited.Quote, cited.Origin)
	}
	if found.Action == nil || found.Action.ActivityId == nil || found.Action.ActivityId.String() != message.String() {
		t.Errorf("action = %+v, want a draft anchored on the message", found.Action)
	}

	// Putting it off: the dismissal endpoint recognises the scan's finding
	// through the same seam it recognises a rule's row, and the next read
	// carries it no more.
	if err := view.DismissSuggestion(rep, company, found.Fingerprint, nil); err != nil {
		t.Fatalf("dismiss: %v", err)
	}
	after, err := svc.Get(rep, company)
	if err != nil {
		t.Fatalf("get after dismissal: %v", err)
	}
	if len(after.Findings) != 0 {
		t.Errorf("findings after dismissal = %v, want none", kindsOf(after.Findings))
	}

	// The rail heard every transition, keyed on the row: queued, running, done.
	var announced int
	if err := testworkspace.OwnerConn(t).QueryRow(context.Background(), `
		SELECT count(*) FROM event_outbox
		 WHERE envelope->>'type' = 'ai_task.state_changed'
		   AND envelope->'payload'->>'source' = $1
		   AND envelope->'payload'->>'occurrence_key' = $2`,
		companyscan.ActivitySource, queued[0].ScanID.String()).Scan(&announced); err != nil {
		t.Fatalf("count the rail events: %v", err)
	}
	if announced != 3 {
		t.Errorf("the rail heard %d transitions, want queued, running and done", announced)
	}
}

// The content gate. A message whose audience excludes the reader is not in
// the input, so the model — handed no such id — cannot cite it; and a reply
// that cites it anyway is refused whole. The account settles with no finding
// rather than with a quote the reader may not read.
func TestAMessageOutsideTheReadersAudienceIsNeverQuoted(t *testing.T) {
	t.Parallel()
	e := recordfixture.Setup(t)
	company := ids.From[ids.CompanyKind](e.SeedCompany(t, "Nordlicht", &e.Rep1))
	hidden := seedInboundAsk(t, e, company.UUID, "selected", company360Clock)
	lane := &quotingLane{messageID: hidden.String(), quote: "wants to see a sample of the driver reports"}
	var queued []companyscan.Queued
	svc, _ := scanFor(e, lane, &queued)
	rep := e.As(e.Rep1, []ids.UUID{e.Team1}, testworkspace.AccountRepPerms)

	if _, err := svc.Ensure(rep, company, false); err != nil {
		t.Fatalf("ensure: %v", err)
	}
	worker := principal.WithCorrelationID(rep, queued[0].ScanID)
	if err := svc.Run(worker, queued[0].ScanID, company); err != nil {
		t.Fatalf("run: %v", err)
	}
	got, err := svc.Get(rep, company)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if got.State != companiesapi.CompanyScanStateDone || lane.calls != 0 {
		t.Fatalf("state %q after %d model calls; want done with no call — the reader may read no exchange, so there was nothing to ask about and nothing was missed", got.State, lane.calls)
	}
	if got.DegradeReason != nil {
		t.Errorf("degrade reason = %q, want none: a read over nothing is not a shortfall", *got.DegradeReason)
	}
	if len(got.Findings) != 0 {
		t.Errorf("findings = %v, want none", kindsOf(got.Findings))
	}
}
