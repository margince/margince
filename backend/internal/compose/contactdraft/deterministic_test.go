// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contactdraft_test

import (
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/compose/contactdraft"
	"github.com/margince/margince/backend/internal/shared/kernel/convstate"
	"github.com/margince/margince/backend/internal/shared/kernel/draftfloor"
	"github.com/margince/margince/backend/internal/shared/kernel/textlang"
)

// envelopeFor builds the envelope a resolved correspondence would produce,
// without going through the service - these cases are about what the FLOOR
// writes, given facts already resolved.
func envelopeFor(lang textlang.Lang, band convstate.Band) draftfloor.Envelope {
	return draftfloor.Envelope{
		Language:          string(lang),
		ConversationState: string(band),
		Now:               "2026-08-11T09:00:00Z",
	}
}

// The reported defect, at the floor: a German correspondence produced an
// English draft, because nothing in the drafter knew what language it was
// writing in.
func TestAGermanCorrespondenceGetsAGermanFloorDraft(t *testing.T) {
	draft := contactdraft.Deterministic(contactdraft.Input{
		Envelope: envelopeFor(textlang.German, convstate.BandFresh),
		Recipient: contactdraft.RecipientIn{
			ID: "p1", Name: "Marek Janetzke", FirstName: "Marek", Employer: "Beispiel GmbH",
		},
	})

	if !strings.HasPrefix(draft.Body, "Hallo Marek,") {
		t.Errorf("body opens %q, want a German greeting", firstLine(draft.Body))
	}
	for _, english := range []string{"Would a short call", "Hi Marek", "Hello,"} {
		if strings.Contains(draft.Body, english) {
			t.Errorf("body contains English %q in a German draft:\n%s", english, draft.Body)
		}
	}
}

// The other half of the reported defect: a first message to somebody with no
// history opened by following up on nothing (DRAFT-AC-E-3).
func TestAFirstTouchNeitherFollowsUpNorRepliesToAThread(t *testing.T) {
	for _, lang := range []textlang.Lang{textlang.English, textlang.German, textlang.Vietnamese} {
		draft := contactdraft.Deterministic(contactdraft.Input{
			Envelope: envelopeFor(lang, convstate.BandNone),
			Recipient: contactdraft.RecipientIn{
				ID: "p1", Name: "Marek Janetzke", FirstName: "Marek", Employer: "Beispiel GmbH",
			},
		})

		if strings.HasPrefix(draft.Subject, "Re:") {
			t.Errorf("%s: subject %q replies to a thread that does not exist", lang, draft.Subject)
		}
		for _, invented := range []string{"Following up", "Nachfassen", "Tiếp theo"} {
			if strings.Contains(draft.Subject, invented) {
				t.Errorf("%s: subject %q claims a history with somebody never written to",
					lang, draft.Subject)
			}
		}
	}
}

// A long silence is acknowledged rather than written straight through
// (DRAFT-AC-E-4). The floor cannot know WHAT changed, but it can decline to
// assume nothing did.
func TestALongSilenceIsAcknowledged(t *testing.T) {
	fresh := contactdraft.Deterministic(contactdraft.Input{
		Envelope:  envelopeFor(textlang.German, convstate.BandFresh),
		Recipient: contactdraft.RecipientIn{ID: "p1", FirstName: "Marek"},
	})
	stale := contactdraft.Deterministic(contactdraft.Input{
		Envelope:  envelopeFor(textlang.German, convstate.BandMonths),
		Recipient: contactdraft.RecipientIn{ID: "p1", FirstName: "Marek"},
	})

	if len(strings.TrimSpace(stale.Body)) <= len(strings.TrimSpace(fresh.Body)) {
		t.Errorf("a months-old correspondence should say more than a live one, "+
			"not the same:\nfresh:\n%s\n\nstale:\n%s", fresh.Body, stale.Body)
	}
	if !strings.Contains(stale.Body, "lange zurück") {
		t.Errorf("a months-old German draft should acknowledge the gap:\n%s", stale.Body)
	}
}

// Only a real thread subject earns the reply prefix. A deal name is a topic
// this side chose, and "Re:" on one claims somebody wrote to us about it.
func TestNewMessagesDoNotInheritReplyPrefixes(t *testing.T) {
	withDeal := contactdraft.Deterministic(contactdraft.Input{
		Envelope:  envelopeFor(textlang.English, convstate.BandFresh),
		Recipient: contactdraft.RecipientIn{ID: "p1", FirstName: "Marek"},
		Deal:      &contactdraft.DealIn{ID: "d1", Name: "Platform rollout"},
	})
	if strings.HasPrefix(withDeal.Subject, "Re:") {
		t.Errorf("a deal name is not a thread: subject %q", withDeal.Subject)
	}

	inbound := contactdraft.Deterministic(contactdraft.Input{
		Envelope:  envelopeFor(textlang.English, convstate.BandFresh),
		Recipient: contactdraft.RecipientIn{ID: "p1", FirstName: "Marek"},
		Recent: []contactdraft.ActIn{
			{ID: "a1", Kind: "email", Subject: "Pricing question", At: "2026-08-10T09:00:00Z", Inbound: true},
		},
	})
	if strings.HasPrefix(inbound.Subject, "Re:") {
		t.Errorf("a historical message does not select a reply: subject %q", inbound.Subject)
	}

	// Outbound history supplies context without selecting a thread.
	outbound := contactdraft.Deterministic(contactdraft.Input{
		Envelope:  envelopeFor(textlang.English, convstate.BandFresh),
		Recipient: contactdraft.RecipientIn{ID: "p1", FirstName: "Marek"},
		Recent: []contactdraft.ActIn{
			{ID: "a1", Kind: "email", Subject: "Pricing question", At: "2026-08-10T09:00:00Z"},
		},
	})
	if strings.HasPrefix(outbound.Subject, "Re:") {
		t.Errorf("a new message must not continue our historical mail: subject %q", outbound.Subject)
	}
}

// Historical reply prefixes do not turn a new message into a reply.
func TestHistoricalReplySubjectsDoNotNameANewMessage(t *testing.T) {
	draft := contactdraft.Deterministic(contactdraft.Input{
		Envelope:  envelopeFor(textlang.English, convstate.BandFresh),
		Recipient: contactdraft.RecipientIn{ID: "p1", FirstName: "Marek"},
		Recent: []contactdraft.ActIn{
			{ID: "a1", Kind: "email", Subject: "AW: Re: Pricing question", At: "2026-08-10T09:00:00Z", Inbound: true},
		},
	})
	if strings.Contains(draft.Subject, "Pricing question") || strings.HasPrefix(draft.Subject, "Re:") {
		t.Errorf("subject = %q, want a new subject", draft.Subject)
	}
	if strings.Contains(draft.Body, "Re: Pricing") || strings.Contains(draft.Body, "AW:") {
		t.Errorf("the body quotes a reply prefix: %q", draft.Body)
	}
}

// A task title is internal, so one logged after their mail neither names the
// draft nor replaces the thread it answers.
func TestATaskAfterTheirMailNeverReachesTheFloorDraft(t *testing.T) {
	draft := contactdraft.Deterministic(contactdraft.Input{
		Envelope:  envelopeFor(textlang.English, convstate.BandFresh),
		Recipient: contactdraft.RecipientIn{ID: "p1", FirstName: "Marek"},
		Recent: []contactdraft.ActIn{
			{ID: "t1", Kind: "task", Subject: "Call Marek back about pricing", At: "2026-08-11T09:00:00Z"},
			{ID: "a1", Kind: "email", Subject: "Pricing question", At: "2026-08-10T09:00:00Z", Inbound: true},
		},
	})
	if strings.Contains(draft.Subject, "Pricing question") || strings.HasPrefix(draft.Subject, "Re:") {
		t.Errorf("subject = %q, want a new subject", draft.Subject)
	}
	if strings.Contains(draft.Body, "Call Marek back") {
		t.Errorf("the body quotes the internal task title: %q", draft.Body)
	}
	for _, r := range draft.Reasoning {
		if r.EntityID == "t1" {
			t.Errorf("the task is cited as the conversation: %+v", r)
		}
	}
}

// The floor says its one thing of substance in the correspondence's language
// too, not only its skeleton. A German draft with an English sentence in the
// middle is not a German draft.
func TestTheSubstanceSentenceIsInTheSameLanguageAsTheSkeleton(t *testing.T) {
	draft := contactdraft.Deterministic(contactdraft.Input{
		Envelope:  envelopeFor(textlang.German, convstate.BandFresh),
		Recipient: contactdraft.RecipientIn{ID: "p1", FirstName: "Marek"},
		Claims: []contactdraft.ClaimIn{
			{Kind: "objection", Body: "den Preis", SourceID: "a1"},
		},
	})

	if !strings.Contains(draft.Body, "noch eine Antwort") {
		t.Errorf("the substance sentence should be German:\n%s", draft.Body)
	}
	if strings.Contains(draft.Body, "I still owe you") {
		t.Errorf("the substance sentence is still English:\n%s", draft.Body)
	}
}

func firstLine(body string) string {
	line, _, _ := strings.Cut(body, "\n")
	return line
}

func TestABookedMeetingGetsAnAgendaWithoutAnotherCallRequest(t *testing.T) {
	for lang, want := range map[textlang.Lang]string{textlang.English: "meeting agenda", textlang.German: "Für unseren Termin", textlang.Vietnamese: "cuộc họp"} {
		in := contactdraft.Input{Envelope: envelopeFor(lang, convstate.BandFresh), Meeting: &contactdraft.MeetingIn{}, Intent: "agenda"}
		got := contactdraft.Deterministic(in)
		if !strings.Contains(got.Body, want) || strings.Contains(got.Body, draftfloor.For(lang, convstate.BandFresh).Ask) {
			t.Errorf("%s: %q", lang, got.Body)
		}
	}
}
