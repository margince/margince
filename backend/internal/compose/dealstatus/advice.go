// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package dealstatus

// The identity of the advice a Home deal row gives. Two readers of it ask
// different questions. The "Not right" mark asks whether the advice is the same
// recommendation, however the clock has moved. The morning email asks whether
// the reader would read the same line. Both use the parts below, so a change
// that matters to one cannot be missed by the other.

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"slices"
	"strings"
	"time"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/owedwork"
)

// Readiness is one piece of buyer-readiness evidence a standing rests on.
type Readiness struct {
	ActivityID ids.UUID
	Kind       string
}

// Evidence is what a standing rests on beyond the row. It holds the activity
// the standing cites, which a row names only for a reader who may open it.
// It also holds the readiness pieces.
type Evidence struct {
	SourceID  ids.UUID
	Readiness []Readiness
}

// ReadinessOf lists the evidence a stored standing rests on.
func (r StoredRead) ReadinessOf() []Readiness {
	out := make([]Readiness, 0, len(r.Readiness))
	for _, piece := range r.Readiness {
		out = append(out, Readiness{ActivityID: piece.ActivityID, Kind: piece.Kind})
	}
	return out
}

// GivesAdvice says a state names something to do, which a reader may call not
// right. A waiting or scheduled deal names nothing.
func GivesAdvice(state crmcontracts.HomeDealRowState) bool {
	switch state {
	case crmcontracts.HomeDealRowStateActNow, crmcontracts.HomeDealRowStateSuggested, crmcontracts.HomeDealRowStateReview:
		return true
	}
	return false
}

// markSource is the mark kind for where the standing came from.
const markSource = "source"

// AdviceID names the recommendation a row gives. It covers the state and the
// activity the standing cites, whoever may open it. It covers the kind of
// action and the task it rests on, and whose turn the due time is. It covers
// each piece of readiness evidence with its kind. It leaves out every time that
// moves on its own, so a recompute on the same evidence keeps the name. Any
// other change gives a new one.
func AdviceID(row crmcontracts.HomeDealRow, ev Evidence) string {
	marks := []owedwork.Mark{
		{Kind: "state", ID: string(row.State)},
		{Kind: markSource, ID: string(row.Source.Kind)},
	}
	if ev.SourceID != (ids.UUID{}) {
		marks = append(marks, owedwork.Mark{Kind: "source_ref", ID: ev.SourceID.String()})
	}
	if row.Action != nil {
		marks = append(marks, owedwork.Mark{Kind: "action", ID: string(row.Action.Kind)})
		if row.Action.TaskId != nil {
			marks = append(marks, owedwork.Mark{Kind: "task", ID: row.Action.TaskId.String()})
		}
	}
	if row.Due != nil {
		marks = append(marks, owedwork.Mark{Kind: "due_owner", ID: string(row.Due.Owner)})
	}
	pieces := make([]string, 0, len(ev.Readiness))
	for _, piece := range ev.Readiness {
		pieces = append(pieces, piece.Kind+":"+piece.ActivityID.String())
	}
	slices.Sort(pieces)
	for _, piece := range pieces {
		marks = append(marks, owedwork.Mark{Kind: "readiness", ID: piece})
	}
	return owedwork.Fingerprint(marks)
}

// AdviceDecision names the decision a line carries: the recommendation plus
// the words and times the reader reads. The sentence changes with the clock, so
// a deal whose day came round is a new decision.
func AdviceDecision(row crmcontracts.HomeDealRow) string {
	id := ""
	if row.RecommendationId != nil {
		id = *row.RecommendationId
	} else {
		id = AdviceID(row, Evidence{})
	}
	parts := []string{id, row.Sentence.Text}
	if row.Source.At != nil {
		parts = append(parts, row.Source.At.UTC().Format(time.RFC3339Nano))
	}
	if row.Due != nil {
		parts = append(parts, row.Due.At.UTC().Format(time.RFC3339Nano), fmt.Sprint(row.Due.HasTime))
	}
	sum := sha256.Sum256([]byte(strings.Join(parts, "\x1f")))
	return hex.EncodeToString(sum[:8])
}
