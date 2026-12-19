// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package maileval

// Confidence concerns the individual answers. It cannot establish readership,
// an assignment or permission to disclose a message.
func (e OwnerEvidence) resolveFirst(first Ranking) (Ranking, bool) {
	d, f := e.Decision, e.Flags
	c := d.Confidence
	if c == nil || e.LocalAssignment || e.broadcast() || f["calendar"] || first.Protection == labelAbstain {
		return first, false
	}
	if d.Action != "no" {
		if e.weakUnaddressedRequest() {
			vote := *d
			vote.Action = "no"
			e.Decision = &vote
			return e.rank(), true
		}
		return first, false
	}
	if e.protectedBusiness(first) && (d.Work != "no" || c.Work < .8) {
		first.Work = labelYes
		return first, true
	}
	if e.confidentSkip(first) {
		return first, true
	}
	return e.serviceNotice(first)
}

// A weak request guess cannot overrule strong non-work evidence for
// an unaddressed message. Keep direct requests and replies for review.
func (e OwnerEvidence) weakUnaddressedRequest() bool {
	d, f := e.Decision, e.Flags
	c := d.Confidence
	return d.Action == labelYes && d.Work == "no" && c.Work >= .8 && c.Action < .7 &&
		e.Direction == labelInbound && e.Role == labelUnknown && f["authenticated"] &&
		!e.LocalWork && !f.has("sent", "thread", "reply", "signature", "service")
}

func (e OwnerEvidence) confidentSkip(first Ranking) bool {
	d, f := e.Decision, e.Flags
	c := d.Confidence
	return first.Work == "no" && d.Work == "no" && d.Protection == "no" && f["authenticated"] &&
		!f.has("sent", "signature", "document") && c.Protection >= .9 && c.Action >= .8 &&
		(c.Work >= .9 || e.Role == labelUnknown && c.Work >= .7)
}

func (e OwnerEvidence) serviceNotice(first Ranking) (Ranking, bool) {
	d, f := e.Decision, e.Flags
	c := d.Confidence
	if e.Role == roleDirect && d.Work == labelYes && f["auto"] && f["service"] && f["authenticated"] &&
		!e.LocalWork && !f.has("signature", "document") {
		switch {
		case f["discussion"] && !f["shareNotice"] && c.Work >= .7:
			return first, true
		case f["shareNotice"] && !f["discussion"] && c.Action >= .9 && c.Work < .7:
			first.Work = "no"
			return first, true
		}
	}
	return first, false
}

func (e OwnerEvidence) protectedBusiness(first Ranking) bool {
	if first.Protection != labelYes || e.Flags[marketingCue] {
		return false
	}
	f := e.Flags
	if e.Role == roleDirect && f["signature"] && f["personnel"] {
		return true
	}
	return f["document"] && f["authenticated"] && f.has("financial", "legal", "personnel") &&
		f.has("service", "reply")
}
