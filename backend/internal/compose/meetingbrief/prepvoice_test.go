// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package meetingbrief

import (
	"strings"
	"testing"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/margince/margince/backend/internal/compose/contactbrief"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	contactsapi "github.com/margince/margince/backend/internal/contracts/contacts"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func voiced(kind commonapi.ActivityAuthorKind, role *commonapi.ActivityVoiceContactRole) commonapi.Activity {
	available := commonapi.ActivityContentStateAvailable
	inbound := commonapi.ActivityDirectionInbound
	return commonapi.Activity{
		Id: openapi_types.UUID(ids.NewV7()), Kind: commonapi.ActivityKindEmail,
		Subject: new("Partnership"), Direction: &inbound, ContentState: &available,
		Voice: &commonapi.ActivityVoice{
			Author:      &commonapi.ActivityAuthor{Kind: kind, IsReader: kind == commonapi.ActivityAuthorKindColleague},
			ContactRole: role,
		},
	}
}

// The model is told who wrote each recent message, from the author projection
// the contact brief reads. The contact is never credited with
// the reader's own proposal.
func TestRecentMessagesNameTheirSpeakerAndNotTheTransport(t *testing.T) {
	author := commonapi.ActivityVoiceContactRoleAuthor
	view := contactsapi.Contact360{
		Activities: &struct {
			Data []commonapi.Activity `json:"data"`
			Page commonapi.PageInfo   `json:"page"`
		}{Data: []commonapi.Activity{
			voiced(commonapi.ActivityAuthorKindColleague, nil),
			voiced(commonapi.ActivityAuthorKindContactRecord, &author),
		}},
	}
	in := &Input{}
	WithCounterpart(in, view)
	if len(in.Recent) != 2 {
		t.Fatalf("recent = %d, want 2", len(in.Recent))
	}
	if got := in.Recent[0].Speaker; got == nil || got.Kind != contactbrief.SpeakerYou {
		t.Errorf("our own inbound-direction mail speaker = %+v, want you", got)
	}
	if got := in.Recent[1].Speaker; got == nil || got.Kind != contactbrief.SpeakerThem {
		t.Errorf("the contact's mail speaker = %+v, want them", got)
	}
}

// The plan prompt carries the excerpt's speaker, and both meeting prompts hold
// the attribution rule.
func TestThePlanPromptCarriesTheSpeakerAndBothPromptsHoldTheRule(t *testing.T) {
	excerpt := ExcerptIn{
		ActivityID: "a1", Subject: "Partnership", Direction: "inbound",
		Speaker: &contactbrief.Speaker{Kind: contactbrief.SpeakerYou},
	}
	message := promptMessageOf(excerpt, HistoryIn{}, false)
	if message.Speaker == nil || message.Speaker.Kind != contactbrief.SpeakerYou {
		t.Fatalf("prompt message speaker = %+v, want you", message.Speaker)
	}
	encoded := encodePlanPrompt(PlanPrompt{Moments: []PromptMoment{{Messages: []PromptMessage{message}}}})
	if !strings.Contains(encoded, `"speaker":{"kind":"you"}`) {
		t.Errorf("plan prompt = %s, want the speaker object", encoded)
	}
	for name, system := range map[string]string{"plan": planSystem, "brief": briefSystem} {
		if !strings.Contains(system, speakerRule) {
			t.Errorf("%s prompt lacks the attribution rule", name)
		}
	}
}

func claimOf(kind contactsapi.ConversationClaimKind, status contactsapi.ConversationClaimStatus, review bool) contactsapi.ConversationClaim {
	return contactsapi.ConversationClaim{Kind: kind, Status: status, NeedsReview: review, Body: "invite Pat"}
}

// A promise the claims read marks not current is no open obligation, as on the
// commitments card. A settled one still reads as settled.
func TestPrepDropsAnOpenPromiseThatIsNotCurrent(t *testing.T) {
	ours, theirs := contactsapi.ConversationClaimKindCommitmentOurs, contactsapi.ConversationClaimKindCommitmentTheirs
	open, done := contactsapi.ConversationClaimStatusOpen, contactsapi.ConversationClaimStatusDone
	got := foldClaims("Pat", []contactsapi.ConversationClaim{
		claimOf(ours, open, true),
		claimOf(theirs, open, true),
		claimOf(ours, done, true),
		claimOf(ours, open, false),
		claimOf(contactsapi.ConversationClaimKindObjection, open, true),
	})
	var seen []string
	for _, claim := range got {
		seen = append(seen, claim.Kind+"/"+claim.Status)
	}
	want := "commitment_ours/done commitment_ours/open objection/open"
	if strings.Join(seen, " ") != want {
		t.Errorf("folded = %v, want %q", seen, want)
	}
}

// An open promise that looks kept is no open driver of the meeting. The prep
// says so once, in one plain line, and cites where the promise was made.
func TestAPromiseThatLooksKeptIsNotAnOpenDriverAndIsSaidOnce(t *testing.T) {
	claim := claimOf(contactsapi.ConversationClaimKindCommitmentOurs, contactsapi.ConversationClaimStatusOpen, false)
	claim.SourceActivityId = openapi_types.UUID(ids.NewV7())
	claim.LooksKept = &contactsapi.ConversationClaimLooksKept{GuestName: "Riley Reed", MeetingAt: at(9), MeetingPrecision: "instant"}
	found := []contactsapi.ConversationClaim{claim}

	if open := foldClaims("Pat", found); len(open) != 0 {
		t.Fatalf("a promise that looks kept still drives the prep: %+v", open)
	}
	kept := foldLooksKept("Pat", found)
	if len(kept) != 1 {
		t.Fatalf("looks kept = %d, want 1", len(kept))
	}
	lines := looksKeptLines(Input{Language: "en", LooksKept: kept})
	if len(lines) != 1 || !strings.Contains(lines[0].Text, "Looks kept") || !strings.Contains(lines[0].Text, "Riley Reed") {
		t.Fatalf("lines = %+v, want one plain looks-kept line naming the guest", lines)
	}
	if storedInstant.MatchString(lines[0].Text) {
		t.Errorf("text = %q, want the day in the installation's notation, not a stored instant", lines[0].Text)
	}
	if len(lines[0].Evidence) != 1 || lines[0].Evidence[0].EntityID != kept[0].SourceID {
		t.Errorf("evidence = %+v, want the conversation the promise was made in", lines[0].Evidence)
	}
}

// A promise Margince closed itself is said as closed by Margince, with the
// meeting when the reader may open it, and is no open driver.
func TestAPromiseTheProductClosedIsSaidAsSuchOnce(t *testing.T) {
	claim := claimOf(contactsapi.ConversationClaimKindCommitmentOurs, contactsapi.ConversationClaimStatusDone, false)
	claim.SourceActivityId = openapi_types.UUID(ids.NewV7())
	claim.AutoKept = &contactsapi.ConversationClaimAutoKept{Evidence: &contactsapi.ConversationClaimLooksKept{
		GuestName: "Riley Reed", MeetingAt: at(9), MeetingPrecision: "instant",
	}}
	withheld := claim
	withheld.AutoKept = &contactsapi.ConversationClaimAutoKept{}
	for name, tc := range map[string]struct {
		claim contactsapi.ConversationClaim
		want  string
	}{
		"with the meeting":    {claim, "Riley Reed"},
		"meeting not visible": {withheld, "Margince marked this kept"},
	} {
		t.Run(name, func(t *testing.T) {
			found := []contactsapi.ConversationClaim{tc.claim}
			if open := foldClaims("Pat", found); len(open) != 0 {
				t.Fatalf("a closed promise still drives the prep: %+v", open)
			}
			lines := looksKeptLines(Input{Language: "en", LooksKept: foldLooksKept("Pat", found)})
			if len(lines) != 1 || !strings.Contains(lines[0].Text, "Margince marked this kept") || !strings.Contains(lines[0].Text, tc.want) {
				t.Fatalf("lines = %+v, want one line saying Margince marked it kept and %q", lines, tc.want)
			}
		})
	}
}
