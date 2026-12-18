// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"strings"
	"time"
)

// MailAct is a claim about one clause. Separate clauses may leave different work open.
type MailAct struct {
	Kind, Actor, Target, Clause, Condition, State string
}

// MailFollowup withdraws only the matching clause at or before the review cutoff.
type MailFollowup struct {
	At                    time.Time
	Digest, Clause, State string
}

// MailWorkWindow separates the original evidence from subsequent fulfillment.
type MailWorkWindow struct {
	AsOf                         time.Time
	Digest                       string
	OwnerVisible, LifecycleKnown bool
	Admission                    CommitmentAdmissionEvidence
	Later                        []MailFollowup
}

// MailSuggestions counts proposals without exposing their text to other readers.
type MailSuggestions struct {
	Requests, Promises, Unresolved, Withdrawn, Duplicates int
}

// CurrentMailSuggestions only reports evidence for review. The commitment writer owns tasks.
func CurrentMailSuggestions(e MailEvidence, proposals []MailAct, w MailWorkWindow) MailSuggestions {
	var result MailSuggestions
	if !w.canReview(e) {
		result.Unresolved = len(proposals)
		return result
	}
	seen := make(map[string]bool)
	for _, p := range proposals {
		if p.State == "delivered" || p.State == "completed" || p.Target == "third_party" || p.Kind == "offer" {
			continue
		}
		if !p.supportedBy(e) {
			result.Unresolved++
			continue
		}
		if seen[p.Clause] {
			result.Duplicates++
			continue
		}
		seen[p.Clause] = true
		switch w.remaining(p, e.At) {
		case "withdrawn":
			result.Withdrawn++
		case mailUnknown:
			result.Unresolved++
		default:
			if p.Kind == mailRequest {
				result.Requests++
			} else {
				result.Promises++
			}
		}
	}
	return result
}

func (p MailAct) supportedBy(e MailEvidence) bool {
	if p.Condition != "unconditional" || p.State != mailOpen || strings.TrimSpace(p.Clause) == "" ||
		!strings.Contains(e.Authored, p.Clause) || e.Role.Since.IsZero() || e.Role.Since.After(e.At) {
		return false
	}
	switch p.Kind {
	case mailRequest:
		return e.Role.Role == "direct" && p.Actor == mailCounterparty && p.Target == mailOwner
	case "promise":
		return e.Role.Role == "author" && p.Actor == mailOwner && p.Target == mailCounterparty
	}
	return false
}

func (w MailWorkWindow) remaining(p MailAct, at time.Time) string {
	for _, f := range w.Later {
		if f.Digest != w.Digest || f.At.After(w.AsOf) || !f.At.After(at) || (f.Clause != "" && f.Clause != p.Clause) {
			continue
		}
		switch f.State {
		case "fulfilled", "dismissed", "settled", "reassigned", "edited", "completed":
			return "withdrawn"
		default:
			return mailUnknown
		}
	}
	return mailOpen
}

func (w MailWorkWindow) canReview(e MailEvidence) bool {
	return w.OwnerVisible && w.LifecycleKnown && e.Digest != "" && e.Digest == w.Digest &&
		w.Admission.OccurredAt.Equal(e.At) && w.Admission.ContextAssessed && AdmitAutomaticCommitment(w.Admission, w.AsOf, time.UTC, nil) == CommitmentCurrent &&
		e.BodyState == mailComplete && !e.Forwarded && e.Origin == OriginHuman
}
