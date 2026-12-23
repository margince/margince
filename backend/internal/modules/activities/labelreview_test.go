// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"context"
	"errors"
	"testing"

	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// A caller without the activity grants is refused before any row is read, so
// none of these reaches the database.
func TestLabelReviewRefusesACallerWithoutTheGrants(t *testing.T) {
	t.Parallel()
	human := principal.WithActor(context.Background(), principal.Principal{Type: principal.PrincipalHuman})
	candidate := LabelReviewCandidate{Message: UnlabeledMessage{ID: ids.NewV7()}}
	for name, call := range map[string]func(context.Context) error{
		"read one": func(ctx context.Context) error {
			_, err := LabelReviewTx(ctx, nil, ids.NewV7(), 100)
			return err
		},
		"read a page": func(ctx context.Context) error {
			_, err := LabelReviewPageTx(ctx, nil, ids.Nil, OwedReviewScope{}, 10, 100)
			return err
		},
		"rewrite": func(ctx context.Context) error {
			_, err := ApplyReviewedLabelTx(ctx, nil, candidate, "meeting", "classification_changed", ids.NewV7(), 100)
			return err
		},
	} {
		for who, ctx := range map[string]context.Context{"nobody": context.Background(), "a human": human} {
			if err := call(ctx); err == nil {
				t.Errorf("%s as %s: want a refusal", name, who)
			}
		}
	}
	if _, err := lockLabelForReview(context.Background(), nil, candidate, 100); !errors.Is(err, apperrors.ErrPermissionDenied) {
		t.Fatalf("an anonymous caller must be denied, got %v", err)
	}
}
