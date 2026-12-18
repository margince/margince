// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"strings"
	"time"
)

// ProposalsAllowed protects existing decisions even when an assessment is still fresh.
func (s MailSnapshot) ProposalsAllowed() bool {
	return !s.Admission.UnreadLater && !s.HumanReply && !s.HumanLink && !s.ExistingWork && !s.Settled && !s.SetAside && !s.ReviewedOwed
}

// LocalAssessmentAt uses existing verdicts as evidence without changing reminders or sentiment.
func (s MailSnapshot) LocalAssessmentAt(now time.Time) MailAssessment {
	e := s.Evidence
	local := e.localAssessment()
	if e.BodyState != mailComplete || e.DocumentState != mailNoFiles || e.Forwarded {
		return local
	}
	if s.Owed == OwedVerdictAsksUs || s.Label == "commitment" {
		local = MailAssessment{Work: mailWork, Origin: mailMachine, Reason: mailDecision, Fresh: true}
		if act, ok := s.explicitAct(); ok {
			local.Suggestions = CurrentMailSuggestions(e, []MailAct{act}, MailWorkWindow{
				Digest: e.Digest, AsOf: now, OwnerVisible: true, LifecycleKnown: s.ProposalsAllowed(), Admission: s.Admission,
			})
		}
		return local
	}
	if e.Origin == OriginHuman && e.Prior != "" {
		switch strings.ToLower(strings.TrimRight(e.Authored, ".!")) {
		case "approved", "rejected", "genehmigt", "abgelehnt", "freigegeben", "please reschedule", "bitte verschieben":
			return MailAssessment{Work: mailWork, Origin: mailMachine, Reason: mailDecision, Fresh: true}
		}
	}
	if e.Wrapper != "" && e.Authored != "" && strings.HasSuffix(e.Authored, "?") {
		return MailAssessment{Work: mailWork, Origin: mailMachine, Reason: mailDecision, Fresh: true}
	}
	return local
}

func (s MailSnapshot) explicitAct() (MailAct, bool) {
	text := strings.ToLower(s.Evidence.Authored)
	if len(strings.Fields(text)) < 4 || strings.ContainsAny(strings.TrimRight(text, ".?"), ".?!;\n,") || strings.Contains(text, "[") {
		return MailAct{}, false
	}
	for word := range strings.FieldsSeq(text) {
		switch word {
		case "if", "unless", "when", "wenn", "falls", "not", "nicht", "never", "every", "each", "weekly", "immer", "wöchentlich", "and", "und", "or", "oder", "but", "aber":
			return MailAct{}, false
		}
	}
	act := MailAct{Clause: s.Evidence.Authored, Condition: "unconditional", State: mailOpen}
	switch {
	case s.Owed == OwedVerdictAsksUs && s.Ask == act.Clause && startsMailAct(text, "please review ", "please sign ", "can you send ", "bitte prüfen sie ", "bitte unterschreiben sie "):
		act.Kind, act.Actor, act.Target = mailRequest, mailCounterparty, mailOwner
	case s.Label == "commitment" && startsMailAct(text, "i will send ", "i will deliver ", "ich werde ihnen ", "ich schicke dir "):
		act.Kind, act.Actor, act.Target = "promise", mailOwner, mailCounterparty
	default:
		return MailAct{}, false
	}
	return act, true
}

func startsMailAct(text string, prefixes ...string) bool {
	for _, prefix := range prefixes {
		if strings.HasPrefix(text, prefix) && strings.TrimSpace(strings.TrimPrefix(text, prefix)) != "" {
			return true
		}
	}
	return false
}
