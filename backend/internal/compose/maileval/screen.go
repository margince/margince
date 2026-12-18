// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package maileval

import (
	"slices"
	"strings"
)

func (s Signals) has(keys ...string) bool {
	for _, key := range keys {
		if s[key] {
			return true
		}
	}
	return false
}

func (s Signals) beyond(except ...string) bool {
	for key, on := range s {
		if on && !slices.Contains(except, key) {
			return true
		}
	}
	return false
}

func (s Signals) business() bool { return s.has("project", "commerce", "legal", "finance", "people") }

// A screen predicts attention. Even a positive team review signal grants no access.
type Screen struct {
	Work      bool `json:"Work"`
	Protected bool `json:"Protected"`
	Review    bool `json:"Review"`
	Action    bool `json:"Action"`
}

func (r *Screen) protect() {
	r.Protected = true
	r.Review = false
}
func (r *Screen) recover() {
	r.Work = true
	r.protect()
}

func (e ScreenEvidence) eligible() bool {
	m := e.Meta
	notice := m["calendar"] && !m["reply"] || m["automated"] && !e.Cues["legal"]
	wrapper := e.Cues["wrapper"] && !m["requested_signature"]
	return e.Safe && !e.Features["credential"] && !notice && !wrapper && !m["simple_ack"]
}

func (e ScreenEvidence) local() Screen {
	f, m := e.Features, e.Meta
	direct := f.has("direct", "addressed")
	bulk := f.has("list", "bulk", "s_bulk") || m["bulk_pitch"]
	campaign := f["pitch"] || bulk && !(direct && f["reply"]) || f["missing"] && f["in"] && !f["reply"] && !direct && !f.has("legal", "people")
	robot := f["cal"] && !f["reply"] || f["auto"] && !f["legal"] || f["wrapper"] && !m["requested_signature"]
	ack := m["simple_ack"] || f["ack"] && f["tiny"] && !f["question"]
	topic := e.Subject.business() || e.Cues.business()
	personal := m["private_arrangement"] && !topic
	protect := !e.Safe || personal || f.has("credential", "file", "all_people", "all_personal", "all_legal", "all_finance", "all_secret", "all_travel")
	intent := Signals{}
	for _, term := range e.Intent {
		intent[term] = true
	}
	request := intent.has("approval", "appointment", "request", "opinion", "feedback", "vorschlag",
		"benötigt", "hätte", "möchte", "antwort", "rückmeldung", "helfen", "würde",
		"brauchen", "sign", "decision", "proposed", "schedule", "confirm", "response")
	ask := f["in"] && (direct || f["missing"]) && (f.has("question", "ask") || m["requested_signature"] || request)
	promise := !f["in"] && f["from"] && (f["commit"] || e.promise())
	ordinary := !robot && !campaign && !ack
	work := ordinary && !personal && !f["empty"] && (topic || direct || ask || f.has("reply", "from", "meeting"))
	return Screen{Work: work, Protected: protect, Review: work && !protect && !f.has("truncated", "short", "quoted", "missing", "list"), Action: ordinary && (ask || promise)}
}

// A first-person prefix can recover a missed commitment only if another word follows.
func (e ScreenEvidence) firstPerson(requireContinuation bool) bool {
	text := strings.Join(e.Intent, " ")
	for _, phrase := range []string{"we'll", "we will", "i will", "i'll", "ich werde"} {
		if requireContinuation {
			phrase += " "
		}
		if strings.Contains(text, phrase) {
			return true
		}
	}
	return false
}

func (e ScreenEvidence) promise() bool {
	if e.firstPerson(false) {
		return true
	}
	text := strings.Join(e.Intent, " ")
	for _, phrase := range []string{"will do", "will check",
		"bin dran", "schicke ich", "ich schicke", "melde mich",
		"ich morgen", "ich es werde", "ich bin dabei", "ich schaue", "ich schau",
		"i take care", "i need to", "tomorrow i"} {
		if strings.Contains(text, phrase) {
			return true
		}
	}
	return false
}

func (e ScreenEvidence) voted(r Screen) Screen {
	if e.WorkVote == "" {
		return r
	}
	f := e.Features
	yes, no, act := e.WorkVote == "work", e.WorkVote == "skip", e.ActionVote == "yes"
	if e.Review != "" && e.Review != "invalid" {
		yes, no, act = e.Review[0] == 'W', e.Review[0] == 'N', e.Review[1] == 'A'
	}
	if yes && !(f["list"] && !f["direct"] || f["pitch"]) {
		r.Work = true
	}
	if no && (f.has("missing", "list", "ack") || e.Meta.has("social", "private_arrangement") || e.Confidence >= strongSkip) {
		r.Work = false
	}
	if act && f.has("direct", "addressed", "from") {
		r.Action = true
	}
	if !act && (f["ack"] && f["short"] || e.Meta["social"] || f.has("pitch", "list")) {
		r.Action = false
	}
	r.Review = r.Review && r.Work
	return r
}

func (e ScreenEvidence) intent(r Screen) Screen {
	f, c, m := e.Features, e.Language, e.Meta
	direct := f.has("addressed", "direct")
	initial := !f.has("reply", "forward")
	pitch := f["in"] && initial && (f["pitch"] || c["sales"]) && !f.has("file", "legal", "s_legal")
	applicant := f["in"] && initial && f["people"] && (c["applicant"] || f["list"] && f["file"]) && !f["legal"]
	bulk := f["list"] && initial && !(m["requested_signature"] || f["legal"] || f["finance"] && f["s_finance"])
	switch {
	case pitch || applicant || bulk || f["people"] && c["social"] && !f.has("file", "project"):
		r.Work, r.Action = false, false
	case !f["in"]:
		if c["promise"] || c["future"] && f.has("commit", "file", "ask", "reply") {
			r.Action = true
		}
		if c["present"] && !c.has("future", "promise") {
			r.Action = false
		}
	case !f.has("cal", "auto"):
		if c["decision"] && (direct || m["uncertain"]) || f["question"] && direct {
			r.Action = true
		}
	}
	if c["complete"] && f["in"] {
		r.Action = false
	}
	if f["reply"] && f["s_meeting"] && slices.Contains(e.Intent, "confirmed") {
		r.Work = true
	}
	if f["truncated"] && f.has("commerce", "project", "legal", "people") || m["uncertain"] || f["long"] && f["commerce"] && f["ask"] {
		r.protect()
	}
	r.Review = r.Review && r.Work && !r.Protected
	return r
}

func (e ScreenEvidence) explicit(r Screen) Screen {
	f, c := e.Features, e.Language
	if !f["in"] {
		r.Action = c["promise"] || r.Action && (e.ActionVote == "yes" || strings.HasSuffix(e.Review, "A"))
	}
	r.Action = r.Work && r.Action
	prior := r.Action
	text := strings.Join(e.Intent, " ")
	if !f["in"] {
		first := e.firstPerson(true)
		if !f["wrapper"] && (c["promise"] && f["reply"] || f["commit"] && c["future"] || first && f.has("people", "project", "commerce")) {
			r.Action = true
			if f["reply"] && f["commit"] {
				r.Work = true
			}
		}
	} else if f["meeting"] && f["reply"] && strings.Contains(text, "question") && e.Review == "WA" ||
		f["legal"] && f["ask"] && slices.Contains(e.Intent, "sign") && e.ActionVote == "yes" {
		r.Work, r.Action = true, true
	}
	if r.Action && !prior {
		r.protect()
	}
	return r
}

func (e ScreenEvidence) personal(r Screen) Screen {
	f, c, s := e.Features, e.Language, e.Subject
	personal := f.has("personal", "s_personal")
	business := f.has("legal", "commerce", "project", "people")
	travel := f.has("travel", "s_travel") && !business
	consensus := e.WorkVote == "skip" && (e.Review == "" || e.Review == "NX")
	cold := f["in"] && !f["reply"] && personal && (f["list"] || f["missing"] && !f["file"])
	file := f["credential"] && f["file"] && !f["reply"] && !business && !f["finance"]
	if travel || cold || file || consensus && (personal || f["short"] || !business || e.Meta["bcc"]) && !(c["promise"] && f["commit"]) {
		r.Work, r.Review = false, false
		if travel || file || personal {
			r.protect()
		}
		if cold || consensus || file {
			r.Action = false
		}
	}
	if !r.Work && !f.has("wrapper", "auto", "cal") {
		sensitive := f["reply"] && s.has("people", "legal") && !f["list"]
		coordinate := !f["in"] && f["reply"] && (f["travel"] || s["travel"]) && c.has("promise", "decision", "present") && !f["short"]
		human := f["in"] && f["direct"] && f["people"] && f["project"] && e.WorkVote == "work" && !c["applicant"] && !f.has("list", "pitch")
		deal := f["reply"] && s["project"] && f["finance"] && e.Review == "WA"
		if sensitive || coordinate || human || deal {
			r.recover()
			if deal || human && c["decision"] && c["promise"] {
				r.Action = true
			}
		}
	}
	return r
}

func (e ScreenEvidence) replies(original Screen) Screen {
	r := original
	f, z, c := e.Features, e.Style, e.Language
	if r.Work && f["reply"] && !z.has("question", "explicit", "commitment") && !f["file"] {
		ack := z["brief"] && (z["thanks"] || f["ack"] || f["meeting"] && !z["work"]) && !f["s_legal"]
		weak := e.Review == "UX" && !z.has("work", "first") && !f["ask"]
		delivered := f["in"] && f["ack"] && z["offer"] && !z["work"]
		if ack || weak || delivered {
			r.Work, r.Action = false, false
		}
	}
	if f["in"] {
		if !f.has("reply", "forward") && c["sales"] && z.has("pitch", "conditional") && !z["prior"] && (e.Review == "WX" || e.Review == "NX") {
			r.Work, r.Action = false, false
		}
		if z["prior"] && c["future"] && f["people"] && f["legal"] && f["direct"] && !f["auto"] {
			r.Work, r.Action = true, true
		}
		if z.has("conditional", "offer") && !z.has("question", "explicit", "prior") && !f["ask"] && e.Review != "WA" {
			r.Action = false
		}
	} else {
		if f["reply"] && z["logistics"] && z["question"] && c["future"] && !f["list"] {
			r.Work = true
		}
		if r.Work && z["first"] && z["work"] && z["question"] && !z["conditional"] && f.has("commerce", "project") {
			r.Action = true
		}
		if z["conditional"] && !z["commitment"] && !c["future"] && e.Review != "WA" {
			r.Action = false
		}
	}
	r.guard(original)
	if original.Work && !r.Work && !f["in"] && f["reply"] {
		promise := f["commit"] && (e.ActionVote == "yes" || f["s_project"] && c["promise"])
		if promise || f["s_finance"] && f["ask"] || f["s_project"] && !f["s_personal"] && e.Review == "UX" {
			r.recover()
			r.Action = original.Action
		}
	}
	if r.Work && f["in"] && f["direct"] && f["reply"] && f["s_meeting"] && f["meeting"] && z["work"] && e.WorkVote == "" && !z["offer"] {
		r.Action = true
		r.protect()
	}
	if original.Work && f["reply"] && !f["list"] {
		sensitive := z["forward_sensitive"] && !f["s_personal"] && !z.has("thanks", "offer", "consumer")
		if !r.Work && (sensitive || f["in"] && f["direct"] && f["ask"]) {
			r.recover()
			r.Action = original.Action
		}
		if r.Work && f["in"] && f["direct"] && original.Action && e.ActionVote == "yes" && f["people"] && f["finance"] {
			r.Action = true
		}
	}
	return r
}

// New evidence can recover a private lead without making it a team candidate.
func (r *Screen) guard(before Screen) {
	if r.Work && !before.Work || r.Action && !before.Action {
		r.protect()
	}
	r.Review = r.Review && r.Work
}

func (e ScreenEvidence) obligations(original Screen) Screen {
	r := original
	f, z, c, t := e.Features, e.Style, e.Language, e.Tags
	yes := e.Review == "WA" || e.ActionVote == "yes"
	private := t["private_arrangement"]
	personal := private || t["private_context"]
	cold := f["in"] && !f["reply"] && (t["bulk_pitch"] || t["solicitation"] && c["sales"]) && !z["prior"]
	if personal || z["forward_sensitive"] || f["long"] && !f["reply"] {
		r.protect()
	}
	if cold || personal && !z["work"] && !f.has("s_project", "s_commerce") {
		r.Work = false
	}
	direct := f.has("direct", "addressed", "missing")
	if f["in"] {
		clear := t["request"] || t["question"] && !t["courtesy"]
		r.Action = direct && r.Work && (clear || yes && c["decision"] && !t.has("courtesy", "delivered", "optional"))
		if t["requested_signature"] && direct && !cold {
			r.recover()
			r.Action = true
		}
	} else {
		r.Action = r.Work && (t["promise"] || f["commit"] && yes && !t.has("offer", "delivered"))
		if f["forward"] && !t["promise"] {
			r.Action = false
		}
	}
	if f["wrapper"] && !t["requested_signature"] || f["cal"] && !f["reply"] {
		r.Action = false
	}
	pending := t.has("deadline", "promise") || c["promise"] || f["ask"] || z["question"]
	low := f["reply"] && (f["ack"] || e.WorkVote == "unknown") && !f.business() && !pending && !f.has("file", "s_legal", "s_finance")
	if low || private && (e.WorkVote == "skip" || !f.has("commerce", "project", "legal", "finance")) {
		r.Work = false
	} else if !f.has("wrapper", "auto", "cal", "pitch") {
		commitment := f["reply"] && (c["promise"] || t["promise"] || t["deadline"] && e.Review == "WA")
		scheduled := t["deadline"] && f["meeting"] && e.WorkVote == "work"
		if commitment || scheduled || f["forward"] && z["question"] && z["explicit"] {
			r.Work = true
		}
	}
	if f["in"] {
		if direct && !f.has("cc", "wrapper", "auto", "cal") {
			r.Action = r.Action || original.Action && (f.has("reply", "forward") || f.business() || t["deadline"]) || t["deadline"] && (e.Review == "WA" || f["direct"])
			if private && e.WorkVote == "skip" || !r.Work && !f["reply"] && !t["deadline"] {
				r.Action = false
			}
		} else if f["cc"] && !f["addressed"] {
			r.Action = false
		}
	} else {
		r.Action = r.Action || c["promise"] || (t["promise"] || f["commit"] && (z["first"] || c["future"])) && f["reply"]
		if f["wrapper"] || f["cal"] && !f["reply"] {
			r.Action = false
		}
	}
	r.restrict(original)
	return r
}

func (r *Screen) restrict(before Screen) {
	if !r.Work || !before.Work || r.Action && !before.Action {
		r.protect()
	}
}

func (e ScreenEvidence) history(original, before Screen) Screen {
	r := before
	f, z, t, c := e.Features, e.Style, e.Tags, e.Language
	established := e.History["two_way"] && e.History.business()
	if f["in"] {
		if f["missing"] && f["list"] && e.Review == "NX" || f["cc"] && !f["addressed"] && !original.Work {
			r.Work, r.Action = false, false
		}
		if f["ack"] && z["brief"] && !f.has("ask", "file") && !z.has("question", "explicit") {
			r.Work = false
		}
		if t.has("private_arrangement", "private_context") && z["consumer"] && !z["work"] && !f.has("project", "legal", "commerce") {
			r.Work = false
		}
		if f["missing"] && !f.has("reply", "forward", "legal", "finance", "addressed") && e.WorkVote == "" && z["offer"] && !z["work"] {
			r.Work, r.Action = false, false
		}
		if r.Work && f["people"] && f["s_project"] && c["future"] && e.WorkVote == "work" && !f["list"] {
			r.Action = true
		}
	} else {
		if f["reply"] && (established && f["s_meeting"] || f["s_people"] && z["work"] && !z["consumer"] || established && z["commitment"] && z["work"]) {
			r.Work = true
		}
		if f["reply"] && established && z["commitment"] && f["commit"] && f.has("legal", "finance") {
			r.Action = true
		}
		if f["reply"] && !established && (f["personal"] && z["consumer"] || z["brief"] && f["s_meeting"] && !z["work"] && !f["commit"]) {
			r.Work = false
		}
		if f["forward"] && z["brief"] && !z["explicit"] && !f.has("ask", "commit", "file", "legal", "finance") {
			r.Work = false
		}
	}
	r.restrict(before)
	return r
}

func (e ScreenEvidence) audience(before Screen) Screen {
	r := before
	f, z, t, c, h := e.Features, e.Style, e.Tags, e.Language, e.Hints
	if f["in"] {
		if f["cc"] {
			if !h.has("reply_needed", "task") && h["ackonly"] && !f["ask"] {
				r.Work = false
			}
			if !f["addressed"] || !z["explicit"] {
				r.Action = false
			}
		}
		if f["missing"] && !f.has("reply", "forward") {
			if h["list"] && h["task"] && !h.has("newsletter", "business") && !f["auto"] && c["decision"] {
				r.Work, r.Action = true, true
			}
			if e.WorkVote == "" && h["calendar"] && z["offer"] && !h["reply_needed"] && !f.has("file", "legal", "finance") {
				r.Work, r.Action = false, false
			}
		}
		if t["courtesy"] && t["delivered"] && !z.has("question", "explicit") && !c["decision"] {
			r.Action = false
		}
	} else if f["reply"] {
		if h["task"] && (f["s_project"] || z["question"]) && !f["pitch"] || h["business"] && h["calendar"] && c["promise"] {
			r.Work = true
		}
		if e.Review == "UX" && z["brief"] && !f.has("ask", "commit", "question", "s_project", "file") && len(e.History) == 0 {
			r.Work = false
		}
		if !h.beyond("later", "promo_folder") && len(e.History) == 0 && len(e.Subject) == 0 && !z.has("work", "question", "explicit") && !c["future"] && !f.has("file", "greet") {
			r.Work, r.Action = false, false
		}
	}
	r.restrict(before)
	if !f["in"] && f["reply"] {
		if f["tiny"] && !f.has("ask", "commit", "file", "s_legal") && !z.has("explicit", "question") && !r.Action {
			r.Work = false
		}
		if f["s_people"] && f["all_people"] && z["work"] && z["forward_sensitive"] && !z["consumer"] {
			r.recover()
		}
		if f["travel"] && t["private_arrangement"] && f["file"] && !f.has("finance", "project", "commerce", "ask") && !c["promise"] {
			r.Work = false
		}
	}
	r.Review = r.Review && r.Work
	return r
}

func (e ScreenEvidence) reconcile(original, thread Screen) Screen {
	r := thread
	f, z, t, h := e.Features, e.Style, e.Tags, e.Hints
	if !original.Work && r.Work {
		evidence := t.has("requested_signature", "deadline") || h.has("task", "calendar", "reply_needed") || t["promise"] && f["s_project"]
		if !evidence || h["unsubscribe"] && !h["list"] && !f["reply"] && !t["requested_signature"] {
			r.Work = false
		}
	}
	if original.Work && !r.Work && f["reply"] {
		restore := f["direct"] && !z["brief"] && h["agreement"]
		if !f["in"] {
			subject := f.has("s_finance", "s_legal") || f["s_project"] && !f["tiny"] || f["s_people"] && !f["short"] && !t["delivered"]
			sensitive := z["forward_sensitive"] && !f["tiny"] && len(t) == 0 && !f["short"]
			untitled := len(e.Subject) == 0 && (f["long"] || t["delivered"] || sensitive)
			restore = subject || untitled || e.Review == "WA" || e.Review == "WX" || h["business"] && h["task"]
			if t["private_arrangement"] || t["private_context"] && !z["work"] {
				restore = false
			}
		}
		if restore {
			r.recover()
		}
	}
	r.Action = original.Action || r.Action
	if !r.Work && !original.Action && !f["commit"] && !z["commitment"] {
		r.Action = false
	}
	r.Review = r.Review && r.Work
	if !r.Work && !f["in"] && f["reply"] && !t.has("private_context", "private_arrangement") {
		if e.WorkVote == "work" && h["later"] && !f["short"] || f["s_project"] && f["s_meeting"] && h["agreement"] {
			r.recover()
		}
	}
	if !thread.Action && f["in"] && !r.Work && !f["reply"] {
		r.Action = false
	}
	return r
}
