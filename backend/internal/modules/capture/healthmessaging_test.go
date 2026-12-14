// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

import (
	"slices"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/modules/capture/telegram"
	"github.com/margince/margince/backend/internal/modules/capture/whatsapp"
	"github.com/margince/margince/backend/internal/modules/capture/zalo"
)

// Each error class an account's seat records counts under the concern whose
// fix the account's row names. An error its work still retries counts nowhere
// until the retries leave failed work.
func TestEachChatErrorClassCountsUnderTheConcernItsRowNames(t *testing.T) {
	staleBefore := time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		class, provider string
		retained        bool
		want            string
	}{
		{class: string(classAuth), provider: zalo.Provider, want: MessagingTokenRefused},
		{class: string(classAuth), provider: telegram.BusinessProvider, want: MessagingTokenRefused},
		{class: string(classForbidden), provider: whatsapp.Provider, want: MessagingPermissionMissing},
		{class: string(classForbidden), provider: whatsapp.Provider, retained: true, want: MessagingPermissionMissing},
		{class: string(classInternal), provider: whatsapp.Provider, want: ""},
		{class: string(classInternal), provider: telegram.BusinessProvider, want: ""},
		{class: string(classInternal), provider: ProviderTelegram, want: ""},
		{class: string(classHistoryGone), provider: zalo.Provider, want: ""},
		{class: string(classInternal), provider: whatsapp.Provider, retained: true, want: MessagingFilingFailed},
		{class: string(classInternal), provider: ProviderTelegram, retained: true, want: MessagingFilingFailed},
		{class: string(classRateLimited), provider: whatsapp.Provider, want: ""},
		{class: string(classUnreachable), provider: zalo.Provider, want: ""},
		{class: string(classRateLimited), provider: whatsapp.Provider, retained: true, want: MessagingFilingFailed},
		{provider: whatsapp.Provider, retained: true, want: MessagingFilingFailed},
		{provider: whatsapp.Provider, want: ""},
	} {
		account := messagingAccount{
			Provider: tc.provider, Status: channelStatusConnected, CaptureEnabled: true,
			RetainedWork: tc.retained, LastPolledAt: staleBefore.Add(time.Minute),
		}
		if tc.class != "" {
			account.ErrorClass = &tc.class
		}
		if got := messagingConcernOf(account, staleBefore); got != tc.want {
			t.Errorf("%s with class %q, retained %v: concern %q, want %q", tc.provider, tc.class, tc.retained, got, tc.want)
		}
	}
}

// A refused credential is still the account's concern while capture is
// paused; its failed work is not, because Retry is closed to it.
// The row's credential classes and System health's admin concerns are one list:
// each credential class names a concern, and no other class does.
func TestOnlyACredentialClassNamesAnAdminConcern(t *testing.T) {
	credential := CredentialChatClasses()
	for _, class := range []errorClass{classRateLimited, classUnreachable, classAuth, classHistoryGone, classInternal, classForbidden} {
		concern := messagingAdminActionConcern(channelStatusConnected, string(class))
		if slices.Contains(credential, string(class)) != (concern != "") {
			t.Errorf("class %s names concern %q; a credential class names one and no other class does", class, concern)
		}
	}
}

func TestAPausedAccountCountsItsRefusedCredentialAndNotItsFailedWork(t *testing.T) {
	staleBefore := time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC)
	auth := string(classAuth)
	refused := messagingAccount{Provider: zalo.Provider, Status: channelStatusConnected, ErrorClass: &auth, RetainedWork: true}
	if got := messagingConcernOf(refused, staleBefore); got != MessagingTokenRefused {
		t.Errorf("paused account with a refused credential: %q, want %q", got, MessagingTokenRefused)
	}
	failed := messagingAccount{Provider: zalo.Provider, Status: channelStatusConnected, RetainedWork: true}
	if got := messagingConcernOf(failed, staleBefore); got != "" {
		t.Errorf("paused account with failed work: %q, want none", got)
	}
}

// The account's own state comes before any error class its seat records.
func TestAnAccountsStatusComesBeforeItsSeatsErrorClass(t *testing.T) {
	staleBefore := time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC)
	internal := string(classInternal)
	for status, want := range map[string]string{
		channelStatusPendingApproval: MessagingAwaitingApproval,
		channelStatusReauthRequired:  MessagingTokenRefused,
		channelStatusError:           MessagingStopped,
	} {
		account := messagingAccount{Provider: whatsapp.Provider, Status: status, CaptureEnabled: true, ErrorClass: &internal}
		if got := messagingConcernOf(account, staleBefore); got != want {
			t.Errorf("status %s: %q, want %q", status, got, want)
		}
	}
}

// A Telegram bot that stopped checking is told before its failed work, and a
// business account's refused deliveries after its failed work.
func TestABotsSilenceAndRefusedDeliveriesTakeTheirPlace(t *testing.T) {
	staleBefore := time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC)
	silent := messagingAccount{
		Provider: ProviderTelegram, Status: channelStatusConnected, CaptureEnabled: true,
		RetainedWork: true, LastPolledAt: staleBefore.Add(-time.Minute),
	}
	if got := messagingConcernOf(silent, staleBefore); got != MessagingPollingStopped {
		t.Errorf("silent bot with failed work: %q, want %q", got, MessagingPollingStopped)
	}
	refusing := messagingAccount{Provider: zalo.Provider, Status: channelStatusConnected, CaptureEnabled: true, RefusedDeliveries: 2}
	if got := messagingConcernOf(refusing, staleBefore); got != MessagingDeliveriesRefused {
		t.Errorf("account refusing deliveries: %q, want %q", got, MessagingDeliveriesRefused)
	}
	refusing.RetainedWork = true
	if got := messagingConcernOf(refusing, staleBefore); got != MessagingFilingFailed {
		t.Errorf("account refusing deliveries with failed work: %q, want %q", got, MessagingFilingFailed)
	}
}

// A signup token asks for Connect with Meta again from WhatsAppTokenWarnWithin
// before its end, and counts as refused from its end. A token with no end, as
// one pasted by hand, never asks.
func TestAWhatsAppTokenWarnsAheadOfItsEndAndCountsAsRefusedFromIt(t *testing.T) {
	expires := time.Date(2027, 2, 12, 9, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name      string
		expiresAt *time.Time
		now       time.Time
		want      string
	}{
		{"no end", nil, expires.Add(time.Hour), ""},
		{"before the window", &expires, expires.Add(-WhatsAppTokenWarnWithin - time.Second), ""},
		{"at the window", &expires, expires.Add(-WhatsAppTokenWarnWithin), MessagingTokenExpiring},
		{"a second before the end", &expires, expires.Add(-time.Second), MessagingTokenExpiring},
		{"at the end", &expires, expires, MessagingTokenRefused},
	} {
		account := messagingAccount{
			Provider: whatsapp.Provider, Status: channelStatusConnected, CaptureEnabled: true,
			Token: whatsappTokenStanding(tc.expiresAt, tc.now),
		}
		if got := messagingConcernOf(account, tc.now.Add(-time.Hour)); got != tc.want {
			t.Errorf("%s: %q, want %q", tc.name, got, tc.want)
		}
	}
}

// An ending token leaves the account working, so a failure that stops it now
// is told first. An ended token outranks failed work: no fix of that work
// sends a reply while Meta refuses the token.
func TestAnEndingTokenCountsAfterAFailureAndAnEndedOneBeforeIt(t *testing.T) {
	failing := messagingAccount{Provider: whatsapp.Provider, Status: channelStatusConnected, CaptureEnabled: true, RetainedWork: true}
	failing.Token = tokenEnding
	if got := messagingConcernOf(failing, time.Time{}); got != MessagingFilingFailed {
		t.Errorf("ending token with failed work: %q, want %q", got, MessagingFilingFailed)
	}
	failing.Token = tokenEnded
	if got := messagingConcernOf(failing, time.Time{}); got != MessagingTokenRefused {
		t.Errorf("ended token with failed work: %q, want %q", got, MessagingTokenRefused)
	}
}
