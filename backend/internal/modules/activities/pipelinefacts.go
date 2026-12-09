// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

// What the pipeline trace needs to know about one activity, answered HERE
// rather than by the reader.
//
// The trace explains why a stage did or did not run. For the attention
// classifier that answer is a predicate this module owns, and a reader that
// re-spelled it would be a second copy: correct on the day it was written and
// silently wrong the first time the backlog's WHERE clause moved. That is the
// exact defect class the trace exists to expose, so reproducing it inside the
// trace would be the worst possible bug.
//
// ClassifyBacklogPredicate is therefore ONE string, used verbatim by the backlog
// query and by the single-row question below. They cannot disagree, because
// there is nothing to disagree with. It is built by a function only because one
// arm compares against the classify prompt's digest, which each caller binds as
// its own placeholder.

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/pipelinetrace"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// ClassifyBacklogPredicate is what makes an activity eligible for the batched
// attention-label pass (ADR-0063, §2.8).
//
// The unqualified `activity` references are deliberate: both callers query the
// table under its own name, so the fragment drops in verbatim. Aliasing it in
// one caller would silently break the correlated subquery.
//
// Mail from a sender whose disposition is still open is excluded (ADR-0072 §5):
// labelling routes attention, and a message from someone the workspace has not
// yet decided is a counterparty at all should not compete for it — least of all
// when the pending question may resolve to `noise` and hide it.
//
// rulesetParam is the placeholder the caller bound the classify prompt's digest
// to: a decline stands only against the prompt that was declined.
func ClassifyBacklogPredicate(rulesetParam string) string {
	return `capture_label IS NULL
	  AND captured_by LIKE 'connector:%' AND kind IN (` + classifiedKindsSQL() + `)
	  AND archived_at IS NULL
	  -- A limited message is not labelled. The label is derived from the
	  -- message's subject and body and shown on a worklist the message's own
	  -- audience does not bound, so labelling one is that message's content on
	  -- the screen of a colleague excluded from it. audiencerescope clears the
	  -- label of a row that narrows after it was labelled.
	  AND ` + auth.WorkspaceAudienceSQL("activity") + `
	  -- A row under a statutory hold is out of reach of every ordinary read
	  -- path (A165/ADR-0114 §2), and the label pass is a model call over its
	  -- text — precisely the further processing the hold bars.
	  AND restricted_at IS NULL
	  -- Nor is mail on which a contact restricted under GDPR Art. 18 writes or
	  -- reads: it rejoins the backlog once the restriction is lifted.
	  AND NOT ` + auth.ActivityRestrictedSQL("activity.id") + `
	  -- Every rung declined to label it under THIS prompt
	  -- (MarkCaptureLabelDeclined): asking again would be refused again, and
	  -- paid for on every tick. A decline under an older prompt is re-offered.
	  AND ` + captureLabelDecline.offeredSQL("", rulesetParam) + `
	  -- Its last labelling call failed, and it waits out the backoff
	  -- (DelayCaptureLabel) so it does not head the backlog on every tick.
	  AND ` + captureLabelDueSQL + `
	  AND NOT EXISTS (
	    SELECT 1 FROM capture_pending_counterparty p
	     WHERE p.email = activity.counterparty_email
	       AND p.status IN ('pending', 'unsure'))`
}

// PipelineFacts is one activity's contribution to its own pipeline ladder.
//
// It is a bundle rather than four reads because the ladder needs all of it at
// once and every field comes off the same row — four round trips to assemble one
// drawer would be four times the cost for no separation anybody benefits from.
type PipelineFacts struct {
	// HasContactLink answers the contact-creation rung. The link is the durable
	// signal: it is also how the link_reconcile sweep finds its work, so a
	// link-less connector activity is precisely what "not linked yet" means.
	HasContactLink bool

	// Kind is the activity kind. The material-events rung reads it, because
	// that pass reads mail only while the attention pass also reads chat.
	Kind string

	// CaptureLabel is the attention label, empty when unlabelled.
	CaptureLabel string

	// ClassifyEligible is the shared predicate's own answer for this row.
	ClassifyEligible bool

	// ClassifyReason names why it is ineligible, and is empty when it is
	// eligible or already labelled. One reason per exclusion: "does not read
	// this transport" about an archived email would be a wrong why.
	ClassifyReason pipelinetrace.Reason

	// ThreadKey is the conversation this message belongs to, empty when it has
	// none. It is the material-events rung's subject: that stage reads a THREAD,
	// so a transport that carries no thread key has no unit of work for it and
	// the rung says so rather than reporting a state it does not have.
	ThreadKey string
}

// ReadPipelineFacts answers the derived rungs for one activity.
//
// It takes BOTH gates readActivity takes — the object grant and the row scope —
// rather than trusting the caller to have taken them. Anything that returns a
// record is a read, and this returns facts ABOUT a message: whether a contact
// was made from it, what the classifier concluded. The object grant alone would
// answer for an activity the caller's row scope excludes.
//
// The compose assembler gates first as well, and that is still not sufficient:
// a guard the caller supplies is a guard the next caller can forget, and this
// read is reachable from two doors.
//
// classifyRuleset is the digest of the classify prompt that ships, the one the
// backlog is read under, so "the models declined it" is answered for the prompt
// that would be asked next rather than for one retired since.
func (s *Store) ReadPipelineFacts(ctx context.Context, id ids.UUID, classifyRuleset string) (PipelineFacts, error) {
	if err := auth.Require(ctx, "activity", principal.ActionRead); err != nil {
		return PipelineFacts{}, err
	}
	if classifyRuleset == "" {
		return PipelineFacts{}, fmt.Errorf("activities: reading pipeline facts: %w", errRulesetUnnamed)
	}
	var out PipelineFacts
	err := s.db.Tx(ctx, func(tx pgx.Tx) error {
		if err := auth.EnsureActivityContentVisible(ctx, tx, id); err != nil {
			return err
		}
		var label, threadKey *string
		var kind, capturedBy string
		var archived, audienceLimited, declined, delayed, senderUndecided, eligible bool
		row := tx.QueryRow(ctx, `
			SELECT
			  EXISTS (SELECT 1 FROM activity_link l
			           WHERE l.activity_id = activity.id AND l.contact_id IS NOT NULL),
			  capture_label,
			  thread_key,
			  kind,
			  captured_by,
			  archived_at IS NOT NULL,
			  `+"NOT ("+auth.WorkspaceAudienceSQL("activity")+")"+`,
			  NOT `+captureLabelDecline.offeredSQL("", "$3")+`,
			  NOT `+captureLabelDueSQL+`,
			  EXISTS (SELECT 1 FROM capture_pending_counterparty p
			           WHERE p.email = activity.counterparty_email
			             AND p.status = ANY($2)),
			  (`+ClassifyBacklogPredicate("$3")+`)
			FROM activity
			WHERE id = $1`, id, pipelinetrace.OpenDispositionStatuses(), classifyRuleset)
		if err := row.Scan(&out.HasContactLink, &label, &threadKey, &kind, &capturedBy,
			&archived, &audienceLimited, &declined, &delayed, &senderUndecided, &eligible); err != nil {
			return err
		}
		if label != nil {
			out.CaptureLabel = *label
		}
		if threadKey != nil {
			out.ThreadKey = *threadKey
		}
		out.Kind = kind
		out.ClassifyEligible = eligible
		out.ClassifyReason = classifyReason(classifySubject{
			label: out.CaptureLabel, kind: kind, capturedBy: capturedBy,
			archived: archived, audienceLimited: audienceLimited,
			declined: declined, delayed: delayed, senderUndecided: senderUndecided,
		})
		return nil
	})
	if err != nil {
		return PipelineFacts{}, fmt.Errorf("activities: reading pipeline facts: %w", err)
	}
	return out, nil
}

// classifiedKinds are the activity kinds the attention classifier reads: mail
// and connector-captured chat. The backlog predicate and the exclusion rule
// both read this one list; idx_activity_unlabeled is built over the same kinds.
var classifiedKinds = []string{kindEmail, KindMessage}

// kindEmail is the mail kind, spelled once for this package.
const kindEmail = "email"

// classifiedKindsSQL renders classifiedKinds as the SQL list the predicate
// tests. Each member is a compile-time literal.
func classifiedKindsSQL() string {
	quoted := make([]string, len(classifiedKinds))
	for i, kind := range classifiedKinds {
		quoted[i] = "'" + kind + "'"
	}
	return strings.Join(quoted, ", ")
}

// classifySubject is the row as the exclusion rules see it. A struct rather than
// five parameters because two of them are booleans, and a call site reading
// `classifyReason(label, kind, by, true, false)` cannot be checked by eye.
type classifySubject struct {
	label           string
	kind            string
	capturedBy      string
	archived        bool
	audienceLimited bool
	declined        bool
	delayed         bool
	senderUndecided bool
}

// classifyReason names the FIRST exclusion that applies, in the order the
// predicate itself tests them, so the reason a member reads is the one the
// backlog query actually acted on rather than whichever happened to be checked
// last.
//
// A labelled row is not excluded at all — it already ran — so it reports no
// reason and the rung reads as done.
func classifyReason(in classifySubject) pipelinetrace.Reason {
	switch {
	case in.label != "":
		return ""
	case !isConnectorCaptured(in.capturedBy):
		return pipelinetrace.ReasonNotConnectorCaptured
	case !slices.Contains(classifiedKinds, in.kind):
		return pipelinetrace.ReasonTransportNotRead
	case in.archived:
		return pipelinetrace.ReasonArchived
	case in.audienceLimited:
		return pipelinetrace.ReasonAudienceLimited
	case in.declined:
		return pipelinetrace.ReasonModelsDeclined
	case in.delayed:
		return pipelinetrace.ReasonLabelCallFailed
	case in.senderUndecided:
		return pipelinetrace.ReasonSenderUndecided
	default:
		// Eligible and unlabelled: the batch has simply not reached it.
		return pipelinetrace.ReasonAwaitingBatch
	}
}

// isConnectorCaptured mirrors the predicate's `LIKE 'connector:%'` exactly.
//
// HasPrefix rather than a length test: `%` matches the empty string, so a bare
// "connector:" is eligible to the backlog. A stricter check here would call
// that row "not captured by a connector" while the classifier queued it — the
// reader and the rule disagreeing about one row, which is the one thing this
// pairing exists to prevent.
func isConnectorCaptured(capturedBy string) bool {
	return strings.HasPrefix(capturedBy, "connector:")
}
