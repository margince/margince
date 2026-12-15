// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package chatedge

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
	"github.com/margince/margince/backend/pkg/extension"
)

func body(b []byte, err error) MediaRef {
	return MediaRef{Ordinal: 1, Name: "a.pdf", Download: func(context.Context, ids.UUID, int64) ([]byte, error) { return b, err }}
}

func TestRejectedCredentialsKeepMediaForRecoveryEvenOnTheLastAttempt(t *testing.T) {
	for _, lastAttempt := range []bool{false, true} {
		var message connector.ChatMessage
		err := attach(context.Background(), ids.NewV7(), []MediaRef{body(nil, connector.ErrAuthRejected)}, lastAttempt, time.UTC, &message)
		if !errors.Is(err, connector.ErrAuthRejected) || len(message.Parts) != 0 || len(message.PartDrops) != 0 {
			t.Fatalf("last attempt %v: error=%v parts=%v drops=%v", lastAttempt, err, message.Parts, message.PartDrops)
		}
	}
}

func TestAttachTurnsDownloadsIntoPartsAndDropsByReason(t *testing.T) {
	pdf := []byte("%PDF-1.4 x")
	refused := errors.New("404")
	kept := &connector.ChatDownloads{AllKept: true}
	lostOne := &connector.ChatDownloads{Failed: 1}
	bounded := &connector.ChatDownloads{}
	cases := []struct {
		name          string
		ref           MediaRef
		last          bool
		wantParts     int
		wantDrop      string
		wantErr       bool
		wantDownloads *connector.ChatDownloads
	}{
		{"a file", body(pdf, nil), false, 1, "", false, kept},
		{"a refusal drops the file", body(nil, Refused(DropRefused, refused)), false, 0, DropRefused, false, lostOne},
		{"too large drops the file, which no download lost", body(nil, Refused(DropTooLarge, refused)), false, 0, DropTooLarge, false, bounded},
		{"an empty download retries the job", body(nil, nil), false, 0, "", true, nil},
		{"an empty download on the last attempt drops the file", body([]byte{}, nil), true, 0, DropUnavailable, false, lostOne},
		{"a passing failure retries the job", body(nil, refused), false, 0, "", true, nil},
		{"a passing failure on the last attempt drops the file", body(nil, refused), true, 0, DropUnavailable, false, lostOne},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var msg connector.ChatMessage
			err := attach(context.Background(), ids.NewV7(), []MediaRef{tc.ref}, tc.last, time.UTC, &msg)
			if (err != nil) != tc.wantErr {
				t.Fatalf("err = %v, want error %v", err, tc.wantErr)
			}
			if len(msg.Parts) != tc.wantParts {
				t.Errorf("%d parts, want %d", len(msg.Parts), tc.wantParts)
			}
			if tc.wantDrop != "" && (len(msg.PartDrops) != 1 || msg.PartDrops[0] != (connector.PartDrop{Reason: tc.wantDrop, Count: 1})) {
				t.Errorf("drops = %+v, want one %s", msg.PartDrops, tc.wantDrop)
			}
			if tc.wantDrop == "" && len(msg.PartDrops) != 0 {
				t.Errorf("drops = %+v, want none", msg.PartDrops)
			}
			if (msg.Downloads == nil) != (tc.wantDownloads == nil) || (msg.Downloads != nil && *msg.Downloads != *tc.wantDownloads) {
				t.Errorf("downloads = %+v, want %+v", msg.Downloads, tc.wantDownloads)
			}
		})
	}
}

func TestAFileServedEmptyIsKeptOnTheAttemptThatGetsItsBytes(t *testing.T) {
	served := [][]byte{nil, []byte("%PDF-1.4 x")}
	ref := MediaRef{Ordinal: 1, Name: "a.pdf", Download: func(context.Context, ids.UUID, int64) ([]byte, error) {
		next := served[0]
		served = served[1:]
		return next, nil
	}}
	var first connector.ChatMessage
	if err := attach(context.Background(), ids.NewV7(), []MediaRef{ref}, false, time.UTC, &first); !errors.Is(err, errEmptyDownload) {
		t.Fatalf("first attempt = %v, want the empty download to retry the job", err)
	}
	var second connector.ChatMessage
	if err := attach(context.Background(), ids.NewV7(), []MediaRef{ref}, false, time.UTC, &second); err != nil {
		t.Fatal(err)
	}
	if len(second.Parts) != 1 || len(second.PartDrops) != 0 || !second.Downloads.AllKept {
		t.Errorf("retry kept %d parts and dropped %+v, want the file kept", len(second.Parts), second.PartDrops)
	}
}

func TestAMessageWithNoFilesReportsNoDownloads(t *testing.T) {
	t.Parallel()
	var msg connector.ChatMessage
	if err := attach(context.Background(), ids.NewV7(), nil, false, time.UTC, &msg); err != nil || msg.Downloads != nil {
		t.Errorf("attach of no files = %v with downloads %+v, want nothing to count", err, msg.Downloads)
	}
}

func TestAttachSniffsTheTypeAndKeepsTheClaimOnlyWhereItDiffers(t *testing.T) {
	ref := body([]byte("%PDF-1.4 x"), nil)
	ref.DeclaredType = "image/png"
	ref.Name = "../../evil.png"
	var msg connector.ChatMessage
	if err := attach(context.Background(), ids.NewV7(), []MediaRef{ref}, false, time.UTC, &msg); err != nil {
		t.Fatal(err)
	}
	got := msg.Parts[0]
	if got.ContentType != "application/pdf" || got.DeclaredType != "image/png" || got.Filename == "../../evil.png" || got.Ordinal != 1 {
		t.Errorf("part = %+v, want a sniffed pdf, the png claim kept, a safe name and ordinal 1", got)
	}
}

func TestAttachKeepsTheFirstFilesAndCountsTheRest(t *testing.T) {
	refs := make([]MediaRef, extension.MaxInboundFiles+3)
	for i := range refs {
		refs[i] = body([]byte("%PDF-1.4 x"), nil)
		refs[i].Ordinal = i + 1
	}
	var msg connector.ChatMessage
	if err := attach(context.Background(), ids.NewV7(), refs, false, time.UTC, &msg); err != nil {
		t.Fatal(err)
	}
	if len(msg.Parts) != extension.MaxInboundFiles || len(msg.PartDrops) != 1 || msg.PartDrops[0] != (connector.PartDrop{Reason: DropTooMany, Count: 3}) {
		t.Errorf("%d parts and drops %+v, want %d parts and 3 counted too many", len(msg.Parts), msg.PartDrops, extension.MaxInboundFiles)
	}
}

func TestADownloadThatStallsPastItsBudgetDropsAndLeavesTimeToFile(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	stall := MediaRef{Ordinal: 1, Download: func(ctx context.Context, _ ids.UUID, _ int64) ([]byte, error) {
		<-ctx.Done()
		return nil, ctx.Err()
	}}
	var msg connector.ChatMessage
	if err := attach(ctx, ids.NewV7(), []MediaRef{stall}, true, time.UTC, &msg); err != nil {
		t.Fatalf("attach on the last attempt: %v, want the file dropped", err)
	}
	if ctx.Err() != nil {
		t.Error("the downloads used the whole job deadline, so nothing is left to file with")
	}
	if len(msg.PartDrops) != 1 || msg.PartDrops[0].Reason != DropUnavailable {
		t.Errorf("drops = %+v, want one %s", msg.PartDrops, DropUnavailable)
	}
}

func TestAChatFilenameCannotNameAPathOrCarryControlCharacters(t *testing.T) {
	for _, name := range []string{"../../etc/passwd", "a\x00b\x1b[31m.pdf", "x\u202egpj.exe", strings.Repeat("n", 400) + ".pdf", "..", "dir\\evil.pdf"} {
		ref := body([]byte("%PDF-1.4 x"), nil)
		ref.Name = name
		var msg connector.ChatMessage
		if err := attach(context.Background(), ids.NewV7(), []MediaRef{ref}, false, time.UTC, &msg); err != nil {
			t.Fatal(err)
		}
		got := msg.Parts[0].Filename
		if got == "" || len(got) > 255 || strings.ContainsAny(got, "/\\\x00\x1b\u202e") || strings.Trim(got, ".") == "" {
			t.Errorf("name %q became %q, want a plain file name", name, got)
		}
	}
}
