// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package draftcore_test

import (
	"testing"

	"github.com/margince/margince/backend/internal/compose/draftcore"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
)

func TestFromThemReadsTheVoiceBeforeTheTransport(t *testing.T) {
	inbound, outbound := commonapi.ActivityDirectionInbound, commonapi.ActivityDirectionOutbound
	written := func(kind commonapi.ActivityAuthorKind) *commonapi.ActivityVoice {
		return &commonapi.ActivityVoice{Author: &commonapi.ActivityAuthor{Kind: kind}}
	}
	for _, tc := range []struct {
		name string
		row  commonapi.Activity
		want bool
	}{
		{"a note sent nowhere", commonapi.Activity{}, false},
		{"our outbound mail", commonapi.Activity{Direction: &outbound}, false},
		{"their inbound mail", commonapi.Activity{Direction: &inbound}, true},
		{"a colleague's inbound mail", commonapi.Activity{
			Kind: commonapi.ActivityKindEmail, Direction: &inbound, Voice: written(commonapi.ActivityAuthorKindColleague),
		}, false},
		{"the contact's inbound mail", commonapi.Activity{
			Kind: commonapi.ActivityKindEmail, Direction: &inbound, Voice: written(commonapi.ActivityAuthorKindContactRecord),
		}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := draftcore.FromThem(tc.row); got != tc.want {
				t.Errorf("FromThem = %v, want %v", got, tc.want)
			}
		})
	}
}
