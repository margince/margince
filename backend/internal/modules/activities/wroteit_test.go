// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"testing"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
)

// Every arm of the rule, including the one that answers for nobody. Readers
// across compose take their side from this, so an arm read wrong there is a
// stamp or a prompt naming the wrong party.
func TestWhoHeldThePenFollowsTheVoiceWithinCorrespondence(t *testing.T) {
	t.Parallel()
	inbound := commonapi.ActivityDirectionInbound
	outbound := commonapi.ActivityDirectionOutbound
	email := commonapi.ActivityKindEmail
	voice := func(kind commonapi.ActivityAuthorKind) *commonapi.ActivityVoice {
		return &commonapi.ActivityVoice{Author: &commonapi.ActivityAuthor{Kind: kind}}
	}
	for _, c := range []struct {
		name        string
		row         commonapi.Activity
		ours, known bool
	}{
		{"a colleague's mail that arrived is ours", commonapi.Activity{
			Kind: email, Direction: &inbound, Voice: voice(commonapi.ActivityAuthorKindColleague),
		}, true, true},
		{"the contact's mail that left here is theirs", commonapi.Activity{
			Kind: email, Direction: &outbound, Voice: voice(commonapi.ActivityAuthorKindContactRecord),
		}, false, true},
		{"a machine names no side, so inbound is theirs", commonapi.Activity{
			Kind: email, Direction: &inbound, Voice: voice(commonapi.ActivityAuthorKindMachine),
		}, false, true},
		{"an unresolved sender leaves outbound ours", commonapi.Activity{
			Kind: email, Direction: &outbound, Voice: voice(commonapi.ActivityAuthorKindUnresolved),
		}, true, true},
		{"no voice at all reads the transport", commonapi.Activity{Direction: &inbound}, false, true},
		{"a meeting the contact organised that we sent out is theirs", commonapi.Activity{
			Kind: commonapi.ActivityKindMeeting, Direction: &outbound, Voice: voice(commonapi.ActivityAuthorKindContactRecord),
		}, false, true},
		{"an inbound call a colleague logged is still the caller's", commonapi.Activity{
			Kind: commonapi.ActivityKindCall, Direction: &inbound, Voice: voice(commonapi.ActivityAuthorKindColleague),
		}, false, true},
		{"a logged row is nobody's word, whoever authored it", commonapi.Activity{
			Voice: voice(commonapi.ActivityAuthorKindColleague),
		}, false, false},
	} {
		ours, known := WroteItOurSide(c.row)
		if ours != c.ours || known != c.known {
			t.Errorf("%s: ours=%v known=%v, want %v and %v", c.name, ours, known, c.ours, c.known)
		}
	}
}
