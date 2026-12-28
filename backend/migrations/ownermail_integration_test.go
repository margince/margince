// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package migrations_test

import (
	"slices"
	"testing"
)

func TestOwnerMailRollsBackAndReinstalls(t *testing.T) {
	t.Parallel()
	ownerDSN, _ := dsns(t)
	conn := connect(t, ownerDSN)
	headSchema(t, conn)
	files := []string{"core/1797696583_mail_review_budget", "core/1797697226_original_mail_context", "core/1797697227_deferred_mail_original", "core/1797698837_mail_review_digest_bound", "core/1797710006_member_sender_strength_dates", "core/1797772580_mail_queue_lifecycle"}
	for _, name := range slices.Backward(files) {
		applyMigrationFile(t, conn, name+".down.sql")
	}
	for _, name := range files {
		applyMigrationFile(t, conn, name+".up.sql")
	}
	var valid bool
	if err := conn.QueryRow(t.Context(), `SELECT EXISTS (SELECT FROM pg_trigger WHERE tgrelid='activity'::regclass AND tgname='verify_original_mail_context')
 AND EXISTS (SELECT FROM pg_trigger WHERE tgrelid='activity'::regclass AND tgname='reschedule_pending_mail')
 AND EXISTS (SELECT FROM pg_attribute WHERE attrelid='capture_import'::regclass AND attname='mail_review_digest' AND NOT attisdropped)`).Scan(&valid); err != nil || !valid {
		t.Fatalf("restored mail schema %v, err %v", valid, err)
	}
}
