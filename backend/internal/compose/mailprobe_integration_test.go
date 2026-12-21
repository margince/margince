// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package compose

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/ai"
	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/modules/capture/mailmap"
	"github.com/margince/margince/backend/internal/platform/config"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
	"github.com/margince/margince/backend/internal/shared/ports/decision"
	"github.com/margince/margince/backend/internal/shared/ports/model"
)

// The probe drives synthetic mail through the production owner-mail worker on
// the routing that PROBE_ROUTING names. It records every model call, so the
// clause, the stages reached and the token bill can be scored. The result cache
// is off, so every run reaches the model.

type probeMail struct {
	id, from, to, subject, body, headers string
	ago                                  time.Duration
	refs                                 []string
	cleared, target                      bool
}

type probeCase struct {
	name string
	mail []probeMail
}

type probeCall struct {
	Kind, Site, Served, Text, Err string
	Choices                       map[string]string
	Confidence                    map[string]float64
	State                         json.RawMessage `json:",omitempty"`
	In, Out, Cached               int
}

type probeRecorder struct {
	inner ownerModel
	mu    sync.Mutex
	calls []probeCall
}

func (r *probeRecorder) add(c probeCall) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.calls = append(r.calls, c)
}

func (r *probeRecorder) DecideMail(ctx context.Context, site string, q decision.Request, s *model.Subjects) (decision.Response, error) {
	out, err := r.inner.DecideMail(ctx, site, q, s)
	c := probeCall{Kind: "decide", Site: site, Served: out.ServedModel, In: out.InputTokens, Choices: map[string]string{}, Confidence: map[string]float64{}, State: q.State}
	for k, a := range out.Answers {
		c.Choices[k], c.Confidence[k] = a.Choice, a.Confidence
	}
	if err != nil {
		c.Err = err.Error()
	}
	r.add(c)
	return out, err
}

func (r *probeRecorder) Complete(ctx context.Context, req model.Request) (model.Response, error) {
	out, err := r.inner.Complete(ctx, req)
	c := probeCall{Kind: "review", Served: out.ServedModel, Text: out.Text, In: out.InputTokens, Out: out.OutputTokens, Cached: out.CachedTokens}
	if err != nil {
		c.Err = err.Error()
	}
	r.add(c)
	return out, err
}

func probeSwitches(t *testing.T) *config.Config {
	t.Helper()
	switches := []config.Any{capture.RequireMailRevision, capture.QueueMail, capture.AssessMail, activities.ShowMailAttention, activities.ShowMailSuggestions}
	reg, err := config.NewRegistry(switches)
	if err != nil {
		t.Fatal(err)
	}
	var env []string
	for _, s := range []interface{ Env() string }{capture.RequireMailRevision, capture.QueueMail, capture.AssessMail, activities.ShowMailAttention, activities.ShowMailSuggestions} {
		env = append(env, s.Env()+"=true")
	}
	cfg, err := config.Load(reg, config.Sources{Environ: env})
	if err != nil {
		t.Fatal(err)
	}
	return cfg
}

func probeRaw(m probeMail, at time.Time) []byte {
	var b strings.Builder
	fmt.Fprintf(&b, "Message-ID: <%s@probe.test>\r\nFrom: %s\r\nTo: %s\r\nDate: %s\r\nSubject: %s\r\n", m.id, m.from, m.to, at.Add(-m.ago).Format(time.RFC1123Z), m.subject)
	if len(m.refs) > 0 {
		var refs []string
		for _, r := range m.refs {
			refs = append(refs, "<"+r+"@probe.test>")
		}
		fmt.Fprintf(&b, "In-Reply-To: %s\r\nReferences: %s\r\n", refs[len(refs)-1], strings.Join(refs, " "))
	}
	if m.headers != "" {
		b.WriteString(m.headers)
	} else {
		b.WriteString("Content-Type: text/plain; charset=utf-8\r\n")
	}
	b.WriteString("\r\n" + strings.ReplaceAll(m.body, "\n", "\r\n"))
	return []byte(b.String())
}

func probeDomain(from string) string {
	addr := from[strings.LastIndex(from, "<")+1:]
	return strings.TrimSuffix(addr[strings.Index(addr, "@")+1:], ">")
}

type probeRow struct {
	Probe, Label             string
	Run                      int
	Work, Origin, Reason     string
	Confidence               int
	Requests, Promises, Open int
	Fresh, Due, Waiting      bool
	Audience                 string
	Authored, Quoted, Body   string
	Delivery                 activities.MailDelivery
	Calls                    []probeCall
}

func TestOwnerMailProbe(t *testing.T) {
	path, out := os.Getenv("PROBE_ROUTING"), os.Getenv("PROBE_OUT")
	if path == "" || out == "" {
		t.Skip("set PROBE_ROUTING and PROBE_OUT")
	}
	runs, err := strconv.Atoi(os.Getenv("PROBE_RUNS"))
	if err != nil || runs < 1 {
		runs = 1
	}
	routing, err := RoutingFromDeployConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	paths, err := NewLocalModelPath(routing.WithKeys(config.FromOS), ai.WithoutResultCache())
	if err != nil {
		t.Fatal(err)
	}
	brain, ok := paths.MailAssessment.(ownerModel)
	if !ok {
		t.Fatal("mail lane cannot decide")
	}
	cfg := probeSwitches(t)
	var mu sync.Mutex
	only := os.Getenv("PROBE_CASE")
	for _, pc := range probeCases() {
		if only != "" && !strings.Contains(","+only+",", ","+pc.name+",") {
			continue
		}
		for run := 1; run <= runs; run++ {
			t.Run(fmt.Sprintf("%s/%d", pc.name, run), func(t *testing.T) {
				t.Parallel()
				row := probeOnce(t, cfg, brain, pc)
				row.Probe, row.Run, row.Label = pc.name, run, os.Getenv("PROBE_LABEL")
				line, err := json.Marshal(row)
				if err != nil {
					t.Fatal(err)
				}
				mu.Lock()
				defer mu.Unlock()
				f, err := os.OpenFile(out, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
				if err != nil {
					t.Fatal(err)
				}
				defer func() {
					if err := f.Close(); err != nil {
						t.Error(err)
					}
				}()
				if _, err := f.Write(append(line, '\n')); err != nil {
					t.Fatal(err)
				}
			})
		}
	}
}

func probeOnce(t *testing.T, cfg *config.Config, brain ownerModel, pc probeCase) probeRow {
	t.Helper()
	e, reader, ctx, address, _ := serviceMailbox(t)
	e.GrantRole(t, e.Rep1, "rep")
	at := time.Now().Add(-10 * time.Minute)
	ctx = config.WithBound(ctx, cfg)
	var target ids.UUID
	for _, m := range pc.mail {
		if m.to == "" {
			m.to = address
		}
		raw := probeRaw(m, at)
		msg, err := mailmap.Parse(raw, address)
		if err != nil {
			t.Fatal(err)
		}
		// The connector attests a copy the provider filed in Sent; the reader's own mail is one.
		msg = msg.AttestSentByOwner(strings.Contains(m.from, "<"+address+">"))
		rec := msg.ToRecord("gmail", raw)
		rec.ProviderReceivedAt = at.Add(-m.ago)
		rec.SenderAuthentication = connector.SenderAuthentication{Server: connector.GmailAuthServer, DMARCPassDomain: probeDomain(m.from)}
		ref, err := capture.NewSink(e.DB()).Upsert(ctx, rec)
		if err != nil {
			t.Fatal(err)
		}
		args := pgx.StrictNamedArgs{"id": ref.ID}
		if m.cleared {
			e.WsExec(t, `UPDATE capture_import SET verdict_status='cleared' WHERE activity_id=@id`, args)
		}
		if m.target {
			target = ref.ID
			continue
		}
		e.WsExec(t, `UPDATE capture_import SET mail_due_at=NULL WHERE activity_id=@id`, args)
	}
	e.WsExec(t, `UPDATE capture_import SET mail_due_at=now() WHERE activity_id=@id`, pgx.StrictNamedArgs{"id": target})
	recorder := &probeRecorder{inner: brain}
	work := config.WithBound(e.Admin(), cfg)
	var owner completer
	if capture.ModelAssessmentEnabled(work) {
		owner = recorder
	}
	if err := drainOwnerMail(work, InstallationDB(e.Pool), owner, idleMailPool); err != nil {
		t.Fatal(err)
	}
	snap, err := e.Activities.MailSnapshot(reader, target)
	if err != nil {
		t.Fatal(err)
	}
	d := snap.Decision
	row := probeRow{
		Work: d.Work, Origin: d.Origin, Reason: d.Reason, Confidence: d.Confidence, Fresh: d.Fresh,
		Requests: d.Suggestions.Requests, Promises: d.Suggestions.Promises, Open: d.Suggestions.Unresolved,
		Audience: activityAudience(t, e, target), Authored: snap.Evidence.Authored, Quoted: snap.Evidence.Quoted,
		Delivery: snap.Evidence.Delivery, Calls: recorder.calls,
	}
	if err := database.WithTx(e.Admin(), e.Pool, func(tx pgx.Tx) error {
		return tx.QueryRow(e.Admin(), `SELECT i.mail_due_at IS NOT NULL, coalesce(i.mail_waiting,false), a.body FROM capture_import i JOIN activity a ON a.id=i.activity_id WHERE i.activity_id=$1`, target).Scan(&row.Due, &row.Waiting, &row.Body)
	}); err != nil {
		t.Fatal(err)
	}
	return row
}
