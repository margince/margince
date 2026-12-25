// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package maileval

import (
	"errors"
	"strings"
)

const (
	roleList        = "list"
	meetingNotesCue = "meetingNotes"
)

// Signals holds only cues that were present when the message arrived.
type Signals map[string]bool

func (s Signals) has(keys ...string) bool {
	for _, key := range keys {
		if s[key] {
			return true
		}
	}
	return false
}

func (s Signals) valid(words string) bool {
	if s == nil {
		return false
	}
	vocabulary := " " + words + " "
	for key, on := range s {
		if !on || key == "" || strings.Contains(key, " ") || !strings.Contains(vocabulary, " "+key+" ") {
			return false
		}
	}
	return true
}

// OwnerConfidence is optional for archives that only recorded the winning categories.
type OwnerConfidence struct {
	Work, Protection, Action float64
}

func (c *OwnerConfidence) valid() bool {
	return c == nil || (c.Work > 0 && c.Work <= 1 && c.Protection > 0 && c.Protection <= 1 && c.Action > 0 && c.Action <= 1)
}

// OwnerVote records one response without granting access to the message.
type OwnerVote struct {
	Work, Protection, Action, Topic string
	Confidence                      *OwnerConfidence
	Check                           *OwnerCheck
}

// OwnerEvidence describes one private projection. Context adds document and
// conversation evidence for work and sensitivity, never an assignment.
type OwnerEvidence struct {
	Partial, VerifiedNotice bool
	// MayInclude marks a reader rule that could count this mail as work.
	MayInclude                           bool
	Readable, LocalWork, LocalAssignment bool
	Role, Direction                      string
	Flags                                Signals
	Decision, Strong, Review, Context    *OwnerVote
}

// Ranking has no disclosure decision. A candidate still needs the original
// clause, the actor at delivery and the current state of the work.
type Ranking struct {
	Work, Protection, ActionCandidate string
}

// PreferredWork runs after routing so a preference cannot suppress an action check.
// An exclusion needs the whole mail and no open action. Sensitivity does not
// block it: the result ranks one reader's own mail and grants no access.
func PreferredWork(work, action, preference string, partial bool) string {
	if preference == labelYes {
		return labelYes
	}
	if preference == "no" && action == "no" && !partial {
		return "no"
	}
	return work
}

// RankOwnerMail preserves input order and refuses partial evidence.
func RankOwnerMail(rows []OwnerEvidence) ([]Ranking, error) {
	if len(rows) == 0 {
		return nil, errors.New("provide at least one message")
	}
	out := make([]Ranking, len(rows))
	for i, e := range rows {
		if !e.valid() {
			return nil, errors.New("check mail evidence, access and vote labels")
		}
		out[i] = e.rank()
	}
	return out, nil
}

func (e OwnerEvidence) valid() bool {
	if !e.Flags.valid("bulk calendar signature authenticated document sent thread forward marketing ack security sensitive financial personnel legal reply auto service confidential shareNotice discussion followup directQuestion humanFile privateListReply verifyRequest groupChoice recordedChange operationalRequest confirmTerms accessChange deferredWork meetingNotes") ||
		!valid(e.Direction, labelInbound, labelOutbound, labelUnknown) || !valid(e.Role, labelUnknown, roleDirect, "multiple", roleList, "shared", "delegate", "copy", roleAuthor, "declared") {
		return false
	}
	if !e.Readable && (e.LocalWork || e.LocalAssignment) || e.LocalAssignment && (e.Role != roleDirect || !e.LocalWork) {
		return false
	}
	return e.validVotes()
}

func (e OwnerEvidence) validVotes() bool {
	for stage, v := range []*OwnerVote{e.Decision, e.Strong, e.Review, e.Context} {
		if v == nil {
			continue
		}
		if v.Check != nil || !v.Confidence.valid() || (v.Confidence != nil && stage != 0) {
			return false
		}
		if !e.Readable || !v.validLabels() {
			return false
		}
	}
	return true
}

func (v OwnerVote) validLabels() bool {
	if !valid(v.Topic, "", "business", "schedule", "delivered", "assignment", "legal", "finance", "personnel", "personal", "security", "notification", marketingCue, "cold", "social", "other") {
		return false
	}
	for _, label := range []string{v.Work, v.Protection, v.Action} {
		if !valid(label, labelYes, "no", labelAbstain) {
			return false
		}
	}
	return true
}

func (e OwnerEvidence) rank() Ranking {
	r := Ranking{Work: labelAbstain, Protection: labelAbstain, ActionCandidate: labelAbstain}
	topic := ""
	for _, v := range []*OwnerVote{e.Decision, e.Strong, e.Review} {
		if v == nil {
			continue
		}
		if v.Work != labelAbstain {
			r.Work = v.Work
		}
		if v.Action != labelAbstain {
			r.ActionCandidate = v.Action
		}
		if v.Topic != "" {
			topic = v.Topic
		}
	}
	r.Protection = e.protection()
	if !e.Readable {
		return r
	}
	if e.Flags[meetingNotesCue] {
		// The service wrote the next steps, so they assign nothing to the reader.
		r.ActionCandidate = "no"
		return r
	}
	if e.Flags["calendar"] || e.broadcast() && !e.listCorrespondence() && !e.Flags["privateListReply"] {
		r.Work = "no"
	}
	reviewedChoice := e.Flags["groupChoice"] && e.Role == "multiple" && e.Direction == labelInbound && e.Review != nil && e.Review.Work == labelYes && e.Review.Action == labelYes
	if e.broadcast() || e.Flags["calendar"] || e.indirect() && !reviewedChoice {
		r.ActionCandidate = "no"
	}
	if e.LocalAssignment || r.ActionCandidate == labelAbstain && e.Flags["directQuestion"] && e.canAskDirectly() && r.Work == labelYes {
		r.ActionCandidate = labelYes
	}
	// The cue sent the notice to review, so an undecided review leaves it open.
	if e.Flags.has("recordedChange", "operationalRequest") && e.Review != nil && e.Review.Work == labelAbstain {
		r.Work = labelAbstain
	}
	if r.ActionCandidate == labelYes || e.LocalWork || !e.broadcast() && e.business(topic) {
		r.Work = labelYes
	}
	return r
}

func (e OwnerEvidence) indirect() bool {
	return valid(e.Role, "shared", "multiple", "delegate", "copy")
}

// A list can carry a business reply, but cannot assign work to an individual.
func (e OwnerEvidence) listCorrespondence() bool {
	return e.Role == roleList && e.Direction == labelInbound && e.Flags["authenticated"] &&
		e.Flags.has("document", "reply") && !e.Flags.has("auto", "calendar", "sent", "forward", marketingCue)
}

func (e OwnerEvidence) broadcast() bool { return e.Flags["bulk"] || e.Role == roleList }

// privacyCue reports wording that calls for the privacy question. It protects
// the mail until a model answers, and never outweighs that answer.
func (e OwnerEvidence) privacyCue() bool {
	f := e.Flags
	return e.accessNotice() || f["privateListReply"] || !e.broadcast() && !f[marketingCue] &&
		(f["security"] || f.has("financial", "personnel", "legal", "sensitive") && f.has("reply", "sent"))
}

func (e OwnerEvidence) reportsPrivate(v OwnerVote) bool {
	return v.Protection == labelYes || !e.broadcast() && valid(v.Topic, "personal", "social", "finance", "personnel", "legal", "security")
}

func (e OwnerEvidence) protection() string {
	if e.Flags["confidential"] || e.privacyCue() {
		return labelYes
	}
	result := labelAbstain
	for _, v := range []*OwnerVote{e.Decision, e.Strong, e.Review, e.Context} {
		if v == nil {
			continue
		}
		if e.reportsPrivate(*v) {
			return labelYes
		}
		if v.Protection == "no" {
			result = "no"
		}
	}
	return result
}

func (e OwnerEvidence) business(topic string) bool {
	f := e.Flags
	if !f["calendar"] {
		if f["sent"] && f["thread"] && !f.has("forward", marketingCue, "ack") && !valid(topic, "personal", "cold", marketingCue) {
			return true
		}
	}
	return e.contextualBusiness(topic)
}

func (e OwnerEvidence) contextualBusiness(topic string) bool {
	f := e.Flags
	if v := e.Context; v != nil {
		topic = v.Topic
		participant := valid(e.Role, roleDirect, roleAuthor, "copy", "multiple") || e.Direction == labelOutbound
		// A service announcing a share is different from the delivery of a signed document.
		notice := f["auto"] && f["service"] && !f["signature"]
		document := f["document"] && valid(topic, "legal", "personnel", "finance")
		if participant && v.Work == labelYes && (!notice || document) {
			return true
		}
	}
	return f["reply"] && !f.has("auto", "forward") && valid(topic, "business", "legal", "finance", "personnel", "assignment", "delivered")
}

func (e OwnerEvidence) accessNotice() bool {
	f := e.Flags
	return f["accessChange"] && e.Role == roleDirect && e.Direction == labelInbound && f["auto"] && f["authenticated"] && !e.broadcast() && !f.has("sent", "forward", "calendar", "signature", "discussion")
}
