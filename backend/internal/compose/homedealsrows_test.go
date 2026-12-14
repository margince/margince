// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"testing"

	"github.com/margince/margince/backend/internal/modules/consent"
	"github.com/margince/margince/backend/internal/modules/contacts"
)

func TestAContactWhoseGuardWasNotReadIsNotPermitted(t *testing.T) {
	t.Parallel()
	c := contacts.HomeContact{Name: "Dana", HasPhone: true, HasEmail: true}
	unknown := consent.ChannelGuards{
		Email: consent.ChannelGuard{Verdict: consent.VerdictUnknown, ReasonCode: consent.ReasonNoConnection},
		Phone: consent.ChannelGuard{Verdict: consent.VerdictBlocked, ReasonCode: consent.ReasonNoCallPath},
	}
	blocked := consent.ChannelGuards{
		Email: consent.ChannelGuard{Verdict: consent.VerdictBlocked, ReasonCode: consent.ReasonObjection},
		Phone: consent.ChannelGuard{Verdict: consent.VerdictBlocked, ReasonCode: consent.ReasonNoCallPath},
	}
	notRead := homeContactOf(c, consent.ChannelGuards{}, false, signalsNow)
	if notRead.Email.Permitted || notRead.Call.Permitted {
		t.Errorf("an unread guard permits a channel: %+v", notRead)
	}
	known := homeContactOf(c, unknown, true, signalsNow)
	if !known.Email.Permitted || known.Email.ConsentRecorded || !known.Call.Permitted {
		t.Errorf("an unknown answer must keep the channels and say no consent is recorded: %+v", known)
	}
	if got := homeContactOf(c, blocked, true, signalsNow); got.Email.Permitted || !got.Call.Permitted {
		t.Errorf("a blocked mail must close email only: %+v", got)
	}
	if got := homeContactOf(contacts.HomeContact{Name: "Dana", HasEmail: true}, unknown, true, signalsNow); got.Call.Permitted || !got.Email.Permitted {
		t.Errorf("no phone gives email only: %+v", got)
	}
	if got := homeContactOf(contacts.HomeContact{Name: "Dana"}, unknown, true, signalsNow); got.Call.Permitted || got.Email.Permitted {
		t.Errorf("no means permits nothing: %+v", got)
	}
}
