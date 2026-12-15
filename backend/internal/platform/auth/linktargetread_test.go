// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package auth_test

import (
	"context"
	"errors"
	"testing"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// activityLogger may log activities and signals but not read contacts.
func activityLogger() context.Context {
	return principal.WithActor(context.Background(), principal.Principal{
		Type: principal.PrincipalHuman,
		Permissions: principal.Permissions{
			Objects: map[string]principal.ObjectGrant{
				"activity": {Create: true, Read: true},
				"signal":   {Create: true, Read: true, Update: true},
			},
		},
	})
}

// The refusal comes before the row lookup, where a live row and no row answer
// apart. The nil transaction would panic if the probe reached the database.
func TestALinkToATypeTheCallerCannotReadAnswersAsAMissingRow(t *testing.T) {
	t.Parallel()
	for _, table := range []string{"contact", "company", "deal", "lead", "project"} {
		err := auth.EnsureLinkTarget(activityLogger(), nil, table, ids.NewV7())
		if !errors.Is(err, apperrors.ErrNotFound) || errors.Is(err, apperrors.ErrPermissionDenied) {
			t.Errorf("a link to a %s without %s read → %v, want the not-found a missing row gets", table, table, err)
		}
	}
}

func TestABodyReferenceToATypeTheCallerCannotReadNamesTheField(t *testing.T) {
	t.Parallel()
	err := auth.EnsureReferenceTarget(activityLogger(), nil, "evidence", "contact", ids.NewV7())
	var missing *auth.ReferenceNotFoundError
	if !errors.As(err, &missing) || missing.Field != "evidence" {
		t.Fatalf("a body reference to an unreadable contact → %v, want reference_not_found on evidence", err)
	}
}
