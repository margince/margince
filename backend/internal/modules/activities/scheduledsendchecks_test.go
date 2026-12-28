// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"bytes"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// Sequential: it swaps the process's default logger.
func TestAFailedSendCheckLogsARefusalWithoutItsWords(t *testing.T) {
	var logged bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logged, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })
	id := ids.NewV7()
	for name, tc := range map[string]struct {
		err          error
		holds, hides string
	}{
		"a private file":   {fmt.Errorf("checking: %w", &WithheldAttachmentError{Filename: "salary-letter.pdf"}), "withheld_attachment", "salary-letter"},
		"an empty file":    {&EmptyAttachmentError{Filename: "salary-letter.pdf"}, "empty_attachment", "salary-letter"},
		"a fault":          {errors.New("connection reset"), "connection reset", "salary-letter"},
		"a database fault": {fmt.Errorf("checking: %w", &pgconn.PgError{Code: "23503", Message: "violates foreign key constraint"}), "violates foreign key constraint", "salary-letter"},
	} {
		logged.Reset()
		logUncheckedSend(t.Context(), id, tc.err)
		line := logged.String()
		if !strings.Contains(line, id.String()) || !strings.Contains(line, tc.holds) || strings.Contains(line, tc.hides) {
			t.Errorf("%s logs %q, want the message id and %q without %q", name, line, tc.holds, tc.hides)
		}
	}
}
