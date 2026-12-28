// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package magic

// The watching lane: the sources whose health an administrator must restore.
//
// SOURCE HEALTH ONLY, and the boundary is the whole of the file's scope. A live
// rule whose last firing did nothing is could-not-complete's subject, and
// carrying it here as well would be two answers to one question. This lane
// answers the STANDING CONDITION of a source; could-not-complete answers a
// firing that did not land.

import (
	"context"
	"errors"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	briefapi "github.com/margince/margince/backend/internal/contracts/brief"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

const captureReconnectSentence = "magic.action.capture_reauth_required"

// SourceHealth answers the reader's own capture connections needing a hand.
//
// A seam because capture is a sibling module: compose injects the edge. This
// one carries its own row rather than the module's, as the attention feed's
// identical lane does; the automation seam next door borrows its module's type
// instead, so the package has both spellings and neither is the rule.
type SourceHealth interface {
	CaptureConcerns(ctx context.Context) ([]CaptureConcern, error)
}

// CaptureConcern is one connection's worst standing condition.
type CaptureConcern struct {
	ConnectionID ids.UUID
	Kind         string
	Provider     string
	// AccountLabel is the display-only mailbox address when one was recorded.
	AccountLabel string
	// FailingSince is when the failure streak began, nil for a condition that
	// is a state rather than a streak.
	FailingSince *time.Time
}

// WithSourceHealth binds the watching lane. An option for the reason the
// could-not-complete lane's automation half is one.
func (s *Service) WithSourceHealth(h SourceHealth) *Service {
	s.sources = h
	return s
}

// sourceCaptureHealth names this lane where a refusal is reported, in the
// worklist's own source vocabulary so a client that already draws those names
// needs no second one.
const sourceCaptureHealth = "capture_health"

// watching reads the sources standing in a condition somebody must clear.
//
// A REFUSED read is named to the caller rather than folded into an empty lane:
// "you may not see this" and "every source is healthy" are different answers,
// and conflating them would tell an administrator their capture is fine on the
// day they lost the grant to check.
func (s *Service) watching(
	ctx context.Context, asOf time.Time,
) ([]commonapi.MagicLine, *briefapi.WorklistSourceUnavailable, error) {
	if s.sources == nil {
		return []commonapi.MagicLine{}, nil, nil
	}
	concerns, err := s.sources.CaptureConcerns(ctx)
	if err != nil {
		if errors.Is(err, apperrors.ErrPermissionDenied) {
			return []commonapi.MagicLine{}, &briefapi.WorklistSourceUnavailable{
				Source: sourceCaptureHealth,
				Reason: briefapi.WorklistSourceUnavailableReasonWithheld,
			}, nil
		}
		return nil, nil, err
	}
	lines := make([]commonapi.MagicLine, 0, len(concerns))
	for _, concern := range concerns {
		line, ok := concernLine(concern, asOf)
		if !ok {
			continue
		}
		lines = append(lines, line)
	}
	return lines, nil, nil
}

// watchedCondition is what one standing condition says and what it costs.
type watchedCondition struct {
	// sentence and consequence are i18n keys rather than prose: the product
	// ships three languages, and a sentence composed here reaches a German
	// reader in English.
	sentence    string
	consequence string
}

// watchedConcerns is the closed set of conditions this lane can name, keyed by
// the capture module's own concern vocabulary.
const captureNotCollecting = "magic.consequence.capture_not_collecting"

var watchedConcerns = map[string]watchedCondition{
	"sync_stalled":           {sentence: "magic.action.capture_sync_stalled", consequence: captureNotCollecting},
	"notes_grant_missing":    {sentence: captureReconnectSentence, consequence: captureNotCollecting},
	"notes_account_mismatch": {sentence: captureReconnectSentence, consequence: captureNotCollecting},
	"capture_silent":         {sentence: "magic.action.capture_silent", consequence: "magic.consequence.capture_may_be_incomplete"},
	"reauth_required": {
		sentence:    captureReconnectSentence,
		consequence: captureNotCollecting,
	},
	"connection_error": {
		sentence:    "magic.action.capture_connection_error",
		consequence: captureNotCollecting,
	},
	"sync_failing": {
		sentence:    "magic.action.capture_sync_failing",
		consequence: "magic.consequence.capture_may_be_incomplete",
	},
	"backfill_failed": {
		sentence:    "magic.action.capture_backfill_failed",
		consequence: "magic.consequence.capture_history_incomplete",
	},
}

// concernLine dresses one standing condition, or refuses it.
//
// A kind this build cannot name is DROPPED, as lineOf drops an unknown action:
// a condition with no sentence is not a call to action, and a blank line in a
// lane that only ever asks for a hand would read as one.
func concernLine(c CaptureConcern, asOf time.Time) (commonapi.MagicLine, bool) {
	condition, ok := watchedConcerns[c.Kind]
	if !ok {
		return commonapi.MagicLine{}, false
	}
	values := map[string]string{"provider": c.Provider}
	if c.AccountLabel != "" {
		values["account"] = c.AccountLabel
	}
	// WHEN THE CONDITION BEGAN TRAVELS AS A VALUE, and only where there is one.
	// A parked connection is a state rather than a streak and has no beginning
	// anything here can name; putting the read's instant in its place would date
	// the observation as the outage and tell a reader a three-week-dead mailbox
	// broke just now. The client says "failing since" only when this is set.
	if c.FailingSince != nil {
		values["failing_since"] = c.FailingSince.UTC().Format(time.RFC3339)
	}
	return commonapi.MagicLine{
		Id: openapi_types.UUID(c.ConnectionID),
		// The instant this condition was OBSERVED, uniformly across the lane —
		// the one thing every standing condition has. The contract's occurred_at
		// says so for this lane, because everywhere else on the receipt it means
		// when the thing happened.
		OccurredAt: asOf,
		Lane:       commonapi.MagicLineLaneMagicLaneWatching,
		Summary: commonapi.MagicSentence{
			Key:    condition.sentence,
			Values: &values,
		},
		Entity: &commonapi.MagicEntityRef{
			Type: "capture_connection",
			Id:   openapi_types.UUID(c.ConnectionID),
			// The mailbox as its owner named it. Absent rather than invented
			// when the connection carries none: a seat with one mailbox never
			// labelled it, and "capture_connection" is not a name.
			Label: labelOrNil(c.AccountLabel),
		},
		Consequence: &condition.consequence,
		Actor: commonapi.MagicActor{
			Type: commonapi.MagicActorTypeMagicActorSystem,
			Id:   "system:capture",
		},
		// A condition is not a change, so there is nothing to put back.
		Undo: &commonapi.MagicUndo{Undoable: false, Reason: &nothingToUndo},
	}, true
}

// labelOrNil answers a name only where there is one, which is what the contract
// asks of every entity reference: absent beats a blank a client would draw.
func labelOrNil(label string) *string {
	if label == "" {
		return nil
	}
	return &label
}
