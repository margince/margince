// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package whatsappedge_test

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"log/slog"
	"net/url"
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/compose/whatsappedge"
	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/modules/comms"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

type fixedEndpoints []capture.WhatsAppEndpoint

func (f fixedEndpoints) LiveEndpoints(context.Context) ([]capture.WhatsAppEndpoint, error) {
	return f, nil
}

type undeliveredReports struct {
	got []comms.ChatUndelivered
	err error
}

func (u *undeliveredReports) RecordChatUndelivered(_ context.Context, report comms.ChatUndelivered) (bool, error) {
	u.got = append(u.got, report)
	return u.err == nil, u.err
}

func statusDelivery(phoneID string, statuses ...string) []byte {
	return []byte(`{"object":"whatsapp_business_account","entry":[{"id":"waba","changes":[{"field":"messages","value":` +
		`{"messaging_product":"whatsapp","metadata":{"display_phone_number":"1","phone_number_id":"` + phoneID + `"},` +
		`"statuses":[` + strings.Join(statuses, ",") + `]}}]}]}`)
}

func signed(body []byte) string {
	mac := hmac.New(sha256.New, []byte("app-secret"))
	mac.Write(body)
	return "sha256=" + hex.EncodeToString(mac.Sum(nil))
}

const (
	failedStatus = `{"id":"wamid.F","status":"failed","timestamp":"1764000300","recipient_id":"491701234567",` +
		`"errors":[{"code":131030,"title":"Recipient phone number not in allowed list"}]}`
	readStatus = `{"id":"wamid.R","status":"read","timestamp":"1764000300","recipient_id":"491701234567"}`
)

// The receiver has no database here, so counting the refusal fails. The caller
// must still get the rejection, not a 503 that would ask Meta to send it again.
func TestARefusalThatCannotBeCountedIsStillRefused(t *testing.T) {
	receiver := &whatsappedge.Receiver{
		Endpoints: fixedEndpoints{{ConnectionID: ids.NewV7(), PhoneNumberID: "p1", WABAID: "waba", AppSecret: "app-secret"}},
		Log:       slog.Default(),
	}
	body := []byte(`{"object":"whatsapp_business_account","entry":[{"id":"waba","changes":[{"field":"messages","value":` +
		`{"messaging_product":"whatsapp","metadata":{"display_phone_number":"1","phone_number_id":"p1"},` +
		`"messages":[{"from":"491701234567","id":"wamid.A","timestamp":"1764000300","type":"text","text":{"body":"hi"}}]}}]}]}`)
	if _, err := receiver.Receive(context.Background(), body, "sha256=00"); !errors.Is(err, capture.ErrWhatsAppEventRejected) {
		t.Errorf("got %v, want the rejection", err)
	}
}

// The verification marks the number it proves, so the answer must name the
// number whose token matched and no other.
func TestTheChallengeNamesTheNumberWhoseTokenMatched(t *testing.T) {
	first, second := ids.NewV7(), ids.NewV7()
	receiver := &whatsappedge.Receiver{Endpoints: fixedEndpoints{
		{ConnectionID: first, VerifyToken: "token-one"},
		{ConnectionID: second, VerifyToken: "token-two"},
	}}
	query := url.Values{"hub.mode": {"subscribe"}, "hub.verify_token": {"token-two"}, "hub.challenge": {"c-1"}}
	challenge, matched, err := receiver.Challenge(context.Background(), query)
	if err != nil || challenge != "c-1" || matched != second {
		t.Errorf("Challenge = %q, %v, %v; want c-1 for the second number", challenge, matched, err)
	}
	query.Set("hub.verify_token", "token-three")
	if _, matched, err := receiver.Challenge(context.Background(), query); !errors.Is(err, capture.ErrWhatsAppEventRejected) || matched != ids.Nil {
		t.Errorf("an unknown token answered %v, %v; want the rejection and no number", matched, err)
	}
}

// A read receipt for our own number is no item of another number. It is skipped
// without the foreign-number line, which reads as a misrouted delivery.
func TestADeliveryStatusOfAConnectedNumberIsNotLoggedAsAnotherNumbers(t *testing.T) {
	var logged bytes.Buffer
	receiver := &whatsappedge.Receiver{
		Endpoints:   fixedEndpoints{{ConnectionID: ids.NewV7(), PhoneNumberID: "p1", WABAID: "waba", AppSecret: "app-secret"}},
		Log:         slog.New(slog.NewTextHandler(&logged, &slog.HandlerOptions{Level: slog.LevelDebug})),
		Undelivered: &undeliveredReports{},
	}
	body := statusDelivery("p1", readStatus)
	receipt, err := receiver.Receive(context.Background(), body, signed(body))
	if err != nil {
		t.Fatalf("Receive: %v", err)
	}
	if receipt.Stored != 0 || receipt.Skipped != 1 {
		t.Errorf("receipt = %+v, want the status skipped and nothing stored", receipt)
	}
	if strings.Contains(logged.String(), "no message of a number") {
		t.Errorf("a status of the connected number was logged as another number's item:\n%s", logged.String())
	}
	if !strings.Contains(logged.String(), "delivery statuses") {
		t.Errorf("the skipped status was not logged as a status:\n%s", logged.String())
	}
}

// Only a failed status marks a reply, and it names the number's connection, the
// message, the customer and the cause Meta gave.
func TestAFailedStatusMarksTheReplyOfItsNumbersSeat(t *testing.T) {
	seat := ids.NewV7()
	reports := &undeliveredReports{}
	receiver := &whatsappedge.Receiver{
		Endpoints:   fixedEndpoints{{ConnectionID: ids.NewV7(), SeatID: &seat, PhoneNumberID: "p1", WABAID: "waba", AppSecret: "app-secret"}},
		Log:         slog.Default(),
		Undelivered: reports,
	}
	body := statusDelivery("p1", readStatus, failedStatus)
	receipt, err := receiver.Receive(context.Background(), body, signed(body))
	if err != nil {
		t.Fatalf("Receive: %v", err)
	}
	if receipt.Stored != 0 || receipt.Skipped != 2 {
		t.Errorf("receipt = %+v, want both statuses skipped", receipt)
	}
	if len(reports.got) != 1 {
		t.Fatalf("reports = %+v, want the failed status alone", reports.got)
	}
	got := reports.got[0]
	// Replies are recorded under the seat they sent through, not the link row.
	if got.Connection != seat || got.ProviderMessageID != "wamid.F" || got.Recipient != "491701234567" || got.Provider != "whatsapp" {
		t.Errorf("report = %+v, want the failed reply of seat %v", got, seat)
	}
	if !errors.Is(got.Cause, connector.ErrRecipientNotAllowed) {
		t.Errorf("cause = %v, want the recipient-list refusal", got.Cause)
	}
}

// A status of a number this delivery's secret does not cover proves nothing
// about a reply, so it marks none.
func TestAFailedStatusOfAnotherNumberMarksNothing(t *testing.T) {
	reports := &undeliveredReports{}
	receiver := &whatsappedge.Receiver{
		Endpoints: fixedEndpoints{
			{ConnectionID: ids.NewV7(), PhoneNumberID: "p1", WABAID: "waba", AppSecret: "app-secret"},
			{ConnectionID: ids.NewV7(), PhoneNumberID: "p2", WABAID: "waba", AppSecret: "other-secret"},
		},
		Log:         slog.Default(),
		Undelivered: reports,
	}
	body := statusDelivery("p2", failedStatus)
	if _, err := receiver.Receive(context.Background(), body, signed(body)); err != nil {
		t.Fatalf("Receive: %v", err)
	}
	if len(reports.got) != 0 {
		t.Errorf("reports = %+v, want none for a number the secret does not cover", reports.got)
	}
}

// A mark that could not be written asks Meta to deliver the statuses again.
func TestAFailedStatusThatCannotBeRecordedIsAskedForAgain(t *testing.T) {
	receiver := &whatsappedge.Receiver{
		Endpoints:   fixedEndpoints{{ConnectionID: ids.NewV7(), SeatID: new(ids.NewV7()), PhoneNumberID: "p1", WABAID: "waba", AppSecret: "app-secret"}},
		Log:         slog.Default(),
		Undelivered: &undeliveredReports{err: errors.New("database down")},
	}
	body := statusDelivery("p1", failedStatus)
	if _, err := receiver.Receive(context.Background(), body, signed(body)); !errors.Is(err, capture.ErrWhatsAppEventsUnavailable) {
		t.Errorf("got %v, want the retryable unavailable error", err)
	}
}

// A number not yet approved has sent no reply, so its failed status marks none.
func TestAFailedStatusOfAnUnapprovedNumberMarksNothing(t *testing.T) {
	reports := &undeliveredReports{err: errors.New("a skipped status reached the store")}
	receiver := &whatsappedge.Receiver{
		Endpoints:   fixedEndpoints{{ConnectionID: ids.NewV7(), PhoneNumberID: "p1", WABAID: "waba", AppSecret: "app-secret"}},
		Log:         slog.Default(),
		Undelivered: reports,
	}
	body := statusDelivery("p1", failedStatus)
	if _, err := receiver.Receive(context.Background(), body, signed(body)); err != nil {
		t.Fatalf("Receive: %v, want the status skipped", err)
	}
	if len(reports.got) != 0 {
		t.Errorf("reports = %+v, want none", reports.got)
	}
}

// A failed status that names no customer can match no reply. It is skipped, so
// the messages beside it are still stored and Meta is not asked to retry.
func TestAFailedStatusNamingNoCustomerIsSkipped(t *testing.T) {
	reports := &undeliveredReports{err: errors.New("a skipped status reached the store")}
	receiver := &whatsappedge.Receiver{
		Endpoints:   fixedEndpoints{{ConnectionID: ids.NewV7(), PhoneNumberID: "p1", WABAID: "waba", AppSecret: "app-secret"}},
		Log:         slog.Default(),
		Undelivered: reports,
	}
	body := statusDelivery("p1", `{"id":"wamid.N","status":"failed","timestamp":"1764000300"}`)
	if _, err := receiver.Receive(context.Background(), body, signed(body)); err != nil {
		t.Fatalf("Receive: %v, want the incomplete status skipped", err)
	}
	if len(reports.got) != 0 {
		t.Errorf("reports = %+v, want none", reports.got)
	}
}

// A report that comes before its reply's receipt is asked for again, after the
// other reports of the delivery are recorded.
func TestAFailedStatusAheadOfItsReceiptIsAskedForAgain(t *testing.T) {
	reports := &undeliveredReports{err: comms.ErrChatReceiptPending}
	receiver := &whatsappedge.Receiver{
		Endpoints:   fixedEndpoints{{ConnectionID: ids.NewV7(), SeatID: new(ids.NewV7()), PhoneNumberID: "p1", WABAID: "waba", AppSecret: "app-secret"}},
		Log:         slog.Default(),
		Undelivered: reports,
	}
	second := strings.Replace(failedStatus, "wamid.F", "wamid.G", 1)
	body := statusDelivery("p1", failedStatus, second)
	if _, err := receiver.Receive(context.Background(), body, signed(body)); !errors.Is(err, capture.ErrWhatsAppEventsUnavailable) {
		t.Errorf("got %v, want the retryable unavailable error", err)
	}
	if len(reports.got) != 2 {
		t.Errorf("reports = %d, want both failed statuses recorded before the retry", len(reports.got))
	}
}
