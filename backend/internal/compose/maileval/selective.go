// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package maileval

import "maps"

func (e OwnerEvidence) routineReply() bool {
	d := e.Decision
	c := d.Confidence
	reply := Signals{"sent": true, "reply": true, "thread": true}
	return e.Role == "author" && e.Direction == "outbound" && maps.Equal(e.Flags, reply) &&
		d.Work == labelYes && d.Protection == "no" && d.Action == "no" && c != nil && c.Protection >= .9 && c.Action >= .8
}

func (e OwnerEvidence) automatedOrUnknownRole() bool {
	return e.Role == labelUnknown || e.Flags["auto"]
}

// Agreement can support a private candidate even when the owner role is
// unknown. It supplies neither delivery evidence nor permission to assign it.
func (e OwnerEvidence) confirmedCandidate(v OwnerVote, c OwnerCheck) bool {
	if v.Action != labelYes || v.Work != labelYes || !c.Cited || c.Action < .75 {
		return false
	}
	return v.Protection == e.Decision.Protection || e.protection() == labelYes
}

// Matching selections can justify a private suggestion even if the
// original text fails the stricter check for a complete obligation.
func (e checkedMail) samePassage(a, b OwnerCheck) bool {
	return a.End > 0 && a.Start == b.Start && a.End == b.End &&
		(e.Role == "direct" && e.Direction == labelInbound && e.Flags["authenticated"] ||
			e.Role == "author" && e.Direction == "outbound" && e.Flags["sent"])
}

func (e checkedMail) rejectAction(v OwnerVote, shortlist, full OwnerCheck) bool {
	if v.Action == "no" && e.noClause(shortlist, full) {
		return true
	}
	d := e.Decision
	if !e.selective || e.Role != "direct" || e.Direction != labelInbound || e.Flags.has("reply", "forward", "security", "signature") ||
		d.Action != labelYes || d.Confidence == nil || d.Confidence.Action >= .9 || v.Action == labelYes || v.Work != labelYes {
		return false
	}
	// A file can itself be the delivery. A reply can refer to work in an earlier turn.
	if e.Flags["humanFile"] && e.Flags["authenticated"] && shortlist.Absent >= .75 && full.Absent >= .75 {
		return true
	}
	return v.Action == "no" && shortlist.Absent >= 2.0/3 && full.Absent >= .95
}
