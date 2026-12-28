// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"encoding/json"
	"errors"
	"reflect"
	"testing"

	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/commsauthz"
)

func TestScheduledPreviewPreservesFrozenMessageAndRefusesUnknownFormats(t *testing.T) {
	input := SendEmailInput{
		Subject: "Requested specification", Body: "Full specification attached.",
		HTMLBody:   "<p>Full specification attached.</p>",
		Recipients: []string{"buyer@example.test"}, Cc: []string{"cc@example.test"},
		Bcc: []string{"archive@example.test"}, AttachmentIDs: []ids.UUID{ids.NewV7()},
		Context: commsauthz.CategoryMarketing, MarketingPurpose: "newsletter",
		OperatorReason: "Requested updates", Evidence: commsauthz.Evidence{ConsentEventID: ids.NewV7()},
	}
	message := ScheduledSend{PayloadVersion: payloadVersionCurrent, frozen: freezePayload(input)}
	actual, origin, err := message.PreviewMessage()
	if err != nil || !reflect.DeepEqual(actual, input) || len(origin.Named()) != 0 {
		t.Fatalf("preview narrowed message: %+v / %+v / %v", actual, origin, err)
	}
	for _, version := range []int{0, 1, payloadVersionCurrent + 1} {
		message.PayloadVersion = version
		actual, origin, err = message.PreviewMessage()
		if !errors.Is(err, apperrors.ErrInvalidArgument) || actual.Body != "" || len(origin.Named()) != 0 {
			t.Fatalf("payload version %d exposed context: %+v / %v", version, actual, err)
		}
	}
	message.PayloadVersion = payloadVersionCurrent
	message.additionalLinks = []byte(`{"not":"a list"}`)
	if _, _, err := message.PreviewMessage(); err == nil {
		t.Fatal("malformed filing accepted as complete context")
	}
}

func TestAFrozenOriginIsTheOneTheMessageWasScheduledFrom(t *testing.T) {
	t.Parallel()
	anchor := ids.ActivityID{UUID: ids.NewV7()}
	named := []ActivityLinkInput{{EntityType: "deal", EntityID: ids.NewV7()}}
	for name, origin := range map[string]SendOrigin{
		"a reply":                           FromActivity(anchor),
		"a reply filed under one more deal": FromActivity(anchor).AlsoFiledUnder(named),
		"an account send":                   FromAccount(named),
	} {
		links, err := marshalOriginLinks(origin)
		if err != nil {
			t.Fatal(err)
		}
		also, err := marshalAlsoLinks(origin)
		if err != nil {
			t.Fatal(err)
		}
		payload, err := json.Marshal(freezePayload(SendEmailInput{Subject: name}))
		if err != nil {
			t.Fatal(err)
		}
		fired, _, err := claimedSend{
			OriginKind: originKind(origin), Anchor: nullableAnchor(origin), OriginLinks: links, AlsoLinks: also,
			Payload: payload, Version: payloadVersionCurrent,
		}.replay()
		if err != nil || !reflect.DeepEqual(fired, origin) {
			t.Errorf("%s fires from %+v: %v, want %+v", name, fired, err, origin)
		}
		row := freshScheduledRow(origin, SendEmailInput{Subject: name}, SendSchedule{}, ids.NewV7())
		row.PayloadVersion, row.additionalLinks = payloadVersionCurrent, also
		if _, previewed, err := row.PreviewMessage(); err != nil || !reflect.DeepEqual(previewed, origin) {
			t.Errorf("%s is previewed from %+v: %v, want %+v", name, previewed, err, origin)
		}
	}
	if _, err := frozenOrigin(originKindReply, ids.Nil, nil, nil); err == nil {
		t.Error("a reply with no anchor was given an origin")
	}
}
