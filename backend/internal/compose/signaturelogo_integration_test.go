// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package compose

import (
	"context"
	"log/slog"
	"testing"

	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/platform/blobstore"
	"github.com/margince/margince/backend/internal/platform/config"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/platform/testdb"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

func pngOfSize(n int) []byte {
	body := make([]byte, n)
	copy(body, "\x89PNG\r\n\x1a\n")
	return body
}

func withoutRevisionChecks(t *testing.T) context.Context {
	t.Helper()
	reg, err := config.NewRegistry([]config.Any{capture.RequireMailRevision})
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load(reg, config.Sources{Environ: []string{capture.RequireMailRevision.Env() + "=false"}})
	if err != nil {
		t.Fatal(err)
	}
	return config.WithBound(t.Context(), cfg)
}

type threadFile struct {
	name, mime string
	body       []byte
}

var mailLogo = threadFile{"logo.png", "image/png", pngOfSize(10 << 10)}

func seedThreadWithFiles(
	t *testing.T, e *integration.Env, blob blobstore.Store, key string, files ...threadFile,
) (mail, question ids.UUID) {
	t.Helper()
	mail = seedHeldThreadMail(t, e, key, "client@example.test", "Review")
	for _, f := range files {
		e.CaptureMailFile(t, blob, mail, f.name, f.mime, f.body)
	}
	return mail, seedThreadQuestion(t, e, key, mail)
}

func TestASignatureLogoDoesNotHoldAnOrdinaryThread(t *testing.T) {
	t.Parallel()
	atCeiling := threadFile{"photo.png", "image/png", pngOfSize(storekit.InlineMailImageCeiling)}
	private := threadFile{"invoice-0001.png", "image/png", pngOfSize(900)}
	unreadable := threadFile{"offer.pdf", "application/pdf", []byte("%PDF-1.4 broken")}
	second := threadFile{"mark.png", "image/png", pngOfSize(700)}
	third := threadFile{"badge.gif", "image/gif", []byte("GIF89a")}
	for _, c := range []struct {
		name   string
		files  []threadFile
		status string
	}{
		{"logo", []threadFile{mailLogo}, capture.VerdictCleared},
		{"several logos and a readable file", []threadFile{mailLogo, second, third, {"plan.csv", "text/plain", []byte("Plan,March\n")}}, capture.VerdictCleared},
		{"image at the ceiling", []threadFile{mailLogo, atCeiling}, capture.VerdictUnsure},
		{"image named as private", []threadFile{mailLogo, private}, capture.VerdictHeld},
		{"unreadable PDF", []threadFile{mailLogo, unreadable}, capture.VerdictUnsure},
	} {
		for mode, ctx := range map[string]context.Context{"revision checks": revisionContext(t), "no revision checks": withoutRevisionChecks(t)} {
			t.Run(c.name+", "+mode, func(t *testing.T) {
				e := integration.Setup(t)
				blob := blobstore.NewMemory()
				mail, question := seedThreadWithFiles(t, e, blob, "logo", c.files...)
				engine := NewConfidentialityVerdictEngine(e.Pool, &alwaysOrdinaryBrain{}, slog.Default()).WithObjectStore(blob)
				if err := engine.RunWorkspace(ctx, 1); err != nil {
					t.Fatal(err)
				}
				if got := threadStatus(t, e, question); got != c.status {
					t.Fatalf("status = %q, want %q", got, c.status)
				}
				if open := activityAudience(t, e, mail) == "workspace"; open != (c.status == capture.VerdictCleared) {
					t.Fatalf("workspace visibility = %v", open)
				}
			})
		}
	}
}

func TestASensitiveThreadStaysHeldWithASignatureLogo(t *testing.T) {
	t.Parallel()
	for _, kind := range confidentialityKindNames() {
		if kind == confidentialityOrdinary {
			continue
		}
		t.Run(kind, func(t *testing.T) {
			e := integration.Setup(t)
			blob := blobstore.NewMemory()
			mail, question := seedThreadWithFiles(t, e, blob, "sensitive", mailLogo)
			brain := &scriptedConfidentialityBrain{ownerDSN: testdb.For(t).OwnerDSN, kind: kind, confidence: .99, id: question}
			engine := NewConfidentialityVerdictEngine(e.Pool, brain, slog.Default()).WithObjectStore(blob)
			if err := engine.RunWorkspace(revisionContext(t), 1); err != nil {
				t.Fatal(err)
			}
			if got := threadStatus(t, e, question); got != capture.VerdictHeld {
				t.Fatalf("status = %q, want held", got)
			}
			if got := activityAudience(t, e, mail); got != "participants" {
				t.Fatalf("audience = %q, want participants", got)
			}
		})
	}
}

func TestAReplyWithALogoKeepsTheThreadOpen(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	blob := blobstore.NewMemory()
	mail, question := seedThreadWithFiles(t, e, blob, "reply", mailLogo)
	engine := NewConfidentialityVerdictEngine(e.Pool, &alwaysOrdinaryBrain{}, slog.Default()).WithObjectStore(blob)
	ctx := withoutRevisionChecks(t)
	if err := engine.RunWorkspace(ctx, 1); err != nil {
		t.Fatal(err)
	}

	sink := capture.NewSink(InstallationDB(e.Pool)).WithFileKeeper(fileKeeper(InstallationDB(e.Pool), blob))
	reply := mailRecord("reply-with-logo")
	reply.ThreadKey = "reply"
	reply.Counterparty.Email, reply.Counterparty.Domain = "client@example.test", "example.test"
	reply = withFiles(reply, connector.Part{
		Ordinal: 1, Filename: mailLogo.name, ContentType: mailLogo.mime, Body: mailLogo.body,
	})
	ref, err := sink.Upsert(asConnectorFor(principal.WithCorrelationID(ctx, ids.NewV7()), "connector:imap", e.Rep1), reply)
	if err != nil {
		t.Fatal(err)
	}
	if got := threadStatus(t, e, question); got != capture.VerdictCleared {
		t.Fatalf("status after the reply = %q, want cleared", got)
	}
	for _, id := range []ids.UUID{mail, ref.ID} {
		if got := activityAudience(t, e, id); got != "workspace" {
			t.Errorf("audience = %q, want workspace", got)
		}
	}
}
