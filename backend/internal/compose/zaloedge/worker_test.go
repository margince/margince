// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build !integration

package zaloedge

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/compose/chatedge"
	"github.com/margince/margince/backend/internal/modules/capture/zalo"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func TestAFileOnAnUnlistedHostIsDroppedAndItsHostLogged(t *testing.T) {
	var logged bytes.Buffer
	d := decoder{client: zalo.NewClient(nil, "", ""), log: slog.New(slog.NewTextHandler(&logged, nil))}
	payload := []byte(`{"app_id":"1","event_name":"user_send_file","timestamp":"1764070002000","sender":{"id":"5550001"},"recipient":{"id":"9990001"},` +
		`"message":{"msg_id":"m1","attachments":[{"type":"file","payload":{"url":"https://files.example.test/a.pdf?sig=secret","name":"a.pdf"}}]}}`)
	decoded, err := d.decode(payload)
	if err != nil || len(decoded.Media) != 1 {
		t.Fatalf("decode: %v, %d files; want one file", err, len(decoded.Media))
	}
	_, err = decoded.Media[0].Download(context.Background(), ids.NewV7(), 1024)
	var refusal *chatedge.Refusal
	if !errors.As(err, &refusal) || refusal.Reason != chatedge.DropRefused {
		t.Fatalf("got %v, want a %s refusal", err, chatedge.DropRefused)
	}
	if line := logged.String(); !strings.Contains(line, "files.example.test") || strings.Contains(line, "sig=") {
		t.Errorf("log %q must name the refused host and leave out the signed link", line)
	}
}
