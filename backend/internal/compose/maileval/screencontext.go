// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package maileval

import "slices"

func (e ScreenEvidence) needsActor(r Screen) bool {
	f, c, t := e.Features, e.Language, e.Tags
	potential := f.has("question", "commit", "ask") || c.has("decision", "promise") || e.ActionVote == "yes" || e.Review == "WA"
	if !r.Action || e.WorkVote == "" || f.has("wrapper", "cal") || !potential {
		return false
	}
	if f["in"] {
		return f["cc"] || t["delivered"] && t["promise"] && !t["request"]
	}
	// A question to someone else does not release the author from a parallel promise.
	if t["question"] && (t["promise"] || c["future"] && (e.Hints["later"] || e.Style["commitment"])) {
		return false
	}
	return e.ActionVote == "no" || t["delivered"] && !t.has("promise", "offer")
}

func (e ScreenEvidence) attribute(r Screen) Screen {
	f, t := e.Features, e.Tags
	if e.Actor != "" {
		switch e.Actor {
		case "other_actor":
			r.Action = !f["in"] && e.ActionVote != "no"
		case "no_task", "courtesy":
			if !f["in"] && t["delivered"] && !t.has("promise", "offer") {
				r.Action = false
			}
		}
	}
	if f["reply"] && f["ack"] && f["s_personal"] && e.WorkVote == "skip" && !f.has("question", "ask", "commit") {
		r.Work, r.Review = false, false
	}
	return r
}

func (e ScreenEvidence) threadWork(r Screen) Screen {
	f, h, t, p := e.Features, e.Hints, e.Tags, e.History
	if r.Work || f.has("auto", "cal", "wrapper", "pitch") {
		return r
	}
	switch {
	case f["in"]:
		if f["list"] && h["list"] && h["task"] && !h["newsletter"] && !t["bulk_pitch"] {
			r.Work = f["reply"] && p.business() && e.WorkVote == "work" || f["s_people"] && f["people"] && t["request"] && h["business"]
		}
		if f["cc"] && f["reply"] && p["two_way"] && p.business() && f.business() && t["deadline"] {
			r.Work = true
		}
	case f["forward"]:
		r.Work = f["question"] && f.has("s_legal", "s_people", "s_project", "s_finance") && f.has("all_legal", "all_finance", "all_people")
	case f["reply"] && !t["private_arrangement"] && !f["s_personal"]:
		meeting := f["s_meeting"] && (h["agreement"] || h["calendar"] && f["all_secret"] && !f["list"])
		r.Work = meeting || p["two_way"] && p.business() && f["s_finance"] && p["ask"] && !f["tiny"]
	}
	if r.Work {
		r.protect()
	}
	r.Review = false
	return r
}

func (e ScreenEvidence) participants(base Screen) Screen {
	f, c := e.Features, e.Relations
	r := base
	internal := c.has("peer_to", "peer_cc")
	commercial := c.has("transaction", "org_mention", "people")
	thread := c["reference"] && f["reply"]
	minimal := c["minimal"] || e.Meta["simple_ack"]
	if !f.has("auto", "cal", "wrapper", "pitch") {
		if !f["in"] {
			switch {
			case minimal && f["ack"] && !f.has("ask", "commit", "question") && !r.Action, minimal && e.Meta["simple_ack"] && !r.Action:
				r.Work = false
			case f["forward"] && c["peer_to"] && !minimal && (commercial || f.has("s_commerce", "s_project") || c["detail"] && c["group"]):
				r.Work = true
			case thread && !minimal && (internal && c.has("group", "reschedule") || c["detail"] && (commercial || c["reschedule"] && c["group"])):
				r.Work = true
			case !thread && f["s_legal"] && commercial && c["detail"]:
				r.Work = true
			}
		} else {
			if c["peer_from"] && c["peer_to"] && c["detail"] && (c["org_mention"] || f.has("people", "s_people")) {
				r.Work = true
			}
			if f["cc"] && !internal && !f["addressed"] && e.WorkVote == "skip" && !r.Action {
				r.Work = false
			}
		}
	}
	if !r.Work {
		r.protect()
	}
	sensitive := f["file"] && f.has("s_secret", "secret") && f.has("s_travel", "travel")
	if sensitive || f["list"] && f["travel"] && e.Tags["courtesy"] && e.Tags["delivered"] && !f["commerce"] {
		r.Work = false
	}
	if !base.Work && r.Work && f["reply"] {
		social := e.Tags["social"] || c["social"] && f["personal"]
		bare := len(e.Subject) == 0 && len(e.Cues) == 0 && !f.has("question", "commit") && !c.has("transaction", "reschedule", "responded")
		incidental := f["short"] && !c["group"] && !f.has("ask", "commit")
		if social || bare || incidental {
			r.Work = false
		}
	}
	if f["reply"] && c["minimal"] && !f.has("ask", "question", "commit", "file", "s_legal") && !r.Action {
		r.Work = false
	}
	r.restrict(base)
	return r
}

func (e ScreenEvidence) commercial(base Screen) Screen {
	r := e.participants(base)
	f, c, t := e.Features, e.Relations, e.Tags
	internal := c.has("peer_to", "peer_cc")
	business := c.has("transaction", "people") || f.has("legal", "finance", "people")
	if c.has("transaction", "people") || f.has("s_legal", "credential") {
		r.protect()
	}
	campaign := f["in"] && f["list"] && !f["reply"] && t["bulk_pitch"] && t["solicitation"]
	if campaign && e.Review != "WA" {
		r.Work = c["org_mention"] && f["finance"] && e.Hints["transaction"] && !c["peer_from"] && e.WorkVote == "work"
	} else if !f.has("auto", "wrapper", "pitch") {
		if !f["in"] {
			if f["forward"] && c["peer_to"] && c["detail"] && !f.has("cal", "personal") {
				r.Work = true
			}
			if f["reply"] && c["reference"] && !f["cal"] {
				if c["detail"] && internal && (f["s_legal"] || f["s_project"] && business || f["travel"] && !t["social"]) && !f["s_secret"] {
					r.Work = true
				}
				if c["minimal"] && f["s_ask"] && e.WorkVote == "work" && internal {
					r.Work = true
				}
				if f["tiny"] && e.WorkVote == "skip" && !f.has("ask", "commit", "question") && !r.Action {
					r.Work = false
				}
			}
			if f["tiny"] && !f["reply"] && f["file"] && e.Review == "UX" && !f.has("question", "ask") && !business {
				r.Work = false
			}
		} else if f["reply"] && f["direct"] && c["detail"] && t["delivered"] && !f.has("list", "cal", "personal") && e.Review == "UX" {
			r.Work = true
		}
	}
	r.restrict(base)
	return r
}

func (e ScreenEvidence) coordination(base Screen) Screen {
	r := e.commercial(e.attribute(e.threadWork(base)))
	f, c, t := e.Features, e.Relations, e.Tags
	if !f.has("wrapper", "auto", "pitch") {
		switch {
		case f["in"]:
			assigned := f["direct"] && f["reply"] && c["peer_from"] && f["project"] && f["ask"]
			finance := c["org_mention"] && f["finance"] && f["project"] && f["secret"] && t["delivered"] && e.WorkVote == "work"
			invite := f["cal"] && f["direct"] && c["peer_cc"] && c["responded"] && c["detail"] && !f["list"]
			if assigned || finance || invite {
				r.recover()
			}
		case f["reply"]:
			if c["detail"] && c["transaction"] && f.has("s_project", "s_commerce") && f["finance"] {
				r.Work = true
			}
			if c["detail"] && c["reference"] && c["group"] && (f["s_travel"] || c["reschedule"]) && !f.has("travel", "file", "list") {
				r.Work = true
			}
			if f["ack"] && c["org_mention"] && t["social"] && !f["tiny"] {
				r.Work = true
			}
			if f["personal"] && f["travel"] && e.WorkVote == "skip" && e.Review == "NX" && c["social"] {
				r.Work = false
			}
			if f["short"] && f["ack"] && e.WorkVote == "skip" && !f.has("question", "ask") && !r.Action && !c["org_mention"] {
				r.Work = false
			}
		case f["forward"] && f["travel"] && f["s_travel"] && t["delivered"] && !f["ask"] && e.Review == "NX":
			r.Work = false
		}
	}
	if f["in"] && f["file"] && c["forwarding"] && !f["reply"] && !c.has("peer_from", "peer_to", "peer_cc", "org_mention", "transaction") && !f.business() {
		r.Work = false
	}
	r.restrict(base)
	if e.Meta["long"] && !f.has("reply", "forward") {
		r.protect()
	}
	return r
}

func (e ScreenEvidence) dialogue(base Screen) Screen {
	r := base
	f, c, t, p := e.Features, e.Relations, e.Tags, e.History
	internal := c.has("peer_to", "peer_cc")
	timing := c.has("reschedule", "slot")
	trip := t["private_arrangement"] && (c["consumer"] || f["travel"]) && !f.has("legal", "finance", "project")
	if f["in"] && f["list"] && t["bulk_pitch"] && (f["missing"] && c["auto_header"] || f["cc"] && e.Review == "NX" && !f["reply"]) {
		r.Work = false
	}
	if !f.has("auto", "wrapper", "cal", "list", "pitch") {
		if f["reply"] && p["two_way"] && p.business() {
			decision := c["responded"] && (c["detail"] || timing) && !f["personal"]
			terms := c["transaction"] && f.has("s_commerce", "s_finance") && !f["travel"]
			meeting := f["meeting"] && (f["s_meeting"] || timing) && (c["peer_from"] || f.has("direct", "from"))
			if (decision || terms || meeting) && !trip {
				r.Work = true
			}
		}
		if f["in"] && f["forward"] && f["direct"] && f["s_commerce"] && c["transaction"] && c["detail"] {
			r.Work = true
		}
		if f["in"] && f["cc"] && c["transaction"] && f["finance"] && f["project"] && e.WorkVote == "work" {
			r.Work = true
		}
		if !f["in"] && !f["reply"] && c["peer_to"] && c["org_mention"] && f["legal"] && f["people"] {
			r.Work = true
		}
		if !f["in"] && f["reply"] && c["responded"] && !f["personal"] && (c["detail"] || f["s_legal"] && c["transaction"] && internal || e.WorkVote == "work" && c["group"]) {
			r.Work = true
		}
		if !f["in"] && f["forward"] && c["minimal"] && !f.has("ask", "question", "file") {
			r.Work = false
		}
		if trip && !(f["commerce"] && f["ask"]) && !(p["two_way"] && f["commit"] && !f["travel"]) {
			r.Work = false
		}
		if t["social"] && c["social"] && !p.business() && !c["transaction"] && !timing && !f["ask"] {
			r.Work = false
		}
	}
	r.restrict(base)
	return r
}

func (e ScreenEvidence) paperwork(base Screen) Screen {
	r := e.dialogue(base)
	f, c := e.Features, e.Relations
	private := f["personal"] && f["travel"] && e.Hints["personal"] && !f.has("project", "commerce", "legal", "finance")
	expense := f["finance"] && f["ack"] && slices.Contains(e.Intent, "my") && !f["s_finance"]
	booking := f["s_travel"] && f["s_secret"] && f["forward"] && !f.has("finance", "project", "commerce")
	if (private || expense) && e.WorkVote == "skip" && e.Review == "NX" || booking {
		r.Work = false
		r.protect()
	}
	if f["forward"] && f["s_wrapper"] && !f.business() && !r.Action {
		r.Work = false
	}
	if f["reply"] && f["short"] && !r.Action && !f.has("ask", "question", "file", "s_meeting", "s_legal", "s_finance", "s_people") {
		empty := len(e.Subject) == 0 && !c.has("transaction", "people", "slot", "reschedule", "org_mention", "detail")
		if empty && len(e.Tags) == 0 && (f["ack"] && !c["responded"] || f["in"] && f["commit"] && !e.History["two_way"]) {
			r.Work = false
		}
	}
	r.Review = r.Review && r.Work
	return r
}

func (e ScreenEvidence) terms(base Screen) Screen {
	r := base
	f, c, t, p := e.Features, e.Relations, e.Tags, e.History
	if f["reply"] && c["reference"] && !f.has("auto", "wrapper", "cal", "pitch", "list") {
		terms := f["s_commerce"] && (c["transaction"] || f["commerce"]) || f["s_project"] && f["commerce"] && c["peer_cc"]
		routing := f["meeting"] && c["reschedule"] && c["peer_cc"] && f["commit"] && f["from"] && r.Action
		arranged := f["in"] && f["direct"] && f["travel"] && p["project"] && p["legal"] && c["group"] && !c["consumer"]
		if p["two_way"] && (terms || arranged) || routing {
			r.Work = true
		}
		if c["consumer"] && t["private_context"] && f["travel"] && !f.has("project", "legal", "s_commerce") {
			r.Work = false
		}
		if !p["two_way"] && len(t) == 0 && len(e.Subject) == 0 && len(e.Cues) == 0 && !r.Action && !c.beyond("detail", "reference", "minimal") {
			r.Work = false
		}
	}
	r.restrict(base)
	return r
}

func (e ScreenEvidence) reactions(r Screen) Screen {
	f, c, t, h := e.Features, e.Relations, e.Tags, e.Hints
	if f["in"] && !f["reply"] && t["delivered"] {
		pitch := t["bulk_pitch"] && !f["missing"] && e.Review == "NX"
		receipt := f["missing"] && !c["group"] && c["transaction"] && !f.has("legal", "project", "forward", "direct") && !t.beyond("delivered")
		if pitch || receipt {
			r.Work = false
		}
	}
	if f["reply"] {
		consumer := c["consumer"] && !c["people"] && !f["finance"] && !(f["people"] && f["project"]) &&
			t.has("private_context", "social") && !f.has("s_finance", "legal", "s_project")
		if consumer && !(r.Action && f["meeting"] && c["responded"]) {
			r.Work = false
		}
		if !c.has("transaction", "responded") && f["from"] && t["social"] && c["social"] && h["ackonly"] && !e.History["two_way"] {
			r.Work = false
		}
		if f["from"] && !r.Action && len(t) == 0 && !f["file"] {
			if !h["newsletter"] && len(e.Cues) == 0 && !e.History["two_way"] && h["calendar"] && !c["responded"] {
				r.Work = false
			}
			if (!c["responded"] || c["group"] && !h["business"]) && f["ack"] && c["minimal"] && !f.has("ask", "question", "commit") && !h["agreement"] && !c["slot"] {
				r.Work = false
			}
		}
	}
	if !r.Work {
		r.protect()
	}
	return r
}
